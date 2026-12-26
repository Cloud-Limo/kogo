package work

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The showings of DEV-2226, a research run that read the runner as it
// stood on 27 Dec 2026. Each test passes while its fault is there: it
// states what the runner does today, and its name says what that is.
// None is run by a rule of the spec's; a mend turns each round.

// A reset is pasted for a failed row, and the row is served again. The
// same statement, pasted a second time while that serving's act is out
// (a second person with the same alert, or the same one twice), finds
// a row that is not failed and clears its claim all the same: record
// then finds the row no longer its claim's, so the write that act made
// is not recorded, nobody is alerted, and the row is offered again at
// once. At attempts 1 the service is asked three times, twice after
// the one reset that was meant.
func TestDev2226ResetPastedTwice(t *testing.T) {
	s := open(t, 1, bookCourier(1).Queue())
	s.parcel(1, "1 High St", true)
	s.answer = Act_NotMade{Why: "the courier's site is closed"}
	s.want("outcome", s.at(0, "bookCourier"), Outcome_NotMade)
	reset := *s.alerts[0].Reset
	s.want("the statement", reset, "update parcel_dispatch set failed = false, attempts = 0, claimed_at = null, last_error = null where id = '"+id(1)+"'")
	s.exec(reset) // the first paste: the row is offered again
	pasted := false
	s.r.Env.act = func(label) Act[string] {
		if !pasted { // the second paste, while the write is being made
			pasted = true
			s.exec(reset)
		}
		return Act_Success[string]{Result: "T-1"}
	}
	s.want("the serving whose claim the paste cleared", s.at(0, "bookCourier"), Outcome_Broken)
	s.want("the row, with the write made", s.row(1), "attempts 0 next +0 Failure_NotMade")
	s.want("alerts", len(s.alerts), 1)
	s.want("logged", strings.Contains(s.logged.String(), "work: the row is no longer this claim's"), true)
	s.want("offered again at once", s.at(0, "bookCourier"), Outcome_Done)
	s.want("calls of act at attempts 1", len(s.calls), 3)
}

// A second runner waits for a queue's lock on a session that has the
// pool's settings. Hold lifts three limits of that session, and not
// transaction_timeout, which bounds the one statement that waits: so
// Postgres ends the waiting session at each such limit, and the runner
// logs an error each time, where the spec has the wait be no error
// (18.4, One worker a queue; 18.7, Found and mended).
func TestDev2226LockWaitUnderTransactionTimeout(t *testing.T) {
	s := open(t, 3, queueParcel(base).Queue())
	name := fmt.Sprintf("dev2226 lock %d", os.Getpid())
	s.r.Db = kogo.NewDb(ctx, s.second(4, "application_name", name, "transaction_timeout", "200"))
	second := *s.r
	stopFirst, waitFirst := run(s.r)
	time.Sleep(300 * time.Millisecond) // the first holds the lock
	second.Wait = func(c context.Context, d time.Duration) { Sleep(c, min(d, 50*time.Millisecond)) }
	stopSecond, waitSecond := run(&second)
	time.Sleep(1200 * time.Millisecond)
	stopFirst()
	stopSecond()
	waitFirst()
	waitSecond()
	errors := strings.Count(s.logged.String(), "work: the queue's lock could not be taken")
	t.Logf("in 1.2 s of waiting at transaction_timeout 200 ms the second runner logged %d errors:\n%s", errors, s.logged.String())
	s.want("the wait is logged as an error", errors >= 3, true)
}

// An effect's table is held to its columns' types, and its id to
// nothing but not null. Where two rows have one id, the runner's
// "where id = $1" reads two rows where it reads one: the transaction
// fails outside prepare's savepoint, the transaction that would fail
// the row fails the same way, and so the row is left first in line.
// Every pass is broken, the row behind is never served, act is never
// called and nobody is alerted.
func TestDev2226TwoRowsOfOneIdBlockTheirQueue(t *testing.T) {
	s := open(t, 3, bookCourier(3).Queue())
	s.exec("alter table parcel_dispatch drop constraint parcel_dispatch_pkey")
	s.parcel(1, "1 High St", true)
	s.exec("insert into parcel_dispatch (id, next_attempt_at, parcel_id) values ($1, $2, $1)", id(1), base)
	s.parcel(2, "2 High St", true)
	for pass := range 6 {
		s.want(fmt.Sprintf("pass %d", pass), s.at(float64(10*pass), "bookCourier"), Outcome_Broken)
	}
	s.want("calls of act", len(s.calls), 0)
	s.want("alerts", len(s.alerts), 0)
	s.want("the row behind", s.row(2), "attempts 0 next +0")
	t.Logf("logged:\n%s%s", s.logged.String(), s.panics.String())
}

