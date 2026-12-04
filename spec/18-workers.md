# Kogo v0 specification: workers

## 18. Workers

A worker does what cannot be done in a request: work that is due
later, or on a schedule, or that touches another service and must
outlast a failure. A queue is declared beside its functions, as a
`job` or an `effect`, and a `work` list names the queues a worker
serves and the fun that is told when a row fails for good. The
runner, Go of the prelude's (`prelude/kogo/work`), calls each fun in
turn; nothing in Kogo calls the runner, but a test (16.6).

- A **job** is database work in one transaction. It may look things
  up outside, and it causes an outside write only by inserting a row
  that an effect serves. It acts on nothing (7.1).
- An **effect** is one outside write for one row of its table, in
  three steps: `prepare` in a transaction, `act` with none open, and
  `record` in a second. `act` is the only place a worker acts. A row
  that owes more than one write takes the steps once for each (18.3).

```kotlin
work depot alertedBy tellTheDesk {
    queueParcel
    bookCourier
}

job queueParcel {
    next    nextNewParcel      // fun nextNewParcel(tx: Tx, env: Env): NewParcel?
    run     queueDispatch      // fun queueDispatch(tx: Tx, env: Env, parcel: NewParcel)
    failed  parcelFailed       // fun parcelFailed(tx: Tx, env: Env, parcel: NewParcel, why: String)
}

effect bookCourier on parcel_dispatch {
    soonest   express_since
    attempts  3
    prepare   prepareBooking   // fun prepareBooking(tx: Tx, env: Env, row: Dispatch): Either<String, Label>
    act       book             // action fun book(env: Env, key: EffectKey, label: Label): Act<String>
    record    recordBooking    // fun recordBooking(tx: Tx, env: Env, row: Dispatch, tracking: String): Either<String, Unit>
    failed    bookingFailed    // fun bookingFailed(tx: Tx, env: Env, row: Dispatch, why: Failure)
    recovery  bookingRecovery  // fun bookingRecovery(tx: Tx, env: Env, row: Dispatch, why: Failure): String?
}
```

`examples/34_work.kg` is the whole program; `prelude/work.kg` holds
`kogo.work`'s names. What each queue reads, writes, locks, asks and
acts on is printed into a file that is checked in (15.8).

### 18.1 The forms

- `job name { parts }`, `effect name on table { parts }` and `work
  name alertedBy alert { queues }` are top-level declarations. `job`,
  `effect`, `work`, `alertedBy` and each part's word are names like any
  other elsewhere.
- A job's and an effect's parts are not a list: each is a word and
  what it names, one a line, with no commas. They stand in the order
  they run, and any other is a compile error, `part-order`:
  - a job: `over`, `enter`, `next`, `run`, `failed`, `recovery`;
  - an effect: `over`, `enter`, `soonest`, `attempts`, `prepare`,
    `act`, `record`, `failed`, `recovery`.
- A job states `next`, `run` and `failed`; an effect states
  `attempts`, `prepare`, `act` and `record`. `over` and `enter` are
  stated both or neither. The rest are optional. A part missing, stated
  twice or not of its form is a compile error, `queue-part`.
- `attempts` is a whole number of 1 or more, or the word `unlimited`,
  and has no default: `attempts 0` is a syntax error.
- `soonest` names a column of the effect's table, a `timestamptz`
  (`soonest`).
- Every other part names one top-level fun in scope by its own name, as
  an `api` list does (15.1). A fun that carries a marker (section 11)
  is used where a queue names it: the queue's file opts in to it
  (`opt-in`).
- A work list's queues are a list, whose entries are separated as an
  `api` list's are (15.1). It names each queue by its name alone, so a
  list may name a queue of another package without an import. A queue's
  name is unique across the program; a queue stands in one work list,
  and a table under one effect (`duplicate`). A name that is no queue
  is `work`.
- Every queue stands in some work list, or it is a compile error,
  `unserved`: a declared queue is served.
