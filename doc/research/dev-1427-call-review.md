# The call test shape against 25 Kotlin tests (DEV-1427)

A review of the test shape for operations, asked for by Greg on 1 Dec
2026: sections 1, 2, 3 and 5 of `doc/research/dev-1141-test-form.md`
at 570ebdf, with `cmd/kogo/testdata/calls/` and `kogo.test` beside
it. Independent: of DEV-1141 no comment was read, nor the two runs'
answers beside the form; of DEV-1417 only its table of areas.

## The answer

**The shape holds, with these changes.** `call(db, env, request, row,
input)`, `Called`, `Row`, `request()`, the stand-in and the clock took
every test of an operation in the sample as they stand. Seventeen of
the 25 are written with no change to the shape, twelve of them run;
none of the other eight asks for another `call`. What is missing is
at the edges: who a test's `Db` is, one table that wants its cells
undone, and five small things a sign-in's or a refusal's test writes
by hand today.

**The 25, by pile** (section 1 names each; section 2 shows each):

| Pile | Count | Tests |
| --- | ---: | --- |
| Written and run, on the desk | 12 | 1, 3, 4, 7, 8, 10, 13, 14, 21, 23, 24, 25 |
| Written on paper | 5 | 5, 6, 11, 15, 17 |
| The shape lacked something | 8 | 2, 9, 12, 16, 18, 19, 20, 22 |

Of the eight, three are owed nothing: 12 reads bytes through the
server's reader, which the shape leaves to `rpc.TestStrict` by its
own rule; 16 needs threads, which Kogo has not; 2 is Go in `main`.

**Each lack, in a line** (section 3 has the code; sizes are guesses,
code / tests):

1. **Who a test's `Db` is.** The form does not say which database
   role a test acts as. A program whose requests and whose commands
   connect as two roles needs a second `Db` for a command's fun
   (test 19): `owner(db)`, 15 / 20. Tests 18 and 22 need only a
   sentence and a test main that logs in as cusoon2's Kotlin tests do.
2. **A table of every operation against every caller** (test 20)
   builds its subject once and rolls each of 629 cells back. `call(db,
   …)` commits, so a cell is a database of its own, about 26 s by the
   form's own figures, or sees the cells before it. The sketch's
   `call(tx, …)` undoes a cell today (run). **Greg's choice**: keep
   the savepoint call for this one kind of test, or pay. It also
   wants the form's `uncalled(list)`, about 20 / 15.
3. **`Called<A>.refused()` and `.cookies()`**, beside `.ok()`: the
   words, or the cookies, or a failed test. A refusal is read in part
   in about one of five of the Kotlin's 146; a sign-in's test reads
   the cookies and the value. 10 / 10.
4. **`withCookie` adds a second cookie of a name the request has**,
   and the server reads the first: the request "after" a sign-in still
   names the old session (run: it does). Make it replace. 3 / 5.
5. **Bytes are not compared.** `assertEquals` on two `ByteArray`s of
   the same bytes compiles and fails, `Expected <[97, 98]>, actual
   <[97, 98]>.` (run). Kotlin's `assertContentEquals`, and
   `bytes-equality` for the other. 10 / 10.
6. **A failure in a `first` block, or at a stand-in's end, names no
   line**: its `at` is empty (run). 5 / 5.
7. **`outside` knows `Http` alone.** A handle of the application's
   own binding, or the mail sender's, passes unseen, and a test may
   reach its real service. An interface the handle answers. 5 / 10.
8. **Four sentences the form owes**, no code: a route of `main`'s is
   Go's to test (test 2); an `api` list may stand in a test file,
   which is how a test sees inside a call (tests 7 and 23, run); the
   test main can hold no connection to the template, so it hands the
   runner how to open a pool and not a pool; an environment that
   holds a `Db` is refused in a committing list.

**The habits** (section 4). Of the seven candidates, four are not
cusoon2's but the language's, kept faithfully by the shape: the wire's
200 and 403 (spec 15.5), row-level security bound once a transaction
(10.7, 15.3), a `main` in Go, and handles in one environment (15.2).
Three are habits:

- **A database small enough to copy.** cusoon2's is 10 MB. A copy
  and drop measured here: about 50 ms at 8 MB, 100 ms at 37 MB, 270
  ms at 210 MB. A second application with reference data pays that a
  test.
- **A stand-in that is HTTP alone**, scripted in order. It fits a
  service asked once or twice a request. cusoon2's passkey tests ask
  the identity service eight to ten times a test, and the Kotlin
  holds a fake with a memory. It holds by giving each helper a
  stand-in of its own (run). A service that is not HTTP is the
  application's own binding, and its double is Go in the test main:
  the option the form did not take is then the only one.
- **A session as a cookie that names a row** is in no code of the
  shape: `request().with("Authorization", …)` is written the same.
  It shows in lack 4 alone, and in `Reply`, which sets cookies and no
  header: the language's.

Two habits the list did not name, both the **desk's** and not
cusoon2's: one database role, with row-level security forced on the
tables' owner, which is why the fifteen tests never met lack 1; and
operations bent to be tested (`withdraw` writes first and refuses
after, so that a refusal has a write to roll back), where the Kotlin
writes an operation in the test (lack 8's second sentence).

**Not the test shape's, found on the way, for the lead:** no
operation can answer bytes (`ByteArray` is no wire type, 15.4), so a
route that serves a file cannot reach the database through its
operation, as `doc/design.md` says a route must. cusoon2 has no such
route. And the desk's `rebook` books over a withdrawal made while the
courier was out: test 14's kind found it on its first run.

## 1. The sample, and how it was picked

cusoon2's Kotlin tests at `renew` (2bf1006a3) are 136 files and 22,436
lines. I listed every test's sentence in the 95 files that are not
pure functions of values, and read the harness each kind of test
stands on (`servicetest/util.kt`, `integrationtest/AuthTestBase.kt`,
`servicetest/accessMatrix.kt`). Then I picked by kind, not by area:
for each kind the issue names, the test of that kind that asks most
of a test form, and after those, kinds the issue did not name that I
met while reading. The booking area's files were left out, as the
issue says, but for the one list that pages, which cusoon2 has
nowhere else.

A test is named by its file and line, and by what it shows in my
words: the Kotlin is not quoted.

| # | Kotlin test (file:line) | What it shows | Kind |
| ---: | --- | --- | --- |
| 1 | `BouncesTest.kt:57` | A mail provider's webhook, sent twice for one failed delivery, tells the storefront's admin once | a route that is no row of a served list |
| 2 | `BouncesTest.kt:92` | The webhook answers 401 with no secret, a wrong one, or an empty one configured | a refusal that is a status of its own |
| 3 | `PasskeyIntegrationTest.kt:264` | A passkey login on a fresh session: the identity service is asked twice, the old session is deleted, a new one's cookies are set | a sign-in that is not a cookie naming a row |
| 4 | `EmailLoginIntegrationTest.kt:320` | Five wrong emailed codes are each refused and counted, the sixth try is refused even with the right code, and no refusal sets a cookie | a write kept after a refusal; a sign-in |
| 5 | `InvoicePaymentServiceTest.kt:244` | Anyone holding an invoice's link reads its page, logged in or not; a made-up id opens nothing | a sign-in by a link |
| 6 | `CusoonAppStateTest.kt:60` | Only the page's first call makes a session and sets cookies; a login's start, an open read and a later call make none | a session the call itself makes |
| 7 | `StorefrontRpcTest.kt:28` | An operation written in the test, which writes and then refuses, leaves nothing | an operation that exists only for a test |
| 8 | `PasskeyIntegrationTest.kt:222` | The 61st login start from one address in an hour is refused, those that found no passkey counted | many calls from one address |
| 9 | `InvoiceLedgerServiceTest.kt:308` | An invoice's payload carries the storefront's logo, compared byte for byte | an answer that holds bytes |
| 10 | `BookingsServiceTest.kt:19` | A list is walked forward page by page to its end and back to its start, and the two walks agree | a list that pages |
| 11 | `StorefrontRpcTest.kt:106` | A call that names no storefront, or one that does not exist, is answered 403 | the check's 403, by a header that names a tenant |
| 12 | `OpsSurfaceTest.kt:478` | A missing key, an unknown key and a value outside an enum are each a 400; no input is not read | bytes through the server's reader |
| 13 | `OpsSurfaceTest.kt:467` | A login's start for an address nobody holds answers as any other and calls the identity service not at all | a service that must not be called |
| 14 | `EmailLoginIntegrationTest.kt:414` | An address change in two transactions with a rename at the identity service between: another request takes the address after the first, and the change is refused and the rename undone | a second caller midway |
| 15 | `SupplierServiceTest.kt:933` | Two requests post the same ledger rows at once: one fails at commit, is run again and sees the other's rows | a second caller inside the first's transaction |
| 16 | `CusoonSchemaRealConcurrencyTest.kt:30` | Four threads make one journey at the same instant; all succeed and at least one was run again | real concurrency |
| 17 | `OpsSurfaceTest.kt:595` | A storefront's session is nobody at the ops site, and an ops session nobody at a storefront | two lists side by side |
| 18 | `OpsAdminContextTest.kt:220` | The ops site's route into a storefront refuses a person with no grant, and one with a grant but no passkey session | the ops site beside the storefront; rows only the owner's role writes |
| 19 | `OpsAdminContextTest.kt:308` | A command ends a person's grant, and the next call by that person is refused | a command and a call in one test, under two database roles |
| 20 | `OpsAccessMatrixTest.kt` | Every operation of the ops list, called by each of nine kinds of session, gives the outcome a checked-in table says | every operation against every caller |
| 21 | `TenantIsolationTest.kt:292` | A row written for another tenant than the one bound is refused by its policy | a test of row-level security itself |
| 22 | `BusinessPoliciesTest.kt:276` | The web's role may rename a person and may not set their support mark or address, whoever is bound | a column grant, by database role |
| 23 | `OpsSurfaceTest.kt:621` | A request binds its session's person for the database's policies, a login binds the person it claims, and nothing is bound once the request has committed | what a gate bound, seen from inside the call |
| 24 | `ResendBookingEmailServiceTest.kt:47` | An operation queues one job; the daemon's pass over it leaves one message in the outbox | a call, then a queue served |
| 25 | `OpsSurfaceTest.kt:181` | With the maps service down, a page shows the stored address, and each request asks once and stops | a service that fails; how often it was asked |

By DEV-1417's areas: daemons and mail 1, 2, 24; auth and sessions 3,
4, 6, 8, 13, 14; invoices and payments 5, 9; the storefront's frame
7, 11; the ops site 12, 17 to 20, 23, 25; suppliers and the ledger
15; places and journeys 16; schema and row-level security 21, 22;
the booking area 10 alone.

Two kinds the issue names that cusoon2 does not have: **an upload**,
and **an answer that is bytes**. Its three routes are two JSON lists
and the webhook; a PDF is made by the daemon and mailed, and a logo
is a row read into a payload (test 9 is the nearest). So the sample
cannot say how the shape takes either: section 5 says what a second
application would meet.

## 2. Each test in the shape

What runs, runs on the sketch: `test("…") { tx, env -> }` with
`call(tx, …)` on savepoints. The ruled form is `committing("…") { db,
env -> }` with `call(db, …)`, and each of the test's own reads and
writes a `db.tx { tx -> … }`: the calls below read the same in it but
for their first argument. Paper code is in the ruled form and was not
compiled.

The code that runs is `cmd/kogo/testdata/review/`: `counter.kg` (two
lists, four operations of the invented desk's), `counter_test.kg`
(twelve tests) and `wrong_test.kg` (seven that must fail, with what
each prints in `wrong.txt`). `TestReview` in `cmd/kogo/review_test.go`
runs them with `desk.kg` and `desk_test.kg`:

```
mise exec -- go test -count=1 ./cmd/kogo/ -run 'TestReview$'
```

### 2.1 Written and run (12)

| # | The desk's test (`counter_test.kg`) | What it took |
| ---: | --- | --- |
| 1 | `tellsTheDeskOnce` | A row of an `unchecked` list is called as any other: `call(tx, env, request(), hooks.courierSays, CourierEvent("T-1", "lost"))`. No check runs, and the request is the courier's server's, with no Origin. |
| 3 | `badgesInOnAFreshSession`, `scriptsASignInInItsHelper` | A `Db` operation that asks outside who the caller is, ends the session the request came with and sets another's cookie. The test reads the cookie from `Called.Ok` and calls again with it. It wrote `cookieOf`, six lines (lack 3). |
| 4, 8 | `countsEachWrongBadge` | Three refused tries from `page().from("203.0.113.9")` are counted in a transaction the refusal keeps; the fourth is refused before the courier is asked, which the stand-in's script holds: three answers for that address, and one more for the next. |
| 7, 23 | `bindsTheClerksDepotForTheCall` | An `api probes` list **in the test file**, under the application's own check and gate, with two operations written for the test: one answers the setting the gate bound, one writes and then refuses. After the call the test's own transaction reads the setting, and it is empty. |
| 10 | `walksThePages` | A `while` over `call(…).ok()`, each input made from the last answer's `next`. |
| 13 | `callsNobodyForAnUnknownParcel` | `standIn(env.courier, listOf())`: any request fails the test. |
| 14 | `seesAWithdrawalMadeWhileTheCourierWasOut` | `answer(200, …).first { call(tx, env, mia, desk.withdraw, ParcelRef(id)).ok() }`: a second caller's whole call, made while the first is between its two transactions. |
| 21 | `refusesAPalletWrittenForAnotherDepot` | No operation and no `call`: spec 16's `test` with `tx.refusal` (10.8), as it stands. |
| 24 | `booksWhatTheDeskLodged` | `call` and `serve` in one test: the operation writes the row, `serve(tx, env, queueParcel)` and `serve(tx, there, bookCourier)` take it on. |
| 25 | `asksTheCourierOnceARequest` | `listOf(hangUp(), hangUp())` for two calls: each is refused in words, and a third request or a missing second fails the test. |

Three things the runs showed that reading had not:

- **Every one of the twelve passed the first time it compiled**, and
  each of the seven wrong ones failed for what its sentence says. The
  two compile errors on the way were the language's, not the
  shape's (a `limit` wants its type written; `list + element` is not
  bound).
- **Test 14 found a fault in the desk.** `rebook`'s second
  transaction sets the parcel `booked` whatever happened meanwhile, so
  a manager's withdrawal made while the courier was out is lost. The
  test asserts what the desk does, and says so. No test of the
  fifteen could have shown it.
- **A helper can script its own stand-in.** `badged(tx, env, name,
  depot)` makes a stand-in for its one sign-in, and the test that
  calls it scripts only the courier's answers of its own call. Each
  stand-in ends with the test. This is what keeps a script short where
  a service is asked many times (section 4).

### 2.2 Written on paper (5)

**5. A sign-in by a link.** An ungated operation whose input is the
secret: nothing new. The desk's `signIn` is the kind.

```kotlin
val opensALabelForWhoeverHoldsItsLink =
    committing("opens a parcel's label for whoever holds its link, and nothing for a made-up one") { db, env ->
        val id = db.tx { tx -> parcelAt(tx, "north", "new") }
        assertEquals(Label("1 High St", 500), call(db, env, page(), desk.label, ParcelRef(id)).ok())
        assertEquals(Called.Refused("There is no such parcel."), call(db, env, page(), desk.label, ParcelRef(newId())))
    }
```

**6. A session the call itself makes.** The desk's
`signsInAndCallsWithItsCookie` runs the kind. The count of sessions
is the test's own read, and "sets no cookie" is `Called.Ok` with an
empty list.

```kotlin
val makesASessionOnThePagesFirstCall =
    committing("makes a session on the page's first call and on no other") { db, env ->
        assertEquals(Called.Refused("Sign in at the desk."), call(db, env, page(), desk.pallets, Unit))
        assertEquals(0, db.tx { tx -> sessions(tx) })
        val cookie = call(db, env, page(), desk.hello, Unit).cookies().single()   // lack 3
        val again = call(db, env, page().withCookie("desk", cookie.value), desk.hello, Unit)
        assertEquals(Called.Ok(Hello(null), emptyList<Cookie>()), again)
        assertEquals(1, db.tx { tx -> sessions(tx) })
    }
```

**11. The check's 403, by a header that names a tenant.** The desk's
`forbidsACallFromAnotherPage` runs the kind: `Called.Forbidden` with
the check's words. A check that reads `Host` is handed one by
`page().with("Host", "nowhere.example")`: the sketch's `Request`
takes `Host` as the server gives it.

**15. A second caller inside the first's transaction.** The Kotlin
calls no operation here: it holds one transaction of its own open and
commits another inside it. In the ruled form that is a `db.tx` in a
`db.tx`, each on a connection of its own:

```kotlin
val leavesOneFirstTryWhenTwoRecordItAtOnce =
    committing("leaves one first try when two requests record it at once") { db, env ->
        db.tx(serializable = true) { first ->
            recordFirstTry(first, "ann")
            // The other request records it and commits while this one is open.
            db.tx(serializable = true) { other -> recordFirstTry(other, "ann") }
        }
        assertEquals(1, db.tx { tx -> tries(tx, "ann") })
    }
```

The sketch has one connection and cannot run it. I ran the same two
transactions on the prelude's `Db` in Go (`TestReviewHeldOpen`,
`prelude/kogo/review_test.go`): Postgres fails the first at its
commit, `db.tx` runs it again, and one row is left, three runs of
three. Two limits. The Kotlin also asserts that a rerun happened, and
a Kogo test cannot count one: a block handed a `Tx` assigns no `var`
outside it (`var-in-tx`). And it works only where the two writes do
not wait on each other's locks: two transactions that insert under
one unique key would wait for ever, the inner on the outer's row and
the outer on the inner's block.