// What act said is cleaned for last_error and for the alert's cause
// (18.3), and handed to the queue's failed as it came. A failed that
// stores the customer's words, as examples/34_work.kg's does, then
// panics where they hold U+0000, which a JSON answer's \u0000 gives:
// its writes are rolled back, and the decline, which tells nobody,
// alerts.
func TestDev2226FailedIsHandedWhatPostgresWillNotStore(t *testing.T) {
	e := bookCourier(3)
	e.Failed = func(t kogo.Tx, v env, row dispatch, why Failure) rt.Unit {
		if d, is := why.(Failure_Declined); is {
			kogo.Tx_Execute(t, "update parcel_dispatch set failed_message = $2 where id = $1", row.Id, d.Why)
		}
		return rt.Unit{}
	}
	s := open(t, 3, e.Queue())
	s.parcel(1, "1 High St", true)
	s.answer = Act_Declined{Why: "The courier said: no\x00", Detail: "422 no\x00"}
	s.want("outcome", s.at(0, "bookCourier"), Outcome_Declined)
	s.want("row", s.row(1), "attempts 1 failed next +0 (422 no\uFFFD)")
	s.want("a decline that alerts", len(s.alerts), 1)
	t.Logf("the alert's cause: %s", s.alerts[0].Cause)
}

// The reset statement quotes the row's id by doubling each quote,
// which is the whole of quoting while standard_conforming_strings is
// on, Postgres's default. With it off, a backslash escapes the quote
// that follows, and an id that holds \' ends the literal early.
func TestDev2226ResetOfAnIdWithABackslash(t *testing.T) {
	s := open(t, 3)
	s.exec("create table note (id text primary key, failed boolean not null default true, attempts integer not null default 3, claimed_at timestamptz, last_error text)")
	s.exec("create table bystander (id integer)")
	id := `x\'; drop table bystander; --`
	s.exec("insert into note (id) values ($1), ('other')", id)
	reset := Reset("note", id)
	t.Logf("the statement: %s", reset)
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	var rows int
	count := func(sql string) int {
		if err := s.pool.QueryRow(ctx, sql).Scan(&rows); err != nil {
			return -1
		}
		return rows
	}
	// As psql sends a pasted line: the simple protocol, which takes
	// more than one statement.
	if _, err := conn.Conn().PgConn().Exec(ctx, reset).ReadAll(); err != nil {
		t.Fatal(err)
	}
	s.want("with the default, the row is reset", count("select count(*) from note where not failed and id <> 'other'"), 1)
	s.want("and the bystander stands", count("select count(*) from bystander"), 0)
	s.exec("update note set failed = true")
	// Set alone first: Postgres reads a whole line under the setting it
	// began with.
	if _, err := conn.Conn().PgConn().Exec(ctx, "set standard_conforming_strings = off").ReadAll(); err != nil {
		t.Fatal(err)
	}
	_, err = conn.Conn().PgConn().Exec(ctx, reset).ReadAll()
	conn.Conn().PgConn().Exec(ctx, "set standard_conforming_strings = on").ReadAll()
	t.Logf("with standard_conforming_strings off: error %v; the bystander's table: %d (-1 is gone); rows reset: %d",
		err, count("select count(*) from bystander"), count("select count(*) from note where not failed"))
}

// A row that its reader cannot read: here an array with a NULL in it,
// which Postgres says nothing of and a List<String> refuses (spec.md
// 10.4), as the emitter's reader does. The runner reads the row with
// that reader in the claim's transaction, outside prepare's savepoint,
// and again in each transaction that would fail the row, the last one
// too, which calls neither failed nor recovery and reads the row only
// for the alert's text. So all three fail, the row is left first in
// line, and its queue is blocked: every pass is broken, the row behind
// is never served, act is never called and nobody is alerted.
func TestDev2226ARowItsReaderRefusesBlocksItsQueue(t *testing.T) {
	e := bookCourier(3)
	e.Select = "select id, parcel_id, tags from parcel_dispatch"
	e.Read = func(scan kogo.Scan) (d dispatch) {
		var tags kogo.Array[string]
		scan(&d.Id, &d.ParcelId, &tags)
		tags.List("tags") // as the emitter writes a List<String> property's read
		return d
	}
	s := open(t, 3, e.Queue())
	s.exec("alter table parcel_dispatch add tags text[] not null default '{}'")
	s.parcel(1, "1 High St", true)
	s.parcel(2, "2 High St", true)
	s.exec("update parcel_dispatch set tags = '{a,NULL}' where id = $1", id(1))
	for pass := range 6 {
		s.want(fmt.Sprintf("pass %d", pass), s.at(float64(10*pass), "bookCourier"), Outcome_Broken)
	}
	s.want("calls of act", len(s.calls), 0)
	s.want("alerts", len(s.alerts), 0)
	s.want("the row", s.row(1), "attempts 0 next +0")
	s.want("the row behind", s.row(2), "attempts 0 next +0")
	t.Logf("logged in six passes:\n%s%s", s.logged.String(), s.panics.String())
}

