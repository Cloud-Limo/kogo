# Roadmap: cusoon2 onto Kogo, then operator money

Agreed with Greg on 19 Nov 2026, from three research runs: DEV-928 (what
Kogo lacks, ops site first), DEV-929 and DEV-938 (the test form) and
DEV-930 (moving piece by piece, restated on 26 Nov 2026 for dev and
CI only, DEV-1252). Every size is an estimate in code /
test lines, from counting the Kotlin a piece replaces, from the
designs' own guesses, or, from mail's on, from the checker's list
over a throwaway transcription of the Kotlin (DEV-1355, DEV-1414,
DEV-1415). The ops
site's table marks each piece built, with its PR, or not; Linear holds
the state of what is not. This file holds the order and the reasons,
and is rewritten when either moves. Last rewritten 7 Dec 2026
(DEV-1543), at the port's code complete (cusoon2 PR 1794, DEV-1480):
what was built since 1 Dec marked, and the order of what is left
taken from Greg's rulings on the Backlog's sort (DEV-1593's `Guide:`
note of 7 Dec 2026). Before that, 1 Dec 2026 (DEV-1425).

## The goal

All of cusoon2's backend in Kogo, served from Go, the Kotlin and the
JVM gone; then the operator money plan (cusoon2's
`doc/plans/operator-money-build.md`, PRs 4 to 15) written in Kogo,
its card money before the release and its other rows as they fit.
The release, `renew` put in front of customers, is aimed at 31 Jan
2027 and held lightly: Greg decides what is in and out by the middle
of January, and what he has not walked through by then is what is cut
(Greg, 7 Dec 2026, DEV-1593). There is no calendar: the order in
section 4 is a sequence, each line starting when the one above allows
("Trying to force dates is pointless"). Work that is on no board yet
is expected before the release, a review of the booking wizard's UI
and browser testing of the whole system among it, and is not fleshed
out until nearer.

## How it moves

- **Two steps per area** (DEV-893, 18 Nov 2026): GraphQL to Kotlin RPC
  in cusoon2, where behaviour may change under the Kotlin's tests;
  then Kotlin RPC to Kogo, where nothing may change and `kogo/run.sh`
  compares every answer and row.
- **Kogo is built by the first port** (DEV-914, 19 Nov 2026, "3a"):
  the ops site's 21 operations end to end (20 when decided; cusoon2
  PR 1523 split `driverJobs` in two), building only what they
  need, then the next area. Not taken: every designed piece first;
  the runner first.
- **Behaviour changes are made in the Kotlin first**, under its tests,
  and the port then matches them exactly, including one a port finds
  it needs (`doc/porting.md`, "Mend the Kotlin first").
- **Where a port leaves the Kotlin** (Greg, 21 Nov 2026): the test is
  whether `kogo/run.sh` can see the change. Where it can (an answer, a
  row, what Postgres is asked or holds), the Kotlin goes first, as
  above: binding the person, the policies, the commands' role and the
  column grants are of this kind. Where it cannot (the form: the
  list's rows, a gate, `call.kg`, a step's signature, where a mark
  sits), the port is written from the design, cusoon2's
  `doc/plans/gates.md`, and the Kotlin is not reshaped first. So
  row-level security's slice 4 changes the statement a gate runs in
  the Kotlin first, and the marks in the port alone; the Kotlin's
  marks stay until it is deleted.
- **The port is kept in step with Kogo the day Kogo changes**, so that
  `kogo/run.sh` keeps comparing against `main`: the list in its new
  form (cusoon2 PR 1529), with a named check (PR 1533) that became the
  Kotlin's whole Origin and CSRF check (DEV-974, PR 1535);
  its operations on `SerializableTx` (PR 1534). The port's rule for a
  transaction's kind: a read with no lock, and whatever calls one,
  takes a `SerializableTx`, as the Kotlin runs it; a one-statement
  write and the list's check stay on a `Tx`.
- **A change to Go cusoon2 has emitted waited for one batch after
  the port was code complete** (Greg, 27 Nov 2026), unless a slice
  needed it or it mended an emit that was wrong. The batch was
  DEV-1568, DEV-1569 and DEV-1570. The rule ended when the emitted
  Go left git (DEV-1588, cusoon2 PR 1840): its ground was the paired
  cusoon2 PR and the re-emit, which no longer exist.
