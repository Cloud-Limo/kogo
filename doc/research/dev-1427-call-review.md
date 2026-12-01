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
at the edges: who a test's `Db` is, the names of a list's rows, and
five small things a sign-in's or a refusal's test writes by hand
today.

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
   builds its subject once and rolls each of its 629 cells back.
   `call(db, …)` commits, so a cell that writes needs a fresh target
   of its own, as the desk's own table test makes one: no change to
   the shape, and the cells' independence becomes the author's care
   where it was the rollback's. The sketch's `call(tx, …)` undoes a
   cell (run), and I do not ask for it back: an access table is the
   test that most wants the program's real connections. What it does
   want is the form's `uncalled(list)`, now and not "later", about
   20 / 15.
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
Two are habits, and one is in no code of the shape:

- **A database small enough to copy.** cusoon2's is 10 MB. A copy
  and drop measured here: about 50 ms at 8 MB, 100 ms at 37 MB, 270
  ms at 210 MB. A second application with reference data pays that a
  test.
- **A stand-in that is HTTP alone**, scripted in order. It fits a
  service asked once or twice a request. cusoon2's passkey tests ask
  the identity service about ten times a test, and the Kotlin holds
  a fake with a memory. It holds by giving each helper a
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
| 4 | `EmailLoginIntegrationTest.kt:320` | Each wrong emailed code is refused and counted, the try past the cap is refused even with the right code, and no refusal sets a cookie | a write kept after a refusal; a sign-in |
| 5 | `InvoicePaymentServiceTest.kt:244` | Anyone holding an invoice's link reads its page, logged in or not; a made-up id opens nothing | a sign-in by a link |
| 6 | `CusoonAppStateTest.kt:60` | Only the page's first call makes a session and sets cookies; a login's start, an open read and a later call make none | a session the call itself makes |
| 7 | `StorefrontRpcTest.kt:28` | An operation written in the test, which writes and then refuses, leaves nothing | an operation that exists only for a test |
| 8 | `PasskeyIntegrationTest.kt:222` | A login start past the cap for one address is refused, those that found no passkey counted | many calls from one address |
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
cannot say how the shape takes either: section 4.9 says what a
second application would meet.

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
  three compile errors on the way were the language's, not the
  shape's (a `limit` wants its type written; `list + element` is not
  bound; `tx.atomically` wants its type argument written).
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
each of its ten `Db` operations calls a service between.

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
| 20 | The names of a list's rows; and its cells are undone over one subject, which a call that commits answers with a fresh target for each cell that writes | 3.2 |
| 22 | The same sentence as 18; then it is spec 16's `test` with `tx.refusal` | 3.1 |

## 3. What the shape lacked, as code

Sizes are guesses, code / tests, in lines. The numbers are the
answer's.

### 3.1 Who a test's `Db` is (tests 18, 19, 22)

The form says a committing test is handed a `Db` that "commits as it
does in the program". It does not say **as which database role**.

cusoon2 connects as two. Its requests and its daemon are the web's
role, bound by the business tables' policies and by column grants.
Its commands are the tables' owner, which no policy binds: only a
command writes a grant, a business or the support mark. Its Kotlin
tests log in as the owner acting as the web's role, and step back to
the owner for a fixture or a command, in 8 of their files.

The desk never met this, since it has one role and forces row-level
security on its tables' owner (`testdata/schema.sql`: "the owner's
too"). That is the desk's habit, not cusoon2's and not most
applications': a role that owns the tables and migrates them, and
another that serves, is the common way to keep a request from what
it must not write.

Three things follow, and only the third needs code.

**A sentence.** A test's `Db` and `Tx` act as the role the program's
requests do. Otherwise a test of a policy passes for the wrong
reason: an owner without `force` is bound by no policy.

**A fixture as the owner needs nothing new**, where the test main
logs in as cusoon2's Kotlin tests do. A role is a setting, and a `Tx`
binds a setting for its transaction with `set_config` (10.7). Checked
in `psql` here: it holds for the transaction and is gone at its
commit.

