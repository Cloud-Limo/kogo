# Tests of queues and operations

How a Kogo test runs code that opens its own transactions: a queue's
runner, the server's handling of one request, a command's fun. Ruled
by Greg on 1 Dec 2026, in the second sitting on DEV-1141, from what
that issue's runs 1, 3 and 4 built on its branch. What is not his is
of two other kinds, each marked: the lead's rulings of the same day,
and what run 1 or run 4 chose as it built, "as built", which no one
has ruled and a build may change. Spec 16 is the plain test, and
stands as written until each piece below lands with its own change to
it: `committing` in DEV-1431, the stand-in and the clock in DEV-1432,
`call` in DEV-1433, `serve` with the runner's build. The runner itself
is `doc/work.md`, "Workers".

What is marked "DEV-1427's review" is a lack that review found in
the shape, met each by a test of its sample; that each is built with
the form, in the issue named, and does not wait for the first port
that meets it, is the lead's ruling of 1 Dec 2026, since every one was
met already and together they are about 35 / 40.

**A queue's test and an operation's test commit.** That is the one
sentence of this file the rest serves.

**A test reads at a glance** (Greg, 2 Dec 2026, DEV-1456): its
sentence says what is tested and its body how, and nothing else
stands beside them, no name and no list. A test is found by its file
and its sentence, whether by a failure, which prints both, a search
or a person reading the file, so a sentence says what is tested that
its file's name does not: where the file tests more than one
operation or fun, it is led by the one it tests (DEV-1585).

## 1. Two kinds of test, by what the code takes

A test hands the code what it takes.

- `test "…" { tx, env -> }` is spec 16 as it stands: one transaction
  at SERIALIZABLE, always rolled back. It is for code that takes a
  `Tx`, and opens none.
- `committing "…" { db, env -> }` is for code that opens its own
  transactions: the runner, the server, a command's fun. The block
  takes a `Db`, and that `Db` commits as it does in the program,
  which spec 16.2 already says of one. A command's fun is handed the
  test's `Db` itself.
- Both kinds stand in one test file, and fail and report as spec
  16.2 says.

Why it commits: a test that rolls back can only imitate the program's
transactions, with savepoints, and the imitation's gaps pass in
silence. Built that way on the sketch, a queue that never entered its
tenant passed its test, a deferred constraint never fired, another
session's commit was not seen, a lock was held to the test's end and
`now()` was one instant for every step; the first two were mended by
hand and the other three could not be. On real transactions none of
them arises. Greg: "committing is simpler and better, two sides of a
triangle which also has slower".

**The copies.** The test runner gives each committing test a database
of its own, copied from a template, and drops it when the test ends.
A test sees the rows the template held and those it committed, never
another test's.

- The test main names the template, beside the pool it hands
  `test.Run` (as run 4 built it). Postgres copies a database only
  while nobody is connected to it, so the template is not the pool's
  database and no session stays on it. A list with a committing test
  and no template fails and says what to add to the test main. How the
  template is named, keeping `test.Run`'s form, is DEV-1431's.
- A copy carries the template's own settings (`alter database … set`
  and `alter role … in database … set`), which `create database …
  template` does not: the runner reads them once and sets them on
  each copy (as run 4 built it).
- The tests' role may create a database, owns the template or finds it
  marked `is_template`, and needs nothing to signal with. In this
  repository `mise run testdb` makes `kogo_test_NNN_template` from
  `testdata/schema.sql`, shuts it to connections and grants that. Where
  an autovacuum worker is on a copy the forced drop is refused, for a
  role without `pg_signal_backend`; the runner then ends the role's own
  sessions on it and drops it without force, which cancels the worker
  and waits up to 5 s for any other session (DEV-1451). Postgres 18's
  `pg_signal_autovacuum_worker` does not let the forced drop through.