- **Piece by piece in dev and CI, one switch at launch** (DEV-930;
  Greg, 26 Nov 2026): Go serves each ported list beside the JVM, on
  one database, one session table and one config file, in dev, CI and
  agent runs only; Vite sends a moved list to `GO_URL` (DEV-1248).
  `renew` serves nobody until the whole port is done, staging is not
  stood up before then, and the Kotlin changes only as the port needs
  (Greg, 26 Nov 2026: "take the path of least resistance" on what
  guards both serving); then staging and production get the finished
  system once, with no JVM beside it. The session row, cookies and
  config file stay alike by what is there, with no freeze ("this
  looks fine", Greg): `kogo/pins` with `kogo/drift.sh` in CI refuses
  a Kotlin change the port has not followed, `kogo/run.sh` compares
  each cookie's fields and session row, and CI's browser job starts
  both servers on one config file. No per-queue lock is built: it
  needs a JVM daemon and a Go runner on one queue, which nothing
  outside a dev stack on mixed branches gives before launch.
  - *Fallen away*: a list moving in its own release, with nginx's
    route travelling with it and a rollback by deploy (cusoon2 PR
    1646, closed unmerged; DEV-1219 cancelled); a queue moved by a
    two-line commit on a box; the Go unit dark beside the JVM as a
    state of staging; both `check-config`s run on a box.
  - *Kept*: the comparison of every answer and row with the Kotlin,
    and the Kotlin first for a change `kogo/run.sh` can see, while
    the Kotlin stands. The recorded answers before an area's Kotlin
    is deleted (DEV-894) are not built (Greg, 7 Dec 2026; DEV-1454
    cancelled; `decisions.md`): every real test is translated, the
    real-data comparison runs twice, and DEV-1601's count of planted
    bugs the Kogo tests catch is read before the deletion, a low
    count mended by tests.
- **An area's Kotlin goes once its Go has proven itself** (19 Nov
  2026, a): measured where it can be, but mostly time in use, in dev,
  CI and agent runs, two weeks as a guideline that may be one or
  four. No area's Go serves production before its Kotlin goes:
  production gets the finished system. Its Kotlin, pins and dev's
  route to the JVM go in one PR. The daemon's went first, with
  DEV-1480 (cusoon2 PR 1794); the rest goes at once, with DEV-1504.
- **cusoon2's emitted Go left git** (DEV-1588, cusoon2 PR 1840; Greg,
  6 Dec 2026, in the sitting on DEV-1587), after the emitter's batch
  and before the Kotlin's deletion; then one release Greg cuts from
  the Mac, then DEV-1504. Every step that compiles it emits it first,
  CI keeps its emit and sum, and the release builder emits on its own
  Postgres and refuses a sum that differs. It had been committed since
  19 Nov 2026 (a), as jOOQ's code is. Kogo is
  to be public under Apache-2.0, its history kept: it has its `LICENSE` (DEV-941, PR 78)
  and its module is `github.com/Cloud-Limo/kogo` (DEV-942, PR 86),
  which cusoon2 requires (cusoon2 PR 1527). Its runtime is an
  ordinary Go module pinned by commit, and the `kogo` tool is built
  from that same commit by the `tool` line of cusoon2's
  `kogo/go/go.mod`.

## Settled for the ops site (19 Nov 2026)

- **What may happen inside a transaction is Kogo's rule** (Greg,
  DEV-968): an action is never made inside one; a lookup may be asked
  in one, the transaction waiting for it. An operation is one of the
  five kinds in `spec/15-operations.md` 15.1's table (PR 94), which says where it
  may ask outside and where it may change it. Since cusoon2's DEV-991
  the driver's job pages read a place through
  `PlaceModel.compositePlace`, which asks Place Details when the cache
  is cold, and show the stored address (`place.address`) in three
  cases: a parked row, a render that meets not found, and a cold cache
  with Google unreachable or refusing (DEV-1046 to DEV-1049, 21 Nov
  2026). A place with no stored address is filled when read (cusoon2
  DEV-972, PR 1536). The booker's Google operations became
  actions between transactions (cusoon2 PR 1531); under the rule,
  three of them folded back into one transaction (cusoon2 DEV-975,
  PR 1537).
- **`driverJobs` becomes one call per operator** (c): an
  `operatorJobs` operation under `driverJob`'s gate. Not taken: a view
  across tenants; a proof holding a list of operators. The runner's
  `find` keeps its review, which looks back at this: made on 23 Nov
  2026, and the loop over tenants kept ("A worker keeps the loop over
  tenants", `decisions.md`).
- **The lead's calls, Greg not objecting:** `updateJob`'s hours rounded
  in SQL; the 21 operations move to Go together, in dev and CI, once
  all 21 compare clean;
  a PDF compared by its marks (text, positions to 0.01 pt); only Go
  writes log lines (until `kogo.log`, DEV-1422); Go's port has a key
  of its own; the printed table's command is `kogo table` (DEV-1437).

## The test form (DEV-940; Greg, 1 Dec 2026)

A test is a sentence and a body, a declaration of its file since
DEV-1456 (it was a value named in a `tests` list), checked with Kotlin's
assertions from `kogo.test`; a statement Postgres refuses is seen
through `tx.refusal(sql"...")`, and panics stay bugs, never caught. A
test hands the code what it takes: `test "…" { tx, env -> }` gives
code that takes a `Tx` a transaction always rolled back, and **a
queue's test and an operation's test commit**, each on a copy of a
template database (`committing`, then `serve` or `call`), with a
stand-in for an outside service and a fixed clock. `doc/tests.md` is
the design, from the second sitting on DEV-1141. A committing test
measured 52 ms, level with the Kotlin's suite at 500 tests; DEV-1427's
review held `call` against 25 Kotlin tests, with small changes, which
are built with the form. Built in this order: DEV-1430 wrote the
rulings in (PR 258); `committing` (DEV-1431, PR 256) and the stand-in
and the clock (DEV-1432, PR 257); `call` (DEV-1433, PR 260); the test
as a declaration (DEV-1456, PR 266, with cusoon2 PR 1730); `serve`
with the forms (DEV-1436, PR 267); SMTP's stand-in (DEV-1481, PR
274); a test's write answered with its count or its refusal,
`tx.attempt` (DEV-1591, PR 306). The refusals buried in application
code and the panics tests expect, three and two, are decided file by
file as cusoon2's tests are translated (`decisions.md`).

