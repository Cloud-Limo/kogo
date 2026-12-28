# Kogo v0 specification: operations

## 15. Operations

An operation is a function that a browser calls: JSON in, JSON out. A
program names its operations in an `api` list, and from the list the
compiler writes the server's table and the browser's TypeScript types.

```kotlin
api ops checkedBy fromOurPage {
    me             ungated
    updateJob      ungated
    completeLogin  ungated
}

fun updateJob(tx: Tx, env: OpsEnv, request: Request, input: UpdateJobInput): Either<String, DriverJob> = either {
    val driver = requireDriver(tx, request).bind()
    val job = requireJob(tx, driver, input.number).bind()
    ensure(job.state != JobState.Complete) { "This job can no longer be changed." }
    tx.execute(sql"update job set driver_notes = ${input.notes} where id = ${job.id}")
    DriverJob(job.number, job.state, input.notes)
}
```

### 15.1 The list

```kotlin
api desk checkedBy fromOurPage {
    unpaid       gatedBy atDesk
    markPaid     gatedBy atDesk
    testPrinter  gatedBy mayPrint
    looks        ungated
}

api hooks unchecked {
    forgetLooks  ungated
}
```

- `api name checkedBy check { rows }` is a top-level declaration, the
  third thing Kogo adds to Kotlin. Its words are bare: `api`,
  `checkedBy`, `unchecked`, `gatedBy` and `ungated` are names
  like any other elsewhere, a fun's in a list among them.
- Every fun a list names is a top-level fun in scope where the list
  is written, its own package's or an imported one, and one fun: not
  two funs of that name in scope.
- The head names the list's check, `checkedBy f`: the fun that is to
  run before every row of the list, ungated ones included. A list
  with no check says `unchecked` in its place, and is served to no
  browser: its table is a Go type that the server's handler does not
  take. A head with neither is a compile error.
- A row is an operation and who may call it, in one of two forms.
  With what the operation's fun is (15.2), that is four kinds. Take
  the first that does the job:

  | The operation | Write | Transactions (15.3) | May ask outside | May change outside |
  | -- | -- | -- | -- | -- |
  | reads and writes our database | `op gatedBy gate` | one: the gate, then the work | in the gate or the work; the transaction waits | nowhere |
  | changes something outside and writes nothing of ours | `op gatedBy gate`, with `op` an `action fun` | one for the gate; none for the work | anywhere | in the work |
  | finds out who is asking itself | `op ungated`, taking a `SerializableTx` or a `Tx` | one | in it; the transaction waits | nowhere |
  | finds out who is asking itself, and must keep a write after a refusal or write what an action answered, or asks outside with no transaction open | `op ungated`, taking a `Db` | its own, each a `db.tx` | anywhere | between its transactions |

  - A change outside that can wait, or must not be lost, is not made
    by the request: the operation writes a row, as the first line
    does, and what serves that row makes the change later.
  - An operation that must ask outside asks in its transaction and
    keeps its gate: the first line. The transaction and its
    connection wait for the answer, and a rerun asks again. Where
    many requests would wait so at once, as a search box asking on
    each keystroke would, write the last line: ask between two
    transactions, and find out who is asking by hand.

  A row that neither names a gate nor says `ungated` is a compile
  error, and so is a row with any word after its gate or `ungated`:
  the error says what a row is.
- A list's rows are separated by a comma, a new line or both, as
  Kotlin separates a collection's, with a comma allowed after the
  last. A row stays on one line: a line that begins with `gatedBy` or
  `ungated`, or with a gate's name, is a compile error that says
  which row to move it onto. A line that begins with one of the two
  words and goes on with `gatedBy` or `ungated` is the row of an
  operation of that name.
- An operation's fun's name is its name on the wire, so a list holds
  no operation twice. A fun may stand in more than one list, and a
  gate that reads no input in more than one row (15.2).
- A list names at least one operation. Its name is its TypeScript
  file's (15.6), so no two lists of a program have one name, or names
  that differ only in case, which are one file where case is ignored.
  No list is named `outcome` or `Outcome`, whose interface would take
  the answer's type's name.
- Each of these is an ordinary fun: any code may call it, and nothing
  but the list marks it.
- `kogo check`, `kogo ts` and `kogo emit` read every form.

### 15.2 The shapes

Each fun a list names has the shape of its place in the list. Every
one returns an `Either` whose `Left` is a refusal in words, or, for
an operation, a `Refused` that names the box it is about:

| Place | Parameters, in this order | Returns |
| --- | --- | --- |
| the check | a `Tx`, the environment, a `Request` | `Either<String, Unit>` |
| a gate | a `SerializableTx` or a `Tx`, the environment, a `Request`, and the operation's input if it reads it | `Either<String, P>`, with `P` its answer: a call (15.7), or facts |
| gated work, the `op` of a gated row | the environment, what its gate answers, the input | `Either<String, A>` or `Either<Refused, A>` |
| an ungated operation | a `SerializableTx`, a `Tx` or a `Db` (15.3), the environment, a `Request`, the input | `Either<String, A>` or `Either<String, Reply<A>>`, or either with `Refused` on the left |

- The environment is one type of the application's, the same for
  every fun of a list, its check and gates included: a data
  class of what lives as long as the server, the clock, the log and
  the handles of outbound calls (sections 7, 12 and 13). Every
  request reaches what it holds, so it holds, anywhere in its type,
  no function, no `Db` or `Tx`, and no data class but itself whose
  constructor is marked, private or internal; else the list is a
  compile error, `env-holds`, that names the property. The type is
  read through a nullable, type arguments, a data class's and an
  interface's properties and a sealed interface's variants. What a
  value holds behind an interface is not seen.