```kotlin
// The rows no request may write: as the tables' owner, for this transaction.
fun asOwner(tx: Tx) {
    tx.execute(sql"select set_config('role', 'none', true)")
}

val refusesWithoutAGrant =
    committing("refuses a recall to a clerk no grant makes a manager") { db, env ->
        val mia = db.tx { tx -> clerk(tx, "mia", "north", false) }
        val id = db.tx { tx -> handedOver(tx, "north", env.clock.now()) }
        assertEquals(Called.Refused("Only a manager recalls a parcel."), call(db, env, mia, desk.recall, ParcelRef(id)))
        db.tx { tx ->
            asOwner(tx)
            tx.execute(sql"insert into manager_grant (clerk, depot) values ('mia', 'north')")
        }
        // … and with the grant, the recall goes through.
    }
```

Test 22 is then spec 16's `test` as it stands: `asOwner(tx)` for its
rows, the web's role bound again, and `tx.refusal` for each
statement the role may not run (`42501`).

**A command's fun needs a second `Db`** (test 19). It takes a `Db`
and opens its own transactions, so the test cannot bind a role inside
them:

```kotlin
val endsAGrantByCommand =
    committing("ends a manager's grant by command, and refuses their next recall") { db, env ->
        val mia = db.tx { tx ->
            asOwner(tx)
            manager(tx, "mia", "north")
        }
        val id = db.tx { tx -> handedOver(tx, "north", env.clock.now()) }
        assertEquals("mia no longer manages north".right(), endGrant(owner(db), env, GrantRef("mia", "north")))
        assertEquals(Called.Refused("Only a manager recalls a parcel."), call(db, env, mia, desk.recall, ParcelRef(id)))
    }
```

```kotlin
// kogo.test: the same database, as the role that owns it.
external fun owner(db: Db): Db
```

The runner copies and drops a database for each committing test, so
it already connects as a role that may make one. Where that role
owns the tables, `owner(db)` is its pool on the test's database.
About 15 / 20. **Not mine to choose**: the other way is that the
test main hands the runner a second pool's settings under a name, and
a test asks for it by that name, which serves three roles as well as
two and costs a string in every test.

### 3.2 A table of every operation against every caller (test 20)

cusoon2 has two: 21 operations of the ops site by 9 kinds of session,
and 55 of the storefront by 8. The subject (people, a supplier, an
invite, three jobs) is built once by calling operations, and
committed. Each of the 629 cells then runs in a transaction that is
rolled back, so a cell that cancels a job leaves it for the next
cell. The table is compared with a checked-in file, so a change to
who may call what shows in the PR's diff.

On the desk the kind runs twice. `desk_test.kg`'s
`reachesWhatTheTableSays` makes a fresh subject for each cell that
writes. `counter_test.kg`'s `undoesEachCellOfATable` gives six
callers **one** parcel to withdraw, and undoes each withdrawal:

```kotlin
fun <I, A> cell(tx: SerializableTx, env: DepotEnv, who: Request, row: Row<DepotEnv, I, A>, input: I): String {
    val undone: Either<String, Unit> = either { tx.atomically<Unit> { raise(reach(tx, env, who, row, input)) } }
    return undone.fold({ it }, { "no verdict" })
}
```

It raises the verdict out of `tx.atomically`, whose savepoint rolls
the call back: nothing new in the language, and it works because the
sketch's `call(tx, …)` runs on the test's transaction. **The ruled
`call(db, …)` commits, and has no such way.** There a matrix is one
of:

| Way | Cost |
| --- | --- |
| One committing test, and a fresh target for each cell that writes, as `reachesWhatTheTableSays` | no change to the shape. More than half the rows of cusoon2's two lists write, though most of their cells are refused and write nothing; a cell that does write makes its own job, invite or session by a call first. A write that reaches past its target, as a changed profile that later cells search for, is the author's to see: a cell's independence is by care, where the Kotlin's is by rollback |
| A committing test a cell | 629 copies and drops, about 26 s at the form's 42 ms, and the table is 629 tests and no table |
| `call(tx, …)` in a `test`, kept for this kind of test | the sketch's `kogo.Within`, about 130 lines and its three tests, stay instead of leaving. Every cell is independent again. But each transaction of a call is a savepoint, and the settings between them are reset by the imitation: a gate that bound its tenant for the session and not the transaction would leak into the next request on a real connection, and show nothing here |

