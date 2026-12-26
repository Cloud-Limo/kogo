# Kogo design

From the design brief of 15 Nov 2026, trimmed to what still holds after
`decisions.md`.

## Thesis

A language for an LLM author should optimise for checkability and
locality: how fast and precisely a checker says the code is wrong, and
how little context must be loaded to change something safely. Density is
not the goal; redundancy a checker can use (types, exhaustiveness,
constraints) is worth typing.

Kogo is built on Go and can always hand a part to Go: that is its seam.
A program's state that changes and is shared between funs is
Postgres's, reached through a `Tx`; what the library keeps in memory
(the runners, mail, the pool) is Go's, behind the prelude's bindings.
So a Kogo program holds nothing that changes (spec 7). The compiler is
a Go program, which Kogo does not aim to replace.

## Principles

1. **Checkability over terseness.** Any rule the compiler can check is
   worth some verbosity, when what it refuses is the mistake itself
   and not a stand-in for it.
2. **Locality.** Meaning comes from what is visible in the code and the
   signatures it calls. No macros, reflection, annotation magic or
   ambient state.
3. **Kotlin where it overlaps; Kogo's own forms where it doesn't.**
   1. Kogo is Kotlin in syntax and in names: text valid in both means
      the same in both. Its own forms (spec 1: the `sql` literal,
      bindings, the lists, `action fun`) are its deliberate
      deviations, and kotlinc refuses each, so no Kotlin habit applies
      to one unnoticed; within that, each is spelt to read as well as
      we can make it. (A binding file of bare `external fun`s passes
      kotlinc, as JNI functions; that matters to no author, since spec
      13 keeps `external` out of application code.)
   2. The promise is about names, not about Java's library. The known
      names come from three places: Kotlin's standard library, and the
      two libraries a Kotlin backend uses where Kotlin has nothing of
      its own, `java.time` for dates and times (Kogo's `Duration` and
      `Instant` are `java.time`'s, not `kotlin.time`'s) and Arrow for
      typed errors. A known name means what it means there, or Kogo
      refuses it; it never gives a different answer, whether or not
      the file would compile as Kotlin. So Kogo is a subset of those
      three, never a difference: where it stops short of a name's
      inputs it refuses, at `kogo check` where it can, else by a panic
      naming the limit, and the spec states each limit in general
      terms. Its exceptions are the rare corners spec 12 lists, which
      `mise run kotlin` holds.
   3. So the name is the lever: taking a known name means owing its
      behaviour for good, with no JVM beside it to check against once
      the Kotlin is gone. Where Kogo wants another behaviour it takes
      another name: Kotlin's own where Kotlin has one
      (`Uuid.parseOrNull`), else one of Kogo's (point 5).
   4. Kogo takes a known name for a rule: small, the same on every JDK,
      and a wrong value if it differs (`roundToLong`'s tie, `plusDays`,
      `atStartOfDay`).
   5. It does not for data or an engine (a locale's words, a pattern
      language, a float's last digits, randomness): there Postgres
      does it, or Go does under a name of Kogo's own in a `kogo.*`
      package, so that a file's imports show what is not Kotlin's
      (`kogo.math`, `layout(t, "02 Jan 2006")`, a column's default for
      random digits).
   6. A member of a type with Kotlin's name is always Kotlin's. What is
      Kogo's own is a plain function (`layout(t, ...)`, `sin(x)`) or
      sits on a type of Kogo's own (`request.cookie("SID")` on
      `kogo.rpc`'s `Request`), and a file imports it. The one exception
      is the `sql` form's handles: `Db`, `Tx` and `SerializableTx` need
      no import, because a `sql` statement runs on one and they are part
      of the language as the literal is, which needs none either (spec
      10.7). Any other name of Kogo's own used without its import is
      refused, with the import to add (spec 12).
   7. Text is the worked case of a limit. A `String` counts as
      Kotlin's does and cannot hold half of a surrogate pair, so
      application code never makes a `String` from a `Char`; the
      prelude's own functions that rebuild text give Kotlin's; and a
      cut through a pair writes U+FFFD, the one deviation, kept by
      name (spec 3).
   8. Kogo is built for web backends on Postgres; to the world it
      promises point 2 and nothing about the JVM. Kogo source need not
      compile under kotlinc, and nothing runs it on the JVM
      (`decisions.md`, DEV-894).

   A rule:

   ```kotlin
   (-2.5).roundToLong()  // -2: a tie goes toward positive
   ```

   Go's own rounding gives `-3`; Kogo has Kotlin's name, so it owes
   `-2`.

   Data:

   ```kotlin
   layout(date, "2 Jan 2006")  // 1 Sep 2026, as Go writes it
   ```

   Java prints `1 Sept 2026` for `en-AU`, from a table of locale words
   that changes between JDKs; under a name of its own, Kogo prints
   Go's.

   An engine:

   ```kotlin
   Re2("b*").replace("abc", "-")  // "-a-c-" on Go's engine
   sin(1e10)  // -0.48750602508751073 in Go
   ```

   Kotlin's `Regex` gives `"-a--c-"`, so a pattern is `kogo.text`'s
   `Re2`, and `kogo check` refuses `Regex`; Java's `sin` gives
   `-0.4875060250875107`, a different last digit, so `sin` is
   `kogo.math`'s. Each keeps the names of its rules, `replace` and
   `sin`, on a type or in a package of Kogo's own.

   The test: a rule can be stated in a sentence and never changes; data
   or an engine would mean copying a file or rewriting a library.
4. **Postgres is the type checker for SQL.** Never re-implement SQL
   typing; ask the database. Kogo reads a subset of what Postgres can
   send. Outside it Kogo refuses: at `kogo check` where the catalog or
   the statement tells, else by a panic that names the limit. It never
   gives another value. `kogo check` refuses a type Postgres does not
   promise where a truthful one exists (`String?`), unless the author
   asserts it with `"name!"`, and Kogo panics naming the limit only
   where no truthful type exists (an interval with months, `infinity`,
   `24:00`). An array's elements are the exception: Postgres promises
   nothing of them either way, so `List<T>` is the author's assertion,
   held by a panic that names the column. `spec.md` 10.4 lists the
   limits.
5. **Go is a backend, not a source language, and it is read:** of two
   ways to emit the same behaviour, take the one a reader follows,
   though it costs emitter lines or a re-emit of the port. Line
   directives map the emitted Go back to the source, written at the
   start of each line: `/*line ../../src/a.kg:26*/`, padded so that
   the code starts at one column, then indented a tab a level; except
   the later lines of a statement's raw string, which hold no code. A
   closure whose body is one `return` sits on the line it is written
   in, its body between its own line's directive and that line's; but
   a lambda that takes a parameter keeps its body on lines of its own.
6. **Small enough to hold in a prompt.** One way to do each thing; the
   spec replaces training data.
7. **Precise errors.** Errors are machine-readable (file, line,
   column, code) and name the fix. The loop must stay no slower than
   the warm Kotlin build it replaces; speed is a floor, not a claim.
8. **Core apart from prelude.** Nothing specific to one application
   lives in the core. Three tiers: core, for what a program of the
   request shape needs; `kogox`, which Kogo keeps and a program opts
   into, for what is general but outside that shape; an
   application's extension for what is its own.

## Ports

Code moved from Kotlin to Kogo aims to behave exactly as it did;
cusoon2 is the first application to move. Principle 3 does not give
this: a port is not the same text, since its SQL and whatever Kogo
leaves out are rewritten. So each piece is run beside its Kotlin on the
same inputs and compared exactly before it replaces it. A difference
the run finds is fixed, or it is accepted: Greg decides, and it is
recorded with what differs, why matching it costs too much, and the
cases it covers, so that the comparison forgives those cases and
nothing else. One that nobody but the comparison sees, weighed as a
write-around, the port's Decided accepts, and the Code review checks
who sees it. A difference may also be owed: the port leaves out
something the Kotlin does, because Kogo cannot yet do it. Greg
decides, and it is recorded with what is left out, the issue that will
close it, and the cases it covers, and the comparison forgives those
cases until then. A piece with a difference owed does not replace its
Kotlin.
`doc/porting.md` has the rules.

## Pipeline

```
Source files ─────────────► 1 Parse
                               │
Binding declarations ─────► 2 Type-check (nulls, when, errors, SQL)
Dev Postgres (migrated) ──►    │
                            3 Emit Go (a /*line*/ map starts each line)
                               │
                            4 go build (links pgx and Go libraries)
```

`kogo check` is the only gate. A program that passes it builds and runs.
A limit that stands is a checker error with a line of the spec; where the
emitter cannot yet write a form the checker accepts, it refuses with
`not-yet-emitted`, which is a debt with an issue.

Only the type-check stage reads bindings and talks to Postgres. Sealed
types become an interface and `when` a switch; `T?` becomes a pointer; a
failure is a panic that its own raise scope recovers; `context.Context`
rides in the `Tx` and `Db` handles and never appears in source. "The
emitter" below has the rest, and "The server" what serves operations.

## The SQL pass

The model is Rust's sqlx: every statement is a constant, checked by
asking Postgres to prepare it.

1. Connect to a development database with all migrations applied.
2. Rewrite `$name` and `${expr}` to `$1`, `$2`, ... and prepare the
   statement.
3. Read the parameter types and result columns from the statement
   description (pgx: `ParamOIDs`, and per field `DataTypeOID`, `TableOID`,
   `TableAttributeNumber`; confirm against the pgx version in use).
4. Map types by `spec.md` section 10.4, resolving domains, enums and
   arrays through the catalog.
5. Decide nullability by section 10.5: non-null only for a plain
   reference to a `NOT NULL` column not on the nullable side of an outer
   join, which the pass tells apart from one that may be null where the
   join finds a row
   (the class that holds it is absent where it is null); `as "name!"`
   and `as "name?"` override. What is written to a `NOT NULL` column is
   read from the same tree and the catalogue.
6. Hand the signature to the checker, whose facts the emitter writes
   the call from ("The emitter" below).

Postgres does not report result nullability; that is the pass's own
work. A later step caches results by statement text and schema hash so
a build can run without a database.

Checked on a real schema with plain `PREPARE` (stage 1): Postgres infers
parameters and columns through domains, citext, enums and arrays, and
rejects a misspelt column, a mistyped comparison and an unknown enum
label, each with a position.

## The checker

The checker reads the parser's trees, the prelude's declarations
(`spec/13-bindings.md`) and the SQL pass's signatures. It reports errors,
or hands the emitter facts beside the syntax tree: tables keyed by tree
node, as Go's own type checker gives.

- The type of every expression, and what every name refers to.
- For each call, the function chosen, its settled type arguments, and
  whether it can fail and with what error type.
- Where a name, or a path of properties read from one, is narrowed, and to what.
- For each `sql` literal, its signature and the column that fills each
  property.
- For each `api` list, its operations in order, and the wire types they
  reach.

Every function, lambda and call is marked as able to fail with an error
type `E`, or not, whichever spelling the author used, so the emitter
knows one notion of a fallible function. The checker asks for a
literal's signature through one function: the SQL pass answers in real
use and a test answers with signatures of its own, so the checker's
tests need no database.

There is no second, simplified tree, because its right shape depends on
the Go to be emitted. The emitter therefore handles every surface form.
A simplifying step can be added between the two later, reading the same
facts.

Kogo's own rules, those on gates, a transaction's end, `action fun`
and the lists with their roles, are kept apart from the type checking. The checker stays
one package, but each such rule lives in a file of its own in `check/`,
runs after type checking over its result, and has its own error code;
the files that check types (`expr.go`, `call.go`, `stmt.go`,
`types.go`, `decls.go`) hold none of them, and the spec states each in
a section of its own. A reader finds a rule in one file and can read
the type checker without the rules. It binds the rules agreed on 17
and 18 Nov 2026; code already written is not moved (`decisions.md`).

## The emitter

The emitter writes Go from a checked program and the checker's facts.
The Go is read (principle 5), so of two ways to emit the same
behaviour the one a reader follows wins over a simpler emitter.

**What it produces first.** A library: one Go package per Kogo package,
called by a hand-written Go driver that compares results with expected
ones. No server, no RPC, no `kogo run`. It is built in three slices,
each proven by running: pure code (examples 01 to 06 and 20), failures
(07 to 09), then SQL and transactions (10 to 19 and 21, against the test
database). Examples 01 and 02 are cusoon2's pay and discount arithmetic,
so the first side-by-side run with the Kotlin original can follow the
first slice. Emitted names must be ones a driver can call.

**Layout.** `kogo emit` writes each Kogo package under Go's
`<out>/internal/`, `a.b`'s at `<out>/internal/a/b/kogo.go`, and one
package at `<out>` itself, the facade, which is all that Go outside
`<out>` may import: Go refuses the rest as `use of internal package`.
The facade names each list, each `_op` of an `unchecked` list, each
data class and enum that a list's environment or an `unchecked` input
reaches, with its chain, each top-level `val` marked `@ForHost`, and,
when tests are emitted, each test file's environment and what it
reaches, with its chain, and a blank import of each package that holds tests. So Go may name what Kogo
hands it to host, and no fun: a fun called with a `Db` of Go's own
would go around its list's check (`decisions.md`, "Where Kogo ends and
Go begins"). Go placed inside `<out>` may still import the rest, as
the emitter's own tests do.

**Values.**

| Kogo | Go |
| --- | --- |
| `Int`, `Long`, `Double`, `Boolean` | `int32`, `int64`, `float64`, `bool` |
| `T?` | a pointer, nil for `null`, for every `T` |
| data class | a struct, passed by value |
| sealed interface, and `Either` | an interface; `when` is a switch, `is` a type test |
| enum | a named string |
| `List<T>` | a slice, never changed once built |
| lambda | a function value |
| generic function | a generic function, its type arguments written out |

`==` is Go's `==` where the checker knows the type is a number, a
string, a `Boolean`, an enum or a data object. Two values of a data
class or a sealed interface of the program's that some `==` compares
are compared by the type's own `==`, written field by field: the data
class's method `Equal`, the sealed interface's function `Name_equal`.
A `T?` of either is a nil test and then the type's own, by
`rt.EqualBy(a, b, Pos.Equal)`. The emitter records each such `==` with
`rt.Own` from an `init`, and the prelude compares the elements of
`contains`, `distinct`, a `Set` and a `Map`'s keys by the one recorded
for their type. Everywhere else one runtime function walks both
values: Go compares a pointer by address and does not compare slices.
The same walk gives `toString()` its text. Go has no wider type for a
container, so a `List<Ok<Int>>` used as a
`List<Outcome<Int>>` is copied and an `Either<Missing, A>` used as an
`Either<StoreError, A>` is rebuilt; one value widening is free or takes
an address.

**Failures.** `raise` and `bind` are ordinary calls that panic; the
`either { }` block recovers and gives the failure as a value, as Arrow
does with an exception. Each scope has a handle: the block of `either`
is a Go function that takes it as its first parameter, and the lambdas
inside capture it. No function a program declares takes a hidden scope
parameter, since a function that can fail returns an `Either`; the
core's own forms, `raise`, `ensure`, `ensureNotNull` and `bind`, are
given the handle of the innermost scope they are written in, and fail
with its error type. A failure carries
the handle it was raised on, so a scope recovers only its own. A panic
of any other kind is a bug (section 8 of the spec) and passes through
untouched. So a failure works anywhere inside its scope, lambdas
included, and the prelude needs no failure-aware copies. The prelude's
Go must hold no lock and leave nothing half done while it calls a
lambda.

**Strings** are Go strings counted as Kotlin counts: UTF-16 units. An
operation that would leave half a surrogate pair leaves U+FFFD.

**`if`, `when`, `?:` and `?.` as values.** Go's are statements. Where
the value goes straight into a `val`, an assignment or a `return`, or is
the result of a function or lambda, the emitter writes a Go `if` or
`switch` whose branches store or return, a `val` declared just before
it. Anywhere else a `?:` or a `?.` is one call of `rt`: `rt.Or(x,
func() T { return y })`, or `rt.OrNull` where `y` may be null, and
`rt.Safe(x, func(t T) *U { return … })`. Go reads `x` as the call's
first argument, and the function is called only when `x` is null, or
for `?.` only when it is not. A bare `T`, which may stand for a
nullable type, keeps the function called on the spot. An `if` or a
`when` is wrapped in a function called on the spot.
A function cannot hold a `return`, `break` or `continue` of the Kogo
function, so the checker refuses one buried in a larger expression.
Evaluation stays left to right, which Go does not promise for every
operand: tests must show it.

A `val` of any other value is one line, `var x T = v`, never `x := v`,
which would give `x` the type of `v`.

**The prelude's Go** is hand-written in this repo with its own tests:
`rt` holds what every program needs whatever its prelude (the walk
behind `==` and `toString()`, `Unit`, `Char`, the helpers the emitter
calls), and `prelude/kogo` and `prelude/kogo/time` hold the Go behind
the declarations of Kogo's packages `kogo` and `kogo.time`. One test
emits a file that uses every declaration of `prelude/`
and compiles it. It depends on nothing but the Postgres driver: ids and
times are small types of our own over the standard library, `Re2` is
Go's, and `Decimal` holds what Postgres sent and has no arithmetic.
`Map` and `Set` are one ordered implementation that compares keys by the
runtime walk of `==`, so no key type is refused. Go has no overloading;
one naming rule gives each overload, the prelude's and a program's, its
Go name.

**A chain for hand-written Go.** The application's `main` builds a
data class that Kogo declares, the environment or a route's input, by
a chain the emitter writes: one step for each property, named for it,
in the class's order, each returning a type that has only the next
step (`DeliveryFailure_needsRcpt`: new emitted names, which the
naming rule takes in), the last returning the class. A property left
out, misplaced or misnamed does not compile. It is written for each
list's environment and each data class an input reaches, and,
when `kogo test` emits, each test file's environment; the emitter's own Go keeps the keyed literal (`decisions.md`, 18 Nov
2026).

**The request's context** is held by the `Tx` and `Db` handles. Section
7 of the spec puts a handle wherever the database is touched, so no
function takes a hidden context, and a program with no requests carries
none. A driver makes a `Db` from a connection pool and a context.

**SQL.** Each of the five calls is a call of the prelude's Go, given the
`Tx`, the statement as Postgres takes it, and what each parameter
binds. A call that reads rows also passes a function, written from the
checker's facts, that scans each column into a variable of its own and
builds `R` from them: Go's compiler checks every row type against its
columns, and nothing is found by reflection. A column that may be null
is read as a pointer and any other as it is, so the driver refuses a
null where the row type has none. The prelude's types take themselves
to and from the driver's. A column of a composite type is sent as a
column that says whether it is null and one for each field, by name,
so no composite value reaches the driver. An array type Postgres does
not ship is read once the connection's driver has been told of it.
An array is read by the prelude's `Array`, which refuses what a `List`
cannot hold (principle 4). A nullable nested data class filled by prefix is null
where its columns null only through the outer join are.
`db.tx` begins, commits and rolls back around its block, and
`tx.atomically` is a savepoint; whatever Postgres refuses is a panic,
which rolls back on its way out as a failure does.

## The server

Serving operations (`spec/15-operations.md`) adds no stage to the
pipeline: the checker reads each `api` list, the emitter writes a table
for it, a Go library serves the table, and the application's own Go
starts it.

**The checker** holds the list's rules: each fun's four parameters and
its `Either<String, A>` or `Either<Refused, A>`, one environment type
for a list, and every input and answer a wire type. It hands the
emitter each list with its operations, and whether each takes a `Tx`
or a `Db`.

**The table.** For each list the emitter writes one Go value in the
list's package: each operation's name on the wire, its kind, and its
fun. Beside it stands a typed value for each operation
(`Logout_op`), by which a route in `main` calls its operation with
the emitted input type; a browser's call never names an operation's
Go, so the naming rule's neighbours never reach the wire.

**The library** is hand-written Go in this repo, the Go of package
`kogo.rpc`, beside its `Request`. Given a table, a connection pool and
the environment it is an `http.Handler` that does what section 15 says:
it finds the operation, reads the input strictly, runs a `Tx` operation
in a SERIALIZABLE transaction with reruns, commits or rolls back, writes
the answer, and turns a panic into a 500. JSON is read and written by
one walk over the emitted types, as `==` is, by the names the structs
already carry: no reader or writer is emitted for each type. Go's
reflection does not list an enum's constants, so the table carries each
that its inputs reach. Reruns are those of `db.tx(serializable = true)`,
here with a limit, since a person is waiting: one deadline on the whole
request, 90 seconds unless `main` says otherwise, that ends whatever it
waits on, a connection, a statement or a rerun, and past it the answer
is 503. A database that is down is a 503 too, and a client that left a
499 nobody reads, so that a 500 always means a bug.

**The application's `main`** is Go that it writes once: read the
configuration, open the pool, build the environment's handles, mount
each list's handler at its path, write its routes, listen, and drain
on a stop; or start the runner, or run a command. For cusoon2 it is
about 315 lines, 230 of them code, of which about 95 grow with its
services, its own keys and its routes (`doc/main.md`). Ports, paths
and other routes, a webhook say, stay out of the language: a route is
Go in `main` that calls an ungated operation of a list `main` does
not serve to the browser (`doc/gates.md`, "Routes that are not
operations"). There is no `fun main` and no `kogo serve`. A Go test
calls a table without HTTP.

**Settings.** The configuration file has two owners. What makes a
handle or opens the server (the database, each service's address and
secret, the port) is Go's, read by a struct in `main`. A value that
Kogo code reads is a setting: the application declares its settings
as a data class, the file holds them in one object, and `main` hands
that object to the strict reader an operation's input is read by, in
one line; the environment holds the result as one property. Every
setting is stated, a key the class lacks is reported and ignored, and
a new setting needs no Go (`decisions.md`, 18 Nov 2026).

**Logging.** One id for each HTTP request, given before any rerun and
written on every line about it: an id for each attempt makes a rerun
look like a second request. For every request: the operation, the
outcome (ok, refused, or the status), the time taken, and how many
reruns it took, on the one line: Postgres's own log has each conflict
with its cause, since a serialization failure and a deadlock call for
different investigations. For a database that is down, one line with
the driver's error and no trace. For a panic: its message and a trace
that names the Kogo file and line. Never an input, an answer or a refusal's
words: they carry login codes and personal data. `main` makes one
logger and hands it to everything: the handler, each HTTP handle, the
runner and the `Log`. Kogo's Go logs each boundary once, with a fixed
message and fields, none of the application's words and no bodies.
Application code logs through `kogo.log` only what no boundary can
see.

**TypeScript.** `kogo ts` writes one file for each list from the
checker's facts: the wire types, the answer's type and the table of
operations. Nothing is found by reflection. The file is checked in, and
an application's own checks run `kogo ts` and fail when `git diff`
shows a change, so Kogo needs no flag for a stale file. The one file
that diff cannot show, that of a list gone, `kogo ts` refuses itself,
as `kogo emit` does its Go. The client
that calls `fetch` is the application's: it depends on its cookies and
its UI framework.

**Origin and CSRF** are designed in `doc/origin.md` and not built. A
list names its check, which the handler runs first for every request
of the list, before the name's 404, the method's 405 and the body,
in a read-only transaction of its own that it rolls back; the check
compares the Origin, then the CSRF token. A list that names none is a
type of its own (`rpc.Unserved`, its fields unexported) that only
`rpc.NewCalls` takes, so mounting it is a compile error. A refused
check is answered 403, `text/plain`, with the check's words, and
logged by its status alone, so the `served` line tells it from a body
that could not be read (`decisions.md`, 18 Nov 2026). Cookies are
designed in `doc/gates.md` ("Ungated: logins and logout"), and
the time limits of outbound calls in `doc/work.md`. Workers are
designed there too, and built: `spec/18-workers.md`.

## MVP steps

The MVP is a real cusoon2 module, with SQL, that matches its Kotlin
original exactly when run side by side and is served over typed RPC.
It is done when all five steps are.

1. The SQL pass, as a Go library and a command.
2. Parser and checker for what the first ported module uses.
3. Go emitter.
4. Differential runs of ported modules against their Kotlin originals:
   the invoice ledger, then suppliers and businesses with SQL.
5. The server, as "The server" above has it: the `api` list, the Go of
   `kogo.rpc`, the emitted table and `kogo ts`.

The run is side by side: one file of cases, hand-picked edges and a few
thousand random ones from a fixed seed, feeds both the Kotlin and the
emitted Go. Every result is compared exactly: whole numbers digit for
digit, a `Double` bit for bit, text character for character, `null`,
lists in order, data classes field by field; a case that throws in
Kotlin must panic in Kogo with the same message. There is no tolerance,
and passing is zero differences beyond those accepted and owed, since
the MVP stops at the comparison and replaces nothing. Each difference
is a mistake in the port, a fault in the emitter or the prelude, one
Greg accepts or one owed, both recorded (Ports). The first module is
cusoon2's invoice ledger and pay arithmetic, which needs only the
emitter's first slice; the second, once SQL runs, is suppliers and
businesses, where the same result also means the same rows changed from
identical copies of a database, with the clock and new ids supplied
alike. The port, the drivers and the cases live in cusoon2, since
nothing specific to it enters this repo, and the port names the cusoon2
commit it matches.

## Keeping the general language open

- Lower `Either`, `bind`, `raise` and `Raise<E>` to one internal notion
  of a fallible function, so the surface can change later.
- Define Kogo's own semantics for numbers, equality, collection order
  and absence; never inherit Go's by accident.
- **What Go would decide, Kogo states.** All Go in the prelude, a
  binding, the handler and the database handle alike, does what the
  spec states. Where Go, the driver or its pool has a default that
  reaches a caller, a statement or the network, the spec has a row
  saying what Kogo does, the default kept or another, and a test
  holds the row. A setting of what the application makes and hands
  over, as its pool, is a requirement, checked at start with a
  message that names it. The tables are in `prelude/http.kg`,
  `prelude/mail.kg` and spec 15.5 (the handler, the database handle); an
  application's `main` is its own (`doc/main.md`).
- Bindings wrap Go libraries; they are declarations and compile to
  nothing.