- A `Request` is `kogo.rpc.Request` (`prelude/rpc.kg`): the caller's
  cookies, headers and address.
- The input is a wire type (15.4), or `Unit` for none, and `A` is a
  wire type, or `Unit` for an operation with nothing to say.
- What one fun answers, the next takes. What gated work takes second
  is the very type its row's gate answers; the input of a gate that
  reads one is the operation's input type. Anything else is a compile
  error.
- A gate reads and decides; it does not write. A statement that a
  gate reaches, in its own body or through the funs it calls or names,
  and that inserts into, updates or deletes from a table or a view is
  a compile error, `gate-writes`, and so is one that locks rows (`for
  update`, `for share`) where the gate takes a `SerializableTx`; a
  gate on a `Tx` may lock. A utility statement, as `truncate` or
  `lock table`, is `sql-utility` wherever it is (10.7), a gate's
  included; a gate binds the tenant, a setting, with `set_config`.
  Postgres
  says what each statement needs of each table, as it types the
  statement (section 10). It does not say what a function the
  statement calls writes, nor `nextval`: 15.3. A call of an
  interface's fun reaches every override of it, in each type that
  implements the interface, as the printed table's lines do (15.8).
- A gate that reads no input may stand in many rows, whose operations
  have no gate of their own. A gate that reads an input stands in one
  row of a list.
- Gated work takes no `Request`, `Tx` or `Db`: its gate has read the
  request, and the gate's answer is all it is handed. So a gate
  answers none of the three either, nor one that is nullable or in a
  `Pair`, a `Triple`, a `List`, a `Set` or a `Map`, as `Tx?` or
  `List<Request>`, nor a function that answers one, as `() -> Tx`,
  or calls back with one, as `((Tx) -> Unit) -> Unit` (`gate`). It answers no `Either`, and none in any
  type's argument (`gate`): the gate unwraps it, with `.bind()`. It
  answers a call (15.7), a data class of the application's that holds
  the transaction in a plain property beside what the gate found, or
  the facts alone, as `data class Enrolling(val subject: String)`.
- A row whose work is an `action fun` names a gate whose answer holds
  no transaction (`action-gate`, 15.7): the work runs after that
  transaction has ended (15.3), so its gate answers the facts the
  work needs.
- An ungated operation takes no gate's answer.
- The parameters' names are the author's. None of these funs has type
  parameters or default values.
- A `Left` is a refusal: words for the person using the page. Each
  turns any other failure into words, with `mapLeft`, before it
  returns.
- An operation's refusal may name the key of its input that it is
  about, so that the page shows the words beside that box:
  `kogo.rpc.Refused(words, field)` (`prelude/rpc.kg`). `field` is
  the key as a 400 names it (15.5), after `input.`, as
  `extraCharges[1].amount`, or null; a `String` is a refusal that
  names none. A gate and a check refuse in words alone.
- Nothing but the list's check runs before an ungated operation. It
  finds out who is asking in its own first lines, from the `Request`
  it was given.
- An ungated operation that answers a `kogo.rpc.Reply<A>` sets
  cookies: the server sends its `answer` as the operation's answer,
  and each of its `cookies` as one `Set-Cookie` header, in order. A
  refusal sets none. `A` is the operation's answer on the wire and in
  TypeScript (15.4, 15.6), which never see the `Reply`. A `Reply`
  anywhere else on the wire is a compile error: in an input, inside an
  answer, or as gated work's answer, so a search for `Reply` finds
  every operation that sets a cookie.
- A cookie's `maxAgeSeconds` is its `Max-Age`; 0 or less ends it, as
  `Max-Age=0`. A cookie that HTTP cannot carry, such as one whose name
  holds a space, or one a browser refuses, such as `SameSite.None`, a
  name that starts `__Secure-` or one that starts `__Host-` without
  `secure` (`__Host-` needs the path `/` too), is a bug, and panics
  (section 8).

```kotlin
fun signOut(tx: Tx, env: SessionEnv, request: Request, input: Unit): Either<String, Reply<Unit>> = either {
    ensure(request.cookie("session") != null) { "You are not signed in." }
    Reply(Unit, listOf(Cookie("session", "", "/", 0L, SameSite.Lax, env.secure, true)))
}
```

### 15.3 The transaction

- The list's check runs first, once for a request: before the
  operation's name, the method and the body are read, in a transaction
  of its own that Postgres holds to reading and the server rolls back.
  Its refusal is not an operation's (15.5), and nothing else runs.
- A gated row runs in one transaction, opened as an ungated
  operation's `Tx` is: the gate, then the work with what the gate
  answered.
  An answer commits it, a refusal of either rolls it back, and a rerun
  runs the gate again.
- A gated row whose work is an `action fun` (7.1) runs its gate once,
  in a transaction of its own that the server commits, and then the
  work with no transaction open. The work's answer or refusal is the
  request's. The gate's transaction has ended before the work
  begins, so the gate answers facts and nothing that holds a
  transaction (15.7).
