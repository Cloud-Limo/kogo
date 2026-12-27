package sqlpass

import (
	"context"
	"testing"
)

// DEV-2220's findings F-B, F-E and F-G, mended by DEV-2254: a $name
// that is text to Postgres passed beside a parameter of its name, and
// was sent as the text $1. The runs are in DEV-2220's report.

// F-B: Postgres analyses the left side of between twice, so a
// parameter cast there in the function form is at two places in the
// tree, the cast's start and its own.
func TestStress3NameInAStringAfterCastBetween(t *testing.T) {
	c := stressed(t, `create table t (id integer primary key, note text not null, at timestamptz not null);`)
	for _, literal := range []string{
		`select id from t where cast($n as int) between 1 and 31 and at > now() - interval '$n days'`,
		`select id from t where text($n) not between 'a' and 'z' and note = 'seen $n times'`,
		`select id from t where id between symmetric cast($n as int) and 1 and note = 'seen $n times'`,
		`select id from t where cast($n as int) between 1 and 31 -- at most $n`,
	} {
		wantCode(t, c, literal, "sql-parameter-syntax")
	}
	wantSignature(t, c, `select id from t where cast($n as int) between 1 and 31 and id < $n`, "(n: Int) -> id: Int")
}

// F-E: a name that holds the $name, where the schema has it with $1 in
// it, or the statement names it twice.
func TestStress3NameInAName(t *testing.T) {
	c := stressed(t, `create table q ("a$1" text, b text); create type mood as enum ('$1', 'ok');`)
	for _, literal := range []string{
		`select "a$x" as a from q where b = $x`,
		`select '$x'::mood::text as a, $x::text as b`,
		`select b as "n$x" from q where b = $x order by "n$x"`,
		`select w$x.b from q w$x where w$x.b = $x`, // a $ is a letter of a name
	} {
		wantCode(t, c, literal, "sql-parameter-syntax")
	}
}

// F-G: an expression that group by, order by or distinct on repeats,
// whose parameter Postgres drops from its tree, but which holds the
// $name in a string.
func TestStress3NameInAStringThatGroupByRepeats(t *testing.T) {
	c := stressed(t, `create table t (id integer primary key, note text not null);`)
	for _, literal := range []string{
		`select 'for $n: ' || note as s, count(*) as c from t where note <> $n group by 'for $n: ' || note`,
		`select distinct 'for $n: ' || note as s from t where note <> $n order by 'for $n: ' || note`,
		`select distinct on ('for $n: ' || note) id from t where note <> $n order by 'for $n: ' || note`,
	} {
		wantCode(t, c, literal, "sql-parameter-syntax")
	}
	wantSignature(t, c, `select $n || note as s, count(*) as c from t where note <> $n group by $n || note`, "(n: String) -> s: String?, c: Long")
}

// The probe itself: its letter is no escape of a U& string, nor ends
// one that began at the name, and the place Postgres gives is counted
// in characters, whatever encoding the connection string asks for.
func TestParameterProbe(t *testing.T) {
	c := stressed(t, `create table t (id integer primary key);`)
	wantCode(t, c, `select U&'${x}041' uescape '$' as a`, "sql-parameter-syntax")
	wantCode(t, c, `select U&'$$x' uescape '$' as a, $x::text as b`, "sql-parameter-syntax")
	// a syntax error elsewhere: the search column is not one of w's
	wantCode(t, c, `with recursive w(n$x) as (select id from t where id = $x union all select 1 from w) search depth first by n$x set o select 1 as a from w`,
		"sql-parameter-syntax")
	latin, err := Connect(context.Background(), c.conn.Config().ConnString()+"&client_encoding=LATIN1")
	if err != nil {
		t.Fatal(err)
	}
	defer latin.Close(context.Background())
	for _, c := range []*Checker{c, latin} {
		wantSignature(t, c, `select 'é' as s, cast($n as int) as n`, "(n: Int) -> s: String?, n: Int?")
	}
}
