package work

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// Run 1 of 1 Dec 2026 on DEV-1141 (research): a test serves a queue
// inside its own transaction. These tests set that beside the runner
// on transactions of its own: where the two agree, where one
// transaction told a test otherwise, and what the mend in Serve costs.

// inTest runs block as kogo test runs a test: in one transaction at
// SERIALIZABLE that is rolled back.
func (s *stage) inTest(block func(t kogo.Tx)) {
	s.t.Helper()
	kogo.RolledBack(kogo.NewDb(ctx, s.pool), block)
}

// the queue of the stage's list by its name
func (s *stage) queue(name string) Queue[env] {
	for _, q := range s.r.List.Queues {
		if q.Name == name {
			return q
		}
	}
	panic(name)
}

const rowLine = `select concat_ws(' ', 'attempts', attempts, case when failed then 'failed' end,
	case when done_at is not null then 'done' end, case when claimed_at is not null then 'claimed' end,
	'tracking ' || tracking, failed_message, '(' || last_error || ')') from parcel_dispatch where id = $1`

// The same rows served two ways come to the same outcome, the same
// alert and the same row: by the runner on transactions of its own,
// which commit, and by Serve inside one transaction that is rolled
// back. It is one code path, so this holds what the two hand it.
func TestServeIsTheRunner(t *testing.T) {
	cases := []struct {
		what, queue, address string
		queued               bool
		answer               Act[string]
	}{
		{"an effect done", "bookCourier", "1 High St", true, Act_Done[string]{Result: "T-1"}},
		{"refused by prepare", "bookCourier", "", true, nil},
		{"prepare panics", "bookCourier", "-1 High St", true, nil},
		{"act refused", "bookCourier", "1 High St", true, Act_Refused{Why: "too far"}},
		{"act not made", "bookCourier", "1 High St", true, Act_NotMade{Why: "no route"}},
		{"act unknown", "bookCourier", "1 High St", true, Act_Unknown{Why: "no answer"}},
		{"record refuses", "bookCourier", "1 High St", true, Act_Done[string]{Result: "withdrawn"}},
		{"a job done", "queueParcel", "1 High St", false, nil},
		{"a job's run panics", "queueParcel", "nowhere", false, nil},
		{"nothing owed", "bookCourier", "1 High St", false, nil},
	}
	for _, c := range cases {
		t.Run(c.what, func(t *testing.T) {
			s := open(t, 1)
			s.answer = c.answer
			s.parcel(1, c.address, c.queued)
			var served Served
			var row, status string
			s.inTest(func(tx kogo.Tx) {
				served = Serve(tx, s.r.Env, s.queue(c.queue))
				row = "no dispatch"
				if l := kogo.Tx_QueryOne(tx, rowLine, func(scan kogo.Scan) *string { var l string; scan(&l); return &l }, id(1)); l != nil {
					row = *l
				}
				status = kogo.Tx_QuerySingle(tx, "select status from parcel where id = $1", text, id(1))
			})
			keys := len(s.keys)
			s.want("alerts sent by Serve", len(s.alerts), 0)
			// Rolled back: the runner now meets the rows as they began.
			out := s.r.Pass(ctx, c.queue)[0]
			s.want("outcome", served.Outcome, out)
			s.want("an alert", served.Alert != nil, len(s.alerts) == 1)
			if served.Alert != nil && len(s.alerts) == 1 {
				s.want("the alert", rt.ToString(*served.Alert), rt.ToString(s.alerts[0]))
			}
			var realRow, realStatus string
			if err := s.pool.QueryRow(ctx, rowLine, id(1)).Scan(&realRow); err != nil {
				realRow = "no dispatch"
			}
			s.pool.QueryRow(ctx, "select status from parcel where id = $1", id(1)).Scan(&realStatus)
			s.want("row", row, realRow)
			s.want("parcel", status, realStatus)
			s.want("calls of act", keys, len(s.keys)-keys)
		})
	}
}

// served gives a pass's first outcome, or what serving panicked with.
func served(serve func() kogo.List[Served]) (out string) {
	defer func() {
		if p := recover(); p != nil {
			out = fmt.Sprint(p)
		}
	}()
	return string(serve()[0].Outcome)
}

