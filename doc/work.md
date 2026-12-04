# Workers, outside services and time limits

Proofs left the language with DEV-1040; `doc/gates.md` is the design.

Agreed with Greg in discussion on 17 Nov 2026, as the design to work
from, beside `doc/gates.md`. Where it is built, the spec states it:
the workers are `spec/18-workers.md` since DEV-1436, and the rest of
this file is the design and its reasons. No example here has been
through `kogo check`, the names in them are invented, and every size
is a guess. Built since: `kogo.http` (`prelude/http.kg`;
`examples/29_http.kg`), its keyed action with DEV-1482
(`examples/34_work.kg`'s `book`). The outside step is out
since 21 Nov 2026 (DEV-1039, `decisions.md`). The workers were built
as a sketch on DEV-1141's branch, which does not merge, and Greg ruled
on what it found on 1 Dec 2026, in two sittings; "What the sketch
settled" says where each finding is closed. How a test serves a queue
or calls an operation is `doc/tests.md`.

## Outside services

### One binding in Go, the clients in Kogo

The only outbound binding is a general HTTP call, in Kogo's prelude
(`kogo.http`). The clients of Stripe, Google and the identity service
are Kogo code that builds a request and reads the answer. So
`external` stays out of the application, the application stays out of
this repo, and a charge is a dozen lines Greg can read.

An application has no bindings with an effect. `decisions.md`, "An
application has no bindings with an effect", has why, and the four
tests a binding passes to enter the prelude. What an application may
add is a pure function, as an extension (below).

cusoon2 makes about 30 distinct calls: Stripe 4 (make a customer,
attach a card, change an email, charge), Google Maps 5, the identity
service about 20, and one send of mail. Its Kotlin already builds the
charge's fields as a map and has the library only post them.

A survey of the vendors' Go libraries on 17 Nov 2026, by a subagent
and not checked again, found:

- **Stripe's** is generated from its OpenAPI spec and runs on Go's
  plain HTTP client. Its main features are retries and generated
  idempotency keys, both of which cusoon2 turns off. A direct caller
  encodes a form body with nested keys (`metadata[x]`), sends a
  `Stripe-Version` header (without it a change in Stripe's dashboard
  changes the answers), and reads the error's `type`, where
  `card_error` is a decline.
- **Google Maps'** is a thin hand-written wrapper of the services
  Google now calls legacy, last released in December 2023, and its
  README says the new APIs will not be added. A legacy error is an
  HTTP 200 with a `status` field.
- **The identity service's** (FusionAuth) is generated and thin.

A port calls the endpoints the Kotlin calls, the legacy Google ones
included, so that it can be compared side by side. Moving to Google's
newer APIs changes behaviour and is a later step of its own.

Mail is a binding too, in the prelude, since it has an effect. PDF
is not Kogo's: it is cusoon2's own extension ("An application's own
extensions" below).

### An application's own extensions

An application may wrap Go of its own and call it from Kogo, where
the Go has no effect. The prelude holds what every application of
this shape needs, and every binding with an effect. A PDF is neither:
few applications draw one, and drawing one is values in and bytes
out.

```kotlin
// cusoon2's own binding file, in a directory it names to the compiler.
@RequiresOptIn
annotation class Extension

@Extension external fun textWidth(text: String, font: Font, size: Double): Double
@Extension external fun render(pages: List<Page>): ByteArray
```

- **Pure only.** An extension's function takes values and gives a
  value. It takes no handle and cannot be an `action fun`. What reaches a
  database, a network or a clock stays in the prelude, which this
  repo tests.
- **Marked.** Each carries a marker the application declares, so a
  file that calls one opts in at its top, as a file does for
  `@UnscopedRead` (spec 11). No syntax is added.
- **The application's own.** The binding file, the Go behind it and
  that Go's dependencies live in the application's repo. Kogo's
  `go.mod` does not change.
- **Its purity is its author's word.** Nothing checks the Go. It is
  handed no connection, no credentials and no context, so a mistake
  there makes no effect by accident.
- **What is behind it can change.** Kogo sees the declarations alone:
  Go written by hand and Go that wraps a library look the same, and
  one replaces the other with no `.kg` file touched.

Other languages do this three ways: wide open (C extensions, cgo),
open and marked (Rust's `unsafe`, Haskell's foreign functions) or
closed (Elm, whose core alone wraps native code). Kogo was closed for
a morning; it is now closed for effects and open, marked, for pure
functions (`decisions.md`, "An application has no bindings with an
effect").

Perhaps 50 lines to read binding files from a second directory, and
tests. Agreed with Greg on 17 Nov 2026. Built in DEV-1413 (spec
13.1): `kogo -ext <dir>` names the directory, the Go behind a binding
file is the package beside it, and the types it declares are written
in that Go by hand, by the rule the prelude's follow (decided by the
lead, 1 Dec 2026).

### Mail is a message Kogo builds and Go sends

cusoon2 sends no mail in a request or a job. It builds the whole
message, attachments included, as the bytes of an EML file, stores
them in a queued row (`outbound_message.eml`, `Outbox.kt`), and the
outbox effect sends those bytes over SMTP with no transaction open:
a replay sends the same message under the same Message-ID, and the
bounce handler reads the subject back from the row (`Bounces.kt`).
Kogo builds the message as data; Go writes the EML and speaks SMTP:

```kotlin
// kogo.mail
data class Address(val name: String, val address: String)
data class Attachment(val name: String, val mimeType: String, val data: ByteArray)
data class Mail(val messageId: String, val from: Address, val replyTo: Address?,
                val to: List<Address>, val cc: List<Address>, val bcc: List<Address>,
                val subject: String, val text: String, val html: String?, val attachments: List<Attachment>)

external fun eml(mail: Mail): ByteArray              // headers, parts, Message-ID
external fun subjectOf(eml: ByteArray): String?      // for the bounce handler

external class Smtp                                  // a handle, made in main with server, port and login
action external fun Smtp.send(eml: ByteArray): Either<SmtpFailure, Unit>

// Mail's own failure, by how far the send got: settled in
// prelude/mail.kg (DEV-1439).
sealed interface SmtpFailure {
    data class NotSent(val why: String) : SmtpFailure
    data class Unknown(val why: String) : SmtpFailure
    data class Refused(val code: Int, val reply: String) : SmtpFailure   // the server's reply
}
```

```kotlin
fun enqueueMail(at: AtTenant, id: ID, now: Instant, mail: Mail, label: String, notAfter: Instant?) {
    at.tx.execute(sql"""
        insert into outbound_message (id, created, label, eml, not_after)
        values ($id, $now, $label, ${eml(mail)}, $notAfter)
    """)
}
```

- The outbox's `act` is `env.smtp.send(row.eml)`. `send` is an
  action, so what was a habit (`sendOpsEmail` "sends at once and any
  job may call it") is a rule: no mail is sent in a transaction.
- The application keeps each address once across To, Cc and Bcc, the
  templates and the HTML; the Message-ID is written where it is
  chosen (`"outbound-$id"`, as the Kotlin's). Go holds the MIME and
  the SMTP conversation, with a deadline on the connection, since Go's
  `net/smtp` takes none.
- The stored bytes hold a `Bcc` header (`prelude/mail.kg`), which `send`
  reads for the envelope and leaves out of the DATA it sends: the
  outbox's port has a test that the bytes it sends hold no `Bcc`, since
  Go's `net/smtp.SendMail` sends them as they are. Nothing shows the
  stored bytes to a person raw (a page, a download, a support person's
  forward, a log of a failed send): each would show every recipient the
  `Bcc` list. Ruling on PR 103 (DEV-988), 20 Nov 2026.
- Perhaps 80 lines of Go and 20 of prelude. Weighed and not taken:
  the message's parts in columns, built into an EML when sent, which
  changes cusoon2's schema and outbox for nothing a replay or the
  bounce handler lacks. Agreed with Greg on 17 Nov 2026.

### A PDF is data that Kogo builds

cusoon2 draws two PDFs, the invoice (attached to its email) and the
driver's run sheet, about 980 lines on PDFBox's mutable page stream,
over a small vocabulary (`pdf/markup.kt`): text in a built-in font, a
line, a box, a PNG, a link, and a text's width, from which the Kotlin
centres, right-justifies and wraps. Kogo has no mutable object, so a
page is a list of marks that Kogo builds and Go draws:

```kotlin
// cusoon2's extension: its own binding file, with its Go beside it.
enum class Font { Helvetica, HelveticaBold, HelveticaOblique, TimesBold }   // the four the Kotlin uses
sealed interface Mark
data class Text(val x: Double, val y: Double, val text: String, val font: Font, val size: Double) : Mark
data class Line(val x: Double, val y: Double, val toX: Double, val toY: Double) : Mark
data class Box(val x: Double, val y: Double, val width: Double, val height: Double) : Mark
data class Image(val x: Double, val y: Double, val width: Double, val height: Double, val png: ByteArray) : Mark
data class Link(val x: Double, val y: Double, val width: Double, val height: Double, val url: String) : Mark
data class Page(val marks: List<Mark>)

@Extension external fun textWidth(text: String, font: Font, size: Double): Double   // from the font's own metrics
@Extension external fun render(pages: List<Page>): ByteArray
```

```kotlin
// The application's layout, in Kogo.
fun rightJustify(x: Double, y: Double, text: String, font: Font, size: Double): Text =
    Text(x - textWidth(text, font, size), y, text, font, size)
```

- **Go holds** the fonts' metrics, the replacement of a character a
  font has no glyph for (the Kotlin's `cleanString`), and drawing.
  The layout is the application's; the Kotlin's faux pass, which
  measures a line item by drawing it unseen, is the same function
  with its marks ignored.
- **`bytea` is Kotlin's `ByteArray`, with no operations**: Kogo
  code names it, reads it from a row, passes it, stores it and hands
  it to a binding, and nothing else. No index, `set` or `size`, so the
  spec's "no arrays" has one exception that cannot change; `==` on it,
  or on a data class that holds one, is refused, since Kotlin's is
  identity; and it is in no operation's input or answer. cusoon2 only
  carries bytes (`tenant_logo.logo_bytes` into a drawing,
  `outbound_message.eml` stored and sent) and reads none, and Kotlin's
  name keeps a port's signatures as the Kotlin has them. Weighed and
  not taken: a type of Kogo's own, `Bytes`, which needs the same two
  refusals and is not Kotlin's.
- **What sits behind it is cusoon2's to choose, and to change.**
  The Kotlin's vocabulary is small: four of PDF's standard fonts,
  which need no font file, a text's width and a font's height, a
  line, a box, a colour, an image from bytes, a link, and A4 pages.
  A writer of that alone is perhaps 300 lines of Go over the standard
  library, by a guess, with the four fonts' widths as data; a wrapped
  library is perhaps 60, and is the way to real Unicode text, which
  the Kotlin leaves as a TODO. Either sits behind the same
  declarations.
- **The sketch above is short of the Kotlin** (`pdf/markup.kt`, read
  on 17 Nov): it has no font height and no colour.
- **The Kotlin's layout is in 32-bit floats, and Kogo has `Double`
  alone.** A line that just fits in one may not in the other, so a
  side-by-side run of the layout can differ at the edges. To be
  decided when the PDF code is ported.
- In Kogo, perhaps 20 lines for `ByteArray` in the SQL pass; the
  rest is cusoon2's. Weighed and not taken: PDF in the prelude,
  behind a library that every application would then carry or a
  writer of our own that Kogo would then own; a drawing API on a
  stream, which needs a mutable object; and a binding that draws the
  whole invoice from its data, which moves the layout into Go. Agreed
  with Greg on 17 Nov 2026.

### An endpoint is declared once

```kotlin
// kogo.http: the whole outbound binding, hand-written Go.
external class Http                         // a handle for one service
external class Lookup                       // asks, changes nothing
external class Action                       // changes something outside
external class KeyedAction                  // an action that needs a key
external class Field                        // one name and its value
external class Json                         // an answer

external fun lookup(method: String, path: String): Lookup
external fun lookup(method: String, before: String, id: String): Lookup
external fun lookup(method: String, before: String, id: String, after: String): Lookup
// action and keyedAction have the same three forms.

external fun field(name: String, value: String): Field      // and Long, Double, Boolean
external fun group(name: String, fields: List<Field>): Field
external fun field(name: String, values: List<String>): Field   // Stripe's expand[]=a&expand[]=b, or a JSON array

external fun Http.ask(endpoint: Lookup, fields: List<Field>): Either<HttpFailure, Json>
action external fun Http.perform(endpoint: Action, fields: List<Field>): Either<HttpFailure, Json>
action external fun Http.performOnce(key: EffectKey, endpoint: KeyedAction, fields: List<Field>): Either<HttpFailure, Json>

external fun Http.withHeader(name: String, value: String): Http   // a new handle with one more header

external fun Json.string(key: String): String?
external fun Json.long(key: String): Long?
external fun Json.double(key: String): Double?
external fun Json.boolean(key: String): Boolean?
external fun Json.at(key: String): Json?                    // a nested object
external fun Json.list(key: String): List<Json>?            // an array of objects

external fun Json.raw(): String                             // the object as JSON text, untouched
external fun Json.Companion.parse(text: String): Json?      // JSON text as a Json
external fun field(name: String, json: Json): Field          // a JSON object sent as it is
```

`raw`, `parse` and a field of JSON carry what Kogo hands on and never
reads: a passkey's options from the identity service to the browser,
and the browser's signed credential back (`AuthConfig.kt`). The answer
to the browser is a `String` that holds JSON, as it is today. Agreed
with Greg on 17 Nov 2026.

```kotlin
// google.kg: every Google endpoint the application uses.
val TIME_ZONE: Lookup = lookup("GET", "/maps/api/timezone/json")

fun timeZone(google: Http, at: LatLng, now: Instant): Either<HttpFailure, ZoneId> = either {
    val answer = google.ask(TIME_ZONE, listOf(
        field("location", "${at.lat},${at.lng}"),
        field("timestamp", now.epochSeconds))).bind()
    ensure(answer.string("status") == "OK") { HttpFailure.Unreadable("the answer's status is not OK") }
    zoneOf(answer.string("timeZoneId") ?: raise(HttpFailure.Unreadable("the answer has no readable timeZoneId")))
}
```

```kotlin
// stripe.kg
val CHARGE: KeyedAction = keyedAction("POST", "/v1/payment_intents")
val NEW_CUSTOMER: KeyedAction = keyedAction("POST", "/v1/customers")      // a booker's first card, and the customer with it

fun customerEmail(id: String): Action = action("POST", "/v1/customers/", id)
fun attachCard(id: String): KeyedAction = keyedAction("POST", "/v1/customers/", id, "/sources")

fun chargeFields(charge: ChargeFields): List<Field> =
    listOf(
        field("amount", charge.amountCents),
        field("currency", "AUD"),
        field("confirm", true),
        field("application_fee_amount", charge.feeCents)) +
    if (charge.customerId != null)
        listOf(field("customer", charge.customerId), field("payment_method", charge.paymentMethod), field("off_session", true))
    else
        listOf(group("payment_method_data", listOf(field("type", "card"), group("card", listOf(field("token", charge.paymentMethod))))))

action fun charge(stripe: Http, key: EffectKey, fields: ChargeFields): Either<HttpFailure, PaymentIntent> = either {
    val intent = stripe.performOnce(key, CHARGE, chargeFields(fields)).bind()
    PaymentIntent(
        intent.string("id") ?: raise(HttpFailure.Unreadable("the answer has no readable id")),
        intent.string("status") ?: raise(HttpFailure.Unreadable("the answer has no readable status")))
}

action fun updateCustomerEmail(stripe: Http, id: String, email: String): Either<HttpFailure, Unit> = either {
    stripe.perform(customerEmail(id), listOf(field("email", email))).bind()
}
```

- **A handle is one service**, made in the application's `main` with
  its address and credentials. Kogo code holds no secret.
- **A handle states its encoding**, made in `main` beside its address
  and key: a form body (Stripe) or JSON (the identity service). A
  `GET` sends its fields in the query string whatever the handle says,
  which is Google's every call. Kogo code writes fields and never says
  how they travel. Weighed and not taken: each endpoint stating it,
  one fact repeated on every endpoint of a service. Agreed with Greg
  on 17 Nov 2026.
- **A handle is narrowed by a header, in Kogo.** cusoon2 calls Stripe
  in each tenant's connected account (`Stripe-Account`) and the
  identity service in each of its tenants (`X-FusionAuth-TenantId`),
  with one key for all. Neither value is a secret, so the client adds
  it where the call is made:
  `stripe.withHeader("Stripe-Account", accountId)`. A header that
  `main` set, as `Authorization`, cannot be set again: the binding
  panics. Perhaps 10 lines of Go. Agreed with Greg on 17 Nov 2026.
- **Every name of the service's is a literal string**, in a request's
  fields and where an answer is read. They are the service's
  interface, checked by eye against its documents, and no name of
  ours is turned into one: renaming a property changes nothing that
  is sent. cusoon2's Kotlin writes the charge so (`chargeParams`),
  with its two shapes as an `if`. An operation's own input and answer
  take their keys from property names (spec 15.4), which is another
  case: the browser's types are written from the same properties, so
  no one writes a key. The vendors do not agree on a spelling in any
  case: Stripe's keys are `snake_case`, the identity service's
  `camelCase`, and Google's are both.
- **An id in a path is an argument where the endpoint is made**, so
  an endpoint with one is a function of it. The parts are joined as
  written: `/v1/customers/` and `cus_123` and `/sources`. The binding
  escapes the id alone, so one from a browser that holds a `/` or a
  `?` stays one piece of the path, and it panics where the text
  before an id does not end in `/` or the text after does not begin
  with one. By the vendors' APIs as remembered, 2 of Stripe's 4 calls
  and about 4 of the identity service's 17 have an id in the path,
  and none has two.
- **An answer is read by key.** A read gives `null` where the key is
  absent, is JSON's `null` or holds another type, and what that means
  is said where it is read. A client function gives an ordinary value
  of the application's, and nothing past it sees JSON or a service's
  names. A mistyped key reads as `null` on every call; a test that
  makes the call finds it.
- **The kind is said once, with the path.** `ask` takes only a
  `Lookup`, `perform` only an `Action`, `performOnce` only a
  `KeyedAction`, so `stripe.ask(CHARGE, ...)` does not compile.
- **The call that changes something is `perform`**, since a weaker
  word would not carry it. It is not the method: an endpoint states
  its own, a `DELETE` is an action, and a lookup may be a `POST`, as
  a search is. `Smtp.send` keeps its name. Agreed with Greg on 17 Nov
  2026; first written `send`.
- **A function that acts says so.** `perform`, `performOnce` and
  `Smtp.send` are each an `action fun`, and so is every function
  that calls one: `charge` and `updateCustomerEmail` above. One that
  only calls `ask` carries nothing and may run in a transaction
  (`doc/gates.md`, "A function that acts says so").

Whether a call changes anything is still someone's word: the author of
a service's list of endpoints, about 30 lines in Kogo, where it is read
on one screen.

Weighed and not taken:

- **A request and an answer as data classes**, an endpoint stating
  the type of each, as this section first had it. A property's name
  became a field's out of sight, by the rule SQL's columns have,
  which fits no vendor but Stripe; and with the names kept letter for
  letter it still needed a rule for a `null` property, one for a
  nested class, and a renamed nullable property read as `null` on
  every call.
- **A placeholder in the path**, `{id}`, filled from the request's
  property of that name: a match by name. And a hole filled by an
  argument of `perform` (`performAt(endpoint, id, fields)`), which
  doubles the three kinds of endpoint and their calls; and a string
  template, which escapes nothing.
- **The walk that reads an operation's input**, loosened to read an
  answer into a data class.
- **A handle for each tenant, made in `main`**, which would read the
  tenants at start and miss one added later; and **headers as an
  argument of every `ask` and `perform`**, which grows every call
  for the few that need one.

### What Go would decide, Kogo states

The rule was first written here, for the bindings, and is now
`doc/design.md`'s, for all Go in the prelude ("Keeping the general
language open"). What follows is how it was met for `kogo.http`.

The case that raised it, read in Go 1.27.4 (`net/http`,
`request.go` and `transport.go`): a request that carries an
`Idempotency-Key` header, which is Stripe's, is sent a second time by
Go's transport when a kept connection fails before the first byte of
an answer. No line of Kogo would have written that second send.

| Go's default | Kogo's rule |
| --- | --- |
| Sends a keyed request again when a kept connection fails | `performOnce` may be sent a second time; `perform` never is; `ask` may be |
| Follows up to 10 redirects, a redirected `POST` as a `GET` with no body | No redirect is followed: a 3xx is `Unknown`, whichever call it answers, since a `303` after a `POST` says the service acted |
| Takes a proxy from `HTTP_PROXY` and its kin in the environment | No proxy unless `main` states one: the environment is ambient state (spec 7) |
| Reads an answer of any length | An answer past a limit set in `main` is `Unknown`, whatever its status |
| Reads every JSON number as a `float64` | `Json.long` is exact, and `null` for a number that is not whole or does not fit |
| Adds `Accept-Encoding: gzip` and unpacks the answer | No `Accept-Encoding` is sent: an answer is read as the service wrote it |
| Sends `User-Agent: Go-http-client/1.1` | None is sent unless `main` states one |
| Reads up to 10 MiB of an answer's headers | The headers are held to the answer's limit, apart from its body |

**The second send is kept, and stated.** A `performOnce` may be sent
again, at once and under the same key, when a kept connection fails
before any answer, and never after a timeout. A key says the service
treats a repeat as the same call, and the runner already relies on
that after a crash.

- **It is none of the retries cusoon2 refused** (DEV-714 there,
  `effect-runner.md`): stripe-java's, which sent again after a read
  timeout, so a slow charge met its own first request; a delayed one
  under the same key, with a hand payment or a void in the gap; and a
  delayed one under a new key.
- **For a charge it changes two cases of three.** A first send that
  never arrived is today `Unknown`, an alert and a payer told it
  failed with nothing charged, and becomes a charge that is recorded.
  One that arrived and finished is today charged and not recorded,
  and Stripe gives the second its stored answer. One still running
  gets a 409, which the client already reads as `Unknown`.
- **`perform` has no key**, so nothing makes a repeat the same call,
  and the binding stops Go sending it again. **`ask` changes
  nothing**, so it may be.
- **Each second send is logged** with the request's id.
- **cusoon2 very probably does this today.** Its JDK 21 sends an
  unsuccessful `POST` on a kept connection again, once, unless
  `sun.net.http.retryPost` is off; it defaults to on, cusoon2 sets it
  nowhere in its repo, and stripe-java 31.4.1 uses the client that
  reads it. The JDK's exact conditions were not traced.

Each row has a test against a local server that misbehaves on
purpose: for the first, one that drops a kept connection once it has
read the request. Perhaps 25 lines of Go and 80 of tests. Weighed and
not taken: the second send turned off, which is the letter of DEV-714
and leaves a dead connection as an alert for a charge that was never
made. Not checked against this rule: the Go already written (the
handler and the prelude) and `kogo.mail`. Agreed with Greg on 17 Nov
2026.

**Every failed call is logged.** The binding logs each call that
ends in an `HttpFailure` in Go, with its method, path, status where an
answer came, why and the length of the body read, so a month's failed
calls can be counted. No body is logged, a 4xx's included: it may echo
what was sent (DEV-1225, `decisions.md`). A decline's code and
request id are stored instead on the effect's row: `Act.Declined(words,
detail)` puts `detail` in `last_error` (`doc/charge.md` Q9, b, Greg,
25 Nov 2026); what a payer is shown stays fixed words.

## Workers

Some work cannot be done in a request: it is due later, or on a
schedule, or it touches another service and must outlast a failure. A
worker finds the next owed piece, does it once and records it; a
failure neither loses the work nor does it twice, and someone is told.

cusoon2's daemon is 2,431 lines: 13 queues of jobs and 3 of effects
(saving a card, charging one, sending mail), and about 500 lines of
runner. Its rule, agreed there on 25 Sep 2026: a job is database work
in one transaction, which may look things up outside and causes an
effect only by inserting a row; "a remote write happens in no
transaction, ever." Every job keeps to it, and nothing holds them to
it: `sendOpsEmail` sends at once and any job may call it.

Its transactions are at READ COMMITTED, and it locks what it reads.
So a worker's functions take a `Tx`, not a `SerializableTx`, and each
read writes its lock in its statement (`doc/gates.md`, "Two kinds of
transaction"). A job runs as its `next`'s first parameter says, so a
job whose steps take a `SerializableTx` is run at SERIALIZABLE, its
`failed` too. An effect's steps take a `Tx` and never a
`SerializableTx`, and the checker refuses one: the claim and two
transactions of an effect have no design at SERIALIZABLE, and none of
cusoon2's effects needs it (as the sketch built it; reopens when an
effect does).

### What the sketch settled

DEV-1141 built the runner as a sketch on its branch, with one invented
queue running end to end on Postgres, and found twelve places where
this design did not say enough or did not hold. Each is closed in the
section named: by Greg's ruling of 1 Dec 2026 where he ruled, as the
sketch built it where he did not, and, for three the sketch found and
left, by the mend its answer proposed, unbuilt.

| # | The gap | Closed by | Where |
| --- | --- | --- | --- |
| 1 | No form names the values a queue is served over, so nothing under row-level security is claimed, and `enter` has nothing to take | Greg: `over` and `enter` | "Over, then enter" |
| 2 | `attempts` has no word for no limit | Greg: `attempts unlimited` | "Retry is each queue's stated choice" |
| 3 | A Kogo test cannot call `act` or step a queue | Greg: a queue's test commits, through `serve` | `doc/tests.md`; "Each queue is served on its own" |
| 4 | A `Left` from `prepare` or `record` keeps what the step wrote | as built: each step in a savepoint | "When a row fails" |
| 5 | `attempts` does not bound the calls of `act` | Greg, 4 Dec 2026: a bounded queue's row is claimed at most `attempts` plus one times, so at 1 it is replayed once (DEV-1542) | "Retry is each queue's stated choice" |
| 6 | Nothing holds a queue to one worker | the answer's mend, built by DEV-1435: a lock for each queue and a guard in `record`'s transaction | "Each queue is served on its own" |
| 7 | A job's `failed` that does not stop `next` alerts as fast as the loop turns | the answer's mend, built by DEV-1435: the queue's loop waits after a job's row fails | "When a row fails" |
| 8 | `act` could reach the database, two ways | as built: the checker refuses both | "An effect's `act` is the only place a worker acts" |
| 9 | A silent alert cannot be written | Greg: the alert is a `fun` or an `action fun` | "An alert is the application's to send" |
| 10 | The key is not tied to the call | as built: `performOnce` takes the `EffectKey` (DEV-1482); its text is gone from Kogo | "A key comes only from the runner" |
| 11 | A parked row, and one past its `not_after`, are left with nobody told | the answer's mend: the application's to find, and the spec says so | "Owed is the runner's rule" |
| 12 | An effect's step may name a transaction it is not given | as built: an effect's steps take a `Tx` | above |

Run 1 of the same issue changed the runner three ways, kept in the
second sitting: a row's serving gives its alert back for the loop to
send, the runner reads the time from the environment's one `Clock`
and has none of its own, and it takes a `Db` to open its transactions
("How it is tested").

### A job cannot call an action

A job is a function that holds a `Tx`, so the rule for requests holds
it, with nothing added:

```kotlin
fun sendBookerNotice(tx: Tx, env: Env, job: BookingIdent) {
    val payload = bookingPayload(tx, env.google, job.id)        // a lookup: allowed
    enqueueMail(tx, bookingConfirmedEmail(payload), "notifyBooker for ${job.number}")   // a row
    setBookerNotified(tx, job.id, JobStatus.COMPLETE)
}
```

### An effect's `act` is the only place a worker acts

An effect is one outside write for one row, in three steps. It is the
shape of a request's gate, outside step and work, started by a row
where that is started by a browser.

```
request:  gate     (transaction)  ──►  outside  (none)  ──►  work    (transaction)
effect:   prepare  (transaction)  ──►  act      (none)  ──►  record  (transaction)
```

```kotlin
fun prepareCharge(tx: Tx, env: Env, row: StripeChargeJob): Either<String, ChargeFields> = ...
fun recordCharge(tx: Tx, env: Env, row: StripeChargeJob, result: PaymentIntent): Either<String, Unit> = ...

action fun charge(env: Env, key: EffectKey, fields: ChargeFields): Act<PaymentIntent> =
    chargeOf(charge(stripeFor(env.stripe, fields.accountId), key, fields))

// What Stripe's answer means: an ordinary fun, which a test calls with an answer it makes (spec 16.1).
fun chargeOf(answer: Either<HttpFailure, PaymentIntent>): Act<PaymentIntent> =
    answer.fold(
        { failure ->
            when (failure) {
                is HttpFailure.NotSent -> Act.NotMade(failure.why)       // it never left
                is HttpFailure.Unknown -> Act.Unknown(failure.why)       // a 3xx, a 5xx, or it left and no answer came
                is HttpFailure.Unreadable -> Act.Unknown("Stripe charged, and ${failure.why}")   // a 2xx that cannot be read
                is HttpFailure.Refused ->                                // a 4xx: Stripe's own rules sort it
                    if (failure.status == 409 || stripeError(failure.body) == "idempotency_error") Act.Unknown("Stripe may have charged")
                    else if (stripeError(failure.body) == "card_error") Act.Declined("Your card was declined", stripeDetail(failure.body))   // fixed words: the page is public
                    else Act.NotMade("Stripe did not process it: ${failure.status}")
            }
        },
        { intent -> if (intent.status == "succeeded") Act.Success(intent) else Act.Declined(NEEDS_VERIFICATION_MESSAGE, "the intent is ${intent.status}") })   // a 3DS card

fun stripeError(body: Json?): String? = body?.at("error")?.string("type")
fun stripeDetail(body: Json?): String =   // Stripe's code and decline code, for ops
    "card_error ${body?.at("error")?.string("code") ?: "-"} ${body?.at("error")?.string("decline_code") ?: "-"}"
```

The binding sorts a call that gave no answer by how far it got and by
status alone, for every service and whichever call it was: never left
is `NotSent`; a 4xx is `Refused(status, body)`; a 2xx that is not a
JSON object is `Unreadable`, which a client also raises for an answer
that lacks, or holds in another type, what the service always sends;
a 3xx, a 5xx or no answer is `Unknown`, since an action may have
been done. What a refusal means is the client's: for Stripe a 409 or an `idempotency_error` may
have charged (`StripeQueues.kt`, DEV-714 there), a `card_error` is a
decline, and any other 4xx was not processed. An `HttpFailure` is one
call's, so a function that makes more than one call gives what the
whole came to, as an `Act` does. Agreed with Greg on 17 Nov 2026; one
type for both calls, `Unreadable`, and a 3xx as `Unknown` to `ask` too,
on 20 Nov 2026 (`decisions.md`, "Taken building `kogo.http`").

`prepare` and `record` hold a `Tx`, so neither can act. `act` is
handed no `Tx` and no `Db`, and Kogo has no globals (spec 7), so it
cannot reach the database. That it is called with no transaction open
is the runner's doing, and the checker holds the rest: without it,
`act` could write through a `Db` its environment held (spec 7.1 lets
an `action fun` use one), or through a prepared value that held
`prepare`'s `Tx`, already committed, as the sketch's `act` did. So
the checker refuses an effect's environment that holds a `Db`, a
prepared value that holds a transaction, by spec 15.7's rule for a
gate's answer, and a job's row that holds `next`'s (as the sketch
built it, about 30 / 15).

Kogo has no exceptions. What a throw from the Kotlin's `act` meant,
"back off and offer the row again", becomes two values beside
success, declined and not made: `NotYet`, not made this time since
the service never got to answer, and `Unknown`, it may have been made.
Each word is a fact about the write, and the runner fixes a move to
each (`spec/18-workers.md` 18.3; Greg, 2 Dec 2026, DEV-1449). So the
choice to try again is written where the Kotlin leaves it to whatever
throws. A binding turns its library's
error into the `Left` side once, in its Go; a bug there is a panic,
which the runner catches at the job's edge, as the server does at a
request's. A panic in `act` is `Act.Unknown`, since the write may
have been made, and the row is offered again under its key (as the
sketch built it; not taken: leaving the row claimed, which sends
again at every lease).

### Retry is each queue's stated choice

A third word for a binding, `repeatable`, was weighed and dropped.
Retry is not a property of the call: cusoon2's mail is not safe to
repeat and is retried without limit, since a second message is a
nuisance and a lost one is worse; its charge is safe to repeat under
its key and is never retried (DEV-714 there, 27 Sep 2026), since every
retry weighed had a silent double charge as its worst case. So each
queue states its attempts, with no default, as the Kotlin has it:

```kotlin
effect sendMail on outbound_message {
    attempts  unlimited    // mail: a second message is a nuisance, a lost one worse
    ...
}
```

- **`attempts` is a whole number of 1 or more, or the word
  `unlimited`**; `attempts 0` and a missing line are refused (Greg, 1
  Dec 2026). Not taken: a default, and no word, a large number
  standing for none.
- **The back-off is the Kotlin's**: 1, 2, 4 and 8 minutes, then every
  10 (Greg, 1 Dec 2026: he weighed 30 and did not ask for it).
- **A row retried without limit alerts nobody.** Mail leans on the
  outbox's daily report of what is unsent, as the Kotlin does; a panic
  in `act` on such a queue is offered for ever, and is seen there too.
- **An attempt is counted at each claim**, a replay's too, and the
  limit is read only after `Act.NotYet` or `Act.Unknown`, one count
  for both (Greg, 2 Dec 2026), as the Kotlin counts (as the
  sketch built it). So `attempts 1` does not bound the calls of `act`:
  a crash after `act` claims the row again when its lease ends and
  calls `act` a second time under the same key, and a refused
  `prepare` uses an attempt with no call. What `attempts` promises is
  how often the runner offers a row, and the key is what makes a
  second call safe. Not taken: a replay as the attempt that was cut
  short, which leaves the Kotlin. Reopened by Greg, 4 Dec 2026
  (DEV-1542): a bounded queue's row is claimed at most `attempts` plus
  one times, so at `attempts 1` it is replayed once and never twice,
  and `act` is called at most twice; stricter than the Kotlin.
- **A replay that `prepare` refuses may have made its write.** A
  replay is a row claimed before and never recorded, `claimed_at` not
  null as the claim reads it. If the world changed while it lay
  abandoned, as an invoice paid by hand, `prepare` refuses, but the
  first call of `act` may have charged the card. So on a replay a
  `Left` or a panic of `prepare` fails the row as `Failure.Exhausted`,
  outcome `Exhausted`, with its alert and recovery, and the cause
  `an abandoned claim's replay: prepare refused: <words>` (Greg, 3 Dec
  2026, DEV-1494's finding 2 and question 2 (a); DEV-1499). The Kotlin
  fails it as a quiet refusal (`JobQueue.kt`), and so did the runner.
  A row ops reset is a first attempt, since the reset clears
  `claimed_at`, and its refusal is a decline as before. So is a row
  backed off after `Act.Unknown`, since `again` clears `claimed_at`:
  it is not a replay, and its refusal at the next attempt is a quiet
  decline though the `Unknown` call may have made the write; DEV-1500
  holds that gap. Not taken: a
  replay that sends the first request again from the row (question 2
  (b)), which charges a card for an invoice already paid where the
  first request never left.
- The one second send of a keyed call on a dead connection is the
  binding's, inside one call ("What Go would decide, Kogo states").
- **What is left when an answer is lost** is listed once, as
  `spec/18-workers.md` 18.7, each limit with where it was last
  weighed: this section and "When a row fails" give the reasons as
  they were found, and that list is what a review or an attack is
  held to (DEV-1540).

### A key comes only from the runner

A `KeyedAction` is sent with an `EffectKey`, which the runner makes
from the effect's table and the row's id and hands to `act`. Its text
is one for every effect, `<table>-<id>`: the effect's table name
without its schema, a hyphen, and the row's id as Postgres writes it
as text, as `stripe_charge_job-0193a1f2-...`. No effect states a
prefix.

- A keyed call is reached only from an effect's `act`. A login or an
  outside step may `perform`; neither can charge a card. Three of
  Stripe's four calls are keyed in the Kotlin: the charge, and both of
  the card job's (`cusoon2-card-<id>` on making a customer and on
  attaching a card), so a replay makes no second customer.
- The key is not built by hand, as the Kotlin's is.
- A row has one key, so a replay after a crash sends the same one.
- **The keyed call has landed** in `kogo.http` (DEV-1482):
  `performOnce` takes the `EffectKey` and sends it as the
  `Idempotency-Key`, and only it takes a `KeyedAction`. `EffectKey`
  no longer gives its text, which went with this PR (PR 273), so no
  `act` can send the key by hand on a `perform`. cusoon2's draft logged
  a declined charge by it only because `Act.Declined` held no detail;
  it holds one since DEV-1483. Nothing checks that an `act` makes its
  keyed call once.
- **The Kotlin takes the text first**, to be confirmed safe before it
  changes (`doc/charge.md`, "What the Kotlin takes first"; Q8,
  `decisions.md`).

### Owed is the runner's rule

Each queue of the Kotlin says which of its rows are owed as a
fragment of SQL that the runner puts into its claim: mail's
`sent_at is null and (not_after is null or not_after > now)`, and
`stripe_card_id is null` and `stripe_charge_id is null`; and the
charge gives an order of its own, a waiting payer before an invoice
run. Kogo has no fragments, and the three say one thing: owed until
the result is recorded. So the runner's columns gain two, and a queue
writes no condition:

```
id, attempts, next_attempt_at, claimed_at, last_error, failed      -- the Kotlin's EffectFields
done_at       -- set by the runner in the transaction of record
not_after     -- null, or the time after which the write is not made; set by what inserts the row
```

- **Owed**, for every queue: `done_at is null and (not_after is null
  or not_after > now)`, with the runner's own rules for a lease, a
  back-off and a failed row.
- **The order is not the runner's**: the oldest `next_attempt_at`
  first, unless the queue says otherwise ("Soonest is each queue's
  stated choice" below).
- **A queue's own result stays**: `record` writes `stripe_charge_id`
  as before, and the runner no longer reads it.
- **The columns have types**, read from Postgres by the checker:
  `id` any type, held by the runner as the driver reads it and as
  text for the key and the alert, so a row is found by its index and
  not by `id::text`; `attempts` an integer; `failed` a boolean; the
  times `timestamptz`; and of them only `claimed_at`, `last_error`,
  `done_at` and `not_after` may be null, since a row whose
  `next_attempt_at` is null is never due (as the sketch built it).
- **The claim needs a partial index** on each effect's table, `where
  done_at is null`: on 200,000 done rows an idle claim took 11.4 ms
  without one and 0.02 ms with it. The slice that adds `done_at` in
  the Kotlin adds the index with it.
- **Rows due at one instant go by `id`**, so that a test under a fixed
  clock has one order.
- **A parked row is the application's to find.** A row that fails for
  good alerts ops; a row past its `not_after`, and a row backing off
  without limit, are left in its table, not done and not failed, and
  the runner never reads the first again. Nobody is told of either by
  the runner: an application that cares reports them itself, as
  cusoon2's outbox report does for mail, and the spec says so (the
  sketch's answer; DEV-1127's F).

In the Kotlin's runner (`runEffectQueue`) it is small: `done_at` is
one line beside `attempts = 0` where a done act is recorded, in the
one `update` that carries the queue's own columns; `not_after` is
only read, in the claim; three `owed` go, and the charge's `order`
goes by the column a waiting payer's row is stamped with where it
went by the customer's id ("Soonest is each queue's stated choice");
mail's
`sent_at` becomes `done_at`. That runner is not yet live, so no
finished row needs its `done_at` filled. Made in the Kotlin first,
under its tests. Weighed and not taken: a view for each effect that
holds its condition, one more object of the schema for each queue;
and a claiming statement of the queue's own, as a job's `next` is,
which has each author write the lease and the back-off again.

### Soonest is each queue's stated choice

Whether a row is done is a fact, and the runner holds it. Which row
goes first is a choice, and the Kotlin's queues make two: mail and
the card job take the oldest `next_attempt_at`, and the charge puts a
payer on the hosted page before an invoice run (`StripeQueues.kt`,
`order`). So, as with retries, the queue says:

```kotlin
effect chargeCard on stripe_charge_job {
    soonest   payer_waiting_since   // optional: rows with a time here go first, the soonest first
    attempts  1
    ...
}

effect sendMail on outbound_message {
    // no soonest: the oldest next_attempt_at first, as the Kotlin has it
    ...
}
```

- **With `soonest`** the runner orders by that column, rows with no
  value last, then by `next_attempt_at`. With none it orders by
  `next_attempt_at` alone.
- **The charge names a column of the application's**, a
  `timestamptz` that the hosted page's request stamps with the handed
  clock's time and an invoice run leaves null, so a waiting payer's
  row goes before an invoice run's, as the charge's own order has it.
  `payer_waiting_since` is a name for the sketches; the column and
  its name are cusoon2's to choose. It replaces the Kotlin's `order by
  stripe_customer_id is null desc`, and goes into the Kotlin first.
  A charge has no `not_after` ("An effect someone is watching"
  below). A waiting payer goes first within a tenant, not across all
  tenants, since a queue is served one row a value of `over` in a
  pass ("Over, then enter").
- **`not_after` means one thing for every queue**: the time after
  which the write is not made.
- **The checker holds**, by Postgres's answer, that the column is one
  of the effect's table and that it is a `timestamptz`.

Perhaps 10 lines of checker, 5 of runner and 20 of tests. Weighed and
not taken:

- **One order for every queue**, rows with a `not_after` first, as
  this section first had it. It was drawn from the charge alone. In
  mail a `not_after` marks a reminder, no use once its pickup has
  passed (`Outbox.kt`), so every reminder of a tenant would go before
  its other mail, a confirmation queued earlier included: a change to
  mail's order that nobody chose.
- **The name `first`**, which reads as a step the runner calls, as
  `enter` is, and does not say which end goes first; and **`order`**,
  which invites a fragment.

Agreed with Greg on 17 Nov 2026.

### The list of work

A queue is declared beside its functions, and a list says what a
worker runs.

```kotlin
// charge.kg
effect chargeCard on stripe_charge_job {
    over      activeTenants       // "Over, then enter" below
    enter     enterTenant
    soonest   payer_waiting_since
    attempts  1
    prepare   prepareCharge
    act       charge
    record    recordCharge
}

// notices.kg
job notifyBooker {
    over    activeTenants
    enter   enterTenant
    next    nextBookerNotice      // claims one owed row, or none
    run     sendBookerNotice
    failed  bookerNoticeFailed
}

// daemon.kg
work daemon alertedBy opsAlert {  // "An alert is the application's to send" below
    saveCard
    chargeCard
    frequently, platformDaily, tenantDaily
    runBatchJob
    notifyBooker, remindBooker
    notifyDriver, remindDriver
    warnAdmin
    chargeAndSendInvoice, resendInvoice, sendPaymentInvite
    sendMail
}
```

The work list names its alert in its head, `alertedBy`, and its
queues as a list, whose entries are separated by a comma, a new line
or both, as every list's are (spec 15.1; Greg, 19 Nov 2026, DEV-947).
A job's and an effect's parts are not a list: they stand one a line,
with no commas. They come in the order they run, and the checker
refuses any other: `over` and `enter` first, for a job and an effect
alike; then an effect's settings `soonest`, `attempts`; its steps
`prepare`, `act`, `record`; on failure `failed`, `recovery`. A job's
are `next`, `run`, `failed`, `recovery` after `over` and `enter`.
Agreed with Greg on 18 Nov 2026 (DEV-894), and `over` and `enter`
first on 1 Dec 2026. Perhaps 10 / 10.

The checker holds that:

- what `prepare` gives is what `act` takes, and what `act` answers is
  what `record` takes;
- `act` takes the environment, the key and the prepared value, and no
  transaction; the environment holds no `Db`, and the prepared value
  holds no transaction (gap 8);
- `over` and `enter` are both stated or neither, and `enter` takes
  what `over` lists;
- the effect's table has the runner's columns, by Postgres's answer
  (the Kotlin's `EffectFields`, written by hand for each table);
- `attempts` is stated, a whole number of 1 or more or `unlimited`;
- a column named by `soonest` is a `timestamptz`, by Postgres's
  answer;
- the properties of the row the steps take are columns of the
  effect's table, by Postgres's answer ("Over, then enter");
- no step of a job acts;
- every job states `failed`;
- an effect's and a job's lines are in the order they run;
- every `work` list is `alertedBy` a `fun` or an `action fun` that
  takes the environment and an `Alert`, and no transaction;
- a work list's environment holds exactly one `Clock`, which the
  runner reads the time from, with a code for none or two (the sketch
  finds it at run time and panics; the checker's rule is owed, about
  10 / 5);
- a queue's name is unique across the program; a queue stands in one
  work list, and a table under one effect (as the sketch built it;
  not taken: two effects on one table, which would share its rows and
  its keys);
- every `job` and `effect` is named in some `work` list. One that is
  not is refused, with a message that says to add it to a list, so no
  queue's rows pile up unserved and unseen. A declared queue cannot
  be parked switched off. Perhaps 10 / 10.
  Agreed with Greg on 17 Nov 2026 (`doc/lists-assessment.md`, choice
  D), over allowing it and never running it.

The compiler prints each queue with its kind, table, attempts and
soonest into a file that is checked in, as it prints the gates, and
under each the tables it reads, writes and locks (`doc/gates.md`,
"The table is printed"):

```
chargeCard     effect   stripe_charge_job   attempts 1
               soonest  payer_waiting_since
               runs     plain
               reads    booker, invoice, stripe_card
               writes   invoice, mail_job, payment
               locks    invoice
               acts     stripe.charge
notifyBooker   job
               runs     plain
               reads    booker, booking
               writes   booking, mail_job
               locks    booking
               asks     google.placeDetails (in transaction)
```

- **A queue has one set of lines**, over every function it names
  that holds a transaction: `over`, `enter`, `prepare` and `record`,
  or `over`, `enter`, `next` and `run`. Which step touches a table is in the code. `act` holds no
  transaction and adds no table: what it calls is on the `acts` line
  (`doc/gates.md`, "The table is printed").
- **An effect's table is on its first line, and below only where the
  effect's own functions touch it.** The runner claims and marks its
  rows in Go, which the SQL pass never sees, so the lines are what the
  queue's own functions touch: the printer adds nothing for the
  runner's claim, and removes nothing the code does. A job
  claims its row in `next`, which is Kogo, so its table is in the
  lines.
- **A job's `locks` may nearly repeat its `reads`**: cusoon2's daemon
  locks every row it reads, `for share` unless told `for update`.

Weighed and not taken: lines for each step, up to nine a queue, where
a queue has no part shared as a gate is; no tables for queues, which
leaves the unattended writes out of the file; and the printer adding
an effect's table to the lines, which has the file state what
Postgres did not report.

The runner is hand-written Go in this repo, beside the request's
handler: claiming, leases, backing off, parked rows, alerts, and a
loop for each queue.

### Each queue is served on its own

The Kotlin's daemon does one thing at a time, and its two lanes exist
to work round that: the urgent one, saving and charging a card, is
swept before and after each unit of the other (`daemon.kt`,
`DaemonPass`). It is a soft priority. A send to a slow SMTP server
still holds a payer's charge, and the Kotlin says what would end it:
"give the urgent lane its own thread." A payer watching the page
is told "Timed out" when the charge comes late, so the wait is felt.

So the runner gives every queue a loop of its own: claim one row, do
it, and again, waiting a little when there is none. No queue waits
for another, and the `work` list above is a
list whose order means nothing. There are no lanes, no sweep and no pass.

- **What the Kotlin needs of one thing at a time still holds**, since
  both of its notes are about one queue. The lease "is safe only
  because one daemon thread claims, sends and records one row at a
  time" (`JobQueue.kt`), or a second worker takes a slow send's row
  for abandoned. And "two concurrent jobs for one card can still both
  insert" (`StripeQueues.kt`): both are the card queue's, served one
  after the other.
- **A queue has one worker, and the runner holds it** (gap 6). Without
  either half a second runner takes a slow `act`'s row when its lease
  ends, `act` and `record` each run twice for one row, and the slower
  result is written over a row already done, as on the sketch. So the
  runner takes a lock for each queue that a second runner waits on,
  and `record`'s transaction writes only a row still held by the claim
  it served, not done and with its `claimed_at` unchanged (the
  sketch's answer's mend, built by DEV-1435). The lock is a
  session-level advisory lock that a queue's loop holds on a
  connection of its own, outside the pool, so no transaction and no
  connection of the pool is held while an `act` is out; a row gone
  when `record` comes is logged as one another claim holds, and
  alerts nobody (`decisions.md`, DEV-1435). Postgres releases the
  lock when that session ends, so the loop asks before each pass
  whether it lives, and takes the lock again when it does not
  (DEV-1572). It is met when the first
  queue is served from Go beside the Kotlin's daemon.
- **A handle's own timeout is shorter than the queue's lease**, which
  `main` sets, and the spec says so (Greg, 1 Dec 2026), so a row is not
  taken for abandoned while its call is still out ("One deadline at
  the outer edge").
- **`soonest` stays**, and orders the rows of one queue for each value
  of `over`; a queue is served one row a value in turn.
- **A deadlock between two queues can now happen**, and the runner
  runs the transaction again (`doc/gates.md`, "Two kinds of
  transaction").
- **Each busy queue holds a connection**: up to 16 for cusoon2, where
  the daemon holds one.
- **Idle queues ask more than the pass did.** The Kotlin waits at
  most 0.2 seconds when there is no work, and reads its tenants once a
  pass. Each queue asks `over` for itself and enters and asks once for
  each value: measured on the sketch, 5 statements and 6 transactions
  for one idle queue over two values, so about 13 more a round for
  cusoon2 than the Kotlin's one read of tenants. Told to Greg and
  accepted, 1 Dec 2026.
- **A queue's test serves it through the runner's own code**:
  `serve(db, env, queue)` is one pass of one row on the transactions
  the loop opens, in a test that commits (`doc/tests.md`, ruled by Greg
  on 1 Dec 2026; gap 3). The same entry serves one row of a queue for
  the side-by-side run below.

**It is made in Go alone, and the Kotlin's daemon stays as it is.**
What goes into the Kotlin first is what the side-by-side run would
see: the schema, a statement, a result. This changes when a row is
served and nothing of what serving it does, and the runner is new Go
and no port. So the two differ in timing, a difference Greg accepted
on 17 Nov 2026. What the Kotlin would have shown is that no two
queues rely, unsaid, on not running at once: the card job and a
charge for one booker, say. That was not established. The daemon's
functions lock what they read, since requests run beside them, which
suggests they are written for company and proves nothing. So before
the runner replaces the daemon, one test runs every queue side by
side over a seeded database and one at a time over a copy of it, and
the rows must be the same.

Weighed and not taken: the two lanes as Kogo's words, which fixes
their number and names them for cusoon2's daemon; lanes as rows of
the application's own naming, in order of priority, with the sweep
stated in the spec, which is three rules for what one sentence now
says; and a pool of workers over all the queues, which needs a
priority again once the pool is full. Agreed with Greg on 17 Nov
2026.

### When a row fails

Two things are the queue's own when a row fails for good: what to
write so that the customer's page says something true, and what to
tell ops. The Kotlin's runner marks the row and calls two functions
of the queue in that transaction: `failed` and `recovery` for an
effect, each optional, and `failJob`, required, and `recovery` for a
job. Mail
has the words alone, saving a card the writes alone, the charge both.
The forms take the same two:

```kotlin
effect chargeCard on stripe_charge_job {
    over      activeTenants
    enter     enterTenant
    attempts  1
    prepare   prepareCharge
    act       charge
    record    recordCharge
    failed    chargeFailed        // optional: the queue's own writes when a row fails
    recovery  chargeRecovery      // optional: the words for ops, or null for the runner's own
}

fun chargeFailed(tx: Tx, env: Env, row: StripeChargeJob, why: Failure) { ... }
fun chargeRecovery(tx: Tx, env: Env, row: StripeChargeJob, why: Failure): String? = ...
```

`Failure` is a sealed type beside `Act`, with the Kotlin's four
cases: declined, not made, attempts exhausted, and done but not
recorded (`Failure.Declined`, to match `Act.Declined`: Greg, 2 Dec
2026). A `Left` from `record` is `Failure.Unrecorded`: it is how
`record` reports an event that is nobody's bug, as an invoice voided
while its card was charged, and it alerts. A `Left` from `prepare`
stays a refusal; a broken invariant there, as a tenant with no
Stripe account, is a panic, which fails the row as not made. That is
on a first attempt; on a replay both fail the row as exhausted
("Retry is each queue's stated choice"). A panic
in any step is a bug the runner survives, never a way to report an
outcome (agreed with Greg on 18 Nov 2026; `doc/charge.md`, Q6). Both
functions run in the transaction that fails the row,
after the runner has marked it, and their statements count in the
queue's printed lines. A decline alerts nobody.

**A `Left` or a panic undoes its step's writes** (gap 4). The
Kotlin's steps threw, which rolled their transaction back; a Kogo
`either` that raises after an `execute` has still executed, and the
sketch found a refused `record` that left its column written on the
failed row. So `prepare` and `record` each run in a savepoint of
their transaction, which a `Left` or a panic rolls back before the
runner marks the row (as the sketch built it). `failed` and
`recovery` run in a savepoint too: where they panic the row is
failed all the same, and the alert says so, a refusal's included
(not taken: rolling the failure back, which offers the row again).
The spec states the rule, since `record` is the designed case of
`Failure.Unrecorded`.

**A step with no row to fail**, a `next`, `enter` or `over` that
panics, is logged, alerts nobody, and its queue waits 10 seconds
before its next pass, unless another value of its `over` was busy in
that pass (as the sketch built it; not taken: an alert with no row,
or a wait whatever else the pass did, which has one value's bug pace
every other value to a row each 10 seconds). A
deadlock or a serialization failure runs its transaction again
without limit (not taken: a count, after which a job's row would be
failed for a conflict); `act` is never run again for one. Where a queue gives
no words the alert carries none, and the statement that resets the
row beside it ("An alert is the application's to send"). Weighed and
not taken: one function that writes
and gives the words, which leaves the Kotlin's shape and makes words
for a refusal that are thrown away; and `record` taking every
outcome, which loses the fit of `act` to `record`.

**A job states `failed`, and must.** A job's rows are the
application's, found by its own `next` (the booker notice's is a
status column of `booking`), so only the queue knows how to mark one
so that `next` stops finding it. Without that, a job that panics is
claimed again on every pass and alerts ops each time. The Kotlin
requires it for this reason (`failJob`, `JobQueue.kt`). After a
panic the runner rolls back, calls `failed` in a fresh transaction,
commits, and then alerts ops:

```kotlin
job notifyBooker {
    next    nextBookerNotice
    run     sendBookerNotice
    failed  bookerNoticeFailed      // required: marks the row so next no longer finds it
}

fun bookerNoticeFailed(tx: Tx, env: Env, job: BookingIdent, why: String) {
    tx.execute(sql"update booking set booker_notified = 'FAILED' where id = ${job.id}")
}
```

The checker holds that every job states it, taking the job's row
type and the reason; that it stops `next` finding the row is a
test's, a plain `test` that calls `next` and `failed` by hand
(`doc/tests.md`). A `failed` that does not stop it is a bug the
runner outlives (gap 7): on the sketch it sent 2,941 alerts in one
second, as fast as the loop turned. So a queue's loop waits, as it
does when idle, after a job's row fails (the sketch's answer's mend,
built by DEV-1435). An effect's `failed` stays optional, since the runner marks
its rows in its own columns; `recovery` stays optional for both.
Perhaps 10 lines of checker. Agreed with Greg on 17 Nov 2026.

The safety does not rest on the list: no action in a transaction, and
a key only from the runner, hold however queues reach the runner. The
list adds the fit of the three steps, the table's check and the one
screen. It is built after the request side.

### An alert is the application's to send

The Kotlin's runner tells ops when a row fails for good: an email
sent straight to SMTP, not through the outbox, to
`deployment.operators`, once the transaction that failed the row has
committed, "so the alert never holds a connection open on SMTP and
never rolls the failure back" (`JobQueue.kt`). It is best effort: a
send that fails is logged. Kogo's runner cannot know that an alert is
an email, who the operators are or how the application words it. So
the runner says when and hands over what it knows, and a function of
the application's says where it goes and how it reads:

```kotlin
// daemon.kg
work daemon alertedBy opsAlert {
    saveCard
    chargeCard
    ...                           // as in "The list of work"
}

// The runner's package, kogo.work. table, id and reset are an effect's.
data class Alert(val queue: String, val table: String?, val id: String?, val row: String,
                 val cause: String, val recovery: String?, val reset: String?)

// The application's.
action fun opsAlert(env: Env, alert: Alert): Either<SmtpFailure, Unit> =
    env.smtp.send(eml(opsMail(env.operators, alert)))
```

- **The runner decides when**, as the Kotlin does: after the commit
  that failed the row, for a failure that is not a refusal, and after
  a job's `failed` has committed.
- **A row's serving gives its alert back, and the loop sends it.**
  Serving one row answers its outcome and the `Alert`, null where
  nobody is told, and the queue's loop hands that to the list's
  function. A test reads the alert through the same code, and there
  is no alert function for it to replace (`doc/tests.md`; DEV-1141's
  run 1, kept by Greg on 1 Dec 2026).
- **The function is a `fun` or an `action fun`**, and takes the
  environment and the alert and no transaction, so it may send at
  once (Greg, 1 Dec 2026; gap 9). It answers `Either<E, Unit>`.
- **It is best effort.** Where it answers a failure or panics the
  runner logs that and carries on: the record of the failure never
  rests on it.
- **Every `work` list names one, with no default.** A worker with
  none would fail rows in silence; an application that wants silence
  writes a plain `fun` that does nothing, where it is seen. Not taken:
  an `action fun` alone with spec 7.1's `idle-action` excepting it,
  since an `action fun` that acts on nothing is refused.
- **`id` is a `String?`**, as Postgres writes the row's id, since a
  table's id need not be a `Uuid`, **and `row` is the row's text**, so
  ops can read what failed without a query (as the sketch built it;
  DEV-1127's C).
- **The runner hands over what it knows, not words.** `recovery` is
  the queue's own words where it gave any; `reset` is the statement
  that resets an effect's row, which the runner knows; the sentence
  round them is the application's. It names no time, so a reset row
  is due at once: `update <table> set failed = false, attempts = 0,
  claimed_at = null, last_error = null where id = '<id>'` (as the
  sketch built it; not taken: `next_attempt_at = now()`, the
  database's clock). The statement has `act` called again, so a
  queue's recovery words say when it is safe to run.
- **The words and the statement meet in the alert function.** A
  queue's recovery words refer to "the reset statement below", and
  the alert function prints `alert.recovery` and then `alert.reset`,
  so the statement has one source, the runner (Q11, `decisions.md`).

It is what the Kotlin does, so nothing goes into the Kotlin first.
Perhaps 15 lines of checker, 15 of runner and 20 of tests. Weighed
and not taken: each queue's `failed` queuing the alert as mail, which
needs no form and outlasts an SMTP server that is down, but makes
"every failed row alerts ops" a habit of 16 queues, and writes a row
the Kotlin does not; and the runner sending the mail, which puts the
operators and the wording in Go. Agreed with Greg on 17 Nov 2026.

### Over, then enter

cusoon2's daemon binds each active tenant in turn and asks each queue
for work, because under row-level security an unbound transaction
sees no rows (`doc/plans/tenant-job-tables.md` there, agreed 3 Sep
2026). Kogo has no "for each", and the runner cannot know what a
tenant is. So a queue that needs it names two functions, `over` and
`enter`, as the first two lines of its block, a job's and an
effect's alike (Greg, 1 Dec 2026; gap 1):

```kotlin
effect sendMail on outbound_message {
    over      activeTenants     // fun activeTenants(tx: Tx, env: Env): List<Uuid>
    enter     enterTenant       // fun enterTenant(tx: Tx, env: Env, tenant: Uuid)
    attempts  unlimited
    prepare   prepareMail
    act       send
    record    recordSent
}
```

- **`over` names a fun `(tx, env): List<V>`, `enter` a fun `(tx, env,
  value: V)`.** A queue states both or neither, and `enter` takes what
  `over` lists. An application with no row-level security writes
  neither, and its queue is served from the whole table.
- **The runner asks `over` in a transaction with nothing entered**,
  then for each value enters it and looks for that value's next owed
  row, one row a value in a pass. It enters again at the start of
  each later transaction of the row: before `prepare` and `record`, a
  job's `next` and `run`, and `failed` and `recovery`, a job's
  `failed` included. What `enter` sets ends with its transaction, and
  the runner reads the row after it, so a step cannot enter for
  itself; the Kotlin's `withRow` binds the tenant each time
  (`JobQueue.kt:385`).
- **A flood in one value's queue delays another value by at most one
  row a pass**, as the Kotlin's `DaemonPassTest` pins. There is no
  order across values, so `soonest` orders the rows within one.
- **Nothing holds `over` to a table with no row-level security.** An
  `over` that reads a table under a policy gets an empty list, the
  queue is never served, and nothing says so. The spec says it; Greg
  was told it is not held. cusoon2's daemon reads its tenants from a
  table with no policy.
- **cusoon2's own binding of a tenant is marked** (`@BindsTenant`)
  and takes no environment, so its `enter` is a two-line fun of the
  queue's file. Whether a list that names a marked fun counts as a
  use of it is the build's to say.

The row the steps take is a data class the application declares,
and the runner fills it from the effect's table by id, locked, in
each of the row's transactions after `enter`: the compiler builds the
`select` from the class's properties by the same rule, the SQL pass
checks it against Postgres, and the emitter writes its text and scan
into the queue's entry; the runner adds `where id = $1 for update`,
naming only its own column (as the sketch built it; not taken: a
parameter in the statement the compiler builds). It is plain columns
of the effect's own table, with no join and no expression; anything
more is a query in the step. So the runner's hand-written Go names
only its own columns and the names an effect's declaration states.
Agreed with Greg on 18 Nov 2026 (`doc/charge.md`, Q13; the seam is in
`decisions.md`).

A job claims in its own `next`, entered, and takes its value's oldest
owed row as its SQL says.

Weighed and not taken:

- **`over` and `enter` stated once in the work list's head**, for the
  thirteen of cusoon2's sixteen queues that would state the same two
  lines: Greg kept them on each queue (1 Dec 2026), so a queue reads
  whole where it is declared.
- **A view across tenants that the runner claims from, `find`, and
  fairness by a column of it, `fair`**: agreed on 17 Nov 2026 and
  dropped on 23 Nov, when the loop over tenants was kept ("A worker
  keeps the loop over tenants", `decisions.md`). Held against all
  sixteen queues, `find` needed nine views that pass row-level
  security, where the design had counted three.
- No fairness, the oldest first for every queue, which drops what the
  Kotlin has a test for where a flood is felt, in mail; the daemon
  seeing the job tables across tenants, which needs a second role or a
  switch and shows every column; and a function of the application's
  that claims the row, which puts the rule for what is owed back into
  each application's SQL.

## Time limits

A timeout is a budget that something outside the call sets: whoever
waits, and whatever is held open meanwhile. cusoon2 has several, one
inside another, tuned by hand in `UpstreamTimeouts` and held together
by a comment: Stripe's 5 and 30 seconds sit inside the browser's 40;
Google's 45 inside the 60 after which Postgres ends a session idle in
a transaction. Each step's timer restarts, so a whole-call deadline
was added by running the call on a thread and abandoning it.

### One deadline at the outer edge

Whoever waits sets the limit once, and each call inside has what is
left of it. An inner budget is never longer than its outer one, since
it is the same clock. Kogo code writes no timeout and sees no timer:
the handle carries the deadline (spec 13), and Go ends a call cleanly
when it passes.

| Outer edge | Its limit | Set by |
| --- | --- | --- |
| a request | how long its caller waits | one option of the handler, in `main` |
| a transaction | Postgres's limit on a session idle in one | read from the database at start |
| an effect's `act` | the runner's lease on the row | the runner, for each queue |

- A lookup in a transaction has the less of the request's time left
  and the database's limit, with a margin, so it cannot outlast its
  session.
- An action in an outside step has the request's time left.
- An action in `act` has its handle's own timeout, which `main` sets
  and which is shorter than the queue's lease, so a row is never taken
  for abandoned while its call is still out: the Kotlin only warns of
  this. The spec states that rule (Greg, 1 Dec 2026). A handle is made
  once in `main` and knows nothing of the call it serves, so no path
  leads from the lease, or from a request's limit, to one call; a
  deadline for each call is the same gap as an application's log line
  with no request id, and both wait for the review after the port is
  code complete (DEV-1424). Not taken now: the lease handed down to
  `act`'s handle, which has no design.

Nothing is set for Stripe, Google or mail. What is left as a number
is how long a request may take, each queue's lease and each handle's
timeout.

### The rare case takes the common path

A timeout almost never happens, so it has no path of its own.

- A lookup that runs out of time is a failed lookup: a `Left` like any
  other, which its caller must handle.
- An action can run out of time after it has left, so a failure has
  four cases, `NotSent`, `Unknown`, `Refused` and `Unreadable`, and a
  `when` over them covers all four or does not compile. The binding
  knows the case by how far the call got.
- A request whose own time runs out is answered 503, as one whose
  reruns run out is today.

### An effect someone is watching

A charge is not stamped with a `not_after`: agreed on 17 Nov 2026,
withdrawn for the charge on 18 Nov because each of its consequences
was a gotcha of its own ("simple", `decisions.md`; `doc/charge.md`,
Q1 to Q5). The charge is as the Kotlin's, so a payer told "Timed out"
when the daemon is down or backed up may be charged later, as in
production today. The order is kept: a waiting payer goes before an
invoice run ("Soonest is each queue's stated choice").

The direction is unchanged: the request runs the effect itself in an
outside step, with the daemon as the net for a process that dies,
which ends the polling and needs no stamp. It is a change of
behaviour for after the port.

## Hand-written Go

It is part of Kogo, as `doc/design.md` has the prelude and the
handler. This adds the runner (about 500 lines in the Kotlin), the
HTTP binding (150 to 250 lines by the survey's guess) and mail. PDF
is cusoon2's extension, and its Go is cusoon2's.
The prelude and `rt` are about 2,150 lines today, with 1,170 of
tests.

What goes in Go is what another application of this shape would need
unchanged: leases, backing off, HTTP, reading JSON. What knows what a
booking is goes in Kogo. To write the runner in Kogo the language
would need to catch a panic, loop for ever, keep a timer and build SQL
over a table's name, each of which it leaves out on purpose. It is
the base everything trusts, and has the heaviest tests.

That rule is for Kogo's own Go. An application's own Go, an extension
or its `main`, is held by the seam's rule in `decisions.md` (17 Nov
2026): Kogo for what touches the database, acts outside or decides
who may do what, and Go for pure code at the edge where it is clearly
simpler, such as a route's translation.

Earlier drafts called it "code Greg does not read". Greg, 17 Nov
2026: that is no hard rule. Agents write it and review it, and he
will glance at it. The line between Kogo and Go does not rest on who
reads: what moves into Go leaves the checker's sight, so it has no
`action fun`, no proofs and no printed table, whoever reads it.

### How it is tested

Until now this Go was the easy kind to test: the same input gives the
same output. A runner with leases, a back-off and deadlines, and a
binding that sorts a failure by how far a call got, are the hard
kind: time and failure in the middle. The handler shows the trouble
already: it decides that an operation's reruns have run out by
reading the system clock itself (`prelude/kogo/rpc/rpc.go`), so a
test reaches its 503 only by waiting.

- **This Go keeps spec 7 itself.** It reads the time, and waits, only
  through what it is handed, and reaches the database and the network
  only through what it is handed. The runner's own SQL takes the time
  as a parameter and never says `now()`, as the Kotlin's runner does.
  `newId()` is the one exception it uses.
- **To open its transactions the runner takes a `Db` and nothing more;
  beside it, the environment, how to wait, and the logger `main`
  makes** (`doc/design.md`, the logger). A test and the program run
  one code path, so what differs between them is handed (DEV-1141's
  run 1, kept by Greg on 1 Dec 2026): its transactions are opened
  through the `Db`, which in a test commits on the test's own
  database; the time is the environment's one `Clock`, so a test that
  moves it moves the runner's (the sketch's runner had a clock of its
  own, and its own driver moved one and left the other); and a row's
  serving gives its alert back, so nothing of the application's is
  replaced in a test. The queue is a value, `Queue<E>`, typed by its
  environment. The wait between idle passes is handed to the loop
  alone, which a test does not run.
- **Every boundary can be made to fail in a test.** The clock is
  moved; the service is a local server that misbehaves on purpose
  ("What Go would decide, Kogo states"); and the runner's steps are
  called one at a time, so a test stops between `act` and `record`
  and stands in for a crash.
- **The spec states the runner's rules, in prose**: the eight or ten
  an author relies on. When a row is owed; what an attempt is; when
  `failed` and the alert are called; that a crash between `act` and
  `record` sends again under the same key; that a row past its
  `not_after` is never acted on, which mail's reminders use.
- **The full list of cases lives once, in Go**: a test over a table
  whose rows read as sentences, which Greg can glance at and an agent
  reviews against the spec's rules:

```go
{"act success, record commits: done_at is set", ...},
{"act declined: the row is failed and nobody is alerted", ...},
{"the process dies after act, before record: claimed again when the lease ends, same key", ...},
```

Changing the handler's reads of the clock is perhaps 10 lines; the
table is perhaps 25 rows, written before the runner is. Weighed and
not taken: the cases as a table in the spec with a test named for
each row, two copies of one thing and a rule to keep them in step,
proposed while the Go was to go unread; and Go's own fake time for
tests (`testing/synctest`, in the pinned Go), whose documentation
says to keep off the network and outside processes, where the
runner's tests need Postgres. Agreed with Greg on 17 Nov 2026.

How an application tests its own queues is `doc/tests.md`: a test
that commits, `serve` through the runner's own code, a stand-in for
the service, and a fixed clock in the environment (Greg, 1 Dec 2026).
A call that times out is a stand-in's `silence()`, ended at the
handle's limit.

## What it would change in the spec

- **13:** an outbound binding that changes something says `action`,
  and is an `action fun`; any other says nothing. Application code holds no
  `external`, as now.
- **12, the prelude:** `kogo.http`, and `Act` and `EffectKey` with
  the runner's package. A handle's failure is its own package's:
  `HttpFailure` in `kogo.http`, mail's in `kogo.mail`.
- **13:** an application's extensions: bindings with no effect, each
  marked, read from a directory it names.
- **10.4 and 3:** `bytea` maps to `ByteArray`, which has no
  operations and no `==`; the one array.
- **12, the prelude:** `kogo.mail`.
- **A new section:** `job`, `effect` and `work`, stated with the
  other lists by one rule and one table of roles (`doc/lists.md`),
  owed by the runner's build:
  - the three forms' grammar, with `over` and `enter` first, both or
    neither, and `attempts` a whole number of 1 or more or
    `unlimited`; a queue's name a value, `Queue<E>`, unique in the
    program, in one work list, a table under one effect;
  - in the table of roles, `over` a new role; `failed` and `recovery`
    two rows each, a job's taking a `String` and an effect's a
    `Failure`; the alert a `fun` or an `action fun` answering
    `Either<E, Unit>`;
  - the runner's rules in prose: owed, with `not_after`; the order,
    `soonest` and the tie by `id`; what an attempt is, and that it does
    not bound the calls of `act`; the back-off; the lease and the one
    worker a queue; that a `Left` or a panic undoes its step's
    writes; what a panic means in each step; when `failed`,
    `recovery` and the alert are called; the same key after a crash;
    the rerun on a conflict; the transaction each step is given; that
    `act` reaches no database; that a parked row is the
    application's to find; that nothing holds `over` to a table with
    no row-level security; that a handle's timeout is shorter than the
    lease;
  - one `Clock` in a work list's environment, which the runner reads,
    with a code for none or two;
  - the effect's row, read by a statement the compiler builds; the
    runner's columns, their types, which may be null, and the index
    the claim needs;
  - how a work list names a queue of another package;
  - the error codes the sketch's checker gives: `part`,
    `part-order`, `unserved`, `no-alert`, `alert`, `act`, `prepare`,
    `record`, `failed`, `recovery`, `next`, `effect-table`,
    `effect-row`, `soonest`.
- **12, the prelude:** `kogo.work`: `Act`, `Failure`, `EffectKey`,
  `Alert`, `Outcome`, `Served` and `Queue<E>`; and the keyed call in
  `kogo.http`, landed with DEV-1482.
- **16:** the test of a queue, `serve` and `serveEach`, with the
  runner's build (`doc/tests.md`); in 12, both in `kogo.test`; in
  16.1, an action runs inside `serve`, though a test calls none.
- `doc/design.md`: "Not designed, on purpose" loses workers, and the
  timeouts of outbound calls.

## Open

- The name of the column a waiting payer's charge is stamped with:
  cusoon2's to choose. `payer_waiting_since` is the sketches' name.
- Reading Postgres's idle limit at start, as the role is set there.
- What sits behind cusoon2's PDF extension: a small writer of its
  own, or a wrapped library.
- A hash in the prelude. The run sheet's job keeps a SHA-1 of what it
  last sent, to see a change (`daemon.kt`, `sha1Hex`); Kogo has none.
- Whether "an `act` makes one outside call" is held by a check
  (found on 20 Nov 2026). The name of `Act.Unknown` and the three
  `Refused` closed on 2 Dec 2026: mail's send that never left is
  `Act.NotYet`, and the customer's no is `Declined` on both sides
  (DEV-1449).
- Found by the sketch, not in the design: a step that panics while a
  row is being failed. A row deleted while its `act` is out is logged
  and alerts nobody, as one another claim holds (DEV-1435).
- The runner's columns are one list, `work.Columns` in the runner's
  Go, which the checker reads (DEV-1436).
- The printed table of queues, the reset and release statements as
  bindings, and the side-by-side run of every queue were not built by
  the sketch, and have no more design than this file's.
