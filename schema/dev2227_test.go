package schema

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/Cloud-Limo/kogo/sqlpass"
	"github.com/jackc/pgx/v5"
)

// A test of DEV-2227's research, which fails today: it shows finding
// 6 of that issue's report, and is the first test of its mend.
//
// The file says only what the catalog holds: a name with a newline in
// it, a table's, a domain's or an enum's, puts no line of its own into
// the file, and an enum whose name is no class's is left out.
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
	_, err = conn.Exec(ctx, `drop schema if exists `+s+` cascade; create schema `+s+`;
		create table `+s+`.ok_table (id int not null);
		create table `+s+`."t
fun plantedByTable(): Int = 1
// x" (id int);
		create type `+s+`."mood { happy }
data class PlantedByEnum(val id: Int)
enum class q" as enum ('a', 'b');
		create type `+s+`."en$um" as enum ('a');
		create domain `+s+`."d
fun plantedByDomain(): Int = 2
// y" as int;`)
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
	var held []string
	for _, planted := range []string{"\nfun plantedByTable", "\nfun plantedByDomain", "\ndata class PlantedByEnum", "enum class En$um"} {
		if strings.Contains(string(text), planted) {
			held = append(held, planted)
		}
	}
	if held != nil {
		t.Errorf("the file holds %q, none of them a table's class, an enum or an alias:\n%s", held, text)
	}
}