I lean to the first, which is the form as ruled. The third is what
the form keeps "in hand as a later change for a file whose tests are
too slow", and a matrix is not slow in the first way. It is the one
test whose whole point is what one request can see of another's, so
it is the last that should run on an imitation of the connection.
The cost is real and is the port's: the two matrix files do not
translate line for line, since their harness leans on the rollback.

Either way the matrix's other test, that every operation of the list
is probed or named as exempt, wants the names of a list's rows: the
form's `uncalled(list)`, under "Later". It is owed with the first
matrix, which is in the first area DEV-1417 lists. About 20 / 15.

### 3.3 `refused()` and `cookies()`, beside `ok()`

`.ok()` gives the value or a failed test. A refusal has no such
reader, so a test compares the whole of `Called.Refused("…")`, or
writes a `when` of five lines. cusoon2's Kotlin reads a refusal 146
times, 30 of them in part, by a few of its words. And `.ok()`
drops the cookies, so `counter_test.kg` wrote this, as every
application with a sign-in will:

```kotlin
fun <A> cookieOf(called: Called<A>): Cookie =
    when (called) {
        is Called.Ok -> called.cookies.single()
        is Called.Refused, is Called.Forbidden -> fail("the call set no cookie: $called")
    }
```

```kotlin
// kogo.test
external fun <A> Called<A>.refused(): String          // the refusal's words, or a failed test that says what was answered
external fun <A> Called<A>.cookies(): List<Cookie>    // the cookies an answer set, or a failed test
```

About 10 / 10.

### 3.4 `withCookie` on a request that has the cookie

After a sign-in the natural line is `ann.withCookie("desk",
cookie.value)`. On the sketch that request carries **two** `desk`
cookies, and `request.cookie("desk")` reads the first: the session
the sign-in ended. Run, as a test that failed for it:

```kotlin
val both = ann.withCookie("desk", bob.cookie("desk") ?: "")
assertEquals(bob.cookie("desk"), both.cookie("desk"))    // Expected bob's, actual ann's
```

`counter_test.kg` writes `page().withCookie(…)` to stay clear of it.
A browser keeps one cookie of a name, so `withCookie` should put the
new one in the old one's place, as `with` does a header. About 3 / 5.

### 3.5 Bytes compared (test 9)

Run on the sketch:

```kotlin
val a = tx.querySingle<ByteArray>(sql"""select 'ab'::bytea as "b!"""")
val b = tx.querySingle<ByteArray>(sql"""select 'ab'::bytea as "b!"""")
assertEquals(a, b)     // fails: Expected <[97, 98]>, actual <[97, 98]>.
```

It is Kotlin's answer, which compares two arrays by identity, and
`==` on a `ByteArray` is already refused for that (`bytes-equality`).
`assertEquals` slips past the rule and prints a riddle. Kotlin's own
name for what the test wants:

```kotlin
// kogo.test
external fun assertContentEquals(expected: ByteArray, actual: ByteArray, message: String? = null)
```

with `assertEquals` and `assertNotEquals` on a `ByteArray`, or a
value that holds one, refused as `==` is. About 10 / 10.

### 3.6 A failure with no line

Three of the seven wrong tests fail at a stand-in, and each prints
`"at":""` (`cmd/kogo/testdata/review/wrong.txt`): an answer scripted
and never asked for, a request past the script, and an assertion
that failed inside a `first` block. The first two have no line to
give but the stand-in's own, where `standIn(…)` was called. The third
has one, and it is lost: the block runs on the stand-in's goroutine,
and its panic is kept as words. About 5 / 5 to keep the Kogo line of
a `first` block's panic, and to give the other two the line that
made the stand-in.

