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
		conn.Exec(ctx, "drop schema "+schema+" cascade")
		conn.Close(ctx)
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

// While another session holds the lock, a run waits.
func TestLock(t *testing.T) {
	holder, conn := connect(t), connect(t)
	if _, err := holder.Exec(context.Background(), "select pg_advisory_lock($1)", lockKey); err != nil {
		t.Fatal(err)
	}
	defer holder.Exec(context.Background(), "select pg_advisory_unlock($1)", lockKey)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, _, err := Run(ctx, conn, t.TempDir(), clock); err == nil {
		t.Fatal("ran while another session held the lock")
	}
}