- A gate on a `SerializableTx` runs held to reading, each time it
  runs: in a savepoint that Postgres holds read-only and the server
  releases before the work. The server runs a statement before the
  savepoint, so that the transaction's first snapshot is not taken
  read-only: Postgres may then leave the whole transaction out of its
  serialization checks, also after it writes: it does when no other
  writing transaction at SERIALIZABLE is open as the first snapshot is
  taken. There a write, one inside a function of the database's too,
  `nextval` and a row lock are each a bug, and a panic (section 8). A
  setting the gate makes with `set_config` is allowed, and is still
  set in the work, which writes as before: a gate binds the tenant so.
  An advisory lock and a write to a temporary table pass, since
  Postgres's read-only mode allows them, and neither this nor
  `gate-writes` refuses them. A gate on a `Tx` is not run so, since
  Postgres's read-only mode refuses the lock such a gate may take: the
  compile error of 15.2 alone holds it, and a write inside a function
  of the database or `nextval` in such a gate is not refused.
- The first parameter of the gate, or of an ungated operation that
  takes a transaction, names the kind the server opens (10.7): at
  SERIALIZABLE for a `SerializableTx`, at READ COMMITTED for a `Tx`.
  Each transaction a row opens is of that kind: the gate's before an
  `action fun` too. A list's check takes a `Tx`.
- An operation that takes a `SerializableTx` or a `Tx` runs in one
  transaction, which the server opens as above. An answer commits it.
  A refusal rolls it back, so a refused request has changed nothing. A
  panic rolls it back (section 8). On a serialization failure or a
  deadlock, which at READ COMMITTED is a deadlock alone, and once on
  a unique violation at either, the server rolls back and calls the
  operation again from the start, so it must have no effect outside
  the transaction, as the block of `db.tx` must not (10.7).
- An operation that takes a `Db` runs in no transaction and opens its
  own with `db.tx` (10.7). Each ends with its block, which answers
  facts and nothing that holds a transaction (15.7). Write one where
  something must stay after a refusal, as the count of a failed login
  does, or must happen once, as redeeming a code with another service
  must.

```kotlin
action fun completeLogin(db: Db, env: OpsEnv, request: Request, input: CompleteLoginInput): Either<String, DriverAccount> = either {
    val attempts = db.tx { tx -> countAttempt(tx, request.clientAddress) }.bind()
    ensure(attempts <= 5) { "Too many attempts. Try again later." }
    val user = redeemCode(env.idp, input.oneTimeCode).bind()
    db.tx(serializable = true) { tx ->
        val driver = claimDriver(tx, user) ?: raise("There is no driver account for that address.")
        DriverAccount(driver.name)
    }.bind()
}
```

### 15.4 The wire

Inputs and answers are JSON.

| Kogo | JSON | TypeScript |
| --- | --- | --- |
| `Boolean` | `true` or `false` | `boolean` |
| `Int`, `Long`, `Double` | a number | `number` |
| `String` | a string | `string` |
| `Uuid` | a string, as `toString()` writes it | `string` |
| `LocalDate` | a string, `YYYY-MM-DD`, as `toString()` writes it | `string` |
| `LocalTime` | a string, `10:30`, `10:30:45` or with a fraction, as `toString()` writes it | `string` |
| `ByteArray` | a string, its bytes in base64 | `string` |
| an enum | its constant's name | `"Offered" \| "Confirmed"` |
| a data class | an object with a key for each property, under its name | an object type |
| `List<T>` | an array | `T[]` |
| `T?` | `null`, or `T` | `T \| null` |
| `Unit` | `{}` | `{[k: string]: never}` |

- Any other type in an input or an answer is a compile error: a `Map`,
  a `Set`, a `Pair`, a `Triple`, a `Decimal`, any other type of `kogo.time` (an
  `Instant`, a `Duration`, a zone), a function, an external class.
  Send text that the server has formatted.
- A sealed interface, or a variant of one, is a compile error too: send
  a data class, with an enum that says which case it is.
- `Unit` stands only as the whole input or the whole answer.
- A data class on the wire has no type parameters.
- A table's whole row never crosses the wire: what the database holds
  and what an operation answers are two things. An input or answer
  that is or holds a data class of a file `kogo schema` wrote (spec.md
  10.3), known by its first line, which begins `// Generated by kogo
  schema`, edited since or not, is a compile error, `wire-row`:
  declare a class named for what it is for, with the columns it
  sends. An enum of that file may cross.
- An input that is or holds a data class whose constructor is marked
  (11), private or internal (2) is a compile error, since a caller
  would make what the program lets only its own code make: take the id
  in the input and make the value with the function that checks it. An
  answer may hold one.
- Two wire types of one name in one list are a compile error, and so
  is one named `Outcome`, the answer's own type in TypeScript, or one
  named as its list's interface (15.6), `Ops` in `api ops`.
- A wire type's name begins with an upper-case letter, so it is none
  of the names TypeScript keeps for its own, as `string` and `never`.
- Nothing is optional: a property that may be `null` is still a key.
- A `LocalDate` is read in one form, `YYYY-MM-DD` with a year of four
  digits, and only as a day of the calendar: `2026-02-30`, `2027-02-29`
  and `2026-2-3` do not read. Kotlin's `LocalDate.parse` reads a
  signed or longer year too, `+10000-01-01` or `-0001-01-01`; the
  reader refuses it, a limit of the subset, so every date that reads
  is one Postgres holds and sending it cannot panic (10.4). An answer
  writes any `LocalDate` as `toString()` does, a sign and all.
