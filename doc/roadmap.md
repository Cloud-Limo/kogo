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
and is rewritten when either moves. Last rewritten 1 Dec 2026
(DEV-1425): the run sheet removed, not ported; the PDFs, the queues
and Stripe measured by the checker; the tests' row sized; the runner
and the test form ruled.

## The goal

All of cusoon2's backend in Kogo, served from Go, the Kotlin and the
JVM gone; then the operator money plan (cusoon2's
`doc/plans/operator-money-build.md`, PRs 4 to 15) written in Kogo.
Cloud Limo launches when it is ready: no date is promised, and the
milestones' dates are hygiene, not deadlines (Greg, 19 Nov 2026).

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
- **A change to Go cusoon2 has emitted waits unless a slice needs
  it** (Greg, 27 Nov 2026): such a change waits for one batch after
  the port is code complete; one that only adds output for a new
  form, or mends an emit that is wrong, does not wait.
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
  - *Kept*: the comparison of every answer and row with the Kotlin;
    the Kotlin first for a change `kogo/run.sh` can see; the recorded
    answers before an area's Kotlin is deleted (DEV-894). With no
    weeks in production beside the JVM, these are the only guard
    against a wrong Go answer found at launch.
- **An area's Kotlin goes once its Go has proven itself** (19 Nov
  2026, a): measured where it can be, but mostly time in use, in dev,
  CI and agent runs, two weeks as a guideline that may be one or
  four. No area's Go serves production before its Kotlin goes:
  production gets the finished system. Its answers are recorded first
  (DEV-894), and its Kotlin, pins and dev's route to the JVM go in
  one PR.
- **cusoon2 commits its emitted Go** (19 Nov 2026, a), checked by CI
  re-emitting it as jOOQ's code is. Kogo is to be public under
  Apache-2.0, its history kept: it has its `LICENSE` (DEV-941, PR 78)
  and its module is `github.com/Cloud-Limo/kogo` (DEV-942, PR 86),
  which cusoon2 requires (cusoon2 PR 1527). Its runtime is an
  ordinary Go module pinned by commit, and the `kogo` tool is built
  from that same commit by the `tool` line of cusoon2's
  `kogo/go/go.mod`. Emitting in every build is the medium-term
  option once the builder has a Postgres.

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
and the clock (DEV-1432, PR 257); `call` (DEV-1433) follows, not
built. `serve` comes with the runner's row (section 2).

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
built; before the first queue moves, the concurrency test.

### 2. The rest of cusoon2

Google's size was measured by an exploration of cusoon2's Kotlin
(DEV-1049, 21 Nov 2026), and the booker's by slicing it (DEV-1146, 23
Nov 2026); mail's, the PDFs', the queues' and Stripe's by the
checker's lists (DEV-1355; DEV-1414 and DEV-1415, 1 Dec 2026); the
rest are estimates. **The run sheet is removed, not ported** (Greg, 1
Dec 2026: no longer used; cusoon2's DEV-1419, PR 1724, took its queue,
PDF, email and table out of the Kotlin and the port): mail's slice 4 is
the four invoice emails alone, the PDFs lose its layout, the queues
are fifteen, and no checksum or `pgcrypto` is ported.

