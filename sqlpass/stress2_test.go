package sqlpass

import (
	"errors"
	"strings"
	"testing"
)

// DEV-1781, a sketch: each test states what the pass should answer
// and fails today. The runs behind them are in the issue's report,
// under each finding's name.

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
	// and a $name in a string is still refused beside one written again
	wantCode(t, c, `select n / $bucket as b, '$bucket' as s from t group by n / $bucket`, "sql-parameter-syntax")
}

// Q1: a type is mapped by its name alone once it is no domain, array,
// composite or enum, so a range type of the schema's own that is
// named numeric reads as a Decimal, which then holds "[1,5)".
func TestStress2TypeNamedAsABuiltin(t *testing.T) {
	c := stressed(t, `
		create type "numeric" as range (subtype = integer);
		create table rng (id integer primary key, r "numeric" not null);`)
	wantCode(t, c, `select r from rng`, "sql-unmapped-type")
	wantCode(t, c, `select id from rng where r = $r`, "sql-unmapped-type")
}

// P1: a whole row cast through text to another table's row type is a
// cast's composite value, whose every field may be null (spec.md
// 10.5), not that table's whole row: uncast steps through the casts
// to the reference beneath, and the fields take b2's NOT NULLs.
func TestStress2WholeRowCastThroughText(t *testing.T) {
	c := stressed(t, `
		create table b (id integer primary key, label text not null, opt integer);
		create table b2 (id integer not null, label text not null, opt integer not null);`)
	wantSignature(t, c, `select (b::text)::b2 as row from b`, "() -> row: b2(id: Int?, label: String?, opt: Int?)?")
}

// P1, a second form: a cast the schema makes from a function of
// Postgres's own that gives null for a value. uncast tells a cast
// function of Postgres's by its oid, so the cast is stepped through
// to the NOT NULL column beneath. pg_column_compression is null for
// a value that is not compressed, and so m::text is null in every
// row. The cast goes when the schema's type is dropped.
func TestStress2CastMadeFromABuiltinFunction(t *testing.T) {
	c := stressed(t, `
		create type mood as enum ('sad', 'happy');
		create table m (id integer primary key, mood mood not null);
		create cast (mood as text) with function pg_catalog.pg_column_compression("any");`)
	wantSignature(t, c, `select mood::text as t from m`, "() -> t: String?")
}

// W2: the wrap puts a write that reads under a with, where Postgres
// takes no do also rule, so a statement Postgres takes as written is
// refused, and the message names no change. What the answer is, is
// the language's to choose: the test wants the statement taken, or a
// refusal that says to run the write under tx.execute.
func TestStress2DoAlsoRule(t *testing.T) {
	c := stressed(t, `
		create table ra (id integer primary key, v text not null);
		create table ra_log (id integer, v text);
		create rule ra_also as on insert to ra do also insert into ra_log values (new.id, new.v);`)
	_, err := check(c, `insert into ra values ($id, 'x') returning id`)
	if fault := (*Error)(nil); errors.As(err, &fault) && !strings.Contains(fault.Message, "execute") {
		t.Errorf("got %s: %s\nwant the statement taken, or a refusal that says what to change", fault.Code, fault.Message)
	} else if err != nil && fault == nil {
		t.Fatal(err)
	}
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
}