- A `LocalTime` is read as Kotlin's `LocalTime.parse` reads one: two
  digits each of hour and minute, then seconds, then a fraction of up
  to nine digits, each optional after the one before, as `10:30`,
  `10:30:45`, `10:30:45.5`. `24:00`, `10:60`, `23:59:60` and `9:30` do
  not read. `toString()` writes it back, so `10:30:00` comes back
  `10:30` and `10:30:45.5` comes back `10:30:45.500`.
- A `ByteArray` is read from standard base64 (RFC 4648, section 4) in
  the one form it is written in: the alphabet that ends in `+` and `/`,
  padded with `=`, with no white space or line break, and no bits set
  past the last byte. `/w==` is the one byte 255, and `""` no bytes;
  `/w`, `_w==`, `/w ==` and `/x==` do not read. So the operation is
  handed bytes, whose `size` it may check, and never the text. The type
  says no largest size: the body's limit, below, counts the text, four
  characters for each three bytes.
- An answer that is or holds a `ByteArray` is not compared whole in a
  test: `assertEquals` refuses it as `==` does, `bytes-equality`
  (spec.md 3). Compare its bytes with `assertContentEquals`, and its
  other properties one by one.
- A string is written as Kotlin's `kotlinx.serialization` writes one:
  `"` and `\` escaped, a character below U+0020 as `\b`, `\t`, `\n`,
  `\f`, `\r` or `\u00xx` in lower-case hex, and every other character
  as itself in UTF-8, `&`, `<`, `>` and U+2028 among them.
- A body is UTF-8, and a `String` never holds half of a surrogate pair
  (section 3): a body that is not UTF-8, or an input's `"a\ud800b"`,
  is a 400, `the input is not UTF-8` or `the input holds half of a
  surrogate pair`, and the operation does not run. Read on, either
  would hold U+FFFD in its place, and store another text than was
  sent.
- A `String` on the wire holds no U+0000, which Postgres's `text`
  cannot hold (10.4): an input's `"a\u0000b"` is a 400, `input.name
  holds U+0000`, whether or not the operation would send it to
  Postgres. It is a limit of the subset, where Kotlin reads the string.
- Reading is strict. A key that is missing, a key the type does not
  have, a value of another type, a number that is not whole or does
  not fit where an `Int` or a `Long` is wanted, a string that is not a
  `Uuid`, a `LocalDate`, a `LocalTime` or a `ByteArray`'s base64, or
  not one of an enum's names: each is a 400, and the
  operation does not run. A whole number is written as digits, as
  JavaScript writes one: `1.0` and `1e3` are not whole. Where the
  input is `Unit` the body is not read.
- Data classes nest to 64, one in another, which only a class that
  holds itself can pass: an input nested further is a 400, `input.next
  ... is nested past 64 data classes`.
- A body past the list's limit, 64 KiB unless `main` sets another
  where it mounts the list, is a 413, `updateJob: the input is past 65536
  bytes`, and the operation does not run.
- A `Long` crosses only from -9007199254740991 to 9007199254740991,
  the whole numbers JavaScript holds exactly. Reading one outside them
  is a 400; an answer that holds one is a bug, and panics. Send a
  larger number as a `String`.
- A `Double` that is `NaN` or an infinity has no JSON: an answer that
  holds one panics.
- An application's settings are read this way too. They are a data
  class the application declares, which its environment holds as one
  property, and one object of its configuration file, a key for each
  property. Nothing defaults: a key that is missing or of another
  type, or a `String` that holds U+0000, stops the start with an
  error that names the key and never its value,
  `settings.opsOrigin is missing`; so does text that is not UTF-8 or
  holds half of a surrogate pair, or a second value after the object,
  with one that names `settings`. It differs from an input three
  times: a key the class does not have is reported and ignored, so
  that one file serves the program before and after a deploy; a key
  given twice is an error, `settings.opsOrigin is given twice`; and an
  enum, a data class of the prelude, a `LocalDate`, a `LocalTime` or a
  `ByteArray` is no setting yet, and an error at the start.

The answer is one of two objects:

```json
{"type": "ok", "value": {"number": 41, "state": "Confirmed", "notes": null}}
{"type": "refused", "message": "This job can no longer be changed.", "field": null}
{"type": "refused", "message": "Amount: 120.567 is no amount.", "field": "extraCharges[1].amount"}
```

### 15.5 The boundary

Each operation is served by `POST` at its name, under a path the
application chooses.

| What happened | Status | Body |
| --- | --- | --- |
| the operation answered | 200 | the `ok` object, and a `Reply`'s cookies |
| the operation or its gate refused | 200 | the `refused` object |
| the list's check refused, whatever else is wrong | 403 | the check's words, as text |
| the input does not read (15.4) | 400 | the operation and the key, never the value |
| a header read is not UTF-8 (`prelude/rpc.kg`) | 400 | the operation and the header, never its value |
| the body is past the list's limit (15.4) | 413 | the operation and the limit |
| no operation of that name | 404 | |
| a method other than `POST` | 405 | |
| the body is not `application/json`: its `Content-Type` is missing or another, parameters such as a charset aside | 415 | the operation |
| a panic (section 8) | 500 | the request's id |
| the request did not end within its limit | 503 | the request's id |
| the database cannot be reached, or ended the connection | 503 | the request's id |
| a panic that names a call out that got no answer (below) | 503 | the request's id |
| the client left before the answer | 499, which nobody reads | |

- A request has one limit, from its start to its answer: 90 seconds
  unless `main` sets another. Whatever the request waits on when it
  passes ends there: a connection of the pool, a statement, a lock,
  the pause before a rerun, a call out (section 13). Its connection
  goes back to the pool, or is closed where the limit cut a statement.
  The limit does not end the wait for the request's body, which is
  read before it begins: `main` sets the server's `ReadTimeout`.
- A rerun (15.3, 10.7) comes after a short random pause, so that two
  requests that conflicted do not meet again in step.
- A client that leaves ends its request as the limit would, but that a
  call out is still waited for: cut off once it has left, an action is
  one whose outcome nobody knows. A client that leaves is no bug:
  neither it, nor a database that is down, nor a service that does not
  answer is answered or logged as a panic. A service has not
  answered where a call of the request got no status, refused or past
  its time limit or the request's, and the panic is a text that holds
  that failure, as `error("idp: $failure")` gives. One whose value is a
  Go `error` stays a panic, whatever its message holds. A later panic of
  the program's own stays a panic, even one whose message holds the
  bare `why`, and so does Postgres's refusal of a statement, whatever
  text it quotes. A call that was never sent, as for a header HTTP
  cannot carry, says nothing of the service.

**Nothing a caller can cause by what it sends is a panic.** A panic
is a bug of Kogo's or of the program's: it is answered 500 and logged
with its trace, so one a caller could cause at will would fill the
log and bury the real faults. What a caller can send wrongly is
answered so:

- a body that does not read as the input, one not UTF-8, a `String`
  that holds U+0000 or half of a surrogate pair among it (15.4): the
  reader's 400; one past the limit, 413;
- a header the program reads that is not UTF-8: 400;
- a name no operation has: 404; another method than `POST`: 405;
  a `Content-Type` other than `application/json`, or none, also for
  an operation with no input: 415: a page on another site cannot
  send `application/json` without asking first;
- no session, a forged or stale cookie, an Origin or a token missing
  or wrong, a header the list needs missing or naming nothing (a
  storefront there is none of): the check's 403 with its words, or
  a gate's refusal;
- anything else wrong in an input that reads, as an id no row has:
  the operation's refusal in words.

An operation, a gate or a check that panics on what a caller sent,
as `querySingle` does on an id the caller chose, has a bug: it
refuses instead, with `ensure` or `?: raise`.

`kogo check` refuses the plainest such bug, `panics-on-input`: in
the work, an ungated fun or a gate that reads the input, a `require`
or `check` whose argument reads the input parameter, and an
`x ?: error("why")` whose `x` does. `ensure` takes the same arguments
as the first two and refuses with the message, and `?: raise` as
`?: error`. The rule reads that one form: a value
found from the input, a helper's own argument, and `valueOf`,
`first()` or `querySingle` on what the caller sent are the author's
to refuse.

Where Go's `net/http` would decide, the handler (`prelude/kogo/rpc`)
states it, and the test named holds it, by its package:

| What | Go would | Kogo states | Test |
| --- | --- | --- | --- |
| A request's time | set no limit | The request's limit, on all it waits on; past it 503 | `rpc.TestDeadline`, `rpc.TestHandlesServeTheirRequest` |
| A body's length | read any | The list's limit; past it 413 (15.4) | `rpc.TestLimits` |
| A client that leaves | end the context once the body is read, which a Unit operation never reads; the driver gives an error | The body is read whole first: 499 at once, also during the check or a Unit operation, the served line alone | `rpc.TestDeadline` |
| A database that is down, or ended the connection | give the driver's error | 503 with the request's id, one `database` line, no trace; the same error from an application's own Go is a panic | `rpc.TestDeadline` |
| A name no operation has | log nothing | 404; the `served` line holds the name's first 64 bytes | `rpc.TestLimits` |
| A service that does not answer | panic as the program's `error` does: 500, with a trace | 503 with the request's id, one `service` line with its host, why and the panic's message, no trace | `rpc.TestDeadline` |
| A panic | log it in the server's own words and close the connection unanswered | 500 with the request's id, one `panic` line with its trace; the process lives | `rpc.TestHandler` |
| A method | serve any | `POST` alone; another is 405, with `Allow: POST` | `rpc.TestHandler` |
| An answer's type | guess it from the first bytes | `application/json` for `ok` and `refused`, `text/plain; charset=utf-8` for any other status | `rpc.TestHandler` |
| Reading the input | match a key in any case, skip an unknown key, read a number as a `float64` | The strict reader of 15.4: 400. A key given twice is read, the last counting, as Go and `JSON.parse` do | `rpc.TestStrict`, `rpc.TestHandler` |
| Writing a string | escape `<`, `>`, `&`, U+2028 and U+2029 | As Kotlin writes it (15.4) | `rpc.TestQuote` |
| A header's value | give its bytes | One the program reads that is not UTF-8 is 400, naming the header | `rpc.TestLimits` |
| `Host` | keep it out of the headers, `""` when the request had none | `request.header("Host")` gives it, `null` when the request had none | `rpc.TestHandler`, `rpc.TestCall` |
| A cookie | drop one HTTP cannot carry, with a line in its own log; write no `Max-Age` for 0 | A panic, as for one a browser drops; `maxAgeSeconds` of 0 or less ends the cookie, `Max-Age=0` | `rpc.TestHandler`, `cmd/kogo.TestEmittedGoRuns` |

Where the driver, pgx, or its pool would decide, the database handle
(`prelude/kogo/db.go`) states it, or requires it of the pool, which the
application makes and hands over. `NewHandler`, `NewCalls`, `test.Run`,
a worker's `Run` and `command.Run` check the pool, and one that fails a
requirement stops the start with a panic that names the setting. The
last three of the settings it requires are asked of one connection of
the pool, since a role's or a database's setting changes them with no
word in the application: so a
database that gives none in 10 seconds stops the start too, with "the
pool gave no connection to ask how it reads a statement". `kogo check`
refuses its own session for the first and the last of them, as
`sql-connect`, and sets the other itself. The test named holds each row.

| What | pgx would | Kogo states | Test |
| --- | --- | --- | --- |
| The isolation | take the database's default | SERIALIZABLE or READ COMMITTED as 15.3 says; SERIALIZABLE for a test (16.2) | `rpc.TestHandler`, `kogo.TestRolledBackIsSerializable` |
| A conflict | give the error | A rerun as 15.3 says; `db.tx` at READ COMMITTED reruns on a deadlock alone | `rpc.TestHandler`, `kogo.TestPlainTxRerunsDeadlock` |
| The pause before a rerun | have none | Random, to 5 ms after the first conflict and 5 ms more after each, to 50; the request's limit ends it | `rpc.TestHandler` |
| A wait for a connection | set no limit | The request's limit | `rpc.TestDeadline` |
| An empty `List` sent | send Go's nil slice as `NULL` | An empty array | `emit.TestValues` |
| A value Postgres sends | read what it can | The subset of 10.4; outside it a refusal or a panic that names the limit | `emit.TestShapes`, `emit.TestLimits` |
| The session's time zone | leave the role's or the database's, which `now()::date`, `date_trunc` or a cast to text reads | UTC, required: the pool sets the run-time parameter `timezone`, in any case, to `UTC` | `kogo.TestCheckPool`, `rpc.TestPool`, `test.TestRunChecksPool`, `command.TestRunChecksDb` |
| A connection's longest life | close it after an hour, or never for 0 | Required above 0: a connection keeps the types it was told of (10.4) until it closes | `kogo.TestCheckPool` |
| How a statement is sent | as `default_query_exec_mode` in the connection string says, which can write each value into the text | The driver's default, required, as `kogo check` prepared it: any other is refused, "the pool's default_query_exec_mode is simple protocol, not the driver's default" | `kogo.TestCheckPool` |
| A backslash in a statement's string | leave the session's `standard_conforming_strings`, which when off has it escape the quote after it | `on`, required: "the pool's sessions have standard_conforming_strings off, not on" | `kogo.TestCheckPool`, `work.TestRunChecksDb`, `sqlpass.TestConnectRefusesAnotherReading` |
| The letters of a statement and its values | leave the session's `client_encoding`, and send UTF-8 whatever it is | `UTF8`, required: "the pool's sessions have client_encoding LATIN1, not UTF8" | `kogo.TestCheckPool` |
| A comparison with a literal `null` | leave the session's `transform_null_equals`, which when on reads `a = null` as `a is null` | `off`, required: "the pool's sessions have transform_null_equals on, not off" | `kogo.TestCheckPool`, `sqlpass.TestConnectRefusesAnotherReading` |
| A connection's idle time, the health check | close one idle 30 minutes, check each minute, and ping one idle over a second before handing it out | Kept, nothing required: a connection the pool closes costs a new one; one the database ended is a 503 | `rpc.TestDeadline` |

A connection is then asked how many of the database's tables have row
security on that does not apply to the program: Postgres passes over a
table's policies for a superuser, a role with `bypassrls` and, unless
the table forces them, its owner and any role that inherits from it, and
says nothing. `NewHandler` and `NewCalls` ask as the role the pool's
sessions act as and again as the one they logged in as, which a session
can take back, and any table stops the start: "the pool's sessions log
in as shop_owner, and the row security of 3 of the database's tables
does not apply to that role" (`test.TestRowSecurityApplies`). A table
another session drops meanwhile is not counted
(`kogo.TestCheckPoolDuringDrop`).

`test.Run` asks as the acting role alone, so a test main may log in as
the owner and step down, for a command's test that takes the owner's
role back. A command and a worker are not asked this. A program whose
database has no table with row security on starts under any login. The
check is for a slip in the configuration, and is no wall against an
attacker.

### 15.6 TypeScript

`kogo ts <dir> <out>` checks the program as `kogo check` does and,
when it passes, writes `<out>/<name>.ts` for each list: every wire
type its operations reach, in the order of their names; the answer's
type; and an interface, named for the list with its first letter in
upper case, that names each operation's input and value in the
list's order. A program with errors writes nothing.

```ts
// Generated by kogo ts from api ops. Do not edit.

