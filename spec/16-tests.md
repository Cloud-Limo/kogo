# Kogo v0 specification: tests

## 16. Tests

A test is a declaration of a test file: a sentence that says what it
shows, and a block that shows it. A test file states once the
environment its tests take, and `kogo test` runs its tests in the
file's order, each in a transaction of its own, or, for a committing
test, on a database of its own.

```kotlin
package example.invoice

import kogo.test.assertEquals

environment Env

test "issue applies the card discount and makes a card invoice due at once" { tx, env ->
    val invoice = issue(tx, env.clock, cardBooking(tx))
    assertEquals(9975L, invoice.totalCents)
}
```

### 16.1 The test

- A test file is one named `_test.kg`. `kogo check` and `kogo test`
  read it with the rest of its package; `kogo emit`, `kogo ts` and
  `kogo table` leave it out, as Go leaves out a `_test.go`, so the
  program holds nothing of its tests (section 2).
- `test "sentence" { tx, env -> ... }` is a test, and `committing
  "sentence" { db, env -> ... }` a committing test: top-level
  declarations of a test file. `test` and `committing` are words of
  the language at the start of a top-level declaration, as `api` and
  `commands` are, and names like any other elsewhere; no file imports
  them. A test has no name: it is found by its file and its sentence,
  and a failure prints both. A file's tests run in the file's order.
- The sentence says what the test shows that its file's name does
  not, in the words a failure is reported with: in a file that tests
  more than one operation or fun, it is led by the one it tests. It
  is a string written out whole, with no template. Two tests of one
  file that say the same sentence are a compile error,
  `duplicate-test`; the same sentence in two files is two tests.
- `environment Env` states the type of every test's `env`, the
  application's environment, as an operation's is (15.2), or `Unit`
  for none. A file that holds a test states it once, after its
  imports and before any declaration; a file with a test and no
  `environment`, or one with `environment` and no test, is a compile
  error, `environment`, as is a second. `environment` is a name like
  any other elsewhere. A test file's may hold what a list's may not:
  `env-holds` is asked of lists alone.
- A test's block takes the `SerializableTx` of the test's transaction
  (16.2) and the environment, and gives nothing. So a test calls a fun
  that takes a `SerializableTx` as readily as one that takes a `Tx`.
- A committing test is for code that opens its own transactions: the
  block takes a `Db` on a database made for the test alone (16.2),
  whose transactions commit as they do in the program. Both kinds
  stand in one file. A test hands the code what it takes: code that
  takes a `Tx` gets the test's, in a `test`; code that takes a `Db`
  gets one that commits, in a committing test.
- A test or an `environment` in a file not named `_test.kg` is a
  compile error, `test-file`.
- A test of either kind calls no action (7.1): it would act for real,
  on whatever the environment's handles reach. What an action fun decides lives in
  an ordinary fun it calls, which a test calls with a value it
  makes. A test that calls one is refused, `unmarked-action`. An
  operation that acts runs inside `call` (16.5), where the server
  would run it, and a queue's `act` inside `serve` (16.6), where the
  runner would, each against the stand-ins a test hands over (16.4).
- An `api` list may stand in a test file, which is how a test sees
  what a gate bound, or tests the server's frame with an operation of
  its own. Like the rest of the file it is in no program.

### 16.2 The run

- `kogo test <dir> <out> <main> [<file>...]` checks the program with its test
  files and, when it passes, writes its Go under `<out>` as `kogo
  emit` does, tests included, then builds and runs the Go main
  package in `<main>`. That main is the application's: it makes the
  pool and the environments, and hands over its id maker if it has
  one (section 7), as the server's main does, and hands the pool and
  environments to the runner, `test.Run`. The runner runs every test
  file the main links in, each with the environment of its type. The
  main imports the one package at `<out>` (13.2), which names each
  test file's environment and links every test file; a file with no
  environment of its type, or one the main does not link, fails with
  code `no-env` or `not-linked`.

  ```go
  cfg, _ := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
  cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
  // A test's commit does not wait for the disk: it changes nothing a
  // test sees, only what a crash of the server would keep.
  cfg.ConnConfig.RuntimeParams["synchronous_commit"] = "off"
  pool, _ := pgxpool.NewWithConfig(ctx, cfg)
  test.Template = "shop_test_template" // for committing tests
  test.Unlisted = []string{"session"}  // what no list of a write holds (16.7)
  failed := test.Run(ctx, pool, os.Stdout, shop.Env_().Log(logger))
  ```

