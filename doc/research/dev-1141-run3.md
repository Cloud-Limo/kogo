Answer: DEV-1141 run 3: the queues' shape holds an operation's tests too, once the seam is in `Db`; 15 Kogo tests call six operations of every kind through their list's rows, and of DEV-1417's 25 tests 21 are in the shape, 3 are the reader's own and 1 is a command

Three choices wait on Greg, each below with its code and my lean: (a) is this the shape, (b) does a transaction opened inside a test nest or commit, (c) what becomes of the three things one transaction cannot show. Everything is on the sketch's branch (`dev-1141-build-the-runner-from-docworkmd-as-a-sketch-and`, code at 63c7075, pushed; no PR, no `spec.md` change), and `mise exec -- go test -count=1 ./...` passes.

## 1. Where things stand

| | In the Kotlin (cusoon2) | In Kogo, on this branch | Waits on |
| --- | --- | --- | --- |
| A test of an operation | `storefront(op, input, idpUserId, isAdmin)`: a `testContext` for the caller, then the operation's fun, in the test's one transaction | `call(tx, env, request, desk.withdraw, input)`: the server's own code, the check, the gate, the work, each of its transactions a savepoint of the test's (this run, 15 tests) | choice a; DEV-1417's Question 1 |
| A test of a queue | the daemon's steps called on a fresh database, `FakeStripe` in the client's place | `serve(tx, env, bookCourier)`: the runner's own code (run 1, 20 tests) | choice a |
| Who calls | `testContext` inserts a session for a booker found by a login | the test writes the session's row and makes the request: `request().with("Origin", …).withCookie("desk", token)` | choice a |
| An outside service | a fake of the client, or an override of one method | a stand-in: a local server the test scripts and reads, handed over with `copy` (run 1) | choice a |
| The time | `Model.clock = Clock.fixed(…)` | `env.copy(clock = fixedClock(at))` (run 1) | choice a; DEV-1417's Question 2 |
| The test's transaction | one, at SERIALIZABLE, rolled back; a fresh copy of the database for each class | one, at SERIALIZABLE, rolled back; what the server or the runner would commit is a savepoint of it | choice b |
| A test that commits, or needs two sessions | a few: about 11 of 127 test files use a second connection, a thread or a sleep (a grep, not a sort) | none; shown on paper below | choice c |
| A table of every operation against every caller | 440 cells against a golden file, 840 lines of Kotlin | one test, 30 cells, the table in its source | choice a |
| What is held meanwhile | | the issue that writes the sketch's twelve gaps into `doc/work.md`, the runner's build, mail's sender, and every slice of translating the Kotlin's tests (about 4,300 lines, DEV-1417) | all three |

## 2. Three choices

### a. Is this the shape, for a queue and for an operation?

A queue's test, run 1's (`cmd/kogo/testdata/work/parcels_test.kg`; four of its assertions are left out here):

```kotlin
val booksACourier =
    test("books the courier once under the row's key, and records the tracking") { tx, env ->
        val id = queued(tx, env, "1 High St")                                    // the test's own rows
        val courier = standIn(env.courier, listOf(answer(200, TRACKED)))         // script
        val there = env.copy(courier = courier.http)                             // hand over
        assertEquals(Served(Outcome.Done, null), serve(tx, there, bookCourier))  // the runner's own code
        assertEquals("POST /v1/bookings", courier.seen().single().line)          // read
        assertEquals(Row(0, false, true, false, env.clock.now(), "T-1", null, null), dispatch(tx, id))
    }
```

An operation's test, this run's (`cmd/kogo/testdata/calls/desk_test.kg`): three calls by two callers, and the row they leave.

```kotlin
val withdrawsWhatAClerkPriced =
    test("keeps a clerk's price on a parcel that a manager then withdraws") { tx, env ->
        val ann = clerk(tx, "ann", "north", false)                               // who calls: a session the test writes
        val mia = clerk(tx, "mia", "north", true)
        val id = handedOver(tx, "north", env.clock.now())
        val courier = standIn(env.courier, listOf(answer(200, """{"cents": 1250}""")))
        call(tx, env.copy(courier = courier.http), ann, desk.price, ParcelRef(id)).ok()
        assertEquals(Called.Refused("The courier has parcel $id: ask a manager."), call(tx, env, ann, desk.withdraw, ParcelRef(id)))
        call(tx, env, mia, desk.withdraw, ParcelRef(id)).ok()
        assertEquals(1250L, tx.querySingle<Long?>(sql"select quoted_cents from parcel where id = $id and status = 'withdrawn'"))
    }

fun page(): Request = request().with("Origin", "https://desk.example")

fun clerk(tx: Tx, name: String, depot: String, manager: Boolean): Request {
    val token = newId()
    tx.execute(sql"insert into depot (name) values ($depot) on conflict do nothing")
    tx.execute(sql"insert into clerk (name, depot, manager) values ($name, $depot, $manager)")
    tx.execute(sql"insert into desk_session (token, clerk) values ($token, $name)")
    return page().withCookie("desk", token.toString())
}
```