// What ids a row may have: the checker asks only that id is not null
// (18.5). For each type here a table is made with one row, the row is
// served with an act that answers NotMade, and the alert's reset
// statement is run as a person would paste it. It prints, for each,
// what the pass came to and how many rows the reset changed.
func TestDev2226IdsOfEachType(t *testing.T) {
	types := [][3]string{
		{"uuid", "uuid", "'00000000-0000-0000-0000-000000000001'"},
		{"bigint", "bigint", "9223372036854775807"},
		{"integer", "integer", "-1"},
		{"smallint", "smallint", "7"},
		{"text", "text", `'O''Brien\ "x"' || chr(10) || '--'`},
		{"text_empty", "text", "''"},
		{"varchar", "varchar(20)", "'a b'"},
		{"bpchar", "char(5)", "'ab'"},
		{"name", "name", "'n'"},
		{"numeric", "numeric", "1.50"},
		{"numeric_nan", "numeric", "'NaN'"},
		{"float8", "float8", "0.1"},
		{"float8_nan", "float8", "'NaN'"},
		{"float4", "real", "0.1"},
		{"timestamptz", "timestamptz", "'2026-01-01 00:00:00.123456+00'"},
		{"timestamptz_inf", "timestamptz", "'infinity'"},
		{"timestamp", "timestamp", "'2026-01-01 00:00:00.123456'"},
		{"date", "date", "'2026-01-01'"},
		{"date_inf", "date", "'infinity'"},
		{"time", "time", "'10:30:00.5'"},
		{"timetz", "timetz", "'10:30:00+10'"},
		{"interval", "interval", "'1 day 2 hours'"},
		{"bytea", "bytea", `'\xdeadbeef'`},
		{"boolean", "boolean", "true"},
		{"jsonb", "jsonb", `'{"b":1,"a":[1,2]}'`},
		{"jsonb_big", "jsonb", `'12345678901234567890'`},
		{"json", "json", `'{"a":1}'`},
		{"int_array", "integer[]", "'{1,2}'"},
		{"text_array", "text[]", `'{"a,b","c\"d"}'`},
		{"inet", "inet", "'10.0.0.1'"},
		{"macaddr", "macaddr", "'08:00:2b:01:02:03'"},
		{"enum", "dev2226_mood", "'ok'"},
		{"domain_text", "dev2226_ref", "'r''1'"},
		{"domain_uuid", "dev2226_uid", "'00000000-0000-0000-0000-000000000002'"},
		{"composite", "dev2226_pair", `'(1,"x y")'`},
		{"bit", "bit(8)", "B'10101010'"},
		{"money", "money", "'12.34'"},
		{"point", "point", "'(1,2)'"},
		{"xml", "xml", "'<a/>'"},
		{"int4range", "int4range", "'[1,5)'"},
		{"oid", "oid", "42"},
	}
	var queues []Queue[env]
	for _, ty := range types {
		table := "dev2226_" + ty[0]
		queues = append(queues, Effect[env, string, string, string, string]{
			Name: ty[0], Table: table, Attempts: 3, Select: "select id::text from " + table, Read: text,
			Prepare: func(kogo.Tx, env, string) kogo.Either[string, string] { return kogo.Either_Right[string]{Value: "x"} },
			Act:     func(env, string) Act[string] { return Act_NotMade{Why: "no"} },
			Record:  func(kogo.Tx, env, string, string) kogo.Either[string, rt.Unit] { return kogo.Either_Right[rt.Unit]{} },
		}.Queue())
	}
	s := open(t, 3, queues...)
	s.exec("create type dev2226_mood as enum ('sad', 'ok')")
	s.exec("create domain dev2226_ref as text")
	s.exec("create domain dev2226_uid as uuid")
	s.exec("create type dev2226_pair as (a integer, b text)")
	for _, ty := range types {
		table := "dev2226_" + ty[0]
		s.exec("create table " + table + ` (id ` + ty[1] + ` not null, attempts integer not null default 0, next_attempt_at timestamptz not null,
			claimed_at timestamptz, last_error text, failed boolean not null default false, done_at timestamptz, not_after timestamptz)`)
		s.exec("insert into "+table+" (id, next_attempt_at) values ("+ty[2]+", $1)", base)
		s.alerts = nil
		var out any
		func() {
			defer func() {
				if p := recover(); p != nil {
					out = fmt.Sprintf("PANIC %v", p)
				}
			}()
			out = s.at(0, ty[0])
		}()
		line := fmt.Sprintf("%-16s %-12s served: %v", ty[0], ty[1], out)
		if out == Outcome_Broken {
			line += " (" + strings.TrimSpace(s.panics.String()) + ")"
		}
		s.panics.Reset()
		if len(s.alerts) == 1 {
			reset := *s.alerts[0].Reset
			tag, err := s.pool.Exec(ctx, reset)
			line += fmt.Sprintf("; reset changed %d row(s), error %v: %s", tag.RowsAffected(), err, strings.ReplaceAll(reset[strings.Index(reset, "where"):], "\n", "\\n"))
		}
		t.Log(line)
	}
}

