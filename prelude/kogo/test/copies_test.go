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

// A committing test runs on a copy of the template made for it alone
// (DEV-1141, run 4 of 1 Dec 2026; research): what it commits stays to
// its end and no further, the copy carries the template's own
// settings, and it is dropped after. A run drops the copies that a
// run whose process is gone left, and no other; and with no template,
// or one the server has not, each committing test fails and says so.
func TestCommitting(t *testing.T) {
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
	template := cfg.ConnConfig.Database + "_template"
	left, live := template+"_4194305_1", template+"_1_1" // no pid is above 4194304; 1 is init's
	for _, name := range []string{left, live} {
		pool.Exec(ctx, "drop database if exists "+quote(name))
		if _, err := pool.Exec(ctx, "create database "+quote(name)+" template "+quote(template)); err != nil {
			t.Fatal(err)
		}
	}
	defer pool.Exec(ctx, "drop database if exists "+quote(live))

	var databases, settings []string
	var count func(db kogo.Db) int64 = func(db kogo.Db) int64 {
		return kogo.Db_Tx_Boolean_TxToA(db, nil, func(tx kogo.Tx) int64 {
			return kogo.Tx_Query(tx, "select count(*) from depot where name = 'committed'", func(scan kogo.Scan) (n int64) { scan(&n); return n })[0]
		})
	}
	Register(List[struct{}]{Name: "test.committing", Tests: []Placed[struct{}]{
		{Test: Committing("commits a row and reads it back", func(db kogo.Db, _ struct{}) rt.Unit {
			kogo.Db_Tx_Boolean_TxToA(db, nil, func(tx kogo.Tx) int32 {
				databases = append(databases, kogo.Tx_Query(tx, "select current_database()", func(scan kogo.Scan) (s string) { scan(&s); return s })[0])
				settings = append(settings, kogo.Tx_Query(tx, `select array_to_string(setconfig, ' ') from pg_db_role_setting s
					join pg_database d on d.oid = s.setdatabase where d.datname = current_database() and s.setrole = 0`,
					func(scan kogo.Scan) (s string) { scan(&s); return s })...)
				return kogo.Tx_Execute(tx, "insert into depot (name) values ('committed')")
			})
			if n := count(db); n != 1 {
				panic("the test's own commit is not seen")
			}
			return rt.Unit{}
		})},
		{Test: Committing("sees none of the test before it", func(db kogo.Db, _ struct{}) rt.Unit {
			if n := count(db); n != 0 {
				panic("a test sees the row the test before it committed")
			}
			return rt.Unit{}
		})},
	}})
	var out bytes.Buffer
	if failed := Run(ctx, pool, template, &out, struct{}{}); failed != 0 {
		t.Fatalf("%d failed:\n%s", failed, &out)
	}
	if len(databases) != 1 || !strings.HasPrefix(databases[0], template+"_") {
		t.Errorf("the test ran on %v, not a copy of %s", databases, template)
	}
	if strings.Join(settings, "") != "TimeZone=Pacific/Chatham" {
		t.Errorf("the copy has the settings %q, not the template's", settings)
	}
	rows, _ := pool.Query(ctx, "select datname from pg_database where datname = any($1) order by 1", append(databases, left, live))
	var stay []string
	for rows.Next() {
		var s string
		rows.Scan(&s)
		stay = append(stay, s)
	}
	if strings.Join(stay, " ") != live {
		t.Errorf("after the run the databases %v stand, want %s alone: the test's copy and the one a gone run left are dropped", stay, live)
	}

	for _, template := range []string{"", "kogo_test_no_such"} {
		out.Reset()
		if failed := Run(ctx, pool, template, &out, struct{}{}); failed != 2 || !strings.Contains(out.String(), "template") {
			t.Errorf("with template %q: %d failed, want 2 that name the template:\n%s", template, failed, &out)
		}
	}
	lists = nil
}
