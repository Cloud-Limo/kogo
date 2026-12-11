package schema

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/Cloud-Limo/kogo/migrate"
	"github.com/Cloud-Limo/kogo/sqlpass"
	"github.com/jackc/pgx/v5"
)

// What has no class is left out with a comment that says why: a view,
// a partition, a table hidden by one of its name earlier on the search
// path, a column of no Kogo type, of a composite type, or of an enum
// the file does not write (one with a label no constant can have, one
// off the search path, one shadowed by another of its name), a name
// not snake_case, and a class whose name the file gives a type already
// (a written enum's, or one a property writes: Duration, List, Long).
// kogo migrate's own table has no class and no comment, and a second
// run writes the same bytes.
func TestWrite(t *testing.T) {
	ctx := context.Background()
	url := os.Getenv("KOGO_TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://kogo:kogo@127.0.0.1/kogo_test"
	}
	a, b := "schema_a_"+strconv.Itoa(os.Getpid()), "schema_b_"+strconv.Itoa(os.Getpid())
	c := "schema_c_" + strconv.Itoa(os.Getpid()) // off the search path
	url += "?search_path=" + a + "," + b
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("no test database (create it with `mise run testdb`): %v", err)
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, `drop schema if exists `+a+`, `+b+`, `+c+` cascade;
		create schema `+a+`; create schema `+b+`; create schema `+c+`;
		create type `+a+`.mood as enum ('glad', 'so-so');
		create type `+a+`.size as enum ('small', 'large');
		create type `+a+`.pair as (x int, y int);
		create table `+a+`.thing (id int not null, size `+a+`.size, tags text[] not null, at date);
		create table `+a+`.holder (m `+a+`.mood);
		create table `+a+`.spare (doc jsonb);
		create table `+a+`.point (p `+a+`.pair);
		create table `+a+`."Odd" (x int);
		create table `+a+`.odd_column ("X" int);
		create view `+a+`.thing_view as select * from `+a+`.thing;
		create table `+a+`.part (n int not null) partition by range (n);
		create table `+a+`.part_1 partition of `+a+`.part for values from (0) to (10);
		create table `+b+`.thing (other int);
		create table `+b+`.only_b (n bigint);
		create type `+c+`.state as enum ('on', 'off');
		create table `+a+`.hidden_state (s `+c+`.state);
		create type `+b+`.size as enum ('tiny');
		create table `+a+`.shadowed (s `+b+`.size);
		create table `+a+`.duration (d interval);
		create table `+a+`.list (x int);
		create type `+a+`.long as enum ('x');
		create type `+a+`.colour as enum ('red');
		create table `+b+`.colour (x int)`)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(ctx, "drop schema "+a+", "+b+", "+c+" cascade")
	if _, faults, err := migrate.Run(ctx, conn, t.TempDir(), time.Now); faults != nil || err != nil {
		t.Fatal(faults, err)
	}
	db, err := sqlpass.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	text, err := Write(ctx, conn, db, "app.schema")
	if err != nil {
		t.Fatal(err)
	}
	want := Header + `
package app.schema

import kogo.time.LocalDate

enum class Colour { red }

// The enum long is left out: its name Long is a type this file's properties write.

// The enum mood is left out: its label "so-so" is no name a constant can have (spec.md 10.4).

enum class Size { small, large }

// The table Odd is left out: its name is not snake_case, so no class is named for it.

// The table colour is left out: its class would be named Colour, which this file names already.

// The table duration is left out: its class would be named Duration, which this file names already.

// The table hidden_state is left out: its column s has an enum this file does not write.

// The table holder is left out: its column m has an enum this file does not write.

// The table list is left out: its class would be named List, which this file names already.

// The table odd_column is left out: its column "X" is not snake_case, or is a keyword, so no property is named for it.

data class OnlyB(
    val n: Long?,
)

data class Part(
    val n: Int,
)

// The table point is left out: its column p has the composite type pair, whose class is the author's to write.

// The table shadowed is left out: its column s has an enum this file does not write.

// The table spare is left out: column "doc" has the Postgres type jsonb, which has no Kogo type.

data class Thing(
    val id: Int,
    val size: Size?,
    val tags: List<String>,
    val at: LocalDate?,
)
`
	if string(text) != want {
		t.Errorf("got\n%s\nwant\n%s", text, want)
	}
	if again, err := Write(ctx, conn, db, "app.schema"); err != nil || string(again) != string(text) {
		t.Errorf("a second run wrote\n%s\n%v", again, err)
	}
}
