Answer: DEV-1141 run 4: the committing kind is built and the 35 tests timed; a committing test costs 52 ms to the Kotlin's 25, so a suite of 300 lands at about 16 s to the Kotlin's 20.5 s, and one of 500 at 26.5 s to its 25.5 s

## The figure

The sketch's 35 tests through `kogo test`, each way the median of three runs on this VM. A committing test's time counts its copy, its first connection and its drop. The projections are mine, from these figures and the Kotlin's that runs 1 and 3 measured here.

| | Savepoints, as runs 1 and 3 built them | Committing, as ruled | The Kotlin |
| --- | ---: | ---: | ---: |
| `parcels_test.kg`, 20 tests (18 commit) | 356 ms; the whole command 0.86 s | 1,329 ms; 1.86 s | |
| `desk_test.kg`, 15 tests (all commit) | 47 ms; 0.57 s | 706 ms; 1.25 s | |
| A test, mean of the 32 that commit (without the one that waits 300 ms on a silent courier) | 3 ms | **52 ms** (median 55): copy 12, first connection 4, drop 28, the test 8 | 25 ms an operation's, 140 ms a queue's |
| **A suite of 300**, all committing | 1.4 s | **16 s** | **20.5 s** of operations' tests (55 s of queues') |
| **A suite of 500**, all committing | 2.0 s | **26.5 s** | **25.5 s** of operations' tests (83 s of queues') |

**Not clearly above the Kotlin's:** a committing test is twice the Kotlin's operation test, and Gradle's 13 s before the first test hides that up to about 460 tests; at 500 the two are level, and against the Kotlin's queue tests Kogo is a third. Everything is on the sketch's branch (`dev-1141-build-the-runner-from-docworkmd-as-a-sketch-and`), its code at 83d2e51, pushed; no PR, no `spec.md` change; and `mise exec -- go test -count=1 ./...` passes.

## What building it showed that the short design does not say

**1. The test main names the template, which no session may be on.** Postgres copies a database only when nobody is connected to it, so the runner cannot copy the pool's own database. One argument more:

```go
failed := test.Run(ctx, pool, testdb.Template(), os.Stdout, parcels.DepotEnv{...}) // the template: kogo_test_NNN_template
```

Here `mise run testdb` makes the template from `testdata/schema.sql`, shuts it to connections and lets the role `kogo` create databases. cusoon2's own setup would do the same for its migrated template.

**2. A copy does not carry the template's settings**: `alter database … set` and `alter role … in database … set` belong to the database, not its data. The runner reads them once and sets them on each copy (cusoon2's `util.kt` does the same by hand):

```go
rows, err = c.pool.Query(ctx, `select r.rolname, unnest(s.setconfig) from pg_db_role_setting s
	join pg_database d on d.oid = s.setdatabase left join pg_roles r on r.oid = s.setrole
	where d.datname = $1 order by 1 nulls first, 2`, c.template)
```

**3. Every drop is a checkpoint of the whole cluster**: half the cost, and all of its swing. `drop database` makes Postgres take a checkpoint, which writes every dirty page on the server, other worktrees' and cusoon2's stacks' included. A drop took 9 ms when little was dirty and up to 125 ms on a run's first test. Ten copies made and then dropped: the first drop took 364 ms, the other nine 9 ms each. So putting the drops off to the end of a run buys nothing. Making the next copy while a test runs and dropping behind it (measured, then kept out) takes a test from 52 ms to 34 ms (the sum of the 35: 2.0 s to 1.4 s).

**4. A committing test's own commits wait for the disk.** The table of every caller against every operation, some 90 transactions, takes 113 ms committing to 17 ms on savepoints. With `synchronous_commit` off for the test main's connections, the tests themselves cost what they cost on savepoints: the desk's 15, their copies and drops left out, 55 ms to savepoints' 47 ms, where they were 165 ms. It changes nothing a test can see, only what a crash of the server keeps. Not built: it is a line in the test main, and the choice is the lead's:

```go
cfg.ConnConfig.RuntimeParams["synchronous_commit"] = "off" // the tests' connections: a commit does not wait for the disk
```

**5. A test's helpers take a `Db`**, each opening its own transaction, so a test reads as it did. The 33 tests kept their line counts; the two files grew by 10 lines, in helpers and comments:

```kotlin
fun dispatch(db: Db, id: Uuid): Row = db.tx { tx -> tx.querySingle<Row>(sql"""select … from parcel_dispatch where id = $id""") }
// a test:  assertEquals("booked", status(db, id))
```