- The main names the template of committing tests in
  `test.Template`, before `test.Run`: a database with the schema, that
  no session is on (Postgres copies only such a database) and that the
  pool's role may copy: the role has `createdb`, and owns the template
  or the template is marked (`alter database … is_template true`). It
  needs nothing to signal with. Each committing test runs on a
  copy of it, made for the test with the template's own settings
  (`alter database … set`, `alter role … in database … set`) and
  dropped when the test ends, however it ends: the drop ends the
  test's own sessions, and waits up to 5 s for one the role may not
  end, an autovacuum worker's. A copy that a killed
  run left is dropped by the next run that makes one, which knows it
  by its name and by the comment the runner puts on it, or on the
  first copy of the same run, and drops no other database. A committing
  test that runs with no template named fails, and says to name one.
- Each `test` runs in a transaction of its own, which is rolled back
  when the test ends, however it ends. A test sees the rows the
  database began with and those it wrote, never another test's.
  The rollback covers `tx`; a `Db` the environment holds commits as
  it does in the program, and a `Log` writes where the test main's
  logger does. Such a `Db` is the test main's database, never a
  committing test's copy, so a file that holds a committing test and
  whose environment holds a `Db`, as a property or in a value it
  holds, is a compile error, `env-db`: a committing test hands the
  code its own `db`.
- A test's `Tx` and `Db` act as the role the program's requests do:
  the test main's pool connects as that role, and a committing test's
  copy is reached as it. A command that takes the owner's role first,
  in its own transaction, is handed the test's `Db` like any other
  code that takes one.
- The transaction is at SERIALIZABLE, which the runner states and
  does not leave to the database's default, and is run once. A
  test's transaction is SERIALIZABLE and alone; a test that must see
  what another connection commits meanwhile is written as a
  committing test. Alone means in the runner, which runs one test at a time:
  a `Db` the environment holds is another connection, and the test
  sees what that or any other connection committed before the test's
  first statement and nothing committed after it. A write that meets
  such a commit is a serialization failure, as is a cycle with
  another SERIALIZABLE transaction. Nothing reruns a `test`: a
  serialization failure in one is a panic that fails the test, as
  any statement Postgres stopped is (10.8). In a committing test,
  each `db.tx` is run again on a conflict as in the program (10.7).
- A `test`'s transaction never commits, so a deferred constraint never fires
  in it, and a test cannot make it fire: `set constraints` is a
  utility statement, which a `Tx` does not run (10.7). A value
  taken from a sequence is not rolled back, so a test does not assert
  one.
- A test passes when its block returns. A panic fails it: a failed
  assertion (`prelude/test.kg`), a bug in the code it calls, a statement
  Postgres refuses. Nothing catches a panic (section 8) but the
  runner, once, when the test is over. The tests after it run.
- An expected failure is tested as the value it is: call the fun and
  compare its `Left` (section 9). A statement that Postgres must
  refuse is seen with `tx.refusal`, or with `tx.attempt` beside the
  count of a write it accepted (10.8).
- A route of `main`'s, as a webhook's secret and the reading of its
  body, is Go's, and tested in Go, with `net/http/httptest`; the
  operation behind it is a row of an api list, which a test calls
  (16.5).