### 3.7 `outside` and a handle that is not `Http`

The form's table says "a test reaches no real service" is held by
the runner's `outside`. The sketch's `outside` walks the environment
for values of one Go type, `khttp.Http`
(`prelude/kogo/test/test.go`). A handle of an application's own
binding (13.1), and the mail sender's when it is built, are other
types: `outside` passes them, and a test that serves a queue really
sends. An interface the walk asks instead:

```go
// prelude/kogo/test: a handle that reaches a service says where.
type Reaching interface{ Local() (address string, local bool) }
```

`khttp.Http` has the method already. About 5 / 10, with the mail
sender's handle answering it when it lands.

### 3.8 Four sentences

- **A route of `main`'s is Go's to test** (test 2). The webhook's
  secret and the reading of its body are Go, by `doc/gates.md`. The
  operation behind it is a row, and `tellsTheDeskOnce` calls it. The
  401 is seen by a Go test of `main`'s route, about 15 lines with
  `net/http/httptest`, or by nobody. The form should say which, so
  that a port does not look for the Kogo test.
- **An `api` list may stand in a test file.** It does on the sketch,
  unsaid: `counter_test.kg`'s `api probes`. It is how a test sees
  what a gate bound (test 23), and how the Kotlin tests the frame
  with an operation written for the purpose (test 7). The desk bent
  `withdraw` instead, "so that a refusal has a write to roll back".
  A test file's list is in no program: `kogo emit` and `kogo ts`
  leave the file out.
- **The test main holds no connection to the template.** Postgres
  copies a database only while nobody else is connected to it. So
  the test main cannot hand the runner a pool, as `test.Run` takes
  today: it hands over how to open one on a database of a given
  name.
- **An environment that holds a `Db`** points at the database the
  test main opened, not at the test's copy. Spec 16.2 allows one
  today. A committing list should refuse it, as `outside` refuses a
  far `Http`.

### 3.9 Noted, with no change asked

- **`request()` is from 127.0.0.1.** cusoon2 exempts loopback from
  its sign-in limits, so a test of a limit must say `.from(…)`, as
  test 8's does. Forgotten, the test fails, which is loud enough.
- **A service reached by two handles** (cusoon2's identity service,
  with a key and without) is two stand-ins and two scripts, and the
  order between them is not held. No test of the sample asserts it.
- **A 503.** A panic that names a call that got no answer is
  answered 503 and not 500 (15.5), by what the panic's message
  holds. `call` fails the test for either, so no test can pin that an
  operation says the one and not the other. No Kotlin test does.
- **`now()` in a statement** is not the test's clock, as the form
  says. cusoon2 passes its clock everywhere, and has a test that a
  session made under a pinned clock is kept. An application with
  `default now()` columns and a clock fixed far from today will meet
  it on its first test of an expiry.

## 4. The second question: which parts are cusoon2's habits

Set apart from whether the shape holds. For each candidate of the
issue: whose it is, and what a second application would meet.

### 4.1 A session as a cookie that names a row: not in the shape

No code of the shape knows a session. `request()` gives a request
with nothing, and a caller is whatever the application's gate reads
from it. A second application that signs its callers in with a token
writes the same test:

```kotlin
fun bearer(tx: Tx, name: String): Request {
    val token = newId()
    tx.execute(sql"insert into api_token (token, clerk) values ($token, $name)")
    return request().with("Authorization", "Bearer $token")
}
```

A token that is signed and names no row is made by the function the
gate verifies it with, an own binding of the application's (13.1),
and handed over the same way.

The habit shows in two places. `withCookie` was written for one
cookie set once (3.4). And a call's answer carries cookies and no
header, because `Reply` does (15.2): an application that answers a
new token in a header has no `Reply` for it. That is the language's
to widen, and `Called.Ok` follows it.

What the form's sentence "the session its cookie names is a row the
test writes" leaves out is the other half cusoon2's check reads: a
request with a session must carry its CSRF token in a header too.
The helper that makes a signed-in caller is the application's, three
lines, and the shape need not know.