// The three ways a pass is served here: by the runner on transactions
// of its own, in a test's transaction with each of the runner's a
// savepoint and nothing more, and by Serve.
func (s *stage) threeWays(queue string, fixture func(tx kogo.Tx), read func(q func(sql string, args ...any) string) string) (runner, savepoint, serve string) {
	s.t.Helper()
	in := func(mended bool) (got string) {
		s.inTest(func(tx kogo.Tx) {
			if fixture != nil {
				fixture(tx)
			}
			got = served(func() kogo.List[Served] { return serveWithin(savepoints(tx, mended), s.r.Env, s.queue(queue)) })
			if read != nil && !strings.Contains(got, "SQLSTATE") { // a transaction Postgres has ended reads nothing
				got += ": " + read(func(sql string, args ...any) string { return kogo.Tx_QuerySingle(tx, sql, text, args...) })
			}
		})
		return got
	}
	savepoint = in(false)
	if s.between != nil {
		s.between()
	}
	serve = in(true)
	if s.between != nil {
		s.between()
	}
	runner = served(func() kogo.List[Served] { return s.queue(queue).pass(s.r, ctx) })
	if read != nil {
		runner += ": " + read(func(sql string, args ...any) (got string) {
			if err := s.pool.QueryRow(ctx, sql, args...).Scan(&got); err != nil {
				s.t.Fatal(err)
			}
			return got
		})
	}
	return runner, savepoint, serve
}

func short(s string) string {
	if i := strings.Index(s, "ERROR: "); i >= 0 {
		s = s[i:]
	}
	if i := strings.Index(s, "(SQLSTATE "); i >= 0 {
		s = s[:i+len("(SQLSTATE 00000)")]
	}
	return strings.ReplaceAll(s, `\"`, `"`)
}

