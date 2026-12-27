package work

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Cloud-Limo/kogo/internal/testdb"
	"github.com/Cloud-Limo/kogo/prelude/kogo"
	ktime "github.com/Cloud-Limo/kogo/prelude/kogo/time"
	"github.com/Cloud-Limo/kogo/rt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The queues of these tests are written in Go as the emitter would
// write an effect's and a job's entry: a parcel's dispatch books a
// courier, and a job queues a new parcel's dispatch.

type env struct {
	Clock   ktime.Clock // the runner's
	Courier courier
	mu      *sync.Mutex
	calls   *[]string                 // the parcel of each call of act, in order
	sent    *[]Alert                  // each alert the list's alert was handed, in order
	act     func(l label) Act[string] // what the courier answers
	alert   func() kogo.Either[string, rt.Unit]
}

type dispatch struct {
	_        struct{}  `kogo:"Dispatch"`
	Id       kogo.Uuid `kogo:"id"`
	ParcelId kogo.Uuid `kogo:"parcelId"`
}

type label struct {
	_       struct{} `kogo:"Label"`
	Id      string   `kogo:"id"`
	Address string   `kogo:"address"`
	Grams   int32    `kogo:"grams"`
}

func text(scan kogo.Scan) string { var s string; scan(&s); return s }

func bookCourier(attempts int) Effect[env, string, dispatch, label, string] {
	return Effect[env, string, dispatch, label, string]{
		Name: "bookCourier", Table: "parcel_dispatch", Soonest: "express_since", Attempts: attempts,
		Select: "select id, parcel_id from parcel_dispatch",
		Read:   func(scan kogo.Scan) (d dispatch) { scan(&d.Id, &d.ParcelId); return d },
		Prepare: func(t kogo.Tx, e env, row dispatch) kogo.Either[string, label] {
			l := kogo.Tx_QuerySingle(t, "select id::text, address, grams from parcel where id = $1", func(scan kogo.Scan) (l label) {
				scan(&l.Id, &l.Address, &l.Grams)
				return l
			}, row.ParcelId)
			if l.Address == "" {
				return kogo.Either_Left[string]{Value: "The parcel has no address."}
			}
			if l.Grams < 0 {
				panic("a parcel weighs less than nothing")
			}
			return kogo.Either_Right[label]{Value: l}
		},
		Act: func(e env, l label) Act[string] {
			e.mu.Lock()
			*e.calls = append(*e.calls, l.Id)
			e.mu.Unlock()
			return e.act(l)
		},
		Record: func(t kogo.Tx, e env, row dispatch, tracking string) kogo.Either[string, rt.Unit] {
			kogo.Tx_Execute(t, "update parcel_dispatch set tracking = $2 where id = $1", row.Id, tracking)
			if tracking == "withdrawn" {
				return kogo.Either_Left[string]{Value: "The parcel was withdrawn while the courier was booked."}
			}
			return kogo.Either_Right[rt.Unit]{}
		},
		Failed: func(t kogo.Tx, e env, row dispatch, why Failure) rt.Unit {
			kogo.Tx_Execute(t, "update parcel_dispatch set failed_message = $2 where id = $1", row.Id, strings.TrimPrefix(fmt.Sprintf("%T", why), "work."))
			return rt.Unit{}
		},
		Recovery: func(t kogo.Tx, e env, row dispatch, why Failure) *string {
			if _, exhausted := why.(Failure_Exhausted); exhausted {
				return nil
			}
			return rt.Ptr("Ring the courier, then run the reset statement below.")
		},
	}
}

// tagged is bookCourier(attempts) whose row has a List<String>, read as
// the emitter's reader does, which refuses an array that holds a NULL
// (spec.md 10.4): Postgres takes one, so the row is one no reader reads.
func tagged(t *testing.T, attempts int) *stage {
	e := bookCourier(attempts)
	e.Select = "select id, parcel_id, t from parcel_dispatch"
	e.Read = func(scan kogo.Scan) (d dispatch) {
		var tags kogo.Array[string]
		scan(&d.Id, &d.ParcelId, &tags)
		tags.List("t")
		return d
	}
	s := open(t, attempts, e.Queue())
	s.exec("alter table parcel_dispatch add t text[] not null default '{}'") // t, the name the runner gives the row
	s.parcel(1, "1 High St", true)
	s.parcel(2, "2 High St", true)
	return s
}

const unreadable = "update parcel_dispatch set t = '{a,NULL}' where id = $1"

// lockParcel has a session with no time limit hold parcel 1, which
// dispatch 1 names by a foreign key, until free is called or the test ends.
func (s *stage) lockParcel() (free func()) {
	tx, err := s.pool.Begin(ctx)
	if err == nil {
		_, err = tx.Exec(ctx, "select from parcel where id = $1 for update", id(1))
	}
	if err != nil {
		s.t.Error(err)
	}
	free = func() { tx.Rollback(ctx) }
	s.t.Cleanup(free) // before the schema's drop, which would wait
	return free
}

// handed wraps e's failed to keep the Failure it was last handed.
func handed(e Effect[env, string, dispatch, label, string]) (Effect[env, string, dispatch, label, string], *Failure) {
	var got Failure
	failed := e.Failed
	e.Failed = func(t kogo.Tx, v env, row dispatch, why Failure) rt.Unit {
		got = why
		return failed(t, v, row, why)
	}
	return e, &got
}

// queueParcel is the job: next claims a new parcel, run queues its
// dispatch and marks it, failed marks it so that next stops finding it.
func queueParcel(at time.Time) Job[env, string, kogo.Uuid] {
	return Job[env, string, kogo.Uuid]{
		Name: "queueParcel",
		Next: func(t kogo.Tx, e env) *kogo.Uuid {
			return kogo.Tx_QueryOne(t, "select id from parcel where status = 'new' order by id limit 1 for update skip locked",
				func(scan kogo.Scan) *kogo.Uuid { var id kogo.Uuid; scan(&id); return &id })
		},
		Run: func(t kogo.Tx, e env, id kogo.Uuid) rt.Unit {
			kogo.Tx_Execute(t, "update parcel set status = 'queued' where id = $1", id)
			kogo.Tx_Execute(t, "insert into parcel_dispatch (id, next_attempt_at, parcel_id) values ($1, $2, $1)", id, at)
			if kogo.Tx_QuerySingle(t, "select address from parcel where id = $1", text, id) == "nowhere" {
				panic("no depot serves nowhere")
			}
			return rt.Unit{}
		},
		Failed: func(t kogo.Tx, e env, id kogo.Uuid, why string) rt.Unit {
			kogo.Tx_Execute(t, "update parcel set status = 'failed' where id = $1", id)
			return rt.Unit{}
		},
	}
}

var base = time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)

func clock(at time.Time) ktime.Clock {
	return ktime.FixedClock(ktime.Instant{Seconds: at.Unix(), Nanos: int32(at.Nanosecond())})
}

// A stage is a test's database, its runner at 09:00 and what the
// queues' functions saw.
type stage struct {
	t      *testing.T
	pool   *pgxpool.Pool
	r      *Runner[env]
	calls  []string
	alerts []Alert // what a pass gave back
	sent   []Alert // what Run's loop sent
	answer Act[string]
	told   kogo.Either[string, rt.Unit]
	reruns strings.Builder // the SQLSTATE of each transaction run again
	logged strings.Builder // each error the runner logged
	panics strings.Builder // the panic each error logged gives as its cause
}

// logs keeps the code of each transaction the runner ran again, and
// the message of each error and the panic it gives as its cause.
type logs struct{ reruns, errors, panics *strings.Builder }

func (l logs) Enabled(context.Context, slog.Level) bool { return true }
func (l logs) WithAttrs([]slog.Attr) slog.Handler       { return l }
func (l logs) WithGroup(string) slog.Handler            { return l }
func (l logs) Handle(_ context.Context, r slog.Record) error {
	if r.Level == slog.LevelError {
		l.errors.WriteString(r.Message + "\n")
	}
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == "code" {
			l.reruns.WriteString(a.Value.String() + "\n")
		}
		if a.Key == "panic" && r.Level == slog.LevelError {
			l.panics.WriteString(a.Value.String() + "\n")
		}
		return true
	})
	return nil
}

var ctx = context.Background()

func open(t *testing.T, attempts int, queues ...Queue[env]) *stage {
	url := os.Getenv("KOGO_TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://kogo:kogo@127.0.0.1/kogo_test"
	}
	t.Setenv("DATABASE_URL", url)
	pool, drop := testdb.Open(ctx, "../../../testdata/schema.sql")
	t.Cleanup(drop)
	s := &stage{t: t, pool: pool, answer: Act_Success[string]{Result: "T-1"}, told: kogo.Either_Right[rt.Unit]{}}
	e := env{mu: &sync.Mutex{}, calls: &s.calls, sent: &s.sent,
		act:   func(label) Act[string] { return s.answer },
		alert: func() kogo.Either[string, rt.Unit] { return s.told }}
	if queues == nil {
		queues = []Queue[env]{bookCourier(attempts).Queue(), queueParcel(base).Queue()}
	}
	list := NewList("depot", func(e env, a Alert) kogo.Either[string, rt.Unit] {
		e.mu.Lock()
		defer e.mu.Unlock()
		*e.sent = append(*e.sent, a)
		return e.alert()
	}, queues...)
	e.Clock = clock(base)
	s.r = &Runner[env]{Db: kogo.NewDb(ctx, pool), Env: e, List: list, Wait: Sleep, Log: slog.New(logs{&s.reruns, &s.logged, &s.panics})}
	return s
}

func (s *stage) exec(sql string, args ...any) {
	s.t.Helper()
	if _, err := s.pool.Exec(ctx, sql, args...); err != nil {
		s.t.Fatal(err)
	}
}

func id(n int) string { return fmt.Sprintf("00000000-0000-0000-0000-%012d", n) }

// parcel adds parcel n and, where queued, its dispatch, due at 09:00.
// An address that begins with - is a parcel that weighs less than
// nothing, which prepare panics on.
func (s *stage) parcel(n int, address string, queued bool) {
	s.exec("insert into parcel (id, depot, address, grams) values ($1, 'north', $2, $3)", id(n), strings.TrimPrefix(address, "-"), map[bool]int{true: -1, false: 500}[strings.HasPrefix(address, "-")])
	if queued {
		s.exec("insert into parcel_dispatch (id, next_attempt_at, parcel_id) values ($1, $2, $1)", id(n), base)
	}
}

// pass serves the queue once and keeps the alerts the pass gave back.
func (s *stage) pass(queue string) []Outcome {
	var outs []Outcome
	for _, served := range s.r.Pass(queue) {
		if outs = append(outs, served.Outcome); served.Alert != nil {
			s.alerts = append(s.alerts, *served.Alert)
		}
	}
	return outs
}

// at moves the clock to minutes past 09:00 and serves the queue once.
func (s *stage) at(minutes float64, queue string) Outcome {
	s.r.Env.Clock = clock(base.Add(time.Duration(minutes * float64(time.Minute))))
	return s.pass(queue)[0]
}

// row gives dispatch n's columns as one line.
func (s *stage) row(n int) string {
	s.t.Helper()
	var line string
	err := s.pool.QueryRow(ctx, `select concat_ws(' ', 'attempts', attempts, case when failed then 'failed' end,
		case when done_at is not null then 'done' end, case when claimed_at is not null then 'claimed' end,
		'next +' || extract(epoch from next_attempt_at - $2)::int / 60, 'tracking ' || tracking, failed_message, '(' || last_error || ')')
		from parcel_dispatch where id = $1`, id(n), base).Scan(&line)
	if err != nil {
		s.t.Fatal(err)
	}
	return line
}

func (s *stage) want(what string, got, want any) {
	s.t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		s.t.Errorf("%s:\n got %v\nwant %v", what, got, want)
	}
}