## The work, in order

### 1. The ops site from Go (about 2,000 / 1,900 Kogo, 1,500 / 800 port)

Built is a merged PR, Kogo's unless it says cusoon2; "no" names the
issue where there is one.

| # | Repo | Piece | Size (estimate) | Built |
| --- | --- | --- | --- | --- |
| 1 | cusoon2 | Kotlin first: the first call makes the session; gates bind the storefront; Origin drops `null` | 60 / 60 | cusoon2 PR 1505, 1524 |
| 1b | cusoon2 | Kotlin first: job pages show the stored address; `operatorJobs` replaces `driverJobs` | ~80 / 80 | cusoon2 PR 1523 |
| 2 | Kogo | The lists in their agreed forms (`gatedBy`, `ungated`, `checkedBy`/`unchecked`) | 250 / 250 | PR 88; `after` out, PR 117 |
| 3 | Kogo | Serve a gated row: check, gate, work | 150 / 150 | PR 91 |
| 4 | Kogo | The Origin and CSRF check (`doc/origin.md`) | 120 / 150 | PR 92 |
| 5 | Kogo | `SerializableTx` beside `Tx` | 70 / 70 | PR 93, 102 |
| 6a | Kogo | The gate design: a gate's answer holds its transaction, the proof's rules (PR 98) out, two refusals (DEV-1040) | -60 / -20 | PR 119 |
| 6b | Kogo | A gate only reads (DEV-977) | (in PR 98's 170 / 150) | PR 96 |
| 7 | Kogo | `action fun` and the `action` binding (`lookup` out, PR 100) | 100 / 100 | PR 90 |
| 8 | Kogo | `Reply` and `Cookie` | 50 / 50 | PR 89 |
| 9 | Kogo | `kogo.http` (DEV-978) | 360 / 250 | PR 97 |
| 10 | Kogo | Compare and shift an `Instant` | 30 / 30 | PR 79 |
| 11 | Kogo | `main`'s prelude: `rpc.Call`, `_op`, settings | 150 / 150 | PR 101, 106 |
| 12 | Kogo | `ByteArray` and `kogo.mail` | 130 / 120 | PR 103 |
| 13a | cusoon2 | Ported as `ungated` rows: the business page's five, me and logout, four logins with a FusionAuth client, the four passkey operations | (in 13l's) | cusoon2 PR 1494, 1544, 1548, 1550 |
| 13b | cusoon2 | Kotlin first: bind the person (DEV-1025) | 15 SQL / 20 / 20, 15 port | cusoon2 PR 1564 |
| 13c | cusoon2 | Kotlin first: row-level security's slice 2, the policies on `supply_agreement`, `invite` and `debt_entry` | 112 SQL / 10 / 140 | cusoon2 PR 1567 |
| 13d | cusoon2 | Kotlin first: slice 3, `business` and `admin_grant`, `create_business`, the commands' role, `person`'s column grants | 60 SQL / 0 / 60, 10 port | cusoon2 PR 1569 |
| 13e | cusoon2 | The ops port's entry and the business page's five to the gate design (DEV-1030) | ~80 added, 75 removed, port | cusoon2 PR 1566 |
| 13f | cusoon2 | Slice 4: the gate asks the database; its statement Kotlin first, the marks in the port alone | -25 / 0, -10 port | cusoon2 PR 1571 |
| 13g | cusoon2 | The passkey rows as a gate that answers facts (`gates.md` section 7), in the ops port's entry | (in 13e's) | cusoon2 PR 1566 |
| 13h | cusoon2 | Kotlin first: a place with no stored address filled when read (DEV-972) | | cusoon2 PR 1536 |
| 13i | Kogo | `Json.strings`; `split`, `padStart`, `toIntOrNull`, `toLongOrNull`; a log line for every failed call | 45 / 65 | PR 120 |
| 13j | cusoon2 | A Google stand-in for the comparison and the port's tests | ~160 / 40 | cusoon2 PR 1572 |
| 13k | cusoon2 | The port of Place Details, the time zone and `compositePlace` | ~230 / 120 | cusoon2 PR 1576, 1580 |
| 13l | cusoon2 | The six job operations: `driverOperators`, `operatorJobs`, `driverJob`, `updateJob` with `settle`, `jobOffer`, `giveJob` | (13a's and 13l's: ~1,600 / 850) | cusoon2 PR 1597, 1600, 1603, 1604, 1605, 1608 |
| 18 | cusoon2 | Kotlin first: ten keys move into `settings`; `deployment.goPort` | ~60 / 50 | cusoon2 PR 1609 |
| 19 | cusoon2 | The ops site's Go `main` | 150 / 80 | cusoon2 PR 1611 |
| 20 | cusoon2 | The ops site on Go in dev, the browser tests and CI | | cusoon2 PR 1649, 1658; the Lima stacks' origin and `GO_URL`, a chore with no PR (DEV-1257) |