- `desk.price` is a row of `api desk checkedBy fromTheDesk { … }`, named as a value, so the input and the answer are typed: a `ParcelRef` in, a `Long` out.
- `call` runs what the server runs for one request: the list's check, the row's gate, the work, and the rollback of a refusal. It gives `Called.Ok(value, cookies)`, `Called.Refused(message)` or, for the check's 403, `Called.Forbidden(message)`. `.ok()` is the value, or a failed test that says what was answered instead.
- A panic inside a call fails the test at the line that raised it (`"at":"desk.kg:85"`).

**My lean: yes, for both.** It is DEV-1417's lean (b) and its Question 2's lean (a). The same three tests written the two other ways are under "Who calls, three ways" below: by hand (a) needs only `request()`, and its third test fails, because a refused call's write stays.

### b. Does a transaction opened inside a test nest or commit?

The same test both ways. `rebook` takes a `Db`: it counts the try in one transaction, calls the courier with none open, and records the booking in a second.

```kotlin
val rebooksBetweenTwoTransactions =
    test("books a failed parcel again: counts the try, calls the courier, records the booking") { tx, env ->
        val ann = clerk(tx, "ann", "north", false)
        val id = parcelAt(tx, "north", "failed")
        val courier = standIn(env.courier, listOf(answer(200, """{"tracking": "T-2"}""")))
        assertEquals("T-2", call(tx, env.copy(courier = courier.http), ann, desk.rebook, ParcelRef(id)).ok())
        assertEquals("""{"address":"1 High St","grams":500}""", courier.seen().single().body)
        assertEquals("booked", statusOf(tx, id))
        assertEquals(1, rebooks(tx, "ann"))
    }
```

- **Nesting** (as built): it passes. Each `db.tx` of the operation is a savepoint of the test's transaction, and everything is rolled back with the test.
- **Committing** (spec 16.2 as it reads today, "a `Db` the environment holds commits as it does in the program"): it fails, `the call was refused: Sign in at the desk.` The operation's transactions are another connection's, which sees none of the rows the test wrote. Run with a switch, 14 of the 15 tests fail that way; the one that passes writes no row.

What committing breaks, each a run (`TestOneTransactionCall`, the same operation and the same test, the `Db` alone differing):

| The test | Nesting | Committing |
| --- | --- | --- |
| writes its own clerk, then calls for her | answered; her count reads 1; nothing left | **refused**: the server does not see her |
| changes a clerk the database began with, then calls for her | answered; nothing left | **503**: the server's write waits on the test's own lock until the request's limit |
| only reads a clerk the database began with, then calls | answered; her count reads 1; nothing left | answered, but **the test reads her count as 0** (its snapshot is older) and **a row is left** for every later test |

What nesting breaks is choice c's list: one snapshot, locks held to the test's end, one `now()`.

**My lean: nest.** A test that commits cannot share a rolled-back test's database at all, so committing is not a setting of this kind of test but another kind (choice c). It rewrites one sentence of spec 16.2, which is why it is Greg's. A fun that takes a `Db` outside a list, a command's, gets one from `nested(tx)`; built, one test.

### c. What one transaction cannot show: written down, or a second kind of test that commits?

Three things are not as in production, for a queue and for a call alike (the table under "Where one transaction lies" has each run):

1. **Another session's commit is not seen.** Silent where the code only reads; Postgres's 40001, which fails the test, where it then writes the row.
2. **A lock is held to the test's end**, where the program's commit would free it. Only a second session meets it.
3. **`now()` is one instant** for every transaction of the test.

A fourth belongs with them, new in this run: **Postgres never makes a call run again in a test.** A conflict needs a second session, and in a test's transaction a rerun would meet the same snapshot, so a conflict is a panic.

