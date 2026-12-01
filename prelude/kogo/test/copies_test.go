package test

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// A committing test runs on a copy of the template made for it alone
// (spec/16-tests.md 16.2): it commits in two transactions and reads back what
// it committed, which is not there for the next test; the copy
// carries the template's own settings, and is dropped after, ending
// the test's own sessions and waiting for one that the tests' role
// may not end, as an autovacuum worker's. A run drops the copies that
// a run whose process is gone left, and no other; and with no
// template, or one the server has not, each committing test fails and
// says what to change.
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
	count := func(db kogo.Db) int64 {
		return kogo.Db_Tx_Boolean_TxToA(db, nil, func(tx kogo.Tx) int64 {
			return kogo.Tx_Query(tx, "select count(*) from shop where domain = 'committed'", func(scan kogo.Scan) (n int64) { scan(&n); return n })[0]
		})
	}
	defer func() { lists = nil; Template = "" }()
	Register(List[struct{}]{Name: "committing_test.kg", Tests: []Placed[struct{}]{
		Committing("commits a row and reads it back", "committing_test.kg", 1, 1, func(db kogo.Db, _ struct{}) rt.Unit {
			kogo.Db_Tx_Boolean_TxToA(db, nil, func(tx kogo.Tx) int32 {
				databases = append(databases, kogo.Tx_Query(tx, "select current_database()", func(scan kogo.Scan) (s string) { scan(&s); return s })[0])
				settings = append(settings, kogo.Tx_Query(tx, `select coalesce(r.rolname, '') || ' ' || array_to_string(setconfig, ' ')
					from pg_db_role_setting s join pg_database d on d.oid = s.setdatabase left join pg_roles r on r.oid = s.setrole
					where d.datname = current_database() order by 1`,
					func(scan kogo.Scan) (s string) { scan(&s); return s })...)
				return kogo.Tx_Execute(tx, "insert into shop (domain) values ('committed')")
			})
			if n := count(db); n != 1 {
				panic("the test's own commit is not seen")
			}
			return rt.Unit{}
		}),
		Committing("sees none of the test before it", "committing_test.kg", 1, 1, func(db kogo.Db, _ struct{}) rt.Unit {
			if n := count(db); n != 0 {
				panic("a test sees the row the test before it committed")
			}
			return rt.Unit{}
		}),
		Committing("leaves a session its role may not end", "committing_test.kg", 1, 1, func(db kogo.Db, _ struct{}) rt.Unit {
			other := cfg.ConnConfig.Copy()
			other.User, other.Password = "kogo_other", "kogo_other"
			other.Database = kogo.Db_Tx_Boolean_TxToA(db, nil, func(tx kogo.Tx) string {
				return kogo.Tx_Query(tx, "select current_database()", func(scan kogo.Scan) (s string) { scan(&s); return s })[0]
			})
			own := cfg.ConnConfig.Copy()
			own.Database = other.Database
			conn, err := pgx.ConnectConfig(ctx, other)
			if err == nil {
				_, err = pgx.ConnectConfig(ctx, own)
			}
			if err != nil {
				panic(err)
			}
			time.AfterFunc(300*time.Millisecond, func() { conn.Close(ctx) })
			return rt.Unit{}
		}),
	}})
	var out bytes.Buffer
	Template = template
	if failed := Run(ctx, pool, &out, struct{}{}); failed != 0 {
		t.Fatalf("%d failed:\n%s", failed, &out)
	}
	if len(databases) != 1 || !strings.HasPrefix(databases[0], template+"_") {
		t.Errorf("the test ran on %v, not a copy of %s", databases, template)
	}
	if strings.Join(settings, "; ") != ` TimeZone=Pacific/Chatham; kogo search_path="$user", public` {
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

	for template, says := range map[string]string{"": "set test.Template", "kogo_test_no_such": "which the database server has not"} {
		out.Reset()
		Template = template
		if failed := Run(ctx, pool, &out, struct{}{}); failed != 3 || strings.Count(out.String(), says) != 3 {
			t.Errorf("with template %q: %d failed, want 3 that say %q:\n%s", template, failed, says, &out)
		}
	}
}