Row 20's earlier waits are over: the second stress of the Go `main`
(DEV-1139), the trial of generated worlds (DEV-1162), and the invite's
email queued by the port (DEV-885, cusoon2 PR 1612), so `sendInvite`
compares its `outbound_message` rows like any other. So are its later
ones, by 26 Nov 2026: DEV-1055's lines in the Go unit (DEV-1218,
cusoon2 PR 1638), the mends DEV-1208, DEV-1211 and DEV-1225, and the
lead's reading of the entries DEV-1198 marked wrong value or outage.
Its route on a box (DEV-1219) went with the ruling of that day, and
Greg answered that the row is now the ops site on Go in dev and CI
("yes", 26 Nov 2026): it is built.

Beside 13b to 13l, as tests in the Kotlin: the probes of each second id
and admin-only field, the storefront's (DEV-1031, cusoon2 PR 1563)
and then the ops site's (DEV-1038, 0 / 40).

Beside it, DEV-930's pieces (about 290 / 220 as it sized them): in
dev and CI, Go started beside the JVM and Vite's second target,
built with row 20, and the port key, with row 18; for the finished
system, the release carrying Go (DEV-1217, cusoon2 PR 1636), its
unit, health probe and migrations from Go's `migrate` (DEV-1218),
built.

### 2. The rest of cusoon2

Google's size was measured by an exploration of cusoon2's Kotlin
(DEV-1049, 21 Nov 2026), and the booker's by slicing it (DEV-1146, 23
Nov 2026); mail's, the PDFs', the queues' and Stripe's by the
checker's lists (DEV-1355; DEV-1414 and DEV-1415, 1 Dec 2026); the
rest are estimates. Every row is built but the tests' translation,
the last port. **The run sheet is removed, not ported** (Greg, 1
Dec 2026: no longer used; cusoon2's DEV-1419, PR 1724, took its queue,
PDF, email and table out of the Kotlin and the port): mail's slice 4 is
the four invoice emails alone, the PDFs lose its layout, the
Kotlin's queues are fifteen, and no checksum or `pgcrypto` is
ported. The port serves eleven: DEV-1463's clean draft made the five
booking notices one queue, `bookingNotice`, and the eleven are what
`kogo/table.txt` on `renew` prints.

| Area | Size |
| --- | --- |
| The `commands` list (DEV-1372, PR 235) and the nine `--op` commands, all merged, the last two by DEV-1401 (cusoon2 PR 1725); `mail-test` merged, DEV-1512 (cusoon2 PR 1774) | 350 / 180 |
| The forms `job`, `effect` and `work`, the runner and `serve`: the runner merged, DEV-1435 (PR 262), the forms and `serve` merged, DEV-1436 (PR 267) (`spec/18-workers.md`); the runner's round after them, DEV-1558 (PR 302, cusoon2 PR 1795) and DEV-1574 (PR 304), merged | about 1,050 / 960 (DEV-1141's sketch) |
| Mail: templates, outbox, bounces | 805 + 20 Go / 340 in the port, mail's slices 1 to 5 by DEV-1355's count, which held the run sheet's email, removed since (DEV-1419); all seven steps merged (the table below); its prelude is built (DEV-1357, DEV-1356, DEV-1358) and the SMTP binding (DEV-1439, PR 261), but for `uppercase`, which mail does not call, and `String.replace(oldValue, newValue)`, with DEV-1354; `subjectOf` became a column (DEV-1426) |
| The PDFs: the invoice alone, over our own writer in Go | about 505 code, `markup.kt` 55, the invoice's layout 285, its payload 165 (DEV-1414), with a comparison harness of about 200 tests; built ahead: an application's extensions (DEV-1413, PR 251), the writer (cusoon2's DEV-1416, PR 1721), the names (DEV-1418, PR 252); its four slices merged: the markup compared by its marks (DEV-1464, cusoon2 PR 1736), the layout (DEV-1465, PR 1742), the payload (DEV-1466, PR 1749), the PDF drawn from Go (DEV-1467, PR 1760) |
| The daemon's queues, eleven, all merged, written clean from DEV-1463's draft and not compared with the Kotlin's (Greg, 2 Dec 2026; `decisions.md`): no side-by-side run, no concurrency test against the Kotlin and no Kotlin-first slice. The Kotlin is where each queue's rules are read, each kept under a test or dropped by name, and each slice translates its queue's tests. Stripe's client and its two queues fold in here. Eight slices in cusoon2, in the order they ran: the frame with `frequently` and `platformDaily` (DEV-1474, cusoon2 PR 1737); `runBatchJob` and `sendPaymentInvite` (DEV-1476, PR 1741); `bookingNotice` (DEV-1475, PR 1748); the sender (DEV-1457, PR 1752); `tenantDaily` with the outbox's report (DEV-1477, PR 1761); Stripe's client and `saveCard` (DEV-1478, PR 1778); the charge and the invoice mails (DEV-1479, PR 1783); the Kotlin's daemon gone (DEV-1480, PR 1794), the port's code complete. In Kogo, before the slice that needed each: the SMTP stand-in (DEV-1481, PR 274), the keyed call (DEV-1482, PR 273), `Act.Declined`'s detail (DEV-1483, PR 279), `soonest` in the table (DEV-1484, PR 278). The daemon's tests the Kotlin lacked: DEV-1491 (cusoon2 PR 1775) | about 715 Kogo + 45 Go / 1,110 (DEV-1463) |
| Google's client (legacy endpoints) through `kogo.http`, with 70 / 80 in the prelude; 13k's 230 / 120 is built, in table 1, and Directions and Autocomplete beside the booker's slices 9 and 13, merged | about 370 / 180 |
| The booker's 72 operations, all in Kotlin RPC since GraphQL left cusoon2 (DEV-893's first step, cusoon2 PR 1557), in 17 slices; its one paged list, `bookings`, seeks with a row comparison that passes `kogo check` as written (DEV-1146, "The paged list: facts") | about 3,930 / 2,860, with 225 / 295 in the prelude as DEV-1146 counted it, of which G2's 110 / 150 fell to Postgres's `pickup()` (DEV-1178); all merged |
| Translating cusoon2's tests into the test form, area by area, one open at a time: merged, the storefront's bookings (DEV-1440, cusoon2 PR 1729, and DEV-1455, PR 1733), the ops site (DEV-1441, PR 1740), auth and session (DEV-1442, PR 1772), the storefront's profile and access (DEV-1443, PR 1784), the pricing (DEV-1444, PR 1793); in review, the schema and row security (DEV-1445, PR 1799); not built, places and journeys (DEV-1446), invoices and payments (DEV-1447), the daemon's and mail's (DEV-1448) | about 10,200 Kogo lines (Greg, 2 Dec 2026, DEV-1438: every test is translated unless it is spurious); a translated test is 0.62 of its Kotlin; left, about 5,400, by DEV-1593's count of the three areas' 8,800 Kotlin lines at 0.62 |