// The same row, made unreadable while its act is out, as by an
// operation that writes the list then: the write is made, record's
// transaction and the two that would fail the row all read it and
// fail, and the row is left claimed. When the lease ends it is claimed
// again and read again, at its last attempt too: so it is never failed,
// nobody is ever told that a write was made and not recorded, and the
// queue is blocked from the lease's end on.
func TestDev2226ARowUnreadableAfterActIsNeverFailed(t *testing.T) {
	e := bookCourier(1)
	e.Select = "select id, parcel_id, tags from parcel_dispatch"
	e.Read = func(scan kogo.Scan) (d dispatch) {
		var tags kogo.Array[string]
		scan(&d.Id, &d.ParcelId, &tags)
		tags.List("tags")
		return d
	}
	s := open(t, 1, e.Queue())
	s.exec("alter table parcel_dispatch add tags text[] not null default '{}'")
	s.parcel(1, "1 High St", true)
	s.parcel(2, "2 High St", true)
	s.exec("update parcel_dispatch set next_attempt_at = $2 where id = $1", id(2), base.Add(time.Minute))
	s.r.Env.act = func(label) Act[string] {
		s.exec("update parcel_dispatch set tags = '{a,NULL}' where id = $1", id(1))
		return Act_Success[string]{Result: "T-1"}
	}
	s.want("the write is made", s.at(0, "bookCourier"), Outcome_Broken)
	s.want("the row", s.row(1), "attempts 1 claimed next +0")
	s.r.Env.act = func(label) Act[string] { return Act_Success[string]{Result: "T-2"} }
	s.want("inside the lease the row behind is served", s.at(1, "bookCourier"), Outcome_Done)
	s.parcel(3, "3 High St", true)
	s.exec("update parcel_dispatch set next_attempt_at = $2 where id = $1", id(3), base.Add(time.Minute))
	for pass := range 6 {
		s.want(fmt.Sprintf("pass %d after the lease", pass), s.at(float64(3+10*pass), "bookCourier"), Outcome_Broken)
	}
	s.want("the row, an hour on, at attempts 1", s.row(1), "attempts 1 claimed next +0")
	s.want("the row behind it", s.row(3), "attempts 0 next +1")
	s.want("alerts", len(s.alerts), 0)
	s.want("calls of act", len(s.calls), 2)
}