### 4.2 Row-level security entered once a transaction: Kogo's

Kogo chose it, not cusoon2: a `Tx` runs no `set` (10.7), a gate binds
the tenant with `set_config(…, true)` (15.3), and the runner's
`enter` does the same for a queue. The form's sentence, that each
`db.tx` of a test starts with nothing bound, is that rule seen from a
test.

A second application that binds a database role for each caller in
the place of a setting writes `select set_config('role', $clerk,
true)` in its gate, and its tests do not change.

What a committing test pays is the entering, once for each of its
own transactions, where a rolled-back test enters once:

```kotlin
// Every read and write of a depot's table, in a committing test.
fun <A> inDepot(db: Db, env: DepotEnv, depot: String, block: (Tx) -> A): A =
    db.tx { tx ->
        enterDepot(tx, env, depot)
        block(tx)
    }

val north = inDepot(db, env, "north") { tx -> pallet(tx, "north") }
assertEquals("loaded", inDepot(db, env, "north") { tx -> palletStatus(tx, north) })
```

### 4.3 `Called.Refused` as a 200, and the check as the only 403: the wire's

`Called` has a case for each thing the wire says to a page (15.5):
an answer, a refusal in words, the check's 403. The wire was
cusoon2's Kotlin wire first, and Kogo took it knowingly. The shape
adds nothing of its own to it, and a fourth case would be a status
the server does not send.

A second application meets it in the language, not in its tests: a
partner's API that must answer 404 or 409, or a provider's webhook
that retries on anything but a 2xx. Each is a route of `main`'s in
Go, which turns an operation's answer into a status, and that
turning is outside every Kogo test (3.8, test 2). cusoon2 has one
such route. An application with ten will want `doc/gates.md`'s
"reopen at five routes" and a test form for a route with it.

### 4.4 A stand-in that is HTTP alone: a habit, in two parts

**HTTP alone** is Kogo's: `kogo.http` is the one outbound binding
(spec 12), so the stand-in is its mirror. A second application's
queue, cache or file store is an own binding in Go, and its double is
Go in the test main, which no test scripts or reads: the option the
form's section 8 did not take is then the only one, and `outside`
does not see the handle (3.7).

**Scripted in order, one answer a request** is the habit. It fits a
service that a request asks once or twice, as the desk's courier and
cusoon2's payments are. cusoon2's identity service is asked about
ten times in test 3, over two handles: the user is looked up and
made, the code started, sent and redeemed, the passkey enrolled, the
login started and completed. The Kotlin has a fake with a memory, 150
lines once, that every auth test shares. In the shape the same test
holds by scoping, which `scriptsASignInInItsHelper` runs:

```kotlin
// Signs in by badge on a courier of its own: the test's script holds only its own call's answers.
fun badged(tx: SerializableTx, env: DepotEnv, name: String, depot: String): Request {
    val courier = standIn(env.courier, listOf(answer(200, """{"depot": "$depot"}""")))
    val signedIn = call(tx, env.copy(courier = courier.http), page(), counter.badgeIn, BadgeInput(name, "1234"))
    return page().withCookie("desk", cookieOf(signedIn).value)
}
```

So it holds, at a price: each helper states the calls its operation
makes, in order, with the service's own JSON. That is a test of the
client's wire as well as of the operation, in every helper. Where
an operation asks a service in an order the code does not fix, for
each row of a query with no `order by`, a script cannot be written
at all; the sample has no such test.

### 4.5 A database small enough to copy for every test: a habit

cusoon2's database with its fixtures is 10 MB, and the form's 27 ms
copy and 15 ms drop are of that. Measured on this VM, five rounds
each, `psql`'s start taken off, in scratch databases:

| Template | A copy and a drop |
| --- | ---: |
| 8 MB, empty | 40 to 65 ms |
| 37 MB | 85 to 115 ms |
| 210 MB | 235 to 300 ms |