export type Outcome<T> = {type: "ok"; value: T} | {type: "refused"; message: string; field: string | null}

export type DriverJob = {
  number: number
  state: JobState
  notes: string | null
}
export type JobState = "Offered" | "Confirmed" | "Complete"

export interface Ops {
  me: {input: {[k: string]: never}; value: DriverAccount | null}
  updateJob: {input: UpdateJobInput; value: DriverJob}
}
```

The code that calls `fetch` is the application's own, typed by this
file. The file is checked in, so that the front end is typed by the
list as it is: an application's checks write it again and fail when
`git diff` shows a change. A list renamed or removed leaves its old
file, which that diff cannot show, so `kogo ts` refuses an `<out>`
holding a `.ts` that begins with its header and that it would not
write now (`stale-output`), and writes nothing until it is removed.

### 15.7 A value that holds its transaction

A gate's answer may hold the gate's transaction, in a plain property
beside what the gate found. Such an answer is a call:

```kotlin
// One file makes a call: private is the file (section 2), and covers copy (3.1).
data class Clerk private constructor(val address: String)

data class DeskCall private constructor(val tx: SerializableTx, val clerk: Clerk)

fun atDesk(tx: SerializableTx, env: DeskEnv, request: Request): Either<String, DeskCall> = either {
    ensure(mayUseDesk(tx, request.clientAddress)) { "This address may not use the desk." }
    DeskCall(tx, Clerk(request.clientAddress))
}