- **Written down** costs four sentences in spec 16 and nothing to build. The three Kotlin tests of run 1's "cannot" pile then have no Kogo test: a locked row skipped (2) and a lock's strength (1), all three about SQL the application writes in a job's `next`.
- **A second kind of test that commits**, on paper:

  ```kotlin
  val skipsAParcelAnotherWorkerHolds =
      committing("skips a parcel another worker holds, and takes the next") { db, env ->
          val held = db.tx { tx -> parcel(tx, "1 High St") }                   // committed
          val free = db.tx { tx -> parcel(tx, "2 High St") }
          db.tx { tx ->
              tx.execute(sql"select 1 from parcel where id = $held for update")   // this session holds it
              assertEquals(Outcome.Done, serve(db, env, queueParcel).outcome)     // the runner, on another connection
          }
          assertEquals(listOf("new", "queued"), db.tx { tx -> statuses(tx, held, free) })
      }
  ```

  The block takes a `Db`, not a `Tx`, and `serve` and `call` take that `Db`: with the seam where it now is, they are the same code. Two sessions come from one transaction held open while another is served; nothing runs at once. The test runner must give each such test a database of its own, copied from a template (`create database … template …`), and drop it after. Measured here on Kogo's own schema (22 tables, 9 MB): 16 to 31 ms to copy and 8 to 14 ms to drop, so about 40 ms a test against 2 ms for a rolled-back one; run 1 measured 14 to 53 ms for a copy of a database of cusoon2's size. The test role needs the right to create a database, and the test main must hand the runner how to open a pool on a database it names, where today it hands one pool. My guess at its size: 70 / 50.
- **Which Kotlin tests would need it:** run 1's three. None of this run's 25: each runs in one transaction that is rolled back, and none uses a second connection or a commit. The access matrix commits its subject, but only to share it between 440 transactions.

**My lean: both, in this order.** Write the four sentences now, since they are true of a rolled-back test whether or not a second kind exists. Build the committing kind with the runner, not before: its first three users are the daemon's tests, which arrive with the runner's port, and it is cheap because `serve` already takes a `Db`.

## 3. As built, unless he objects

One list across run 1 and this run: each choice about the language, with the one not taken.

| # | Built | Not taken |
| ---: | --- | --- |
| 1 | A queue's name is a value, a `Queue<Env>`: `serve(tx, env, bookCourier)` is typed (run 1) | the queue's name as a `String`, with its work list |
| 2 | A work list's environment holds exactly one `Clock`, and the runner has no other (run 1; the checker's rule for it is owed) | a clock handed to `serve` beside the environment |
| 3 | A stand-in is made from the handle it replaces, `standIn(env.courier, answers)`, answers in order, and fails its test for a request past the script or an answer never asked for (run 1) | a stand-in for each service in the test main's Go, which no test scripts or reads; answers matched by path |
| 4 | `answer(…).first { … }` runs a block of the test before the stand-in answers, in the test's transaction (run 1) | a second connection that commits while the call is out |
| 5 | The test runner refuses an environment that holds a handle to anywhere but this machine, `outside` (run 1) | leaving the test main's addresses to its author |
| 6 | `serve` gives one row's `Served(outcome, alert)` and panics for a queue served over several values; `serveEach` gives a list (run 1) | one `serve` that gives a list for every queue; an alert function a test replaces |
| 7 | How a transaction is opened is the `Db`'s; the runner and the server take a `Db` and nothing more (this run) | run 1's opener handed to the runner, which an operation's `db.tx` could not use |
| 8 | A row of an api list is a value in a test file, `desk.withdraw`, a `Row<Env, Input, Answer>` (this run) | the fun's name alone, since a fun may stand in two lists; a `String` |
| 9 | `call(tx, env, request, row, input)` gives `Called<A>`: `Ok(value, cookies)`, `Refused(message)`, `Forbidden(message)`; `.ok()` (this run) | an `Either<String, A>`, which has no place for the check's 403 or a `Reply`'s cookies; a status and a text for every status |
| 10 | A test makes the request: `request()`, `.with(header, value)`, `.withCookie(name, value)`, `.from(clientAddress)`; the session is a row the test writes (this run) | `request(headers, cookies, clientAddress)` with maps; a maker of sessions in the prelude; a test file making its package's private call |
| 11 | In a test a conflict is a panic and never a rerun; a unique violation is run again once, as in the program (this run) | the program's reruns, which would repeat on one snapshot until the request's limit |
| 12 | A panic in a call fails the test at the line that raised it; any status but 200 and the check's 403 is a panic that says what a browser would have been answered (this run) | a 500 as a value |
| 13 | An action runs during a call, as `act` does in `serve`: an `action fun`'s work, and what a `Db` operation does between its transactions (this run; it bends DEV-1395's entry no further than run 1 did) | refusing a call of such a row |
| 14 | A test sends a value, never bytes: what the strict reader refuses stays `rpc.TestStrict`'s (this run) | a call with the body as text |

