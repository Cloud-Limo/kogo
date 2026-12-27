package test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/prelude/kogo/work"
	"github.com/Cloud-Limo/kogo/rt"
)

// What a window of the record says of each kind of write, on this
// repository's own schema (spec/16-tests.md 16.7): a row that came or
// went, a column that changed, a key that moved, a row with no key, a
// write undone by a later one or rolled back, what Unlisted names, and
// a row a policy hides from the test's role, which the trigger is
// handed itself. A truncate is not seen. The run's own copy of the
// template is dropped at its end.
func TestRecord(t *testing.T) {
	ctx := context.Background()
	pool, template := recordPool(t)
	exec := func(db kogo.Db, sql string) {
		kogo.Db_Tx(db, nil, func(tx kogo.Tx) int32 { return kogo.Tx_Execute(tx, sql) })
	}
	cases := []struct{ what, sql, want string }{
		{"a row comes", "insert into shop values ('a.example'), ('b.example')", "+ shop, + shop"},
		{"a row goes", "delete from shop where domain = 'a.example'", "- shop"},
		{"a column changes, and one is written as it was", "update account set owner = 'ann', payee = payee", "account.owner = ann"},
		{"a long value is cut", "update account set owner = repeat('x', 50)", "account.owner = " + strings.Repeat("x", 40) + "…"},
		{"a key moves", "update shop set domain = 'c.example' where domain = 'b.example'", "+ shop, - shop"},
		{"a row with no key changes", "update ranked set k = -1 where id = 7", "+ ranked, - ranked"},
		{"a row comes and goes", "insert into shop values ('d.example'); delete from shop where domain = 'd.example'", ""},
		{"a row changes twice", "update account set owner = 'bob'; update account set owner = 'cy'", "account.owner = cy"},
		{"a row is locked and not written", "select 1 from account for update", ""},
		{"a write is rolled back", "insert into shop values ('e.example'); select 1 / 0", ""},
		{"an unlisted table and column", "insert into session values ('00000000-0000-4000-8000-000000000001', 't', now()); update account set payee = 'p'", ""},
		{"a row a policy hides from the test's role", "insert into depot values ('north'); select set_config('parcels.depot', 'north', true); insert into pallet (id, depot) values ('00000000-0000-4000-8000-000000000002', 'north')", "+ depot, + pallet"},
		{"a truncate", "truncate shop", ""},
	}
	got := map[string]string{}
	defer func() { lists = nil; Template = ""; Unlisted = nil }()
	Unlisted = []string{"session", "account.payee"}
	Template = template
	var own string
	Register(List[struct{}]{Name: "wrote_test.kg", Tests: []Placed[struct{}]{
		Committing("says what each write left", "wrote_test.kg", 1, 1, func(db kogo.Db, _ struct{}) rt.Unit {
			exec(db, "insert into account values (1, 'al', 'pat')")
			for _, c := range cases {
				w := open(held{name: "q", queue: true})
				func() {
					defer func() { recover() }()
					exec(db, c.sql)
				}()
				w.shut(true)
				got[c.what] = strings.Join(w.lines(), ", ")
			}
			own = writes.watching.pool.Config().ConnConfig.Database
			return rt.Unit{}
		}),
	}})
	var out bytes.Buffer
	if failed := Run(ctx, pool, &out, struct{}{}); failed != 0 {
		t.Fatalf("%d failed:\n%s", failed, &out)
	}
	for _, c := range cases {
		if got[c.what] != c.want {
			t.Errorf("%s: the window gives %q, want %q", c.what, got[c.what], c.want)
		}
	}
	var stand bool
	pool.QueryRow(ctx, "select exists (select from pg_database where datname = $1)", fmt.Sprintf("%s_%d_0", template, os.Getpid())).Scan(&stand)
	if own == "" || stand {
		t.Errorf("the test ran on %q, and the run's own copy of the template stands after it: %v", own, stand)
	}
}