// The work: a step answers a held value, and the model function takes it.
fun markPaid(env: DeskEnv, call: DeskCall, input: InvoiceRef): Either<String, Long> = either {
    val invoice = requireOpenInvoice(call, input.number).bind()
    ensure(setStatus(call.tx, invoice, true)) { "Invoice ${invoice.number} is gone." }
    invoice.totalCents
}
```

- A call is an ordinary data class, and its transaction an ordinary
  property. The work reads it, keeps it in a name, destructures it
  and passes it to any function that takes a `Tx`. No rule knows a
  class as a call, and none follows the transaction it holds.
- What makes a call mean that its gate ran is its constructor: private,
  so that only the gate's file makes one (section 2), or marked, so
  that only a file that opts in does (section 11). The same makes a
  held value, which a function answers when it has checked an id of
  the input: a function that takes a held value cannot be called
  where that check was left out.

A value that outlives its transaction holds none. There are two such
places, and each is a compile error:

- **Work that runs outside.** A row whose work is an `action fun`
  (7.1) runs its gate in a transaction that the server ends before
  the work begins (15.3). Its gate answers nothing that holds a
  transaction (`action-gate`): it answers the facts the work needs,
  and what needs the transaction goes in the gate, or the work is
  written a `fun`, which runs in it.
- **A `db.tx` block.** The transaction ends with the block (10.7), so
  the block answers nothing that holds one (`tx-escapes`): it answers
  the facts the lines after it need.

```
api.kg:4:25 action-gate: testPrinter is an action fun, and its gate atDesk answers DeskCall, which holds a transaction, tx, a property of DeskCall: the server ends the gate's transaction before work that is an action fun runs, so name a gate that answers the facts testPrinter needs, or make testPrinter a fun, which runs in the transaction (spec/15-operations.md 15.7)
login.kg:9:19 tx-escapes: this db.tx block answers DeskCall, which holds a transaction, tx, a property of DeskCall: the transaction ends with the block, so answer the facts the lines after it need (spec.md 10.7)
```

"Holds a transaction" is one meaning for both: the type is a `Tx` or
a `SerializableTx`, or has one in a property or a type argument, at
any depth. A nullable, a `List<DeskCall>`, a `Box<Tx>`, a variant of
a sealed interface and a function's result each count. The type of
the answer alone is read. A lambda that closes over a transaction,
answered as a `() -> Int`, is not refused. The block assigns no `var`
declared outside it (`var-captured`, section 7), a transaction or any
other.

### 15.8 The printed table

`kogo table <dir> <file>` checks the program as `kogo check` does and,
when it passes, writes into `<file>` the table a reviewer reads: who
may call each operation and what it touches, the funs each queue
(section 18) names, and what each queue and each command (section 17)
touches, so that a change of who may do what, or of what an
operation, a queue or a command runs, reads or writes, is a diff of a
file that is checked in. An application's checks run it and fail when
`git diff` shows a change.
A program with errors writes nothing, and one with no list, no queue
and no command an empty file. `examples/24_gates.kg` prints, among
its rows:

```
api desk   checked by example.gates.fromOurPage
example.gates.markPaid      example.gates.atDesk
                            runs         serializable
                            gate reads   look
                            reads        invoice
                            updates      invoice
