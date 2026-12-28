# Commands

What each of Kogo's commands does, in full. The README lists them.

```
mise exec -- go build -o bin/kogo ./cmd/kogo
bin/kogo check <dir>
bin/kogo emit <dir> <out>
bin/kogo ts <dir> <out>
bin/kogo table <dir> <file>
bin/kogo test <dir> <out> <main> [<file>...]
bin/kogo migrate <dir>
bin/kogo schema <app> <file>
```

Each command takes `-ext <dir>` after its name, as in `bin/kogo check
-ext <ext> <dir>`: the `.kg` files under `<ext>` are the application's
own binding files (spec/13-bindings.md), and the Go behind each is the
Go package in its own directory, so that directory lies in a Go
module. The walk of `<dir>` passes over `<ext>`.

`kogo check` checks the `.kg` files under a directory as one program and
prints one JSON error a line (file, line, column, code, message). It
exits 0 when there are none. A `<dir>` with no `.kg` file under it is
refused with `no-source`, exit 2, as is a `<dir>` that is not a directory;
a link to one is followed. A program with a `sql"""` literal is checked
against the database `DATABASE_URL` names, as below. Two names that
are one in Go (`go-name`) are found by the emitter, which `kogo check`,
`kogo ts` and `kogo table` run for that alone, writing nothing.

`kogo emit` checks them and then writes one Go package for each Kogo
package, `a.b`'s at `<out>/internal/a/b/kogo.go`, and beside them
`<out>/kogo.go`, the one package your Go outside `<out>` may import: the
program's lists, the types their environments reach with their chains,
and the `val`s marked `@ForHost` (spec 13.2). `<out>` lies in a Go
module that requires this one. The Go names its sources by paths relative to itself,
so a panic's trace names the Kogo file and line on any machine. Move
`<out>` or the sources relative to each other and traces name a path
that is not there, with the line still right; emit again.
`kogo emit` refuses, writing nothing, when `<out>` holds a `kogo.go` it
wrote for a package the program no longer has, as after a rename: remove
that file or emit into another directory. Every other file in `<out>` is
left alone; your own `main.go` lies outside it, since `<out>` is the
facade's package and Go would refuse it there.

`kogo ts` checks them and then writes `<out>/<name>.ts` for each `api`
list: its wire types and an interface of its operations (spec/15-operations.md 15.6).

`kogo table` checks them and then writes into `<file>` the table a
reviewer reads: each operation with its gate, each queue with the
functions it names, and each operation and queue with the tables it
reads, writes and locks and what it asks and acts on, and
each operation's tables that it touches from inside a loop
(spec/15-operations.md 15.8).

`kogo test` checks them with their test files, those named `_test.kg`,
which `emit`, `ts` and `table` leave out; writes the Go, tests included, under
`<out>`; and builds and runs the Go main package in `<main>`, the
application's, which makes the pool and the environments and hands
them to `test.Run` of `github.com/Cloud-Limo/kogo/prelude/kogo/test`,
which runs the tests of every test file the main links in
(`cmd/kogo/testdata/testmain.go` is one). Each test runs in a
transaction that is rolled back, or, for a committing test, on a
database of its own, and each that failed is one JSON line
(spec/16-tests.md 16.2); exit 1 when one failed. When none failed,
the one line is how many ran, `12 tests ran, and all passed`. Test files named
after `<main>`, as `rebook_test.kg`, run alone, while you edit, and the
last line says the run was partial. Give it an `<out>` of its own,
not the server's: the Go there holds the tests.

`kogo migrate` applies the migrations in `<dir>` to the database
`DATABASE_URL` names, or the `PG*` variables when it is unset, as
`doc/way.md`, Migrations, writes them; package `migrate` does it, for a
program that would rather call it. Each numbered file, `001_what.sql`,
is applied once, in the order of its number, in a transaction with its
row in the table `kogo_migration`; then `views.sql`, whole, when it is
new or its checksum changed. Each file has a connection of its own, so
a `set role` or a `set search_path` in one does not reach the next, in
one run as in two. A file Postgres refuses is a JSON error at
its line and column, exit 1: those before it stay applied, and it and
those after are not. So is, with no line, a file that holds a `begin`,
`commit`, `rollback` or `savepoint` of its own (`migrate-transaction`),
since it is applied whole in the one transaction; nor can it hold what
Postgres runs only outside one, as `create index concurrently`. No
`statement_timeout` bounds a file, the role's or one the file sets. Two
runs at once take turns, by an advisory lock. It makes no database: its
table goes where the connection's `search_path` puts it, and is made when
it is not there.

Before it applies anything, it refuses, each a JSON error, exit 1:
an applied file that was edited (`migrate-edited`), a file numbered
below one applied, or of its number with a name that sorts before it
(`migrate-order`), a database ahead of the release,
which has applied a file `<dir>` lacks (`migrate-ahead`), a `.sql`
file, its suffix in capitals or not, that is neither numbered nor
`views.sql` (`migrate-name`), and a `kogo_migration` that a role other
than the one it runs as owns or may write, or put a trigger on
(`migrate-record`).