- A work list names its alert after `alertedBy`, with no default
  (`alert`): a worker with none would fail rows in silence, and an
  application that wants silence names a fun that does nothing.
- The funs of one queue take one environment type, and so do a work
  list's queues and its alert (`step`, `work`). That environment holds
  exactly one property of type `Clock`, which the runner reads the time
  from; none, or two, is a compile error, `clock`.
- A queue's name is a value of type `Queue<E>` of its environment, which
  a test hands to `serve` (16.6). No `val` of its package has its name.

### 18.2 The roles

Each part's fun takes, first, its transaction where it runs in one,
then the environment, then what the table says, and gives what it
says. A fun of another shape is a compile error, `step`, that says
which.

| Part | Form | Runs in | After the environment it takes | Gives |
| --- | --- | --- | --- | --- |
| `over` | `job`, `effect` | a `Tx`, nothing entered | | `List<V>`, the values to serve in turn |
| `enter` | `job`, `effect` | a `Tx` | a value of `over`, `V` | |
| `next` | `job` | a `Tx` or a `SerializableTx` | | the row, `Row?` |
| `run` | `job` | that transaction | the row | |
| `failed` | `job` | a transaction of its own | the row; why its run panicked, a `String` | |
| `recovery` | `job` | `failed`'s transaction | the row; why, a `String` | words, `String?` |
| `prepare` | `effect` | a `Tx` | the row | `Either<String, P>`: a refusal, or what `act` takes |
| `act` | `effect` | nothing (an `action fun`) | the `EffectKey`; what `prepare` gave | `Act<R>` |
| `record` | `effect` | a `Tx` | the row; the result `R` | `Either<String, Unit>` |
| `failed` | `effect` | the `Tx` that fails the row | the row; why, a `Failure` | |
| `recovery` | `effect` | that `Tx` | the row; why, a `Failure` | words, `String?` |
| alert | `work` | nothing (a `fun` or an `action fun`) | the `Alert` | `Either<E, Unit>` |

- A job's transactions are what its `next` takes: a job whose `next`
  takes a `SerializableTx` runs each of its transactions, `failed`'s
  too, at SERIALIZABLE, and its other funs may take either; one whose
  `next` takes a `Tx` runs at READ COMMITTED, and a fun of it that takes
  a `SerializableTx` is a compile error, `tx-kind`. An effect's steps
  take a `Tx` (`tx-kind`): its claim and its two transactions run at
  READ COMMITTED, so each read writes its lock in its statement.
- The steps of one queue take one row type. A job's row is what `next`
  gives. An effect's row is a data class the application declares,
  whose properties are plain columns of the effect's table, by name in
  snake case (10.3): the compiler builds `select <columns> from
  <table>`, Postgres checks it, and the runner adds `where id = $1 for
  update`. A row of another type, or a property that is no column, is
  a compile error, `effect-row`.
- What outlives a transaction holds none (15.7), `holds-tx`: a job's
  row, which goes from `next`'s transaction to `failed`'s, and what
  `prepare` gives, which `act` takes once `prepare`'s transaction has
  committed.
- `act` reaches no database: it takes no transaction (7.1), and its
  environment holds no `Db`, in a property or in a value it holds
  (`act-db`). So `prepare` and `record` are an effect's only writes
  there.

### 18.3 What `act` answers, and what the runner does

`act` answers what became of the write, as an `Act<R>`:

- `Act.Success(result)`: the write was made;
- `Act.More(result)`: the write was made, and the row owes another;
- `Act.Declined(why, detail)`: the service said no, and that is the
  customer's business: `why` is the words the customer is shown,
  `detail` what ops read, as the service's own codes;
- `Act.NotMade(why)`: not made, and the same request would end the
  same way;
- `Act.NotYet(why)`: not made this time, since the service never got
  to answer;
- `Act.Unknown(why)`: it may have been made.

The runner fixes what it does with each, and the words say nothing
of it:

| `act` answers | What the runner does | Why handed to `failed` | `Outcome` |
| --- | --- | --- | --- |
| `Success`, and `record` gives `Right` | records the row done | | `Done` |
| `More`, and `record` gives `Right` | clears the claim and the attempts: the row is due at once | | `More` |
| `Success` or `More`, and `record` gives a `Left` or panics | fails the row, alerts | `Failure.Unrecorded` | `Unrecorded` |
| `Declined` | fails the row, tells nobody | `Failure.Declined` | `Declined` |
| `NotMade`, on no replay | fails the row, alerts | `Failure.NotMade` | `NotMade` |
| `NotYet` or `Unknown`, or a replay's `NotMade`, below `attempts` | backs the row off, to offer it again | | `Retry` |
| `NotYet` or `Unknown`, or a replay's `NotMade`, at `attempts` | fails the row, alerts | `Failure.Exhausted` | `Exhausted` |
| nothing: a bounded queue's replay is claimed again past `attempts` plus one (18.4) | fails the row, alerts | `Failure.Exhausted` | `Exhausted` |

`attempts` bounds `NotYet`, `Unknown` and a replay's `NotMade` alike:
one count, of the times the runner offers the row. `prepare`'s `Left`
fails the row as `Failure.Declined` and its panic as
`Failure.NotMade`; a panic in `act` is taken for `Act.Unknown`, since the write may have been made. On a
replay (18.4, the lease) `prepare`'s `Left` or panic fails the row as
`Failure.Exhausted` and alerts, with the outcome `Exhausted`: the
abandoned claim's `act` may have made the write, and what `prepare`
says now says nothing of it. Its `why` is `an abandoned claim's
replay: prepare refused: <the Left>`, or `... prepare panicked:
<the panic>`. On a replay `act`'s `NotMade` is taken for `Unknown`,
with the `why` `an abandoned claim's replay: act not made: <its why>`,
since the abandoned claim's request may have been taken. The rule
lasts that one attempt. Where the replay is the row's last attempt
under `attempts`, the row fails as `Failure.Exhausted` and alerts at
once, never as not made. With attempts left, the row backs off and is
offered again under the same key, and the service's answer to the
first request settles it; that offer is no replay, so a `NotMade` there
fails the row as `Failure.NotMade`. Its price: a replay the service
truly refused takes one more offer, or ends `Exhausted` with an alert.