| Area | Size |
| --- | --- |
| The `commands` list (DEV-1372, PR 235) and the nine `--op` commands, all merged, the last two by DEV-1401 (cusoon2 PR 1725); then `mail-test` (15 / 0) once the SMTP binding is built | 350 / 180 |
| The forms `job`, `effect` and `work`, the runner and `serve`: the runner built by DEV-1435, the forms and `serve` by DEV-1436 (`spec/18-workers.md`) | about 1,050 / 960 (DEV-1141's sketch) |
| Mail: templates, outbox, bounces | 805 + 20 Go / 340 in the port, mail's slices 1 to 5 by DEV-1355's count, which held the run sheet's email, removed since (DEV-1419); slices 1 to 4 merged; its prelude is built (DEV-1357, DEV-1356, DEV-1358) but for `uppercase`, which the rest of mail does not call, `String.replace(oldValue, newValue)`, with DEV-1354, the SMTP binding (200 / 150) and `subjectOf` (30 / 40) |
| The PDFs: the invoice alone, over our own writer in Go | about 505 code, `markup.kt` 55, the invoice's layout 285, its payload 165 (DEV-1414), with a comparison harness of about 200 tests; built ahead: an application's extensions (DEV-1413, PR 251), the writer (cusoon2's DEV-1416, PR 1721), the names (DEV-1418, PR 252) |
| The daemon's queues, eleven, written clean from DEV-1463's draft and not compared with the Kotlin's (Greg, 2 Dec 2026; `decisions.md`): no side-by-side run, no concurrency test against the Kotlin and no Kotlin-first slice. The Kotlin is where each queue's rules are read, each kept under a test or dropped by name, and each slice translates its queue's tests. Stripe's client and its two queues fold in here. Eight slices in cusoon2, in the order they run, each parked on the one before: the frame with `frequently` and `platformDaily` (DEV-1474); `runBatchJob` and `sendPaymentInvite` (DEV-1476); `bookingNotice` (DEV-1475); the sender (DEV-1457); `tenantDaily` (DEV-1477); Stripe's client and `saveCard` (DEV-1478); the charge and the invoice mails (DEV-1479); the Kotlin's daemon goes (DEV-1480). In Kogo, before the slice that needs each: the SMTP stand-in (DEV-1481), the keyed call (DEV-1482), `Act.Declined`'s detail (DEV-1483), `soonest` in the table (DEV-1484) | about 715 Kogo + 45 Go / 1,110 (DEV-1463) |
| Google's client (legacy endpoints) through `kogo.http`, with 70 / 80 in the prelude; 13k's 230 / 120 is built, in table 1 | about 370 / 180 left |
| The booker's 72 operations, all in Kotlin RPC since GraphQL left cusoon2 (DEV-893's first step, cusoon2 PR 1557), in 17 slices; its one paged list, `bookings`, seeks with a row comparison that passes `kogo check` as written (DEV-1146, "The paged list: facts") | about 3,930 / 2,860, with 225 / 295 in the prelude as DEV-1146 counted it, of which G2's 110 / 150 fell to Postgres's `pickup()` (DEV-1178); all merged |
| Translating cusoon2's tests into the test form, area by area; it starts after `call` (DEV-1433), which is what holds it | about 4,300 Kogo lines for the 135 files, 3,000 to 6,500, by DEV-1417's table of nine areas; a translated test is 0.62 of its Kotlin |

#### The order (Greg, 24 Nov 2026)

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
   cusoon2. Slices 1 to 4 and the nine commands are merged.
10. Next, in order: mail's bounce webhook (slice 5); then the PDFs'
   slices, filed from DEV-1414 (DEV-1047's 5 to 7, then 9, which
   draws the invoice alone); then the queues' eight slices in their
   row's order, each after the Kogo piece it waits on: the sender
   after the SMTP stand-in, Stripe's two after the keyed call, and the
   charge after the invoice PDF's port. The tests' row starts after
   `call` (DEV-1433), beside these.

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
| 4 | The four invoice emails (the run sheet's, ported with them, went with DEV-1419) | 110 / 50 | merged, DEV-1400, cusoon2 PR 1716; the attachment waits on the PDFs |
| 5 | The bounce webhook, before the runner | 115 + 20 Go / 60 | next; a `subject` column on `outbound_message` is settled with it |
| 6 | The SMTP binding, `Smtp` and `send`, in Kogo; its first caller is `--op mail-test` (15 / 0), a command | 200 / 150 | with the runner's row, since `SmtpFailure` is what the runner reads (its design ruled, 1 Dec 2026) |
| 7 | The sender, the outbox's housekeeping and the ops alert, a slice each | 50 / 80, 55 / 40, 25 / 20 | after the runner's row |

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
- The keyed call before the queues' Stripe calls, 45 / 90.
- The runner's design is ruled (Greg, 1 Dec 2026, two sittings on
  DEV-1141's sketch; `doc/work.md`, "What the sketch settled", and
  `decisions.md`): `over` and `enter` on a queue, `attempts` a whole
  number or `unlimited`, the alert a `fun` or an `action fun`, no
  input on the panic line, a handle's timeout shorter than the lease,
  and its tests on real transactions (`doc/tests.md`). Built from the
  first sitting: `kogo.log` (DEV-1422, PR 254) and a WARN line for a
  `Json` read that finds another type (DEV-1423, PR 253). The forms,
  the runner and `serve` are the row to be filed from DEV-1430's Handoff,
  with the `spec.md` changes it lists.
- Mail's prelude is built (DEV-1357, DEV-1356, DEV-1358) but for
  the SMTP binding, mail's step 6; `subjectOf`, which step 5's
  `subject` column may replace; and `String.replace(oldValue,
  newValue)`, with DEV-1354.
- Built ahead of the PDFs: an application's extensions (DEV-1413, PR
  251), the writer in Go (cusoon2's DEV-1416, PR 1721), and the names
  the PDFs, the queues and Stripe call (DEV-1418, PR 252).
- In the port, beside mail: the run sheet's removal (DEV-1419, cusoon2
  PR 1724) and each answer's role rule written once (DEV-1420, PR
  1726), both merged; the comparison's pairing of times (DEV-1429),
  not merged.

No slice puts Go in front of a user or deletes Kotlin, so none waits
on a research run. There is one switch-over, at launch, when staging
and then production get the finished system; it waits on research
runs, and names them when it is next.

### 3. Operator money

Re-planned once the migration is well advanced (Greg, 19 Nov 2026):
the ops site's admin pages (planned on GraphQL), where each money
guarantee sits under Kogo's transactions and runner, the daily run,
the RCTI's PDF. The accountant's and lawyer's questions
(`operator-money-and-identity.md`, "Open, before building") have the
longest lead time and can go out early.

## Open

- From the test form's build (DEV-940): what three refusals buried in
  application code and two expected panics become.
