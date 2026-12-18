# Roadmap: cusoon2 onto Kogo, then to its release

This file holds the order of the work left to cusoon2's release, with
the reasons, and the record of how cusoon2 moved onto Kogo. Linear
holds the state of each piece; this file is rewritten when the order
moves. Last rewritten 18 Dec 2026 (DEV-1899), from two of Greg's
rulings of that day: on the roadmap's review (DEV-1869's `Guide:`
note) and on surviving a suspension of the Google account (DEV-1873's
`Guide:` note). Before that, 7 Dec 2026 (DEV-1543, from DEV-1593's
`Guide:` note), at the port's code complete. Every size is code /
test lines, an estimate unless it says it was counted.

## The goal

C U Soon on `renew`, served from Kogo's Go, with card money: a
customer pays by card, the sweep posts the money, the daily run pays
the operator, and the operator sees it on the ops site, where every
admin then works. The release is aimed at 31 Jan 2027, held lightly:
what gives next is the date, not the scope (Greg, 18 Dec 2026). There
is no calendar: each line below starts when what it waits on allows.

The port is done. All of cusoon2's backend is in Kogo; the Kotlin,
Gradle, jOOQ and FusionAuth are gone, and the login is our own. The
rest of this file after "What is left" is the record of it.

C U Soon goes live with no drivers in the system, as production runs
today (Greg, 18 Dec 2026). So the supplier features, the fee invoice
and "Paid me" come after the release. The driver pages stay in the
product, for an operator who employs drivers.

Until the demo the release has first call on Greg's sittings: Kogo's
and the pipeline's design sittings wait unless a release build is
blocked on one. Mike is not approached until mid-January ("we just
cope"), so nobody chases a demo date or the migration role before
then. Greg holds the demo and the wizard's review lightly, and every
line below as held so.

## What is left (Greg, 18 Dec 2026)

### Before the demo

1. **Guide DEV-1364**, the admins' move to the ops site: Greg's next
   sitting, before the first card-money build. It brings only the
   choices that are real.
2. **The admins' move**, all of it, with as little ceremony as
   nothing live allows: one build by a run from that sitting's
   rulings, with DEV-1365 (`booker.is_admin` dropped) and DEV-1553 in
   it, the storefront's door closed in the same step with no interim
   of both doors and no redirects, and one rehearsed walkthrough at
   the end. DEV-1536 and DEV-527 are read at its Handoff. About 820 /
   905. DEV-1364's old branch is far behind `renew`, so the build is
   made on `renew`. Not taken: releasing with both admin models, as
   `renew` has them today, which leaves an admin two logins and two
   passkeys on two hosts.
3. **Card money, with Greg at the keyboard**, three builds in order,
   DEV-1890, DEV-1891 and DEV-1892:
   - the charge on Cloud Limo's account and the sweep, one build
     walked once (the build file's rows 12 and 13, with DEV-1599,
     DEV-1675 and DEV-1583; about 880 / 630). Since DEV-1845 the
     sweep alone writes a card payment's money row, so the charge
     alone shows nothing on any page. The build deletes the fees
     command (`kogo/port/platform/fees.kg` and its test), which
     would list fees the run has already taken;
   - the daily run's payments and the transfer (row 14, about 520 /
     375);
   - the operator's part of the money page (of row 11, about 400 /
     100, a guess).
4. **Staging stood up**, on the code as it is; each build then
   reaches it by a release cut and a deploy from Greg's Mac.
   DEV-1131 first (his hands), DEV-1589 before releases are cut, then
   the standup with its queued checks (cusoon2's
   `staging-standup.md`), after the failover's DEV-1877 and DEV-1878
   (below). DEV-796 and DEV-937 close there. Staging stays on GCP.