A test that writes or reads in the middle of its steps writes one `db.tx` (11 of the 33 tests, once or twice each): `db.tx { tx -> tx.execute(sql"update parcel set grams = 900 where id = $id") }`.

**6. `nested(tx)` is not needed**: a command's fun is handed the test's own `Db`, `movePallets(db, env, MoveInput("north", "south"))`.

**7. A test that needs two sessions is writable, and runs** (`work/sessions_test.kg`, short design section 10): a transaction held open while the runner, on another connection, skips the row it locks. It fails without the lock. Since the database is the test's alone, the test gives its two parcels ids of its own, so the held one comes first.

```kotlin
db.tx { tx ->
    tx.execute(sql"select 1 from parcel where id = $held for update")
    assertEquals(Outcome.Done, serve(db, env, queueParcel).outcome)
}
assertEquals(listOf("new", "queued"), listOf(status(db, held), status(db, free)))
```

**8. "A test calls no action" gives a reason that is no longer true of every test.** The message and spec 16.1 say "an action is not rolled back with the test". In a committing test nothing is rolled back. The reason that still holds is that the action would act for real, on whatever the environment's handles reach. The rule stands and `unmarked-action` still refuses the call (`check/action_test.go`); only its words need changing.

**9. The sweep is safe on one machine only.** A copy is named `<template>_<pid>_<n>`. At its first committing test a run drops the copies whose pid is no process here. A run on another machine against the same server would look dead. So the sweep ends no session and keeps a copy that has one, but a copy in its first 12 ms, made and not yet connected to, could still be dropped. Postgres records no creation time to sweep by age.

## What was moved, and what stays a test

33 of the 35 commit: the 15 of `desk_test.kg` and 18 of the 20 of `parcels_test.kg`. Two stay a `test`, by the rule that a test hands the code what it takes:

- `failedStopsNext` calls `nextNewParcel(tx, …)` and `parcelFailed(tx, …)`, which take a `Tx` and open no transaction.
- `asksThroughAStandIn` calls `quote(env, 500)`, which opens no transaction at all.

The two files that must fail (`work/wrong_test.kg`, `calls/wrong_test.kg`) moved too, and fail as before with the same messages. `work/sessions_test.kg` is new (finding 7). Both kinds stand in one `tests` list: `parcelTests` holds 18 of one and 2 of the other, and the checker needed nothing for it.

## Where the time goes in a committing test, and what would take it out

| Part | Mean | What it is | What would take it out |
| --- | ---: | --- | --- |
| The copy | 12 ms | `create database … template …`: Postgres writes the 9 MB template's pages through its cache and its log | A smaller template. `strategy file_copy` is slower: it takes two checkpoints |
| The first connection | 4 ms | a new server process for the copy | Nothing, short of reusing copies |
| The drop | 28 ms (9 to 125) | `drop database … with (force)` and the checkpoint Postgres takes for it (finding 3) | Making the next copy while a test runs and dropping behind it: 52 ms a test to 34 ms, measured, about 45 / 15 lines. Putting drops off to the run's end: nothing gained |
| The test itself | 8 ms (median 3.5) | its work, and its commits' waits for the disk | `synchronous_commit` off on the test main's pool (finding 4): to 3 ms |

