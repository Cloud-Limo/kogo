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
    act       book             // action fun book(env: Env, label: Label): Act<String>
    record    recordBooking    // fun recordBooking(tx: Tx, env: Env, row: Dispatch, tracking: String): Either<String, Unit>
    failed    bookingFailed    // fun bookingFailed(tx: Tx, env: Env, row: Dispatch, why: Failure)
    recovery  bookingRecovery  // fun bookingRecovery(tx: Tx, env: Env, row: Dispatch, why: Failure): String?
}
```

`examples/34_work.kg` is the whole program; `prelude/work.kg` holds
`kogo.work`'s names. The funs each queue names, and what it reads,
writes, locks, asks and acts on, are printed into a file that is
checked in (15.8).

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
  list may name a queue of another package without an import. It takes
  that package as an import does, so a queue whose package imports the
  list's closes a cycle, `import-cycle` (section 2): give the list a
  package of its own. A queue's name is unique across the program; a
  queue stands in one work list, and a table under one effect
  (`duplicate`). A name that is no queue is `work`.
- Every queue stands in some work list, or it is a compile error,
  `unserved`: a declared queue is served.
- A work list names its alert after `alertedBy`, with no default
  (`alert`): a worker with none would fail rows in silence, and an
  application that wants silence names a fun that does nothing.
- The funs of one queue take one environment type, and so do a work
  list's queues and its alert (`step`, `work`). That environment holds
  exactly one property of type `Clock`, which the runner reads the time
  from; none, or two, is a compile error, `clock`. It holds what an
  operation's may (15.2, `env-holds`).
- A queue's name is a value of type `Queue<E>` of its environment, which
  a test hands to `serve` (16.6). No `val` of its package has its name,
  and a file of another package imports it as it does a `val`, `import
  shop.parcels.bookCourier`, which may take `as` (section 2).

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
| `act` | `effect` | nothing (an `action fun`) | what `prepare` gave | `Act<R>` |
| `record` | `effect` | a `Tx` | the row; the result `R` | `Either<String, Unit>` |
| `failed` | `effect` | the `Tx` that fails the row | the row; why, a `Failure` | |
| `recovery` | `effect` | that `Tx` | the row; why, a `Failure` | words, `String?` |
| alert | `work` | the transaction that fails the row, where it is a `fun` that takes a `Tx`; else nothing (a `fun` or an `action fun`) | the `Alert` | `Either<E, Unit>` |

- A job's transactions are what its `next` takes: a job whose `next`
  takes a `SerializableTx` runs each of its transactions, `failed`'s
  too, at SERIALIZABLE, and its other funs may take either; one whose
  `next` takes a `Tx` runs at READ COMMITTED, and a fun of it that takes
  a `SerializableTx` is a compile error, `tx-kind`. An effect's steps
  take a `Tx` (`tx-kind`): its claim and its two transactions run at
  READ COMMITTED, so each read writes its lock in its statement. A work
  list's alert, which serves both, takes a `Tx` or none (`tx-kind`).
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
- A job's row holds no handle, since the runner writes a row that fails
  as text, and a handle has none (`handle-text`, section 3).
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
| `NotMade` | fails the row, alerts | `Failure.NotMade` | `NotMade` |
| `NotYet` or `Unknown`, below `attempts` | backs the row off, to offer it again | | `Retry` |
| `NotYet` or `Unknown`, at `attempts` | fails the row, alerts | `Failure.Exhausted` | `Exhausted` |
| nothing: the worker died at the row's last attempt (18.4) | fails the row, alerts | `Failure.Exhausted` | `Exhausted` |

`attempts` bounds `NotYet`, `Unknown` and a worker's death alike: one
count, of the times the runner claims the row, and so of the calls of
`act`. `prepare`'s `Left` fails the row as `Failure.Declined` and its
panic as `Failure.NotMade`; a panic in `act` is taken for
`Act.Unknown`, since the write may have been made.

A failure outside a step's savepoint is 18.4's, the database's
failure.

A row that owes two writes makes one at each `act`, which `prepare`
tells which: what the first gave is on the row, committed, before the
second is made, so a death between them loses nothing. The first may
be made more than once, as any write whose answer is lost, and what an
earlier call made is left unused at the service: the form is safe
only where a thing made and not acted on costs nothing (DEV-1566).
`attempts`, and what 18.4 bounds by it, counts each write's offers
apart. Nothing bounds `More` itself: where `act` answers it every time,
the row is offered again without end and with no pause, and the rows
after it in its queue are not served, which the effect's own tests are
to catch.

A failed row's `last_error`, and the alert's cause where there is an
alert, is the failure's `why`, except for `Act.Declined`, whose
`detail` it is: the customer's words are not what ops read. `failed`
and `recovery` are handed `Failure.Declined(why, detail)`, with both.
Where `prepare`'s `Left` declined, `detail` is null and `last_error`
holds its words. What the runner stores in `last_error`, a row's that
backs off too, holds U+FFFD for each byte Postgres will not store: one
that is no UTF-8, and U+0000 (DEV-1563, DEV-1572).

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
  in the one update that also sets `claimed_at`.
  So `act` is called at most `attempts` times for a row, whoever dies,
  and a refused `prepare` uses an attempt with no call. A write that
  `act` makes in one call, which nothing tells the service is a
  repeat, is so made at most once at `attempts 1`, since a lost answer
  or a death then fails the row; above 1, or `unlimited`, it may be
  made again at each further call (18.7).
- **The back-off** after `NotYet` or `Unknown` is 1, 2, 4 and 8
  minutes, then every 10.
- **The lease.** A claimed row is taken for abandoned 2 minutes after
  its claim, and at any time after that: its worker died, and `act` may
  have been called. With an attempt left the row is offered again, and
  `act` is called again. With none it fails as `Failure.Exhausted`,
  with an alert and the `why` `the worker stopped between the claim and
  the record: act may have been called`, and neither `prepare` nor
  `act` is called. The runner ends `act`'s calls out, however many,
  10 seconds before the lease does, so a row is not taken for abandoned
  while its call is still out; a call begun after that is `NotSent`. A
  job's step, `prepare` and `record` have no such time: each call out
  of theirs has its handle's own `Timeout`, which `main` keeps inside
  the time that Postgres lets a transaction idle.
- **One worker a queue.** Each queue is served in a loop of its own,
  which holds a session lock keyed by the queue's name alone, `kogo.work
  <queue>`, that a second runner waits on, with no time limit. So two
  applications that share a database and name a queue alike serve it
  one runner at a time. Postgres releases the lock when its session
  ends, as at a restart, so before each pass the loop asks whether that
  session still lives, and takes the lock again when it does not,
  serving nothing of its queue until it holds it: a queue has one worker
  across a restart too, to within the pass in flight when the session
  ended (DEV-1563, DEV-1566, DEV-1572). A session that gives no answer
  in 5 seconds, as where the network between drops everything and tells
  neither end, is logged and given up, and the lock is taken again in
  the same way: Postgres ends the old session, and so releases its lock,
  about half a minute after it last heard from the runner (DEV-2278).
  `record`'s transaction writes
  only a row still held by the claim it served; one that another claim
  took or that went while `act` was out is logged and alerts nobody.
- **A `Left` or a panic undoes its step's writes.** `prepare` and
  `record`, and an effect's `failed` and `recovery`, each run in a
  savepoint, which a `Left` or a panic rolls back before the runner
  marks the row. Where an effect's `failed` or `recovery` panics, the
  row is failed all the same, and the alert says so, a decline's too.
  One that outlasts a session's time limit ends the transaction, and the
  row is left as it is ("The database's failure").
- **A job's row that fails.** Where `run` panics, its transaction is
  rolled back, and `failed` and `recovery` run in a fresh one, which
  commits. A queue's loop waits after a job's row fails, as it does
  when idle, so a `failed` that does not stop `next` finding the row
  does not alert as fast as the loop turns. Where `failed` itself
  panics, the row is still owed: that is logged. A row with no text, as
  one whose `Char` is half of a surrogate pair, fails as any other, and
  the log and the alert say in its place why it has none (DEV-2261).
- **The database's failure.** A failure that ends the connection is
  the database's and not the step's, but for a session's time limit
  (`idle_in_transaction_session_timeout`, `transaction_timeout`),
  which is the step's, so that a row whose step always runs past it
  does not block its queue in silence: Postgres shutting down or
  ending the session, or a connection lost or not to be had, by the
  test that answers a request 503 (15.5). The pass is `Broken` and
  logged, no `failed` runs, nobody is alerted, and the row is left as
  it was, to be served again (DEV-1563, DEV-1566, DEV-1572). For a job
  this covers a commit whose answer is lost: if the commit landed, the
  row is no longer what `next` finds. An effect's row whose connection
  ends once its claim is committed is left claimed, the abandoned claim
  of the lease. Any other failure of a transaction the runner opens
  around a step, outside the step's own savepoint (its `enter`, the
  runner's own statements, the commit), fails the row in a fresh
  transaction with the outcome that step's panic has: before `act` as
  `Failure.NotMade`, after it as `Failure.Unrecorded`, and a claim
  abandoned at its last attempt as `Failure.Exhausted`, each with its
  alert (DEV-1563, DEV-1572). There `failed` and `recovery` are handed
  the row as it stands once failed, its `failed` true and its
  `claimed_at` null where the data class names them; elsewhere, as it was
  read before, the row its step had (DEV-2255). The fresh transaction is
  the last. Where it fails too, as where a deferred constraint refuses
  at the commit what `failed` wrote, or where the row cannot be read as
  the steps' data class, a `List<String>`'s array holding a NULL, the
  row is left as it is: that is logged and nobody is alerted, as for a
  job's row. So is a row whose `failed`, `recovery` or alert with a `Tx`
  outlasts a session's time limit, which ends the connection of the
  transaction that fails it; where its step had panicked, the fresh one
  is tried first. A row left so before `act` stays first in line, and
  while its fault lasts no row behind it is served, but for those of
  another value of `over`. One left so after `act` stays claimed: `act`
  is called again at each lease's end while `attempts` allows, and then
  the row is first in line in the same way. A row that another worker
  has served since is left as it is as well, and logged. Not taken
  (Greg, 29 Dec 2026): failing the row again without what broke, in up
  to two transactions more (DEV-2464).
- **The start.** `Run` checks its `Db`'s pool before it serves a row,
  and panics on one that Kogo refuses, or that gives no connection
  (15.5). A database that ends later is waited for, as above.
- **A stop.** A runner whose context ends starts no further pass, and
  the pass in flight runs its rows to their record on a context the
  stop does not end, whatever `main` handed over (DEV-1563, DEV-1572).
- **A step with no row to fail**, an `over`, `enter` or `next` that
  panics, is logged and alerts nobody, and its queue waits 10 seconds
  before its next pass when no other value of its `over` was busy in
  that pass.
- **A conflict.** A deadlock or a serialization failure runs its
  transaction again, without limit; `act` is never run again for one.
- **The alert.** For any failure but a decline, the runner hands the
  work list's alert an `Alert`: the queue, the effect's table and the
  row's id (null for a job), the row as text, the cause, the queue's
  `recovery` words or null, and for an effect the statement that offers
  the row again, `reset`, which names no time. It resets only a row that
  is `failed`, so pasted a second time it changes nothing, though the
  row is being served by then (DEV-2278). An alert
  that takes a `Tx` first, `fun note(tx: Tx, env: Env, alert: Alert):
  Either<E, Unit>`, writes a row of the application's in the transaction that
  fails the row, a job's `failed`'s, last and with the queue's value
  entered: the two commit together (DEV-1583). One that takes none is
  called after that commit, and may send at once. A `Left` or a panic
  of either is logged and the row stays failed: the first runs in a
  savepoint, which it rolls back, and where the constraints deferred to
  the commit are checked. One that outlasts a session's time limit
  undoes the failing of its row ("The database's failure").
- **A row nobody is told of is the application's to find.** A row past
  its `not_after`, and one backing off without limit, stay in their
  table, neither done nor failed, and the runner tells nobody of them.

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
column is `not null`. The runner claims, records and fails a row by
its `id`, so a unique index holds `id`, alone and with no `where`, as a
primary key does (`effect-table`, DEV-2255). The runner writes a cause
of any length in `last_error`, so its type is `text` itself, and a
`varchar(n)`, a `char(n)` or a domain is refused (`effect-table`,
DEV-2261). What inserts a row sets `next_attempt_at`, and
`not_after` where the write is no use after a time; the runner sets
the rest. The claim needs a partial index on each effect's table,
`where done_at is null`, so that it does not read every done row. A
queue's own columns, as `tracking`, are the application's, written by
`record`.

### 18.6 The checker's codes

`queue-part`, `part-order`, `step`, `tx-kind`, `holds-tx`, `act-db`,
`soonest`, `effect-table`, `effect-row`, `duplicate`, `work`,
`unserved`, `alert`, `clock`, `env-holds` (15.2), `handle-text`
(section 3), and `opt-in` (section 11); in a test, `plain-serve`
(16.6).

### 18.7 What the runner cannot know

Between `act`'s request and `record`'s commit a row says only that it
is claimed. Where the worker dies there, or the answer is lost, the
service alone knows whether the write was made, and nothing kept in a
database changes that. The runner never asks it, and sends nothing that
would make a second call the same call. What that leaves is listed
here, each limit once, and after it what else was weighed and left.
The runner's rules, 18.3, 18.4 and this section, were reached over
more than ten rounds (`doc/work.md`, "How the runner's rules were
reached"), and each says its reason or the issue that weighed it. A
finding of a review or an attack that would change one of them shows
that a recorded reason no longer holds, or it is no finding.

- **At `attempts 1` a lost answer ends the row as "may have been
  made"**, and so does a worker's death: `Failure.Exhausted`, with an
  alert, `act` called once, though the write may have been made
  (DEV-1566). It is the setting for a write that whoever asked can ask
  for again, as a card saved from a single-use token, which the
  service takes once: what is left behind is a record at the service
  that nothing here names.
- **Above 1 a write may be made twice.** A lost answer or a death is
  followed by another call, and nothing tells the service that it is
  the same write (DEV-1566 counted it; DEV-1558 chose it over keeping
  a key). So `attempts` above 1, or `unlimited`, says that a second
  write costs less than a lost one, as it does for a mail: SMTP knows
  no repeat.
- **A `prepare` that fails after a doubt says "not made".** The doubt is
  not remembered. After a write whose answer was lost, by a death or by
  the service giving no answer, a `prepare` that then panics ends the
  row as `Failure.NotMade`. An application that tells its customer so
  may tell them wrong: a charge confirmed at Stripe and then failed this
  way read "Your card has not been charged". It takes two faults: the
  lost answer, and a `prepare` that panics at a later offer of the row,
  2 minutes after a death or at any back-off after an `Unknown`. The
  alert goes at once, and its reset, where the write is two writes of
  one effect, asks the service by the id and records the one write. An
  application that must not stay wrong sweeps the service's own record,
  as cusoon2's charge does each morning. A `prepare` that refuses, and a
  later `NotMade` of `act`, speak for their own attempt in the same way,
  and a refusal alerts nobody.
  Not taken (Greg, 29 Dec 2026): failing such a row as "may have been
  made" where its count is above zero. It was built in a scratch copy at
  17 code / 49 tests. It cannot tell an attempt that sent nothing from
  one that may have, short of a new column, and it is the guard that
  went in on 3 Dec and came out with the key on 6 Dec. Reopened by: the
  case met in production, or a second effect that meets it (DEV-2464).
- **A write that must be made once, and be known, is two writes of
  one effect.** The first makes a thing the service acts on at most
  once and answers `Act.More` with its id, which `record` keeps on the
  row; the second has that thing acted on, and on any doubt asks the
  service for it by that id (18.3).
- **A row past its `not_after` is silent** (18.4), and so is a row
  whose alert had a fault, which is logged. An alert that takes no `Tx`
  is lost too where the worker dies between the commit and the send, or
  the commit's answer is lost (DEV-1566: 49 rows of 25,428); one that
  takes a `Tx` is not (DEV-1583). The row holds what is known, and an
  application that cares reports such rows. Not taken: a mark on the
  row, a column of every effect's table, where a job has no row of the
  runner's to mark.
- **An alert's row may fail as any row does.** Where a queue of the same
  list carries it, that failure alerts too, by another row that may fail
  the same way: without end, and with no pause (DEV-1583). So the alert
  returns `Right` and writes nothing for a row that is itself an alert,
  which it tells by `alert.queue`, and by reading the row of `alert.id`
  where the queue carries other things; the application's report finds
  the failed row.
- **A reset is a person's word that a second write is safe.** It makes
  the row a first attempt, and the runner cannot know what the person
  looked at.
- **A time limit is the step's, however Postgres enforces it.** A
  statement cancelled (57014), and a session ended by
  `idle_in_transaction_session_timeout` or `transaction_timeout`, each
  fail the row with its step's outcome and its alert (18.3, 18.4): a
  job's, and an effect's in `prepare` as not made or in `record` as
  `Unrecorded`, whatever `act` answered, its cause naming the answer
  (DEV-1563, DEV-1566). The transaction that fails a row has no such
  rule: a session's limit that `failed`, `recovery` or an alert with a
  `Tx` outlasts there leaves the row as it is, with a line in the log
  (18.4, DEV-2464). The runner's own update that fails a row waits on no
  row that its foreign keys name: it is the one update of the row in its
  transaction, where Postgres would check the keys again at a second
  (DEV-2255). A `failed` that updates the row again may wait so. A job's
  `failed` that outlasts the limit leaves the row owed, as its panic
  does (18.4): the runner has no column there to mark. Not taken:
  leaving a cancelled row owed, which lets one whose statement always
  runs past the limit block its queue in silence; the session's limits
  as the connection ending, which serves the row every 10 seconds for
  ever with no alert (Greg, 5 Dec 2026); running `record`'s transaction
  again, a loop in the runner for a case that needs the database to stop
  a short transaction.
- **Nothing stops a row whose connection ends at every serving.** A
  statement of a job's `run`, or of an effect's `prepare`, that ends its
  own backend each time it runs leaves the row first in line: the claim
  is rolled back with its count, and a job has none. It is served every
  10 seconds, or at each pass while another value of its `over` is busy,
  an error logged at each pass and nobody alerted. After `act` the row
  is left claimed, and the lease and a bounded `attempts` end it. No
  counter or column was added for it (Greg, 5 Dec 2026, DEV-1572). Not
  taken: an alert after some number of broken passes, kept in the
  runner's memory, about 15 / 20.

**Found and mended.** The read of the runtime (DEV-1563) and the stress
run (DEV-1566) found the rest, and each is now a rule that names its
key: words Postgres will not store (18.3); a job's row failed when its
connection ends, a made write made again when its record cannot commit,
and a row that blocked its queue (18.4, "The database's failure"); the
lock lost with its session, and a wait for it logged as an error (18.4,
"One worker a queue"); a row in flight at a stop (18.4, "A stop"); a
handle in a template (`handle-text`, section 3, DEV-1573). Not taken for
the lock: a sentence that it lasts only until its session ends, which
weakens the promise where it is needed (Greg, 5 Dec 2026). Two lines
that differed from the Go were put right (DEV-1563, DEV-1574): 15.5's
table, where a key given twice is read and the last counts (DEV-850),
and `prelude/kogo.kg`, where a `Decimal` has no `<`.

The stress run's harness stays on its branch, `stress-dev-1566`, and
a research run runs it again before launch and after a change to the
runner. Not taken: a standing check in CI, since its short form finds
only a gross fault, and DEV-1566's first fault first showed in its
56th round.