#### The order (Greg, 24 Nov 2026)

All but the tests' translation is merged; what is left is section 4.
Three rules, each against a kind of rework:

1. **One booker slice is open in cusoon2 at a time**, with at most one
   piece beside it that touches other files (the pricing, Google's
   client, Stripe's client). Every port PR shares `schema.kg`,
   `kogo/pins` and the comparison's Go, and one that falls behind
   `renew` costs a Fix round.
2. **A Kotlin-first change that alters the wire lands before the first
   slice that meets it.** A small one goes into its slice's own PR.
3. **Kogo's own work lands ahead of the slice that needs it.** The
   clerk merges it, so it runs beside cusoon2's.

In cusoon2, in this order:

1. DEV-1213: the port reads a booking's price as its two columns,
   which releases Kogo's DEV-1208.
2. Slice 1 (DEV-1214), with the unknown storefront's 403 Kotlin first
   in the same PR.
3. Slices 2, 3 and 4.
4. Slices 5 to 8, with the pricing (slice 10) beside them.
5. Kotlin first, one PR with the frontend: a time on the wire as a
   `LocalDate` and a `LocalTime` (Kogo's DEV-1302), so the reader's
   own 400 covers one that does not read; `bookingStatus`'s 500; and
   the Kotlin's `bookingTime` onto `pickup()`, which ends the port's
   deviation from DEV-1178. It lands before slice 9, the first to
   read a time from a caller.
6. Slice 9, with Google's Directions and Autocomplete beside it.
7. Slices 11 to 14.
8. Slices 15 and 16, then slice 17 with Stripe's one plain call.
9. Mail's slices in order, as below, with the commands beside them
   as the one piece that touches other files: the `commands` list
   built in Kogo first (DEV-1372), then the nine commands ported in
   cusoon2.
10. Mail's bounce webhook (slice 5); then the PDFs' four slices;
   then the queues' eight slices, each after the Kogo piece it
   waited on, the last of them the Kotlin's daemon's deletion
   (DEV-1480, 6 Dec 2026), which made the port code complete. The
   tests' translation started after `call` (DEV-1433), beside these,
   and goes on (section 4).

The slices are DEV-1146's, with its later answers applied. Sizes are
Kogo code / tests; slice 1's code is measured, the rest are the
Kotlin's lines at 0.85. The slices' 3,820 / 2,860 and about 110 lines
of row types in `schema.kg` make the area's total.

| # | Slice | Operations | Size | Waits on |
| --- | --- | --- | --- | --- |
| 1 | Mount the storefront's list, with its `admin` gate and the drivers page | `drivers`, `upsertDriver` | 115 / 150 | Kotlin first in its PR: the unknown storefront and a missing header become the list's check's 403 |
| 2 | What a page asks first: the `anyone`, `maybe` and `customer` gates, and `booker` | `booker`, `logout`, `showTestModeBand`, `googleMapsBrowserKey`, `branding`, `stripeConfig`, `areas`, `defaultArea`, `airportAirlines`, `commonPlaces`, `placeNicknames`, `bookerByNewBookerSecret`, `dismissNamePrompt` | 260 / 150 | 1 |
| 3 | The places an admin and a customer keep | `place`, `journey`, `updateJourney`, `upsertPlaceNickname`, `deletePlaceNickname`, `upsertCommonPlace`, `deleteCommonPlace` | 200 / 130 | 2 |
| 4 | The `viewer` gate and the steps to a booking | `resendBookingEmail`, `pastPassengers` | 150 / 120 | 2 |
| 5 | The booking page's read | `booking` | 430 / 180 | 4 |
| 6 | The booking's one-field writes | `cancelBooking`, `uncancelBooking`, `setBookingsHidden`, `setBookingPromotion`, `setBookingNotes`, `setBookingDriver`, `setBookingBooker`, `bookingDriverUpdate` | 135 / 200 | 5 |
| 7 | The invoices | `invoice`, `invoiceByNumber`, `recordInvoicePayment`, `voidInvoice`, `resendInvoice`, `resendInvoiceStatus`, `createStripeCharge`, `stripeCharge`, `invoiceBookings` | 260 / 220 | 5 |
| 8 | The cards and the payment link | `stripeCards`, `stripeCard`, `createStripeCard`, `bookingPaymentLink`, `useBookingPaymentLink` | 110 / 90 | 4 |
| 9 | The lists | `bookings`, `bookingsSummary`, `bookers` | 200 / 160 | 5; the time on the wire as a `LocalDate` and a `LocalTime` |
| 10 | The pricing, as functions compared by generated cases | none | 330 / 150 | `kogo.math` |
| 11 | The wizard's quotes | `charges`, `discountedTotal`, `loyaltyProgramDiscount` | 295 / 200 | 5, 10; the time on the wire as a `LocalDate` and a `LocalTime` |
| 12 | The price and the payment details | `setBookingPrice`, under `admin` (cusoon2's DEV-1298), `setPaymentDetails` | 185 / 170 | 6, 10 |
| 13 | The journeys and the place search | `ensureJourney`, `bookingStatus`, `placeSuggest` | 280 / 220 | 3; the time on the wire as a `LocalDate` and a `LocalTime`; Google's Directions and Autocomplete |
| 14 | Submitting and editing a booking | `submitBooking`, `setBookingDetails` | 335 / 260 | 11, 13; `submitBooking` builds its own caller's `ViewerCall` in `call.kg` for `bookingAnswer`, which keeps its signature (DEV-1286's Ruling) |
| 15 | The customer's logins | `startEmailLogin`, `completeEmailLogin`, `startPasskeyLogin`, `completePasskeyLogin` | 225 / 200 | 2 |
| 16 | The customer's passkeys | `hasPasskey`, `passkeys`, `startPasskeyRegistration`, `completePasskeyRegistration`, `deletePasskey` | 70 / 80 | 15 |
| 17 | The profile | `bookerProfile`, `createBooker`, `updateBooker` | 240 / 180 | 15; Stripe's one plain call, `POST /v1/customers/{id}` for a customer's email address, written with `kogo.http`'s `perform` as `doc/work.md`'s `updateCustomerEmail` sketches it, and a Stripe stand-in to compare against, as Google has; Kotlin first in its PR: `bookerProfile` refuses a visitor, so its row is `gatedBy viewer` |

All 17 slices are merged, the last by cusoon2 PR 1703 on
30 Nov 2026. The logins' design is cusoon2's
`doc/plans/session-rpc.md` (DEV-1008), built in the Kotlin by DEV-1014,
DEV-1015 and DEV-1016, its questions settled as built.

Mail's order (Greg, 30 Nov 2026), after the booker's slices; sizes
are Kogo code / tests, slices 1 to 5 by DEV-1355's count from its
transcription of the Kotlin:

| # | Step | Size | State |
| --- | --- | --- | --- |
| 0a | The checker's list of what mail's Kotlin needs (DEV-1355) | research | done |
| 0b | The prelude made right in one pass: the names (DEV-1357) and `layout(t, ...)` (DEV-1356, DEV-1358) | | merged, Kogo PR 228, 229, 230 |
| 1 | The HTML helpers and the booking payload, with its read | 175 / 60 | merged, DEV-1369, cusoon2 PR 1707 |
| 2 | The confirmation end to end, with every rule the booking emails share; a pickup's time prints its zone's short name, Kotlin first | 330 / 120 | merged, DEV-1370, cusoon2 PR 1709 |
| 3 | The other five booking kinds, wording | 75 / 50 | merged, DEV-1376, cusoon2 PR 1712 |
| 4 | The four invoice emails (the run sheet's, ported with them, went with DEV-1419) | 110 / 50 | merged, DEV-1400, cusoon2 PR 1716; the PDF attached by DEV-1479 (PR 1783) |
| 5 | The bounce webhook, before the runner | 115 + 20 Go / 60 | merged, DEV-1426, cusoon2 PR 1727, with `subject` a column of `outbound_message`, Kotlin first, in place of `subjectOf` |
| 6 | The SMTP binding, `Smtp` and `send`, in Kogo; its first caller is `--op mail-test` (15 / 0), a command | 200 / 150 | merged, DEV-1439, PR 261; `mail-test` DEV-1512, cusoon2 PR 1774 |
| 7 | The sender, the outbox's housekeeping and the ops alert, a slice each | 50 / 80, 55 / 40, 25 / 20 | merged: the sender, DEV-1457, cusoon2 PR 1752; the housekeeping as the outbox's report in `tenantDaily`, DEV-1477, PR 1761; the alert, `opsAlert`, with the queues' frame (DEV-1474, PR 1737), its send tested by DEV-1491 (PR 1775) |

Slice 2's form was put on paper first, by DEV-1355, and counted
against all twelve kinds, since slices 3 and 4 copy it. The cases
render every kind for every booking of the worlds on both sides and
compare the whole message, and each handoff lists by name its
functions that hold a rule: Greg reads those and skims the wording.
The webhook's operation answers what happened as a value and its Go
route logs it; a line that no boundary can see is the application's,
through `kogo.log` (DEV-1422, PR 254; Greg, 1 Dec 2026).

What the answers to DEV-1146 changed in the booker's slices:

- **A pickup's wall time** (G2) is Postgres's `pickup()` (DEV-1178):
  `kogo.time` gains none of the fourteen names, and `LocalDateTime`
  stays out. The 14 operations that hold a row read the view; the 5
  whose time is not yet a row ask the function once each.
- **The two enums Kogo cannot name** (G4) are a cast and a literal in
  the port, a deviation by name in each slice's Decided; renaming them
  is the cleanup's, after the Kotlin is deleted.
- **`kogo.math` is Go's functions** (Q2): `sin`, `cos`, `asin` and
  their kind give Go's result, arithmetic gives Kotlin's bits, and
  the pricing's comparison compares the area chosen, never a distance
  at full width.
- **Five gates** (Q3), with six rows under `maybe`: `placeNicknames`,
  `hasPasskey`, `passkeys`, `pastPassengers`, `charges` and
  `loyaltyProgramDiscount`.

In Kogo, beside it:

- The prelude's names are built (DEV-1216, PR 189): spec 12's that it
  lacked (G6) and three of Kotlin's four approved (a `Set`'s `+` and
  `-`, `getOrNull`), the rest written the longer way inside the spec.
- `!in` is built (DEV-1283, PR 205).
- `kogo.math` is built, with `roundToLong` (DEV-1299, PR 210).
- The keyed call is built (DEV-1482, PR 273).
- The runner's design is ruled (Greg, 1 Dec 2026, two sittings on
  DEV-1141's sketch; `doc/work.md`, "What the sketch settled", and
  `decisions.md`): `over` and `enter` on a queue, `attempts` a whole
  number or `unlimited`, the alert a `fun` or an `action fun`, no
  input on the panic line, a handle's timeout shorter than the lease,
  and its tests on real transactions (`doc/tests.md`). Built from the
  first sitting: `kogo.log` (DEV-1422, PR 254) and a WARN line for a
  `Json` read that finds another type (DEV-1423, PR 253). The runner
  (DEV-1435, PR 262) and the forms with `serve` (DEV-1436, PR 267) are
  built.
- Mail's prelude is built (DEV-1357, DEV-1356, DEV-1358), and the
  SMTP binding (DEV-1439, PR 261), but for `String.replace(oldValue,
  newValue)`, with DEV-1354.
- Built ahead of the PDFs: an application's extensions (DEV-1413, PR
  251), the writer in Go (cusoon2's DEV-1416, PR 1721), and the names
  the PDFs, the queues and Stripe call (DEV-1418, PR 252).
- In the port, beside mail: the run sheet's removal (DEV-1419, cusoon2
  PR 1724) and each answer's role rule written once (DEV-1420, PR
  1726), and the comparison's pairing of times (DEV-1429, PR 1728),
  merged.

