package sqlpass

import (
	"errors"
	"strings"
	"testing"
)

// DEV-1781's findings 3 (W1), 5 (M1) and 6 (M2), mended by DEV-1796.
// The runs behind them are in DEV-1781's report, under each name.

// W1: where an expression of group by, order by, distinct on, a
// window or an aggregate's order by equals one of the select list,
// or an earlier one of its own kind, Postgres keeps the first and
// drops the other from its tree. The tree then holds fewer PARAMs
// than the text has $names, and the second is refused as "inside a
// quoted string or a comment". Postgres takes each of these.
func TestStress2ParameterWrittenAgain(t *testing.T) {
	c := stressed(t, `create table t (id integer primary key, name text not null, note text, n integer not null, at timestamptz not null);`)
	wantSignature(t, c, `select n / $bucket as b, count(*) as c from t group by n / $bucket`, "(bucket: Int) -> b: Int?, c: Long")
	wantSignature(t, c, `select n / $bucket as b from t order by n / $bucket`, "(bucket: Int) -> b: Int?")
	wantSignature(t, c, `select distinct on (n / $bucket) n / $bucket as b, id from t order by n / $bucket, id`,
		"(bucket: Int) -> b: Int?, id: Int")
	wantSignature(t, c, `select (at at time zone $zone)::date as day, count(*) as c from t group by (at at time zone $zone)::date`,
		"(zone: String) -> day: LocalDate?, c: Long")
	wantSignature(t, c, `select coalesce(note, $dflt) as note, count(*) as c from t group by coalesce(note, $dflt)`,
		"(dflt: String) -> note: String?, c: Long")
	wantSignature(t, c, `select id, row_number() over (partition by n / $bucket order by id) as rn, n / $bucket as b from t`,
		"(bucket: Int) -> id: Int, rn: Long?, b: Int?")
	wantSignature(t, c, `select id from t order by sum(n) over (order by n / $bucket), rank() over (order by n / $bucket)`,
		"(bucket: Int) -> id: Int")
	wantSignature(t, c, `select array_agg(n / $bucket order by n / $bucket) as "x!" from t`, "(bucket: Int) -> x: List<Int>")
	// the two need only be one expression to Postgres
	wantSignature(t, c, `select $x::int as c1, id as c2 from t order by cast($x as integer)`, "(x: Int) -> c1: Int?, c2: Int")
	// and a $name in a string or a comment is still refused beside one written again
	wantCode(t, c, `select n / $bucket as b, '$bucket' as s from t group by n / $bucket`, "sql-parameter-syntax")
	wantCode(t, c, `select n / $bucket as b from t group by n / $bucket -- $bucket`, "sql-parameter-syntax")
	// a comment between a cast and its parameter takes the cast's place in the tree
	wantCode(t, c, `select n / cast(/* $b */ $b as int) as b from t`, "sql-parameter-syntax")
	// one written again that Postgres cannot type alone is untyped, not unseen
	wantCode(t, c, `select $x is null as a from t order by $x is null`, "sql-untyped-parameter")
}

// M1: a $ in a quoted identifier is read as a parameter, and the
// refusal says the relation does not exist, in the name it has. The
// test wants the statement taken, or a refusal that says how such a
// name is written: U&"my\0024tbl" passes today.
func TestStress2DollarInAnIdentifier(t *testing.T) {
	c := stressed(t, `create table "my$tbl" (id integer primary key, "a$b" text not null);`)
	wantSignature(t, c, `select id from U&"my\0024tbl"`, "() -> id: Int")
	for _, literal := range []string{`select id from "my$tbl"`, `select "a$b" from U&"my\0024tbl"`} {
		_, err := check(c, literal)
		if fault := (*Error)(nil); errors.As(err, &fault) && !strings.Contains(fault.Message, `U&"`) {
			t.Errorf("%s\n got %s: %s\nwant the statement taken, or a refusal that says how to write the name", literal, fault.Code, fault.Message)
		} else if err != nil && fault == nil {
			t.Fatal(err)
		}
	}
}

// M2: DEV-1144's finding 11 was mended where Postgres's syntax error
// lies at a $name. In a tagged dollar quote whose text begins with
// anything but a name it lies at the $ after the tag.
func TestStress2TaggedDollarQuote(t *testing.T) {
	c := stressed(t, `create table t (id integer primary key);`)
	for _, literal := range []string{
		`select $q$ hello $q$ as "s!"`,
		`select $fn$ select 1 $fn$ as "s!", id from t where id = $x`,
		`select $q$5 dollars$q$ as "s!"`,
	} {
		_, err := check(c, literal)
		if fault := (*Error)(nil); !errors.As(err, &fault) || !strings.Contains(fault.Message, "chr(36)") {
			t.Errorf("%s\n got %v\nwant a refusal that says how to write a $ as text", literal, err)
		}
	}
	// a syntax error after a parameter but at no $ is not a dollar quote's
	if _, err := check(c, `select id from t where id = $a)`); err == nil || strings.Contains(err.Error(), "chr(36)") {
		t.Errorf("got %v\nwant a syntax error with no advice on a $", err)
	}
}