- A copy is named for the template, the run's process and a count, and
  dropped `with (force)` when its test ends. At its first committing
  test a run drops the copies, each known by its name and the comment
  the runner puts on it, or on the same run's copy with the count 0,
  whose process is no process of this machine, ending no session and
  keeping a copy that has one (as run 4 built it).
  **The sweep is safe on one machine** (the lead, 1 Dec 2026), and the
  spec says so: a run on another machine against the same server would
  look dead to it, and a copy in its first milliseconds, made and not
  yet connected to, could be dropped. Postgres records no time a
  database was made, so there is no sweep by age.
- **The test main turns `synchronous_commit` off on its pool** (the
  lead, 1 Dec 2026), with a comment that says why. Nothing a test can
  see changes, only what a crash of the server would keep, and a
  committing test's own work then costs what it cost on savepoints:
  the desk's fifteen tests, copies left out, 55 ms against 47 ms,
  where they were 165 ms with each commit waiting for the disk. Spec
  16.2's test main shows it.

**Who a test is.** A test's `Db` and `Tx` act as the role the
program's requests do (the lead, 1 Dec 2026), so that a test of a
policy cannot pass for the wrong reason. There is no `owner(db)`
(the lead, 1 Dec 2026): DEV-1427 asked for a second `Db` through
which a command's test acts as the tables' owner, but an application
whose command takes the owner's role itself, first in its own
transaction, as cusoon2's port does, is handed the test's `Db` and
needs none. An application that connects as two roles brings it
back. A fixture that only the owner may write takes the role the
same way, for its own transaction.

**In a committing test**, the code's serialization failures and
deadlocks are run again as in the program; "nothing reruns it" is of a
`test`. The test's own reads and writes are each a `db.tx { tx -> … }`,
a transaction that commits and begins with no setting left from the one
before, so a table under row-level security is entered each time. A
helper of the test file that takes a `Db` and opens its own
transaction keeps a test as short as before: `fun dispatch(db: Db, id:
Uuid): Row = db.tx { tx -> … }` (as run 4 built it).

**An environment that holds a `Db`** is refused in a file with a
committing test: it points at the database the test main opened, not
at the test's copy. The checker refuses it, `env-db` (DEV-1436).

**Deferred constraints at the end of a plain `test` are not forced**
(Greg, 1 Dec 2026). Neither cusoon2's schema nor Kogo's has one, and a
committing test is where one fires. Spec 16.2's sentence stands, of a
`test`.

## 2. A stand-in for an outside service

```kotlin
val courier = standIn(env.courier, listOf(answer(200, """{"tracking": "T-1"}""")))
val there = env.copy(courier = courier.http)
// … the code under test runs with `there` …
val sent = courier.seen().single()
assertEquals("POST /v1/bookings", sent.line)
assertEquals("""{"address":"1 High St","grams":500}""", sent.body)
```

```kotlin
external fun standIn(like: Http, answers: List<Answer>): StandIn
external val StandIn.http: Http
external fun StandIn.seen(): List<Sent>

external fun answer(status: Int, body: String): Answer
external fun silence(): Answer                          // takes the request and never answers
external fun hangUp(): Answer                           // closes the connection unanswered
external fun Answer.first(block: () -> Unit): Answer    // runs before it answers

external val Sent.line: String
external val Sent.body: String
external fun Sent.header(name: String): String?
```

- A stand-in is a real server on a port of this machine, made by the
  test. Its handle is like the one it replaces in everything but its
  address (the encoding, the limits, the headers the test main gave),
  so the application's own client code runs, where a fake of the
  client would replace it.
- It gives its answers in order, one a request. `silence()` is how a
  test makes a call time out, so the rare path runs every day.
