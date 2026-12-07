package test

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// The sketch's (DEV-1622): what each finder says of each kind of
// write, on this repository's own schema, and where one sees less
// than another. The three give the same list for every write but
// two: a truncate, which only the snapshot sees, and a row that a
// policy hides from the role the runner reads as, which only the
// record sees, since a trigger is handed the row itself.
func TestWrote(t *testing.T) {
	ctx := context.Background()
	url := os.Getenv("KOGO_TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://kogo:kogo@127.0.0.1/kogo_test"
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	exec := func(db kogo.Db, sql string) func() rt.Unit {
		return func() rt.Unit {
			kogo.Db_Tx_Boolean_TxToA(db, nil, func(tx kogo.Tx) int32 { return kogo.Tx_Execute(tx, sql) })
			return rt.Unit{}
		}
	}
	cases := []struct{ what, sql, want string }{
		{"a row comes", "insert into shop values ('a.example'), ('b.example')", "+ shop, + shop"},
		{"a row goes", "delete from shop where domain = 'a.example'", "- shop"},
		{"a column changes, and one is written as it was", "update account set owner = 'ann', payee = payee", "account.owner = ann"},
		{"a long value is cut", "update account set owner = repeat('x', 50)", "account.owner = " + strings.Repeat("x", 40) + "…"},
		{"a key moves", "update shop set domain = 'c.example' where domain = 'b.example'", "+ shop, - shop"},
		{"a row with no key changes", "update ranked set k = -1 where id = 7", "+ ranked, - ranked"},
		{"a row comes and goes in one act", "insert into shop values ('d.example'); delete from shop where domain = 'd.example'", ""},
		{"a row changes twice", "update account set owner = 'bob'; update account set owner = 'cy'", "account.owner = cy"},
		{"a row is locked and not written", "select 1 from account for update", ""},
		{"a write is rolled back", "insert into shop values ('e.example'); select 1 / 0", ""},
		{"an unlisted table and column", "insert into session values ('00000000-0000-4000-8000-000000000001', 't', now()); update account set id = id + 0, payee = 'p'", ""},
		{"a row a policy hides from the runner's role", "insert into depot values ('north'); select set_config('parcels.depot', 'north', true); insert into pallet (id, depot) values ('00000000-0000-4000-8000-000000000002', 'north')", "+ depot, + pallet"},
		{"a truncate", "truncate shop", "- shop"},
	}
	defer func() { lists = nil; Template = ""; Unlisted = nil }()
	Unlisted = []string{"session", "account.payee"}
	Template = cfg.ConnConfig.Database + "_template"
	for _, find := range []string{"record", "versions", "snapshot"} {
		t.Setenv("KOGO_FIND", find)
		got := map[string]string{}
		lists = nil
		Register(List[struct{}]{Name: "wrote_test.kg", Tests: []Placed[struct{}]{
			Committing("says what each write left", "wrote_test.kg", 1, 1, func(db kogo.Db, _ struct{}) rt.Unit {
				exec(db, "insert into account values (1, 'al', 'pat')")()
				for _, c := range cases {
					func() {
						defer func() {
							if p := recover(); p != nil && c.what != "a write is rolled back" {
								panic(p)
							}
						}()
						got[c.what] = "not read"
						if c.what == "a write is rolled back" { // the act panics: read from the mark again
							mark := watching.finders[0]
							mark.mark(watching)
							func() { defer func() { recover() }(); exec(db, c.sql)() }()
							got[c.what] = strings.Join(lines(mark.find(watching)), ", ")
							return
						}
						got[c.what] = strings.Join(Wrote(db, exec(db, c.sql)), ", ")
					}()
				}
				return rt.Unit{}
			}),
		}})
		var out bytes.Buffer
		if failed := Run(ctx, pool, &out, struct{}{}); failed != 0 {
			t.Fatalf("%s: %d failed:\n%s", find, failed, &out)
		}
		for _, c := range cases {
			want := c.want
			if c.what == "a truncate" && find != "snapshot" {
				want = "" // not seen: no row trigger fires, and the rows as they were are gone with the file
			}
			if c.what == "a row a policy hides from the runner's role" && find != "record" {
				want = "+ depot" // the pallet is not read
			}
			if got[c.what] != want {
				t.Errorf("%s, %s: wrote gives %q, want %q", find, c.what, got[c.what], want)
			}
		}
	}
}