// An effect's table whose last_error is a varchar(n), which the
// checker takes for the String it asks for (18.5 says text): a cause
// longer than n cannot be written, so the transaction that fails the
// row fails, and so do the two after it, whose cause is longer still.
// A row whose act answered NotMade, once and for good, is left claimed
// and offered again at each lease, act called at each, until its last
// attempt's claim is abandoned; and there the runner's own words are
// too long as well, so the row is never failed and blocks its queue.
func TestDev2226ALastErrorThatIsAVarchar(t *testing.T) {
	s := open(t, 3, bookCourier(3).Queue())
	s.exec("alter table parcel_dispatch alter last_error type varchar(40)")
	s.parcel(1, "1 High St", true)
	s.parcel(2, "2 High St", true)
	s.exec("update parcel_dispatch set next_attempt_at = $2 where id = $1", id(2), base.Add(time.Hour))
	s.answer = Act_NotMade{Why: "the courier answered 404: no such depot, and so no booking was made"}
	for n, minutes := range []float64{0, 3, 6} {
		s.want(fmt.Sprintf("attempt %d", n+1), s.at(minutes, "bookCourier"), Outcome_Broken)
	}
	s.want("calls of act for an answer that was final", len(s.calls), 3)
	for pass := range 4 {
		s.want(fmt.Sprintf("pass %d after the last attempt", pass), s.at(float64(60+10*pass), "bookCourier"), Outcome_Broken)
	}
	s.want("the row", s.row(1), "attempts 3 claimed next +0")
	s.want("the row behind, due at 10:00", s.row(2), "attempts 0 next +60")
	s.want("alerts", len(s.alerts), 0)
}

// The same column where act made the write and record refuses it in
// words that do not fit: the row cannot be failed as Unrecorded, so it
// is left claimed, and the write is asked for again at each lease's
// end, where 18.3 fails the row at once and never calls act again.
func TestDev2226AWriteMadeAgainWhereItsRefusalDoesNotFit(t *testing.T) {
	s := open(t, 3, bookCourier(3).Queue())
	s.exec("alter table parcel_dispatch alter last_error type varchar(40)")
	s.parcel(1, "1 High St", true)
	s.answer = Act_Success[string]{Result: "withdrawn"}
	for n, minutes := range []float64{0, 3, 6} {
		s.want(fmt.Sprintf("attempt %d", n+1), s.at(minutes, "bookCourier"), Outcome_Broken)
	}
	s.want("writes made for one row whose record refused the first", len(s.calls), 3)
	s.want("a pass an hour on", s.at(60, "bookCourier"), Outcome_Broken)
	s.want("the row", s.row(1), "attempts 3 claimed next +0")
	s.want("alerts", len(s.alerts), 0)
}

// A lock's session as a proxy carries it: stalled, its bytes go
// neither way and neither side is told; cut, the runner's side is
// closed and Postgres's is kept, as where a network drops a path and
// only one end learns of it.
type lockLine struct {
	client, server net.Conn
	stalled, cut   atomic.Bool
}

// through gives a pool on the test's schema through a proxy, and the
// lines that carry a queue's lock, which Hold's settings tell apart.
func (s *stage) through() (*pgxpool.Pool, func() []*lockLine) {
	to := s.pool.Config().ConnConfig
	door, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { door.Close() })
	var mu sync.Mutex
	var locks []*lockLine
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
			l := &lockLine{client: client, server: server}
			s.t.Cleanup(func() { server.Close() })
			go func() {
				buf := make([]byte, 1<<16)
				for {
					n, err := server.Read(buf)
					if err != nil {
						client.Close()
						return
					}
					for l.stalled.Load() && !l.cut.Load() {
						time.Sleep(5 * time.Millisecond)
					}
					if !l.cut.Load() {
						client.Write(buf[:n])
					}
				}
			}()
			go func() {
				buf := make([]byte, 1<<16)
				for first := true; ; first = false {
					n, err := client.Read(buf)
					if err != nil {
						if !l.stalled.Load() { // a stalled line's far end is never told
							server.Close()
						}
						return
					}
					if first && bytes.Contains(buf[:n], []byte("idle_session_timeout")) {
						mu.Lock()
						locks = append(locks, l)
						mu.Unlock()
					}
					for l.stalled.Load() {
						time.Sleep(5 * time.Millisecond)
					}
					server.Write(buf[:n])
				}
			}()
		}
	}()
	cfg, err := pgxpool.ParseConfig(fmt.Sprintf("postgres://%s:%s@%s/%s?sslmode=disable", to.User, to.Password, door.Addr(), to.Database))
	if err != nil {
		s.t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams = to.RuntimeParams
	cfg.MaxConns = 4
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(p.Close)
	return p, func() []*lockLine { mu.Lock(); defer mu.Unlock(); return append([]*lockLine(nil), locks...) }
}