- Each test that failed is printed as one JSON object a line: `file`,
  `line` and `column` of the test, `code` (`test-failed`; a
  committing test that could not be run, for want of its template,
  is one), `test` (its sentence), `message` (the panic's) and `at`,
  the file and line the panic came from. A test file whose tests
  could not run is one object, at its `environment`, with the code
  `no-env`, `not-linked` or `outside` (16.4) and `test` empty; an
  operation or a queue whose writes no test read is one at the first
  test it wrote in, `unread-writes` (16.7); and an operation no call
  reached is one at its row, `uncalled` (16.5). A run in which none
  failed prints one plain line, the last, of how many tests ran: `12
  tests ran, and all passed`, `1 test ran, and passed`, or with no
  test found `0 tests ran: none was found`. The exit status is 0
  when every test passed, 1 when one failed, 2 when the tests could
  not be run.
- Test files named after `<main>` run alone, for the edit loop: `kogo
  test src out test rebook_test.kg`. A name is a test file's path,
  `<dir>` included, or the end of it from a whole name on, and names
  every file it ends. One that names no file with a test stops
  the run before any test, code `no-test-file`, exit 2. The whole
  program is still checked, and the tests of the files named run as
  they do in a full run; `test.Unread` (16.7) and `test.Unreached`
  (16.5), which read the whole run, are not asked. The last line,
  whether or not a test failed, is then `partial run, 1 of 61 test
  files: tests ran 4, failed 0`, and never a full run's. The run of
  every file, with none named, is the gate.

### 16.3 The layout

A test is laid out as a fun is: its head, `test "…" { tx, env ->`, on
one line, the body one level in, and `}` on a line of its own. Kogo
has no formatter, so `examples/23_test.kg` is the rule.

### 16.4 A stand-in and a fixed clock

A test reaches no service but on this machine. Where the code it
tests asks one, the test makes a stand-in for it, scripts its
answers, hands its handle over in the environment, and reads what it
was sent. Where the code reads the time, the test sets it.

```kotlin
test "quote gives what the courier answers" { tx, env ->
    val courier = standIn(env.courier, listOf(answer(200, """{"cents": 1250}""")))
    assertEquals(1250L.right(), quote(env.copy(courier = courier.http), "p-1"))
    assertEquals(listOf("GET /v1/quotes?parcel=p-1"), courier.seen().map { it.line })
}
```

- `standIn(like, answers)` makes a server on this machine and gives a
  `StandIn`, whose `http` is a handle like `like` in everything but its
  address: its encoding, its limits and its headers. The test hands
  it over with `env.copy(...)`.
- It gives `answers` in order, one a request: `answer(status, body)`;
  `silence()`, which takes the request and never answers, so that the
  handle's own limit ends the call; or `hangUp()`, which closes the
  connection unanswered. `answer(...).first { ... }` runs the block
  before it answers: what changed while the call was out.
- `seen()` is each request it was sent, in order: its `line`, as
  `"POST /v1/bookings?ref=7"`, its `body`, and `header(name)`, `null`
  where it was not sent.
- A request past the script is answered 500.
- A stand-in ends with its test, once any `first` block it is running
  has ended. A request past the script, an answer scripted and never
  asked for, a `first` block that panicked, and one that ran past the
  handle's limit, so that the code gave up on the answer while the
  block shared the test's `tx`, each fail the test: one that would
  otherwise pass at the line of the block's panic or of the
  `standIn(...)` call, and one that failed itself at its own line,
  with the stand-in's faults after its own message.
- `standIn(like, answers)` with an `Smtp` makes an SMTP server on
  this machine and gives an `SmtpStandIn`, whose `smtp` is a handle
  like `like` in its login and its time limit, speaking plain SMTP,
  since a stand-in has no certificate. It gives `answers` in order,
  one a send: each at the message's end, or `.at(command)` at one of
  `"greeting"`, `"EHLO"`, `"STARTTLS"`, `"AUTH"`, `"MAIL FROM"`,
  `"RCPT TO"` (the first), `"DATA"` and `"end"`, every other step a
  yes.
  `answer(code, text)` is a reply there, and `answer(250, "queued")`
  takes the message; `hangUp()` closes the connection in its place
  and `silence()` never gives it, so that the handle's limit ends the
  send. `send` meets each as from a server (`prelude/mail.kg`): a 4xx
  or 5xx before `MAIL FROM`, or a hang-up or silence before the end,
  is `NotSent`, a 4xx or 5xx from `MAIL FROM` on is `Refused`, and a
  hang-up or silence at the end is `Unknown`.

  ```kotlin
  val smtp = standIn(env.smtp, listOf(answer(550, "5.1.1 no such user").at("RCPT TO")))
  ```

  Its `seen()` is each send: its envelope's `from` and `to`, as far
  as it came, and the message's `body` as it was read, the stored
  bytes without their Bcc, or `""`. A send past the script is
  refused at the greeting and fails the test, as does an answer
  never asked for. `first` is an HTTP stand-in's alone and `at` an
  SMTP one's: `standIn` panics on the other's.
- `fixedClock(at)` is a `Clock` whose `now()` is `at`, handed over
  with `env.copy(clock = ...)`.
- The runner refuses a test file whose environment holds a handle to
  anywhere but this machine, `outside`, and runs none of its tests: an
  `Http`, or any other handle whose Go says where it reaches, held by
  the environment or by a value it holds, a list, a set or a map
  among them. The test main gives its
  environment addresses on localhost, and a test a stand-in.

### 16.5 A call through a list's row

A test of an operation calls it as the server does, through its
list's row, in a committing test. Who calls is a request the test
makes; the session its cookie names is a row the test writes.

```kotlin
fun page(): Request = request().with("Origin", "https://desk.example")

committing "withdraw keeps nothing of a withdrawal it refused" { db, env ->
    val ann = clerk(db, "ann", "north", false)    // writes a session, gives page().withCookie("desk", token)
    val id = handedOver(db, "north", env.clock.now())
    assertEquals("The courier has parcel $id: ask a manager.",
        call(db, env, ann, desk.withdraw, ParcelRef(id)).refused())
    assertEquals("booked", statusOf(db, id))
}
```

- In a test file the name of an api list, where no local, member or
  val has that name, is a value, an `ApiList`, and `list.operation`
  is its row, a `Row<E, I, A>` of the list's environment and the
  operation's input and answer. A list of the file's own package
  needs no import; another package's is imported by its name, `import
  shop.desk.desk`, as any declaration is (section 2), and may take
  `as`. The row is found in the list and not in the file: the
  operation's fun is not imported, and no name of the file's hides
  it. Outside a test file the list's name, its row and an import of
  it are each a compile error, `test-only`; a row the list does not
  name is `unknown-name`.
- `call(db, env, request, row, input)` runs what the server runs for
  one request, on `db`: the list's check, the gate the list names for
  the row, the work, and the commit, or the rollback of a refusal. A
  conflict is run again as the server runs it (15.3). It gives a
  `Called<A>`: `Called.Ok(value, cookies)` for an answer, with the
  cookies a `Reply` set, `Called.Refused(message, field)` for the
  gate's or the work's refusal, with the key a `Refused` named or null
  (15.2), which a test leaves out where it is null, and `Called.Forbidden(message)` for the check's,
  the 403. A test sends a value, never a body's text. A refusal's key must be
  a path of the input, as the wire reader names one: each name a
  property of the type reached, each `[n]` after a list and within it
  where the list is there. Any other fails the test, as
  `bookingDriverUpdate refused naming hours, a key
  BookingDriverUpdateInput has not: name the box by its path in the
  input, as driverUpdate.hours`, the path given where one property
  alone has the key's last name. A key that names the wrong box passes.
- `called.ok()` is the value and `called.cookies()` the cookies an
  answer set; each fails the test where the call answered otherwise,
  and says what it answered.
- `called.refused()` is the refusal's words. It fails the test where
  the call answered otherwise, or where the refused call left anything
  in the test's copy, with the lines (16.7) in its message. A refusal
  that must write, a try that stays counted, says what:
  `called.refused(wrote = listOf("clerk.rebooks = 1"))`, which fails
  where it left anything else.
- `called.wrote()` is what the call left (16.7).
- A panic in a call fails the test at the line that raised it. Any
  other answer than a 200 and the check's 403, as a 400 for an input
  the reader refuses, fails the test and says what a browser would
  have been answered, with what the server logged.
- `request()` is a request from this machine whose one header is
  `Content-Type: application/json`, as a browser's call must send
  (15.5), with no cookie. `request.from(address)` is one from another
  client address, `request.with(header, value)` one with the header
  in the place of its own of that name, and
  `request.withCookie(name, value)` one with the cookie in the place
  of its own of that name, as a browser keeps one cookie a name.
- `uncalled(list)` gives the names of the rows of `list` the test has
  not called so far, in the list's order. A table of every operation
  against every caller ends with `assertEquals(listOf<String>(),
  uncalled(list))`, which fails when nothing in the test called an
  operation of the list. The calls are counted for the list,
  whichever package's code made them, a builder's included. Each cell
  that writes takes a fresh target: a cell's independence is its
  author's care, since the test commits.
- Where the test main sets `test.Unreached = true` before `test.Run`,
  as it sets `test.Unread` (16.7), the run fails at its end,
  `uncalled`, for each operation of each api list of the program that
  no `call` of the run reached through its row, whichever test or
  helper made it: one failure an operation, at its row, with `test`
  empty. A call counts however it was answered. `kogo test` hands the
  runner the rows; a run that asks for the check and was handed none,
  as one started by other means, fails once, `uncalled`, and says to
  run it with `kogo test`.

### 16.6 A queue, served

A test of a queue serves it through the runner's own code, in a
committing test (section 18).

```kotlin
committing "bookCourier books the courier once" { db, env ->
    val id = queued(db, env, "1 High St")
    val courier = standIn(env.courier, listOf(answer(200, """{"tracking": "T-1"}""")))
    assertEquals(Served(Outcome.Done, null), serve(db, env.copy(courier = courier.http), bookCourier))
    assertEquals("POST /v1/bookings", courier.seen().single().line)
}
```

- `serve(db, env, queue)` is one pass of the queue, as the runner's
  loop makes it, on `db`: the transactions the loop opens, each
  committed as in the program, with `act` really called with what
  `env` holds. It gives a `Served`: the `Outcome`, and the `Alert` the
  work list's alert would be handed, null where nobody is told. The
  alert is not called: a test calls one that takes a `Tx` itself, with
  that `Alert`. The time is `env`'s one `Clock` (18.1), which a
  test sets with `fixedClock` (16.4).
- A queue of the file's own package needs no import. Another package's
  is imported by its name, `import shop.parcels.bookCourier`, as its
  other declarations are (18.1).
- `serve` is for a queue whose pass serves one row: one with no
  `over`. `serveEach(db, env, queue)` gives a `Served` for each value
  of the queue's `over`, in its order; `serve` on a pass of any other
  number of rows fails the test, and says to call `serveEach`.
- A pass the runner would log as broken, a step with no row to fail
  that panicked, or a row that went while `act` was out, fails the
  test with what the runner logged.
- Neither takes a `SerializableTx`: the runner opens its own
  transactions, which a plain `test` cannot hold. A call of either in
  a plain `test`'s block is a compile error, `plain-serve`: the runner
  commits, where the test's own writes roll back. A fun of a test file
  that is handed a `Db` may call them, as a committing test's helpers
  do, so a plain test that hands such a fun its environment's `Db` is
  not caught.
- What a step alone decides is tested as any fun is, in a plain
  `test` that calls it with its `tx`: that a job's `failed` stops its
  `next` finding the row, say.
- `served.wrote()` is what a pass of `serve` left, as a call's
  (16.7), and on a row of `serveEach`'s what the pass for that row's
  value of the `over` left. A `Served` that neither gave has no list,
  and `wrote()` fails the test. The list is in no comparison:
  `Served(Outcome.Done, null)` equals a row with one.

### 16.7 What a call left

A committing test of an operation says what a call of it left in the
database, where the call's answer does not show it.

```kotlin
committing "withdraw marks the parcel and queues its return" { db, env ->
    val ann = clerk(db, "ann", "north", true)
    val withdrawn = call(db, env, ann, desk.withdraw, ParcelRef(booked(db, "north")))
    assertEquals("withdrawn", withdrawn.ok())
    assertEquals(listOf("parcel.status = withdrawn", "+ parcel_dispatch"), withdrawn.wrote())
}
```

- `called.wrote()` gives what the call's own transactions left in the
  test's copy, a line each: `parcel.status = withdrawn` for a column
  of a row that was there and holds another value now, with the new
  value; `+ parcel_dispatch` for a row that came to a table and
  `- parcel_dispatch` for one that left it, by the table's name alone.
  The changed columns come first, by table, column and value, then the
  rows that came, then those that went, each by table. What a new row
  holds is in no line: a test that cares reads it. A call the list's
  check forbade wrote nothing. `called.ok()` reads no list.
- A value is written as Postgres writes it in JSON, a text bare:
  `true`, `null`, `1250`, `2040-06-10`. One longer than 40 characters
  is cut there and ends `…`.
- The list is what the call left, not each write: a row that came and
  went is in no line, a column written twice is one line, and a
  column written with the value it had is in none. A write rolled
  back left nothing. An update of a row's primary key, or of a row of
  a table with none, is a row gone and a row come.
- Every ordinary table is listed, of every schema but Postgres's own,
  whichever role wrote the row and whether or not the test's role may
  read it. A table is named bare, and `schema.table` where two schemas
  have one of its name. A generated column is in no line: the row's
  other columns decide it.
- The test main names what else no list holds, in `test.Unlisted`
  before `test.Run`: a table, `"session"`, or a column,
  `"place.checked_at"`. It is for what no operation decides: a cache,
  a stamp a read leaves.
- What a stand-in's `first` block writes while the call is out is the
  test's, and in no line of the call's. What the call wrote before it
  asked is the call's, its transaction still open or not.
- Where the test main sets `test.Unread = true` before `test.Run`, the
  run fails at its end, `unread-writes`, for each operation a call of
  which answered and wrote in some test of the run, and of whose calls
  no test read a list: `wrote()` of a call that answered, giving a
  line. A refusal's write is `refused()`'s to hold, and neither counts
  nor is counted. A queue is held as an operation is: it fails for
  each queue a pass of `serve` of which, or a row's pass of
  `serveEach`, wrote in some test, and of whose passes and rows no
  test read a list, `served.wrote()` giving a line. The failure is at
  the first test the operation or the queue wrote in.
- The runner records each write as it is made, by a trigger on each
  listed table of a copy of the template it makes once a run, from
  which each test's copy is made, and marks each call's place in that
  record. So the role the pool logs in as holds `TRIGGER` on each
  listed table, as their owner does, and a copy holds a schema
  `kogo_test`. A `truncate` is not seen, nor a write made with
  triggers off.
- In a plain `test` no call has a list: `wrote()` fails the test, and
  says to make the call in a committing test; `refused()` holds
  nothing, and `refused(wrote = ...)` with a line fails as `wrote()`
  does.
