package sqlpass

import (
	"context"
	"strings"
	"testing"
)

// DEV-2220, a sketch: each test states what the pass should answer
// and fails today. The runs behind them are in the issue's report,
// under each finding's letter.

// F-B: Postgres analyses the left side of between twice. A parameter
// cast there in the function form takes the cast's place in the tree
// the first time, when it has no type, and keeps its own the second,
// when it has one. So one $name is at two places, and the second
// claims the next $name of the text: one in a quoted string, a quoted
// name or a comment, which then passes and is sent as the text $1.
func TestStress3NameInAStringAfterCastBetween(t *testing.T) {
	c := stressed(t, `create table t (id integer primary key, note text not null, at timestamptz not null);`)
	for _, literal := range []string{
		`select id from t where cast($n as int) between 1 and 31 and at > now() - interval '$n days'`,
		`select id from t where cast($n as int) between 1 and 31 and note = 'seen $n times'`,
		`select id from t where text($n) between 'a' and 'z' and note = 'seen $n times'`,
		`select id from t where cast($n as int) not between 1 and 31 and note = 'seen $n times'`,
		`select id from t where cast($n as int) between symmetric 31 and 1 and note = 'seen $n times'`,
		`select id from t where id between symmetric cast($n as int) and 1 and note = 'seen $n times'`,
		`select id from t where cast($n as int) between 1 and 31 -- at most $n`,
	} {
		wantCode(t, c, literal, "sql-parameter-syntax")
	}
	// and each without the quoted one passes, as it does today
	wantSignature(t, c, `select id from t where cast($n as int) between 1 and 31 and id < $n`, "(n: Int) -> id: Int")
}

// F-E: where a $name is left unclaimed the pass prepares the statement
// again with that one occurrence renumbered, and takes any refusal to
// mean Postgres read it there. Where the quoted text is looked up as
// it is parsed, the refusal is that no "a$2" exists. The last needs
// no such schema: the alias "n$2" is not the "n$1" that order by names.
func TestStress3NameInAQuotedNameTheSchemaHas(t *testing.T) {
	c := stressed(t, `create table q ("a$1" text, b text); create type mood as enum ('$1', 'ok'); create table "t$1" (id int);`)
	wantCode(t, c, `select "a$x" as a from q where b = $x`, "sql-parameter-syntax")
	wantCode(t, c, `select '$x'::mood::text as a, $x::text as b`, "sql-parameter-syntax")
	wantCode(t, c, `select 't$x'::regclass::text as a, $x::text as b`, "sql-parameter-syntax")
	// and on any schema, a quoted alias that the statement names again
	wantCode(t, c, `select b as "n$x" from q where b = $x order by "n$x"`, "sql-parameter-syntax")
	// nor need the name be quoted: a $ is a letter of a name to Postgres
	wantCode(t, c, `select b as n$x from q where b = $x order by n$x`, "sql-parameter-syntax")
	wantCode(t, c, `select w$x.b from q w$x where w$x.b = $x`, "sql-parameter-syntax")
	wantCode(t, c, `with w$x as (select b from q where b = $x) select b from w$x`, "sql-parameter-syntax")
}

// F-G: Postgres drops from its tree the parameter of an expression
// that group by, order by or distinct on repeats, so the pass asks it
// by renumbering one, and takes the refusal that the two expressions
// no longer match (42803, 42P10) to mean the parameter was read. A
// string that holds the name, repeated the same way, is refused the
// same, and is sent with the text $1 in it.
func TestStress3NameInAStringThatGroupByRepeats(t *testing.T) {
	c := stressed(t, `create table t (id int primary key, note text not null);`)
	for _, literal := range []string{
		`select 'for $n: ' || note as s, count(*) as c from t where note <> $n group by 'for $n: ' || note`,
		`select distinct 'for $n: ' || note as s from t where note <> $n order by 'for $n: ' || note`,
		`select distinct on ('for $n: ' || note) id from t where note <> $n order by 'for $n: ' || note`,
		`select count(*) over (partition by 'for $n: ' || note) as c from t where note <> $n group by 'for $n: ' || note`,
	} {
		wantCode(t, c, literal, "sql-parameter-syntax")
	}
	// and the parameter itself repeated so passes, as it does today
	wantSignature(t, c, `select $n || note as s, count(*) as c from t where note <> $n group by $n || note`, "(n: String) -> s: String?, c: Long")
}

// F-D: a view whose own definition locks rows locks them for whoever
// selects from it, and Postgres refuses that select in the read-only
// savepoint a SerializableTx gate runs in. The tree names the view
// and nothing of its definition, so the pass lists it as only read.
// A row-level policy whose condition locks is the same.
func TestStress3AViewThatLocks(t *testing.T) {
	c := stressed(t, `create table t (id integer primary key);
		create view v as select id from t;
		create view v_lock as select id from t for update;
		create view v_share as select id from t for key share;
		create table guarded (id integer primary key);
		alter table guarded enable row level security;
		create policy seen on guarded using (exists (select 1 from t where t.id = guarded.id for update));`)
	for literal, want := range map[string]string{
		`select id from v for update`: "v lock",
		`select id from v`:            "v",
		`select id from v_lock`:       "v_lock lock",
		`select id from v_share`:      "v_share lock",
		`select id from guarded`:      "guarded lock",
	} {
		st, err := c.CheckDiscarding(context.Background(), literal, spans(literal))
		if err != nil {
			t.Errorf("%s: %v", literal, err)
			continue
		}
		var got []string
		for _, table := range st.Tables {
			got = append(got, strings.Join(append([]string{table.Name}, table.Needs...), " "))
		}
		if strings.Join(got, ", ") != want {
			t.Errorf("%s touches %q, want %q", literal, strings.Join(got, ", "), want)
		}
	}
}