5. **The small items, by runs**, no sitting: DEV-327 (1 / 1),
   DEV-1649 (10 / 20), DEV-1633 (25 / 40), DEV-1790 (20 / 25),
   DEV-1773 (3 / 3), DEV-1589 (15 / 5), DEV-688 (the levy, 30 / 15),
   DEV-503 (the storefront's name and logo, 80 / 30, one walk), the
   invite form's "Outside" choice hidden until suppliers land
   (DEV-1893), and
   DEV-1679 (the reprice of open bookings on migration day: ported,
   100 to 200, or its runbook step skipped, decided before the
   migration's rehearsal).
6. **DEV-1782's hunt**, the whole system in a browser, once the
   admins' move has landed, and again on staging.
7. **The demo** (DEV-1894), on staging against Stripe's sandbox,
   once the product is feature complete: its preparation (the box
   seeded, a command that runs the morning on demand, the script, a
   page of product questions for Mike and Kamran: DEV-396, DEV-354,
   DEV-414, DEV-415, DEV-399 with DEV-416, DEV-685), its rehearsal,
   and the demo, Greg driving on a shared screen, arranged with Mike
   from mid-January.

Code before the demo is about 3,100 / 2,150.

**A walkthrough is rehearsed before Greg takes it** (DEV-1521): the
agent that takes him through it writes the whole step list first and
runs every step in a browser on the walkthrough's own stack; each
Expect is what the browser showed; a step it cannot do (a real
passkey on his device, his phone, a page of Stripe's) is marked not
rehearsed; it then puts the stack's data back to the start. The
demo's script is rehearsed the same way. About a page of
`pr-browser-testing.md`, no code.

**The wizard's UI review** is Greg's own: he screenshots a booking,
talks it through with an agent and files issues. No prep run and no
sitting.

### Beside it: failover from a suspension of the Google account

Full failover is available at launch (Greg, 18 Dec 2026): judged
against the day Google shuts down the whole account and nothing works
any more. The design is cusoon2's `doc/plans/gcp-failover.md`. It is
a track beside the release's, all of it before launch, built by runs
in cusoon2, one slice each, in this order:

| Issue | Slice | Size |
| --- | --- | --- |
| DEV-1875 | Every hourly dump sent to R2 as well, encrypted, and a watcher pinged | 63–97 / 85–125 |
| DEV-1876 | The restore script | 90–130 / 100–150 |
| DEV-1877 | Any Debian box ours: its record, `handed.sh`, the firewall, the `PROVIDER` label | 250–400 / 200–350 |
| DEV-1878 | Releases through R2 by links the Mac signs; `latest-release` | 110–150 / 155–225 |
| DEV-1879 | Maps: a refusal says to call, deploy needs no keys | 40–70 / 60–90 |
| DEV-1880 | A release built `--on <box>` | 20–35 / 40–60 |
| DEV-1881 | The one-page runbook, and its rehearsal on a rented box | a page; Greg's time |

After DEV-1875 a suspension can no longer lose the bookings. What the
track asks of Greg: the hand steps each slice's Handoff names, click
by click (R2's buckets with their locks and keys, the `age` key pair
and the watcher's account; paris's lines by hand; a record for each
box; the releases bucket), a merge for each slice, and one rehearsal:
the runbook run top to bottom on an x86 box rented for it (whichever
of OVH's Sydney VPS and ARP Networks is less painful, never the runs'
box), until the site answers there from a restored dump. Staging's
standup follows DEV-1877 and DEV-1878.

Not failover and not on the release's path: the pipeline's runs on
the rented OVH box (DEV-1883 to DEV-1887); the day's fallback for
runs is local sessions.

### After the demo

1. Kamran's Stripe account (DEV-424), whose settings are fixed at
   creation; the copy of saved cards (DEV-683) and its two A$1
   charges; one live charge (DEV-426).
2. The migration on production, from a fresh dump (DEV-428).
3. Kamran's acceptance (DEV-422).
4. Release day: DEV-429, DEV-430, DEV-512, DEV-680, DEV-684.

Before the release, as the lead filed them: the admins' grants at
the ops site written into cusoon2's migration-day runbook (DEV-1895);
the means by which the release alerts (DEV-1896), which DEV-1827 and
DEV-581 each wait on (DEV-581's Google alert is replaced by the
failover's ping); the check that Cloud Limo's live platform Stripe
account is activated (DEV-1897, DEV-683's prerequisite).

### On either side of the demo

Since staging is up: DEV-420's iPhone journeys; the migration
rehearsed on staging; the failover's rehearsal (DEV-1881), once
DEV-1875 to DEV-1880 are merged; and the research runs that attack
the finished code, each filed when what it attacks exists, from 7
Dec's eight (DEV-1593's Answer, section 3), each on Greg's word:

1. The money paths' Go read from outside (DEV-1564; DEV-1594 is its
   first read): the quote, the charge, the invoice, the sweep and the
   daily run.
2. The runner killed at every step of a charge, a transfer and an
   ops mail: a daemon's death between Stripe's answer and our record.
3. The ledger over generated months of jobs, charges, refunds,
   disputes and corrections through the daily run: each of the
   design's guarantees as a sum that must hold.
4. The database's walls on the finished schema (DEV-1045 with
   DEV-1026): each policy and grant beside the statements the code
   runs.
5. Both sites' gates from outside, once admins have moved: every
   operation by every kind of caller, with cookies, Origin and CSRF.
6. Our own login attacked: run, and mended (DEV-1779, DEV-1783).
7. Migration day rehearsed end to end on a fresh production dump:
   every migration over rows from 2018, the cards' mapping, the first
   sweep's cursor, the account flags.
8. A week of the live system replayed on staging in a browser: what
   it does in a week that no test names, each role on a phone.

### After the release

The supplier features: the give-a-job panel; "Paid me" and "Paid by
PayID" with the receipt's photo (row 8, with DEV-1434); extra pay,
deductions and bank payments (row 9); the RCTI and adjustment note
(row 10); the rest of the money page and Documents (row 11); the
payment notice and the fee invoice (row 15). With them: telling a
driver of a cancelled booking (what is left of DEV-358); research on a
third kind of driver (DEV-1898), one the operator pays himself, with a
job page, no ABN and no statement that he is an employee; DEV-1190; and
replacing Google's addresses (DEV-1882).

Cloud Limo's fee is on from the release, as built, at the figure Greg
sets on C U Soon's row; he makes its monthly invoice by hand until
row 15 lands.

### Operator money

The plan is cusoon2's `doc/plans/operator-money-build.md`, "The PRs",
built in Kogo. Rows 6 (a supplier on a job, less the give-a-job
panel) and 7 (the ledger's core) are built. Rows 4 and 5 are the
admins' move; 12 to 14 and the operator's part of 11 are card money;
both come before the demo. Rows 8 to 10, the rest of 11 and 15 come
after the release, so the build file's "every PR here lands before
launch" and its order of rows 8 to 11 before 12 to 15 no longer hold;
the build file has not yet been mended, and DEV-1890, the first PR to
touch it, mends it. Rules 12 and 13 of `operator-money-and-identity.md`
stand as designed and are not live for C U Soon at the release. No
professional is asked before launch (Greg, 3 Dec 2026).

### Greg's sittings, counted

About 21 sittings and walkthroughs. About 12 before the demo: Guide
DEV-1364 and the move's walkthrough 2, the charge and the sweep 2 to
3, the daily run 2, the money page 1, the storefront's name and logo
1, staging 1 to 2, the demo's rehearsal and the demo 2. About 5 after
it, and 4 that can fall on either side, the failover's rehearsal
among them. Beside them, not counted: the failover's hand steps and a
merge for each of its slices.

Not ruled and not asked: the fee's figure; who comes to the demo, and
whether one to Kamran alone would count; DEV-1582's morning line with
the sweep. Greg's own, picked up as he goes: his moves parked with
staging's standup (DEV-1578, DEV-1228, DEV-1729, DEV-1769, DEV-571),
and DEV-1704, DEV-1784, DEV-1104 and DEV-1812.

## How it moves

- **Two steps per area** (DEV-893, 18 Nov 2026): GraphQL to Kotlin RPC
  in cusoon2, where behaviour might change under the Kotlin's tests;
  then Kotlin RPC to Kogo, where nothing might change and the
  comparison checked every answer and row.
- **Kogo is built by the first port** (DEV-914, 19 Nov 2026, "3a"):
  the ops site's 21 operations end to end (20 when decided; cusoon2
  PR 1523 split `driverJobs` in two), building only what they
  need, then the next area. Not taken: every designed piece first;
  the runner first.
- **Behaviour changes were made in the Kotlin first**, under its
  tests, and the port then matched them exactly, including one a port
  found it needed (`doc/porting.md`, "Mend the Kotlin first"), until
  the Kotlin's deletion (DEV-1504).
- **Where a port left the Kotlin** (Greg, 21 Nov 2026): the test was
  whether the comparison could see the change. Where it could (an
  answer, a row, what Postgres is asked or holds), the Kotlin went
  first, as above: binding the person, the policies, the commands'
  role and the column grants were of this kind. Where it could not
  (the form: the list's rows, a gate, `call.kg`, a step's signature,
  where a mark sits), the port was written from the design, cusoon2's
  `doc/plans/gates.md`, and the Kotlin was not reshaped first. So
  row-level security's slice 4 changed the statement a gate runs in
  the Kotlin first, and the marks in the port alone.
- **The port was kept in step with Kogo the day Kogo changed**, so
  that its tests ran against `main` (cusoon2 PR 1529, 1533, 1534,
  1535). Its rule for a transaction's kind: a read with no lock, and
  whatever calls one, takes a `SerializableTx`, as the Kotlin ran it;
  a one-statement write and the list's check stay on a `Tx`. Changes
  to emitted Go waited for one batch after code complete (Greg, 27
  Nov 2026: DEV-1568, DEV-1569, DEV-1570), a rule that ended when the
  emitted Go left git (DEV-1588).
- **Piece by piece in dev and CI, one switch at launch** (DEV-930;
  Greg, 26 Nov 2026): Go served each ported list beside the JVM, on
  one database, one session table and one config file, in dev, CI and
  agent runs only, until DEV-1504 deleted the JVM. `renew` serves
  nobody until staging is stood up before the demo (Greg, 18 Dec
  2026); production gets the finished system once, at the release.
  While both served, the Kotlin changed only as the port needed, and
  the session row, cookies and config file stayed alike by what was
  there, with no freeze: CI refused a Kotlin change the port had not
  followed, and the comparison checked each cookie and session row.
  No per-queue lock was built.
  A list moving in its own release (cusoon2 PR 1646, closed unmerged;
  DEV-1219 cancelled) fell away. The recorded answers before an
  area's Kotlin was deleted (DEV-894) were not built (Greg, 7 Dec
  2026; DEV-1454 cancelled; `decisions.md`).
- **An area's Kotlin went once its Go had proven itself** (19 Nov
  2026, a): measured where it could be, but mostly time in use, in
  dev, CI and agent runs. No area's Go served production before its
  Kotlin went: production gets the finished system. The daemon's went
  first, with DEV-1480 (cusoon2 PR 1794); the rest, with the pins and
  dev's route to the JVM, with DEV-1504 (cusoon2 PR 1851).