- **Parallel tests**, each on its own copy, are not built and were not asked for. They would need the runner's state for a test kept per test, not in package variables: the stand-ins of the test at hand, and the pool that `KOGO_TEST_DB` reads, which leaves anyway. They would also need failures printed in the list's order, and the copies' pools held within the server's `max_connections` (100 here). Drops that run at once can share a checkpoint. My guess: 40 / 20 lines.
- **Savepoints for one slow file** (Greg's "way 2", kept in hand): 3 ms a test, 63c7075 has it.

## The projections

- **Kogo:** 0.5 s fixed, which is this program's whole `kogo test` less its tests' time (check, emit, Go's build with its cache warm, start), plus n × 52 ms. With the next copy made ahead and `synchronous_commit` off, about n × 30 ms: 300 in about 9.5 s and 500 in about 15.5 s. That is a guess from the two measured apart; they were not measured together.
- **Kotlin:** 13 s of Gradle, warm, plus n × 25 ms for operations' tests or n × 140 ms for queues' (runs 3 and 1, on this VM).
- **A cusoon2-sized template:** the guide measured, in psql, a copy of `kogo_side_kotlin_template` at 27 ms and its drop at 15, against 24 and 12 for `kogo_test_1141`. That suggests about 58 ms a test, so 300 in about 18 s and 500 in about 29.5 s. It was not run through the runner.
- **Not measured:** the Kotlin's figures again; a cusoon2-sized program's check and Go build, of which the 0.5 s is this small program's; the backend's whole suite, as the brief said; parallel tests.

## The `spec.md` changes owed

The short design's section 7 stands. To it, from this run:

1. 16.2: the test main names a template, `test.Run(ctx, pool, template, out, envs...)`, a database that no session is on and that the tests' role may copy (`createdb`). Each committing test runs on a copy of it, which carries the template's own settings and is dropped when the test ends. A copy a killed run left is dropped by the next run.
2. 16.2: "a test that must see what another connection commits meanwhile is not written in this form yet" becomes: it is written as a committing test.
3. 16.2: in a committing test, the code's serialization failures and deadlocks are run again as in the program; "nothing reruns it" is of a `test`.
4. 16.1 and the message of `unmarked-action`: the reason a test calls no action is that it would act for real, not that it is not rolled back (finding 8).
5. 13: `committing`'s lambda is run by the test runner, once, with a `Db`; an action in it is a test's, `unmarked-action`.

## What leaves the sketch, by file (section 7, and what this run adds)

| What | Where | Lines |
| --- | --- | ---: |
| `kogo.Within`, `SavepointsOf`, `nested`, `savepoint`, `rolledBack`, the `within` field and its branches; `reset all` and `set constraints` round a step; a conflict a panic in a test | `prelude/kogo/db.go` 27–34, 44–129, 204, 221–223, 234, 252–254 | about 100 |
| `nested(tx)` | `prelude/test.kg`; `prelude/kogo/test/standin.go` 275 | 4 |
| `serve`, `serveEach` and `call` on a `SerializableTx`; the Go names return to `Serve`, `ServeEach` and `Call` | `prelude/test.kg`; `prelude/kogo/test/standin.go`; `prelude/kogo/work/serve.go` 21–27, 51–53 | about 35 |
| `TestOneTransactionCall` | `prelude/kogo/rpc/within_test.go`, the whole file | 336 |
| `TestServeIsTheRunner`, `TestOneTransaction`, `TestServeCost`, and the one-transaction half of `TestPrepareMeetsADatabaseError` | `prelude/kogo/work/serve_test.go` 1–375, 376–400 | about 400 |
| `KOGO_TEST_DB`, and the pool it reads | `prelude/kogo/test/standin.go` 76, 217–222; `test.go`'s `pool = db`; `TestCall`'s savepoint half | about 30 |
| `KOGO_TEST_TIMES_FILE` and `KOGO_TEST_TIMES` | `prelude/kogo/test/test.go`; `cmd/kogo/testdata/work/main.go` | about 18 |
| The savepoint tests, and the by-hand calls | `cmd/kogo/testdata/work/parcels_savepoints_test.kg`, `calls/desk_savepoints_test.kg`, `calls/byhand_test.kg` | 641 |
| This run's measuring: `KOGO_TEST_COPIES=ahead`, the script, the table | `prelude/kogo/test/copies.go` (`ahead`, `end`, two fields); `doc/research/dev-1141-run4-time.sh`, `-table.py` | about 65, and the two files |

Nothing of it is taken out on the branch: the ruling keeps the savepoint way in hand, at 63c7075.

## Not built

- `synchronous_commit` off for the test main's pool (finding 4), the next copy made ahead as a feature (the switch is for measuring), parallel tests.
- A template that the runner makes from a schema or from migrations: the test main names one that exists.
- A sweep that is safe for two machines on one server (finding 9).
- The doc issue's rewrite of the sketch's comments, which still speak of savepoints in places (`prelude/kogo/rpc/rpc.go` 319, 578).

## Size

About 210 lines of code and 140 of tests, against run 3's guess of 70 / 50. The difference is the template's settings (about 30), the sweep and its care for a live copy (about 25), the messages that say what to change (about 20), and the template's check and its making in `mise run testdb`. The runner's copies are `prelude/kogo/test/copies.go`; its tests are `copies_test.go` and `work/sessions_test.kg`. The 33 tests moved with 10 lines more.

## How each figure was measured

- This VM: 8 arm64 cores, Postgres 18.7, `shared_buffers` 128 MB, `fsync` and `synchronous_commit` on, other worktrees' and cusoon2's stacks on the same server. The template `kogo_test_1141_template` is 8.7 MB (8,862 kB).
- `doc/research/dev-1141-run4-time.sh` runs `kogo test` on each file three times each way. `KOGO_TEST_TIMES_FILE` has the runner write each test's time, from before its copy to after its drop, with the copy (and its settings), the first connection (`Ping`) and the drop (the pool's close and `drop database`) apart. `doc/research/dev-1141-run4-table.py` takes the medians. The whole command is the wall time of `kogo test`, check, emit, `go build` with a warm cache, and the run.
- The mean per test is over the 32 that commit, leaving out `endsASilentCallAtItsLimit`, which waits 300 ms for the handle's limit either way.
- The checkpoint: `pg_stat_checkpointer.num_requested` rose by one for one `drop database`, and by none for a `create database`. Ten copies, then ten drops, timed in psql.
- `synchronous_commit` off: the same script with `PGOPTIONS="-c synchronous_commit=off"`, three runs, written below.
- Databases: `kogo_test_1141` and its template, copies named `kogo_test_1141_template_<pid>_<n>`, and `b1141_*` for the psql timings, all dropped. Nothing touched `cusoon` or `cusoon_b`.

## Every test, both ways

Medians of three runs, ms. "Ahead" is committing with the next copy made while a test runs and the drop made behind it.

| File | Test | Savepoints | Committing | of which copy | first connection | drop | the test itself | Ahead |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| parcels | books the courier once under the row's key, and records the tracking | 6.2 | 150.0 | 15.0 | 3.8 | 124.4 | 6.9 | 31.1 |
| parcels | sends the parcel as it is when the row is served, not as it was que... | 3.9 | 53.7 | 12.5 | 3.9 | 31.1 | 3.9 | 26.8 |
| parcels | takes an express parcel before one queued beside it | 2.1 | 56.4 | 11.8 | 3.8 | 37.1 | 4.3 | 50.4 |
| parcels | fails a parcel the courier refuses with the customer's words, and t... | 1.9 | 65.7 | 11.3 | 3.8 | 45.2 | 4.3 | 30.1 |
| parcels | never reaches the courier for a parcel with no address | 1.0 | 59.6 | 11.4 | 3.9 | 36.8 | 3.4 | 30.1 |
| parcels | backs off a minute, then two, and at its third unanswered call fail... | 3.6 | 64.0 | 11.6 | 4.6 | 29.0 | 18.8 | 52.1 |
| parcels | books at the retry a parcel the courier was too busy for | 2.3 | 63.6 | 11.4 | 4.0 | 32.8 | 6.1 | 44.1 |
| parcels | fails a booking the courier would not take as not made, and alerts ... | 1.3 | 58.7 | 12.7 | 3.7 | 38.8 | 3.5 | 21.2 |
| parcels | fails a booking that never left, with no stand-in at all | 1.3 | 26.7 | 10.9 | 3.8 | 9.4 | 2.5 | 37.9 |
| parcels | fails a row whose prepare panics, with nothing sent | 1.3 | 53.9 | 11.0 | 3.7 | 36.2 | 2.9 | 26.1 |
| parcels | says the booking was made and not recorded when the parcel was with... | 1.6 | 58.5 | 11.5 | 3.7 | 34.5 | 6.2 | 52.5 |
| parcels | ends a call the courier never answers at the handle's limit, after ... | 304.1 | 357.3 | 11.1 | 4.0 | 31.8 | 308.9 | 325.9 |
| parcels | replays a claimed row under its key after the lease, and neither be... | 7.3 | 74.9 | 19.6 | 6.1 | 36.4 | 11.4 | 26.5 |
| parcels | never books a parcel past its not_after | 1.6 | 60.7 | 15.2 | 4.8 | 38.6 | 2.7 | 25.3 |
| parcels | queues a new parcel's dispatch, due at the clock's time | 2.5 | 31.8 | 13.7 | 4.0 | 10.2 | 2.0 | 32.5 |
| parcels | keeps nothing a run wrote before it panicked, marks the parcel fail... | 2.3 | 31.2 | 14.2 | 4.1 | 9.7 | 2.1 | 23.7 |
| parcels | a parcel marked failed is no longer found by next | 0.5 | 0.9 | stays a test |  |  | 0.9 | 2.1 |
| parcels | serves one pallet of each depot in a pass, each seen only from its ... | 7.0 | 32.5 | 12.7 | 3.9 | 11.2 | 4.9 | 29.2 |
| parcels | fails one depot's pallet from inside that depot, and serves the nex... | 3.8 | 28.6 | 12.3 | 3.8 | 9.0 | 3.5 | 26.1 |
| parcels | asks the courier for a price, by hand | 0.5 | 0.4 | stays a test |  |  | 0.4 | 0.8 |
| desk | lists the pallets of the clerk's depot, and no other's | 3.9 | 57.3 | 15.0 | 4.0 | 32.9 | 5.7 | 24.8 |
| desk | answers an unknown parcel, and another depot's, as not there | 1.6 | 26.7 | 11.5 | 4.0 | 8.8 | 2.5 | 28.0 |
| desk | refuses a clerk both of a manager's writes | 1.8 | 27.6 | 11.5 | 3.8 | 8.8 | 3.5 | 27.5 |
| desk | withdraws a parcel, once | 2.2 | 29.3 | 11.8 | 3.8 | 10.1 | 3.1 | 23.7 |
| desk | keeps nothing of a withdrawal it refused | 1.3 | 26.6 | 11.2 | 3.9 | 9.1 | 3.0 | 17.9 |
| desk | lets a manager withdraw what the courier has had for less than half... | 2.3 | 28.0 | 11.6 | 3.7 | 8.6 | 3.0 | 24.2 |
| desk | answers 403 to a call that is not from the desk's page, signed in o... | 1.6 | 26.0 | 11.4 | 3.7 | 8.8 | 1.5 | 20.5 |
| desk | signs a clerk in, whose cookie then passes the gate | 2.4 | 26.7 | 11.0 | 3.6 | 8.6 | 2.6 | 24.1 |
| desk | asks the courier for a parcel's price and keeps it, or keeps nothing | 2.8 | 61.6 | 11.2 | 3.8 | 42.5 | 5.1 | 24.6 |
| desk | recalls a parcel through the courier, for a manager | 1.6 | 51.0 | 13.7 | 3.7 | 27.4 | 3.2 | 40.0 |
| desk | books a failed parcel again: counts the try, calls the courier, rec... | 1.8 | 58.6 | 14.6 | 3.6 | 30.5 | 3.6 | 47.9 |
| desk | keeps the count of a try it then refused, and of one the courier re... | 2.1 | 58.4 | 11.9 | 3.9 | 39.2 | 3.7 | 36.0 |
| desk | keeps a clerk's price on a parcel that a manager then withdraws | 2.9 | 59.7 | 11.2 | 3.6 | 36.3 | 8.2 | 42.9 |
| desk | lets each caller reach what the table says, and no more | 16.6 | 139.5 | 12.7 | 3.8 | 10.2 | 113.2 | 134.2 |
| desk | moves a depot's waiting pallets to another, or says none waits | 1.7 | 28.9 | 12.5 | 3.9 | 10.0 | 3.4 | 11.2 |

| File | Tests | Savepoints | Committing | copy | first connection | drop | the tests themselves | Ahead |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| parcels | 20 | 355.9 | 1329.1 | 229.8 | 73.5 | 602.3 | 399.5 | 894.8 |
| desk | 15 | 46.7 | 705.8 | 182.8 | 56.9 | 291.8 | 165.4 | 527.4 |

| The whole `kogo test` | Savepoints, s | Committing, s | Ahead, s | each run, savepoints / committing / ahead |
| --- | ---: | ---: | ---: | --- |
| parcels | 0.86 | 1.86 | 1.56 | 1.03, 0.86, 0.85 / 1.99, 1.86, 1.66 / 1.49, 1.56, 1.75 |
| desk | 0.57 | 1.25 | 1.05 | 0.57, 0.57, 0.53 / 1.25, 1.19, 1.34 / 1.05, 1.02, 1.15 |

### With `synchronous_commit` off on the tests' connections

| File | Tests | Savepoints | Committing | copy | first connection | drop | the tests themselves | Ahead |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| parcels | 20 | 359.6 | 1174.7 | 214.5 | 66.4 | 537.0 | 358.0 | 886.8 |
| desk | 15 | 46.7 | 616.9 | 190.9 | 54.7 | 320.0 | 54.6 | 392.5 |

| The whole `kogo test` | Savepoints, s | Committing, s | Ahead, s | each run, savepoints / committing / ahead |
| --- | ---: | ---: | ---: | --- |
| parcels | 0.83 | 1.66 | 1.43 | 0.86, 0.83, 0.83 / 1.66, 1.81, 1.55 / 1.53, 1.42, 1.43 |
| desk | 0.51 | 1.11 | 0.95 | 0.51, 0.51, 0.51 / 1.11, 1.24, 1.11 / 0.94, 0.96, 0.95 |