## The kinds of operation, each served once

`cmd/kogo/testdata/calls/desk.kg` is an invented desk over run 1's parcels, with an operation of each kind of spec 15.1.

| Kind | The desk's | Held as it stands? |
| --- | --- | --- |
| reads | `pallets gatedBy atDepot` | yes: `listsTheDepotsPallets`, two callers, each sees their depot's alone through the setting the gate makes |
| reads and writes, on a `SerializableTx` | `withdraw gatedBy atDepot` | yes, served; and a refusal after a write is rolled back (`keepsNothingOfARefusedWithdrawal`). **Made to run again by Postgres: no.** A test has no second session, so nothing conflicts. `TestOneTransactionCall` shows it with one: the server answers 11 on its second attempt, a test's call panics with 40001 on its first. The rerun itself stays `rpc.TestHandler`'s |
| asks outside in its transaction | `price gatedBy atDepot` | yes: the stand-in is asked `GET /v1/rates?grams=500`; a 500 from it is the operation's refusal and nothing is kept |
| an `action fun` after its gate | `recall gatedBy mayRecall` | yes: the gate's transaction, then the courier really called with none open; a clerk is refused before any request leaves |
| ungated, a `Tx`, answers a `Reply` | `signIn ungated` | yes: the cookie comes back in `Called.Ok`, and the next call is made with it |
| ungated, a `Db`, acts between two transactions | `rebook ungated` | yes: and the count of a try stays after a refusal, as spec 15.3 promises (`keepsTheCountOfARefusedRebooking`) |
| a command's fun, a `Db` | `movePallets` | yes, with `nested(tx)` |

Three tests that must fail do, each with a message that says why (`wrong_test.kg`, `TestCall`): `.ok()` of a refused call, an operation that panics, a write expected of a call the check forbade.

## Who calls, three ways

DEV-1417's Question 1, by what an author writes for the same three tests (withdraw a parcel; an unknown parcel; a refused withdrawal keeps nothing). The first two are built and run; (c) is on paper.

| | The line | Who calls | What it does not do |
| --- | --- | --- | --- |
| (a) by hand | `right(withdraw(env, right(atDepot(tx, env, ann)), ParcelRef(id)))` | the same `clerk(tx, …)`, a request and a session's row | no check; no rollback of a refusal, so **the third test fails**, `Expected <booked>, actual <withdrawn>`; the gate's settings stay; an `action fun`'s row cannot be called at all (`unmarked-action`); a test can name another gate than the list does |
| (b) through the row | `call(tx, env, ann, desk.withdraw, ParcelRef(id)).ok()` | the same | nothing I found |
| (c) the package's private constructors | `right(withdraw(env, DeskCall(tx, Clerk("ann", "north", false)), ParcelRef(id)))` | no request and no session: the test says who the gate would have found | the gate never runs, so finding the clerk and entering the depot are untested and the test enters by hand; the rule that only a gate makes a call is bent for test files |

Lines, the three tests: (a) 21 and two one-line helpers; (b) 23 and none, its second test making two refusals where (a)'s makes one; (c) about 21 with a shorter fixture. The lines do not choose; what runs does. That (a) cannot call an `action fun`'s row is spec 16.1's rule, not a run of mine.

## DEV-1417's piles, sorted again

Several Kotlin tests land on one Kogo test, as in run 1: the desk has less in it than a booking, so the shape of the test is shown and not each business rule.

