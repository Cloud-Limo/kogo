package migrate

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

// The tests of DEV-2227's research. Each states what package migrate
// promises and fails today: it shows a finding of that issue's report,
// and is the first test of its mend.

// has says whether the connection's search path finds a relation.
func has(t *testing.T, conn *pgx.Conn, name string) bool {
	t.Helper()
	var found bool
	if err := conn.QueryRow(context.Background(), "select to_regclass($1) is not null", name).Scan(&found); err != nil {
		t.Fatal(err)
	}
	return found
}

// A file is applied in one transaction with its record: whole and
// recorded, or not at all and refused. A file that ends the
// transaction itself, by a rollback or a commit of its own, is
// refused. Finding 1.
func TestFileEndsItsTransaction(t *testing.T) {
	t.Run("rollback", func(t *testing.T) {
		conn, dir := connect(t), t.TempDir()
		write(t, dir, map[string]string{"001_a.sql": "create table a1 (id int);\nrollback;\ncreate table a2 (id int);\n"})
		applied, faults := run(t, conn, dir)
		if len(faults) == 0 && (!has(t, conn, "a1") || !has(t, conn, "a2")) {
			t.Errorf("applied %v with no fault, recorded %v, and a1 is there: %v, a2: %v", applied, records(t, conn), has(t, conn, "a1"), has(t, conn, "a2"))
		}
	})
	t.Run("commit, then a failure", func(t *testing.T) {
		conn, dir := connect(t), t.TempDir()
		write(t, dir, map[string]string{"001_a.sql": "create table a1 (id int);\ncommit;\ncreate table a2 (id int);\nselect 1/0;\n"})
		_, faults := run(t, conn, dir)
		if len(faults) != 1 || has(t, conn, "a1") {
			t.Errorf("faults %v, recorded %v, and a1, of the file refused, is there: %v", faults, records(t, conn), has(t, conn, "a1"))
		}
	})
}

// What a file sets for its session does not reach the next file: two
// files leave the same schema applied in one run or in two. Finding 2.
func TestSessionStateStaysInItsFile(t *testing.T) {
	ctx := context.Background()
	where := func(together bool) string {
		conn, dir := connect(t), t.TempDir()
		var own string
		if err := conn.QueryRow(ctx, "select current_schema()").Scan(&own); err != nil {
			t.Fatal(err)
		}
		other := own + "_other"
		if _, err := conn.Exec(ctx, "drop schema if exists "+other+" cascade; create schema "+other); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Exec(ctx, "drop schema if exists "+other+" cascade") })
		first := map[string]string{"001_a.sql": "set search_path = " + other + ", " + own + ";\ncreate table one (id int);\n"}
		second := map[string]string{"002_b.sql": "create table two (id int);\n"}
		write(t, dir, first)
		if !together {
			if _, faults := run(t, conn, dir); faults != nil {
				t.Fatal(faults)
			}
			// The next deploy is another session.
			if _, err := conn.Exec(ctx, "set search_path = "+own); err != nil {
				t.Fatal(err)
			}
		}
		write(t, dir, second)
		if _, faults := run(t, conn, dir); faults != nil {
			t.Fatal(faults)
		}
		var schema string
		if err := conn.QueryRow(ctx, "select replace(relnamespace::regnamespace::text, $1, 'own') from pg_class where relname = 'two' and relnamespace::regnamespace::text like $1 || '%'", own).Scan(&schema); err != nil {
			t.Fatal(err)
		}
		return schema
	}
	if one, two := where(true), where(false); one != two {
		t.Errorf("002_b.sql made its table in schema %s when applied in one run with 001_a.sql, and in %s when applied at the next", one, two)
	}
}

// Only the record's owner writes it: a role the schema's default
// grants reach is refused, or the run is. Finding 3.
func TestRecordIsTheOwnersAlone(t *testing.T) {
	ctx := context.Background()
	conn, dir := connect(t), t.TempDir()
	// kogo_other is the set-up's second role (mise-tasks/testdb).
	if _, err := conn.Exec(ctx, "alter default privileges in schema "+pgx.Identifier{schemaOf(t, conn)}.Sanitize()+" grant select, insert, update, delete on tables to kogo_other"); err != nil {
		t.Fatal(err)
	}
	write(t, dir, map[string]string{"001_a.sql": "create table a1 (id int);\n"})
	_, faults := run(t, conn, dir)
	var may bool
	if err := conn.QueryRow(ctx, "select has_table_privilege('kogo_other', $1, 'insert')", Table).Scan(&may); err != nil {
		t.Fatal(err)
	}
	if may && len(faults) == 0 {
		t.Errorf("kogo_other may insert into %s, and so name a file as applied that was not, and the run said nothing", Table)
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

// A file that would never be applied is refused, whatever the case of
// its suffix. Finding 7.
func TestSuffixInCapitals(t *testing.T) {
	conn, dir := connect(t), t.TempDir()
	write(t, dir, map[string]string{"001_a.sql": "create table a1 (id int);\n", "002_b.SQL": "create table a2 (id int);\n"})
	applied, faults := run(t, conn, dir)
	if len(faults) == 0 && !has(t, conn, "a2") {
		t.Errorf("002_b.SQL was neither applied nor refused: applied %v", applied)
	}
}
