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
// kogo migrate's own table has no class and no comment.
//
// A domain is a typealias its columns are written with, over its
// base's type, or is left out where its base is an array, a composite
// type, no Kogo type or an enum the file does not write, or its alias
// would be named as a type a property or an alias writes (Double, and
// the table boolean, are left out by aliases' bases that no column
// has); a column of a domain off the search path is its base's type. A domain named as a table is
// refused, in words that name both.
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
		create table `+b+`.only_b (n bigint, weight numeric);
		create type `+c+`.state as enum ('on', 'off');
		create table `+a+`.hidden_state (s `+c+`.state);
		create type `+b+`.size as enum ('tiny');
		create table `+a+`.shadowed (s `+b+`.size);
		create table `+a+`.duration (d interval);
		create table `+a+`.list (x int);
		create type `+a+`.long as enum ('x');
		create type `+a+`.colour as enum ('red');
		create table `+b+`.colour (x int);
		create domain `+a+`.cents as bigint; create domain `+a+`.stamp as timestamptz;
		create domain `+a+`.fit as `+a+`.size; create domain `+a+`.feeling as `+a+`.mood;
		create domain `+a+`.tag_list as text[]; create domain `+a+`.pairing as `+a+`.pair;
		create domain `+a+`.doc as jsonb; create domain `+a+`.local_date as date;
		create domain `+c+`.far as bigint;
		create domain `+a+`.flag as boolean; create domain `+a+`.double as float8;
		create table `+a+`.boolean (x int);
		create table `+a+`.invoice (amount `+a+`.cents not null, tip `+a+`.cents, at `+a+`.stamp, fit `+a+`.fit, far `+c+`.far)`)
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

import kogo.sql.Decimal
import kogo.time.Instant
import kogo.time.LocalDate

typealias Cents = Long

// The domain doc is left out: column "v" has the Postgres type jsonb, which has no Kogo type.

// The domain double is left out: its name Double is a type this file's properties write.

// The domain feeling is left out: its base is the enum Mood, which this file does not write.

typealias Fit = Size

typealias Flag = Boolean

// The domain local_date is left out: its name LocalDate is a type this file's properties write.

// The domain pairing is left out: its base is the composite type pair, whose class is the author's to write.

typealias Stamp = Instant

// The domain tag_list is left out: its base is the array List<String>, which no alias is written for.

enum class Colour { red }

// The enum long is left out: its name Long is a type this file's properties write.

// The enum mood is left out: its label "so-so" is no name a constant can have (spec.md 10.4).

enum class Size { small, large }

// The table Odd is left out: its name is not snake_case, so no class is named for it.

// The table boolean is left out: its class would be named Boolean, which this file names already.

// The table colour is left out: its class would be named Colour, which this file names already.

// The table duration is left out: its class would be named Duration, which this file names already.

// The table hidden_state is left out: its column s has an enum this file does not write.

// The table holder is left out: its column m has an enum this file does not write.

data class Invoice(
    val amount: Cents,
    val tip: Cents?,
    val at: Stamp?,
    val fit: Fit?,
    val far: Long?,
)

// The table list is left out: its class would be named List, which this file names already.

// The table odd_column is left out: its column "X" is not snake_case, or is a keyword, so no property is named for it.

data class OnlyB(
    val n: Long?,
    val weight: Decimal?,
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
	if _, err := conn.Exec(ctx, "create domain "+a+".only_b as int"); err != nil {
		t.Fatal(err)
	}
	clash := "the domain " + a + ".only_b and the table " + b + ".only_b would both be named OnlyB: rename one"
	if _, err := Write(ctx, conn, db, "app.schema"); err == nil || err.Error() != clash {
		t.Errorf("got %v, want %s", err, clash)
	}
}

// The file says only what the catalog holds (DEV-2227, finding 6): a
// name with a newline in it, a table's, a domain's, an enum's or that
// of a type a reason names, puts no line of its own into the file, and
// an enum whose name is not snake_case is left out.
func TestNamesThatAreNoNames(t *testing.T) {
	ctx := context.Background()
	url := os.Getenv("KOGO_TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://kogo:kogo@127.0.0.1/kogo_test"
	}
	s := "schema_n_" + strconv.Itoa(os.Getpid())
	url += "?search_path=" + s
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("no test database (create it with `mise run testdb`): %v", err)
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, `drop schema if exists `+s+` cascade; create schema `+s+`; set search_path = `+s+`;
		create table "t
fun byTable(): Int = 1
// x" (id int);
		create type "mood { happy }
data class ByEnum(val id: Int)
enum class q" as enum ('a', 'b');
		create type "en$um" as enum ('a');
		create domain "d
fun byDomain(): Int = 2
// y" as int;
		create type "c
fun byComposite(): Int = 3" as (x int);
		create type "r
fun byRange() = 4" as range (subtype = int);
		create domain over_array as "mood { happy }
data class ByEnum(val id: Int)
enum class q"[];
		create domain over_composite as "c
fun byComposite(): Int = 3";
		create domain over_enum as "mood { happy }
data class ByEnum(val id: Int)
enum class q";
		create table has_composite (c "c
fun byComposite(): Int = 3");
		create table has_range (r "r
fun byRange() = 4")`)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(ctx, "drop schema "+s+" cascade")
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

// The domain "d\nfun byDomain(): Int = 2\n// y" is left out: its name is not snake_case, so no alias is named for it.

// The domain over_array is left out: its base is the array List<"Mood { happy }\ndata class ByEnum(val id: Int)\nenum class q">, which no alias is written for.

// The domain over_composite is left out: its base is the composite type "c\nfun byComposite(): Int = 3", whose class is the author's to write.

// The domain over_enum is left out: its base is the enum "Mood { happy }\ndata class ByEnum(val id: Int)\nenum class q", which this file does not write.

// The enum "en$um" is left out: its name is not snake_case, so no enum class is named for it.

// The enum "mood { happy }\ndata class ByEnum(val id: Int)\nenum class q" is left out: its name is not snake_case, so no enum class is named for it.

// The table has_composite is left out: its column c has the composite type "c\nfun byComposite(): Int = 3", whose class is the author's to write.

// The table has_range is left out: column "r" has the Postgres type "r\nfun byRange() = 4", which has no Kogo type.

// The table "t\nfun byTable(): Int = 1\n// x" is left out: its name is not snake_case, so no class is named for it.
`
	if string(text) != want {
		t.Errorf("got\n%s\nwant\n%s", text, want)
	}
}