No slice put Go in front of a user, so none waited on a research
run. The daemon's deletion (DEV-1480) was the first to delete
Kotlin; the rest goes with DEV-1504. There is one switch-over, the
release, when staging and then production get the finished system;
the research runs it rests on are section 4's eight.

### 3. Operator money

The plan is cusoon2's `doc/plans/operator-money-build.md`, "The PRs",
built in Kogo. Its order moved on 7 Dec 2026 (Greg, DEV-1593): two
tracks side by side, in section 4. Card money (the sandbox sitting,
the charge, the sweep, the daily run, the operator's part of the
money page) has first call on Greg's attended time and comes before
the release. The supplier rows are built unattended beside it, each
waiting only on his walkthrough, and may be cut in mid-January, as
may the admins' move to the ops site. So two sentences of the build
file no longer hold, and change when a row's PR next touches it or
when the plan is rewritten: that every PR lands before launch (a
supplier row may land after the release; it then meets a ledger with
card money and fees and no supplier's money, since `giveJob` refuses
a supplier with no `abn_checked_at`, and says so in its Handoff), and
its order of rows 8 to 11 before 12 to 15. No professional is asked
before launch (Greg, 3 Dec 2026): the supply agreement's text gates
the first supplier, not the release, and the RCTI is built on a
placeholder.