Through `call`, a second caller gets in only where the operation
calls outside (`first`, test 14). An operation with two transactions
and no call between them has no place for one. cusoon2 has none such:
its three `Db` operations each call a service between.

**17. Two lists side by side.** `call` takes a row of any list whose
environment the test holds, so a session of one list is handed to the
other in one line. cusoon2's two lists share an environment. Where
they do not, the tests list takes an environment of the tests' own,
which the test main makes:

```kotlin
data class Both(val desk: DepotEnv, val yard: YardEnv)

tests acrossTheTwo<Both> { carriesNoSessionToTheYard }

val carriesNoSessionToTheYard =
    committing("is nobody at the yard with a session of the desk's") { db, env ->
        val ann = db.tx { tx -> clerk(tx, "ann", "north", false) }
        assertEquals(1, call(db, env.desk, ann, desk.pallets, Unit).ok().size)
        assertEquals(Called.Refused("Sign in at the yard."), call(db, env.yard, ann, yard.loads, Unit))
    }
```

### 2.3 The shape lacked something (8)

| # | What it lacked | Section |
| ---: | --- | --- |
| 2 | Nothing it promised: the 401 is Go in `main`, and no Kogo test reaches it | 3.8 |
| 9 | A way to compare bytes | 3.5 |
| 12 | Nothing: a test sends a value, by the form's own rule, and `rpc.TestStrict` holds the reader for every input | – |
| 16 | Threads, which Kogo has not. What it shows, that a conflict is run again, is `rpc.TestHandler`'s, and test 15's form shows it for one function without a race | – |
| 18 | A sentence on which role a test acts as, and a fixture written as the owner | 3.1 |
| 19 | A second `Db`, the owner's, for a command's fun | 3.1 |
| 20 | Cells undone over one subject, and the names of a list's rows | 3.2 |
| 22 | The same sentence as 18; then it is spec 16's `test` with `tx.refusal` | 3.1 |
