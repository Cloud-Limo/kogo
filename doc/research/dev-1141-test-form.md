# The test form for queues and operations, as ruled

Greg's rulings of 1 Dec 2026 (DEV-1141). Build from this file. The two
research runs whose answers are beside it built `serve` and `call` on
savepoints inside one transaction that is rolled back; that was not
taken. Where their answers or the sketch's code differ from this file,
this file holds.

Nothing here is in `spec.md` yet. What is built is on the sketch's
branch, on savepoints. The committing kind of test is on paper: a run
builds and times it before the form is final (section 9).

## 1. Two kinds of test, by what the code takes

A test hands the code what it takes.

- `test("…") { tx, env -> }` is spec 16 as it stands: one transaction,
  always rolled back. It is for code that takes a `Tx`.
- `committing("…") { db, env -> }` is new. It is for code that opens
  its own transactions: the runner, the server, a command's fun. The
  block takes a `Db`, and that `Db` commits as it does in the program,
  which spec 16.2 already says of one.
- The test runner gives each committing test a database of its own,
  copied from a template, and drops it when the test ends. A test sees
  the rows the template held and those it committed, never another
  test's.
- The test's own writes and reads are each a `db.tx { tx -> … }`: a
  transaction that commits, with no setting left from the one before,
  so a table under row-level security is entered each time.

Both kinds stand in a `tests` list, and fail and report as spec 16.2
says.

## 2. A stand-in for an outside service