// Where one transaction tells a test otherwise than the runner's
// several would. Each case is run three ways, and says which of the
// two test ways agrees with the runner.
func TestOneTransaction(t *testing.T) {
	// parcel_depot has no policy, and a trigger copies a parcel's status
	// there, so that a case reads what was marked without entering.
	rls := `create table parcel_depot as select id, depot, status from parcel;
		create function copy_status() returns trigger language plpgsql as
			'begin update parcel_depot set status = new.status where id = new.id; return new; end';
		create trigger copy_status after update on parcel for each row execute function copy_status();
		alter table parcel enable row level security; alter table parcel force row level security;
		create policy own on parcel using (depot = current_setting('depot.name', true))`
	enter := func(tx kogo.Tx, e env, depot string) rt.Unit {
		kogo.Tx_Execute(tx, "select set_config('depot.name', $1, true)", depot)
		return rt.Unit{}
	}
	// A test writes its rows under row-level security as anyone must:
	// having entered a depot.
	entered := func(tx kogo.Tx) { enter(tx, env{}, "north") }
	status := func(q func(string, ...any) string) string {
		return q("select status from parcel_depot where id = $1", id(1))
	}

	t.Run("a setting made before the queue is served: a queue that never enters its depot finds the row the test entered for", func(t *testing.T) {
		s := open(t, 3, queueParcel(base).Queue()) // no over and no enter
		s.parcel(1, "1 High St", false)
		s.exec(rls)
		runner, savepoint, serve := s.threeWays("queueParcel", entered, nil)
		s.want("the runner", runner, "idle")
		s.want("savepoints alone", savepoint, "done") // the test's own setting let next see the row
		s.want("Serve", serve, "idle")
	})

	t.Run("a setting that outlasts its step: failed, never entered, marks its row through the setting the test made", func(t *testing.T) {
		j := queueParcel(base)
		calls := 0
		j.Over = func(kogo.Tx, env) kogo.List[string] { return kogo.List[string]{"north"} }
		j.Enter = func(tx kogo.Tx, e env, depot string) rt.Unit { // a runner that forgot to enter before failed
			if calls++; calls%2 == 1 {
				enter(tx, e, depot)
			}
			return rt.Unit{}
		}
		s := open(t, 3, j.Queue())
		s.parcel(1, "nowhere", false)
		s.exec(rls)
		runner, savepoint, serve := s.threeWays("queueParcel", entered, status)
		s.want("the runner", runner, "failed: new") // alerted, and the parcel fails again on every pass
		s.want("savepoints alone", savepoint, "failed: failed")
		s.want("Serve", serve, "failed: new")
	})

	// record reads the parcel's address and writes it as the tracking,
	// so the row shows what record saw.
	sees := func(lock string) Effect[env, string, dispatch, label, string] {
		e := bookCourier(3)
		e.Record = func(tx kogo.Tx, _ env, row dispatch, _ string) kogo.Either[string, rt.Unit] {
			kogo.Tx_Execute(tx, "update parcel_dispatch set tracking = $2 where id = $1", row.Id,
				kogo.Tx_QuerySingle(tx, "select address from parcel where id = $1"+lock, text, row.ParcelId))
			return kogo.Either_Right[rt.Unit]{}
		}
		return e
	}
	tracking := func(q func(string, ...any) string) string {
		return q("select coalesce(tracking, 'none') from parcel_dispatch where id = $1", id(1))
	}
	// Another session moves the parcel while the call is out, and commits.
	moved := func(s *stage) func(label) Act[string] {
		return func(label) Act[string] {
			s.exec("update parcel set address = '9 New Rd' where id = $1", id(1))
			return Act_Done[string]{Result: "T-1"}
		}
	}

	t.Run("another session's commit while the call is out: record reads the row as it was when the test began", func(t *testing.T) {
		s := open(t, 3, sees("").Queue())
		s.parcel(1, "1 High St", true)
		s.r.Env.act = moved(s)
		s.between = func() { s.exec("update parcel set address = '1 High St' where id = $1", id(1)) }
		runner, savepoint, serve := s.threeWays("bookCourier", nil, tracking)
		s.want("the runner", runner, "done: 9 New Rd")
		s.want("savepoints alone", savepoint, "done: 1 High St")
		s.want("Serve", serve, "done: 1 High St") // not mended: the test's snapshot is its own
	})

	t.Run("the same, where record locks the row it reads: Postgres ends the test's transaction", func(t *testing.T) {
		s := open(t, 3, sees(" for update").Queue())
		s.parcel(1, "1 High St", true)
		s.r.Env.act = moved(s)
		s.between = func() { s.exec("update parcel set address = '1 High St' where id = $1", id(1)) }
		runner, savepoint, serve := s.threeWays("bookCourier", nil, tracking)
		s.want("the runner", runner, "done: 9 New Rd")
		s.want("savepoints alone", short(savepoint), "ERROR: could not serialize access due to concurrent update (SQLSTATE 40001)")
		s.want("Serve", short(serve), "ERROR: could not serialize access due to concurrent update (SQLSTATE 40001)")
	})

	t.Run("a lock another session would meet: prepare's lock is held to the test's end, so a session that writes the row while the call is out waits", func(t *testing.T) {
		e := bookCourier(3)
		prepare := e.Prepare
		e.Prepare = func(tx kogo.Tx, v env, row dispatch) kogo.Either[string, label] {
			kogo.Tx_Execute(tx, "select 1 from parcel where id = $1 for share", row.ParcelId)
			return prepare(tx, v, row)
		}
		s := open(t, 3, e.Queue())
		s.parcel(1, "1 High St", true)
		var waited []string
		s.r.Env.act = func(label) Act[string] {
			other, err := s.pool.Acquire(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer other.Release()
			other.Exec(ctx, "set lock_timeout = '200ms'")
			_, err = other.Exec(ctx, "update parcel set grams = grams + 1 where id = $1", id(1))
			other.Exec(ctx, "reset lock_timeout")
			waited = append(waited, short(fmt.Sprint(err)))
			return Act_Done[string]{Result: "T-1"}
		}
		runner, savepoint, serve := s.threeWays("bookCourier", nil, nil)
		s.want("outcomes", []string{runner, savepoint, serve}, []string{"done", "done", "done"})
		s.want("the other session, in the savepoints' test, in Serve's, and beside the runner", waited, []string{
			"ERROR: canceling statement due to lock timeout (SQLSTATE 55P03)",
			"ERROR: canceling statement due to lock timeout (SQLSTATE 55P03)", "<nil>"})
	})

	// record writes a note of a parcel that does not exist, which a
	// deferred constraint refuses at the commit.
	notes := `create table note (id serial primary key, parcel_id uuid references parcel deferrable initially deferred)`
	noted := func(of string, then string) Effect[env, string, dispatch, label, string] {
		e := bookCourier(3)
		e.Record = func(tx kogo.Tx, _ env, row dispatch, _ string) kogo.Either[string, rt.Unit] {
			kogo.Tx_Execute(tx, "insert into note (parcel_id) values ($1)", of)
			if then != "" {
				kogo.Tx_Execute(tx, then, of)
			}
			kogo.Tx_Execute(tx, "update parcel_dispatch set tracking = 'noted' where id = $1", row.Id)
			return kogo.Either_Right[rt.Unit]{}
		}
		return e
	}

	t.Run("a deferred constraint: record's commit is refused, and a savepoint never commits", func(t *testing.T) {
		s := open(t, 3, noted(id(9), "").Queue())
		s.exec(notes)
		s.parcel(1, "1 High St", true)
		runner, savepoint, serve := s.threeWays("bookCourier", nil, nil)
		refused := `ERROR: insert or update on table "note" violates foreign key constraint "note_parcel_id_fkey" (SQLSTATE 23503)`
		s.want("the runner", short(runner), "broken")
		s.want("the runner's row, the write made and nothing recorded", s.row(1), "attempts 1 claimed next +0")
		s.want("savepoints alone", savepoint, "done")
		s.want("Serve", short(serve), refused)
	})

	t.Run("a deferred constraint met within its step is not refused by Serve, at the first step or the second", func(t *testing.T) {
		s := open(t, 3, noted(id(9), "insert into parcel (id, depot, address, grams) values ($1, 'north', 'late', 1)").Queue())
		s.exec(notes)
		s.parcel(1, "1 High St", true)
		s.parcel(2, "2 Low Rd", true)
		s.inTest(func(tx kogo.Tx) {
			s.want("the first row", Serve(tx, s.r.Env, s.queue("bookCourier")).Outcome, Done)
			kogo.Tx_Execute(tx, "delete from note")
			kogo.Tx_Execute(tx, "delete from parcel where id = $1", id(9))
			s.want("the second", Serve(tx, s.r.Env, s.queue("bookCourier")).Outcome, Done)
		})
	})

	t.Run("now() is one instant for every step of a test, and a later one at each of the runner's transactions", func(t *testing.T) {
		e := bookCourier(3)
		e.Prepare = func(tx kogo.Tx, _ env, _ dispatch) kogo.Either[string, label] {
			return kogo.Either_Right[label]{Value: label{Address: kogo.Tx_QuerySingle(tx, "select now()::text", text)}}
		}
		var prepared string
		e.Act = func(_ env, _ EffectKey, l label) Act[string] {
			prepared = l.Address
			return Act_Done[string]{Result: "T-1"}
		}
		e.Record = func(tx kogo.Tx, _ env, row dispatch, _ string) kogo.Either[string, rt.Unit] {
			kogo.Tx_Execute(tx, "update parcel_dispatch set tracking = case when now()::text = $2 then 'the same instant' else 'later' end where id = $1", row.Id, prepared)
			return kogo.Either_Right[rt.Unit]{}
		}
		s := open(t, 3, e.Queue())
		s.parcel(1, "1 High St", true)
		runner, savepoint, serve := s.threeWays("bookCourier", nil, tracking)
		s.want("the runner", runner, "done: later")
		s.want("savepoints alone", savepoint, "done: the same instant")
		s.want("Serve", serve, "done: the same instant") // not mended
	})
}

// What a test costs each way, printed and not held to a number: served
// inside one transaction that is rolled back, and as cusoon2's Kotlin
// tests of its daemon run, on a database of its own whose rows the
// runner commits. Here that database is a schema made from
// testdata/schema.sql, the only fresh one this repository makes.
func TestServeCost(t *testing.T) {
	const n = 20
	s := open(t, 3)
	s.parcel(1, "1 High St", true)
	start := time.Now()
	for range n {
		s.inTest(func(tx kogo.Tx) {
			if out := Serve(tx, s.r.Env, s.queue("bookCourier")).Outcome; out != Done {
				t.Fatal(out)
			}
		})
	}
	rolledBack := time.Since(start) / n
	start = time.Now()
	for range n {
		s := open(t, 3) // drops the schema and makes it again
		s.parcel(1, "1 High St", true)
		if out := s.r.Pass(ctx, "bookCourier")[0]; out != Done {
			t.Fatal(out)
		}
		s.pool.Close()
	}
	t.Logf("a test that serves one row: %v rolled back, %v on a schema of its own", rolledBack.Round(100*time.Microsecond), (time.Since(start) / n).Round(100*time.Microsecond))
}

// A statement that Postgres refuses in prepare fails the row as not
// made and the runner carries on, in a test's transaction too: the
// step's savepoint is what Postgres rolled back to.
func TestPrepareMeetsADatabaseError(t *testing.T) {
	e := bookCourier(3)
	e.Prepare = func(tx kogo.Tx, _ env, _ dispatch) kogo.Either[string, label] {
		kogo.Tx_Execute(tx, "select 1 / 0")
		panic("unreached")
	}
	s := open(t, 3, e.Queue())
	s.parcel(1, "1 High St", true)
	s.parcel(2, "2 Low Rd", true)
	s.inTest(func(tx kogo.Tx) {
		served := Serve(tx, s.r.Env, s.queue("bookCourier"))
		s.want("in a test", served.Outcome, NotMade)
		s.want("its cause", strings.Contains(served.Alert.Cause, "division by zero"), true)
		s.want("the next row, in the same test", Serve(tx, s.r.Env, s.queue("bookCourier")).Outcome, NotMade)
	})
	s.want("the runner", s.at(0, "bookCourier"), NotMade)
	s.want("row", strings.Contains(s.row(1), "division by zero"), true)
	s.want("alerts", len(s.alerts), 1)
	s.want("and carries on", s.at(0, "bookCourier"), NotMade)
}

// Postgres ends a job's session while its run waits on something
// outside (idle_in_transaction_session_timeout): the run learns of it
// at its next statement, and the runner records the failure on another
// connection and alerts, where a test's one transaction would be gone
// with the session.
func TestSessionEndedUnderAJob(t *testing.T) {
	j := queueParcel(base)
	run := j.Run
	j.Run = func(tx kogo.Tx, e env, id kogo.Uuid) rt.Unit {
		kogo.Tx_Execute(tx, "set local idle_in_transaction_session_timeout = '100ms'")
		time.Sleep(400 * time.Millisecond) // a lookup that is slow to answer
		return run(tx, e, id)
	}
	s := open(t, 3, j.Queue())
	s.parcel(1, "1 High St", false)
	s.want("outcome", s.r.Pass(ctx, "queueParcel"), []Outcome{Failed})
	s.want("alerts", len(s.alerts), 1)
	var status string
	s.pool.QueryRow(ctx, "select status from parcel where id = $1", id(1)).Scan(&status)
	s.want("the parcel", status, "failed")
	s.want("the next pass", s.r.Pass(ctx, "queueParcel"), []Outcome{Idle})
}

// A job whose failed panics too: the row could not be marked, so it is
// still owed, nobody is alerted and the pass is broken, which Run
// waits 10 seconds after. cusoon2's Kotlin ends its daemon here.
func TestJobFailedPanics(t *testing.T) {
	j := queueParcel(base)
	j.Failed = func(kogo.Tx, env, kogo.Uuid, string) rt.Unit { panic("failed has a bug") }
	s := open(t, 3, j.Queue())
	s.parcel(1, "nowhere", false)
	s.want("outcome", s.r.Pass(ctx, "queueParcel"), []Outcome{Broken})
	s.want("alerts", len(s.alerts), 0)
	var status string
	s.pool.QueryRow(ctx, "select status from parcel where id = $1", id(1)).Scan(&status)
	s.want("the parcel", status, "new")
}
