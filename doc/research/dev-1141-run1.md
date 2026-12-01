Answer: DEV-1141 run 1: one shape holds 60 of the 74 Kotlin tests that step a queue, 36 of them through `serve`; 9 are the runner's own, 3 need two sessions and cannot, 2 are gone with the design

**Does one shape hold every test worth keeping?** Nearly, and I would keep it. `serve`, a stand-in and a fixed clock are built on the sketch's branch (`dev-1141-build-the-runner-from-docworkmd-as-a-sketch-and`, code at 5691fbf, pushed; no PR), over the invented queue of `examples/34_work.kg`. Twenty Kogo tests pass, eighteen of them through the runner's own code inside one transaction that is rolled back, and `mise exec -- go test ./...` passes.

**The piles**, for the 60 tests of the eight files and the 14 more I found that step a queue (74):

| Pile | Tests | What it means |
| --- | ---: | --- |
| In the shape | 36 | written with `serve`, a stand-in and the clock over the invented queue, and run |
| By hand, no new form | 24 | a step called by hand, `tx.refusal` or a plain fun: what `kogo test` does today |
| The runner's own | 9 | a rule of the runner, held once by its Go tests; 3 of those tests I added |
| Cannot | 3 | need two sessions at once: a locked row skipped (2), a lock's strength (1) |
| Gone | 2 | test the Kotlin daemon's urgent lane and its one read of tenants a pass, which the design does not have |

**Lines.** The 36 Kotlin tests are 745 lines, 21 a test, over 296 lines of support (`FakeStripe`, `Gate`, fixtures). Their 18 Kogo tests are 199 lines, 11 a test, over 30 lines of fixtures; the stand-in is 134 lines of Go in the prelude, once for every service. They are fewer because the invented queue has one refusal where a charge has three, so the fair figure is the pairs: the charge that succeeds 33 lines against 14, the replay after a death 38 against 17, a service that never answers 40 against 8.