```kotlin
val courier = standIn(env.courier, listOf(answer(200, """{"tracking": "T-1"}""")))
val there = env.copy(courier = courier.http)
// … the code under test runs with `there` …
val sent = courier.seen().single()
assertEquals("POST /v1/bookings", sent.line)
assertEquals("parcel_dispatch-$id", sent.header("Idempotency-Key"))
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
  address, so the application's own client code runs.
- It gives its answers in order, one a request.
- It ends with its test, and fails it for a request past the script
  and for an answer scripted and never asked for. Neither is written
  in the test.
- `first` is how a test changes the database while a call is out: its
  block runs before the stand-in answers, and in a committing test it
  commits, as another session would.
- The test runner refuses an environment that holds a handle to
  anywhere but this machine (`outside`), so code that is handed no
  stand-in reaches nobody.

## 3. The time

`env.copy(clock = fixedClock(at))`. A work list's environment holds
exactly one `Clock`, and the runner reads the time from it and has no
other. `now()` in a statement is Postgres's clock, not the test's.

## 4. A queue's test

```kotlin
val booksACourier =
    committing("books the courier once under the row's key, and records the tracking") { db, env ->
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
  serves it by, on the transactions that loop opens: for an effect the
  claim and `prepare` in one, `act` with none open, `record` in a
  second.
- `act` is really called, with what `env` holds.
- The alert function is not called. The `Alert` it would be handed
  comes back in `Served`, null where nobody is told. In the program
  the loop sends what a row's serving gives back, so a test reads the
  alert through the same code.
- A queue's name is a value, a `Queue<E>`, so the environment handed
  to `serve` must be the queue's.
- `serve` is for a pass of one row. A queue served `over` several
  values gives a row for each: `serveEach` gives the list, and `serve`
  fails the test for such a queue and says so.

## 5. An operation's test

```kotlin
fun page(): Request = request().with("Origin", "https://desk.example")

fun clerk(tx: Tx, name: String, depot: String, manager: Boolean): Request {
    val token = newId()
    tx.execute(sql"insert into clerk (name, depot, manager) values ($name, $depot, $manager)")
    tx.execute(sql"insert into desk_session (token, clerk) values ($token, $name)")
    return page().withCookie("desk", token.toString())
}

val keepsNothingOfARefusedWithdrawal =
    committing("keeps nothing of a withdrawal it refused") { db, env ->
        val ann = db.tx { tx -> clerk(tx, "ann", "north", false) }
        val id = db.tx { tx -> handedOver(tx, "north", env.clock.now()) }
        assertEquals(Called.Refused("The courier has parcel $id: ask a manager."),
            call(db, env, ann, desk.withdraw, ParcelRef(id)))
        assertEquals("booked", db.tx { tx -> statusOf(tx, id) })
    }
```

```kotlin
external fun <E, I, A> call(db: Db, env: E, request: Request, row: Row<E, I, A>, input: I): Called<A>

sealed interface Called<out A> {
    data class Ok<A>(val value: A, val cookies: List<Cookie>) : Called<A>
    data class Refused(val message: String) : Called<Nothing>     // the gate's or the work's no
    data class Forbidden(val message: String) : Called<Nothing>   // the list's check's no, a 403
}

external fun <A> Called<A>.ok(): A

external fun request(): Request
external fun Request.from(clientAddress: String): Request
external fun Request.with(header: String, value: String): Request
external fun Request.withCookie(name: String, value: String): Request
```

- `call` is for tests alone. It runs what the server runs for one
  request, entered under HTTP: the list's check, the gate the list
  names for the row, the work, and the commit or the rollback of a
  refusal. A conflict is run again as the server runs it.
- `desk.withdraw` is a row of an api list as a value, a
  `Row<E, I, A>` whose three types the checker reads from the
  operation. It is a test file's alone (`test-only` elsewhere).
- Who calls is a `Request` the test makes. The session its cookie
  names is a row the test writes, in a fun of its own package.
- `.ok()` is the value, or a failed test that says what was answered.
- A panic in a call fails the test at the line that raised it. Any
  answer but a 200 and the check's 403 fails the test and says what a
  browser would have been answered.
- A test sends a value, never bytes: what the strict reader refuses
  stays `rpc.TestStrict`'s.
- An action runs during a call where the operation acts, as `act`
  does in `serve`.

## 6. What holds each guarantee

| Guarantee | Held by |
| --- | --- |
| A queue's or an operation's test runs the program's transactions | `serve` and `call` take a `Db`, and a `Db` commits |
| A test sees no other test's rows | a database for each committing test; the rollback of a `test` |
| A test reaches no real service | the test runner's `outside`; the stand-in |
| A call the code did not make, or made twice, fails the test | the stand-in's end |
| The environment is the queue's, the input and answer the operation's | `Queue<E>` and `Row<E, I, A>` |
| A test names no gate but the list's | `call` takes the row |
| No program calls `serve`, `call` or a row as a value | `kogo.test` is a test file's; `test-only` |

Not held: that a stand-in answers as the real service does, and that
`now()` in a statement agrees with the test's clock.

## 7. What changes

**In `spec.md`, owed with the build:**

1. 16.1: `committing`; a row of an api list as a value; "a test calls
   no action" stands, and an action runs inside `serve` and `call`.
2. 16.2: a database for each committing test; `outside`; a stand-in
   ends with its test. The sentences on a `Db` and on deferred
   constraints stand: the second is of a `test`.
3. 16, new: `serve`, `serveEach`, `call`, `Called`, `ok`, `request`
   and its three funs, the stand-in and `fixedClock`.
4. 12: those names in `kogo.test`; `Queue<E>`, `Served` and `Outcome`
   in `kogo.work`; `Row<E, I, A>` in `kogo.rpc`.
5. 13: `Answer.first` keeps its lambda, so one that acts is refused
   (`action-kept`).
6. The workers' section: a queue's name is a value; one `Clock` in a
   work list's environment, with a code for none or two.
7. `decisions.md`: "A test calls no action" (DEV-1395) is bent by 1.

**In the runner's design**, from run 1 and kept: a row's serving gives
its alert back for the loop to send; the runner has no clock of its
own; it takes a `Db` and nothing more to open its transactions.

**Leaves the sketch:** `kogo.Within`, `SavepointsOf` and `nested(tx)`;
`reset all` and `set constraints` round a step; the tests that set a
runner beside its savepoints (`TestOneTransaction`,
`TestOneTransactionCall`, `TestServeIsTheRunner`); "a conflict in a
test is a panic"; the switches `KOGO_TEST_DB` and
`KOGO_TEST_TIMES_FILE`.

## 8. Not taken

- `serve` and `call` on savepoints of a rolled-back test: an imitation
  of the program's transactions, whose gaps pass silently. It stays in
  hand as a later change for a file whose tests are too slow, test by
  test: the sketch at 63c7075 has it.
- An operation's gate and work called by the test itself: no check
  runs, and a refused call's writes stay.
- A test file making its package's private call: the gate never runs.
- A stand-in for each service in the test main's Go, which no test
  scripts or reads; answers matched by path.
- `Called` as an `Either`, which has no place for the 403 or a
  `Reply`'s cookies; a 500 as a value.
- Forcing deferred constraints at the end of a `test`: no schema in
  hand has one, and a committing test is where one fires.

## 9. Before it is final

A run builds `committing` and moves the sketch's 35 tests (20 of
`parcels_test.kg`, 15 of `desk_test.kg`) to it, then times them both
ways, the copy, the drop and the first connection included, and
projects a suite of 300 and of 500 tests. Greg sees the figure before
any test is ported if it is clearly above the Kotlin's.

In hand, 1 Dec 2026, on this VM: a copy of a 10 MB template 27 ms, its
drop 15 ms, ten times each; a rolled-back `serve` or `call` test 2 to
3 ms; the Kotlin's operation tests 25 ms and its daemon's 140 ms.

## 10. Later

- The three Kotlin tests that need two sessions (a locked row skipped,
  twice; a lock's strength): now writable, one transaction held open
  while another is served; written with the daemon's port.
- A stand-in for SMTP, with the mail sender.
- Committing tests in parallel: each has its own database.
- A row of another package's list; a table of every operation against
  every caller wants `uncalled(list)` (run 3).