example.gates.testPrinter   example.gates.mayPrint   action
                            runs         serializable
                            gate reads   look
                            acts         example.gates.testPrinter
example.gates.looks         ungated
                            runs         plain
                            reads        look
api hooks   unchecked: not served to a browser
example.gates.forgetLooks   ungated
                            runs         plain
                            reads        look
                            deletes      look
table invoice
   updates   no row security
             by example.gates.markPaid (example.gates.atDesk)
             by example.gates.sendInvoice (example.gates.atDesk)
table look
   deletes   no row security
             by example.gates.forgetLooks (ungated)
```

- **Every fun is printed as its whole package and its declared name**,
  `example.gates.atDesk`: a check, a gate, an operation, a command, a
  fun a queue or its work list names, and one that asks or acts. So a
  fun put in the place of another package's of the same name changes
  the file, and a check or a gate imported `as` another name shows
  whose it is.
- **Lists first, in the order of their names**, each its head and
  then its rows in the list's order. The head names the list's check
  and the tables it reads, `check reads`, or says `unchecked: not
  served to a browser`. A list's names make a column apart from
  another list's and the queues', so a long name moves no other
  block.
- **A row's first line** is its operation's fun, its gate or
  `ungated`, and `action` where its fun is an `action fun`.
- **`runs`** is how the server opens the row's transaction (15.3),
  `serializable` or `plain`: a gated row's, which is its gate's, and
  an ungated operation's on a `Tx`. An ungated operation on a `Db`
  has none.
- **`gate reads` and `gate asks` are the gate's; `reads`, `inserts`,
  `updates`, `deletes`, `locks`, `asks` and `acts` the work's**, each as a queue's below,
  reached from the gate or from the operation's fun. Every ask of a
  gate is in its transaction; one of the work is where the work runs
  in its gate's transaction or takes a `Tx`, or where the fun that
  asks takes a `Tx`. An ask inside a `db.tx` block of a fun that takes
  no `Tx` is not marked: the checker follows funs, not blocks. A gate
  has none of the three that write (15.2). A gate's locks are not printed, nor a
  check's writes, locks or asks: a list's head names only what its
  check reads.
- **`per row`** names those of the work's tables that it reads, writes
  or locks from inside a loop, so perhaps once for each row of a list:
  in the body of a `for` or a `while`, a `while`'s condition, or a
  lambda or a `::fun` given to a binding that runs it for each element
  of a List, a Set, a Map or a String, as `map` and `forEach`, and
  through any depth of calls from there. It says neither how many times
  nor in how many statements. A lambda held in a local `val`, picked by
  an `if`, or given to a fun of the program that loops itself, is not
  followed, nor is a loop inside a top-level `val`'s lambda. A gate, a
  queue and a command have no such line.

- **`inserts`, `updates` and `deletes`** are Postgres's own words for
  what a statement needs of a table (10.7), in place of one `writes`
  line: a policy is for one of them, so the word says which of a
  table's policies guard the rows the operation writes. A sketch of
  DEV-2413, not ruled on.
- **The tables written, last, in the order of their names** (`table
  invoice`, above): under each of the three words, the policies of the
  table that are for it or for all, by name, with `to` and its roles
  where one is not to public, read from the catalogue of the database
  `kogo table` is given; then a line for each operation with its gate,
  each queue and each command that writes the table so. Any one policy
  admits a row, so a new policy is one line of the diff with every
  writer it now admits beside it, and a new writer is one line under
  the policies that guard it. `no row security` is a table whose row
  security is off, and `no policy: the owner alone` one whose row
  security is on with no policy for the word. Whether a policy is to
  the role a writer runs as is not read. A sketch of DEV-2413, not
  ruled on.

Then the queues, each with its kind, its table and its attempts:

```
bookCourier   effect   parcel_dispatch   attempts 3
              soonest  express_since
              prepare  example.parcels.prepareBooking
              act      example.parcels.book
              record   example.parcels.recordBooking
              failed   example.parcels.bookingFailed
              recovery example.parcels.bookingRecovery
              alert    example.parcels.tellTheDesk
              runs     plain
              reads    parcel, parcel_dispatch
              updates  parcel, parcel_dispatch
              locks    parcel
              acts     example.parcels.book