// What a call's answer says it wrote, and what refused() holds it to:
// nothing, or what it names. A stand-in's first block, run while the
// call is out, writes as the test, and what the call wrote before it
// stays the call's: desk.aside committed it, and writes again after;
// desk.asks and desk.asksUnread have it in a transaction still open;
// and desk.waits wrote nothing. A call the block makes lists its own
// write, and not the outer call's, which commits after it. With Unread
// set, an operation that wrote and whose list no answered call's
// wrote() read fails the run at the first test it wrote in; a refusal's
// list does not count, nor a list with no line, and a refusal's write is
// not ledgered: desk.count wrote only in refusals. A queue whose pass wrote is held so too, by
// served.wrote(): bookCourier's is read and queueParcel's is not.
func TestCallWrote(t *testing.T) {
	ctx := context.Background()
	pool, template := recordPool(t)
	exec := func(db kogo.Db, sql string) {
		kogo.Db_Tx(db, nil, func(tx kogo.Tx) int32 { return kogo.Tx_Execute(tx, sql) })
	}
	// call stands for Call: a window round an act, named for its
	// operation.
	call := func(db kogo.Db, op, sql string, refused bool) Called[int32] {
		w := open(held{name: op})
		if op == "desk.aside" {
			exec(db, sql)
			sql = "select 1"
		}
		kogo.Db_Tx(db, nil, func(tx kogo.Tx) int32 {
			n := kogo.Tx_Execute(tx, sql)
			if strings.HasPrefix(op, "desk.as") || op == "desk.waits" {
				aside(func() { exec(db, "insert into depot values (gen_random_uuid()::text)") })
			}
			return n
		})
		if op == "desk.aside" {
			exec(db, "insert into account values (1, 'al', 'pat')")
		}
		w.shut(!refused)
		if refused {
			return Called_Refused{w: w, Message: "no"}
		}
		return Called_Ok[int32]{w: w, Value: 1}
	}
	// inner is a call made in the first block of another, whose write
	// commits after it.
	inner := func(db kogo.Db) (made Called[int32]) {
		w := open(held{name: "desk.add"})
		kogo.Db_Tx(db, nil, func(tx kogo.Tx) int32 {
			n := kogo.Tx_Execute(tx, "insert into shop values ('k.example')")
			aside(func() { made = call(db, "desk.add", "insert into depot values ('k')", false) })
			return n
		})
		w.shut(true)
		return made
	}
	// pass stands for Serve: a window round a pass of a queue.
	pass := func(db kogo.Db, queue, sql string) work.Served {
		w := open(held{name: queue, queue: true})
		exec(db, sql)
		w.shut(true)
		return work.Marked(work.Served{}, w)
	}
	failed := func(f func()) (message string) {
		defer func() { message = fmt.Sprint(recover()) }()
		f()
		return "<nil>"
	}
	var got []string
	defer func() { lists = nil; Template = ""; Unread = false }()
	Template = template
	Register(List[struct{}]{Name: "calls_test.kg", Tests: []Placed[struct{}]{
		Committing("says what calls wrote", "calls_test.kg", 3, 1, func(db kogo.Db, _ struct{}) rt.Unit {
			got = append(got,
				strings.Join(Called_Wrote[int32](call(db, "desk.add", "insert into shop values ('a.example')", false)), ", "),
				strings.Join(Called_Wrote[int32](call(db, "desk.aside", "insert into shop values ('z.example')", false)), ", "),
				strings.Join(Called_Wrote[int32](call(db, "desk.asks", "insert into shop values ('b.example')", false)), ", "),
				strings.Join(Called_Wrote[int32](call(db, "desk.waits", "select 1", false)), ", "),
				failed(func() {
					Called_Refused_fun[int32](call(db, "desk.asks", "delete from shop where domain = 'b.example'", true), nil)
				}),
				strings.Join(Called_Wrote[int32](call(db, "desk.read", "select 1", false)), ", "),
				failed(func() {
					Called_Refused_fun[int32](call(db, "desk.count", "insert into shop values ('c.example')", true), nil)
				}),
				failed(func() {
					Called_Refused_fun[int32](call(db, "desk.count", "insert into shop values ('d.example')", true), &kogo.List[string]{"+ shop"})
				}),
				failed(func() {
					Called_Refused_fun[int32](call(db, "desk.count", "update shop set domain = 'e.example' where domain = 'd.example'", true), &kogo.List[string]{"+ shop"})
				}),
				failed(func() { Called_Refused_fun[int32](call(db, "desk.none", "select 1", true), nil) }),
				strings.Join(Called_Wrote[int32](call(db, "desk.unread", "delete from shop where domain = 'a.example'", true)), ", "),
				strings.Join(Served_Wrote(pass(db, "bookCourier", "insert into shop values ('g.example')")), ", "),
				strings.Join(Called_Wrote[int32](inner(db)), ", "),
			)
			return rt.Unit{}
		}),
		Committing("writes again", "calls_test.kg", 9, 1, func(db kogo.Db, _ struct{}) rt.Unit {
			call(db, "desk.unread", "insert into shop values ('f.example')", false)
			Called_Wrote[int32](call(db, "desk.unread", "delete from shop where domain = 'f.example'", true))
			call(db, "desk.waits", "select 1", false)
			call(db, "desk.asksUnread", "insert into shop values ('j.example')", false)
			pass(db, "queueParcel", "insert into shop values ('h.example')")
			pass(db, "bookCourier", "insert into shop values ('i.example')")
			return rt.Unit{}
		}),
	}})
	for _, unread := range []bool{false, true} {
		got = nil
		Unread = unread
		var out bytes.Buffer
		n := Run(ctx, pool, &out, struct{}{})
		want := []string{"+ shop", "+ account, + shop", "+ shop", "", // the first block's depot is the test's
			"the call was refused and wrote - shop: a refusal writes nothing, and where this one must, say what it writes: .refused(wrote = listOf(\"- shop\"))",
			"",
			"the call was refused and wrote + shop: a refusal writes nothing, and where this one must, say what it writes: .refused(wrote = listOf(\"+ shop\"))",
			"<nil>",
			"the call was refused and wrote [+ shop, - shop], not [+ shop]",
			"<nil>",
			"- shop",
			"+ shop",
			"+ depot"} // and not the outer call's shop
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("Unread %v: got\n%s\nwant\n%s", unread, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		wantOut := "2 tests ran, and all passed\n"
		if unread {
			wantOut = `{"file":"calls_test.kg","line":9,"column":1,"code":"unread-writes","test":"writes again","message":"desk.asksUnread wrote in 1 test, this one, and no test reads what a call of it wrote: give it a test that asserts on what .wrote() gives","at":""}
{"file":"calls_test.kg","line":9,"column":1,"code":"unread-writes","test":"writes again","message":"desk.unread wrote in 1 test, this one, and no test reads what a call of it wrote: give it a test that asserts on what .wrote() gives","at":""}
{"file":"calls_test.kg","line":9,"column":1,"code":"unread-writes","test":"writes again","message":"queue queueParcel wrote in 1 test, this one, and no test reads what a pass of it wrote: give it a test that asserts on what served.wrote() of a pass of serve or serveEach gives","at":""}
`
		}
		if out.String() != wantOut || n != strings.Count(wantOut, "{") {
			t.Errorf("Unread %v: %d failed, want %d:\n%s\nwant\n%s", unread, n, strings.Count(wantOut, "{"), &out, wantOut)
		}
	}
}

// A call that panics leaves no window open past its test: a plain test
// after it runs a stand-in's first block on its own.
func TestPanicShutsNoWindow(t *testing.T) {
	ctx := context.Background()
	pool, template := recordPool(t)
	ran := false
	defer func() { lists = nil; Template = "" }()
	Template = template
	Register(List[struct{}]{Name: "panic_test.kg", Tests: []Placed[struct{}]{
		Committing("panics in a call", "panic_test.kg", 1, 1, func(db kogo.Db, _ struct{}) rt.Unit {
			open(held{name: "desk.add"})
			panic("the server answered 500")
		}),
		Rolled("runs a first block after it", "panic_test.kg", 5, 1, func(kogo.Tx, struct{}) rt.Unit {
			aside(func() { ran = true })
			return rt.Unit{}
		}),
	}})
	var out bytes.Buffer
	if failed := Run(ctx, pool, &out, struct{}{}); failed != 1 || !ran {
		t.Errorf("%d failed, want 1; the first block ran: %v\n%s", failed, ran, &out)
	}
}

// recordPool is a pool on this repository's test database, and the
// template its committing tests are copied from.
func recordPool(t *testing.T) (*pgxpool.Pool, string) {
	url := os.Getenv("KOGO_TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://kogo:kogo@127.0.0.1/kogo_test"
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool, cfg.ConnConfig.Database + "_template"
}