- **cusoon2's emitted Go left git** (DEV-1588, cusoon2 PR 1840; Greg,
  6 Dec 2026, in the sitting on DEV-1587), after the emitter's batch
  and before the Kotlin's deletion (DEV-1504). Every step that
  compiles it emits it first,
  CI keeps its emit and sum, and the release builder emits on its own
  Postgres and refuses a sum that differs. It had been committed since
  19 Nov 2026 (a), as jOOQ's code is. Kogo is public under
  Apache-2.0, its history kept: it has its `LICENSE` (DEV-941, PR 78)
  and its module is `github.com/Cloud-Limo/kogo` (DEV-942, PR 86),
  which cusoon2 requires (cusoon2 PR 1527). Its runtime is an
  ordinary Go module pinned by commit, and the `kogo` tool is built
  from that same commit by the `tool` line of cusoon2's
  `kogo/go/go.mod`.

## Settled for the ops site (19 Nov 2026)

- **What may happen inside a transaction is Kogo's rule** (Greg,
  DEV-968): an action is never made inside one; a lookup may be asked
  in one, the transaction waiting for it. An operation is one of the
  five kinds in `spec/15-operations.md` 15.1's table (PR 94), which
  says where it may ask outside and where it may change it. Since
  cusoon2's DEV-991 the driver's job pages read a place through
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