// until waits, 5 seconds at most, for the count that sql gives to be want.
func (s *stage) until(what, sql string, want int, args ...any) {
	s.t.Helper()
	for waited, got := 0, -1; got != want; waited++ {
		if s.pool.QueryRow(ctx, sql, args...).Scan(&got); got != want && waited == 100 {
			s.t.Errorf("%s: got %d, want %d", what, got, want)
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// run runs the runner until stop is called, and gives what waits for
// it to return.
func run(r *Runner[env]) (stop func(), wait func()) {
	ctx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()
	return stop, func() { <-done }
}

// A case is one of the runner's rules, its sentence and its test.
type rule struct {
	sentence string
	test     func(t *testing.T)
}

func cases(t *testing.T, rules []rule) {
	for _, r := range rules {
		t.Run(r.sentence, r.test)
	}
}

// The runner's cases for an effect, each a sentence (doc/work.md, "How
// it is tested").
func TestEffect(t *testing.T) {
	cases(t, []rule{
		{"act success, record commits: done_at is set and the queue's own result is written", func(t *testing.T) {
			s := open(t, 3)
			s.parcel(1, "1 High St", true)
			s.want("outcome", s.at(0, "bookCourier"), Outcome_Done)
			s.want("row", s.row(1), "attempts 0 done next +0 tracking T-1")
			s.want("calls", s.calls, []string{id(1)})
			s.want("again", s.at(1, "bookCourier"), Outcome_Idle)
			s.want("alerts", len(s.alerts), 0)
		}},
		{"act unknown: the row backs off 1, 2 and 4 minutes, is offered again, and at its third attempt is failed as exhausted with an alert", func(t *testing.T) {
			s := open(t, 3)
			s.parcel(1, "1 High St", true)
			s.answer = Act_Unknown{Why: "the courier did not answer"}
			s.want("first", s.at(0, "bookCourier"), Outcome_Retry)
			s.want("row", s.row(1), "attempts 1 next +1 (the courier did not answer)")
			s.want("too soon", s.at(0.5, "bookCourier"), Outcome_Idle)
			s.want("second", s.at(1, "bookCourier"), Outcome_Retry)
			s.want("row", s.row(1), "attempts 2 next +3 (the courier did not answer)")
			s.want("third", s.at(3, "bookCourier"), Outcome_Exhausted)
			s.want("row", s.row(1), "attempts 3 failed next +3 Failure_Exhausted (the courier did not answer)")
			s.want("calls", s.calls, []string{id(1), id(1), id(1)})
			s.want("alerts", len(s.alerts), 1)
			s.want("recovery", s.alerts[0].Recovery, (*string)(nil))
			s.want("failed is not offered", s.at(60, "bookCourier"), Outcome_Idle)
		}},
		{"act not yet, below the limit: the row backs off 1 minute, as for unknown, and is offered again", func(t *testing.T) {
			s := open(t, 3)
			s.parcel(1, "1 High St", true)
			s.answer = Act_NotYet{Why: "the courier was not reached"}
			s.want("first", s.at(0, "bookCourier"), Outcome_Retry)
			s.want("row", s.row(1), "attempts 1 next +1 (the courier was not reached)")
			s.answer = Act_Success[string]{Result: "T-1"}
			s.want("second", s.at(1, "bookCourier"), Outcome_Done)
			s.want("calls", s.calls, []string{id(1), id(1)})
			s.want("alerts", len(s.alerts), 0)
		}},
		{"act not yet, at the limit: the row is failed as exhausted, and alerts, as for unknown", func(t *testing.T) {
			s := open(t, 1)
			s.parcel(1, "1 High St", true)
			s.answer = Act_NotYet{Why: "the courier was not reached"}
			s.want("first", s.at(0, "bookCourier"), Outcome_Exhausted)
			s.want("row", s.row(1), "attempts 1 failed next +0 Failure_Exhausted (the courier was not reached)")
			s.want("alerts", len(s.alerts), 1)
		}},
		{"act unknown with attempts unlimited: the row is offered for ever, 1, 2, 4 and 8 minutes apart and then every 10", func(t *testing.T) {
			s := open(t, 0)
			s.parcel(1, "1 High St", true)
			s.answer = Act_Unknown{Why: "the courier did not answer"}
			for i, minute := range []float64{0, 1, 3, 7, 15, 25, 35} {
				s.want(fmt.Sprint("attempt ", i+1), s.at(minute, "bookCourier"), Outcome_Retry)
			}
			s.want("row", s.row(1), "attempts 7 next +45 (the courier did not answer)")
			s.want("alerts", len(s.alerts), 0)
		}},
		{"act declined: the row is failed with the detail in last_error, the queue's failed is handed words and detail, and nobody is alerted", func(t *testing.T) {
			e, got := handed(bookCourier(3))
			s := open(t, 3, e.Queue())
			s.parcel(1, "1 High St", true)
			s.answer = Act_Declined{Why: "The courier does not go there.", Detail: "422 out_of_area"}
			s.want("outcome", s.at(0, "bookCourier"), Outcome_Declined)
			s.want("row", s.row(1), "attempts 1 failed next +0 Failure_Declined (422 out_of_area)")
			s.want("alerts", len(s.alerts), 0)
			if want := (Failure_Declined{Why: "The courier does not go there.", Detail: rt.Ptr("422 out_of_area")}); !reflect.DeepEqual(*got, Failure(want)) {
				t.Errorf("failed was handed %#v, want %#v", *got, want)
			}
		}},
		{"act not made: the row is failed, and the pass gives back, unsent, an alert with the queue's words and the runner's reset statement, which has act called again at once", func(t *testing.T) {
			s := open(t, 3)
			s.parcel(1, "1 High St", true)
			s.answer = Act_NotMade{Why: "the courier's site is closed"}
			s.want("outcome", s.at(0, "bookCourier"), Outcome_NotMade)
			s.want("row", s.row(1), "attempts 1 failed next +0 Failure_NotMade (the courier's site is closed)")
			s.want("alerts", len(s.alerts), 1)
			s.want("sent", len(s.sent), 0)
			a := s.alerts[0]
			s.want("alert", fmt.Sprint(a.Queue, " ", *a.Table, " ", *a.Id, " ", a.Row, " ", a.Cause, " ", *a.Recovery),
				"bookCourier parcel_dispatch "+id(1)+" Dispatch(id="+id(1)+", parcelId="+id(1)+") the courier's site is closed Ring the courier, then run the reset statement below.")
			s.exec(*a.Reset)
			s.want("after the reset", s.row(1), "attempts 0 next +0 Failure_NotMade")
			s.answer = Act_Success[string]{Result: "T-1"}
			s.want("served at once", s.at(0, "bookCourier"), Outcome_Done)
			s.want("calls", s.calls, []string{id(1), id(1)})
		}},
		{"a reset pasted again while its row is being served changes nothing: what act made is recorded, and act is called once after the reset", func(t *testing.T) {
			s := open(t, 1)
			s.parcel(1, "1 High St", true)
			s.answer = Act_NotMade{Why: "the courier's site is closed"}
			s.at(0, "bookCourier")
			reset := *s.alerts[0].Reset
			s.exec(reset)
			s.r.Env.act = func(label) Act[string] { s.exec(reset); return Act_Success[string]{Result: "T-1"} }
			s.want("outcome", s.at(0, "bookCourier"), Outcome_Done)
			s.want("again", s.at(0, "bookCourier"), Outcome_Idle)
			s.want("calls", s.calls, []string{id(1), id(1)})
		}},
		{"prepare refuses: the row is failed, using an attempt, act is never called, nobody is alerted, and what prepare wrote is rolled back", func(t *testing.T) {
			e, got := handed(bookCourier(3))
			prepare := e.Prepare
			e.Prepare = func(t kogo.Tx, v env, row dispatch) kogo.Either[string, label] {
				kogo.Tx_Execute(t, "update parcel_dispatch set tracking = 'prepared' where id = $1", row.Id)
				return prepare(t, v, row)
			}
			s := open(t, 3, e.Queue())
			s.parcel(1, "", true)
			s.want("outcome", s.at(0, "bookCourier"), Outcome_Declined)
			s.want("row", s.row(1), "attempts 1 failed next +0 Failure_Declined (The parcel has no address.)")
			s.want("calls", len(s.calls), 0)
			s.want("alerts", len(s.alerts), 0)
			if want := (Failure_Declined{Why: "The parcel has no address."}); !reflect.DeepEqual(*got, Failure(want)) {
				t.Errorf("failed was handed %#v, want %#v", *got, want)
			}
		}},
		{"prepare panics: the row is failed as not made, act is never called, and ops are alerted", func(t *testing.T) {
			s := open(t, 3)
			s.parcel(1, "-1 High St", true)
			s.want("outcome", s.at(0, "bookCourier"), Outcome_NotMade)
			s.want("row", s.row(1), "attempts 1 failed next +0 Failure_NotMade (prepare panicked: a parcel weighs less than nothing)")
			s.want("calls", len(s.calls), 0)
			s.want("alerts", len(s.alerts), 1)
		}},
		{"record gives a Left: the row is failed as unrecorded with an alert, and what record wrote is rolled back", func(t *testing.T) {
			s := open(t, 3)
			s.parcel(1, "1 High St", true)
			s.answer = Act_Success[string]{Result: "withdrawn"}
			s.want("outcome", s.at(0, "bookCourier"), Outcome_Unrecorded)
			s.want("row", s.row(1), "attempts 1 failed next +0 Failure_Unrecorded (The parcel was withdrawn while the courier was booked.)")
			s.want("alerts", len(s.alerts), 1)
		}},
		{"record panics: the row is failed as unrecorded with an alert, and what record wrote is rolled back", func(t *testing.T) {
			e := bookCourier(3)
			record := e.Record
			e.Record = func(t kogo.Tx, v env, row dispatch, tracking string) kogo.Either[string, rt.Unit] {
				record(t, v, row, tracking)
				panic("record has a bug")
			}
			s := open(t, 3, e.Queue())
			s.parcel(1, "1 High St", true)
			s.want("outcome", s.at(0, "bookCourier"), Outcome_Unrecorded)
			s.want("row", s.row(1), "attempts 1 failed next +0 Failure_Unrecorded (the act was made, and record panicked: record has a bug)")
			s.want("alerts", len(s.alerts), 1)
		}},
		{"act more: the result is written, and the row is offered again at once with its attempts begun anew, and is done at the success that follows", func(t *testing.T) {
			s := open(t, 2)
			s.parcel(1, "1 High St", true)
			s.answer = Act_Unknown{Why: "the courier did not answer"}
			s.want("first", s.at(0, "bookCourier"), Outcome_Retry)
			s.answer = Act_More[string]{Result: "held"}
			s.want("more", s.at(1, "bookCourier"), Outcome_More)
			s.want("row", s.row(1), "attempts 0 next +1 tracking held")
			s.answer = Act_Unknown{Why: "the courier did not answer"}
			s.want("the next write's first attempt", s.at(1, "bookCourier"), Outcome_Retry)
			s.answer = Act_Success[string]{Result: "T-1"}
			s.want("done", s.at(2, "bookCourier"), Outcome_Done)
			s.want("row", s.row(1), "attempts 0 done next +2 tracking T-1")
			s.want("calls", s.calls, []string{id(1), id(1), id(1), id(1)})
			s.want("alerts", len(s.alerts), 0)
		}},
		{"act more, and record gives a Left: the row fails as unrecorded and is not offered again", func(t *testing.T) {
			s := open(t, 2)
			s.parcel(1, "1 High St", true)
			s.answer = Act_More[string]{Result: "withdrawn"}
			s.want("outcome", s.at(0, "bookCourier"), Outcome_Unrecorded)
			s.want("again", s.at(60, "bookCourier"), Outcome_Idle)
			s.want("alerts", len(s.alerts), 1)
		}},
		{"act more, and the process dies at the next write: what the first gave is on the row, and with attempts 1 the next write's claim was its last attempt, so the row fails as exhausted, as a first write's does", func(t *testing.T) {
			s := open(t, 1)
			s.parcel(1, "1 High St", true)
			s.answer = Act_More[string]{Result: "held"}
			s.want("more", s.at(0, "bookCourier"), Outcome_More)
			s.answer = Act_Success[string]{Result: "T-1"}
			s.r.crash = true
			s.at(0, "bookCourier")
			s.want("row", s.row(1), "attempts 1 claimed next +0 tracking held")
			s.r.crash = false
			s.want("the lease ends", s.at(2, "bookCourier"), Outcome_Exhausted)
			s.want("row", s.row(1), "attempts 1 failed next +0 tracking held Failure_Exhausted ("+stopped+")")
			s.want("calls", s.calls, []string{id(1), id(1)})
		}},
		{"act panics: taken for unknown, so the row backs off", func(t *testing.T) {
			s := open(t, 3)
			s.parcel(1, "1 High St", true)
			s.r.Env.act = func(label) Act[string] { panic("a nil in the client") }
			s.want("outcome", s.at(0, "bookCourier"), Outcome_Retry)
			s.want("row", s.row(1), "attempts 1 next +1 (act panicked: a nil in the client)")
		}},
		{"the queue's failed panics: the row is failed all the same, what failed wrote is rolled back, and the alert says so, a decline's too", func(t *testing.T) {
			e := bookCourier(3)
			e.Failed = func(t kogo.Tx, v env, row dispatch, why Failure) rt.Unit {
				kogo.Tx_Execute(t, "update parcel_dispatch set failed_message = 'half' where id = $1", row.Id)
				panic("failed has a bug")
			}
			s := open(t, 3, e.Queue())
			s.parcel(1, "", true)
			s.want("outcome", s.at(0, "bookCourier"), Outcome_Declined)
			s.want("row", s.row(1), "attempts 1 failed next +0 (The parcel has no address.)")
			s.want("alerts", len(s.alerts), 1)
			s.want("cause", s.alerts[0].Cause, "The parcel has no address.; and the queue's failed or recovery panicked, and wrote nothing: failed has a bug")
			s.parcel(2, "1 High St", true)
			s.answer = Act_Declined{Why: "The courier does not go there.", Detail: "422 out_of_area"}
			s.want("act's decline", s.at(0, "bookCourier"), Outcome_Declined)
			s.want("its row", s.row(2), "attempts 1 failed next +0 (422 out_of_area)")
			s.want("its cause", s.alerts[1].Cause, "422 out_of_area; and the queue's failed or recovery panicked, and wrote nothing: failed has a bug")
		}},
		{"the process dies after act, before record: the row is not claimed again inside the lease, and when the lease ends it is, where it has an attempt left", func(t *testing.T) {
			s := open(t, 2)
			s.parcel(1, "1 High St", true)
			s.r.crash = true
			s.at(0, "bookCourier")
			s.want("row", s.row(1), "attempts 1 claimed next +0")
			s.r.crash = false
			s.want("inside the lease", s.at(1.9, "bookCourier"), Outcome_Idle)
			s.want("the lease ends", s.at(2, "bookCourier"), Outcome_Done)
			s.want("row", s.row(1), "attempts 0 done next +0 tracking T-1")
			s.want("calls", s.calls, []string{id(1), id(1)})
		}},
		{"the process dies after act at the row's last attempt: when the lease ends the row is failed as exhausted with an alert, and act is not called again", func(t *testing.T) {
			s := open(t, 1)
			s.parcel(1, "1 High St", true)
			s.r.crash = true
			s.at(0, "bookCourier")
			s.r.crash = false
			s.exec("update parcel set address = '' where id = $1", id(1)) // prepare would decline
			cause := "the worker stopped between the claim and the record: act may have been called"
			s.want("inside the lease", s.at(1.9, "bookCourier"), Outcome_Idle)
			s.want("the lease ends", s.at(2, "bookCourier"), Outcome_Exhausted)
			s.want("row", s.row(1), "attempts 1 failed next +0 Failure_Exhausted ("+cause+")")
			s.want("calls", s.calls, []string{id(1)})
			if len(s.alerts) != 1 {
				t.Fatalf("alerts: got %d, want 1", len(s.alerts))
			}
			s.want("cause", s.alerts[0].Cause, cause)
		}},
		{"the process dies after act at the row's last attempt, and the transaction that fails it is refused at its commit: the row is failed as exhausted in one of its own, not as not made", func(t *testing.T) {
			e, refused := bookCourier(1), false
			failed := e.Failed
			e.Failed = func(t kogo.Tx, v env, row dispatch, why Failure) rt.Unit {
				if !refused { // the first transaction's alone
					refused = true
					kogo.Tx_Execute(t, "update parcel_dispatch set tracking = 'no depot' where id = $1", row.Id)
				}
				return failed(t, v, row, why)
			}
			s := open(t, 1, e.Queue())
			s.exec("insert into depot values ('T-1'); alter table parcel_dispatch add foreign key (tracking) references depot deferrable initially deferred")
			s.parcel(1, "1 High St", true)
			s.r.crash = true
			s.at(0, "bookCourier")
			s.r.crash = false
			s.want("the lease ends", s.at(2, "bookCourier"), Outcome_Exhausted)
			row, _, _ := strings.Cut(s.row(1), ": ERROR")
			s.want("row", row, "attempts 1 failed next +0 Failure_Exhausted ("+stopped+", and the transaction that fails it failed")
			s.want("calls", s.calls, []string{id(1)})
			s.want("alerts", len(s.alerts), 1)
		}},
		{"an unlimited queue's row is offered again after each death, however long the worker was gone: after deaths at 0 h and 19 h it is served at 60 h, act called three times, with no alert", func(t *testing.T) {
			s := open(t, 0)
			s.parcel(1, "1 High St", true)
			s.r.crash = true
			s.at(0, "bookCourier")
			s.at(19*60, "bookCourier")
			s.r.crash = false
			s.want("after the second death", s.at(60*60, "bookCourier"), Outcome_Done)
			s.want("calls", s.calls, []string{id(1), id(1), id(1)})
			s.want("alerts", len(s.alerts), 0)
		}},
		{"a row past its not_after is never acted on, and stays neither done nor failed", func(t *testing.T) {
			s := open(t, 3)
			s.parcel(1, "1 High St", true)
			s.exec("update parcel_dispatch set not_after = $1", base.Add(time.Minute))
			s.want("before it", s.at(0.5, "bookCourier"), Outcome_Done)
			s.exec("update parcel_dispatch set done_at = null")
			s.want("at it", s.at(1, "bookCourier"), Outcome_Idle)
			s.want("row", s.row(1), "attempts 0 next +0 tracking T-1")
			s.want("calls", len(s.calls), 1)
		}},
		{"soonest: a row with a time in the queue's column goes before an older row with none", func(t *testing.T) {
			s := open(t, 3)
			s.parcel(1, "1 High St", true)
			s.parcel(2, "2 High St", true)
			s.exec("update parcel_dispatch set next_attempt_at = $2 where id = $1", id(1), base.Add(-time.Hour))
			s.exec("update parcel_dispatch set express_since = $2 where id = $1", id(2), base)
			s.at(0, "bookCourier")
			s.at(0, "bookCourier")
			s.want("calls", s.calls, []string{id(2), id(1)})
		}},
		{"rows due at one instant go by id, whatever order they were written in", func(t *testing.T) {
			s := open(t, 3)
			for _, n := range []int{3, 1, 2} {
				s.parcel(n, "1 High St", true)
			}
			s.exec("update parcel_dispatch set next_attempt_at = $1, tracking = 'x'", base) // rewritten, so the heap's order is not the ids'
			for range 3 {
				s.at(0, "bookCourier")
			}
			s.want("calls", s.calls, []string{id(1), id(2), id(3)})
		}},
		{"record deadlocks with another transaction: its transaction is run again, act is not, and the row is done", func(t *testing.T) {
			// Both share parcel and then each wants it alone, the other
			// first. Postgres refuses the second to ask at once, with no
			// deadlock_timeout to race, and hands the first the table as it
			// ends the second, so record's rerun waits for the other's commit.
			const share, alone = "lock table parcel in share mode", "lock table parcel in exclusive mode"
			s := open(t, 3)
			s.parcel(1, "1 High St", true)
			other, err := s.pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer other.Rollback(ctx)
			if _, err := other.Exec(ctx, share); err != nil {
				t.Fatal(err)
			}
			shared, done := make(chan struct{}), make(chan error, 1)
			go func() {
				<-shared
				_, err := other.Exec(ctx, alone)
				if err == nil {
					err = other.Commit(ctx)
				}
				done <- err
			}()
			e, pid, runs := bookCourier(3), other.Conn().PgConn().PID(), 0
			record := e.Record
			e.Record = func(t kogo.Tx, v env, row dispatch, tracking string) kogo.Either[string, rt.Unit] {
				kogo.Tx_Execute(t, share)
				if runs++; runs == 1 {
					close(shared)
					for waits := false; !waits; time.Sleep(5 * time.Millisecond) {
						if err := s.pool.QueryRow(ctx, "select cardinality(pg_blocking_pids($1)) > 0", int32(pid)).Scan(&waits); err != nil {
							panic(err)
						}
					}
				}
				kogo.Tx_Execute(t, alone)
				return record(t, v, row, tracking)
			}
			s.r.List.Queues = []Queue[env]{e.Queue()}
			s.want("outcome", s.at(0, "bookCourier"), Outcome_Done)
			s.want("the other transaction", <-done, nil)
			s.want("row", s.row(1), "attempts 0 done next +0 tracking T-1")
			s.want("calls", s.calls, []string{id(1)})
			s.want("reruns", s.reruns.String(), "40P01\n")
		}},
		{"a second worker that holds no lock takes a slow act's row when its lease ends: the first's record then writes nothing, alerts nobody and is logged", func(t *testing.T) {
			s := open(t, 3)
			s.parcel(1, "1 High St", true)
			slow, release, first := *s.r, make(chan struct{}), make(chan []Served)
			slow.Env.act = func(label) Act[string] { <-release; return Act_Success[string]{Result: "T-slow"} }
			go func() { first <- slow.Pass("bookCourier") }()
			for s.row(1) != "attempts 1 claimed next +0" {
				time.Sleep(5 * time.Millisecond)
			}
			s.want("inside the lease", s.at(1.9, "bookCourier"), Outcome_Idle)
			s.want("the second worker", s.at(2, "bookCourier"), Outcome_Done)
			close(release)
			s.want("the first worker", <-first, []Served{{Outcome: Outcome_Broken}})
			s.want("row", s.row(1), "attempts 0 done next +0 tracking T-1")
			s.want("calls", s.calls, []string{id(1), id(1)})
			s.want("logged", strings.Contains(s.logged.String(), "no longer this claim's"), true)
		}},
		{"a second worker takes a slow act's row when its lease ends and its act answers unknown: the row backs off unclaimed, and the first's record writes nothing", func(t *testing.T) {
			s := open(t, 3)
			s.parcel(1, "1 High St", true)
			slow, release, first := *s.r, make(chan struct{}), make(chan []Served)
			slow.Env.act = func(label) Act[string] { <-release; return Act_Success[string]{Result: "T-slow"} }
			go func() { first <- slow.Pass("bookCourier") }()
			for s.row(1) != "attempts 1 claimed next +0" {
				time.Sleep(5 * time.Millisecond)
			}
			s.answer = Act_Unknown{Why: "the courier did not answer"}
			s.want("the second worker", s.at(2, "bookCourier"), Outcome_Retry)
			close(release)
			s.want("the first worker", <-first, []Served{{Outcome: Outcome_Broken}})
			s.want("row", s.row(1), "attempts 2 next +4 (the courier did not answer)")
		}},
		{"a table whose claimed_at keeps whole seconds, with a clock that has nanoseconds: record finds the row still its claim's", func(t *testing.T) {
			s := open(t, 3)
			s.exec("alter table parcel_dispatch alter column claimed_at type timestamptz(0)")
			s.parcel(1, "1 High St", true)
			s.want("outcome", s.at(0.01, "bookCourier"), Outcome_Done)
			s.want("row", s.row(1), "attempts 0 done next +0 tracking T-1")
		}},
		{"the row is deleted while its act is out: the write was made, nothing records it, nobody is alerted, and it is logged", func(t *testing.T) {
			s := open(t, 3)
			s.parcel(1, "1 High St", true)
			s.r.Env.act = func(label) Act[string] {
				s.exec("delete from parcel_dispatch")
				return Act_Success[string]{Result: "T-1"}
			}
			s.want("outcome", s.at(0, "bookCourier"), Outcome_Broken)
			s.want("calls", s.calls, []string{id(1)})
			s.want("alerts", len(s.alerts), 0)
			s.want("logged", strings.Contains(s.logged.String(), "no longer this claim's"), true)
		}},
		{"the connection ends under prepare, and then under record: the database's failure and no step's, so the pass is broken and logged, nobody is alerted, and the row is left as it was, owed and then claimed", func(t *testing.T) {
			e, at := bookCourier(3), "prepare"
			prepare, record := e.Prepare, e.Record
			end := func(t kogo.Tx, step string) {
				if step == at {
					kogo.Tx_Execute(t, "select pg_terminate_backend(pg_backend_pid())")
				}
			}
			e.Prepare = func(t kogo.Tx, v env, row dispatch) kogo.Either[string, label] {
				end(t, "prepare")
				return prepare(t, v, row)
			}
			e.Record = func(t kogo.Tx, v env, row dispatch, tracking string) kogo.Either[string, rt.Unit] {
				end(t, "record")
				return record(t, v, row, tracking)
			}
			s := open(t, 3, e.Queue())
			s.parcel(1, "1 High St", true)
			s.want("under prepare", s.at(0, "bookCourier"), Outcome_Broken)
			s.want("row", s.row(1), "attempts 0 next +0")
			at = "record"
			s.want("under record", s.at(0, "bookCourier"), Outcome_Broken)
			s.want("row", s.row(1), "attempts 1 claimed next +0")
			s.want("alerts", len(s.alerts), 0)
			s.want("logged", s.logged.String(), "work: an effect's row could not be served\nwork: an effect's row could not be served\n")
		}},
		{"record's commit is refused, as by a deferred constraint: the row is failed in a transaction of its own as unrecorded, with an alert, after one call of act, at attempts 3 and at unlimited", func(t *testing.T) {
			for _, attempts := range []int{3, 0} {
				s := open(t, attempts)
				s.exec("alter table parcel_dispatch add foreign key (tracking) references depot deferrable initially deferred")
				s.parcel(1, "1 High St", true)
				s.want("outcome", s.at(0, "bookCourier"), Outcome_Unrecorded)
				row, _, _ := strings.Cut(s.row(1), ": ERROR")
				s.want("row", row, "attempts 1 failed next +0 Failure_Unrecorded (act answered Success, and the transaction that records it failed")
				s.want("after the lease", s.at(2, "bookCourier"), Outcome_Idle)
				s.want("calls", s.calls, []string{id(1)})
				s.want("alerts", len(s.alerts), 1)
			}
		}},
		{"prepare's transaction fails outside prepare's savepoint, as at a commit that a deferred constraint refuses: its row is failed in a transaction of its own as not made, with an alert, and the row behind it is served", func(t *testing.T) {
			e := bookCourier(3)
			prepare := e.Prepare
			e.Prepare = func(t kogo.Tx, v env, row dispatch) kogo.Either[string, label] {
				kogo.Tx_Execute(t, "update parcel_dispatch set tracking = 'no depot' where id = $1 and id = $2", row.Id, id(1))
				return prepare(t, v, row)
			}
			var read, given string // the runner's columns of the row last read, and of the one failed is handed
			e.Select = "select id, parcel_id, concat_ws(' ', failed, claimed_at is null, attempts) from parcel_dispatch"
			e.Read = func(scan kogo.Scan) (d dispatch) { scan(&d.Id, &d.ParcelId, &read); return d }
			var names []any // the row's, on a line that failed logs
			failed := e.Failed
			e.Failed = func(t kogo.Tx, v env, row dispatch, why Failure) rt.Unit {
				names, given = v.Courier.Log, read
				return failed(t, v, row, why)
			}
			s := open(t, 3, e.Queue())
			s.exec("insert into depot values ('T-1'); alter table parcel_dispatch add foreign key (tracking) references depot deferrable initially deferred")
			s.parcel(1, "1 High St", true)
			s.parcel(2, "2 High St", true)
			s.want("the first", s.at(0, "bookCourier"), Outcome_NotMade)
			row, _, _ := strings.Cut(s.row(1), ": ERROR")
			s.want("row", row, "attempts 1 failed next +0 Failure_NotMade (prepare's transaction failed")
			s.want("failed's names", names, []any{"queue", "bookCourier", "id", id(1)})
			s.want("failed's row, as it stands once failed: failed, unclaimed, attempts", given, "t t 1")
			s.want("the row behind it", s.at(0, "bookCourier"), Outcome_Done)
			s.want("calls", s.calls, []string{id(2)})
			s.want("alerts", len(s.alerts), 1)
		}},
		{"act answers in words Postgres will not store, bytes that are no UTF-8 and U+0000: not made, unknown and declined each end as themselves, with each such byte U+FFFD in last_error", func(t *testing.T) {
			s := open(t, 3)
			words, kept := "the courier said \xff\x00", "(the courier said \uFFFD\uFFFD)"
			for n, c := range []struct {
				answer Act[string]
				out    Outcome
				row    string
			}{
				{Act_NotMade{Why: words}, Outcome_NotMade, "attempts 1 failed next +0 Failure_NotMade "},
				{Act_Unknown{Why: words}, Outcome_Retry, "attempts 1 next +1 "},
				{Act_Declined{Why: "No.", Detail: words}, Outcome_Declined, "attempts 1 failed next +0 Failure_Declined "},
			} {
				s.parcel(n+1, "1 High St", true)
				s.answer = c.answer
				s.want("outcome", s.at(0, "bookCourier"), c.out)
				s.want("row", s.row(n+1), c.row+kept)
			}
			s.want("calls of act", len(s.calls), 3)
		}},
		{"a session's time limit ends the connection under prepare or under record, idle in transaction (25P03) or for the transaction (25P04): the step's, as a cancelled statement is, so the row is failed as not made or unrecorded, with an alert", func(t *testing.T) {
			for _, code := range []string{"25P03", "25P04"} {
				for _, c := range []struct {
					at, row string
					out     Outcome
					calls   int
				}{
					{"prepare", "attempts 1 failed next +0 Failure_NotMade (prepare's transaction failed", Outcome_NotMade, 0},
					{"record", "attempts 1 failed next +0 Failure_Unrecorded (act answered Success, and the transaction that records it failed", Outcome_Unrecorded, 1},
				} {
					e := bookCourier(3)
					prepare, record := e.Prepare, e.Record
					e.Prepare = func(t kogo.Tx, v env, row dispatch) kogo.Either[string, label] {
						if c.at == "prepare" {
							limit(t, code)
						}
						return prepare(t, v, row)
					}
					e.Record = func(t kogo.Tx, v env, row dispatch, tracking string) kogo.Either[string, rt.Unit] {
						if c.at == "record" {
							limit(t, code)
						}
						return record(t, v, row, tracking)
					}
					s := open(t, 3, e.Queue())
					s.parcel(1, "1 High St", true)
					s.want(code+" under "+c.at, s.at(0, "bookCourier"), c.out)
					row, _, _ := strings.Cut(s.row(1), ": FATAL")
					s.want("row", row, c.row)
					s.want("the code", strings.Contains(s.row(1), code), true)
					s.want("calls of act", len(s.calls), c.calls)
					s.want("alerts", len(s.alerts), 1)
				}
			}
		}},
		{"prepare's transaction fails outside prepare's savepoint, and another worker serves the row before the transaction that would fail it: that transaction finds the row no longer as its claim found it, and leaves it as it is", func(t *testing.T) {
			for set, row := range map[string]string{ // what another worker's act came to
				"attempts = 1, next_attempt_at = next_attempt_at + interval '1 hour', last_error = 'not yet'": "attempts 1 next +60 (not yet)",
				"done_at = next_attempt_at": "attempts 0 done next +0",
				"failed = true":             "attempts 0 failed next +0",
			} {
				e, entered := bookCourier(3), 0
				prepare := e.Prepare
				e.Prepare = func(t kogo.Tx, v env, row dispatch) kogo.Either[string, label] {
					kogo.Tx_Execute(t, "update parcel_dispatch set tracking = 'no depot' where id = $1", row.Id)
					return prepare(t, v, row)
				}
				var s *stage
				e.Enter = func(kogo.Tx, env, string) rt.Unit {
					if entered++; entered == 2 {
						s.exec("update parcel_dispatch set "+set+" where id = $1", id(1))
					}
					return rt.Unit{}
				}
				s = open(t, 3, e.Queue())
				s.exec("insert into depot values ('T-1'); alter table parcel_dispatch add foreign key (tracking) references depot deferrable initially deferred")
				s.parcel(1, "1 High St", true)
				s.want("outcome", s.at(0, "bookCourier"), Outcome_Broken)
				s.want("row", s.row(1), row)
				s.want("alerts", len(s.alerts), 0)
				s.want("logged", s.logged.String(), "work: an effect's transaction failed outside its step, and its row is left as it is: another worker has served it since\n")
			}
		}},
		{"a row its reader refuses: it is failed as not made, act is never called, its alert holds the columns of its data class as Postgres writes them and no other, and the row behind it is served", func(t *testing.T) {
			s := tagged(t, 3)
			s.exec(unreadable, id(1))
			s.want("outcome", s.at(0, "bookCourier"), Outcome_NotMade)
			row := s.row(1)
			s.want("row "+row, strings.HasPrefix(row, "attempts 1 failed next +0 (prepare's transaction failed: column t "), true)
			if len(s.alerts) != 1 {
				t.Fatalf("alerts: got %d, want 1", len(s.alerts))
			}
			s.want("the alert's row", s.alerts[0].Row, "("+id(1)+","+id(1)+`,"{a,NULL}")`)
			s.want("the row behind it", s.at(0, "bookCourier"), Outcome_Done)
			s.want("calls", s.calls, []string{id(2)})
		}},
		{"a row made one its reader refuses while its act is out, or while a dead worker's last claim is: it is failed as unrecorded, or as exhausted, with an alert, act is called once, and the row behind it is served", func(t *testing.T) {
			for _, died := range []bool{false, true} {
				s := tagged(t, 1)
				s.r.Env.act = func(label) Act[string] {
					s.exec(unreadable, id(1))
					return Act_Success[string]{Result: "T-1"}
				}
				out, minutes := Outcome_Unrecorded, 0.0
				if s.r.crash = died; died {
					s.at(0, "bookCourier")
					s.r.crash, out, minutes = false, Outcome_Exhausted, 2
				}
				s.want("outcome", s.at(minutes, "bookCourier"), out)
				s.want("row "+s.row(1), strings.Contains(s.row(1), " failed next +0 ("), true)
				s.want("alerts", len(s.alerts), 1)
				s.want("the row behind it", s.at(minutes, "bookCourier"), Outcome_Done)
				s.want("past the lease", s.at(60, "bookCourier"), Outcome_Idle)
				s.want("calls", s.calls, []string{id(1), id(2)})
			}
		}},
		{"two rows of one id, which the checker lets no table have: both are failed, with one alert, and the row behind them is served", func(t *testing.T) {
			s := open(t, 3)
			s.exec("alter table parcel_dispatch drop constraint parcel_dispatch_pkey")
			s.parcel(1, "1 High St", true)
			s.exec("insert into parcel_dispatch (id, next_attempt_at, parcel_id) values ($1, $2, $1)", id(1), base)
			s.parcel(2, "2 High St", true)
			s.want("outcome", s.at(0, "bookCourier"), Outcome_NotMade)
			s.want("alerts", len(s.alerts), 1)
			s.want("the row behind them", s.at(0, "bookCourier"), Outcome_Done)
			s.want("no more", s.at(60, "bookCourier"), Outcome_Idle)
			s.want("calls", s.calls, []string{id(2)})
		}},
		{"a row its row names is locked past the time limit, a session's or a statement's, while its act is out: the row is failed as unrecorded with an alert, and act is called once", func(t *testing.T) {
			for _, limit := range []string{"transaction_timeout", "statement_timeout"} {
				t.Run(limit, func(t *testing.T) {
					s := open(t, 3)
					s.r.Db = kogo.NewDb(ctx, s.second(4, limit, "300"))
					s.parcel(1, "1 High St", true)
					free := func() {}
					s.r.Env.act = func(label) Act[string] { free = s.lockParcel(); return Act_Success[string]{Result: "T-1"} }
					s.want("outcome", s.at(0, "bookCourier"), Outcome_Unrecorded)
					free()
					s.want("row "+s.row(1), strings.HasPrefix(s.row(1), "attempts 1 failed next +0 (") && strings.Contains(s.row(1), "act answered Success"), true)
					s.want("alerts", len(s.alerts), 1)
					s.want("past the lease", s.at(60, "bookCourier"), Outcome_Idle)
					s.want("calls", s.calls, []string{id(1)})
				})
			}
		}},
		{"a row its row names is locked past the time limit while the row is claimed: the claim, prepare's refusal and its panic each wait on nothing, and end as they do with no lock", func(t *testing.T) {
			for address, want := range map[string]string{
				"1 High St": "Retry attempts 1 next +1 (no answer)",
				"":          "Declined attempts 1 failed next +0 (The parcel has no address.)",
				"-1 High":   "NotMade attempts 1 failed next +0 (prepare panicked: a parcel weighs less than nothing)",
			} {
				t.Run(want, func(t *testing.T) {
					e := bookCourier(3)
					e.Failed = nil // which writes the row again
					s := open(t, 3, e.Queue())
					s.r.Db = kogo.NewDb(ctx, s.second(4, "statement_timeout", "300"))
					s.parcel(1, address, true)
					s.answer = Act_NotYet{Why: "no answer"}
					free := s.lockParcel()
					out := s.at(0, "bookCourier")
					free()
					s.want("the pass", fmt.Sprint(out, " ", s.row(1)), want)
				})
			}
		}},
		{"act gives what is no Act, nil or another value: the row is failed as unrecorded, with an alert, after one call of act", func(t *testing.T) {
			s := open(t, 3)
			for n, answer := range []Act[string]{nil, "booked"} {
				s.parcel(n+1, "1 High St", true)
				s.answer = answer
				s.want("outcome", s.at(0, "bookCourier"), Outcome_Unrecorded)
				row, _, _ := strings.Cut(s.row(n+1), ", and the")
				s.want("row", row, "attempts 1 failed next +0 Failure_Unrecorded (act answered "+fmt.Sprintf("%T", answer))
			}
			s.want("calls of act", len(s.calls), 2)
			s.want("alerts", len(s.alerts), 2)
		}},
		{"over or enter panics: there is no row to fail, so the pass is broken, logged, and nobody is alerted", func(t *testing.T) {
			e := bookCourier(3)
			e.Over = func(kogo.Tx, env) kogo.List[string] { panic("over has a bug") }
			e.Enter = func(kogo.Tx, env, string) rt.Unit { return rt.Unit{} }
			s := open(t, 3, e.Queue())
			s.parcel(1, "1 High St", true)
			s.want("over", s.pass("bookCourier"), []Outcome{Outcome_Broken})
			e.Over = func(kogo.Tx, env) kogo.List[string] { return kogo.List[string]{"north"} }
			e.Enter = func(kogo.Tx, env, string) rt.Unit { panic("enter has a bug") }
			s.r.List.Queues = []Queue[env]{e.Queue()}
			s.want("enter", s.pass("bookCourier"), []Outcome{Outcome_Broken})
			s.want("row", s.row(1), "attempts 0 next +0")
			s.want("alerts", len(s.alerts), 0)
			s.want("logged", s.logged.String(), "work: over panicked\nwork: an effect's row could not be served\n")
			s.want("causes", s.panics.String(), "over has a bug\nenter has a bug\n")
		}},
	})
}

// A reset offers its one row again, whatever its id holds, in a session
// that reads a backslash either way: with standard_conforming_strings
// off, a backslash escapes the quote after it.
func TestResetOfAnIdWithABackslash(t *testing.T) {
	s := open(t, 3)
	s.exec("create table note (id text primary key, failed boolean not null, attempts integer, claimed_at timestamptz, last_error text)")
	id := `x\'; delete from note; --`
	for _, setting := range []string{"on", "off"} {
		s.exec("delete from note")
		s.exec("insert into note (id, failed) values ($1, true), ('other', true)", id)
		conn, err := s.second(1, "standard_conforming_strings", setting).Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, err = conn.Conn().PgConn().Exec(ctx, Reset("note", id)).ReadAll() // as psql sends a pasted line
		conn.Release()
		var reset, rows int
		if e := s.pool.QueryRow(ctx, "select count(*) filter (where not failed and id = $1), count(*) from note", id).Scan(&reset, &rows); err != nil || e != nil || reset != 1 || rows != 2 {
			t.Errorf("with the setting %s: %v, %v, %d reset of %d rows, want 1 of 2", setting, err, e, reset, rows)
		}
	}
	if got := Reset("note", "o'7"); !strings.HasSuffix(got, " where id = 'o''7' and failed") {
		t.Errorf("an id with no backslash is reset by %s", got)
	}
}

// The runner's cases for a job.
func TestJob(t *testing.T) {
	cases(t, []rule{
		{"run commits: the parcel is queued with its dispatch, and next finds no more", func(t *testing.T) {
			s := open(t, 3)
			s.parcel(1, "1 High St", false)
			s.want("outcome", s.at(0, "queueParcel"), Outcome_Done)
			s.want("row", s.row(1), "attempts 0 next +0")
			s.want("again", s.at(0, "queueParcel"), Outcome_Idle)
		}},
		{"run panics: its writes are rolled back, failed marks the row in a transaction of its own, ops are alerted with the row, and next no longer finds it", func(t *testing.T) {
			s := open(t, 3)
			s.parcel(1, "nowhere", false)
			s.want("outcome", s.at(0, "queueParcel"), Outcome_Failed)
			var status string
			var dispatches int
			s.pool.QueryRow(ctx, "select status, (select count(*) from parcel_dispatch) from parcel").Scan(&status, &dispatches)
			s.want("status", status, "failed")
			s.want("dispatches", dispatches, 0)
			s.want("alerts", len(s.alerts), 1)
			s.want("alert", fmt.Sprint(s.alerts[0].Queue, " ", s.alerts[0].Table, " ", s.alerts[0].Row, " ", s.alerts[0].Cause), "queueParcel <nil> "+id(1)+" no depot serves nowhere")
			s.want("again", s.at(0, "queueParcel"), Outcome_Idle)
		}},
		{"run panics and failed panics too: the row is still owed, the pass is broken and logged, and nobody is alerted", func(t *testing.T) {
			j := queueParcel(base)
			j.Failed = func(kogo.Tx, env, kogo.Uuid, string) rt.Unit { panic("failed has a bug") }
			s := open(t, 3, j.Queue())
			s.parcel(1, "nowhere", false)
			s.want("outcome", s.at(0, "queueParcel"), Outcome_Broken)
			var status string
			s.pool.QueryRow(ctx, "select status from parcel").Scan(&status)
			s.want("status", status, "new")
			s.want("alerts", len(s.alerts), 0)
		}},
		{"run panics for a row with no text, a Char that is half of an emoji or a handle: the row is failed and told as any other, the alert and the log saying why there is no text", func(t *testing.T) {
			textless(t, rt.Char(0xD83D), "the row has no text: half of a surrogate pair, U+D83D")
			textless(t, kogo.Db{}, "the row has no text: a Db has no text")
		}},
		{"a job whose next takes a SerializableTx runs at SERIALIZABLE, and its failed too", func(t *testing.T) {
			j, levels := queueParcel(base), []string{}
			j.Serializable = true
			run, failed := j.Run, j.Failed
			j.Run = func(t kogo.Tx, e env, id kogo.Uuid) rt.Unit {
				levels = append(levels, kogo.Tx_QuerySingle(t, "show transaction_isolation", text))
				return run(t, e, id)
			}
			j.Failed = func(t kogo.Tx, e env, id kogo.Uuid, why string) rt.Unit {
				levels = append(levels, kogo.Tx_QuerySingle(t, "show transaction_isolation", text))
				return failed(t, e, id, why)
			}
			s := open(t, 3, j.Queue())
			s.parcel(1, "nowhere", false)
			s.want("outcome", s.at(0, "queueParcel"), Outcome_Failed)
			s.want("levels", levels, []string{"serializable", "serializable"})
		}},
		{"the connection ends under run: the database's failure and not run's, so no failed runs, nobody is alerted, and the row is left owed and served again", func(t *testing.T) {
			j, ended := queueParcel(base), false
			queue := j.Run
			j.Run = func(t kogo.Tx, e env, id kogo.Uuid) rt.Unit {
				if queue(t, e, id); !ended {
					ended = true
					kogo.Tx_Execute(t, "select pg_terminate_backend(pg_backend_pid())")
				}
				return rt.Unit{}
			}
			s := open(t, 3, j.Queue())
			s.parcel(1, "1 High St", false)
			s.want("outcome", s.at(0, "queueParcel"), Outcome_Broken)
			var status string
			s.pool.QueryRow(ctx, "select status from parcel").Scan(&status)
			s.want("status", status, "new")
			s.want("alerts", len(s.alerts), 0)
			s.want("served again", s.at(0, "queueParcel"), Outcome_Done)
		}},
		{"run's commit is made and its answer lost with the connection: no failed runs and nobody is alerted, and the row, queued with its dispatch, is no longer what next finds", func(t *testing.T) {
			s := open(t, 3)
			s.parcel(1, "1 High St", false)
			s.r.Db = kogo.NewDb(ctx, s.lossy())
			s.want("outcome", s.at(0, "queueParcel"), Outcome_Broken)
			var status string
			var dispatches int
			s.pool.QueryRow(ctx, "select status, (select count(*) from parcel_dispatch) from parcel").Scan(&status, &dispatches)
			s.want("status", status, "queued")
			s.want("dispatches", dispatches, 1)
			s.want("alerts", len(s.alerts), 0)
			s.want("again", s.at(0, "queueParcel"), Outcome_Idle)
		}},
		{"a session's time limit ends the connection under run, idle in transaction (25P03) or for the transaction (25P04): run's, as a cancelled statement is, so failed runs and the row's alert is sent", func(t *testing.T) {
			for _, code := range []string{"25P03", "25P04"} {
				j := queueParcel(base)
				queue := j.Run
				j.Run = func(t kogo.Tx, e env, id kogo.Uuid) rt.Unit {
					limit(t, code)
					return queue(t, e, id)
				}
				s := open(t, 3, j.Queue())
				s.parcel(1, "1 High St", false)
				s.want(code, s.at(0, "queueParcel"), Outcome_Failed)
				var status string
				s.pool.QueryRow(ctx, "select status from parcel").Scan(&status)
				s.want("status", status, "failed")
				s.want("alerts", len(s.alerts), 1)
				s.want("the code", strings.Contains(s.alerts[0].Cause, code), true)
			}
		}},
		{"next panics: there is no row to fail, so nothing is marked and nobody is alerted", func(t *testing.T) {
			j := queueParcel(base)
			j.Next = func(kogo.Tx, env) *kogo.Uuid { panic("next has a bug") }
			s := open(t, 3, j.Queue())
			s.parcel(1, "1 High St", false)
			s.want("outcome", s.at(0, "queueParcel"), Outcome_Broken)
			s.want("alerts", len(s.alerts), 0)
		}},
	})
}

// textless serves a job whose row is what, which has no text, where
// its run panics and its failed does too, and then where its run alone
// does.
func textless[Row any](t *testing.T, what Row, says string) {
	t.Helper()
	j, broken := queueParcel(base), false
	s := open(t, 3, Job[env, string, Row]{
		Name: j.Name,
		Next: func(t kogo.Tx, e env) *Row {
			if j.Next(t, e) == nil {
				return nil
			}
			return &what
		},
		Run: func(kogo.Tx, env, Row) rt.Unit { panic("no depot serves nowhere") },
		Failed: func(t kogo.Tx, e env, _ Row, why string) rt.Unit {
			if broken {
				panic("failed has a bug")
			}
			return j.Failed(t, e, *j.Next(t, e), why)
		},
	}.Queue())
	var log strings.Builder
	s.r.Log = slog.New(slog.NewTextHandler(&log, nil))
	s.parcel(1, "nowhere", false)
	broken = true
	s.want("outcome where failed panics too", s.at(0, j.Name), Outcome_Broken)
	broken = false
	s.want("outcome", s.at(0, j.Name), Outcome_Failed)
	s.want("alerts", len(s.alerts), 1)
	s.want("the alert's row: "+s.alerts[0].Row, strings.HasPrefix(s.alerts[0].Row, says), true)
	s.want("its cause", s.alerts[0].Cause, "no depot serves nowhere")
	s.want("the log lines that say why", strings.Count(log.String(), says), 3)
	s.want("again", s.at(0, j.Name), Outcome_Idle)
}

// The cases of a queue's loop, which Run serves it by.
func TestLoop(t *testing.T) {
	cases(t, []rule{
		{"two runners on one queue: the second waits on the queue's lock while the first's act is out, past the lease, so act is called once", func(t *testing.T) {
			s := open(t, 3, bookCourier(3).Queue())
			s.parcel(1, "1 High St", true)
			out, release := make(chan struct{}), make(chan struct{})
			first := *s.r
			first.Env.act = func(label) Act[string] { close(out); <-release; return Act_Success[string]{Result: "T-first"} }
			stopFirst, waitFirst := run(&first)
			<-out
			second := *s.r
			second.Env.Clock = clock(base.Add(Lease)) // the first's lease has ended
			stopSecond, waitSecond := run(&second)
			time.Sleep(300 * time.Millisecond) // time enough for the second to claim, had it not waited
			s.r.Env.mu.Lock()
			s.want("calls of act while the first's is out", len(s.calls), 1)
			s.r.Env.mu.Unlock()
			close(release)
			for !strings.Contains(s.row(1), "done") {
				time.Sleep(5 * time.Millisecond)
			}
			stopFirst()
			waitFirst()
			time.Sleep(100 * time.Millisecond) // the second now holds the lock, and finds nothing owed
			stopSecond()
			waitSecond()
			s.want("row", s.row(1), "attempts 0 done next +0 tracking T-first")
			s.want("calls", s.calls, []string{id(1)})
		}},
		{"a job whose failed does not stop its next: the loop waits after each failed row, as when idle, and alerts once a wait", func(t *testing.T) {
			j := queueParcel(base)
			j.Failed = func(kogo.Tx, env, kogo.Uuid, string) rt.Unit { return rt.Unit{} }
			s := open(t, 3, j.Queue())
			s.parcel(1, "nowhere", false)
			ctx, stop := context.WithTimeout(ctx, 20*time.Second)
			defer stop()
			var waits []time.Duration
			s.r.Wait = func(_ context.Context, d time.Duration) {
				if waits = append(waits, d); len(waits) == 3 {
					stop()
				}
			}
			s.r.Env.alert = func() kogo.Either[string, rt.Unit] {
				if len(s.sent) == 50 { // the loop turns without waiting: stop it
					stop()
				}
				return kogo.Either_Right[rt.Unit]{}
			}
			s.r.Run(ctx)
			s.want("waits", waits, []time.Duration{10 * time.Millisecond, 20 * time.Millisecond, 40 * time.Millisecond})
			s.want("alerts sent", len(s.sent), 3)
		}},
		{"the loop sends each alert once the row's transaction has committed; an alert that answers a failure, or panics, is logged and the loop goes on", func(t *testing.T) {
			s := open(t, 3, bookCourier(3).Queue())
			for n := 1; n <= 3; n++ {
				s.parcel(n, "1 High St", true)
			}
			s.answer = Act_NotMade{Why: "the courier's site is closed"}
			sent := 0
			s.r.Env.alert = func() kogo.Either[string, rt.Unit] {
				var failed int
				s.pool.QueryRow(ctx, "select count(*) from parcel_dispatch where failed").Scan(&failed)
				if sent++; failed != sent {
					t.Errorf("alert %d is sent with %d rows failed", sent, failed)
				}
				if sent == 2 {
					panic("no operators")
				}
				return kogo.Either_Left[string]{Value: "the mail server is down"}
			}
			stop, wait := run(s.r)
			for s.row(3)[:17] != "attempts 1 failed" {
				time.Sleep(5 * time.Millisecond)
			}
			stop()
			wait()
			s.want("sent", len(s.sent), 3)
			s.want("logged", s.logged.String(), "work: the alert failed\nwork: the alert panicked\nwork: the alert failed\n")
		}},
		{"a queue whose pass was broken waits 10 seconds before its next, each time, but not where another value of its over was busy", func(t *testing.T) {
			j := queueParcel(base)
			j.Next = func(kogo.Tx, env) *kogo.Uuid { panic("next has a bug") }
			s := open(t, 3, j.Queue())
			ctx, stop := context.WithCancel(ctx)
			var waits []time.Duration
			s.r.Wait = func(_ context.Context, d time.Duration) {
				if waits = append(waits, d); len(waits) == 2 {
					stop()
				}
			}
			s.r.Run(ctx)
			s.want("waits", waits, []time.Duration{10 * time.Second, 10 * time.Second})

			e := bookCourier(3)
			e.Over = func(kogo.Tx, env) kogo.List[string] { return kogo.List[string]{"north", "south"} }
			e.Enter = func(_ kogo.Tx, _ env, depot string) rt.Unit {
				if depot == "north" {
					panic("north has a bug")
				}
				return rt.Unit{}
			}
			s = open(t, 3, e.Queue())
			for n := 1; n <= 3; n++ {
				s.parcel(n, "1 High St", true)
			}
			ctx, stop = context.WithCancel(context.Background())
			waits = nil
			s.r.Wait = func(_ context.Context, d time.Duration) {
				if waits = append(waits, d); len(waits) == 2 {
					stop()
				}
			}
			s.r.Run(ctx)
			s.want("south's parcels booked before a wait", len(s.calls), 3)
			s.want("waits once south is idle", waits, []time.Duration{10 * time.Second, 10 * time.Second})
		}},
		{"Run, stopped while an act is out, lets the row in flight reach its record before it returns, though its Db is on the context that the stop cancels", func(t *testing.T) {
			s := open(t, 3, bookCourier(3).Queue())
			s.parcel(1, "1 High St", true)
			out, release := make(chan struct{}), make(chan struct{})
			s.r.Env.act = func(label) Act[string] { close(out); <-release; return Act_Success[string]{Result: "T-1"} }
			ctx, stop := context.WithCancel(ctx)
			s.r.Db = kogo.NewDb(ctx, s.pool)
			returned := make(chan struct{})
			go func() { s.r.Run(ctx); close(returned) }()
			<-out
			stop()
			select {
			case <-returned:
				t.Fatal("Run returned while an act was out")
			case <-time.After(100 * time.Millisecond):
			}
			close(release)
			<-returned
			s.want("row", s.row(1), "attempts 0 done next +0 tracking T-1")
		}},
		{"the session that holds a queue's lock ends, as at the database's restart: its runner takes the lock again before it serves a row, so that with a second runner the queue's runs are still one at a time; and a wait for the lock past the statement and lock timeouts is no error", func(t *testing.T) {
			j, now, most := queueParcel(base), 0, 0 // the runs in flight, and the most there were at once
			var mu sync.Mutex
			queue := j.Run
			j.Run = func(t kogo.Tx, e env, id kogo.Uuid) rt.Unit {
				mu.Lock()
				now++
				most = max(most, now)
				mu.Unlock()
				time.Sleep(100 * time.Millisecond)
				mu.Lock()
				now--
				mu.Unlock()
				return queue(t, e, id)
			}
			s := open(t, 3, j.Queue())
			// The sessions of this test alone, by a name of its own.
			name := fmt.Sprintf("lock lost %d", os.Getpid())
			s.r.Db = s.lockLimits("application_name", name, "statement_timeout", "200", "lock_timeout", "200")
			locks := `select count(*) filter (where l.granted) + 10 * count(*) filter (where not l.granted)
				from pg_locks l join pg_stat_activity a using (pid) where l.locktype = 'advisory' and a.application_name = $1`
			second := *s.r
			stopFirst, waitFirst := run(s.r)
			s.until("the first holds the lock", locks, 1, name)
			stopSecond, waitSecond := run(&second)
			s.until("the second waits on it", locks, 11, name)
			time.Sleep(300 * time.Millisecond) // past the statement and lock timeouts
			// Until that session has gone, the locks read as they did before it
			// ends, and the first may still serve: so wait for its end.
			s.exec(`select pg_terminate_backend(l.pid, 60000) from pg_locks l join pg_stat_activity a using (pid)
				where l.locktype = 'advisory' and l.granted and a.application_name = $1`, name)
			s.until("the second holds the lock, and the first waits on it", locks, 11, name)
			for n := 1; n <= 8; n++ {
				s.parcel(n, "1 High St", false)
			}
			s.until("every parcel is queued", "select count(*) from parcel where status = 'new'", 0)
			stopFirst()
			stopSecond()
			waitFirst()
			waitSecond()
			s.want("the most runs at once", most, 1)
			s.want("logged", s.logged.String(), "work: the queue's lock ended with its session, and is taken again before a row is served\n")
		}},
		{"a second runner's wait for a queue's lock past the session's transaction_timeout is no error", func(t *testing.T) {
			s := open(t, 3, queueParcel(base).Queue())
			s.r.Db = s.lockLimits("transaction_timeout", "200")
			second := *s.r
			stopFirst, waitFirst := run(s.r)
			stopSecond, waitSecond := run(&second)
			time.Sleep(600 * time.Millisecond)
			stopFirst()
			stopSecond()
			waitFirst()
			waitSecond()
			s.want("logged", s.logged.String(), "")
		}},
		{"the session that holds a queue's lock stops answering, and neither end is told: the runner logs it in some seconds and serves nothing until Postgres ends that session, which it is asked to do in about half a minute, and the queue is then served again", func(t *testing.T) {
			type line struct {
				server  net.Conn
				start   string // what the session asked for
				stalled atomic.Bool
			}
			locks := make(chan *line, 9)
			s := open(t, 3, bookCourier(3).Queue())
			s.r.Db = kogo.NewDb(ctx, s.proxied(4, func(client, server net.Conn) {
				l := &line{server: server}
				carry := func(from, to net.Conn) {
					buf := make([]byte, 1<<16)
					for {
						n, err := from.Read(buf)
						if l.stalled.Load() {
							return
						} else if err != nil {
							to.Close()
							return
						}
						if bytes.Contains(buf[:n], []byte("idle_session_timeout")) { // Hold's alone
							l.start = string(buf[:n])
							locks <- l
						}
						to.Write(buf[:n])
					}
				}
				go carry(server, client)
				carry(client, server)
			}))
			next := func(what string) *line {
				t.Helper()
				select {
				case l := <-locks:
					return l
				case <-time.After(10 * time.Second):
					t.Fatalf("%s: no session for the lock in 10 seconds", what)
					return nil
				}
			}
			served := "select count(done_at) from parcel_dispatch"
			s.parcel(1, "1 High St", true)
			stop, wait := run(s.r)
			defer stop()
			first := next("at the start")
			defer first.server.Close() // or a failure here leaves the lock held for the tests after
			s.until("before the stall", served, 1)
			for _, setting := range []string{"tcp_keepalives_idle\x0010", "tcp_keepalives_interval\x005", "tcp_user_timeout\x0030000"} {
				s.want(fmt.Sprintf("the lock's session sets %q", setting), strings.Contains(first.start, setting+"\x00"), true)
			}
			first.stalled.Store(true)
			next("once the first gives no answer")
			s.exec("update parcel_dispatch set done_at = null, tracking = null")
			time.Sleep(300 * time.Millisecond)
			s.want("while Postgres keeps the first session", s.row(1), "attempts 0 next +0")
			first.server.Close() // as Postgres's own end of it
			s.until("once that has ended", served, 1)
			stop()
			wait()
			s.want("logged", s.logged.String(), "work: the queue's lock is in doubt, its session giving no answer in 5 seconds, and is taken again before a row is served\n")
		}},
		{"each queue is served in a loop of its own and holds at most one connection of the pool, and none while its act is out or its alert is sent: two queues are served through a pool of one, the job feeding the effect, and act is called once a parcel", func(t *testing.T) {
			s := open(t, 3)
			for n := 1; n <= 10; n++ {
				s.parcel(n, map[bool]string{true: "nowhere", false: "1 High St"}[n == 5], false)
			}
			one := s.second(1)
			s.r.Db = kogo.NewDb(ctx, one)
			s.r.Env.act = func(label) Act[string] {
				// The job's loop may hold the pool's one connection for a
				// moment; were it the effect's, it would be held until act
				// returns.
				waited, cancel := context.WithTimeout(ctx, 5*time.Second)
				defer cancel()
				if c, err := one.Acquire(waited); err != nil {
					t.Errorf("the pool's one connection is held while act is out: %v", err)
				} else {
					c.Release()
				}
				return Act_Success[string]{Result: "T-1"}
			}
			stop, wait := run(s.r)
			deadline := time.Now().Add(20 * time.Second)
			for booked := 0; booked < 9 && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
				s.pool.QueryRow(ctx, "select count(*) from parcel_dispatch where done_at is not null").Scan(&booked)
			}
			stop()
			wait()
			var booked int
			s.pool.QueryRow(ctx, "select count(*) from parcel_dispatch where done_at is not null").Scan(&booked)
			s.want("booked", booked, 9)
			s.want("alerts sent", len(s.sent), 1)
			calls := slices.Clone(s.calls)
			slices.Sort(calls)
			s.want("calls of act", len(calls), 9)
			s.want("each once", len(slices.Compact(calls)), 9)
		}},
	})
}

// With over, a queue names a function that gives the values to serve,
// and the runner enters each before it looks: one row a value in a
// pass, under row-level security that hides every other value's rows.
func TestOver(t *testing.T) {
	cases(t, []rule{
		{"with over, each value is entered in each of its row's transactions, and a pass serves one row a value", func(t *testing.T) {
			// over runs before any value is entered, so it reads a table with
			// no row-level security, as a tenant table is.
			depots := func(t kogo.Tx, e env) kogo.List[string] {
				return kogo.Tx_Query(t, "select distinct depot from parcel_depot order by depot", text)
			}
			enter := func(t kogo.Tx, e env, depot string) rt.Unit {
				kogo.Tx_Execute(t, "select set_config('depot.name', $1, true)", depot)
				return rt.Unit{}
			}
			e, j := bookCourier(3), queueParcel(base)
			e.Over, e.Enter, j.Over, j.Enter = depots, enter, depots, enter
			s := open(t, 3, e.Queue(), j.Queue())
			for n, depot := range []string{"north", "north", "north", "south", "west", "west", "south"} {
				s.parcel(n+1, map[bool]string{true: "nowhere", false: "1 High St"}[n == 6], false)
				s.exec("update parcel set depot = $2 where id = $1", id(n+1), depot)
			}
			s.exec(`create table parcel_depot as select id, depot from parcel;
				alter table parcel enable row level security; alter table parcel force row level security;
				create policy own on parcel using (depot = current_setting('depot.name', true));
				alter table parcel_dispatch enable row level security; alter table parcel_dispatch force row level security;
				create policy own on parcel_dispatch using
					((select depot from parcel_depot d where d.id = parcel_id) = current_setting('depot.name', true))`)
			var seen int
			s.pool.QueryRow(ctx, "select count(*) from parcel").Scan(&seen)
			s.want("parcels seen unbound", seen, 0)
			s.want("the job's first pass", s.pass("queueParcel"), []Outcome{Outcome_Done, Outcome_Done, Outcome_Done})
			// South's second parcel is one run panics on: failed is called
			// with south entered again, or under row-level security it would
			// mark no row and the parcel would fail on every pass.
			s.want("its second", s.pass("queueParcel"), []Outcome{Outcome_Done, Outcome_Failed, Outcome_Done})
			s.want("its third", s.pass("queueParcel"), []Outcome{Outcome_Done, Outcome_Idle, Outcome_Idle})
			s.want("alerts", len(s.alerts), 1)
			s.want("the effect's first pass", s.pass("bookCourier"), []Outcome{Outcome_Done, Outcome_Done, Outcome_Done})
			s.want("calls", s.calls, []string{id(1), id(4), id(5)})
			s.want("its second", s.pass("bookCourier"), []Outcome{Outcome_Done, Outcome_Idle, Outcome_Done})
			s.want("its third", s.pass("bookCourier"), []Outcome{Outcome_Done, Outcome_Idle, Outcome_Idle})
		}},
	})
}

// inTx gives s's runner a list whose alert writes a desk_note in the
// transaction that fails the row, and then runs fault there.
func (s *stage) inTx(fault func(t kogo.Tx) kogo.Either[string, rt.Unit]) {
	s.exec("create table desk_note (row_text text not null, parcel uuid references parcel deferrable initially deferred)")
	s.r.List = NewListInTx("depot", func(t kogo.Tx, e env, a Alert) kogo.Either[string, rt.Unit] {
		kogo.Tx_Execute(t, "insert into desk_note (row_text) values ($1)", a.Row)
		return fault(t)
	}, s.r.List.Queues...)
}

// desk gives how many of the parcel's rows are failed, its job's or its
// dispatch, and how many notes the desk has.
func (s *stage) desk() (line string) {
	s.t.Helper()
	if err := s.pool.QueryRow(ctx, `select (select count(*) from parcel where status = 'failed') + (select count(*) from parcel_dispatch where failed)
		|| ' failed, ' || (select count(*) from desk_note) || ' noted'`).Scan(&line); err != nil {
		s.t.Fatal(err)
	}
	return line
}

// An alert that takes a Tx is written by the transaction that fails
// the row, an effect's and a job's (spec/18-workers.md 18.4).
func TestAlertInTx(t *testing.T) {
	noted := func(kogo.Tx) kogo.Either[string, rt.Unit] { return kogo.Either_Right[rt.Unit]{} }
	each := func(t *testing.T, fault func(kogo.Tx) kogo.Either[string, rt.Unit], test func(t *testing.T, s *stage, queue string, out Outcome)) {
		for queue, out := range map[string]Outcome{"bookCourier": Outcome_NotMade, "queueParcel": Outcome_Failed} {
			t.Run(queue, func(t *testing.T) {
				q := bookCourier(3).Queue()
				if queue == "queueParcel" {
					q = queueParcel(base).Queue()
				}
				s := open(t, 3, q)
				s.answer = Act_NotMade{Why: "the courier's site is closed"}
				s.parcel(1, "nowhere", queue == "bookCourier")
				s.inTx(fault)
				test(t, s, queue, out)
			})
		}
	}
	cases(t, []rule{
		{"the runner dies once a row is failed and before its serving returns to the loop: the alert's row is there, and the next runner writes no second", func(t *testing.T) {
			each(t, noted, func(t *testing.T, s *stage, queue string, out Outcome) {
				var served Served
				s.r.each = func(serve func() Served) Served {
					served = serve()
					runtime.Goexit() // the loop's goroutine ends here, and Run with it
					return served
				}
				s.r.Run(ctx)
				s.want("outcome", served.Outcome, out)
				s.want("after the death", s.desk(), "1 failed, 1 noted")
				s.r.each = nil
				s.want("the next runner", s.pass(queue), []Outcome{Outcome_Idle})
				s.want("after it", s.desk(), "1 failed, 1 noted")
			})
		}},
		{"a fault in the alert undoes what the alert wrote and is logged, and the row stays failed", func(t *testing.T) {
			for _, f := range []struct {
				name, logged string
				fault        func(t kogo.Tx) kogo.Either[string, rt.Unit]
			}{
				{"a Left", "work: the alert failed\n", func(kogo.Tx) kogo.Either[string, rt.Unit] { return kogo.Either_Left[string]{Value: "no desk"} }},
				{"a panic", "work: the alert panicked\n", func(kogo.Tx) kogo.Either[string, rt.Unit] { panic("no desk") }},
				{"a statement refused", "work: the alert panicked\n", func(t kogo.Tx) kogo.Either[string, rt.Unit] {
					kogo.Tx_Execute(t, "insert into desk_note (row_text) values (null)")
					return noted(t)
				}},
				{"a constraint checked at the commit", "work: the alert panicked\n", func(t kogo.Tx) kogo.Either[string, rt.Unit] {
					kogo.Tx_Execute(t, "insert into desk_note values ('', $1)", id(9))
					return noted(t)
				}},
			} {
				t.Run(f.name, func(t *testing.T) {
					each(t, f.fault, func(t *testing.T, s *stage, queue string, out Outcome) {
						s.want("outcome", s.pass(queue), []Outcome{out})
						s.want("desk", s.desk(), "1 failed, 0 noted")
						s.want("logged", strings.HasSuffix(s.logged.String(), f.logged), true)
					})
				})
			}
		}},
		{"an alert that outlasts its session's time limit, at a statement or with none after it: the row is failed with no alert, which is logged and not called again, and the row behind it is served", func(t *testing.T) {
			for name, outlast := range map[string]func(t kogo.Tx) kogo.Either[string, rt.Unit]{
				"25P03": func(t kogo.Tx) kogo.Either[string, rt.Unit] { limit(t, "25P03"); return noted(t) },
				"25P04": func(t kogo.Tx) kogo.Either[string, rt.Unit] { limit(t, "25P04"); return noted(t) },
				"25P03, then a Left": func(t kogo.Tx) kogo.Either[string, rt.Unit] {
					kogo.Tx_Execute(t, "select set_config('idle_in_transaction_session_timeout', '100', true)")
					time.Sleep(300 * time.Millisecond)
					return kogo.Either_Left[string]{Value: "no desk"}
				},
			} {
				t.Run(name, func(t *testing.T) {
					told := 0
					each(t, func(t kogo.Tx) kogo.Either[string, rt.Unit] { told++; return outlast(t) }, func(t *testing.T, s *stage, queue string, out Outcome) {
						told = 0
						if queue == "bookCourier" {
							out = Outcome_Unrecorded // whatever act answered (18.4)
							defer func() {
								s.want("last_error keeps the cause", strings.Contains(s.row(1), "which ended the alert of: the courier's site is closed"), true)
							}()
						}
						s.parcel(2, "1 High St", queue == "bookCourier")
						s.want("outcome", s.pass(queue), []Outcome{out})
						s.want("desk", s.desk(), "1 failed, 0 noted")
						s.want("calls of the alert", told, 1)
						s.want("logged", strings.Contains(s.logged.String(), "work: the alert outlasted its session's time limit"), true)
						s.answer = Act_Success[string]{Result: "T-2"}
						s.want("the row behind it", s.pass(queue), []Outcome{Outcome_Done})
					})
				})
			}
		}},
		{"an effect's failed that outlasts its session's time limit, and a step before it or the alert after it that does too: the row is failed after one call of act, what outlasted the limit is called once, and the row behind it is served", func(t *testing.T) {
			idle := func(t kogo.Tx) {
				kogo.Tx_Execute(t, "select set_config('idle_in_transaction_session_timeout', '100', true)")
				time.Sleep(300 * time.Millisecond)
			}
			fine := func(kogo.Tx) {}
			// The limit is met in tx.atomically, whose raise is caught.
			inner := func(t kogo.Tx) {
				kogo.Either_fun(func(r kogo.Raise[string]) rt.Unit {
					return kogo.Tx_Atomically(t, func() rt.Unit { idle(t); kogo.Raise_Raise(r, "no desk"); return rt.Unit{} })
				})
			}
			calls := 0
			second := func(t kogo.Tx) {
				if calls++; calls == 2 {
					idle(t)
				}
			}
			for _, c := range []struct {
				name                  string
				record, failed, alert func(kogo.Tx)
				marks                 int    // calls of failed
				noted                 string // the desk
				row                   string // the row's text holds it
			}{
				{"failed, 25P03", fine, func(t kogo.Tx) { limit(t, "25P03") }, fine, 1, "1 failed, 1 noted", "which ended the queue's failed or recovery of: The parcel was withdrawn"},
				{"failed, 25P04", fine, func(t kogo.Tx) { limit(t, "25P04") }, fine, 1, "1 failed, 1 noted", "which ended the queue's failed or recovery of: The parcel was withdrawn"},
				{"failed, with no statement after", fine, func(t kogo.Tx) { idle(t); panic("no desk") }, fine, 1, "1 failed, 1 noted", "which ended the queue's failed or recovery of: The parcel was withdrawn"},
				{"record, with no statement after", idle, fine, fine, 1, "1 failed, 1 noted", "Failure_Unrecorded (act answered Success, and the transaction that records it failed: FATAL"},
				{"record, then failed", idle, idle, fine, 1, "1 failed, 1 noted", "which ended the queue's failed or recovery of: act answered Success"},
				{"record, then the alert", idle, fine, idle, 2, "1 failed, 0 noted", "which ended the alert of: act answered Success"},
				{"failed, then the alert", fine, idle, idle, 1, "1 failed, 0 noted", "which ended the queue's failed or recovery of: The parcel was withdrawn"},
				{"record, failed, then the alert", idle, idle, idle, 1, "1 failed, 0 noted", "which ended the queue's failed or recovery of: act answered Success"},
				{"the alert, then failed at its second call", fine, second, idle, 2, "1 failed, 0 noted", "which ended the queue's failed or recovery of: act answered Success"},
				{"record, in tx.atomically", inner, fine, fine, 1, "1 failed, 1 noted", "Failure_Unrecorded (act answered Success, and the transaction that records it failed: FATAL"},
				{"failed, in tx.atomically", fine, inner, fine, 1, "1 failed, 1 noted", "which ended the queue's failed or recovery of: The parcel was withdrawn"},
				{"the alert, in tx.atomically", fine, fine, inner, 2, "1 failed, 0 noted", "which ended the alert of: The parcel was withdrawn"},
			} {
				t.Run(c.name, func(t *testing.T) {
					e, marks, told := bookCourier(0), 0, 0
					record, failed := e.Record, e.Failed
					e.Record = func(t kogo.Tx, v env, row dispatch, tracking string) kogo.Either[string, rt.Unit] {
						if tracking == "withdrawn" {
							c.record(t)
							return kogo.Either_Left[string]{Value: "The parcel was withdrawn"}
						}
						return record(t, v, row, tracking)
					}
					e.Failed = func(t kogo.Tx, v env, row dispatch, why Failure) rt.Unit {
						marks++
						failed(t, v, row, why)
						c.failed(t)
						return rt.Unit{}
					}
					s := open(t, 0, e.Queue())
					s.inTx(func(t kogo.Tx) kogo.Either[string, rt.Unit] { told++; c.alert(t); return noted(t) })
					s.answer = Act_Success[string]{Result: "withdrawn"}
					s.parcel(1, "1 High St", true)
					s.parcel(2, "2 High St", true)
					s.want("outcome", s.at(0, "bookCourier"), Outcome_Unrecorded)
					s.want("desk", s.desk(), c.noted)
					s.want("row "+s.row(1), strings.Contains(s.row(1), c.row), true)
					s.want("calls of failed", marks, c.marks)
					s.want("calls of the alert", told, 1)
					s.answer = Act_Success[string]{Result: "T-2"}
					s.want("the row behind it", s.at(0, "bookCourier"), Outcome_Done)
					s.want("past the lease", s.at(60, "bookCourier"), Outcome_Idle)
					s.want("calls of act", s.calls, []string{id(1), id(2)})
				})
			}
		}},
		{"prepare gives a Left and failed outlasts its session's time limit: the row is failed as not made with an alert that names the Left, act is not called for it, and the row behind it is served", func(t *testing.T) {
			e := bookCourier(0)
			e.Failed = func(t kogo.Tx, v env, row dispatch, why Failure) rt.Unit { limit(t, "25P03"); return rt.Unit{} }
			s := open(t, 0, e.Queue())
			s.inTx(noted)
			s.parcel(1, "", true)
			s.parcel(2, "2 High St", true)
			s.want("outcome", s.at(0, "bookCourier"), Outcome_NotMade)
			s.want("desk", s.desk(), "1 failed, 1 noted")
			s.want("cause", strings.Contains(s.alerts[0].Cause, "which ended the queue's failed or recovery of: The parcel has no address."), true)
			s.want("the row behind it", s.at(0, "bookCourier"), Outcome_Done)
			s.want("past the lease", s.at(60, "bookCourier"), Outcome_Idle)
			s.want("calls of act", s.calls, []string{id(2)})
		}},
		{"an effect's failed whose write a deferred constraint refuses at the commit: the row is failed without it after one call of act, with its alert, one with a Tx and one with none, and the row behind it is served", func(t *testing.T) {
			for name, inTx := range map[string]bool{"with a Tx": true, "with none": false} {
				t.Run(name, func(t *testing.T) {
					e, marks := bookCourier(0), 0
					e.Failed = func(t kogo.Tx, v env, row dispatch, why Failure) rt.Unit {
						marks++
						kogo.Tx_Execute(t, "update parcel_dispatch set tracking = 'no depot' where id = $1", row.Id)
						return rt.Unit{}
					}
					s := open(t, 0, e.Queue())
					s.exec("insert into depot values ('T-2'); alter table parcel_dispatch add foreign key (tracking) references depot deferrable initially deferred")
					desk := "1 failed, 1 noted"
					if inTx {
						s.inTx(noted)
					} else {
						s.exec("create table desk_note ()")
						desk = "1 failed, 0 noted"
					}
					s.answer = Act_Success[string]{Result: "withdrawn"}
					s.parcel(1, "1 High St", true)
					s.parcel(2, "2 High St", true)
					s.want("outcome", s.at(0, "bookCourier"), Outcome_Unrecorded)
					s.want("desk", s.desk(), desk)
					s.want("alerts", len(s.alerts), 1)
					s.want("row "+s.row(1), strings.Contains(s.row(1), "so the queue's failed and recovery wrote nothing: ERROR"), true)
					s.want("calls of failed", marks, 2)
					s.answer = Act_Success[string]{Result: "T-2"}
					s.want("the row behind it", s.at(0, "bookCourier"), Outcome_Done)
					s.want("past the lease", s.at(60, "bookCourier"), Outcome_Idle)
					s.want("calls of act", s.calls, []string{id(1), id(2)})
				})
			}
		}},
		{"an effect's row whose failing meets the time limit at each savepoint, or fails at each enter, is failed again until nothing is left to drop, and no more", func(t *testing.T) {
			e, enters := bookCourier(0), 0
			s := open(t, 0, e.Queue())
			s.inTx(noted)
			s.parcel(1, "1 High St", true)
			cfg, stalls := s.pool.Config(), stall(-1)
			cfg.ConnConfig.Tracer = &stalls
			pool, err := pgxpool.NewWithConfig(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			s.r.Db = kogo.NewDb(ctx, pool)
			s.r.Env.act = func(label) Act[string] { stalls = 0; return s.answer }
			s.want("outcome", s.at(0, "bookCourier"), Outcome_Unrecorded)
			s.want("savepoints: record's, failed's and the alert's", int(stalls), 3)
			s.want("desk", s.desk(), "1 failed, 0 noted")

			e.Enter = func(kogo.Tx, env, string) rt.Unit {
				if enters++; enters > 1 && enters < 9 {
					panic("enter has a bug")
				}
				return rt.Unit{}
			}
			s = open(t, 0, e.Queue())
			s.parcel(1, "1 High St", true)
			s.want("outcome", s.at(0, "bookCourier"), Outcome_Broken)
			s.want("enters: the claim's, record's and two that fail the row", enters, 4)
		}},
		{"a job's run that catches a raise out of tx.atomically after its session's time limit passed there, and goes on: the row fails with its alert, and the row behind it is served", func(t *testing.T) {
			j := queueParcel(base)
			queue := j.Run
			j.Run = func(t kogo.Tx, e env, row kogo.Uuid) rt.Unit {
				if kogo.Tx_Exists(t, "select from parcel where id = $1 and address = 'late'", row) {
					kogo.Either_fun(func(r kogo.Raise[string]) rt.Unit {
						return kogo.Tx_Atomically(t, func() rt.Unit {
							kogo.Tx_Execute(t, "select set_config('idle_in_transaction_session_timeout', '100', true)")
							time.Sleep(300 * time.Millisecond)
							kogo.Raise_Raise(r, "no desk")
							return rt.Unit{}
						})
					})
				}
				return queue(t, e, row)
			}
			s := open(t, 3, j.Queue())
			s.inTx(noted)
			s.parcel(1, "late", false)
			s.parcel(2, "2 High St", false)
			s.want("outcome", s.at(0, "queueParcel"), Outcome_Failed)
			s.want("desk", s.desk(), "1 failed, 1 noted")
			s.want("the row behind it", s.at(0, "queueParcel"), Outcome_Done)
			s.want("no more", s.at(0, "queueParcel"), Outcome_Idle)
		}},
		{"a Left that has no text, as one that holds a handle, is logged as a panic, and the row stays failed: an alert with a Tx and one with none", func(t *testing.T) {
			each(t, noted, func(t *testing.T, s *stage, queue string, out Outcome) {
				s.r.List = NewListInTx("depot", func(kogo.Tx, env, Alert) kogo.Either[kogo.Db, rt.Unit] { return kogo.Either_Left[kogo.Db]{} }, s.r.List.Queues...)
				s.want("outcome", s.pass(queue), []Outcome{out})
				s.want("desk", s.desk(), "1 failed, 0 noted")
				s.r.List = NewList("depot", func(env, Alert) kogo.Either[kogo.Db, rt.Unit] { return kogo.Either_Left[kogo.Db]{} })
				s.r.tell(nil, &Alert{})
				s.want("logged", strings.Count(s.logged.String(), "work: the alert panicked\n"), 2)
			})
		}},
		{"a conflict in the alert runs the transaction again, and one row is written", func(t *testing.T) {
			var hit bool
			each(t, func(t kogo.Tx) kogo.Either[string, rt.Unit] {
				if hit = !hit; hit {
					kogo.Tx_Execute(t, "do $$ begin raise exception using errcode = '40001'; end $$")
				}
				return noted(t)
			}, func(t *testing.T, s *stage, queue string, out Outcome) {
				s.want("outcome", s.pass(queue), []Outcome{out})
				s.want("desk", s.desk(), "1 failed, 1 noted")
				s.want("run again", s.reruns.String(), "40001\n")
			})
		}},
	})
}

// limit has the session's time limit that code names end t's
// connection: idle in transaction (25P03) or for the transaction
// (25P04).
func limit(t kogo.Tx, code string) {
	if code == "25P03" {
		kogo.Tx_Execute(t, "select set_config('idle_in_transaction_session_timeout', '100', true)")
		time.Sleep(300 * time.Millisecond)
		kogo.Tx_Execute(t, "select 1")
	} else {
		kogo.Tx_Execute(t, "select set_config('transaction_timeout', '100', true)")
		kogo.Tx_Execute(t, "select pg_sleep(1)")
	}
}

// A stall counts a connection's savepoints from 0, and has the session's
// time limit pass before each of the first eight.
type stall int

func (s *stall) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if *s >= 0 && *s < 8 && strings.HasPrefix(q.SQL, "savepoint") {
		*s++
		c.Exec(ctx, "set local idle_in_transaction_session_timeout = 100")
		time.Sleep(300 * time.Millisecond)
	}
	return ctx
}
func (*stall) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// second gives a second pool on the test's schema, of at most max
// connections, each with the settings of set, a name and its value.
func (s *stage) second(max int32, set ...string) *pgxpool.Pool {
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		s.t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = fmt.Sprintf("test_%d, public", os.Getpid())
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	for i := 0; i < len(set); i += 2 {
		cfg.ConnConfig.RuntimeParams[set[i]] = set[i+1]
	}
	cfg.MaxConns = max
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(p.Close)
	return p
}

// lockLimits gives a Db on a pool with set's settings, from which a
// queue's lock makes its session. The pool's own connections drop its
// timeouts: a job may outlast them on a loaded machine.
func (s *stage) lockLimits(set ...string) kogo.Db {
	cfg := s.second(4, set...).Config()
	cfg.BeforeConnect = func(_ context.Context, c *pgx.ConnConfig) error {
		maps.DeleteFunc(c.RuntimeParams, func(name, _ string) bool { return strings.HasSuffix(name, "_timeout") })
		return nil
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(pool.Close)
	return kogo.NewDb(ctx, pool)
}

// lossy gives a pool of one connection on the test's schema, through a
// proxy that hands the first commit to Postgres and loses its answer,
// ending the connection: a commit made and in doubt (DEV-1566).
func (s *stage) lossy() *pgxpool.Pool {
	var first atomic.Bool
	first.Store(true)
	return s.proxied(1, func(client, server net.Conn) {
		var lost atomic.Bool // the answers from here on never arrive
		go func() {
			defer client.Close()
			buf := make([]byte, 1<<16)
			for {
				n, err := server.Read(buf)
				if err != nil || lost.Load() {
					return
				}
				client.Write(buf[:n])
			}
		}()
		defer server.Close()
		buf := make([]byte, 1<<16)
		for {
			n, err := client.Read(buf)
			if err != nil {
				return
			}
			if bytes.Contains(buf[:n], []byte("Q\x00\x00\x00\x0bcommit\x00")) && first.CompareAndSwap(true, false) {
				lost.Store(true)
				server.Write(buf[:n])
				time.Sleep(100 * time.Millisecond) // Postgres commits
				return
			}
			server.Write(buf[:n])
		}
	})
}

// proxied gives a pool of at most max connections on the test's schema,
// each carried by line from the driver's end to Postgres's.
func (s *stage) proxied(max int32, line func(client, server net.Conn)) *pgxpool.Pool {
	to := s.pool.Config().ConnConfig
	door, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { door.Close() })
	go func() {
		for {
			client, err := door.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", net.JoinHostPort(to.Host, fmt.Sprint(to.Port)))
			if err != nil {
				client.Close()
				continue
			}
			go line(client, server)
		}
	}()
	// In the clear, for the proxy to read.
	cfg, err := pgxpool.ParseConfig(fmt.Sprintf("postgres://%s:%s@%s/%s?sslmode=disable", to.User, to.Password, door.Addr(), to.Database))
	if err != nil {
		s.t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams = to.RuntimeParams
	cfg.MaxConns = max
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(p.Close)
	return p
}

// Run refuses, before it serves a row, a pool that reads a statement
// otherwise than kogo check did (spec/15-operations.md 15.5).
func TestRunChecksDb(t *testing.T) {
	s := open(t, 3)
	s.parcel(1, "1 High St", true)
	s.r.Db = kogo.NewDb(ctx, s.second(4, "standard_conforming_strings", "off"))
	ctx, stop := context.WithTimeout(ctx, 2*time.Second) // a runner that starts is stopped
	defer stop()
	defer func() {
		s.want("refused", strings.HasPrefix(fmt.Sprint(recover()), "the pool's sessions have standard_conforming_strings off"), true)
		s.want("row", s.row(1), "attempts 0 next +0")
	}()
	s.r.Run(ctx)
}

// List.Alert runs the alert the list was made with, and gives its
// Left as a failure.
func TestListAlert(t *testing.T) {
	list := NewList("depot", func(e string, a Alert) kogo.Either[string, rt.Unit] {
		if a.Row == "bad" {
			return kogo.Either_Left[string]{Value: e + " " + a.Queue}
		}
		return kogo.Either_Right[rt.Unit]{}
	})
	if failure, failed := list.Alert("to", Alert{Queue: "q", Row: "bad"}); !failed || failure != "to q" {
		t.Errorf("a Left gives %v, %t", failure, failed)
	}
	if failure, failed := list.Alert("to", Alert{Queue: "q", Row: "good"}); failed {
		t.Errorf("a Right gives %v, %t", failure, failed)
	}
}