loadPallet    job
              over     example.parcels.depots
              enter    example.parcels.enterDepot
              next     example.parcels.nextPallet
              run      example.parcels.loadPalletOn
              failed   example.parcels.palletFailed
              alert    example.parcels.tellTheDesk
              runs     plain
              reads    depot, pallet
              updates  pallet
              locks    pallet
```

- **Queues in the order of their names**, each with its kind, an
  effect's table and its `attempts`, then one set of lines, a line
  left out where it would be empty.
- **`soonest`** is the column an effect states for its rows' order
  (18.4): rows with a time there go first, the soonest first.
  An effect without it, and a job, have no such line.
- **The funs the queue names**, each on a line that begins with its
  part's word, in the order they stand in the queue, and then
  **`alert`**, its work list's (18.4).
- **`runs`** is how the runner opens the queue's transactions:
  `serializable` for a job whose `next` takes a `SerializableTx`,
  `plain` for any other.
- **`reads`, `writes` and `locks`** are the tables, and views, that
  Postgres's tree names for each statement reached from a fun the
  queue names that takes a `Tx`, or from its work list's alert where
  that takes one (18.4), through the funs it calls, and
  through every override of an interface's fun it calls: `over`,
  `enter`, `next`, `run`, `prepare`, `record`, `failed`, `recovery`.
  A statement reads a table where Postgres asks `select` of it (a
  `where` or a `returning` reads the table it writes), writes one it
  inserts into, updates or deletes from, and locks one it reads `for`
  any lock. Nothing is added: an effect's table is on the first line,
  and below only where the queue's own funs touch it, since the
  runner claims and marks its rows in Go. What Postgres's tree does
  not show is not here: inside a function, a cascade, a trigger.
- **`asks`** names each fun of the program, reached so, that calls
  `Http.ask`, marked `(in transaction)` where it is reached from a fun
  that takes a `Tx`; **`acts`** each that calls an `action external
  fun`, which only `act` reaches. `act` adds no table.

Last the `commands` lists (section 17), each its head and then its
commands in the list's order. `examples/32_commands.kg` prints:

```
commands admin   ungated: run on the server
example.admin.setTotal    command
                          reads        invoice
                          updates      invoice
example.admin.showTotal   command
                          reads        invoice
```

- **Lists in the order of their names**, each headed `commands
  <name>   ungated: run on the server`: a command has no gate, since
  whoever runs the binary on the server is trusted (17).
- **A command's first line** is its fun, `command`, where an
  operation names its gate, and `action` where its fun is an `action
  fun`.
- **`reads`, `writes`, `locks`, `asks` and `acts`** are the fun's, as
  a queue's, a line left out where it would be empty. A command takes
  a `Db` and opens its own transactions, so it has no `runs`, and an
  ask is `(in transaction)` only where the fun that asks takes a `Tx`.