### 4. What is left, in order (Greg, 7 Dec 2026)

From Greg's rulings on the Backlog's sort (DEV-1593). No dates: each
line starts when the one above allows, and the tracks run side by
side. Held lightly: "it will probably be changed again, that is in
the nature of plans."

**To be fully on Kogo.** "I'd like to be fully on Kogo, with
confidence, asap" (Greg, 6 Dec 2026): these end the committed Go and
the comparison with the Kotlin.

1. The tests' areas left, one at a time (DEV-1445 in review, then
   DEV-1446, DEV-1447, DEV-1448); beside them in Kogo the emitter's
   batch, one change open at a time: DEV-1568 (in review), DEV-1569,
   DEV-1570, with DEV-1336 and DEV-1316.
2. DEV-1321's check of a booking's state as a generated column, a
   report; then Greg's yes or no, and a yes is built here, before the
   second real-data run.
3. The emitted Go leaves git (DEV-1588, cusoon2 PR 1840: built),
   then Greg cuts one release from the Mac. Beside them, DEV-1596
   and DEV-1597 (both in review).
4. Greg reads DEV-1601's count of the planted bugs the Kogo tests
   catch, and places a fresh production dump; the real-data
   comparison's second run (DEV-1505). The first ran over the dump of
   5 Dec 2026, 298,961 cases with none differing, on the comparison
   DEV-912 hardened (cusoon2 PR 1756).