The cost grows with the template, by either of Postgres's two ways
to copy. An application whose tests need a table of postcodes or a
year of prices pays a quarter of a second a test: 300 tests, 80 s.
What it would do is what the form keeps in hand, the savepoint call
in a rolled-back test, for the files that read and do not need the
commit. The form should say that the copy is sized to the template,
beside its figures.

### 4.6 A test's `main` written in Go: Kogo's

Kogo has no `fun main`, for a test as for the program (16.2). The
desk's is 43 lines. With `committing` its contract changes (3.8's
third sentence), and what the shape cannot hold lands in it: the
double of a service that is not HTTP (4.4), the second role's
settings (3.1), the seed of the template. None of that is cusoon2's.

### 4.7 Handles as properties of one environment: Kogo's

An environment is one data class of the application's (15.2), and
`env.copy(courier = courier.http)` is all a test needs of it. Two
lists with two environments are an environment of the tests' own
(2.2, test 17).

What does not fit is a service whose address is data: a customer's
own webhook, a mail relay for each tenant held in a row. Kogo's
`Http` is made in `main` with its address, so that application is
outside the language before it is outside the tests.

### 4.8 Two the list did not name, both the desk's

- **One database role**, and row-level security forced on the owner
  (3.1). cusoon2 has two roles, and the shape was ruled on a desk
  with one.
- **Operations bent to be tested.** `withdraw` writes first and
  refuses after, so that a test has a write to see rolled back. The
  Kotlin leaves its operations alone and writes one in the test
  (test 7), which a test file's own `api` list does on the sketch
  (3.8).

### 4.9 What the sample cannot say

An upload and an answer of bytes are in no test of cusoon2's, which
has neither. A second application meets the language first:
`ByteArray` is no wire type (15.4), so no operation takes or answers
one, and a route that serves a file reads the database in Go,
against `doc/design.md`'s "a route touches the database only through
its operation". The test shape has nothing to hold there until the
language does. For the lead: it is a gap in the language's claim to
be for "request in, rules, SQL, response out", found here and not
part of this review's answer.

## 5. Owed in `spec.md`

Nothing was changed. Beside the seven items of the form's own
section 7, the changes above owe:

1. 16.1: an `api` list may stand in a test file, and is in no
   program (3.8).
2. 16.2: the role a test's `Db` and `Tx` act as; `owner(db)` or the
   lead's other way (3.1). The test main hands the runner how to open
   a pool. A committing list refuses an environment that holds a
   `Db`, with a code (3.8).
3. 16.2, the failure's `at`: the line of a `first` block's panic, and
   of the `standIn` call for a stand-in's own failure (3.6).
4. 16, with `call`: `refused()` and `cookies()`; `withCookie` puts a
   cookie in the place of one of its name (3.3, 3.4); `uncalled(list)`
   (3.2).
5. 12: `assertContentEquals`, `refused`, `cookies`, `owner` in
   `kogo.test`.
6. 3 and 14: `assertEquals` and `assertNotEquals` on a `ByteArray`
   are `bytes-equality` (3.5).
7. 15.5 or `doc/gates.md`: a route of `main`'s is tested in Go
   (3.8).
8. The form itself: `outside` is asked of any handle that reaches a
   service (3.7); the copy is sized to the template (4.5).

## 6. What is on this branch

Research, for reading: nothing here merges. The branch is `main` with
the sketch's 570ebdf merged in, and:

- `doc/research/dev-1427-call-review.md`, this file.
- `cmd/kogo/testdata/review/`: `counter.kg`, `counter_test.kg`,
  `wrong_test.kg`, `wrong.txt`; `cmd/kogo/review_test.go` runs them
  (`TestReview`).
- `prelude/kogo/review_test.go`: `TestReviewHeldOpen`, test 15's two
  transactions on the prelude's `Db`.
- `testdata/schema.sql`: two tables for the counter, `badge_try` and
  `desk_notice`.

Not kept: a test that sends two cookies of one name, compares two
`ByteArray`s and prices against a silent courier (3.4, 3.5), run
once from a scratch file; the timings of 4.5, run in scratch
databases that were dropped.
