package rpc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Cloud-Limo/kogo/internal/testdb"
	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// Where one transaction tells a test of an operation otherwise
// (DEV-1141, run 3 of 1 Dec 2026): research. Each case is one call,
// or two, run three ways through Within, which differ in the Db
// alone: the server's, on transactions of the pool that commit; in a
// test's transaction with each of the server's a savepoint and
// nothing more (kogo.SavepointsOf); and as a test's call runs it
// (kogo.Within).

// A desk is the environment of the operations below: what another
// session does while an operation is out, and the pool it does it on.
type desk struct {
	pool      *pgxpool.Pool
	meanwhile func()
	attempts  *int
}

func scalar[T any](tx kogo.Tx, sql string, args ...any) T {
	return kogo.Tx_QuerySingle(tx, sql, func(s kogo.Scan) (v T) { s(&v); return }, args...)
}

func right[A any](a A) kogo.Either[string, A] { return kogo.Either_Right[A]{Value: a} }

// The gates: one enters the depot its request names, a setting made
// local to the transaction, and one forgot to.
func enters(tx kogo.Tx, _ desk, r Request) kogo.Either[string, kogo.Tx] {
	kogo.Tx_Execute(tx, "select set_config('parcels.depot', $1, true)", *Request_Header(r, "X-Depot"))
	return right(tx)
}

func forgets(tx kogo.Tx, _ desk, _ Request) kogo.Either[string, kogo.Tx] { return right(tx) }

func pallets(_ desk, tx kogo.Tx, _ rt.Unit) kogo.Either[string, int32] {
	return right(scalar[int32](tx, "select count(*)::int from pallet"))
}

// It writes, and then refuses.
func writesThenRefuses(tx kogo.Tx, _ desk, _ Request, _ rt.Unit) kogo.Either[string, int32] {
	kogo.Tx_Execute(tx, "insert into depot (name) values ('written')")
	return kogo.Either_Left[string]{Value: "No."}
}

// It leaves a session with no clerk, which a deferred constraint
// refuses at the commit.
func orphans(tx kogo.Tx, _ desk, _ Request, _ rt.Unit) kogo.Either[string, int32] {
	return right(kogo.Tx_Execute(tx, "insert into desk_session (token, clerk) values ($1, 'nobody')", kogo.NewId()))
}

// It reads the count of a clerk's tries, lets another session in, and
// writes one more than it read.
func counts(tx kogo.Tx, e desk, _ Request, _ rt.Unit) kogo.Either[string, int32] {
	*e.attempts++
	n := scalar[int32](tx, "select rebooks from clerk where name = 'ann'")
	if *e.attempts == 1 {
		e.meanwhile()
	}
	kogo.Tx_Execute(tx, "update clerk set rebooks = $1 where name = 'ann'", n+1)
	return right(n + 1)
}

// It reads twice, with another session in between.
func readsTwice(tx kogo.Tx, e desk, _ Request, _ rt.Unit) kogo.Either[string, string] {
	before := scalar[int32](tx, "select rebooks from clerk where name = 'ann'")
	e.meanwhile()
	return right(fmt.Sprintf("%d then %d", before, scalar[int32](tx, "select rebooks from clerk where name = 'ann'")))
}

func bumps(tx kogo.Tx, _ desk, _ Request, _ rt.Unit) kogo.Either[string, int32] {
	return right(kogo.Tx_Execute(tx, "update clerk set rebooks = rebooks + 1 where name = 'ann'"))
}

// It takes a Db: one transaction, a pause, and another, and says
// whether now() moved between them.
func twoTransactions(db kogo.Db, _ desk, _ Request, _ rt.Unit) kogo.Either[string, string] {
	no := false
	now := func(tx kogo.Tx) time.Time { return scalar[time.Time](tx, "select now()") }
	first := kogo.Db_Tx_Boolean_TxToA(db, &no, now)
	time.Sleep(2 * time.Millisecond)
	if kogo.Db_Tx_Boolean_TxToA(db, &no, now).After(first) {
		return right("two instants")
	}
	return right("one instant")
}

// It takes a Db: it counts the try of the clerk its request names in
// a transaction of its own, and writes a line in a second.
func tries(db kogo.Db, _ desk, r Request, _ rt.Unit) kogo.Either[string, int32] {
	no := false
	name := *Request_Header(r, "X-Clerk")
	n := kogo.Db_Tx_Boolean_TxToA(db, &no, func(tx kogo.Tx) int32 {
		return kogo.Tx_Execute(tx, "update clerk set rebooks = rebooks + 1 where name = $1", name)
	})
	if n == 0 {
		return kogo.Either_Left[string]{Value: "Nobody called " + name + " works here."}
	}
	return right(kogo.Db_Tx_Boolean_TxToA(db, &no, func(tx kogo.Tx) int32 {
		return kogo.Tx_Execute(tx, "insert into depot (name) values ('tried by ' || $1)", name)
	}))
}

