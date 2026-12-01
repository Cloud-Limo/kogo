# The call test shape against 25 Kotlin tests (DEV-1427)

A review of the test shape for operations, asked for by Greg on 1 Dec
2026: sections 1, 2, 3 and 5 of `doc/research/dev-1141-test-form.md`
at 570ebdf, with `cmd/kogo/testdata/calls/` and `kogo.test` beside
it. Independent: of DEV-1141 no comment was read, nor the two runs'
answers beside the form; of DEV-1417 only its table of areas.

Written part by part as each was settled. **Status: part 1 stands;
parts 2 to 5 are being written.**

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