The port's record: sections 1 and 2 are built. What is left is above.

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

Row 20's waits, the stresses, the trials and the mends of 26 Nov 2026
among them, are over, and Greg answered that the row is the ops site
on Go in dev and CI ("yes", 26 Nov 2026). Beside 13b to 13l, the
probes of each second id and admin-only field (DEV-1031, DEV-1038);
beside it, DEV-930's pieces, among them the release carrying Go
(DEV-1217, cusoon2 PR 1636) and its unit (DEV-1218): all built.

### 2. The rest of cusoon2

Google's size was measured by an exploration of cusoon2's Kotlin
(DEV-1049, 21 Nov 2026), and the booker's by slicing it (DEV-1146, 23
Nov 2026); mail's, the PDFs', the queues' and Stripe's by the
checker's lists (DEV-1355; DEV-1414 and DEV-1415, 1 Dec 2026); the
rest are estimates. Every row is built, the tests' translation
last. **The run sheet is removed, not ported** (Greg, 1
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
| Mail: templates, outbox, bounces | 805 + 20 Go / 340 in the port, mail's slices 1 to 5 by DEV-1355's count, which held the run sheet's email, removed since (DEV-1419); all seven steps merged (the table below); its prelude is built (DEV-1357, DEV-1356, DEV-1358) and the SMTP binding (DEV-1439, PR 261), with `String.replace` (DEV-1354), but for `uppercase`, which mail does not call; `subjectOf` became a column (DEV-1426) |
| The PDFs: the invoice alone, over our own writer in Go | about 505 code, `markup.kt` 55, the invoice's layout 285, its payload 165 (DEV-1414), with a comparison harness of about 200 tests; built ahead: an application's extensions (DEV-1413, PR 251), the writer (cusoon2's DEV-1416, PR 1721), the names (DEV-1418, PR 252); its four slices merged: the markup compared by its marks (DEV-1464, cusoon2 PR 1736), the layout (DEV-1465, PR 1742), the payload (DEV-1466, PR 1749), the PDF drawn from Go (DEV-1467, PR 1760) |
| The daemon's queues, eleven, all merged, written clean from DEV-1463's draft and not compared with the Kotlin's (Greg, 2 Dec 2026; `decisions.md`): no side-by-side run, no concurrency test against the Kotlin and no Kotlin-first slice. The Kotlin is where each queue's rules are read, each kept under a test or dropped by name, and each slice translates its queue's tests. Stripe's client and its two queues fold in here. Eight slices in cusoon2, in the order they ran: the frame with `frequently` and `platformDaily` (DEV-1474, cusoon2 PR 1737); `runBatchJob` and `sendPaymentInvite` (DEV-1476, PR 1741); `bookingNotice` (DEV-1475, PR 1748); the sender (DEV-1457, PR 1752); `tenantDaily` with the outbox's report (DEV-1477, PR 1761); Stripe's client and `saveCard` (DEV-1478, PR 1778); the charge and the invoice mails (DEV-1479, PR 1783); the Kotlin's daemon gone (DEV-1480, PR 1794), the port's code complete. In Kogo, before the slice that needed each: the SMTP stand-in (DEV-1481, PR 274), the keyed call (DEV-1482, PR 273), `Act.Declined`'s detail (DEV-1483, PR 279), `soonest` in the table (DEV-1484, PR 278). The daemon's tests the Kotlin lacked: DEV-1491 (cusoon2 PR 1775) | about 715 Kogo + 45 Go / 1,110 (DEV-1463) |
| Google's client (legacy endpoints) through `kogo.http`, with 70 / 80 in the prelude; 13k's 230 / 120 is built, in table 1, and Directions and Autocomplete beside the booker's slices 9 and 13, merged | about 370 / 180 |
| The booker's 72 operations, all in Kotlin RPC since GraphQL left cusoon2 (DEV-893's first step, cusoon2 PR 1557), in 17 slices; its one paged list, `bookings`, seeks with a row comparison that passes `kogo check` as written (DEV-1146, "The paged list: facts") | about 3,930 / 2,860, with 225 / 295 in the prelude as DEV-1146 counted it, of which G2's 110 / 150 fell to Postgres's `pickup()` (DEV-1178); all merged |
| Translating cusoon2's tests into the test form, area by area, one open at a time: merged, the storefront's bookings (DEV-1440, cusoon2 PR 1729, and DEV-1455, PR 1733), the ops site (DEV-1441, PR 1740), auth and session (DEV-1442, PR 1772), the storefront's profile and access (DEV-1443, PR 1784), the pricing (DEV-1444, PR 1793); the schema and row security (DEV-1445, PR 1799); places and journeys (DEV-1446), invoices and payments (DEV-1447), the daemon's and mail's (DEV-1448), merged | about 10,200 Kogo lines (Greg, 2 Dec 2026, DEV-1438: every test is translated unless it is spurious); a translated test is 0.62 of its Kotlin |

#### The order (Greg, 24 Nov 2026)

All of it is merged. Three rules held, each against a kind of
rework: one booker slice open in cusoon2 at a time, with at most one
piece beside it that touched other files, since every port PR shared
`schema.kg`, `kogo/pins` and the comparison's Go; a Kotlin-first
change that altered the wire landed before the first slice that met
it; Kogo's own work landed ahead of the slice that needed it. The
order ran: the booker's slices (with the pricing, Google's client and
Stripe's one plain call beside them), mail's slices with the
commands, mail's bounce webhook, the PDFs' four slices, then the
queues' eight, the last of them the Kotlin's daemon's deletion
(DEV-1480, 6 Dec 2026), which made the port code complete. The tests'
translation started after `call` (DEV-1433), beside these, and ended
with DEV-1448.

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

Slice 2's form was put on paper first (DEV-1355) and counted against
all twelve kinds; each handoff lists by name its functions that hold
a rule, which Greg reads, skimming the wording.

What the answers to DEV-1146 changed in the booker's slices: a
pickup's wall time (G2) is Postgres's `pickup()` (DEV-1178), and
`LocalDateTime` stays out; the two enums Kogo cannot name (G4) were a
cast and a literal in the port, left to the tidy (DEV-1333, Done);
`kogo.math` is Go's functions (Q2), arithmetic giving Kotlin's bits;
five gates (Q3), with six rows under `maybe`.

In Kogo, beside it, each built before the slice that needed it: the
prelude's names (DEV-1216, PR 189), `!in` (DEV-1283, PR 205),
`kogo.math` with `roundToLong` (DEV-1299, PR 210), the keyed call
(DEV-1482, PR 273); the runner's design, ruled in two sittings on
DEV-1141's sketch (Greg, 1 Dec 2026; `doc/work.md`, "What the sketch
settled"), then `kogo.log` (DEV-1422, PR 254), the runner (DEV-1435,
PR 262) and the forms with `serve` (DEV-1436, PR 267); mail's prelude
and the SMTP binding (DEV-1439, PR 261), with `String.replace`
(DEV-1354); and ahead of the PDFs, an application's extensions
(DEV-1413, PR 251), the writer in Go (cusoon2's DEV-1416, PR 1721)
and the names (DEV-1418, PR 252).

No slice put Go in front of a user, so none waited on a research
run. The daemon's deletion (DEV-1480) was the first to delete
Kotlin. Then the emitted Go left git (DEV-1588, cusoon2 PR 1840). Of
DEV-1381's 46 planted bugs the Kogo tests came to catch all 46
(DEV-1601, DEV-1606); the real-data comparison found no case
differing, over the dumps of 5 and 11 Dec 2026 (DEV-1505). The Kotlin,
jOOQ and Gradle were deleted (DEV-1504, cusoon2 PR 1851); the tidy
(DEV-1333) and the sitting on what the port found (DEV-1324)
followed, and our own login replaced FusionAuth (DEV-1539, DEV-1753).