var counter = Unserved[desk]{operations: []Operation[desk]{
	Gated("entered", true, Shared[rt.Unit](enters), pallets),
	Gated("forgot", true, Shared[rt.Unit](forgets), pallets),
	Tx("writesThenRefuses", false, writesThenRefuses),
	Tx("orphans", false, orphans),
	Tx("counts", true, counts),
	Tx("readsTwice", false, readsTwice),
	Tx("bumps", false, bumps),
	Db("twoTransactions", twoTransactions),
	Db("tries", tries),
}}

// called runs one operation of counter over db and says how it ended.
func called[A any](db kogo.Db, e desk, r Request, name string) (said string) {
	defer func() {
		if p := recover(); p != nil {
			var pg *pgconn.PgError
			if err, ok := p.(error); ok && errors.As(err, &pg) {
				said = "Postgres's " + pg.Code
			} else if s := fmt.Sprint(p); strings.Contains(s, "would be answered 503") {
				said = "503"
			} else {
				said = "panic: " + s
			}
		}
	}()
	c := Within(db, e, r, UnservedRow[rt.Unit, A](counter, name), rt.Unit{})
	if c.Refused {
		return "refused"
	}
	return fmt.Sprint(c.Value)
}

func TestOneTransactionCall(t *testing.T) {
	url := os.Getenv("KOGO_TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://kogo:kogo@127.0.0.1/kogo_test"
	}
	t.Setenv("DATABASE_URL", url)
	ctx := context.Background()
	pool, drop := testdb.Open(ctx, "../../../testdata/schema.sql")
	defer drop()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("alter table desk_session alter constraint desk_session_clerk_fkey deferrable initially deferred")
	// What the database began with, committed: a depot and a clerk.
	base := func() {
		exec("truncate desk_session, pallet, clerk, depot")
		exec("insert into depot (name) values ('north'); insert into clerk (name, depot) values ('ann', 'north')")
	}
	attempts := 0
	e := desk{pool: pool, meanwhile: func() {}, attempts: &attempts}
	from := func(header, value string) Request { return NewRequest("127.0.0.1", []string{header, value}, nil) }
	// three runs block three ways. fixture is the test's own rows:
	// committed first for the server, written in the test's
	// transaction for the other two. block is handed the Db, and reads
	// the database after its calls through q.
	type block func(db kogo.Db, q func(sql string) string) string
	three := func(fixture func(kogo.Tx), run block) [3]string {
		t.Helper()
		var got [3]string
		no := false
		base()
		attempts = 0
		db := kogo.NewDb(ctx, pool)
		kogo.Db_Tx_Boolean_TxToA(db, &no, func(tx kogo.Tx) rt.Unit { fixture(tx); return rt.Unit{} })
		got[0] = run(db, func(sql string) string {
			return kogo.Db_Tx_Boolean_TxToA(db, &no, func(tx kogo.Tx) string { return scalar[string](tx, sql) })
		})
		for i, within := range []func(kogo.Tx) kogo.Db{kogo.SavepointsOf, kogo.Within} {
			base()
			attempts = 0
			kogo.RolledBack(db, func(tx kogo.Tx) {
				fixture(tx)
				got[i+1] = run(within(tx), func(sql string) string { return scalar[string](tx, sql) })
			})
		}
		return got
	}
	nothing := func(kogo.Tx) {}
	// Another session, on a connection of its own.
	other := func(sql string) string {
		conn, err := pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Release()
		if _, err := conn.Exec(ctx, "set lock_timeout = '200ms'"); err != nil {
			t.Fatal(err)
		}
		defer conn.Exec(ctx, "reset lock_timeout")
		var pg *pgconn.PgError
		if _, err := conn.Exec(ctx, sql); errors.As(err, &pg) && pg.Code == "55P03" {
			return "waits out its lock timeout"
		} else if err != nil {
			t.Fatal(err)
		}
		return "writes at once"
	}
	bump := func() { other("update clerk set rebooks = rebooks + 10 where name = 'ann'") }
	enterAndLoad := func(tx kogo.Tx) {
		kogo.Tx_Execute(tx, "select set_config('parcels.depot', 'north', true)")
		kogo.Tx_Execute(tx, "insert into pallet (id, depot) values ($1, 'north')", kogo.NewId())
	}
	for _, c := range []struct {
		name    string
		fixture func(kogo.Tx)
		run     block
		want    [3]string // the server, savepoints alone, a test's call
	}{
		{"a gate that forgot to enter its depot, the test having entered to write its pallet", enterAndLoad,
			func(db kogo.Db, _ func(string) string) string {
				return called[int32](db, e, from("X-Depot", "north"), "forgot")
			},
			[3]string{"0", "1", "0"}},
		{"the same gate, after a call whose gate entered", enterAndLoad,
			func(db kogo.Db, _ func(string) string) string {
				return called[int32](db, e, from("X-Depot", "north"), "entered") + ", then " + called[int32](db, e, from("X-Depot", "north"), "forgot")
			},
			[3]string{"1, then 0", "1, then 1", "1, then 0"}},
		{"the test's own read of its pallet after a call, having entered before it", enterAndLoad,
			func(db kogo.Db, q func(string) string) string {
				called[int32](db, e, from("X-Depot", "south"), "entered")
				return q("select count(*)::text from pallet")
			},
			[3]string{"0", "0", "0"}}, // the server's reader never entered; the savepoint's is left in south; the call's is reset
		{"a call that wrote and then refused", nothing,
			func(db kogo.Db, q func(string) string) string {
				return called[int32](db, e, from("X", ""), "writesThenRefuses") + ", " + q("select count(*)::text from depot where name = 'written'") + " written"
			},
			[3]string{"refused, 0 written", "refused, 0 written", "refused, 0 written"}},
		{"a deferred constraint that the call's commit breaks", nothing,
			func(db kogo.Db, _ func(string) string) string { return called[int32](db, e, from("X", ""), "orphans") },
			[3]string{"Postgres's 23503", "1", "Postgres's 23503"}},
		{"another session commits while a SerializableTx operation is out, which then writes what it read", nothing,
			func(db kogo.Db, q func(string) string) string {
				q("select count(*)::text from clerk") // a test has read before it calls
				e := e
				e.meanwhile = bump
				return called[int32](db, e, from("X", ""), "counts") + fmt.Sprintf(" in %d", attempts)
			},
			[3]string{"11 in 2", "Postgres's 40001 in 1", "Postgres's 40001 in 1"}},
		{"another session commits between two reads of a Tx operation", nothing,
			func(db kogo.Db, q func(string) string) string {
				q("select count(*)::text from clerk")
				e := e
				e.meanwhile = bump
				return called[string](db, e, from("X", ""), "readsTwice")
			},
			[3]string{"0 then 10", "0 then 0", "0 then 0"}},
		{"another session writes the row a call wrote, after the call", nothing,
			func(db kogo.Db, _ func(string) string) string {
				called[int32](db, e, from("X", ""), "bumps")
				return other("update clerk set rebooks = 0 where name = 'ann'")
			},
			[3]string{"writes at once", "waits out its lock timeout", "waits out its lock timeout"}},
		{"now() in the two transactions of a Db operation", nothing,
			func(db kogo.Db, _ func(string) string) string {
				return called[string](db, e, from("X", ""), "twoTransactions")
			},
			[3]string{"two instants", "one instant", "one instant"}},
	} {
		if got := three(c.fixture, c.run); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}

	// A Db operation in a test, nesting and committing: the same test
	// with the Db a test's call hands (kogo.Within) and with the
	// pool's, as spec.md 16.2 has a Db that the environment holds.
	// The test writes a clerk, calls tries for her and reads her count.
	both := func(name string, fixture func(kogo.Tx), limit time.Duration, want [2]string) {
		t.Helper()
		var got [2]string
		for i, commits := range []bool{false, true} {
			base()
			kogo.RolledBack(kogo.NewDb(ctx, pool), func(tx kogo.Tx) {
				fixture(tx)
				db := kogo.Within(tx)
				r := from("X-Clerk", "bea")
				if commits {
					db = kogo.NewDb(ctx, pool)
					limited, cancel := context.WithTimeout(ctx, limit)
					defer cancel()
					r = Request{r.r.WithContext(limited)}
				}
				got[i] = called[int32](db, e, r, "tries")
				if !strings.HasPrefix(got[i], "5") { // the test's transaction goes on
					got[i] += fmt.Sprintf(", her count reads %s", scalar[string](tx, "select coalesce((select rebooks::text from clerk where name = 'bea'), 'no row')"))
				}
			})
			var left int
			pool.QueryRow(ctx, "select count(*) from depot where name like 'tried by%'").Scan(&left)
			got[i] += fmt.Sprintf(", %d rows left after the test", left)
		}
		if got != want {
			t.Errorf("%s:\n got %q\nwant %q", name, got, want)
		}
	}
	both("the test's own clerk", func(tx kogo.Tx) {
		kogo.Tx_Execute(tx, "insert into clerk (name, depot) values ('bea', 'north')")
	}, time.Second, [2]string{"1, her count reads 1, 0 rows left after the test", "refused, her count reads 0, 0 rows left after the test"})
	// A clerk the database began with, whom the test has changed.
	exec("insert into depot (name) values ('east'); insert into clerk (name, depot) values ('bea', 'east')")
	keep := base
	base = func() { exec("delete from depot where name like 'tried by%'; update clerk set rebooks = 0") }
	both("a clerk the database began with, whom the test has written to", func(tx kogo.Tx) {
		kogo.Tx_Execute(tx, "update clerk set manager = true where name = 'bea'")
	}, 300*time.Millisecond, [2]string{"1, her count reads 1, 0 rows left after the test", "503, 0 rows left after the test"})
	both("a clerk the database began with, whom the test has only read", func(tx kogo.Tx) {
		scalar[string](tx, "select depot from clerk where name = 'bea'")
	}, time.Second, [2]string{"1, her count reads 1, 0 rows left after the test", "1, her count reads 0, 1 rows left after the test"})
	base = keep
}