**Seconds.** Kotlin, run here (below): 0.14 s a test for those 36; 0.18 s for the 25 that each get a fresh database, 0.03 s for the 11 that share one. Kogo: 3 ms a test; all twenty in 0.37 s, of which 0.30 s is the one test that waits out a silent service (the Kotlin's takes 1.16 s). The whole command, `kogo test` with check, emit and Go's build, is about 1 s against Gradle's 17 s for the thirteen classes.

**What the shape cannot do.** Two sessions at once, in principle: the test's transaction is the only one. Three Kotlin tests want that, and all three test SQL the application writes in a job's `next` (`skip locked`, `for no key update`), so nothing in Kogo would hold those words. Mail: Kogo has no sender yet, so there is nothing to stand in for; the queue's half of the outbox's tests is shown over HTTP. And a step fails only by its data: where the Kotlin wraps a step to make it throw, the rule turned out to be the runner's each time.

**Where one transaction lied, and what I did.** Five differences, each run three ways (the runner's own transactions, savepoints alone, `serve`). Two were silent and are mended inside `serve`: a setting made by `enter` or by the test outlasted its step, so a queue that never enters its depot passed its test; and a deferred constraint never fired. Three are not mended: the test's snapshot does not see another session's commit (silent if the step only reads, Postgres's 40001 if it locks), a lock from `prepare` is held to the test's end, and `now()` is one instant for every step.

**What changing the database while the call is out came to.** Mended: `answer(200, …).first { tx.execute(…) }` runs a block of the test before the stand-in answers, in the test's own transaction, which is where another session's commit would land. Two Kotlin tests need it and their Kogo test passes.

**Greg's hunch: yes.** For a test and production to run one code path the runner takes how each of its transactions is opened, the environment, whose one clock is now the runner's only clock, and the queue as a value; and a row's serving gives its alert back for the loop to send. Three of those changed the sketch's runner, each making it smaller; the fourth, a queue's name as a value, changed the language. The words are in "The hunch" below.

**What attempt 2 should change.** (1) Put the seam in `kogo.Db` and not in the runner, so that an operation's `db.tx` nests in a test the same way: it rewrites one sentence of spec 16.2, so it is Greg's. (2) Rule on the three differences that are not mended: write them into the spec, or add a second kind of test that commits for the few that need it (measured: 24 ms a test on a schema of its own here, 14 to 53 ms for a copy of a database of cusoon2's size, against 1.2 ms). I lean to writing them down. (3) Hold "the environment has one `Clock`" in the checker. (4) Build the SMTP stand-in with the mail sender, not before.

**Left for Greg, none of it mine to settle.** Whether this is piece 3's shape; whether an `act` may run in a test at all (DEV-1395's entry, "What it overrides" below); whether a `Db` in a test nests or commits (attempt 2's first change); and what becomes of the three tests that need two sessions. Run 2's answer, on DEV-1421, bears on the first two.

## The shape, as it runs

From `cmd/kogo/testdata/work/parcels_test.kg`, unchanged. `bookCourier` is the effect of example 34: `prepare` reads the parcel, `act` posts to a courier, `record` writes the tracking.

```kotlin
val booksACourier =
    test("books the courier once under the row's key, and records the tracking") { tx, env ->
        val id = queued(tx, env, "1 High St")                                    // the test's own rows
        val courier = standIn(env.courier, listOf(answer(200, TRACKED)))         // script
        val there = env.copy(courier = courier.http)                             // hand over
        assertEquals(Served(Outcome.Done, null), serve(tx, there, bookCourier))  // the runner's own code
        assertEquals(Outcome.Idle, serve(tx, there, bookCourier).outcome)
        val sent = courier.seen().single()                                       // read
        assertEquals("POST /v1/bookings", sent.line)
        assertEquals("parcel_dispatch-$id", sent.header("Idempotency-Key"))
        assertEquals("""{"address":"1 High St","grams":500}""", sent.body)
        assertEquals(Row(0, false, true, false, env.clock.now(), "T-1", null, null), dispatch(tx, id))
    }

// What another session commits while the call is out.
val courier = standIn(env.courier, listOf(
    answer(200, TRACKED).first { tx.execute(sql"update parcel set status = 'withdrawn' where id = $id") }))
val served = serve(tx, env.copy(courier = courier.http), bookCourier)
assertEquals(Outcome.Unrecorded, served.outcome)
assertEquals("Parcel $id was withdrawn while the courier was booked.", served.alert?.cause)

// Time: three unanswered calls, a minute and then two apart.
assertEquals(Served(Outcome.Retry, null), serve(tx, there, bookCourier))
assertEquals(Outcome.Idle, serve(tx, there, bookCourier).outcome)              // not yet due
assertEquals(Outcome.Retry, serve(tx, later(there, 1), bookCourier).outcome)  // later: env.copy(clock = fixedClock(…))
assertEquals(Outcome.Exhausted, serve(tx, later(there, 3), bookCourier).outcome)
```

- **`serve(tx, env, queue)`** is one pass of the queue through the code `Run` serves it by: claim, `enter`, `prepare`, `act`, `record`, and on a failure `failed` and `recovery`. It gives `Served(outcome, alert)`: the alert function is not called. `serveEach` is the same for a queue served `over` several values. `TestServeIsTheRunner` serves the same rows both ways in ten cases, and the outcome, the alert and the row agree in each.
- **A stand-in** is like the handle it stands in for in everything but its address: `standIn(env.courier, answers)` keeps the encoding, the limits and the headers the test main gave. Answers are `answer(status, body)`, `silence()` and `hangUp()`, given in order. It fails its test for a request past the script and for an answer scripted and never asked for, so a test that expects a call the code did not make fails without an assertion.
- **The clock** is the environment's: `fixedClock(at)` and `copy`. The runner has no clock of its own any more.
- **Safer than the Kotlin in four ways I can show.** The environment's own courier in the test main is a closed port, and the test runner now refuses an environment that holds a handle to anywhere but this machine (code `outside`, tested), so an `act` in a test cannot reach a real service. The time is pinned, where `OutboxTest` reads the wall clock and rounds. The outcome is a value of an enum, where the Kotlin's runner answers a Boolean. And the wire is read, where `FakeStripe` replaces the client.
- **All of it is `kogo.test`'s**, which the checker already keeps to test files, so no operation can call `serve`.

Four tests that must fail do, each with a message that says why (`wrong_test.kg`, `TestServe`).

## The sort

Pile names: **shape** is written with `serve` and run; **by hand** needs no new form; **runner's** is a Go test of `prelude/kogo/work`; **cannot** and **gone** as above. Several Kotlin tests land on one Kogo test, because the invented queue has less in it than a charge does: the shape of the test is what is shown, not each business rule.


**`StripeChargeJobServiceTest`**

| # | The Kotlin test | Pile | Where it is now |
| ---: | --- | --- | --- |
| 1 | posts the payment, passes the frozen fee and queues the paid invoice email | shape | `booksACourier` |
| 2 | wraps the hosted page's raw token, redirects excluded (PR #1124) | shape | `sendsTheParcelAsItIsNow` |
| 3 | caps the application fee at the amount still owing | shape | `sendsTheParcelAsItIsNow` |
| 4 | claims a payer's charge before an invoice run's | shape | `takesAnExpressParcelFirst` |
| 5 | fails with the plain public message, telling nobody on the hosted page | shape | `tellsNobodyOfARefusal` |
| 6 | emails an invoice run's payer the payment link | shape | `tellsNobodyOfARefusal` |
| 7 | asks the hosted page's payer for another card when theirs demands 3DS | shape | `tellsNobodyOfARefusal` |
| 8 | closes the job when the invoice was paid while it sat queued | shape | `neverCallsForNoAddress` |
| 9 | closes the job when a credit left nothing owing | shape | `neverCallsForNoAddress` |
| 10 | tells the payer it may have gone through, and ops how to find out | shape | `backsOffThenGivesUp` |
| 11 | says nothing was charged when Stripe refused the request, unless it was the... | shape | `alertsWhenTheCourierSaysNo` |
| 12 | says nothing was charged when the charge could not be prepared | shape | `failsARowItCouldNotPrepare` |
| 13 | fails a row whose claim hit a database error, and carries on | runner's | `TestPrepareMeetsADatabaseError`, added |
| 14 | says the payment went through when recording it threw | shape | `recordsNothingForAParcelWithdrawnMeanwhile` |
| 15 | leaves an invoice voided during the charge void, and tells ops to refund | shape | `recordsNothingForAParcelWithdrawnMeanwhile` |
| 16 | gives a payer a verdict when Stripe never answers, without a retry | shape | `endsASilentCallAtItsLimit` |
| 17 | is replayed under its key after the lease: one charge, one posting | shape | `replaysAfterTheLease` |
| 18 | queues a saved card's charge and no email: the charge job sends it | shape | `queuesADispatch` |
| 19 | emails an invoice without a card once, however often its pass is retried | shape | `failsAParcelItsRunPanicsOn` |
| 20 | has a source | by hand | `tx.refusal` |
| 21 | says why it failed | by hand | `tx.refusal` |

**`OutboxTest`**

| # | The Kotlin test | Pile | Where it is now |
| ---: | --- | --- | --- |
| 1 | sends a queued message once, its Message-ID naming the row | shape | `booksACourier` |
| 2 | holds no lock and no transaction while it submits | runner's | `TestOneConnection` |
| 3 | backs off a message it could not submit, telling nobody | shape | `backsOffThenGivesUp`, `alertsWhenTheCourierIsDown` |
| 4 | fails a message the server refused, and alerts ops with the reset | shape | `alertsWhenTheCourierSaysNo` |
| 5 | backs off a message the server said to try later | shape | `booksAtTheRetry` |
| 6 | sends again, with the same Message-ID, a message whose sender died mid-send | shape | `replaysAfterTheLease` |
| 7 | keeps recipients, subject, bodies and attachments through the EML round trip | runner's | `kogo.mail`'s `TestReadBack` |
| 8 | never sends a message past its not_after | shape | `neverBooksPastNotAfter` |
| 9 | queues it with Reply-To at the tenant, flag complete, expiring at the pickup | by hand | a step by hand |
| 10 | reaps sent and expired rows and reports the unsent ones to ops | by hand | a plain fun |

**`DaemonTenantIterationTest`**

| # | The Kotlin test | Pile | Where it is now |
| ---: | --- | --- | --- |
| 1 | runs only the bound tenant's job, and nothing unbound | shape | `servesEachDepot` |
| 2 | records the failure and discards what the job wrote | shape | `failsAParcelItsRunPanicsOn` |
| 3 | propagates the job's error, job left pending, when failing it fails too | runner's | `TestJobFailedPanics`, added |
| 4 | serves every active tenant's queue | shape | `servesEachDepot` |
| 5 | continues to the second tenant after the first tenant's job fails | shape | `carriesOnPastADepotThatFails` |
| 6 | skips a locked job and continues to the other tenant | cannot | two sessions |
| 7 | is sent once per failed job with the label and the cause | shape | `failsAParcelItsRunPanicsOn` |
| 8 | leaves the job marked failed when the alert send throws | runner's | `TestEffect`, "the alert answers a failure, or panics" |

**`TenantJobTablesTest`**

| # | The Kotlin test | Pile | Where it is now |
| ---: | --- | --- | --- |
| 1 | defaults ownership and hides every queue across tenant boundaries | by hand | a read by hand, as `palletSeenFrom` |
| 2 | rejects unbound and explicitly cross-tenant writes | by hand | `tx.refusal` |
| 3 | enforces every required and optional composite relationship | by hand | `tx.refusal` |
| 4 | allows one run sheet date per tenant but no duplicate within a tenant | by hand | `tx.refusal` |
| 5 | selects and fails platform and tenant Daily work independently | by hand | `next` by hand |
| 6 | skips a locked tenant Daily and runs the other tenant | cannot | two sessions |
| 7 | binds the discovered tenant before seeding its run sheets | by hand | `run` by hand |
| 8 | does not block child inserts while the tenant row is locked | cannot | two sessions |

**`StripeCardJobTest`**

| # | The Kotlin test | Pile | Where it is now |
| ---: | --- | --- | --- |
| 1 | makes the booker's customer with the card on it, in one call | shape | `booksACourier` |
| 2 | goes straight to the card for a booker who has a customer | shape | `booksACourier` |
| 3 | replays under its key when the daemon died after Stripe answered | shape | `replaysAfterTheLease` |
| 4 | updates the booker's card when the same card is saved again | shape | `booksAtTheRetry` |
| 5 | saves a card the booker deleted as a fresh one | shape | `booksACourier` |
| 6 | shows the booker only a constant for a refused card, telling nobody else | shape | `tellsNobodyOfARefusal` |
| 7 | fails a card Stripe did not answer for, and alerts ops | shape | `backsOffThenGivesUp` |

**`DaemonPassTest`**

| # | The Kotlin test | Pile | Where it is now |
| ---: | --- | --- | --- |
| 1 | runs each tenant queue once per active tenant and each platform queue once | runner's | `TestOver` |
| 2 | reads the active tenants once per pass and still serves platform work with ... | gone | each queue asks `over` for itself |
| 3 | lets a burst in one tenant's queue delay another tenant by at most one job | runner's | `TestOver` |
| 4 | sweeps the urgent lane before background work and again after each job | gone | no urgent lane: each queue has its own loop |

**`BatchDrainTest`**

| # | The Kotlin test | Pile | Where it is now |
| ---: | --- | --- | --- |
| 1 | drains the current transaction only: urgent=$urgent, fails=$fails | runner's | `TestDrain` |

**`BatchIdleTimeoutRecoveryTest`**

| # | The Kotlin test | Pile | Where it is now |
| ---: | --- | --- | --- |
| 1 | fails a job whose session ended during a remote read, without the error pro... | runner's | `TestSessionEndedUnderAJob`, added |

**The 14 others**, all **by hand**: `PastBookingNotificationsServiceTest` (5), `GooglePlaceIdRefreshTest` (5), `PlaceReaperTest` (2), and one each of `ResendBookingEmailServiceTest` and `SupplierServiceTest`. Each calls a job's `next` or `run` itself inside one transaction, which is `failedStopsNext` here. The Google ones use a mock where Kogo would hand a stand-in to a fun that only asks (`asksThroughAStandIn`); their "slower than the idle timeout" case sets a session limit with `set local`, which a Kogo `Tx` does not run, so its deadline is shown by `silence()` and the session's end by the runner's `TestSessionEndedUnderAJob`.

Three notes on the sort:

- **The outbox's tests** are in the shape for what the queue does (once, back off, retry, replay, `not_after`). What SMTP answers (451, 550, 421) and what that makes of the row is the `act`'s own mapping, and waits on a sender to stand in for.
- **The three that cannot** are `DaemonTenantIterationTest` 6 and `TenantJobTablesTest` 6 and 8. For an effect the claim is the runner's SQL, so its `skip locked` can be held once in Go (not written: about 0 / 15). For a job it is the application's `next`.
- **The three I added to the runner** were rules no test held: a statement Postgres refuses in `prepare`, a session Postgres ends under a job (the sketch's "not built"), and a job whose `failed` panics. The last differs from the Kotlin, which ends its daemon: the sketch logs, alerts nobody and waits 10 seconds.

## Where one transaction lies

`TestOneTransaction` in `prelude/kogo/work/serve_test.go` runs each case three ways and holds all three results.

| The difference | The runner | Savepoints alone | `serve` | |
| --- | --- | --- | --- | --- |
| A queue that never enters its depot, on a table under row-level security; the test entered to write its rows | idle | **done** | idle | mended |
| `failed` not entered (a runner that forgot), the test having entered | failed, row not marked | **failed, row marked** | failed, row not marked | mended |
| A deferred constraint that `record`'s commit breaks | broken, row left claimed | **done** | Postgres's 23503 | mended |
| The same constraint met within its step | done | done | done | no false alarm |
| Another session commits while the call is out; `record` reads the row | sees the new row | **sees the old** | **sees the old** | not mended, silent |
| The same, and `record` locks the row it reads | sees the new row | Postgres's 40001 | Postgres's 40001 | not mended, loud |
| Another session writes a row `prepare` locked, while the call is out | writes at once | waits out its lock timeout | waits out its lock timeout | not mended |
| `now()` in `prepare` and in `record` | two instants | **one** | **one** | not mended, silent |

- **The mend for settings** is `reset all` before and after each of the runner's transactions. A setting made local to a transaction is not undone when a savepoint is released, so without it the test's own `enterDepot` leaked into every step. With it a test must enter again to read what was served, which `servesEachDepot` shows: honest, and a surprise the first time.
- **The mend for constraints** is `set constraints all immediate` where the step would commit, then the initially deferred ones deferred again by name. Both statements are the prelude's; a `Tx` still runs no utility statement.
- **The snapshot is the one that matters.** Where something outside the test's transaction commits while a call is out, the step after reads the rows as they were, and the test passes. A Kogo test has no way to do that today, since an effect's environment may hold no `Db`; `first` is how it makes the change truthfully. It is written here so that nobody adds the other way.
- **`now()`** is also not the fixed clock. The runner's SQL never says it, by the sketch's rule; an application's statement that does is tested against the test's start time.

## The hunch

Greg: "I wonder if getting the testing shape right might not inform our runner's design ... This may hinge on the design of Kogo that all functions take all their args and there are no exceptions."

It did. What the runner must take, for a test and production to run one code path:

1. **How each of its transactions is opened.** The sketch already opened every one in one function, so this was six lines: `Run` opens a transaction of the pool, `serve` a savepoint of the test's. Nothing else in the runner knows which.
2. **The alert, as a value it gives back.** The sketch's `serve` called the alert itself, in two places. Now a row's serving returns `Served(outcome, alert)` and the loop sends it. A test reads the alert `Run` would have sent, through the same code, and there is no alert function to replace. This is "no exceptions" doing the work: the outcome was already a value, and the alert became one.
3. **One clock, the environment's.** The sketch's runner had its own clock beside the environment's, and its own driver moved one to 09:01 and left the other at 09:00. `serve(tx, env, queue)` has nowhere to put a second clock, so the runner reads the environment's. That wants a rule: a work list's environment holds exactly one `Clock`. The sketch finds it at run time and panics where there is none or two; the checker should say so.
4. **The environment, whole.** Unchanged, and it is why no injection is needed: everything `act` reaches is a property, so a stand-in is handed over with `copy`. This is "all functions take all their args".
5. **The queue, as a value.** A queue's name is now a `Queue<Env>`, so `serve(tx, env, bookCourier)` is checked: the environment's type must be the queue's. Before, a queue was only a word in a work list.

It needs nothing else: not the pool, not the wait, not the work list.

Does that change the runner's design? In three places, all smaller than before: the alert is returned, the runner's clock is gone, and transactions come through one opener. The three steps, the columns, the claim and the lease are untouched. One thing the design gave for nothing: `act` is the only step with no transaction, so "while the call is out" is one exact place, and that is where `first` runs.

One thing it did not settle: the opener belongs one level down. If `kogo.Db` took how it opens a transaction, the runner would take a `Db` and nothing more, and an operation that calls `db.tx` would nest in a test the same way. That is attempt 2's first change.

## Operations: the door

Nothing here shuts it, and three things carry over as they are: the stand-in and `copy`, the fixed clock, and the refusal of a handle that leaves this machine (cusoon2's test main already points its handles at localhost).

- A call through a list's row (DEV-1417's Question 1, lean (b)) would run the server's own code with its transaction a savepoint of the test's, as `serve` runs the runner's. The two mends apply as they stand: a request begins with no setting an earlier one made.
- **Where it would shut:** an operation or a command that takes a `Db`. Spec 16.2 says "a `Db` the environment holds commits as it does in the program". With the seam in the runner alone, such a test commits. With the seam in `Db` it does not, and that sentence changes.
- `Served` giving the alert back is the same move as a call giving its reply back.

## What it overrides

"A test calls no action" (DEV-1395) stands in its words: the checker still refuses an action called in a test (`unmarked-action`), and `serve` is no action fun. An action then runs during a test. That entry's reason, "it would act for real, on whatever the environment's handles reach", is answered by two things that are built: the stand-in, and the test runner's refusal of any handle that is not on this machine. Mail has no such refusal, since it has no handle yet. Not ruled: it is Greg's.

## The `spec.md` changes owed

None is made.

1. 16.1: "a test calls no action" gains its exception: an `act` runs inside `serve`, against the environment's handles.
2. 16.2: the runner refuses an environment with a handle that is not on this machine (`outside`); a stand-in ends with its test, and what fails a test (a request past the script, an answer never asked for, a `first` that panics).
3. 16, new: `serve` and `serveEach`; that each of the runner's transactions is a savepoint of the test's; that settings are reset round each and deferred constraints checked where it would commit; and the three things that are not as in production (the snapshot, a lock held to the test's end, `now()`), with "no second session".
4. 12: `kogo.test` gains `standIn`, `StandIn.http`, `seen`, `answer`, `silence`, `hangUp`, `Answer.first`, `Sent.line`, `body` and `header`, and `fixedClock`; `kogo.work` gains `Queue<E>`, `Served` and `Outcome`.
5. 13: `Answer.first` keeps its lambda, so one that acts is refused (`action-kept`; built).
6. The workers' section the sketch already owes: `over` and `enter` as parts, both or neither, first in the block (built); a queue's name is a value; the runner reads the time from the environment's one `Clock`, with a code for an environment that has none or two.
7. `decisions.md`, DEV-1395's entry: reopened by 1.

## Attempt 2

1. **The seam in `kogo.Db`** (about 20 / 15): one place for the runner and for an operation. Greg's, for spec 16.2.
2. **The three unmended differences**: write them down, or add a committing test. A committing test costs 20 times a rolled-back one here and is still cheaper than the Kotlin's.
3. **The clock rule in the checker** (about 10 / 5).
4. **`serve` over values.** `serveEach` gives outcomes by position. A `Queue<Env, Value>` would let a test serve one depot and name it.
5. **A worker that dies after `act`** is written today as the Kotlin writes it, by setting `claimed_at` in SQL, which ties a test to the runner's columns. A word for it would not.
6. **A stand-in's answers are in order only.** A job that asks several things in an order a test should not pin may want them by path. Wait for a port to ask.
7. **The SMTP stand-in**, with the sender.

## Size

Code about 300 lines (the runner's change 60, `serve` 57, the stand-in 134, the test runner's refusal 20, the checker 30, the emitter 8); tests about 710 (Go 420, Kogo 290). The sketch's own 33 cases pass unchanged but for the clock.

## How it was measured

- **Kotlin seconds:** no report on this VM held the eight classes (only two of the others), so I ran the thirteen classes in a throwaway worktree of cusoon2 at `renew` (6eea9a3a4) against a database of my own, `cusoon_run1141`; never `cusoon` or `cusoon_b`. 107 cases, none failed, 14.5 s; the figures are JUnit's. Worktree and databases are removed.
- **Kotlin lines:** each `it(…) { … }` block of the eight files, counted by a script.
- **Kogo seconds:** the test main's own clock round `test.Run`, three runs.
- **A copy of a database of cusoon2's size:** `create database … template` of that run's 10 MB template, as postgres, three times.

## Decided

In `decisions.md` on the branch, "Taken building the test shape for queues", each with what was not taken. The ones that are choices about the language, so Greg's: a queue's name as a value; one `Clock` in a work list's environment; the stand-in made from the handle it replaces; `first`; the refusal of a handle that leaves this machine; `serve` panicking for a queue over several values.

## Gotchas

- The branch is merged up to `main` (8c34b2e). The example is now `examples/34_work.kg`, since `main` took 32 and 33, and it gained a third queue with `over` and `enter`, a `check` in `prepare` and a 4xx that is not a refusal. `mise run testdb` again for two new tables.
- One of the sketch's own cases, "record deadlocks with another transaction", failed once in seven full runs: it counts the reruns of a deadlock built on a 300 ms sleep, and counted two. Alone it passed six of six. Not loosened.
- `reset all` puts back the session's own defaults. A pool's `search_path` and time zone survive, as the tests show; a role set with `set local role` is not reset by it.
- To remove the throwaway worktree I ran `./gradlew --stop` in it, which stops every Gradle daemon of this user and not mine alone. One stopped: the daemon my own run had started, which another session had since used. It was idle, its last build ended 19 seconds earlier, so nothing was cut and the next Gradle run starts a new one. I should have left it.
- The answer is also on the branch, `doc/research/dev-1141-run1.md`, for a run that has no Linear.