| # | The Kotlin test | Pile | Where it is now |
| ---: | --- | --- | --- |
| 1 | BookingService: refuses a customer's empty list on both list writes | shape | `refusesAClerkWhatAManagerMay` |
| 2 | Promotion: answers an unknown booking as not visible | shape | `answersAnUnknownParcel` |
| 3 | Driver: returns its key fields | shape | `listsTheDepotsPallets`, `withdrawsAParcel` |
| 4 | Cancel: waits for Admin pricing before batching a cancelled account booking | shape | `withdrawsAParcel` |
| 5 | Cancel: takes a cancellation fee on cancelled hourly work | shape | `withdrawsWhatAClerkPriced` |
| 6 | Uncancel: answers an unknown booking as not visible, even for admin | shape | `answersAnUnknownParcel` |
| 7 | Bookings: pages forwards and back over every booking, in order, by role | shape | `listsTheDepotsPallets`; the seek is a value handed from one call to the next |
| 8 | Submit: stores a padded passenger email trimmed and a blank one as none | shape | `withdrawsAParcel` |
| 9 | SetBookingDetails: cannot modify an invoiced booking even as admin | shape | `withdrawsWhatAClerkPriced` |
| 10 | SetBookingDetails: invoices a completed pre-cutover card booking | shape | `withdrawsWhatAClerkPriced` |
| 11 to 13 | SetBookingDetails: keeps Admin's price; re-quotes once Approve; keeps Admin's description (each pins the clock) | shape | `withdrawsWithinHalfAnHour` |
| 14 to 16 | SetBookingDetails: never prices hourly work; re-arms both reminders; reads a time with seconds | shape | `withdrawsWhatAClerkPriced`, `withdrawsAParcel` |
| 17 to 21 | PickupRefusal, all five (Google's time zone answer swapped) | shape | `pricesAParcelByAskingTheCourier`: a stand-in answers, or the test writes the cache's rows |
| 22 | BookingService: refuses a booking request naming no number | Kogo's own | `rpc.TestStrict` |
| 23, 24 | PickupWire: reads a date and a time; answers 400 to a date that is none | Kogo's own | `rpc.TestStrict`, `rpc`'s wire tests |
| 25 | OpenBookingReprice | cannot | it reads an environment variable and writes two files over a database restored from production: a command, not a test |

So 21 in the shape, 3 held once by Kogo's own Go tests, 1 that is no test.

**The access matrix.** The shape holds it:

```kotlin
val reachesWhatTheTableSays =
    test("lets each caller reach what the table says, and no more") { tx, env ->
        val ann = clerk(tx, "ann", "north", false)
        val mia = clerk(tx, "mia", "north", true)
        val sam = clerk(tx, "sam", "south", true)
        val cents = answer(200, """{"cents": 1}""")
        val booked = answer(200, """{"tracking": "T-9"}""")
        //                  pallets    price      recall     withdraw   rebook     signIn
        assertEquals(listOf("403",     "403",     "403",     "403",     "403",     "403"),     reaches(tx, env, request(), listOf()))
        assertEquals(listOf("refused", "refused", "refused", "refused", "refused", "ok"),      reaches(tx, env, page(), listOf()))
        assertEquals(listOf("ok",      "ok",      "refused", "refused", "ok",      "ok"),      reaches(tx, env, ann, listOf(cents, booked)))
        assertEquals(listOf("ok",      "ok",      "ok",      "ok",      "ok",      "ok"),      reaches(tx, env, mia, listOf(cents, booked, booked)))
        assertEquals(listOf("ok",      "refused", "refused", "refused", "refused", "ok"),      reaches(tx, env, sam, listOf()))
    }
```

`reaches` is one line an operation, each a typed call reduced to a word by a generic fun of the test file. The last argument is the courier's script: a caller who is refused reaches no courier, and the stand-in fails the test for an answer nobody asked for, so the table also says which cells call outside. What the Kotlin's matrix does that this does not, each on paper:

- **It fails when a new operation has no row.** Kogo has no reflection over a list. The test runner could say which rows of a list a test called, `assertEquals(listOf(), uncalled(desk))`: about 25 / 15.
- **Each cell is rolled back alone**, so one subject serves 440 cells. Here a cell that succeeds changes the next caller's world, and `reaches` makes fresh parcels for each. `undone(tx) { … }`, a savepoint always rolled back, would do it: about 10 / 5.
- **It judges a cell by whether the answer's text holds the subject's ids** (DATA, OK, REFUSED, LEAK), not by a word. `Called.Ok` would carry the answer's JSON, which the server has already written: about 5 / 5.
- **It compares with a golden file.** Here the table is in the test's source, which is where a reviewer reads it.

## Lines and seconds

The pairs, not the averages. Kotlin seconds are JUnit's, two runs; Kogo's are the test runner's own clock, the median of three.

| The Kotlin test | Lines | Time | The Kogo test | Lines | Time |
| --- | ---: | ---: | --- | ---: | ---: |
| Cancel: takes a cancellation fee (four calls, two callers, a row) | 12 | 73 / 23 ms | `withdrawsWhatAClerkPriced` (three calls, two callers, a stand-in, a row) | 11 | 2.8 ms |
| Promotion: answers an unknown booking | 5, on a 15-line helper | 2 ms | `answersAnUnknownParcel` (two refusals) | 8 | 1.9 ms |
| SetBookingDetails: keeps Admin's price (a pinned clock) | 17 | 44 / 33 ms | `withdrawsWithinHalfAnHour` | 8 | 2.2 ms |
| PickupRefusal: refused at an edit (an outside answer swapped), a case | 7 | 16 to 25 ms | `pricesAParcelByAskingTheCourier` | 11 | 2.4 ms |
| The access matrix: 440 cells | 840 with its harness and subject, and a 56-line golden file | 1.46 / 0.92 s, 2 to 3 ms a cell | `reachesWhatTheTableSays`: 30 cells | 14 and a 16-line helper | 16 ms, 0.5 ms a cell |

- **All of them.** The 21 Kotlin tests are 379 lines, 18 a test, over 120 lines of helpers in their own files and about 260 of the shared `util.kt`. The 15 Kogo tests are 149 lines, 10 a test, over 30 lines of fixtures. The Kotlin's shortest tests are no longer than Kogo's; its long ones are long because a booking is.
- **Seconds.** 20 of the 21 Kotlin tests take 0.51 s warm, each case of a looped test counted, so 25 ms a test, and the paging test 1.4 s more (it copies 99 bookings). The 15 Kogo tests take about 46 ms, 2 ms a test but for the matrix. The whole command: Gradle 13 s warm (60 s cold) for the 12 classes; `kogo test` with check, emit and Go's build, under a second.

## Where one transaction lies, for a call

`TestOneTransactionCall` in `prelude/kogo/rpc/within_test.go` runs each case three ways through the same function, the `Db` alone differing, and holds all three results. It fails when the mends are taken out.

| The difference | The server | Savepoints alone | A test's call | |
| --- | --- | --- | --- | --- |
| A gate that forgot to enter its depot; the test entered to write its pallet | sees 0 | **sees 1** | sees 0 | mended |
| The same gate, after a call whose gate entered | 1, then 0 | **1, then 1** | 1, then 0 | mended |
| A call that wrote and then refused | nothing written | nothing written | nothing written | as the server; by hand, (a), the write stays |
| A deferred constraint that the call's commit breaks | Postgres's 23503 | **answered** | Postgres's 23503 | mended |
| Another session commits while a `SerializableTx` operation is out, which then writes what it read | answers 11, on its second attempt | Postgres's 40001 | Postgres's 40001 | not mended, loud |
| Another session commits between two reads of a `Tx` operation | 0 then 10 | **0 then 0** | **0 then 0** | not mended, silent |
| Another session writes the row a call wrote, after the call | writes at once | waits out its lock timeout | waits out its lock timeout | not mended |
| `now()` in the two transactions of a `Db` operation | two instants | **one** | **one** | not mended, silent |

- **The settings a gate makes** are reset before and after each of the server's transactions, as for a queue. So after a call the test's own entering is gone too, and it enters again to read a table under row-level security: run 1's surprise, unchanged.
- **A gate on a `SerializableTx` is still held to reading** inside a test: Postgres puts `transaction_read_only` back when the gate's savepoint is released, and `reset all` leaves it alone.
- **The level is not put back.** A `Tx` operation runs at READ COMMITTED in the program and inside the test's SERIALIZABLE snapshot in a test; the sixth row is what that hides.
- **Not run:** a Postgres role that a gate sets. `reset all` does not reset it (run 1's gotcha), and the test database's role may set no other.

## Where the seam sits

In `kogo.Db`, as run 1 proposed. `kogo.Within(tx)` gives a `Db` whose every transaction is a savepoint of a test's, with run 1's two mends; a list's check, which the server rolls back, is a savepoint rolled back. The runner's own opener is gone: `Runner` holds a `Db`, the handler's `server` holds a `Db`, and `serve`, `call` and `nested` each hand `kogo.Within(tx)`. Run 1's twenty tests, `TestServeIsTheRunner` and `TestOneTransaction` pass unchanged. It came to about 120 lines in `db.go`, 50 of them moved out of `serve.go`.

## The `spec.md` changes owed

None is made. Run 1's seven stand; these are added or sharpened.

1. 16.2, "a `Db` the environment holds commits as it does in the program": by choice b. If it nests: a test's `Db` is `nested(tx)`, and what the server or the runner opens in a test is a savepoint of the test's.
2. 16, new: `call`, `Called` and `ok()`; `request()`, `with`, `withCookie`, `from`; that the check runs, a refusal rolls back, a panic fails the test and any status but 200 and the check's 403 is a panic.
3. 16.1: a row of an api list is a value in a test file, `list.operation`, with `test-only` elsewhere; "a test calls no action" gains a call beside `serve`.
4. 16.2: a conflict in a call is not run again; the level is the test's; a deferred constraint fires where a served or a called transaction would commit (the sentence "a deferred constraint never fires in a test" changes).
5. 16.2: the four things a rolled-back test cannot show (choice c).
6. 12: `kogo.test` gains the names of 2 and `nested`; `kogo.rpc` gains `Row<E, I, A>`.
7. `decisions.md`: DEV-1395's entry, and DEV-1417's two questions once ruled.

Still open from the guide's order of events and built by neither run: whether the test runner makes deferred constraints fire at the end of every test, for the test's own writes (`set constraints all immediate`, about 3 / 5).

## Not built

- The committing kind of test (choice c), `uncalled`, `undone` and the answer's JSON in `Called.Ok` (the matrix).
- A way to make a call run twice, as a rerun would: a test of an operation that asks outside in its transaction could then see it ask again. About 10 / 10.
- A row of a list of another package: `desk.withdraw` is found in the test's own package alone.
- The checker's rule for one `Clock` in an environment (run 1's, about 10 / 5).
- `request().from(address)` is built and no test uses it: the desk reads no address.

## Size

Code about 350 lines net (the `Db` 120, the handler's entry 125, `kogo.test` 90, the checker 40, the emitter 6, the prelude's declarations 40, with 70 leaving the runner). Tests and their example about 940: Go 420, the desk 180 with its schema, Kogo tests 340.

## How it was measured

- **The Kotlin's reading and seconds** were done by a subagent (Opus, medium), so that this session did not hold the files. It read the 25 tests and the matrix, and ran the 12 classes twice in a throwaway worktree of cusoon2 at `renew` (6eea9a3a4) on a database of its own, `cusoon_run1141c`, with `--no-daemon`; never `cusoon` or `cusoon_b`. The worktree and its databases are removed. No report on this VM held these classes.
- **Kotlin lines:** each `it(…) { … }` block, the `it(` line through its closing brace.
- **Kogo seconds:** the test runner's clock round each test, three runs.
- **A database from a template:** `create database … template …` and `drop database` as postgres, five times each for both copy strategies, less the 16 ms a `psql` call costs here. Both databases are dropped.
- **The count of Kotlin test files with a second connection:** a grep for threads, latches, `skip locked` and sleeps over 127 files; not read one by one.

## Decided

In `decisions.md` on the branch, "Taken building the test shape for operations (DEV-1141, run 3)", each with what was not taken; section 3 above is the same list for Greg. The choices that are about the language, so his: 7 to 14 of that table, and `nested(tx)`.

## Gotchas

- `mise run testdb` again: the schema gained two tables and a column for the desk.
- A stand-in fails its test for an answer never asked for, so a table of callers scripts each caller's courier exactly. I took that as a feature; a lenient stand-in is run 1's "answers by path", still not needed.
- Two switches exist for measuring alone and go out with the sketch: `KOGO_TEST_DB=commits`, which makes `call` hand the pool's own `Db`, and `KOGO_TEST_TIMES_FILE`.
- The checker points at the dot of `desk.pallets`, not at `desk`, in its two refusals of a row.
- The subagent left one Kotlin compile daemon running, which other builds share and which stops itself when idle; it stopped no Gradle daemon.
- The Kotlin's tests are described here and not quoted: their fixtures hold amounts.
