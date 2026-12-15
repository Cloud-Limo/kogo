package sqlpass

import (
	"errors"
	"strings"
	"testing"
)

// DEV-1781's second stress, findings 1, 2 and 4 (Q1, P1, W2 of its
// report), brought over by DEV-1797 with their mends. The runs
// behind them are in DEV-1781's report, under each finding's name.

// Q1: a type is mapped by its name alone once it is no domain, array,
// composite or enum, so a range type of the schema's own that is
// named numeric reads as a Decimal, which then holds "[1,5)". The
// column names the type with its schema, since an unqualified
// "numeric" is pg_catalog's, searched first.
func TestStress2TypeNamedAsABuiltin(t *testing.T) {
	c := stressed(t, `
		create type "numeric" as range (subtype = integer);
		create type "citext" as range (subtype = integer);
		do $$ begin execute format('create table rng (id integer primary key, r %I."numeric" not null, ci %I."citext" not null)', current_schema(), current_schema()); end $$;`)
	wantCode(t, c, `select r from rng`, "sql-unmapped-type")
	wantCode(t, c, `select id from rng where r = $r`, "sql-unmapped-type")
	wantCode(t, c, `select ci from rng`, "sql-unmapped-type")
}

// P1: a whole row cast through text to another table's row type is a
// cast's composite value, whose every field may be null (spec.md
// 10.5), not that table's whole row: uncast steps through the casts
// to the reference beneath, and the fields took b2's NOT NULLs. The
// cast of a row that is not null is not null itself, here and where
// the row is a subquery's column.
func TestStress2WholeRowCastThroughText(t *testing.T) {
	c := stressed(t, `
		create table b (id integer primary key, label text not null, opt integer);
		create table b2 (id integer not null, label text not null, opt integer not null);`)
	wantSignature(t, c, `select (b::text)::b2 as row from b`, "() -> row: b2(id: Int?, label: String?, opt: Int?)")
	wantSignature(t, c, `select (s.x::text)::b2 as row from (select b as x from b) s`, "() -> row: b2(id: Int?, label: String?, opt: Int?)")
	wantSignature(t, c, `select b::text as t from b`, "() -> t: String")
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
	wantCode(t, c, `insert into ra values ($id, 'x') returning id`, "sql-rule-with")
	_, err := check(c, `insert into ra values ($id, 'x') returning id`)
	if fault := (*Error)(nil); errors.As(err, &fault) && !strings.Contains(fault.Message, "execute") {
		t.Errorf("got %s: %s\nwant the statement taken, or a refusal that says what to change", fault.Code, fault.Message)
	} else if err != nil && fault == nil {
		t.Fatal(err)
	}
}
