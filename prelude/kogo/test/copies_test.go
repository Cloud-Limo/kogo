package test

import (
	"bytes"
	"context"
	"fmt"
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
// may not end, as an autovacuum worker's. A run marks its copies and
// drops those that a run whose process is gone left, one it was killed
// before it marked among them, though Postgres makes it still as the
// sweep begins, and no other database, not even one named as a copy
// is, where neither it nor its _0 is marked; and with
// no template, or one the server has not, each committing test fails
// and says what to change. So does the first of a run whose role may
// not copy the template: for want of createdb, or as another's.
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
	left, archive, live := template+"_4194305_1", template+"_4194305_2", template+"_1_1" // no pid is above 4194304; 1 is init's
	own, unmarked := template+"_4194306_0", template+"_4194306_1"                        // a run killed before it marked its test's copy
	for _, name := range []string{left, archive, live, own} {
		pool.Exec(ctx, "drop database if exists "+quote(name))
		if _, err := pool.Exec(ctx, "create database "+quote(name)+" template "+quote(template)); err != nil {
			t.Fatal(err)
		}
		defer pool.Exec(ctx, "drop database if exists "+quote(name))
		if name == archive {
			continue
		}
		if _, err := pool.Exec(ctx, "comment on database "+quote(name)+" is "+literal(copyMark)); err != nil {
			t.Fatal(err)
		}
	}

	var marked int64
	var databases, settings []string
	count := func(db kogo.Db) int64 {
		return kogo.Db_Tx(db, nil, func(tx kogo.Tx) int64 {
			return kogo.Tx_Query(tx, "select count(*) from shop where domain = 'committed'", func(scan kogo.Scan) (n int64) { scan(&n); return n })[0]
		})
	}
	defer func() { lists = nil; Template = "" }()
	Register(List[struct{}]{Name: "committing_test.kg", Tests: []Placed[struct{}]{
		Committing("commits a row and reads it back", "committing_test.kg", 1, 1, func(db kogo.Db, _ struct{}) rt.Unit {
			kogo.Db_Tx(db, nil, func(tx kogo.Tx) int32 {
				databases = append(databases, kogo.Tx_Query(tx, "select current_database()", func(scan kogo.Scan) (s string) { scan(&s); return s })[0])
				settings = append(settings, kogo.Tx_Query(tx, `select coalesce(r.rolname, '') || ' ' || array_to_string(setconfig, ' ')
					from pg_db_role_setting s join pg_database d on d.oid = s.setdatabase left join pg_roles r on r.oid = s.setrole
					where d.datname = current_database() order by 1`,
					func(scan kogo.Scan) (s string) { scan(&s); return s })...)
				marked = kogo.Tx_Query(tx, fmt.Sprintf("select count(*) from pg_database where starts_with(datname, '%s_%d_') and shobj_description(oid, 'pg_database') = '%s'", template, os.Getpid(), copyMark),
					func(scan kogo.Scan) (n int64) { scan(&n); return n })[0]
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
			other.Database = kogo.Db_Tx(db, nil, func(tx kogo.Tx) string {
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
	// Postgres is still making the unmarked copy when the sweep begins: it
	// is there only once the sweep waits to drop the run's own, which the
	// comment locks until then.
	pool.Exec(ctx, "drop database if exists "+quote(unmarked))
	defer pool.Exec(ctx, "drop database if exists "+quote(unmarked))
	making, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := making.Exec(ctx, "comment on database "+quote(own)+" is "+literal(copyMark)); err != nil {
		t.Fatal(err)
	}
	made := make(chan error, 1)
	go func() {
		defer making.Rollback(ctx)
		for waits, n := false, 0; !waits && n < 500; n++ {
			time.Sleep(10 * time.Millisecond)
			pool.QueryRow(ctx, "select exists (select from pg_locks l join pg_database d on d.oid = l.objid where not granted and datname = $1)", own).Scan(&waits)
		}
		_, err := pool.Exec(ctx, "create database "+quote(unmarked)+" template "+quote(template))
		made <- err
	}()
	var out bytes.Buffer
	Template = template
	failed := Run(ctx, pool, &out, struct{}{})
	if err := <-made; err != nil {
		t.Fatal(err)
	}
	if failed != 0 {
		t.Fatalf("%d failed:\n%s", failed, &out)
	}
	if len(databases) != 1 || !strings.HasPrefix(databases[0], template+"_") {
		t.Errorf("the test ran on %v, not a copy of %s", databases, template)
	}
	if marked != 2 {
		t.Errorf("%d of the run's databases are marked, want 2: its own copy of the template and the test's", marked)
	}
	if strings.Join(settings, "; ") != ` TimeZone=Pacific/Chatham; kogo search_path="$user", public` {
		t.Errorf("the copy has the settings %q, not the template's", settings)
	}
	rows, _ := pool.Query(ctx, "select datname from pg_database where datname = any($1) order by 1", append(databases, left, archive, live, own, unmarked))
	var stay []string
	for rows.Next() {
		var s string
		rows.Scan(&s)
		stay = append(stay, s)
	}
	if strings.Join(stay, " ") != live+" "+archive {
		t.Errorf("after the run the databases %v stand, want %s and %s: the test's copy and those that gone runs left are dropped, and no other", stay, live, archive)
	}

	cfg = cfg.Copy()
	cfg.ConnConfig.User, cfg.ConnConfig.Password = "kogo_other", "kogo_other"
	other, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	for _, c := range []struct {
		pool           *pgxpool.Pool
		template, says string
		times          int
	}{
		{pool, "", "set test.Template", 3},
		{pool, "kogo_test_no_such", "which the database server has not", 3},
		{pool, "postgres", `alter database \"postgres\" is_template true`, 1},
		{other, template, "alter role ... createdb", 1},
	} {
		out.Reset()
		Template = c.template
		if failed := Run(ctx, c.pool, &out, struct{}{}); failed != 3 || strings.Count(out.String(), c.says) != c.times {
			t.Errorf("with template %q: %d failed, want 3, %d of them saying %q:\n%s", c.template, failed, c.times, c.says, &out)
		}
	}
}