A panic of `prepare` or `record` is the step's own, in its savepoint.
A failure that ends the connection is no step's panic, and a failure
of the step's transaction outside the savepoint ends as the step's
panic does, in a fresh transaction (18.4, the database's failure).

A row that owes two writes makes one at each `act`, which `prepare`
tells which: what the first gave is on the row, committed, before the
second is made, so a death between them loses nothing. `attempts`, and
what 18.4 bounds by it, counts each write's offers apart. The row's
key is one, so at most one of its writes sends it. Nothing bounds
`More` itself: where `act` answers it every time, the row is offered
again without end and with no pause, and the rows after it in its queue
are not served, which the effect's own tests are to catch.

A failed row's `last_error`, and the alert's cause where there is an
alert, is the failure's `why`, except for `Act.Declined`, whose
`detail` it is: the customer's words are not what ops read. `failed`
and `recovery` are handed `Failure.Declined(why, detail)`, with both.
Where `prepare`'s `Left` declined, `detail` is null and `last_error`
holds its words. What the runner stores in `last_error`, a row's that
backs off too, holds U+FFFD for each byte Postgres will not store: one
that is no UTF-8, and U+0000.

### 18.4 The runner's rules

- **Owed.** An effect's row is owed while `done_at` is null, `failed`
  is false and `not_after` is null or later than now, once its
  `next_attempt_at` has come. A job's row is whatever its `next`
  claims.
- **The order.** The oldest `next_attempt_at` first; with `soonest`,
  rows with a time in that column first, the soonest first, and those
  with none last. Rows due at one instant go by `id`.
- **The time** is the environment's one `Clock` (18.1). The runner's
  SQL takes it as a parameter and never says `now()`.
- **Over, then enter.** For a queue that states them, the runner asks
  `over` in a transaction with nothing entered, then serves one row a
  value in a pass, entering the value at the start of each transaction
  of the row: before `next` and `run`, before `prepare` and before
  `record`, and before `failed` and `recovery`. What `enter` sets ends
  with its transaction. Nothing holds `over` to a table with no
  row-level security: one that reads a table under a policy sees no
  rows, and its queue is never served.
- **An attempt** is counted at each claim of a row, before `prepare`,
  a replay's too. So a worker that dies after `act` calls it again
  when the lease ends, under the same key, and a refused `prepare`
  uses an attempt with no call. A bounded queue's row is claimed at
  most `attempts` plus one times: a replay claimed past that, its own
  claim abandoned too, fails as `Failure.Exhausted` and alerts before
  `prepare`, with the `why` `an abandoned claim's replay was abandoned
  too: act may have been called at each`. So at `attempts 1` a row is
  replayed once and never twice, and `act` is called at most twice,
  the last within 20 hours of the first claim. Above 1 it caps the
  calls of `act` at `attempts` plus one, and not the hours, since a
  back-off clears `claimed_at` (18.7). Its price: a worker that dies
  twice on one row for unrelated reasons hands that row to a person,
  and a death before the request left counts as one. An `unlimited`
  queue's row is replayed at each death.
- **The back-off** after `NotYet`, `Unknown` or a replay's `NotMade`
  is 1, 2, 4 and 8 minutes, then every 10.
- **The key.** The runner makes each row's `EffectKey`,
  `<table>-<id>`: the table's name without its schema, and the row's
  id as Postgres writes it as text. A row has one key, the same at
  every call of `act`, a replay's included. No program reads its
  text: `Http.performOnce` sends it.
- **The lease.** A claimed row is taken for abandoned 2 minutes after
  its claim and offered again under its key; one claimed more than 20
  hours ago is left parked. A replay is a row claimed before and never
  recorded: `claimed_at` is not null as the claim reads it. A reset
  clears `claimed_at`, so a row ops have reset is a first attempt. A
  handle's own timeout is shorter than the lease, which `main` sets,
  so a row is not taken for abandoned while its call is still out.
- **One worker a queue.** Each queue is served in a loop of its own,
  which holds a session lock keyed by the queue's name alone, `kogo.work
  <queue>`, that a second runner waits on. So two applications that
  share a database and name a queue alike serve it one runner at a
  time. Postgres releases the lock when its session ends, as at a
  restart, so before each pass the loop asks whether that session
  still lives, and takes the lock again when it does not, serving
  nothing of its queue until it holds it: a queue has one worker
  across a restart too, to within the pass in flight when the session
  ended. `record`'s transaction writes only a row still held by the
  claim it served; one that another claim took or that went while
  `act` was out is logged and alerts nobody.
- **A `Left` or a panic undoes its step's writes.** `prepare` and
  `record`, and an effect's `failed` and `recovery`, each run in a
  savepoint, which a `Left` or a panic rolls back before the runner
  marks the row. Where an effect's `failed` or `recovery` panics, the
  row is failed all the same, and the alert says so, a decline's too.
- **A job's row that fails.** Where `run` panics, its transaction is
  rolled back, and `failed` and `recovery` run in a fresh one, which
  commits; then the runner alerts. A queue's loop waits after a job's
  row fails, as it does when idle, so a `failed` that does not stop
  `next` finding the row does not alert as fast as the loop turns.
  Where `failed` itself panics, the row is still owed: that is logged.
- **The database's failure.** A failure that ends the connection is
  the database's and not the step's: Postgres shutting down or ending
  the session, or a connection lost or not to be had, by the test
  that answers a request 503 (15.5). The pass is `Broken` and logged,
  no `failed` runs, nobody is alerted, and the row is left as it was,
  to be served again. For a job this covers a commit whose answer is
  lost: if the commit landed, the row is no longer what `next` finds.
  An effect's row whose connection ends after `act` is left claimed,
  the abandoned claim of the lease. Any other failure of a
  transaction the runner opens around a step, outside the step's own
  savepoint (its `enter`, the runner's own statements, the commit),
  fails the row in a fresh transaction with the outcome that step's
  panic has: before `act` as `Failure.NotMade`, or on a replay
  `Failure.Exhausted`; after it as `Failure.Unrecorded`, whatever
  `act` answered, which the `why` names; a job's by its `failed`;
  each with its alert. A living runner never leaves a row claimed,
  and never leaves first in line a row it cannot serve, but where
  that fresh transaction fails too: the row is then left as it was,
  and that is logged. A statement that Postgres cancels, at a time
  limit, a lock wait or an admin's word, leaves the connection alive
  and is the step's panic.
- **A step with no row to fail**, an `over`, `enter` or `next` that
  panics, is logged and alerts nobody, and its queue waits 10 seconds
  before its next pass when no other value of its `over` was busy in
  that pass.
- **A conflict.** A deadlock or a serialization failure runs its
  transaction again, without limit; `act` is never run again for one.
- **The alert.** After the commit that failed a row, for any failure
  but a decline, and after a job's `failed` has committed, the runner
  hands the work list's alert an `Alert`: the queue, the effect's table
  and the row's id (null for a job), the row as text, the cause, the
  queue's `recovery` words or null, and for an effect the statement
  that offers the row again, `reset`, which names no time. It is best
  effort: a `Left` or a panic of the alert is logged.
- **A parked row is the application's to find.** A row past its
  `not_after`, and one backing off without limit, stay in their table,
  neither done nor failed, and the runner tells nobody of them.

### 18.5 An effect's table

An effect's table holds the runner's columns, which the checker asks
Postgres for (`effect-table`):

| Column | Type | Null |
| --- | --- | --- |
| `id` | any | no |
| `attempts` | `integer` | no |
| `next_attempt_at` | `timestamptz` | no |
| `claimed_at` | `timestamptz` | yes |
| `last_error` | `text` | yes |
| `failed` | `boolean` | no |
| `done_at` | `timestamptz` | yes |
| `not_after` | `timestamptz` | yes |

A row whose `next_attempt_at` is null would never be due, so the
column is `not null`. What inserts a row sets `next_attempt_at`, and
`not_after` where the write is no use after a time; the runner sets
the rest. The claim needs a partial index on each effect's table,
`where done_at is null`, so that it does not read every done row. A
queue's own columns, as `tracking`, are the application's, written by
`record`.

### 18.6 The checker's codes

`queue-part`, `part-order`, `step`, `tx-kind`, `holds-tx`, `act-db`,
`soonest`, `effect-table`, `effect-row`, `duplicate`, `work`,
`unserved`, `alert`, `clock`, and `opt-in` (section 11); in a test,
`plain-serve` (16.6).

### 18.7 What the runner cannot know

Between `act`'s request and `record`'s commit a row says only that it
is claimed. Where the worker dies there, or the answer is lost, the
service alone knows whether the write was made, and nothing kept in a
database changes that. The runner has one way to learn it: the same
key, sent again, while the service still keeps the key. What that
leaves is listed here, each limit once, with where it was last
weighed. A finding of a review or an attack that restates one is no
finding, unless it shows that the limit's reason no longer holds.

- **Some rows end as "may have been made", for a person to settle.**
  `Failure.Exhausted` with its alert is that end, and no design is
  without it: a service can be out of reach, or in doubt itself, for
  longer than it keeps a key. How many rows reach it is each queue's
  `attempts`. At `attempts 1` every lost answer does, though the key
  would settle most of them: cusoon2's Stripe queues choose that (its
  DEV-714).
- **A replay is one more call, and only the key's answer is
  believed.** `Success` and `Declined` are the service's under the
  key, and stand. A refused `prepare` and `act`'s `NotMade` speak for
  the replay alone, so the row ends as `Exhausted` or is tried again
  (18.3). The price is a replay the service truly refused, told as
  "may have been made": telling the two apart needs the service to
  mark a stored answer, and `act` a word to pass the mark on
  (DEV-1499, DEV-1537).
- **A doubt is remembered only as a held claim.** A back-off clears
  `claimed_at`, so the offer after an `Unknown`, or after a replay
  that backed off, is a first attempt: a refused `prepare` there is a
  quiet `Declined`, and a `NotMade` fails the row as not made, though
  the earlier call may have made the write. A queue with `attempts 1`
  never backs off, and so never reaches it. The mend is a mark on the
  row, a column of every effect's table (DEV-1500; DEV-1537's Ruling
  names the form with no column, for `NotMade` alone).
- **The 20 hours guard an abandoned claim alone, from its newest
  claim.** Two things get past them, and each can make a write twice
  that is recorded once, with no alert.
  - *A worker that dies again*, in an `unlimited` queue, or above
    `attempts 1`. Each replay starts the 20 hours again, and in an
    `unlimited` queue a row whose serving kills its worker every time
    is called at every lease. A bounded queue's row
    is claimed at most `attempts` plus one times (18.4, DEV-1542), so
    at `attempts 1` its last call is inside 20 hours of its first
    claim; above 1 the calls are capped and the hours are not. The
    mend for both is the column below.
  - *A back-off*, above `attempts 1`. A row backed off is offered at
    any age, under a key the service may have dropped: after a runner
    stopped for a day between two attempts, or, at `attempts
    unlimited`, with the runner up, where the service gives a stored
    500 again until it drops the key. The mend is the time of the
    first request that may be out, kept on the row: the third limit's
    column, which comes before a queue that sends a key takes more
    than one attempt (DEV-1500).
- **A parked row and a lost alert are silent.** A claim older than 20
  hours, and a row past its `not_after`, whether still claimed or
  backed off after an `Unknown`, are neither done nor failed (18.4),
  though the write may have been made: offering the first could write
  twice, and the second is no longer wanted. The alert is sent once.
  The row holds what is known, and the application reports such rows,
  as cusoon2's daily report does for its mail and is to do for its
  Stripe rows (its DEV-1479; DEV-1494, findings 1 and 4; not taken
  there: the runner failing a parked row, whose alert goes the same
  way).
- **A reset is a person's word that nothing is out.** It makes the
  row a first attempt under the same key: while the service keeps the
  key it answers as it first did, a stored error included, and after
  that the call is a new write. The runner cannot know what the
  person looked at (cusoon2's DEV-613; DEV-1494's notes).
- **What a key promises is the service's**: that a repeat is the same
  call, for how long, and what it stores. Stripe keeps a key for at
  least 24 hours, which the lease's 20 stay inside, and gives a stored
  500 again (docs.stripe.com/api/idempotent_requests, read 4 Dec
  2026); SMTP has no key, and a replayed message is sent twice. A
  change of the key's text, as a renamed table or a move from another
  runner, may write the rows in flight again: the migration that
  makes it fails each row claimed and not recorded, as "may have been
  made" (DEV-1494, finding 3). It need not where the service refuses
  a second write whatever key it carries, as a write that spends a
  single-use token is, and `act` answers that refusal `NotMade`: a
  row whose request never left is then made, and one whose write was
  made ends `Exhausted` or `NotMade`, with its alert (18.3). The
  migration's comment says so, and cites the service (DEV-1545).
- **A replay sends what `prepare` gives now, not the first request.**
  The row keeps no copy of that. Where what `prepare` reads has
  changed since the death, the key goes out with another body or to
  another endpoint, the service refuses it, and what the first call
  came to is never learned: the client answers `Unknown`, and the row
  ends as `Exhausted`, or is tried again and refused again. Sending
  the first request again from the row was not taken, since where it
  never left that makes a write no longer wanted, as a charge for an
  invoice paid since (DEV-1494, question 2; DEV-1499). A `prepare`
  that builds its request from the row alone never meets this.