// The loop asks before each pass whether the lock's session lives
// (18.4), and the asking has no time of its own. Where the session
// neither answers nor ends, a path that carries nothing either way,
// the loop waits in that question: its queue is not served and not a
// line is logged, and a second runner cannot take the lock, which
// Postgres still sees held. Where the runner's end then learns that
// the path is gone and Postgres's does not, the runner logs once that
// the lock ended, and waits, with no time limit, for the lock its own
// old session holds: the queue is served by nobody until Postgres ends
// that session, which by its defaults is two hours of keepalive away.
func TestDev2226ALockWhoseSessionStopsAnswering(t *testing.T) {
	s := open(t, 3, bookCourier(3).Queue())
	direct := s.r.Db
	pool, locks := s.through()
	s.r.Db = kogo.NewDb(ctx, pool)
	calls := func() int { s.r.Env.mu.Lock(); defer s.r.Env.mu.Unlock(); return len(s.calls) }
	until := func(what string, n int) {
		t.Helper()
		for range 400 {
			if calls() == n {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("%s: %d calls of act, want %d\n%s", what, calls(), n, s.logged.String())
	}
	s.parcel(1, "1 High St", true)
	stop, wait := run(s.r)
	until("the first parcel is booked", 1)
	held := locks()
	s.want("lines that carry the lock", len(held), 1)
	held[0].stalled.Store(true)
	time.Sleep(300 * time.Millisecond) // the loop is in its question
	s.parcel(2, "2 High St", true)
	second := *s.r
	second.Db = direct
	stopSecond, waitSecond := run(&second)
	time.Sleep(3 * time.Second)
	s.want("calls of act, three seconds after a parcel was queued", calls(), 1)
	s.want("the row", s.row(2), "attempts 0 next +0")
	s.want("errors logged while the queue is served by nobody", s.logged.String(), "")

	held[0].cut.Store(true)
	held[0].client.Close()
	time.Sleep(3 * time.Second)
	s.want("calls of act, three seconds after the runner learned its session was gone", calls(), 1)
	s.want("errors logged", s.logged.String(), "work: the queue's lock ended with its session, and is taken again before a row is served\n")

	held[0].server.Close() // Postgres ends the old session at last
	until("the parcel is booked once the old session is gone", 2)
	stop()
	stopSecond()
	wait()
	waitSecond()
}

// A dispatch names its parcel by a foreign key. Where one transaction
// updates a row twice, Postgres checks the row's foreign keys again at
// the second update, though no key changed, and that check waits on
// whoever holds the parent row for update. The runner updates the row
// twice in the claim's transaction (attempts, then claimed_at), in
// record's wherever record wrote the row first, and in each of the
// transactions that fail a row (attempts, then failed). So under a
// session's time limit a parcel locked for longer than three limits
// ends record's transaction and both that would fail the row, the one
// that calls neither failed nor recovery too, on the runner's own
// statement: the write is made and not recorded, the row is left
// claimed with nobody told, and act is called again at the lease's
// end, where 18.7 has the row failed and act called once.
func TestDev2226AParentRowLockedPastTheTimeLimit(t *testing.T) {
	// A session's limit, which ends the connection, and a statement's,
	// which cancels the wait (57014): the same end.
	for _, limit := range []string{"transaction_timeout", "statement_timeout"} {
		t.Run(limit, func(t *testing.T) { parentLocked(t, limit) })
	}
}

func parentLocked(t *testing.T, limit string) {
	s := open(t, 3, bookCourier(3).Queue())
	s.r.Db = kogo.NewDb(ctx, s.second(4, limit, "300"))
	s.parcel(1, "1 High St", true)
	holder, err := s.pool.Acquire(ctx) // a session of the application's, with no limit
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Release()
	e := s.r.Env
	e.act = func(label) Act[string] {
		if len(s.calls) == 1 { // while the first call is out, something locks the parcel
			if _, err := holder.Exec(ctx, "begin; select from parcel where id = '"+id(1)+"' for update"); err != nil {
				t.Error(err)
			}
		}
		return Act_Success[string]{Result: "T-1"}
	}
	s.r.Env = e
	s.want("the pass whose act made the write", s.at(0, "bookCourier"), Outcome_Broken)
	s.want("the row", s.row(1), "attempts 1 claimed next +0")
	s.want("alerts", len(s.alerts), 0)
	t.Logf("logged:\n%s%s", s.logged.String(), s.panics.String())
	s.want("a pass at the lease's end, the parcel still locked", s.at(3, "bookCourier"), Outcome_Broken)
	s.want("calls of act", len(s.calls), 1)
	if _, err := holder.Exec(ctx, "rollback"); err != nil {
		t.Fatal(err)
	}
	s.want("the next pass", s.at(6, "bookCourier"), Outcome_Done)
	s.want("writes made for one row whose first was answered Success", len(s.calls), 2)
	s.want("alerts", len(s.alerts), 0)
}