That last role could have a file skipped or applied twice. When `kogo
migrate` makes the table it takes back what the schema's default
privileges give others on it, all but reading. A `grant ... on all
tables` in a file gives it again, so `kogo migrate` looks once more
after the files: the run that applies such a grant fails with the same
error, exit 1, its files staying applied, and each run after it is
refused. Follow the grant, in the same file, with a `revoke` on
`kogo_migration`; the error gives the statement, which is run by hand on
a database that has applied the file.

`kogo_migration` is three plain columns: `file`, the file's name;
`checksum`, the SHA-256 of its bytes as `sha256sum` prints it; and
`applied`, the time the program applied it. A database migrated by
another tool adopts `kogo migrate` by one SQL file of its own: make the
table, as the role that migrates, and insert a row for each file it has
applied. Where the schema's default privileges let another role write a
new table, that file revokes them on this one.

```sql
create table kogo_migration (
    file text primary key,
    checksum text not null,
    applied timestamptz not null
);
```

`kogo schema` writes into `<file>` the package `<app>.schema` from the
database `DATABASE_URL` names, or the `PG*` variables when it is
unset: a data class for each table, its properties the columns in
the table's order, an enum class for each enum, and a typealias for
each domain over its base's type, which the domain's columns are
written with (spec.md 10.3); package `schema` does it. The tables,
enums and domains are those a statement
names without a schema: of two of one name, the one the
`search_path` finds first, none of Postgres's own, and not
`kogo_migration`, which is `kogo migrate`'s. A view and a
partition have no class, and nor has a table with a column of no Kogo
type, of a composite type or of an enum the file does not write, or a
name that is not snake_case. An enum or a domain of such a name is
left out too, and so is an enum whose label no constant can have, and
a domain over an array, a composite type, a
type of no Kogo type or an enum the file leaves out, whose columns are
written with its base's type, and a table, an enum or a domain whose
class or alias would take a name the file already gives a type (a
written enum's, or one a property or an alias writes, such as `Duration` or
`List`): a comment in the
class's place says why, and a line on stderr, `left-out`, gives the
comment's line and words, while the exit stays 0. A name in it that is
no identifier is in quotes, its newlines escaped. Its first line is
its header, and two runs over one schema write the same bytes, so an
application's checks run it again after its migrations and fail when
`git diff` shows a change. Put the file in the program's directory, as
`<dir>/schema/schema.kg`; `kogo check` knows its data classes by the
header and keeps them off the wire (spec/15-operations.md 15.4). It
refuses, `not-written`, exit 2, to write over a file whose first line
does not begin `// Generated by kogo schema`, and, `schema`, exit 2,
to write a domain of a table's name, which would name two types.

## Flips

```
python3 <kogo>/flips/flips.py --src <dir> [--base <ref>] [--copy <dir>] [<file>... | --all] -- <test command>
```

The flip script moves each comparison of an application's Kogo by one,
one at a time, runs the application's tests on a copy for each, and
lists the flips every test passed for: a limit no test stands on
(`doc/way.md`, Tests, rule 6). The Code review of an application's PR
runs it. `<kogo>` is a checkout of this repository, or the Kogo module
the application requires: the `Dir` that `go mod download -json
github.com/Cloud-Limo/kogo`, run beside the application's `go.mod`,
prints, fetching the module if need be. The script needs Python 3
and git, and is run from the application's repository.

A comparison is `<`, `<=`, `>` or `>=` with a space each side, which
moves to `<=`, `<`, `>=` or `>`, and `x.isBefore(y)` or
`x.isAfter(y)`, which becomes `!x.isAfter(y)` or `!x.isBefore(y)`. It
flips those on the lines the branch changed under `--src`, the
directory of the `.kg` source, against its merge base with `--base`,
`origin/main` unless given; or every one of the files named, which
lie under `--src`, or under `--src` with `--all`. A `_test.kg` file is
not flipped.

The test command, after `--`, is run in a copy of `--copy`, the whole
repository unless given, from the copy of the directory the script is
run from, which lies in it; what lies beside `--copy` is linked into
the copy, not copied. It is `kogo test`, as the application runs it.
The script makes no database: the caller gives the one the tests run
on, made once before the run, as by a script of the application's
that makes it, runs this, and drops it. The command must pass with no
flip.
For each flip, an exit of 0 is a survivor; a failure with a line of
`kogo test`'s `"code":"test-failed"` is a flip a test stands on; any
other failure stopped the build, and is listed apart, as saying
nothing of the tests. The script exits 0 whatever survives, since a
survivor is for the reviewer to read: a test to write, or a line
saying why none can or need stand there. Each flip compiles and runs
the tests afresh, with a Go cache of the run's own, gone with it,
or the one `KOGO_FLIPS_GOCACHE` names instead: flips' own test gives
its own warm cache, so as not to build the standard library, pgx and
Kogo afresh.

## kogo-sql and the test database

```
mise exec -- go build -o bin/kogo-sql ./cmd/kogo-sql
DATABASE_URL=postgres://kogo:kogo@127.0.0.1/kogo_test bin/kogo-sql check examples
```

`kogo-sql check` prints each `sql"""` literal's signature, or its errors, as one JSON
object a line. It reads no Kogo types, so what depends on one, as a `T?` written to a
`NOT NULL` column, is left to `kogo check`. It needs Postgres 18 and a UTF8 database.
`mise run testdb` creates the one the tests use, `kogo_test_NNN` in a directory `kogo-dev-NNN`, else `kogo_test`; a
test that runs statements does so in a schema of its own there.
