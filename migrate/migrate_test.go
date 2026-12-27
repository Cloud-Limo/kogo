package migrate

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

var schemas atomic.Int32

// connect gives a connection to the test database whose tables are a
// schema of the test's own, dropped at its end.
func connect(t *testing.T) *pgx.Conn {
	ctx := context.Background()
	cfg, err := pgx.ParseConfig(cmp.Or(os.Getenv("KOGO_TEST_DATABASE_URL"), "postgres://kogo:kogo@127.0.0.1/kogo_test"))
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("migrate_%d_%d", os.Getpid(), schemas.Add(1))
	cfg.RuntimeParams["search_path"] = schema
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, "drop schema if exists "+schema+" cascade; create schema "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		conn.Close(ctx)
		// On another connection: a test's timeout may have closed conn.
		last, err := pgx.ConnectConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer last.Close(ctx)
		if _, err := last.Exec(ctx, "drop schema "+schema+" cascade"); err != nil {
			t.Error(err)
		}
	})
	return conn
}

// write puts each file in dir, removing those whose text is "".
func write(t *testing.T, dir string, files map[string]string) {
	for name, text := range files {
		path := filepath.Join(dir, name)
		var err error
		if text == "" {
			err = os.Remove(path)
		} else {
			err = os.WriteFile(path, []byte(text), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

var clock = func() time.Time { return time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC) }

func run(t *testing.T, conn *pgx.Conn, dir string) ([]string, []Error) {
	t.Helper()
	applied, faults, err := Run(context.Background(), conn, dir, clock)
	if err != nil {
		t.Fatal(err)
	}
	return applied, faults
}

// records gives the table's rows, each "file checksum", in order.
func records(t *testing.T, conn *pgx.Conn) []string {
	t.Helper()
	rows, _ := conn.Query(context.Background(), "select file || ' ' || checksum from kogo_migration where applied = $1 order by file", clock())
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// A fresh database gets every file, numbered in order and views.sql
// last; a second run applies none; a changed views.sql alone is
// applied again.
func TestApply(t *testing.T) {
	conn, dir := connect(t), t.TempDir()
	write(t, dir, map[string]string{
		"2_more.sql":   "insert into thing values (2);",
		"010_late.sql": "insert into thing values (10);",
		"001_a.sql":    "create table thing (n int not null);\ninsert into thing values (1);",
		"views.sql":    "create or replace view things as select n from thing;",
		"README.md":    "not a migration",
	})
	applied, faults := run(t, conn, dir)
	if want := []string{"001_a.sql", "2_more.sql", "010_late.sql", "views.sql"}; faults != nil || !slices.Equal(applied, want) {
		t.Fatalf("applied %v, faults %v; want %v", applied, faults, want)
	}
	var ns []int32
	rows, _ := conn.Query(context.Background(), "select n from things order by n")
	ns, err := pgx.CollectRows(rows, pgx.RowTo[int32])
	if err != nil || !slices.Equal(ns, []int32{1, 2, 10}) {
		t.Fatalf("things %v, %v", ns, err)
	}
	if got := records(t, conn); len(got) != 4 {
		t.Fatalf("records %v", got)
	}

	if applied, faults := run(t, conn, dir); applied != nil || faults != nil {
		t.Fatalf("second run applied %v, faults %v", applied, faults)
	}

	write(t, dir, map[string]string{"views.sql": "select 1;\n"})
	if applied, faults := run(t, conn, dir); faults != nil || !slices.Equal(applied, []string{"views.sql"}) {
		t.Fatalf("changed views: applied %v, faults %v", applied, faults)
	}
	// As sha256sum prints it, so a row can be written by hand.
	if got := records(t, conn); !slices.Contains(got, "views.sql 4a45092ccf992ea92250053a80b931b787924ba61648f420555511b84f10ab6c") {
		t.Fatalf("records %v", got)
	}
}

// Each refusal applies nothing, not even a file it does not name.
func TestRefusals(t *testing.T) {
	for _, c := range []struct {
		name   string
		change map[string]string
		code   string
		file   string
	}{
		{"edited", map[string]string{"001_a.sql": "create table thing (n bigint);"}, "migrate-edited", "001_a.sql"},
		{"below", map[string]string{"002_b.sql": "create table between (n int);"}, "migrate-order", "002_b.sql"},
		{"same", map[string]string{"003_b.sql": "create table between (n int);"}, "migrate-order", "003_b.sql"},
		{"ahead", map[string]string{"003_c.sql": ""}, "migrate-ahead", "003_c.sql"},
		{"name", map[string]string{"tables.sql": "create table other (n int);"}, "migrate-name", "tables.sql"},
		{"suffix", map[string]string{"003_d.SQL": "create table other (n int);"}, "migrate-name", "003_d.SQL"},
	} {
		t.Run(c.name, func(t *testing.T) {
			conn, dir := connect(t), t.TempDir()
			write(t, dir, map[string]string{
				"001_a.sql": "create table thing (n int);",
				"003_c.sql": "create table third (n int);",
			})
			run(t, conn, dir)
			before := records(t, conn)
			write(t, dir, c.change)
			write(t, dir, map[string]string{
				"004_d.sql": "create table fourth (n int);",
				"views.sql": "create view things as select n from thing;",
			})
			applied, faults := run(t, conn, dir)
			if len(faults) != 1 || faults[0].Code != c.code || faults[0].File != filepath.Join(dir, c.file) || applied != nil {
				t.Fatalf("applied %v, faults %v; want one %s on %s", applied, faults, c.code, c.file)
			}
			if got := records(t, conn); !slices.Equal(got, before) {
				t.Fatalf("records %v, were %v", got, before)
			}
			var tables int
			conn.QueryRow(context.Background(), "select count(*) from pg_class where relnamespace = current_schema()::regnamespace and relname in ('fourth', 'things', 'between', 'other')").Scan(&tables)
			if tables != 0 {
				t.Fatalf("%d of the new tables made", tables)
			}
		})
	}
}

// A file Postgres refuses is named at its line and column; those
// before it stay applied, and it and those after are not.
func TestRefusedSQL(t *testing.T) {
	conn, dir := connect(t), t.TempDir()
	write(t, dir, map[string]string{
		"001_a.sql": "create table thing (n int);",
		"002_b.sql": "insert into thing values (1);\ninsert into thing values ('x');",
		"003_c.sql": "create table third (n int);",
		"views.sql": "create view things as select n from thing;",
	})
	applied, faults := run(t, conn, dir)
	if !slices.Equal(applied, []string{"001_a.sql"}) || len(faults) != 1 {
		t.Fatalf("applied %v, faults %v", applied, faults)
	}
	if f := faults[0]; f.Code != "migrate-sql" || f.File != filepath.Join(dir, "002_b.sql") || f.Line != 2 || f.Column != 27 || !strings.Contains(f.Message, "invalid input syntax") {
		t.Fatalf("fault %+v", f)
	}
	var n int
	conn.QueryRow(context.Background(), "select count(*) from thing").Scan(&n)
	if got := records(t, conn); len(got) != 1 || n != 0 {
		t.Fatalf("records %v, %d rows", got, n)
	}
}

// An error in a body the file holds is at its place in the file, counted
// in characters.
func TestRefusedInABody(t *testing.T) {
	for text, at := range map[string][2]int{
		"do $$ begin execute 'selec 1'; end $$;": {1, 22},
		"-- é\nselect 1;\ncreate function f() returns void language plpgsql as $$ begin\n  selec 1;\nend $$;": {4, 3},
		"create table a1 (n int);\ncreate function f() returns int language sql as $$ select m from a1 $$;":   {2, 59},
	} {
		conn, dir := connect(t), t.TempDir()
		write(t, dir, map[string]string{"001_a.sql": text})
		if _, faults := run(t, conn, dir); len(faults) != 1 || faults[0].Code != "migrate-sql" || [2]int{faults[0].Line, faults[0].Column} != at {
			t.Errorf("%s: faults %v; want one migrate-sql at %v", text, faults, at)
		}
	}
}

// While another session holds the lock, or a killed run's file is still
// at work, a run waits.
func TestLock(t *testing.T) {
	for name, key := range map[string]int{"run": lockKey, "file": fileKey} {
		t.Run(name, func(t *testing.T) {
			holder, conn := connect(t), connect(t)
			if _, err := holder.Exec(context.Background(), "select pg_advisory_lock($1)", key); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			if _, _, err := Run(ctx, conn, t.TempDir(), clock); err == nil {
				t.Fatal("ran while another session held the lock")
			}
		})
	}
}

// While a file is applied, its own transaction holds the file's lock.
func TestFileHoldsItsLock(t *testing.T) {
	conn, dir := connect(t), t.TempDir()
	write(t, dir, map[string]string{"001_a.sql": fmt.Sprintf("create table held as select from pg_locks where locktype = 'advisory' and objid = %d and pid = pg_backend_pid();", fileKey)})
	if _, faults := run(t, conn, dir); faults != nil || count(t, conn, "held") != 1 {
		t.Fatalf("faults %v, %d locks held", faults, count(t, conn, "held"))
	}
}

// has says whether the connection's search path finds a relation.
func has(t *testing.T, conn *pgx.Conn, name string) bool {
	t.Helper()
	var found bool
	if err := conn.QueryRow(context.Background(), "select to_regclass($1) is not null", name).Scan(&found); err != nil {
		t.Fatal(err)
	}
	return found
}

func count(t *testing.T, conn *pgx.Conn, table string) (n int) {
	t.Helper()
	if err := conn.QueryRow(context.Background(), "select count(*) from "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A file that ends its transaction itself is refused, and nothing of it
// is in the database, whatever follows in it.
func TestFileEndsItsTransaction(t *testing.T) {
	for name, text := range map[string]string{
		"rollback":               "create table a1 (id int);\nrollback;\ncreate table a2 (id int);\n",
		"rollback last":          "create table a1 (id int);\nrollback;\n",
		"commit":                 "create table a1 (id int);\ncommit;\ncreate table a2 (id int);\n",
		"commit, then begin":     "create table a1 (id int);\ncommit;\nbegin;\ncreate table a2 (id int);\n",
		"commit, then a failure": "create table a1 (id int);\ncommit;\ncreate table a2 (id int);\nselect 1/0;\n",
	} {
		t.Run(name, func(t *testing.T) {
			conn, dir := connect(t), t.TempDir()
			write(t, dir, map[string]string{"001_a.sql": text})
			applied, faults := run(t, conn, dir)
			if len(faults) != 1 || faults[0].Code != "migrate-transaction" || faults[0].File != filepath.Join(dir, "001_a.sql") || applied != nil {
				t.Errorf("applied %v, faults %v; want one migrate-transaction", applied, faults)
			}
			if got := records(t, conn); len(got) != 0 || has(t, conn, "a1") || has(t, conn, "a2") {
				t.Errorf("recorded %v, and a1 is there: %v, a2: %v", got, has(t, conn, "a1"), has(t, conn, "a2"))
			}
		})
	}
}

// PL/pgSQL's execute, which runs a file, takes what Postgres takes of it.
func TestFileIsRunWhole(t *testing.T) {
	conn, dir := connect(t), t.TempDir()
	write(t, dir, map[string]string{
		"001_a.sql": "select 1 as n into a1;",
		"002_b.sql": "-- nothing yet",
		"003_c.sql": "do $$ begin perform 1; end $$;\ncreate function f() returns int language sql begin atomic select 1; end;",
	})
	if applied, faults := run(t, conn, dir); len(applied) != 3 || faults != nil || count(t, conn, "a1") != 1 {
		t.Errorf("applied %v, faults %v; want three applied", applied, faults)
	}
}

// No statement_timeout bounds a file, and one may end with a session in
// which the record is not found, or not its role's to write.
func TestFileEndsAsItLikes(t *testing.T) {
	conn, dir := connect(t), t.TempDir()
	cfg := conn.Config()
	cfg.RuntimeParams["statement_timeout"] = "1s"
	limited, err := pgx.ConnectConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer limited.Close(context.Background())
	write(t, dir, map[string]string{
		"001_a.sql": "select pg_sleep(1.2);",
		"002_b.sql": "create table a1 (n int);\nset search_path = '';",
	})
	if applied, faults := run(t, limited, dir); len(applied) != 2 || faults != nil {
		t.Errorf("applied %v, faults %v; want two applied", applied, faults)
	}
}

// A file that removes the record is not kept without it.
func TestFileRemovesTheRecord(t *testing.T) {
	conn, dir := connect(t), t.TempDir()
	write(t, dir, map[string]string{"001_a.sql": "create table a1 (n int);"})
	run(t, conn, dir)
	write(t, dir, map[string]string{"002_b.sql": "create table a2 (n int);\ndrop table " + Table + ";"})
	if applied, _, err := Run(context.Background(), conn, dir, clock); err == nil || applied != nil || has(t, conn, "a2") || len(records(t, conn)) != 1 {
		t.Errorf("applied %v, err %v, a2 is there: %v; want an error and the first file's record alone", applied, err, has(t, conn, "a2"))
	}
}

// A refusal near to that of a file's own commit is not called one, and
// has no line where Postgres gives none in the file.
func TestRefusedOtherwise(t *testing.T) {
	for name, text := range map[string]string{
		"copy":          "create table a1 (n int);\ncopy a1 from stdin;",
		"execute null":  "do $$ begin execute null; end $$;",
		"not supported": "create table a1 (n int);\ncreate view v as select n from a1;\nalter table a1 alter n type bigint;",
		"select into":   "do $$ begin execute 'select 1 as n into a1'; end $$;",
		"body twice":    "do $$ begin execute 'selec 1'; end $$; -- selec 1",
	} {
		t.Run(name, func(t *testing.T) {
			conn, dir := connect(t), t.TempDir()
			write(t, dir, map[string]string{"001_a.sql": text})
			if _, faults := run(t, conn, dir); len(faults) != 1 || faults[0].Code != "migrate-sql" || faults[0].Line != 0 {
				t.Errorf("faults %v; want one migrate-sql with no line", faults)
			}
		})
	}
}

// What a file sets for its session does not reach the next file: two
// files leave the same schema applied in one run or in two.
func TestSessionStateStaysInItsFile(t *testing.T) {
	ctx := context.Background()
	conn, dir := connect(t), t.TempDir()
	own := schemaOf(t, conn)
	other := own + "_other"
	if _, err := conn.Exec(ctx, "create schema "+other); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Exec(ctx, "drop schema "+other+" cascade") })
	write(t, dir, map[string]string{
		"001_a.sql": "set search_path = " + other + ", " + own + ";\ncreate table one (id int);\n",
		"002_b.sql": "create table two (id int);\n",
	})
	if _, faults := run(t, conn, dir); faults != nil {
		t.Fatal(faults)
	}
	if !has(t, conn, other+".one") || !has(t, conn, own+".two") {
		t.Errorf("one in %s: %v, two in %s: %v", other, has(t, conn, other+".one"), own, has(t, conn, own+".two"))
	}
}

// Only the role that migrates writes the record: one the schema's
// default grants reach does not get it, and a run is refused while one
// that was given it since, or that owns it, may.
func TestRecordIsTheOwnersAlone(t *testing.T) {
	ctx := context.Background()
	conn, dir := connect(t), t.TempDir()
	// kogo_other is the set-up's second role (mise-tasks/testdb).
	if _, err := conn.Exec(ctx, "alter default privileges in schema "+schemaOf(t, conn)+" grant all on tables to kogo_other"); err != nil {
		t.Fatal(err)
	}
	write(t, dir, map[string]string{"001_a.sql": "create table a1 (id int);\n"})
	may := func(what string) (may bool) {
		if err := conn.QueryRow(ctx, "select has_table_privilege('kogo_other', $1, $2)", Table, what).Scan(&may); err != nil {
			t.Fatal(err)
		}
		return may
	}
	if applied, faults := run(t, conn, dir); len(applied) != 1 || faults != nil || may("insert, update, delete, truncate, trigger") || !may("select") {
		t.Fatalf("applied %v, faults %v; kogo_other may write %s: %v, read it: %v", applied, faults, Table, may("insert, update, delete, truncate, trigger"), may("select"))
	}

	write(t, dir, map[string]string{"002_b.sql": "create table a2 (id int);\n"})
	for _, c := range []struct{ grant, role string }{
		{"insert", "kogo_other"}, {"update", "kogo_other"}, {"delete", "kogo_other"}, {"truncate", "kogo_other"}, {"trigger", "kogo_other"}, {"insert", "public"},
	} {
		if _, err := conn.Exec(ctx, "grant "+c.grant+" on "+Table+" to "+c.role); err != nil {
			t.Fatal(err)
		}
		mend := fmt.Sprintf("revoke %s on %s.%s from %s", strings.ToUpper(c.grant), schemaOf(t, conn), Table, c.role)
		applied, faults := run(t, conn, dir)
		if len(faults) != 1 || faults[0].Code != "migrate-record" || !strings.HasSuffix(faults[0].Message, "run "+mend) || applied != nil {
			t.Fatalf("%s to %s: applied %v, faults %v; want one migrate-record", c.grant, c.role, applied, faults)
		}
		if _, err := conn.Exec(ctx, mend); err != nil {
			t.Fatal(err)
		}
	}
	if applied, faults := run(t, conn, dir); len(applied) != 1 || faults != nil {
		t.Fatalf("once mended: applied %v, faults %v", applied, faults)
	}

	// The run that makes such a grant says so, unless the file takes it back.
	grant := "grant insert on all tables in schema " + schemaOf(t, conn) + " to kogo_other;"
	write(t, dir, map[string]string{"003_c.sql": grant + "\nrevoke insert on " + Table + " from kogo_other;"})
	if applied, faults := run(t, conn, dir); len(applied) != 1 || faults != nil {
		t.Fatalf("granted and revoked: applied %v, faults %v", applied, faults)
	}
	write(t, dir, map[string]string{"004_d.sql": grant})
	if applied, faults := run(t, conn, dir); len(applied) != 1 || len(faults) != 1 || faults[0].Code != "migrate-record" || len(records(t, conn)) != 4 {
		t.Fatalf("granted: applied %v, faults %v; want it applied and one migrate-record", applied, faults)
	}
}

// A record another role made is refused, and not read.
func TestRecordOfAnother(t *testing.T) {
	ctx := context.Background()
	conn, dir := connect(t), t.TempDir()
	if _, err := conn.Exec(ctx, "grant usage, create on schema "+schemaOf(t, conn)+" to kogo_other"); err != nil {
		t.Fatal(err)
	}
	cfg := conn.Config()
	cfg.User, cfg.Password = "kogo_other", "kogo_other"
	other, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close(ctx)
	if _, err := other.Exec(ctx, "create table "+Table+" (planted int); grant all on "+Table+" to public, kogo"); err != nil {
		t.Fatal(err)
	}
	applied, faults := run(t, conn, dir)
	if len(faults) != 2 || faults[0].Code != "migrate-record" || !strings.Contains(faults[0].Message, "owner to kogo") || !strings.HasSuffix(faults[1].Message, " from public") || applied != nil {
		t.Fatalf("applied %v, faults %v; want kogo_other and public named", applied, faults)
	}
}

func schemaOf(t *testing.T, conn *pgx.Conn) string {
	t.Helper()
	var s string
	if err := conn.QueryRow(context.Background(), "select current_schema()").Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}