5. The Kotlin's deletion (DEV-1504), with jOOQ and Gradle.
   `opsAdminContext`'s four tests and the access matrix's
   `storefrontAdmin` row go with it by name, and are written again
   when the admin pages move. Then the tidy (DEV-1333), the sitting
   on what the port found in the Kotlin (DEV-1324), and our own login
   in place of FusionAuth (DEV-1539).

**Card money, on Greg's attended time.**

1. The sandbox sitting (DEV-1581), with DEV-785's steps.
2. The charge, the sweep and the daily run, each built with Greg
   (the build file's rows 12 to 14).
3. The operator's part of the money page (of row 11).
4. The demo to operators, with one page of the product questions
   for Mike and Kamran, asked last. It runs on a dev stack against
   Stripe's sandbox once the three steps above work, waits on neither
   staging, the supplier rows nor the admins' move, and comes before
   any live Stripe step. Its date sets the release's more than
   anything else here. No issue yet.
5. Kamran's Stripe account (DEV-424), whose settings are fixed at
   creation; his signup; the copy of saved cards (DEV-683); the two
   A$1 charges. Before the demo, only Greg's message to Mike for the
   Data Migration Specialist role, which can go soon.

**The runs' track, unattended, cut from the bottom.** In the build
file's order: row 8 (Paid me, PayID, the receipt's photo), row 9
(extra pay, deductions, bank payments), row 10 (the RCTI and
adjustment note, on a placeholder text), the rest of row 11, row 15
(the payment notice and fee invoice); and the levy at $1.25 (DEV-688,
about 30 / 15).

**Needs a sitting, cuttable.** The admins' move to the ops site
(DEV-1364), its Guide sitting after the sandbox sitting; then
`booker.is_admin` dropped (DEV-1365). A cut leaves admins on the
storefront, as `renew` has them today.

**After the code is finished.** Staging stood up, the migration
rehearsed on it, the eight runs below, the iPhone journeys, Kamran's
acceptance; then the release.

**The eight runs the release rests on** (DEV-1593's Answer, section
3). Each attacks the finished code and starts on Greg's word. None
is filed until what it attacks exists; the first and the fourth
have issues already.

1. The money paths' Go read from outside (DEV-1564; DEV-1594 is its
   first read): Go that does other than its Kogo on the quote, the
   charge, the invoice, the sweep and the daily run.
2. The runner killed at every step of a charge, a transfer, a
   withdrawal and an ops mail: a daemon's death between Stripe's
   answer and our record.
3. The ledger over generated months of jobs, charges, refunds,
   disputes, bank payments and corrections through the daily job:
   each of the design's guarantees as a sum that must hold.
4. The database's walls on the finished schema (DEV-1045 with
   DEV-1026): each policy and grant beside the statements the code
   runs.
5. Both sites' gates from outside, once admins have moved: every
   operation by every kind of caller, with cookies, Origin and CSRF.
6. Our own login attacked: the passkey checker against the
   standard's steps and real devices, code guessing, a fixed session.
7. Migration day rehearsed end to end on a fresh production dump:
   every migration over rows from 2018, the cards' mapping, the first
   sweep's cursor, the account flags.
8. A week of the live system replayed on staging in a browser: what
   it does in a week that no test names, each role on a phone.

**Greg's own, not placed.** He picks these up as he goes: the
sittings DEV-983, DEV-1228, DEV-1521, DEV-1104, DEV-1546, DEV-1389
with DEV-1361 and DEV-1354, DEV-1424 with DEV-1140; DEV-571,
DEV-1578 and DEV-1131, which wait for staging; and September's
product rules, none of which gates the release.