- It ends with its test, and fails it for a request past the script
  and for an answer scripted and never asked for. Neither is written
  in the test. Each failure names a line: a panic in a `first` block
  its own, and a stand-in's own failure the line that made it
  (DEV-1427's review, built in DEV-1432).
- `first` is how a test changes the database while a call is out: its
  block runs before the stand-in answers, and in a committing test it
  commits, as another session would. A block that acts is refused
  (`action-kept`).
- The test runner refuses an environment that holds a handle to
  anywhere but this machine (`outside`), so code that is handed no
  stand-in reaches nobody. It asks every handle that reaches a
  service where it points, through an interface the handle answers,
  so that an application's own binding (spec 13.1) and the mail
  sender are held as `Http` is (DEV-1427's review, DEV-1432).
- An `Smtp` has a stand-in of the same form, one answer a send,
  each given at the message's end or `.at(command)` (spec 16.4,
  DEV-1481). It is `prelude/kogo/mail/smtptest`, the server the
  binding's own tests talk to, so the two meet one server.
- `assertContentEquals` compares two `ByteArray`s, as Kotlin's does;
  `assertEquals` and `assertNotEquals` on them are refused as `==`
  is, `bytes-equality`, where today they compile and fail on equal
  bytes (DEV-1427's review, DEV-1432).

## 3. The time

`env.copy(clock = fixedClock(at))`. A work list's environment holds
exactly one `Clock`, and the runner reads the time from it and has no
other. `now()` in a statement is Postgres's clock, not the test's.

## 4. A queue's test

```kotlin
committing "bookCourier books the courier once under the row's key, and records the tracking" { db, env ->
    val id = db.tx { tx -> queued(tx, env, "1 High St") }
    val courier = standIn(env.courier, listOf(answer(200, TRACKED)))
    val there = env.copy(courier = courier.http)
    assertEquals(Served(Outcome.Done, null), serve(db, there, bookCourier))
    assertEquals(Outcome.Idle, serve(db, there, bookCourier).outcome)
    assertEquals("POST /v1/bookings", courier.seen().single().line)
    assertEquals("booked", db.tx { tx -> status(tx, id) })
}
```

```kotlin
external fun <E> serve(db: Db, env: E, queue: Queue<E>): Served
external fun <E> serveEach(db: Db, env: E, queue: Queue<E>): List<Served>

data class Served(val outcome: Outcome, val alert: Alert?)
```

- `serve` is one pass of the queue through the code the runner's loop
  serves it by, on the transactions that loop opens: for an effect
  the claim and `prepare` in one, `act` with none open, `record` in a
  second.
- `act` is really called, with what `env` holds.
- The alert function is not called; a test calls one that takes a `Tx`
  itself. The `Alert` it would be handed
  comes back in `Served`, null where nobody is told. In the program
  the loop sends what a row's serving gives back, so a test reads the
  alert through the same code.
- A queue's name is a value, a `Queue<E>`, so the environment handed
  to `serve` must be the queue's.
- `serve` is for a pass of one row. A queue served `over` several
  values gives a row for each: `serveEach` gives the list, and `serve`
  fails the test for such a queue and says so. Each row's `wrote()`
  is what its value's pass left, so `unread-writes` holds such a
  queue as it holds one served by `serve`.
- A test that needs two sessions is written in this kind: a
  transaction held open while the runner, on another connection, is
  served. Three of the Kotlin daemon's 74 tests need it (a locked row
  skipped, twice; a lock's strength); they are written with the
  daemon's port. Greg: "Three of 74 is rare enough for me not to care
  at this point".
- A pass that broke, where the runner could not serve the queue at
  all, is a panic in the test, with what the runner logged (as run 1
  built it).
- A job's steps that take a `Tx` and open none are tested in a plain
  `test`, by hand, which calls `next` and `failed`.

## 5. An operation's test

```kotlin
fun page(): Request = request().with("Origin", "https://desk.example")

fun clerk(tx: Tx, name: String, depot: String, manager: Boolean): Request {
    val token = randomString(40)
    tx.execute(sql"insert into clerk (name, depot, manager) values ($name, $depot, $manager)")
    tx.execute(sql"insert into desk_session (token_hash, clerk) values (${sha256(token)}, $name)")
    return page().withCookie("desk", token)
}

committing "withdraw keeps nothing of a withdrawal it refused" { db, env ->
    val ann = db.tx { tx -> clerk(tx, "ann", "north", false) }
    val id = db.tx { tx -> handedOver(tx, "north", env.clock.now()) }
    assertEquals("The courier has parcel $id: ask a manager.",
        call(db, env, ann, desk.withdraw, ParcelRef(id)).refused())
    assertEquals("booked", db.tx { tx -> statusOf(tx, id) })
}
```

```kotlin
external fun <E, I, A> call(db: Db, env: E, request: Request, row: Row<E, I, A>, input: I): Called<A>

sealed interface Called<out A> {
    data class Ok<A>(val value: A, val cookies: List<Cookie>) : Called<A>
    data class Refused(val message: String, val field: String? = null) : Called<Nothing> // the gate's or the work's no
    data class Forbidden(val message: String) : Called<Nothing>   // the list's check's no, a 403
}

external fun <A> Called<A>.ok(): A                  // the value, or a failed test that says what was answered
external fun <A> Called<A>.cookies(): List<Cookie>  // the cookies an answer set, or a failed test
external fun <A> Called<A>.refused(wrote: List<String> = listOf()): String  // the words; fails where it wrote else
external fun <A> Called<A>.wrote(): List<String>    // what the call left, a line each (spec/16-tests.md 16.7)

external fun request(): Request
external fun Request.from(clientAddress: String): Request
external fun Request.with(header: String, value: String): Request
external fun Request.withCookie(name: String, value: String): Request
```

`uncalled(desk)` gives the names of the rows of the list `desk` that
the test has not called so far; `desk` is an `ApiList` there
(DEV-1433, decisions.md).

- `call` is for tests alone. It runs what the server runs for one
  request, entered under HTTP: the list's check, the gate the list
  names for the row, the work, and the commit or the rollback of a
  refusal. A conflict is run again as the server runs it.
- `desk.withdraw` is a row of an api list as a value, a
  `Row<E, I, A>` whose three types the checker reads from the
  operation. It is a test file's alone (`test-only` elsewhere). The
  list is the file's own package's or an imported one, `import
  shop.desk.desk`, so a test calls through the list's own check and
  gate whichever package it sits in; `import-cycle` refuses the
  import where the list's package imports the test's (DEV-1489).
  `uncalled` counts the calls for the list, whichever package's test
  made them.
- Who calls is a `Request` the test makes. The session its cookie
  names is a row the test writes, in a fun of its own package.
  `with` replaces a header of its name, and `withCookie` a cookie of
  its name, as a browser keeps one (DEV-1427's review: it added a
  second, and the server read the old session).
- A panic in a call fails the test at the line that raised it. Any
  answer but a 200 and the check's 403 fails the test and says what a
  browser would have been answered.
- A test sends a value, never a body's text: what the strict reader refuses
  stays `rpc.TestStrict`'s.
- An action runs during a call where the operation acts, as `act`
  does in `serve`.
- A table of every operation against every caller is one committing
  test, a fresh target for each cell that writes: a cell's
  independence is its author's care, where the Kotlin's was a
  rollback, so cusoon2's two such files do not translate line for
  line. `assertEquals(listOf<String>(), uncalled(desk))` fails it when a row
  of the list has no cell (DEV-1427's review, DEV-1433).
- An `api` list may stand in a test file, which is how a test sees
  what a gate bound or tests the frame with an operation of its own;
  like the rest of a test file it is in no program.
- A route of `main`'s, as a webhook's secret and the reading of its
  body, is Go's and tested in Go with `net/http/httptest`; the
  operation behind it is a row, and `call` calls it.

This is DEV-1417's Question 1, answered (b), through the row, and its
Question 2, answered (a), the clock in the environment.

## 6. What holds each guarantee

| Guarantee | Held by |
| --- | --- |
| A queue's or an operation's test runs the program's transactions | `serve` and `call` take a `Db`, and a `Db` commits |
| A test sees no other test's rows | a database for each committing test; the rollback of a `test` |
| A test acts as a request does | its `Db` and `Tx` are the requests' role |
| A test reaches no real service | the test runner's `outside`; the stand-in |
| A call the code did not make, or made twice, fails the test | the stand-in's end |
| The environment is the queue's, the input and answer the operation's | `Queue<E>` and `Row<E, I, A>` |
| A test names no gate but the list's | `call` takes the row |
| A table of callers misses no operation | `uncalled(list)` |
| No program calls `serve`, `call` or a row as a value | `kogo.test` is a test file's; `test-only` |
| A refused call wrote nothing, or what it names | the record's triggers; `refused()` reads the call's window |
| An operation or a queue that writes has a test that lists what it left | `unread-writes`, where the test main sets `test.Unread` |
| Every operation is called by some test | `uncalled`, where the test main sets `test.Unreached` |

Not held: that a stand-in answers as the real service does, and that
`now()` in a statement agrees with the test's clock. For the first,
cusoon2 may check each stand-in against the vendor's test mode now
and then, outside the suite.

"A test calls no action" (DEV-1395) stands in its words: the checker
refuses an action called from a test's block, `unmarked-action`. An
action runs inside `serve` and `call`, against a stand-in, and
`outside` refuses a handle that leaves the machine. The reason the
rule gives changes: in a committing test nothing is rolled back, so
the reason is that the action would act for real, on whatever the
environment's handles reach.

## 7. The cost

Measured on the sketch by DEV-1141's run 4, on this VM: a committing
test 52 ms (a copy 12, a first connection 4, a drop 28, the test 8),
against 3 ms on savepoints and the Kotlin's 25 ms for an operation's
test and 140 ms for a queue's. A suite of 300 lands at about 16 s to
the Kotlin's 20.5 s, one of 500 at 26.5 s to its 25.5 s, since
Gradle's 13 s come before the Kotlin's first test. Half of a test is
its drop: every `drop database` makes Postgres take a checkpoint of
the whole cluster, 9 ms to 125 ms by what else is dirty. Greg: "This
is not slow enough for me to not do it, given the other benefits, and
considering we can optimize in slices, at will".

**The copy is sized to the template**, and those figures are of a
small one, cusoon2's 10 MB. A copy and a drop take 40 to 65 ms at
8 MB, 85 to 115 ms at 37 MB and 235 to 300 ms at 210 MB (DEV-1427's
review, 4.5). An application whose tests need reference data, a table
of postcodes or a year of prices, pays a quarter of a second a test,
80 s for 300; for its files that read and need no commit it would
reach for the savepoints kept in hand (section 8).

**What a call left** (DEV-1628, spec/16-tests.md 16.7) costs a run
its own copy of the template with a trigger on each table, 50 to
110 ms, and the triggers' writes, about 0.3 s over cusoon2's port at
load 7; then two reads of the log's end a call or a pass, 0.3
to 0.8 s over the port's 2,059 calls and 235 passes (DEV-1622's
second sketch, under load 2.5 to 4.7). Reading a list costs about a
millisecond. Greg: "irrelevant".

## 8. Kept in hand, not built

Each is a change for when the time is felt, and none is in the spec.

- **`call` and `serve` on savepoints**, for a file whose tests are too
  slow, test by test: each of the code's transactions a savepoint of
  the test's, with settings reset round each and deferred constraints
  checked where it would commit. 3 ms a test. The sketch at 63c7075
  has it. It brings back the imitation's three silent gaps.
- **The next copy made ahead**, while a test runs, and the drop made
  behind it: 52 ms a test to 34 ms, measured, about 45 / 15.
- **Tests run at once**, each on its own copy: the test runner's
  state kept per test, failures printed in the list's order, and the
  copies' pools within the server's `max_connections`. About 40 / 20.
- **A template the runner makes** from a schema or from migrations:
  the test main names one that exists.
- **A sweep safe for two machines on one server.**

## 9. Not taken

- `serve` and `call` on savepoints of a rolled-back test, as the
  form: section 8.
- An operation's gate and work called by the test itself: no check
  runs, a refused call's writes stay, an `action fun`'s row cannot be
  called at all, and the gate is the test's copy and not the list's,
  so a stricter gate in the list leaves the test passing. Another
  package's list is imported instead (DEV-1489).
- A test file making its package's private call: the gate never runs.
- `owner(db)`, or a second pool named in the test main: section 1.
- A stand-in for each service in the test main's Go, which no test
  scripts or reads; answers matched by path.
- `Called` as an `Either`, which has no place for the 403 or a
  `Reply`'s cookies; a 500 as a value.
- Forcing deferred constraints at the end of a `test`.
