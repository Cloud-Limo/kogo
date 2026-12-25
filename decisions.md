# Kogo decisions

Each entry: what was decided, why, and what would reopen it.

## Agreed with Greg

- **Target is Go** (15 Nov 2026). The language is garbage-collected; Rust and Zig are not, and
  Go has the Postgres driver, HTTP and TLS ready. Kotlin/Native is not a target: Kogo never
  involves the Kotlin compiler. Go's compile speed is untested here.
- **SQL is literal and static, as sqlx does it; no query builder** (15 Nov 2026). A statement
  is a constant, the only thing that varies is a bound parameter, and a choice between
  statements is ordinary `if`/`else` over whole literals. A typed builder would re-implement
  Postgres's type system. Accepted cost: applications that are mostly dynamic queries (search
  screens with many optional filters, report builders) are outside Kogo's domain.
- **No inline choice inside a literal** (15 Nov 2026). `${if (x) sql"desc" else sql"asc"}` was
  considered and dropped as going funky; two whole literals do the same job.
- **Named fragments are the one SQL extension on the table, not built** (15 Nov 2026). A
  fragment would be a declaration with a signature, spliced at compile time and checked with
  the statement. Reopen when an access rule is repeated in three or more statements. Until
  then: share the query rather than the predicate, or use a database function case by case
  (one with a subquery is not inlined by the planner; checked on stack B).
- **Fragment-typed function parameters are out.** They turn functions into templates. In
  cusoon2 this means `bookingNotice` becomes one statement per notice and each effect table
  gets its own statements.
- **The API is typed RPC; there is no GraphQL** (15 Nov 2026). An operation is a function, and
  its input and answer types generate the TypeScript client, so the schema is derived from
  signatures and never declared twice. cusoon2's GraphQL layer is not ported; it moves to its
  typed RPC first. Accepted cost: no client-chosen field selection, so each screen's answer is
  its own type.
- **Principle 7 is precise errors, not a fast loop** (15 Nov 2026). Stage 1 measured
  cusoon2's warm Gradle loop at 1.1 s for a one-line edit and 4.4 s through one database
  spec; Go saves a second per edit at most, and Kogo adds a parse, a check and a prepare of
  its own. Kogo's case rests on what it leaves out, not on build speed. Reopen if a measured
  loop (CI, cold start, the full suite) shows Kogo winning by more than seconds.
- **An extension's receiver is not nullable** (15 Nov 2026). Allowing `fun String?.f()` makes
  the checker handle a `this` that may be null, and no example or stage-1 port writes one; a
  parameter does the job. The parser refuses it at the `?.` (`nullable-receiver`). Reopen
  when a port needs one to read naturally. Amended 22 Nov 2026 (Greg; DEV-1067): a binding's
  receiver is not nullable either, so the rule holds for every extension and a reader
  need not know which prelude names a plain `.` on a nullable value still reaches. The
  prelude's two, `List<T>?.orEmpty()` and `String?.isNullOrBlank()`, are gone: write
  `x ?: emptyList()`, whose `T` the left of `?:` settles (DEV-1069), and
  `x == null || x.isBlank()`, which narrows `x` where `isNullOrBlank` did not. Not taken: keeping the two as a convenience of the prelude;
  cusoon2's port called them at three places, each as clear in the longer form.
- **The columns under `exists` and `execute` are not typed** (15 Nov 2026). Both discard
  them, so `tx.execute(sql"select pg_advisory_xact_lock($key)")` passes though `void` has no
  Kogo type. Mapping `void` to `Unit` was the other way; it would let a row type carry a
  `Unit` field under `query<R>`, which means nothing. `void` stays an error under the query
  calls. Reopen if a call that discards columns comes to need one of them.
- **`exists` sends its statement as written and reads the first row** (15 Nov 2026). The
  emitted Go is `tx.Query`, then one `rows.Next()`, giving a `bool`. Counting rows affected
  would be false for a statement whose command tag has no count, and wrapping it in
  `select exists(...)` refuses `insert ... returning` and changes `for update`. pgx still
  drains the remaining rows, so Postgres produces them all: write `limit 1` where there may
  be many. Reopen if that cost shows up in a port.
- **Outer-join nullability is read from Postgres's own parse tree** (15 Nov 2026). The
  checker's session sets
  `debug_print_parse` and `client_min_messages = log`, so preparing a statement also returns
  the analysed tree as a notice. In it Postgres marks every column reference with the outer
  joins and grouping sets that can null it (`varnullingrels`), which is section 10.5's rule
  computed by Postgres, not by us. Nothing is written to the database. Not taken: reading the
  plan as sqlx does. A spike of it over eight statements (not kept) called two columns non-null
  that can be null, a left-joined column selected through a materialized CTE and a `rollup`
  column, and each fix would be a rule of ours about plans. It got one right that the tree
  does not: a `where` that excludes the null rows, which the planner turns into an inner join.
  Also not taken: a cgo parser (build speed, and its raw tree has no names resolved, so we would
  redo the analysis); our own parser (principle 4). Costs: the tree is an undocumented text
  format tied to the major version, so the checker refuses Postgres before 18 (17 does not mark
  grouping sets, 15 has no marks); and each check also writes the tree to the server's log.
  A statement that comes back without a tree stops the check with an error: passing every
  column as nullable would hide that the session, through a pooler say, lost its settings.
  Where it stops is spec 10.5: a reference is followed through a subquery in `from` and a
  `group by`, and no further. Reopen when a Postgres release changes the tree (`TestSignatures`
  fails) or when `"name!"` on CTE columns becomes a habit (following a CTE is about 15 lines).
- **Count, exists, a coalesce with a non-null argument and a cast of a non-null value are
  non-null** (23 Nov 2026, Greg, on cusoon2 PR 1600; DEV-1119; spec 10.5). Half the `"name!"`
  in the port sat on a column Postgres can never make null, and a bang nothing checks makes
  the sum that drops its `coalesce` look like every other. The SQL pass reads each shape in
  Postgres's tree, as it reads a reference: an `AGGREF` that is `count`, an `exists` `SUBLINK`,
  a `COALESCEEXPR` with an argument non-null by the rule or a constant that is not null, and a
  `RELABELTYPE`, `COERCEVIAIO` or cast `FUNCEXPR` (explicit or implicit) of a non-null value,
  where the cast function is Postgres's own (`funcid` below 16384) and not one of its seven
  casts from `jsonb` (lead's Ruling on the Code review, 23 Nov 2026).
  A reference to a subquery's column that is one of these is followed and nulled as any
  reference is, so a `count(*)` on the nullable side of a `left join` is nullable. `count` is
  known by its two oids in `pg_catalog`, 2147 and 2803, which Postgres fixes in its catalogue
  data: a schema may declare an aggregate of its own named `count`, which may return null,
  and a lookup by name would cost a query and still have to pin the schema. A constant counts
  only as a `coalesce` argument, so `select 1` stays nullable. Not taken: any other function
  or aggregate (`sum`, `max`, a schema's), an operator or comparison, a view's or a CTE's
  column, a scalar subquery, a window `count`, an `array(...)` subquery, a cast to a domain;
  Postgres declares none of them non-null and the pass does not reason about strictness. Nor
  a cast from `jsonb` to a number or `boolean`, which gives null for JSON's `null`
  (`'null'::jsonb::int`), known by oid as `count` is; `::text` from `jsonb` goes through I/O
  and stays taken. Nor a cast by a function of the schema's (`create cast ... with
  function`), an extension's included: it is a function of the schema's, and may return
  null. Not taken: every cast function of Postgres's, which promises non-null where Postgres
  gives null. A needless `"name!"` stays allowed. Reopen when one of the four turns out
  nullable in another case Postgres makes null.
- **The module is `github.com/Cloud-Limo/kogo`** (19 Nov 2026), the repository's own
  path, so that a program fetches it as an ordinary Go module pinned by commit. It was
  `module kogo` from 15 Nov, while everything built on one machine where a `replace` to
  a local checkout reached it; cusoon2 committing its emitted Go, built by CI, is what
  reopened that. The emitter keeps the import paths of `rt` and the prelude's Go in two
  constants in `emit/emit.go`. Not taken: a vanity path on a domain of its own, which
  needs a server answering `?go-get=1` and gains only when the repository moves; or
  keeping `kogo` with a `replace` in every program, which no `go build` away from a
  local checkout can follow. Reopen when the repository moves.
- **An application may have binding files of its own** (15 Nov 2026), in a directory it
  names to the compiler; the Go behind them lives with the application. Only the prelude
  may declare a binding today, and a Stripe client cannot go there (principle 8). Not
  taken: every binding in the prelude; or none for applications, with outbound calls
  written in Kogo over a general HTTP handle, which means signing, JSON and retries in a
  language built for none of them. Accepted cost: a binding is Go the checker cannot see
  into, so a careless one can bring in the hidden state section 7 rules out. Not built:
  no example makes an outbound call. Build it with the handle design for outbound calls
  (see the gaps below) when a port first needs one. Narrowed on 17 Nov 2026 to pure
  functions: see "An application has no bindings with an effect" below.
- **`db.tx` keeps its two outcomes: commit when the block finishes, roll back on a failure
  or a panic** (15 Nov 2026). cusoon2's `commit = false` appears five times and every block
  under it only reads, where rolling back and committing are the same. A true dry run,
  writes that are looked at and undone, needs no new form: the block raises a failure that
  carries the preview, `raise(Preview(changed))`, and the caller reads it. Not taken:
  `db.tx(commit = false)`, a second switch no port needs; `db.read { }`, a read-only
  transaction Postgres would enforce. Reopen if dry runs become common, since the idiom
  calls a success a failure, or if a code path should be held to reading by Postgres.
- **A constraint violation gets no construct; an expected conflict is written in SQL**
  (15 Nov 2026; spec 10.6). cusoon2 handles a possible conflict with `on conflict` in 11
  places and by catching the violation and reading its constraint's name in one. Not
  taken: a block in a savepoint whose violation comes back as a failure naming the
  constraint, a new construct whose names are strings the compiler would have to check
  against the database. Accepted cost: an `update` has no `on conflict`, so its guard is an
  `exists` first, and a request that slips between the two still panics. Reopen if a port
  has several such sites or that window causes trouble.
- **An outbound capability is a handle, and an `external object` has no effect**
  (15 Nov 2026; spec 13). Section 13 bound HTTP as a global while section 7 says outbound
  calls arrive as parameters, and a global has no handle to carry the request's context.
  cusoon2 calls out from five of its hundred files, and mail goes through an outbox table
  that a worker reads, so most request code writes rows. Not designed, on purpose:
  timeouts, retries, and whether workers are written in Kogo; they wait, with an
  application's own binding files, for the first port that calls out.
- **Principle 3 is strict in the core and graded in the prelude** (15 Nov 2026;
  `doc/design.md`). The core is finite and nearly covered, and every disagreement with Go
  met there was settled by a prelude function, an emitter rule or a line of spec. The
  prelude mirrors the JVM's library, some 110 functions each with corners (Java uppercases
  `ß` to `SS`, Go leaves it), and matching all of them is the fight with Go not to have.
  So a Kotlin name means Kotlin's behaviour in ordinary use; a corner may differ when
  matching means reimplementing a JVM algorithm or table and no side-by-side run depends
  on it, and is listed in spec 12; a function that would differ in ordinary use takes
  another name, because an author who knows Kotlin trusts the name. Counting a string in
  UTF-16 units stays: it was about 60 lines, so never required to differ. Signs this is
  going wrong: unsafe code or cgo; a Go workaround for each new feature and not only at
  the edges; the list in spec 12 outgrowing a page.
- **The first module run side by side is cusoon2's invoice ledger and pay arithmetic; the
  second, suppliers and businesses** (15 Nov 2026; `doc/design.md` "MVP steps"). The ledger
  is pure, so it needs only the emitter's first slice; it is where a silent difference in
  rounding costs money; one of cusoon2's 127 test files names any of its functions; and
  stage 1 ported it, so redoing the port measures what the decisions since cost. Not
  taken first: the pricing engine, pure but built on `object`s and a generic bounded by
  `Enum`, which would test porting more than the emitter.
- **"Same result" is exact, with no tolerance, over one shared file of cases**
  (15 Nov 2026). A ledger one cent out is wrong, and a tolerance hides what the run is
  for. Checking that a `Double` can match bit for bit already found two places where Go
  differs: it may fuse a multiply and an add, and its conversion of an out-of-range
  `Double` to a whole number depends on the processor. Not taken: a handful of cases by
  eye; cents within one.
- **The comparison lives in cusoon2, pinned to a commit of it** (15 Nov 2026). The Kotlin
  half must, since it calls cusoon2's code, and the port is cusoon2's code in another
  language; `poc-rs` is the precedent. Not taken: a third repo, which spreads one
  experiment over three; the stage-1 directory, which is not a repository.
- **The MVP is served over typed RPC** (15 Nov 2026; `doc/design.md` "MVP steps"). It
  is a real cusoon2 module, with SQL, that matches its Kotlin original exactly side by
  side and answers HTTP requests through an `api` list; the server is its fifth step.
  Serving typed RPC is what Kogo is for. Not taken: stopping at the side-by-side runs,
  which proves the emitter but leaves Kogo a library no request reaches. Reopen if the
  server's issues stall the ports.
- **Kogo adds no member to a type Kotlin has; what is Kogo's own is a function or a type
  of a `kogo.` package, imported by name** (15 Nov 2026; `doc/design.md` principle 3, spec
  12). cusoon2 prints a percentage through Java's `BigDecimal`
  (`valueOf(x).stripTrailingZeros().toPlainString()`), and Kotlin has no function of its own
  for it. The promise that a Kotlin name means Kotlin's behaviour helps only a reader who
  can tell which names are Kotlin's, and `percent.toPlainString()` reads as Kotlin's. So it
  is `plain(percent)`, imported as `kogo.text.plain` (DEV-843), as `kogo.time` stands for
  `java.time`: a file's imports show what in it is not Kotlin's. The case will come back,
  since printing is where Kotlin leans on Java most: cusoon2's 95 hand-written files hold
  `Locale` 25 times, a `.format(` call 22, `DateTimeFormatter` 19 and `BigDecimal` 16.
  Measured: Go's shortest plain digits gave Java's text for 500,000 numbers from a fixed
  seed and for the first 2,000,000 by bit pattern, all but negative zero, `NaN` and the
  infinities, where Java throws, and eight subnormals, 1, 2, 10, 12, 14, 16, 18 and 20
  times the smallest. Random numbers miss those: Java writes at least two digits, the
  closest two, and that differs from one shortest digit only below `1.0E-322`. Not taken: the method on `Double`, agreed first and reversed; writing it in
  the application from Kotlin's names, `toString().removeSuffix(".0")`, which agrees only
  from 0.001 up to 10,000,000; a slice of `BigDecimal`, three functions that must match
  Java's everywhere. `Uuid`, `newId` and `Decimal` are Kogo's own with no import; none is
  a member of a Kotlin type, and they stay. Reopen if imports of `kogo.` functions come to
  crowd a file, or a function keeps reading worse than the member would.
- **Every prelude name is imported from a `kogo.` package** (19 Nov 2026; DEV-939, DEV-954;
  spec 1, 12 and 14). The test form (PR 76) shipped `kotlin.test`, which a Kogo-only
  codebase would import from a library that is not there. Greg, 19 Nov 2026: option 2,
  every prelude name is imported from a `kogo.` package, and the names inside keep
  Kotlin's, `java.time`'s and Arrow's spelling and meaning. A Kogo file imports only from
  its own application and from `kogo.*`, or needs no import (`Either`, `Uuid`, `listOf`,
  as today). Tests take `kotlin.test`'s names from `kogo.test`: `import
  kogo.test.assertEquals`, not `import kotlin.test.assertEquals`. This extends the 15 Nov
  decision ("`kogo.time` stands for `java.time`") rather than reversing it.
  Not taken. Option 1, Kotlin's and Java's real packages (`java.time.Instant`,
  `arrow.core.Either`, `kotlin.uuid.Uuid`, `kotlin.test`): the most faithful to an agent's
  training, but a Kogo-only codebase would import from libraries that are not there, and
  the import would promise their whole API; it also reverses 15 Nov. Option 3, mixed
  (`kotlin.test` by Kotlin's package, `java.time` as `kogo.time`): the same cost as option
  2 but a second rule to remember, and it keeps `kotlin.` in Kogo files for good. Option 4,
  Kogo's own names throughout: it contradicts principle 3 and DEV-894's reason that agents
  copy the Kotlin they know.
  Accepted cost. The import no longer tells whether a name has exactly Kotlin's meaning:
  `kogo.test.assertEquals` (Kotlin's) and `kogo.text.plain` (Kogo's own) look alike. That
  is already true of `kogo.time`, and principle 3 says a Kotlin name means Kotlin's meaning
  wherever it is imported from.
  An agent writes Kotlin's import out of habit, so `unknown-import` on `java.time.X`,
  `kotlin.test.X`, `java.util.UUID` or `arrow.core.X` (and `arrow.core.raise.X`) names
  the fix: `kogo.time.X`, `kogo.test.X`, or no import for `Uuid` and Arrow's names. It
  does only when Kogo has that X, so a hint never leads to a second error
  (`java.time.OffsetDateTime` gets the plain "there is no package"). Not taken: a hint for every
  package of Kotlin's and Java's, which is a table to keep for imports no port has
  written. Reopen if a port meets another such import more than once.
- **`Console` is `kogo.io.Console`, imported** (15 Nov 2026; spec 12 and 14). Kotlin's
  `println` and `readln` are global functions; Kogo's are members of a handle passed in,
  as section 7 has every effect, and the handle is Kogo's own, so the entry above puts it
  in a `kogo.` package. The leakage2 port, written before, used it with no import and
  gains one line. Not taken: `Console` beside `Uuid`, `newId` and `Decimal` in `kogo`, with
  no import, which grows the list of exceptions to that entry.
- **An enum label must be a name a constant can have** (15 Nov 2026, Greg; spec 10.4).
  `cusoon_b`'s `booking_paid_by` has `paid_in car_income`, which no constant can spell. An
  enum with such a label has no Kogo type: the label is renamed in Postgres, or the column
  is cast to text and read as a `String`, and the checker says both. So `select *` cannot
  fill the row of a table that has one until the label is renamed. Not taken: mapping such
  a label to a name (a space to `_`), a second spelling to keep in step with the database,
  which could make two labels one constant.
- **A prelude declaration always lands with its Go and a test** (15 Nov 2026; spec 12 and
  13). `TestPrelude` compiles a use of every declaration against the Go behind it, and
  stays that strict: a declaration the checker accepts is one the emitter can write. Not
  taken: declarations ahead of their Go, on a list the emitter refuses, which lets a port
  check against names that cannot run; a second state for a prelude function, which every
  reader of the prelude would then have to tell apart.
- **An operator on numbers is not also a named function** (15 Nov 2026; spec 3 and 12).
  `+` on numbers is built into the checker, so `pay?.plus(x)` on a `Long?` has no binding;
  a port writes `pay?.let { it + x }`. Not taken: `Long.plus(Long)` for the one call in
  cusoon2's pay arithmetic, which opens every operator on every pair of number types to
  the same request. Reopen if ported code keeps reaching for the named form.
- **A program names its operations in an `api` list, a declaration of Kogo's own**
  (15 Nov 2026; spec 15.1): `api ops { me, updateJob }`. An operation stays an ordinary
  top-level fun with explicit parameters, and the list is what the compiler reads to write
  the server's table and the TypeScript. First proposed as a call, `api(::me, ::updateJob)`,
  which Kotlin 2.4 compiles given two library declarations; Greg refused it for looking like
  an ordinary call while the compiler does the work, the worry behind the rule on Kogo's own
  names. Rust has no construct either, but marks every such thing as a macro, `#[...]` or
  `name!`. Not taken: a block with the operations written inside it and the context declared
  once, which makes an operation a thing of the language but hides a parameter and keeps an
  audience in one file; a file outside the source; every public fun of a named package,
  where a helper of the right shape becomes an operation by accident; an annotation, since
  markers are the one annotation form. cusoon2 keeps its 20 operations in a hand-written
  list today. Reopen if lists and funs drift apart in ways the checker cannot say.
- **An operation's first parameter says who runs the transaction, and a refusal rolls
  back** (15 Nov 2026; spec 15.3). With a `Tx`, the server opens one SERIALIZABLE
  transaction, reruns the operation on a conflict, commits an answer and rolls back a
  refusal or a panic: a refused request has changed nothing. With a `Db`, the server opens
  nothing and the body writes its own `db.tx`. cusoon2 runs every request in one such
  transaction, but its RPC commits on a refusal and holds "a body checks before it writes"
  by convention; its older GraphQL side rolls a refusal back through a savepoint, in 54
  places, and exempts the logins by a comment. No reason for the RPC's rule is recorded;
  our reading is that the logins, among its first seven operations, need a failed attempt
  to stay counted, and one rule had to serve all. Here the exemption is a `Db` in the
  signature. Not taken: the server always owning it, under which the login cannot be
  written; the operation always owning it, which puts `db.tx(serializable = true)` round
  all 20 bodies. Accepted cost: an RPC operation ported from cusoon2 that relies on the
  commit becomes the `Db` kind. Reopen if `Db` operations become the common kind.
- **An operation takes the database, the environment, the request and the input, and
  nothing runs before it** (15 Nov 2026; spec 15.2). `Request` is `kogo.rpc`'s: cookies,
  headers, the caller's address. The environment is the application's data class of what
  lives as long as the server. cusoon2 packs these into one `call` that the server builds;
  its operations use it 38 times for the database, 11 for the identity provider, 7 for the
  session and 3 for the address and user agent, and 14 of the 20 open with their own
  `requireDriver(call)`. Not taken: a context that an application's function builds and the
  list names, a step the reader does not see, which for a `Db` operation would need a
  transaction of its own. An application that wants the context calls its builder on its
  first line. Accepted cost: four parameters on every operation.
- **The wire carries what cusoon2 sends today** (15 Nov 2026; spec 15.4): `Boolean`,
  `Int`, `Long`, `Double`, `String`, `Uuid`, enums, data classes, `List`, `T?` and `Unit`;
  names as written, nothing optional, and strict reading, a missing, unknown or mistyped
  key being a 400. cusoon2's 20 operations send 35 data classes with 107 fields: 53
  `String`, 14 ids, 13 data classes or enums, 12 `Int`, 7 lists, 4 `Boolean`, 3 `Long`, 1
  `Double`; 22 may be null. Sealed interfaces were added on Greg's question of what they
  are good for, and taken off again the same day (DEV-855): cusoon2's `AcceptInviteInput`
  has two nullable fields whose three valid combinations are stated in a comment, which a
  sealed input would let TypeScript and `when` hold, but no operation sends one. They cost
  about 115 lines of code and 40 of tests in the checker and the server, more in the
  emitter's table and `kogo ts` once written, and rules of their own: the `type` key, a
  `data object` alone, a property named `type`, and whether a variant sent alone carries
  `type`. A sealed interface or a variant on the wire is a compile error that asks for a
  data class with an enum. Adding them back breaks no program; taking them out once used
  would. Reopen when an operation's input has field combinations that only a comment
  states. Not taken: dates and times, which cusoon2 sends as text it has formatted; maps.
  Each can be added and break nothing. Forced, not chosen: a `Double` that is `NaN` or an
  infinity has no JSON, so an answer holding one panics.
- **A `Long` crosses as a number, within what JavaScript holds exactly** (15 Nov 2026;
  spec 15.4). JavaScript read `9007199254740993` from JSON as `9007199254740992`, with no
  error (run in node). cusoon2 sends a `Long` as a number unguarded; its three are cents,
  whose limit is about 90 trillion dollars. An answer holding a `Long` past the limit
  panics, and an input holding one is a 400. Not taken: a string, exact for every value,
  which makes each page convert before any arithmetic. Reopen if a real value passes the
  limit.
- **A refusal is words: every operation returns `Either<String, A>`** (15 Nov 2026; spec
  15.2), as all 20 of cusoon2's do, and every page handles a refusal one way. An operation
  that must tell the page which of several things happened says so in its answer, which
  may hold an enum, and commits. Not taken: any wire type as the refusal, which lets a
  page branch on a refusal that rolled back, and lets an internal error type onto the
  wire. Widening later breaks no operation, though the answer's object gains a key.
  Kept on 1 Dec 2026 (Greg, DEV-1392) for a reason of Kogo's own: a refusal rolls back,
  so what a page must act on is an outcome and goes in the answer. Reopen when an
  application needs a page to branch on a refusal that rolled back, or to show its
  refusals in more than one language.
- **`kogo ts` writes the types and the table of operations, and no client** (15 Nov 2026;
  spec 15.6). The types are where a mistake between backend and frontend is caught.
  cusoon2's client is 79 lines of `fetch`, a CSRF header and a React hook, which depend on
  the application. The file is checked in and a stale one is caught by the application's
  own checks with `git diff`, so Kogo has no flag for it. cusoon2's generator is 111 lines
  and works by reflection at run time; this one reads the checker's facts.
- **The server is an emitted table, a Go library and the application's own `main`**
  (15 Nov 2026; `doc/design.md` "The server"). `main` is Go that reads the
  configuration, opens the pool, builds the environment and mounts the handler: "about
  fifteen lines" here, which DEV-903 found to be about 240 for cusoon2 (`doc/main.md`). Not
  taken: an entry point in the language or a `kogo serve`, which would make Kogo say how
  configuration is read, how a handle is built from a secret and how other routes are
  added. An application already writes Go behind its own bindings.
- **At the boundary a refusal is a 200, a bug is a 500, and reruns that run out are a
  503** (15 Nov 2026; spec 15.5), with a 400 for input that does not read and a 404 for no
  such operation. One id for each HTTP request, given before any rerun; cusoon2 learned
  that an id for each attempt misleads. Logged: the operation, the outcome, the time, each
  rerun with its cause, a panic's message and trace. Two changes from cusoon2: it answers
  500 when reruns run out, and here a 500 always means a bug; it logs inputs and answers
  at debug level, and here they are not logged at all until someone needs a switch.
  The server's reruns stop after 90 seconds unless `main` says otherwise, cusoon2's figure,
  while `db.tx(serializable = true)` written in a body still reruns without a limit.
- **Packages do not import each other, directly or through others** (15 Nov 2026; spec 2).
  Kotlin allows it and Go refuses it; a program with a cycle passed `kogo check` and `kogo
  emit` and failed in the Go compiler. The rule needs no mention of Go, and a cycle means
  neither package reads alone (principle 2). Measured in cusoon2: 21 of 29 packages are in
  one cycle; making them layers moves at least 52 of the 602 names imported inside it, and
  16 of 53 once GraphQL and the root package are left out. Not taken: one Go package for
  the whole program, which accepts every program but ends one Go package for each Kogo
  package, puts the package into every Go name, and rebuilt a synthetic 60,600-line
  program in 1.2 to 1.5 s after a one-line edit against 0.15 s as thirty packages; one Go
  package for each cycle group, whose Go names shift when an import joins two groups. Both
  only accept more, so either can follow later and break nothing. Reopen if ports spend
  their time untangling, or new code keeps meeting the error.
- **`kogo check` is the only gate** (15 Nov 2026; design "Pipeline"). A program that
  passes it builds and runs. A limit that stands is a checker error with a line of the
  spec; where the emitter cannot yet write a form the checker accepts, it refuses with
  `not-yet-emitted`, a debt with an issue (DEV-847), never a rule. So five refusals moved
  into the checker: an interface's fun with type parameters or a default value (spec
  3.4), a local fun with type parameters (spec 5), a whole-number literal outside the
  type it is read as (spec 3), and a top-level val whose value refers to itself or to a
  val below it in its file (spec 6). The last follows the funs and vals a value refers
  to, as Go does: Go refuses `val c: Int = g()` with `fun g(): Int = c` as an
  initialization cycle, and `val a: Int = f()` with `fun f(): Int = b` and `b` declared
  below prints 0 under Kotlin 2.4 and 1 under Go. Nor may a package's files use each
  other through their vals (agreed in review): Kotlin 2.4 sets up a file's vals when the
  file is first used, a call of one of its funs included, so f1 `val a: Int = f()` with
  f2 `fun f(): Int = 1` and `val c: Int = a` gives `c` 0 when main reads `a` first and 1
  when it reads `c` first (checked), and Go gives 1. Only one package's files can do
  this, since packages do not import each other; a rough count found no such files in
  cusoon2 and none in the stage-1 ports. Not taken: two gates, with a list in
  the spec of what the emitter refuses, which leaves an author to learn limits by running
  the emitter; counting only a read written in the value, as first agreed, which let both
  of those programs through. A rough count found none of the first three forms in
  cusoon2. Reopen if a port needs a generic fun in an interface, or files whose vals use
  each other.
- **A value that holds a function is not compared** (15 Nov 2026; spec 3). Kotlin
  compares functions by reference and Go cannot compare them; the emitter's first slice
  answered `false`, so `rule == rule` was `true` in Kotlin and `false` in Kogo with no
  error, in the core where the two must agree. The checker refuses `==` where it can see a
  function in the type, and the runtime panics where it cannot. Not taken: leaving
  `false` and stating it in the spec, a silent difference in `==`; comparing Go's code
  pointers, which calls two closures of one lambda equal whatever they captured. Accepted
  cost: a data class that holds a function cannot be compared, be a `Map`'s key or go in
  a `Set`, which Kotlin allows. Reopen if ports that turn anonymous objects into lambdas
  need to compare them.
- **Behind a type parameter, `==` panics once it reaches a function** (16 Nov 2026; spec
  3). The runtime's walk stops at the first part that differs, so `eq(Rule("a", f),
  Rule("b", f))` answers `false` and `eq(Rule("a", f), Rule("a", f))` panics; the spec
  says so. No answer differs from Kotlin's: `false` comes only where Kotlin's is `false`
  too, and `true` is never reached past a function. Not taken: panicking whenever either
  value holds a function anywhere, about 15 code lines and a full walk of both values on
  every unequal comparison, to make a rare failure earlier. Reopen if a port passes its
  tests and then panics on data whose other parts are equal.
- **The prelude's signatures are Kogo declarations, read by the checker like any other
  source** (15 Nov 2026; spec 13). The author sees real signatures instead of guessing from
  Kotlin, the checker has one way to check a call, and its tests can use a prelude of five
  lines. Not taken: tables inside the checker, which make every prelude function a compiler
  change and put the prelude in the core (principle 8). Built into the checker all the same,
  because the core sections define them: the operators on numbers, `==`, ranges, the forms
  of section 9, the five SQL calls and `db.tx`, and what data classes and enums provide.
  The other operators are bindings (the entry below). A binding's receiver is not nullable,
  as no extension's is (amended 22 Nov 2026, DEV-1067; it allowed one for `isNullOrBlank`
  and `orEmpty`, both now gone). Reopen if a prelude function's type cannot be written in
  Kogo and is too useful to leave out.
- **Type arguments are settled in one fixed order, with no solver** (15 Nov 2026; spec 5.1):
  the receiver, the arguments that are not lambdas, the type the result must have, then
  what each lambda returns. Kotlin weighs every clue at once, in thousands of lines and
  with errors that are hard to act on; this is a few hundred, and each refusal names its
  fix. Walked by hand over the 20 or so generic calls of the examples: all pass, and two
  are already written as it demands. Accepted cost: some valid Kotlin is refused
  (`val r = either { ... }` with no stated type). The prelude's `List`, `Set`, `Map`, `Pair`
  and `Either` are `out`, as Kotlin's are. Reopen if a port needs written type arguments
  often enough to read badly.
- **An overload is chosen by fit, never by rank** (15 Nov 2026; spec 5.2). Kotlin ranks the
  candidates that fit and picks the most specific; the ranking is the complicated part and
  it interacts with inference. Here exactly one candidate may fit, and two that fit are an
  error that says to rename one. The exception is the one Kotlin itself has for `sumOf`:
  candidates that differ only in what a lambda returns are chosen by reading the lambda.
  Ordering went the other way: `sortedBy` is declared once, with `kogo check` limiting its
  key (lead, 22 Nov 2026; see the `sortedBy` entry of that date). Reopen if the overloads
  that remain become a burden.
- **An operator on anything but a number is a binding** (15 Nov 2026; spec 6): `a + b` is
  the prelude's `plus`, `a < b` its `compareTo`, `x in c` its `contains`, `c[i]` its `get`,
  `a to b` its `to`. Only an `external fun` counts, so application code still defines no
  operator. `Decimal + Decimal` and `Instant < Instant` then take a line of prelude and no
  checker change, and the emitter sees an ordinary call; about 25 lines of checker against
  about 60 that grow with each type. Accepted costs: `xs.plus(x)` is a second spelling of
  `xs + x`, as in Kotlin; whoever writes bindings decides which types have an operator;
  `"a" + "b"` needs `String.plus` in the prelude. The two stage-1 ports use only string
  `+`, `list[i]` and `to`, so the gain is expected, not yet shown. Reopen if an operator's
  meaning comes to depend on more than its receiver's and its argument's types, or if the
  emitted call costs at run time.
- **A whole-number literal is an `Int` unless a declared type, a parameter or a return type
  asks for a `Long`** (15 Nov 2026; spec 3 and 5.1), and that holds for an argument that
  settles a type parameter and for one side of `?:` or `if` with nothing wanted: `val x =
  cents ?: 0`, `firstOr(longs, 0)` and `val xs: List<Long> = listOf(1, 2)` are refused with
  "write 0L", though Kotlin takes all three. One rule says what a literal is, and the author
  of a stage-1 port already wrote `0L` three times in 262 lines from the spec alone. Not
  taken: letting a literal follow a `Long` beside it (about 15 lines), which still leaves
  `==` and `listOf(1, 2)` needing the `L`; and also settling a literal after the wanted
  type (about 25), a fifth step in the order for type arguments. Both only accept more, so
  either can be added later and break nothing. Reopen if ports show repeated rounds of
  checking over this.
- **A name or a path of properties narrows** (15 Nov 2026, reopened 14 Dec 2026; spec 4):
  a local `val`, a parameter or `this`, or a path of a data class's constructor `val`s read
  from one, by `!= null`, `== null` and `is`, through `&&`, `||` and `!`, and for the rest
  of a block when the other branch cannot finish. Neither a name that narrows nor such a
  path ever changes, so nothing learned is ever forgotten; Kotlin's version is large
  because it follows `var`s and asks which properties are stable, and Kogo knows by the
  declaration. In the checker a path is a name of its own in what a test shows, so every
  rule of a name holds for it. On 15 Nov only a name narrowed, to be reopened "if ports
  keep binding a path to a `val` only to test it": the port had 3 such `val`s on 27 Nov
  and 16 on 14 Dec, six of them in Kogo written new, 4 with a comment to explain them;
  others took `?:` with a default, wrong wherever the default fails the test. Greg said
  yes on 14 Dec (DEV-1279, DEV-1785). An interface's `val` does not narrow, against the
  Answer's lean: kotlinc refuses the smart cast, since an override may give it a getter
  (principle 3; `kotlin/refused/interface-val-narrow.kg`). A member of `this` written
  bare does not narrow, though Kotlin's does: one site in the port met it. Where a test
  cannot narrow what it tested, the checker says which and why in place of "test it
  first". `when (val x = e)` stays refused: it fits 1 of the 16 sites, and the path rule
  covers that one. Not taken: narrowing after `require`, `check` and `ensure`, which
  Kotlin does. Reopen if ports keep binding a path that is not one of these, or a call's
  result, to a `val` only to test it.
- **Only a statement narrows for the rest of its block** (15 Nov 2026; spec 4): an `if`
  whose other branch cannot finish, and `x ?: return y`. An `if`, `?:` or `when` used as a
  value narrows nothing after it, though Kotlin's does: `val p = x ?: return y` gives `p`,
  and the examples use `p`. Narrowing from a value would have to cover all three forms at
  once (about 15 lines of checker, 40 of tests) and track what is known after any
  expression, which the entry above avoids. Reopen if ports keep splitting
  `val y = if (...) return ... else ...` into two statements.
- **`Int` or `Long` mixed with `Double` is refused** (15 Nov 2026; spec 3). The two stage-1
  ports wrote one sum both ways, `amount * percent` and `amount.toDouble() * percent`; the
  second shows where cents become a floating-point number. `==` between `Int` and `Long` is
  an error and a whole-number literal is a `Long` where one is expected, both as in Kotlin.
- **The checker hands the emitter facts beside the syntax tree** (15 Nov 2026;
  `doc/design.md`), as Go's type checker does, and marks what can fail in one way whichever
  spelling was used. Not taken: a second, simplified tree for the emitter, about 1,000
  lines whose right shape depends on Go output that is not designed. Accepted cost: the
  emitter handles every surface form, perhaps 15 to 20 extra cases, tested only through the
  Go they produce. Reopen when the emitter's cases tangle; a simplifying step can then be
  added between the two without changing the checker.
- **The first emitter writes a Go library, in three slices, each proven by running**
  (15 Nov 2026; `doc/design.md` "The emitter"): pure code, failures, SQL. A hand-written
  driver calls it, and the first side-by-side run with Kotlin follows the first slice.
  Not taken: an entry point in the language (`fun main`, `kogo run`), a language change
  before anything has run; the server first, which puts the emitter's first test behind a
  second design.
- **A failure is a panic that its own raise scope recovers** (15 Nov 2026). Early return,
  as hand-written Go does it, cannot leave a lambda (`xs.map { parse(it).bind() }`), so
  failures in lambdas would be refused or every prelude function taking a lambda doubled;
  and it needs statements where Kogo has values. Measured through four calls: a failure
  costs 193 ns against 4 ns, a success 14 ns against 6 ns, beside a database round trip of
  about 500,000 ns. A Kogo failure is typed, in the signature and caught in exactly one
  place the checker has proved, so the panic is plumbing and not an exception in the
  source. Accepted costs: the Go is not idiomatic, a failure shows as a panic in a
  debugger, and the prelude's Go must be safe to unwind through.
- **`T?` is a pointer, for every `T`** (15 Nov 2026). It is what the Postgres driver reads
  a nullable column into. Not taken: a struct with a "present" flag, which allocates
  nothing but needs adapting wherever values come from outside. Reopen if a profile shows
  the allocations.
- **`==` is Go's where the type is a number, string, `Boolean` or enum, and a runtime walk
  elsewhere** (15 Nov 2026). Go compares a pointer by address and not slices at all. Not
  taken: generated comparison code for every data class, which is fast, large, and awkward
  for a type parameter. Reopen if the walk shows in a profile.
- **A `String` is a Go string counted in UTF-16 units, as Kotlin counts** (15 Nov 2026;
  spec 3), because `"😀".length` is valid in both languages (principle 3) and the emitter
  is proved side by side with Kotlin. Half a surrogate pair becomes U+FFFD: a Go string
  cannot hold one, and a panic would fail a request on `name.substring(0, 20)`. Not taken:
  counting whole characters, which is simpler and agrees with Postgres's `char_length`
  but changes what valid Kotlin means; storing UTF-16, which converts at every boundary.
  Accepted cost: `length` walks the string.
- **Half a surrogate pair lives only in a `Char`: nothing makes a `String` of a `Char`,
  `char-text`** (Greg, 30 Nov 2026; DEV-1373; spec 3, whose four outcomes list the forms).
  The entry above weighed a cut, `name.substring(0, 20)`, and not a walk that rebuilds
  text, since no port had one yet: `value.map { if (it == '&') "&amp;" else "$it" }
  .joinToString("")` keeps an emoji in Kotlin and writes two U+FFFD in Kogo, a different
  answer under Kotlin's names (principle 3) that only DEV-1369's side-by-side cases caught.
  A literal is let through, as `"${'$'}"` or `padStart(2, '0')`: section 6 refuses half
  a pair as one, and refusing it refuses code that is not wrong (Greg). One code covers
  the forms already refused as no overload or a mismatch, which said nothing of what to
  write. Where the type does not show the `Char`, behind a type parameter or an
  interface, `rt` panics on a half, naming the limit, and writes a whole one as Kotlin
  does (Greg): one function both routes reach. A cut stays the one deviation: the
  compiler cannot see it, and Kotlin's answer there is a string nothing can print. Not
  taken: a panic on every half that becomes text, cuts included, which fails a request on
  an emoji in a booking's notes; refusing a `Char` as a type argument whose parameter is
  written (about 45 code) or an interface some `Char`-holding class implements (about
  18), which refuse code that is not wrong; and Go's counting under Kogo's own names
  (`count(text)`, a whole character in place of a `Char`), which renames about a dozen
  names in every program, cannot be shown equal to the Kotlin mid-port and disagrees
  with the browser's count. Reopens the last: the batch of renames after the port
  (DEV-1354).
- **A `Double` product is rounded before anything adds to it** (15 Nov 2026; spec 3). The
  Go spec lets an implementation fuse `x*y + z` into one instruction that rounds once, across
  statements too, and on arm64 Go does; Kotlin rounds each step, and the side-by-side run
  compares `Double`s bit for bit. The emitter writes every `Double` multiplication as
  `float64(x*y)`, the conversion the Go spec names as stopping fusion. Not taken: wrapping
  only a product that feeds an addition, which has to follow values across statements.
  Reopen if Go stops fusing, or a profile shows the lost instruction.
- **`Double.toLong()` and `Double.toInt()` are Kotlin's, not Go's conversion** (15 Nov 2026;
  spec 3). Go leaves an out-of-range conversion to the machine: `int64(1e30)` saturates on
  arm64 and gives the minimum on amd64. The prelude spells Kotlin's rule out: truncate
  toward zero, stop at the type's ends, `NaN` gives 0. Accepted cost: this arm64 VM already
  saturates in hardware, so the tests that cover the ends cannot fail here; they guard amd64.
- **A value-producing `if`, `when`, `?:` or `?.` is written toward where its value goes,
  and wrapped in a function elsewhere** (15 Nov 2026; spec 6). A `return`, `break` or
  `continue` buried in a larger expression is refused, though Kotlin allows it; the
  examples and both stage-1 ports hold two jumps in a value's place, both
  `val x = y ?: return z`. Not taken: flattening every expression into statements and
  temporaries, about 400 lines and the simplified tree under another name.
- **A lambda holds no `return`** (15 Nov 2026; spec 6). Kotlin allows one only in a lambda
  it inlines, where it leaves the enclosing fun. A Kogo lambda is a function value, so
  leaving the fun through it would take the panic that a failure uses, at every such
  `return`. The checker refuses it (`kotlin-lambda-return`) and says to end the lambda
  with its value and return after the call; `break` and `continue` in a lambda were
  refused already. No example or stage-1 port writes one. Reopen if ports keep rewriting
  `xs.forEach { if (...) return x }` as loops and it reads badly.
- **The prelude's Go is our own package with no new dependency** (15 Nov 2026). `Decimal`
  holds what Postgres sent and has no arithmetic: the ports use it once and convert it to a
  `Double`, and cusoon2 keeps money in cents. Reopen when a port needs decimal arithmetic,
  and choose then between a library and our own.
- **`Map` and `Set` are one ordered implementation that compares keys by value**
  (15 Nov 2026; spec 12). A lookup asks whether two keys are equal, so it must answer as
  `==` does: Go's own map would not find `Leg("A", "B")` under an equal key whose `String?`
  is another allocation. Not taken: Go's map with keys restricted to plain types, which
  puts a Go limit in the spec and makes the checker follow type parameters to see which
  become keys. The examples use no `Map` and the ports one `Set`.
- **The request's context is held by `Tx` and `Db`, not passed as a hidden parameter**
  (15 Nov 2026). A request belongs to one shape of program and so to the prelude
  (principle 8): a hidden parameter would put it on every function of every program, a
  Kogo compiler written in Kogo included, and would give the prelude's Go an ambient
  channel that section 7 says does not exist. Go's convention against storing a context
  was weighed and set aside, since nobody reads the Go. Not gained: stopping pure code
  when its request is cancelled, and request-wide data without a handle. Reopen if either
  is needed; Kogo source does not change either way.
- **`copy` and a sql row need whatever the constructor needs** (15 Nov 2026; spec 3.1, 10.3
  and 11): its visibility, `private` or `internal`, and its marker. Each builds a value
  without calling the constructor, and the access walls rest on who may construct the
  type: otherwise `held.copy(business = other)`, or `tx.queryOne<HeldBusiness>(...)`, makes
  a `HeldBusiness` in a file with no opt-in. The refusal is the one a call of the
  constructor gets. Kotlin follows the constructor's visibility for `copy` in recent
  versions and, as far as we know, not its marker; refusing is the safe direction.
  Destructuring and `==` read a value and build none.
- **`Either` is the only spelling of a fallible function** (15 Nov 2026). A program declares
  no function with a `Raise<E>` receiver or `context(Raise<E>)`, and `withError` is gone;
  each is refused where it is written, with the fix. Two spellings of one thing went against
  principle 6. With `Either` only, every place a body can fail is marked in it, at a call by
  `.bind()`, so it reads without opening the callee, and a forgotten `bind` is caught as an
  `Either` mistyped, dropped or held unread where the check looks: a statement's value, a
  type argument of it, or a local (DEV-1390); a data class's property is not looked at.
  `withError` served calling receiver code of another error type; without that, it was a
  second way to write `either<E2, A> { ... }.mapLeft { ... }.bind()`. `Raise<E>` stays
  inside `check/core.kg`, the receiver of `raise`, `ensure` and `ensureNotNull` and of
  either's block. Accepted cost: cusoon2's 26 receiver functions each become
  `= either { ... }`, with `.bind()` at their calls. Reopen if ports read worse for
  `.bind()` at every call.
- **The TypeScript file names no built-in, and no wire type takes its list's interface
  name** (15 Nov 2026; spec 15.4, 15.6). A type the file declares shadows TypeScript's own
  of that name, so `Unit` is written `{[k: string]: never}`, not `Record<string, never>`,
  and a wire type named like the list's interface (`Ops` for `api ops`) is refused, as one
  named `Outcome` is. Not taken: a list of TypeScript's global names to refuse, which is
  long, changes with TypeScript, and only `Record` was ever written. Reopen if the file
  must name another built-in.
- **Kogo's async runs are `opus medium 40m`, `fable high 40m` for heavy design** (16 Nov
  2026). Greg set these for Kogo, reviews included at 40m; cusoon2's `pr opus high 40m` is
  cusoon2's default, not Kogo's. The pipeline's `doc/lead.md` has the table.
- **The Linear tasks run from `~/Dev/pipeline`** (17 Dec 2026, DEV-1854), the pipeline's
  checkout on `main`: the tasks, the steps and the lead's, clerk's and guide's pages moved
  to `Cloud-Limo/pipeline`, and `AGENTS.md` sends a session to `../pipeline/steps.md`.
  Before it, from 16 Nov 2026, they ran from `~/Dev/cusoon2-tasks`, a cusoon2 checkout on
  `renew`, which stays for `test-kogo` and cusoon2's gates. Not taken: a copy of the steps
  in each `AGENTS.md`, held by a check. Reopen if a product needs a step the other does
  not.
- **The lead merges** (16 Nov 2026). The step after a Review is Fix, which pushes and ends
  with a `Fixed:` comment, the issue still In Review; the lead reads the fix commits, runs
  the tests and merges. A Review covers the original diff, and the lead answers for what
  merges, so the one step that cannot be undone is the lead's; a fixing session that meets
  a choice it should not make has somewhere to stop, and an async fix run ends In Review
  like every other run. Not taken: the fixing session merges, as first written (DEV-858),
  which merges commits nobody else has read. Reopen if waiting for a lead session holds
  merges up. Reopened 20 Nov 2026: the clerk merges, below, and "the lead" of the next two
  entries is now the clerk.
- **The lead merges a PR with nothing left to change** (16 Nov 2026, lead's ruling on
  DEV-861). On a `Review:` or `Ruling:` that leaves nothing to change and that it agrees
  with, the lead runs the tests and merges at the reviewed sha, without a `Fixed:`. Not
  taken: a Fix session that changes nothing, which adds a step and no reader.
- **A merge needs both checks against Kotlin** (16 Nov 2026, DEV-880): `mise run kotlin`
  for the built-ins and cusoon2's `kogo/run.sh` for the ports, skipped only for a PR of
  `.md` files. A failure of either is tried once on `main` before the PR is blamed. The
  comparison's last line, `0 differ`, carries no count, so the lead also needs its
  `N cases` above zero and quotes both in `Merged:`. The comparison runs from any
  directory since cusoon2 PR 1494 made `run.sh` export its own `CUSOON_CONFIG_FILE`
  (DEV-889). Reopen if a check that ends `0 differ` lets a difference through.
- **The lead approves a prelude name Kotlin has, with Kotlin's meaning** (16 Nov 2026,
  Greg; DEV-889). A name a port needs that the spec does not list, from Kotlin's standard
  library or `java.time`, wanted with exactly Kotlin's meaning, is the lead's to approve and
  report to Greg; it joins section 12's list and the prelude together. Principle 3 already
  says what it must do and `mise run kotlin` holds it to that, so there is nothing to
  choose. An operator on a prelude type is such a name (`<` is `compareTo`). A name of
  Kogo's own, or one differing from Kotlin's in ordinary use, stays Greg's. Not taken:
  every unlisted name to Greg, which makes him the bottleneck for names with nothing to
  choose; any name at the port's own word, which lets the prelude grow unseen. Reopen if
  an approved name turns out to differ from Kotlin's.
- **The lead hands over through the issues** (16 Nov 2026, Greg and the lead). Each agreed
  next step is on its issue before a lead session ends, as a launch comment, a `Ruling:` or
  a `Lead:` comment, so a new lead needs only the board. Not taken: a handover note or
  document, which is a second copy of the board. Reopen if an agreed step has no issue to
  go on.
- **cusoon2 and Kogo follow one set of steps** (18 Nov 2026, Greg; DEV-917). The Workflow
  of each repository's `AGENTS.md` is one text between markers, the same in both but for
  where a step works (a worktree per issue here, a clone with its stack in cusoon2) and who
  merges (the lead here; in cusoon2 Greg, after the lead says it is ready). Every step's
  comment goes in full on the PR and its first line on the issue, and an agent files into
  Todo in the project of the repository the work lands in, cusoon2's in Cloud Limo
  Relaunch. A Zed session on cusoon2 had loaded cusoon2's steps, which posted a handoff on
  the issue alone and had no Code review or Fix, whatever a `Lead:` comment said. Taken by
  the lead where Greg's table was silent: cusoon2's `linear-file` now defaults to Todo and
  requires `--project`, since its docstring called Triage the rule and an issue in no
  project shows on no board; cusoon2's `launch` keyword goes, as launching is the lead's
  (`doc/lead.md`); cusoon2 work with no stack to run, docs and scripts, may take a worktree.
  A session loads the `AGENTS.md` of the branch its folder is on, so until no open cusoon2
  branch predates this, a `Lead:` comment for one sends the session to `renew`'s Workflow
  first (the lead's ruling on the review, 18 Nov 2026). Not taken: one file both repositories link, which a session on either would have to
  find outside its own repository; Triage as the default, which files a forgotten
  `--state` where only Greg looks. Reopen if the two repositories' steps need to differ
  in more than the two rows.
- **The lead labels runs, and a run's comment lands in full once** (18 Nov 2026, Greg;
  DEV-919). `lin launch` posts the launch comment, then adds `agent`; the lead lists every
  labelled issue, running or queued, after the boxes of each reply. The lead labels the
  speculative runs too, up to three a night (Ruling on DEV-919's Review); `--no-label`
  is for a brief posted before it is ready. Not taken: Greg picking them, a manual gate
  he dropped. A run's comment goes whole on its PR and its first line on the issue; the
  wrapper's rule and the run VM's setup are recorded in cusoon2's
  `doc/plans/async-agent-runs.md`. A `Lead:` comment that nothing has followed is changed
  with `commentUpdate`, not restated. Not taken: a `lin comment --edit`, until a lead
  still reposts. Reopen if the labelled list grows past what Greg can check.
- **Todo is soon, Backlog is parked** (18 Nov 2026, Greg; DEV-919). Todo holds only what
  is meant to start within days; anything else is in Backlog, with a `Lead:` comment whose
  first line says what brings it back, and the lead moves it when that happens or Greg
  says so. An agent files to Todo what is ready and to Backlog what waits. Not yet holds
  at most three rows, moves that wait on running work or a question just asked; a step
  of the lead's own after a run is not a row, since the labelled line already says the
  run is out (Ruling on DEV-919's Review). Not taken: letting the cap give way to running
  work, or showing three of more rows. `lin list backlog` prints the parked issues as the
  board prints the open ones, which the lead took so that what brings each back is read,
  not remembered. Not taken: due dates, a milestone per day. Since 3 Dec 2026 (Greg;
  DEV-1508) a label of the group `Waits on`, a `Parked:` line or both say it, not a `Lead:`
  comment: cusoon2's `doc/plans/linear-workflow.md`, "The Backlog", has the reasons.
- **A clerk runs the pipeline and merges; the lead decides** (20 Nov 2026, Greg; DEV-999).
  The lead of 19 Nov made 283 calls in 3.5 hours and its context grew from 29k to 640k
  tokens, each call reading all of it again; 55% of the calls were pipeline work set off
  by background waits. So that work goes to a clerk, one `claude -p` on Opus at medium
  effort for each event, started by a poller (`lin clerk`, DEV-1000) and following
  `doc/clerk.md`; the lead lasts one sitting, is woken only by Greg and never waits.
  Greg's: the clerk merges a Kogo PR when every check passes and nothing is Open, and
  otherwise hands it on; a cusoon2 PR stays his to merge, after the clerk says it is
  ready; what the clerk hands on carries the label `lead` and waits for his next "Lead",
  with no notification. Taken here, where the issue was silent or said otherwise:
  - `Ruling:` starts a clerk too, with `Handoff:`, `Review:` and `Fixed:`: the table's
    rows after a Ruling are a Fix or a merge, both the clerk's. Not taken: the lead
    launching the Fix, which leaves a Ruling with nothing to change no one to merge it.
  - The clerk leaves alone an issue labelled `lead`, but for its PR merging, and takes it
    up from its newest comment when the label goes. So the label has a rule: the lead can
    post a Ruling and then a `Lead:` comment keeping the Fix in Zed with no clerk starting
    between the two, and can hold a whole issue. Not taken: the newest comment alone,
    which the poll can read between two posts.
  - The clerk starts in `~/Dev/kogo`, not in the issue's worktree as the issue said: a
    run's handoff has no worktree in this VM, a cusoon2 worktree has no `doc/clerk.md`,
    and a branch's copy may be stale. It makes the worktree when it merges.
  - One clerk at a time: two merges would share `kogo_test`. Not taken: a lock for each
    issue, as DEV-1000 first said. Reopened 26 Nov 2026 (DEV-1234): a `Handoff:`'s
    clerk, and a `Review:`'s that counts a fix or a question, run beside the others,
    since neither reaches Merging; every other clerk still runs alone, and an issue
    never has two.
  - What is handed on takes the place of the step, and is raised once, on the Review: the
    review is always launched, and a Budget outgrown, a `spec.md` change and new work are
    all in one `Clerk:` comment with the Questions, which one Ruling answers. Not taken:
    raising them on the Handoff, which holds the review until Greg next says "Lead".
  - A `Clerk:` comment is on the issue in full, where the lead reads it without the PR.
  - A merge is its own event: the clerk that merges posts `Merged:` and exits, and the
    clerk the merge starts tidies and moves to Todo what waited on it, the same for a PR
    Greg merged. Not taken: tidying when a lead starts, which no longer happens daily.
  - The cap is `--max-budget-usd 5`, a guess at several times a merge step; set it from
    the first days' log.
  - The clerk hands on a Fix it doubts as well as a Won't fix, where the issue named only
    the second: a wrong Fix is made by the next run, a wrong Won't fix only left.
  - No statusline, which the issue left optional: nothing here could show that Zed's
    agent panel draws one, and the poller's log can give each clerk's cost.
  - A step's comment counts only from an owner, member or collaborator, and only when its
    first line is the one on the issue (the Review, 20 Nov): Kogo is public, anyone may
    comment on its PRs, and the clerk quotes a Ruling into a brief and merges unattended.
    Any other is handed on. Not taken: trusting the PR's comments as a lead reading them
    did. A run reading its PR has the same hole, which is cusoon2's launcher's.
  - An issue that fits no row of the clerk's table is handed on, so none is nobody's
    (the Review): the table's last row had taken anything else and exited.
  - The poller pulls `~/Dev/kogo` before it starts a clerk, and its first poll records
    what is there and starts none (Greg's Ruling 10): else a change to `doc/clerk.md` is
    read one event late, and starting the poller starts a clerk for every open issue.
  - The sizes stand (Ruling 8): `doc/lead.md` 246 lines for about 170, `doc/clerk.md`
    221 for about 120, Rulings 11 to 18 included. What is over is written once and repeats nothing. Not taken:
    cutting the cusoon2 paragraph of Merging or Talking to Greg.
  - This PR waits for DEV-1000 and the two merge on one day (Ruling 9), since
    `doc/clerk.md` describes a poller not yet built: DEV-1000 is built to this branch,
    what the build proves wrong comes back here as a second Ruling and Fix, and the
    clerk's own command line, run once by hand, merges this PR. Not taken: merging now
    and saying "Clerk DEV-NNN" by hand, with `main` naming three things that do not
    exist.
  - Building the poller (cusoon2 PR 1543) changed six things, Greg's Rulings 11 to 16 of
    20 Nov. The clerk runs with `--permission-mode auto` and one allowed command, `gh pr
    merge` of a Kogo PR URL with `--merge --match-head-commit`: auto mode refuses a merge
    no person approved, and the rule lets through Kogo's PRs alone. Not taken: `Bash(gh pr
    merge *)`, which would merge a cusoon2 PR; the alias `opus` for the model, which
    changes it with nobody deciding. The merge names the sha its checks ran on, since a
    run's wrapper may push after its `Fixed:`, and a head that moved is handed on. The
    poller sees a merge as the issue turning Done, so a PR without "Fixes DEV-NNN" starts
    no clerk and a Done set by hand is handed on. For a clerk that fails the poller posts
    its own `Clerk:` comment, the exit and the last lines, which the lead reads as a
    failed step and Greg restarts by hand, as the poller starts no step twice. A
    speculative run is labelled with `lin label`. A merge that changes the poller's own
    file is handed to Greg to restart it: a clerk that did would stop itself.
  - The merge takes the full sha, from `git rev-parse HEAD` in the worktree after the
    checks (Greg's Ruling 17, 20 Nov): `gh` matches the head against the whole one, and a
    short sha from a step's comment would be refused and handed on as a head that moved.
  - The clerk writes its comment and brief files under `/tmp`, in a `mktemp -d`
    directory, never in a checkout (Ruling 18): one left in the worktree makes it not
    clean, and the clerk that tidies after the merge would leave it and hand on.
  It changes five entries besides "The lead merges": in "Kogo's async runs" the table is
  now in `doc/clerk.md`; in "The side-by-side run" the clerk runs the comparison, under
  `doc/clerk.md`, "Merging"; in "The lead lists Greg's next moves in two lists" nobody
  says when a Not yet move is ready, a fresh "Lead" shows it; in "The lead does not run
  other sessions' steps" Greg starts only the steps kept in Zed, and the clerk launches
  the review and the fix; in "Greg answers the lead with numbers and letters" `884 back`
  is gone, the clerk seeing a Zed session's comment.
  Reopen if what is handed on waits too long for a "Lead", or the clerk merges what a
  lead would have stopped.
- **The clerk merges `main` into a Kogo PR behind it** (20 Nov 2026, Greg; DEV-1013).
  When the head does not hold `origin/main`, the clerk merges it in the worktree, pushes,
  runs the checks on the merged tree and merges on the new head, fetching just before the
  merge and doing the same once more if `main` moved; only a conflict launches a Fix. A
  clean merge of the base changes nothing the Review read, so it is the one commit the
  clerk makes. Not taken: a Fix run for each base merge (DEV-1005), which cost Kogo PR 111
  two runs, and whose cost grows with the square of the PRs open. A third tip of `main`
  is handed on, not chased. `lin merge-check` merges `renew` clean into a cusoon2 PR too
  (DEV-1202), Cloud CI running on the pushed head; a Fix is kept for a conflict, and for
  a port's PR when `renew` brings more than `doc/`, `infra/`, `frontend/` or `site/`,
  since its pin may then move. Reopen if a clean merge breaks what a Review passed.
- **The lead's and the clerk's instructions, revised from a day's use** (20 Nov 2026,
  Greg, item by item; DEV-1023). Each cost a round trip on 20 Nov.
  - A Budget outgrown is handed on only when a Fix or a Question of the Review cuts
    something or doubts a thing added; otherwise its sizes go in `Merged:` or `ready`.
    Six hand-ons asked "accept the size?" and each answer was yes. The Review brief asks
    it to answer each thing that could go as a Fix, a Won't fix or a Question. It
    changes "what is handed on" in the entry on the clerk above. Not taken: handing on
    every overrun.
  - A cusoon2 `ready` line says which of two reviewed PRs merges first when exactly one
    is a port and the other could put it behind `renew`. Not taken: the lead holding small
    cusoon2 launches while a port is in its Fix, which idles work for as long as a Zed
    step waits on Greg.
  - A port's PR behind `renew` is caught up by a run, with no `kogo/run.sh`, when every
    path the merge brings, renames split, begins `doc/`, `infra/`, `frontend/` or
    `site/`. The run reads nothing there (read in `kogo/run.sh` and the Gradle build,
    20 Nov), so the comparison is the one the head passed. Not taken: the issue's list of
    the run's inputs (`backend/`, `jooq/`, `kogo/`), which had missed the Gradle build and
    fails open when an input is added; the four fail closed. Reopen when `run.sh` reads
    under one of them. `mise-tasks/` joined them with DEV-1292; `APART` in cusoon2's
    `mise-tasks/linear-merge-check` is the list.
  - A run's step comment is under its marker line: the rule on a comment's first line was
    false for every run's as written, and one clerk reported a Handoff missing. It
    changes "a step's comment counts only when its first line is the one on the issue"
    in the entry on the clerk above.
  - A run that cannot start is tried again by the launcher, not the clerk: cusoon2's
    wrapper already retries once after a preemption, and a setup failure joins that
    (DEV-1027). Not taken: the poller starting a clerk to relaunch, a new event and a new
    rule for the same retry.
  - A change of a port's form that later pieces will copy goes on paper first, and a
    brief that proposes a rule asks for its count over every instance. The limit to a
    form others copy was taken here: a paper costs a run, a review, a fix and Greg's
    merge, and "changes the form" alone would be read as every port.
  - A choice about the language is put to Greg from its use: the plain code, the Kotlin
    today, then what each option's author writes.
  - `doc/roadmap.md` loses its State column, a day stale within a day of its writing
    (rows 6a, 6b, 9, 11 and 12 merged and blank). Not taken: the clerk marking a row at
    each merge, which needs a commit of the clerk's to `main`.
  - How a cusoon2 run gets Kogo's documents and tool is in `doc/clerk.md`, "Launching a
    run", where a brief's writer reads; the issue had it in cusoon2's
    `doc/plans/async-agent-runs.md`, under a heading that section does not send to.
  - Not taken: a notice to Greg when an issue is labelled `lead`. "Bump" stays.
- **The emitted Go names its source inline, by a relative path** (15 Nov 2026). Each line of
  Go begins with its own position, `/*line ../../src/a.kg:26*/`, padded so that a file's
  code starts at one column, then indented a tab for each block or closure it is in. Nobody
  reads the Go (principle 5) until an agent chases a panic or an emitter fault, and then every
  line it loads costs: in example 22 the `//line` lines above each line were half the file's
  lines and 56% of its bytes. Inline and relative, the same mapping holds on half the lines
  with about a third of the path, and the same program emits the same bytes on any machine.
  The indentation shows which closure a line is in, where `either`, `db.tx` and the scan
  functions nest. Go resolves a relative path from the directory of the Go file that holds
  it. Limitation: move `<out>` or the sources relative to each other and traces name a path
  that is not there, with the line still right; emit again. Not taken: a directive on a line
  of its own, which doubles the lines; directives only where the line jumps, which saved 8 of
  101 in example 22 and lets positions drift into code that has none; one at the end of the
  line, which sets the newline's position and so must name the line before; an option to
  omit them, which costs an agent the trace it needs most, when one `sed` strips them;
  keeping `//line` lines and running gofmt over the output, which keeps every position
  (checked over example 22's 156 statements, calls and closures) in about 5 lines of code,
  but doubles the lines, and an agent's tools count lines (a read's limit, grep's context, a
  diff's hunks), while inline each line carries its own position; gofmt cannot run over the
  inline form, since it moves a directive before `func` or `}` to a line of its own, which
  shifts that line by one; absolute paths, half the file's bytes and different on every
  machine. Reopen if Go stops resolving a relative path from the file's directory, or an
  application must move `<out>` after emitting.
- **`newId()` is not a parameter** (16 Nov 2026; spec 7). It reads the clock and randomness,
  yet is the one exception to "no ambient state", because an id's value never changes what a
  program does. Not taken: an `Ids` handle passed as `Clock` is, which adds a parameter to
  every function that writes a row and moves every port a step from its Kotlin. The
  side-by-side run of DEV-853 compares rows without pinning ids, by pairing each side's own.
  Reopen if a test needs fixed ids and cannot pair them.
- **`randomString(n)` is a prelude function, the second exception to "no ambient state"**
  (20 Nov 2026, Greg; DEV-994; spec 7, 12). A session's token is a secret that the page sends
  back, and `newId()` is an id, not one. It passes the test `newId()` was let in by, that its
  value never changes what a program does, so it is no new kind; the application's Kotlin and
  its tokens stay as they are. Not taken: the token made by Postgres in the statement that
  inserts it (`replace(gen_random_uuid()::text, '-', '')`), which needs no change to Kogo but
  changes the application's Kotlin first and the token's form, though it has the precedent of
  ids made in Postgres by a function both sides call (16 Nov). Each character is drawn by
  rejection: a byte of 248 or more, past four times 62, is read again, so each of the 62 is
  as likely as any other; a byte modulo 62 would make `a` to `h` a quarter likelier. Not
  taken: Go's `rand.Int(rand.Reader, 62)` per character, even too but a big integer each
  time. Reopen if a program needs another alphabet, random numbers or bytes, or a test needs
  a fixed token.
- **Kogo's ids are UUID version 7; an application's `main` may hand over its own** (16 Nov
  2026, amended 20 Nov). cusoon2's ids are its own layout, 65.5 µs ticks since 23 Feb 2018
  in the first 48 bits, made for index locality, which version 7 gives; Postgres 18 has
  `uuidv7()`. The two never sort together: a version 7 id made now sorts after cusoon2's ids
  from before about November 2021 and before every later one. So an application whose ids
  are not version 7 and that hands over no maker gets rows that do not sort with its own by
  id: it makes its ids in Postgres, by a function both sides call, or orders those queries
  by a time. Not taken: cusoon2's layout in the prelude, which is specific to one
  application. Amended 20 Nov 2026 (Greg; DEV-995; spec 7, 12): an application keeps its
  own format. Its `main` hands the runtime its id maker, in Go, with
  `kogo.MakeIdsWith`, once and before any id is made, else a panic; `newId()` then calls it,
  and with none handed over gives version 7. cusoon2's ids are on their own clock and never
  go backwards within a process, its Kotlin lists a booking's passengers in id order, and
  Kogo, with no state between calls, cannot write that layout. Kogo's own ids now increase
  within a process too (the lead's, 20 Nov), by RFC 9562's method 1 (6.2): `rand_a` is a
  12-bit counter, set at random below 2048 in each new millisecond, so a millisecond holds
  at least 2048 ids before borrowing the next; the time never goes back from the last id's,
  so a clock that goes back holds the last millisecond and counts on. Not taken: (b) a
  second kind of extension, an application's Go for a function that is not pure and changes
  nothing, the general layer, which waits for a second need; (c) the application moving to
  version 7 and no longer ordering by id; methods 2 and 3 of 6.2, a random increment of the
  74 random bits or a finer fraction of the clock, which hold as much but read less plainly
  in hex. Reopen (b) when a second function an application needs reads the clock,
  randomness or a remembered value.
- **cusoon2's databases are transient, not forbidden** (16 Nov 2026, Greg). `cusoon` and
  `cusoon_b` are the stacks' own and re-created all the time, so a session uses a database of
  its own for writes and reports a mistake in its step's comment rather than stopping. Not
  taken: "read-only to you, never write or migrate them", whose weight turned one wiped
  database (DEV-853) into a halt, an incident report and a guard, when nothing in it was
  needed. Reopen if a stack's database comes to hold data that is not re-created.
- **The spec's prelude lists are the target, built as ports need them** (16 Nov 2026;
  DEV-875). About fifty listed names are not declared; building all is some 600 lines no
  program needs yet. Not taken: building them all now; cutting the spec to what exists,
  which hides what is coming. Reopen if ports keep meeting the same names.
- **A port aims at exact behaviour, shown by running; a difference is fixed or accepted on
  the record** (16 Nov 2026, Greg; `doc/design.md`, "Ports"). Code moved from Kotlin to Kogo
  aims to behave exactly as it did. Principle 3 does not give this, since a port's SQL and
  what Kogo leaves out are rewritten, so each piece is run beside its Kotlin and compared
  exactly. A difference is fixed, or Greg accepts it, recorded with what differs, why
  matching costs too much and the cases it covers, which the comparison then forgives and
  nothing else. Not taken: stating the language's aim a second time beside principle 3;
  requiring zero differences with no way to accept one, which makes the smallest corner a
  blocker; passing a documented corner without a decision, which lets a port drift. Reopen
  if accepted differences pile up in one place, which says the prelude should match there.
- **A port transliterates; SQL is covered, not marked** (16 Nov 2026, Greg;
  `doc/porting.md`). A port keeps the Kotlin's names, order and structure, and marks each
  departure outside SQL with a comment, a line in the handoff and a case that reaches it.
  Every SQL statement departs, so instead each is run by the side-by-side script, both ways
  where it can go two, a read that can return nothing (`query`, `queryOne`, `exists`)
  included; `querySingle` is one-way. A service the Kotlin had by injection becomes a `tx`,
  `db` or `clock` parameter with no mark. Not taken: idiomatic Kogo resting on the
  comparison alone, which a reader cannot check against the Kotlin; a marker on every
  statement or every handle, which says nothing; running each read once, which misses the
  found-nothing branch where ports differ most. Reopen if a tool counts statements run, or a
  port's comparison misses a departure a mark would have shown.
- **The side-by-side run is Kogo's regression test** (16 Nov 2026). The lead runs cusoon2's
  `kogo/run.sh` against a PR's worktree before merging it, unless it changes only `.md`
  files, and a changed result does not merge (`doc/lead.md`, "Merging"). Not taken: running it in every
  session's own tests, which needs cusoon2's Kotlin build where a run has none; running it
  after the merge, which finds the break once it is on `main`. Reopen when Kogo has a
  comparison of its own that needs no cusoon2 checkout.
- **The lead lists Greg's next moves in two lists** (16 Nov 2026, Greg; `doc/lead.md`,
  "Talking to Greg"). You can do now, each with its exact phrase or label, and Not yet, each
  with what it waits on and who will say when it is ready; a move changes list only when the
  lead says so, and every reply opens with what waits on Greg, in bold. Not taken: one list
  mixing the two, in which a move not ready sits among ready ones and can be started too
  soon. Reopen if Greg finds the split hides what matters most.
- **The lead does not run other sessions' steps** (16 Nov 2026, Greg; `doc/lead.md`, "What
  you own"). A Pickup, a Code review or a Fix runs in Zed or as an async run, chosen by the
  lead and started by Greg; the Zed session already open on an issue is the first choice for
  its next step while its context is warm, except a Code review of what that session wrote:
  a session cannot review its own code, though it can fix it, and the session that reviewed
  can fix too. Not taken: the lead's own subagents, whose output fills the lead's session
  and whose review would be the lead's, not the reviewing model's. The mistakes behind it
  were made in DEV-880 and DEV-881 on 16 Nov 2026. Reopen if Greg asks the lead to make a
  step itself.
- **A port's difference may be owed, not only fixed or accepted** (16 Nov 2026, Greg;
  DEV-884; `doc/design.md`, "Ports"). Three outcomes. Fixed: the port or Kogo was wrong.
  Accepted: a corner where matching costs too much; Greg decides, it stays for good and
  does not block replacing the Kotlin. Owed: the port leaves out something the Kotlin does
  because Kogo cannot yet do it; Greg decides, as with accepted, since nothing the
  comparison forgives is forgiven unless he said so; recorded with what is left out, the
  issue that will close it and the cases it covers, forgiven until that issue closes, and
  it blocks replacing. The MVP is done at zero differences beyond those accepted and owed,
  since it stops at the comparison. The case was DEV-879: `sendInvite` queues an email and
  Kogo has no mail. Not taken: recording such a gap as accepted, which reads as kept for
  good; holding the MVP until Kogo can send mail; the lead agreeing an owed difference,
  which lets a gap be forgiven before Greg has seen it; the porting session deciding
  alone. Reopen if owed differences are left open after their piece is otherwise ready to
  replace its Kotlin.
- **Each step's comment is posted once** (16 Nov 2026, Greg; `AGENTS.md`, "Workflow").
  A Handoff, Review, Fixed, Ruling or Merged goes in full on the PR and its first line alone
  on the issue, which carries the PR, the sha and the counts and is all the board and the
  lead's polling read. An async run is the exception: its `answer.md` is the full comment,
  which the wrapper posts whole, and it holds an interrupted run's handoff. A comment with
  no PR, a launch or `Lead:` comment, stays on the issue in full. Not taken: both copies in
  full, as before, one more post a step and two texts that can differ; the issue alone,
  which a run cannot read; a one-line `answer.md`, which costs a cusoon2 PR and loses an
  interrupted run's handoff. Reopen if a reader needs the issue to tell the whole story.
- **Greg answers the lead with numbers and letters** (16 Nov 2026, Greg; `doc/lead.md`,
  "Talking to Greg"). Each move in You can do now is numbered and a question's options are
  lettered, so `1 3 b` says two moves done and option b; a Zed session back is `884 back`.
  Numbers are those of the lead's latest list, restated each reply. Not taken: letters for
  moves, which a question's options already use; a "Done:" prefix, which numbers make
  needless. Reopen if a renumbered move gets answered by its old number.
- **A type with fields is a data class, and its body holds only overrides** (16 Nov 2026,
  Greg; spec 3.1, 3.4, 14). Every property is a `val` of its constructor, the body holds
  only the `override fun`s of its interfaces, and everything else is a top-level or
  extension function. Locality first (principle 2): a plain class can hold private, mutable
  state that its methods read, as cusoon2's `Model` holds `tenantId`, and a call then
  depends on what is not in its signature; with data classes a value's state is its
  constructor and a function's inputs are its parameters, and the `tx` in
  `held.acceptInHouse(tx)` is that rule showing. One way to do each thing second (principle
  6): Kotlin gives a method three homes, Kogo two that mean the same. The compiler third:
  `==`, the wire, a SQL row and `toString` are each one walk over a data class, where a
  plain class would need `==` defined, which in Kotlin is identity and in Go a pointer. The
  cost, measured on cusoon2's backend (about 18,000 lines outside generated code, by grep,
  so rough), is small restated fields and one wall. `HeldBusiness`, two fields and three
  subclasses, cost DEV-879's port about five `override val` lines, and `Failure`, one field
  and four subclasses, would cost four. The email classes share a field or two (`payload`;
  `booker` and `invoice`), restated at a line each, as well as functions (`closing`, `bcc`)
  and a lazy database read, which become top-level functions and a parameter whatever this
  rule says; the thirteen GraphQL value classes extend generated types that typed RPC
  replaces. The wall: a base class whose constructor carries a marker binds every subclass,
  and an interface carries none, so a wall written as an interface can be implemented by a
  file that does not opt in; DEV-879's port of `HeldBusiness` had that hole for reads. So a
  class that is a wall becomes a data class with a marked constructor that the kinds hold
  (`AtBusiness` holds a `HeldBusiness`; DEV-888), which walls reads and writes and restates
  no field. It works where the shared part is data; a wall that needs different behaviour
  behind one type still needs an interface, and has the hole. A marked data class is never
  read from a request (DEV-890). Not taken: plain classes, which bring private state and
  identity; inheritance, to save the restated fields. The two halves differ: no private or
  mutable state carries the principle, while no other functions in the body is nearer
  taste, since allowing them would change nothing about state. Reopen that half if ports
  keep reaching for a method in the body; reopen the restating if a port meets a base with
  many fields and many implementers, or a wall needs an interface, which would then have to
  carry a marker that binds its implementers.
- **The two boxes end each reply that reports or changes the state of work** (16 Nov 2026,
  Greg; DEV-897; `doc/lead.md`, "Talking to Greg"). They exist so that Greg never starts a
  move too soon, so they are restated whole, each row standing on its own, and a reply that
  only carries on a discussion leaves them out whole. Not taken: boxes in every reply, a
  discussion's included, which pushes the open question off his screen. Reopen if Greg
  starts a move too soon.
- **An application has no bindings with an effect; it may add pure functions in Go, as
  extensions** (17 Nov 2026, Greg; spec 13; `doc/work.md`, "An application's own
  extensions"). It narrows "An application may have binding files of its own" (15 Nov),
  which was never built. Every binding that reaches a database, a network or a clock is
  in this repo, and an application's `main` makes the prelude's handles and implements
  none.
  - **Why effects are closed.** The rules of 17 Nov hold only over a closed set of
    bindings with an effect. "`act` cannot reach the database" and "no action runs in a
    transaction" are true while no binding does either out of the checker's sight, and an
    application's binding is Go that this repo never tests: one that kept a connection
    pool of its own would write from `act`, and the checker would pass it.
  - **Why pure functions are open.** This entry first closed every binding, the same
    morning, and named what would reopen it: a dependency Kogo should not carry. PDF was
    that, the first time it was tested. Greg: a PDF library in Kogo, as pgx is, is
    premature and overkill; and other languages let a program wrap a library. Only
    effects needed closing.
  - **An extension**: its functions take values and give a value, with no handle and no
    `action fun`; each carries a marker of the application's, so a file that calls one opts
    in at its top; its binding file, its Go and that Go's dependencies live with the
    application. Kogo's own Go stays with no new dependency (15 Nov).
  - **What the entry of 15 Nov feared.** It refused clients written in Kogo over a general
    HTTP handle for "signing, JSON and retries". None stands: no call of cusoon2's signs a
    request (searched on 17 Nov), and the credentials sit on the handle, made in `main`;
    JSON is read by key through `Json`, in Go; retries are off, and the runner's.
  - **What may enter the prelude.** A binding that passes four tests: it is mechanism, and
    decides nothing an application would decide differently; its declaration names nothing
    of one application; it says `action` if it changes something outside (20 Nov 2026,
    below); and it lands with its Go and a test (15 Nov). One that fails a test and is taken anyway
    is recorded here by name, with the test it fails.
  - Not taken: every binding closed, with PDF in the prelude behind a library or a writer
    of our own; and every binding open, under which each guarantee of `doc/gates.md` and
    `doc/work.md` gains "unless an application's binding does".
  - Accepted cost: that an extension is pure is its author's word, and its Go is tested
    in the application's repo, not here. It is handed no connection, no credentials and
    no context, so a mistake there does not make an effect by accident.
  - Reopen if an application needs an effect the prelude cannot give in a general form.
- **The runner holds what is a fact for every queue, and a queue states what is a choice**
  (17 Nov 2026, Greg; `doc/work.md`, "Workers"). The line for hand-written Go is what
  another application would need unchanged, and cusoon2's own queues are its first test:
  where two of them differ, the matter is a choice, and the queue states it as a number or
  as a name that Postgres checks.
  - **The runner's.** Whether a row is done (`done_at`), what is owed, the lease and the
    back-off: no queue of cusoon2's varies them.
  - **The queue's.** `attempts`, `soonest`, `fair` and `find`.
  - **First applied to the order.** `doc/work.md` had one order for every queue, rows with
    a `not_after` first. It was drawn from the charge alone, and under it every reminder
    in the outbox went before a tenant's other mail. `soonest` replaced it: a queue may
    name the column of times its rows go first by, and mail names none.
  - Not taken: the one order, with the change to mail recorded as a change of behaviour.
  - The charge's half of "An effect someone is watching" (`doc/work.md`, agreed 17 Nov), a
    hosted-page charge stamped with a `not_after`, is withdrawn: see "A hosted-page charge
    has no `not_after`" below.
  - A choice the runner makes for every queue is recorded here by name. Its two lanes are
    gone, and where an alert goes is the application's (both below).
  - Reopen if a queue needs an order that one column of times cannot give.
- **A function that acts says so, with the marker `Acts`, and the call that changes
  something outside is `perform`** (17 Nov 2026, Greg; respelt `action fun` on 18 Nov
  2026, below; `doc/gates.md`, "A function that acts says so"; `doc/work.md`, "An
  endpoint is declared once").
  - **Why written.** A function's type and its failures are in its signature; whether it
    changes something outside was the one thing a caller relied on that was worked out
    through what it calls. A line added to a helper changed what its callers were with no
    word of theirs changed, the error came up files away, and a lambda kept in a value, a
    `::` reference and an interface's `fun` carried an action past the walk.
  - **Why a marker.** It adds no syntax, and it is Kotlin's own rule: a function that uses
    a marked declaration carries the mark and demands it of its callers (run on Kotlin
    2.4.0). Kogo only restricts it: no file opts in, the mark must be true, a marked
    function keeps out of a transaction, and an action is not kept in a value.
  - **Accepted cost.** `Acts` is the one marker held by the function and never by the
    file, against spec 11's rule for every other, and spec 11 says so. It is also a marker
    the checker knows by name, which comes near the annotation magic principle 2 refuses.
  - **Why `perform`.** `send` was too weak a word for a call that changes something, and
    the method does not say it: a `DELETE` is an action and a lookup may be a `POST`.
  - Not taken: the kind left worked out; `action fun`, a word of Kogo's own, which is
    plainer and keeps spec 11 to one rule; two environments, one that can act.
  - Respelt `action fun` on 18 Nov 2026 (DEV-894, below), which reopened it.
- **Only a binding that acts is marked: a binding says `action` or nothing** (20 Nov 2026,
  Greg, in the design session on outside calls; DEV-984; spec 7.1 and 13; `doc/gates.md`,
  "Only a binding that acts is marked"). It reverses `doc/gates.md`'s bullet of 17 Nov
  2026, "A binding says what kind of call it is", which put `lookup` before `external` on
  a binding that asks and changes nothing. Greg: "remove lookup with no test", "And no new words".
  - **Why.** The checker asks one thing of a binding, whether it may run in a transaction
    that can be rolled back and run again, and `action` answers it. Nothing read `lookup`;
    it put the clock, the console and a network call under one word; and the forced
    choice it was added for ("An outbound binding that says neither `lookup` nor `action`
    is an error", `doc/work.md`) cannot be checked without two new words. The idea of a
    lookup stays, and so do `Lookup`, `lookup(...)` and `ask` in `kogo.http`.
  - **The printed table** (`doc/gates.md`, "asks and acts"), for which the word was the
    reserved hook, is given whatever it needs to find an operation's `asks` lines when it
    is built.
  - Not taken: keeping the word, unread, with the spec saying so; a test that lists every
    binding on a handle with its decision, which asks the same author twice and misses a
    new handle class; a forced choice in the language, with a word marking a handle class
    and a third word for a binding that takes a handle and calls nothing (a guess of 20 /
    20).
  - Accepted cost: a binding that changes something outside and says nothing is its
    author's mistake, and nothing finds it. Reopen if one is found in the prelude.
- **A transaction's kind is its handle's type: `Tx` is any, and `SerializableTx` is one
  that is rerun on a conflict** (17 Nov 2026, Greg; `doc/gates.md`, "Two kinds of
  transaction"). Kogo is to support explicit locking as naturally as cusoon2's way.
  - **Why.** The designs assumed SERIALIZABLE in three places: spec 15.3 has the server
    always open it, a gate could not lock, and no level was stated for a worker. cusoon2
    itself runs both ways, its requests serializable and its daemon and logins at READ
    COMMITTED with locks, and chooses a read's lock by a flag on `Model` when it runs, so
    one call sends three statements. Which kind of transaction a function is in was the
    last thing it relied on that nothing wrote.
  - **The rule.** A function that takes a `Tx` assumes nothing and locks what it needs;
    one that takes a `SerializableTx` may read with no lock, and is not handed a `Tx`. A
    `SerializableTx` fits a `Tx`. The type says which `db.tx` gives and which the server or
    the runner opens, with no default. A gate on a `Tx` may lock.
  - **Accepted cost.** A read used both ways is two functions in a port, or one that
    takes a lock the Kotlin does not. A gate on a `Tx` cannot run in Postgres's read-only
    mode, so a `select` of a function that writes passes it.
  - Not taken: the level on the list or in `main`; a flag on the handle.
  - Not taken (24 Nov 2026, Greg, on DEV-1142's B137): `kogo check` refusing a read with
    no lock in a function that takes a plain `Tx`. Whether a read needs a lock turns on
    what its author does with the answer, and a rightful lockless read on a `Tx` (an
    `exists`, a setting, a cached row) would need a lock it does not want or a new mark.
    Check holds a transaction's kind at the call (`needs-serializable`), not what a `Tx`
    function locks. Reopen if a port's bug comes from a lockless read on a `Tx`.
  - Reopen if the two functions of a shared read become the common case in a port.
- **A binding's behaviour is Kogo's: the spec states it, and a Go default it does not
  state is turned off, with a test** (17 Nov 2026, Greg; `doc/design.md`, "Keeping the
  general language open"; `doc/work.md`, "What Go would decide, Kogo states"). The rule
  for values, never to inherit Go's by accident, now holds for what reaches the network.
  For `kogo.http` it settles five things: a second send, redirects, a proxy from the
  environment, an answer's length and JSON's numbers.
  - The rule does not say which way a default goes, only that it is written and tested.
- **A keyed call may be sent a second time, at once and under its key, when a kept
  connection fails before any answer** (17 Nov 2026, Greg; the same section). It is Go's
  own behaviour, kept on purpose and stated: `performOnce` may be sent again, `perform`
  never, `ask` may be, and each second send is logged.
  - **Why kept.** It is none of the three retries cusoon2 refused in its DEV-714: it
    never follows a timeout, has no delay and keeps the key. Of a charge's three cases it
    turns two that are `Unknown` today into a recorded answer and leaves the third as it
    is. A key already means a repeat is the same call, and the runner relies on that after
    a crash. cusoon2's JVM very probably does the same today, unchosen.
  - Not taken: the second send turned off, the letter of DEV-714.
  - Reopen if a service is found that charges twice under one key, or if a second send is
    ever seen to end worse than `Unknown`.
  - A 429 to the second send is `Unknown` since 4 Dec 2026 (DEV-1542, below); the second
    send is kept.
- **A restriction is carried by a form that looks special, or by a type, and not by a rule
  on how an ordinary call's argument is written** (17 Nov 2026, Greg; `doc/gates.md`, "The
  table is printed"). The `sql` literal and the lists look like Kogo's own, so their
  rules surprise nobody; a call that looks like any function should take what any function
  takes.
  - **First applied to the printed table.** Its `asks` and `acts` lines name the function
    that calls the service, which needs no rule. Naming the endpoint needed its argument
    written as a top-level `val` or a call of a top-level function: a sharper table, and a
    straitjacket on `perform`. Greg took the slightly less useful table.
  - **Rules of this kind already taken**, each because nothing else held what it holds: a
    proof's transaction written only before the dot (`doc/gates.md`), the five SQL calls
    on a `Tx` written before the dot (spec 10.2), and a lambda that fails or acts passed
    straight to a prelude function (spec 9; `doc/gates.md`). Another is recorded here.
    The first was widened on 18 Nov 2026 to the position of a proof's marked `tx` in a
    proof's constructor (below).
- **Each queue is served on its own, one row at a time, and there are no lanes**
  (17 Nov 2026, Greg; `doc/work.md`, "Each queue is served on its own"). cusoon2's urgent
  lane exists because its daemon does one thing at a time; a loop for each queue ends the
  cause, where lanes in Kogo would have carried the work-round into the language.
  - **Why it is safe to try.** Both of the Kotlin's notes on running one thing at a time
    are about one queue, which still has one worker. A deadlock between queues is rerun.
  - **Made in Go alone.** What goes into the Kotlin first is what the side-by-side run
    would see: the schema, a statement, a result. This changes when a row is served and
    nothing of what serving it does, and the runner is no port. The Kotlin's daemon stays
    as it is, so the two differ in timing: a difference Greg accepted.
  - **Not established:** that no two queues rely, unsaid, on not running at once. One
    test stands in for the Kotlin's proof before the runner replaces the daemon: every
    queue side by side, and one at a time over a copy, must leave the same rows.
  - Not taken: two lanes as Kogo's words; lanes the application names, with a stated
    sweep; a pool of workers.
  - Reopen if that test, or production, finds two queues that must not run at once: the
    answer is then to state that pair, not to make every queue wait.
- **The runner says when to alert, and a function of the application's sends it**
  (17 Nov 2026, Greg; `doc/work.md`, "An alert is the application's to send"). Every
  `work` list names one, with no default: it takes the environment and an `Alert` of what
  the runner knows, holds no transaction and is an `action fun`. It is called after the
  commit that failed the row and is best effort, as the Kotlin's is, so nothing goes into
  the Kotlin first.
  - Not taken: each queue's `failed` queuing the alert, a habit of 16 queues and a row
    the Kotlin does not write; the runner sending mail, with the wording in Go.
  - Reopen if an alert lost to a server that was down is ever missed: a row would then
    hold it.
- **The lists are one mechanism, stated once: one rule for a role's shape and one table of
  roles** (17 Nov 2026, Greg; `doc/lists.md`). Six lists and fifteen roles had each been
  designed alone, against principle 6. A function the runtime calls takes the handle it
  runs in, the environment, what it is about and what it works on, in that order; the
  checker fits stages from the table; spec 1 keeps three additions, the third being lists
  (four since DEV-894, with `action fun`).
  `enter` gains the environment, the one shape that broke the rule. The spelling has at
  most two forms, which DEV-894 inherits.
  - Asked for by Greg on agreeing: a deep dive into what the lists are for, how they do it,
    and other ways, more explicit or as magic and expressed differently. The mechanism
    stands until then. Done: kept, below.
- **Kogo's hand-written Go keeps spec 7 itself, and its cases are listed once, in a test**
  (17 Nov 2026, Greg; `doc/work.md`, "How it is tested"). It reads the time and waits only
  through a clock it is handed, the runner's SQL takes the time as a parameter, and every
  boundary can be made to fail in a test. The spec states the runner's rules in prose; the
  full list of cases is a Go test over a table whose rows read as sentences.
  - Not taken: the cases as a table in the spec with a test for each row, two copies of
    one thing; Go's fake time for tests, which keeps off the network where the runner's
    tests need Postgres.
- **That Greg does not read Go is no hard rule** (17 Nov 2026, Greg). Agents write and
  review it, and he will glance at it. The line between Kogo and Go rests on what the
  checker can see, not on who reads: what moves into Go has no `action fun`, no proofs and no
  printed table. So no decision of 17 Nov changes. One earlier reason leaned on it, for
  declaring routes in Kogo (`doc/gates.md`, "Weighed and not taken"): left for the deep
  dive on the lists. Settled below: routes are Go.
- **The lists stay: the runtime calls Kogo through a table, and a list is the one place a
  function gets its role** (17 Nov 2026, Greg; `doc/lists-assessment.md`, choice A). This
  closes the deep dive that `doc/lists.md` and `doc/remains.md` held the mechanism open
  for, and leaves DEV-894 free to spell the lists as valid Kotlin (it kept them Kogo's
  own: below).
  - Not taken: the application writing the pipeline over prelude helpers (`db.gated`,
    `db.effect`). The list would not go away, since the wire names and the TypeScript need
    it; a gate's rules would start at an argument of a prelude call, against "A restriction
    is carried by a form that looks special" above; and an effect written without the
    helper can charge twice.
- **Routes are Go in the application's `main`** (17 Nov 2026, Greg; `doc/lists-assessment.md`,
  choice B; `doc/gates.md`, "Routes that are not operations"). Each route calls an ungated
  operation of an `api` list that `main` does not serve to the browser. This reverses the
  `routes` list agreed earlier the same day: the language loses that list, `Response`,
  `Secret`, `status`, `redirect`, `Request.query` and `Request.body`, and `doc/design.md`'s
  "paths and other routes stay out of the language" stands again. Commands are not
  affected and stay a list. `Json.Companion.parse` stays, for passkeys.
  - **Why.** cusoon2 has two routes, which do not pay for a list, two prelude types, two
    members of `Request` and a section of the spec. The reason the list was taken, that
    Greg does not read Go, is no hard rule (above), and a route's translation is pure code
    at the edge, which the seam's rule below lets be Go.
  - **Lost:** a route's path in the printed file, and the checker's sight of each route's
    translation. What a route writes stays on its operation's lines.
  - **How Go calls the operation** was left open here and is settled: by the emitted
    types, through a handler `main` does not mount (18 Nov, below).
  - Not taken: the `routes` list.
  - Reopen at five routes.
- **The printed table names an operation's outside step on its first line, beside the
  gate** (17 Nov 2026, Greg; `doc/lists-assessment.md`, choice C; `doc/gates.md`, "The
  table is printed"). It is the one part of a role's order the table hid; the rest follows
  from the row's form and an effect's three steps. About 5 / 5. That the gate runs a second
  time after an outside step is left to the spec alone. If DEV-894 takes a call form, the
  prelude's signatures come with it and this still stands.
  - Not taken: only the spec's table; a line of order on every entry, which prints
    `gate, work` on most.
  - Reopen if a reader is found misreading a row's order from the table.
- **A `job` or `effect` that no `work` list names is an error** (17 Nov 2026, Greg;
  `doc/lists-assessment.md`, choice D; `doc/work.md`, "The list of work"). The checker
  refuses it, with a message that says to add it to a list's queues. About 10 / 10.
  - **What it refuses:** a declared queue parked switched off.
  - Not taken: allowed and never run, as the designs had left it, where its rows pile up
    and nobody is told.
  - Reopen if a queue needs to be declared and not served, for a deploy that switches one
    off.
- **Where Kogo ends and Go begins** (17 Nov 2026, Greg). The line rests on what the
  checker can see:
  1. Kogo is required for code that touches the database, acts outside, or decides who
     may do what: the three things its checker guards.
  2. Pure code at the edge may be Go where Go is clearly simpler. Code that Kogo calls is
     an extension, as now (`doc/work.md`, "An application's own extensions"). Code that
     calls Kogo is in `main`, as a route is.
  3. An application's Go reaches the database and outside services only by calling an
     operation. Nothing enforces it: `main` opens the pool, so a route written there
     could query it. It is the rule a reviewer holds `main` to.
  4. An application's Go names a list, an environment and the settings, and never a fun
     (12 Dec 2026, Greg, from a reading of cusoon2's Go: Kogo decides and Go hosts;
     DEV-1717, `doc/way.md`, "Go"). It mirrors spec 13's "a program's code never names a
     Go symbol". A list's name brings its operations: a route calls one by its `_op`
     value, with an input built by the emitter's chain (`doc/gates.md`). A `val` Kogo
     declares, which `main` reads to make a handle or the environment (in cusoon2,
     `stripeVersion`, as `doc/main.md` drew it, and `pricingRegistry`), stands under it,
     marked `@ForHost`. A Go test names no fun: it goes through a list, or the prelude.
  - **The wall** (12 Dec 2026, Greg, on DEV-1719's sizing; DEV-1733). The compiler
    holds rule 4: `kogo emit` writes the program under `<out>/internal/`, and one
    package at `<out>` of what Go may name (spec 13.2; `doc/design.md`, "The emitter"),
    so Go outside `<out>` that names a fun stops at `use of internal package`. What it
    protects is the gates: Go that calls a fun with a `Db` of its own goes around the
    list's check in silence. So `rpc.Table`'s fields are unexported too, and a `work`
    or `commands` list's environment has a chain, as an `api` list's has. It still lets
    through the pool, a fun reached as a method of a value Go holds, an environment
    written as a literal, and Go placed in `<out>` by hand: those stay a reviewer's.
    Not taken: a `kogo vet` over the application's Go, about as many lines, which needs
    the same mark and is a step outside `go build`, so `go run`, an editor and `go test`
    accept the breach; one Go package for the program with its funs unexported, which
    undoes DEV-1568's names and moves every emitted file; a reviewer alone, which let
    the one breach so far compile and pass its review. Reopen if a breach through what
    it still lets through is found in practice.
  - **The mark is `@ForHost`** (Greg, 12 Dec 2026): `@ForHost const val stripeVersion`,
    in the way's own words, "Kogo decides, Go hosts". It names no Go, as spec 13 asks of
    a program's code. Not taken: `@Hosted`, the sizing's placeholder, which reads as
    though the value were what is hosted. It is no marker (spec 11), and goes on a
    top-level `val` that is neither private, which is one file's, nor external, which
    is Go's already (`for-host`).
  - **The facade names each test file's environment when tests are emitted**
    (DEV-1733), beside the blank imports that link them: a test main outside `<out>`
    builds an environment that no list has, as Kogo's stand-in tests do, only so. Not
    taken: test mains inside `<out>`, which then may name any fun. The lead kept it
    when the Review asked, 12 Dec 2026.
  - **A `@ForHost` val's type holds no function** (DEV-1733's Review): the walk goes
    through a nullable, a type's arguments and a data class's properties, and stops at
    an interface, whose methods are among what the wall still lets through. Not taken:
    walking an interface's implementations too, which a value's type does not name.
  - **Two names that would meet in the facade are refused** (`go-name`), as two
    packages' environments both called `Env`. Not taken: the facade's names prefixed
    by their package, `ops_OpsEnv`, which every application's Go would read for a clash
    that a rename settles once. Reopen if a program needs two of a name.
  - **A Go test of an action alert calls `work.List.Alert`** (DEV-1733, for cusoon2's
    `opsAlert`): the alert the list was made with, as the runner calls it. Not taken:
    driving a runner over a row made to fail, which needs the database and a queue's
    failure for one send; dropping the test, which leaves the send untested, since no
    Kogo test may call an action.
  - **Why.** Two rules were written and disagreed on pure application code. "Go holds what
    another application of this shape would need unchanged" (`doc/work.md`, "Hand-written
    Go") put a route's translation and a PDF's layout in Kogo; the entry above, that the
    line rests on what the checker can see, says that hardly matters, since neither
    touches the database, acts, or decides access. This takes the second. The first stays
    as the rule for Kogo's own Go. Application Go that calls Kogo had no rule at all.
  - **The PDF's layout**, laid out in Kogo by the 17 Nov choice (`doc/work.md`, "A PDF is
    data that Kogo builds"), may be reopened under this rule when the PDF is ported, not
    before.
  - Not taken: keeping "what another application would need unchanged" with routes as an
    exception; writing no rule until cusoon2's `main` is on paper.
  - Reopen if a reviewer finds `main` querying the pool or calling a service in practice:
    the rule would then need the checker or the handler to hold it, not a reviewer.

- **A hosted-page charge has no `not_after`** ("simple"; 18 Nov 2026, Greg; `doc/work.md`,
  "An effect someone is watching"; `doc/charge.md`). It is not stamped with a time after
  which it is not made: "An effect someone is watching" (`doc/work.md`, agreed 17 Nov) is
  withdrawn for the charge. The charge behaves as the Kotlin's does today: owed until
  recorded, open while not failed and with no charge id (`hasOpenStripeChargeJob`
  unchanged), a crashed row replayed under its key after the lease, the poll's three
  fields as they are, the reset statement as the Kotlin prints it. `not_after` stays a
  runner's column with its one meaning, used by mail as in the Kotlin. It replaces
  `doc/charge.md`'s Q1, Q2, Q4 and Q5, which it closes.
  - **Why.** Greg, on Q5: the code had become "a nest of gotchas", from handling the
    0.99% and the 0.999% cases; he leans to simple code even where a rare, probably
    immaterial event falls through. Every gotcha of Q1 to Q5 came from this one rule:
    where the 40 seconds comes from, a crashed row stranded past its time, which clock, a
    "never tried" answer, application SQL over the runner's columns, a `tried_at` column,
    and a reset that must not revive a late row. The Kotlin's main cause of a late claim,
    one daemon thread shared with mail, is already gone: each queue has its own loop.
  - **Accepted cost.** When the daemon is down or the charge queue is backed up past the
    page's 40 seconds, the payer is told "Timed out" and the card is charged later:
    minutes, or hours after a long outage. One charge, recorded and emailed; the open row
    refuses a second attempt meanwhile. It is production's behaviour today.
  - **Kept: a waiting payer goes before an invoice run's charges.** `soonest` names a
    column of cusoon2's own, a `timestamptz` that the hosted page's request stamps with the
    handed clock's time and the invoice run leaves null (`payer_waiting_since` in the
    sketches; the name is cusoon2's to choose). The view `find` names carries it
    (*`find` superseded 23 Nov 2026 by "A worker keeps the loop over tenants" below*). The
    runner orders by it, nulls last, then `next_attempt_at`. It replaces the Kotlin's
    `order by stripe_customer_id is null desc`, and goes into the Kotlin first.
  - **Direction, unchanged.** The request makes the charge itself in an outside step, with
    the daemon as the net, which ends the polling: after the port.
  - Not taken: keeping `not_after` on the charge, with an answer to each of Q1 to Q5 and a
    guarded reset.
  - Reopen if a payer is in fact charged long after "Timed out" and it matters.
- **A row's `not_after` is stamped and judged by the handed clock** (17 Nov 2026, Greg;
  `doc/charge.md`, Q3). What inserts the row binds a time from it, and the runner's claim
  binds its own. No statement that reads or writes `not_after` says `now()`. It is spec
  7's rule and the Kotlin's habit (`JobQueue.kt:386`, `Outbox.kt:36-45`, `:99`), and
  `doc/work.md`'s `enqueueMail` already does it. With no `not_after` on a charge it stands
  for mail alone; the stamp for the charge's order is the handed clock's too.
  - Not taken: the database's `now()` everywhere, which reverses "the runner never says
    `now()`" (17 Nov); two clocks and a margin.
  - Reopen if web and batch run on two machines.
- **`record` gives `Either<String, Unit>`; `prepare` stays as it is** (18 Nov 2026, Greg;
  `doc/charge.md`, Q6; `doc/lists.md`). A `Left` from `record` fails the row as
  unrecorded, with the alert, and is how a step reports an event that is nobody's bug, as
  an invoice voided while its card was charged. A `Left` from `prepare` is a refusal, and
  a broken invariant there, as a tenant with no Stripe account, is a panic, which fails
  the row as not made with the alert. A panic in any step is a bug that the runner
  survives, never a way to report an outcome (spec 8 and 9 unchanged).
  - **Why.** Greg's concern: panics used as exceptions, a Go no-no. Catching one at the
    row's edge is the accepted pattern; raising one on purpose for a normal event is not,
    and a panic for `record` would have had the spec say "`check` is also how a step gives
    up".
  - Not taken: a panic for both; a `Left` for both, with a type `Stop.Refused` /
    `Stop.NotMade` for `prepare`, a new type for a case that is a setup fault.
  - Reopen if a second queue has an expected, alerting stop in `prepare`.
- **The runner calls `enter` at the start of each of a row's transactions** (18 Nov 2026,
  Greg; `doc/charge.md`, Q7; `doc/work.md`, "Discover, then enter"). With the claim it read
  in the first: before `prepare`, before `record`, and before `failed` and `recovery` where
  they run in a transaction of their own. What `enter` sets ends with its transaction, and
  the runner reads the row before it calls a step, so a step cannot do it for itself. It is
  the Kotlin's: each `withRow` binds the tenant (`JobQueue.kt:385`).
  - Not taken: `enter` once and each later step binding for itself: unbound, the runner
    finds no row to hand the step.
  - No reopen condition was given.
- **The runner's key has one text for every effect: `<table>-<id>`** (18 Nov 2026, Greg;
  the text the lead's, 18 Nov; `doc/charge.md`, Q8; `doc/work.md`, "A key comes only from
  the runner"). The effect's table name without its schema, a hyphen, and the row's id as
  Postgres writes it as text, as `stripe_charge_job-0193a1f2-...`. No effect states a
  prefix. The Kotlin adopts that text for the charge and the card job
  (`cusoon2-charge-<id>` and `cusoon2-card-<id>` today) before its effect runner is live,
  so a side-by-side run sends the same header and a row in flight when Kogo takes over is
  replayed under the same key.
  - **Condition, to confirm before the Kotlin changes.** The change is safe only before
    the Kotlin's effect runner is live, or with the charge and card queues empty: a row
    that crashed under the old key and is replayed under the new within Stripe's 24 hours
    is a second charge. `doc/work.md` says that runner is not live. Not checked: what key
    production's present charge path sends.
  - Not taken: `key "cusoon2-charge-"` in the effect, a word of the language to keep a
    string nothing depends on.
  - No reopen condition was given.
- **`kogo.http` logs every refused send** (18 Nov 2026, Greg; `doc/charge.md`, Q9;
  `doc/work.md`, "What Go would decide, Kogo states"). A 3xx or 4xx is logged in Go with
  its method, path, status and body. So a decline's code and request id reach support with
  no word from the application, and what is stored for the payer stays fixed words.
  - To settle when built: what of a refused body is safe to log for every service.
    Built on 19 Nov 2026 (DEV-978) with the body's first 4 KiB, by the lead's Ruling on
    PR 97: see "Taken building `kogo.http`". What is safe to log at all: no body, its
    length alone (DEV-1225, the lead's call).
  - Not taken: `Act.Refused(words, detail)`, with the runner storing `detail` in
    `last_error`: it widens `Act` for one caller.
  - No reopen condition was given.
  - Reopened and settled as b on 25 Nov 2026 (Greg): see "Five faults DEV-1198's trials
    found, mended (DEV-1225)".
- **A proof's transaction may also be passed to a proof's constructor, as that proof's
  marked `tx`** (18 Nov 2026, Greg; `doc/charge.md`, Q10; `doc/gates.md`, "A proof's
  transaction is used only before the dot"). It is written in two places: as the receiver
  of one of the five SQL calls, and as the argument of a proof's constructor in the
  position of that proof's own marked `tx` (`HeldBooking(id, booker.tenant, booker.tx)`).
  So "making a thing gives its proof" can be written. Still refused: kept in a `val`,
  passed to a function, returned, or passed to a constructor whose property is not a
  proof's marked `tx`.
  - **Why it holds.** The transaction goes from one proof into another, where both rules
    hold it again; only a file that opts in can call the constructor. Not held, as for
    any proof: that the facts put into the new proof are the new row's.
  - Not taken: the new proof holding the old (`booking.from.tx`): two shapes for one
    proof, and the rule on statements would have to say which nested proof it means.
  - No reopen condition was given.
- **`recovery` is not handed the reset statement, and no role gives a label** (18 Nov 2026,
  Greg; `doc/charge.md`, Q11; `doc/work.md`, "An alert is the application's to send"). A
  queue's recovery words refer to "the reset statement below", and the application's
  alert function prints `alert.recovery` and then `alert.reset`, so the statement has one
  source, the runner. A queue that wants its row named in the alert ("hosted-page charge
  for invoice N") says so in its recovery words, which have the row.
  - **Accepted cost.** Step 4 of the charge's words points at the statement and no longer
    contains it. The alert's opening line has the queue, the table and the id and not the
    Kotlin's `label(row)`; for a charge not made, where the Kotlin gives no recovery
    words, ops see no invoice unless `chargeRecovery` gives words for that case too,
    which is cusoon2's to choose.
  - Not taken: `recovery` taking the statement as a fifth parameter; a role `label` whose
    words `Alert` carries.
  - Reopen if an alert proves hard to read.
- **The charge queue is not fair between tenants** (18 Nov 2026, Greg; `doc/charge.md`,
  Q12; `doc/work.md`, "Fair by a column"). It names no `fair`: it says `soonest` of the
  column a waiting payer's row is stamped with, so waiting payers go first across all
  tenants, the longest waiting first, then every other row by `next_attempt_at`. Mail
  keeps `fair tenant_id`. This reverses item 9 of the Ruling on PR 66. *Superseded 23 Nov
  2026 by "A worker keeps the loop over tenants" (DEV-1129) below: within a tenant, and no
  `fair`.*
  - **Why.** Fairness is so that one tenant's flood is not felt by another. In mail it is
    felt. In charges the only one who feels a wait is a payer, and with `fair` a payer
    waits behind one unwatched charge for each other busy tenant, where without it never.
    With no `not_after` on a charge (above), the order is the only protection a waiting
    payer has.
  - **Accepted cost.** One tenant's invoice run delays another's until it is done; nobody
    watches either. It differs from the Kotlin's pass, which serves this queue a tenant at
    a time: a difference of timing, of the kind accepted for "Each queue is served on its
    own".
  - Not taken: `fair tenant_id` with `soonest` within a tenant (the Ruling on PR 66, item
    9); fair only among unwatched rows, a new rule of the runner's.
  - Reopen if a tenant's invoice run is ever held long enough by another's to matter.
- **The row a step takes is a data class the application declares, read by the runner**
  (18 Nov 2026, Greg; `doc/charge.md`, Q13; `doc/work.md`, "Discover, then enter"). The
  runner fills it from the effect's table by id, locked, in each of the row's
  transactions after `enter`: the compiler builds the `select` from the class's properties
  by the rule SQL's columns have, the SQL pass checks it against Postgres, and the emitter
  writes its text and scan into the queue's entry. The row is plain columns of the
  effect's own table: no join and no expression; anything more is a query in the step. An
  error code was sketched for a property that is no such column, `effect-row-column`.
  - **The seam, as Greg asked for it stated.** What the runtime hands a function is a data
    class the application declares, filled by name and checked at compile time (an
    operation's input, a command's flags, the claim, the row). Every query a function
    makes for itself is an `sql` literal in Kogo. The runner's hand-written Go names only
    its own columns and the names an effect's declaration states; an application's
    columns appear only in generated Go that Postgres has checked. Day-to-day work on an
    application needs no Go: his test, and it passes.
  - **Why.** Greg's four conditions hold: seamless, type safe, no judgement in the read for
    an author to exercise, and the Go is written once. It keeps a port's steps as the
    Kotlin has them (`JobQueue.kt:389`).
  - Not taken: a role `row chargeRow` of the application's, one more role and function for
    every effect, with the lock the author's to remember; no row type, each step handed
    the claim and reading the row itself, which rested on "every query is a literal",
    stricter than the design is anywhere else.
  - No reopen condition was given.
- **The checker's own rules each live in a file of their own in `check/`** (18 Nov 2026,
  Greg; the Ruling on PR 69; `doc/design.md`, "The checker"). The checker stays one
  package. Kogo's own rules, those on proofs, gates, `action fun` and the lists with their
  roles, each live in a file of their own in `check/`, run after type checking over its
  result, and each has its own error code. The files that check types (`expr.go`,
  `call.go`, `stmt.go`, `types.go`, `decls.go`) hold none of them. The spec states each
  such rule in a section of its own, apart from the general language, as sections 10, 11
  and 15 do. It binds the rules agreed on 17 and 18 Nov, none of which is built; code
  already written is not moved by it.
  - **Why.** The checker is domain specific on purpose, with rules meant to make it hard
    for an agent to go wrong, so the plain type checking is marked apart from them. A
    reader finds a rule in one file, and the type checker can be read without the rules.
  - Not taken: a second package that reads the checker's result, where Go's imports would
    hold the line, at the cost of exporting that result (a guess, about 150 code / 50
    tests) and of changing rule 3's list of components; nothing, each rule written where
    its construct is checked.
  - Reopen if a rule cannot be written over the type checker's result without reaching
    into it.
- **A route calls its operation through a handler `main` does not mount, by the emitted
  types** (18 Nov 2026, Greg; `doc/main.md`, Q1; `doc/gates.md`, "Routes that are not
  operations"). The call goes through a handler of the route's list, so it has a request
  id, a `served` line, the limit and reruns as a browser's call has; and it hands the
  operation its input as the emitted type, so a renamed property or a removed operation
  is a compile error in `main`. The emitter writes a typed value for each operation beside
  its table (`routes.Logout_op`, an `rpc.Op[Env, I, A]`), and
  `rpc.Call(h, r, op, input) (A, error)` runs it; `rpc.SetCookies` writes a `Reply`'s
  cookies. The handler of a list with no check is made by a constructor of its own
  (`rpc.NewCalls`, the session's name) and is no `http.Handler` (the list's check, below).
  About 10 emitter / 25 `rpc` / 50 tests. The spec does not change: a route is not the
  language's.
  - **Why, against the seam.** It is the only option where what Go fills is checked at
    compile time. Its one break, that a property added later is Go's zero, the chain below
    closes.
  - **With it, the lead's:** `rpc.Call` checks an input's enums against their entries, as
    the strict reader does (about 5 / 10 of the above), and `rpc.Request` stays impossible
    to make outside `rpc`, with a line saying so where it is declared.
  - Not taken: by wire name with JSON (`h.Call(r, name, body)`), where the keys and the
    operation's name are strings Go does not check, so a rename shows at the first bounce;
    the route running the emitted function in its own transaction, which copies the
    handler's rules into each route and has `main` open a transaction on the pool,
    against the seam's third rule of 17 Nov.
  - No reopen condition was given.
- **Hand-written Go builds a data class Kogo declares by a chain of named steps** (18 Nov
  2026, Greg; `doc/main.md`, Q13; `doc/design.md`, "The emitter"). The emitter writes the
  chain: one step for each property, named for it, in the class's order, each returning a
  type that has only the next step, and the last returning the class
  (`routes.DeliveryFailure_().MessageId(id).Rcpt(rcpt)...`). A property left out,
  misplaced or misnamed is a compile error in `main`, so the value is fully formed,
  filled by name and checked at compile time, as the seam of 18 Nov asks. Each step's
  type is named for the property it needs (`DeliveryFailure_needsRcpt`, the session's
  name), so Go's error names what is missing. The emitter writes a chain for each list's
  environment and each data class an input reaches; its own Go keeps the keyed literal.
  A guess: 20 emitter / 20 tests, two emitted lines for each property. The spec does not
  change.
  - **In cusoon2** it is used twice: the webhook's input (`DeliveryFailure`, five
    properties) and `Env`, built once in `environment` (six, since settings are one
    property, below). Logout's input is `Unit` and needs none.
  - **Accepted cost.** More to read in `main` than a constructor call (Greg: "My worry
    with c is the verbosity, but it is clearly safer"), and a rename or reorder of a
    property in Kogo needs an edit of `main`, which the build announces. `app.Env{}` still
    compiles: a reviewer holds `main` to the chain, and no check does.
  - **A comment says so at the routes in `main`**, as Greg asked: that the chain is fine
    for two routes and is revisited, with routes in Go, if routes multiply.
  - Not taken: a positional constructor, fully formed and not filled by name, so two
    neighbours of one type exchanged compile (four `String`s in `DeliveryFailure`; three
    `Http` handles in a row in `Env`); the keyed literal, filled by name,
    where a property left out is Go's zero.
  - Reopen (Greg): "if there is an explosion of these hand written Go handlers we will
    need to revisit". He gave no number; the session read it as the five routes that
    reopen "Routes are Go in the application's `main`".
- **Origin and CSRF: the list names its check, and a list with none cannot be mounted**
  (18 Nov 2026, Greg; `doc/main.md`, Q4). They get an issue of their own, on paper first,
  that designs this and nothing wider:
  1. **The list names its check** (`api booker checkedBy sameSite { ... }`; after Q6 c,
     the check that makes both compares, `fromOurPage` in the session's names).
     `sameSite(tx, env, request): Either<String, Unit>` is one Kogo function that holds
     cusoon2's `verifyOrigin` (Sec-Fetch-Site, then Origin against the configured extras,
     the ops origin and the tenant table); after Q6 c the check the list names makes the
     token's compare too (`fromOurPage`, the session's name). The handler runs it before
     every operation of the list, ungated ones and `gatedBy anyone` included. `main` has
     no line for it.
  2. **A list that names no check cannot be served to a browser.** The emitter writes it
     as a Go type the handler cannot mount and only `rpc.Call` accepts, so mounting it is
     a compile error in `main`. In cusoon2 that is `api routes` alone (logout and the
     webhook's operation, which have no Origin check in the Kotlin either); `booker`, `ops`
     and `storefront` each name `sameSite` (after Q6 c, the check that makes both
     compares, `fromOurPage` in the session's names).
  3. **Replaced by Q6 c (18 Nov 2026, Greg; the entry "The list's check makes the token's
     compare too").** It read: "The token is the session reader's. The one Kogo function
     that turns a cookie into a session (`liveSession`) compares `X-CSRF-Token` with the
     row's token, so every gate and login that reads a session has the check and none
     writes a line for it." The token is now compared by the list's check, before every
     operation of the list, and `liveSession` compares nothing.
  cusoon2's `main` serves no browser until it lands. A guess, built: checker 20, emitter
  10, `rpc` 25, tests 40, and spec 15.1 and 15.2, whose "Nothing runs before an
  operation" it amends.
  - **Why.** Each check is written once, in Kogo; no operation, gate or login repeats a
    line or can forget one; and "has the check" is the same set as "served to a browser",
    so the guarantee is by construction and no reviewer holds it.
  - **Accepted cost.** A word on the list; one more issue and PR before code. (It also
    read: "the token check holds only while every read of a session goes through the one
    function, which a reviewer of the gates' file holds and the checker does not"; gone
    with rule 3 under Q6 c, and Q10 b makes the reader `private` to `session.kg`.)
  - **Left to the issue, and answered there** (`doc/origin.md`, DEV-909; recorded by
    DEV-915): the check takes a `Tx` (Q1 a) and runs in its own transaction (Q2 a); a
    refusal is a 403 (Q3 b); the printed table has a line for each list (Q4 c); Origin
    `null` is refused always (Q5 b). Each has its entry below.
  - Not taken: Sec-Fetch-Site in Go in `main` with Origin and the token in the session
    gates, which do not run for a login or a public read, and the login is the case
    `verifyOrigin` was written for (cusoon2 PR 1473); a handler option in `main` that
    calls a Kogo function, which `main`'s author sets for each list; one declaration of
    the check for the whole program, a new top-level form to save two words.
  - No reopen condition was given.
- **The ops site names the storefront it administers in a header, which a shared gate
  reads** (18 Nov 2026, Greg; `doc/main.md`, Q5). The header (`X-Storefront`, the
  session's name) is read with `request.header` by one shared gate of `api storefront`,
  which checks the grant and binds the tenant, as cusoon2's `requireStorefront` does with
  the path's value. The storefront is where a request happens, as the tenant is, which a
  gate already reads from `Host` or `X-Dev-Tenant`; it is no part of an operation's
  input. `Request`, the inputs, the handler and `main` stay as they are, and the list is
  mounted at one fixed path. 0 / 0 in Kogo.
  - **Why.** The Kotlin's route runs the whole tenant schema as an admin (36 queries and
    37 mutations), so the name is stated once and not in each operation.
  - **Accepted cost.** The header's name is a string in the ops site's fetch wrapper and
    in the gate, checked by nobody at compile time: a mismatch refuses every call at the
    first try. The storefront no longer shows in nginx's access log. cusoon2's path
    `/backend/ops/s/{storefront}/graphql` goes; only two service tests call it.
  - Not taken: the storefront in each input, up to 73 inputs and a gate for each, and the
    tenant site's inputs carrying a storefront that means nothing there; `Request`
    gaining the path, a member of `Request`, the spec and a wrapper in `main` for what a
    header already carries.
  - No reopen condition was given.
- **Kogo declares an application's settings and the runtime fills them** (18 Nov 2026,
  Greg; `doc/main.md`, Q7 and Q11; `doc/design.md`, "The server"). A setting is a value
  of the configuration file that Kogo code reads. The application declares its settings
  as a data class (`Settings`), the file holds them in one object (`"settings"`), a key
  for each property, and `main` hands that object to Kogo's strict reader, the one an
  operation's input is read by, in one line that never changes
  (`rpc.ReadSettings`, the session's name); `Env` holds the result as
  one property. Adding a setting is a property in Kogo and a key in the file, and no Go.
  1. **Every setting is stated in every file**: nothing defaults, as nothing does in an
     input. A missing or misspelt key, or a value of the wrong type, stops the start and
     fails `check-config`, naming the key (`settings.opsOrigin is missing`).
  2. **A key the class does not have is reported, at start and by `check-config`, and
     ignored**: one file must serve two versions of the program across a deploy and a
     rollback, and with every key required, refusing extras would leave no file both
     accept.
  3. **Kogo's keys and Go's keys do not share an object.** Go's keys are what makes a
     handle or opens the server (the database, SMTP, each service's address and secret,
     the port), read by `main`'s own struct, which refuses a key it does not know (23
     Nov 2026, DEV-1125: with `encoding/json`, not one in another case or given twice;
     `doc/main.md`, "Part by part", [1]); it grows with a service and not with a
     setting. Inside `settings` the application nests as it likes.
  A guess: 20 code in the handler's package, 30 tests, nothing in the checker or the
  emitter, after an issue that writes it into `doc/main.md` and the spec.
  - **Why.** It is the seam of 18 Nov applied to the one data class the runtime hands
    Kogo that hand-written Go was filling, and Greg's test (day-to-day work needs no Go)
    passes for a setting. On paper a setting cost a field of `Config`, an entry of
    `load`'s list and a step of `environment`, and a missing key was a silent zero where
    the Kotlin refuses to start. One object each: were both readers to read one object,
    each would see the other's keys as unknown, so either Go names every setting to skip
    it or neither refuses an unknown key. It also keeps secrets out of what Kogo's reader
    is handed.
  - **Accepted cost.** cusoon2's file changes shape: ten keys move from `deployment`,
    `stripeConfig` and `authConfig` into `settings`, with the Kotlin's reader, the deploy
    script's `jq` and each file moving first. It differs from the Kotlin twice: no
    defaults, and an unknown key is reported where the Kotlin refuses it. Nothing stops a
    secret being put in `Settings`: a reviewer's rule. A setting of a type the reader
    cannot read fails at start, not when Kogo compiles.
  - **Left to the issue:** the reader's Go name and package; enums in settings, left out
    until one is needed; how a prelude class such as `kogo.mail`'s `Address` is read
    (`doc/work.md`, Open); the identity service's public address, wanted by Go for a
    handle and by Kogo as a setting; where the spec states it.
  - Not taken: every key read by Go in `main`, as `doc/main.md` had it; Kogo's classes
    mirroring the file's present sections, which mix the two owners; defaults for a
    setting left out, as the Kotlin has for five.
  - No reopen condition was given.
- **The rest of cusoon2's `main`, answered by the lead** (18 Nov 2026, the lead, not
  Greg; `doc/main.md`, Q2, Q3 and Q6 to Q12).
  - **A handle states its query fields beside its headers** (Q2), so Google's key is
    given to the handle in `main` and no Kogo code holds it; `khttp.New` requires
    `MaxAnswer`. It amends the handle agreed on 17 Nov by the query fields alone. Not
    taken: Google's client adding the key, a secret in Kogo.
  - **`Stripe-Version` is a `val` in `stripe.kg`** that `main` reads from the emitted Go
    (Q3), so the version and the keys read under it change in one file. Not taken: the
    version in `main`.
  - **A queue's lease is a constant of the runner** (Q6). Not taken: the effect's form; a
    map passed to `work.Run`. Reopen when a queue needs a lease of its own.
  - **Go's own keys are read by `main`'s struct, with a list in `main` of those that must
    be present** (Q7). Not taken: the strict reader for them too, since some are optional
    and nothing is optional there.
  - **The clock goes in twice**, in `Env` and to the handler and runner (Q8).
  - **The handler and the runner read Postgres's idle limit from the pool** (Q9).
  - **For Google's answers in CI, `main` points the handle at a local server that
    replays** (Q10). Nothing in Kogo.
  - **cusoon2 moves its keys into `settings` in the issue that writes its `main`**, and
    not before (Q11): the Kotlin's reader, the deploy script's `jq` and each file first.
  - **Waiting for a connection is left at the request's limit** (Q12). Reopen if a full
    pool is ever seen to hold requests.
- **The list's check makes the token's compare too; the session reader compares nothing**
  (18 Nov 2026, Greg; `doc/origin.md`, Q6 c). The function a list names with `checkedBy`
  makes both checks: the Origin's, then the token's. The token's compare reads the
  session's row by the cookie's id and compares its `csrf_token` with `X-CSRF-Token`, a
  missing header reading as `""`; no cookie, or no row, passes. So every operation of a
  mounted list has it, one that reads no session included. `liveSession` compares nothing
  and gives `Session?`. It replaces rule 3 of the Q4 entry ("the token is the session
  reader's"). As shown to Greg, with the session's names `fromOurPage` and `tokenMatches`,
  not decided: `fromOurPage` binds `sameSite`, then `tokenMatches`, and
  `api booker checkedBy fromOurPage`.
  - **Why.** It covers exactly what the Kotlin covers (every request of the three routes
    that carries a session, the 13 public reads and the four bearer links included, an
    expired session and another tenant's included), so cusoon2 does not change for it.
    "Has both checks" is the same set as "served to a browser", by construction: the
    reason given on 18 Nov for the Origin's rule. No gate, login or operation writes a line
    for it or can drop it.
  - **Accepted cost.** One more `select` of the session for each request that carries one,
    which the Kotlin also makes (`checkCsrfToken`, then `ensureSession`). A new list must
    name the right check: a reviewer holds it, on the list's first line. The compare is not
    written in any operation or gate.
  - Not taken: (a) accept that the 17 keep the Origin check alone, sound since they read no
    session, but the port then differs from the Kotlin, which would change first (a guess,
    10 / 3) or the difference be recorded; (b) one line in `anyone` and in each of the four
    bearer gates, five places to forget and one more `select` on each public read. Option c
    was the session's, not among those weighed on 18 Nov.
  - No reopen condition was given.
- **A wrong token is a refusal, where no session is needed too** (18 Nov 2026, Greg;
  `doc/origin.md`, Q7 a). A session whose token does not match the request's
  `X-CSRF-Token` is a refusal wherever it is read, `whoAmI` and the `maybeBooker` reads
  included. **Changed in form by Q6 c, and Greg was told so before he chose it:** the
  refusal is the list's check's, `liveSession` gives `Session?` as `doc/gates.md` wrote it,
  and `whoAmI` and `maybeBooker` bind nothing for the token. The answer as first given,
  `liveSession` giving `Either<String, Session?>` that `whoAmI` and `maybeBooker` bind, is
  replaced by Q6 c, and its accepted cost (a caller's `.getOrNull()` where `.bind()`
  belongs answering a forged request as a stranger) is gone with it.
  - **Why.** It is what the Kotlin does (`checkCsrfToken`, a 400 whatever the operation),
    so nothing in cusoon2 changes first; and a forged request, or a bug of the page that
    drops the header, shows as an error and not as the person being logged out by
    `whoAmI`.
  - Not taken: (b) `liveSession` gives `Session?` and folds a wrong token into "no
    session". A gate that needs a person would answer "not logged in", `whoAmI` would make
    a new session and log the person out, and cusoon2's Kotlin would change first.
  - No reopen condition was given.
- **One reader of a session; every login reads its session in a serializable
  transaction** (18 Nov 2026, Greg; `doc/origin.md`, Q8 b; `doc/gates.md`, "Two kinds of
  transaction"). `liveSession` takes a `SerializableTx` and is the only reader of a
  session. A login, which opens its own transactions, reads its session in
  `db.tx(serializable = true) { }`; one that holds a plain `Tx` there is refused by
  `needs-serializable`.
  - **Why.** It is what the Kotlin does for every login that stays (`ensureSession` and
    `ensureOpsSession`, no lock, in the request's one SERIALIZABLE transaction,
    `CusoonAppState.kt:252`, `:277`, `:299`; the one locked read is the Google callback's,
    `CusoonApp.kt:243`, which goes with the Google login), so a port sends the Kotlin's
    statements. A rerun is safe: no `action fun` runs in a transaction. It was
    first also that the token's compare stays in one function; **after Q6 c** (Greg was
    told) that reason weakens, since the compare is no longer in the reader. What remains
    is one reader, the Kotlin's statements, and no reader without a caller.
  - Not taken: (a) two readers, `liveSession` and `lockedSession(tx: Tx, ...)` with `for
    update`, over one private function: about 6 lines of cusoon2's port for a reader with
    no caller today.
  - Reopen (put to Greg with the recommendation, and not objected to): (a) is taken at the
    first login that cannot read its session in a serializable transaction. None is known.
- **A list's check takes a `Tx`, which the server opens** (18 Nov 2026, Greg;
  `doc/origin.md`, Q1 a). A list's check takes a `Tx` as its first parameter. The server
  opens that transaction for every request of the list, holds it to reading, and rolls it
  back. A check that takes a `Db` is `check-shape`. Code: a read-only transaction in the
  prelude (`kogo.ReadOnlyTx` in the sketch), a guess of 10 / 10 inside the 18 Nov
  estimate.
  - **Why.** It is the gate's rule one step earlier: code the server runs in front of an
    operation reads and decides, and Postgres holds it to that (principle 1). The opening
    is stated by the `Tx` in the signature, as an operation's and a gate's is. After Q6 c
    most requests read (the token for any that carries a session, the tenant's table for
    any tenant's page), so little is opened for nothing. Greg asked whether this was the
    Kogo / Go seam or splitting hairs; the session's answer, which he took: not the seam,
    which is the same in both, mostly splitting hairs and cheap to change later.
  - **Accepted cost.** An empty transaction for a request the check reads nothing for: no
    session, and an Origin absent or matched by a setting (curl, a test, the ops page's
    first call). "Read only, rolled back" is the spec's to say and is not written in the
    check.
  - Not taken: (b) a `Db`, the check opening a transaction where it reads, as the Kotlin's
    Origin read does. Nothing would hold the check to reading, a tenant's page with a
    session would open two transactions unless the author threads one through, and each
    would commit.
  - No reopen condition was given.
- **A refused check is a 403** (18 Nov 2026, Greg; `doc/origin.md`, Q3 b). A check's
  refusal is answered 403, `text/plain`, with the check's words ("Invalid origin",
  "Invalid CSRF token"), and logged by its status. It is not an operation's refusal: the
  page gets a failure, not words to show. Asked after Q6 c as one question, so the token's
  half (d, e) was not asked and is gone.
  - **Why.** A refused check is a forged request or a bug of ours, never the person's
    mistake, so the page treats it as a failure, as cusoon2's clients do today (`rpc.ts:33`,
    Apollo's `HttpLink`). And the `served` line tells it from a body that could not be
    read, which is a 400. No client reads the number.
  - **Accepted cost.** It differs from the Kotlin by the number, so cusoon2's Kotlin
    changes first, under its tests: the two throws of `HttpClientException`
    (`CusoonApp.kt:368`, `:407`) state 403. A guess, 2 / 2.
  - Not taken: (a) 400, as the Kotlin, which the log cannot tell from a bad body; (c) 200
    and `{"type":"refused",...}`, which the page shows as an operation's words, and which
    changes both clients.
  - No reopen condition was given.
  - **The `served` line logs a check's status alone** (18 Nov 2026, the lead; the Ruling
    on PR 72, item 11 of its Review). The log line is 403 for either refusal and the
    handler logs no refusal's words; which of the two it was is in the response. Why:
    Kogo cannot hold a check's `Left` to constants, so logging it would let a check that
    writes `"Invalid origin $origin"` put input in the log. Not taken: (b) logging the
    `Left`, about 1 line of `rpc`. Reopen: a refused check that cannot be diagnosed from
    its status and the response.
- **An Origin of `null` is refused always** (18 Nov 2026, Greg; `doc/origin.md`, Q5 b).
  The check refuses a request whose `Origin` is `null`, whatever `Sec-Fetch-Site` says.
  `sameSite` has no line for `null`: it falls to the last test, where it is no setting's
  origin and no tenant's domain.
  - **Why.** Passing `null` on the browser's `same-origin` or `none` has a hole on Safari
    16.4 to about 17.x, which sent `none` for any request with no referrer (WebKit bug
    256472): another site's `no-referrer` frame posts as `null` with `none`, the request
    PR 1473 was written to refuse. Refusing `null` always closes it, is one line fewer with
    no line to get wrong, and breaks nothing cusoon2 ships: its calls are `fetch()` POSTs
    in the default mode, and such a POST sends the real Origin whatever the referrer
    policy. (Corrected in place, DEV-964, from DEV-914's Lead comment of 18 Nov 2026 and
    DEV-916: this read "and no page of it sets a referrer policy", which is wrong, since
    nginx sets `Referrer-Policy: no-referrer` on every page. The answer stands, for the
    reason now given.)
    Answered after research Greg ran, which moved the session's recommendation from a to b.
  - **Accepted cost.** A form post, or a `no-cors` fetch, from a page of our own would
    get the 403, since each is served with `Referrer-Policy: no-referrer`; cusoon2 has
    neither. It differs from the Kotlin, so
    cusoon2's Kotlin changes first, under its tests: `verifyOrigin` loses its `null` branch
    (`CusoonApp.kt:411` to `:416`) and `OriginCheckTest`'s `verify("null", "same-origin")`
    becomes a refusal. About 4 lines fewer, 1 test changed. When cusoon2 makes that fix is
    not decided: it is a hole in production today if the research is right, and need not
    wait for Kogo.
  - Not taken: (a) as the Kotlin, `null` passes when `Sec-Fetch-Site` is there, and the
    hole stays; (c, the session's) `null` passes only with `same-origin`, never `none`,
    which also closes the hole and keeps a line that must be right for a form cusoon2 does
    not have.
  - No reopen condition was given.
- **The check runs in its own transaction** (18 Nov 2026, the lead, not Greg;
  `doc/origin.md`, Q2 a; told to Greg): once for a request, before the request's, read
  only and rolled back. Why: a `Db` operation and one run wholly outside have no
  transaction of the server's for it to join, so (b) needs (a) anyway; and under (b) the
  check reruns with the operation and its reads join a SERIALIZABLE read set. Q6 c makes
  it safe for the token too: a row's token is set when the row is made and never updated
  (`database.kt:1848` is its only write), and a login deletes the row and makes another,
  so a compare made before the request's transaction cannot go stale. Accepted cost: a
  second transaction for each request with a check, one after the other; the token is
  compared once and not on each rerun, where the Kotlin compares it on each. Not taken:
  (b) the request's transaction, in the gate's savepoint.
- **The printed table has one line at the head of each list, and a list with none says
  so** (18 Nov 2026, the lead, not Greg; `doc/origin.md`, Q4 c):
  `api booker   checked by fromOurPage   check reads session, tenant`;
  `api routes   no check: not served to a browser`.
  Why: the absence is what a reviewer looks for. Not taken: (a) without the line for a
  list that has none; (b) a `check reads` line on every operation.
- **The check runs first in `serve`, as the Kotlin** (18 Nov 2026, the lead, not Greg;
  `doc/origin.md`, Q9 b): before the name's 404 and the method's 405, so a stranger's
  request to an unknown name is refused, not a 404. Why: (a) differs from the Kotlin, so
  cusoon2 would change first, or the comparison record a difference, to save an empty
  read-only transaction on a path that is not there. Not taken: (a) after the name and the
  method. Reopen: a check whose cost on a 404 shows in the `served` lines.
- **`sessionId` and the cookie's name are `private` to `session.kg`** (18 Nov 2026, the
  lead, not Greg; `doc/origin.md`, Q10 b), which exports `tokenMatches`, `liveSession` and
  `endSession`. After Q6 c the token no longer rests on "every read goes through the one
  function", so this is cheap tidiness. A second `select ... from session` elsewhere is a
  reviewer's. Not taken: (a) a reviewer alone.
- **A cookie that is no UUID is no session** (18 Nov 2026, the lead, not Greg;
  `doc/origin.md`, Q11 a). It is met first in the check: `tokenMatches` passes it and
  `liveSession` gives null, so the browser is given a new session. Why: under the Kotlin's
  400 a browser holding such a cookie is refused on every request until the cookie is
  cleared, `whoAmI` included. Accepted cost: it differs from the Kotlin, which changes
  first, in the same cusoon2 PR as Q3 and Q5 (a guess, 2 / 1). Not taken: (b) a refusal.
- **`NewCalls` takes an `Unserved` alone** (18 Nov 2026, the lead, not Greg;
  `doc/origin.md`, Q12 a); an operation a route calls is listed in `routes` too (spec 15.1
  lets a fun stand in two lists). cusoon2 has no such route. Not taken: (b) `NewCalls`
  taking a `Table` and skipping its check. Reopen: the first route that must call an
  operation of a mounted list and cannot be listed in `routes`.
- **`Unserved`'s fields are unexported** (18 Nov 2026, the lead, not Greg;
  `doc/origin.md`, Q13 b; told to Greg). The emitter writes `rpc.NewUnserved(ops, enums)`,
  so `main` cannot lift `routes`' operations into a `Table` it mounts; a `Table` of
  operations `main` writes itself, or a check that always passes, stays a reviewer's.
  `NewHandler` still panics on a nil `Check`. Why: rule 2 of the Q4 entry asks for "by
  construction", and this is the most Go gives for about 4 lines of `rpc`. Not taken: (a)
  exported fields.
- **Not asked, and still not** (the lead, 18 Nov 2026): the request's `Content-Type`, left
  "with the CSRF checks"; open in `doc/origin.md`.

- **Serving a gated row** (19 Nov 2026, DEV-961's run, not Greg; `doc/gates.md`, spec 15.3
  and 15.5). `rpc.Gated(name, gate, step, work)` is a gated row, and the handler runs the
  list's check, then the gate and the work in one SERIALIZABLE transaction.
  - **A step runs between the gate and the work, with no transaction open**, as
    `doc/gates.md`, "The outside step": the gate in a transaction that is rolled back, the
    step once, then the gate again and the work in one transaction. DEV-961's description
    also says the step "runs once the work's transaction has committed", which a step that
    may refuse before the work writes cannot do; the design was followed. Not taken: the
    step after the work's commit. Reopen: Greg meant the sentence as written.
  - **The gate's first transaction is rolled back, not committed.** A gate only reads, and
    until a proof's rules hold it to that (roadmap row 6), a write of a gate whose step then
    refuses is undone. Not taken: commit, one line fewer.
  - **A step is handed a proof whose `Tx` has ended**, and a statement on it is a panic, a
    500, until a proof's rules (roadmap row 6) make it `outside-passes-proof` at compile
    time. Gated work that is an `action fun` is handed one too.
  - **Gated work that is an `action fun` is `rpc.Outside(name, gate, work)`** (Ruling on
    PR 91, item 11; `doc/gates.md`, "An operation that runs wholly outside"): the gate
    once, in a SERIALIZABLE transaction that commits, then the work with none open. The
    emitter reads `Func.Action` and says which, since Go's types do not tell the two
    apart. Not taken: a flag on `Gated`, which leaves a step's argument that such a row
    never has.
  - **The check keeps its own read-only transaction before such a row**, as before every
    row. The Ruling's words are "the check and the gate in a transaction that commits";
    read as the gate's transaction committing, since the check runs before the name is
    looked up (`doc/origin.md`) and Postgres holds it to reading. Not taken: one
    transaction for both, which gives the check a transaction that can write. Reopen: the
    lead meant one transaction.
  - **A row with both `after` and an `action fun` as its work is refused under `step`**
    (Ruling on PR 91, item 10): no one has designed it. Not taken: serving gate, step and
    work all outside.
  - **`examples/25_reply.kg` names a check**, as 22 does, since the driver serves it;
    `examples/26_action.kg` stays `unchecked`, which nothing serves. The gated `action
    fun` that the tests serve is a row of `examples/24_gates.kg`, `testPrinter`. Not
    taken: a gated row in 26, which needs a gate and a check there too.
  - **A gate's SERIALIZABLE `Tx` is not read-only**, as decided on 18 Nov 2026 for a gate on
    a `Tx`; the check's is, by `kogo.ReadOnlyTx`, at READ COMMITTED.
  - **An unchecked list is `rpc.NewUnserved(ops, enums)`**, as `doc/origin.md` has it, and
    nothing takes one until `rpc.NewCalls` (roadmap row 11): its operations are compiled
    and not run. So `examples/22_api.kg`, which the tests serve, names a check, which
    refuses `Sec-Fetch-Site: cross-site`. Not taken: leaving 22 unchecked and unserved,
    which loses the served test of a `Db` operation's emitted Go.
  - **A shared gate is given its row's input by `rpc.Shared[I](gate)`**, so `Gated` has one
    form. Not taken: a second constructor for a gate that reads no input.

- **A test's transaction is SERIALIZABLE, and its block is handed a `SerializableTx`**
  (20 Nov 2026; DEV-969). `kogo.RolledBack` opens it at SERIALIZABLE, as stated and not
  left to the database's default, runs the block once and rolls it back. A test's
  transaction is alone, so nothing reruns it, and a serialization failure in it is a
  panic that fails the test. It follows from Kogo's own rule that a `SerializableTx`
  fits a `Tx` and not the reverse: every test written before still checks, and a test
  can now call a gate or a reader that takes a `SerializableTx`. Greg asked because it
  is language-wide, and he wants the language slightly more general than its first
  application needs where possible. Not taken: (b) a test states its kind
  (`test("...", serializable = true)`), the program's own words and the level the code
  runs at in production, at the cost of the word on nearly every test of a program that
  reads without locks; it can be added later, as a way to state READ COMMITTED, without
  changing a test already written. (c) such functions tested only through a served row,
  at the cost of a server and a row for each such test, and no test of a gate or reader
  alone.
  Reopen: a test that must see what another connection commits meanwhile, which shows
  where the test's `env` holds a `Db`.

## Taken in the v0 spec, not yet discussed

- Markers (`@RequiresOptIn`, `@file:OptIn`) are the one annotation form, so the access walls
  port. A wall is a data class with a marked constructor, as example 19's `HeldBusiness` is.
  `copy` and a sql row no longer get round that constructor (see "Agreed with Greg").
- Value classes are out: cusoon2 has none, and binding distinct id types to SQL columns needs
  a design (foreign keys could supply it).
- No `apply`/`run`/`with`, no labelled returns, no `object`.
- `Regex` is RE2: no lookaround or backreferences. (Widened by DEV-1083: the pattern is Go's.)

## Taken building the SQL pass (DEV-818), not yet discussed

- **A name is one parameter, an expression one per occurrence.** `$active` twice is `$1` twice,
  so Postgres types it once and the cast in 10.6's idiom is optional; `${newId()}` twice is
  two values, as a string template would evaluate it. Since DEV-827 the parser tells the pass
  where each parameter lies, so `${...}` holds any expression. There is no way to write the text `$name`, and so no tagged dollar
  quoting.
- **An enum's Kogo name is its Postgres name in PascalCase** (`invite_kind` is `InviteKind`) in
  a signature. The spec matches enums by their constants; the checker will do that.
- **Errors** are one JSON object a line with a code such as `sql-rejected`; the command exits
  0 when all pass, 1 when a literal fails and 2 when it could not run. Postgres's message is
  kept, with its detail, hint and SQLSTATE, and `$1` spelt as the literal spells it.
- **A parameter Postgres does not see is found by preparing again.** A `$name` inside a quoted
  string or a comment is not a parameter to Postgres, which then refuses the statement as
  unable to type it, the same refusal as for a parameter it sees but cannot type. Each
  parameter so refused is declared `text` and the statement prepared again; the parse tree
  then shows whether the parameter is referred to. Postgres raises that refusal only once the
  rest of the statement is sound, so a different refusal on the second try means the declared
  type was used and the parameter seen. Not taken: lexing the SQL for quotes and comments
  (dollar quoting, `E''` strings and nested comments are Postgres's to know, principle 1).
  Reopen if the extra round trip, one per such parameter, shows in check time.

## Taken building the parser (DEV-819), not yet discussed

- **One package, `syntax`, holds the tree, the lexer and the parser.** The checker and the
  emitter import the tree and always get it from the parser, so a separate tree package would
  only add a name to import. Reopen when something builds trees without parsing.
- **The parser stops at the first fault in a file.** Recovery would guess at what was meant,
  and the guesses produce follow-on errors that an author then has to tell from real ones.
  `kogo-sql` reports the file, checks none of its literals, and goes on to the next. Reopen
  if fixing one error at a time makes the edit loop slow.
- **Line ends follow Kotlin's parser, not its published grammar** (spec 6.1). The grammar
  says a line end may come before `?:`, `&&`, `||`, `.` and `?.` and after any operator; the
  parser also ignores line ends inside `( )` and `[ ]`, and Kotlin code relies on that. Each
  token records whether a line end came before it, and the parser asks only where a statement
  could end. A line end inside a block comment does not count, as in Kotlin.
- **Precedence is Kotlin's, and comparisons do not chain**, as Kotlin rejects `a < b < c`.
  Unary minus is an operator, as in Kotlin, so a negative literal is `-` and a literal.
- **`<` opens type arguments when they parse and are closed by `>`, then `(` or `{` on the
  same line**; the parser tries that and otherwise reads less than. Where it stops:
  `a < b > (c)` is a call, which is also Kotlin's reading.
- **Destructuring in lambda parameters is in**: example 03's `sumOf { (d, w) -> d * w }`
  uses it, and it means the same as in Kotlin.
- **Escapes are Kotlin's** (`\t \b \n \r \' \" \\ \$ \uXXXX`), and raw strings have none.
  A `$` that begins no template is text, as in Kotlin.
- **A surrogate escape is half of a pair, and the pair is one character.** Kotlin allows a
  lone half; a Go string is UTF-8 and cannot hold one, so the lexer refuses it rather than
  emit U+FFFD. A pair is two UTF-16 units, so it is not a `Char`. Reopen if Go output ever
  needs raw UTF-16.
- **`data`, `enum`, `sealed` and the refused modifiers are names unless a declaration
  follows**, as in Kotlin: `data.size` and `value to key` are expressions. A word followed
  by `in`, `is`, `to`, `until` or `as`, or by a line end in a body, is not a modifier.
- **What Kotlin has and the spec does not is refused with a message that names the
  replacement.** Section 14's rows that syntax can see have codes `kotlin-<row>`
  (`kotlin-not-null-assertion`, `kotlin-try`, ...); so do `public` and `protected`, which
  section 2 rules out (`kotlin-visibility`). Others outside the spec (`!in`, `!is`, `as`,
  `===`, `++`, `do`-`while`, an infix call) get code `syntax` and the Kogo spelling. The rows
  that need to know what a name refers to (`println`, `apply`, `runCatching`, `java.time`,
  `Sequence`) are left to the checker, and so is whether an annotation names a marker. The
  parser refuses only annotations that cannot be markers: ones with arguments other than
  `@go("...")`, with a use-site target other than the file's `@file:OptIn`, or inside a
  function body.
- **A sql literal is parsed only as the one argument of `.query<R>`, `.queryOne<R>`,
  `.querySingle<R>`, `.exists` or `.execute`**, called on something; that the receiver is a
  `Tx` is the checker's to say. Its `${expr}` parts are parsed as Kogo, and it ends at the
  first closing quote not inside a `${}`. The parser does not refuse `$1`: the SQL pass does.
- **A file's tree lists its sql literals** (`File.SQL`, in source order), so `kogo-sql` needs no
  walk over the tree. Reopen when a general walker exists anyway.
- **Some section 3 rules are checked by the parser**, because they are about shape: a data
  class's properties are `val`s, its body holds only `override fun`s, an interface's members
  have no body, an enum has no constructor or body, and a type parameter has no bound.

## Taken writing the checker's rules (DEV-824), not yet discussed

- **A type that Go implements is `external class Name<T>`, with no body.** Its members are
  `external fun` and `external val` with the class as the receiver, the one form that can
  also say `List<Long>.sum()`; members in a body would be a
  second way to write most of them. An `external object` of the same name gives
  `Uuid.parse(text)`. `class` is refused everywhere else, so the word marks the type as not
  Kogo's to construct.
- **The prelude's declarations live in `prelude/`, and package `kogo` is in scope in every
  file**, as `kotlin.*` is in Kotlin. The examples already call `listOf` with no import and
  import `kogo.time` names one by one.
- **A statement that is only a value is an error** (spec 6), where Kotlin warns. Section
  6.1 reads `val y = a` and `- b` on two lines as two statements, as Kotlin does, and so
  with `return` and `x`, and `f` and `{ x }`; this makes each of them an error instead of a
  silent misreading.
- **The branches of an `if` or a `when` used as a value need a common type** by the same
  small rule as type arguments (spec 5.1), since there is no `Any` for them to widen to.
- **Type arguments are written all or none**, as in Kotlin.

## Taken building the checker (DEV-825), not yet discussed

- **A binding may take `vararg`** (spec 13), the third thing only a binding may write:
  `listOf(10, 1, 3)` cannot be declared without it, and 5.1's "common type of several
  arguments" assumes it. Application code still takes a `List`.
- **A binding with a receiver is a member, in scope with no import** (spec 13). Example 20
  calls `clock.now()` importing only `Clock`, as Kotlin code does of a class's members.
  An import of one is an error that says to remove it, not "declares nothing named", which
  would be false.
- **A package is the files that share a package line** (spec 2); directories are not
  checked. `examples/` holds three packages in one directory.
- **A range is not a value** (spec 6): `a..b` and `a until b` are written only after `in`.
  Section 3 has no range type and this keeps it so, at the cost of `(1..10).map { }`. No
  example or stage-1 port writes one elsewhere. Reopen when a port wants to pass one.
- **The common type is the wider of two types when one fits the other** (spec 5.1), as well
  as the sealed interface of two variants. As first written, `Int` and `Int?` had none.
- **`==` needs one side to fit the other, `?` aside** (spec 3). This is the rule that makes
  `Int == Long` an error and lets `x == null` through.
- **A nested variant is named in full, `Outcome.Ok`, everywhere** (spec 3.2), also inside
  its sealed interface, where Kotlin allows `Ok`: one table of names for each package.
- **`when (x)` over a type that is not sealed, an enum or `Boolean` needs `else` only when
  used as a value**, as in Kotlin (spec 6). An `if` with no `else` that ends a lambda whose
  result nothing wants is a statement, as in Kotlin.
- **A top-level `val` states its type** (spec 5): "inference works inside a function body
  only", applied to vals. Both stage-1 ports already do.
- **Overloads: a local hides what is outside; otherwise every function of the name that
  the file can see is a candidate** (spec 5.2), its own package's, imported or the
  prelude's alike, and another file's `private` one is not. A value's property comes before
  an extension val, and its interface's `fun` before an extension fun, as in Kotlin. Where
  the receiver, the count and the names leave one candidate its parameters type the
  arguments; where they leave several, each argument is read on its own, and a
  whole-number literal still fits a `Long` parameter.
- **The facts are tables keyed by tree node** (`check.Info`): `Types`, `Uses`, `Calls`,
  `Narrowed`, and what each declaration declares. `Calls` also holds a read of an
  extension val and an operator that is a binding, so the emitter has one notion of a
  call. A failed expression has an unknown type that fits anything, and an error is
  reported once, at the start of the expression it is about.
- **The checker knows four prelude types by name**: `List`, `Set` and `Map` for `for`,
  `Pair` for destructuring and for a map's entries, `List` for an enum's `entries`.
- **The tree marks a trailing lambda** (`Arg.Trailing`): it fills the last parameter, where
  a lambda inside the parentheses fills the next one, and the two differ when a default is
  skipped.
- **A file that does not parse stops `kogo check`**: its syntax error is reported, the
  other files are parsed, and none is checked. Checked without its declarations, the
  others show false errors, each naming something that is declared. Not taken: checking
  them anyway (one typo, many wrong errors) or a parser that recovers past an error (its
  size, to save one rerun). Reopen if ports show syntax errors fixed one rerun at a time.
- **`check.Check` takes the prelude's files apart from the program's, and only the
  prelude's may declare a binding** (spec 13). `kogo check` loads the prelude itself, so
  it knows which is which. Not taken: allowing `external` in package `kogo` and under it,
  which any file could claim with its package line. An `external` in a program's file is
  refused where it is declared; with it go `out` and `vararg`, which only a binding may
  write. Reopen if a program needs Go bindings of its own.

## Taken checking expected failures (DEV-826), not yet discussed

- **The forms of section 9 are Kogo declarations in the checker's own file, `check/core.kg`,
  with `Either` and `Raise`** (spec 9). A raise scope acts as a `Raise<E>` receiver that every
  call inside it can use: `raise`, `ensure` and `ensureNotNull` are funs with that receiver, checked as any call is, and `either` takes a block of type
  `Raise<E>.() -> A`. What is code: `bind` (it needs both its `Either` and a scope), the
  scope's own rules, and the facts, about 170 lines. This keeps the agreed "built into the
  checker": the file is the checker's, read before the prelude, and no prelude can change
  it. Not taken: a special case in Go for each form, each settling its own type arguments.
  The checker knows `Either` and `Raise` by name, as it knows `List`. Reopen if a form's
  type cannot be written in Kogo.
- **The raise scope is apart from `this`.** Inside `either { }` in an extension, `this` is
  still the extension's receiver. This is not as in Kotlin, corrected in DEV-833: there
  `this` inside `either { }` is the `Raise`, and the extension's receiver is reached
  unqualified or by a label. What follows: `this.raise(...)`, `this.ensure(...)` and
  `this.ensureNotNull(...)` on a member of `this` are refused (spec 9), the one place the
  same text is valid in both and means something different. `this.name` on any other
  member is accepted by Kogo and refused by Kotlin, so it differs in nothing that both
  accept; nothing is done about it. A bare `this` passed as a value is the receiver in
  Kogo and the `Raise` in Kotlin, which accepts it only where a `Raise` is wanted, and no
  program can write one since DEV-833. Reopen if a program can again. *Corrected 24 Nov
  2026 (DEV-1209): Kotlin accepts a bare `this` wherever an `Any` is, a template or an
  `Any` parameter, so `"I am $this"` was valid in both and printed differently; it is
  refused now, as "A bare `this` inside a raise scope is refused" below says.*
- **A lambda inside a raise scope is in it; a local fun is not** (spec 9). Kotlin allows
  both. The lambda is Arrow's habit (`ids.map { load(it).bind() }`), and the facts mark
  each such lambda as able to fail, so the emitter knows. A local fun's failures are read
  from its signature, like any fun's, and do not depend on where it is declared. Reopen if
  ports nest helper funs inside `either` blocks.
- **A function type with a receiver is refused in programs** (spec 5); only `check/core.kg`
  writes `Raise<E>.() -> A`. Allowing it would make calling a value of that type a call
  that fails, about 15 lines, and no example needs it. Accepted cost: framework code that
  takes `Raise<String>.(C, I) -> A` bodies, as cusoon2's RPC does, takes
  `(C, I) -> Either<String, A>` instead. Reopen when a port's framework code needs it.
- **`bind` takes an `Either<E2, A>` where `E2` fits the scope's `E`**, checked by hand,
  since nothing in its signature ties it to the scope. An `Either` of one variant is then
  bound where its sealed interface is raised.
- **A call can fail when it makes the raise scope it is in fail** (`Info.Fails`): `bind`,
  `raise`, `ensure` and `ensureNotNull`. A call that gives an `Either` value cannot; `bind`
  on its value can. A fun can fail with `E` when it returns `Either<E, A>`; a lambda when it
  is a raise scope's block or holds a call that fails into the scope around it. A call
  records the `E` it fails with (`bind` of an `Either<S.A, X>` where `S` is raised fails
  with `S.A`); a lambda records the scope's. Reopen when the emitter wants the callee's
  notion on the call too.
- **A lambda that returns an `Either` is not in `Info.Fails`.** Its type says so already,
  and with it in, one entry held two facts: a lambda that binds into a `String` scope and
  returns `Either<Int, X>` was recorded only as `String`, so the emitter could not tell a
  lambda that must short-circuit from one that gives a value. Reopen if the emitter wants
  the lambda's `Either` there.
- **A lambda that fails into the raise scope is passed straight to a call** (spec 9).
  Kept in a `val`, returned, or passed where a type parameter is wanted (`listOf({ ... })`),
  it could run after the scope has ended, where nothing catches its failure. The rule is
  where the lambda is written, about 8 lines. Accepted holes: a callee that keeps its
  function parameter, in a data class, say, can still run it later, as a non-inline Kotlin
  function can; and a value of a function type called with such a lambda is refused,
  though it may run it at once. Closing the first needs an effect on function types.
  Reopen when a port keeps such a lambda, or the emitter finds a callee that does.
- **`Either` is built only with `left()` and `right()`**: the variants' constructors are
  `internal` to package `kogo`, and `Either.Left(e)` is refused with a message naming the
  two; any other hidden constructor gets `not-visible`. Kotlin accepts it; one way to build an `Either` leaves the emitter one form.
- **The functions on an `Either` value are bindings in `prelude/either.kg`**, and the
  checker's tests read that file as it is, so they check the real declarations. The
  prelude also gained `String.lowercase` and `String.contains` for example 07.

## Taken writing the emitter's design (DEV-829), not yet discussed

- **A data class is a Go struct passed by value, an enum a named string, and `Either` an
  interface with two variants** like any sealed interface. The enum follows Postgres,
  which sends one as text.
- **Ids, instants and dates are our own small Go types.** Go's time value carries a
  location and a monotonic reading that break comparison by value.
- **One naming rule gives every overload its Go name**, the prelude's and a program's; its
  spelling is under DEV-830 below.

## Taken checking SQL and markers (DEV-827), not yet discussed

- **The checker reads the SQL pass's own `Statement`** for a literal's signature, and the
  facts carry it for the emitter (`Info.SQL`, with what each parameter binds and the
  property each column fills). Not taken: a copy of the type in `check`, which would keep
  pgx out of its build at the cost of a conversion. `check` still runs with no database: a
  test answers with signatures of its own, written as the literal's text.
- **A data class `R` may take any number of columns; a scalar `R` takes one** (spec 10.3).
  As written, a one-column statement could only fill a scalar, so a one-property data class
  was refused. A data class `R` written nullable is refused: a row is never null.
- **A property takes the column named by its name in snake case**, `legalName` from
  `legal_name`, compared exactly; a quoted mixed-case alias fills nothing. Of two columns
  with one name, the second fills nothing and is reported.
- **Inside a nullable nested data class, a column null only through its outer join fills
  a property that may not be null** (spec 10.3), and any other column that may be null
  fills only a `T?`. Corrected by Greg's ruling of 24 Nov 2026 (DEV-1198, built in DEV-1208): this
  first said any column that may be null filled such a property, and accepted the hole
  of a row where only some of them are null.
- **An enum maps by its set of constants**, in any order, whatever either side calls the
  type. A list's elements may be `T` or `T?`, since Postgres does not say whether an array
  holds a null.
- **`db.tx` is two declarations in `check/core.kg`**, one with a plain block and one whose
  block is a raise scope, and the checker keeps the second exactly where the enclosing fun
  returns an `Either<E, ...>`, settling `E` from it (spec 10.7). So `val r = db.tx { ... }`
  in such a fun is an `Either` too, and dropping it is an error. In an `either { }` of a fun
  that returns no `Either` the plain one applies, and its block is in that raise scope as
  any lambda is.
  `tx.atomically` is one plain declaration for the same reason. Not taken: choosing by the
  type wanted, which `val r = db.tx { }` does not state.
  *Agreed with Greg 24 Nov 2026 (DEV-1198), kept as written.*
- **Markers count only the file's opt-in** (spec 11). Kotlin also lets a marked declaration
  use another of the same marker, lets `@OptIn` sit on one declaration (Kogo's error there
  says to opt in on the file), and lets `copy` skip a marked constructor's opt-in. One rule,
  checked at each call, constructor and read of a val. A type carries no marker, and
  `@RequiresOptIn` goes on nothing but a marker.
- **A lambda whose value is a wanted `Unit` may end with `Unit`**: it is the lambda's
  value, not a statement (spec 6). Example 18 ends `db.tx`'s block so.
- **Where an error is reported**: Postgres's refusal at the place it names, a parameter's
  wrong type at the parameter, and a column's fault at the literal, since Postgres does not
  say where a column is written; the message names the column and the property.
- **`kogo check` connects only when the program holds a sql literal**, to `$DATABASE_URL`
  as `kogo-sql` does. A failure to ask the database stops the check with exit 2. The test
  that goes through the SQL pass to the test database is `cmd/kogo`'s, over the examples;
  the checker's own tests need none (`doc/design.md`).
- **The five calls need their `Tx` written before the dot.** In a fun on `Tx`, a bare
  `execute(sql"...")` is refused with a fix naming `this.execute`. No example or port calls
  one on an implicit receiver, and taking it would have the checker and the emitter both
  find that receiver. Reopen if a port writes helpers as funs on `Tx`.

## Taken building the emitter's first slice (DEV-830), not yet discussed

- **The naming rule.** A top-level Go name is the Kogo name with its first letter in upper
  case, so that a driver in another Go package can call it, and never ends with `_`. A type
  is its name and a nested one joins with `_` (`Outcome_Ok`); an enum constant is
  `InvoiceStatus_draft`. A top-level val and a fun with no receiver are `Name`. Anything
  with a receiver is `Receiver_Name`, the receiver's type without its arguments: an
  extension (`Booking_SupplierPay`), an extension val, a binding (`List_Filter`,
  `String_Length`, `T_Let`) and an object's fun (`ZoneId_Of`). Where two declarations of
  one package come out the same, a fun that is the only fun among them adds `_fun`
  (`Regex_fun` for the fun `Regex(pattern)` beside the type, since DEV-1660 below), and
  each of two or more funs is spelled in full, its receiver with its type arguments and
  then each parameter's type (`String_Substring_Int_Int`, `ListT_SumOf_TToLong`); one
  with no parameters adds `_fun` and a val `_val`; a type keeps its name. A sealed
  interface's `==` is `Name_equal` (DEV-1819). Still the
  same is an error, `go-name`. A `private` declaration adds `_f` and its file's number in
  the package, since two files may each have one. cusoon2 has 5 overloaded funs, 5
  overloaded extensions and 8 funs named as a type of their package among 161: the other
  143 get the name a driver would guess. Not taken: always spelling the types, which is
  one rule with no neighbours to look at and gives `JobWorth_Booking_ListBookingExtraCharge_Boolean`.
  Accepted cost: adding an overload renames the fun it joins, which every Go caller sees
  as a compile error. Reopen if generated callers (the RPC layer) want names that do not
  depend on the neighbours. *Changed by DEV-1336, 11 Dec 2026: the first of funs alone
  keeps its name, and that cost is gone.*
- **Inside a body a name is the Kogo name with `_` after it** (`price_`, `this_`): a local,
  a parameter, a local fun and a type parameter, numbered where a declaration has two of
  one name, so that Go's scopes never decide what a name means. Temporaries are `t1`;
  an import is its path's last element, `kogo`, `schema`, `rt`, or more of it, `kogo_time`
  (DEV-1568, below). No local can then be a Go keyword (`type`, `func`) or hide a top-level name.
- **A property is a Go field, and an interface's val a method `GetName()`**, since Go
  refuses a field and a method of one name; a data class that implements the interface
  gets the method. Kotlin has the same clash between `val label` and `fun getLabel()`;
  a property `getLabel` beside it is refused (`go-name`), since the struct would then not
  implement the interface.
- **Layout.** `kogo emit <dir> <out>` writes one Go file for each Kogo package, `a.b`'s at
  `<out>/internal/a/b/kogo.go` in Go package `b`, and the facade at `<out>/kogo.go`, in
  the package named for `<out>`'s last element, and nothing else (DEV-1733, "Where Kogo
  ends and Go begins"). The import path of `<out>` is
  read from the `go.mod` above it, and the Go imports `github.com/Cloud-Limo/kogo/rt` and
  `.../prelude/...`, so a program's module requires this one. Not taken: copying the
  runtime into `<out>`, which would free a program from this repo and is about 40 lines.
  Reopen when a program is built outside this repo.
- **`rt` apart from the prelude's Go** (principle 8). `rt` is what the core needs: `Unit`,
  `Nothing`, `Char`, the walk behind `==` and `toString()`, and the emitter's helpers.
  `prelude/kogo` and `prelude/kogo/time` are the Go of Kogo's packages `kogo` and
  `kogo.time`, each binding named by the naming rule, so the emitter has no table of them.
  A type with an `out` parameter has a `Name_widen` beside it (`List_widen`, `Pair_widen`),
  which the emitter calls to use it as a wider type.
- **`Unit` is a Go value, and every fun returns one.** `(T) -> Unit` and `(T) -> R` are
  then one Go type, which `x.let { ... }` needs. `toString()` gives `kotlin.Unit`, as in
  Kotlin.
- **`when` is one Go `switch` over conditions for every subject**: `is` is a type test,
  a constant an `==`, a range a call. `doc/design.md` had a type switch for a sealed
  subject; that is a second path for the same result, and `null`, constants and `is` mix
  in one `when`.
- **A sealed interface is a Go interface with no methods.** A variant then needs no
  marker, and an `Outcome<Nothing>` is an `Outcome<Int>` by Go's own conversion.
- **A data class's struct carries its Kotlin names**: a blank first field tagged with the
  class's name and each field tagged with its property's, which `toString()` reads. Not
  taken: a generated method for each class.
- **`==` inside a value compares a `Double` as Kotlin's `equals` does**: `NaN` is equal to
  `NaN` and `0.0` is not equal to `-0.0`. Between two expressions that are each a `Double`
  or a `Double?` it is IEEE's, as in Kotlin: Go's `==`, or `rt.EqualDouble` once either
  may be null. A value that holds a function is not compared: see "Agreed with Greg".
- **Arithmetic on two literals is kept from Go's constant folding**: the left one is read
  through `rt.Val`, so that `2147483647 + 1` wraps and a `Double` gives `Infinity`, as at
  run time. A minus on a whole literal is one literal (`int32(-2147483648)`); on anything
  else that Go reads as a constant it is a run-time minus, since Go's constants have no
  `-0.0`.
- **A constructor's default is written at the call with the call's type arguments**: for
  as long as it is written, each type parameter of the class names the Go type of its
  argument. A type parameter with no Go name where it is written stops the emitter: it is
  the emitter's mistake, never Go with a name missing.
- **Evaluation order.** Go orders calls left to right and nothing else, so what must be
  ordered is a call: a read of a local `var` (`rt.Val`), since a lambda called later in
  the expression may assign it, and `/` and `%` (`rt.Div`, `rt.Rem`), which panic. A
  call's operands written out of the order of their slots (named arguments, a
  constructor's defaults) are read into temporaries first, as Kotlin reads them.
  `x in c` and `x in a..b` read the right side first, as Kotlin's `c.contains(x)` does
  (DEV-1157): the left first had been chosen as the order written, and DEV-1143 ran
  both and found `i in listOf(bump())` `true` in Kotlin and `false` here, and where
  both sides panic, the message the other side's. In `when (x) { in a..b -> }` the
  subject is read first in both. Only an order `mise run kotlin` compares is known to
  agree with Kotlin's; one nobody wrote a case for is not. Reopens: a case there that
  differs.
- **A parameter with a default is a pointer in Go**, nil when the call leaves it out, and
  the fun gives it its default, which may read the parameters before it. A constructor's
  default is written at the call, since it can read no parameter.
- **`return`, `break` and `continue` in a value's place: `n += x ?: break` is refused**
  (spec 6), since `n += v` is `n = n + v` and the value is an operand. A `break` inside a
  loop that is itself inside the larger expression is allowed. `break` and `continue`
  are written with their loop's label, because a `when` is a Go `switch`.
- **The checker's facts gained three things**: a name that reads a member of a narrowed
  `this` is in `Narrowed`, with the type `this` is narrowed to; `Info.Core` is the
  checker's own file; and `check.Subst` gives a declaration's type as one use reads it.
- **Refused as not yet emitted**, each with its position (`not-yet-emitted`):
  - what can fail (spec 9): a fun, a lambda or a call in `Info.Fails`, and a call of any
    fun of `check/core.kg`. The functions on an `Either` value have Go already, since
    `prelude/` declares them.
  - SQL and transactions (spec 10): a `Tx` or a `Db` wherever one is written, and each of
    the five calls. Spec 7 puts one of the two in every fun that touches the database.
    (Emitted since DEV-832.)
  - a type argument that is nullable where the type parameter is used as `T?`
    (`x.takeIf { }` on an `Int?`): two pointers in Go, and the outer one would not be null
    when the value is.
  - a type argument settled as `Nothing` (`none(null)`), so that no value's Go type holds
    `Nothing` where its declaration holds a type parameter; that is what lets an
    `Outcome<Nothing>` be used as an `Outcome<Int>` for free.
  - a sealed value used as one whose type argument is another Go type (`Outcome<Ok<Int>>`
    as `Outcome<Outcome<Int>>`): the value keeps the Go type it was made with, and an `is`
    test would miss it. A list is copied instead; a sealed value would have to be rebuilt.
  - an interface that implements another or has members and an `out` parameter, a
    reference to a fun with a default, a `?.` call of a property that holds a function,
    and a `for` over a `Map` or a `Set`. A local fun or an interface's fun with type
    parameters, and an interface's fun with a default, were here; since DEV-846 the
    checker refuses them (see "Agreed with Greg").
- **A marker is written nowhere** (spec 11): the checker has enforced it, and it does
  nothing at run time, so a program with markers is emitted, not refused.
- **`lowercase()` is Go's `strings.ToLower`**, stated in spec 12 as a corner where the
  prelude differs (principle 3): matching `İ` and a final sigma means Java's case tables,
  and no ported module depends on them. `uppercase()` is not in the prelude yet, so it
  has no corner to state. *Superseded for `İ` 20 Nov 2026 by "`lowercase()` follows
  Kotlin for `İ`" (DEV-1009) below.*
  *Agreed with Greg 24 Nov 2026 (DEV-1198), kept as written.*
- **`lowercase()` follows Kotlin for `İ` (DEV-1009, 20 Nov 2026, the lead's call)**: it
  gives `i` and a combining dot (U+0069 U+0307), as Java's `toLowerCase(Locale.ROOT)`
  does, where Go gives a bare `i`. This reopens the decision above for that letter:
  cusoon2's logins now depend on it, since Go's answer turned an address Kotlin refuses
  into another person's. The rule is context-free, so it is one replacement before
  `strings.ToLower`. A final sigma stays the corner in spec 12: its rule reads the
  letters either side and no ported module depends on it. Not taken: following the sigma
  too, about 20 code / 15 test lines. Reopen the sigma when a port depends on it.
  *Agreed with Greg 24 Nov 2026 (DEV-1198), kept as written.*

## Taken making `Either` the only spelling (DEV-833), not yet discussed

- **The refusals' codes**: `raise-receiver` for `Raise<E>` written anywhere in a program,
  reported at the type, so at the receiver of a fun; `kotlin-context` from the parser for
  any `context(...)` before a declaration or a local fun, since Kogo has no context
  parameters of any kind, while a call of something named `context` is still a call;
  `with-error` for a call of `withError`, from the table that refuses Kotlin's scope
  functions. Not taken: keeping `withError` in `check/core.kg` only to refuse it.
- **A fun whose receiver is refused says no more of what its body raises**, so a ported
  receiver function gets one error, not one for each `raise` in it.
- **In a raise scope, a member of `this` does not hide `raise`, `ensure` or
  `ensureNotNull`** (spec 9), though it hides any other extension (5.2). Hiding them, as
  the issue asked, would make `either { raise("no") }` in a fun on a type with its own
  `raise` give `Right` where Kotlin gives `Left`. Both are candidates: where one fits it is
  the call; where both do, `ambiguous-call` says to rename the member. Not taken: ranking
  the scope's first, as Kotlin does, since spec 5.2 ranks nothing, and suggesting
  `this.raise(...)` for the member, which in Kotlin is the scope's. The choice among
  overloads by the scope's `E` went with receiver funs.
- **A name Kogo refuses from Kotlin is refused only where no package declares it.** A
  program's own `withError`, or `run`, in a package the file does not import gets the
  "add import" hint, not "is not Kogo". One order for the whole table, not a case for
  `withError`.

## Taken refusing three programs (DEV-834), not yet discussed

- **`out` is checked by Kotlin's whole rule**, not only a parameter's type (spec 3.2): a
  result or a `val` of type `(T) -> Unit` or `Map<T, Int>` lets the same `null` in, and
  the walk over positions costs the same. The fix the error gives is an extension fun.
- **Two declarations of one name clash on their kind, receiver and parameter types**
  (spec 5.2): a declared type by what it is, not its printed name, and a type parameter by
  its first use there, so `fun <T, U> h(a: T, b: U)` and `fun <U, T> h(a: T, b: U)` clash.
  Parameter names do not separate them, though a call could choose by name: Kotlin refuses
  the pair, and the emitter would have to tell them apart in Go. Two `private` ones in
  different files do not clash, as a test of section 2 already had; a fun and an extension
  `val` of one name do not either. A type that failed to read clashes with nothing, so its
  error is the only one. Reopen if the emitter cannot give private overloads in two files
  their own Go names.
- **An interface's funs clash among themselves, and a fun clashes with a constructor**
  whose type has its name and whose parameter types it has. The second is reported at the
  fun, before or after the type: the fun can be renamed without renaming the type.
- **Bindings with a receiver clash across packages whatever their visibility.** A call
  sees every one of them (spec 13), `internal` or not, so two internal ones of one shape in
  different packages make the call ambiguous. The review of this PR said to let them pass;
  that would move the error back to the call.
- **A data object that cannot implement a `val` keeps the code `override`**, at the
  declaration as the other `override` errors are; only the fix changes.
- **Not refused yet**: the receiver of a function type, `T.() -> R`, is a place a value
  is taken, and an `out` type parameter there is not checked. No program can write one
  (DEV-826; DEV-833 removes the last way in), so there is nothing to refuse. Reopen if
  receiver function types return. Also `private` or `internal` on a binding with a
  receiver, which is accepted and hides nothing.

## Taken emitting expected failures (DEV-831), not yet discussed

- **A raise scope's block is a Go function whose first parameter is the scope's handle**,
  a `kogo.Raise[E]`, and `either` is an ordinary call of the prelude's Go, under the name
  the naming rule gives it (`Either_fun`, beside the type `Either`, since DEV-1660). The lambdas
  inside capture the handle. `raise`, `ensure`, `ensureNotNull` and `bind` are given the
  handle of the innermost scope they are written in, which is the one the checker read
  them against. Not taken: writing each block inline with its own `defer`, more emitter
  for the same Go. The raising `db.tx` can take its handle the same way.
- **The forms fail with the scope's `E`, converted where they are written.** `raise(e)`
  is called with the scope's `E` as its type argument and `e` converted to it; `bind` is
  given a function that widens its own `E` to the scope's. The scope then only asserts the
  value's Go type, and an `Either<S.A, X>` bound in a scope of `S` gives a `Left` of `S`.
- **A panic a scope does not own is panicked again, unchanged**: another scope's failure
  and a bug alike. Go keeps the frames of the first panic in the trace, so it still names
  the Kogo line, and a driver recovers the same value; a test shows both.
- **The handle points to a struct of one byte**, since Go may give every new value of an
  empty struct the same address, and two scopes would then share a handle.
- **An `Either` used with wider type arguments is rebuilt** by the prelude's
  `Either_widen`, as a list is copied by `List_widen`. `StoreError.Missing.left()` settles
  `E` as `StoreError.Missing`, and example 09 returns it as an `Either<StoreError, String>`;
  DEV-830 refused that for every sealed type. Other sealed types are still refused: no
  example needs them, and rebuilding one means code for each of its variants.
- **An `Either` writes itself as Arrow does, `Either.Left(value)`**, where the rule for
  data classes gave `Left(value=...)`. `"$result"` is valid in both languages and must
  read the same (principle 3).
- **A lambda that fails into a raise scope is passed only to the prelude's funs**, which
  run their blocks before they return. A fun of the program's could keep the lambda, as
  `fun <T> later(b: () -> T) = b` does, and a failure raised after its scope has returned
  would be a panic no scope recovers: a 500 where section 9 promises a value. Kotlin
  allows it, and Arrow throws when it happens. Not taken: following each function-typed
  parameter through its fun's body to see that it is only called, which makes a call's
  legality depend on a body elsewhere (principle 2). Reopens when a program needs its own
  fun to run a failing block, and then by Kotlin's marker on the signature, `inline fun`,
  which forbids keeping the parameter, at the cost of a keyword Kogo does not have.
- **The prelude's Go is safe to unwind through**, a rule stated at the top of
  `prelude/kogo/kogo.go`: a function that calls a lambda holds no lock and leaves nothing
  half done while it runs. Every one there already keeps what it builds to itself until it
  returns.

## Taken mapping composite types (DEV-837), not yet discussed

- **A field keeps its column's `NOT NULL` only in a table's whole row**, `b`, followed
  through a subquery or a `group by` as a column is. A column whose type is a table's row
  type, a cast as `null::tenant` or a function's result has every field nullable, at any
  depth: a table's constraints do not cover its row type stored elsewhere. The issue said
  "a field of a table's row keeps its column's NOT NULL" without the distinction.
- **Inside a composite, a field that may be null never fills a property that may not**,
  even in a nullable data class. Postgres sends the absent side of an outer join as NULL,
  not as a row of nulls (`(,)`), so unlike the prefix form, a null field is a row that is
  there with a null in it. Reopen if the run-time reading (DEV-832) finds otherwise.
- **A column of the property's name wins over the prefix form**: `business` fills
  `val business: Business` whole, and `business_id` beside it is then unused. A scalar
  column of that name is a type mismatch, not a reason to try the prefix.
- **A nested data class with no column at all is one error**, saying to select the whole
  row as `b as business`, and an unused column named after one of its properties is then
  not reported: under `select b.*, t.*` those are the ones the whole row replaces, and an
  error for each would bury the fix. Other unused columns still are. Before, it was one
  error per property. A column that a sibling property takes by name, as `business_id`
  for `businessId`, does not count as the prefix form of `business`.
- **Refused as `sql-unmapped-type`**: a parameter of a composite type, or one Postgres
  infers as `record` (`where total = $total`), since there is no way to send a data class;
  an array of a composite type, deferred with `array_agg(t)`; a composite type with no
  fields, since no data class has none; one with a field outside 10.4, naming the field.
  The `record` column keeps the code, with "select from a table, or name the columns".
- **New codes `sql-field-missing` and `sql-field-unused`**. A field's type and
  nullability keep `sql-column-type` and `sql-nullable`, said of "field f of column c",
  without the cast or `"name!"` fix, which Postgres has not for a field.

## Taken emitting SQL and transactions (DEV-832), not yet discussed

- **A row is read by Go the emitter writes, not by reflection.** Each of the three query
  calls passes the prelude's Go a function that scans every column into a variable of its
  own and builds `R` from them by the checker's paths. Go's compiler then checks each row
  type against its columns, which a run-time walk of `R` would find only when the
  statement runs. Not taken: one reflecting reader in the prelude, a smaller emitter and
  the same logic unchecked.
- **A column that may be null is read as a pointer, any other as it is.** The driver
  refuses a null read into what is not a pointer, and that refusal is the panic of a
  column named `"name!"` (spec 10.5): the SQL pass strips the `!`, so the emitter cannot
  tell such a column from one Postgres declares `NOT NULL`, and need not. Inside a
  nullable nested data class every column is a pointer; the data class is `null` when its
  columns null only through the outer join are, and a null in an asserted `"name!"`
  where it is there panics, naming the column (spec 10.3; corrected in DEV-1208 from "when
  all are"). A `List` is read as a pointer whatever its column says: the driver
  reads a null into a slice as an empty one, with no error, so `NotNull` panics instead.
- **The prelude's types take themselves to and from the driver's**, by the interfaces pgx
  reads and writes its own types through, so a `Uuid`, an `Instant` or a `Decimal` is an
  argument and a scan target as it stands, alone, in a `T?` and in a list. Each refuses a
  null. `prelude/kogo` and `prelude/kogo/time` now import pgx's `pgtype`, and `Db` its
  `pgxpool`, which brings pgx's own `puddle` and `x/sync` into `go.mod`.
- **`Decimal` is the text Postgres writes**, `12.50`, `NaN`, `Infinity`: a Go string. Two
  are equal when their text is, so `1.5` is not `1.50`, as with Java's `BigDecimal.equals`.
  The driver reads a zero, which Postgres sends with no digits, as `0` whatever its scale,
  so the prelude registers a numeric codec of its own on each connection as a transaction
  begins: it reads a zero's scale from the header and leaves every other value to pgx's.
  `LocalTime` is the nanoseconds since midnight and `Duration` seconds and nanoseconds, as
  java.time holds them, each writing itself as java.time does. They are declared with no
  members yet: nothing uses one, and the test of every type reads them from a row.
  *Agreed with Greg 24 Nov 2026 (DEV-1198), kept as written.*
- **An `interval` with months is a panic, and its day is 24 hours** (spec 10.4). A month
  has no length, and `java.time.Duration` counts a day as 24 hours. A `Duration` is sent
  as microseconds alone, so `ofDays(1)` is stored as `24:00:00`, which Postgres compares
  equal to `1 day` and adds to a timestamp across a clock change as 24 hours, as Kotlin
  would. `infinity` in a `timestamptz` or a `date` is a panic. Sub-microsecond digits are
  cut, not rounded, as the driver does. Reopen if a port stores calendar intervals.
  *Agreed with Greg 24 Nov 2026 (DEV-1198), kept as written.*
- **A panic from the database carries the driver's error unchanged**, so `db.tx` can tell
  a serialization failure by its code and a server can log Postgres's own message. A
  wrong row count panics with a text that holds the statement. `queryOne` and
  `querySingle` stop at a second row, so the text says "more than one row", not how many.
- **`24:00` in a `time` is a panic, as is sending a `Duration` past an int64 of
  microseconds** (spec 10.4). Postgres holds `24:00:00`; `java.time.LocalTime` does not.
  A `Duration` of over about 292,000 years would wrap to a wrong interval. The line directives
  give the Kogo line.
- **`db.tx(serializable = true)` reruns without a limit**, as the spec says, on SQLSTATE
  40001 and 40P01 only, whether the block or the commit met it. Without `serializable`
  neither is rerun. Reopen with a limit if a workload livelocks.
  *Superseded in part 24 Nov 2026 by "A plain `db.tx` reruns on a deadlock" (DEV-1209)
  below: the plain form reruns on 40P01, also without a limit.*
- **`tx.atomically` is the driver's nested transaction**, a savepoint, rolled back on any
  panic that leaves the block, a failure or a bug. The block keeps using the outer `Tx`.
  *Agreed with Greg 24 Nov 2026 (DEV-1198), kept as written.*
- **The raising `db.tx` is `either` around the plain one**: the scope is made once, so a
  rerun raises on the same handle.
- **The driver is told of a composite type on the connection that first reads one**
  (*superseded 24 Nov 2026 by "A whole row is read by its fields' names" below*)
  (`Tx_Known`, called where a statement has a column of one). The types its fields are
  made of come with it. A `Db` is made from a pool that already exists, so there is no
  hook when a connection opens; the cost is a map lookup for each such statement. `citext`
  is an extension's type that the driver cannot derive, and a table's row may hold one, so
  it is registered as text on the same occasion. The emitter passes the name as
  `format_type` writes it, quoted where it must be (`"Price"`), and unqualified where the
  type is on the search path; the prelude finds it with `to_regtype` on the connection's
  own search path, tells the driver of it by schema and catalog name, and registers it
  under the written name too. Not taken: carrying the catalog name in `sqlpass.Type`,
  which would bind the type to the schema it was checked against.
- **A connection knows a composite type by name until it closes** (*superseded 24 Nov
  2026 by "A whole row is read by its fields' names" below*). A migration that drops
  and makes again a type a running server reads leaves the old OID on each connection
  that read it, and those connections panic on it. Restart the server after such a
  migration. Reopen if migrations run under a live server.
- **Postgres sends the absent side of an outer join as NULL, not as a row of nulls**: the
  run-time reading confirms what DEV-837 assumed, and a whole row that an outer join nulls
  is `null`.
- **A list of an enum is refused** (`not-yet-emitted`), as a parameter or a column, with
  the cast to write instead. The driver knows no enum's array type until it is told, and
  the SQL pass keeps an enum's Kogo name, not its Postgres one, so there is nothing to
  tell it with. A list of `citext` reads and writes as text. Reopen when a port needs one:
  carry the Postgres name in `sqlpass.Type` and tell the driver as for a composite.
- **An empty `List` is sent as an empty array.** Go's nil slice is an empty list, and the
  driver would send it as `NULL`. The prelude finds a nil slice by reflection on every
  argument. Not taken: having the emitter wrap each argument the checker knows is a list,
  more emitter code to save a walk that costs nothing next to the round trip.
- **The five calls on `tx?.` have no Go**: the checker already refuses a `Tx?` before the
  dot, so the emitter has no case for it.
- **`check.Snake` is exported**: a field of a composite type fills the property of its
  name, and the facts hold a path for a column but none for a field.
- **A test that runs statements has a schema of its own** (`internal/testdb`): a
  transaction commits, and `go test ./...` runs packages side by side, so in one schema
  each would read the rows another commits. The schema is `testdata/schema.sql` loaded
  again under a name of the driver's process, first on the pool's search path; a literal
  is checked against the tables of `public` and run against the copy. A driver that is
  killed leaves its schema behind until `mise run testdb`.
- **Not tested: a function type with a `Raise<E>` receiver converted to a wider one**
  (`convert`, DEV-831). The issue expected the raising `db.tx` to reach it. It does not:
  the checker gives the block exactly the parameter's type, the wanted result included,
  and refuses any other function value there (`type-mismatch`), so no program converts
  one. The nearest case, a block that gives an `Int` where `db.tx` gives an
  `Either<String, Int?>`, is tested and converts the value inside the block.
- **Not handled**: a deadline for a statement or a rerun, a statement cache across
  builds, and `kogo schema` (the issue leaves them out).

## Taken adding what the invoice ledger calls (DEV-841), not yet discussed

- **A `Set` or a `Map` finds a key of a plain kind through a Go map, and walks for any
  other** (corrected by DEV-1210; it first said every key was walked, to be reopened when a
  set grew big enough to show, and DEV-1198's trial F4 showed it: 6.5 s for
  `toSet().contains` over 20,000 ids). Greg ruled on 24 Nov 2026: a map for a `String`,
  `Int`, `Long`, `Boolean`, `Uuid` or enum key, where Go's `==` is Kotlin's, the walk for
  the rest, and a note in spec 12 that warns of it. An enum is taken as any named string
  but `Decimal` (the other named strings, rpc's `Refused` and `notText`, are never a Kogo
  key); a `Char` walks, being unnamed in the ruling. Not taken: a hash for every key, a
  second walk that must agree with `==` everywhere, about 45 / 25 lines, where any
  disagreement makes `contains` answer false for a key that is there. `==` of two sets or
  maps still walks both; reopen that when a port compares two large ones, and the rest when
  a large collection keyed by another kind is needed.
  DEV-1198's trial T10 timed the walk over data-class keys at 6.71 s for 5,000 and
  111.27 s for 20,000, and a request's `Limit` does not cut it. Greg ruled on 25 Nov 2026
  that nothing changes, since no port keys a set or a map by a data class. Not taken: a Go
  map for a data class made of plain kinds, about 20 / 15 lines, which still leaves a key
  with a nullable field, a `Decimal` or a list walking; and a warning from `kogo check`,
  which stays pass or fail.
- **`rt`'s `==` compares a Go type that embeds `rt.Unordered` by its `Keys()` regardless
  of order**, each key once. `rt` knows no prelude type by name, and `Unordered`'s
  unexported method means no data class can be taken for a set by a member's name; `Map`
  can give its entries the same way. Not taken: an exported `Elements() []any`, which a
  member could match and which copied every key on every comparison. Any other Go type
  is compared by its exported fields, and one with fields and none exported panics
  (DEV-1205).
- **One declaration where Kotlin has two or more.** `listOfNotNull(vararg elements: T?)`
  covers Kotlin's single-element overload; `List<T>.plus(elements: List<T>)` stands for
  Kotlin's `Collection<T>.plus(Iterable<T>)`, since Kogo has no `Iterable`, and the
  one-element `plus` waits for a call; `coerceAtLeast` and `coerceAtMost` are on `Long`
  only. `Set<out T>.contains(element: T)` takes a `T`, as Kotlin's does by
  `@UnsafeVariance`.
- **A `for` over a `Set` is still refused by the emitter**, as before; no call needs it.

## Taken growing the prelude for the stage-1 ports (DEV-828), not yet discussed

- **`trim(char: Char)` takes one character**, where Kotlin's takes `vararg chars`. With
  `vararg`, `trim()` fits both declarations and the checker ranks neither, where Kotlin
  prefers the one without `vararg`; a second character is refused, never misread. Reopen
  when a port trims two characters, with Kotlin's ranking in the checker.
- **`Decimal.toDouble` parses the text Postgres sent**, as closely as Java does; `NaN`
  and `Infinity`, which a `Decimal` holds and a `BigDecimal` cannot, give `Double`'s.
- **`replace(regex, text)` reads the text as Java does**, by hand: Go's own expansion
  takes `$1x` as a group named `1x` and has no backslash escape. A reference to a group
  that does not exist panics, as Java throws. The empty-match corner is in spec 12.
- **`atStartOfDay` finds the gap's end itself**: Go's `time.Date` gives the day before
  where midnight is skipped, and may give the second of two midnights.
- **An enum column that does not fit an enum class names the labels and constants that
  differ**, where it printed the class it wanted, which had the same name.

## Taken serving a table of operations (DEV-850), not yet discussed

- **A table is a Go value built by two generic constructors**, `rpc.Tx(name, f)` and
  `rpc.Db(name, f)`, so Go checks each fun's four parameters and its `Either`; the input
  and answer types come with `f`. Besides the operations it holds each enum's entries,
  the `Name_entries` slice the emitter already writes. Not taken: a reader and writer
  emitted for each type, which the design refused; names in a string table, which Go
  would not check.
- **An `Int` or a `Long` is read only as digits** (spec 15.4): `1.0` and `1e3` are refused
  as not whole, though each is a whole number. `JSON.stringify` writes every whole number a
  `Long` can carry as digits, so only a client of another language meets this. Reading
  digits exactly is then `strconv.ParseInt`; a parser of decimal fractions and exponents
  would be the rest of the walk again. Reopen if a client sends `1.0` for a whole number.
- **A `Uuid` is read in the form `toString()` writes, 8-4-4-4-12 hex digits, in either
  case**, as Java's `UUID.fromString` takes upper case. Java also takes groups of other
  lengths; this does not.
- **A key given twice is not refused**: the last one counts, as `encoding/json` reads it
  and as `JSON.parse` does. A body holding a second value after the first is a 400.
- **The 400's body is text: the operation, the key's path and what is wrong**, as
  `updateJob: input.stops[1].state is not one of Offered, Confirmed`. A path, not a bare
  key, since one name may stand at many places. An enum's constants are listed; the value
  never is. The 500's and 503's body is `request <id>`, the id the log holds; the 404's
  and 405's are empty, with `Allow: POST` on a 405.
- **The answer is written inside the transaction**, so an answer with no JSON, a `NaN`
  or a `Long` past the limit, rolls back as any other panic does.
- **The reruns' limit is checked before each rerun, from when the request arrived**: an
  attempt under way is never cut, and there is no pause between reruns, as `db.tx` has
  none. The rerun code is `db.tx(serializable = true)`'s, now `kogo.SerializableTx`,
  which asks the caller before each rerun.
- **The handler is `rpc.NewHandler(table, pool, env, logger)`, with a `Limit` field**,
  and serves `POST /<name>`; `main` mounts it under its path with `http.StripPrefix`.
  It makes each request's `Db` from the pool and the request's context, so a client that
  goes away cancels its statements, which panic: a 500 in the log.
- **The log is `log/slog`**: per request a line `served` with `request` (a new `Uuid`),
  `operation`, `outcome` (`ok`, `refused` or the status) and `duration`, since slog's
  `time` is the line's own; a line `rerun` with
  its `cause`, `serialization failure` or `deadlock`; a line `panic` with `message` and
  `trace`. A 400's problem is not logged; its body tells the caller. A panic anywhere
  in the request, its reading too, is a 500 with that line.
- **`NewHandler` panics if the table lacks an enum's entries that some input reaches**,
  by one walk over each input type, so a table the emitter got wrong fails when the
  server starts, not on the first request to use it.
- **`clientAddress` is the host of the connection's address.** Behind a proxy, `main`
  sets the request's `RemoteAddr` from the proxy's header before the handler sees it,
  since only `main` knows which proxy to trust. A header's first value is its value;
  `header("Host")` is the request's host, which Go keeps out of its headers,
  and null when it had none (DEV-1740), not Go's `""`.
- **Not handled**: the request's `Content-Type`, which belongs with the CSRF checks.
  The body's size is the Handler's `MaxBody` (DEV-1056).

## Taken refusing import cycles (DEV-844), not yet discussed

- **A cycle is told as one line for each file on it**: the file, the line of its first
  import from the next package, and every name it takes from there, so the message shows
  what would have to move. A package with two files that import the next one is on the
  cycle once, through the file that comes first.
- **Of a group's shortest cycles, the one through the earliest import is told**: earliest
  by the order the files were given, then line, as the checker orders its other errors,
  so a path spelled another way changes nothing. From there the cycle takes, at each
  package, the earliest import that keeps it shortest, and the error stands at the first.
  Comparing whole cycles import by import was written first and is not simpler to tell.

## Taken making `kogo check` the only gate (DEV-846), not yet discussed

- **A reference counts wherever it is written**: in a lambda that never runs, and in a
  fun that is named and not called, as in Go's rule, which speaks of what a declaration
  refers to. So `val h: () -> Int = { b }` with `b` below is refused, though Kotlin runs
  it right. Counting only what runs would take flow analysis. A local fun's body counts
  as the body of the fun around it, as Go counts a closure's. A call of an interface's
  fun on a data class or a data object follows its override, as Go follows a call on a
  struct; a call through an interface is not followed, and Go does not follow one
  either. A data class's default values count as its constructor's.
- **Only a file's top-level vals and funs make another file use it**: a data class or a
  data object is its own class in Kotlin, set up apart from its file's vals. The rule
  refuses some cycles of files that read no val early, such as a val that calls a fun of
  a file whose vals use the first one's funs alone: telling those apart is more code than
  any port needs. A val on a cycle of vals leads to no file, being refused already.
- **`-9223372036854775808L` is refused, as in Kotlin 2.4** (checked), while
  `-2147483648` is an `Int`: Kotlin takes the minus with an `Int` literal, but checks a
  `Long`'s digits alone. Write `-9223372036854775807L - 1L`.
- **Section 14 gained two rows the issue did not list**, `val n = 3000000000` and a val
  that reads one below it through a function: both are valid Kotlin and errors in Kogo,
  which is what the table holds.
- **A val's error stands at the val and names each val and fun on the way**, which is
  what to move or to make a fun. A cycle is told once, at its first val in the order the
  files were given. A read of a val below is told at the reader unless the two are on
  one cycle, and a val on a cycle still has its other reads told. A cycle of files is
  told at the val that leads out of the first file on it, the shortest from that file.
- **Codes**: `interface-fun`, `local-fun`, `number-range` and `val-order`.

## Taken checking api lists (DEV-849), not yet discussed

- **A data class on the wire has no type parameters** (spec 15.4). cusoon2's generator
  refuses a generic class other than `List` and its own `Outcome` (`rpc/typescript.kt`),
  and its operations send none. Allowing one would have the checker read each use of the
  type apart, and `kogo ts` write generic types. Reopen when an application wants one page
  type over several kinds of item.
- **`Unit` crosses only as the whole input or answer** (spec 15.2 and 15.4), where it
  means none; a property of type `Unit` has nothing to send.
- **A name in a list is one fun's** (spec 15.1): where two funs of the name are in scope
  the list could not say which is the operation, and the name is the operation's on the
  wire, so the error asks to rename all but one.
- **An operation's errors stand at its name in the list**, even where the fun is in
  another file: the list is what makes it an operation, and the fun alone is correct. The
  message names the fun, and for a type that does not cross, its path from the input or
  the answer (`In.at: Instant`), the first type on the path giving its root.
- **A list names at least one fun, and no two lists of a program share a name** (spec
  15.1): an empty list serves nothing and has no environment to record, and `kogo ts`
  writes each list to `<name>.ts`, so two lists of one name, even in two packages, would
  write one file. Reopen if lists get a package-qualified output path.
- **An operation whose result is not written is told to write it**, not that it returns
  `Unit`: the list is checked before bodies, when an unwritten result still reads as
  `Unit`.
- **The facts give the environment once for a list**, not on each operation, since a list
  takes one; and the wire types the list reaches in the order first reached. A type is
  read once for each list, which ends a type that holds itself.

## Taken writing TypeScript for api lists (DEV-852), not yet discussed

- **A list's types stand in the order of their names** (spec 15.6), not the order the
  operations reach them: reordering a list or a data class's properties then moves no type
  in the file, so `git diff` after `kogo ts` shows only what changed. The interface keeps
  the list's order, as the author wrote it. Names are unique in a list (15.4), so the order
  is total.
- **The first line names the list and not its file or package**: a list's name is unique in
  the program (15.1), and a path would change the bytes with the directory `kogo ts` is run
  from.
- **The interface is the list's name with its first letter in upper case** (spec 15.6),
  `Ops` for `ops`, as 15.6's example had it. The function lives in `check`, which refuses a
  wire type of that name, and `ts` calls it, so the two cannot drift.
- **A wire type's name begins with an upper-case letter** (spec 15.4). TypeScript refuses
  `type string = ...`, and `string`, `never` and the rest of its own type names and
  reserved words all begin in lower case, so one rule covers them, and Kotlin names classes
  in upper case anyway. Not taken: a list of TypeScript's reserved names, which is long and
  refuses a lower-case name only when it clashes. Reopen if a program needs a lower-case
  wire type.
- **List names that differ only in case are refused, and so are `outcome` and `Outcome`**
  (spec 15.1): `ops.ts` and `Ops.ts` are one file on macOS, and either of the second pair
  would name its interface as the answer's type.
- **`kogo ts` removes nothing from `<out>`**, as `kogo emit` does not: a renamed list leaves
  its old file. An application that wants `<out>` to hold only what Kogo wrote empties it
  before running `kogo ts`. Not taken: removing `.ts` files that start with the generated
  line, which lets a tool delete files it was not asked to. Reopen if a stale file misleads
  a frontend in practice.
- **An enum with no constants is written `never`**: Kotlin and Kogo accept one, and an empty
  union is not TypeScript. No value of it can cross, so the type says so. Not taken:
  refusing it on the wire, a rule for a case no program writes.

## Taken emitting the table of an api list (DEV-851), not yet discussed

- **A list's table is named by the naming rule, as a top-level name of its package**:
  `api ops` is `Ops`, and where another declaration of the package is `Ops` too, a type or
  a fun, the table is `Ops_api`, as a val would be `Ops_val`. The driver of an
  application reads it by that name; nothing on the wire does.
- **An enum's entries take part in the naming rule as a type does**: `Kind_entries` keeps
  its name, so a val `kind_entries` beside `enum class Kind` is `Kind_entries_val`, and a
  constant `entries` is the error `go-name`, not a Go build that fails. The emitter
  writes the slice for the table as well as for `Kind.entries`, so the name has one
  source.
- **A table holds an enum with no constants**: the server records its type though it
  has no names, so `enum class Kind {}` reached by an input starts, and any value for
  it is refused as not one of its names. Not taken: refusing an empty enum on the wire
  in the checker, which Kotlin allows and the server can serve.
- **The table holds the entries of every enum the list's operations reach**, the answers'
  too, from the checker's one list of wire types. The server needs only the inputs'; an
  answer's enum costs a slice it never reads. Not taken: a walk over the inputs alone, in
  the checker or the emitter, for no change in what is served.
- **Example 22 counts looks in a table of its own, `look`, added to the test schema**: a
  count that stays after a refusal needs a row to keep it, and no table of the schema
  held one. It counts only looks for an invoice there is not, as spec 15.3 counts
  failed logins, so an address that knows its numbers is never refused. The example is package `example.ops`, so that its `InvoiceStatus`, whose
  constants are the Postgres labels, is not example 05's.

## Taken writing the workflow (DEV-858), not yet discussed

- **A branch has the name Linear gives its issue.** An async run checks out the issue's pushed
  branch by that name and starts from `main` when it finds none, so a branch an agent named
  itself (`dev-852-kogo-ts`) would be missed by a run sent to review or fix it. Not taken:
  short names with the wrapper searching for `dev-NNN-*`, which is more code in cusoon2 for
  shorter names nobody types. Reopen if the long names get in the way.
- **A Question without a Ruling stops the merge, not the fixes.** Fix makes the fixes,
  pushes, and lists the Question under Open in its `Fixed:` comment; the lead does not merge
  while anything is Open. Not taken: refusing to start, which loses the fixes for one open
  point; merging and filing the Question, which merges what the review doubted.
- **The lead does not commit.** Its decisions reach the repository through the issue or the
  PR they belong to, so every change has had a Code review; the merge it makes is of such a
  PR. Reopen if that makes small corrections slow.

## Taken writing line directives inline (DEV-857), not yet discussed

- **`Emit` is told the directory it writes to**, as `out` after `root`, since a path relative
  to the Go file needs it; `kogo emit` passes its `<out>`. Not taken: giving `Emit` each
  file's path and leaving it to the caller to make them relative, which every caller would
  repeat.
- **One width for a Go file, the widest of its sources' directives.** A package of several
  `.kg` files is one Go file, and its code starts at one column. The width is that of the
  directive naming each source's last line, with one space after it. Not taken: a width per
  source, which starts a package's code at a column for each file.
- **The parser counts a source's lines** (ruled on the review of DEV-857): `syntax.File` has
  `Lines`, the line the source ends on, set by `Parse`, and `emit` takes the width from it.
  A count of the source's lines is the parser's to know, and `emit` already reads
  `syntax.File`. Not taken: leaving `syntax` alone and finding the largest line of any node
  by a reflection walk over the tree, 24 lines in `emit`; reading the source again, which
  tests that parse text in memory cannot; a fixed five digits, spaces on every line of a
  short file.
- **A type's fields and a case's statements are a level in, as gofmt has them.** A struct, an
  interface, a block, a `switch` and a closure each open a level; `} else {` closes one and
  opens the next, and a `case` and its conditions are written at the `switch`'s level. A
  line with no position (none is written today inside a declaration) gets its tabs and no
  directive.

## Taken refusing a stale out directory (DEV-840), not yet discussed

- **A file is kogo's when it is named `kogo.go` and begins with the emitter's header**,
  `// Code generated by kogo emit` (the lead's, 16 Nov 2026). `kogo emit` refuses when
  `<out>` holds such a file that this emit would not write: a package the program no longer
  has. Every other file under `<out>` is the user's, left alone and never refused. `<out>`
  lies in a Go module and commonly holds the user's own `main.go` beside the packages. Not
  taken: refusing every file kogo did not write, which refuses that documented layout;
  deleting the stale file, which removes something from a directory the user named.
- **Code `stale-output`, on stderr, exit 2, before anything is written**, as `no-module`:
  the fault is in the out directory, not in a source, so it names the stale file in `file`
  with no line or column. The walk is lexical, so the first such file is the same each run.
  Reopens if `kogo emit` grows a cleaning mode.
- **What under `<out>` cannot be opened or read counts as the user's**, not as an error: a
  `kogo.go` that cannot be opened or read past its header's length, and a directory that
  cannot be listed, which the walk passes over. Only a file shown to be kogo's is refused,
  and only `<out>` itself failing to be read, other than its absence, stops emit with
  `read`. Not taken: stopping on a directory of mode 000, such as a database's data
  directory in a module root, which is the user's business.
- **An `<out>` that is a link is followed before the walk**, as the write follows it, and
  the stale file is named under `<out>` as given.
- **`<dir>` is walked with a separator appended** in `kogo check`, `emit` and `ts`
  (DEV-864, the lead's ruling), so a `<dir>` that is a link is followed and every name the
  walk makes, a source's or an unreadable's, lies under `<dir>` as given. Links below
  `<dir>` stay unfollowed. A dangling link, a missing path and a file are each `read`,
  exit 2: `kogo check <dir>` is all the README, the spec and the usage line promise, and
  one rule for the argument is worth more than a second way in that nothing uses. Not
  taken: resolving the link with `EvalSymlinks` and joining each name back onto `<dir>`,
  which kept a file argument working. Reopen if a file argument is wanted.
- **A `<dir>` with no `.kg` file under it is `no-source`, exit 2**, for `check`, `emit`
  and `ts` (DEV-864, the lead's ruling): a mistyped path to an empty directory would
  otherwise pass the only gate in silence. The message names `<dir>` and says to give the
  directory that holds the program. Not taken: an empty program has no errors, exit 0.

## Taken refusing `==` on a function (DEV-845), not yet discussed

- **`x == null` is allowed where `x` holds a function**, and so is a `when`'s `null ->`
  branch: it tests for null, compares no function, and is how a `T?` is narrowed. Not
  taken: refusing it with every other `==`, which leaves `((Int) -> Boolean)?` with no
  null test.
- **The message names the declaration and property that hold the function**, as `Rule's
  property test`, even where it is reached through `List<…>` or a variant. Not taken:
  printing the whole path, longer for the cases where the type is already in view.
- **An interface's `val`s are read like a data class's properties** (ruled on the review
  of DEV-845), so an interface that declares a function `val` is refused: every value of it
  holds one, since its implementers declare the `val`. An interface with no function `val`
  passes, its implementers unknown, and is left to the runtime. Not taken: leaving every
  interface to the runtime, though the checker can see the function.

## Taken building the tests' emitted Go apart from its run (DEV-865), not yet discussed

- **A test that runs emitted Go builds it with `go build`, then runs the binary**, and
  reads only the binary's output (stdout and stderr, so a panic's trace stays). With `go
  run` the go command's own stderr, `go: downloading …` on a cold module cache, was read as
  the program's: neither test binary of `cmd/kogo` or `emit` needs `puddle` or `x/sync`,
  which the prelude's `pgxpool` does. Not taken: `go mod download` in `mise run testdb`,
  which leaves the tests wrong wherever the cache is cold for another reason; or a filter
  on `go:` lines, which hides what a program prints.
- **`emit`'s `build` appends the binary's exit status when not 0**, as `exit status N`,
  the line `go run` added, so a program that prints the expected lines and then exits
  non-zero still fails the comparison. Not taken: dropping it because nothing exits quietly
  today; a test made to stop failing wrongly should not let one pass wrongly.

## Taken giving section 8's panics Kotlin's messages (DEV-870), not yet discussed

- **`rt.Div` stays one generic function**, and tells a whole number from a Double by
  `T(1)/2 == 0` inside its `b == 0` branch, so the hot path is one comparison and the
  emitter is unchanged. Not taken: a separate `DivInt` for whole numbers, which moves the
  choice into the emitter for no gain.
- **`list[i]` outside the list is fixed here too** (`Index 5 out of bounds for length 3`,
  the JVM's message for `listOf(...)[5]`), one unsigned comparison in `List_Get`. Not taken:
  filing it apart, for a change of three lines.

## Taken adding `single()` and the list ends (DEV-873), not yet discussed

- **`first`, `last` and `single` are built on their `OrNull`**, so each is one line and the
  null and the panic cannot disagree. Not taken: three bodies that each test the length.
- **`take` and `drop` share the list's array** rather than copy it: no list operation writes
  an array it was given (`plus` copies), so a shared one is safe and costs nothing. Not taken:
  a copy, which matches `firstOrNull`'s reason only if something writes through a list.
- **`substring(start)` is `substring(start, length)`**, so both give the same message, as
  Kotlin's do (`Range [4, 3)` for `"abc".substring(4)`).

## Refusing a marked data class as an input (DEV-890), agreed with Greg 16 Nov 2026

- **A data class whose constructor is marked is never a wire input**, opt-in or not: a row
  comes from the database, which the program trusts, a request does not. Answers stay open.
  Not taken: reading from the wire as a use of the constructor, allowed where the file opts
  in as a row is: an opt-in made for another purpose would open the wire silently, the error
  would name a one-line way round the wall, and no case was found where a request should build a marked value. The error reuses `wire`.
- **An input's walk does not stop at a type an answer or another input reached first**, so
  a marked type behind it is still found; such a type's other wire errors are then named
  for each operation that takes it. Not taken: a second walk for marks alone.

## The check against Kotlin (DEV-877)

- **One entry point, `call`, in the shared source, and a case is a branch of a `when`** on
  its name, so each driver is one call and both run the same code. Not taken: plain
  functions of differing signatures, which need a table of calls in each driver.
- **Every case takes the same ten inputs and gives a `String`**, written by a template, so
  `toString` is compared too. Not taken: typed results and an encoding in each driver.
- **Inputs are tab-separated numbers** (a text as code points, a `Double` as its bits), not
  JSON: kotlinc has no JSON reader, and a driver must stay small.
- **A kept difference names its cases and a rewrite**, listed in `kotlin/cases/main.go`
  with where the spec states it: both results are rewritten and must then be equal, so a
  fault hides only if it changes nothing but the rewritten text in those cases. Not taken:
  a substring of either result, which hid four planted faults; leaving the inputs out,
  which is anticipating. Where a kept `lowercase` difference flips a `contains`, the
  `lowercaseContains` case's boolean is not compared when its text holds `σ`. Since
  DEV-1009 `İ` is compared, and the text `aİ` puts it in a case without `σ`.
- **A bug's message is Kotlin's but for a closed list in spec.md section 12**: an index
  into a list Kotlin built as its empty list, which Kotlin words by the list's class, and
  a `replace` with a bad group, which keeps Kogo's words. The check holds every other
  message to Kotlin's. Not taken: always Kotlin's, which cannot hold for the first; no
  promise, which lets any message drift. Reopen if a program reads a message.
- **A template writes the smallest `Double`s as Java does** (`4.9E-324`): where the
  shortest digits are one, `rt` writes the closest two. `"$d"` is valid in both languages,
  so principle 3 holds it to Kotlin's; `plain` is Kogo's own and keeps its difference.
- **`trim(char)` trims by UTF-16 units**, as Kotlin's does and section 3 says, so a half
  of a pair trims and leaves U+FFFD.

## Kotlin compatibility (DEV-894), agreed with Greg 18 Nov 2026

- **Kogo source does not have to compile under kotlinc, and nothing runs it on the JVM:
  choice (c)** (18 Nov 2026, Greg, in a Zed session over DEV-894's report). When a Kotlin
  original is deleted, its comparison is kept by recorded answers (below; reversed 7 Dec
  2026, "The Kotlin goes with no recorded answers" at the end). Strict Kotlin
  syntax was there so that an agent who just wrote Kotlin would not find Kogo doing
  something else; but the lists and a way to mark bindings and actions are needed, and some
  were already unlike Kotlin. A Kogo file is 99% Kotlin and is copied as it is read, so
  Kogo's few deviations should look as good as they can. Greg: "The sqlx style literal SQL
  is great and using templating is indeed better than params because it cuts out the
  'getting the order wrong' problem."
  - Not taken: **(a)**, every file valid Kotlin and run on the JVM. Once an original is
    deleted, the JVM run compares Kogo with itself, so it checks the emitter and not the
    port; and it costs a second prelude kept for good (about 800 code / 400 test lines
    now, growing), SQL parameters passed apart (22 of the ports' 67 lose their name
    check), and the lists as ordinary-looking calls.
  - Not taken: **(b)**, tests valid Kotlin, run against the original through shims. Greg:
    "No, we do not want 1k LOC shims."
  - Reopen if a second backend is wanted for its own sake, or if agents are found writing
    a Kotlin habit that Kogo accepts with another meaning.
- **Principle 3 is reworded: Kotlin where it overlaps; Kogo's own forms where it doesn't**
  (18 Nov 2026, Greg; `doc/design.md`). Text valid in both means the same in both; a name
  from Kotlin's standard library, `java.time` or Arrow means what it means there, and
  where Kogo wants another behaviour it takes another name, Kotlin's own where Kotlin has
  one; the corners of spec 12 stay allowed. Taken as proposed, over a spelt-out version.
  - **kotlinc pins down the deviations.** Greg: "I like the idea we use kotlinc to be clear
    on our 'deliberate deviations' from Kotlin." `mise run kotlin` compiles a file for each
    and fails if kotlinc accepts one (DEV-931).
  - **Spec 1 lists the four kinds of deviation**: the `sql` literal, bindings, the lists
    and `action fun`, replacing "three things, each unlike Kotlin".
  - **`java.time` is in scope** because Kotlin has no dates of its own: Kotlin programs call
    it directly, as cusoon2 does in about 30 imports.
- **Decided on the way** (18 Nov 2026, Greg). What changes code is filed (DEV-932,
  DEV-933, DEV-912); these lines are the record.
  - **`@Acts` becomes `action fun`.** Greg: "action fun is good." It closes the entry's
    "Reopen with DEV-894" above, and kotlinc refuses it (run on 2.4.21). Respelt in the
    designs (DEV-931); it is not built, so the spec and the checker take it when it is.
  - **`Uuid.parse` becomes `Uuid.parseOrNull`**: Kotlin's `Uuid.parse` throws on bad
    text, and Kogo's gives null. Spec 12 lists one corner: Kotlin's also reads 32 hex
    digits, and Kogo's does not. `kogo check` already refuses most misuse, the result
    being `Uuid?`; it passes unnoticed only where a null is welcome, as in a template or
    after `?.let`. About 5 / 5.
  - **`LocalDate.atStartOfDay(zone)` returns a `ZonedDateTime`**, as Java's does, and the
    caller adds `.toInstant()`. Both give the end of a skipped midnight (Java run over
    São Paulo, 4 Nov 2018). About 5 / 10. Not taken: a name of Kogo's own,
    `startOfDay`.
  - **`mise run kotlin` extends to `kogo.time` and `Either`**, which it does not cover
    today. About 40 / 40.
  - **Recorded answers in cusoon2.** Before an original is deleted, `run.sh` saves its
    cases, the Kotlin's answers and rows, and compares the port against them from then on;
    a deliberate change regenerates them under Greg's ruling. About 80 / 20, built before
    the first original is deleted (DEV-893 holds the order). Not taken: dropping
    a piece's cases when its original goes.
  - **The cheat-sheet for agents is the examples.** Greg: "we do not want duplication in 3
    places." Each list form gets one example in `examples/`, compiled by the tests; a
    short page points at them and names Kogo's own words. A misfit's error prints the
    signature the role wants, from the checker's table. A role's shape stays in the spec
    and in the checker's table: "It's fine to have it both specced, and then in the
    checker." Not taken: shapes printed from the checker into a sheet (about 30 / 20).
- **The lists keep bare words, with no `::` or colons** (18 Nov 2026, Greg: "pretty happy
  with the bare syntax"; `doc/gates.md`, `doc/work.md`, `doc/lists.md`). A gate of its
  own, a shared gate and `ungated` are kept. These change:
  - **The outside step is spelt `after`**: `updateBooker gatedBy updateBookerGate after
    renameLogins`. Greg: "after helps make clear the order." The step must be an `action
    fun`, so the function says it runs with no transaction (about 5 / 5). It is used once
    in cusoon2 and kept, over a queued effect (loses the at-once refusal), two operations
    (the order sits in the browser) and an `action fun` that writes. Not taken: the chain
    as the list (`gate -> step -> work`): the words carry the checker's rules, and a chain
    of one would be an unmarked ungated row.
  - **The bare `outside` goes.** A gated operation that is an `action fun` runs with no
    transaction, and its gate runs once: `deletePasskey gatedBy person`. It follows spec
    15.3, where a `Db` means no transaction. Greg: "the list is just ... a list labelling
    the gates. I like that."
  - **A list with no check says `unchecked`**: `api hooks unchecked { ... }`, as a row says
    `ungated`. Its Go type cannot be mounted for a browser. Greg: "checkedBy is called for
    each and every listed op. But that is NOT the case for unserved." Not taken:
    `unserved`, `goOnly` (says what it is not), `calledByMain`, `forRoutes` and
    `serverSide` (all name the caller, not what runs); `private` and `internal`, Kotlin
    words with meanings of their own.
  - **A command's name is its function's name**: `commands admin { recordAbn ... }`, run
    as `cusoon2 recordAbn --gstRegistered true`. The string column goes. camelCase is
    kept over CLI convention, so a search for a property finds its flag; cusoon2's scripts
    rename about ten commands, roughly 6 lines. The list's name stays: `main` calls it by
    it.
  - **No commas in any list; one entry per line.** The work list repeats `queue` on each
    line, and spec 15.1's `api ops { me, updateJob }` goes to one per line. *Superseded
    19 Nov 2026 by "A list's entries are separated by a comma, a new line or both"
    (DEV-947, DEV-948) below.*
  - **An effect's and a job's lines are in a fixed order, the order they run**, and the
    checker refuses any other (about 10 / 10): settings `find`, `fair`, `soonest`,
    `attempts`; steps `enter`, `prepare`, `act`, `record`; on failure `failed`,
    `recovery`; a job `next`, `run`, `failed`, `recovery`.
  - **Job, effect and the work list are kept.** A job's example includes a test that
    `failed` stops `next` finding the row; an effect's shows the runner's table of `Act`
    outcomes as a comment above `act`. The work list keeps its `queue` lines and choice D's
    error, so the copy is checked. Not taken: the alert alone with every queue run, the one
    place something would run without being named; the alert passed in Go, which the
    checker could not see. *The `queue` lines are superseded 19 Nov 2026 by "The work list
    names its alert in its head" (DEV-947, DEV-948) below; choice D's error stands.*

## Taken recording DEV-894 (DEV-931), not yet discussed

- **A deviation's file names the line kotlinc must refuse**, `// kotlinc refuses line N`
  on its first line, and `mise run kotlin` fails unless kotlinc reports an error on that
  line. That ties the refusal to the deviation's own line, so a typo elsewhere does not
  pass, and survives a reworded message. Not taken: any refusal, which passes a typo;
  kotlinc's message text, which passes any syntax error and which Kotlin does not promise
  to keep; a valid twin of each file that kotlinc must accept, stronger but twice the
  files.
- **The binding's file is an `external class`**: kotlinc on the JVM (2.4.21) accepts a
  bare `external fun` as a native (JNI) function, and refuses `external` on a class or an
  object, though not as a syntax error. So a binding file of bare `external fun`s, such as
  `prelude/text.kg`, passes kotlinc. The Ruling on PR 75 (Question 8, (a)) has principle
  3 and spec 1 say "kotlinc refuses each" and name that exception, which meets no author,
  since spec 13 keeps `external` out of application code. Not taken: `@go` on every
  binding declaration, a language change for no reader; keeping "a syntax error" and
  recording the gap here alone.
- **The printed table writes `action` beside the gate** of an operation that runs wholly
  outside, where it wrote `outside`, to match the list's loss of the bare word. Not
  taken: keeping `outside` in the table alone.
- **`doc/lists-assessment.md` keeps `@Acts` and the old forms**, under a note: it is the
  record of what was weighed. Spec 15.1's commas wait for the lists to be built, since
  the parser reads them today. (Settled by DEV-948, "A list's entries" below.)

## The test form (DEV-929, DEV-938, DEV-940), agreed with Greg 19 Nov 2026

- **A test is a value, `test("sentence") { tx, env -> ... }`, named in a `tests` list**
  (reversed by DEV-1456, below: a test is a declaration) (Greg, 19 Nov 2026: S3 of DEV-938, after the trial translation of
  `InvoiceLedgerServiceTest.kt`). The checker takes the environment's type from the list,
  so a test writes no `: Test<Env>`. Every test breaks after `=`, the sentence on the next
  line; ktfmt 0.58 breaks the same Kotlin the same way, and Kogo has no formatter (Greg:
  agents are trusted), so `examples/23_test.kg` is the layout. Not taken: (b), the sentence
  in a comment; S1, S2, S4. Reopen if the layout drifts across the translated tests.
- **`tx.refusal(sql"...")` in place of `assertFails`** (Greg, 19 Nov 2026). A test sees a
  statement Postgres refuses as a value, `Refusal?` with SQLSTATE, constraint and message,
  run in a savepoint, in test files only. Panics stay bugs and are never caught, tests
  included; a refusal a caller can meet inside application code is expected in the
  statement (spec 10.6) and tested as a `Left`. Not taken: `assertFails`, catching a panic
  in tests, since panics as exceptions are not the Go way. Reopen if tests turn out to
  need a refusal buried in application code that the statement cannot expect: Greg asked
  whoever builds on this to watch for it.
- **Test files are `_test.kg`, left out by `kogo emit` and `kogo ts`** (the lead), as Go
  leaves out `_test.go`. Not taken: a test package of its own, which could not reach its
  package's `internal` and `private` helpers.
- **The runner, not each application's helper, gives an in-process call's refusal its
  rollback** (the lead): an operation called from a test that returns `Left` leaves
  nothing behind, as the server's rollback does. Not taken: every application wrapping each
  call in `tx.atomically`. Not built in DEV-940: a test cannot call an operation until
  `kogo.test.request` exists, and that issue builds this with it.
- **The list names its environment: `tests name<Env> { a, b }`** (Greg, 19 Nov 2026, the
  ruling on PR 76's review). A list of bare names holds no type to infer a test's from, so
  the list states it once, read as Kotlin's type argument. Not taken: `tests name: Env { }`;
  the type on the first test only; one environment per program, which rules out a second
  environment for the stand-in servers. The list's separator stays as built: commas in
  lists are revisited across Kogo in an issue of their own (DEV-948, "A list's entries"
  below).
- **A `Db` in a test's environment commits** (Greg, 19 Nov 2026): the rollback covers `tx`,
  and spec 16.2 says so. **Owed with `kogo.test.request`:** whether the checker refuses a
  `tests` list whose environment holds a `Db`, directly or in a field, decided when tests
  can call operations in-process. Not taken now: the refusal, before any test needs a `Db`.
- **The refusals buried in application code and the panics tests expect** (three and two,
  found in cusoon2's tests by DEV-940's handoff) are decided file by file when cusoon2's
  tests are translated (Greg, 19 Nov 2026).

## Taken building the test form (DEV-940), not yet discussed

- **A list names vals of its own file, each in one list.** A cusoon2 test file is one
  class of tests, and a failure is reported with the file the list is in. Not taken: any
  val in scope, as `api` names funs, which needs each val's file carried to the emitter and
  lets one test run twice.
- **A test that no list names is a compile error**, whether it states `Test<Env>` or no
  type: left out of its list it would silently never run, the one failure a list of names
  invites. Not taken: running every `Test` val of a test file whatever the list says, which
  makes the list decoration.
- **`kogo test <dir> <out> <main>` builds and runs the application's Go test main.** The
  environment holds handles only Go can make (a clock, the stand-in servers), so a Go main
  must exist, as the server's does; it calls `test.Run(ctx, pool, out, envs...)` and
  exits 1 on a failure. `kogo test` checks, emits with the tests, builds that main and
  runs it. Not taken: `kogo test` writing a main itself, which could build no environment
  but `Unit`; `kogo test` only emitting, leaving the run to the user, which the issue's
  "runs each test" rules out.
- **The runner finds the lists; the main gives only environments** (the review of PR 76).
  Each emitted list registers itself as its var is initialized, and `test.Run` runs every
  list registered with the first environment of its type. `kogo test` hands the test main
  every list's name and place (`KOGO_TEST_LISTS`), so a list in a package the main does not
  import fails as `not-linked`, and a list with no environment of its type as `no-env`.
  Not taken: the main naming each list, which runs a list it leaves out nowhere and says
  nothing; `kogo test` writing a Go file that imports every package with tests, which the
  main would still have to import.
- **`tx.refusal` panics on a statement Postgres stopped rather than refused** (the review
  of PR 76): SQLSTATE classes 08, 40, 53, 57, 58 and XX. Otherwise a test checking only
  `refusal != null` passes on a timeout. Not taken: a list of the refusals (classes 22, 23,
  42, P0), which would make a new raise in a trigger a panic until added.
- **An unimported assertion, outside a test file, is `test-only`**, not "add import
  kotlin.test.…", which the checker then refuses (the review of PR 76).
- **`kogo check` reads test files; `emit` and `ts` do not.** The checker refuses a use of
  a test file's declaration from another file (`not-visible`) and an import of `kogo.test`
  or `kotlin.test` there (`test-import`), so `check` and `emit` agree about the program.
  Not taken: `check` leaving test files to `kogo test`, which would make the one gate two.
- **A failure's position is the test's val, and `at` is the Kogo line that panicked**, read
  from the Go stack through the emitter's line directives: a test of five assertions
  otherwise says only which sentence failed. It has no column, so it is beside
  file/line/column, not in place of them. Not taken: the position of the panic alone, which
  for a bug deep in application code names no test.
- **`Refusal` is an external class with three vals** (`sqlState`, `constraint`,
  `message`), not a data class: a prelude file holds bindings only. So two refusals are not
  compared with `==`; a test compares the fields it means. Reopen if tests want
  `assertEquals(Refusal(...), ...)`.
- **A binding's parameter with a default is a pointer in Go, null when left out**, as an
  emitted fun's is: `message: String? = null` is `**string`. No binding had a default
  before the assertions; `TestPrelude` now expects what the emitter's call passes. Not
  taken: two overloads of each assertion, with and without a message, 14 bindings for 7.
- **`assertNull` is `<T> assertNull(actual: T?)`** where Kotlin's takes `Any?`, since Kogo
  has no `Any`; and `assertContains` is two overloads, a `List` and a `String`, without
  Kotlin's `ignoreCase`. Each is added to when a test needs more.
- **`tx.refusal` does not see a deferred constraint.** It releases its savepoint, and
  Postgres checks a `deferrable initially deferred` constraint at commit, which a test's
  transaction never reaches. Not taken: `set constraints all immediate` in the savepoint,
  which stays in force for the rest of the test when the statement is accepted. Reopen
  when a schema under test has a deferred constraint.

## Taken writing cusoon2's `main` on paper (DEV-903), not yet discussed

- **`check-config` reads the file and builds every handle, and opens nothing**, as the
  Kotlin's parses only. So a handle's constructor checks its values (an address, an
  encoding, SMTP's security) without the network, and a bad one fails the deploy's check.
- **`main`'s own flag comes before the mode or command**: `cusoon2 --config f recordAbn
  --business acme`. Go's `flag` stops at the first word that is not one, so the command's
  reader is handed only its own flags. Not taken: the Kotlin's `--op <name>`, which mixes
  the two.
- **The webhook answers as `Bounces.kt` does**: 200 and a log line of the keys present
  for a body missing a field, 200 for an event other than `bounce` or `reject` before
  any other field is read, and 500 for a body that is not a JSON object, on purpose, so
  SMTP2GO keeps form-encoded events for 48 hours rather than dropping them. Not taken:
  `doc/gates.md`'s sketch, 400 for both.

## A list's entries (DEV-947, DEV-948), agreed with Greg 19 Nov 2026

- **A list's entries are separated by a comma, a new line or both, with a comma allowed
  after the last**, as Kotlin separates a collection's (Greg, 19 Nov 2026, choice A of
  DEV-947). One helper in `syntax/parse.go` reads the `api` and the `tests` list; spec
  15.1 states it and 16.1 points there. An entry of more than one word (a row with
  `gatedBy`, `after`, `ungated`) stays on one line, since a line end ends it. Supersedes
  DEV-894's "no commas in any list". A job's or an effect's parts are not a list: they
  stand one a line, with no commas. Not taken: B, commas only between bare names, which
  needs an exception for rows with words; C, commas only within a line, with no trailing
  comma. Reopen if a row of words needs to run over a line.
- **The work list names its alert in its head**: `work daemon alertedBy opsAlert { ... }`,
  its queues a list of names, in the shape of `api name checkedBy check { ... }` (Greg, 19
  Nov 2026, DEV-947). Not taken: the `alert` line and the repeated `queue` lines, which
  only a list without commas needed. Respelt in the docs alone; no work list is parsed yet.
- **A missing separator says so**: `api ops { a b }` is "expected , or a new line between a
  list's entries" at `b` (DEV-948), where it said "expected }". Not taken: the old message,
  which names one of the three ways on.

## Taken comparing and shifting an Instant (DEV-946), not yet discussed

- **`Instant.ofEpochSecond(epochSecond, nanoAdjustment)` and `Duration.ofSeconds(seconds,
  nanoAdjustment)`, the two-argument forms alone.** The check against Kotlin needs to build
  both from numbers, and `plus` needs a `Duration` that does not come from SQL. One form
  each, since an external overload would need two Go names. Not taken: the one-argument
  `ofSeconds`, `ofMinutes` and `ofDays` of spec 12's list, each a line when first needed.
- **`plus` and `minus` add the seconds and then the nanoseconds, as `java.time`'s do**, so
  a sum that leaves the range part way through panics where Java's throws, with its
  message (`Instant exceeds minimum or maximum instant`, `long overflow`). Not taken: one
  exact sum, which accepts a few results at the range's ends that Java refuses.
- **For kotlinc, `kotlin/time.kt` names `java.time`'s types `kogo.time`'s** by typealias,
  so the shared source imports `kogo.time` in both languages. Not taken: a Kotlin copy of
  each prelude function.
- **`Duration`'s text writes its seconds' digits exactly**, where it went through a
  `float64` and wrote `PT-1.9999999960000001S` for Java's `PT-1.999999996S`; the check
  found it. Not taken: leaving it to an issue of its own, for a three-line fix.

## Taken renaming `Uuid.parse` and retyping `atStartOfDay` (DEV-932), not yet discussed

- **`ZonedDateTime.toInstant()` is bound with it**: spec 12 listed it, the prelude had
  not bound it, and without it a caller of `atStartOfDay` could not get its instant back.
  Not taken: leaving `atStartOfDay` with no way back to an `Instant`.
- **The 32-digit corner is stated in spec 12 and not held by `mise run kotlin`**, which
  does not cover `Uuid` (Kotlin 2.4's `parseOrNull` reads
  `01934f2abcde7f0189abcdef01234567`, run on 19 Nov 2026). Not taken: a `Uuid` case in
  the check against Kotlin here, which would have conflicted with DEV-933's PR 81 in the
  same files. DEV-952 adds it, with the corner as a `kept` row.

## Going public (DEV-941), not yet discussed

- **Apache-2.0, the license text verbatim in `LICENSE`, and the copyright line in
  `README.md`.** Not taken: editing the license's text to carry the name, or a `NOTICE`
  file, which Apache-2.0 asks for only when there are notices to pass on.
- **`mise run leaks` is gitleaks with its default rules, over HEAD's tracked files (`git
  archive HEAD` into a temporary directory, then `gitleaks dir`) and `origin/main..HEAD`.**
  Only what is committed is published, so a key in an ignored file such as
  `.mise.local.toml` does not block a merge. The commit scan fails when the range is empty
  or cannot be resolved, since gitleaks would scan nothing and pass. It needs
  `origin/main` fetched, as the merge step's worktree has. Not taken: `gitleaks dir .`
  over the working tree, which reads ignored and uncommitted files; a `.gitleaks.toml` of
  our own, which nothing found so far needs; a git hook, which a fresh worktree or an
  async clone would not have.
- **The light rule extends rule 1 rather than becoming a rule of its own,** so the rules
  keep their numbers, which reviews cite.

## Taken checking `kogo.time` and `Either` against Kotlin (DEV-933), not yet discussed

- **Kotlin's `Either` is Arrow 2.2.3's `arrow-core-jvm`, fetched by `mise run kotlin`
  from Maven Central into `~/.cache/kogo` and checked by its sha256**, the version
  cusoon2 builds with (`backend/build.gradle.kts` on `renew`). `kotlin/arrow.kt`, in
  the shared source's package, names it and its extension functions as the prelude does, since Kogo
  imports neither and Kotlin has no default import to add. Not taken: a Kotlin `Either`
  written here, which would test Kogo against itself; a Gradle build.
- **`Clock.now` has no case**: its value is the time of the run, and the prelude gives no
  way to build a fixed `Clock`. `Uuid.parseOrNull`, `atStartOfDay` and `toInstant` are
  DEV-952's (corrected: this line left them to DEV-932, which added none).

## Taken making `kogo.time` fail and name zones as Java does (DEV-952), not yet discussed

- **`ZoneId.of` refuses the names Go loads and `java.time` 21's tz database lacks by a
  list in the code** (`EST`, `HST`, `MST`, `ROC`, `Factory`, `posixrules`, `localtime`,
  `Local`, and `posix/` and `right/`), found by comparing `ZoneId.getAvailableZoneIds()`
  with the host's `/usr/share/zoneinfo` and Go's `time/tzdata` on 19 Nov 2026. Not
  taken: an allow-list of Java's 604 IDs in the code, which would also refuse names a
  newer tz release adds. Reopen when a tz release adds a name one side lacks.
- **`plusDays` on a date in December of year 999,999,999 panics with `Invalid value for
  Year` for a sum within 59 days**, as Java's short path does. Not taken: the EpochDay
  message alone, which the brief named, as it differs from Java there.
- **The cases add `zoneOf`, `ZoneId.of` of the shared texts**, which reaches the
  invalid-format messages; `zone()` holds `+05:30`, `GMT+1`, `UTC-0`, `-0930` and `Z`
  besides the brief's unknown zone and `EST`, and `Factory`. Not taken: one offset only.
- **`Uuid` reaches the shared source by `import kogo.Uuid`**, which Kogo accepts, and
  `kotlin/kogo.kt`'s typealias for kotlinc. Not taken: a typealias in package `builtins`,
  as `arrow.kt` does, which the brief's `kogo.Uuid` did not ask for.
- **`offsetOf` picks its offset by `n * 10 + m`**, as `n` alone reaches 11 of the
  20 offsets and Kogo has no `Long.toInt()`. **`plusDaysMax` is checked to fail without
  the Year corner** (101 differ), not without the UTF-16 fix, which it cannot reach; the
  Ruling's "each new case fails with item 1's fix taken out" holds for `offsetOf` (64
  differ). Reopen if a case gets a wider index than `n`.

## Kogo is a subset of Kotlin (DEV-957), agreed with Greg 19 Nov 2026

- **Kogo is a subset of Kotlin and `java.time`, never a difference: choice (a)** (19 Nov
  2026, Greg). "Kogo is a subset, never a difference. Where Kogo has a name, it means
  exactly what Kotlin's or `java.time`'s means. Where Kogo stops short, it refuses: at
  `kogo check` where it can, else a panic naming the limit. It never gives a different
  answer. The spec states what Kogo supports in general terms, never in terms of cusoon2's
  data; which parts get built follows the first port (DEV-914, 3a)."
  - Not taken: **(b)**, every name matches Java on every input, error messages included,
    which drew PR 85's 116-line offset parser and DEV-955 for zone IDs cusoon2 never stores
    (it stores Google's region names).
  - Not taken: **(c)**, zone arithmetic moved to Postgres, which turns every zone-touching
    port into a SQL rewrite.
  - So `ZoneId.of` takes region names only and refuses an offset ID with Kogo's own
    message (spec 12); DEV-955 is canceled.

## Taken refusing offset zones (DEV-957), not yet discussed

- **An offset ID is `Z`, one starting `+` or `-`, or `UTC`, `GMT` or `UT` followed by `+`
  or `-`**: exactly the IDs `java.time` hands to `ZoneOffset`. Bare `UTC`, `GMT` and `UT`
  stay, being `java.time` regions; `UT`, which the tz database lacks, is UTC by a line of
  its own. A one-character ID other than `Z` keeps Java's `Invalid ID for ZoneOffset,
  invalid format` message, as `zoneOf` reaches it with ordinary text. Not taken: refusing
  `UT` too, which Java accepts as a region.
- **`mise run kotlin` counts a refusal by a `refused` rule beside `kept`, decided by the
  input**: the cases `zoneId` and `offsetId` give Kotlin's own ID on the same inputs, and a
  case named counts as refused only when Kogo's result is exactly the limit panic and that
  ID is an offset ID by `java.time`'s rule; the limit on any other input differs (Review
  1 and its Ruling). Not taken: deciding by Kotlin's output (refused unless Kotlin's
  result is a panic inside the subset), which let a Kogo refusing a valid region pass.
- **`kogo check` refuses `ZoneId.of` on a string literal that is an offset ID**, code
  `zone-offset`, with the limit's message (the lead's Ruling, Fix 6); a literal is one with
  no template. The rule is the prelude's, written again in `check` so neither package needs
  the other (rule 3). Not taken: sharing one regexp between them.
- **The zone cases index `zone()` by `n * 10 + m`**, as `offsetOf` does: by `m` alone
  they never reached indices 8 to 12, the offsets, which DEV-952's cases therefore never
  compared. Not taken: reordering the list, which `m`'s edges reach only 10 of 15 of.
- **`LocalTime`'s text is tested in Go, not in `mise run kotlin`**: no prelude function
  gives a `LocalTime`, so the shared source cannot make one. Not taken: adding
  `ZonedDateTime.toLocalTime()` for the check alone. Reopen when a port needs a name that
  gives one.

## Taken parsing and checking the `api` list's forms (DEV-950), not yet discussed

- **The old shape is refused, with no grace**: a row with neither `gatedBy` nor `ungated`
  is a syntax error that gives both forms, and a head with neither `checkedBy` nor
  `unchecked` is the checker's `no-check`. Every list of the repo's examples and tests
  moved to `unchecked` and `ungated`. Not taken: reading a bare row as ungated, which
  guesses at what the list must say.
- **The row's forms are the parser's and the missing head the checker's**, as DEV-950's
  scope has them: the tree holds a row only in one of its three forms, and a head with
  neither word. Not taken: both in the parser, which stops at the first list and gives
  the checker's other errors no chance.
- **A list's words are not reserved, an operation's name included.** A line that begins
  with `gatedBy`, `after` or `ungated` goes on the row above and is refused ("a row stays
  on one line: move gatedBy onto a's line"), unless its next word, on that line, is
  `gatedBy` or `ungated`: then it is the row of an operation of that name. A gate's or a
  step's name on a later line is refused with the same message. Not taken: refusing the
  three words as an operation's name, which makes Kogo's lists keep words from Kotlin
  names. Reopen if a list gains a word that may follow `after` on its line.
- **The check's shape is checked here**, `(Tx, Env, Request): Either<String, Unit>` under
  the code `check-shape`, as `doc/origin.md` names it, since a list that names a check
  must name something. Not taken: leaving the shape to the Origin check's issue (roadmap
  row 4), which would let any fun stand there until then. That it only reads is not
  checked.
- **A gate that reads an input stands in one row of a list**: the second row to name it
  is refused. Counted for each list, since a fun may stand in more than one. Not taken:
  allowing it where the rows' inputs are one type, which the design does not have.
- **One table of roles drives the shapes** (`check/api.go`, `role`), as `doc/lists.md`
  asks, with one error code a role: `operation`, `gate`, `check-shape`, `step`. An
  ungated operation's messages now say "an ungated operation".

## Taken answering an ungated operation with `Reply` and cookies (DEV-963), not yet discussed

- **`SameSite` is an enum of `kogo.rpc`, `Strict`, `Lax` and `None`**, which
  `doc/gates.md` names and does not declare. Not taken: a `String`, which a typo would
  pass.
- **`maxAgeSeconds` of 0 or less ends the cookie (`Max-Age=0`)**, as HTTP reads it; a
  cookie with no `Max-Age`, one that ends with the browser, cannot be written. Not
  taken: Go's reading, where 0 leaves `Max-Age` out. Reopen when a cookie must last only
  the browser's session.
- **A cookie HTTP cannot carry panics** (500, and a `Tx` operation rolls back, since the
  answer is written inside its transaction). Not taken: Go's `http.SetCookie`, which
  drops it with a log line, so the browser silently goes without it. The example puts a
  token in its cookie, never a caller's text (DEV-1225).
- **A cookie a browser refuses panics too** (review of PR 89): `SameSite.None`, or a
  `__Secure-` name, without `secure`, and a `__Host-` name without `secure` or the path
  `/`. The prefixes are read in any case, as browsers read them. Not taken: only
  `http.Cookie.Valid`, which lets these through to a browser that drops them, or a
  case-sensitive prefix. `Domain` is not checked: `Cookie` has none.
- **A `Reply` anywhere else on the wire is one `wire` error** that says only an ungated
  operation's whole answer is one, gated work's answer included. Not taken: an
  `operation` error for gated work, a second rule for the same fact.
- **The server finds a `Reply` by a method of the Go type** (`answer` in
  `prelude/kogo/rpc`), so the emitter writes `rpc.Tx` and `rpc.Db` as before. Not taken:
  `rpc.TxReply` and `rpc.DbReply`, and an emitter that tells them apart.
- **`examples/25_reply.kg` is a list of its own**, served by the driver, so 22 stays as
  it was while DEV-961 and DEV-962 change the same files.

## Taken building `action fun` (DEV-962), not yet discussed

- **The kind is a word before `fun`, in either order with `external`**, since the parser
  reads modifiers in any order: `doc/work.md` writes both `action external fun` and
  `external lookup fun`. Nothing reads `lookup` yet; the printed table will. (`lookup`
  was removed on 20 Nov 2026, above.)
- **A binding that says neither kind is not refused**: nothing tells the checker which
  bindings call outside until `kogo.http` lands. Not taken: every binding on an external
  class says one, which would mark `List.map`.
- **"In a transaction" is "in a block handed a `Tx`"** (`action-in-tx`), which is
  `db.tx`'s block and any other the prelude gains. Not taken: knowing `db.tx` by name.
- **The word stays true is `idle-action`; a `::` reference, a member and a kept lambda
  are `action-kept`.** A local fun cannot be an `action fun`: a call in one is
  `unmarked-action`, whose message says to move the call into the action fun around it
  (review of PR 90), and `action fun` in a body is the parser's error. Not taken: letting
  a local fun be one, which nothing needs.
- **Printing is an action** (Greg, 19 Nov 2026, answer (a) to the Ruling on PR 90's
  question): `Console.println` and `print` stay actions, as built. Not taken: (b) printing
  is neither kind. Reopens when logging is designed, with its own handle rather than
  `Console`.
- **A `kogo test` cannot call an `action fun`**: a test is a `val`, and its block is
  handed a `Tx`. Decided as "a test calls no action" on 1 Dec 2026 (DEV-1395), below.

## Taken telling `SerializableTx` from `Tx` (DEV-965), not yet discussed

- **Only the literal `true` makes `db.tx`'s block a `SerializableTx`.**
  `db.tx(serializable = flag)` hands a `Tx`, which is true at either level. Not taken: a
  second fun, `db.serializableTx { }`, which `doc/gates.md` did not write. Reopen if a
  program wants the level from a value.
- **`SerializableTx` is the checker's alone**: core.kg declares it beside `Tx`, the
  checker makes it fit a `Tx` (an external class has no supertypes in the syntax), and
  the emitter writes it as Go's `kogo.Tx`. Not taken: a Go type of its own, which would
  need a conversion wherever one is passed as a `Tx`.
- **A plain `db.tx` is run once at READ COMMITTED, and a deadlock in it is a panic, as
  before; a `Tx` the server opens is rerun on a deadlock** (`doc/gates.md`). Spec 10.7
  now says so of `db.tx`, and a test holds each. Not taken: rerunning a plain `db.tx`.
  *Superseded 24 Nov 2026 by "A plain `db.tx` reruns on a deadlock" (DEV-1209) below.*
- **A list's check takes a `Tx`, and a `SerializableTx` there is refused**: the server
  runs it read-only at the database's default and does not rerun it (DEV-964 owns
  `Handler.check`). Not taken: accepting one, which would let it read with no lock where
  nothing reruns it.
- **The rows' constructors take the kind as a bool after the name**:
  `rpc.Tx(name, serializable, f)`, `rpc.Gated(name, serializable, ...)`,
  `rpc.Outside(name, serializable, ...)`. Not taken: a constructor for each kind, six in
  all.
- **The refusal is `needs-serializable`, at the argument**, and names the called fun,
  not the caller as `doc/gates.md`'s sample does: the checker has the call at hand. It
  offers taking a `SerializableTx` too, the change to make in a gate on a `Tx`.
- **Not done here: the printed table's `runs serializable` / `runs plain` line**, which
  waits for the printed table.

## Taken serving a list's Origin and CSRF check (DEV-964), not yet discussed

- **The check is an example, served, and no code of the prelude's.** `doc/origin.md`'s
  check and session reader are Kogo an application writes, so they are written as
  `examples/27_origin.kg` and `examples/28_session.kg` in names of their own (a shop's
  domain, an admin's origin) and served by `TestEmittedGoRuns`, one case for each row of
  "Part by part" that shows at use or never. `rpc.go` does not change: `request.header`
  and `request.cookie` already read the four things a check reads, and PR 91 built the
  rest. Not taken: `sameSite` or `tokenMatches` in `kogo.rpc`, which would put one
  application's settings, table and cookie into the prelude. Reopen: a second
  application that writes the same check.
  *Agreed with Greg 24 Nov 2026 (DEV-1198), kept as written.*
- **The prelude gains `String.endsWith` and `List.contains`**, which `sameSite` and
  `isOurOrigin` call (`origin in settings.extraAllowedOrigins`). Both were in `spec.md`
  section 12 and not yet built; `contains` compares as `==` does. 7 / 6.
- **A cookie's text is read with `Uuid.parseOrNull`, not `toUuidOrNull`.**
  `doc/origin.md` invented `toUuidOrNull` on 18 Nov 2026, before `Uuid.parse` became
  `Uuid.parseOrNull` (DEV-932) and before Kogo was held to a subset of Kotlin (DEV-957):
  Kotlin has the second and not the first. Not taken: adding `toUuidOrNull`, a second
  name for one function.
- **`liveSession`, `session` and `whoAmI` take a `SerializableTx`**, as `doc/origin.md`
  has them (the lead's Ruling on PR 92, 19 Nov 2026, once DEV-965 merged). This replaced
  the entry that had them take a `Tx` until DEV-965 landed. The list's check,
  `fromOurPage`, and `tokenMatches` stay on `Tx`: a check on a `SerializableTx` is
  refused (DEV-965, above). Not taken: merging on `Tx` with a follow-up issue, which
  left the example reading its session at READ COMMITTED meanwhile.
- **The example's cookie has one name, `SID`.** The design's `isSecure(request)` and
  the `__Host-` prefix are the application's and read nothing of the check's.

## Taken showing an operation's five kinds in one table (DEV-970), not yet discussed

- **An operation that must ask outside asks in its transaction and keeps its gate, unless
  many requests would wait at once** (Greg, 19 Nov 2026). Spec 15.1 says so under the
  table of the five kinds, which only gathers what 7.1, 15.2 and 15.3 already hold: a
  lookup is allowed anywhere, and "never inside a transaction" is no rule of Kogo's. The
  cost, a transaction and its connection held while the service answers and the question
  asked again on a rerun, is taken over a gate written by hand. Not taken: the table at the
  end of 15.3, which says 15.1's rows twice; trimming 15.3's bullets to remove the overlap
  with the table's Transactions column, which rewords what the spec promises in a docs
  change. Reopen on a measured wait that is felt on an operation asked rarely.
- **The table's first bullet stays**: it names what serves a row (a worker, in
  `doc/work.md`) without the word, since the spec has no workers yet. Not taken: leaving it
  to the change that brings workers into the spec, which would drop the shape that most
  changes outside should take from the one place that says which shape to pick. Reopen:
  workers come into the spec.
- **The ungated line with one transaction says "taking a `SerializableTx` or a `Tx`"**, where
  the issue said "taking a `Tx`": 15.2 and 15.3 on `main` (DEV-965) allow either. Not
  taken: "taking a `Tx`", which reads as refusing a `SerializableTx` that 15.2 allows.
- **The last line's first cell adds "or asks outside with no transaction open"** (the
  lead's Ruling on PR 94, 19 Nov 2026; Greg is told), so that "take the first that does
  the job" lands a search box on the line the second bullet sends it to. Not taken:
  leaving that case to the bullet alone.
- **15.3's `completeLogin` is an `action fun`**: it calls `redeemCode`, which changes
  something at another service, so written as `fun` it was `unmarked-action` by 7.1 (the
  lead's Ruling on PR 94). Not taken: a docs issue of its own for one word.

## Taken holding a proof's rules (DEV-976), not yet discussed

- **A marked property is built here** (spec 11): a marker on a data class's property was a
  syntax error, and an interface's marked `val` was read and not held. Both are now
  marked, and read only in a file that opts in, by name or by destructuring. The proof
  rules rest on it. Not taken: a proof's transaction known by its name, `tx`.
- **A data class's property is marked `@property:M`** (the Review and Ruling on PR 98, 19
  Nov 2026), and a bare `@M` before its `val` is refused with that to write: kotlinc 2.4.21
  refuses the bare form ("opt-in requirement marker annotation cannot be used on
  parameter") and takes `@property:M` with the meaning wanted, so by principle 3 Kogo
  writes Kotlin's. It is the one target there is. An interface's `@M val` is Kotlin's
  as it stands. Not taken: the bare form as a deviation listed in `kotlin/deviations`.
- **An override of a marked member needs the file's opt-in** (the same Review, Fix 2), a
  `val` or a `fun` of an interface, as kotlinc has it: without it a file that does not opt
  in made a data class of an interface proof from any `Tx`. Not taken: making the
  override carry the marker too, which the read through the interface already holds.
- **A `_` in a destructuring takes no transaction out of a proof, and still needs the
  opt-in of the property in its place.** The Review's Fix 5 skipped both; kotlinc 2.4.21
  refuses `val (id, _) = held` in a file that does not opt in to the marker of the second
  property, so skipping the opt-in would accept what Kotlin refuses. Not taken: the
  Review's whole Fix. Reopen: a later kotlinc accepts it.

## Taken building `kogo.http` (DEV-978), not yet discussed

- **A call that gives no answer gives an `HttpFailure`, `ask` and `perform` alike**
  (Greg, 20 Nov 2026; Ruling on PR 97): `NotSent(why)`, `Unknown(why)`, `Refused(status:
  Int, body: Json?)` and `Unreadable(why)`, by how far the one call got. The failure is
  the handle's, not the kind's: the kind decides which call takes an endpoint, where it
  may be made and whether it may be sent twice, and a network fails one way for both.
  What the kind changes is what a caller makes of `Unknown`, and the caller knows which
  call it made. It replaces `HttpError` (`Refused` or `Failed`), which the run that built
  this gave `ask`, and `SendFailure`, named when `perform` was still written `send`. Not
  taken: the two types as built, renamed to pair (`LookupFailure`, `ActionFailure`), under
  which a client of both kinds writes each helper twice; two that share `Refused` as a
  top-level class.
  - **One rule sorts an answer, whichever call made it**: no connection is `NotSent`; a
    4xx is `Refused`, the body `null` when it is not a JSON object; a 2xx that is not a
    JSON object is `Unreadable`; a 3xx, a 5xx, no answer, and an answer that broke off or
    is past the limit whatever its status, is `Unknown`.
  - **`Unreadable` is its own case**: the service said yes and the answer cannot be read.
    A client raises it for an answer that lacks what the service always sends, in a lookup
    and an action alike, and an `act` that sorts a failure faces it as a branch of its own.
    Not taken: three cases with the client borrowing `Unknown`, which says "may have been
    done" of a call that was answered; a panic, since what the runner makes of a panic in
    `act` is not written.
    - **Its messages say "has no readable X"** (DEV-1388, from DEV-1383's B2, Greg,
      1 Dec 2026): a `Json` read is `null` for an absent key, JSON's `null` and a value of
      another type alike, so "has no X" sends an op looking for a missing key that is
      there as a string. Not taken: a reader that tells the three apart, which no read
      has needed; a line in the log for a read of the wrong type, for DEV-1141's sitting.
  - **An `HttpFailure` is one call's.** A function that makes more than one call gives
    what the whole came to, in a type of its own, as an `Act` is: passed on from two
    calls, a failure no longer says which call it was, and a lookup that cannot connect
    after an action was done would read as `NotSent`. Spec 12 says so and nothing checks
    it. Not taken: a check that a function giving an `HttpFailure` makes one call (a
    guess of 15 / 15), left to the runner's build.
  - **An endpoint's kind is its author's word** (spec 12). Not taken: refusing a `lookup`
    by `PUT`, `PATCH` or `DELETE`, which cannot refuse `POST`, the method that charges.
- **Mail does not share HTTP's failure**, which reverses 17 Nov 2026's `Smtp.send` giving
  a `SendFailure` kept with the runner's package (Greg, 20 Nov 2026): "Absolutely a: SMTP
  failures have their own disticnt shape from HTTP failures and it's silly to conflate
  them. These are implementation level types: if we need consistency in higher level
  code, someone can make a type or use and existing domain level type." The runner reads
  an `Act`, which the application makes, and never a transport's failure, so nothing
  holds both. `doc/work.md` shows mail's as `SmtpFailure`, with a `Refused(code, reply)`;
  its name and cases are settled when `kogo.mail` is built. Not taken: one shared type in
  a package of neither transport, whose `Refused` could not hold a `Json?`.
- **A send has left once it has a connection**, so `NotSent` is a failure to make the
  request or to connect, and everything later is `Unknown`. Not taken: once its headers
  are written, which calls a write that failed half-way not sent.
- **`perform` is kept from a second send by a body Go cannot make again**
  (`Request.GetBody` nil), which is what Go's transport asks before it repeats a request,
  a `GET` or one under an `Idempotency-Key` included. An empty `POST`, `PUT` or `PATCH`
  under no key is left alone: Go does not repeat one, and a body of unknown length is
  sent chunked. Not taken: a new connection for every action, a handshake each time. **`ask` may be sent again whatever its method**:
  it carries Go's own mark (an empty `Idempotency-Key`, which is not sent on the wire), so
  the rule is the kind's and not the method's. Not taken: Go's default, under which a
  lookup by `POST` is not sent again and one by `GET` is.
- **HTTP/1.1 only.** The rule for a second send was read in that protocol's transport;
  HTTP/2 has rules of its own for a stream the server refused. Reopen when a service
  needs HTTP/2.
- **No proxy can be stated.** The design's row is "no proxy unless `main` states one",
  and no application has one to state: `Service` has no such field until one does.
- **An answer past the limit is a failure whatever its status**, a 4xx included: it is
  not read, so its status is not trusted either. Not taken: `Refused` with a `null` body.
- **`Json.long` reads digits only**: `1.0` and `1e3` are `null`, though each is a whole
  number, and `double` reads them. Not taken: exact arithmetic on the exponent, which a
  hostile answer can make as large as it likes. Reopen when a service on the roadmap
  writes a whole number another way (Ruling on PR 97).
- **A 2xx answer with no body is an object with no keys**, since a service may answer an
  action with nothing; a 2xx body that is not a JSON object is `Unreadable`. Not taken:
  `Json?` as the answer.
- **An id that is empty, `.` or `..` panics, and so does a method that is not one of
  five, a path that does not begin with `/`, and a written part of a path that holds
  what a path escapes** (a `?`, a space, a `%`, a non-ASCII byte: each piece between
  `/` must be its own `url.PathEscape`). Go sends the path as written only when it is
  a valid escaping; when it is not, it escapes the unescaped path again, and an id's
  `%2F` has by then become a `/`, so an id from a browser could name another endpoint
  (Review of PR 97, Fix 1). Not taken: escaping the written parts for the author, which
  sends a path the declaration does not show. The Scope names two panics, for the
  text around an id. `..` from a browser is escaped to itself and names the path above:
  the same hole the escaping closes. An endpoint is made where the program starts or
  from an id, so a wrong one is found at once. Since DEV-1225 the id is no panic but
  `NotSent` from `ask` and `perform`: see that section.
- **A header is set once**: `withHeader` panics on one that an earlier `withHeader` set,
  as on one of `main`'s. Not taken: the later value wins.
- **A form's and a query's fields keep the order written**, and `main`'s query fields go
  first, by name. A `Json` field in a form is its text.
- **`Service.Timeout` is required, as `MaxAnswer` is** (Ruling on PR 97, the lead, 19 Nov
  2026), until the one deadline of `doc/work.md`, "Time limits", is built: `New` gives
  an error without it, as it does without `MaxAnswer`, and `doc/main.md`'s three handles
  each state a placeholder. Not taken: optional, where a silent service holds a
  goroutine and, in a transaction, a connection, for ever. Reopen when the deadline is
  carried.
- **A refused body is logged up to 4 KiB**, cut with a mark that says it was cut and how
  long it was (Ruling on PR 97, the lead, 19 Nov 2026; it narrows the "status and body"
  of Q9 above), at `Warn`, with the method, the path and the status. Not taken: whole,
  which puts up to `MaxAnswer` of a service's echo of personal data in one log line; a
  choice for each handle, which no application has asked for. Since DEV-1225 no body is
  logged, only its length: see that section. The query is not logged, nor any header: a
  credential may be in either. A 4xx is logged as `kogo.http: refused` and a 3xx as
  `kogo.http: redirect not followed` (the lead's Ruling on PR 97, 20 Nov 2026; both
  became `kogo.http: failed` with DEV-1050, below), since
  `Refused` is a 4xx and nothing else and a 3xx is `Unknown`. Not taken: `refused` for
  both, the words of Q9, which say of a `302` what its value does not. Each is logged
  before the answer is judged whole, so a refusal past the limit or broken off is
  logged with what was read, and the cut mark's length counts what was read.
- **A 3xx is `Unknown`, to `ask` and to `perform`**, which reverses 17 Nov 2026's "a 3xx
  is reported with its status, as a 4xx is" (Greg, 20 Nov 2026; Ruling on PR 97).
  `Refused` is a 4xx and nothing else. A `303` after a `POST` says the service acted, and
  `doc/charge.md` reads `Refused` as nothing done; one rule sorts both calls; and no
  client can follow a redirect, since an answer's headers are not exposed. It is still
  logged with its status and body. "No redirect is followed" stands. Not taken: as first
  built here, `Refused` for `ask` and `Unknown` for `perform`; `Refused` for both.
- **Three more of Go's defaults are off** (Review of PR 97, Fix 2): no `Accept-Encoding`
  is sent, so an answer is never unpacked on the way to the limit; no `User-Agent`
  unless `main` states one among the headers; and an answer's headers are held to
  `MaxAnswer`, on their own count and not in one sum with the body, where Go reads 10
  MiB. Not taken: one count over headers and body, which needs a reader of our own
  under Go's; a floor for small limits, one more figure nobody stated. A handle whose
  `MaxAnswer` is under a service's few hundred bytes of headers fails every call.
- **`Http` has no `String`, a `DELETE` is not marked against a second send (Go repeats
  none), and the transport copies no timeouts of Go's default one** (Ruling on PR 97,
  13): a kept connection now idles until the service closes it, and a TLS handshake
  is bounded by the handle's `Timeout` alone.
- **`Json` is its text**, read again at each call, so `raw()` is untouched and a value
  of it prints as its text, and compares by it since DEV-1205. Not taken: a parsed
  tree, which is faster on an answer read many times and loses the text.
- **Section 13's sample binding is `Http.ask` and `perform`**, in place of an invented
  `Http.get` in a Go package `httpx`, which the real `Http` would contradict. The sample
  no longer shows `@go`; its bullet stays.
- **A binding that says nothing is not refused** (DEV-962's entry; since 20 Nov 2026 a
  binding says `action` or nothing, above): nothing marks which bindings call outside,
  and nothing checks that one that says nothing is right to.
- **A DELETE with no fields sends no body and no `Content-Type`** (the lead, 20 Nov
  2026; DEV-1010), as FusionAuth's Java client and most clients send one, and a service
  may refuse a body on a DELETE. A POST, PUT or PATCH with no fields still sends `{}` or
  the empty form, since an empty object is what such a call expects. Not taken: no body
  for every method with no fields. Reopen when a service refuses `{}` on an empty POST,
  PUT or PATCH, or a port's Kotlin sends one with no body.

## Taken building what `main` needs (DEV-986), not yet discussed

The three entries of 18 Nov 2026 are built as they say. What they left open:

- **The session's four Go names are kept**: `rpc.NewCalls`, `rpc.Calls`,
  `rpc.ReadSettings`, and a step's type as `Class_needsProperty`. The chain starts at
  `Class_()`, a name no declaration can have, since the naming rule ends no name in `_`;
  a step's type and an operation's `_op` value go through the naming rule, so a clash
  with a nested type or an enum's constant is a `go-name` error, not Go that fails to
  build. Not taken: `rpc.NewRoutes` or `rpc.Unmounted` for `Calls`, which say no more.
- **An `_op` value names its operation and carries its types**:
  `rpc.NewOp[Env, I, A]("logout")`, which `rpc.Call` looks up in the list of its `Calls`.
  Where two lists of a package hold one name, each is spelled with its list,
  `Routes_Logout_op`. `A` is what the fun answers, a `Reply<A>` whole, so that a route
  has the cookies. It is written for the operations of a list that names no check, and
  for no other (the lead's ruling on the review, 20 Nov 2026; Greg is told, since it
  narrows "a typed value for each operation" of 18 Nov): a checked list's operation
  has no caller but a browser, its value let hand-written Go run it with its check
  skipped, and without the value a route that names one is a compile error where it
  was a 404 at run time. Not taken: a value for each operation, as first built. Nor an
  `Op` that holds the row's functions, which would need the four row constructors to
  return a second type; the types are the checker's either way.
- **`rpc.Calls` and `rpc.Handler` share an unexported server** (`Handler` is
  `struct{ *server }`, `Calls` is `struct{ *server; _ struct{} }`): one `run` serves a
  browser's call and `rpc.Call`, so the id, the `served` line, the limit and the reruns
  cannot drift apart, and `Limit` is promoted to both. `Calls` is a type of its own and
  not a named `Handler` because a named `Handler` has a `Handler`'s underlying type:
  `(*rpc.Handler[Env])(calls)` would then compile outside `rpc` and mount an unchecked
  list for a browser with no check at all (the review of PR 101 did, and was answered
  200). The blank field makes the two types' structs differ, so Go refuses the
  conversion; `TestHandWrittenMain` holds it. The `served` line is now logged before
  the answer is written, not after. Not taken: a second struct that copies the
  handler's; a named `Handler`, as first built.
- **`rpc.Call`'s error** is an `rpc.Refused` with the refusal's words, or the status and
  text a browser would get: `400 op: input.kind is not one of ...` for an enum that is
  no entry, `404` for an operation not of the list, `500 request <id>` for a panic,
  which is logged as a browser's is, and `503 request <id>` past the limit. Not taken:
  one plain error, where a route could not tell a refusal from a bug; a panic passed
  on to the route, which would then lack the `served` line.
- **The settings' reader is `rpc.ReadSettings[S](settings []byte, report io.Writer)
  (S, error)`, in `prelude/kogo/rpc`**, since the strict reader is that package's and
  unexported; the spec states it in 15.4, as one more thing read as an input is. A
  nested class reports and ignores its unknown keys too. An enum, a class of the
  prelude and a type that crosses no wire are each refused before the file is read,
  by the property's name; a prelude class is told by its Go package. Not taken: a
  package of its own, which would export the reader for one caller. Reopens with the
  first setting that is an enum or a prelude class.
- **A chain is written for a generic data class too**, with its type parameters, and
  for none of the prelude's, whose Go is hand-written. A `data object` has no chain.
- **The clock does not go to the handler here**: none of the three reads it.

## Taken building `ByteArray` and `kogo.mail` (DEV-988), not yet discussed

- **A data class the prelude declares is written in Go by hand, as the emitter would write
  it**: `Address`, `Attachment` and `Mail` in `prelude/kogo/mail`, as `HttpFailure` already is
  in `prelude/kogo/http`. The emitter needed no change: it names a prelude type by its
  package and writes a constructor call as a struct literal. What holds the two together is
  the Go compiler, on any program that makes one (`examples/30_mail.kg`, in
  `TestEmittedGoRuns`): a property renamed on one side alone does not build. Not taken:
  emitting the prelude's data classes into a generated file beside the hand-written Go (a
  build step and a file to keep fresh, about 40 code lines); a binding that takes the
  properties as arguments, which changes what a Kogo program writes. An application's own
  extension needs more, which is open (`doc/work.md`, "Open"): its Go is not in this module,
  so either its author writes the struct by the same rule, which then has to be stated in
  the spec with the tag and the name of each property, or the emitter writes the binding
  file's data classes into the Go package it names. Reopen when extensions are built.
- **`Mail` has `date: Instant`, after `messageId`** (Greg, 20 Nov 2026: a resend carries the
  same date, as the application's Kotlin does by building the whole message when it queues
  it). A message needs a `Date`
  header and `eml` reads no clock. Not taken: the sender adds the date when it sends, so
  the stored bytes have none: then what is sent is not what is stored, and a replay sends
  another date under the same Message-ID.
- **`text` and `html` are quoted-printable, by our own writer; attachments are base64**
  (Ruling on PR 103, the lead, 20 Nov 2026; this replaces every body in base64). A stored
  message reads with `convert_from(eml, 'UTF8')`, is nearer what the Kotlin's library
  writes, and a text part is not sent as base64, which filters mark. The boundaries are
  `=_kogo-mixed` and `=_kogo-alternative`, which neither encoding can write. Not taken:
  every body in base64; Go's `mime/quotedprintable`, whose line breaks could move with a
  release. A soft break comes before any character that would take a line past 75, so a
  line of 76 is broken one short of where it need be: one rule, stated, over the best fit.
- **`Bcc` is written into the bytes.** `Smtp.send(eml)` is given the bytes alone, so they
  must say who gets the message. The sender, when it is built, reads the recipients from
  `To`, `Cc` and `Bcc` and leaves the `Bcc` header out of what it sends. Not taken: no
  `Bcc` header, which loses those recipients; a second column for the envelope, which
  changes the row a port stores.
- **`messageId` is written between `<` and `>` as given**: the application writes the whole
  id, its `@` and domain included. Not taken: Kogo adding a domain, which it does not know.
  A port whose Kotlin gives an id with no `@` has to say what its library wrote.
- **A header's non-ASCII words are B-encoded, never Q**, 39 bytes a word so that one fits
  after `Reply-To: `. An ASCII name or subject is folded at spaces and not encoded (Ruling
  on PR 103), unless it holds `=?`, which a reader decodes even inside quotes, or a run of
  over 60 characters with no space, which no fold fits: then it is encoded words. A header
  is never folded before its first word. Not taken: Q-encoding as `net/mail` writes it.
- **A control character in a name or subject is written as a space**, CR and LF
  included, so that no reader gives one back to put in a header of its own. Not taken:
  refusing it, which a person could then cause.
- **An attachment's name not quoted fits is RFC 2231's pieces**, 60 characters each, a
  line each, so no line passes 998. Not taken: encoded words in `filename=`, which RFC 2047
  forbids though many write it.
- **The address rule is stated as a regex in spec 12 and is a panic in `eml`** (Ruling,
  Question 14 (a)): an ASCII addr-spec of atext and dots, one `@`, at most 254, for every
  `Address.address` and for `messageId`. The application checks a typed address against
  it at its form. Not taken: `eml` giving an `Either`, which every caller unwraps for a
  failure its own check has ruled out. A `mimeType` is printable ASCII, a parameter
  included. Non-ASCII addresses stay refused until a customer has one.
- **`ByteArray`'s `==` is refused by its own code, `bytes-equality`**, through the walk that
  finds a function (`function-equality`), since what to change differs. Where the checker
  cannot see one, behind a type parameter or in `contains`, `in` or a `Set`, `rt.Equal`
  panics on reaching it, as on a function (Review 1 on PR 103: the bytes answered `true`
  where Kotlin answers `false`). Not taken: comparing the bytes there. Since DEV-1225
  `rt.Equal` compares it by identity instead of panicking: see that section.
- **A `ByteArray` in a template is refused, `bytes-text`**, since Kotlin writes its
  identity; inside a data class's text it is Kotlin's signed bytes, `[97, 0, -1]`, checked
  against kotlinc 2.4.21 by hand. Not taken: a form in `kotlin/`, which cannot make a
  `ByteArray` in Kogo's shared text.
- **The prelude's hand-written Go is held to its `.kg` by `prelude`'s `TestHandWritten`**,
  which compares each data class's properties with its struct's fields and tags in order.
  It compares no types: a program that uses a property holds those, through the Go
  compiler.
- **`kotlin/` gains nothing.** Its checks are that shared text means the same and that
  kotlinc refuses each deviation. `a == b` on a `ByteArray` is valid Kotlin that Kogo
  refuses, as `==` on a function is, and neither has a form there.

## Spec gaps found by the leakage ports, unresolved

- Outbound calls are handles (above), but their timeouts and retries, and workers, have no
  design. (An application's own binding files stood here until 17 Nov 2026: `doc/work.md` has them,
  as extensions.)
- Operations (spec 15) leave out, on purpose: Origin and CSRF checks; a limit on the
  reruns of a `db.tx` written in a `Db` operation.
- **A gate is held to reading (DEV-977, 19 Nov 2026).**
  - **The read-only savepoint goes round a gate on a `SerializableTx` alone.** `doc/gates.md`,
    "What a gate on a `Tx` loses": Postgres's read-only mode refuses a lock with a write,
    and a gate on a `Tx` may lock, so `gate-writes` alone holds it. Not taken: the savepoint
    round every gate, as the issue's "every constructor" could be read, which refuses the
    lock the design allows.
  - **A lock is told from an update by the tree**: Postgres asks update's privilege of a
    table whose rows are locked and names no updated column. Not taken: reading the
    statement's `rowMarks`, which says the same through each query's own range table.
  - **`gate-writes` names the gate**, after the design's words: "(the gate g reaches it;
    spec.md 15.3)", since the statement may be several calls from the gate, and a lock's
    says "a gate on a SerializableTx only reads". A statement is refused once, for the
    first gate that reaches it. Not taken: the design's sample to the letter.
  - **`rpc_test.go`'s gate no longer inserts**, since Postgres now refuses it, so the rows
    that showed which gate's transaction commits are gone. The gate records its
    transaction's id (`pg_current_xact_id`, which read-only mode allows) and the test reads
    `pg_xact_status`. Not taken: a kept setting or a released lock, neither of which tells
    a commit from a rollback.
  - **A gate on a `Tx` is held by `gate-writes` alone** (Ruling on PR 96, the lead). It
    leaves a write inside a database function, and `nextval`, called from a `Tx` gate. Not
    taken now: reading `sum(n_tup_ins + n_tup_upd + n_tup_del)` of
    `pg_stat_xact_all_tables` before and after a `Tx` gate and panicking if it grew (about
    8 code / 4 test lines; on 18.7 it stayed put across a row lock, grew across a function
    that writes, inside a released savepoint too, did not see `nextval`, and took 0.6 ms a
    read; it needs `track_counts`, on by default), which costs two queries on every run of
    a gate no port has, as cusoon2's requests take no locks and its gates are on a
    `SerializableTx`; roles or triggers, which are the application's schema. Reopen, and
    take the read, when a port has a gate on a `Tx` that calls a database function.
    *Agreed with Greg 24 Nov 2026 (DEV-1198), kept as written.*
  - **A utility statement a gate reaches is refused**, by Postgres's own tag for it
    (`commandType` 6, its `utilityStmt`): its tree lists no table, so `truncate` and `lock
    table` passed, and read-only mode allows `lock table`. Nothing is lost: a gate binds a
    setting with `set_config`. Not taken: leaving it as a named gap.
  - **Gaps named, not closed**: a call through a value of an interface's type is not
    followed to the overrides (the reach walk follows a data class's or object's alone);
    an advisory lock and a write to a temporary table pass both halves. Not taken:
    following every override of an interface's fun from a gate (about 6 code / 3 test
    lines), which refuses a gate when any one implementation writes; refusing the
    advisory-lock functions by name, which re-reads what Postgres allows. Reopen when a
    port's gate calls through an interface or takes an advisory lock.
  - Reopen if a port's gate must write, which the design gives to an ungated operation.

- **The logins' names (DEV-990, 20 Nov 2026).** `error`, `List.none`,
  `Duration.ofDays` (spec 12, not yet built) and, approved by the lead on
  20 Nov 2026 as Kotlin's, `ifBlank`, `substringAfter`, `String.take`,
  `trimEnd`, `Duration.between` and `Duration.seconds`. The dates are the
  day where Greg and the lead work, ahead of a run's clock in UTC. None
  needs a refusal: `mise run kotlin` agrees on every edge. `String.take`
  counts UTF-16 units, as `substring` does, and across half a surrogate
  pair leaves U+FFFD where Kotlin's leaves the half, as spec 3 says
  (`"😀a".take(1)`); the comparison agrees there only because Kotlin's
  output writes the half as U+FFFD. Not taken: a code-point `take`,
  which is not Kotlin's.
  - **A type argument settled as `Nothing` is emitted when the call never
    returns and takes nothing that holds a function**: its result, with
    the arguments put in, is `Nothing`, and no parameter's type is a
    function, or a declared generic type other than `Either` (taken to
    possibly hold one). Such a call gives out no value whose Go type holds
    `rt.Nothing`, so nothing is later widened for free to a type it is not
    (`instantiate`, `emit/types.go`). It is `orThrow(what, left)`. Not
    taken: emitting every `Nothing` argument, which lets a sealed value
    built with `Nothing` fail a later `is` test; using the argument's
    own Go type in place of `Nothing`, which needs the checker's
    unnarrowed type at each call. Reopen when a port passes `Nothing` to
    a call that returns a value.

## Constructs against kotlinc (DEV-1019), 20 Nov 2026

- **`also` is added to the prelude**, `external fun <T> T.also(block:
  (T) -> Unit): T`: spec 6 names `let`, `also` and `takeIf` as the
  scope functions, and the prelude had only two, so the `scope` case
  could not be written. Not taken: leaving `also` out of the case and
  naming the gap for later; the spec already says what it is, and the
  case now holds it to Kotlin. Reopen if `also` is to leave the spec.
- **The constructs' cases are helpers called with the inputs, not one
  `when` per construct inline**: a loop, a jump or a local `fun` needs
  a body, so each case calls a top-level helper in
  `kotlin/builtins/constructs.kg` once or twice with inputs, or a value
  derived from them (`n % 5`), that reach its branches. Not taken:
  fixed inputs per case, which the edges and random cases would not
  vary.

## The guide (DEV-1036), 21 Nov 2026

- **"Guide DEV-NNN" is said in the repository the design is about**
  (the lead, 21 Nov 2026), as the draft and the Workflow line have it:
  a guide checks the design against that repository's code and commits
  the short document to its PR's branch. Not taken: always in
  `~/Dev/kogo`, as the lead and the clerk are.
- **The lead's form for a choice is the guide's**: a piece of code,
  the likely mistake, what catches it and one proposal, with lettered
  options kept for two answers that are truly close. A guide's last
  comment reaches the lead by the board's row for a comment that is no
  step's, on an issue In Review; in any other state Greg, who ends the
  sitting, brings it to his next "Lead". No row or word is added for
  it. Not taken: keeping the lead's lettered options as its default.

## A row has no step (DEV-1039), 21 Nov 2026

- **The `after` form of a row leaves the language** (Greg, 21 Nov
  2026, ruling on the gate design in DEV-1035): `op gatedBy gate
  after step` goes from spec 15.1, 15.2, 15.3 and 15.5, the parser,
  the checker's rules for a step, the emitter and `rpc.Gated`, which
  loses its step. None of the 94 rows cusoon2's survey counted uses
  it, and it has no place for an undo. The one operation that acts
  outside and then writes is `ungated` on a `Db` and calls its gate
  in each of its own transactions. `action fun` work, proofs and
  `outside-passes-proof` stay; that rule's cases written on a step
  are written on work that runs outside. Not taken: keeping the form
  unused. Reopen with a port of an operation that acts outside and
  then writes, which cannot be written `ungated` on a `Db`.
- **A row with a word after its gate or `ungated` is refused by the
  parser, saying what a row is**, `after` among them and with no
  message of its own (the issue's Scope). Before, such a word fell
  to the list's "expected , or a new line between a list's entries",
  which does not say what a row is; that message stays for a tests
  list. Not taken: leaving the list's message, which the Scope asked
  to say what a row is.
- **`examples/24_gates.kg` keeps `sendInvoice` as a plain gated row**
  and loses `tellPrinter`, which no row names now and which takes a
  proof, so `action-proof` would refuse it. The end-to-end run loses
  "refused by the step" and calls the row's success "sent". Not
  taken: keeping `tellPrinter` as a called helper, which is the next
  issue's rewrite of the example.

## Where a port leaves the Kotlin (DEV-1041), 21 Nov 2026

- **What `kogo/run.sh` can see goes Kotlin first; what it cannot is
  written from the design** (Greg, 21 Nov 2026), in `doc/roadmap.md`'s
  "How it moves" and `doc/porting.md`. An answer, a row, or what
  Postgres is asked or holds changes in the Kotlin first, under its
  tests, and the port matches it. The form (the list's rows, a gate,
  `call.kg`, a step's signature, where a mark sits) is written in the
  port from cusoon2's `doc/plans/gates.md`, and the file that departs
  names it in one line; the Kotlin keeps its form until it is deleted.
  Not taken: every change Kotlin first and then translated, which costs
  a Kotlin rewrite for a form the Kotlin has nothing like. Reopen when
  a port whose form has left the Kotlin's meets a Kotlin-first change
  that no longer translates.
- **The roadmap's ops table marks each piece built, with its PR**
  (the issue's Scope), in place of the rule that no table has a column
  for state. Rows 13 to 18 become 13a to 13i, so 19 and 20 keep their
  numbers. The two Open items DEV-972 and DEV-975 went, both merged
  (cusoon2 PR 1536, 1537), and "Settled" says so. Not taken:
  renumbering the rows.

## A gate's answer holds its transaction (DEV-1040), 21 Nov 2026

- **A proof leaves the language** (Greg, 21 Nov 2026, ruling on the
  gate design in DEV-1035): no data class is known as a proof by a
  marked transaction, and `gate-proof`, `proof-tx-escapes` and
  `outside-passes-proof` go, with spec 15.7 as it stood. A gate's
  answer holds its transaction in a plain property, which is kept in
  a name, destructured and passed on. This overrides DEV-1029 (20
  Nov 2026), which took out the rule that a statement binds
  something of its proof and kept the rules on a proof's
  transaction. They refused a stand-in, a transaction kept in a
  name, and not the mistake, a
  transaction used after it ended; and cusoon2's ops port could not
  be written under them, its gate answering a call with a plain
  transaction. `doc/design.md`, principle 1, gains Greg's clause.
  Reopen with a mistake the two refusals below let through and a rule
  that refuses that mistake itself.
- **Two refusals take their place, with one meaning of "holds a
  transaction"** (the issue's Scope): `action-gate`, a row whose work
  is an `action fun` names a gate whose answer holds none, and
  `tx-escapes`, a `db.tx` block answers nothing that holds one. The
  codes are this issue's. The meaning is the type's alone: a `Tx` or
  a `SerializableTx`, or one in a property or a type argument at any
  depth. It reads a sealed interface's variants and a function's
  result too, as `gate-proof` did, which the Scope did not name. Not
  taken: properties and type arguments alone, which `data class
  Clerk(val f: () -> Tx)` would pass.
- **Not held: a transaction that leaves a block another way than in
  its answer's type.** A lambda that closes over one, answered as a
  `() -> Int`, passes, and so does one assigned to a `var` declared
  outside the block. Spec 15.7 says so. Not taken: following a
  transaction through lambdas and assignments, a walk of where each
  value goes that the ruling just took out.
  *Agreed with Greg 24 Nov 2026 (DEV-1198), kept as written.*
  *Changed 1 Dec 2026 (DEV-1404): a block assigns no `var` declared
  outside it, a transaction or any other (`var-in-tx`); the lambda
  that closes over one stays not held.*
- **`action-proof` goes, and `action-tx` is not widened.** The rule
  said an `action fun` takes a proof only as a row's gated work;
  there is no proof to name. An `action fun` may declare a parameter
  whose type holds a transaction, and no value reaches it: a row's
  gate is refused by `action-gate`, a `db.tx` block answers none, and
  an action is not called in a block that holds a `Tx`. Not taken:
  `action-tx` refusing any parameter that holds a transaction, about
  5 / 5, which refuses a type and not a use. Reopen if such a value
  is found to reach an `action fun`.
- **A gate still answers no bare `Tx`, `Db` or `Request`** (`gate`,
  reworded): the design's work is never handed the request or a bare
  transaction. Not taken: a gate that answers the `Tx` itself, which
  a call with one property already is.
- **`action-gate` is said on each row, at the gate's name**, where
  `gate-proof` was said once for a gate: the same gate is right for
  one row and wrong for another, by what the work is. `tx-escapes` is
  said at `tx` of `db.tx`, and cites spec 10.7, which gains the rule
  beside what a block is; 7 and 7.1 lose their sentences on a proof.
- **`check.Op.Proof` is `check.Op.Given`**, what the gate answers and
  the work takes. Nothing outside the checker's tests read it.
- **`examples/24_gates.kg` is the design's shape in one file**: a
  call made by private constructors, a step, a held value with a
  marked constructor, model functions that take the transaction and
  the held value, and `mayPrint`, which answers facts for the row
  whose work is an `action fun`. An example is one file, so its
  `private` and its marker hold nothing apart, and its comments name
  the file each part would be in. Its gate takes a `SerializableTx`,
  as the design's does. Not taken: an example of several files, which
  no example is.
- **A gate that reads its operation's input stays in the language**,
  and leaves the example: the design's gates read none, and its list
  of what changes in Kogo does not take the form out. Whether it goes
  is the lead's.
- **`doc/gates.md` is the design alone.** Left out with the proof:
  "The gate binds the tenant", whose check was to rest on a proof and
  is open in DEV-945, and the printed table's `(tenant-wide)` mark,
  which was read from which proof's transaction a statement ran on.
  cusoon2's own lists, the marks' functions and what its storefront's
  port starts from, stay in cusoon2's `doc/plans/gates.md`. The other
  documents that speak of proofs (`doc/charge.md`, `doc/lists.md`,
  `doc/lists-assessment.md`, `doc/remains.md`, `doc/work.md`) are
  dated designs and are not rewritten here; `doc/roadmap.md` is
  DEV-1041's.

## `Json.strings`, four string names, every failed call logged (DEV-1050), 21 Nov 2026

From Greg's rulings of 21 Nov 2026 on DEV-1049; these are the calls they left open.

- **A 5xx's body is not logged** (since DEV-1225 no body is, only its length); a 3xx's
  and a 4xx's were, their first 4 KiB, until then. A 4xx's body is logged for what support
  reads in it, a decline's code and request id (Q9); a 5xx's is the service's own trouble, often an error page, which no client acts
  on and which may echo what was sent. Nor is the body of a 2xx that is `Unreadable`,
  which may be a whole answer of personal data. Not taken: a 5xx's body logged as a
  4xx's is, more of what `doc/work.md`'s Open asks whether it is safe to log, for no
  reader. Reopen when support needs something only a 5xx's body says.
- **One message, `kogo.http: failed`, for every failed call**, with `method`, `path`,
  `status` where an answer came, `why`, and `body` for a 3xx or a 4xx. It replaces PR
  97's `kogo.http: refused` and `kogo.http: redirect not followed`: one word true of
  every failure is counted with one search, and `status` tells a 3xx from a 4xx. Not
  taken: the two kept and a third added for the rest. The line is written once the
  call has ended, so a 4xx past the limit or broken off is logged with its status, its
  `why` and what was read of its body.
- **`split` takes one `String` delimiter**, as spec 12 now writes it, `split(delimiter)`.
  Not taken: Kotlin's whole signature, with `vararg`, `ignoreCase`, `limit` and a `Char`
  delimiter, which no port needs yet. `padStart(length, padChar = ' ')` is Kotlin's
  one form on a `String`.
- **The check against Kotlin pads to `n % 9`**: an input is `Int.MAX_VALUE`, which
  neither side can build. A negative length is among the cases, and panics alike.
- **`doc/work.md`'s Open loses its whole bullet on errors a service puts in its body**:
  past the question spec 12 now settles, it said only that each client reads its own.
  The sketch of `timeZone` above it still raises `Unreadable` for a status that is not
  `OK`, which spec 12 now rules out; it is left for the Google client's port, whose
  failure type it needs.
- **Rows 13i to 13k are new in `doc/roadmap.md`**, and the six job operations become
  13l, as rows 13 to 18 became 13a to 13i (DEV-1041). Row 6a is marked built, PR 119.

## A body's limit and a header that is not text (DEV-1056), 21 Nov 2026

From Greg's rulings of 21 Nov 2026 on DEV-1053, and the calls they left open.

- **`MaxBody` is a field of the Handler, beside `Limit`: 64 KiB unless `main` sets it
  where it mounts a list.** A body is built whole into a tree before its type is
  checked, so one request can take up to 35 times its body in memory before it is
  refused; a limit each `main` had to remember left a list open when one forgot it. One
  limit for a mounted list. Not taken: a line in the table, which would be syntax; a
  constant, which no list could raise; a limit for each operation, which no list needs
  yet. `doc/main.md`'s `http.MaxBytesHandler` stays, for the routes `main` reads in Go.
  The field is the Handler's, not the server's that `Calls` shares, since `Call` reads
  no body.
- **A body past it is `413 <name>: the input is past <N> bytes`**: `readBody` lets
  `http.MaxBytesError` through, from the value and from the read after it. Not taken:
  the reader's `400 ... is not JSON`, which tells the caller to fix what is not wrong.
- **No token reader now**, one that checks the type as it reads and so never holds the
  tree. Reopen when a list needs a limit large enough that 35 times it, across the
  requests in flight, is no longer small beside the process's memory.
- **A header read that is not UTF-8 ends the request with a 400** that names the header
  and never its value: a `String` a program holds is text, and such a value, bound in
  SQL, ended as a panic and a logged trace. `Host` is held to the same. A null still
  means absent; a header no program reads is not looked at, nor is a cookie, whose
  parser already drops a value it cannot carry. Not taken: reading it as absent, which
  passes a check written `origin == null || ...`; reading it as ISO-8859-1; refusing
  the whole request for any header, which would refuse a visitor for a cookie another
  site on the domain set.
- **The refusal travels as a panic of its own type, `notText`, which `run` recovers
  into the 400** before it looks at the limit or logs a trace, so the `served` line is
  the request's only line. `Request_Header` gives a `*string` that the emitted code
  uses as it is, and a panic is the one way out of a check and of an operation alike,
  through every transaction's rollback, with no change to the emitter. Not taken: an
  error slot on the `Request` that `run` reads after, which lets the program go on with
  some value it should not have; a check of every header before the list runs, which
  would refuse headers no program reads. A panic that is a real fault stays a 500.
- **The header is named as Go canonicalises it**, `X-Check` for `header("x-check")`,
  so one header reads one way in every 400 whatever case the program wrote.

## Local runs on the dev VM (DEV-1057), 21 Nov 2026

- **A step that needs the dev VM runs there headless** (Greg, 21 Nov). The lead starts an
  issue's first step and the clerk each later one with `lin local DEV-NNN <where>
  "<phrase>"`, in place of a phrase Greg said in Zed; a stack's clone is one issue's from
  Pickup to merge, no time limit stops a session, one that ends without its step's
  comment is handed to the lead as a failed clerk is, a walkthrough holds a clone, a guide
  is still Greg's to start, and cusoon2's PRs are still his to merge. What the issue left
  open, chiefly that a hold is read from `Taken`, `Held` and `Released` comments and the
  $25 cap, is decided in cusoon2's `doc/plans/linear-workflow.md`, "The 21 Nov 2026 local
  runs". It changes "The lead does not run other sessions' steps": Greg starts only a
  step he wants to watch, and a guide. Reopen if two issues contend for a clone often.

## `toString` on numbers (DEV-1061), 21 Nov 2026

- **`toString` on `Int`, `Long`, `Double` and `Decimal` is four prelude externals, each
  calling `rt.ToString`**, the call a string template makes, so `n.toString()` and
  `"$n"` cannot write a number two ways. `Decimal` had none, though spec 12 lists it.
  Not taken: the emitter writing `rt.ToString` for the call itself, as it does for a
  data class's, which would make `toString` a name the checker knows rather than a
  binding (spec 13).
- **`toString` on any other built-in type is now `no-overload`, naming the four
  candidates**, where it was `unknown-name`: the message every overloaded prelude name
  gives (`toLong` on a `Boolean` too). Not taken: special-casing the message back to
  `unknown-name`, which would be code for no gain. A data class's own `toString` is a
  member and is found first, as before. Reopen if a type gains its own `toString`.
- **The built-ins check covers `Int`, `Long` and `Double`, not `Decimal`**: its inputs
  have no `Decimal`, which only a query gives. `Decimal.toString` is the emitter test's
  (`1.50` stays `1.50`). Reopen if the check gains a `Decimal` input.

## A port weighs a write-around (DEV-1065), 21 Nov 2026

- **"Longer" is against the Kotlin's form, in lines**: a write-around is weighed when it
  takes more lines than what the Kotlin wrote in its place, as `eight()`'s ten did for the
  one call to `toUrlValue`. Not taken: a measure in characters, which would weigh
  `requireNotNull` for `!!`, the swap Greg's scope leaves out. Reopen if a one-line
  write-around hides a library's rule.
- **The rule is its own paragraph after "Add what the spec lists"**, not sentences inside it,
  since it applies to both kinds of name that paragraph sorts and reads as a step of its own.
- **It names no write-around but of a name**: matching what a Java client sends on the wire
  (the FusionAuth request defaults in cusoon2's `idp.kg`) is not a missing name and stays
  outside it. The handoff of DEV-1065 asked the lead whether the rule should reach those;
  the lead's ruling of 22 Nov 2026 asks it again when the next such client is ported
  (noted on DEV-1048).
- **The port's Decided accepts a difference only the comparison sees** (22 Nov 2026, Greg;
  `doc/design.md`, "Ports"; `doc/porting.md`). A difference weighed under "Weigh a
  write-around" that nobody but the comparison sees is accepted by the port's Decided, and
  the Code review checks the claim of who sees it. This reopens DEV-884's entry for that
  case alone: every other accepted or owed difference stays Greg's. Not taken: Greg
  accepting each such difference from the handoff, which puts a ruling before him for
  every write-around. Reopen if a difference so accepted turns out to be seen.
- **Spec section 14's `String.format` row adds "or `plain`, or a prelude function"** (22
  Nov 2026, the lead's ruling on DEV-1065): read alone, "string templates, `padStart`" was
  an order to rebuild a format by hand, as `eight()` did. Not taken: leaving the row as it
  was, as the issue's Scope said, and filing it apart. Reopen if a port reads the row as
  licence to skip a prelude function the spec lists.

## A refusal inside a 2xx is logged (DEV-1063), 22 Nov 2026

- **The client logs it with `http.logRefusal(endpoint, why: String)`** (Greg, 22 Nov
  2026), two bindings in `prelude/http.kg`, one for a `Lookup` and one for an `Action`,
  neither an action, so a client's fun that asks and reads the answer stays a lookup;
  spec 7.1 already says a binding that says nothing may be called anywhere, and is
  unchanged. Not taken: `json.logRefusal(why)` on the answer, since a `Json` is its text
  and would have to hide a logger and its call inside a value; a function with no
  endpoint, which cannot say which call was refused; `ask` taking the function that
  reads the answer, so every `Left` is logged, which costs a lambda at each call and a
  generic `ask`; general logging, which stays open under "Printing is an action" (19 Nov
  2026) and is not reopened here.
- **Its line is `kogo.http: refused in a 2xx`, with `method`, `path` and `why`**, at WARN
  to the handle's logger, the one a failed call is written to; `why` is cut at 4 KiB, as
  a refused body was until DEV-1225. Not taken: `kogo.http: failed`, the failed call's message, which
  would count with the failures a call that `ask` ended as a success, and gives no way
  to tell the two apart; `kogo.http: refused`, the message DEV-1050 retired for a 4xx,
  which a search of old logs would mix with these. It has no `status`: the binding is
  not handed the answer, and every such answer is a 2xx. Reopen if an op needs the exact
  status.
- **The test client is `priceOf` in `examples/29_http.kg`**, run by the emitted-Go test
  against a local server, with the line written to its output. Not taken: a client of
  its own in `cmd/kogo/testdata`, a second place the end-to-end test reads Kogo from.
- **Spec 12's example leaves `NOT_FOUND` silent** (the lead's Ruling, 22 Nov 2026):
  which answers a client logs is the client's to choose, and a stale id is an ordinary
  answer, so a WARN line for each would bury the refused key the line is for. Not
  taken: logging it as the Kotlin did.
- **Its section is spec 12, "An outside service"**, where the `kogo.http` text is: the
  issue names section 14, which is "Not in Kogo" and has no `kogo.http` text.

## `joinToString` (DEV-1070), 21 Nov 2026

- **`joinToString` is two prelude externals: `List<String>.joinToString(separator)` and
  `<T> List<T>.joinToString(separator, transform: (T) -> String)`**, the forms the issue
  scoped. Not taken: Kotlin's one signature with a nullable `transform` defaulting to
  null, which would let a list of anything be joined bare. No use needs that, and a
  `List<ByteArray>` would then be written as its bytes where Kotlin writes `[B@...`: a
  template refuses that (`bytes-text`), but refusing it here would need checker code.
  Calling the bare form on a `List<Long>` is `no-overload`, naming both, and so is
  `List<String?>.joinToString(",")`, which Kotlin accepts (writing `null`): add
  `{ "$it" }`. Reopen when a port needs it.
- **The separator defaults to `", "` in both forms, as Kotlin's does**: the issue counted
  two bare calls among the uses it covers, and `xs.joinToString { ... }` is Kotlin's
  ordinary form. It is a `String`, Kogo having no `CharSequence`. Not built: `prefix`,
  `postfix`, `limit` and `truncated` (one use in cusoon2's backend). Reopen when a port
  needs one.

## `emptyList`'s type from the left of `?:` (DEV-1069), 21 Nov 2026

- **A call with no lambda argument on the right of `?:` takes the left's type, made
  non-null, as the type its result must have, when nothing outside the `?:` gives one**
  (spec 5.1, rule 3; the lead approved it, 22 Nov 2026). Kotlin settles `T` in
  `xs ?: emptyList()` from `xs` with the same meaning. With no lambda, rule 3 fills
  only the type parameters the receiver and the arguments left open, which were
  `type-arguments` errors before, so this grows the subset and changes no program that
  checked before. Not taken: keeping `emptyList<T>()` where nothing else settles `T`,
  which DEV-1067 made the form a reader writes for `orEmpty`.
- **A call with a lambda argument there keeps what it did before** (Greg's ruling on
  the review, 22 Nov 2026): its lambdas settle it, and `?:` takes the common type of its
  two sides. Rule 3 comes before rule 4, so the left's type would override the lambda:
  `a ?: make { b }` for `a: S.A?`, `b: S.B` checked as an `S` and would become a
  `type-mismatch` at `b`. Not taken: handing the left's type to these calls too, which
  would accept `xs ?: make { emptyList() }` but refuse that program, which checked
  before. Reopen when a port needs the first.
- **Only a call takes it**, written directly on the right: a literal there still has
  its own type, so `n ?: 0` for `n: Long?` stays `no-common-type` with its fix `0L`, as
  before. Not taken: handing the left's type to any right side, which would make that
  `0` a Long here and nowhere else a literal stands without a wanted type. Nor a left
  that is `null` or `Nothing`, which settles nothing.
- **`if`/`else` and `when` branches do not settle one another**: `if (c) xs else
  emptyList()` with no wanted type is still `type-arguments`, though Kotlin accepts it.
  The issue scoped `?:` alone. Reopen when a port writes one.

## The guide settles each piece (DEV-1075), 22 Nov 2026

- **A guide's sitting settles each piece of a design as it is shown** (Greg, 22 Nov 2026,
  at the end of DEV-1068's sitting): a piece ends in one proposal, his "next" is
  agreement to it, and the end is the tally and only what is left: what was postponed,
  two rulings that pull against each other, and anything the document asks that no
  piece showed, which catches a question once the choices pass is gone. The first form
  built the whole design and then took its choices one a message; in DEV-1064 and
  DEV-1068 he had judged each piece as it landed, and the second pass asked again what
  was settled. Not taken: the two passes kept for a design whose pieces lean on each
  other. Postponing a piece that cannot be judged yet, and reopening a ruling a later
  piece disturbs, stand in for them. Reopen if a sitting on such a design commits him
  before he has seen the whole.
- **A piece carries what he asked for in DEV-1068**: what Kotlin does, from a run, the
  slip or "I cannot build one", the size, and what was not taken in a clause. A test he
  gives in the sitting is held against every later piece. Not taken: leaving these to
  his questions, which asked for Kotlin's rule four times; holding a test only to the
  piece it was said on.
- **The guide is revised with Greg at the end of a sitting that chafed**, in place of
  "when it has been used twice more", which this revision met. Not taken: a count of
  uses, which would hold a fix back or force one that nobody wants.

## `import ... as`, and an import that hides the package's own (DEV-1076), 21 Nov 2026

- **Any import may take an `as`, a `kogo.` one included, as in Kotlin** (Greg's ruling on
  DEV-1068, `doc/plans/packages-and-names-design.md` section 3). This reverses spec 2's
  "no `import ... as`", which had no entry. The file writes the new name for the type,
  its constructor, constants and variants; `kogo emit` and `kogo ts` write the declared
  name. One name brought into a file twice stays `duplicate`, two funs included. Not
  taken: a package written in code, `a.b.Name`; renaming as the only answer to two
  types of one name; `as` only where a name is taken.
- **An import is refused (`own-import`) where the file's own package declares its name,
  as it writes it, as a type, a typealias or a top-level `val`**, though in Kotlin the
  import wins (design section 4). A fun of that name stays one more candidate.
- **The refusal takes an import from the file's own package of such a name, with its own
  message: "remove this import"**. Not taken: exempting it, which leaves an import that
  does nothing; refusing every import from the file's own package, which also takes one
  of a fun, harmless, and grows the change past this issue. Reopen if a file needs the
  latter.
- **An `api` list names an operation by its fun's declared name, not an alias**: the
  name on the wire is the declared one (15.1), and the list is where a reader finds it;
  `listed` also keys duplicates by the written name. A list whose file imports the fun
  under another name moves to a file that imports it by its own. A check or a gate,
  never on the wire, may be named by an alias. Not taken: accepting the alias, as Kotlin
  would any name in scope. Reopen if a port needs the alias in a list.
- **An import of one declaration twice under the same alias is `duplicate`**, as is an
  alias that meets another import's name; an import without `as` repeated stays
  accepted, as before (*superseded 25 Dec 2026 by DEV-1079 below*). Not taken: comparing aliases' targets, a line for nothing.

## A port keeps its Kotlin's shape (DEV-1080), 22 Nov 2026

- **A port is no longer than its Kotlin and reads no worse, and lists where it is not**
  (the lead, 22 Nov 2026, from an audit of cusoon2's 23 ported files): the ports came
  to 1,407 lines against about 1,704 of Kotlin, but 11 places were written longer or
  more awkwardly than the Kotlin where Kogo had the Kotlin's form, and the Reviews of
  the two newest ports raised none of them. Not taken: the list alone, which would have
  named 9 of the 11 and missed a ladder in a function no longer than its Kotlin; a rule
  that only asks for short code, which binds neither author nor reviewer; a script that
  makes the list (about 100 lines, and cusoon2's to hold).
  Reopen if a Review's tries of the Kotlin's form keep finding nothing.
- **Comments stay the Kotlin's, plus marks and what a Ruling asks for**; what the port
  went through goes in the handoff. The audit counted 0.59 comment lines a code line in
  the ports against 0.44 in their Kotlin. Not taken: a ratio to meet, which a reviewer
  would count rather than read.

## The rules on a package's names (DEV-1077), 21 Nov 2026

Greg's rulings on DEV-1068, `doc/plans/packages-and-names-design.md` sections 1, 2, 5, 6
and 7.

- **A package has one table of names for its types, typealiases, markers and top-level
  `val`s, `private` ones included, as in Kotlin; but two `private val`s in two files do
  not meet**, as two `private fun`s do not. A `private val` beside one that is not
  private stays `duplicate`, as in Kotlin. The checker keeps the first `val` of a name
  in the package's table and each file's private one beside it, and a file means its
  own first. Not taken: one table that also holds two `private val`s of two files.
- **A name is written bare, and an import names a top-level name and brings what it
  declares and the types nested in it** (spec 2). The checker held this already; the
  spec gains the words and the tests hold them. Not taken: a package written in code.
- **Only a sealed interface holds types, and only its variants (`nested-type`)**: a type
  or a typealias nested in a plain interface, a typealias nested in any type, and a type
  in a sealed interface that does not implement it, are refused. The parser already
  refuses a type in a data class's body. Not taken: types nested in a plain interface
  as a namespace. One code, `nested-type`, gives all three refusals (not taken: a code
  of its own for "not a variant"; DEV-1078 words them). A refused nested type is still
  declared, so a use of it gives no follow-on error (not taken: dropping it).
- **A program's package is not `kogo` or under it (`kogo-package`)**: a program's
  `package kogo` put its names in every file, and `package kogo.time` had its names
  imported as the prelude's. **A package's own type or val is meant before one of
  package `kogo` or a built-in type**, as the checker already does. Not taken:
  refusing a program's own declaration of a name the prelude or the built-in types
  have.
- **Stated, with no code** (design section 7): `kogo emit` refuses two names that
  differ only in the case of the first letter; an alias stands where a type is written,
  and a value, a constant or a variant is named by the type's own name; a local hides a
  name declared outside it. The emitter's `go-name` refusal stays outside `kogo check`,
  **a named deviation from "`kogo check` is the only gate" (15 Nov 2026)**: Kotlin
  accepts the two names, and moving the refusal into the checker (15 / 4) waits for the
  audit issue DEV-1079, until a file meets one. Reopen when a port meets either.
- **Five messages on names** (design section 8, DEV-1078): a type mismatch names each
  type's package only where the two types themselves print alike, a `?` looked
  through, not where they differ further in, as `List<Area>` against another
  `List<Area>`. Not taken: printing a type with its packages all through (about 15
  lines more). Reopen when a port meets it. An extension not imported is named from
  each package's visible fun of its name that the receiver's type can call, as the call
  would match it once imported (Review, 22 Nov 2026), so the import it names works.
  Not taken: any fun of the name with a receiver, which named imports that only led to
  a second error.
- **An `Instant` or a `LocalDate` past Postgres's range is an error when it is sent**
  (DEV-1087, spec 10.4), at Postgres's own ends, -4713-11-24 to +294276-12-31 for a
  `timestamptz` and to +5874897-12-31 for a `date`, written as Kogo prints a year, not
  only where the driver's int64 of microseconds or int32 of days would wrap: one range
  a reader can look up, and the driver's wrap cancels out inside it. An `Instant` is
  checked on its seconds, as the driver cuts its nanoseconds down to the microsecond.
  Not taken: checking only the wrap, and leaving the rest of the refusal to Postgres's
  `out of range`.
- **A `when` that must cover every case panics on a value none of its branches names**
  (Greg, 22 Nov 2026; spec 8), with `when: no branch for <type> <value>`, in every form.
  Such a value is a row's enum label the program lacks.
  Not taken: checking each enum column against its constants as the row is read (about
  15 / 10), which fails sooner but also fails a request that only passes the value on
  or compares it with `==`, both of which answer truly today.

## A Regex's pattern is Go's (DEV-1083), 22 Nov 2026

Greg's ruling, 22 Nov 2026: a regex is a language of its own.

- **A `Regex`'s pattern is read as Go's `regexp` reads it, and nothing of Kotlin's is
  promised for it**; the name and its functions stay Kotlin's, the stated exception to
  principle 3. Spec 12 lists the differences known, each with an example, and says the
  list is not a promise that it is all; converting a pattern is the port's work
  (`doc/porting.md`). Probes through `mise run kotlin` found seven patterns both engines
  read that differ. Not taken: translating a pattern to Java's meaning in the prelude;
  refusing at check the forms both engines read and mean differently.
- **`kogo check` refuses a string literal Go cannot compile as a pattern
  (`regex-pattern`)**, compiled by Go's `regexp`, as the prelude does when the program
  runs, with Go's reason. A pattern built by a template or held in a variable is not
  read, and panics when the `Regex` is made, as before, with the prelude's text
  unchanged. Compiling the nine patterns cusoon2's ports hold takes about 46
  microseconds. Not taken: leaving every pattern to the panic.
- **`kotlin/builtins` and `kotlin/cases` keep their cases and gain no `kept` entry for a
  pattern**, since nothing is promised to agree; the prelude's table test holds Kogo's
  column of spec 12's table.
- **Spec 1's sentence on the `kogo.` packages' names takes "but for the corners section
  12 lists"** (lead, 22 Nov 2026): the names keep Kotlin's, `java.time`'s and Arrow's
  spelling and meaning but for those corners, which states what section 12 already does
  for `lowercase`, `replace` and now `Regex`. Not taken: leaving the sentence to be read
  as limited by section 12.

Reversed by DEV-1354, 16 Dec 2026: the name is `kogo.text`'s `Re2`,
and `Regex` is refused; the pattern stays Go's, the check and the
table stand.

## An unread default, and an interface's `string()` (DEV-1085), 22 Nov 2026

- **A defaulted parameter's local is read once (`_ = y_`)**, as a local `val`'s is, so a
  fun that never reads it builds. Not taken: leaving the local out when nothing reads it.
- **`kogo check` refuses an interface's `fun string()` or `fun String()` with no
  parameter (`go-name`)**: either became Go's `String` method, so a template would write
  what it returns instead of its data class's text, `custom` where Kotlin writes
  `Tex(a=3)`. Not taken: having `rt`'s walk tell an emitted data class from a prelude
  type that writes its own text, more code for a name no program has. `kogo check`
  refuses these two names, and `kogo emit` the other three `go-name` cases until
  DEV-1079 moves them.
- **The refusal is the checker's, not the emitter's (Greg's ruling, 22 Nov 2026)**,
  overriding the lead's correction that had first put it beside the emitter's three:
  those compare the Go names the emitter computes, and this one needs only an
  interface's fun, its name and its parameters, which the checker sees itself. Not
  taken: the emitter, beside the other three, until DEV-1079 moves them all, which
  would add a refusal outside the only gate and save nothing.

## The job operations' prelude names (DEV-1094), 22 Nov 2026

- **An enum's `valueOf` is the checker's, as `copy` is, not a binding**: no binding can
  name every enum, so `E.valueOf(name)` resolves to a function the checker makes for `E`,
  and the emitter calls the prelude's `EnumValueOf` with `E`'s entries. Spec 3.3 names it
  beside `.name` and `entries`, and section 12 points there. Not taken: naming it in
  section 12 alone, which holds bindings.
- **`sortedBy` is declared once, as `prelude.diff` declares it, and orders** an `Int`,
  a `Long`, a `Double`, a `String` (by UTF-16 units), a `Char` or a `Boolean`, or a
  nullable one, null first, as Kotlin's `compareValues`. `kogo check` refuses any other
  key, `sort-key` (lead, 22 Nov 2026): Kotlin refuses a key that is not `Comparable`
  when it compiles, so the subset's limit sits in Kotlin's own place, not in a panic
  first seen in production. The run-time panic stays behind the check. Not taken: an
  overload for each key type, as `sumOf` has, about 10 declarations with their Go; or
  the panic alone. Reopen when a port sorts by an enum or a time.
  - **An `Instant` key joins the list** (lead, 12 Dec 2026, DEV-1732): cusoon2's
    pricing picks the latest regime in force, Kotlin's `maxByOrNull { it.effectiveFrom() }`.
    It orders as `Instant.compareTo`, which `<` already means, through the same `compare`,
    for every fun that orders as `sortedBy` does. Not taken: an enum key, which no port has
    asked for and stays refused; `LocalDate` or another time. Reopen when a port sorts by
    one of those.
  - **`maxByOrNull` and `minByOrNull` are Kotlin's** (DEV-1732, 12 Dec 2026): the
    Scope's meaning, the first element of the greatest or least key and `null` for an
    empty list; the loop and the nullable key are the pickup's. `minBy` is `minByOrNull`
    that panics on `null`, so the three share one loop. Their keys are `minBy`'s, not null
    (`sort-key`), as Kotlin's `R : Comparable<R>`. `mise run kotlin`'s `maxByOrNull` and
    `sortInstant` cases are where the order is checked against kotlinc, the first of
    equal keys and an empty list among them. Not taken: a second loop beside `minBy`'s;
    a nullable key, as `sortedBy` takes; `maxBy`, which no port has asked for. Reopen
    when a Kotlin module ported needs it.
- **`sortedBy` calls its selector as Go's stable sort asks** (lead, 24 Nov 2026,
  DEV-1157): the list it gives is Kotlin's, and the number and order of the calls are
  not (DEV-1143 found 166 of 250 inputs differ, through a selector that logs). Kotlin's
  documentation promises neither, so spec 12 says so and `mise run kotlin` keeps the
  difference (`hSortCalls`). Not taken: matching the JVM's sort call for call. Reopen
  when a port's selector has an effect that adds up.
- **A `Map` compares its entries in any order, and writes itself `{k=v}`**, as Kotlin's,
  on the same `ordered` keys as a `Set`. `for` over a `Map` stays unemitted: no port
  needs it yet.
- **`abs` needs no import**, as section 12 lists it with the numbers, where Kotlin's
  needs `import kotlin.math.abs`, which `kogo check` refuses: a port drops the import.
  So `kotlin/builtins` has no case for it, kotlinc needing the import; prelude/kogo's
  test holds it. Not taken: a `kogo.math` package with an import, a name of Kogo's own
  for one of Kotlin's.
- **A local hides a function of its name** (lead, 22 Nov 2026): Kotlin calls the
  function past a local that cannot be called, and Kogo refuses the call,
  `not-callable`. Spec 6 states it as a limit of the subset; Kogo's behaviour is
  unchanged.

## The clerk's merge checks are one command (DEV-1108), 23 Nov 2026

- **`doc/clerk.md`'s Merging and After a merge call `lin merge-check DEV-NNN`, and
  `--tidy`, and spell out none of its checks** (Greg, 23 Nov 2026: DEV-1090's way A;
  the command is cusoon2's DEV-1107). The prose keeps what is a model's: reading the
  fix commits against the Review, the Open, the order on a `Checked:` line, and the
  Backlog's `Parked:` issues. The command fetches once more after its checks, and the
  clerk merges within seconds of its `pass`, so the second fetch DEV-1013 put just
  before `gh pr merge` goes; `--match-head-commit` still holds the head. Not taken:
  way B, the poller running the checks and putting their result in the clerk's prompt.
  A Handoff that names two PRs gives the one to check after `DEV-NNN`, as the command
  takes it. Reopen if a clerk merges on a `pass` the base had passed by.

## A cusoon2 step that runs `kogo/run.sh` is an ordinary run (DEV-1106), 23 Nov 2026

- **The clerk starts a port's Fix as it starts any other** (Greg, 23 Nov 2026:
  DEV-1091's way A), since the wrapper clones Kogo's `main` beside every cusoon2
  run's clone (cusoon2's DEV-1105). `doc/clerk.md` keeps the clerk's own
  `kogo/run.sh` before `Checked:`, which tests the head it vouches for, and a step
  that lands in the other repository stays a local run. Not taken: keeping the
  local Fix. Reopen if a run's `kogo/run.sh` fails where the dev VM's passes.
- **The `fix:` bullet points to How the next step starts** (the lead's Ruling,
  23 Nov 2026), so it stays true whether the command prints a `lin local` line or,
  after cusoon2's DEV-1116, the phrase alone. Not taken: the Review's wording,
  false once DEV-1116 lands.

## A port's Budget, and the local that hides a fun (DEV-1117), 23 Nov 2026

- **A port's Budget counts code and imports, not comments** (lead, 23 Nov 2026:
  DEV-1096's Ruling). A port keeps the Kotlin's comments, so a Budget that counted
  them would read as overrun on any well-commented file; the handoff gives the
  comment lines on a line of their own, and how many are the Kotlin's. Not taken: a
  Budget that includes the Kotlin's comment lines.
- **Section 14 lists a call to a fun after a local of its name** (lead, 23 Nov 2026:
  DEV-1096's Ruling), the rule section 6 states. `val job = job(1)` alone passes
  `kogo check`, its initializer seeing the fun; a later `job(2)` is `not-callable`,
  so the row names the later call. Not taken: the Scope's row, a local named as a
  fun it calls, which names a form `kogo check` accepts. Not taken either:
  resolving a call past a local that cannot be called, as Kotlin does. Reopen if
  a port meets the row often enough that renaming costs more than the resolution.

## Go's port key, and the settings move as its own PR (DEV-1126), 23 Nov 2026

- **Go listens on `deployment.goPort`, a key of its own** (the lead's name, 23 Nov
  2026; DEV-930's port key). The JVM keeps `deployment.backendPort` while both
  serve, so the two run side by side from one file; Go's `Config` holds
  `backendPort` as a key it ignores. Not taken: `backendPort` shared, which lets
  only one of the two listen. Reopen when the JVM no longer serves: Go may then
  take `backendPort` back.
- **The ten keys' move into `settings`, with `goPort`, is its own cusoon2 PR,
  DEV-1124, before the `main`'s, DEV-1125** (the lead, 23 Nov 2026). The Kotlin
  goes first under its tests, and the `main` then reads a file that already has
  the shape it wants. Not taken: one PR for both, as `doc/main.md` of 18 Nov had
  it. Reopen if the move cannot land without the `main`.

## A worker keeps the loop over tenants (DEV-1129), 23 Nov 2026

- **A worker finds its rows by the loop over tenants, not through a view across them**
  (Greg, 23 Nov 2026: "we'll keep the loop for now"; DEV-1127 explored it). A worker's
  queue names a function that gives the values to serve in turn, and the runner enters
  each value, then asks for that value's next row, one row a value in a pass, as
  cusoon2's Kotlin does for each active tenant. `enter` stays as written, for a job as
  for an effect. The word and its form are not settled here: they are designed with
  `job`, `effect` and `work`, and are Greg's. This supersedes `find` and `fair` (17 Nov
  2026; `doc/work.md`, "Discover, then enter" and "Fair by a column") and, for the
  charge, makes Q12's "waiting payers first across all tenants" within a tenant.
  - **Why.** No schema work and no exception to row-level security; the port matches the
    Kotlin as it is, with no Kotlin-first change; fairness between values is kept for
    every queue, where `find` kept it for mail alone; one word in the language where
    `find` and `fair` were two. Held against all 16 of cusoon2's queues, `find` needed
    nine views that pass row-level security, one of twelve columns, where the design
    counted three.
  - **Accepted cost.** An idle pass grows as queues times values (about 30 queries at two
    tenants, `doc/work.md`). There is no order across values, so `soonest` orders within
    one, and a waiting payer may wait behind one charge of each other busy tenant.
  - Not taken: `find` and `fair` as designed on 17 Nov; `find` held to an id, a tenant and
    one time, with a test pinning each view's columns.
  - Reopen with tenants in the dozens or more, when the idle cost or that wait is felt.

## A request ends at its limit (DEV-1136), 23 Nov 2026

The agent's, on DEV-1133's stress run; the issue gave the three mends and left these.

- **The deadline is on the request's own context, which `run` hands on**: `Limit` from the
  start, on the `Db` and on the `Request` an operation is given, so a check, a gate and
  anything later that reads the request's context share it. Not taken: a deadline on the
  `Db` alone. An outbound call (`khttp`) still has its own `Timeout` and not this one
  (spec 13: "the handle carries the deadline" is not built). Reopen when that is.
- **A client that left is served as 499 and logged by the served line alone**, outcome
  `499`: nginx's status for it, so its log and ours agree. Not taken: a word of its own as
  the outcome (`left`), or a line of its own beside the served line. Call gives it as a
  `Failed` of 499.
- **The three kinds are told apart by the panic's value and the context.** A context error
  or Postgres's `57014` while the request's context is done is the client's leaving where
  the context was cancelled, and the limit where its deadline passed (503, no line beyond
  the served one, as a rerun past the limit was). Otherwise `57014`, class `57P`, class `08`,
  `pgconn.ConnectError`, `pgconn.ErrConnClosed`, a `net.Error` or an EOF is a database
  that is down: 503 with the request's id, and one ERROR line, `database`, with the
  driver's error and no trace. Anything else is the panic it is. Not taken: a WARN for the
  database (it is an operator's to act on); a trace for it (it names no Kogo line worth
  reading). Class `57P` is the whole of it, not `57P01` alone: `57P02` is the crash
  restart every session sees after one backend crashes, and `57P04` a dropped database
  (the Review, Fix 1).
- **`Call`'s error is a `Failed{Status, Text}`, not a plain error** (the lead's Ruling on
  the Review's Question 8): its `Error()` is the same `"503 request …"`, and a route
  answers its `Status`, so a database that is down behind a route reaches nginx as the
  503 it is and not a 500. Not taken: leaving the status in the error's text alone, which
  a route could only parse.
- **A rerun pauses for a random time up to 5 ms after the first conflict and 5 ms more
  after each, to 50 ms**, in `InTx`, so in `db.tx(serializable = true)` too, and the
  request's context ends the pause. Not taken: a fixed pause (two that conflicted stay in
  step); an exponential one (a request waits more than the conflict costs).
- **The served line counts reruns, `reruns`, always present; the cause of each is no
  longer logged.** Postgres logs each serialization failure and deadlock with its detail.
  Not taken: a count for each cause. Reopen if Postgres's log is not kept beside ours.
- **A pool's wait for a connection still has no limit of its own** (Q12 stands): the
  request's deadline ends it.

## A read sends the names it checked (DEV-1167), 24 Nov 2026

Greg's ruling of 24 Nov 2026 on DEV-1161's research; the agent's where marked.

- **Every read is wrapped, not only a star**: `query`, `queryOne` and `querySingle`
  send the author's statement under a select of the columns by the names `kogo
  check` saw. Postgres's tree is the same for `select *` and for its columns named
  in order, so Kogo cannot see a star without reading SQL text. Not taken: wrapping
  only a star. `exists` and `execute` discard their columns and send the statement
  as written.
- **A select is wrapped as a subquery, any other statement as a `with`**, told apart
  by `commandType`. Postgres does not inline a `with` that holds `for update` or a
  volatile function, so one `with` form for all would plan those reads as a `CTE
  Scan` of the whole result. Not taken: one `with` form. Insert, update, delete and
  merge go only in a `with`.
- **Up to about 20 µs of planning on a call Postgres plans afresh is accepted**, the
  wrap's one measured cost (DEV-1161).
- **The order of an `order by` inside the wrap is kept by Postgres 18's planner and
  guarded by a test** (`TestWrapKeepsOrder`, under forced parallel plans), not
  promised by Postgres's documentation, which says it must not be relied on. Reopen
  if that test fails after an upgrade.
- **A read whose own `with` writes is refused at check**, `sql-writing-with`:
  Postgres takes a writing `with` only at the top level, so the wrap cannot hold it.
  Not taken: sending it as written, read by position.
- **Two columns of one name are refused in the SQL pass, `sql-duplicate-column`**
  (the agent's, after DEV-1161's sketch): the wrap's outer select would otherwise
  fail with Postgres's "column reference is ambiguous". Not taken: leaving it to the
  checker's `sql-column-unused`, which never sees it now.
- **A wrap that Postgres refuses, or that describes other names or types than the
  statement, is a fault at the literal, `sql-wrap`** (the agent's, as the sketch had
  it), so `kogo check` names the file and line. Not taken: a failure to check, which
  ends the run without a place.
- **Nullability and tables are still read from the statement as written** (the
  sketch's): the wrap neither renames nor reorders, and its description is compared
  with the statement's.
- **A trailing `;` is cut at Postgres's own end of the statement** (the review's, on
  DEV-1167): the wrap takes the statement up to its tree's `stmt_location` plus
  `stmt_len`, 0 meaning to the end, so a `;` and any comment after it are dropped
  and no SQL text is read. Not taken: refusing a trailing `;` with a code of its
  own, which would refuse a statement that checked before the wrap.

## A Tx runs no utility statement (DEV-1176), 24 Nov 2026

- **Every utility statement is refused, `sql-utility`** (Greg's ruling, 24 Nov 2026): a
  statement whose `commandType` is Postgres's utility, by the tag `sqlpass` records in
  `Statement.Utility`, never by its text. Not taken: a list of the harmful ones (`commit`,
  `rollback`, a `set` without `local`), since a list misses what it forgot, as `discard
  all`, `listen` and `copy ... from stdin`, which never returns. No port or example has a
  utility statement. Reopen when a port needs one, as `lock table` or `set constraints`.
- **The refusal is made in `check`, where the literal's statement comes back from the
  pass**, beside `gate-writes`, not in `sqlpass`: what a `Tx` may run is the language's
  rule, and the pass stays one that types any statement Postgres describes. Not taken:
  refusing in `sqlpass`, which would drop `Statement.Utility` for every other user.
- **A gate's utility statement gets `sql-utility`, not `gate-writes`**: one message serves
  both, since the work may not run it either, so `gate-writes` loses its utility branch
  and says what a gate does to a table alone. A refused statement is left out of what the
  gate check reads, so it is said once. Not taken: keeping `gate-writes` for a gate's,
  which would tell the author to move to the work what the work refuses too.
- **`tx.refusal` is held to it too**, as it goes through the same check as the five calls
  and runs on the same `Tx`. Not taken: the five calls alone, which the issue named.
- **A test cannot make a deferred constraint fire**: spec.md 16 told a test to run `set
  constraints all immediate`, which is now refused; no test did. Named as a gap in 16.
  The `kogo test` fixture that set `statement_timeout` with `set local` uses
  `set_config(..., true)`, as the message says.
- **The gap named, not closed**: a function that sets a session's state,
  `set_config(..., false)` among them, is not seen, since the pass does not look into a
  function. Not taken: refusing a `set_config` whose third argument is `false`, which
  the pass could find in the tree it already reads (`FUNCEXPR`'s `funcid` and `args`):
  that argument may be a parameter or an expression, known only when the statement
  runs, and every other function that sets a session's state stays unseen, so refusing
  the one call closes almost none of the gap.

## A bare `T` that is null, and the `T?` of a nullable `T` (DEV-1179), 24 Nov 2026

Greg's ruling on DEV-1143's finding 1, and the agent's choices beside it.

- **`?:` and `?.` test a bare `T` for null as `== null` does** (Greg): `rt.Equal` of it and
  null, the one test `equals` gives, now named `isNull` in `emit/expr.go`. Not taken: a
  second way of asking (a reflection test of its own, or a type switch).
- **A `T?` whose `T` is itself nullable is refused, not emitted** (Greg): Kotlin holds one
  null where Go's `**T` holds two, and the outer pointer is not nil when the value is.
  Not taken: folding the two nulls into one wherever the value goes, a conversion at each
  call, return and store that crosses a type parameter. Reopen when a port holds a generic
  fun that forms a `T?` and is called with a nullable type.
- **Only a type parameter made `T?` is refused a nullable type** (Greg): in its signature,
  as since DEV-830, or in its body, by a `T?` it writes or a call whose own type parameter
  is made `T?`, through as many generic funs as it is given to. The follow does not pass
  through a generic type's type arguments (Greg, on the review): a value of `Opt<T>` whose
  field is `T?` is built either as `Opt<Long?>`, which the type's own mark refuses, or in a
  generic fun, where building it writes the `T?` and marks that fun's `T`, so following the
  type as well refused only correct programs, as `val o: Opt<T>? = null`. Not taken:
  refusing every nullable type argument to a generic fun, since a wrapper called with a
  nullable result is what a port writes most. Reopen as above.
- **The refusal stays `kogo emit`'s `not-yet-emitted`**, not `kogo check`'s. Which
  parameters are made `T?` is learned as the emitter writes each body's Go types (a `T?`
  local, a safe call's value, a prelude fun's signature), so the checker would need a
  second walk over every body to know it. Not taken: a check in `kogo check`, the better
  place were it as cheap. Reopen when `kogo check` has to answer it alone, as when the
  emitter is not run before a port is called done.
- **`v.takeIf { it != null } ?: fallback` on a nullable `T` is refused with the rest**,
  though it gave Kotlin's answer: its `takeIf` makes a `T?` of the `T`, and its right
  answer came only from the lambda's own test. Not taken: telling such a body apart, which
  would be the folding above in one place.

## A string on the wire is written as Kotlin writes it (DEV-1172), 24 Nov 2026

The lead ruled the encoder changes, not the comparison; the agent's, for the rest.

- **`rpc`'s `quote` is its own loop, not `encoding/json` with `SetEscapeHTML(false)`** as
  `http/json.go` has it: Go escapes U+2028 and U+2029 whatever the setting, and Kotlin
  does not, so the setting alone leaves a difference. It escapes `"`, `\` and each
  character below U+0020, `\b \t \n \f \r` short and the rest `\u00xx` in lower case,
  byte for byte what kotlinx.serialization 1.13.0 wrote for each (checked by hand, the
  probe in the handoff). Not taken: the encoder followed by a replace of `\u2028`, which
  a string holding a backslash then `u2028` breaks.
- **A lone surrogate stays a limit, stated in spec 15.4**: Go reads one as U+FFFD, where
  Kotlin's answer differs. A Kogo string holds no half of a surrogate pair (spec section 3),
  and no row of Postgres holds one. Since DEV-1225 an input's lone surrogate is a 400,
  not U+FFFD: see that section.
- **No case in `mise run kotlin`**: its cases call Kogo built-ins from `.kg` source, and
  `quote` is none, so the check has no form for this case.
  The test holds the bytes Kotlin wrote instead. Reopen if the wire gets a check of its own
  against Kotlin.
- **`http/json.go`'s `encode` is left as it is**: it writes to a third party, which
  compares no bytes, and still escapes U+2028 there.

## What kotlinc refuses, `kogo check` refuses (DEV-1156), 24 Nov 2026

The lead ruled form 11 (narrowly) and finding 4 (refused); the agent's, for the rest.

- **`kotlin/refused/`, one form a file**: DEV-1143's `misplaced.kg`, `modifiers.kg` and
  `twice.kg` each held two forms, so a refusal of one passed the file; each is two files
  now. Not taken: a file per finding, which tests only the first refusal it meets.
- **Both must refuse on a named line**, not merely somewhere, so a refusal of the wrong
  thing fails. Where they place it apart (a call against a declaration, an import against
  a use, a lambda against the return it spoils), the first line names both,
  `// kotlinc refuses line N, kogo check line M`. Not taken: any error passing.
- **A refusal syntax can see is the parser's** (`else` not last, `010`, a modifier twice,
  a name declared twice in one list, `_`, a named `fun` as a body, `val <T>` with no
  receiver, `val ()`, `x < (... > ...)`, a lambda on the line after a call, a `when`
  branch with no condition, `&&` in `when (x)`, an empty `when`); the rest is the
  checker's. `when-branch` serves every `when` form, `duplicate` every name twice.
- **Overloads of one file are compared as the JVM erases them, the result included**:
  type arguments, a `?` but on `Int`, `Long`, `Double`, `Boolean` and `Char`, and the
  types inside a function type are dropped. Each file is its own JVM class, so two files
  never clash, and kotlinc takes `f(xs: List<Int>): Int` beside `f(xs: List<String>):
  String`. For the program alone: the prelude's `sumOf` is Kotlin's own library's. A `?`
  on a type parameter is dropped across files too, as kotlinc refuses `T?` against `T`
  wherever they are. `lambda.kg`'s pair, which differs in its results, is refused at
  its call, as kotlinc refuses it: a lambda chooses only among the prelude's funs.
  Not taken: comparing across files, which refuses what kotlinc takes.
- **`import own.Name as Other` is refused at the import**, where Kotlin refuses a later
  use of `Name`. Not taken: hiding `Name` in the file, a new rule of scope for one form.
- **An empty `when` is refused whatever its subject**; Kotlin refuses it only where it
  must be exhaustive, but it does nothing. Not taken: the sealed case alone.
- **`name`, `ordinal` and `entries` as an enum's constant are refused**, `entries` too,
  so emit's test row for `Kind_entries` in Go goes: the form never reaches `emit` now.
- **A function in a template is refused through the types `==` looks through** (a data
  class's property, a variant, a type argument), since finding 4's case is a data class
  holding one. Not taken: a bare function alone.
- **`_` is refused as a fun's, a val's, a parameter's, a loop's, a type's, a type
  parameter's, a constant's and a property's name**, and stays where Kotlin takes it: a
  destructuring's part and a lambda's parameter.
- **A const val is a number, a `Boolean`, a `Char` or a `String`, not nullable, made of
  literals, operators, templates and other const vals.** kotlinc takes some calls on
  constants too, `1.toLong()`; Kogo refuses them: write `1L`. A private type may not show in
  a fun's or a member's signature, a data class's property or a val's type wider than it;
  a supertype and a typealias are not checked, as no file of the hunt needed them.
- **An interface may not declare `toString()` or `hashCode()`** with no parameter;
  `equals` is left, as Kogo has no `Any` to write its parameter with.

Reopen any of these when a form refused here is one kotlinc takes in a port.

## The SQL pass's five faults from the stress run (DEV-1154), 24 Nov 2026

The lead ruled finding 11; the agent's, for the rest.

- **Each `$name` is checked where it is written**, by the byte offset of each `PARAM`
  in Postgres's tree against where the rewrite put it, and no SQL text is read. Not taken:
  a scan of the literal for quotes, which re-implements Postgres's lexer. A cast moves an
  untyped `PARAM`'s location to the cast's start (`cast(` or `text(`), so each location
  claims the first unclaimed `$name` of its number at or after it, and one left over is
  refused. Not taken: matching offsets exactly, which refused `cast($x as int)`. A `$x`
  in a comment inside a cast, `cast(/* $x */ $x as int)`, is refused at the real `$x`.
- **A syntax error at a parameter gets the hint for a `$` as text**, since a dollar
  quote's tag, `$q$`, reads as one: told by the error's offset being a parameter's. Not
  taken: telling a dollar quote from the text, which is more reading of SQL text. A real
  syntax error there gets the hint too, beside Postgres's own message.
- **A whole row's field under a `NOT NULL ... NO INHERIT` is nullable even after
  `only`**: a composite type is read once per type, not per reference. Not taken: a type
  per reference. A column named after `only` keeps its `NOT NULL`.
- **Only an `instead` rule makes `returning` nullable**: Postgres keeps the statement's
  own `returning` under an `also` rule. Every column of a statement done instead by a rule
  is nullable, whatever the rule's `returning` says. Not taken: reading the rule's tree.
- **42P08 gets 42P18's hint whatever its cause**: the other case, types deduced that
  disagree, is mended by the same cast. Not taken: telling them apart by the message.

## Kogo reads a subset of Postgres's values (DEV-1153), 24 Nov 2026

Greg's ruling at DEV-1148's sitting, piece 1b: outside the subset Kogo refuses, at
`kogo check` where the catalog or the statement tells, else by a panic that names the
limit, and never gives another value (`doc/design.md`, principle 4; spec 10.4 lists the
limits). Where each of DEV-1144's findings 4 to 8 is refused is the agent's.

- **An array of more than one dimension is a panic when it is read** (finding 4). The
  catalog cannot tell: `integer[]` and `integer[][]` are one type, and a value has its
  dimensions, not its column. The statement could only be asked by reading SQL. Not
  taken: a `List<List<T>>`, which the type cannot promise either. A lower bound is
  dropped, as before: a `List` has none.
- **A `NULL` element read into a `List<T>` is a panic that names the column and the
  element** (finding 7), not the driver's `cannot scan NULL into *int32`. The catalog
  never says an array's elements are not null. Not taken: `kogo check` taking only
  `List<T?>` for an array, the strict reading of the sentence, since the catalog does
  tell that the column is an array: it changes what every `List<String>` over a
  `text[]` means, a change to the language, and so Greg's. Reopen with that ruling.
  Greg ruled it so on 24 Nov 2026 and took it back the same day (DEV-1208, below).
- **Every array is read as its elements' `T?` and a `List<T>` copied from it**
  (`kogo.Array`), an allocation an element more than before. Not taken: reading a
  `List<T>` straight and matching the driver's error text for a null, which the
  driver's next release may reword.
- **`execute`'s count past an `Int` is a panic once the statement has run** (finding 5),
  so the transaction rolls back. Not taken: a `Long`, which changes 10.2 and every
  caller; the largest `Int`, which is another value.
- **A `String` holding U+0000 is a panic when it is bound, alone or in a `List`**
  (finding 6), in Kogo's words and before Postgres is asked. Neither the catalog nor the
  statement knows a value. Not taken: a 400 where the wire reads it (spec 15.4), which
  narrows what a `String` on the wire may hold for an operation that never sends it to
  Postgres: a change to the wire, left to Greg. Until then a caller can still cause the
  500. Not taken: dropping the character, which is another value.
- **The driver is told of every array type Postgres does not ship** (finding 8): one of
  a domain, a domain over an array, `citext[]`. `sqlpass.Type.Array` holds Postgres's
  name for it, set unless the type is in `pg_catalog` with an oid below 16384, Postgres's
  `FirstNormalObjectId`: `information_schema`'s domains, such as `cardinal_number`, are
  made by initdb below it, and their arrays are not the driver's. The emitter hands it
  to `Tx_Known`, which now takes any type's name, for a column and for a parameter
  alike. Not taken: the oid alone, which misses `cardinal_number[]`; asking the catalog
  whether the element is a domain, which misses a domain over an array; telling the driver at
  the read from the row's description, by when the result's format is already asked for.
- **An array of a domain over an array is `sql-unmapped-type`**: it is a list of lists,
  the catalog tells, and it was typed `List<T>` and could not be read. Found by a probe
  while the test's table was built, not by DEV-1144, as was a `List` sent to a parameter
  of a domain's array type, which the driver could not send.
- **The standing test (`emit`'s `TestShapes`) sends each value back** and compares the
  text Postgres makes of what came back with the text it makes of the value: Kogo's
  `toString()` is Kotlin's and not Postgres's, so the two texts cannot be compared
  directly. A fault that reads and sends wrongly alike would pass; `TestValues` holds
  Kogo's text for one value of each type. A composite type is no parameter, so its three
  cells are written by hand and send its fields back; its lists, and an enum's, are
  cells that must be refused. The table's domains are in `testdata/schema.sql`.

## A gated transaction stays in the serialization checks (DEV-1151), 24 Nov 2026

- **`reading` runs `select 1` before the gate's savepoint**, as DEV-1145 tried on a copy:
  the first snapshot is then not read-only, and Postgres keeps the transaction in its
  checks after it writes. The cost is one round trip per gated request on a
  `SerializableTx`. Not taken: dropping the savepoint and holding the gate to reading by
  `gate-writes` alone, DEV-1145's other option, which saves the trip and loses Postgres's
  refusal of a write inside a function and of `nextval`. Reopen if the gate stops being
  run in a read-only savepoint, or if Postgres stops judging a transaction read-only by
  its first snapshot.
- **`heldRace`'s gate reads the table the race counts** (`person`), not the session's
  table, which the test schema has not: the read that matters is any first read.
- **A sentence each in spec 15 and `doc/gates.md`**, though neither said the gate's read
  is the first: each describes the savepoint, and the statement before it is now part of
  how the gate runs.

## A whole row is read by its fields' names (DEV-1194), 24 Nov 2026

Greg's ruling of 24 Nov 2026 on DEV-1168's research, which builds its proposal; the
agent's where marked.

- **A column of a composite type is sent as its fields, by the names `kogo check`
  saw**, `("driver")."id", ("driver")."name"`, a nested composite the same way one
  level down. No composite value reaches the driver, so it reads no field by position
  and is told of no composite type: `Composite`, `Row` and the composite half of
  `Tx_Known` go. This also mends an absent whole row with a `List` field, which
  panicked. Not taken: loading the types again in each transaction, which still reads
  by position; leaving it to the deploy's restart.
- **Before a composite's fields, one column says whether it is null as a whole**,
  `("driver") is not distinct from null`, for every composite, nullable or not. Not
  taken: only where `kogo check` finds it nullable, which reads a null asserted with
  `"name!"` as a row of nulls; null when every field is, the prefix form's rule, which
  loses a row of nulls.
- **A select with a composite column is wrapped once more, in `select * from (...) _
  offset 0`**, so that Postgres does not fold it into the select of the fields and work
  out a function or a subquery that gives a composite once for each field. Not taken:
  only where the column is not a plain reference. *Superseded 24 Nov 2026 by "A program
  is promised only the schema it was checked against" below.*
- **The outer select tests `'<type>'::regclass is not null` for each composite type
  read**, a table's row included: Postgres plans a prepared statement again when a
  relation it names changes, and a type made with `create type` is otherwise none of
  the statement's, so a held connection read a moved field's old place as null. The
  test leans on Postgres's source (`setrefs.c`, "Check for regclass reference"), not its
  documentation, and `TestMovedFields` guards it. Not taken: leaving types made with
  `create type` to the restart. `regclass` finds a relation, so an index named as the
  type in an earlier schema of the search path would be named instead. *Superseded 24
  Nov 2026 by "A program is promised only the schema it was checked against" below.*
- **Up to 15 to 40 µs more planning on a call Postgres plans afresh is accepted**, for
  a read of a whole row of 24 fields, on top of the wrap's 20 µs (DEV-1167); reads of
  many rows come out faster through the driver (DEV-1168, point 6).
- **One emitted shape for a composite, nullable or not**: the data class is built only
  where the null column says it is there, under `kogo.NotNull` where its property is
  not nullable. Not taken: a plainer shape where it is always there.
- **Every field is read as a pointer** (the agent's, where DEV-1168's sketch read one as
  a pointer only where the whole may be null), so a null whole row in a property that
  is not nullable, asserted with `"name!"`, still panics naming the column, as before,
  and not with the driver's `null is not a Uuid`. It costs a `kogo.NotNull` for each
  field that is not nullable.
- **`Tx_Known` stays for an array type Postgres does not ship** (the agent's: DEV-1153
  gave it that work after DEV-1168 ran), and is now told of such an array where it is a
  field's, since the field comes as a column of its own.
- **The check of the wrap compares each column's type only where it is the
  statement's** (the agent's): the null column and the fields are compared by name,
  since the SQL pass keeps no field's oid.

## U+0000 in a string on the wire is a 400 (DEV-1192), 24 Nov 2026

- **The reader refuses a `String` that holds U+0000**, wherever it stands in the input,
  as the lead ruled on DEV-1153 under Greg's rule that nothing a caller can cause is a
  500. The refusal is at the plain `String` alone: an enum or a `Uuid` that holds one is
  already refused as not one of its names or not a `Uuid`. Not taken: refusing only a
  string an operation sends to Postgres, which the reader cannot know.
- **Settings are refused too**: they are read by the same reader (15.4), so a setting
  holding U+0000 stops the start, naming the key. Not taken: a reader with a flag to let
  them through, a line for a case no one has.
- **`rpc.Call` refuses it too**, with the reader's message from one constant: a route in
  Go's `main` reads a caller's body and calls an operation without the reader, and Greg's
  rule covers every operation. Not taken: leaving routes to check their own input.
- **One message for inputs and settings**: "holds U+0000, which no input or setting may:
  leave it out", since a setting is not on the wire. Not taken: a message per case.
- **Spec 10.4's line stays**: a `String` the program makes that holds U+0000 is still a
  panic when it is sent; an input can no longer bring one.

## A program is promised only the schema it was checked against (DEV-1195), 24 Nov 2026

Greg's ruling of 24 Nov 2026: Kogo does not promise, or try, to keep a running program
right across a schema change; after one, the program is checked, built and started
again (spec 10). It supersedes DEV-1194's entries on the `offset 0` layer and the
`regclass` test above, and DEV-1168's points 4 and 5 as reasons to keep them.

- **The wrap no longer tests `'<type>'::regclass is not null`**: it guarded only a
  connection held across an `alter type`, which the rule leaves unpromised, and it leaned
  on Postgres's source, not its documentation. Reopens if Kogo comes to promise a
  running program across a schema change.
- **A select with a composite column is no longer wrapped in `select * from (...) _
  offset 0`**: it guarded a slowdown in a column shape no program has, and made the SQL
  sent harder to read. A whole row is sent as `select ("account") is not distinct from
  null, ("account")."id", ... from (<statement>\n) _`, a write as `with _ as
  (<statement>\n) select ... from _`. Reopens if a program reads a composite from a
  function or a subquery whose cost shows.
- **What stays**: the null column and the fields by name, since a read then does not
  depend on the order of a table's columns or a type's fields, which two databases of
  one schema can hold differently; `TestMovedColumns` tests it.
- **`TestMovedFields` is deleted**, by Greg's ruling: it tested a connection held across
  an `alter type`, what the language no longer promises (rule 6).
- **Accepted**: on a connection held across an `alter type`, an attribute dropped and
  added again, or one dropped, is read as null with no error until the connection
  closes. Run on 24 Nov 2026 with `TestMovedFields`'s own statements and a nullable
  field; a table's column moved the same way reads right.
- **Accepted**: a function or a subquery in a select list that gives a composite may
  run once for each field (DEV-1168, point 4): the answer is the same, the time is not.

## A port asks Postgres for a moment (DEV-1170), 24 Nov 2026

- **A port builds no moment from a date, a time and a zone** (Greg's ruling of 24 Nov
  2026 on DEV-1163; `doc/porting.md`, "Ask Postgres for a moment"). Where the Kotlin
  does (`ZonedDateTime.of`, `withLaterOffsetAtOverlap`), the port asks Postgres, which
  holds the one copy of the zone rules the stored rows are read by; `kogo.time` gains
  none of those names and spec 14's row on `LocalDateTime` stands. Not taken: the names
  in `kogo.time`, about 110 code / 150 tests, which make Go's a third copy of the rules
  beside the JVM's and Postgres's. Reopen if a port has no database beside it.

## The tables of the handler and the database handle (DEV-1155), 24 Nov 2026

DEV-1148's sitting, piece 2, moved the rule on Go's defaults to `doc/design.md` and asked
for the two tables in spec 15.5; the new rows were the agent's to choose.

- **Kogo requires of the pool, and sets nothing on it**: the lead's ruling on DEV-1138
  (24 Nov 2026) that the pool is the application's to make. `kogo.CheckPool` panics,
  naming the setting, and `NewHandler`, `NewCalls` and `test.Run` call it at start, so
  a test runs on a pool the server would take. Not taken: the prelude setting what it
  requires on the pool it is handed, which changes what the application made.
- **The session's time zone is required to be UTC, read from the pool's config**: every
  key that is `timezone` in any case, as Postgres reads it, must be `UTC`, so a role's
  or a database's default does not meet it. Not taken: any zone, so long as one is
  stated; asking a connection at start, which tells nothing of the pool's next one.
- **A connection's longest life is required above 0; its idle time and the health check
  are pgxpool's, with nothing required.** A connection keeps the OIDs of the types it
  was told of (`Tx_Known`) until it closes, so one that never closed would keep failing
  on a type a migration made again. Not taken: a ceiling on the life; requiring
  pgxpool's own `ShouldPing`, since without it a dead connection is a 503, not a wrong
  answer.
- **The pause before a rerun is held by a ceiling on reruns**: a request that conflicts
  every time reruns at most 20 times in 50 ms (575 with no pause, tried). Not taken:
  a clock handed to `InTx`, which `doc/remains.md` still lists.
- **`doc/remains.md` keeps the half of its line on the clock**: the handler still reads
  the system clock for its limit and the pause, and nothing here changes that.
- **The test database's default zone is `Pacific/Chatham`, not UTC** (`mise run testdb`;
  the Ruling on PR 174): a test that leans on the server's zone then fails on every
  machine, not only on one whose zone differs, and a non-whole-hour offset shows in any
  time's text. A test that reads times asks its session for UTC, as `testURL()` does.
  Not taken: UTC, which hides such a test until it meets another server.

## decisions.md merges as a union (DEV-1200), 24 Nov 2026

- **`decisions.md merge=union`**, and no other file (Greg): git reads it from the branch
  merged into, so a PR opened before this lands conflicts once more; GitHub's own merge
  does not read it, which does not matter, since `main` is merged in the worktree.
  Reopens if two kept versions of one rewritten entry reach `main`.

## A test database for each worktree (DEV-1204), 24 Nov 2026

- **The name is derived once, in `.mise.toml`**: a template on mise's `config_root`
  gives `KOGO_TEST_DATABASE_URL`, and `mise-tasks/testdb` takes the database's name from
  its end, refusing one not `kogo_test` or `kogo_test_NNN`. Not taken: the rule in the
  script too, or a script `.mise.toml` sources, which is two places or a third file.
- **The sweep looks beside the worktree** (`../kogo-dev-NNN`), not in a fixed `~/Dev`, so
  it holds wherever the worktrees live. A `kogo-dev-NNN` made in another directory on the
  same Postgres loses its database at the next `testdb` beside the others, even while its
  tests run: they hold no connection between packages, so the drop goes through and the
  next package fails. The dev VM is safe, since Pickup, `lin local` and `lin merge-check`
  make every `kogo-dev-NNN` in `~/Dev`. A drop refused, a database in use at that moment,
  is reported and the script goes on. Not taken: `with (force)`; keeping each database
  `git worktree list` shows, wherever it lives (about 2 lines), which nothing needs yet.
- **The pools that never connect keep `kogo_test` in their URL** (`TestPool`,
  `TestCheckPool`, `TestRunChecksPool`): they are refused before connecting, so the name
  is not read. Reopens if one of them comes to connect.

## The clerk goes on past a spec.md change the Scope asked for (DEV-1203), 24 Nov 2026

- **A `spec.md` change is handed on only where the Scope did not ask for it** (Greg, on
  DEV-1201: eight such hand-ons, all ruled as the clerk recommended, waited 111 min).
  Not taken: hand on every one. Reopens on a `spec.md` change that the lead or Greg
  would have stopped, merged with no hand-on.

## == compares what a prelude value holds (DEV-1205), 24 Nov 2026

- **A prelude type is compared by its exported fields, as before, and so `Json`'s text,
  `Field`'s parts and an endpoint's method and path are exported**, and `Field`'s kind
  is an `int32`, which `rt` reads. Not taken: a second hook beside `Unordered`, as an
  `Equals` method, which each type would write and keep in step with its fields.
- **A Go type with fields and none exported panics on `==`** (a handle: `Db`, `Tx`,
  `Http`, `Console`, `Clock`, `Request`, `Test`, `Raise`, and `Regex`, whose pattern is
  now unexported): Kotlin compares each by identity, so two different ones were quietly
  equal. A type with no fields (`Unit`) and a data class are not such a type. Not taken:
  comparing unexported fields, which reaches pools, clients and functions. It stays for
  where check is blind, a `contains` or a `Set`'s keys.
- **`==` and `!=` on a `Regex`, or on a value whose type holds one, are refused
  (`regex-equality`)**, by the lead's ruling, as a `ByteArray` is and through the same
  walk of the types, so the one inside a compared value costs nothing more. Not taken:
  keeping two of one pattern equal, which answers otherwise than Kotlin 2.4.21.
- **`==` and `!=` on a handle, or on a value whose type holds one, are refused
  (`handle-equality`)** by the same walk, by the lead's ruling on the Review. Not taken:
  an issue of its own, three runs for six lines.

## A client that leaves, and a service that does not answer (DEV-1196), 24 Nov 2026

- **The body is read whole in `ServeHTTP`, before `run`**, whatever the operation, up
  to `MaxBody`; the reader then decodes the bytes read, with the read's error after them,
  so a 413 and a 400 come where they came. Not taken: reading it inside `run` before the
  check, which `Call` shares and which reads no body. The served line's time no longer
  counts the body's read.
- **A call that got no answer reaches `run` by goroutine**: `khttp.Watch` marks the
  goroutine `run` serves the request on, and a call on it that got no status (refused,
  timed out, cut before any answer) records its host and why. Operations run on that
  goroutine, so no program and no handle carries anything. Not taken: a name a program
  writes, which the lead ruled out; the request's context on the handle, which `Http`
  does not carry (spec 12); a record by `why` alone, shared by every request. Reopens
  if an operation's work leaves its goroutine.
- **The panic must hold the failure as text** for the 503, `(why=...)` as
  `error("idp: $failure")` writes it, not its bare `why` (a short one, such as `EOF`,
  turns up in a bug's own message): a program that met the failure, dealt with it and
  later panicked on a bug of its own still gets its 500 and trace. Not taken: any panic after a call that got no
  answer. A program whose panic drops the failure's text stays a 500 (cusoon2's
  `orThrow` is changed in its own issue).
- **A 5xx, an answer that broke off and one past the limit are not "no answer"**: the
  service answered, as a 4xx does. Not taken: every `Unknown`.
- **The log line is `service`, with the service's host and why**, never its address's
  user, path or query. Not taken: the handle's whole address.

## Reads take only the types Postgres promises (DEV-1208), 24 Nov 2026

Greg's rulings 3 and 6 and the line at DEV-1198's guide, and his answer to the lead
after it, built here; the entries of DEV-827 and DEV-832 they override are corrected in
place above. His ruling 4 there, an array column filling only a `List<T?>`, he took back
on PR 184 the same day, as below; DEV-1153's entries and the one of `T` or `T?` stand.

- **An array column fills `List<T>` or `List<T?>`, as before** (Greg's Ruling on PR 184,
  24 Nov 2026, overriding his ruling 4 of the same day, which was made on "no cusoon2
  `.kg` file reads an array"; the port reads three). For a column, three things can say
  it is not null: Postgres (`not null`), the SQL (`coalesce`, `count`, `exists`) and the
  author (`"name!"`). For an array's elements none of the first two exists, so the author
  does: `List<T>` asserts that none is null and is held by a panic at the read that names
  the column, as `"name!"` is for a column; `List<T?>` takes them. Not taken: only
  `List<T?>`, a rule no author could ever satisfy, since a column the program fills from
  a `List<Uuid>` parameter, or an `array_agg` whose SQL filters its nulls, would still
  read as `List<Uuid?>`, and the check would move into hand-written code at each use;
  carrying the nullability of `array_agg`'s argument into the elements, which would also
  have to recognise the `filter` that mends it, and that is the SQL pass typing SQL.
- **Inside a nullable nested data class filled by prefix, a property that may not be null
  takes only a column null only through the outer join**: one non-null were the join
  inner. The SQL pass tells it by `varnullingrels`: a nulling by a join's range table
  entry is the join's; one by a grouping set, or returning's old or new, is not, and
  leaves the column nullable as before (the agent's: Not taken, counting those as a
  join, since a row of a grouping set or an old row that is absent is not the class's
  absence).
- **The class needs one property that is not nullable filled by such a column**, in
  itself or in a data class it holds that is not nullable (the agent's: one in a nullable
  class it holds tells that class, not this). Otherwise `sql-absent`.
- **The class is `null` when all of its columns null only through the join are null**,
  `&&` as before over fewer columns (the agent's). Not taken: `||`. With columns from two
  outer joins in one class, `&&` panics naming the column where one join finds a row and
  the other none, and `||` would read the row that is there as none, unseen: Greg's test
  of a hole is "we do something stupid or bad and never notice". A column of a `T?`
  property null only through the join counted too, until DEV-1211 (below).
- **The line**, spec 10.4 and `doc/design.md` principle 4: `kogo check` refuses a type
  Postgres does not promise where a truthful one exists (`String?`), unless the author
  asserts it with `"name!"`, and panics naming the limit only where none does. An
  array's elements are its exception, named there: Postgres promises nothing of them
  either way, so `List<T>` is the author's assertion (the Ruling above). The agent's,
  in the Fix of 24 Nov 2026: the Ruling calls the array the line's one exception, and
  the second outer join below stays one too, so both are named, the array as where
  Postgres promises nothing and the join as what `kogo check` cannot yet tell. Not
  taken: dropping the join's, which the earlier Ruling kept. DEV-1211 ended the join's.
- **The other exception to the line: a column a second outer join nulls**, in a nullable
  nested data class, fills a property that may not be null and panics, naming the column,
  where the class's join finds a row and the second none (the lead's ruling on the Code
  review, 24 Nov 2026; spec 10.4 lists it). The pass's `Joined` says null through some
  outer join, not through the class's. Not taken here: carrying the joins that null each
  column and refusing a class whose columns differ in them, which is new analysis in the
  SQL pass and its own issue. That refusal ends this exception: DEV-1211 (below).
- **A nullable nested data class whose columns no outer join can null is refused**, as
  `Booking.price: Charge?` over a table's own two nullable columns tied by a check
  constraint (Greg's Ruling b on PR 184, 24 Nov 2026): the author reads each column as a
  `T?` property and builds the class in Kogo. `sql-absent` says so for such a class, and
  names no join; the SQL pass's `Outer` (since DEV-1211, `Joins` not empty) says whether
  an outer join can null a column at all, and a class with no `Outer` column is this case. Not taken: the all-null test kept
  for a class with no join, which brings back the panic on a half-filled row and a second
  rule in spec 10.3; and merging with the join's messages as they were. The agent's: a
  column of such a class that may be null in a property that may not be null gets no
  `sql-nullable` of its own, since `sql-absent` refuses the class whole and `"name!"` would
  not save it (not taken: both errors, the second saying the same); a column that is an
  expression over a joined one, as `lower(t.slug)`, is not `Outer`, so a class of only
  such columns gets this message, whose advice holds there too.
- **`as "name?"` clears `Joined`** (the Code review's fix): the author's "may be null" is
  not the join's, so such a column neither fills a property that may not be null in a
  nullable class nor tells the class's absence.

## Greg's rulings on DEV-1198: the wire, the deadlock, `this` (DEV-1209), 24 Nov 2026

- **An operation's input refuses a data class whose constructor is private or internal**,
  as it refuses a marked one (Greg, ruling 1 on DEV-1198): alone, nested or in a `List`,
  wherever the input reaches it; an answer may hold one. The `wire` walk's case for a
  marked constructor takes the other two, and its message names the wall; a constructor
  both marked and private is named by its marker. No correct program takes such a class
  from a caller, since the caller would make what only the program's own code makes.
  Spec 15.4. It widens "Refusing a marked data class as an input" (DEV-890) and overrides
  nothing. Reopen if a program must take, from a caller, a class whose constructor it
  keeps from its own other files.
- **A plain `db.tx` reruns on a deadlock**, 40P01 alone, as the server's `Tx` does (Greg,
  ruling 2 on DEV-1198): an outside call before a plain `db.tx` that deadlocks would leave
  a charge with no record. A serialization failure, which READ COMMITTED does not give,
  is still a panic. `action-in-tx` already keeps an outside call out of the block, and
  spec 10.7's sentence that a rerun block has no effect outside the transaction now
  covers both forms. `kogo.TestPlainTxRunsOnce`, which held the panic, becomes
  `TestPlainTxRerunsDeadlock`: a deadlock twice and then a value, and a serialization
  failure run once. Not taken: rerunning on 40001 too, which the ruling did not ask.
- **A bare `this` inside a raise scope is refused** (`raise-this`; Greg, the lead's note
  of 24 Nov 2026 on DEV-1198, which replaces the guide's ruling 5): in an extension or a
  data class's fun, a `this` that stands as a value inside `either { }` is Kotlin's
  `Raise` and Kogo's receiver, and `"I am $this"` is valid in both. The message says to
  name the receiver in a `val` before the block. `this.name` stays, kotlinc refusing it.
  Decided here, beyond the ruling's words, and ruled by the lead on PR 185 as cases of
  the ruling's reason, text valid in both that means something else in each: the block of
  the raising `db.tx` is held the same, since it is a `Raise<E>.(Tx) -> A` in Kotlin as
  `either`'s is, and the one check (the checker's raise scope) covers both; and a call
  that Kotlin's `Raise` takes as well is refused, written on `this` or on no receiver:
  `toString()` and an extension on a type parameter (`let`, `also`, `takeIf`, `right`,
  `left`). kotlinc 2.4.21 with Arrow 2.2.3 prints `DefaultRaise@…` for `toString()` and
  `let { "I am $it" }` inside `either { }`, unwritten receiver and all (run 24 Nov 2026).
  The check is by what the call resolves to, not by its name, so a prelude extension on a
  type parameter added later is held too.
  A local fun inside the block is held too: it is not in the raise scope (spec 9), but
  its `this` is the `Raise` in Kotlin (kotlinc 2.4.21 with Arrow 2.2.3 takes `fun g():
  Raise<String> = this` there, run 24 Nov 2026). Not taken: holding `either { }` and a
  bare `this` alone, which left `db.tx { "$this" }` and `this.let { "$it" }` answering
  otherwise than Kotlin. When built, `examples/` held no `this` inside an
  `either { }`, and the tests three, each a receiver (`this.raise`, `this.ensure`,
  `this.ensureNotNull`).

## An area with no booking under it is cased by hand (DEV-1212), 24 Nov 2026

- **An area with no booking under it gets its cases by hand** (Greg's ruling of 24 Nov
  2026 on DEV-1171; `doc/porting.md`, beside the rule of DEV-1162 that a newly ported
  area's cases come from a generated world): a deviation by name, each planted bug
  with a case that sees it. Not taken: a world of its own for each such area, which
  costs what the first did for one to three bugs apiece. Reopens when a generated world
  can draw such an area.

## The booker's prelude names (DEV-1216), 24 Nov 2026

- **`maxOrNull` and `sortedByDescending` order as `sortedBy` does**, through one
  `compare`, and `kogo check` refuses them on the same types (`sort-key`): `maxOrNull`
  also on an element that may be null, which kotlinc refuses too (a `T?` is not
  `Comparable`). For a `Double`, Kotlin's `maxOrNull` is `Math.max` and gives what
  `compare`'s order gives: a NaN wins, and `0.0` beats `-0.0`, seen in `mise run kotlin`.
  So Kogo matches Kotlin there rather than refusing a `Double`. Not taken: an overload
  for each element type, as `sumOf` has.
- **A `Set`'s `+` and `-` are three overloads each**: an element, a `List` and a `Set`.
  Kotlin's take an `Iterable`, which Kogo has no type for. Not taken: an element and a
  `List` alone, which leaves `roles + otherRoles` written `+ otherRoles.toList()`.
- **A `Set`'s `+` or `-` of one element that is a `List` or a `Set` is refused**
  (`set-operand`), judged by the operand's own type, so a `Set<List<Long>?>` is held too:
  kotlinc 2.4.21 reads `setOf(xs, ys) - xs` through `minus(elements: Iterable<T>)` with
  `T` as `Any`, giving `[[1, 2], [3]]` where removing `xs` itself gives `[[3]]`, and
  `s + xs` gives `[[1, 2], [3], 1, 2]` (run 24 Nov 2026). Kogo has no `Any`, so the
  check sits at the one place the two choose apart. `setOf(xs)` says it in both. Not
  taken: picking the collection overload as Kotlin does, which gives a `Set<Any>` Kogo
  cannot type.
- **A map's `keys` shares the map's keys** (`Map_Keys`): a `Set`'s `+` and `-` build
  their own, as everything that adds to `ordered` already must.
- **`!in` stays out**, as the brief allowed: DEV-1184, the check a widening of the
  subset brings, is about 350 code lines, far above the brief's 20. `!(x in c)` says it.
  Reopens with DEV-1184.

## Five faults DEV-1198's trials found, mended (DEV-1225), 25 Nov 2026

- **A body that is not UTF-8, or holds half of a surrogate pair, is a 400** (spec 15.4):
  `encoding/json` reads either as U+FFFD before `rpc`'s reader sees the string, so
  `caf\xe9` was stored as `caf�` and `"a\ud800b"` as `a�b`, both answered 200 (DEV-1198's
  trial T1). `readBody` keeps the bytes it decoded and asks `utf8.Valid`, then walks
  each `\u` escape for a surrogate without its other half. The error names the input,
  not a key: the walk is over the text, before any key is read. Not taken: decoding with
  `encoding/json/v2`, which refuses both itself and is still behind `GOEXPERIMENT` in Go
  1.27; naming the key, which needs a decoder of our own. Settings are left as they are:
  a file the operator writes, which no caller reaches.
- **A failed call is logged with its status and the length of the body read, never the
  body** (spec 12, `kogo.http`), the lead's call on DEV-1198's trial T8: a 422 echoing a
  person's email and birth date was logged whole at WARN. It holds for every status
  and an `Unreadable` 2xx alike, as a key `bytes`, so one rule is stated and no status
  is looked at. It closes `doc/work.md`'s open question of what of a body is safe to
  log, and reopens Q9 (18 Nov 2026), settled again as the next entry has it. Not taken: logging
  only the keys the `Service` names, a new thing for an author to write; the length of
  a 3xx's and a 4xx's alone, which keeps a rule by status for no reader.
- **A decline's code and request id are stored on the charge's row, not logged:
  `doc/charge.md` Q9 is settled again as b** (Greg, 25 Nov 2026), `Act.Refused(words,
  detail)`, with the runner storing `detail` in `last_error`. With no body logged, the
  log was no longer a home for them, and nothing in the operator-money designs or the
  schema stored one; `doc/work.md` had already said on 18 Nov that a logged body may
  echo what was sent. It is built with the charge's port, not in DEV-1225, which adds no
  code to `Act`. Not taken: taking the length-only log back out and keeping Q9's a, the
  body logged in Go.
- **`rt.Equal` compares two `ByteArray`s by identity** (spec 3), Kotlin's own answer,
  where it panicked behind a type parameter, in `listOf`'s `contains` and in `setOf`
  (DEV-1198's trial T2, row 56: a caller's data could reach a 500). Identity is the
  same backing array and length; two arrays of no bytes are equal, since Go gives
  them no address to tell apart, where Kotlin's two made apart are not, and the same
  empty one must equal itself. `bytes-equality` stays where the checker sees one. Not
  taken: comparing the bytes, which Review 1 on PR 103 refused for answering `true`
  where Kotlin answers `false`.
- **`examples/25_reply.kg` sets a token, `randomString(32)`, as its cookie**, not the
  caller's name, which answered 500 for `Zoë`, `Ann "A"` or `a;b` (trial T9, row 58):
  a cookie HTTP cannot carry still panics, and the example is the program an author
  copies. The driver prints the token as `<token>`, since it differs every run. Not
  taken: a session's row as `28_session.kg` keeps one, more than the example is about.
- **An id that is empty, `.` or `..` is `NotSent` from `ask` and `perform`**, naming
  it, `an id in a path is not ".."`, logged as a failed call, and nothing is sent
  (spec 12; trial T9, row 60): an id from a caller or a row reached a panic, a 500 no
  program could ask about first. The endpoint carries why it cannot be sent, in a
  field `==` does not compare, so `lookup` and `action` still give a value and the
  call is where the failure is, as for any other that never left. A method, a
  `before`, an `after` or a written part that is wrong still panics: the author wrote
  each. Not taken: `lookup` and `action` giving an `Either` or a null, which every
  caller unwraps for the rare id.

## A second outer join in a nullable nested data class (DEV-1211), 24 Nov 2026

- **A column carries the outer joins that can null it** (`Column.Joins`, which replaces
  `Outer`), read from `varnullingrels` at each query level `source` passes through,
  outermost first and in range table order within a level, so two columns nulled alike
  have equal lists. A join is keyed by the range table indexes of the subqueries it lies
  in and its own, `2.3`, and a full join by the side the reference lies on too, `5l` or
  `5r`, since each side is nulled where the other has no row (the Code review of PR 190,
  Fix 2). Not taken: naming a join by the aliases on its nullable side, which the first
  attempt did, since a full join's two sides, or an alias reused under a join alias,
  share a name while nulling different columns.
- **`source` steps through the casts `notNull` steps through**, at each level, so that
  `d.driver_id::text` has `d`'s join, as it is `Joined` through it (Fix 1); `notNull`
  lost its own cast cases with that. A column `Joined` but with no `Joins`, as
  `coalesce(d.driver_id, d.tenant_id)`, is one whose joins `kogo check` cannot follow:
  it tells the class where no column has joins, and is refused, with a message that
  names no join, beside one that has. Not taken: following `coalesce`'s arguments,
  which is more analysis than the case needs.
- **The class is told by its column with the fewest joins, then the one with the lowest
  key, which is the join the statement writes first, then property order** (Fix 3).
  Each other one with other joins gets `sql-nullable`. Comparing happens once the
  class's `fill` ends. Fewest alone, the Review's rule, is right for a subquery
  (`[3]` against `[3, 2.3]`), but in `b left join tenant t … left join tenant_driver d`
  `t.id` and `d.driver_id` have one join each, and property order would keep `driverId`
  and refuse `id`, whose advice, followed, makes a shop with no driver read as no shop.
  Not taken: the first column in property order, the first attempt's, for that reason.
  Keys compare element by element as numbers, so `2.3` (a join in subquery 2) comes
  before `4` (the lead's Ruling, 25 Nov 2026). Not taken: by length and then as text,
  which put `4` first and refused `id` over a subquery, the same wrong advice.
- **`sql-nullable` names the column that tells the class, not the joins**: "column
  shop_driver_id may be null through another outer join than shop_id's, where the class
  is there: make Shop.driverId a Uuid?" (the lead's Ruling on Fix 4, 25 Nov 2026, over
  the Scope's "naming the two joins' tables"). The statement shows both columns, and the
  key gives the names nothing else to serve. Not taken: keeping the names beside the
  key, about +5 code.
- **`"name!"` takes part** in the comparison, as in the absence: an asserted column with
  other joins would still tell the class there where its own join found none, and panic
  naming another column. Not taken: leaving it out of both, which changes what tells a
  class whose only such columns are asserted.
- **The class is absent by the columns that fill its properties that may not be null**,
  no longer also by those of its `T?` properties null only through an outer join. The
  refusal's own advice needs it: over `left join tenant t … left join business c on c.id
  = b.id`, `Store(id: Uuid, owner: String?)` from `t.id as store_id, c.legal_name as
  store_owner` panicked on a business with no tenant, since `&&` found the owner there.
  About 1 code / 13 test lines beyond the Scope. Not taken: leaving it, which keeps a
  panic `kogo check` now steers authors into.
- **The rule compares only within one nullable class filled by prefix**; a nullable
  class it holds has its own joins, and a whole row (spec 10.5), a CTE, a view or a union
  is left as it was (the Scope's Not here).

## The SQL pass's smaller faults from the stress run (DEV-1177), 25 Nov 2026

- **A foreign table's `NOT NULL` column is nullable**, and so is one of a table that
  reads a foreign child's rows (inheritance or a partition), unless read with `only`:
  Postgres does not enforce a foreign table's `NOT NULL` (`create foreign table`, "Notes"),
  so it is the word of whoever made the table, and `"name!"` is how an author gives that
  word in Kogo. The fault lies in `validNotNull`, so a whole row's fields follow it too.
  Not taken: refusing a statement that reads a foreign table, which leaves an author no
  way to read one that Postgres serves, where nullable leaves `"name!"`. Tested on a
  foreign server with no wrapper behind it, `kogo_none`, which `mise run testdb` makes as
  the superuser: Postgres prepares a statement on its tables and never runs one.
- **An empty literal, or one of comments alone, is `sql-empty`** at the literal. Postgres
  sends no parse tree for it, as for a pooler that drops the tree; the two are told apart
  by preparing `select`, which has one, only when the tree is missing. Not taken: reading
  the literal for a token, which needs Postgres's lexer for comments and `;`.
- **`$cart.id`, where `cart` is a data class, is told to write `${cart.id}`**, whatever
  Postgres would make of the dot: `$cart.name` too, which Postgres reads as a cast to
  `name` (the lead's ruling of 25 Nov 2026 on PR 194). No parameter is a data class
  (spec 10.3), so this changes a message and no refusal; it needs a name after the dot,
  so `$cart."id"` keeps Postgres's 42809. It replaces this PR's first reading, a hint on
  Postgres's 42809 alone, which missed `$cart.name`. `$s.text` on a `String` stays the
  cast it is. Not taken: refusing every `$name.` in the literal, which refuses `$s.text`
  and so changes what `kogo check` refuses.
- **A table dropped and made again under a live connection is not mended here**: since
  DEV-1194 a whole row is read by its fields' names and no composite type is loaded, so
  that read no longer panics. `Tx_Known` still holds an array type Postgres does not
  ship, and since DEV-1208 an array of a domain, by the oid it loaded; a domain dropped
  and made again keeps the old one on that connection. That is a change to the schema a
  program was checked against, which Kogo does not promise to follow (DEV-1195, spec
  10), so nothing changes for it (the lead's ruling of 25 Nov 2026).
- **`syntax`'s example package is `example.ops`, not `cusoon.model`**, in the message for
  a file with no package line and in `File`'s comment (the lead's ruling of 25 Nov
  2026): a diagnostic every user reads names nothing of cusoon2, while `examples/` and
  `cmd/kogo/testdata/driver.go` keep theirs as a worked example. Not taken: an issue of
  its own.
- **A property whose column name passes 63 bytes is `sql-column-missing` naming the
  limit**, and the column of that name cut to 63 bytes, which Postgres gives for it, is
  taken as that property's, not also reported unused. Not taken: leaving the unused
  report, whose advice is to add a property of the cut name.

## A rule of the data written twice goes to the schema (DEV-1227), 25 Nov 2026

- **A port that would write an expression over a row's own columns a third time, or
  hold in code what a constraint could, names the schema change instead** (Greg's
  ruling of 25 Nov 2026, met in DEV-1214's port, which wrote `split_part(domain, '://',
  2)` twice more since a list's check cannot call the function that held it): a
  paragraph of `doc/porting.md` after "Mend the Kotlin first, never the port", pointing
  to cusoon2's `AGENTS.md`, "Backend", where DEV-1226 puts the rule in full. Postgres
  holds what is true of the data; Kogo holds what is decided. Not taken: a ninth
  principle in `doc/design.md`, whose principles settle questions of the language,
  where Kogo checks nothing of this seam. Reopens if Kogo comes to check that seam.

## The clerk starts the merge check before it reads (DEV-1236), 25 Nov 2026

- **The head whose fix commits the clerk reads is `origin/<branch>` taken before the
  check starts**, and the read is `git log -p <the Review's sha>..<that head>`: the
  check may push a merge of the base while the clerk reads, and a read of
  `..origin/<branch>` fetched after it would take in the base's commits and leave no
  head to hold `pass <sha>` against. Not taken: fetching after the check ends, which
  waits for the check before the read and so saves nothing.

## emit's tests run in parallel (DEV-1241), 25 Nov 2026

- **`DATABASE_URL` is set once, in emit's `TestMain`**, and `emit()` reads it from
  there; every program a test builds now has it, where before only one with a sql
  literal did, and none reads it unless it opens a database. `t.Setenv` panics in a
  parallel test. Not taken: setting it on the program's `exec.Cmd` in `build()`, which
  needs the URL worked out there as well as in `emit()`, so a line or two more.

## Side by side in dev and CI only (DEV-1252), 26 Nov 2026

- **Go and the JVM serve side by side in dev, CI and agent runs only;
  staging is stood up once the whole port is done, and staging and
  production get the finished system once** (Greg, 26 Nov 2026),
  restating DEV-930's "piece by piece, never one switch" in
  `doc/roadmap.md`. DEV-930 was written for a site with users, where a
  list moves in its own release and a rollback is a deploy; nobody uses
  the site before the port is done, so that was robustness nobody
  needs. Fallen away: nginx's route from the release (cusoon2 PR 1646,
  closed; DEV-1219 cancelled), a queue moved on a box, Go dark beside
  the JVM on staging, an area's weeks in production before its Kotlin
  goes. Kept: the comparison, Kotlin first, and the recorded answers
  (DEV-894), now the only guard against a wrong Go answer at launch;
  the recorded answers since reversed (7 Dec 2026, DEV-1543, at the end).
  Not taken: DEV-930 as it stood. Left open for Greg, in the roadmap's
  Open: the frozen formats, the per-queue lock, and what row 20 now
  means. Reopens if users come onto the site before the port is
  complete.

## Rerun once on a unique violation (DEV-1278), 26 Nov 2026

- **Every transaction Kogo opens reruns once on a unique violation
  (23505), at SERIALIZABLE and at READ COMMITTED; a second in one call
  is a panic** (Greg, DEV-1276's guide). A write that tested the key
  can still meet 23505 when the other writer did not read it, as an
  `insert ... on conflict do nothing` does; on Postgres 18.7 that is
  23505, not 40001, at both levels. Run again, the test sees the other
  row and the operation answers in words. Not taken: Postgres's
  protocol of every writer checking first (a convention, and the
  writer who skips it is not the one who panics); a lock demanded of
  every writer (at SERIALIZABLE it adds nothing); accepting the panic;
  a refused statement as a value outside tests; `merge` or `on
  conflict do update` (both still give 23505 on a key they do not
  name); 23P01 (no exclusion constraint yet: add it with the first),
  23503 (at SERIALIZABLE a foreign-key race is already 40001), check
  and not null; more than one rerun. A test's transaction still runs
  once (`RolledBack`). Reopens if a program meets a second 23505 that
  is a race and not a bug.
- **The first 23505 goes through the caller's `again`**, so the
  server counts it among the request's reruns and does not rerun a
  request whose time has run out; `db.tx` at READ COMMITTED says yes
  to it beside 40P01. Not taken: the brief's sketch, which reruns it
  before `again` is asked and so neither counts it nor sees the
  deadline, which the brief's own bullet asks for.
- **The tests**: the server's three are `TestUniqueRerun`, with a
  table of their own, not rows of `TestHandler`, whose counts of
  requests and reruns would all move. In the SERIALIZABLE race the
  insert is a `db.tx(serializable = true)` that the update's first
  attempt runs between its test and its update, not a second request
  stepped by channels: the order is then certain. Not
  taken: stepping two requests, which needs a hook in each.

## A Set's `none` and the operator `!in` (DEV-1283), 26 Nov 2026

- **`!in` is Kotlin's form, `a !in c` meaning `!(a in c)`**: approved
  on DEV-1146 (the lead's call 3, 24 Nov 2026) and built on Greg's word
  of 27 Nov 2026, for the booker's write check (`state !in states`).
  `!is` stays refused. Reopens if `!is` is wanted too: it was, in an
  expression, by Greg's ruling 3 on DEV-1813 of 16 Dec 2026, built by
  DEV-1822 (`doc/plans/checker-port.md`, C3).
- **The parser makes `a !in c` the tree `!(a in c)` gives**, a `Unary`
  `!` over the `Binary` `in`, so the checker and the emitter learn
  nothing for it. A `when` branch `!in a..b` is a `Cond` with `Op`
  `"!in"`, and the checker and the emitter treat it as `in` negated:
  the subject is read once, so it cannot be rewritten into an
  expression that names it. Not taken: a `Binary` `"!in"` (every pass
  that knows `in` would learn it), or a `Not` flag on `Cond` (a field
  for one case).
- **`!in` is one token only with nothing between `!` and `in`**, as
  Kotlin's lexer has it; `a ! in c` is refused with "write !in, with
  no space", and `kotlin/refused/not-in-space.kg` checks that kotlinc
  refuses it on the same line. `!inside` stays `!` before a name.
- **A `Set` gains `all` beside `none`**: a `List` had both and a `Set`
  neither, and the issue asks for `all` where a `Set` lacks one a
  `List` has. A `List` has no `any`, so neither gets one. Not taken:
  `none` alone.

## SQL as Go raw strings (DEV-1284), 26 Nov 2026

- **A statement is emitted as a Go raw string whenever
  `strconv.CanBackquote` takes it with its newlines removed**, and
  quoted as before otherwise. That call refuses a backtick, a `\r`
  (Go drops it from a raw string), a byte order mark and a NUL (Go
  refuses both anywhere in its source; checked, `invalid BOM in the
  middle of the file`), invalid UTF-8 and other control characters.
  Not taken: `strings.ContainsAny(sql, "`\r")` as the issue had it,
  which lets a byte order mark through into Go that does not build.
  All 36 statements in `examples/` now come out raw, with
  the same bytes as before, compared literal by literal.
- **A statement with newlines is raw too, and a `/*line*/` directive
  after its closing backtick names the call's line again.** Every
  read has a newline, since the wrap ends its statement with `\n) _`
  (sqlpass), so quoting multi-line statements would have left the
  issue's own example quoted. Go counts the newlines inside a raw
  string, so without the directive the parameters after it, and the
  call's close, would be traced to a later line (`TestLine` checks
  one). That holds for a write; in a read the reader comes between
  the directive and the call's close, and its lines carry their own
  directives. The lines after the first start at column 0, with no
  directive, which no position needs: they are inside the string.
  gofmt parses the result and leaves the string as it is. Not taken:
  quoting multi-line statements, which keeps every read escaped; a
  concatenation of one raw string per line, which adds an operator
  and a directive per line of SQL. Reopens if a trace names a line
  that is wrong around a statement, or the emitted Go is run through
  a tool that moves comments inside a call.

## `kogo.math` and `roundToLong` (DEV-1299), 27 Nov 2026

- **`sin`, `cos` and `asin` are Go's `math.Sin`, `math.Cos` and
  `math.Asin`** (Greg, 24 Nov 2026, on DEV-1146: Kogo does not fight
  Go on floating point). `PI`, `sqrt`, `roundToLong` and the
  arithmetic are Kotlin's to the bit. `mise run kotlin` keeps the
  three as a difference, rounding each number in both results to ten
  significant digits. Of its 250 inputs each, `sin` differed on 71,
  `cos` on 68, `asin` on 30 and the great-circle case on 242 (its
  fixed Melbourne to Sydney distance by one unit in the last place).
  The largest: `asin` 536 units in the last place (7.6e-14 of it),
  of an argument near 1; `cos` 37 and `sin` 25, of an argument past
  10^9; one unit for `sin` and `cos` of an ordinary one. So the spec
  says "in its last digits" where DEV-1146 said "in the last place",
  from a probe of `sin` and `cos` alone (lead's Ruling, 27 Nov 2026);
  these figures stay here, since they are one machine's measurement
  and Go promises no bound. Not taken: Java's tables, or a `sin`
  written in Go; the measured bound in the spec.
  Reopens if a program needs more than twelve digits of one of them,
  or a comparison of a port meets a result that rounds apart.
- **`PI` is a top-level `external val`**, `var PI = math.Pi` in Go.
  The checker and the emitter already had the form: a top-level val
  needs no value when it is external, and a program reads it as it
  reads any package's val. A Go variable and not a constant, since
  Go works a constant expression such as `PI / 180.0` out exactly
  where Kotlin divides two `Double`s. Not taken: a `const val` in the
  prelude, which reads the same and would let a binding hold a body.
- **`import kotlin.math.sin` says to import `kogo.math.sin`
  instead**, as for `java.time`.
- **`roundToLong` is `floor(d)`, plus one when `d - floor(d)` is at
  least a half**, then `toLong`'s ends. The subtraction is exact for
  every `d` but a negative above -1, where its rounding cannot cross
  the half; `floor(d + 0.5)` is wrong for 0.49999999999999994 and
  past 2^52, and `math.Round` for a negative tie. No product is
  followed by an addition. NaN panics with Kotlin's words, `Cannot
  round NaN value.`
- **The check's ten new Double edges** (the ties, 0.49999999999999994,
  1 and the next Double, 2^52 and its neighbours, 2^53 + 2 and the last
  Double below 2^63) are all in the first inputs' walk, now 43 long.

## real and character(n) (DEV-1296), 27 Nov 2026

- **`real` maps to `Double` and `character(n)` to `String`, read and
  sent, as spec 10.4 states** (Greg, 27 Nov 2026, on DEV-1290's
  research). A `Double` out of a `real`'s range is stored as an
  infinity or 0 where Postgres's cast refuses, as Kotlin's `toFloat()`
  rounds it, so it is allowed; a `character(n)` is read padded, as
  JDBC gives it to Kotlin. Not taken: a `kogo check` error on a
  `real` parameter asking for `$x::float8`, which refuses what Kotlin
  does silently; migrating such columns to `text` and `double
  precision`, which suits cusoon2 but not a schema that cannot
  migrate. Reopens if a program depends on Postgres's refusal for a
  `real`, or pgx changes how it encodes a `float64` for a float4
  (`TestRealAndCharacter` would fail).

## A LocalDate and a LocalTime on the wire (DEV-1302), 27 Nov 2026

- **A `LocalDate` and a `LocalTime` cross the wire, each as its text,
  and the reader refuses one that does not read with its own 400**
  (Greg, 27 Nov 2026). It replaces the form of his ruling of 24 Nov,
  a date's text, an hour and a minute, whose reason the parts could
  not give: a `String` holds `2026-02-30` and an `Int` holds 24, so
  each operation would have had to refuse them. Not taken: the parts
  with a refusal in each operation; one string of a local date-time.
  Every other type of `kogo.time` stays a compile error there.
  Reopens if a caller must send a moment (an `Instant`) or a length
  (a `Duration`), or if a page sends a date outside the form.
- **The reader matches a pattern of ASCII digits and then checks each
  field's range itself** (spec 15.4 gives the forms). Not taken: Go's
  `time.Parse`, whose layouts are not java.time's and would each need
  checking for what they let through. `mise run kotlin` holds both to
  java.time (`kotlin/wire`).
- **An answer writes any `LocalDate` as `toString()` does**, sign and
  all, though the reader refuses `+10000-01-01`: one outside the form
  can only be made by the program (`plusDays`) or read from Postgres,
  and is no caller's fault. Not taken: a panic for one, as for a
  `Long` past 2^53, which would make a date that Postgres holds, as
  `-0001-01-01`, a 500.
- **The error says the form**: `input.day is not a LocalDate, a day
  written YYYY-MM-DD`, `input.at is not a LocalTime, written HH:mm,
  HH:mm:ss or HH:mm:ss.SSS`, where a `Uuid`'s says only `is not a
  Uuid`. Not taken: the `Uuid`'s bare form, which leaves a caller to
  guess which of a time's forms is wanted.

## The pricing's names (DEV-1300), 27 Nov 2026

- **A `Map`'s `values` is left unbound**, since Kotlin's is a
  `Collection` and no port calls it: the pricing's Kotlin does not, and
  the one read in cusoon2, in `rpc/typescript.kt`, is replaced by
  `kogo ts` (Greg's ruling on PR 212). Not taken: a prelude type
  `Collection<out T>` with `toList()` alone and `==` refused (this PR
  at `d921117`, reviewed and sound, about 20 code lines), and a
  `List<V>`, which answers `==` and an index differently from Kotlin.
  Reopens with a port that must read a map's values and cannot be
  written with `keys` or the list it grouped.
- **`max` and `min` are an overload each for `Int`, `Long` and
  `Double`**, in the prelude with no import, as `abs` is, and Go's
  `max` and `min`, which are Java's `Math.max` and `Math.min`: a NaN
  wins and `0.0` is above `-0.0`. Not taken: `kogo.math`, which Kotlin
  has them in, since spec 12 lists them with `abs` under Numbers.
- **`minOrNull` is `maxOrNull` turned round, but that a NaN wins**, as
  Kotlin's `minOrNull` of `Double`s is `Math.min`; `compare` alone puts
  a NaN last. It takes what `maxOrNull` takes (`sort-key`).
- **`plusSeconds` takes `java.time`'s steps**: the seconds are added to
  the local date and time at the old offset, which is then read back
  at the zone's offset for that moment, so it panics where java.time's
  does with its message (`Invalid value for EpochDay`, since a
  `LocalDate`'s range is checked before an `Instant`'s). Spec 12's list
  of the functions that panic so names it. Not taken: `Instant.plus`
  and `atZone`, the same moment in range, and `long overflow` where
  java.time names the day.

## A ready PR left behind by a merge is caught up (DEV-1310), 28 Nov 2026

- **A `Checked:` is covered as well as a `Ready to merge:`**. `lin
  clerk`'s CI watch reads only the issue's newest event (`ready` in
  cusoon2's `mise-tasks/linear-clerk`). So once the catch-up's
  `Start:` is newest, the watch stops: no `Ready to merge:`, no
  `Failed:`, and no review request for the old sha. The Fix's
  `Fixed:` goes to Merging, whose `Checked:` starts a new watch. Not
  taken: `Ready to merge:` alone, which would leave a PR checked
  just before the merge to reach Greg's inbox unable to merge.
- **When GitHub's `mergeable` is `UNKNOWN`, git answers**, with
  `git merge-tree --write-tree origin/renew origin/<branch>`, which
  exits 1 on a conflict and needs no wait. Not taken: waiting for
  GitHub, which costs the clerk a loop for something git knows
  already. Also not taken: running `lin merge-check` on an unknown
  PR, which merges `renew` into a PR that is only behind and pushes
  it, giving it a new sha, a second Cloud CI and a second review
  request.
- **Two clerks after one merge start one catch-up.** The poller
  can start the clerk twice for one merge: once for the `Ready to
  merge:` whose PR merged and once for the issue turning Done. The
  second clerk finds the caught-up issue's newest event is now the
  `Start:`, so it takes nothing.

## The names the pricing's port wrote around (DEV-1314), 27 Nov 2026

- **A `List`'s `plus` of one element stays unbound** (the lead's
  Ruling on PR 214's Review, item 6), and spec 12 says a `List` takes
  a `List` after `+`, not yet an element: `xs + listOf(x)` until the
  element form goes into spec 12 with its binding. A second `plus` on
  `List` makes the emitter spell both in full (`emit/names.go`), so
  the `List_Plus` that every program with a `list + list` emits today
  becomes `ListT_Plus_ListT`: cusoon2's committed Go moves, which
  needs its re-emit beside this PR, where the issue had one PR adding
  forms. Kotlin also reads `xs + ys` on a
  `List<List<T>>` as the elements of `ys`, so it needs a check like a
  `Set`'s `set-operand`. Not taken: bind it here and re-emit cusoon2
  in a second PR now, or never bind it and say so in spec 12. The
  follow-up is DEV-1316, in Backlog until the port is code complete,
  with the other changes to existing emitted Go.
- **A `Set` gains `isNotEmpty` with `size` and `isEmpty`**, its
  sibling on `List`, and a `Map` gains the same three (the Review's
  item 2), each a line over its keys; the other names of spec 12's
  Collections line that a `List` has and a `Set` lacks (about thirty)
  are each a line, but together are no line or two and no port calls
  them: they come as a program needs them. Not taken: all of them now.
- **`Instant`'s `compareTo` gives `java.time`'s `Int`**: the seconds'
  order, else the difference of the nanoseconds, as Kotlin's call
  answers. Its `< <= > >=` go in spec 12's Time line, as section 14
  has no row for `Instant`. Not taken: -1, 0 or 1, which only the
  operators would hide.

## A cusoon2 Fix merges `renew` before it pushes (DEV-1320), 27 Nov 2026

- **Every cusoon2 Fix brief carries the line, not only a port's.**
  The merge and the `Fixed:` naming the `renew` it merged go in every
  one; the re-emit, `kogo/run.sh` and leaving `kogo/go/go.mod` alone
  only in a port's. Not taken: the line for ports alone, since the
  merge check merges `renew` itself into a PR that is no port only
  when the merge is clean, and a Fix that merges first meets any
  conflict while it can still settle it.
- **A local Fix does not get the rule.** Its phrase is "Fix DEV-NNN" and
  nothing after it, so there is no brief to carry it; the session reads
  the Fix step of the shared Workflow, which this issue does not change.
  A port's cusoon2 PR it leaves behind can get the merge check's `fix:`,
  a second run. Not taken: a line in the shared Fix step, which changes
  `CLAUDE.md` and cusoon2's `AGENTS.md` the same day and is outside this
  Scope; it is the follow-up if local cusoon2 Fixes go behind often.

## The `java.time` names of Google's routes (DEV-1329), 28 Nov 2026

- **`DayOfWeek` is an enum of the prelude**, `prelude/time.kg`, whose
  Go is written by hand beside the rest of `kogo.time` as `SameSite`'s
  is beside `kogo.rpc`: `==`, a `when` over it and its text come as
  any enum's do, and so do `name`, `entries` and `valueOf` (spec 3.3),
  which mean what Kotlin's do on `java.time`'s enum, but for
  `valueOf`'s message, which names `kogo.time.DayOfWeek` where
  Kotlin's names `java.time.DayOfWeek`: a `kept` difference in the
  check against Kotlin. Not taken: an external class with constants on
  its object, which the checker has no form for and which would lose
  the exhaustive `when` that Kotlin gives a Java enum.
- **A `DayOfWeek` does not cross the wire.** As an enum the checker
  would let it on, and `kogo ts` has no TypeScript for a `kogo.time`
  type other than the two dates, so the checker refuses it as spec
  15.4 already says of any other type of `kogo.time`: one line. Not
  taken: let it cross as its constant's name, which needs `kogo ts`
  and the server's table of enums to learn a prelude enum, for no
  program that asks.
- **`withHour` and its three find the moment by the offsets 18 hours
  either side of the local time**, the bounds of any offset, so a
  change of offset near it is found without walking the zone's rules.
  Two changes inside those 36 hours would be missed; a scan of the tz
  database's zones from 1850 to 2040 found none, and past that each
  zone's rule changes at most twice a year. Not taken: Go's
  `time.Date`, which in the hour a change skips or repeats does not
  say which offset it takes.

## The collection names the routes port wrote around (DEV-1335), 28 Nov 2026

- **`contains(other, ignoreCase = true)` folds as DEV-1332's
  `equals(other, ignoreCase = true)` does**: one character at a time
  by code point, equal as it is, upper-cased, or upper- and then
  lower-cased (Java's `equalsIgnoreCase`), tried at each character of
  the receiver as Kotlin's `regionMatches` is. So `İ` and `ı` hold a
  place of `i`, a final `ς` one of `σ`, and `ß` none of `ss`. Like
  `equals`, it has no default for `ignoreCase`: without it, it is the
  `contains(other)` there is. Both call one Go function,
  `sameLetter`, so the two cannot fold apart. Not taken:
  `lowercase()` on each side, the port's stand-in, nor
  `strings.EqualFold` over each window, for the reasons DEV-1332's
  entry gives.
- **`minBy` on an empty list panics with `List is empty.`**, the
  message of `first`, where Kotlin's `NoSuchElementException` has
  none; the check against Kotlin gives it no empty list. It keeps the
  first of the least keys, orders them as `sortedBy` does, and, as
  Kotlin's, calls the selector on no lone element. Not taken: a panic
  with no message, which says nothing to whoever reads the log.
- **A `Map`'s entries are left out.** Spec 6's `for ((k, v) in map)`
  is checked already, but the emitter refuses a `for` over a `Map` or
  a `Set` (`not-yet-emitted`). Emitting it is a change to the
  emitter, which the issue's Scope leaves out: the handoff's Next step
  sizes it. Not taken: Kotlin's `Map.toList()`, a prelude line the
  port could use, which the Scope did not name.

## `String.isEmpty`, `equals(ignoreCase)` and `List.minus` (DEV-1332), 28 Nov 2026

- **`equals(other, ignoreCase = true)` is Java's `equalsIgnoreCase`
  written out**, which Kotlin's calls: the same length, and each
  character equal as it is, upper-cased, or upper- and then
  lower-cased, compared by code point as Java 16 and later compare a
  surrogate pair. Not taken: Go's `strings.EqualFold`, which folds by
  Unicode's simple case folding and holds `İ` and `ı` equal to no
  `i`, where Java holds each equal to `i` and `I`, and the other way
  holds `ΐ` U+0390 and U+1FD3, `ΰ` U+03B0 and U+1FE3, and `ﬅ` and `ﬆ`
  equal, where Java holds each pair unequal, so EqualFold plus a case
  for `İ` and `ı` would not match either; nor `lowercase()`
  on each side, which tells a final `ς` from `σ`. The check against
  Kotlin compares a table of such letters, `caseFold`.
- **`equals` takes a `String` receiver and no default for
  `ignoreCase`.** Kotlin's is `String?.equals(other: String?,
  ignoreCase: Boolean = false)`, but Kogo refuses a nullable receiver
  (`nullable-receiver`), so `a?.equals(b, ignoreCase = true)` is
  `null` where `a` is; and without `ignoreCase` it is `==`, which a
  program writes. Not taken: the default, which adds a second way to
  write `==`.
- **`String.ifEmpty` does not get its form with a nullable default
  yet.** Beside the present one, `s.ifEmpty { "x" }` fits both and is
  `ambiguous-call`, as spec 5.2 ranks no candidate above another, and
  the two share a Go name, so each is spelled in full and every call
  of the present one moves from `String_IfEmpty` to
  `String_IfEmpty_ToString`. The issue left which to keep to Greg:
  the handoff's Next step says what holding both takes.

## A `for` over a `Map` and a `Set` (DEV-1338), 29 Nov 2026

- **It walks in the order spec 12 already states, insertion order**,
  so the spec needs no sentence for it: a `for` ranges over the keys
  of a `Set`, or the entries of a `Map` as `Pair`s, through
  `Set_Elements` and `Map_Entries`, Go names the emitter calls and no
  binding names. The check against Kotlin walks maps built by
  `associate` and sets built by `toSet` on its random lists. Not
  taken: a range over a Go map, whose order Go makes random.
- **`for (e in map)` is refused (`destructure`); `for ((k, v) in
  map)` is the form.** The checker typed `e` as a `Pair`, where
  Kotlin's is a `Map.Entry`: `"$e"` reads `(k, v)` in one and `k=v`
  in the other, and `e.first` is `e.key`. The check against Kotlin
  found it. Spec 6 names only the destructured form, and now says so.
  Not taken: a `Map.Entry` type with `key`, `value` and Kotlin's
  text, which nothing has asked for.
- **Example 20, the loops' example, gains `feeSummary`** rather than a
  new example: it holds both forms, and the driver checks their order.

## `Triple` in the prelude (DEV-1339), 29 Nov 2026

- **`Triple` is a prelude name, with Kotlin's meaning** (the lead, 29
  Nov 2026): it is Kotlin's own, and a port that returns three things
  otherwise nests a `Pair` in a `Pair` and takes it apart twice
  (cusoon2's `placeSuggest`). G7 of DEV-1146 had it written the longer
  way; Greg's rule of 29 Nov, that a gap a port wrote around is filled
  when found, reopens that for it. It follows `Pair` everywhere and
  adds nothing `Pair` lacks: `first`, `second`, `third`, Kotlin's
  text `(a, b, c)`, `==` by value, destructuring, widening by
  `Triple_widen`; no `toList`. Not taken: the nested `Pair`.
- **`Triple(a, b, c)` is an `external fun` named as the type**, as
  `Regex(pattern)` is, since spec 13 lets no Kogo code construct an
  external class; its Go name is `Triple_fun` (DEV-1660), as the emitter
  spells it. Not taken: a `data class Triple` in the prelude, which
  could not carry `out` (spec 13 allows it on an external class alone)
  and would print as a data class does, `Triple(first=1, ...)`, where
  Kotlin's prints `(1, x, 2)`.
- **The wire and SQL refuse it as they refuse a `Pair`, with no code**:
  both admit named types one by one, and an external class is not
  among them. Spec 15.4's list now names it.

## `forEach` on a `Set` (DEV-1344), 29 Nov 2026

- **`Set.forEach` is a prelude name, with Kotlin's meaning** (the lead,
  29 Nov 2026): it walks in insertion order, as a `for` does.
- **Spec 12 is unchanged**: its list already names `forEach` among the
  collections' names, with no receiver, and the declarations say which
  take it. Not taken: a sentence naming the `Set`, which `filter`,
  `none` and the other names both have do without.

## Two `_` in one block (DEV-1340), 29 Nov 2026

- **A `_` declares nothing, so any number stand in one block**, as in
  Kotlin (the lead, 29 Nov 2026): spec 11 already says a `_` works as
  Kotlin's, so `spec.md` is unchanged. Reopens if a form with `_` that
  kotlinc takes is refused here.
- **Reading `_` is refused with `underscore`** (DEV-1340's Handoff),
  where the checker let it through before. kotlinc's own message is
  the generic "unresolved reference '_'", so the dedicated code is for
  rule 4, saying what to change, not to match Kotlin. Not taken: the
  generic `unknown-name`, which says nothing to change. Reopens if
  errors are to carry kotlinc's wording.

## The names mail's port calls (DEV-1357), 29 Nov 2026

- **Mail's Kotlin names go into the prelude in one pass, with Kotlin's
  meaning** (the lead, 30 Nov 2026: each is Kotlin's own or
  `java.time`'s and a rule, so approved; Greg, the same day: one pass
  for mail's names before its slices, from the checker's list in
  DEV-1355): `filterNotNull`, `List.any`, `Regex.find` with
  `MatchResult.groupValues`, `Duration.toMinutes`, `Duration.ofHours`
  and `Duration.ofMinutes`.
  Each follows its neighbour (`mapNotNull`, `all`, `matches`,
  `ofDays`) and adds nothing it lacks: `find` takes no `startIndex`,
  and a `MatchResult` has `groupValues` alone.
- **A `List`'s `+` of one element stays out** (the brief's own test):
  `xs + emptyList()` and `xs + listOf()` pass today, and a second
  `plus` on `List` leaves nothing to settle their `T`, as
  `s + emptyList()` on a `Set` is refused now; and Kotlin's reading of
  a `List` after a `List<List<T>>`'s `+` needs `set-operand` widened
  to `List`, more of the checker than one more reading of `+`. Spec
  12's "not taken yet" stands: `xs + listOf(x)`. Not taken: bind it
  and refuse the bare `emptyList()`, which breaks a `+` that passes.
- **`==` on a `MatchResult` is `regex-equality`**, as on a `Regex`:
  Kotlin compares one by identity, and `rt`'s `==` panics on its
  unexported field. Not taken: leave it to the panic, where check
  sees it.

## `layout`, and when Kogo takes Java's name (DEV-1356), 30 Nov 2026

- **A date or a time is written as words by `layout(example)`, Kogo's
  own over Go's `Format`** (Greg, 30 Nov 2026), on a `ZonedDateTime`, a
  `LocalDate` and a `LocalTime`, in `kogo.time`; the words are English
  and there is no `Locale` (spec 12). Not taken: `DateTimeFormatter`
  with a `Locale` under Java's names, about 150 / 100 and a table of
  locale data copied from one JDK, which changes between JDKs and would
  have to be kept for good. Reopens if a tenant needs a layout of its
  own (one not written in the program) or another language's words.
- **The rule behind it is principle 3's points 4 and 5** (Greg, 30 Nov
  2026): a rule keeps Java's name; data or an engine is Go's or
  Postgres's under a name of Kogo's own, in a `kogo.*` package.
  `kogo.math` and a column's default for random digits followed it
  before it was written. Not taken: Java's name wherever Kotlin's
  author would reach for it, which owes Java's behaviour with no JVM
  to check against once the Kotlin is gone. `Regex` breaks it until
  DEV-1354.
- **`layout` is imported by name, marked `@imported` in its binding**
  (spec 13): a binding with a receiver is otherwise a member, never
  imported, and `layout` would then not show in a file's imports. Not
  taken: a top-level `layout(at, example)`, which reads unlike the
  Kotlin a port writes, or a list of such names in the checker, which
  the binding would not show. Reopens if bindings come to declare
  members inside their class, which would make every top-level binding
  with a receiver an extension, as in Kotlin. *Superseded 30 Nov 2026 by
  "`layout` is a plain function" (DEV-1358) below.*
- **The checker reads the example with Go's own rules**
  (`time.nextStdChunk`): longest first, and `Jan` or `Mon` before a
  lower-case letter is no piece, so `"Janpm"` is refused where a
  reading of Kogo's own would take `Jan` and `pm`. Go's pieces the spec
  leaves out are refused as stray letters or digits (`"002"`, `".000"`,
  a lone `4`), but `_2` and `__2`, which are punctuation and a piece,
  are named.
  Four codes, `layout-literal`, `layout-word`, `layout-empty` and
  `layout-kind`, one per limit. Not taken: one code for all four,
  which a test or a tool could not tell apart.
- **An example with no piece gets `layout-empty` even where it holds
  stray letters** (`"dd MMM yyyy"`), since its author wrote Java's
  pattern and needs Go's layout named, not the first stray letter.

## `layout` a plain function, and the naming rule said once (DEV-1358), 30 Nov 2026

- **`layout` is a plain function, `layout(at, example)`, of a
  `ZonedDateTime`, a `LocalDate` and a `LocalTime`, imported by name
  as `sin` is; a binding with a receiver is a member, with no
  exception** (Greg, 30 Nov 2026, replacing the lead's Ruling on PR 228
  that kept the mark). A member of a type with Kotlin's name is always
  Kotlin's (`doc/design.md`, principle 3, point 6): `t.layout(...)`
  beside `t.withHour(...)` read as two members of one Java type, told
  apart only by an import at the top of the file. Not taken: the
  extension `t.layout(...)` with the binding mark `@imported`
  (DEV-1356), a mark of its own in spec 13 and the checker that still
  let the name read as Java's; a list of import-only names in the
  checker, which no binding shows. Reopens if a name of Kogo's own is
  wanted that only a member's form can carry.
- **The checker finds the example by its name before its place**:
  `layout(example = "02 Jan", at = d)` is held to the four limits as
  `layout(d, "02 Jan")` is. Not taken: the second argument alone, which
  would refuse a call with named arguments in the other order as no
  literal (`layout-literal`).
- **The member's point is principle 3's sixth**, after point 5 that it
  follows from, so `Regex` and the web backends are now points 7 and 8;
  points 4 and 5, which `doc/lead.md` and this file cite, keep their
  numbers. Not taken: an eighth point at the end, after the one that
  closes the principle.

## Principle 3's three sources of known names (DEV-1360), 30 Nov 2026

- **The known names come from Kotlin's standard library, `java.time`
  and Arrow; Kogo is a subset of those three, never a difference**
  (Greg; principle 3, point 2, and `doc/lead.md`). It replaces "a
  subset of Kotlin and `java.time`"; the 19 Nov 2026 entry stands as
  that day's record. Arrow was always the third source: spec 12's
  `Either` is Arrow's, and `mise run kotlin` holds it against Arrow's
  jar. Kogo's `Duration` and `Instant` are `java.time`'s, said in
  point 2 because Kotlin 2.4.21 has `kotlin.time`'s own.
- **"A known name" for "Java's name"** (Greg; points 3 and 4, spec 12,
  `doc/porting.md`): `roundToLong`, point 4's example, is Kotlin's.
- **Six names need no import, in two groups** (Greg; point 6, spec
  12). `Db`, `Tx` and `SerializableTx` are part of the `sql` form, as
  the literal is, and stay in scope; `newId`, `randomString` and
  `Decimal` are Kogo's own, the exception, which an issue parked
  until the port makes imports. `Uuid` is Kotlin's, beside
  `ByteArray`. Not taken: four or three names, which left the handles
  out.

## Kotlin's refused test files, kept refused (DEV-1184), 30 Nov 2026

- **Four sources, not six**: at `v2.4.21`, the bundled kotlinc's tag,
  FIR's `analysis-tests/testData/resolve` and `resolveWithStdlib`,
  which DEV-1181 read at `v2.4.0`, are gone; their files moved under
  `compiler/testData/diagnostics/tests`. The task reads that tag's
  `tests`, `testsWithStdLib`, `testsWithAnyBackend` and the spec's
  `diagnostics`. Not taken: pinning `v2.4.0` for its six, a tag that
  is no longer the kotlinc that judges the files.
- **Directives ignored only** (the lead's Ruling on the Code review):
  a file kept with directives obeyed is kept with them ignored too, and
  its program is the same, so the obeyed pass DEV-1181 also ran finds
  no file the ignored pass does not. Not taken: keeping its count beside
  the other, which DEV-1181's answer already holds.
- **The plain `kotlinc` of `.mise.toml`, with its stdlib**, judges what
  passed, as in `mise run kotlin`. Not taken: DEV-1181's compiler jar
  from Gradle with `-no-stdlib -cp` the stdlib, which this repository
  does not pin.
- **A stale allowed entry fails too**: a file `allowed` names that
  `kogo check` now refuses, or kotlinc passes, fails the task until it
  is removed, so the list holds only what is kept now. Not taken: a
  list that may outlive its reasons.
- **`allowed` is a map in `kotlin/negative/main.go`**, as `kept` and
  `refused` are in `kotlin/cases/main.go`. Not taken: a file of its
  own, a second format to read.
- **A `kogo check` that exits other than 0 or 1 fails the task** (the
  Code review's Fix): a panic or a timeout stops a file's reduction
  before it reaches a remainder that may pass, and a `kogo` that cannot
  check at all would otherwise pass. Not taken: printing it only.

## The `commands` list (DEV-1372), 30 Nov 2026

Built as `doc/gates.md`, "Commands", designs it (Greg, 17 Nov 2026),
in spec section 17. What the design left unsaid:

- **A nullable property is a flag that may be left out, and is then
  `null`**; every other flag is given. Not taken: every flag given, as
  every key of an input is (15.4), with `--note null` for none, which
  makes the text `null` mean two things for a `String?`. Reopen if a
  command needs a nullable flag that must still be given.
- **A property with a default value is a compile error**
  (`command-input`): make it nullable. The emitted Go has no value of a
  default to hand the reader, which reads by reflection. Not taken: a
  default as a flag that may be left out, which needs the emitter to
  write each default as a Go function the reader calls, about 30
  lines. Reopen when a ported command's Kotlin has a default the port
  cannot write as a nullable flag.
- **An input with no property is `Unit`**, a command that takes no
  flag; any flag given to it is refused. A data class with no
  property is refused as kotlinc refuses it (`data-class`), and a
  data object is no input.
- **A flag's type is a `Boolean`, an `Int`, a `Long`, a `Double`, a
  `String`, a `Uuid`, a `LocalDate`, a `LocalTime`, an enum of the
  application's, or one of them nullable**: the scalar types of the
  wire (15.4). A `List` and a data class are compile errors, since a
  flag holds one value. Not taken: a `List` as a flag given more than
  once, or as JSON text, neither needed by a command designed so far.
  `DayOfWeek` is refused as the wire refuses it.
- **A value of a `Boolean` or a number is its text read as JSON; any
  other is the text as a JSON string**, so `--name true` is the
  `String` "true" and `--count 1.0` is no `Int`. Both then go through
  `rpc.ReadValue`, the reader of an operation's input, exported for
  this and written once. Not taken: reading each flag's text by a
  parser of its own per type, a second reader.
- **A fun twice in one list is a compile error, and in two lists is
  allowed**, as in an `api` list (15.1): `main` runs one list by name.
  Two lists of one name in one package are a compile error, since
  `main` would have one Go name for both.
- **A name that no command has, the empty name included, is refused
  on stderr with the list's commands named, exit 1**, as is a flag
  that does not read. `main` handles the binary run with no word at
  all with its own usage line (`doc/main.md`). Not taken: exit 2 for a
  refused flag, which is a panic's.
- **A word that is not `--name value` is refused**: `--name=value`,
  `-name value`, a bare word, a flag given twice or with no value. One
  form, as the design writes it. Not taken: `--name=value` as well.
- **The Go is package `prelude/kogo/command`, `command.Run(db, env,
  list, name, args, stdout, stderr) int`**, the call `doc/main.md`
  wrote on paper on 18 Nov. It has no `.kg` file: a command takes
  nothing of it. Not taken: the runner inside package `rpc`, where the
  reader is, which is the server's.
- **A refused command lists its flags by name, a nullable one with
  `, or left out`** (Review and Ruling, 30 Nov 2026). What a value must
  be is said once, by the reader's refusal of it (`--checkedOn is not a
  LocalDate, a day written YYYY-MM-DD`). Not taken: each flag with its
  type written as Kogo writes it, an enum by its constants, about 23
  lines that said the reader's message twice. Reopen if a person running
  a command needs a flag's type before giving a value at all.
- **A command's panic is not recovered by `command.Run`** (Review and
  Ruling, 30 Nov 2026): Go's runtime prints `panic:`, the value and the
  trace on stderr and exits 2, which is what 17.4 promises, and `main`'s
  defers still run. A panic in a goroutine the command starts exits 2
  the same way. Not taken: a `defer recover` printing the trace itself,
  which a goroutine's panic escaped. Reopen if a command's exit needs
  work that a deferred call in `main` cannot do.

## A lambda that acts goes to a function parameter (DEV-1393), 1 Dec 2026

From DEV-1382's answer (A2), on Greg's yes of 1 Dec 2026. A lambda
that acts was cleared when passed to any parameter of a binding, so
`listOf({ ... })` kept an action, and a `db.tx` that reran ran it
twice.

- **`ran` clears a lambda that acts only at a binding's parameter of
  function type, as declared**, before its type arguments are filled
  in: at a `T`, as `listOf`'s, `to`'s and `requireNotNull`'s, it is
  `action-kept`. Not taken: a list of names in the checker whose
  default is "refused", which says twice what the bindings' types say.
- **A test sorts every binding with a function parameter by how it
  runs its lambda**: in place, more than once for each element
  (`sortedBy`, `sortedByDescending`), or with a `Tx` (`Db.tx`, both
  forms, and `test`). One left off, or listed and gone, fails it. The
  checker's default stays "allowed". Not taken: `inline` and
  `crossinline` on the prelude's bindings, which would owe Kotlin's
  non-local `return`.
- **An action in `sortedBy`'s selector stays allowed**, its running
  more than once said in spec 7.1. Not taken: refusing it, which needs
  the checker to know names. Reopen if a program sorts by a selector
  that acts.
- **`act { }` (DEV-1389) changes nothing here**: it is a binding with
  a function parameter, so `names.forEach { act { f(b) } }` passes and
  `listOf({ act { f(b) } })` is refused, both tested with `act`
  declared in the test.
- **`tx-escapes` reads each type argument of `db.tx`**, the second
  form's `E` as well as its `A`, as 15.7 counts a type argument: a
  `Tx` raised out of the block is refused, though its first use would
  panic and so it was never live. Not taken: reading the call's
  result, `Either<E, A>`, which says the same and changed the
  messages of the cases already tested.
## A forgotten `bind` in a list or an unread val (DEV-1390), 1 Dec 2026

- **A statement whose type holds an `Either` in a type argument is
  `either-dropped`**, as one that is an `Either` is: `ns.map { save(it) }`
  written for a `forEach` gives a `List` of them, and a `Map`'s values,
  a `Pair`, a `Set` and a generic data class's argument are held the
  same way. The rule walks type arguments only, not a data class's
  declared properties: no example or test program holds an `Either` in
  a property, and a call for its effects that returns a data class is
  common. Nor a function type's result, which is a failure not yet
  run. Reopen if a port drops a data class that holds one.
- **A local `val` or `var` that holds an `Either`, by the same walk,
  and that nothing reads by the end of its block is `either-unread`**,
  as Kotlin warns of an unused variable. Each name of a destructuring
  counts, `_` included: a `_` that holds an `Either` drops it. A `var`
  given another value counts as read, since the assignment reads its
  name. A `val` whose own line was refused says no more. A `_` is told
  to be named and read, since it cannot be read as it is. Accepted: the
  one correct program this refuses, `val (_, m) = p` where the `Either`
  in `_` is still held and bound through `p`; write `val m = p.second`.
  Not taken: a code of its own for each, or the warning Kotlin gives,
  which `kogo check` has no form for; and refusing an `Either` wherever
  it is held, since a `val` that is read, a list that is returned and
  an `Either` in a template are in use.
- **Neither fires on `examples/` or the checker's passing programs**
  (`kogo check examples` exits 0, `go test ./...` passes). The seven
  forms `either-dropped` caught before stay caught by the same check.

## A panic that names its row, a `String` that is words (DEV-1392), 30 Nov 2026

- **Both rules are docs alone, with no checker rule** (Greg, 1 Dec
  2026, DEV-1387 leads 3 and 4). Not taken: a rule on what a panic's
  message holds; refusing a template that writes a typed failure into
  a `String` inside a `mapLeft`, which fires on correct code. Reopen if
  a port's tidy (DEV-1333) still leaves panics that name no row, or a
  `String` helper that carries a service's text.

## The lead's memories, moved into the docs (DEV-1378), 30 Nov 2026

- **A rule the lead follows is in `doc/lead.md`, not in Claude Code's
  memory**: memory passes no Code review, loads into every session
  started in `~/Dev/kogo`, the clerk's too, and reaches no run. Each
  of the 61 memories was checked against the docs, the code and
  Linear; the handoff lists each with its verdict. What stays in
  memory is a fact about this VM, a pointer, or a preference of Greg's
  that tunes a recommendation and binds nobody; three such stay,
  trimmed to his words and the case, though the docs say them too:
  easy to write over footgun-proofing, a line drawn on small findings,
  and ceremony counted in a choice's cost. Not taken: one list of
  rules appended to `doc/lead.md`; a file of Greg's preferences, one
  more read at every start. Reopen if memory is again mostly rules.
- **The audit is repeated on a count** (Greg, 1 Dec 2026): when the
  lead's memory passes about 25 files again, the lead proposes it to
  Greg, as one local run and one read of his. Not taken: a calendar,
  which would run it whether or not rules have piled up. Reopen if
  memory fills with rules well before that count.
- **Each rule sits where its mistake is made**, in the section's own
  voice, and one the docs already said is not said again. Already
  said means said in a file the session that needs it reads: for the
  lead, `AGENTS.md` and `doc/lead.md`. A rule for another reader went
  to that reader's file: the explicit form first to `doc/guide.md`, no
  git hooks to `AGENTS.md`. An issue's key stays in a rule only where
  it is the place to act; where it is only the rule's origin, the
  reason in words is enough.
- **The memories go in two stages** (Ruling, 30 Nov 2026): at the
  merge, the stale and the already said; about a week of sittings
  later, the promoted. A lead that reaches for one that is gone writes
  "missed: <what>" on DEV-1378, and that is the measure. Not taken:
  deleting all at once. Reopen if the misses show a rule the docs lost.
- **Not yet goes; You can do now stays a table, shown only when it
  has a row** (Greg, 30 Nov and 1 Dec 2026). Not yet had restated the
  same rows reply after reply, and became one sentence, Coming up. You
  can do now stays a table, its rows numbered, one move a row too:
  "I'd still like to have the table for 'what I can do next' so it
  stands out from the wall of text." With nothing for him, the reply's
  first line says so and no table follows. Not taken: the heading kept
  over "nothing", as before; no table, his moves named in the first
  line alone. Reopen if a move of his is missed or started too soon,
  or the table goes unread again.
- **The rare procedures have a section of their own** in `doc/lead.md`,
  so that Answering the clerk, read for every `Clerk:` comment, keeps
  to the usual path.
- **The poller's restart is the lead's**, as any chore that reaches no
  further than this VM: a clerk that ran it would stop itself, and a
  lead does not. cusoon2's DEV-1380 made it a task, `lin
  restart-clerk`, which the merge check's `hand on:` line names.
  Reopen if Greg wants the restart his.
- **`doc/lead.md`'s line for a cusoon2 branch older than DEV-917 is
  deleted**, as it asked: both open cusoon2 PRs carry the shared
  Workflow.
- **Every run is on Opus** (Greg, 24 Nov 2026, written into the docs
  on 1 Dec 2026), at the effort of its step in `doc/clerk.md`'s table,
  and high for a design or a research run; Fable only when he names it
  for that run. The clerk's row "Code, heavy design" on `fable high`
  goes. Not taken: Fable for a heavy design, which had let his Fable
  use creep up through briefs copied from older ones. Reopen if he
  names Fable for a kind of step rather than a run.
- **Zed leaves `doc/lead.md` but for one sentence** (Greg, 1 Dec
  2026): he no longer runs steps in Zed sessions, so the lead places
  each step as async, on paper first or local, and holds a step from
  the clerk with the label and `lin local`. The sentence left says
  what follows a phrase he says in a session of his own. `AGENTS.md`
  keeps its Zed line, being shared with cusoon2 and still true. Not
  taken: dropping Zed from the page entirely. Reopen if steps run in
  Zed again.

## A test calls no action (DEV-1395), 1 Dec 2026

- **A test calls no action, and what an action fun decides lives in
  ordinary funs, which tests reach** (Greg, 1 Dec 2026, from DEV-1382's
  answer, A3). In a test file a call of an action from a test is still
  `unmarked-action`, and says to test the ordinary funs the action
  calls and move what it decides into one, in place of "move the call
  into an action fun", which no test can follow. Spec 16.1 says so,
  and `doc/work.md`'s worker `charge` reads Stripe's answer in an
  ordinary `chargeOf`. Not taken: a test that may act, `test(sentence)
  { db: Db, env -> ... }`, about 25 lines of code and 25 of tests,
  which loses the rollback and the test's being alone (16.2) and acts
  for real against whatever the environment's handles point at. Also
  not taken: a rule that an action fun holds no deciding, which would
  refuse what is not the mistake. Reopen when a port meets a test it
  cannot write this way.
- **The message is a case of `acts` for a call whose owner is no fun,
  in a test file**: a test's block, or any other top-level val's
  there. A fun of a test file that calls an action is told to be an
  action fun, as anywhere; a test that calls that one is then told
  this. Not taken: telling a test's val from the file's other vals,
  which say nothing different.

## A nullable scalar under `queryOne` is refused (DEV-1388), 1 Dec 2026

From DEV-1383's answer (B1), ruled by Greg on 1 Dec 2026.

- **`queryOne<String?>` is a compile error** (`sql-columns`, at the type
  argument): its `null` stood both for no row and for a row whose column
  is null, as the emitted Go returns the same nil `*string` for each.
  A typealias of a nullable scalar is refused the same. Not taken:
  folding the two, as before, which is Kotlin's typing of `R?` but loses
  the reason (DEV-1179 refused the same folding for a type parameter).
  `query<String?>` and `querySingle<String?>` stay, since neither has a
  second null. Reopen if a port needs "no row or a null column" as one
  answer often enough that a `coalesce` or a data class is a burden:
  cusoon2's port had none of 59 `queryOne` calls on 1 Dec 2026.
- **The error offers a data class of one property first, then
  `querySingle<String?>`, saying that it panics where no row is found**
  (Greg, 1 Dec 2026). The one-word change to `querySingle` is the
  tempting fix, and turns an id the caller chose that names no row into
  a panic, a 500. Not taken: `querySingle` first, as the sketch had it.
  The code stays `sql-columns`, beside "a row is never null". Not taken:
  a code of its own.
- **The refusal is made once the statement's column is known** (DEV-1388's
  Review), so its data class is named after the column, `Row(val abn:
  String?)`, and follows it as written. Over a column never null it says
  to write `queryOne<String>`, and `queryOne<String>` over a nullable
  column, `sql-nullable`, is offered the same two forms (and `"abn!"`)
  rather than `String?`, which is refused. The cost: a statement Postgres
  refuses, one of 2 columns, or one whose column does not map shows its
  own error first and the refusal on the next check. Not taken: refusing
  at the type argument before the statement is signed, with a property
  name that does not fill.

## An outer `var` assigned in a transaction block (DEV-1404), 1 Dec 2026

From the Roc stream (DEV-1384), ruled by Greg on 1 Dec 2026.

- **A block handed a `Tx` assigns no `var` declared outside it**
  (`var-in-tx`, at the name assigned, spec 10.7). A rerun starts from
  what the last run left, so a sum counted twice, and a rollback
  leaves the value of a transaction that never was. The message says
  to answer the value from the block and assign it after. Not taken:
  leaving it, as `action-in-tx` alone held 10.7's "no effect outside
  the transaction".
- **The rule is for every lambda handed a `Tx`, as `action-in-tx` is**,
  the innermost one around the assignment: it reuses the count
  `action-in-tx` keeps, and a lambda a fun hands a `Tx` may be run in
  a transaction that reruns as well. A test's block runs once and has
  no outer `var` to assign, as a top-level `var` is refused. Not
  taken: a `db.tx` block alone, which needs the call told apart from
  the lambda and lets a fun of the program's own that takes a
  `(Tx) -> A` through.
- **Not held: a local `fun`, or a lambda made outside the block, that
  assigns the `var` and is called in the block.** Spec 10.7 says so.
  Not taken: following a call to what it assigns, a walk of each
  call's body for an effect, which the rule's 15 lines do not need.
  Reopen with a port that meets one.
- **Not held either: a `var` of the block assigned in
  `tx.atomically { }`**, which runs once and is not handed a `Tx`, so
  the value outlives a savepoint rolled back. Spec 10.7 says so. Not
  taken: telling `atomically`'s lambda apart by its callee, outside
  the Scope and for a case no program has. Reopen with a port that
  meets one.
- **No row in spec 14**: its table is Kotlin habits with what Kogo
  writes instead, and `action-in-tx`, the rule beside this one, has
  none either. Not taken: a row, which would put one 10.7 rule there
  and not its sibling.


## A Kogo PR's merge check stops short of the Kotlin (DEV-1408), 1 Dec 2026

From DEV-1399's and DEV-1402's answers; Greg's yes, 1 Dec 2026, having
asked where the backstop is.

- **A Kogo PR that changes more than `.md` files runs cusoon2's
  `kogo/run.sh` with `KOGO_CASES=none`**: the port's Kogo tests, the
  emit against the committed `kogo/go/out`, the wall's `kogo check`,
  the Go builds and `go test ./cusoon2`, about 7 s warm, and no case.
  The whole run took about 11.5 min a check, four times a day, in the
  lane where clerks go one at a time, and in five days caught nothing
  there the short run does not (one stale emit, two flakes). The
  backstop is cusoon2's merge check: a port's PR, a pin move included,
  runs the comparison whole, and `renew` requires it. Not taken: the
  whole comparison as it was; a comparison filtered to the operations
  that call a changed prelude name, whose filter misses what a kept
  case stands on from earlier cases (cusoon2's `kogo/run.sh`, on
  `KOGO_OPS`).
- **Given up**: a prelude or runtime function that answers differently
  from the Kotlin's is found at the next pin move, not at Kogo's merge.
  Reopen when such a fault is found at a pin move, counted at the next
  measurement.
- **`mise run kotlin` gives kotlinc the refused and deviation files in
  one call, each copy in a package of its own, and an error on a file's
  line there counts** (DEV-1403). A file with `package P` is read as
  `package P.<id>`, with each `P.` in it, imports included, as
  `P.<id>.`; one with no package gets `package <id>` on its line 1, the
  comment's, so no line moves. So no copy sees another's names: without
  it, 22 files of `package kt` overload `fun f`, and a planted file
  kotlinc accepts alone was refused for calling another file's `f`. A
  file the one call does not refuse on its line gets its own call over
  its bytes as they are, as before: today only `refused/erased.kg`,
  refused only by the JVM backend, which a call with errors never
  reaches. The task takes 17.5 s, from 142 s. Not taken: the shared
  packages with clash errors (redeclaration, conflicting overloads)
  not counted, which passes that plant; `-Xbuild-file` with a module
  per file, which does not isolate them. Reopen if two files' paths
  map to one `<id>` (`a-b.kg` and `a_b.kg`), or a file with no package
  needs `@file:` annotations.

## The clerk goes ahead on three hand-ons (DEV-1398), 1 Dec 2026

From DEV-1240's measurement of 26 to 30 Nov 2026; Greg's yes, 1 Dec 2026.

- **The clerk goes ahead, with a `Went ahead:` note and the label
  `ahead`, where a Review's Fix cuts what an over-Budget PR added, an
  item keeps or cuts an addition beyond the Scope, or a Review with no
  Question leaves only the Handoff's findings, or new work its Next
  step names, for the lead**, those on a money path included. They
  were 30 of 85 `Clerk:` comments, each ruled as the clerk leaned, and
  held a PR a median of 5 to 8 minutes by day and up to 540 by night.
  The lead reads each note and backtracks a wrong choice. A choice the
  Handoff leaves open is still handed on. Not taken: the hand-on as it
  was. Reopen when a lead backtracks more than rarely, counted from
  the `ahead` notes at the next measurement.
- **The third case holds with Fixes or none.** The Scope asked for a
  Review with Fixes; the lead's Ruling on PR #250 widened it, since
  Greg's words were about the finding, not whether its Review had a
  Fix, and a port whose Review is all Won't fix would otherwise still
  wait on the lead. Not taken: Fixes required, with `doc/porting.md`
  narrowed to say so.

## A `require` on an operation's own input (DEV-1391), 1 Dec 2026

Greg took DEV-1387's lead 2, the narrow rule (1 Dec 2026): in the work,
an ungated fun or a gate that reads the input, a `require` or a
`requireNotNull` whose argument reads the input parameter is refused,
`panics-on-input`, and the message names `ensure` or `ensureNotNull`
(spec 15.5). `require` still panics everywhere and `ensure` refuses,
Kotlin's and Arrow's meanings. What the issue left to the run:

- **`check` and `checkNotNull` come in with the two.** On the input
  they panic on what the caller sent just as `require` does, and
  refuse nothing correct that `require` would not: none of the four is
  on the input in an operation in `examples/` or the tests' programs.
  Not taken: `require` alone, which leaves `check(input.n > 0)` a 500
  for the sake of a word.
- **`valueOf`, `first()`, `single()`, `last()` and an index on the
  input stay out.** A guard on an earlier line, as `ensure(input.codes
  .isNotEmpty())` before `input.codes.first()`, makes each correct, and
  the rule reads one call. None is in `examples/` or the tests'
  programs. Reopen if a port writes one of them unguarded on its input.
- **`querySingle` whose statement binds the input stays out.** It
  fires on a correct example: `22_api.kg`'s `pickup` selects from no
  table and so has one row whatever the caller sends.
- **What the argument reads is any name in it that is the input
  parameter**, the message's lambda aside: `require(found != null)
  { "no order ${input.id}" }` is a check of a row, not of the input.
  Not taken: following a value from the input through a `val` or a
  call (the issue's "not taken"). Reopen if a port's refused line is
  right, as cusoon2's `requireNotNull(statusOf(tx, input.id))` after
  the line that found the order is, more than once.

## An application's own extensions (DEV-1413), 1 Dec 2026

Built as `doc/work.md`, "An application's own extensions", has it
(spec 13.1). The lead decided, 1 Dec 2026, the point that section and
the DEV-988 entry left open:

- **The types a binding file declares are written in Go by hand**, by
  the rule the prelude's follow (DEV-988, `kogo.mail`'s `Mail`), which
  spec 13.1 states: each name, each property's field and tag, an enum
  and a sealed interface as the emitter writes them. A mismatch fails
  `go build`. Not taken: the emitter writing a binding file's types
  into the Go package it names, a generated file inside a hand-written
  package and about 40 lines more. Reopen when an extension's
  hand-written types are found to drift.

What the issue left to the run:

- **The directory is a flag, `-ext <dir>`, after the command's name,
  and the Go behind each binding file is the Go package in its own
  directory**, its import path read from the `go.mod` above it, as
  `kogo emit` reads `<out>`'s. A binding file then sits beside its Go,
  and a `.kg` file says nothing of Go. Not taken: a line in the binding
  file naming its Go package (`@go("...")`, which spec 13 names and
  nothing reads), which repeats what the directory already says and
  can disagree with it; the binding files inside the program's
  directory, told apart by a name, which makes a convention of what a
  flag says once. A program's walk passes over the `-ext` directory,
  so it may lie inside the program's, as `examples/geometry` does.
- **The marker is any marker the application declares**, by any name:
  each `external fun` of a binding file carries one, and which is the
  application's to say. Not taken: the name `Extension` fixed, which
  checks one more word and protects nothing, since a marker's whole
  work is the opt-in it demands.
- **A binding file declares `external fun`s, data classes, data
  objects, enums, sealed interfaces and markers, and nothing else**
  (`extension-decl`): a `fun` with a body would never be emitted, since
  Go implements the package, and an `external class` would be the
  application's own handle.
- **A handle is one of the prelude's nine**, `Db`, `Tx`,
  `SerializableTx`, `Raise`, `Http`, `Console`, `Clock`, `Request`,
  `Test`, or a type that holds one, in a parameter or the receiver,
  the list `==` already refuses by. A function type among the
  parameters is let through, as the issue names handles and actions
  alone. Reopen when an extension is handed a lambda: one that calls
  an action would run inside it.

## The names the PDFs, the daemon and Stripe call (DEV-1418), 1 Dec 2026

- **Seven names go into the prelude in one pass, with Kotlin's
  meaning**, from the checker's lists in DEV-1414 and DEV-1415, before
  those slices start. Two were in spec 12 and not built: `sumOf` with
  a `Double` selector, and `coerceIn(min, max)` on `Int` and `Long`,
  which panics with Kotlin's message where `max < min`. The lead
  approved the other six on 1 Dec 2026, each Kotlin's or
  `java.time`'s and a rule (`doc/design.md`, principle 3, point 4):
  `minOf(a: Double, b: Double)`, `String.lines()`,
  `String.split(regex: Regex)`, `LocalDate.toEpochDay()`,
  `LocalDate.minusDays(days: Long)` and `Uuid.toString()`. Not taken,
  though the lists name them, each with a way inside the spec that
  the answers give: `emptyMap()` (Stripe's metadata is a
  `List<Field>`, by DEV-1048's Decided), `ChronoUnit` (`toEpochDay`
  and a subtraction), `Instant.minusDays` and its kind, which
  `java.time`'s `Instant` lacks too (`minus(Duration.ofDays(1L))`),
  `Year`, `Month` (carry the `Int`), `URI` (a `String`), `buildList`,
  `buildMap` (`+` of lists) and `sortedWith` (two stable `sortedBy`s).
- **`String.split(regex)` is declared in `prelude/text.kg`, not beside
  `split(delimiter)` in `prelude/kogo.kg`.** A second `split` in
  package `kogo` would spell both in full by the naming rule (DEV-830),
  so `String_Split` would become `String_Split_String`, and cusoon2's
  emitted mailer calls it: emitted Go would move, which DEV-1357's
  Ruling refused for `replace`. A binding with a receiver is in scope
  everywhere, so the program calls it with no import, and its Go is
  `text.String_Split`. Not taken: the rename with a cusoon2 PR that
  re-emits, or a Go name of its own outside the naming rule. Reopens
  when a second overload of `split` is wanted in `kogo` anyway, or the
  naming rule changes for the prelude. Changed by DEV-1336: the rule
  changed, and it moved to `prelude/kogo.kg`.
- **`split(regex)` keeps `replace`'s corner**: Go's `regexp` skips an
  empty match that starts where a match ends, so
  `"abc".split(Regex("b*"))` is `[, a, c, ]` where Kotlin's is
  `[, a, , c, ]` (spec 12 says so beside `replace`). It takes no
  `limit`. Not taken: a match loop of Java's own over RE2, which Go's
  `regexp` offers no start offset for. (Moved by DEV-1354: it is
  `Re2.split(input)` in `kogo.text`.)
- **`minusDays(Long.MIN_VALUE)` is `plusDays(Long.MAX_VALUE).plusDays(1)`**,
  as `java.time` writes it, so for a date after 1970 it says `long
  overflow` as Kotlin does, and not the epoch day's range that
  `plusDays` of the negation, itself, would name.

## A logger in the prelude, `kogo.log` (DEV-1422), 1 Dec 2026

- **A handle `Log`, made in `main` and held in the environment as
  `Clock` is, with `info(text)`, `warn(text)` and `error(text)`**
  (Greg, 1 Dec 2026, in the runner's design sitting). It is no
  action, so it is called anywhere, a transaction included, and a
  line is written at once: one from a transaction rolled back stays,
  and one from a transaction run again is written each time.
  `println` stays an action: "Printing is an action" (19 Nov 2026)
  stands for `Console`, and its "reopens when logging is designed,
  with its own handle" is answered here. Not taken: outcomes as
  values with Go logging them, for which a job's `run` has no answer
  to give.
- **The logging rule**, in `doc/design.md`: `main` makes one logger
  and hands it to everything, the handler, each HTTP handle, the
  runner and the `Log`; Kogo's Go logs each boundary once, with a
  fixed message and fields, none of the application's words and no
  bodies; application code logs through `kogo.log` only what no
  boundary can see. `logRefusal` stays for a no inside a 2xx, and the
  DEV-1063 entry's "general logging stays open" is closed by this.
  "Not logged at all" for inputs and answers (15 Nov 2026) stands.
- **Known and not mended:** an application's line carries no request
  id and no operation, since a `Log` made once in `main` knows
  neither. Spec 12 says so; its review waits for the port to be code
  complete.
- **A line is the text as the message, at the call's level, with one
  fixed field, `by=application`.** No line of Kogo's own carries
  `by`, so a search tells the application's lines from the
  boundaries'. Not taken: no field, which leaves an application's
  `served` or `database` indistinguishable from Kogo's; a prefix on
  the message, which changes the application's words.
- **A test's environment holds a `Log` the test main makes, as the
  server's main does, and its lines go where that main's logger
  writes**: the example's test main sends them to stderr, apart from
  the failures' JSON on stdout. Not taken: a `Log` of `kogo.test`'s
  that keeps the lines for an assertion, which no test needs yet, or
  one that drops them, which would hide what a failing test logged.
- **`Log` joins the handles** of `handle-equality` and
  `extension-handle`: Kotlin compares it by identity, and an
  extension is handed none.

## A `Json` read that finds another type is logged (DEV-1423), 1 Dec 2026

- **One WARN line, `kogo.http: read another type`, with `method`,
  `path`, `key`, `wanted` and `found`, never the value** (Greg, 1 Dec
  2026: "just add it"), to the handle's logger, as a failed call and a
  `logRefusal` are. The read still gives `null`, and nothing an author
  writes changes: the readers, `==` and `raw()` are as before. This
  sets aside, for this line alone, the DEV-1063 entry's reason against
  `json.logRefusal`, that a `Json` would hide a logger inside a value:
  nothing an author calls depends on what is hidden. Not taken: a
  reader that says why it gave `null`, which changes every read an
  author writes; a line from `logRefusal` alone, which a client writes
  only where it already looked.
- **A `Json` from `ask` or `perform` remembers its call in a field rt
  does not see**, an unexported one, which `==` skips, and `at` and
  `list` hand it on; `Json.parse` gives none, and a read of one logs
  nothing, nor does an absent key or JSON's `null`. A 4xx's body
  remembers its call too: it is the same call's answer. Not taken:
  emitting the call beside each read, which moves the Go emitted for
  every existing program.
- **`wanted` is the Kogo type the reader gives** (`String`, `Long`,
  `Double`, `Boolean`, `Json`, `List<Json>`, `List<String>`) **and
  `found` JSON's** (`string`, `number`, `boolean`, `object`, `array`),
  or `<type> in an array` for the first element of a list that is not
  of the type wanted. A number with a fraction or an exponent, or past
  a `Long`, read as a `Long` is logged as `found=number`: the service
  changed what it sends. Not taken: a type found of Kotlin's, which
  JSON's number does not split into.
- **Not now: the `.kg` file and line of the read.** Each read's emitted
  Go would gain them, and a change to Go cusoon2 has emitted waits for
  the one batch after the port is code complete (`doc/roadmap.md`).
  The key is a literal in the source, which is how a line is traced
  meanwhile. Reopens with that batch, or when two reads of one key on
  one call cannot be told apart.

## DEV-1432: the stand-in, the fixed clock and `outside`

Lifted from DEV-1141's sketch (run 1, kept as built on 1 Dec 2026)
with the three faults DEV-1427's review found in it (its section 3.5
to 3.7).

- **A stand-in's fault names a line**: a `first` block's panic its own
  Kogo line, read from the panic's stack on the stand-in's goroutine;
  a request past the script and an answer never asked for the line of
  the `standIn(...)` call, which has none other. The failure's `at` is
  the first fault's, and its message every fault's, joined with `; `.
  Not taken: one failure line a fault, which makes a test that fails
  in two ways count twice.
- **A test that fails itself says the stand-in's faults too**, after
  its own message and with its own `at`, as the Ruling on the review
  of PR 257 has it: a request past the script is answered 500, the
  assertion after it is where that showed, and the fault is its
  cause. Not taken: the test's own failure alone, as on the sketch,
  which hid that cause in the common case.
- **`outside` asks an interface, `Local() (address, local)`, of each
  value the environment holds**, through data classes, nullables and
  sealed values, lists, sets and maps, and a nullable handle that is
  null passes, as does Go's zero `Http`. Spec 13.1
  gives an application's own binding no handle today, so the
  interface serves the prelude's later handles, the mail sender's
  first; the review's premise of an application's handle does not
  hold yet. Not taken: a list of the handles' Go types, which a new
  handle must remember to join.
- **`assertEquals` and `assertNotEquals` refuse all that `==` does**:
  a function, a `Regex` and a handle as well as a `ByteArray`, by the
  same check and codes, since they compare as `==` does (spec 12) and
  the review's riddle is the same for each. On a `ByteArray` itself
  the fix names `assertContentEquals`. Not taken: bytes alone, which
  leaves the other three to panic or fail at run time.
- **`assertContentEquals` writes Kotlin's message** for arrays:
  `Array sizes differ...` or `Array elements differ at index i...`,
  then both arrays, each byte signed as Kotlin's `Byte` is.
- **What a plain `test` cannot show of the stand-in**, without the
  sketch's `serve` and `call`: an action's call through it, since a
  test calls no action (16.1), so `perform` and a `hangUp()` on it
  wait for the runner's build; and a `first` block that runs between
  two of the code's transactions, which needs code that opens its own.
  The tests ask a lookup through a fun that takes the environment,
  `hangUp()` among them.
- **A stand-in's server keeps no connection alive**: on a kept one,
  Go's transport took a `hangUp()` after an answer for a stale
  connection and sent the GET again, which the script read as a
  request past it. Not taken: a transport on the handle that never
  retries, which changes the handle the code runs with.
- **A stand-in's end waits for a `first` block, and one that ran past
  the handle's limit is a fault**: it shared the test's `tx` with the
  test, and a panic after the code gave up was lost. Not taken: a
  limit of the block's own, which a test would have to state.
- **`Answer.first` keeps its block**, the one binding that runs a
  lambda after it returns, and is listed so in
  `TestBindingsRunTheirLambdas` with no refusal of an acting block:
  such a block is only in an action fun, and a test, the one code that
  makes a stand-in answer, calls none (16.1). Not taken: a check of
  its own, `action-kept` for `first`, of about 10 lines, for a block
  no test can reach. Reopens with `serve`, whose act a test calls.
## The runner's rulings, first sitting (DEV-1141), 1 Dec 2026

Greg's, in the guide's sitting on the sketch's twelve gaps (DEV-1141's
comment "Guide: the sitting's rulings"). Pieces 4 and 6, the logger and
a `Json` read of another type, are their own entries above (DEV-1422,
DEV-1423). `doc/work.md` carries each.

- **`over` and `enter`, two lines on each queue that needs them, first
  in its block**, a job's and an effect's alike: `over` names a fun
  `(tx, env): List<V>`, `enter` a fun `(tx, env, value: V)`; both or
  neither, and `enter` takes what `over` lists. The runner asks `over`
  with nothing entered, then enters each value and looks, one row a
  value in a pass, and enters again at the start of each later
  transaction of the row, a job's `failed` included. This is the form
  "A worker keeps the loop over tenants" (23 Nov 2026) left to Greg,
  and settles DEV-1127's A. Not taken: both stated once in the work
  list's head. Told and accepted: each queue asks `over` for itself,
  about 13 statements more a round for cusoon2 than the Kotlin's one
  read of tenants; and nothing holds `over` to a table with no
  row-level security, which the spec says.
- **`attempts` is a whole number of 1 or more, or `unlimited`**, with
  no default; `attempts 0` and a missing line are refused. The
  back-off stays the Kotlin's, 1, 2, 4 and 8 minutes, then every 10.
  Not taken: a back-off to 30 minutes, weighed and not asked for. A row
  retried without limit alerts nobody: mail leans on the outbox's daily
  report, as the Kotlin does.
- **A work list's alert is a `fun` or an `action fun`**, taking the
  environment and the `Alert` and no transaction, so silence is a plain
  `fun` that does nothing. Not taken: `action fun` alone, with
  `idle-action` excepting it.
- **The panic line carries no input**, as spec 8 has it. Not taken:
  the request's input on the line, about 5 / 10, which writes what a
  person typed, a password among it, into the log. Reopens when a panic
  cannot be reproduced from its message, its row and its trace.
- **A handle's own timeout is shorter than the runner's lease**, which
  `main` sets, and the spec says so. Not taken now: a deadline for each
  call, the same gap as an application's line with no request id (a
  handle made once in `main` knows nothing of the call it serves); both
  join the review after the port is code complete (DEV-1424).
- **How a test serves a queue was postponed** to the runs' answers and
  ruled in the second sitting, below.

## The test form, second sitting (DEV-1141), 1 Dec 2026

Greg's, in the guide's sitting on the test shape (DEV-1141's comment
"Guide: the test form is ruled"), against what runs 1 and 3 built and
leaned to. `doc/tests.md` is the design; spec 16 changes with each
build (DEV-1431, DEV-1432, DEV-1433, the runner's).

- **A queue's test commits.** `committing("…") { db, env -> }` beside
  `test`: the block takes a `Db`, and each such test runs on a database
  of its own, copied from a template and dropped after. `serve(db, env,
  queue)` and `serveEach` run the runner on real transactions; the
  stand-in, `Served(outcome, alert)` and `fixedClock` are as run 1
  built them. Not taken: `serve` on savepoints of a rolled-back test,
  an imitation of the program's transactions whose gaps (another
  session's commit unseen, a lock held to the test's end, one `now()`)
  pass silently. Run 1's brief had asked for the rollback, so the
  runs' leans to it were the premise's, not a finding.
- **An operation's test commits.** `call(db, env, request, list.row,
  input)` runs the server's own code. Greg: "This is not slow enough
  for me to not do it, given the other benefits, and considering we
  can optimize in slices, at will". Kept in hand, not built: `call` on
  savepoints for a slow file, test by test (the sketch at 63c7075).
  Spec 16.2's "a `Db` the environment holds commits as it does in the
  program" stands; both runs had it rewritten.
- **`call` as run 3 built it**: who calls is a `Request` the test
  makes, its session a row the test writes; the operation is the
  list's row as a value, a `Row<E, I, A>`; the answer `Called.Ok(value,
  cookies)`, `Refused(message)` or `Forbidden(message)`, with `.ok()`.
  This answers DEV-1417's Question 1 with (b). Not taken: (a), the gate
  and the work called by hand, where no check runs and a refused write
  stays; (c), a test file making its package's private call, where the
  gate never runs.
- **The clock is `fixedClock(at)`, handed over with `env.copy`**:
  DEV-1417's Question 2, (a).
- **A test hands the code what it takes.** Code that takes a `Tx` gets
  the test's; code that opens its own transactions gets a `Db` that
  commits.
- **The three Kotlin tests that need two sessions wait**: "Three of 74
  is rare enough for me not to care at this point". They are writable
  in a committing test and are written with the daemon's port.
- **Deferred constraints are not forced at the end of a plain
  `test`**: no schema in hand has one, and a committing test is where
  one fires. Not taken: `set constraints all immediate` at every
  test's end, as Ecto advises.
- **Kept as the runs built them, in one yes**: one `Clock` in a work
  list's environment, which the runner reads; `answer(…).first { … }`;
  a stand-in's answers in order, with `silence()` and `hangUp()`;
  `serve` for one row and `serveEach` for a queue over values; any
  answer but a 200 and the check's 403 fails the test; `outside`; a
  queue's name a `Queue<E>`; a test sends a value, never bytes.
- **"A test calls no action" (DEV-1395) stands in its words**, and is
  bent: an action runs inside `serve` and `call`, against a stand-in,
  with `outside` refusing a handle that leaves the machine. Its reason
  becomes that the action would act for real, since a committing test
  rolls nothing back.
- **Overridden**: the seam in `kogo.Db` (`kogo.Within`, `SavepointsOf`)
  and `nested(tx)`; `reset all` and `set constraints` round a step; "in
  a test a conflict is a panic", since a `call` now reruns as the server
  does. The sketch's entries for them are not brought over.

## The lead's rulings on run 4 and DEV-1427, 1 Dec 2026

- **No `owner(db)`.** DEV-1427 asked for a second `Db` so that a
  command's test can act as the tables' owner. An application whose
  command takes the owner's role itself, first in its own transaction,
  as cusoon2's port does, is handed the test's `Db` and needs none.
  What stays is the sentence: a test's `Db` and `Tx` act as the role
  the program's requests do. Not taken: `owner(db)`, about 15 / 20,
  and a second pool the test main names and a test asks for by name.
  Reopen when an application connects as two roles.
- **A test main turns `synchronous_commit` off on its pool**: nothing a
  test can see changes, only what a crash of the server keeps, and a
  committing test's own work costs what it did on savepoints (run 4:
  the desk's fifteen, copies left out, 55 ms to 47, from 165). Not
  taken: commits that wait for the disk in a test.
- **DEV-1427's lacks 3 to 7 and `uncalled(list)` are built with the
  test form**, in DEV-1431, DEV-1432 and DEV-1433: `refused()` and
  `cookies()`, `withCookie` that replaces, `assertContentEquals` and
  `bytes-equality` for `assertEquals`, a line for a failure in a
  `first` block or at a stand-in's end, `outside` asked of any handle
  that reaches a service. Each was met by a test of the review's
  sample, so none waits on a port to be found, and together they are
  about 35 / 40. Not taken: each waiting for the first port that meets
  it.
- **The sweep of copies a killed run left is safe on one machine**, and
  the spec says so: a run on another machine against the same server
  would look dead. Not taken: a sweep by age, which Postgres does not
  record.

## Taken building the runner's sketch and the test form (DEV-1141), kept

The sketch's session took these where `doc/work.md` did not say (23
Nov to 1 Dec 2026, runs 1, 3 and 4); none is Greg's ruling, and each
still stands after the sittings. `doc/work.md` and `doc/tests.md` say
each "as built". The branch does not merge; those the second sitting
overrode are left on it.

- **The runner is `prelude/kogo/work`, `kogo.work`**, not a file
  beside `db.go`: it takes the clock of `kogo.time`, which imports
  `kogo`. Not taken: package `kogo`, with the clock moved.
- **An attempt is counted at each claim, a replay's too**, and the
  limit read only after `Act.Unknown` (since 2 Dec 2026, after
  `Act.NotYet` or `Act.Unknown`: DEV-1436), as the Kotlin counts; so
  `attempts 1` does not bound the calls of `act`. Not taken: a replay
  as the attempt cut short. Reopen if Greg wants `attempts` to bound
  the calls. Reopened, 4 Dec 2026: see DEV-1542, below.
- **A `Left` or a panic from `prepare` or `record` rolls back what the
  step wrote**: each runs in a savepoint.
- **A panic in `act` is `Act.Unknown`.** Not taken: leaving the row
  claimed, which sends again at every lease.
- **`failed` and `recovery` run in a savepoint; where they panic the
  row is failed all the same**, and the alert says so. Not taken:
  rolling the failure back.
- **A `next`, `enter` or `over` that panics is logged, alerts nobody,
  and its queue waits 10 seconds.** Not taken: an alert with no row.
- **A conflict in the runner runs its transaction again without
  limit.** Not taken: a count, after which a job's row would fail for a
  conflict.
- **An effect's steps take a `Tx`, never a `SerializableTx`; a job runs
  as its `next`'s first parameter says.** Reopen when an effect needs
  SERIALIZABLE.
- **`act` reaches no database**: an effect's environment holds no
  `Db`, and neither a prepared value nor a job's row holds a
  transaction (spec 15.7's rule for a gate). Not taken: leaving both to
  review.
- **A queue is found by its name across the program**; two of one
  name are refused, a queue stands in one work list, a table under one
  effect. Not taken: imports; two effects on one table.
- **The runner holds a row's id as the driver reads it**, and its text
  for the key and the alert, so a row is found by its index.
- **The row is read by the checked `select` with `where id = $1 for
  update` added by the runner.** Not taken: a parameter in the
  statement the compiler builds.
- **`Alert` has `id: String?` and `row`, the row's text**, and the alert
  answers `Either<E, Unit>`. Not taken: `Uuid?`; `Unit`.
- **The reset statement names no time.** Not taken: `next_attempt_at =
  now()`, the database's clock.
- **Rows due at one instant go by `id`.**
- **The runner's columns are written twice**, in `check` and in the
  runner, each with its type and whether it may be null. Not taken:
  the checker importing the runner.
- **A row's serving gives its alert back, and the loop sends it**:
  `Served(outcome, alert)`. Not taken: an alert function a test
  replaces.
- **The runner reads the time from the environment's one `Clock`** and
  has none of its own, and takes a `Db` to open its transactions and
  how to wait between idle passes. Not taken: `serve(…, clock, …)`; an
  opener of transactions handed to the runner. The checker's rule for
  one `Clock` is owed.
- **A queue's name is a value, a `Queue<E>`.** Not taken: a `String`.
- **`serve`, `serveEach`, `standIn`, `fixedClock` and `call` are
  `kogo.test`'s**, kept to test files; `serve` fails the test for a
  queue over several values. Not taken: one `serve` that gives a list
  for every queue.
- **A stand-in is made from the handle it replaces**, gives its answers
  in order, and fails its test for a request past the script or an
  answer never asked for. Not taken: a stand-in in the test main's Go;
  answers by path.
- **`first` runs a block of the test before a stand-in answers**; a
  block that acts is refused (`action-kept`).
- **The test runner refuses a handle to anywhere but this machine**,
  `outside`. Not taken: leaving the addresses to the test main.
- **A row of an api list is a value in a test file**, for a list of the
  test's own package; `test-only` elsewhere. Not taken: the fun's name
  alone, since a fun may stand in two lists.
- **`Called<A>`**, not an `Either<String, A>`, which has no place for
  the check's 403 or a `Reply`'s cookies; a panic in a call fails the
  test where it was raised.
- **A test makes the request**: `request()`, `with`, `withCookie`,
  `from`; only `kogo.test` makes a `Request`. Not taken: maps of
  headers and cookies; a maker of sessions in the prelude.
- **The test main names the template**; a copy is named
  `<template>_<pid>_<n>` and dropped `with (force)`; a run sweeps the
  copies whose process is gone, ending no session. Not taken: the
  runner making the template from the pool's database, which Postgres
  will not copy while the pool is on it; one copy of a fixed name.
- **A copy is given the template's own settings**, which `create
  database … template` does not carry.
- **A committing test's helpers take a `Db`** and open their own
  transaction. Not taken: helpers that take a `Tx`, each call wrapped.
- **A pass that broke is a panic in a test**, with what the runner
  logged (run 1).

## The committing kind of test (DEV-1431), 1 Dec 2026

The form, the copies and `synchronous_commit` are Greg's and the
lead's rulings of 1 Dec 2026 on DEV-1141's run 4; the code is that
run's `prelude/kogo/test/copies.go`, lifted without the savepoint way
and the switches made for measuring.

- **The template is named in a package variable, `test.Template`**,
  which the test main sets before `test.Run`, so that `Run` keeps its
  form and a test main written before this builds and runs unchanged.
  A committing test run with it empty fails, `test-failed`, and its
  message says to set it. Not taken: a fourth argument to `Run`, as
  the sketch had, which every existing main would have to change for;
  a second function, `RunWith(..., template, ...)`, which is two ways
  to start one run; reading it from the environment, which hides what
  a main runs on.
- **`synchronous_commit` is turned off in `internal/testdb.Open`**,
  which makes the pool of this repository's test main, with the
  comment saying why; the test main points at it. Its Go tests' pools
  take it too: it changes nothing a test sees. Not taken: a pool made
  by hand in `cmd/kogo/testdata/testmain.go` alone, which repeats
  `Open`'s schema handling there.
- **A committing test's copy is made and dropped in the test's own
  time**, one at a time. Not taken (the brief's Not here): the next
  copy made ahead, which run 4 measured at 52 ms to 34 ms a test.
- **The sweep is the sketch's**: at a run's first committing test, a
  copy named for a pid that is no process on this machine is dropped,
  unless a session is on it. Reopens when two machines run tests
  against one server.
- **`committing` is listed in `check`'s sorting of bindings that take
  a lambda as run "by the test runner"**, beside `test`'s "with a
  Tx": it keeps its lambda for the runner, which runs it once.

## Taken building the worker's runner, `kogo/work` (DEV-1435), 1 Dec 2026

The runner is the sketch's of DEV-1141, lifted without the savepoint
way, with run 1's three changes, and the two mends `doc/work.md` left
unbuilt (gaps 6 and 7).

- **A queue's lock is a session-level advisory lock**, taken by
  `kogo.Hold` on a connection of its own, made with the pool's
  settings but outside the pool, which holds the lock and runs
  nothing else. Run's loop for a queue takes it before its first
  pass and holds it until it ends, so a second runner's loop for the
  queue waits on it, its transactions untouched. No transaction is
  open while an `act` is out, and no connection of the pool is held
  then; the lock's connection is, idle. A process that dies releases
  the lock with its connection, so a replay after a crash waits for
  nothing but the lease. The key is `hashtextextended('kogo.work
  <queue>', 0)`, in the database's one space of advisory locks.
  Costs one connection of the server a queue, outside the pool: 16
  for cusoon2. Not taken: a transaction-level advisory lock taken in
  each of a row's transactions, which ends at each commit and so lets
  a second runner claim the row while its `act` is out, once the lease
  has ended; a lease row in a table of the runner's, which every
  application's schema would need, renewed, and which a crash leaves
  held until it runs out; the lock on a connection of the pool, which
  holds one of the pool's across every `act`.
- **`Pass` takes no lock**: it is one row's serving, a test's entry,
  and Run's loop holds the lock round it. So the guard in `record`'s
  transaction is what a lockless second worker meets, and a test
  shows it.
- **The guard's branch for a row that is gone when `record` comes is
  the one for a row another claim holds**: `record`'s transaction
  locks the row only where it is not done, not failed and its
  `claimed_at` is the claim's; where none is, nothing is written, the
  runner logs that the row is no longer the claim's, with what `act`
  came to, and the outcome is `Broken`, which alerts nobody and has
  the loop wait 10 seconds unless another value was busy. The lead's lean. Not taken: an alert for
  a row deleted with its write made, which would need a row to name
  and a reset for none; a new `Outcome`, `Lost`, one more word for a
  case the log already names.
- **The Go of `prelude/work.kg`'s types lives in `kogo/work`'s
  `work.go`**, as `HttpFailure`'s does in `kogo/http`'s `http.go`, and
  `prelude/prelude_test.go`'s `TestHandWritten` holds them to the
  prelude, a nested class by its Go name (`Act_Refused`), as the
  sketch did. Not taken: a file of their own in the package.
- **`Outcome` has no `Stopped`.** The sketch's stand-in for a crash
  between `act` and `record` was an exported switch and an outcome
  every Kogo test would see in the enum. It is now an unexported field
  of the runner, `crash`, that only this package's tests set, and the
  pass gives a zero `Served`. Not taken: keeping it, which puts a
  test's hook in the language.
- **The runner's `Wait` is handed and required**: `Run` panics where
  it is nil, and `work.Sleep` is the one `main` hands. The runner
  waits only through what it is handed, as it reads the time. Not
  taken: the sketch's default of a real timer where none is handed.
- **The runner's transactions are opened on its `Db` as `main` made
  it**, with that `Db`'s context; `Run`'s context ends the loops and
  never a row in flight. Not taken: the sketch's `Db.With`, a new
  method of `kogo.Db` for one caller.
- **A loop waits after any pass with a job's row failed** (gap 7), as
  when idle and growing as idle does, even where another value of its
  `over` was busy in that pass, so a `failed` that does not stop
  `next` alerts at most once a wait. A broken pass waits 10 seconds
  only where no other value of its `over` was busy, as the sketch did
  (the Ruling on the Review's item 18): the wait is there so that a
  step with no row to fail does not spin the loop, not to pace the
  values that work. Not taken: a broken pass waiting 10 seconds
  whatever else it did, which has one tenant's bug hold every other
  tenant's rows to one each 10 seconds, with only the log to say so.
- **The claim keeps the `claimed_at` Postgres stored**, from its
  update's `returning`, and `record`'s guard compares that: a column
  of less than microseconds rounds the time the runner sent, and the
  guard would otherwise turn every record away. Not taken: requiring
  `timestamptz` of full precision, which the checker would have to
  hold every effect's table to.
## The SMTP binding, `Smtp` and `send` (DEV-1439), 1 Dec 2026

- **`NotSent` lasts until the message's end is written**, and any
  failure after it that is no 4xx or 5xx reply is `Unknown`. SMTP has a
  line HTTP lacks: no server delivers a message whose end it has not
  read, so a hang-up at `RCPT` sent nothing. A failure writing the body
  is `NotSent`, since dot-stuffing keeps the body from forming the end
  and only `Close` writes it; a failure in `Close` is `Unknown`, since
  Go's `net/smtp` swallows the error of writing the end and a failure
  there cannot say whether the end left (Review of PR 261, which moved
  the line from the 354). Not taken: HTTP's rule, which the lead
  leaned to, a send having left once it has a connection, which calls
  every refusal-free failure `Unknown` and tells a caller nothing it
  can use to send again at once.
- **One `Refused(code, reply)` for a 4xx and a 5xx, at any command**,
  the greeting and the message's end included; `reply` is the text
  without the code. Not taken: a case of its own for a 4xx, which the
  application sorts by the code as a client sorts a service's 4xx (the
  lead's lean).
  *Superseded 2 Dec 2026 by "A refused session is `NotSent`"
  (DEV-1462) below.*
- **Security is `SMTP`, `SMTP_TLS` or `SMTPS`**, a string `main` passes
  through from its file: STARTTLS where offered, STARTTLS or nothing,
  and TLS from the first byte, the names Java's Simple Java Mail gives
  them. Not taken: Go constants of Kogo's own, which `main` would map
  to. `SMTP` takes STARTTLS when offered, and Go's `PlainAuth` refuses
  to send a login in plain to any but this machine. Reopens when a
  server wants a login other than `AUTH PLAIN`.
- **The handle carries its `Timeout`, and `main` must state it**, as
  `kogo.http`'s: a deadline on the dial and then on the connection,
  from the dial to the reply to the message's end. `doc/main.md`'s
  sketch of `mail.Server` lacks it and gains it when `main` is built.
- **`send` reads the bytes with `net/mail`**, so rows written before
  Kogo, by the Kotlin's library, send too; the envelope's sender is
  `From`'s first address, and the recipients are `To`, `Cc` and `Bcc`
  in order, as written. Not taken: reading the `<...>` of Kogo's own
  lines, which a quoted name holding `<` would fool.
- **`send` logs nothing**: its failure goes to its caller, the outbox's
  `act` or the alert, which say what is logged. Not taken: a log line
  for each failure as `kogo.http` writes, a guess of 10 / 10, added
  when a caller needs it.
- **`Smtp` has `Local`**, so the test runner's `outside` refuses an
  environment of tests that holds a real SMTP server, as
  `prelude/kogo/test`'s `Reaching` says the mail sender's handle will.
- **`prelude/prelude_test.go` keys a nested data class by its Go name**,
  `SmtpFailure_NotSent` beside `HttpFailure_NotSent`, and checks the
  name tag apart: both are `NotSent`, which the map by tag held once.
- **`examples/30_mail.kg` sends**, an action fun that sorts each
  `SmtpFailure`, so the emitted Go is built against `Smtp_Send`; its
  two imports move the lines `cmd/kogo-sql`'s test names by two.
## `call`, the test of an operation through its row (DEV-1433), 1 Dec 2026

The form is Greg's ruling of 1 Dec 2026 on DEV-1141 and `doc/tests.md`
section 5; the code is that sketch's run 3 entry to the handler,
lifted without the savepoint way, onto the committing kind.

- **`uncalled(list)` counts the calls of the test that asks**, so a
  table of callers fails for a row it left out whatever the other
  tests call, and in whatever order they run. Not taken: the calls of
  every test of the run so far, as the issue words it, under which a
  table that leaves out `signIn` passes because another test signed
  in, and whose answer hangs on the order of the tests. The lead's
  Ruling on PR 260 (1 Dec 2026) holds it, and `doc/tests.md` section
  5 with it. Reopen if a run needs to know that some test reaches
  every row.
- **An api list's name is a value, `ApiList`**, in a test file, as its
  rows are, for `uncalled` to take: the list's name and its rows' in
  order. Not taken: `uncalled("desk")`, a string the checker cannot
  hold to a list; `uncalled` on a row.
- **The server holds a `kogo.Db`, not its pool**, and a request's is
  that `Db` with the request's context (`Db.With`); a call hands the
  test's. `NewHandler` and `NewCalls` take the pool as before, so no
  main and no emitted Go changes. Not taken: a second server type for
  tests.
- **The desk's schema is in `testdata/schema.sql`** with the tables it
  reads alone (`parcel`, `parcel_dispatch` with the columns the desk
  writes, `depot`, `pallet`, `clerk`, `desk_session`), and the desk
  declares its own `DepotEnv`. Not taken: lifting `examples/34_work.kg`
  with it, which needs the runner. The runner's build adds the
  dispatch's other columns.
- **A row's Go is `rpc.TableRow` or `rpc.UnservedRow` with the list's
  name**, `example.parcels.desk`, which `uncalled` matches. Not taken:
  the Go table's address, which a copy of the value would not keep.
- **`refused()` on an answer says what it answered**, "the call was
  not refused: it answered 7". Not taken: the `Called`'s Go form.

## The prelude's reference in its declarations (DEV-1452), 1 Dec 2026

- **Six names are approved and not built, not four.** Besides
  `containsMatchIn`, `isDigit`, `sorted` and `uppercase`, which
  DEV-1450 counted, the old lists named a `Map`'s `values` and a
  `String`'s `replace` with no `Regex`, and `kogo check` refuses both
  (`unknown-name` and a `type-mismatch` for a `String` where a `Regex`
  is wanted). Spec 12's one line names all six. Not taken: the four,
  which would leave two names promised nowhere and refused.
- **A rule a deleted list carried is a comment beside its name** in
  `prelude/kogo.kg`: that collections are immutable, how a key is
  found, `lines()`, `minOf`, `coerceIn`'s and `roundToLong`'s panics,
  `Decimal`, `Uuid`. The names alone went. Not taken: keeping them in
  spec 12, which would leave package prose there.
- **A paragraph about several declarations sits over the first of them
  in the file**, as the brief has it, and the files keep their order:
  how a time writes itself over `Instant`, the table of Go's client
  over `Http`, the address rule over `Address`. A comment speaks of
  the declarations after it up to a blank line or the next comment, as
  spec 12 says, so a blank line ends each comment's run, and a
  paragraph about names across the whole file (`java.time`'s panics,
  `kogo.http`'s logging) is in the package's comment (DEV-1452's
  Review, item 1). Not taken: reordering a file to fit its prose,
  which would make a move a reordering too; rewording spec 12's rule
  to "a comment speaks of what it names", which `test.kg`'s
  assertions comment, with its "Each", needs the run for.
- **The spec's tables are plain text in a comment**, in aligned
  columns or a list, since a `.kg` file is read as text. Not taken:
  Markdown's pipes, which read badly unrendered.
- **A message points at the file of the package whose rule it is**:
  `zone-offset` and the four `layout-` codes at `prelude/time.kg`, and
  `eml`'s panic at `prelude/mail.kg`. `regex-pattern`, `sort-key` and
  `set-operand` keep `spec 12`, since "Where the prelude differs" holds
  their rule. Not taken: `spec 12` for all, which now holds none of
  the first two's rules.
- **Spec 12 says in one sentence which file is which package**, so
  the reader who opens the section finds where each package's
  reference is. Not taken: a table of packages with what each holds,
  which was a condensed reference the Scope rules out and repeated
  each file's package comment (DEV-1452's Review, item 2).
- **This log's mentions of section 12 stand**: each says what was
  decided then, and a later reader takes "spec 12" in an entry before
  this one as the section it was.

## The drop of a test's copy past a worker (DEV-1451), 1 Dec 2026

- **A refused forced drop is followed by a plain one**, `drop database`
  without `force`, when Postgres says 42501 (a backend the tests' role
  may not end). First the runner ends the sessions of the tests' own
  role on the copy, since the refused forced drop ended none. The
  plain drop cancels an autovacuum worker on the
  copy itself, with no grant, and waits Postgres's 5 s for any other
  session; one still there then fails the test with the copy, the
  pid and what to change. Not taken: the forced drop tried again on a
  timer, which waits for the worker to finish rather than cancelling
  it, and needs a bound and a pause of its own. Reopen if Postgres
  lets `pg_signal_autovacuum_worker` through a forced drop, or stops
  cancelling workers in a plain one.
- **The test's backend is a session of `kogo_other`**, a role that
  `mise run testdb` makes and the tests' role is no member of, closed
  300 ms into the drop. Not taken: a real autovacuum worker, which
  takes a table slowed on purpose and up to a nap of a minute to
  arrive.

## The spec's forms in a file each under `spec/` (DEV-1453), 1 Dec 2026

- **Each file begins with a title**, `# Kogo v0 specification:
  <form>`, then the section as it was. Not taken: the section's own
  heading as the file's first line, which leaves a reader of the file
  alone no word that it is part of the spec.
- **A pointer that names `spec.md` and a moved section names the new
  file instead**: `spec/15-operations.md 15.4`, or the file alone for
  a whole section. Not taken: "spec 15.4" with no file, which leaves
  the reader to the map. A pointer that gives the number alone, as
  "spec 15.4" or "(15.4)", stands: the numbers are kept.
- **15.5's row for a call out that got no answer points below**, at
  the section's own bullet that says what counts as no answer and
  what the panic's message holds; `prelude/http.kg` never said it
  (DEV-1452's Review, item 13). Not taken: the sentence copied into
  `prelude/http.kg`, since the status is the server's and 15.5 says
  it already.
- **15.7's sample of the checker's words** names the new file, since
  the message it quotes does. It and the row above are the moved
  text's only changes but 13.1's new sentence.
- **This log's mentions of `spec.md` and a moved section stand**, as
  DEV-1452's did for section 12: each says what the spec held then.
- **`doc/clerk.md`'s check on a diff that changes the spec takes in
  `spec/`**, in its two places, so a change to a form is read against
  the Scope as one to `spec.md` is. Not taken: leaving it to
  `spec.md`, which would loosen the check by the move. AGENTS.md's
  Code review line, "(in Kogo, `spec.md` too)", stands: it is in the
  part kept the same as cusoon2's, and the map leads to `spec/`.

## A test is a declaration, a sentence and a body (DEV-1456), 2 Dec 2026

- **A test is `test "sentence" { tx, env -> }` or `committing "sentence" { db, env -> }`,
  a top-level declaration of its test file, and the file states `environment Env` once**
  (Greg, 2 Dec 2026). This reverses "A test is a value" and "The list names its
  environment" of 19 Nov 2026 above, and with them the list, its checks, the
  rule that a test's val stands in a list, and the break after `=`. Greg's reason: a test
  reads at a glance, what is tested in the sentence and how in the body; the val's name
  was read by nobody and written twice, once in the list, and the body sat a level deeper
  than a fun's. Ruled before the translation of cusoon2's tests grows from 63 tests to
  about 800. His note: if the spelling is disliked, a script changes it again, as one
  changed it here. Not taken: `committing("sentence") { }` as a top-level call, which reads
  as an expression to assign or loop over; `tests<OpsEnv>` as the header, which reads as
  an unfinished expression; one environment per program (turned down 19 Nov 2026);
  keeping a test a value, which none of the 63 used as one. Reopen if a test made for
  each case is asked for: it needs a form of its own.
- **Two tests of a file with one sentence are a compile error, `duplicate-test`** (Greg,
  2 Dec 2026): the sentence is the only handle a person has on a test.
- **A test's Go function is named by its file and place, `booking_test_3`, and the file's
  `test.List` by its file, `booking_test`** (DEV-1456). The issue asked for a name from
  the sentence instead if a Go panic's trace showed the Go name and not the `.kg` line:
  it shows both, since the emitted Go's line directives make every frame's place the
  `.kg` line, and the runner recovers a test's panic and reports the sentence, file and
  line. A name renumbers when a test is inserted above it, which changes only Go that no
  one commits: `kogo emit` leaves tests out. A file name that starts with a digit is led
  by `t`, as `t23_test`, and a rune Go takes in no name becomes `_`. Not taken: a name
  from the sentence, 60 runes and more of camel case for most of cusoon2's tests.
- **`test`, `committing` and `environment` are read as words at the start of a
  top-level declaration of any file**, a test's followed by a string and the header by a
  type on its line, and the checker refuses either outside a `_test.kg` file,
  `test-file`, saying to move it into one (DEV-1456). The issue said "of a `_test.kg`
  file": read only there, the same lines elsewhere would be a syntax error that cannot
  say what to do. Each is a name like any other everywhere else, so `val test` and `fun
  committing` still compile.
- **The checker's words for the header** (DEV-1456): a file with tests and none, "this
  file holds tests and does not say what their env is: write environment Env after the
  imports, with the type every test's env takes, or environment Unit for none"; a second,
  a parser error naming the line of the first and saying to remove this one; one after a
  declaration, "move it up"; one in a file with no test, "remove the line, or add a test".
  The old list is a syntax error that gives the new form. Codes: `environment`, and
  `syntax` for the list.
- **A sentence is written out whole, with no template** (DEV-1456): it is compared for
  `duplicate-test` and is how a person finds the test. Not taken: a `$val` in it, which
  no test has written.
- **A test file whose tests cannot run is reported once, at its `environment` line**
  (DEV-1456): `no-env`, `not-linked` and `outside` are a file's now, with `test` empty
  and the message naming the file; `kogo test` hands the runner `KOGO_TEST_FILES`, a
  file, its package and the header's place each line, where it handed
  `KOGO_TEST_LISTS`. Not taken: reporting each test of the file, which says one fault
  as many times as the file has tests.

## The forms `job`, `effect` and `work`, and `serve` (DEV-1436), 2 Dec 2026

- **`Act` has five words, `Success`, `Declined`, `NotMade`, `NotYet`
  and `Unknown`, each a fact about the write** (Greg, 2 Dec 2026,
  DEV-1449). `NotYet(why)` is new: not made this time, since the
  service never got to answer, which mail's send that never left
  needs and which had no honest word. The runner treats it as
  `Unknown`: back off, offer again, and at the limit fail as
  `Failure.Exhausted` and alert. Each word's comment says only what is
  true of the write; the runner's moves are one table, in
  `spec/18-workers.md` 18.3. Not taken: `Act.Retry`, which names a
  move among facts and is false on a queue with `attempts 1`; `act`
  answering a fact and an instruction apart, which no queue of the
  three looked at needs; failing a `NotYet` row at the limit as "not
  made", unsound, since `Unknown` and then `NotYet` twice would be told
  as not made though the first attempt may have been. Reopens for a
  queue with a limit above 1 whose advice to ops differs between the
  two words, which needs the runner to remember a doubt across
  attempts, a column on every effect's table.
- **One count, `attempts`, bounds `NotYet` and `Unknown` alike**
  (Greg, 2 Dec 2026). Not taken: a limit for each word, an optional
  line beside `attempts`, about 25 / 30 and no new column. Reopens for
  a queue with no key and a limit, or if cusoon2 wants an invoice run's
  unreached charges tried again; it adds without touching the words.
- **The row's side says `Declined` too: `Failure.Declined` and
  `Outcome.Declined`** (Greg, 2 Dec 2026), to match `Act.Declined`;
  `Exhausted`, `Unrecorded`, `Outcome.Retry` and `Outcome.Done` keep
  their names. Not taken: `Failure.Unknown` for `Exhausted`, which
  reads as "we do not know why it failed". Reopens with the words.
- **The runner's columns are written once, `work.Columns` in the
  runner's Go, and the checker reads that list** (DEV-1436; the lead
  leaned yes, 1 Dec 2026). It costs the checker an import of
  `prelude/kogo/work`, which pulls in pgx, as `sqlpass` already does.
  Not taken: a list in each, held equal by a test, two copies and a
  rule to keep them in step.
- **Naming a marked fun in a queue is a use of it**: the queue's file
  opts in to the marker, `opt-in`, as a file that called the fun would
  (DEV-1436; `doc/work.md`, "Over, then enter", left it to the build).
  A queue is what has the runner call it, so the file that writes the
  queue is where the permission is asked. Not taken: no opt-in, which
  would let any file have a marked binding of a tenant called by
  naming it in a queue. cusoon2's `enter` is a two-line fun of the
  queue's file in any case, so either reading costs it nothing.
- **A test file whose environment holds a `Db` and that holds a
  committing test is refused by the checker, `env-db`, at its
  `environment`** (DEV-1436, from DEV-1433's Ruling, which put the
  refusal where the test runner takes the file). The type says it, so
  the compile error comes first, with a line, and no reflection over
  the value at run time. Not taken: the runner's refusal beside
  `outside`, which would hold the same rule a step later.
- **The checker's codes are fifteen, named for the rule broken and not
  for the part**: `queue-part`, `part-order`, `step`, `tx-kind`,
  `holds-tx`, `act-db`, `soonest`, `effect-table`, `effect-row`,
  `duplicate`, `work`, `unserved`, `alert`, `clock` and `opt-in`
  (DEV-1436). The sketch's gave each part's word as its code, nine
  codes for one rule, that a fun fits its part. Not taken: those.
- **The alert is a `fun` or an `action fun`** (Greg, 1 Dec 2026, gap
  9), so the sketch's refusal of a plain fun goes, and its own code,
  `no-alert`, folds into `alert`.
- **The effect's row is read by `select <columns> from <table>`, the
  statement the checker had Postgres check, to which the runner adds
  `where id = $1 for update`** (DEV-1436). The sketch emitted the SQL
  pass's wrapped text, `select … from (select …) _`, where the runner's
  `where id` named the outer query, and so needed the row's class to
  hold an `id`. Not taken: that.
- **`serve` and `serveEach` take a `Db` alone**, in a committing test
  (DEV-1436; `doc/tests.md`). The sketch's forms on a `SerializableTx`
  go: the runner opens its own transactions. A pass the runner would
  log as broken fails the test with its log's errors, without times,
  so a failure reads the same at each run.
- **A call of `serve` or `serveEach` in a plain `test`'s block is
  refused, `plain-serve`, at the call** (DEV-1436, the lead's Ruling
  on the Review's item 9). The checker knows the test whose block it
  reads, and nothing more: a fun of the test file that takes a `Db`
  and serves a queue may be handed a plain test's environment `Db`,
  and is not caught, since following a `Db` through funs would be a
  flow analysis for one rule. Not taken: rewording 16.6 to describe
  and not rule. Reopens if a plain test is found committing through
  such a helper.
- **An effect's table is one effect's by its name without the schema**
  (DEV-1436, the Review's Fix 2), as the runner keys each row: `q` and
  `public.q`, or `x.t` and `y.t`, are one table to the key.

## The queues' lines of the printed table (DEV-1437), 2 Dec 2026

`doc/work.md`, "The list of work", and `doc/gates.md`, "The table is
printed", are the design; these are the choices they left open.

- **The table's command is built here, `kogo table <dir> <file>`,
  with the queues' lines alone** (DEV-1437). The issue took the gates'
  printer as built, and it is not: `doc/gates.md` says "Designed and
  not built". Printing the operations, their gates, the list heads and
  `action` is its own issue; this command is where they go. It writes
  the file it is given, as `kogo ts` writes into `<out>`, and leaves
  test files out. Not taken: building the operations' lines too,
  several times this Budget; printing to stdout, where `check`'s
  errors go; stopping with no build. The roadmap's "the printed
  table's command is named when it is built" is settled by this.
  Reopens: the operations' issue, which may rename it.
- **A queue's lines are over every fun it names that takes a `Tx`,
  `failed` and `recovery` included** (DEV-1437). `doc/work.md` names
  `over`, `enter`, `prepare`, `record` or `next`, `run`; its rule is
  "every function it names that holds a transaction", and a `failed`
  that writes is an unattended write a reviewer wants. Not taken: the
  four the passage lists.
- **An effect's table is below its first line where the queue's own
  funs touch it** (DEV-1437): the printer adds nothing and removes
  nothing, so `examples/34_work.kg`'s `recordBooking`, which writes
  `parcel_dispatch`, shows it on `writes`. Not taken: dropping the
  effect's table from the lines, which has the file hide a write the
  code makes. The lead's Ruling, 2 Dec 2026, kept it: `doc/work.md`'s
  "and not below" said more than its reason, and now says this.
- **`reads` is Postgres's `select` permission of the table**, a new
  `sqlpass.Table.Reads` (DEV-1437): an `update` with a `where` or a
  `returning` reads what it writes, a bare `insert` does not. Before it
  the tree's select bit was dropped. Not taken: listing every table a
  statement names as read, which prints a bare insert's table on
  `reads`; a `select` word among `Needs`, which the gate's check reads
  as a write.
- **`asks` is a call of `kogo.http`'s `Http.ask`, and `acts` a call
  of any `action external fun`**, each printed as the program's fun
  that makes it, `<package's last name>.<name>` (DEV-1437). A binding
  no longer says `lookup`, so `ask` is the one call the checker can
  tell as a lookup. A call reached from a fun that takes a `Tx` is
  marked `(in transaction)`, for any queue, not a job's alone. Not
  taken: an application's own non-action binding counted as an ask,
  which nothing marks.
- **No `(keyed)` mark on `acts`** (DEV-1437): the keyed call and the
  check that an `act` makes one call are not built (DEV-1436's Scope).
  It comes with them.
- **Queues in the order of their names; the names' column aligned
  by `text/tabwriter` with three spaces, and each word below padded
  to nine**, which gives `doc/work.md`'s sample to the space
  (DEV-1437). A job's first line has no tab after `job`, so a second
  tabwriter column would narrow from queue to queue. Not taken: the
  order of the files, which moves with a rename of a file.
- **A call of an interface's fun reaches every override of it**, in
  each type that implements the interface (DEV-1437's Review): the
  checker does not know which runs, and leaving one out drops a write
  from the file. Not taken: only the overrides of the types the
  program builds a value of. Reopens: the same walk for a gate's
  writes, DEV-1460, which DEV-1461 made.
- **The lines are recorded by the checker on `check.Queue`, once the
  program has no error, and a package of its own, `table`, prints
  them** (DEV-1437; rule 3). Not taken: printing in `cmd/kogo`.

## The operations' lines of the printed table (DEV-1461), 2 Dec 2026

`doc/gates.md`, "The table is printed", is the design; these are the
choices it left open.

- **Lists first, by name, then the queues by name, in one file**
  (DEV-1461). Each list is its head and then its rows in the list's
  order, which is the author's and the TypeScript's; two lists of one
  name in two packages go by package. Not taken: queues first; every
  row of the program by name, which parts a list from its head;
  rows by name within a list.
- **Each list's rows, and the queues, align their names apart**: a
  `text/tabwriter` block each, three spaces after the longest name,
  the words under a row padded to thirteen, `gate reads` and three
  (DEV-1461). So no operation's name moves a queue's line, and
  `TestTable` holds as it was. `doc/gates.md`'s sample had two spaces
  after its names and now has three, as the queues have. Not taken:
  one column for the file.
- **`action` for every operation whose fun is an `action fun`,
  ungated too** (DEV-1461), as the issue's Scope says; the design's
  sentence names a gated row, and its sample's `completeEmailLogin`,
  which acts, had no word, and now has it. Not taken: gated rows
  alone, where an ungated operation's running outside a transaction
  is read only from its missing `runs`.
- **`runs` where the server opens the row's transaction**: a gated
  row's, an action's gate's included, and an ungated operation's on a
  `Tx`; none for one on a `Db`, as the sample's `completeEmailLogin`
  (DEV-1461). Not taken: a `runs none`.
- **An ask is `(in transaction)` where its root runs in one** (a gate,
  a check, gated work that is not an `action fun`, an ungated
  operation on a `Tx`, a queue's fun but `act`), **or where the fun
  that asks takes a `Tx`** (DEV-1461). So an ungated operation on a
  `Db` that asks inside its own `db.tx` block is not marked: the
  checker walks funs, not blocks. Not taken: following which lambda a
  call is in.
- **A gate's locks, and a check's writes, locks and asks, are not
  printed** (DEV-1461): a list's head names only what its check
  reads. The design names none of these lines, and the Scope builds
  no line it did not take. A gate on a `Tx` may lock (15.2). Reopens if
  a reviewer wants it: `gate locks` would be one line.
- **Commands are not printed** (DEV-1461): the Scope is the
  operations'. DEV-1468 prints them; see below.
- **A gate's refusal walks every override of an interface's fun it
  calls, by the one walk the printed table makes**, `checker.walk`
  (DEV-1461, folding DEV-1460), as 15.8 has for a queue: a gate that
  calls `s.stamp(tx)` on a `Stamp` is refused where a `data object`'s
  override inserts. Not taken: only the overrides of the types the
  program builds a value of. 15.2 said the call was not followed, and
  now says it is.

## Reading with Greg on the board (DEV-1458), 2 Dec 2026

- **The bullet sits after Guide in both `AGENTS.md`**, as the issue
  asked, its three cases as nested bullets, the first such in the
  Workflow. Not taken: prose paragraphs, which would hide the two
  phrases Greg says.
- **`doc/lead.md` gets two rows, `Found:` and `Guide:`, above "any,
  labelled `lead`"**, so a labelled issue whose newest note is one of
  them is not read as a clerk's hand-on. The `Guide:` row is beyond
  the Scope's words: with the guide now labelling, its note would
  otherwise fall to "Answering the clerk", which reads `Clerk:`
  comments. Not taken: one row for both, whose moves differ.
- **The brief line sits under "Choosing how a step runs", before a
  port's brief**, beside the other rules on what a brief holds.
- **`doc/clerk.md` is unchanged**: its table already exits on any
  issue labelled `lead`, and a note is no step. Reopens if a label of
  its own for these notes is added (the Scope's "Not here").

## A refused session is `NotSent` (DEV-1462), 2 Dec 2026

- **A 4xx or 5xx reply to the greeting, to EHLO and its HELO, to
  STARTTLS or to AUTH is `NotSent(why)`; `Refused(code, reply)` is
  one to MAIL FROM, a RCPT TO, DATA or the message's end** (Greg, 2
  Dec 2026, replacing "at any command" of DEV-1439 above). A wrong
  password is a 5xx at the login, and a sender that gives up on a 5xx
  would fail every queued message. Not taken: a field on `Refused`
  naming its command, with which `code >= 500 -> Act.NotMade` still
  compiles and is wrong at a login.
- **`why` is "the server refused the session at <where>: <code>
  <text>"**, `<where>` one of `the greeting`, `EHLO and HELO`,
  `STARTTLS and the EHLO after it` (Go's `StartTLS` sends EHLO again
  once TLS is up) or `AUTH`, and `<text>` the reply without its code,
  a multi-line reply's lines joined by `\n`, as `Refused`'s `reply`
  is.
  Not taken: Go's own error text, `535 5.7.8 ...`, which does not say
  that the session, not the message, was refused.
- **A 5xx to EHLO and then a 5xx to HELO is `NotSent`, with HELO's
  code and text** under `EHLO and HELO`: Go's `net/smtp` keeps only
  HELO's reply. Not taken: EHLO's, which would need a greeting of our
  own in place of `Hello`.
- **The refusal is worded in `converse`, as each step fails**, so
  `send`'s sorting is unchanged and a later stage cannot be mistaken
  for an earlier. Not taken: a stage counter read in `send`.

## The keyed call, and the queues written clean (DEV-1482), 2 Dec 2026

- **The daemon's queues depart by name from "Kotlin RPC to Kogo,
  where nothing may change and `kogo/run.sh` compares every answer
  and row"** (Greg, 2 Dec 2026, on cusoon2's DEV-1127; DEV-1463's
  answer). The eleven queues are written clean from DEV-1463's draft
  in eight slices, with no side-by-side run, no concurrency test
  against the Kotlin and no Kotlin-first slice. His reason: the shape
  the Kotlin's queues have on `renew` has never run in production,
  only `master`'s far smaller daemon has, so matching it tests
  nothing; load and soak tests are thought about after. What stays:
  the Kotlin is where each queue's rules are read, each rule kept
  under a test or dropped by name. Reopens if a queue of the Kotlin's
  shape is found running in production.
- **`performOnce` sends its key as the `Idempotency-Key` header, in
  the place of one the handle has.** Stripe's name, and the one Go's
  transport reads for a request it may send again. Not taken: a panic
  when the handle has the header, as `withHeader` panics, which no
  service needs and costs a check.
- **`performOnce` may be sent a second time, at once and under the
  same key, as `ask` may** (`doc/work.md`, "The second send is kept,
  and stated"): the call passes Go's transport its body to make again,
  and the second send is logged. Not taken: never, as `perform`.
- **`logRefusal` takes no `KeyedAction` yet.** The brief builds three
  names, and no keyed endpoint of Stripe's says no inside a 2xx.
  Reopens when a client needs it: one line and its Go.
- **`EffectKey.text` goes with this PR** (the lead's ruling, 2 Dec
  2026), as `doc/work.md` said it would when the keyed call landed:
  with it, an `act` could send the key by hand on a `perform`, which
  tying the key to the call is for. cusoon2's draft does read it:
  DEV-1463's `chargeInvoice` logs a decline by it, a stopgap until
  `Act.Declined` holds the detail (DEV-1483), which DEV-1478 and
  DEV-1479 now wait on. The checker refuses a read of it; Go keeps
  `EffectKey_Text` for `performOnce` alone. Not taken: the text kept
  for the stopgap's sake.
- **`examples/34_work.kg`'s `book` is the example that charges
  through `performOnce`**, a courier's booking and not a card's
  charge: its tests in `cmd/kogo/testdata/work` already read the key
  off the stand-in's request, once and at each of three attempts. Not
  taken: a Stripe example, which would repeat `doc/charge.md` in a
  second file.
- **The printed table shows a keyed call as any action**, by the fun
  that makes it: `doc/work.md`'s and `doc/charge.md`'s `(keyed)` mark
  is dropped from their sample tables. Not taken: a mark, which the
  checker would need to tell the two actions apart for.
- **The roadmap's queues row lists the slices in the order the lead
  filed them** (DEV-1474, 1476, 1475, 1457, 1477, 1478, 1479, 1480),
  not DEV-1463's numbering, whose 2 to 5 the lead reordered.

## A stand-in for SMTP (DEV-1481), 2 Dec 2026

- **`standIn(like: Smtp, answers)`, an overload of HTTP's, with
  `Answer`, `answer`, `hangUp`, `silence`, `Sent` and `seen()`
  shared**, so a reader of one stand-in knows the other. Not taken:
  `SmtpAnswer`, `smtpAnswer(...)` and the like, a second vocabulary
  for the same four acts.
- **It gives an `SmtpStandIn`, whose handle is `smtp`**, where
  HTTP's `StandIn` has `http`: a test that asks an SMTP stand-in for
  `http` is a compile error. Not taken: one `StandIn` with both,
  the wrong one a panic.
- **One answer a send, not a command; `Answer.at(command)` says
  where it is given, the message's end by default, and every other
  step says yes.** An SMTP send is one conversation of many replies,
  and a test scripts the one that matters: `answer(250, "queued")`
  takes the message, `answer(550, "...").at("RCPT TO")` refuses a
  recipient, `hangUp()` and `silence()` at the end are `Unknown`.
  The steps are named as SMTP names its commands, with `"greeting"`
  and `"end"` for the two that are none. Not taken: a
  script of every reply, which says nine yeses to test one no.
- **The handle is `like`'s in its login and its time limit, and
  speaks plain SMTP to 127.0.0.1**, where HTTP's is like in all but
  its address: a stand-in has no certificate to offer STARTTLS or
  SMTPS with. AUTH PLAIN still goes, since net/smtp sends a login to
  this machine in the clear. Not taken: a certificate made for the
  test and trusted by the handle, a second path that a test alone
  takes.
- **EHLO offers STARTTLS only when an answer is `at("STARTTLS")`**,
  so that a refusal there can be scripted.
- **`first` is refused on an SMTP answer, and `at` on an HTTP one**,
  `standIn` panicking at its line: the Scope names no block before a
  reply, and a mail sender's test of a row changed while the send
  was out reopens it.
- **`seen()` is each send, as HTTP's is each request: `from` and `to`
  as far as the envelope came, `body` the message as read or `""`**.
  `body` is a `String`, as HTTP's, since `eml` writes ASCII. Not
  taken: the messages taken alone, which hides a send refused at
  RCPT TO; a `ByteArray`, which only `assertContentEquals` reads.
- **A send past the script is refused 554 at the greeting**, so it
  is `NotSent` and reaches nobody, and fails the test as HTTP's
  does.
- **The server is `prelude/kogo/mail/smtptest`, moved out of the
  binding's tests**, which now use it too: one scripted server, as
  the brief asked. Its stages took the names the Kogo test writes,
  `"MAIL FROM"` for `"MAIL"`, `"end"` for `"."`.
- **The example's operation sends a kept letter through `call`**
  (`examples/30_mail.kg`, `35_mail_test.kg`): a test calls no action,
  so `send` is reached as the server reaches it. Its test main is
  `cmd/kogo/testdata/standinmain.go`, whose `Smtp` is a closed port
  over SMTP_TLS with a login.

## The commands' lines of the printed table (DEV-1468), 2 Dec 2026

- **The commands come last, after the queues**, each list by name
  (by package where two share one), its commands in the list's order.
  So no line of an operation or a queue moves, and a file without a
  command is as it was. Not taken: after the api lists and before the
  queues, beside the other lists, which would put a block between
  lines that a reviewer has already read in that order.
- **A list's head is `commands <name>   ungated: run on the
  server`**, as an unchecked api list's says why it has no check: a
  command has no gate because whoever runs the binary on the server
  is trusted (spec 17). **A command's first line is its name and
  `command`** in the column where an operation names its gate, and
  `action` after it for an `action fun`, as an operation's. Not
  taken: `owner`, the role a command often takes, since it takes it
  in its own SQL, which the checker does not read for a role and which
  a command need not do; and `ungated` on each row, which the head
  says once.
- **No `runs` line**: a command takes a `Db` and opens its own
  transactions, as an ungated operation on a `Db`, which has none.
  An ask is `(in transaction)` where the fun that asks takes a `Tx`.
  The words below a command are padded to thirteen, as an
  operation's. Not taken: a `runs` per `db.tx` block, since the
  checker follows funs, not blocks.

## `?: error` for a null that is a bug (DEV-1486), 2 Dec 2026

Greg ruled on DEV-1471's and DEV-1472's Answers (2 Dec 2026): `x ?:
error("why")` is the one form for "null here is a bug", as the twin of
`?: raise`; `requireNotNull` and `checkNotNull` leave the language, in
test files too, so the checker and not a brief holds the convention;
`panics-on-input` refuses `?: error` on the input; the emitter writes
it as the one call the old form gave; and tests get `assertNotNull`,
which gives the value and does not narrow. Not taken: the convention
with both old names kept, which a run copying its neighbour would
write. This replaces `requireNotNull` and `checkNotNull` in the entries
above (DEV-1391's four names are now `require`, `check` and
`?: error`). Reopen narrowing when translated tests want it: about 4 of
209 `!!` in cusoon2's Kotlin tests would use it. What the issue left to
the run:

- **The two names are refused as `x!!` is, `kotlin-not-null-assertion`,
  where nothing declares them**, as `apply` and `withError` are, so a
  program may still declare a fun of the name. Not taken: reserving
  them, which no other name of Kotlin's library is.
- **`panics-on-input` points at the word `error`**, the one to change,
  and names `?: raise`, since `ensureNotNull` would turn the line
  round.
- **The one call is for an `x` of a `T?` alone.** A bare `T` that may
  stand for a nullable type keeps the branches `?:` gives, as its Go
  is no pointer to hand over. The Go fun keeps the name
  `RequireNotNull`, which no `.kg` file declares; `CheckNotNull`, its
  second name, is gone.
- **A `requireNotNull`'s sentence that states the promise is turned
  round in the Kotlin first** (`doc/porting.md`), as any fixed sentence
  is: after `?: error(` it reads backwards, and the side-by-side run
  compares a panic's words, as it did in cusoon2's conversion, where 241
  cases differed until three sentences of the Kotlin's moved too. Not
  taken: the port's words alone, which needs the comparison loosened.

## A test calls a row of another package's list (DEV-1489), 2 Dec 2026

Greg's ruling on DEV-1470: a test file imports another package's api
list by name and calls its rows (spec/16-tests.md 16.5).

- **The list is imported by name**, `import shop.desk.desk`, as any
  declaration is (spec.md 2). Not taken: the list in scope by its bare
  name in every test file, with no import, which is possible since no
  two lists of a program share a name; but then `import-cycle`, which
  reads imports, would not see an ops test naming the storefront's
  list, and the cycle would be Go's at the build.
- **Not taken: the gate and work called by hand** through a helper,
  kept for good: no check runs, and the gate is the helper's copy, so
  a stricter gate in the list leaves the test passing
  (`doc/tests.md` section 9).
- **Not taken: the tests or the lists placed differently**, as both
  lists moved into a package that imports both, with every test that
  calls a row: it parts a port from the Kotlin, whose lists sit
  beside their operations, and two lists that share an operation's
  name could not share a package.
- **An import of a list in a program file is `test-only` at the
  import**, as the list's name is in code; **one of the file's own
  package is `own-import`**, and in a test file so is any import, of
  a list or not, whose name or `as` is a list of the importing
  package, as for its own `val`. An import of a name that is both a
  fun and a list brings both to a test file, and the fun alone to a
  program file, as before. A test file that reads as a value a list
  it has not imported is told the import to add; a call or a type of
  that name is not. Not taken: `unknown-import`, which says the
  package declares nothing of that name.

## `single { }` and `singleOrNull { }` (DEV-1492), 2 Dec 2026

- **The no-argument forms' Go names change**, `List_Single` to
  `ListT_Single_fun` and `List_SingleOrNull` to
  `ListT_SingleOrNull_fun`, by the naming rule (DEV-830) once an
  overload joins them, as `firstOrNull`'s did. Every emitted program
  that calls `single()` or `singleOrNull()` moves, cusoon2's committed
  Go included, for good. This is an exception to `doc/roadmap.md`'s
  rule of 27 Nov 2026 that a change to Go cusoon2 has emitted waits
  for the batch after the port (Greg, 2 Dec 2026): the rename is the
  same whenever it lands, `firstOrNull` already emits under its long
  name, and the tests being ported now are where the long
  `.filter { }.single()` lines are read. Not taken: the predicate
  forms in a package of their own, which keeps the old names until a
  later rename; or holding the PR for the batch, which leaves new
  code writing `.filter { }.single()` until then.

## `Act.Declined` carries a detail (DEV-1483), 2 Dec 2026

`doc/charge.md` Q9, settled b on 25 Nov 2026: `Act.Declined(words,
detail)`, with the runner storing `detail` in `last_error`
(spec/18-workers.md 18.3).

- **The detail goes in `last_error`, the runner's column, and no new
  one.** It is `text`, null allowed, already on every effect's table,
  so a table without it is `effect-table`, as before, and a table whose
  effect never declines needs it all the same, as every runner's column.
  The customer's words are not stored by the runner: `failed` is handed
  them and stores them where the application shows them. Not taken: a
  column of its own, `declined_detail`, which would make every effect's
  table carry a column most never fill, or be optional and be checked
  by whether a queue's `act` can decline, which the checker does not
  know.
- **The alert's cause is the detail**, as it is `last_error` for every
  other failure. A decline alerts only where `failed` or `recovery`
  panics, and then the detail is what ops need. Not taken: the words and
  the detail together, which tells ops nothing the row does not.
- **`Act.Declined`'s detail is a `String`; `Failure.Declined`'s is a
  `String?`**, null where `prepare`'s `Left` declined, whose words are
  stored in `last_error` as before. Not taken: a `String?` on `Act`,
  which lets an `act` drop the detail by writing null; and the words
  repeated as `prepare`'s detail, which says a detail exists where
  none does.

## The printed table shows an effect's soonest (DEV-1484), 2 Dec 2026

DEV-1463 found that `kogo table` was silent on `soonest`, so a change
of the order in which a queue serves its rows would be no diff
(spec/15-operations.md 15.8).

- **`soonest` is a line of its own**, the first under the effect's
  head, `soonest  express_since`, with the word in the column the
  queue's other lines use. An effect without it has no such line, so
  the tables of queues that state none do not move. Not taken: on the
  first line, after the table and before `attempts`, which keeps the
  block one line shorter but lengthens a line that already holds the
  name, kind, table and attempts, and a change of order there reads as
  a change of the queue's head.
- **Only an effect has it**: a job has no `soonest` (its `next` picks
  its rows), so no job's block changes.

## A body that is not JSON is 415 (DEV-1501), 2 Dec 2026

DEV-980's audit found the handler read no `Content-Type`, so a plain
form on another site could post `text/plain` with no preflight; Greg
said yes to refusing it (spec/15-operations.md 15.5).

- **After the check, the 404 and the 405, before the body**, for every
  operation, one with no input too: a forged form meets the check's
  403 first, and an operation with no input (the logins and logouts
  that set cookies) is covered. Not taken: inside the branch that
  reads an input, which leaves those open.
- **The media type alone is read** (`mime.ParseMediaType`), so a
  charset or any parameter passes; a media type that does not parse,
  or none, is refused; a parameter that does not parse is ignored, as
  a charset is. Not taken: the header compared whole, which
  refuses `application/json; charset=utf-8`.
- **A test's `request()` carries `Content-Type: application/json`**,
  as a browser's call must, so an operation that reads the header
  sees what it would be served; a test's call still does not refuse
  another type, as it does not refuse another method. Not taken: the
  415 in a test's call too, which tests the handler's order again in
  every program's tests.

## A refused replay is a write that may have been made (DEV-1499), 2 Dec 2026

Greg, 3 Dec 2026, DEV-1494's question 2 (a): a replay whose `prepare`
refuses or panics fails as a write that may have been made
(spec/18-workers.md 18.3; `doc/work.md`, "Retry is each queue's stated
choice").

- **The failure is `Failure.Exhausted`, outcome `Exhausted`.** It is
  the one arm whose meaning includes "a write may have been made" and
  that alerts with the queue's recovery, and it is what a queue's
  `failed` and `recovery` already turn into "may have been charged".
  Its comment widens from "the attempts ran out" to "the runner will
  not try again". Not taken: `Failure.Unrecorded`, which says the
  write was made, and the runner does not know that; and a new arm,
  as `Failure.Abandoned`, which tells ops the cause the alert's text
  already tells and makes every queue's `failed` and `recovery` grow a
  branch, a change to the language the issue ruled out.
- **A replay is read at the claim**, `claimed_at is not null`, in the
  claim's own select. Not taken: `attempts > 0`, which takes a row
  backed off after `NotYet` for a replay, though its `claimed_at` was
  cleared.
- **The rule reaches spec 18.3 and 18.4**, beside the table of what
  the runner does, though the issue named only `doc/work.md` and the
  prelude's comments: the spec states the runner's moves.

## The lead's watcher (DEV-1529), 3 Dec 2026

- **The lead runs one background wait, `lin watch`** (Greg, 3 Dec 2026,
  after six sittings' trial; `doc/lead.md`, "Keeping it short"), which
  wakes it when an issue is newly labelled `lead`. It takes the place of
  "Only Greg wakes you", which made Greg the doorbell.
- **A key is taken by `lin watch --read`**, not by the ring: one that
  rang and was never read rings at the next start. Not taken: reading
  the background command's output file, whose path Zed shows Greg as the
  call's title.
- **"Wrap up" ends a sitting** (Greg, 3 Dec 2026; `doc/lead.md`,
  "Ending").

## The README around locality and checks (DEV-1532), 3 Dec 2026

- **The README is the text Greg agreed on 3 Dec 2026**, and its
  example is `examples/36_hello.kg`, byte for byte, so the examples'
  tests check what it shows. Its list is `api reception`, since
  `24_gates.kg` holds an `api desk` and the examples are one program.
- **"One name, from the page to the function" (DEV-1548), 4 Dec
  2026**, added after "Checkability" on Greg's yes to its words. The
  README showed a list and never said that a row's first word is the
  function itself, so that one name runs from the page through the
  list to the fun, and that the compiler checks a gate fits its work.
  Its last paragraph meets a tRPC user in three sentences. Not taken:
  the comparison's tables in the README, which age with tRPC's
  releases and stay on the issue. With it, `spec/15-operations.md`
  15.6 says the TypeScript file is checked in and an application's
  checks write it again, as 15.8 says of the table, since the
  README's "the page does not compile" rests on the file being
  current.
- **"No exceptions" (DEV-1549), 4 Dec 2026**, added after "One name"
  on Greg's yes to its words. The argument and the four facts are his.
  What changed from his draft, and he accepted: his teacher's name is
  out, "People struggle" stands for "I always struggled", and two
  paragraphs are added, on panics, which no signature shows, and on
  Arrow, whose names these are. Its Kogo program is
  `examples/37_order.kg`, byte for byte after the package line.
- **An error's article follows the type (DEV-1549), 4 Dec 2026**: the
  checker writes "an" before a name that begins with A, E, I or O, as
  "an Either<String, Uuid>", in `errorf` alone, and leaves what a
  message quotes as it was written. One that begins with U keeps "a",
  as Uuid and Unit are said, and so does one written with its package,
  `a.Area`. Not taken: an article chosen by each message, or an issue
  of its own, with the README showing "a Either" till then.
- **"No locks" (DEV-1927), 19 Dec 2026**, added after "No exceptions"
  on Greg's yes to its words, with a bullet in "From Rust or Go"; its
  program is `examples/38_checkin.kg`, byte for byte after the package
  line. Spec 7 says it plainly. Of the draft, "as a worker does its
  rows" is cut, since a queue has one worker (18.4), and "no lock" is
  "no lock of its own", since SQL may take one (10.2). "Must take a
  `SerializableTx`" became "says so by taking" one, on Greg's word: the
  README claims the check on the caller, `needs-serializable`, not
  10.7's rule on the author, which no check holds.
- **The README's examples are held to their files (DEV-1934), 19 Dec
  2026**: `TestReadmeExamples` in `cmd/kogo` wants a `kotlin` block
  equal to each of 36, 37 and 38, whole or after its package line, the
  forms the bullets above give. Not taken: a block that contains the
  file, as the issue had it, which passes a line added to the block.
  Reopens if a README block shows part of a file.

## What a queue cannot know of its call, said once (DEV-1540), 4 Dec 2026

Greg, 4 Dec 2026: the question of a queue's call with an unknown
outcome, Stripe's above all, had been reopened at least ten times.
The rounds were read and joined (the Handoff of this issue's PR has
the table), and the limits are written once.

- **The list is `spec/18-workers.md` 18.7**, added last so that no
  section's number moves; `prelude/work.kg`'s head and `doc/work.md`,
  "Retry is each queue's stated choice", point to it. The spec's file
  is what a port's author, a Code review (`AGENTS.md`) and an attack's
  brief each read for the runner. Not taken: `doc/work.md`, 1,551
  lines of how the design was reached; the prelude's comments, which
  are a declaration's rules; this file alone, which nobody reads
  first.
- **At `attempts 1`**, which each of cusoon2's queues that send a key
  has, a row never backs off, so 18.7's third limit and the fourth's
  back-off are closed. Repeated deaths are not: two can write twice
  and record once. Above 1 all of these open, as they do for the
  spec's own `bookCourier` at `attempts 3`, and the back-off's are the
  two silent double charges for which cusoon2 refused a delayed retry
  (its DEV-714).
- **Greg's rulings, 4 Dec 2026**, on the list read through with him:
  - The list stands, with the sentence at its head.
  - A charge or a card save calls the service once, and whatever comes
    back is final. Asking again by machine is not built. If it is ever
    wanted, the row first holds the time of its first request that may
    be out: DEV-1500's column, parked.
  - A bounded queue's row is replayed once and never twice. DEV-1542
    builds it, and when it lands it reverses "`attempts 1` does not
    bound the calls of `act`" of "Taken building the runner's sketch".
  - A 429 to `performOnce`'s own second send is `HttpFailure.Unknown`,
    in the binding: DEV-1542 too. Not taken: the clients, which would
    report every ordinary rate limit as "may have been made".
- **Not taken**: reading the service's mark of a stored answer, to
  tell a replay truly refused from one that says nothing; reading the
  object back, which can show a write made and never one not made.
- **Reopens** when a queue that sends a key is to have `attempts`
  above 1: the column comes first, and DEV-1537's form (e) does not
  stand in for it. A limit of 18.7 reopens when its reason no longer
  holds, and not when it is found again.

## A replay's NotMade is tried again (DEV-1537), 3 Dec 2026

Greg, 3 Dec 2026: on a replay (spec/18-workers.md 18.3, 18.4) `act`'s
`Act.NotMade` is handled as `Act.Unknown`, for that one attempt. The
abandoned claim's request may have been taken. Where the replay is the
row's last attempt, the row fails as `Failure.Exhausted` with its
alert at once; with attempts left, the same key, sent again, gets the
service's answer to the first request. A later offer is no replay, and
its `NotMade` fails the row as not made. Its price: a replay the
service truly refused takes one more offer, or ends `Exhausted`. A
first claim's `NotMade` is unchanged. The issue's "fails as
`Failure.Exhausted` only at its `attempts`" is wrong for a bound of 3
or more, and was corrected by the Ruling on PR 288.

- **The `why` is `an abandoned claim's replay: act not made: <why>`**,
  as a replay's `prepare` reads `... prepare refused: <Left>`
  (DEV-1499). Not taken: `act`'s words alone, which would not say why
  a not-made was tried again.
- **Not taken**, each with why:
  - (e) `h.replay || e.Attempts > 0 && h.tries > 1`: a `NotMade` on any
    later attempt of a bounded queue also tried again. It mends what
    `NotMade` becomes and nothing else (corrected 4 Dec 2026, DEV-1540).
  - (a) `h.tries > 1`: the same with no bound, which leaves a refused
    row of an unlimited queue, a rejected mail, offered every 10
    minutes without end and without its alert.
  - (b) keeping `claimed_at` through a replay's back-off, which makes
    it mean "a request may be out" between attempts, not "held".
  - (c) a new column marking a replay, which adds a column to every
    effect table.
  - Leaving a replay's `NotMade` as not made, with the charge's
    recovery words saying so.
- **Reopens** when a queue that sends a key is to have `attempts` above
  1: DEV-1500's column comes first, not (e) (DEV-1540, above).

## A row is claimed at most `attempts` plus one times; a 429 at a second send (DEV-1542), 4 Dec 2026

Greg's two rulings of 4 Dec 2026 (DEV-1540, above) are built, as spec
18.4 and `prelude/http.kg` say.

- **A bounded queue's row is claimed at most `attempts` plus one
  times.** It reverses "`attempts 1` does not bound the calls of `act`"
  of "Taken building the runner's sketch", and is stricter than the
  Kotlin.
- **A 429 to `performOnce`'s own second send is `HttpFailure.Unknown`.**
  It adds the one case that "What Go would decide" (17 Nov 2026) did
  not weigh; the keyed second send is kept.
  - Taken building it: keyed alone, as the ruling names `performOnce`;
    `ask` sends again too, but a lookup makes nothing, and its 429
    stays `Refused`. Not taken: every call that sent twice.
- **Reopens** when a queue that sends a key is to have `attempts` above
  1 (DEV-1500), or a service is found whose 429 is its answer under the
  key.

## A key's change fails no row the service guards (DEV-1545), 4 Dec 2026

Superseded by DEV-1558, 5 Dec 2026: no effect sends a key, and the
limit this sat in went with it.

18.7's seventh limit had a migration that changes a key's text fail
each row claimed and not recorded, always. cusoon2's card queue
changed its key and failed none, on purpose: its write spends a
single-use token, so the service refuses a second write whole,
whatever its key. The limit now says a migration need not fail those
rows where the service refuses a second write whatever key it
carries, and `act` answers that refusal `NotMade`; the migration's
comment then says so and cites the service. A row whose request never
left is then made under the new key. One whose write was made is
refused at its replay, whose `NotMade` is taken for `Unknown` (18.3):
at `attempts 1` it ends `Exhausted`, and above 1 the next offer ends
it `NotMade`, each with an alert. Were `act` to answer the refusal
`Declined`, a made write would end declined with no alert; were it to
answer `Unknown` in an `unlimited` queue, the row would back off for
good. That a token is single-use is the application's fact, stated
and cited there; the spec names no service's token.

- **Not taken**: keeping the rule whole, so that every such migration
  fails its rows. A row whose write was made reaches a person either
  way; what the rule adds is failing the rows whose request never
  left, which the service would have taken.
- **Reopens** when a service is found that takes a second write
  spending the same token, or that refuses it only while it keeps the
  key.

## `?: raise` is one call in the Go (DEV-1485), 4 Dec 2026

`x ?: raise(e)` is emitted as the call `ensureNotNull(x) { e }` gives,
as `?: error` is `RequireNotNull`'s (DEV-1486), and under the same
limit: an `x` of a `T?` alone, and a `raise` that is the whole right
side. Any other shape keeps the general `?:`. The language is the same.

- **A statement whose value is dropped is the one call too**, as
  `?: error` is. Not taken: the if there, 5 lines of Go against 3.
- **Only `error`'s call carries the line of its word** where that is
  not its statement's: a raise prints no trace, and the directive made
  the call harder to read. A panic inside `x` or `e` names its own
  line either way; the frame of the call around `e` names the
  statement's.

## The sweep keeps each live worktree's database (DEV-1554), 4 Dec 2026

- **`testdb` keeps the database of each `kogo-dev-NNN` that `git worktree list` shows,
  wherever it lives**, and drops the rest; this reopens DEV-1204's "looks beside the
  worktree", since research runs make worktrees under `/tmp` (DEV-1551). A listed
  worktree whose directory is gone, deleted without `git worktree remove`, counts as gone.
  The list is read before the loop, so a git that fails stops the script with nothing
  dropped. Not taken: keeping the sibling directories as a second source, which no
  worktree needs once each is listed; `git worktree prune` first, which changes the
  repository for a test task. A checkout whose directory gives no number (`kogo_test`)
  sweeps the same way. Reopens if Kogo clones that are not worktrees of one another share
  a Postgres, since one's list does not name the other's.

## A row that owes two writes answers `Act.More` (DEV-1556), 4 Dec 2026

A write that must be made once, and be known, is made in two calls:
one makes a thing the service acts on at most once, whose id the row
keeps, and one has it acted on, so any doubt is settled by asking for
that id. `record`'s `Right` ended the row, so the id could not be kept
between the two. `act` may now answer `Act.More(result)` (spec 18.3):
`record` writes the result, as after `Success`, and the row is due
again at once with its attempts begun anew. Greg, 4 Dec 2026, chose to
charge a card this way on the runner, from DEV-1552's research, which
built and measured it: "we want the system to be as automated as
possible". The checker and the emitter do not change.

- **Not taken**, with the research's guesses in code / tests / spec:
  - A second `act` and `record` in the form: new words, their order and
    checks, an emitter change and a second path through the runner
    (70 / 60 / 15), for nothing over `More`, whose `act` is told by
    `prepare`, from the row, which write is due.
  - Two effects on one table: each needs a condition of its own for
    which rows are its, and `done_at` cannot belong to both (more
    again). Two tables with an effect on each need no change here, and
    cost the application a second table.
  - `act` handed a `Db`, with which its author could forget the claim
    or what `enter` sets; or a `keep` of the runner's, one column named
    in the form and written under the claim (45 / 45 / 12). Either ends
    "`act` reaches no database" (18.2).
- **No guard on an `act` that answers `More` every time** (Greg, 4 Dec
  2026): the row is offered without end and with no pause, and the rows
  after it in its queue are not served. The effect's own tests catch it.
- **Taken building it**: a third test beside the research's two, a
  death at the second write, at `attempts 1`; the row's place in the
  order is kept, since `next_attempt_at` is not written.
- **Reopens** when a row owes two writes that both must send its key,
  or an effect is found offering `More` without end in use.

## kogo ts knows its own file by its first line (DEV-1560), 4 Dec 2026

- **A file of `kogo ts`'s own is a `.ts` directly in `<out>` that
  begins with its header**, `// Generated by kogo ts from api `, as
  `kogo emit` knows a `kogo.go` by its. One that this run would not
  write is `stale-output`, and the run writes nothing. Only `<out>`
  itself is read, since `kogo ts` writes nothing below it: a
  frontend's subdirectory, perhaps holding another program's files,
  is never read. A link is read as the file it names, as `kogo emit`
  reads one; a file that cannot be read is the frontend's. Not taken: a manifest in `<out>`, a new file format for
  one fact the header already says; refusing any `.ts` not written,
  which a frontend keeping its own beside them cannot pass; deleting
  the stale file for the author, which the issue rules out.
- **The article of DEV-1548's "a Anyone"** was already fixed by
  DEV-1549's `errorf`, which writes "an Anyone"; nothing changes here.
- Reopens if `kogo ts` writes into subdirectories of `<out>`.

## The runner and its database's failures (DEV-1572), 5 Dec 2026

The two sentences of 18.4, "The database's failure", the lock's
second taking and the cleaned words are the lead's ruling on DEV-1563
and DEV-1566 and Greg's of 5 Dec 2026. What building them chose:

- **The errors that end the connection are the server's list, as it
  stood**, moved to `kogo.Ended` for both: SQLSTATE 57P01 to 57P05
  and class 08, the driver's `ErrConnClosed` and `ConnectError`, a
  `net.Error`, `io.EOF` and `io.ErrUnexpectedEOF`. The server adds
  57014 for its 503; the runner does not, since a cancelled statement
  fails the row (the ruling). Not taken: Postgres's `FATAL` as the
  test, which would add the two session timeouts, 25P03 and 25P04.
- **A session's time limit is the step's** (the Ruling on PR 300, 1,
  Greg's "go" of 5 Dec 2026): `idle_in_transaction_session_timeout`
  (25P03) and `transaction_timeout` (25P04) end the connection, but
  the row fails with its step's outcome and its alert, as for a
  cancelled statement, a job's and an effect's alike, so that a row
  whose step always runs past a limit does not block its queue in
  silence. `Ended` does not take them. The step gets the 25P03 or
  25P04, and the runner's next statement on that transaction gets
  `conn closed`, which is `Ended`: so an effect keeps its step's
  first panic past the connection's end that follows it, and fails
  the row in the fresh transaction. A step's panic that is no
  connection's end is kept so whatever ended the connection after it.
  Not taken: the limits as the connection ending, which serves a
  job's row every 10 seconds for ever with no alert; a job and an
  effect left to differ.
- **After `act`, the fresh transaction fails the row as
  `Failure.Unrecorded` whatever `act` answered**, its `why` naming
  the answer: "act answered NotYet, and the transaction that records
  it failed: ...". Not taken: the answer's own outcome (a decline
  quiet, a `NotMade` not made, a doubt `Exhausted`), a second switch
  over the answers, about 10 lines, for a failure of the runner's own
  statements or of the commit.
- **Where the fresh transaction fails too, the row is left as it was
  and the pass is `Broken`**, as a job's `failed` that panics leaves
  its row. Not taken: marking the row failed with no `failed` and no
  `enter`, which under row-level security marks nothing, and
  elsewhere fails a row behind the application's back.
- **The fresh transaction writes only a row that is as the failed one
  left it**: not done, not failed, and before `act` unclaimed or past
  its lease with its `attempts` as the claim found it (the Ruling, 4),
  after `act` with its `claimed_at` unchanged; one that another
  worker served since is left as it is, and logged so. Not taken:
  comparing `xmin`, a system column in the runner's SQL. It counts
  the attempt the rolled-back claim counted, so the row reads as one
  whose `prepare` panicked. On a replay the failure before `act` is
  `Failure.Exhausted`, as `prepare`'s panic there is.
- **`enter` or the claim failing before a row is claimed has no row
  to fail**, and stays `Broken` as 18.4 has it; in `record`'s
  transaction the row is in hand and is failed.
- **The lock is asked after with a ping of its connection**, one
  round trip a pass. While it is taken again the queue's loop waits
  in `Hold` and serves nothing, the other queues' loops go on, and
  one error is logged. Not taken: a goroutine that waits on the
  connection, which saves the round trip and adds a second goroutine
  a queue with the same pass in flight to overlap.
- **The words are cleaned where the runner writes them**, `last_error`
  and with it the alert's cause; the `Failure` handed to `failed`
  holds `act`'s words as given. Not taken: cleaning `act`'s answer as
  it returns, a switch over its words for what a program's own
  `failed` stores. The SMTP binding cleans all four of its failures'
  words of bytes that are no UTF-8, the message's own among them;
  U+0000 stays, since a `String` may hold it (10.4).
- **The queue's lock's connection sets `statement_timeout`,
  `lock_timeout` and `idle_session_timeout` to 0** (the Ruling, 3),
  so that a second worker's wait is no error at each timeout, and a
  lock idle between pings is not ended by a role's setting.
- **An answer of `act` that is no `Act`**, nil or another Go value,
  ends `Failure.Unrecorded` with its alert after one call, its `why`
  naming its Go type: before, naming it panicked, and the row was
  left claimed.
- **What stops a row whose connection ends at every serving.** After
  `act` the row is left claimed, so the lease offers it again and
  each claim counts: a bounded queue's row ends `Exhausted` with its
  alert at `attempts` plus one claims, and an `unlimited` queue's is
  called at every lease, the limit 18.7 lists. Before `act`, and for
  a job, nothing does: the claim is rolled back with its count, a job
  has no count, and the row is served again every 10 seconds, first
  in line, each pass logged as an error and nobody told. With a
  session's time limit failing its row, the case left is a statement
  that ends its own backend each time it runs. No counter and no
  column is added (the Ruling, 2, Greg's of 5 Dec 2026); DEV-1574
  writes it into 18.7 as a limit. Not taken: an alert after some
  number of broken passes kept in the runner's memory.
- **Reopens** when a row is found served for ever on a connection
  that ends each time, or a session's time limit fails a row whose
  step had nothing wrong with it.

## A fixed moment as text: `moment` (DEV-1576), 5 Dec 2026

- **A fixed moment is written `moment("2025-07-31T14:01:00Z")`, Kogo's
  own in `kogo.time`** (Greg, 5 Dec 2026, reading cusoon2's PR 1789): a
  plain function imported by name, as `layout` is, giving the `Instant`
  its text names. Its argument is a string literal with no template in
  it, read by `kogo check` with one call of Go's `time.Parse` and
  `time.RFC3339`, the same call the function makes when the program
  runs; Kogo has no reader of its own. A literal Go refuses is
  `moment-text`, and any other argument `moment-literal`, each with a
  message that shows a text Go reads; `::moment`, which would take
  its text when the program runs, is `moment-literal` too. Go lets a
  comma for the fraction's point, an offset of `+24:00` and an
  offset's minutes of 60 (`+10:60`, which is `+11:00`) through, and
  reads a fraction of any length, keeping nine digits; so does Kogo:
  each still names one moment. The Scope's "a fraction of up to nine
  digits" was wrong about Go, and nothing is reopened by it (the
  Review on PR 301, item 3). No row in `mise run kotlin`: it is
  Kogo's own. Not taken:
  - `java.time`'s `Instant.parse`, any string, held to the JVM by
    `mise run kotlin`: about 45 code / 40 tests, a panic on bad text
    when the program runs, and Java's corners to mirror (`24:00:00`,
    `23:59:60`, long years). Only literals are needed: of the Kotlin's
    17 calls, three are unported and two of those have no Kogo form.
  - `Instant.parse` taking a literal only: Java's name with less than
    Java's meaning.
  - The names `instant` and `instantOf`, which read as Java's or
    Kotlin's.
  - A pattern in front of Go's reader to hold out the comma,
    `+24:00` and `+10:60`: about 3 lines.
  - `ZonedDateTime.of` and `LocalDate.of`:
    `moment("2016-05-01T00:00:00+10:00").atZone(zone)` covers the
    port's uses.
- **The message names Go's reason** (taken building it): the
  `ParseError`'s own message where Go has one (`day out of range`,
  `extra text`), and otherwise the piece Go could not read and the
  piece of `time.RFC3339` it expected. Not taken: Go's whole error,
  which repeats the text and the layout. Reopens if Go's `ParseError`
  changes its fields.
- **Reopens** when a moment's text must come from outside the source,
  or Go's RFC 3339 reader changes what it takes.

## A handle has no text (DEV-1573), 4 Dec 2026

- **`handle-text` is refused in `functionText`**, so a template and a
  data class's `toString()` both refuse a handle or a value whose type
  holds one, through the types `holdsFunc` walks, as `handle-equality`
  does. Not taken: the template alone, which the issue names, since
  `toString()` on a data class holding a `Tx` reaches the same walk.
- **The runtime's walk refuses a handle too.** Behind a type
  parameter, `fun <T> show(x: T) = "$x"` called with a `Db`, check
  sees no handle and the walk still reads its Go fields: a `Db` and a
  `Tx` panic with `reflect: Field index out of bounds`, and a walk
  into `pgxpool` or `net/http` values could meet a cycle. So `text`
  panics in its own words at a struct with no `kogo` tag and no
  exported field, the rule `equal` already uses for a handle, and
  never reads past one. Not taken: a set of pointers seen, as the
  stand-in's walk keeps, which ends a cycle but still prints Go's
  fields or Go's panic. `==` and the text share that one rule.
- **The panic says the type has no text, not that it is a handle**
  (Ruling on the Review, item 1): the rule cannot tell a handle from
  the prelude's other types with no `String` and no exported field
  (`MatchResult`, `EffectKey`, `rpc.Row`, `kogo.test`'s `StandIn`,
  `SmtpStandIn`, `Answer` and `Sent`), whose text was `()` or Go's
  fields and now panics, as "a MatchResult has no text: write what it
  answers, or the other properties"; `spec.md` section 3 names them.
  Not taken: a list beside `handles` that check refuses too, a second
  list to keep as the prelude grows, for a template no program needs.
- **`Smtp` joins `handles`** (the Ruling's item 2): `prelude/mail.kg`
  already calls it one, so `handle-equality`, `handle-text` and
  `extension-handle` now refuse it as they do every handle.
- Reopens if a handle gets a text of its own (`Http` has none, by the
  Ruling on PR 97, item 13), or a program needs the text of one of the
  prelude's types with none.

## No effect sends a key (DEV-1558), 5 Dec 2026

cusoon2's charge is made in two writes, a PaymentIntent and then its
confirmation, with the intent's id on the row between them, so a doubt
is settled by asking for the id and not by sending a key again
(DEV-1557). That left its card's save alone with a key, and Stripe
refuses a second write that spends the same token whatever its key
(DEV-1551's probe). Greg, 4 Dec 2026: all of the key goes, and no bare
keyed call is kept for a later service. So `performOnce`,
`KeyedAction` and `EffectKey` go, and with them the replay, its 20
hours and its parked row. It reverses DEV-1482, DEV-1499, DEV-1537,
DEV-1542 and DEV-1545, whose entries stay as history.

- **An abandoned claim is an attempt whose answer is unknown**, the
  one rule: with an attempt left the row is offered again, and at its
  last it fails as `Failure.Exhausted` with an alert, `act` not called
  again. So `act` is called at most `attempts` times, and a one-write
  effect with no key is made at most once at `attempts 1`; 18.4 says
  so, and that above 1 or `unlimited` it may be made again. The stress
  run (DEV-1566), on the runner before this rule, counted what the
  replay did: at `attempts 1`, 832 of 24,102 one-write parcels booked
  twice, all where a daemon died or record's transaction was lost,
  each time by the replay's second call of `act`. This rule ends the
  first, a death making no second call; DEV-1572 ended the second.
- **A write known to be made whose record cannot commit** (DEV-1563,
  finding 1, the lead's note of 5 Dec 2026 on DEV-1558) needs nothing
  here: DEV-1572 fails such a row as `Unrecorded` in a transaction of
  its own, after one call of `act`, where before it stayed claimed and
  the key made the next call the same.
- **A claim abandoned at its last attempt, whose failing transaction
  fails outside its step**, is failed in one of its own as
  `Failure.Exhausted`, not as `NotMade`: that transaction's step is no
  `prepare`, and `act` may have been called. Its `attempts` then reads
  one more than the claims, since that transaction counts as the
  others do. Not taken: a second statement for the count.
- **18.7's bullet for a write that must be made once** is turned round
  for `Act.More`: two writes of one effect, the first answering `More`
  with the id of a thing acted on at most once. It no longer says such a
  write is no effect.
- `doc/charge.md` and `doc/lists-assessment.md` are dated studies and
  keep their `EffectKey`, under a line saying it went.
- **Not taken**: keeping `performOnce`, `KeyedAction` and `EffectKey`
  without the replay's rules, 66 lines of code, 87 of tests and about 6
  of spec that nothing would call.
- **Reopens** when an application has a write that must be tried until
  it is made, at a service that keeps keys and has no thing to make
  first and act on second, such as a transfer or a payout of operator
  money: it is then written against what that call promises.

## A test is found by its file and its sentence (DEV-1585), 6 Dec 2026

- **A test's sentence says what its file's name does not** (Greg,
  6 Dec 2026, reading cusoon2's PR 1793): a failure prints the file
  and line beside the sentence, and `duplicate-test` holds a sentence
  unique only within its file, so spec 16.1's "without its file's
  name" asked what nothing used; read strictly, it had PR 1793 reword
  62 sentences, 32 of them to repeat the file's name. Not taken:
  - A scope string at the top of a test file that qualifies its
    sentences: a second name for the file; one value does not fit a
    file of several operations (`booking_test.kg` tests about ten),
    and one that changes mid-file is `describe`; and a failure that
    prints scope and sentence joined prints a string no search of
    the source finds, which "written out whole, with no template"
    guards.
  - A check that no two files of a package say one sentence: under
    this rule they are two tests.
- **`duplicate-test`'s message stays** (taken building it): "led by
  what it tests" still reads true within one file, where it runs.
- **Reopens** if a failure stops printing the test's file, or tests of
  one operation come to be spread over files whose names do not say it.

## The emitter stops writing what the Go does not need (DEV-1568), 6 Dec 2026

- **`_ = name` is decided from the Go written, by scanning it** once
  a top-level declaration is written: a local is held where it is
  declared, and the line goes where Go reads the name anywhere else,
  which is neither its `var` or `:=`, a store `name =` at a
  statement's start, nor the held line. This narrows DEV-1085's "a
  defaulted parameter's local is read once" to "where nothing else
  reads it". Not taken: noting each read as the emitter writes it,
  which every path that writes a local's name must then remember; a
  scan follows Go's rule wherever the name was written from. Not
  taken either: the checker refusing an unread local, which would
  make Kogo stricter than Kotlin. Reopens if a held line is wrongly
  dropped, which `go build` shows as "declared and not used".
- **A closure whose body is one `return` is written on the line of
  its call**, `func() T { /*line f:N*/return x /*line f:M*/}`, by a
  rule of layout applied to every closure the emitter writes: a
  lambda, the message of `?: error` and `?: raise`, a row's reader
  and the functions called on the spot. `TestLayout`, which pinned a
  one-return closure's body on a line of its own two tabs in, now
  pins a closure of two statements there and the folded form beside
  it. Not taken: folding only a closure the Kogo wrote on its
  statement's first line, which keeps lines shorter and lays one form
  out two ways by where the author broke the line. Reopens if the
  long lines hurt more than the three-line closures did.
- **A Go package is called by its path's last element, in lower
  case, or by its last two joined by `_`, or more, where another
  package the program may import shares the name or the name is
  reserved**: a Go keyword, a name Go predeclares, or one the emitter
  writes bare (`scan`, `s`, `x`, `v`, `f`, a widener's `a0`, a
  temporary `t1`). The names are settled once for the program, over every package it may import, so
  `kogo_time` is that in every file, and a file's new import renames
  none. No top-level name, which begins in upper case, and no local,
  which ends in `_`, can meet one. Replaces `p1` in order of first
  use, which named seven packages across cusoon2's port and renumbered
  a file's imports at each new first use. Not taken: settling them
  per file, from what that file imports, which gives shorter names
  (`time` in a file that imports one of the two) but a package two
  names across files, and renames one when a file gains the other.
  Reopens if a path's last elements grow long enough to hurt reading.

## The runner's weighed findings, read in 18.7 (DEV-1574), 6 Dec 2026

- **`spec/18-workers.md` 18.7 is where the runner's weighed choices are
  read**: its limits, then what else was weighed and left, each with
  what was not taken, and a paragraph naming what was mended and the
  rule of 18.3 or 18.4 that now says it with its key. The guarding
  sentence covers 18.3, 18.4 and 18.7, and names DEV-1575. Not taken:
  writing a mended rule a second time in 18.7.
- **The history is `doc/work.md`, "How the runner's rules were
  reached"**, after "What the sketch settled", the other account of
  how the runner was reached. Not taken: 18.7 itself, which holds
  rules and not their story.
- **A row in flight at a stop is a bullet of 18.4, "A stop"**: the
  read's finding 9 was mended in `Run` (DEV-1572), and no section said
  it. Two other mended rules gained a clause where none said them: the
  lock's wait has no time limit (finding 7), and the second write's
  first may be made more than once (the stress run's, in 18.3).
- **cusoon2's invoice run** (charged again for a saved card when
  Stripe gives no intent), a row of DEV-1575 but of neither table, is
  the application's and stays out of the spec.
- **Reopens** with a finding that shows a reason recorded in 18.3,
  18.4 or 18.7 gone.

## A test's write answers its count or its refusal (DEV-1591), 6 Dec 2026

- **`tx.attempt(sql"...")` gives `Either<Refusal, Int>`** (Greg, 7 Dec
  2026; spec.md 10.8), beside `tx.refusal`, which keeps its name, type
  and meaning. A test of row security asks of one write whether it
  changed the row, the policy hid it, or it was refused, and
  `tx.refusal` answers `null` for the first two. Not taken: changing
  `tx.refusal`'s type, which would move every test written with it.
- **The count is Postgres's own, the one `execute` gives**: the
  command tag's rows, so a `select` answers the rows it read, and a
  count past an `Int` is a panic as `execute`'s is. Not taken: 0 or a
  compile error for a `select`, a rule of its own where `execute` has
  none.
- **`tx.refusal` is built on `tx.attempt`** in `prelude/kogo/db.go`, so
  the savepoint and the line between a refusal and a stopped statement
  are written once. Not taken: a second copy of `Tx_Refusal`'s body.
- **The test uses the `pallet` table** of `testdata/schema.sql`, which
  has row security already; no table was added.
- **Reopens** if a test needs what a refused statement would have
  answered beside its refusal, or a count no command tag carries.

## The agents' files split by reader, PR questions cut (DEV-1602), 7 Dec 2026

- **The split is DEV-1600's patch as made**: `doc/pipeline.md` for what
  only the lead, the clerk, a guide or a reading session acts on, and
  `doc/clerk.md`'s parts in `doc/clerk/`. Its names and its places are
  the research run's; no rule was reworded but where the cut and the
  next two lines needed it. Not taken: rewording while moving.
- **PR questions is cut whole** (Greg, 7 Dec 2026), over the patch's
  four lines left in each `AGENTS.md`: the route was never used. A
  comment of Greg's on a PR now holds nothing, said under the reading
  session's "Comment that" in `doc/pipeline.md`, where a doubt is
  raised. Not taken: keeping the merge check's refusal alone.
- **The clerk's parts table names Launching a run for each run a row
  or a part starts**: the Handoff row's "start a Code review" and On a
  Review's "launch a Fix" name no part, and a clerk reading only its
  part would not find the launch comment. On a Review's "as this page
  says" now names `doc/clerk.md`. Not taken: editing each row.
- **Reopens** if a clerk acts on a part it did not read, or Greg asks
  for a question on a PR's line answered in Linear again.

## The Kotlin goes with no recorded answers (DEV-1543), 7 Dec 2026

- **Record and replay is not built: the decision of 18 Nov 2026 that
  a deleted original's comparison is kept by recorded answers
  ("Kotlin compatibility", DEV-894) is reversed** (Greg, 7 Dec 2026,
  at the sitting on the Backlog's sort, DEV-1593). Every real test of
  cusoon2's is translated into Kogo's test form (Greg, 2 Dec 2026:
  every test that is not spurious), the real-data comparison runs
  twice over a production dump while the Kotlin stands (DEV-1505),
  and DEV-1601's count of DEV-1381's planted bugs that the Kogo tests
  catch, with no comparison running, is read before the deletion
  (DEV-1504). A low count is mended by tests, not by replay. DEV-1454,
  filed to build the recording, is cancelled on it, and
  `doc/roadmap.md` drops "the recorded answers before an area's
  Kotlin is deleted". Not taken: the recording as filed, the
  Kotlin's answers stored before an area's deletion and replayed
  against the Go after it.
- **Reopens** if DEV-1601's count is low and tests cannot raise it,
  or if a wrong Go answer reaches production that a recorded answer
  would have caught.

## Five rules move from the lead's memory (DEV-1603), 7 Dec 2026

- **The rule on outside reports is a bullet of the shared Workflow,
  after Search**, in both repositories' `AGENTS.md`, since any session
  of either may find a fault to report. Not taken: a line under
  Rules, which is Kogo's alone.
- **The limit on `infra/` holds for any setting a rebuilt VM would
  lose, not for one-off cleaning**, the memory's own reading of
  Greg's word on DEV-1412. Not taken: every hand change to the VM.
- **The guide carries the shorter half of each rule it shares with
  the lead**: drawing a line as a bullet of its pieces, and the
  proposal standing alone under The form of a choice; the lead's
  copies add the audit issues and the parts of a proposal. Not taken:
  one copy with a pointer, since each session reads only its file.
- **Reopens** if a session misses a rule because it is in the other
  file, or a report goes out that no person sent.

## A cast on a parameter is its type: the message says so (DEV-1607), 7 Dec 2026

- **The pass keeps refusing `${day}::date` for a `String` and its
  message names `${day}::text::date`.** Postgres reads a cast written
  on a parameter as the parameter's type, not as a conversion: asked
  to prepare `pickup($1::date)` it says `$1` is a `date`, and
  `values ($1::debt_kind)` that it is a `debt_kind`, which a `String`
  does not map to. No single cast says "a text, made a date"; the
  double cast does, and is what the port wrote. The message now gives
  the reason when it finds a cast after the parameter, and names the
  cast from the Kogo type's own Postgres type (`text` for a `String`,
  `integer` for an `Int`, and so on from 10.4's table) followed by the
  type Postgres takes, or the one the author wrote. A Kogo type with
  no type of its own there, a list or an enum, keeps `::type`.
- Not taken: telling Postgres each parameter's type from its Kogo
  type when preparing, which would make the one cast convert. It
  changes what the pass asks Postgres and how the checker and the pass
  fit (the pass would need the Kogo types before it answers), and
  every statement's inferred types with it: the lead's call, not this
  issue's.
- **Reopens** if authors keep writing the single cast after reading
  the message, or the parts are reworked so the pass knows the Kogo
  types.

## A call's answer says what the call wrote (DEV-1628), 10 Dec 2026

- **The list is a call's, and a pass's of `serve`**: `called.wrote()`,
  `served.wrote()`, and `refused()` holding a refusal to have written
  nothing, or what `refused(wrote = ...)` names (spec/16-tests.md
  16.7). Greg's choice of DEV-1622's form 3. Not taken: the block
  form, `wrote(db) { ... }`, which reaches a fun a test calls itself
  and is about 100 lines more on the same record; and a test held to
  say all it left (form 2), which makes every test of something else
  fail when an operation writes one more column.
- **A call is marked by two reads of the log's newest row**, and
  nothing outside `kogo.test` changes. Not taken: a tag on each of the
  call's transactions, `set local kogo_test.call`, which costs less
  (0.08 s a run of the port to 0.3 to 0.8 s) but puts a test's hook in
  `kogo.Db`'s begin and a setting the program's SQL could read.
- **The window rides in the field of the name's tag**, which the
  emitter leaves blank (`_ struct{}`): `Called.Ok`, `Called.Refused`
  and `Served` name it `w` or `mark`. `==` passes over an unexported
  field, a value's text starts after it, and `prelude_test.go` reads
  only its tag, so neither `rt` nor that test changes. `Served` is
  `kogo.work`'s, so it carries `any` and `work.Marked` and `work.Mark`
  set and read it. Not taken: a field of its own after the
  properties, which DEV-1622's sketch took and which needed `rt`'s
  text and `prelude_test.go` taught to pass over it, a loosened check.
- **Only `wrote()` of a call that answered, giving a line, reads an
  operation's list** for `unread-writes`: the rule is one test an
  operation that lists what the call left. Not taken: counting a
  refusal's `wrote = ...`, which let a refusal stand for an operation
  whose other paths no test lists.
- **Only a call that answered puts its write in the ledger** that
  `unread-writes` reads (the Ruling on the review of PR 312): a
  refusal's write is held by `refused()` already, and an operation
  whose refusals alone write would fail a check no test can clear.
  Not taken: ledgering every call that wrote, as the issue worded it.
- **The end's check is behind `test.Unread`**, off where the test main
  does not set it, so a program moves when its tests are written.
  Not taken: holding every program, which fails cusoon2's 30
  operations and Kogo's own desk tests the day it lands. It holds
  operations; a queue's passes are not ledgered.
- **A row of `serveEach` carries no window**, and its `wrote()` fails:
  each row is a part of one pass, and the pass's list on each would
  read as the row's. Not taken: the pass's list on every row.
- **`refused(wrote = ...)` with a line, outside a committing test,
  fails** as `wrote()` does there; a bare `refused()` holds nothing,
  as no record is kept.
- **Reopens** if a test needs to say what a fun it calls itself wrote
  (the block form, on this record), if marks cost a run what Greg
  feels, or if two sessions write at once in a test, where a mark
  takes another's write for the call's.

## A val on one line, and != nil (DEV-1569), 10 Dec 2026

- **A null test of a `T?` that is negated is Go's `!=`**: `x != nil`
  in an expression, `t1 != nil` in the `if` a `?:` or a `?.` opens.
  A bare `T`, which may stand for a nullable type, is still asked by
  `!rt.Equal(x, (*rt.Nothing)(nil))`. Not taken here: `a != b` for
  `!(a == b)` between two plain values, which the Scope did not name
  (9 places in cusoon2's port); DEV-1570 takes it, below.
- **A local is declared with its value wherever the emitter writes
  that value as one Go expression**: a dest of its own, `decl`, whose
  store is `var x T = v`, and which each statement form (an `if`, a
  `when`, a `?:` or `?.` that tests, a jump) turns into the
  declaration and then a store in each branch, as before. So a `?:
  error` and a `?: raise`, written as one call of the prelude, are
  one line too (108 in cusoon2's port), and so are a Kogo `var`, a
  destructuring's temporary and parts, and a `for`'s variable. Not
  taken: deciding by the Kogo form, every `?:` and `?.` on two lines,
  which keeps a line that is one call apart from its declaration for
  no reason Go has. A local `fun` stays declared before it is stored,
  since its body may call it.

## A queue is held in `unread-writes` (DEV-1630), 10 Dec 2026

- **A queue is held as an operation is** (Greg, 10 Dec 2026): with
  `test.Unread`, a queue a pass of `serve` of which wrote in some
  test, and of whose passes no test read `served.wrote()` giving a
  line, fails the run at the first test it wrote in
  (spec/16-tests.md 16.7). One pass's list read is enough, as one
  call's is. Not taken: every pass's list.
- **Only a pass of `serve` is ledgered**: a row of `serveEach`'s has
  no list, so what it wrote neither counts nor is counted, as a
  refusal's write for an operation; a queue no test can clear must
  not fail. Not taken: ledgering `serveEach`'s passes.
- **The ledger is keyed by name and kind**, an operation's
  `list.row` or a queue's name, so that the end can give a queue its
  own message, which says `served.wrote()` of a pass of `serve`. Not
  taken: telling a queue by its name having no dot, which hides the
  rule.
- **Reopens** with a list for each of `serveEach`'s rows, which would
  bring those queues under the check.

## The Kogo way: how an application is built (DEV-1637), 10 Dec 2026

Greg's rulings of 10 Dec 2026, in a sitting that began from an example
he wrote in 2008, a school debating competition's system and six
changes to it. `doc/way.md` is the result; this is what was weighed.

- **A constraint Postgres refuses stays a panic, and a constraint on
  a column a caller sets has its `ensure`, its words and a test that
  sends the bad value, in the migration's PR.** So such a rule is
  written twice. Not taken: one copy, in Postgres, with words declared
  on the constraint and `kogo check` refusing a constraint that has
  none. DEV-1631 counted cusoon2's port: 38 checks restate a
  constraint and about 12 could go, some 30 lines of 14,133; a bug of
  the program's would answer politely where 5 of the constraints a
  caller reaches are also written by the program's own values, the
  trade DEV-1391 refused for `require`; one constraint carries up to
  four sentences today; and Postgres reports one violation a
  statement, check constraints in the order of their names. What the
  count did find is the other fault, 18 writes where a caller's value
  meets a constraint nothing checks (DEV-1633). Not taken either: one
  copy, in Kogo, which gives up the guard against every other writer.
  Reopens if a forms application shows the `ensure` is often left
  out: then the check of the catalog, held to check constraints, about
  140 / 150.
- **The browser decides no rule.** Not taken: a third copy of a rule
  in React, so that a user is told before saving. A page stricter
  than the server blocks a value the server would take, and no log
  shows it. Reopens if a page is shown to lose users to a refusal
  that comes only on saving.
- **A few seconds down at a deploy is accepted**, so migrations are
  forward only and need not work with the program before them. Not
  taken: migrations in two steps that an old program survives.
  Reopens when an application cannot stop. *Superseded in part 10
  Dec 2026 by "The Kogo way revised" (DEV-1644) below: views are kept
  whole in one file, not in numbered files.*
- **A class named for its table is the whole row, read with `select
  *`; any other is named for its purpose and lists its columns.** A
  convention. Not taken: requiring `select *` wherever a page edits a
  row, so that a new column fails `kogo check` until the page has it.
  A report cannot be written so, and a class that grows with its
  table sends a new column to the browser without anyone deciding to.
  Reopens if `kogo schema` (DEV-1632) shows the convention is often
  broken, when it could be checked. *Superseded in part 10 Dec 2026
  by "The Kogo way revised" (DEV-1644) below: an answer may share the
  table's name, and a file that holds both imports the row as
  `…Row`.*
- **A row class never crosses the wire**: "what we have in our
  database, and what we define our API to respond with are two
  different things". Not taken: one class for the row, the wire and
  the form, the least code, safe only while every column is every
  caller's to see and to set; and allowing it table by table, where
  the judgement is made once and the leak comes later with a column.
  cusoon2 holds to it by inheritance: none of its 29 row classes is
  among its 161 wire types (read on 10 Dec 2026 at cusoon2
  04eaf7bfe). `kogo schema` and the check are DEV-1632. Reopens if a
  plain CRUD application's wire classes are, table after table, its
  rows column for column.
- **Nothing holds a page to a table's columns.** A page is built by
  hand. Not taken: a page whose fields `kogo check` holds to its
  table's columns, so that a new column fails until the page shows
  it; most columns are not every page's to show, and a row class may
  not reach the page. Reopens with the shape of an edit page, once a
  second application has three.
- **A migration that needs a person's judgement has no form of its
  own**: the mapping is SQL read in the PR, or it is two ordinary
  changes. Not taken: a page of its own for the change, the 2008
  example's answer. Reopens if an application meets such migrations
  often enough that the two changes cost more than a form would.
- **The front end fixes its calling layer, what a page does with each
  of a call's three ends, and its libraries.** Not taken: fixed page
  shapes or shared components now, a guess before a second
  application exists. Reopens when a second application has three
  list or edit pages. *Superseded in part 10 Dec 2026 by "The Kogo
  way revised" (DEV-1644) below: a failure goes to one place the
  application wires once, not to an error boundary, and no library is
  named.*
- **One smoke test an application and one Playwright test for each
  page that writes.** Not taken: none beyond types, which cannot see
  that a button is wired; and a test for each behaviour, which comes
  with the bugs that ask for one. Reopens if a page's bug reaches
  users past its one test. *Superseded 10 Dec 2026 by "The Kogo way
  revised" (DEV-1644) below: one browser test a page that writes is a
  lean, not a rule.*
- **The schema's three rules**, a uuid key, null where none is true,
  and no trigger or function with a branch without Greg's word, and
  **plumbing apart from rules**: as cusoon2 has them. A uuid key makes
  a change of natural key the addition of a unique column, and null
  ends the stand-in date, two of the 2008 example's six changes. Not
  taken: a natural key where one exists, as the 2008 example had,
  which makes its change a migration of every table that points at
  it; a stand-in value for none; rules in triggers, which a reader of
  the Kogo cannot see; and a decision written beside the call that
  fetched its input, which no test can reach without the service.
  Reopens if an application needs what only a trigger gives, by
  Greg's word on that trigger. *Superseded in part 10 Dec 2026 by
  "The Kogo way revised" (DEV-1644) below: a join is keyed by its two
  ids and a log has none, and plumbing bans neither `Http` nor
  `Request`.*
- **A migration that production's rows could break is weighed
  against them first**, one habit for two cases, as the Ruling of 10
  Dec asked. A data rewrite, Greg: "rather than force it, if we are
  doing a data rewrite we must consider and record the decision on
  how we mitigated failure before prod release." So its PR records
  what was considered and done: a count on production, a check of its
  own result, a backup, a run on a copy, or why none is needed. Not
  taken: a run on a copy of production for every such migration, as
  the first draft had it, which takes personal data out of production
  each time and is more than most rewrites deserve. A constraint:
  its issue says to count production's rows against it before it
  ships, carried over from cusoon2's "Backend" and Greg's word of 7
  Dec 2026 on DEV-1610's row 8, "count production's rows against each
  rule before any is written". Not taken: leaving the count to the
  deploy, which, forward only and with the program stopped, then
  fails on the first row that breaks the rule. Reopens if a rewrite
  fails in production with its weighing recorded.
- **A rule moved into the schema is a migration of its own, with a
  column comment that states the rule.** Carried over from cusoon2's
  "Backend" as it stands. Not taken: leaving both to the author.
  Reopens with `kogo schema` (DEV-1632), if it carries the comment to
  the reader of the Kogo another way. *Superseded in part 10 Dec 2026
  by "The Kogo way revised" (DEV-1644) below: the rule is one put on
  rows that already exist, not every rule moved into the schema.*
- **A migration commits with what is written from the schema.**
  Carried over from cusoon2's "Backend", "A migration commits with
  its regenerated jOOQ sources", which its CI fails without; here the
  TypeScript of `kogo ts` and, once built, `schema.kg`. Not taken:
  writing them at build time and committing none, which hides from
  the PR's reader what a migration changed for the Kogo and the
  browser. Reopens if what is written grows too large to read in a
  PR.
- **Where two PRs take one number, the later renumbers.** Carried over
  from cusoon2's `AGENTS.md`, Workflow: "Flyway migration version
  numbers are the main cross-agent merge hazard: check the highest
  V-number on renew AND in open PRs before claiming one; renumber on
  rebase if you lose the race." Not taken: migrations named by time,
  which merge without a clash but apply in an order no PR's reader
  saw. Reopens if a tool takes the number at merge.
- **A subject's rules and its SQL are in one file**, with no
  repository layer and no model apart from the tables. Greg: "fine
  for now, but to be reviewed over time." Not taken: a layer of
  SQL beneath the rules, which puts a rule's reads a file away from
  it and is the Kotlin's shape cusoon2 left. Reopens at his review,
  or when a second application's files show it strained. *Corrected
  10 Dec 2026 (DEV-1644): cusoon2 did not leave that shape; it keeps
  it in `model/`, which waits for Greg's review once the Kotlin is
  deleted.* *Superseded in part 10 Dec 2026 by "The Kogo way
  revised" (DEV-1644) below: a statement two subjects need moves to
  its table's file.*
- **One PR carries the whole of a change.** Greg: "yes, but not to
  the point of pedantry." So it is the habit, and a change too large
  to review as one is split so that each part leaves the tree whole.
  Not taken: a PR for each layer, migration then Kogo then page,
  where each lands with the others unwritten. Reopens if changes are
  often split and the habit is a dead letter.
- **No coverage figure; the measure is bugs planted by hand and
  counted** (test rule 1). Greg: yes, on 10 Dec. Not taken: a
  coverage figure, which counts lines run and not rules held.
  Reopens with mutants the compiler makes.
- **The seed holds its reference rows and the people its tests act
  as**, and a test names no row by an id but a reference row of the
  seed, as cusoon2's rule of 7 Dec (DEV-1610, row 7) has it. Not
  taken: a seed of reference rows alone, the first draft's, which
  departs from the rule it says it carries over. Reopens with rule 7
  in cusoon2.
- **The test main sets `test.Unread = true` from an application's
  first test**, with `test.Unlisted` for what no operation decides.
  Greg: yes. Not taken: leaving it to the author, as cusoon2 had to
  while hundreds of tests caught up; a new application pays its cost
  a test at a time. Reopens if a run's time shows it pulls against a
  fast test run.
- **The eight rules of what a test checks are cusoon2's, set between
  1 and 7 Dec 2026 (`doc/tests.md`, DEV-1609, DEV-1610), carried over
  as they stand**, with the two above. Until the flip script moves to
  this repo as a script (DEV-1636), rule 6 is held by reading alone
  in an application begun in Kogo, since cusoon2's is bound to its
  own tree. Not taken: mutants the compiler makes, put off on 7 Dec;
  waiting for cusoon2's tests to be measured again before writing
  the section. Reopens when a ruling on cusoon2's tests (DEV-1614,
  DEV-1615) changes one of them.
- **The calling layer's contract is stated from spec 15.5 and 15.6**,
  with cusoon2's `frontend/src/rpc.ts` as the worked example for
  those who can read it. Not taken: the pointer alone, which a reader
  of public Kogo cannot open. Reopens if the layer moves into this
  repo as code of its own.
- **Mine, not Greg's**: the table "What holds what", which says only
  what is built or filed; and what "Not yet decided" lists, where an
  application's files lie among it, which was sketched and not put to
  him.

## Each row of `serveEach` has its pass's list (DEV-1634), 10 Dec 2026

- **Each row of `serveEach` carries the window of its value's pass**
  (Greg, 10 Dec 2026), and that pass is ledgered for the queue as a
  pass of `serve` is: a queue over values is held by `unread-writes`,
  and one row's list read giving a line is its list read. This
  reopens and replaces, in the entries of DEV-1628 and DEV-1630, "a
  row of `serveEach` carries no window" and "only a pass of `serve`
  is ledgered". Not taken: the whole pass's list on each row, which
  reads as the row's.
- **The window is opened by a hook of `kogo.work`'s `Runner`**, an
  unexported `each` round each value's pass, in the job's and the
  effect's, which `work.Serve` takes as a parameter and only
  `serveEach` hands. The effect's hook is inside its catch and shuts
  its window with a `defer`, so a pass that panics leaves no window
  open and the catch reads as before. The runner's transactions are
  the program's, and a program's runner has `each` nil. Not taken,
  as larger and more fragile: leaving `kogo.work` alone, either by
  handing `work.Serve` a `Db` that cuts windows at the transactions a
  value's pass opens (one or two for a job, as `run` panicked or not,
  and for an effect as many as the step it stopped at), which reads
  the runner's shape from outside and breaks with it; or by serving each
  value with a queue of one value, which needs the form's parts
  `kogo.work` keeps to itself.
- **The over's read is in no row's window**: it is a read, and
  belongs to no value.
- **`serve` is left as it was**, one window round its whole pass.
- **The message of `unread-writes` and of a `wrote()` with no list
  names `serve or serveEach`**. Not taken: a message of its own for a
  queue over values, which the ledger cannot tell.
- **Reopens** if a program's runner wants a hook round each value's
  pass of its own, which would make `each` an exported field.

## The Kogo way revised (DEV-1644), 10 Dec 2026

`doc/way.md` was read against cusoon2, the one whole application
there is, and Greg ruled on what the reading found, rule by rule, on
10 Dec 2026. This revises the morning's entry, "The Kogo way: how an
application is built" (DEV-1637) above, where it is marked. Six of
these were kept against the research run's lean, and each says so.

- **TypeScript is the browser's side**, without React named. Not taken:
  naming React and Vite as givens, which made a choice of libraries part
  of what Kogo is (see the libraries, below). Reopens if `kogo ts` comes
  to need a library's own types to type a call.
- **A view and a default decide nothing**: neither holds a length of
  time, a price or a rate, and neither reads Postgres's clock; every
  time in a row is written by the program, from the clock it is handed.
  Not taken: a default stamp that no rule reads, which asks a judgement
  nobody can make on the day the column is added. Reopens if an
  application needs a time in a row that the program cannot be handed.
- **A table's key is what makes a row the only one of its kind**: a uuid
  `id` for a thing the application makes, the two ids for a table that
  joins two things, none for a log; another table points by an `id`,
  never by a name the application can change. This overrides the
  morning's "a table's key is a uuid `id`". Not taken: every table with
  an `id`, and `kogo schema` refusing one without, since nothing in Kogo
  would be simpler for it: only the test recorder reads a key, and it
  takes any shape. Kept against the Answer's lean, which forbade
  pointing at any natural key: only a name the application can change is
  forbidden, so another body's code may be a key. Reopens if something
  in Kogo besides the test recorder comes to read a key, and would be
  simpler for an `id` on every table.
- **A column is null where "none" is the truth**, `''` included, so that
  a reader's type says whether there may be none and `kogo check` holds
  every reader to it. Kept against the Answer's lean, which would allow
  an empty optional text: Greg kept null and wrote text in. Not taken:
  `CHECK (col <> '')`, which whitespace beats. Reopens if a column is
  found where an empty text and none must be told apart.
- **Views are kept whole in one file, with the functions they call**,
  applied again after the numbered files whenever it changes, so that a
  change shows as the lines that changed; removing one, or a change
  `CREATE OR REPLACE` refuses, is a numbered file. This overrides the
  morning's numbered files for everything. Not taken: a view's every
  change as a numbered file that restates it whole, where the PR's
  reader cannot see what changed. Reopens if applying the views again
  after the numbered files is felt at a deploy.
- **A rule put on rows that already exist is a migration of its own,
  with a comment on its column that says the rule in words.** Carried
  over from cusoon2, and narrowed from the morning's "a rule moved into
  the schema". Kept against the Answer's lean, which would ask such a
  comment of every `CHECK`. Reopens with `kogo schema` (DEV-1632), if it
  carries the comment to the reader of the Kogo another way.
- **The row class is named for its table; an answer is named as the
  browser thinks of the thing**, which may be the table's own name, and
  a file that holds both imports the row as `BookingRow`. This overrides
  the morning's "a class named for its table is the whole row", which
  kept the table's name from the answer. Not taken: the row always named
  `…Row`, about 700 lines for the sake of 16 files. Reopens if `kogo
  schema` (DEV-1632) shows the convention is often broken, when it could
  be checked.
- **A subject's rules and its SQL are in one file**, a statement beside
  the rule that uses it; a statement a second subject needs moves to a
  file named for its table, which decides nothing, and both call it.
  This overrides the morning's one file a subject for everything. Not
  taken, still: a layer of SQL beneath the rules, or a model apart from
  the tables. Greg reviews it over time. The morning's entry is
  corrected there: cusoon2 did not leave the Kotlin's shape of a layer
  beneath; it keeps it in `model/`, and it waits for Greg's review after
  the Kotlin is deleted. Reopens at his review, or when a second
  application's files show it strained.
- **Plumbing is apart from rules**: each outside service has one file
  where its calls are made and their answers read into values of the
  application's own, and nothing of the service's leaves it, not its
  `Json`, its status words nor its HTTP codes. A function that takes an
  `Http` may call the service, and says so by taking it. Kept against
  the Answer's lean, which kept the morning's ban on `Http` with four
  exceptions: the ban is dropped. `Request` leaves the rule, since spec
  15.2 hands one to a gate. Reopens if a function that takes an `Http`
  is found deciding a rule that no test can reach without the service.
- **The browser decides no rule**: it turns a field's text into the
  call's type and shows the server's refusal, and what a caller may do
  to a thing comes in the server's answer, as `canCancel`, from the
  function the operation checks with. The morning's ruling, and its "not
  a third copy", stand. Kept against the Answer's lean, which would let
  a page check what the server also checks: the verdict comes from the
  server. Reopens if a page is shown to lose users to a refusal that
  comes only on saving.
- **An operation open to every caller, or one that reads only the
  caller's own and takes nothing, may be named beside the table of
  callers with its reason** in place of a row (test rule 5), and
  `uncalled` is held against the table and the names together. Not
  taken: forbidding the exempt list, eight rows that catch nothing.
  Reopens if an operation named beside the table is found broken and
  called by no test.
- **One calling layer, through which every call to the server goes**:
  usually two functions, one that calls once and one that asks again
  when its input changes, only for what is harmless to repeat; an
  outside service's own browser library calls its service directly. Not
  taken: the morning's names for the two, `call` and `useCall`, which
  are one application's. Reopens if the layer moves into this repo as
  code of its own.
- **A failure goes to one place the application wires once**, which
  tells the user, and a page catches nothing and routes nothing. This
  overrides the morning's error boundary, which is React's. Not taken:
  naming the mechanism. Reopens if a page is found that cannot be right
  without handling a failure of its own.
- **A package joins the front end by a decision the application records,
  with its reason.** This overrides the morning's "React and Vite, and
  Playwright for tests". Not taken: naming a component kit, which the
  Conduit sketch would break on its first day. Kept against the Answer's
  lean, which named Mantine, wouter and dayjs: Greg named nothing, React
  and Vite included. Reopens if two applications' recorded lists agree,
  so that naming them would spare a third the decision.
- **One smoke test an application; beyond it, a page that writes should
  have one browser test**, one a page and not one a button, where a
  failure would cost money or go unseen. A lean and not a rule: browser
  tests are slow, and the speed of CI comes first. This overrides the
  morning's one Playwright test for each page that writes. Not taken:
  all seven browser tests; or running the slow ones only before a
  release. Reopens if a bug of a page that writes and has no browser
  test reaches users.
- **Five rows join "What holds what"**: a constraint Postgres refuses is
  a panic, by the language; every operation called by some test, by
  `kogo test` once DEV-1643 builds the check; no view or default reading
  Postgres's clock, by a query of the catalog in the application's CI; a
  package on the recorded list, by the application's CI; only the
  calling layer calling the server, by the application's lint. Greg's,
  as the bullets above. Reopens as each check is built into Kogo, which
  moves its row.

## A user is told a field is wrong when the save is refused (DEV-1652), 10 Dec 2026

Greg's ruling of 10 Dec 2026, on the research into the 17 checks in
cusoon2's pages that copy a rule the server holds, six of which
silently change what the user typed: a driver who types 35 for 3.5
hours sees 24, and is paid for 24. It adds to "The browser decides
no rule" of "The Kogo way revised" (DEV-1644) above.

- **The page checks nothing before a call and changes nothing the
  user typed; a refusal is shown when the save is refused.** Where the
  user must know sooner, an answer the page already asks as they go
  carries the save's refusal, from the same function, as a pickup
  time's does in cusoon2. Every copy was a rule the server held; a
  refused save keeps the form and costs one more press; and a field
  that snaps a value into range hides the slip from the server's own
  check. Not taken: a check call for each form as the user goes, which
  costs an operation, a test and a call for each change, and logic in
  the page for which fields were touched; the server sending its
  limits for the page to apply, where the page still decides; keeping
  the copies, each marked. Reopens with a form where being told on
  saving loses the user real work, and no answer already asked as
  they go can carry the refusal.
  *Reopened in part 12 Dec 2026 by "A refusal names its box, and a
  box is told when it is left" (DEV-1709) below.*

## kogo.password hashes a password in the program (DEV-1657), 10 Dec 2026

Greg's ruling of 11 Dec 2026 on DEV-1641, hole 2: Kogo gains a
prelude package, `hash` and `verify`, and its rule lives in its file's
comments.

- **Hashed in the program, never in Postgres.** Postgres writes a
  statement's parameters to its log with a slow statement: run with
  `log_min_duration_statement` on, the password was in the log in
  clear. Not taken: pgcrypto's `crypt()`, as the Conduit sketch had
  it; a seeded sign-in, which cannot run Conduit's suite, whose tests
  sign up through the page; a line in the Kogo way, since most
  applications hold no password and the package's file is where its
  rule is read. Reopens if Postgres stops logging parameters.
- **argon2id at OWASP's least, 19 MiB and two passes, one thread**,
  a 16-byte salt and 32-byte key, stored in the PHC string format
  (`$argon2id$v=19$m=19456,t=2,p=1$…`), some 25 ms a hash here.
  `verify` reads the cost from the hash, so raising it later leaves
  old hashes verifying. Not taken: bcrypt at cost 12, which is
  `golang.org/x/crypto/bcrypt` and some lines fewer, but takes at most
  72 bytes of a password and refuses a longer one, a limit a Kogo
  program cannot check, since its `length` counts UTF-16 units and
  not UTF-8 bytes. Reopens if a store of bcrypt hashes must be
  verified.
- **The test main lowers the cost** with
  `password.Memory, password.Passes = 64, 1` before `test.Run`, as it
  names `test.Template`: two Go variables, not a Kogo parameter, since
  a cost written at each call is a cost someone gets wrong. Not taken:
  one `Cost` value of two fields, a name more for the same line.
- **`verify` of a text in another form is false**, not a panic: an
  empty or disabled hash in a row then refuses sign-in rather than
  ending the request. Not taken: a panic, which would show a corrupt
  row sooner but makes `''` a crash.
- **`verify` refuses a hash above 64 MiB or ten passes**, and one whose
  parameters carry any text but `m=…,t=…,p=…`: a row of `t=4294967295`
  would keep a core busy for good, and a few of 4 GiB would end the
  server, about half a second being the worst at these bounds. Raising
  the cost past them raises them too. Not taken: no bound but 4 GiB of
  memory, as at first. Reopens if the cost must pass 64 MiB.
- **`verify` refuses a salt or key not in canonical base64** (DEV-1690,
  the lead's ruling of 12 Dec 2026): it decodes strictly, so a padding
  bit set in the last character is refused, and refuses a hash holding
  CR or LF, which Go's decoder skips even when strict. A stored hash
  then has one text that verifies, the one `hash` wrote, and every
  hash `hash` writes has zero padding bits. Not taken: the lenient
  decoder, under which no password is weaker but `verify` answers yes
  for texts `hash` never gave; strict alone, which leaves a line break
  anywhere in the hash verifying.
- **`golang.org/x/crypto` v0.59.0, of 11 Nov 2026**, Kogo's second
  direct dependency: v0.60.0, of 4 Dec, was six days old. It moves
  `golang.org/x/sync` to v0.25.0 and `golang.org/x/text` to v0.44.0
  and adds `golang.org/x/sys` v0.50.0, all older than seven days.

## The run fails for an operation no test called (DEV-1643), 10 Dec 2026

- **No operation is spared the check, and the test main names none**
  (the lead's Ruling of 11 Dec 2026 on the Review, item 1). Greg ruled
  the check on 10 Dec in one sentence, "`kogo test` fails a run for an
  operation no test called through its row, asked for by the test
  main as `test.Unread` is", with no exception, and gave cusoon2 a
  test for each of its five uncalled operations, all five on a list of
  exemptions. So an operation named beside the table in place of a
  row (the Kogo way, tests rule 5) is spared its row for each kind of
  caller, and is still called once somewhere in the run. The check
  takes nothing but `test.Unreached = true`, as the main sets
  `test.Unread`. Not taken: `test.Untested`, a map in the test main
  from an operation's name to its reason, a second list in Go that can
  drift from the table; `untested(row, reason)`, a name of Kogo's own
  in the test prelude, which would be Greg's to choose and which
  nothing needs today. Reopens, as a choice of Greg's, at the first
  operation an application cannot call from a test.
- **A builder's call counts as a call** (Greg's ruling of 11 Dec 2026
  on the Conduit sketch, DEV-1641, section 1, 12), as `uncalled`
  already counts every call, whichever package's code made it: the
  check follows the Scope's "as `uncalled` does today" and the ruling.
  So it shows only an operation the whole run forgot, and that each
  operation has a row for each kind of caller is held by the table's
  `uncalled(list)`. Not taken: counting only the calls a table makes,
  which needs a way to mark a table, as "count from here". Reopens
  with that way.
- **`kogo test` hands the runner each row of each api list, with its
  place, in `KOGO_TEST_ROWS`**, as it hands the test files in
  `KOGO_TEST_FILES`. A run that asks for the check and was handed no
  rows fails once, `uncalled`, and says to run it with `kogo test`,
  so that a check asked for never passes in silence. Not taken: the
  emitter registering each list at init, which puts a registry in
  every program, the server's included. Reopens if tests are run
  without `kogo test`.
- **The failure is at the operation's row, with `test` empty, and any
  call counts, a refused or a forbidden one included**, as `uncalled`
  counts it. Not taken: counting only a call that answered, which
  would fail an operation whose every test is of a refusal.

## No test form reads a panic, 11 Dec 2026

Greg's ruling of 11 Dec 2026, on the panics tests expect, which
"`tx.refusal(sql"...")` in place of `assertFails`" (19 Nov 2026) left
to be decided at translation.

- **No test form reads a panic**, and "Panics stay bugs and are never
  caught, tests included" stands: a condition an outside service or a
  caller can cause is a value, tested as one. Not taken: a form
  reading a call's or a block's panic and its message, about 40 code
  / 30 tests. Reopens if a panic that is no bug of the program's must
  be held by a test and cannot be made a value.

## `?:` and `?.` inside an expression as one call, and `a != b` (DEV-1570), 11 Dec 2026

- **Two plain values are unequal by Go's `!=`**, where they were
  `(!(a == b))`: Go defines `!=` as the negation of `==`, a Double NaN
  included. Anything `rt` compares stays `(!rt.Equal(…))`. 11 places
  on 9 lines in cusoon2's port. Not taken: leaving them, the one
  spelling of `!=` left after DEV-1569.
- **A `?:` inside a larger expression is one call of `rt`**, where it
  was an eight-line function called on the spot: `rt.Or[T](x, func()
  T { return y })`, or `rt.OrNull[T]` where the result may be null.
  The right side stays a function, called only when `x` is null, so
  nothing is built early; Go reads `x` as the call's first argument
  and calls the function after, as the `if` did, and a `var` in `x` is
  still read through `rt.Val`, a call. Where the value goes straight
  into a `val`, an assignment or a `return`, the `if` stays. A left
  side wider than the result's type is widened first, by the
  `rt.Widen` any `T?` used as a wider one gets (none in cusoon2's
  port). A bare `T`, which may stand for a nullable type, keeps the
  function called on the spot: it has no pointer to pass. The lead
  took the costs on 5 Dec 2026: three functions in `rt`, one more `rt`
  frame in a panic's trace, and longer lines. Not taken: leaving the
  60 sites in cusoon2's port as they were.
- **A `?.` inside a larger expression is one call too**,
  `rt.Safe[T, U](x, func(t T) *U { return … })`: the member, and any
  argument it takes, is a function of the receiver's value, called
  only when `x` is not null. A bare `T` receiver keeps the function
  called on the spot, as for `?:`. 179 sites in cusoon2's port, which
  with `?:`'s 60 are the research's 239; its Go goes from 15,474 lines
  to 14,008.
- **A `?:` or `?.` that is the right side of a `?:` inside an
  expression keeps its `if`**, inside `rt.Or`'s or `rt.OrNull`'s
  function: that function's body is a `return`, the form kept above,
  and it reads in order down the page. Written as one expression it
  would nest an `rt.Safe` inside an `rt.OrNull` on one line, at sites
  whose lines are already the port's longest. Four sites in cusoon2's
  port. The lead's ruling on the Review, 11 Dec 2026. Not taken:
  another path in the emitter for them, about 5 code / 10 tests.

## The Kogo way after the Conduit sketch (DEV-1656), 11 Dec 2026

Greg's rulings of 11 Dec 2026 on the Answer of the Conduit sketch
(DEV-1641), from the guide's comment of that day; this entry holds
those whose words wait on nothing being built. It overrides parts of
"The Kogo way: how an application is built" (DEV-1637) and "The Kogo
way revised" (DEV-1644) above, as each bullet says; they are left
unmarked so that this entry merges whole. Greg named one "Reopens",
on the defaults; the rest stand until he reopens them.

- **No column has a default, for an application begun in Kogo: the
  program writes every value**, a time from the clock it is handed;
  a view still decides nothing. One that inherited defaults keeps
  them; cusoon2's check keeps its form (DEV-1651): the clock in a
  default or a view, with its exceptions by name. This overrides
  DEV-1644's "a view and a default decide nothing", which allowed a
  default that reads no clock and holds no price. Not taken: a
  default that is a constant, which keeps a migration to one
  statement and gives up the loud failure of an
  insert that leaves a column out, since `kogo check` passes such an
  insert. Its cost: a later migration that adds a required column
  needs a `drop default` line. Reopens at the first application with
  tenants (26 of cusoon2's 112 defaults bind the tenant, and 26 of its
  port's 37 inserts go into a table with that default, at most three
  of them naming the tenant themselves), or if the `drop default` line
  proves a nuisance over the two examples.
- **The checks of the catalog and of the calling layer are the
  application's CI**, not "lint", and Kogo does not carry them. Not
  taken: Kogo carrying the three CI checks; the example's 36 lines
  are what the next application copies.
- **An `ensure` and its `CHECK` are not twins.** The `CHECK` is the
  floor, true whoever writes the row; the `ensure` refuses at least as
  much, and may refuse more; where that is not plain at a glance, the
  `CHECK` is made plainer. This overrides DEV-1637's "so such a rule
  is written twice"; "never a third time" stands. And it overrides
  DEV-1644's "Not taken: `CHECK (col <> '')`, which whitespace beats":
  the example's optional text columns take `check (btrim(col) <> '')`
  as their floor, incomplete as it is; cusoon2's columns stay as
  DEV-1644 left them. Not taken: "a shape a person types is
  decided, and the schema does not check it", which would put a
  sound `CHECK` of eleven digits out of line; nor twins, since
  nothing holds two languages to one
  rule. The Kogo way says nothing of patterns; spec 12 gains that
  Postgres's `~` reads one differently again.
- **A blank optional text is made null by the server**, before it
  writes, and a blank required one refused; the page sends each field
  as typed; the example's optional text columns get the floor above.
- **A list of plain values that belongs to one row is an array column
  of that row**, as an article's tags. Not taken: a table of tags and
  a table joining them, 28 lines more over four files in the sketch.
  The row class's `List<String>` rests on a `CHECK` that no element is
  null (spec 10.4; DEV-1193's question stays parked).
- **Where files lie: three fixed points and no names.** The row
  classes are package `<app>.schema`, a test file sits beside the file
  it tests, a table's file is under `tables/`. This decides the Kogo
  way's "Not yet decided" on where files lie. Not taken: the whole
  layout as a rule, with which cusoon2's names agree nowhere; the
  example's layout is to be named as the one to copy when it is built.
- **The Go that `kogo emit` writes is not committed**: each step that
  compiles it emits first, as ruled for cusoon2 on 6 Dec (DEV-1587).
  Not taken: committing the example's emitted Go, which the guide
  proposed before finding that ruling.
- **Lists of a thing and its detail** select their ids, with `count(*)
  over ()` for a page's total, and one shared function reads the rows
  in the ids' order (spec 10.6). Not taken: each list writing its
  order again in the shared read, which returns a list sorted any
  other way in the wrong order.
- **A builder's call counts for `uncalled`**, so test rule 5 claims
  only what `uncalled` holds: an operation the whole test forgot. That
  each operation has a row for each kind of caller is read in the
  Code review. Rule 7: where the application has sign-up, its people
  are made by a builder that signs up. Not taken: a comment naming
  what a builder calls; a way to tell `uncalled` "count from here",
  which a builder called in the middle of the table still fools; a
  seeded sign-in.
- **The page learns who is signed in from an answer of the
  server's**, as `me`, and keeps no session of its own. Not taken:
  words on a session's shape and on the list's check, which
  `examples/36_hello.kg` and the note on `randomString` already show;
  words on a time's zone, which spec 15.4 has; words that a failed
  call's promise never settles, which would make cusoon2's layer an
  exception the day after its mend.
- **Not taken, besides:** a line in the Kogo way on passwords, since
  most applications have none and `kogo.password`'s file is where its
  rule is read; "an operation's name is a verb", which misses
  `signIn`, clashing with its input, and would rename 17 of cusoon2's
  operations in its pages too (the emitter's `Name_fun` is ruled in
  its place, and overrides the naming rule of DEV-830 when it is
  built); a README in the spec in place of the prelude's; pgcrypto as
  sketched.
## kogo migrate (DEV-1659), 10 Dec 2026

Greg's ruling of 11 Dec 2026 on DEV-1641 (section 1, 7; section 3,
piece 3): Kogo gains a migrator, a Go package and `kogo migrate <dir>`
over it, with three refusals before anything is applied, a table of
three plain columns and a checksum as `sha256sum` prints it, so that
another history adopts it by one SQL file. It makes no database. The
calls below were the build's.

- **The table is `kogo_migration`, its columns `file`, `checksum` and
  `applied`**, made where the connection's `search_path` puts it. The
  prefix keeps it off an application's names, and `when` is a word SQL
  reserves. Not taken: `schema_migrations`, which other tools' tables
  of another shape already take; a schema of its own, which the
  migrator would then make. Reopens if an application wants its table
  elsewhere than its `search_path`.
- **The views file is `views.sql` in `<dir>`, recorded in the same
  table**, its row replaced when its checksum changes. Not taken: a
  flag naming it, or a table of its own. Removing it applies nothing
  and is no refusal: a view is removed by a numbered file.
- **A file's number is its digits before `_`, compared as a number**,
  so `2_x.sql` comes before `010_y.sql`; two files of one number go in
  the order of their names, and neither is refused, but one not yet
  applied is refused (`migrate-order`) when its name sorts before an
  applied one of that number. A `.sql` file that
  is neither numbered nor `views.sql` is refused (`migrate-name`),
  since it would never be applied. Not taken: ordering by name alone,
  where `10_` sorts before `9_`.
- **The advisory lock's key is `0x6b6f676f`, "kogo" in ASCII**, held
  for the session while it reads and applies. Not taken: a key from
  `hashtext`, which Postgres does not promise across versions.
- **A file Postgres refuses is a JSON error at its line and column**
  (`migrate-sql`, exit 1); those before it stay applied, as each is its
  own transaction. On success it prints nothing, as `kogo check` does.
  Not taken: a line for each file applied.
- **The spec's commands are spec 17, an application's**: it gains a
  sentence that Kogo's own, `kogo migrate` among them, are in
  `doc/commands.md`, which with the README's list has the command.

## A window's count is never null (DEV-1661), 10 Dec 2026

The SQL pass reads `count(*) over (...)` and `count(x) over (...)`
as it reads `count`: never null. A page of a list selects its total
as `count(*) over ()`, and needed `"total!"` for it. The case is the
aggregate's, asked of the window function's oid (pg_catalog's two
`count`s, 2803 and 2147), so Postgres still resolves the call and
the pass only reads which function it chose.

- **Only `count`.** Not taken: `row_number`, `rank`, `dense_rank`,
  `percent_rank` and `cume_dist`, which are never null either, since
  no program has asked for them and each is a line and a test; and
  `ntile`, `lag`, `lead`, `first_value` and the other aggregates over
  a window, which can be null. Reopens with a statement that selects
  one of the first five into a `T` and must name it `"x!"`.

## A session keeps sha256(token), not the token (DEV-1664), 11 Dec 2026

`kogo.text.sha256` is the SHA-256 of a text's UTF-8 as 64 lowercase
hex digits, and a session's row keeps `sha256(token)` of a token
`randomString(40)` made: whoever reads the table, from a backup or a
log, cannot sign in with what they read. Greg ruled yes on DEV-1655's
answer, whose Decided this is.

- **The name is `sha256`**, Postgres's own, so the same word reads in
  psql and in Kogo. Not taken: `hashToken`, a second word for one thing.
- **The result is hex**, what `encode(…, 'hex')` gives, so a session is
  found from psql. Not taken: base64.
- **It lives in `kogo.text`, imported by name.** Not taken: beside
  `randomString` with no import, since section 12's six names that need
  none are exceptions to "no ambient state" and this is not one; nor in
  `kogo.password`, whose hash is slow and salted where this one is fast
  and the same each call, so the row is found by `=`.
- **The program hashes, not the statement.** Not taken: Postgres's
  `sha256()` in the SQL, which needs no change to Kogo but keeps the
  token a parameter, and so in the log.
- **The column is `token_hash`.**
- **No HMAC with a server key.** A token that cannot be guessed needs
  no key, and a key needs keeping.
- **A session's token is `randomString(40)`, never `newId()`**, in the
  desk program and `doc/tests.md`: `newId()` promises an id no other
  call gives, partly the clock, not one that cannot be guessed.
- **The desk program's test reads the stored column** and sends it as
  the cookie, since `wrote()` names a new row by its table alone and
  cannot tell the two shapes apart. Reopens with nothing short of a
  second way to keep a session.
- **`spec.md` names `sha256` in its table of what Kotlin writes and
  Kogo writes instead**, the one place that lists `kogo.text`'s names,
  beside `plain`.

## cusoon2's emitted Go leaves git (DEV-1588), 11 Dec 2026

From Greg's rulings in the sitting on DEV-1587, 6 Dec 2026; built in
cusoon2 PR 1840.

- **cusoon2 does not commit `kogo/go/out`.** Every step that compiles
  it emits it first, with the Kogo `kogo/go/go.mod` pins: the stack,
  the Go servers, the Go tests, CI's browser job and the release
  builder. It was committed (19 Nov 2026) only because the release
  builder had no Postgres to emit on. Not taken: the Go committed but
  never reviewed; a hash of it committed in its place.
- **CI keeps its emit and the release builder must match it.** CI sums
  each file of the emit into one file and keeps both as the artifact
  `kogo-emit-<tree sha>` for 90 days; the builder emits on a Postgres
  of its own, migrated by Go's migrate, and stops on another sum or
  none. The release carries the Go as a tarball in its manifest.
- **An emitter change is one Kogo PR.** Its handoff gives the count and
  kinds of line moved in cusoon2's port, from `mise run
  kogo-emit-diff`; a pin move is two lines of `go.mod` and `go.sum`
  and runs the comparison whole. This overrides "A Kogo PR's merge
  check stops short of the Kotlin" (DEV-1408) where it names "the emit
  against the committed `kogo/go/out`": the short run emits, and
  nothing compares the emit with a copy.
- **Given up**: an emitter change's diff is made by a run, not shown by
  a PR; an old commit's Go needs that commit's schema to emit again,
  a release's tarball and CI's artifacts aside; a release of a sha
  whose CI run is older than 90 days waits for CI to run on it again.

## An author's lambda keeps its lines (DEV-1595), 11 Dec 2026

From Greg's reading of Kogo PR 305 (DEV-1568), 7 Dec 2026.

- **A lambda that takes a parameter, `it` included, keeps its body on
  lines of its own** in the Go, however short: its body is the
  author's logic, and the fold took away the indent that shows where
  it starts and ends. Every other closure of one `return` stays on its
  call's line: a lambda that takes none (the message of `ensure`, an
  `either { … }` block, whose raise handle is no Kogo parameter), the
  message after `?: error` and `?: raise`, and the member function
  `?.` calls, which the emitter writes for a form with no lambda in
  the Kogo. Decided by the Kogo form, never by a line's length. Not
  taken: unfolding any lambda the author wrote, which also opens an
  `ensure`'s message, one Kogo line that reads well folded. This
  narrows the DEV-1568 entry above, "A closure whose body is one
  `return` is written on the line of its call". Reopens if a folded
  lambda without a parameter is found hard to read.

## A lone fun beside a type is Name_fun (DEV-1660), 11 Dec 2026

From Greg's ruling of 11 Dec 2026 on DEV-1641 (section 1, ruling 10):
the emitter mends the name, and no naming rule is put on authors.

- **A fun that meets other declarations' Go names, and is the only
  fun among them, is `Name_fun`**, the mark a fun with no parameters
  already had: `articles` beside `Articles` is `Articles_fun`, where
  it was `Articles_SerializableTx_Env_Request_ArticleQuery`. Two or
  more funs of one name are still spelled with their types. The issue
  named a fun beside a type; taken wider, to a fun beside any
  declaration that is no fun (a val, which takes `_val`, an api
  list's table, `_api`), since each of those keeps a mark of its own
  and the rule then reads "a lone fun takes `_fun`". An extension val
  is no fun here: it keeps `_val`. Not taken: only a fun beside
  types, which leaves `Other_Int` beside a type and a table. An
  operation can never go back to the long form, since a list refuses
  a name two funs share; another fun does if it gains an overload,
  which Greg took. A receiver's type arguments go with the types:
  `called.ok()` is `Called_Ok_fun`, where it was `CalledA_Ok_fun`.
  The prelude's hand-written Go took the new names: `Either_fun`,
  `Regex_fun`, `Triple_fun`, `Answer_fun`, `Called_Ok_fun`,
  `Called_Refused_fun`. Reopens if a lone fun's `_fun` reads worse
  than its types somewhere a reader meets it.

## The Conduit example (DEV-1662), 11 Dec 2026

Built from the sketch as the `Guide:` comment of 11 Dec 2026 on
DEV-1641, section 4, in `conduit/` of
github.com/Cloud-Limo/kogo-examples. What it chose that the guide did
not:

- **Kogo is a pinned commit**: `go.mod` requires Kogo at a
  pseudo-version and the README installs `kogo` with `go install
  …/cmd/kogo@<that commit>`, so a reader needs no clone. Not taken: a
  `replace` to a checkout beside it, which the sketch had.
- **The test main takes its template from `DATABASE_URL`**, as
  `<name>_template`, the pair `db/fresh <name>` makes; it sets
  `test.Unreached` beside `test.Unread`, so the sketch's search in
  `ci/check` for a test naming each operation goes. Not taken: a fixed
  database name.
- **The suite's one faulty test stays failed**: "should require login
  to post comment" wants one link to `/login`, and Conduit's template
  puts a second above the comments, as the keepers' own build does.
  Not taken: dropping the template's link to pass it. Reopens if the
  keepers mend the test.
- **No icon font**: Conduit loads ionicons from a CDN; the example
  loads nothing from outside, and the comment's delete is a `×`, as
  the editor's tag already was. Not taken: the CDN.
- **The MIT notice sits in `web/`**, beside the pages that follow
  Conduit's templates and `web/public/`, which holds its CSS.

## prelude/README.md lists the packages (DEV-1658), 11 Dec 2026

From Greg's ruling of 11 Dec 2026 on DEV-1641 (section 1, ruling 1):
a reader finds what the library has in one place.

- **A line for each file, not each package.** `either.kg` declares
  `package kogo` as `kogo.kg` does, so `kogo` has two lines, each
  naming its file. Not taken: one line for `kogo` naming both files,
  which the test would have to read as a list. Reopens if a package
  grows a third file.
- **The test also holds each line's package to the one its file
  declares**, read from the parsed `package` line: a file renamed or
  moved to another package fails too, at no more cost. Not taken:
  checking only that the file names match.

## A passing kogo test ends with its count (DEV-1671), 11 Dec 2026

From the lead's brief of 11 Dec 2026: a passing run printed nothing,
so it looked the same as one that found no test.

- **`test.Run` prints the line**, after the JSON of none, where the
  count of tests run is known. Not taken: `cmd/kogo`, which would
  have to count the tests statically and could not tell one the main
  did not link; nor the application's test main, which each
  application would have to write.
- **Its words:** `12 tests ran, and all passed`, `1 test ran, and
  passed`, and with none `0 tests ran: none was found`: each begins
  with the count, so a script can read it with one pattern. Not
  taken: a JSON line, which a reader of failures would take for one.
  Reopens if something reads `kogo test`'s output by line; nothing in
  this repository does, and cusoon2's `kogo/run.sh` and the clerk's
  merge check read the exit status alone.

## A nullable `ifEmpty` and an overload's Go name (DEV-1336), 11 Dec 2026

- **Of funs that alone share a Go name, the first keeps it and each
  later one is spelled in full**, first in the order of a package's
  files and then of their declarations (Greg's lean of 1 Dec 2026,
  the lead's brief of 11 Dec). DEV-830 gave no reason for renaming the
  first: it named the rename as an accepted cost, and its one reason,
  against always spelling the types, still holds and is kept. Its
  reopening condition, names that do not depend on the neighbours, is
  met by neither rule. So the reason does not hold, and an overload
  added later now moves no Go name. What a name now hangs on is order:
  moving a fun above the one it overloads swaps their names, and Go
  refuses every caller of the two, as it did an added overload. Where
  a type, a val or a table shares the name, nothing changes: a lone
  fun takes `_fun`, two or more are spelled in full.
  The switch itself moved, once, the first of every existing group:
  16 of the prelude's Go names (`Db_Tx_Boolean_TxToA` to `Db_Tx`,
  `String_Trim_fun` to `String_Trim`, `ListT_Single_fun` back to
  `List_Single`, `Max_Int_Int` to `Max`) and 5 of cusoon2's funs, 92
  lines of its emitted Go and 4 of its hand-written Go, which a
  cusoon2 PR carries. Not taken: today's rule, under which this
  issue's overload alone renames `String_IfEmpty` to
  `String_IfEmpty_ToString`, and each later overload one more name.
- **So the nullable form has its own Go name and the present one keeps
  its own** (the Scope's question): `String_IfEmpty` stays, and
  `ifEmpty(defaultValue: () -> String?): String?` is
  `String_IfEmpty_ToStringOrNull`, declared after it.
- **Where a lambda's result fits several candidates, the narrowest
  chooses** (spec 5.2): the one whose result type fits every other's,
  as Kotlin infers `R = String`. Where none is narrowest the call stays
  `ambiguous-call`. Still the prelude's alone. Not taken: Kotlin's
  general signature (`where C : R`), which the Scope ruled out.
- **`ifBlank` gets no nullable form**: it is a declaration and its Go
  body, more than the one line the Scope allowed, and no port spot
  needs it.
- **`split(regex)` moves home, beside `split(delimiter)` in
  `prelude/kogo.kg`** (the Ruling of 11 Dec 2026): it was in
  `prelude/text.kg` only so that `String_Split` kept its Go name under
  the old rule (DEV-1418, above). Under this one `kogo.String_Split`
  stays, and the move renames only its own, `text.String_Split` to
  `kogo.String_Split_Regex`, one line of cusoon2's emitted Go. Not
  taken: a follow-up issue, a second pair of pinned PRs for three
  prelude lines, or leaving it in `text.kg` beside nothing of its kind.
  `replace(oldValue, newValue)` was taken out of DEV-1357 and never
  built, so it has no home to go to: under this rule adding it after
  the `Regex` one moves no name.

## An extension named for a member Kotlin has (DEV-1220)

- **Refused by name, on any signature**: `fun <T> List<T>.indexOf(x: T)`
  and `fun List<Int>.indexOf(s: String)` both are `extension-member`.
  Kotlin's rule is by applicability, which Kogo would have to
  re-implement, and a name its author must change is cheap. Not taken:
  refusing only a signature a member fits. Reopen when a port needs
  such a name.
- **By kind**: an extension fun is refused for a member function of its
  name, an extension val for a member property. kotlinc 2.4.21 calls
  the extension for `fun E.ordinal()`, `fun Pair<Int, Int>.first()`,
  `fun <T> List<T>.size()` and `val <T> List<T>.isEmpty`, and the
  member for `val E.ordinal`, `val Pair<Int, Int>.first` and
  `val <T> List<T>.size`. Not taken: by name alone, which refused
  text with one meaning.
- **The members are what kotlinc's reflection lists** for List, Set,
  Map, Pair, Triple, String, Int, Long, Double, Boolean, Char and Enum
  (every enum class), JVM-only ones included where Kotlin calls them
  (`List.stream`, `Map.getOrDefault`, `String.chars`). Left out are
  those Kotlin calls an extension over: each name the JVM's reflection
  marks "not fully supported by Kotlin compiler" (`String.strip`,
  `Int.describeConstable`, 20 in all), and by hand `List.reversed`,
  `getFirst` and `getLast`, and Enum's `clone` and
  `getDeclaringClass`. `check/members.kt` writes `check/members_gen.go`
  and says how. Not taken: only the names Kotlin's own declarations
  list, which reflection does not separate from the JVM's.
- **`String.isEmpty()` stays refused** as a member function, as the
  Ruling has it, though kotlinc 2.4.21 calls the extension there (it
  warns "this extension is shadowed by a member"). Not taken: leaving
  it out by hand beside `List.reversed`.
- **`toString`, `equals` and `hashCode` are refused as extension funs
  on any receiver**, a type parameter included: they are members of
  every Kotlin type. Not taken: only on the dozen types.
- **The prelude's own extensions are exempt**: they stand in for the
  members (`List.size`), and a program's `val List<T>.size` is
  refused.
- **The form's file in `kotlin/refused/`** has the extension return
  `String` where the member returns `Int`, so kotlinc refuses the call
  that picks its member and `kogo check` the extension. Not taken: a
  harness line for a file kotlinc accepts.
- **No member is added to the prelude**: it has `pair.first`,
  `set.size` and the numbers' `toString()`, and lacks only an enum's
  `ordinal`, which no program of `examples/` or the tests calls.
  cusoon2's port's are checked at the merge.

## The checker's articles and the kinds it names (DEV-953), 11 Dec 2026

- **The article is not changed; `TestArticles` pins it.** `errorf`
  (`check/decls.go`) has written "an" before a type name that begins
  with A, E, I or O since 496c495 (4 Dec 2026), after PR 80's review
  found "a Instant", so the issue's message no longer happens. The
  test holds the issue's pair, "an Instant" and "a ZonedDateTime", as
  its Done-when asks. Not taken: a second article helper or a change
  to the rule, for a fault already gone.
- **action-tx names the receiver's kind too**, as `on a
  SerializableTx`, where the issue named only the parameter. Not
  taken: leaving "on a Tx", which is wrong for a `SerializableTx`
  receiver.
- **no-overload names the receiver only when no candidate takes it**,
  as `no toLong on a Boolean fits this call`. Not taken: always naming
  it, which would also change the message where a candidate does take
  the receiver (`joinToString` on a `List`).

## A List's + of one element (DEV-1316), 11 Dec 2026

- **`List<T>.plus(element: T)` is declared after `plus(elements:
  List<T>)`**, so under DEV-1336's rule `List_Plus` keeps its Go name
  and the element form is spelled in full, `kogo.ListT_Plus_T`: no Go
  already emitted moves, and the issue's rename to `ListT_Plus_ListT`
  is gone with the rule it came from. Not taken: declaring it first,
  which would give it `List_Plus` and move every `xs + ys`.
- **A List's `+` of one element that is a `List` or a `Set` is refused,
  `list-operand`**, as a Set's is `set-operand` and by the same
  function: kotlinc 2.4.21 reads `xs + ys` on a `List<List<Long>>`
  through its `Iterable` overload and refuses it where a
  `List<List<Long>>` is wanted (`kotlin/refused/list-operand.kg`).
  `-` has no element form, so it needs none. Not taken: one code for
  both, whose message would say "a Set" of a List.
- **`xs + emptyList()` is refused now, `type-arguments`**, as
  `s + emptyList()` on a `Set` already was: an element fits after `+`
  too, and the argument is typed before a candidate is chosen, so
  nothing settles its `T`. kotlinc 2.4.21 ranks the `Iterable` form
  first and takes it, `[1] + emptyList()` giving `[1]` (run 11 Dec
  2026). The DEV-1314 entry named this cost and its Ruling bound the
  form anyway; the port writes no such `+`, and spec 12 says to write
  `emptyList<Long>()`. The whole operand is typed so, so an
  `emptyList()` or `listOf()` anywhere in it is refused, an `if`'s or
  a `when`'s branch included: `xs + if (c) ys else emptyList()` passed
  before and is refused now. Not taken: Kotlin's ranking, a collection
  parameter before an element one, with the argument typed against
  each, which is more of `resolve` than this issue's budget (about
  25 code / 5 tests, a guess). This refusal is a limit held only until
  DEV-1682 builds that ranking (Ruling, 11 Dec 2026), and the three
  moved lines below are accepted until then. DEV-1682 lifted it, below.
- **One spot of the port's emitted Go moves for the same reason**:
  `listOf(...) + paragraphs.map { htmlParagraph(it) }` in
  `communication/email/booking.kg` typed its `map` against the one
  `plus`'s `List<String?>`; with two left it is typed alone, as
  `List<String>`, and widened, `kogo.List_widen(..., func(v string)
  *string { ... })` in 3 lines where `List_Map[string, *string]` was.
  The Go means the same. Not taken: typing an argument against the
  `List` form before choosing, which turns a right `xs + x.let { it }`
  into a mismatch inside the lambda; Kotlin's ranking, above, is the
  way that restores it.

## kogo schema and a row off the wire (DEV-1632), 11 Dec 2026

- **`kogo schema <app> <file>`: the author names the application and
  the file**, and the package is `<app>.schema` (Greg's ruling of 10
  Dec 2026). `doc/commands.md` advises `<dir>/schema/schema.kg`. Not
  taken: `kogo schema <dir>`, finding `<app>` in the program's
  packages, which needs the program to parse before its rows exist
  and a rule for a program of several roots; and a fixed path, which
  would decide an application's layout for it.
- **A table is a class only where its whole row has a Kogo type.** A
  table with a column 10.4 cannot map (`jsonb`), of a composite type,
  or of an enum left out is left out, with a comment in its place
  that says why, and the command passes. Not taken: refusing the whole
  file, which would keep an application with one `jsonb` column from
  the command altogether; and leaving the column out, a class that a
  `select *` no longer fills. A composite column is left out, not
  written as a class of its own, since the Scope writes tables and
  enums only. An enum with a label no constant can have is left out
  the same way. A name that is not snake_case (`"Odd"`, a column
  `"X"`), or a column named as a keyword, leaves its table out too,
  since 10.3 reads no property into it. Reopens when an application
  needs one of these rows whole.
- **A view has no class**: the database holds no row of it, and
  Postgres cannot say which of its columns are null, so its class
  would be every column nullable, which is the shape of a read the
  author writes. Nor has a partition, whose rows its parent's class
  reads. Not taken: a class for every relation `select *` reads.
  Reopens if an application reads views whole as it reads tables.
- **Two schemas with a table of one name: the one the search path
  finds first**, as an unqualified name in the program's SQL reads it
  (`pg_table_is_visible`); the other has no class. The same holds for
  enums. Postgres's own schemas are left out. Not taken: qualifying
  the class's name with its schema, which no statement's `select *`
  of the unqualified name would match.
- **An array column is `List<T>`**, which asserts its elements are not
  null (spec.md 10.4), as an author writes for an array of values.
  Not taken: `List<T?>`, true for every array but a burden on every
  reader of one that holds none. A column whose array does hold nulls
  is read into a class the author writes.
- **A class takes no name the file already gives a type** (Review of
  DEV-1632, points 1 and 2): a table whose column has an enum the file
  does not write (one left out, one off the search path, one shadowed
  by another of its name, compared by its labels) is left out, and so
  is a table whose class would be named as a written enum or as a type
  some table's property writes (a 10.4 type, `List`, a `kogo.time`
  import), and an enum named as such a type. The names a property
  writes are gathered from every table's columns before any is left
  out, so a table left out for its name still counts: the rule stays
  one pass and the same bytes each run. Not taken: renaming the class,
  which no `select *` of the table's name would read into by its
  name; and qualifying the import, which 10.3's reads do not do.
- **The check knows a written class by its file's first line**, which
  begins `// Generated by kogo schema` (`check.SchemaHeader`; package
  `schema`'s `Header` begins with it, which `cmd/kogo`'s test holds).
  The parser keeps each file's first line where it is a `//` comment
  (`syntax.File.Head`), so a file edited by hand below its header is
  still the schema's, and one whose header is removed is the author's.
  Not taken: the package's name, `<app>.schema`, which another
  package could take by hand; and a marker on each class, which is
  more syntax and goes when an author copies a class. The check is a
  case of the wire walk in `check/api.go`, which `kogo ts` reads, with
  its message in `check/rows.go`: the walk is the checker's own, so
  the checker imports nothing of `ts` or `emit`. An enum of the file
  crosses.
- **`wire-row` is reported once for each place an operation's input
  or answer holds a row, and the walk does not go into the row.** Not
  taken: also reporting what the row holds, which says nothing more.
- **The writer asks sqlpass, not the catalog, for each type**: the
  columns are those of `select * from <table>` as `sqlpass.Check`
  types them, and an enum's name and labels those of `select
  null::<enum>`, so the mapping and its nullability (a `NOT VALID`
  `NOT NULL` is nullable) are 10.4's and 10.5's by construction. Only
  the list of tables and enums is a catalog query of its own.
- **`kogo schema` refuses to write over a file that does not begin with
  its header**, `not-written`, exit 2, as `kogo emit` and `kogo ts` leave
  a file they did not write alone, so a hand-written `schema.kg` is not
  lost on the first run. About 6 lines. Not taken: overwriting, the
  shortest code.
- **The file's order**: the header, the package, the imports of
  `kogo.time` it needs, then the enums and then the tables, each by
  name in byte order, so one schema writes the same bytes.
  way that restores it. DEV-1682 restored it.

## Kotlin's ranking of a List's + (DEV-1682), 12 Dec 2026

- **The rule covers every prelude binding whose forms of one
  parameter include an element form, a bare `T`**: today a `List`'s
  `+` and a `Set`'s `+` and `-`, so `s + emptyList()` passes too.
  The collection forms are tried in the order the prelude declares
  them, which for a `Set` is `List` before `Set`; no two of them fit
  one operand, so the order matters to no program. Not taken: this
  `+` alone, which would leave a `Set`'s the same refusal for no
  reason; every overloaded binding, the program's own included, which
  spec 5.2 refuses to rank, as kotlinc ranks such pairs by its own
  rules the checker does not otherwise follow.
- **The operand is read against a collection form in a trial that
  undoes itself when it fails**: its errors, the SQL literals it
  reached, whether it called an action, and each `Var` it added to
  `Info.Vars` (the one map the checker appends to: a lambda's `it`
  read twice was two `Var`s, and the emitter named the first while
  the body read the second, `return this_`). Then it is read again
  with no wanted type, as before. Not taken: copying `Info`'s maps
  for each trial, which costs the size of the program per `+`; or
  deciding by the operand's form before reading it, which cannot see
  through a call such as `xs + f()`.
- **An error inside the operand counts as not fitting**, as
  `x.let { it }` read as a `List<String?>` fails inside its lambda.
  Not taken: fits of the type alone, which would keep that error.
- **DEV-1316's sentences are marked, not deleted**: its decision
  entry stays as it was decided, with a line saying DEV-1682 lifted
  the refusal; spec 12's bullet goes, as the promise it made is gone.

## A Json key that must be there (DEV-1546), 12 Dec 2026

Greg ruled the form on 12 Dec 2026: Kotlin's pair. `Json`'s seven
readers became `stringOrNull` to `stringsOrNull`, meaning what they
meant, and the plain names answer `Either<HttpFailure, T>`. Kotlin's
plain form throws where this one answers an `Either`: a service's
missing key is a failure the caller handles, not a bug (spec.md 8),
and `require` and `check` panic. `ensure` fails in place with the
caller's own failure, a second form; `need`, the lead's first
proposal, is no one's word. The prelude already pairs `first` with
`firstOrNull` and `Uuid.parse` with `parseOrNull`.

- **The words are `the answer has no readable <key>`**, the key as
  written, unquoted: the form every hand-written site of Kogo's used
  (`examples/29_http.kg`), so a failure read in a log or a row reads
  the same as before. A key that holds another type gives the same
  words and still logs as DEV-1423 has it, since the plain reader is
  its OrNull reader and nothing more. Not taken: words that say why
  (absent, null, another type), which the log already says for
  another type and a failure's reader cannot act on; a quoted key,
  which no existing site wrote.
- **"The answer" for a nested object too.** A plain reader does not
  know the path it was read by, and its Json carries none. A client
  that wants "the card" in its words converts the block once with
  `mapLeft`. Not taken: carrying the path in `Json`, a field on every
  value for words alone.
- **A path, `at("a")?.string("b") ?: raise(...)`, becomes
  `at("a").bind().string("b").bind()`**, each step naming its own key
  where it fails. A value changed before the failure
  (`long(key)?.toInt()`) is `long(key).bind().toInt()`.

## The clerk merges and tidies kogo-examples' PRs (DEV-1687), 12 Dec 2026

- **The clerk that merges an example's PR goes on itself**: to
  Merging for the Kogo PR the Handoff names with it, or, with none,
  to After a merge, whose tidy moves the issue to Done. A merge in
  Cloud-Limo/kogo-examples moves no issue and the poller sees no PR
  there, so nothing else would start either. Not taken: teaching the
  poller to watch that repository's PRs, a second watch in
  `linear-clerk` for what the clerk at hand already knows.
- **The example's tidy moves the issue to Done once every PR the
  Handoff names has merged**, with a Kogo PR or without: Linear's
  link to the example's PR never learns it merged, so Kogo's merge
  moved DEV-1662 to In Progress, not Done. The clerk that merged
  Kogo's goes on to After a merge, which tidies both. Not taken:
  deleting the example PR's Linear attachment at its merge so that
  Kogo's merge closes the issue, a new mutation that races Linear's
  own move.
- **The merge check runs each example's own `ci/check`**, with
  `kogo` built at the commit the example's `go.mod` pins and one
  database, `kogo_examples_check`, made again by `db/fresh` each
  run; every example, not only those the PR changes, as each takes
  seconds. Not taken: CI for the repository, which the issue left
  alone.
- **The tidy deletes the example's branch on origin**, as it does a
  Kogo branch, since the repository does not delete one at a merge,
  and removes the clone only when it is clean and holds no commit no
  remote has. Not taken: leaving the branches for GitHub's setting,
  which is off.

## The Kotlin and the comparison out of the docs (DEV-1681), 12 Dec 2026

- **The clerk's and lead's files name `mise run test-kogo` already**,
  as cusoon2 PR 1853 (DEV-1680) leaves the merge check, though that
  PR was still open: the clerk reads the check's verdicts, which the
  task's name does not change. Not taken: `kogo/run.sh` until it
  merges, and a second PR after.
- **A cusoon2 Fix brief asks no test run** after merging `renew`:
  the merge check runs none for cusoon2 and Cloud CI tests the pushed
  head before Greg merges (DEV-1504). Not taken: `mise run test-kogo`
  at the merged head, which repeats CI's.
- **`doc/porting.md` keeps the side-by-side run as the gate**, for a
  port to come, and loses cusoon2's tools (`go/gen`, `go/compare`,
  `KOGO_OPS`, `kogo/run.sh`). Not taken: cutting the comparison's
  rules, which `doc/design.md`'s "Ports" still promises.
- **The local Pickup's reasons drop DEV-1684's**: cusoon2 PR 1852 had
  merged, so only DEV-1685's stands beside the four. Not taken: both,
  as the lead's note of 11 Dec 2026 wrote them.

## kogo migrate's table out of kogo schema's file (DEV-1691), 11 Dec 2026

- **The name is `migrate.Table`, and `schema` imports it**: `migrate`
  needs only pgx, as `schema` does, so `schema` still runs on any
  database, migrated by `kogo migrate` or not. Not taken: the constant
  in `schema` for `migrate` to import, which would pull the SQL pass
  into the migrator; a package of its own for one string.
- **No comment stands in its place**: the table is Kogo's, not the
  application's, as Postgres's own are, which have none either; a
  comment would sit in every migrated application's file for a table
  none of its code reads. Not taken: a comment as for a table left out
  for its columns. `doc/commands.md` names it with what is left out.
- **It is left out by its name alone**, wherever the search path finds
  it: the name is `kogo migrate`'s, as `doc/commands.md` says, so an
  application's own table of that name, made by another tool, is left
  out too. One that runs `kogo migrate` could not keep it anyway:
  `migrate` takes it as its record, or fails to read it. Not taken:
  matching its columns as well, which would say `migrate`'s table's
  shape in a second place.

## The DAV example's first version (DEV-1639), 12 Dec 2026

Built in `dav/` of github.com/Cloud-Limo/kogo-examples, the first
application begun in Kogo, to `doc/way.md` and Conduit's layout. What
it chose that neither the way, the spec nor the issue said; each is a
proposal for `doc/way.md`, which changes only on Greg's word:

- **Where it differs from Conduit's layout**: a `run` script beside
  `ci/check`, which migrates the database `DATABASE_URL` names, builds
  the server and runs it with the pages, for the issue's one command;
  the 2008 document in the example's own `doc/`. Not taken: the
  document at the repository's root, which every example would share.
- **One `main` serves and runs commands**: `dav addSecretary --email …
  --password …` runs the list `admin` and exits; with no name it
  serves. Not taken: a second `main` under `cmd/admin`, a binary more
  to build for one command.
- **A secretary is made by a command**, as whoever runs the server is
  trusted (spec 17), and the tests' builder calls that command's fun
  and then `signIn`. Not taken: a seeded secretary, whose password
  hash would sit in a public migration; a sign-up page, which would
  let anyone be the secretary.
- **The page sends every field as the text typed**, the team counts
  and the fee too, and the server reads each, refusing in words what
  does not read. Not taken: an `Int` and a `Long` on the wire, which
  would have the browser decide what "2.0" or "$120" means, a rule
  `doc/way.md` keeps off it.
- **The fee is whole cents in a `bigint`**, as `examples/00_cents.kg`
  holds money, read from "120" or "120.50", up to six figures of
  dollars, and answered as "120.50". Not taken: Postgres's `money`,
  which reads and writes by the server's locale; `numeric`, as Kogo's
  `Decimal` has no arithmetic in v0.
- **A field's length is its `varchar(n)`**, the document's 80 for the
  name and region, and 60, 40 and 20 for an address line, a suburb
  and a telephone, which it gave only as a domain. Not taken: `text`
  with a length `CHECK`, a second way to say what `varchar` says.
- **Address line 2 and the region may be null**, the region until a
  school is given one; every other field is required, and a new
  school's page starts the counts and the fee at 0. Not taken: a
  required region, which a school entered before the regions are
  drawn up cannot have.
- **A name is unique as typed**, neither trimmed nor folded. Not
  taken: a unique index on `lower(btrim(name))`, which the nickname
  change, with its check as the secretary types, is the place for.
- **`ci/check` writes `schema.kg` again and diffs it**, as the way's
  "What holds what" asks, which Conduit's does not yet do, its row
  classes having been written by hand before `kogo schema`.
- **The browser tests are run by hand**, with the server running, and
  make a secretary of their own each run with the server's binary;
  `ci/check`, and so the merge check, runs the Kogo tests alone, as
  Conduit's does. Not taken: a `ci/check` that starts the server and
  the pages.

## Advice for a column no property reads (DEV-1696), 11 Dec 2026

- **A column's advice is an alias**, where `Snake(camel(name))` is
  not the name, as when `_` stands before a digit: `select it as
  address_line1 and add a property addressLine1`, or `select it as
  address_line1, which Row.addressLine1 reads` where the class has
  that property. The property is `camel` of the alias, so `_legal_name`
  is advised `legalName`, which the alias's own error would advise
  next. Not taken: advising the property `addressLine_1`, which does
  read `address_line_1` but names it against the way.
- **A composite type's field is advised a rename**, `rename it to
  address_line1`, in the same words, since a field takes no alias,
  and the error keeps "or select the columns you want" for a type the
  author does not own. Not taken: advising `addressLine_1`, as above;
  spelling out `(business).address_line_1 as address_line1`, a longer
  message for what selecting columns already says.
- **`sql-field-missing` is mended too**, by the lead's Ruling on PR
  349: where the class has `addressLine1` and the type the field
  `address_line_1`, it said to name the property after a field, which
  gives `addressLine1` again; it now says `rename the field
  address_line_1 to address_line1, which B.addressLine1 reads`. Both
  errors come from one check of one statement, and one misleading
  error beside one right one would still mislead. Not taken: an issue
  of its own, a whole run of the pipeline for one message; leaving it.
- **`rename it to` and `rename the field X to`**, not the Review's
  `rename the field address_line1`, which reads as a field already
  named `address_line1`.

## kogo schema says what it left out (DEV-1694), 11 Dec 2026

- **Each left-out table or enum is a JSON line on stderr**, code
  `left-out`, with the file and the line of its comment and the
  comment's words as the message, the form every other line kogo
  writes on stderr has (rule 4). Not taken: plain text, which a
  tool reading kogo's stderr as JSON lines would choke on.
- **The lines are read off the written file's comments**, in
  `cmd/kogo`, so the file and stderr cannot disagree and package
  `schema` keeps its API. Not taken: `schema.Write` giving a list of
  what it left out, a second channel for the same words.

## A column's digits join the word before (DEV-1693), 12 Dec 2026

- **The way names the column, and spec 10.3's rule stays** (Greg, 12
  Dec 2026, ruling 1 of the guide's sitting on DEV-1639):
  `doc/way.md`, Schema, says a column's digits join the word before
  them, as `address_line1` and `last4`, since 10.3 maps `addressLine1`
  to `address_line1`, so only a property against Kotlin's style,
  `addressLine_1`, names `address_line_1`, and `kogo schema` leaves its
  table out. Not taken: teaching 10.3's rule to read `_1` as well,
  which would map `addressLine1` to two columns.

## Nine rules move from the lead's memory (DEV-1699), 12 Dec 2026

- **Sizes in lines go in `AGENTS.md`, rule 2**, which every Kogo
  session reads, an async run included. Not taken: `doc/lead.md`
  alone, since a run's Handoff or a research answer gives sizes too.
  *Superseded 17 Dec 2026 by DEV-1857: the rule is in the pipeline's `steps.md`.*
- **The tests for a rule of the Kogo way go in `doc/way.md`'s
  opening**, where any session that changes it reads them. Not taken:
  `doc/guide.md`, which only a sitting with Greg reads.
- **The permission check's refusal of cleaning amends `doc/lead.md`'s
  chores paragraph**, which said one-off cleaning needs no word of
  Greg's. Not taken: leaving the paragraph, which sends a lead into
  the refusal each time.
- **Reopens** if a session misses one of these rules, or Greg finds
  one does not earn its lines.

## The flip script moves into Kogo (DEV-1636), 12 Dec 2026

- **It stays Python, at `flips/flips.py`**, cusoon2's
  `mise-tasks/kogo-flips` with what was bound to cusoon2 taken out,
  in a directory of its own beside a Go test of it, and is run as
  `python3 <kogo>/flips/flips.py`, `<kogo>` a checkout or the module
  an application requires. Not taken: a mise task of Kogo's, which
  runs only from Kogo's own checkout; a command of `kogo`'s, which
  Greg ruled out on 10 Dec 2026 (the script lives in the repo, not
  the compiler); a rewrite in Go, the budget's "moved and not
  written". Reopens if an application can reach neither a checkout
  nor Python.
- **What cusoon2's fixed is three arguments**: `--src`, the `.kg`
  source; `--base`, `origin/main` unless given, Kogo's own main line;
  and the test command after `--`, run in the copy as given. Not
  taken: a config file, for three values.
- **The script makes no database.** cusoon2's made one from its
  config's roles, migrated it and loaded its fixtures, all of it that
  application's; here the caller makes it once and passes it to the
  test command, so cusoon2's task becomes a script that makes its
  database and calls this one. Not taken: a hook to set up a
  database per flip, a minute's work a flip spent again.
- **`--copy` names the directory copied, the whole repository unless
  given; what lies beside it, or beside a directory above it, is
  linked**, as cusoon2 copied `kogo/` and linked `backend/`, so a
  large repository is not copied whole. The test command runs from
  the copy of the directory the script is run from, which must lie in
  `--copy`, so that the flipped source is the one it reads.
- **A flip is named by its path from the repository's root**, not from
  the source directory as cusoon2's were from `kogo/port`: one form
  whatever `--src` is.
- **The test is an application of its own**, a module in a git
  repository the test makes, with one comparison, which is listed
  with no test on its limit and not once a test stands on it: about
  10 s, most of it building the application in the run's own Go
  cache. Not taken: an example of `examples/`, whose tests need the
  schema and this module's `internal/testdb`, which a copy outside the
  module cannot import.

## Who writes a change's tests is not where defects come from (DEV-1705), 12 Dec 2026

The session that writes a change writes its tests, and another
session of the same kind reads both at the Code review. Whether
defects come from that was asked three times in three weeks, each
time with a run, and each time the answer was no:

- **A test held back from the author** (DEV-1189, 9 Dec 2026). Of 49
  defects that got past their author and their review in cusoon2 and
  Kogo from 17 Nov to 9 Dec, a test written apart, from the issue
  alone, would have caught 3. Most of the rest failed in a way no
  issue named: a time zone, an outside service, a killed connection.
  Research runs that attack merged code found 29 of the 49.
- **cusoon2's tests beside best practice** (DEV-1609, 7 Dec 2026).
  The gap was in what a test checks, not in who writes or reads it:
  64 of the port's 101 comparisons could move by one with every test
  passing. DEV-1610 lists what each of its 20 matters became: a test
  on each limit, what a write leaves, builders, a fixed clock, which
  are `doc/way.md`'s Tests. Counted again on 11 Dec, before the Kotlin
  went, the planted bugs were 46 of 46 caught, from 23 of 46 on 7 Dec.
- **Kogo's tests run without their code** (DEV-1698, 12 Dec 2026). Of
  174 tests in 30 merged PRs, none written to show its change misses
  it; the 30 that pass without their code do so for sound reasons, as
  a test that follows a count of examples. One assertion in 202 PRs
  was loosened without leave (PR 89; mended by DEV-1702). 27 of 30
  Handoffs say the tests were seen to fail first; one, PR 100's, ran
  the old test against the new code.

Greg's rulings:

- **No test held back from the author** (12 Dec 2026). Parked on
  10 Dec until the Kotlin went, since its comparison was the port's
  one held-back check; weighed again with it gone, 46 of 46 caught
  and DEV-1698 in, and closed. Not taken:
  DEV-1189's four forms, a run that writes acceptance tests from the
  issue, a test of the Code review's own, a set kept out of the
  author's brief, and more comparisons like the Kotlin's. The Kotlin's
  comparison, the port's one held-back check, went with DEV-1504; the
  practice of `doc/way.md`'s Tests stands in its place.
- **No second model's Code review, for now** (12 Dec 2026).
- **No standing replay of a PR's tests without its code** (12 Dec
  2026). It would stop about one PR in three for a hand to sort tests
  that pass for sound reasons.
- **What came of it is the practice, written down**: `doc/way.md`'s
  Tests, and rule 6's "with its fix taken out", which PR 100 got
  wrong. Kept here, with the pipeline's other reasons, so that a
  session asking the question finds the answer. Not taken: cusoon2's
  `doc/plans/linear-workflow.md`, which only cusoon2's sessions read.
  *Superseded in part 17 Dec 2026 by DEV-1857: the sentence is in the pipeline's `steps.md`.*
- **Reopens** on evidence of a new kind, not on the question asked
  again: a defect that reached a main line because its tests and its
  review shared one misreading of the issue; a test written to show
  its change that passes with the change taken out; or a loosened
  assertion that let a defect through.

## TestHandler holds each panic to its message and trace (DEV-1702), 12 Dec 2026

- **The panics are a list, matched in the order they are logged,
  with a count of them.** The requests that panic run one after
  another and each is logged before its `ServeHTTP` returns, so the
  order is fixed; a list catches a panic missing, added or logged
  twice. Not taken: a set, which misses a duplicate. Reopens if
  requests that panic come to run concurrently.
- **Postgres's read-only refusals are held to its whole English
  text**, `ERROR: cannot execute X in a read-only transaction
  (SQLSTATE 25006)`, as the brief asks of each panic. Not taken:
  reading the verb out of a substring, the old test's way, which also
  needed English. Reopens if a test's Postgres runs with a
  non-English `lc_messages`, which only a superuser can set.
- **The check's refusal must hold `rpc.ours(` in its trace, not
  `rpc.insert(`.** `insert` is on the traces of `add` and `signIn`
  too; `ours` is the check itself. Not taken: `rpc.insert(`.
- **A trace is matched by the function it holds, not the frame that
  raised the panic**, as `rpc.add(` was: a panic raised one call
  deeper still passes. Not taken: parsing `debug.Stack` for the
  raising frame, lines the budget had not got. Reopens if a panic
  moved into a callee is ever let through wrongly.

## kogo schema writes a domain as a typealias (DEV-1707), 12 Dec 2026

- **A domain over an enum is an alias of the enum the file writes**,
  `typealias Fit = Size`, and is left out with a comment when the
  file leaves the enum out. Its base maps to that enum (spec.md 10.4)
  like any other base, so the one rule covers it. Not taken: writing
  its columns with the enum and no alias, which drops the domain's
  name as the issue's `Long` did.
- **A domain over an array is left out too**, though `List<String>`
  has a Kogo type, as the issue's Scope said; so is one over a
  composite type or a type of no Kogo type, and one whose alias would
  take a name a property writes, as an enum is. Their columns keep
  their base's type. Reopens when an application wants a list's
  domain named.
- **A written alias has no comment.** A written data class has none
  either: its name is the table's in PascalCase, which reads back to
  the raw name, and only one left out gets a comment, which names it
  raw. Not taken: a comment above each alias with the domain's raw
  name, one line each that no table has.
- **A column is matched to its domain by the domain's oid**, read
  from `pg_attribute`, since Postgres describes a column of a domain
  by its base type and sqlpass cannot tell one. A column of a domain
  off the search path, which the file has no alias for, keeps its
  base's type.
- **A domain named as a table is refused, exit 2, code `schema`**,
  with both schema-qualified names. Postgres refuses the two in one
  schema, so the clash is across two schemas on the search path; a
  domain and an enum of one name cannot both be visible, but the
  check covers them alike. Not taken: leaving one out with a comment,
  as an enum whose name a property writes is, since either choice
  would silently drop a type an author named.
- **`kogo check`'s duplicate declaration names the first one's file
  and line**, `package t already declares Cents at schema.kg:7`, so a
  hand-written alias beside the written one is found from either.
- **The header says "tables, enums and domains"**, so every written
  file changes on its first line once written again.

## The DAV build's open choices, ruled (DEV-1712), 12 Dec 2026

Greg's rulings 4 to 8 of the guide's second sitting on DEV-1639, 12
Dec 2026. They settle the DAV build's Decided 1, 2, 8 and 9, which
the entry "The DAV example's first version (DEV-1639)" above gives as
proposals (the handoff's numbers: its first three bullets and its
last two): those four are now ruled, and its other lines stand as
that sitting's rulings 1 to 3 left them. Ruling 3's sentences for the
way are DEV-1709's and are not written here.

- **One binary serves and runs commands** (ruling 4, the build's
  Decided 1): with no command it serves, and it runs a command of
  `admin` by name, as cusoon2's does, though cusoon2 needs the word
  `web` to serve. `run` is the DAV issue's one command and Conduit
  gets no `run`; the 2008 document stays in `dav/doc/`. Not taken: a
  second `main` in `cmd/admin`.
- **With no sign-up, people are made by a command** (ruling 5, the
  build's Decided 2 and Gotcha 4), and a test's builder calls that
  command's fun; no person or password hash goes in a migration.
  `doc/way.md`, Tests, rule 7 says so. Not taken: a seeded person,
  which ships a known password with every migrated database; a
  sign-up page.
- **A password given as a flag stays** (ruling 6, the build's Gotcha
  3): shell history and `ps` show it only to the trusted operator on
  that machine, and cusoon2 has no command that takes a secret. A
  command property read from stdin or a prompt (spec 17) is parked as
  DEV-1715. Not taken: building that now, for one example.
- **Conduit catches up with `kogo schema`** (ruling 7, Conduit's half
  of the build's Decided 8): its Kogo pin moves to `main`, `kogo
  schema` writes its `schema.kg`, and `ci/check` writes it again and
  diffs it, as DAV's does. Not taken: leaving Conduit's row classes
  hand-written. The work is DEV-1713's, in
  kogo-examples.
- **CI runs every browser test the application has** (ruling 8, the
  build's Decided 9), but one that needs an outside service's real
  answer, as a card charged in its sandbox, which runs by a task of
  its own whose first lines say why. `doc/way.md`, Front end, says
  so, after the lean on how many to write. cusoon2's CI runs 25 of
  its 27 Playwright files: one needs Stripe's sandbox and one is a
  diagnostic that asserts nothing. Not taken: browser tests run by
  hand, with the server started apart, as the DAV build had them.

## A refusal names its box, and a box is told when it is left (DEV-1709), 12 Dec 2026

Greg's ruling of 12 Dec 2026 on DEV-1695's proposal, taken in full
after he walked a trial of it through on seven kinds of box in
cusoon2 (DEV-1697): each typed box crosses the wire as text, is read
on the server by one fun per kind, and is told wrong under the box.

- **The way's told-as-you-go reopens, narrower, what DEV-1652 did not
  take**, "a check call for each form as the user goes": the page
  asks the box's reader, the fun the save reads it with, when a box
  is left, and for every box of a form when a Save that does not
  itself reach the server is pressed. It is one operation for every
  form and one call when a box is left, not a call at each change,
  and it needs no logic for which boxes were touched, since a box
  says nothing until it is left. The rule stays written once, on the server.
- **An operation may refuse with `kogo.rpc.Refused(words, field)`**,
  in the place of words, and the wire's `refused` object gains
  `field`, the key or `null`, always present. Not taken: leaving the
  key out when it names none, `field?: string`, a second form every
  page would test for; a list of refusals, one per box, which the
  save's `either` cannot gather, as it stops at its first, and which
  matters less once each box is told when it is left.
- **Only an operation names a box: ungated, or gated work.** A gate
  and a check refuse in words. A gate decides who may call and on
  what, not what a box holds, and a check is a 403. Reopens with a
  gate that reads its input and must refuse one box of it.
- **`field` is the author's text, not checked against the input's
  type.** The page matches it against the box's own key; a test of
  the refusal holds it. Not taken: `kogo check` reading a literal
  `field` against the input's type, which a key built with an index,
  `"extraCharges[$i].amount"`, defeats. Reopens if a misnamed field
  ships past its test.
  *Narrowed by DEV-1741 below: a test's call checks the key.*
- **`Called.Refused` gains `field`, which defaults to null**, so a
  test that wrote `Called.Refused("words")` still holds the refusal
  to naming no box. Not taken: no default, which changes every such
  test for nothing.
- **In Go, `rpc.Refused` is the prelude's data class, and `Call`'s
  error is it**, with `Error()` its words, in the place of a string
  type of the same name. Nothing in cusoon2's Go names it (read at
  `renew` on 12 Dec 2026).

## String.toDoubleOrNull is Kotlin's, read by Java's grammar (DEV-1721), 12 Dec 2026

- **The name is Kotlin's `toDoubleOrNull`, with Kotlin's (JVM)
  meaning** (the lead, 12 Dec 2026; `doc/design.md`, principle 3,
  point 4). Reopens if Kogo ever names a prelude function apart from
  Kotlin's standard library.
- **The text is screened by Java's `Double.valueOf` grammar, written
  as one regexp, and only then given to Go's `strconv.ParseFloat`**,
  which gives the same nearest double; its range error is dropped, as
  Java gives Infinity and 0 there too. Kotlin's own JVM code screens
  with a regexp of the same grammar. Not taken: `ParseFloat` alone
  with its extras (`inf`, `infinity` in any case, `_` between digits)
  refused by hand and Java's (the suffix, the whitespace) added by
  hand, which is more cases to get wrong for no fewer lines. Every
  corner the brief names matched Kotlin 2.4.21 when run, so nothing
  enters spec.md 12. Reopens with a text on which Kotlin and Kogo are
  seen to differ.

## The emitted Go is read (DEV-1728), 12 Dec 2026

- **Principle 5 says the emitted Go is read, reversing "Nobody reads
  the emitted Go"**: of two ways to emit the same behaviour, take the
  one a reader follows, though it costs emitter lines or a re-emit of
  the port. Greg, 27 Nov 2026, on DEV-1284 (SQL emitted as Go raw
  strings): "readability, even in generated code, matters more to me
  than almost anything else"; his yes to the reword, 12 Dec 2026. It
  chooses between two emits of the same behaviour that the same checks
  hold; it does not outrank principle 1. "The emitter" in
  `doc/design.md` follows it: the emit a reader follows wins over a
  simpler emitter, where it said the simpler emitter wins. Not taken:
  leaving the principle as it was, with the preference in the lead's
  memory, which no Pickup and no Code review reads. Reopens if an
  emit that reads better would cost a check or a program's speed.

## The nickname's choices are the DAV example's (DEV-1725), 12 Dec 2026

Greg's rulings 1 and 3 of the guide's sitting on DEV-1714, 12 Dec
2026. The Decided 1 to 9 of the nickname's Handoff
(Cloud-Limo/kogo-examples PR 5, merged at `a214190`) stand as
built. They are the DAV example's choices, not the way's.

1. **A reader that reads a row**: `readNickname` takes the `Tx` and
   the school's id, null for a new one, gated by `signedIn`. Not
   taken: one `readField(kind, text)` over an enum of kinds, which
   pays off only at a second box told on leaving.
2. **The unique check before both writes is the reader's
   `tx.exists`**; the insert keeps `on conflict (name)` for the name
   alone. Not taken: a bare `on conflict do nothing`, which cannot say
   which key clashed.
3. **Every refusal of a save names its box**, keys `school.<key>`
   with the page removing the prefix. Not taken: naming the nickname
   alone; flattening `ChangedSchool`.
4. **Every text field is kept trimmed** but the postcode, which still
   refuses " 3101". Not taken: trimming the nickname alone; no trim.
5. **A nickname is unique as typed**; the find ignores case. Not
   taken: a unique index on `lower(nickname)`.
6. **The migration is `not null` with an empty mapping**, and fails
   on a table that holds a school. Not taken: a nullable column, a
   page to fill it, then `not null`; a nickname made from the name.
7. **The find is a list of links under a find box**, asked at each
   keystroke by prefix in any case, with no limit. Not taken: a
   `<datalist>`; a limit.
8. **The server sorts the list** by an enum `SchoolOrder`, the
   choice held in the page's state. Not taken: sorting in the
   browser, by JavaScript's rules rather than Postgres's collation.
9. **Typing clears a box's words**, as cusoon2's `TypedField`. The
   Handoff names nothing not taken.

Ruling 3 is the sentence that ends `doc/way.md`'s bullet on a
column's check before the write. Why it holds: an operation's
transaction, at either level, is run again once on a unique
violation (15.3; `db.tx` too, 10.7), so the second of two saves at
once meets the reader's `tx.exists` on its rerun and is refused in
words. The example's gate takes a `SerializableTx`
(`dav/server/session.kg:31`). Reopens with a unique box told on
leaving whose reader checks in another transaction than the save
writes in, or a Kogo that no longer reruns on a unique violation.

## LocalTime's parts, the parses and the weekday adjusters are java.time's (DEV-1731), 12 Dec 2026

- **Each name is `java.time`'s, with its meaning there**: `LocalTime`'s
  `hour`, `minute` and `of`, the two `parse`s, `LocalDate`'s
  `minusYears`, `withDayOfMonth` and `with`, and `TemporalAdjusters`'
  `next` and `previous` (the lead, 12 Dec 2026; `doc/design.md`,
  principle 3, point 4). Reopens if Kogo ever names a prelude function
  apart from Kotlin's and `java.time`.
- **`parse` reads with the wire's readers and panics with the start
  of `java.time`'s message**, `Text '…' could not be parsed`. Not
  taken: the rest of it, an index where the form breaks or the field
  out of range, which is a reader of `java.time`'s own for a panic's
  words. A year outside four digits panics where `java.time` reads it,
  listed in spec.md 12. Reopens with a program that parses such a year
  or reads the panic's reason.
- **A `TemporalAdjuster` is compared and written as Kotlin's is not:**
  `==` on one is an error where check sees it and panics where it does
  not, and its text panics, as a `MatchResult`'s (spec.md 3). Kotlin
  makes a new lambda at each `next(SUNDAY)`, so two are never equal
  and its text is a class and an identity. Its Go is a struct of the
  day and the direction with unexported fields, which rt takes for a
  handle. Not taken: by value, which Kotlin's identity contradicts.
- **The refusal's code is `function-equality`**, since a `java.time`
  adjuster is a functional interface, and the row in spec.md 14 names
  it. Not taken: `handle-equality`, since an adjuster is no handle of
  the environment's, or a code of its own, a code and a row for one
  type. Reopens with a second prelude type that is a function in Kotlin.

## The origin example checks the request's own host (DEV-1738), 12 Dec 2026

- **`isSecure` is the example's, reading `X-Forwarded-Proto`**, as
  cusoon2's `app.kg` writes it: `request.header` already reads it.
  Not taken: a name in `kogo.rpc`, which the brief kept out. Reopens
  with a second application that writes it.
- **The own origin is made only when there is a `Host`**, with
  `?.let`: Kogo refuses `"https://" + request.header("Host")`, a
  `String?` added to a `String`, where Kotlin writes `"https://null"`.
  A request with no Host then matches no own origin: Go gives `""`
  for it, and the prelude answers that null (DEV-1740), so the
  example's driver refuses such a request whose Origin is `https://`.
  Not taken: `?: ""`, whose `"https://"` an Origin could equal.
- **`sameSite` no longer takes the `Tx`**, since it reads no table;
  `fromOurPage` keeps it, for `tokenMatches` and the check's shape.
- **The `shop` table stays in the test schema**, since `kogo.test`'s
  own tests write to it. The driver puts another shop's domain in it,
  so that "another shop's page" fails against the old check's table
  read, as "a host that only begins with ours" fails with
  `startsWith`. Not taken: another site's Origin that begins with
  ours, which tests the first case twice.

## A test's call checks the key a refusal names (DEV-1741), 12 Dec 2026

Greg's yes of 12 Dec 2026 to DEV-1724's proposal, after a misnamed
key in cusoon2 (PR 1878) passed the test written beside it.

- **DEV-1709's "`field` is the author's text, not checked against the
  input's type" narrows**: when a test's call is refused with a key,
  `CallRow` checks the key against the input, as sent, and a key that
  is no path of it fails the test. It stays the author's text and no
  form fills it; the server, the wire and `kogo check` are as they
  were. Not taken: checking in the server, which costs every refusal a
  walk of the input for no one to read.
- **A list that is not there, being null, lets any index pass**, and
  so does a null data class on the way, whose type is still walked: a
  test cannot hold a key to a list it did not send. Not taken: failing
  such a key, which a refusal about a missing list would trip on.
- **The path offered is of the key's last name, with `[n]` for each
  index**, offered where exactly one property of that name is
  reachable, a data class within itself walked once; for a fault at
  an index too, since one message says what to change. Not taken:
  `[$i]`, Kotlin's template, which is no key; `[0]`, which reads as
  the one meant.
- **A failing key panics in `CallRow`, as any answer but 200 or the
  check's 403 does**, so it fails the test at its call, before an
  assertion. Not taken: a field on `Called`, which a test would have
  to read.

Reopens if a key that is a path of the right input names the wrong
box past a test, or with a null key that should name one.

## A test file's environment has its chain (DEV-1745), 12 Dec 2026

- **`chains()` reaches every environment in `info.Envs`**, which the
  checker fills only for a test file that holds tests, and `kogo
  emit` leaves test files out: so no program's emitted Go moves, and
  `kogo test` gives a test-only environment, and each data class it
  reaches, its `Env_()` chain. Not taken: a flag on the emitter for
  `kogo test`, which says again what `info.Envs` says.
- **The test is `cmd/kogo`'s, by its test mains**: `standinmain.go`
  builds `CourierEnv` and `FarEnv`, both a test file's alone, by their
  chains, and does not build without the change. Not taken: a case
  in `emit`'s own tests, whose helper names each file `tN.kg`, never
  a test file.

Reopens if a test file's environment is ever built by Go other than
a test main.

## randomDigits beside randomString (DEV-1750), 12 Dec 2026

- **A byte of 250 or more is drawn again**, as `randomString` draws
  again past 248, so each digit is 25 of 250 bytes; a byte modulo 10
  would make 0 to 5 a twenty-fifth likelier than 6 to 9. Not taken:
  Go's `rand.Int(rand.Reader, 10)`, even too but a big integer a
  digit, as `randomString` declined it.
- **No stand-in and no maker for it**, as `randomString` has none: a
  test learns a code from the letter that carried it, as it learns a
  token from the cookie. Not taken: a `kogo.MakeIdsWith`-like hook to
  fix the digits, which no test needs yet and which `randomString`'s
  own entry above leaves to a test that needs a fixed token.
- **Its panic names it**, "randomDigits's length <n> is negative",
  not `randomString`'s message, so a stack trace's line says which.
- **A code may wait in an outbox** (Ruling on PR #373): it may go in
  the letter sent to the person it is for, and that letter may be
  stored until sent, since DEV-1539 sends it through `enqueueMail`;
  the row a login checks keeps `sha256(code)`. Not taken: keeping
  `randomString`'s rule, which would send the code outside the outbox
  and lose "sent if and only if the caller commits".

Reopens with `randomString`'s entry: a program that needs another
alphabet, random numbers or bytes, or a test that needs fixed digits.

## Text by character, and fromCodePoint (DEV-1747), 12 Dec 2026

- **A letter is `unicodeLetter(code: Int): Boolean` in `kogo.text`,
  Go's `unicode.IsLetter`, and not Kotlin's `Char.isLetter`** (Greg,
  13 Dec 2026, the Ruling on the Review's question 1). Go 1.27's
  `unicode` is Unicode 17.0 and the pinned JVM's (temurin 21) 15.0;
  over all 65536 UTF-16 units `isLetter` differs on sixteen letters
  added since, as U+A7CB. `doc/design.md` 3.4 keeps a known name for a
  rule the same on every JDK, and a letter table is not one. It takes
  a code point, as `fromCodePoint` does, so a lexer accepts a letter
  past U+FFFF as Kogo's Go lexer does; a `Char` is passed as `c.code`.
  Not taken: (a) Java 21's table frozen under Kotlin's name, the
  sixteen taken out of Go's, which every Go bump re-derives; (c) Go's
  table under Kotlin's name, a different answer from Kotlin's.
- **`isDigit`, `isWhitespace` and `digitToInt` stay Kotlin's**: each
  agrees with Java 21 on every UTF-16 unit, and `TestCharTables` pins
  Go's Unicode version so that a bump compares all three again.
- **`fromCodePoint` is null for a half of a pair**, where Java's
  `Character.toString(codePoint)` writes the half and throws only
  below zero and past 0x10FFFF: a `String` holds no half (spec.md 3).
  Kotlin's common library has no such function, and its JVM
  `String(codePoints, offset, length)` takes an `IntArray`, which Kogo
  lacks. Not taken: U+FFFD, which hides a bad escape.
- **`indexOf` takes `startIndex` with its default, as one overload per
  needle**, `Char` first; neither takes `ignoreCase`, which the lexer
  does not need. Not taken: overloads without `startIndex`, which the
  default makes needless.

Reopens when the JVM or Go is moved to another Unicode.

## kogo.table: Table, Pile and Cell, and the word change (DEV-1746), 12 Dec 2026

Reversed by "The self-host and the tables are cut" (DEV-1841), 16 Dec 2026, below.

Greg's calls of 13 Dec 2026, on DEV-1669, copied as the lead wrote them:

- **The word for a write to a table is `change`, and it does not
  spread.** It is written in the prelude's binding file alone, on a
  binding that writes a table (`put`, `add`); a fun that calls one
  carries no word, since the table's type in its signature, or a type
  that holds one, is the mark. Nearly every fun of a checker records a
  fact, and a spreading word would sit on all of them. In a block
  handed a `Tx`, a table from outside the block may be read and not
  handed to anything else, as a value or inside one: the block may run
  again, as for `var-in-tx`. Not taken: `action`, which spreads and
  takes no `Tx`; `mutating`; a viral `change fun`.
- **No marker for files that use tables; a table is refused in a
  top-level `val` and in an environment.** The author is an agent,
  whom a line does not slow; the reader has the import and the type in
  each signature. Greg's reason for the rule: "specifically because of
  'Go ends the process on that'": a table that outlives one request is
  one Go map written by two requests at once. Not taken: the marker
  `Tables` on every binding of `kogo.table`.
- **A one-slot `Cell<T>` joins them**, `cell(value)`, `get()` and
  `set(value)`, under the same rules. "It's the perfect design for
  this: you cannot hide that you are using it!" Not taken: no `Cell`,
  the parser's place threaded through each answer or kept in a one-key
  table.

The Pickup's own:

- **The error codes are `change-word`, `table-in-tx`, `table-kept`
  and `table-key`**; `==`, text and extensions reuse
  `handle-equality`, `handle-text` and `extension-handle`, by adding
  the three to the checker's list of handles. Not taken: codes of
  their own for those three, which say what the existing ones say.
- **A number as a key is an `Int` or a `Long`.** A `Double`'s NaN is
  never found in a Go map, where Kotlin's boxed equals finds it, and
  `-0.0` and `0.0` are one key in Go and two in Kotlin. A `Decimal`
  would agree with Kotlin (its Go is its text, and `BigDecimal.equals`
  also tells `1.0` from `1.00`), but no caller needs one: DEV-1669
  keys by the parser's `Int`s. The Ruling on the Review confirmed
  this. Not taken: every number, which the sketch's "a number" could
  mean.
- **`table-in-tx` asks for a binding of `kogo.table` not marked
  `change`**, with the handle, or a property read on the way to it, as
  its receiver, and whose answer holds no handle or is read so in turn;
  a property of what holds one that holds none is read freely. A fun
  of the program's own on a `Table`, or any other binding (`first`,
  `forEach`, a `Map`'s `[]`) on a value that holds one, is refused
  there, since it may write or hand the handle on; so is a call on an
  unwritten `this` that holds one, but for such a read. Not taken:
  following calls, which the call ruled out.
- **A local `fun` or a lambda made outside the block that writes a
  handle, called in it, is not refused**, as `var-in-tx` does not
  refuse one that assigns a `var` (10.7). The Ruling on the Review
  left the gap to both rules at once, which is Greg's choice. Not
  taken: refusing such a call for handles alone.
- **`table-key` checks the type of every call**, and a Table in its
  type arguments, so a generic fun that makes a `Table<K, V>` is
  checked where it is called with a key. Not taken: checking
  `table()` alone, which let a data class key through to a Go panic.
- **`table-kept` is checked on every environment**: an api list's,
  a commands list's, a work list's and a test file's; a queue's is
  its work list's alert's, so it is not checked again.
  Not taken: the server's alone, since a worker's runner and a test
  main run requests at once too.
- **A `Cell` of a handle is allowed**, and is a value that holds one:
  every rule above follows it in. Not taken: refusing it, which no
  call asked for.
- **The Go keeps keys as `any`**, since a Kogo type parameter is `any`
  in Go and a Go map's key must be comparable; the checker lets in
  only keys Go hashes. Each handle holds a pointer, so a copy is the
  one handle. A `Table` keeps its keys in the order first put, as
  Kotlin's `mutableMapOf`, so `toMap()` is ordered as `Map` is.

Reopens if the lexer and parser of DEV-1669 need a key of another
type, or find a read in a `Tx` block refused that is safe.

## A local fun a Tx block calls is held to its rules (DEV-1754), 12 Dec 2026

Reversed for the tables by "The self-host and the tables are cut" (DEV-1841), 16 Dec 2026, below; its `var-in-tx` half stands.

`var-in-tx` and `table-in-tx` read only the block's text, so a local
fun or a kept lambda the block called could assign a `var` or write a
table from outside it. The checker now reads, at each call in the
block, the body of a local fun, or of a lambda written as a `val`'s
value outside the block, and of each such one that body calls. This
reverses the "Not held" of DEV-1404's entry (an outer `var` assigned
in a transaction block) and of DEV-1746's (a local `fun` that writes
a handle), both of which left such a call unrefused.

- **The two codes are reused**, the error at the call naming the fun,
  the chain of calls and the `var` or table. Not taken: a code of its
  own, since the fix is the one the rule already says.
- **A local fun made in the block is read too**: its body is checked
  outside the block's rules today, as one made outside it is. Not
  taken: reading only funs made outside the block, as the issue's
  words have it, which would leave the same hole one line lower.
- **A fun's body is read whole but for a local fun nested in it**: a
  lambda in it is read whether or not it runs, as one in the block
  is; a nested local fun is read only where the body calls it, as
  the block's own local funs are checked apart from its rules. Not
  taken: reading the nested fun too, which refuses at the call what
  written inline passes (Review item 1).
- **A kept lambda is a `val` whose value is a lambda written there**.
  A `val` given a function by a call, like a parameter, is not seen
  into. Not taken: following a function through calls, which wants
  an effect system the issue rules out.
- **Two holes stay open and named in spec 10.7 and 7.2**: a function
  handed in as a parameter, and a kept lambda the block hands to a
  fun or a binding (`forEach(count)`). Not taken: refusing the
  second, about 5 code / 1 test; Greg's Ruling of 13 Dec 2026 keeps
  it open, to be filed if a port meets one.

Reopens if a port needs to count a block's reruns, as a test of
cusoon2's does, and the parameter's hole is not the way it should.

## Utf8, a text read by byte offset (DEV-1758), 13 Dec 2026

Greg's three calls on DEV-1749, 13 Dec 2026, copied here:

- **A text type of Kogo's own that wraps the Go string and is read by
  byte; the cache of PR 375 is not taken.** His reason: Kogo agrees
  with Kotlin for an author's ease, not to cover every corner of
  speed. The lead's: DEV-1669's measure is then of Kogo's emitted Go,
  not of a cache's hit test at each character, and `syntax/lex.go`
  already reads by byte offset and decodes a code point at one. What
  it leaves: `text[i]` on a long `String` costs what it did, 0.39 s
  over 10 KB and 10 s over 50 KB in a loop, never a wrong answer;
  spec.md 3 says so and names the type. Not taken: the cache with
  `unsafe.StringData`, the cache storing again at each hit, the cache
  as PR 375 had it.
- **The type is `Utf8`, in `kogo.text`, made by the plain function
  `utf8(text)`.** In a signature it tells the reader that every offset
  near it counts bytes; no Kotlin, `java.time` or Arrow type has the
  name. Its count is `size`, as `ByteArray`'s, and `length` stays a
  `String`'s UTF-16 units. `utf8(text)` is a plain function because a
  member of a type with Kotlin's name is always Kotlin's (principle 3,
  point 6). Not taken: `Bytes`, `ByteString` (Okio's, another
  meaning), `Utf8String` and `Utf8Text` (they invite `String`'s
  members), `Source`, `Text`.
- **`src[off]` answers an `Int`, the byte.** `src[off].isLetter()`,
  the likeliest mistake, is then refused by `kogo check`, where a
  `Char` would compile and call é no letter (principle 1); so is
  `src[off] == '/'` (`type-mismatch`), today, with no new rule. Its
  price is `.code` at each compare with a character, which Go folds
  to a constant. Not taken: a `Char` with U+FFFD for a byte of a
  longer character; `Char?`, a pointer at every read.

The Pickup's own:

- **Two names past the brief's, for the lexer's two reads it lacked.**
  `src.codePointSize(off)`, the bytes of the character at `off`, is
  the `size` of `c, size := utf8.DecodeRuneInString(l.text[l.off:])`
  (lex.go 119, 155, 236, 387), so `off += src.codePointSize(off)`
  stands where `l.off += size` does, and `src.slice(at, at +
  src.codePointSize(at))` where `l.text[at : at+size]` does.
  `src.indexOf(text, off)`, a byte offset or -1, is `strings.IndexByte
  (rest, '\n')` at lex.go 177, the end of a line comment (a block
  comment nests, and lex.go 182-192 steps through it with
  `HasPrefix`, which is `startsWith`); Kotlin's own name and order, `indexOf(string, startIndex)`. Not taken: an offset
  past the character, `src.next(off)`, which reads well alone but not
  beside `slice`; a function of the code point, `utf8Size(c)`, which
  takes a value the reader must check came from `codePointAt`; a
  `Char` needle for `indexOf`, which a byte search needs no more than
  a one-byte `String`.
- **An offset between bytes is 0 to `size`, a byte's 0 to `size` -
  1.** `startsWith`, `indexOf` and `slice` take the end, as a Go
  slice does; `src[off]`, `codePointAt` and `codePointSize` do not.
  Past either, the panic is a `String`'s: `Index 3 out of bounds for
  length 3`, and for `slice` `Range [0, 5) out of bounds for length
  4`. Where Kotlin's `startsWith(prefix, startIndex)` is false and its
  `indexOf` clamps, these panic, as the brief's rule has it.
- **`startsWith` and `indexOf` take an offset inside a character**,
  where `slice`, `codePointAt` and `codePointSize` panic: UTF-8 never
  matches a whole character from inside another, so their answer is
  never a half. Not taken: a panic there too, a check at each call
  that guards nothing.
- **The measure agrees with the panic over U+FFFD.** The Go is `type
  Utf8 string`, and `src[off]` a function Go inlines: one compare of
  the offset and Go's own index, its panic in the branch itself, so
  that Go keeps the branch off the loop's straight path (with the
  panic in a called function the loop ran at 2.0 times Go's). 500 KB
  read by `src[off]` and compared with `'/'.code` runs in about 1.2
  times Go's own loop, ASCII or not; the panic's check sits on `codePointAt`, not on `src[off]`.
  `==` and text are the `String`'s, by `rt`'s reflection, with no
  binding of their own.
- **No benchmark stays in the tests**: one of emitted Go needs a
  module and a build of its own, well over a second, and one of the
  prelude's Go alone would not measure the emitter. `TestUtf8` in
  `emit` reads each binding through emitted Go instead.

Reopens if the lexer of DEV-1669, written on it, wants a name these
do not give, or its measure finds `src[off]` far from Go's index.

## The lexer and parser in Kogo, beside the Go's (DEV-1669), 13 Dec 2026

Reversed by "The self-host and the tables are cut" (DEV-1841), 16 Dec 2026, below.

`selfhost/syntax` is `syntax/lex.go`, `parse.go` and `tree.go`
translated into Kogo, fun for fun in their order, with a printer of
its own for the tree. It is right when it prints what the Go prints,
tree or error, for every input, and its tree holds the same places,
which neither printer writes: every `Pos` in it, the file's head and
line count, and each sql literal's call and text's offset, in order.
`mise run selfhost` emits it into
`selfhost/out` and runs `selfhost/out/compare`, which feeds both every
`.kg` of this repository and of `$KOGO_SELFHOST_SRC`, every string
literal of the Go parser's tests (as a file, after a package line and
as a fun's body), and every file cut short at each 100th character,
and times both on the Kogo of `$KOGO_SELFHOST_SRC`. The Go compiler
stays the compiler.

- **A fault is an `Either<Error, T>`, bound where the Go called the
  fun.** The Go panics and recovers in `Parse` and in `try`; Kogo has
  no recover, so each fun that can fail answers an `Either` and its
  `raise(fail(...))` stands where the Go's `fail(...)` did. `try` is
  `tried`, which answers what its block gives or null and sets the
  place back on a failure, by `fold`. Not taken: a binding that
  recovers a Go panic, which would hide each place that can fail.
- **`nested`, `list` and `entries` are written out at each caller.**
  Each takes a block that can fail, and such a block is handed to no
  fun of a program (spec.md 9). `nest` sets the meaning of a line end
  and answers the one before, which the caller sets back, as the Go's
  does when its block returns; `entryEnd` is the check `entries` makes
  between two entries. Not taken: blocks answering an `Either` of
  their own, `nested(true) { either<Error, T> { ... } }.bind()`, which
  a probe passed but which writes the types at every call and is
  longer than the loop.
- **What the Go sets through a pointer, the Kogo answers.** `number`,
  `char`, `str` and `sql` answer the `Token` they were handed, with
  its fields set by `copy`; `classDecl` answers the `ClassDecl`;
  `file` builds the `File` from piles at its end, and `environment`
  is handed the file's environment so far and its count of
  declarations. `escape` answers its text, where the Go writes it to
  a builder. The parser's place is three `Cell`s and the file's sql
  literals a fourth, which `tried` sets back as the Go's `try` cuts
  the slice; `sql` inserts its literal where the list stood before its
  `${}` were read, as the Go appends it first.
- **Names.** Go's unexported types take Kotlin's capital (`Token`,
  `Source`, `Lexer`, `Parser`, `Kind`), and `part` is `LitPart`, since
  Go's `Part` is the tree's already. A field whose name is a word of
  Kotlin's is renamed: `Package` `pkg`, `As` `alias`, `Else`
  `otherwise`, `Fun` `fn`, `Val` `isVal`, `Var` `isVar`, and
  `Override`, `Const` and `External` take `is` too, beside them. `when`
  is `whenExpr` and `try` `tried`. Go's `Stmt`, `Decl`, `Expr` and
  `Type` are sealed interfaces, which Kogo does not let extend one
  another, so an `Expr` read as a statement is `asStmt(x)`.
- **Other declarations that differ from the Go's**, each for a cause
  of Kogo's:
  - `Lexer.pos` stands for the Go's `pos` promoted through the
    lexer's embedded `*source`: Kogo embeds no type, so the `Lexer`
    holds its `Source` and hands the call on.
  - `utf8Size` is Go's `len` of a string, its count of bytes: a
    Kotlin `String`'s `length` counts UTF-16 units.
  - `Source.pos` writes `sort.Search` and `utf8.RuneCountInString`
    out as loops: the prelude has no binary search, and no count of
    the code points between two offsets of a `Utf8` (the Handoff's
    speed fix 2, a name for Greg to allow). *The count's loop
    superseded 14 Dec 2026 by "Utf8.codePointCount, and Source.pos by
    it" (DEV-1787) below.*
  - `unit` is `Lexer.unit(at)`, read at an offset of the lexer's
    `Utf8`, where the Go's takes the rest of the text as a string: a
    `Utf8`'s `slice` answers a `String`, which is not read by byte.
  - `Error.Error` is `Error.text`: the Go's name is what satisfies
    Go's `error` interface, which a Kogo type cannot, so it is named
    for what it answers.
  - tree.go's `Import.Local`, `Test.Text`, `File.IsTest` and
    `SQL.Typed` are left out: the parser calls none of them, and the
    checker that does is not ported.
- **What the translation adds:** `hasPrefix`, the Go's `HasPrefix` of
  `text[off:end]`, since the `Utf8`'s `startsWith` looks past a
  `${}`'s end; `isDigit`, Go's `unicode.IsDigit` from `Char.isDigit`,
  which is false past U+FFFF where Go's is true for a few digits;
  `quote`, Go's `strconv.Quote`, whose test of a printable character
  is written for the characters a source holds; `unit` reads its four
  hex digits by hand, and `escapes` is a map. Kogo writes no hex, so
  code points are decimal with their U+ beside them. No name joined
  the prelude: what DEV-1747 and DEV-1758 added was enough.
- **The printer is written out.** The Go's, by reflection, moved from
  the parser's tests to `syntax/show.go` as `Show` and `Tree`, which
  `TestExamples` and the harness both use; the Kogo's prints each type
  by hand, its fields in the Go struct's order.
- **The harness reaches the program's funs from inside `<out>`.** An
  application's Go names only the facade (spec/13-bindings.md 13.2);
  this is a test of the program, not an application, and Kogo reads
  no files, so it calls `ParseTree` and `Parse` under `<out>/internal`
  from `<out>/compare`. Not taken: a commands list, which would need
  files as a package of Kogo's own.
- **The comparison is not in `go test ./...`.** It emits and builds a
  program and runs for over a minute, and it would make every change
  to the Go parser a change to two: the build tag `selfhost` keeps it
  out until Greg says otherwise.

The measure, the least of 20 runs over the 151 files of cusoon2's
`kogo/` at a7884579 (29,675 lines, 1.47 MB), on this VM: the Go parser
about 98 ms, the Kogo one about 480 ms, 4.9 times. Where the Kogo
spends it, by pprof: `List.contains`, which compares by `rt`'s
reflection, behind `t.text in keywords` (about a fifth); `pos`, which
the lexer asks at every character of a string's text as the Go does,
and each `Utf8` read's checks; and an `either` closure and its
allocation at every call. With `List<String>.contains` given Go's
`slices.Contains`, tried by hand and not kept, it was 3.6 times.

Reopens if the checker follows it (the gate is this measure), if the
comparison is to run with every change, or when Kogo gains a way to
hand a failing block to a fun of a program.

## Utf8.codePointCount, and Source.pos by it (DEV-1787), 14 Dec 2026

Greg's ruling on DEV-1772, 14 Dec 2026, in the sitting's "Mend 1":
the count of the characters between two offsets is a name of Kogo's
own on `Utf8`, where an author would look for it. This is the name the
entry on `Utf8` (DEV-1758) said it reopens for, and the "no count of
the code points between two offsets" that DEV-1669's entry gave as why
`Source.pos` wrote its loop.

- **`src.codePointCount(start, end)`, between byte offsets**, Go's
  `utf8.RuneCountInString(text[start:end])`. Kotlin's
  `String.codePointCount(begin, end)` has the name and the order but
  counts between UTF-16 units; beside a `Utf8` every offset counts
  bytes, as its entry says. Its checks are `slice`'s: past the text,
  `Range [0, 5) out of bounds for length 4`; an offset inside a
  character panics, naming it, as neither Go nor Kotlin would.
- **The ASCII shortcut in `codePointSize` is not taken**, as Greg
  ruled: the research run's commit sat on it.
- **`Source.pos` ends with one line where its loop stood**, as
  `syntax/lex.go`'s `pos` does. The comparison of the two parsers on
  cusoon2's sources went from 4.7 to 3.8 times Go's.

Reopens if an author wants the count from a `String`, or a count by
UTF-16 units beside a `Utf8`.

## A list's contains compares by Go's == for a plain kind (DEV-1788), 14 Dec 2026

Greg ruled it on 14 Dec 2026 in the sitting on DEV-1772 ("Mend 2"):
`List_Contains` asks `plain`, as a `Set` and a `Map` do, and for a
String, an Int, a Long, a Boolean, a Uuid or an enum compares by Go's
`==` in one loop; every other kind falls to `rt.Equal` as before.
Kotlin's meaning is unchanged and `==` itself is left alone. Not
taken: the research branch's three loops, one a kind, which left an
enum to reflection.

- **A test of allocations is kept.** `TestSetKinds` asks that
  `contains` of a plain kind allocates nothing: the answers are the
  same by either path, so without it the quick path could go and no
  test would see. Not taken: holding only the answers.

The measure, `KOGO_SELFHOST_SRC=<cusoon2>/kogo mise run selfhost`
over cusoon2's `kogo/` at `renew` 2a99a7fc (155 files, 29,394 lines),
the least of 20 rounds, on this VM: the Kogo parser 419 ms against the
Go's 109, 3.8 times; `main` at 51756a9, run after it, 570 ms against
122, 4.7 times. The sitting's scratch test: an absent String in a
seven-word list went from 120 to 310 ns to 26, and a list of data
classes is unchanged, about 1,100 ns.

Reopens if `plain` gains or loses a kind, or `==` is given Go's own
compare: both move this with them.

*Superseded in part 14 Dec 2026 by "A fun whose body is one either has
a twin" (ruling 5): the gate is the compiler itself.*

## A fun whose body is one either has a twin (DEV-1789), 14 Dec 2026

Greg ruled it on 14 Dec 2026, in the sitting on DEV-1772 (ruling 3).
A top-level fun, or an extension fun, written `= either { ... }` is
emitted as two Go functions: the fun, whose `Either_fun` block only
calls the twin with its handle, and the twin, named with `_r`, which
takes that `Raise[E]` after the fun's parameters and is the block.
A `bind()` written on a call of such a fun, in a raise scope whose E
is the twin's, with the bind's E and A the twin's, is that call of
the twin given the scope's handle. A failure is raised on the scope
the bind is in, as `Either_Bind` raised it, and the bind pays for no
closure, scope, `defer` and `recover` of its own. Everything else is
as before: an `Either` kept as a value, returned, folded, changed by
`mapLeft` or caught by `tried`; a prelude fun's `Either`; a bind
whose E widens, since a `Raise[E]` is no `Raise[F]` in Go; a call of
a lambda or a function value. Nothing is written for authors: the
plain `f().bind()` is the form that gains, and a hot bind that misses
the twin is mended in the emitter, with a measure. Accepted cost,
Greg's: every such fun is two in the Go that he reads.

- **The twin's name comes last.** Once every declaration of a package
  has its name, each twin takes its fun's with `_r`, or `_r2` and on
  where that is taken, so that no name an author gave moves. Not
  taken: the twin as one more declaration in the naming rule, where a
  fun `foo_r` would be spelled in full for a twin's sake.
- **Only `= either { }`.** A block body whose one statement is
  `return either { }` gets none: cusoon2's port has none, and each
  form is a line more. Neither does a data class's method or a local
  fun, which are not top-level names.
- **The twin is the either's, not the fun's.** Its E and A are the
  either's type arguments, and the fun converts the `Either` to its
  declared result as before, so a fun whose either is narrower than
  its result has a twin that a bind of the narrower E calls.
- **A default runs in the twin.** The fun hands its parameters on as
  it takes them, a pointer for each with a default, so a bind passes
  the call's arguments to the twin as it would to the fun.

Reopens if a bind that misses the twin measures hot, or if the Go
the twin writes is found harder to read than its gain is worth.

The sitting's other rulings, which build nothing (Greg's, 14 Dec 2026,
on DEV-1772):

- **Kotlin's shape is not taken in the Kogo parser** (ruling 4).
  `Lexer.next` and `keywords` keep the Go's shape while the Go parser
  is the compiler; measured, Kotlin's shape is the same speed.
- **The gate is the compiler itself** (ruling 5). Greg: "The real gate
  is, and has always been, the compiler itself (which is a monster).
  We'll reassess that when we get there." No threshold. This replaces
  "the gate is this measure" in the entry on the lexer and parser in
  Kogo.
- **The comparison stays out of the merge check** (ruling 6). Go holds
  the parser, and the Kogo parser is not leaned on until the compiler
  is viable in Kogo. It is run by hand by each PR that mends its
  speed, and when the compiler's port begins.
- **`unicodeDigit` waits** (ruling 7): DEV-1767 waits with the
  compiler's port.
- **A faster `==` waits** (ruling 8): with the compiler, where a
  profile of the checker would say whether it matters.

Reopens when the compiler's port begins.

## A data class's default reads the properties before it (DEV-1792), 15 Dec 2026

DEV-1780's finding 3: a constructor's default saw only the file's
scope, so `data class Cap(val limit: Long, val twice: Long = limit *
2L)` was `unknown-name`, and beside a top-level `val limit` read that
one. The default now sees each property before it as a parameter.

- **The parameter is a Var of its own**, the second of its Param in
  `Info.Vars`, of kind `Param` with the class as its `Owner`; the
  property stays the first. Not the property itself: that one is read
  through `this` in Go, and a default has none.
- **A call that leaves out a default reading a property is a closure**:
  the arguments as written, each into a temporary, then each default
  left out in the constructor's order. Every other constructor call is
  written as before, so no emitted Go moves where no default reads a
  property. Not a constructor fun of each class: that would move every
  data class with a default.
- **A later parameter is refused for a fun too.** `fun f(a: Long = b,
  b: Long = 1L)` beside a top-level `val b` read that `b`; kotlinc
  refuses both forms alike (`parameter 'b' is uninitialized here`), and
  one field of the checker covers both. A later parameter called,
  `b()` beside a top-level `fun b`, is refused the same way. Not left
  to an issue of its own: the finding names both faces.
- **The code is `uninitialized`**, as kotlinc's word, not
  `unknown-name`: the name is there, read too early.
- **The cases sit in `kotlin/builtins/hunted/`**, as on DEV-1780's
  branch, a package of their own for their top-level vals; `cases
  gen` and the task read one level of directory.

Reopens if Kotlin's order of a call's defaults is found to differ from
the one written here.
## A bare name Kotlin finds on an implicit this (DEV-1794)

DEV-1780's finding 2: `val zone: ZoneId` read as `zone` in a
`ZonedDateTime`'s extension is the receiver's zone in Kotlin and the
application's in Kogo, since the prelude has no `ZonedDateTime.zone`.
The lead's ruling of 15 Dec 2026: a refusal, as a limit of the subset
(`doc/design.md`, principle 3). Not taken: adding the members to the
prelude, which mends only the names added.

- **`this-member` refuses only what reached the application's own
  top-level declaration or an import**, never the prelude's top-level
  funs: `listOf` and `maxOf` there are Kotlin's own, and the list of
  extensions holds names such as `maxOf` that a facade method's first
  parameter matched loosely. Not taken: refusing any top-level name,
  which refused text with one meaning.
- **A list of its own, `check/receivers_gen.go`**, written by
  `check/receivers.kt`, beside `members_gen.go` and not in it: its
  names are members and the library's extensions together, which
  `extension-member` must not read (an application's extension beats a
  library one in Kotlin), and DEV-1795 works on `members_gen.go` at the
  same time. Not taken: growing `kotlinMembers`, which also widened
  `extension-member` to `Either` and `java.time` (DEV-1683's work).
- **Members are reflection's, extensions the stdlib's file classes'
  as Kotlin reads them.** A Kotlin class gives kotlinc's reflection,
  filtered as `members.kt` does; a Java class (`java.time`'s,
  `BigDecimal`) its public instance methods, Object's apart, with a
  property `x` for each `getX()`. The extensions are the public static
  methods of the file classes in the packages Kotlin imports by
  default, and `arrow.core` for `Either`, whose first parameter takes
  the type, each read through kotlin-reflect's `kotlinFunction`: kept
  only if Kotlin sees an extension receiver, it is public, and the
  receiver is no `Mutable*` collection (`MutableList.sort` erases to
  `java.util.List`), and listed under its Kotlin name (`max`, not
  `maxOrThrow`). A method `kotlinFunction` cannot read (an extension
  property's getter, 13 of Arrow's) is kept as the JVM shows it, a
  `getX` of that parameter alone being a property `x`. The JVM's view
  alone refused text with one meaning (`sort`, `compareValues`,
  `checkRadix` in Kotlin are no extension there, so Kotlin reads the
  top-level one too) and missed what `@JvmName` renames (`sum`, `max`,
  `average`). Not taken: reading Kotlin's metadata through
  `kotlinx-metadata-jvm`, a further jar, where kotlin-reflect is on the
  classpath already.
- **The types are the prelude's**, `ByteArray` among them: 24, with
  1363 names.
- **An application's own type has Any's `equals`, `hashCode` and
  `toString`**, and a data class its own `componentN` for N up to its
  property count, from the class's declaration; its properties, `copy` and its
  interface's funs are found on `this` already.
- **A local fun is no top-level declaration**: Kotlin reads a local
  before the receiver, as Kogo does.

Reopens when the prelude gains a type with members (the list is made
again), or if a port's name is refused that Kotlin's metadata would
show is no extension on the receiver.
## A property that holds a function, and ::name of a local fun (DEV-1793), 15 Dec 2026

DEV-1780's findings 1 and 4: `deal.test(x)` called an extension
`Deal.test` before the property `test` that holds a function, and
`::twice` named the top-level `twice` beside a local `fun twice`.
Kotlin takes the property, and the local fun; both now do in Kogo
too (spec.md 5, 5.2).

- **Mended, not refused.** All four shapes of finding 1 and finding
  4 take Kotlin's candidate: each mend is a few lines in the checker's
  choice of candidates, and the emitter already wrote a call of a
  property and of a local fun. Not taken: refusing the shapes at
  `kogo check`, which the issue allowed where a mend cost more; none
  did.
- **Only a property whose type is a function type**, read with the
  value's type arguments put in, so `Box<T>(val f: T)` holding a
  function is called (Review item 1). A property of another type or
  of a nullable function type is no candidate, as before, and agrees
  with Kotlin; inside `fun <T> Box<T>.g()`, `f`'s type stays `T` and
  the extension is called, as in Kotlin.
- **Levels for a call with no receiver** (Review item 3): `this`'s
  property that holds a function, and then the import, the own
  package and the prelude, each in turn, a receiver-less `fun` before
  a function-typed `val` at one level. A `this` property of another
  type is passed over, as Kotlin passes it. An extension is no fun of
  a level, since nothing receives it there.
- **An import with both a receiver-less fun and a function-typed
  `val` of the name is refused**, `ambiguous-call` (Review item 2).
  Kotlin calls the fun where it fits and else the `val`; telling
  "fits" before `resolve` costs more than the refusal, which the
  issue allows. Not taken: trying the fun's fit first and falling to
  the `val`. The own package or the prelude with both keeps the fun,
  as `kTopValFun` pins; no case there shows the `val` called where
  the fun does not fit, and the hunt found none.
- **`gates`, not `shop`.** The import case's `val`, and the own
  package's `val listOf` of `kInvokeOwn`, come over in a package of
  its own, `kotlin/builtins/gates`, rather than in the
  hunt's `shop`, which other issues bring over with more in it. Not
  taken: the hunt's `kotlin/builtins/hunted/shop.kg`.

Reopens if a case shows Kotlin take a property of another type
before a fun of its name.

## Four forms that name another declaration in Kotlin (DEV-1795), 15 Dec 2026

The lead's ruling made each of DEV-1780's findings 5 to 9 a refusal.
What the issue left open:

- **`internal` meets only its own kind.** A call is told against a
  call, a read against a read: an internal fun or constructor is
  refused beside a public fun, constructor or `val` that holds a
  function, of its name; an internal `val` or extension `val` beside
  a public `val`, extension `val` or data object, whatever the
  receivers. A top-level `val` of a function type is both a read and
  a call, since Kotlin calls it as a fun, preferring a fun where both
  fit. Not taken: any two declarations of one name, the issue's
  words. cusoon2's port holds an internal `BookerRow.isAdmin(...)`
  fun beside public extension `val`s `isAdmin`; no read of a `val`
  that holds no function means a fun, so it is right as it stands,
  and the narrower rule passes it. An internal `val` of a function
  type beside a public fun is refused too, though both languages read
  it alike: keeping it out would take a check of which side is
  public, and the port has none. Reopens if another call and read
  are found to meet.
- **A short nested name is refused whether or not anything else has
  it.** `nested-short` refuses the short name of a type nested in the
  sealed interface in whose body it stands, where the issue asked only
  for one that is also a top-level declaration. Without one it was
  `unknown-name` already, and the new message says what to write. Not
  taken: a second look-up to tell the two apart.
- **A bare `T` is told against every list.** An extension on a type
  parameter is refused for any name `kotlinMembers` holds, of its kind,
  and the message names the first type by name that has it, and for
  any `componentN` fun, since some data class of N properties has it.
  Kogo's type parameters have no bound, so a bare `T` fits every
  listed type and each of their names is a right refusal.
- **The trail names a member with its type.** `val-order`'s "through"
  names an interface's fun and an override as `Src.num`, `Later.num`,
  where it named both `num` before.
- **Finding 7 has no `kotlin/refused/` file.** kotlinc accepts a read
  through an interface's fun, so the README's form, which needs
  kotlinc to refuse, cannot hold it; `check`'s test is its test.
  Findings 5, 6, 8 and 9 each have a file whose call kotlinc refuses,
  having read it as the other declaration. The hunt's cases stay on
  its branch: brought into `kotlin/builtins` they would fail `kogo
  emit`.

Reopens if Kogo reads any of the four as Kotlin does instead.

## A $name Postgres dropped as an equal, and two messages (DEV-1796), 15 Dec 2026

The agent's, on DEV-1781's findings 3, 5 and 6.

- **A `$name` left unclaimed by the tree is asked of Postgres again.**
  Where `group by`, `order by`, `distinct on`, a window or an
  aggregate's `order by` holds an expression equal to one Postgres
  already has, it drops the second from its tree, and its `PARAM` with
  it. Where any `$name` of a number is unclaimed, each of that
  number's is prepared again alone under a number of its own and the
  type Postgres gave the first: a comment between a cast and its
  parameter takes the cast's claim, so the one left unclaimed may be
  the real one. The statement prepared once already, so the probe
  refused (42803 in `group by`, where the two now differ) or holding a
  `PARAM` of the new number is a parameter read; one taken with no
  such `PARAM` is not read. Given the type, one Postgres could not type
  alone (`order by $x is null`) still reads as read, and gets the
  untyped refusal. One round trip per `$name` asked, so a statement
  with every one claimed pays nothing. Not taken: the probe untyped,
  read as unseen on 42P18, which takes such a `$x` for one in a
  comment; probing only the unclaimed `$name`, which lets the comment
  in a cast through; reading the raw parse tree, which Postgres 18
  does not print (`debug_print_raw_parse` is gone); matching the
  dropped expression to the kept one in the analysed tree, which must
  know every place Postgres matches and every spelling it takes as
  one, `$x::int` beside `cast($x as integer)`.
- **A `$` in a quoted name is refused with how to write it**, not taken
  as text. Told from Postgres's refusal, whose message quotes the name
  with the `$1` Kogo put there (`relation "my$1" does not exist`), and
  `dollarText` now names `U&"my\0024tbl"`. Not taken: taking the `$`
  as text, which needs the Kogo parser to read SQL's quoted names and
  the pass to scan the literal, the reading of SQL text DEV-1154
  declined. A quoted alias, `as "x$y"`, which Postgres takes, is
  refused as a parameter it does not see, whose message now names a
  quoted name too.
- **A syntax error at a `$` just after a parameter gets the hint as
  one at it.** `$q$ hello $q$` is sent as `$1$ hello $1$`, and
  Postgres's error lies at the `$` after `$1`; one at any other byte
  after a parameter, as `$a)`, gets none. Not taken: telling a dollar
  quote from the text. The hint for a `$1` Postgres quotes back says
  "inside quotes", since a string's text is quoted back the same way.

Reopens if Postgres prints its raw tree again, or a quoted name with a
`$` is met in a schema Kogo must read.

## A column typed by its type, not its name or a cast (DEV-1797), 15 Dec 2026

- **A scalar maps by its name only where the type is Postgres's own**
  (oid below 16384 in `pg_catalog`), **or `citext` where the citext
  extension made it** (read from `pg_depend`). Not taken: mapping
  `citext` by name in any schema, which a type of the schema's named
  `citext` would pass as well.
- **A cast function is stepped through where a cast initdb made names
  it**, read once from `pg_cast` at `Connect`. Not taken: a list of
  oids in the code, which a new Postgres version moves.
- **A column is a table's whole row only where `source` stepped
  through no cast on the way**, in the query or in any subquery it
  passed (Review item 1). The cast of a row is still not null, as
  10.5's "a cast of any of these" says, so the sketch's test lost
  the trailing `?` it gave the row. Not taken: `uncast` stopping at a
  cast over a whole row, which missed a cast outside a subquery and
  made `b::text` nullable; telling a cast between the same row type
  apart, which Postgres folds away before the tree.
- **A write that Postgres refuses under the wrap's `with` with
  `0A000`, feature not supported, is `sql-rule-with`**, which says to
  run the write under `tx.execute` and read its rows with a select of
  their own, or make the table's `do also` rule an `after` trigger,
  which a `with` takes (the Ruling on Review item 10: a key the
  database makes leaves the select nothing to find the row by). Not
  taken: sending such a write unwrapped, read by position, which gives
  up reading by name for one table's rules; naming `currval` or
  `lastval`, which read a sequence's state by session. The
  code reads Postgres's code, not its message, which follows
  `lc_messages`: any `0A000` there is the `with`'s, since the
  statement prepared as written.
- **The sketch's tests came over as `sqlpass/stress2_types_test.go`**,
  not `stress2_test.go`, since DEV-1796 brings the sketch's others at
  the same time and two new files of one name conflict. Finding 1's
  test names the type with its schema: unqualified, `"numeric"` is
  `pg_catalog`'s, searched first, and the sketch's test asked a real
  `numeric` column to be refused.

Reopens when Postgres takes a `do also` rule in a `with`.

## A path read through one pointer, and a when's reason (DEV-1800), 15 Dec 2026

The agent's, on DEV-1785's Gotcha and DEV-1786's Review item 8.

- **A field is read through a pointer as `p.F`, never `(*p).F`.** The
  emitter's `prop` takes the `(*...)` off a narrowed receiver before a
  data class's field, so `a.b.c` narrowed twice is `(*a_.B.C)`; Go
  reads a field through a pointer to a struct as through the struct.
  The outer `(*...)` stays, since Go reads the value through it. It
  applies to a narrowed `this` as well (`this_.N`). Not taken: making
  `narrow` give `p` and leave the read to its user, which every other
  use of a narrowed name would then have to do.
- **`when-not-exhaustive` gives the reason whenever `null` is left and
  the subject cannot narrow**, for each reason `unstable` has (a `var`,
  a top-level `val`, a call, `?.`, an interface's `val`), and not only
  a bare member of `this`, which the issue named: one call, the same
  one the `nullable` errors make. As with those, it is said whether or
  not a test stood above the `when`. Not taken: the bare member alone,
  which is more code for less.

Reopens if a when's message is read as naming a test that was not
there.

## cmd/kogo's emitted-Go tests in parallel, flips' warm cache (DEV-1806), 15 Dec 2026

The lead's and the agent's, on DEV-1799's cuts A and B.

- **TestFlips gives flips.py its own Go cache**, through
  `KOGO_FLIPS_GOCACHE`, and so no longer runs the script's default, a
  cache of the run's own. The lead's ruling of 15 Dec 2026: no
  assertion read that path, and it cost 6 s of every run. An
  application's own run of the script still takes the default. Not
  taken: a flag on the command line, which every caller would see.
- **TestMain sets `DATABASE_URL` once**, and the five tests that
  build and run emitted Go take `t.Parallel()`; the tests that name
  another database keep `t.Setenv` and stay serial, and the serial
  ones keep `testDB`, now the same value, so that each still says
  which database it reads. Not taken: dropping `testDB`, a wider diff
  for nothing a test promises.

Reopens if a parallel test is seen to fail for another's database
copies, or if flips' default cache breaks where no test now runs it.

## A generic fun's own Table checked at its call (DEV-1816), 16 Dec 2026

Reversed by "The self-host and the tables are cut" (DEV-1841), 16 Dec 2026, below.

- **The facts are gathered as the bodies are read and settled once
  after them**: `tableKey` notes each type parameter it meets as a
  Table's key, each call of a generic fun is noted, and `keyCalls`
  then carries "keys a Table" from a callee's parameter to the
  caller's parameter it is bound to, until nothing moves, and refuses
  each call that binds a keyed parameter to a type `tableKeys` does
  not allow. Bodies are read in no order a call follows, so a call
  can be read before its callee's body. Not taken: walking the
  callee's body at each call, which the brief named as dearer, and
  re-reads a body once for each of its callers.
- **A parameter is keyed wherever its `Table<K, …>` is the type of a
  call in the body**, the fun's result included, and a call that
  `tableKey` already refused for its own type is not refused again.
  Not taken: noting only a Table the fun keeps to itself, which needs
  to tell kept from returned and refuses nothing more.
- **`tableKeys` is the one place that says what a key may be**, read
  by both checks.

- **A refusal names the fun whose body keys the Table**, when that is
  not the fun called: "twice keys a Table by its T in distinct".

A generic data class's own Table is covered too: it is made by a call
whose own type `tableKey` checks (`Box<P>(table())`), or in a generic
fun whose call `keyCalls` checks, and an override that keys the
class's T keys its constructor's, the same type parameter.

Reopens if a Table keyed by a class's type parameter turns up that no
call of a fun or a constructor binds.

## A trial leaves no txCalled behind (DEV-1817), 16 Dec 2026

- **`txCalls` marks a call in `txCalled` only outside a trial**, rather
  than `ranked`'s undo taking the marks a failed trial made back. A
  trial that errs is undone whole, and one that is kept raised no
  error, so a mark made in a trial is never one a later reading may
  lean on; inside a failed trial a call in nested blocks is refused
  twice, and both errors are dropped with it. Not taken: a list of the
  trial's marks undone beside `tried`, more code for the same result.
- **The other state a trial can set was read for the same fault**: a
  guard that a second reading reads and does not overwrite, so that
  an error is lost. None other loses one. `unread`'s deletes are made
  again by the second reading of the same names; `acting` is set and
  deleted again the same way; `reads` and `paths` are facts and a
  cache, put the same by either reading; `stmts`, `acted`, the errors
  and `info.Vars` are undone already. `info.Fails`, read by `kept`
  and by a lambda kept as a value, is never taken back: a stale entry
  could only add a `raise-escape`, never lose one, and the second
  reading puts the same lambda in the same raise scope, so none is
  known to.

Reopens if a trial reads a lambda in another raise scope than the
reading kept, or a new guard of a trial's is added.

## withIndex, dropLast, lastOrNull { } and toMap (DEV-1814), 16 Dec 2026

- **`withIndex()` is only the subject of a `for`, taken apart**, as
  `for ((i, x) in xs.withIndex())`, and is refused anywhere else as
  `with-index`, as a `for` over a `Map` must take its entry apart.
  Kotlin's gives an `Iterable<IndexedValue<T>>`; Kogo has neither
  type, and a `List` in its place would pass what kotlinc refuses
  (`xs.withIndex().size`) and print what Kotlin does not. Its
  declared type, `List<Pair<Int, T>>`, is what the `for` takes apart
  and is seen nowhere else. Not taken: an `IndexedValue` in the
  prelude and an `Iterable` for it, more code than the four names
  together for a use DEV-1811 never had.
- **The emitter writes Go's own indexed loop** for it, `for t2, t1 :=
  range xs_ { var i_ int32 = int32(t2); var x_ int64 = t1 ... }`, with
  `_` for the element where only the index is named: 14 lines in
  `emit/stmt.go`. On an implicit `this` (`withIndex()` in an extension
  on a list) it calls `kogo.List_WithIndex`, which makes the Pairs;
  not taken: a second path for that, which no program has needed.
- **`toMap` is `associate` with no transform**, so a repeated key
  stays where it first came with its last value, as Kotlin's
  `LinkedHashMap` does.

Reopens if a program wants `withIndex()` as a value, as
`xs.withIndex().filter { ... }`.

## A Table's Go map keyed by its key's layout (DEV-1815), 16 Dec 2026

Reversed by "The self-host and the tables are cut" (DEV-1841), 16 Dec 2026, below.

A `Table` boxed each key in a `map[any]int`. It now keeps one plain
map, chosen in `table()` by the key's Go kind: `int64` for an Int or
a Long, `string` for a String or an enum, `Uuid` for a Uuid. A key
is read through a pointer as that type, so none is boxed. This
replaces DEV-1746's "The Go keeps keys as `any`".

- **`K` stays `any` and the map is picked at run time**, not
  `Table[K comparable, V any]`: nothing emitted today names a `Table`
  with a key that is a type parameter (Kogo's tests, examples,
  selfhost and cusoon2's port), but `table-key` lets one in, and the
  emitter writes each type parameter
  as `any`, which Go refuses as a `comparable` argument. So the
  prelude's Go alone carries the change and the emitted Go does not
  move. Not taken: writing `comparable` for a type parameter that
  keys a Table, an emitter change for a case no program has.
- **Any other key panics in `table()`**, naming `table-key`, where the
  old Go took any key Go could hash. `table-key` refuses one in a
  Table whose type names it, and in a generic fun's call whose own
  type does; it does not see a Table a generic fun makes for itself
  keyed by its type parameter (`check/table.go`), so a data class or
  a Boolean bound there reaches `table()` unchecked and now panics.
  spec.md 7.2 already keeps such a key out of the language, so the
  panic, which names the rule, is the guard (DEV-1815's Ruling), and
  the hole in the checker is an issue of its own. Keeping a
  `map[any]int` fallback put `Get` over Go's inlining budget, and a
  `Get` not inlined allocates the `*V` it answers.
  Not taken: the fallback.
- **Each map holds a place plus one**, so a key not there reads as 0
  and the lookup needs no second result: that is what keeps `Get`
  inlined (cost 74 of 80).

Reopens if a key of another kind is let in by `table-key`, or if Go
lets a type parameter of `any` be a map's key. The first is, a data
class, by Greg's ruling 1 on DEV-1813 of 16 Dec 2026, built by
DEV-1821 (`doc/plans/checker-port.md`, C1).

## A field-by-field `==` for data classes (DEV-1819), 16 Dec 2026

`==` on a data class went through `rt.Equal`, a reflection walk, and
was 9 to 13% of the time in the sketch of the checker in Kogo
(DEV-1811). Now each data class and sealed interface of the program's
that some `==`, `!=` or `when` constant compares with a value of its
own type gets its own `==`, and such a comparison calls it; so does
each such type a property of one holds, or a variant of one is. A
property is compared by Go's `==` if plain, by `rt.SameDouble` if a
`Double` (Kotlin's `equals`: `NaN` is `NaN`, `0.0` is not `-0.0`), by
its type's own `==` if it has one, and by `rt.Equal` otherwise: a
type parameter, a collection, a `T?`, a prelude type. An `==` of a
`Pos(offset, line, column)` went from 198 ns and 4 allocations to
1.8 ns and none, one of a sealed `Ty` holding one from 331 ns to
2.3 ns.

- **A data class's is its method, `a.Equal(b)`; a sealed interface's
  is a function, `Ty_equal(a, b)`**, written after the type, with one
  property to a line. Go puts no method on an interface, and a method
  reads as Go's own `time.Time.Equal`. The function is named by the
  naming rule as an enum's entries are, `Name_entries`. Not taken: a
  function for both, `Pos_equal(a, b)`, one form where a reader of a
  data class's `==` sees a top-level name instead of the value's own
  method; nor a method on each variant that the interface declares,
  which every variant would carry.
- **Only for a type something compares**, found by a walk over the
  program's trees before any Go is written (`syntax.Walk`, moved out
  of `check`), so a class no `==` reaches moves no line. Not taken:
  a method on every data class, which moves every program's Go for
  types never compared.
- **A data class with a member Go calls `Equal`, and a sealed
  interface with a type parameter or a generic variant, keep
  `rt.Equal`**: the first would clash with the member, the second
  cannot name its variants in a type switch. No `==` compares either
  in Kogo's examples, selfhost or cusoon2's port. Not taken: refusing
  them (`go-name`), a change to the language.
- **A `T?` and a collection keep `rt.Equal`**, as the plan said for a
  collection: the checker's `Ty` holds a `List<Ty>`, so a type with
  type arguments still walks them by reflection.
- **A data object is plain**, compared by Go's `==` on its empty
  struct, where it went through `rt.Equal`.
- **The sealed interface's function answers a nil, which only
  hand-written Go leaves in a field, equal to nil alone**, as
  `rt.Equal` does.

Reopens if a profile of the port shows `rt.Equal` on a `List<Ty>` or a
`Ty?` costing what this one did: `slices.EqualFunc` with the element's
own `==`, and a nil test before the method, are the next step.

## String.replace with a lambda (DEV-1818), 16 Dec 2026

- **The lambda reads the `MatchResult` the prelude already declares,
  `groupValues` alone**, as the brief allows; `value` is
  `groupValues[0]`. Not taken: adding `value` too, a second name for
  the same text.
- **Its matches are `replace(regex, text)`'s**, Go's
  `FindAllStringSubmatchIndex`, so it shares that form's two spec.md
  12 corners (an empty match where a match ends, and one inside a
  surrogate pair) rather than walking matches Java's way. Not taken:
  Kotlin's walk for this form alone, which would make the two
  replaces find different matches on the same pattern.

Reopens with the two corners of `replace(regex, text)`. (Moved by
DEV-1354: it is `Re2.replace(input) { ... }` in `kogo.text`.)

## A pattern is kogo.text's Re2 (DEV-1354), 16 Dec 2026

Greg, 16 Dec 2026, chose `Re2` over `Pattern`: it names the pattern
language, RE2's as Go reads it; no habit attaches to it, where
`Pattern` is Java's name for the engine behind Kotlin's `Regex`; and
`Utf8` sits beside it in `kogo.text`, spelt the same way. This
reverses the ruling of 22 Nov 2026 (DEV-1083) that the name stays
Kotlin's: under a name of Kogo's own the pattern is simply Go's, and
`doc/design.md`, principle 3, states no exception.

- **`Re2` and `MatchResult` are declared in `kogo.text`**, and
  imported by name. `MatchResult` goes with `Re2`, as Kotlin's is in
  `kotlin.text` beside its `Regex`, and its Go with `Re2`'s, which
  builds it. Not taken: `MatchResult` left in `kogo` with no import,
  which would need an exported constructor across the two Go packages
  for a type only `Re2.find` and `Re2.replace` make.
- **What moved onto `Re2`, each in the form of Kotlin's `Regex`**:
  `replace(input, replacement)`, `replace(input) { ... }` and
  `split(input)`, beside `matches`, `find` and `groupValues`. No
  member of `String` takes an `Re2`.
- **`containsMatchIn` is not built**: the lead's list names it among
  the names that keep Kotlin's, but nothing calls it, and spec 12
  keeps it among those approved and not built, now as an `Re2`'s.
- **`Regex` is refused with a code of its own, `kotlin-regex`**, from
  `check/decls.go`'s table of Kotlin's names that Kogo has not, so it
  is refused as a call and as a type, and only where no package of the
  program declares a `Regex` of its own. Not taken: `unknown-name`,
  whose message would not name `Re2`.
- **`regex-pattern` and `regex-equality` keep their spelling**: each
  names what is wrong, a pattern and the comparing of one, and neither
  names the type an author writes. The equality's message still says
  Kotlin compares by identity, true of the `Regex` an author has in
  mind.
- **`String.replace(oldValue, newValue)` is built**, as the brief
  says, with Kotlin's empty `oldValue`: the new text before every
  UTF-16 unit and at the end, as `split("")` finds it, so a pair it
  parts leaves U+FFFD. Not taken: Go's `strings.ReplaceAll`, which
  puts it between code points and so answers `"-😀-"` where Kotlin's
  run prints `"-\uFFFD-\uFFFD-"`. It takes no `ignoreCase`.
- **The table of patterns that read otherwise stays in spec 12**,
  above "Where the prelude differs from Kotlin" and no longer in it,
  as what a port reads a Kotlin pattern against; Go's walk over empty
  matches stays among the differences, said of `Re2`'s functions,
  which keep Kotlin's names. `kotlin/text.kt` names Kotlin's `Regex`
  `Re2` for kotlinc, so `kotlin/builtins` keeps its cases.
- **cusoon2's port switches in the same issue**, in a cusoon2 PR
  merged first, as Kogo's merge check runs the port's tests and this
  Kogo refuses its `Regex`. Not taken (the lead's ruling): `Re2`
  beside an unrefused `Regex`, and a second Kogo PR to refuse it.

Reopens if Kogo comes to promise Kotlin's reading of a pattern.

## A data class keys a Table (DEV-1821), 16 Dec 2026

Reversed by "The self-host and the tables are cut" (DEV-1841), 16 Dec 2026, below.

Built from DEV-1813's `Guide:` note, ruling 1: the emitter writes the
key's type into the Go (`Keyed_fun`, `Keyed_Get`, `Keyed_Put`) where
the Table's type names a data class as its key.

- **A data class with a type parameter keys a Table where its type
  arguments make every property a key**: `Box<String>` does,
  `Box<Double>` does not, and `Box<T>` in a generic fun does not,
  since `T` is no key and Go would not compare `Box[T]`. Not taken:
  refusing every generic data class, which the rule as Greg put it
  does not.
- **A generic fun that reads or writes a Table handed in keys it by
  its type parameter**, as one that makes its own does (`keyCalls`):
  its `t[k]` is emitted as `Table_Get`, which on a data class's
  Table reads a key as the wrong layout. Not taken: a third set of
  Go funs that tells the two apart at run time, which the note's
  measure of a boxed map's cost rules out.
- **The refusal names the first property that is no key, and through
  a nested data class each step to it**; a nullable property, a
  `Double` and a `List` each say why, and any other names its type.
- **`toMap` stays `Table_ToMap`** for both, reading `keys` and
  `values` alone.
- **A key's data classes are looked into 8 deep and no further**
  (`keyDepth`), so one that holds itself in a growing type, as
  `data class B<T>(val x: B<B<T>>)`, ends refused. Not taken: refusing
  a property whose declared type names a data class it is in, which
  ends sooner with a shorter message but costs a walk of each type.

Reopens DEV-1815's "Reopens if a key of another kind is let in by
`table-key`": done here. Reopens if a generic fun needs a data class
key: a slower general `get` for generic funs only, as the note says.

## `!is` in an expression (DEV-1822), 16 Dec 2026

- **`!is` is the `!` with `is` right after it, no space**, as `!in`
  is; `! is` is refused and says to close the space. Not taken:
  taking `! is` too, which kotlinc refuses.
- **The tree's `Is` takes the position of the `!`**, as `!in`'s
  `Binary` does, so an error on the test points at the operator's
  start. Not taken: the `is` one character on.
- **A `when` branch that starts `!is` or `! is` is refused as
  `when-branch`**, saying to write the `is` branch or a `when` with no
  subject, rather than first asking to close the space and then
  refusing the branch.

Reopens if a `when` branch `!is T` is wanted (Greg's ruling 3 on
DEV-1813 kept it out).

## `is` stays on a sealed interface's variants (DEV-1813), 16 Dec 2026

Greg's ruling 2 on the checker's port: `s is Expr`, where `Expr` is a
sealed interface and not a variant of `Stmt`, stays `is-variant`. The
port writes `Stmt.asExpr()`, a `when` with a line for each variant and
no `else`, so that a new variant is refused by `when-not-exhaustive`
until it has one. Not taken: `is I` over a second sealed interface,
about 70 / 60 and a second way `is` is emitted (Go's type assertion
holds for every variant of an empty interface, so it would be a type
switch over `I`'s variants), which saves those 20 lines and catches
nothing. Should it come back, Kotlin keeps `s` a `Stmt` after `s is
Expr`, so the narrowing would hold both.

Reopens if ported code tests against a sealed interface in so many
places that a fun like `asExpr` for each becomes the cost.

## `listOf()` is not typed from an `if`'s other branch (DEV-1813), 16 Dec 2026

Greg's ruling 6 on the checker's port: Kogo stays as it is, and
`if (c) xs else listOf()` with nothing to type `listOf()` is still
`type-arguments`; the port writes `listOf<Ty>()`. Not taken: Kotlin's
inference from the other branch, which needs a second reading of a
branch, a new trial site with its cost, for a form the sketch needed
twice in 939 lines.

Reopens if ported code needs it often enough that `listOf<T>()` reads
as noise.

## The checker comparison stays out of the merge check (DEV-1813), 16 Dec 2026

Reversed by "The self-host and the tables are cut" (DEV-1841), 16 Dec 2026, below.

Greg's ruling 7 on the checker's port: `mise run selfhost-check`
joins no check the clerk runs until Greg is weighing a switch to the
Kogo checker. Each slice's PR runs it first, mends whatever has
drifted from the Go checker of the day, and gives the result in its
handoff; so does the first PR of any later work on the Kogo compiler.
When a switch is to be proposed, it joins the merge check for PRs that
touch either checker or either parser, for a stretch Greg names. The
reason is DEV-1772's ruling 6 for the parsers, extended: of 130 PRs
merged in the 14 days to 16 Dec 2026, 36 changed `check/` outside
its tests and 18 `syntax/`, and each would be made twice. Not taken:
the plan's lean, the merge check from slice 6.

Reopens when a switch is weighed, as above.

## The checker's port, slice 1: keys and the comparison (DEV-1825), 16 Dec 2026

Reversed by "The self-host and the tables are cut" (DEV-1841), 16 Dec 2026, below.

Choices `doc/plans/checker-port.md` left open, made in slice 1:

- `Node.kind` is a `String`, the tree type's Go name (`FunDecl`), as
  the dump prints it. Not taken: an enum, which the dump would map
  back to the same text.
- A type parameter is `Param(owner, name, out)`, `owner` a `String`
  naming its declaration (`fun 3:120`, `type kogo.List`, `alias
  3:40`). Not taken: a sealed key, a type with three variants for one
  comparison.
- A fun is keyed by the node that declares it, a constructor by its
  class's; `Funcs` holds that key. `copy`, `toString` and `valueOf`
  come with slice 2, under the class's node with a kind of their own.
- An import is `Imp(file, local)` to `Qual(pkg, name)`; one with `as`
  is told by `name != local`, where the Go compares a renamed copy of
  the package.
- `Decls.places` keeps each declaration's `Pos`, for an error read
  from a symbol in another file (`internals`, `overloads`, `conform`),
  where the Go sets `c.file` and reads the node.
- `funcs`, `vals`, `types` and `members` keep their keys in a `Pile`
  each. Kogo's `Map` keyed by a data class is a list, so `toMap()` on
  a `Node`- or `Qual`-keyed table is quadratic: the dump by `toMap()`
  took the comparison 82 s, by walking the file's nodes 2 s. Not
  taken: `toMap()`, until a `Map` keyed by a data class hashes.
- `checkWith` takes `check/core.kg` parsed by its caller: the Go
  embeds it, which Kogo cannot.
- The comparison covers an error when its code is one slice 1 raises,
  it stands at a node slice 1 reads, and its message is not one of
  `notYet`'s, those a later slice's fun raises with the same code at a
  declaration (`twice`, `topLevel`, `marks`). Each slice widens the
  walk and shortens the list. `extension-marker` waits for `marks`.
- `KOGO_CHECK_EXT` hands the port's binding files to both checkers,
  and `KOGO_CHECK_DATABASE` lets the Go checker sign the port's
  literals, so that an error-free port's facts are compared before
  slice 6. Not taken: the port's facts compared only from slice 6.
- Where a Go name cannot stand in Kogo, the port renames it: `val` is
  `globalVal` and `class` is `classOf`, both Kogo's words; `is` is
  `isType`, a word too; `Subst` is `substOf`, since it and `subst`
  would emit one Go name; `builtins` is `builtinNames`, a list of
  names whose `TypeSym`s are made on lookup; `ForHost` is `forHost`,
  a fun's name beginning lower case; and a type's `String()` is
  `text()`, as the plan says. Not taken: the Go's names, which Kogo
  refuses or emits twice.

Reopens if a later slice finds a key here that it cannot extend.

## Table.getOrPut reads a null value as no value (DEV-1824), 16 Dec 2026

Reversed by "The self-host and the tables are cut" (DEV-1841), 16 Dec 2026, below.

`getOrPut` on a `Table<K, V?>` whose key holds null runs its block
and puts what it gives, as Kotlin's `MutableMap.getOrPut` does, since
its meaning is Kotlin's. The Go asks whether a found value is a nil
pointer only where `V`'s Go type is a pointer, which a nullable is,
so a table of a type that is never null pays a type's kind and no
more. Not taken: a null put counted as a value, which is Go's map and
not Kotlin's. Its block is listed as run in place, once at most, in
`TestBindingsRunTheirLambdas`, so a lambda there may act.

Reopens if a nullable's Go is ever not a pointer.

## The checker's port, slice 2: scopes, bindings and stand-ins (DEV-1831), 16 Dec 2026

Reversed by "The self-host and the tables are cut" (DEV-1841), 16 Dec 2026, below.

Choices `doc/plans/checker-port.md` and slice 1 left open, made in
slice 2:

- A scope is a value of `Ctx`, `Scope(parent, depth, names, known)`,
  pushed by `copy` on the way down. What a block's statements declare
  and assume is written into its handles, `names` a `Table` and
  `known` a `Cell` of pairs, as the Go writes its scope's maps, so
  `stmt` keeps the Go's shape and gives a type alone. Not taken: the
  plan's `cx = cx.with(name, v)`, which would make every statement
  give back a `Ctx` beside its type. `depth` tells the `Tx` lambda's
  scope from the others, where the Go compares pointers.
- `VarRef` holds the `VarSym` itself, not its declaring node and
  index: an enum's entries, its `name` and `entries`, `this` and a
  path of properties have no node to look up. A `Var` is found by
  `==`, which compares it field by field. Not taken: a key per kind
  of `Var` without a node.
- A candidate's binding is a `Cell<Binding>`, read and written as the
  Go's map is: what `accepts` settles, `byLambda` and `apply` read.
  Inside `unify`, which reads its binding as given, `settleIn` lets
  the first type found stand, as the Go's map does once it holds one.
  Not taken: `accepts` giving back a settled candidate, which moves
  the Go's filter into a map.
- `resolve`, `apply`, `operator` and `operate` take the node the call
  is recorded under and the place its errors stand, where the Go
  takes a `syntax.Node`: Kogo's `Expr` is no `Stmt`, and a `+=`
  records its call under the `Assign`.
- `copy`, `toString` and `valueOf` are made when first called, keyed
  by their class's node with the kinds `copy`, `toString` and
  `valueOf`, as slice 1 said.
- A local is put whole under its node, and a destructuring its list
  once, so a reading on trial undoes nothing it declared: `trial()`
  gives an operand its own errors and action flag, and `tried` and
  `trials` go (the plan, section 2).
- Two funs of slice 2's files stay out, and a part of a third:
  `regexPattern`, and `momentText`'s `moment-text`, whose messages
  are Go's `regexp` and `time.Parse` errors, which no binding gives
  Kogo; and `panicsOnInput`, which reads slice 5's operation inputs.
  The comparison leaves their codes out. `layoutExample` and
  `layoutPiece` are ported (the Review's item 3): they read the
  example's bytes through `kogo.text`'s `Utf8`, a character at a time
  as the Go does, and a letter by `unicodeLetter`, Go's table. A
  digit is `selfhost.syntax`'s `isDigit`, which is false past U+FFFF
  where Go's `unicode.IsDigit` is true for a few: such a digit in an
  example is a `layout-word` in the Go and passes in Kogo. Not taken:
  a binding for Go's `unicode.IsDigit`, for a character no layout
  holds.
- What slice 2 needs of other slices' files is ported where it goes,
  marked so: the head of `sql` (receiver, row type, parameters,
  result), `builds` without `demand`, and the api lists a test file
  imports. The queue names `works` makes values are not: the
  comparison leaves out a file that names a queue as a value, and an
  error naming one, so a stand-in compared nothing. Without the first, nothing after a query is typed.
- The comparison covers every node of a file's declarations, bodies
  included, but the markers on a declaration that is not a class
  (`marks`, slice 3's). It leaves out the facts of a file that names
  an api list, a row or a queue as a value, whose types slice 5
  gives, and an error naming a queue. `notYet` gains the messages of
  `txCalls`, `acting`, `inferredCycles` and `works` that share a
  covered code.
- Renamed, where Kogo cannot stand the Go's name: `this` is
  `thisType`, `when` is `whenExpr` and `null` is `isNull`, Kogo's
  words; `handles` is `handlesOf`, beside the list `handles`; `named`
  is `declOf`, beside slice 1's `named`. A Go `(T, bool)` is a `T?`
  in `member`, `receives` and `ranked`.

Reopens if slice 3 or a later one finds a scope, a binding or a key
here that it cannot extend, or a binding for Go's `regexp` and
`time.Parse` errors lands.

## The checker's port, slice 3: markers, refusals and vals (DEV-1833), 16 Dec 2026

Reversed by "The self-host and the tables are cut" (DEV-1841), 16 Dec 2026, below.

Choices `doc/plans/checker-port.md` and slices 1 and 2 left open,
made in slice 3:

- A symbol's markers are set in its `Vis` before it is put, by
  `copy`, where the Go sets `markers` on the pointer after making it:
  a fun's before `signature`, a val's with its type, a property's and
  a constructor's as they are made. Not taken: a table of markers by
  node, which `demand` would read beside the `Vis` it is given.
- A file's opt-ins are `Decls.optIns`, a `Table<OptIn, Boolean>` keyed
  by `OptIn(file, marker)`, the Go's `optIns[f][d]`.
- `inferredCycles` reads `Decls.inferred`, a `Pile` of the funs whose
  body is `=` with no stated result, which `body` adds to each time
  it reads one, so its walk takes the pile's funs `distinct()`, as
  the Go's map holds each once: a trial `ranked` reads again reads a
  local fun's body twice. The Go
  reads each `Func`'s `Decl`, and a `FunSym` holds only its node. A
  local fun is in it, as the Go's `Funcs` has one. Not taken: walking
  the files' declarations, which misses local funs (the comparison's
  `n8b-self-inference.kg`).
- `vals` keys an object by the node that declares it; its search
  keeps a queue in a `Table<Int, Node>` with a count, `way` in a
  `Table<Way, Node>` keyed by `Way(g, o)`, and reads the funs with an
  owner from each type's `methods`. `Table.toMap()` and a `List`
  grown by `+` take time in the square of their size: by them, the
  Kogo checker took 7.6 s of the comparison, against 1.8 s by these.
- `members.kt` and `receivers.kt` write the Kogo tables given `kg`,
  into `selfhost/check/members_gen.kg` and `receivers_gen.kg`;
  `check`'s `TestGeneratedKogo` holds them to the Go tables name for
  name, so a table made again for one and not the other fails
  `go test`. Not taken: the comparison reading the tables, which only
  `mise run selfhost-check` runs.
- The comparison now walks every marker and the file's `@file:OptIn`
  lines, and the Kogo dump the opt-ins' `ClassRef`s: `notYet` keeps
  slices 4's and 5's messages alone.
- `hostsNoFun`'s local fun is `holdsFun`, where the Go's is `fun`,
  which is Kogo's keyword.
- The comparison reads `testdata/bindings`, a program with a binding
  file, so that a rule the Go runs on the program alone is compared
  on a binding file without cusoon2's port. It sits at the root, not
  beside the harness: `kogo emit selfhost` reads every `.kg` under
  `selfhost/`. Not taken: a case in `check`'s tests, which hand the
  comparison no binding files.

Reopens if a later slice needs a symbol's markers before its
signature is read, or Kogo's `Map` keyed by a data class hashes.

## The checker's port, slice 4: the effects (DEV-1834), 16 Dec 2026

Reversed by "The self-host and the tables are cut" (DEV-1841), 16 Dec 2026, below.

Choices `doc/plans/checker-port.md` and slices 1 to 3 left open,
made in slice 4:

- What the Go's `tests` queues with the bodies (`keptEnv`, `env-db`
  and each test's block) is `testBodies`, a loop run before the
  bodies', in the order the Go queues it; so `keptEnv` reads at once,
  and slice 5's callers, `api` and `work`, read it with the bodies
  too. Not taken: a queue of closures, which section 1 drops.
- `reachesDb`, which `env-db` reads, is ported now into `work.kg`,
  its Go's file, the rest of which is slice 5's.
- `acting` is a `Table<Node, String>` with a `Pile` of its keys, made
  for each body; `ran` writes `""` where the Go deletes, as a `Table`
  has no delete. Not taken: a `Pile` of the lambdas `ran` passed,
  read against at the end.
- `txCalls` finds a local fun's tree by `Decls.localFuns`, a
  `Table<Node, FunDecl>`, and a lambda kept in a val by
  `Decls.keptLambdas`, filled where `stmt` reads the val: a `VarSym`
  holds its declaration's node, not its tree.
- `walk` and `children` stand in for `syntax.Walk`, which reads the
  tree by reflection: they visit each statement and expression, a
  parent first, in its fields' order. They are in
  `selfhost/syntax/walk.kg`, the Go's file name, for `table.kg` and
  slice 5's `call.go` both to call. `nodes` adds the nodes a local
  is declared at that are no statement, a lambda's and a fun's
  parameters. `txBreach`'s `own` is the list of the node sets of its
  chain, not one set copied and grown.
- `keyed` is keyed by `paramKey`, the type parameter's owner and
  name: a `Param` holds a `Boolean`, which keys no `Table`.
- `gateWrites` and `strays` wait on slice 6: they read an api list's
  operations and `walk` (slice 5's) and the statement the SQL pass
  signs (slice 6's). `rowOnWire`'s callers are slice 5's; it reads
  `snake`, the Go's `Snake`, put now into `sql.kg`.
- The comparison now walks each test file's environment and tests,
  and both dumps write `Envs`, a line for the file's environment, so
  that `tests.go`'s errors and facts are compared. Read twice by
  `ranked`'s trial, with a second `List.plus` so that the trial
  runs, a table read in a `db.tx` block and an acting lambda each
  have a case in `check`'s tests, beside the generic call keying a
  `Table`.
- The Go checker's `ranked` now undoes `txNames` with the errors, by
  two lines, though the brief left the Go alone (the Ruling on the
  Review): a form not taken left its `t` noted, and the second
  reading noted it again, so an author saw `table-in-tx` twice. The
  Kogo's `trial` keeps its own `txNames`, which `keep` takes.
- The comparison fails an input given a database where the Go checker
  gives `sql-rejected`: a database lacking the program's `search_path`
  or the role's grants rejects every literal, and the comparison
  passed comparing no facts. Not taken: a count of facts compared.

Reopens if slice 5 or 6 needs a queue of bodies after all.

## The checker's port, slice 5: the application's lists (DEV-1835), 16 Dec 2026

Reversed by "The self-host and the tables are cut" (DEV-1841), 16 Dec 2026, below.

Choices `doc/plans/checker-port.md` and slices 1 to 4 left open,
made in slice 5:

- `checkWith` takes `db`, whether the SQL pass has a database, until
  slice 6 gives it the signer. The Go's `table` refuses every effect
  with `sql-check` where it has no signer, which leaves the queue nil
  and changes what `works` says of it; the Kogo's `table` says the
  same where `db` is false, and nothing where it is true, so the port,
  checked with a database, keeps its effects. Not taken: a `table`
  that never refuses, which differs from the Go on every input
  without a database that holds an effect.
- What `keptEnv` queues with the bodies goes on a `Pile<Kept>` that
  `apis`, `commandLists` and `works` fill, read after the
  declarations' bodies, where the Go's queue runs it. Not taken:
  calling `keptTable` at once, which puts `table-kept` before the
  body's errors at one place.
- The Go's `*API`, `*Queue` and `*WorkList`, filled in as a list is
  read, are locals made an `ApiFact`, a `QueueFact` or a `WorkFact`
  at the end; `reaches` puts each again with what its funs reach.
  A local fun assigns the locals it captures, as the Go's closures do.
- `Reached` holds the asks and the acts; its tables, `Reads`,
  `Writes` and `Locks`, read the statements the SQL pass signs and
  are slice 6's, with `table`'s statements, `gateWrites`'s walk's
  body and `strays`. `walk` and `overrides` are ported, and
  `gateWrites` walks each gate.
- `Interface` is `iface`, and it and `add`'s `wire-name` test tell a
  letter's case as the Go does, by Go's Unicode table, through two
  names of Kogo's own in `kogo.text`: `unicodeLower(code: Int):
  Boolean`, Go's `unicode.IsLower`, and `unicodeUpper(code: Int):
  Int`, Go's `unicode.ToUpper`. Greg's, 16 Dec 2026, on the review's
  question: they are Kogo's own and not Kotlin's `isLowerCase` or
  `uppercaseChar` for `unicodeLetter`'s reason (DEV-1747), a case
  table moves with the JDK's Unicode. A wire type `élan`, and a type
  `Élan` reached by `api élan`, are cases in `check`'s tests. Not
  taken: the rule narrowed to a to z in the Go checker and
  `spec/15-operations.md`, which changes what the language refuses
  for a port's sake; ASCII kept in the port as a written difference.
- `shaped` finds a fun's tree, for `fd.Result` and `fd.Expr`, by
  `funTree`, among its file's declarations by offset: a `FunSym`
  holds its node, not its tree. Not taken: a table of every fun's
  tree in `Decls`.
- The comparison walks each file's lists, jobs and effects too, and
  both dumps write a line for each list, operation, queue, work list
  and command, so `api.go`'s, `work.go`'s and `commands.go`'s tables
  are compared; `apiValues`, the queue filter and `notYet`'s line go.

Reopens if slice 6's signer does not fit where `db` stands.

## The checker's port, slice 6: the SQL (DEV-1836), 16 Dec 2026

Reversed by "The self-host and the tables are cut" (DEV-1841), 16 Dec 2026, below.

Choices `doc/plans/checker-port.md` and slices 1 to 5 left open,
made in slice 6:

- The signer is `((SqlAt) -> Signed)?`, null where the Go's is nil.
  `SqlAt` is the literal's text, its parameters' spans and whether its
  columns are typed, all the Go's `Signer` reads; `Signed` holds the
  statement, the fault (a `*sqlpass.Error`) or the failure to ask.
  sqlpass's `Statement`, `Param`, `Type`, `Column` and `Table` are
  mirrored as data classes in `sql.kg`, `PgParam`, `PgType` and
  `PgTable` where the name is the checker's already. checkcmp's
  `signed` hands a `sqlpass` answer over. Not taken: a signer that
  gives the Go's types through a binding file, which needs bindings
  for five Go structs where 60 lines of Go convert them.
- check's tests' signer stays in `check_test.go`: `run` records each
  answer it gives, by the literal's text, in the corpus, and checkcmp
  replays it to both checkers; a literal it never answered is a
  failure to ask, which the comparison shows. Not taken: exporting the
  signer from `check` as `TestSignature` in a file that is no test,
  which grows the Go checker's API for the harness alone.
- `stmts` is a `Pile<Lit>` on `Ctx`, each literal with its owner, put
  as a body is read; a trial reads into a pile of its own, which
  `keep` takes when its form is taken, as the Go keeps or restores
  `c.stmts[c.owner]`. `stmtsOf` groups it by owner once, each literal
  once, for `gateWrites` and `reaches`. Not taken: a `Table<Node,
  Pile<Lit>>` on `Ctx`, which a trial cannot set aside.
- `regex-pattern` and `moment-text` read Go's engines through
  `selfhost/ext/engine`, a binding file and its Go, which `mise run
  selfhost-check` hands to `kogo emit` as `-ext`; the comparison's walk
  of an input skips a directory named `ext` below it. Not taken: a
  binding in the prelude, which the brief left alone.
- `runnerColumns`, the Go's `work.Columns`, is written out in
  `work.kg`: the prelude's Go holds it, which the Kogo checker cannot
  import; the comparison holds the two alike.
- An error inside a literal's text, at a parameter or where the SQL
  pass found its fault, is compared on any line of the text: such a
  place is at no node the slices read.
- covered names the codes slices 2 and 3 raise under a code their Go
  builds (`type-mismatch`, `list-operand`, `set-operand`, `this`,
  `bytes-equality`, `handle-equality`, `regex-equality`), which it
  missed till now; with them nothing of the comparison is not yet
  covered.

Reopens if the SQL pass's types change, or a second program wants
Go's engines through an extension of its own.

## The Kogo lexer steps a sql literal a character at a time (DEV-1830), 16 Dec 2026

Reversed by "The self-host and the tables are cut" (DEV-1841), 16 Dec 2026, below.

Where the Go's `sql` steps past a byte that is no template with
`l.off++`, the Kogo steps the whole character, as its `str` does:
`template` asks `pos` for the column of the offset it is at, and
`Utf8.codePointCount` refuses an offset inside a character where Go's
`utf8.RuneCountInString` counts the stray bytes. A step lands on the
same offsets at every `$`, `"` and newline, since none is a byte of a
wider character. Not taken: a `Source.pos` that counts a part of a
character as Go does, which keeps the Go's line but gives Kogo's text
a rule its `Utf8` refuses everywhere else. `selfhost/out/checkcmp`
now counts a source the Kogo parser panics on as a difference, not a
skip, since the parsers' comparison is not handed `check`'s sources
and so never saw this panic.

Reopens if `Utf8.codePointCount` comes to count a part of a character.

## A `T?` and a collection's elements compare by the type's own `==` (DEV-1832), 16 Dec 2026

DEV-1819 gave a data class and a sealed interface their own `==`, but
a `T?` of one, and the elements `contains`, `distinct`, a `Set` and a
`Map`'s keys compare, still went through `rt.Equal`'s reflection: 17%
of the Kogo checker's CPU on cusoon2's port (DEV-1831). No answer
changes.

- **A `T?` is `rt.EqualBy(a, b, Pos.Equal)`**: a generic nil test that
  then calls the type's own `==`, given as a method expression, or a
  sealed interface's `Name_equal`. A bare `T` beside a `T?` takes its
  address. A `T?` property inside a data class's `Equal` is compared
  the same way. Not taken: an inline `a == nil && b == nil || a != nil
  && b != nil && (*a).Equal(*b)`, which reads each side twice and so
  needs temporaries; nor a function per type, `Pos_equalNullable`,
  one more name in the package for every type compared.
- **The emitter records each `==` it writes for the prelude**, with
  `func init() { rt.Own(Pos.Equal) }` after a data class's `Equal`
  and `rt.Own(Shape_equal)` after a sealed interface's, and the
  prelude reads it with `rt.OwnEqual[T]()`, once per call or per
  collection. So `List_Contains` and `ordered`'s walk, which every
  `Set`, `Map`, `distinct`, `distinctBy`, `groupBy`, `associate`,
  `associateBy`, `toMap` and `minus` goes through, are the two places
  mended, a sealed interface's elements among them. A generic data
  class records nothing and keeps `rt.Equal`, as does a type Go
  implements. Not taken: the prelude finding a data class's method
  `Equal` at run time, which cannot tell the emitter's from a user's
  own `fun equal`, and so changed `contains`, `distinct` and a `Set`'s
  answers for such a class; nor the emitter passing the `==` to a
  variant of each fun (`List_ContainsBy(xs, x, Pos.Equal)`), a second
  fun for each of a dozen, and emitted Go that differs by element type.
- **A data class gets its `Equal` when it is the type argument that a
  call compares, its `K` where it has one and else its `T`, of
  `contains`, `distinct`, `distinctBy`, `minus`, `toSet`, `setOf`,
  `mapOf`, `toMap`, `groupBy`, `associate` or `associateBy`**, as well
  as where an `==` compares it. Not taken: every type argument of every
  call of the prelude's, which writes an `Equal` for classes only ever
  mapped or filtered, or held as a map's values (in cusoon2's port,
  45 lines more, for `Tenant` and three others). A collection a call
  outside the list builds still compares by `rt.Equal`: the answer is
  the same, only slower.
- **Left on `rt.Equal`**: a `T?` of a plain type (`Boolean? == true`,
  `String? == String?`), a `List` property (`slices.EqualFunc` would
  serve), a `List<T?>`'s elements, and `kogo.test`'s `assertEquals`
  and `assertContains`.

Reopens if an element's type that the prelude walks shows in a profile
while it keeps `rt.Equal`, or `rt.Own`'s lookup itself does: then the
emitter passes the `==` in.

## A small table under a data class key holds no map (DEV-1840), 16 Dec 2026

Reversed by "The self-host and the tables are cut" (DEV-1841), 16 Dec 2026, below.

The checker makes about 171,000 tables under a data class key in one
check of cusoon2's port, most of a few keys, and each made a Go map it
barely used (DEV-1837). Such a table now holds a nil map while it has
eight keys or fewer and finds a key by `==` over them; the put of the
ninth makes the map from the eight. No Kogo source and no emitted Go
moves.

- **Eight.** Measured against four and sixteen on the Kogo checker over
  the port: medians of 435.6, 436.8 and 436.6 ms, against `main`'s
  477.7, within the noise of each other. Eight kept, as the trial had it.
- **`Keyed_Get` scans in its own body, over the nil map's -1.** Any
  call in it stops Go inlining it, and its `rt.Ptr` then goes to the
  heap (DEV-1837's Gotcha); a nil map's lookup answers -1, so the scan
  only overwrites a miss. The scan compares `*&key`, not `key`: with
  `key` used twice Go split it into its fields and stored it again
  before hashing, and a lookup in a large table under a key read from
  a slice took 39 ns against `main`'s 21; with `*&key` it hashes in
  place and takes 21. Not taken: the trial's `keyedFind` call, which
  stopped the inlining; an untyped pointer in place of the `any`,
  which cost more to inline, not less.
- **`Keyed_Put` is no longer inlined** (cost 141 or more against 65),
  and two funs of the checker that called a `get`, `Ctx.prelude` and a
  closure in `Ctx.declare`, went over Go's budget with the larger
  `Keyed_Get`. Neither moves anything to the heap, and the check is
  still about 45 ms faster.
- **A table under a plain key is left as it is.** The figures measured
  are of data class keys; a plain key's table finds through `index`,
  and the same change there was not tried.

Reopens if a profile shows the scan, or a data class key whose `==`
is dear enough that eight compares cost more than a map.

## The self-host and the tables are cut (DEV-1841), 16 Dec 2026

Greg, 16 Dec 2026: "Kogo IS built on Go ... So Kogo the language can
always 'bail out' to Go. From this perspective, rewriting the Kogo
compiler in Kogo is questionable. It has been an edifying exercise,
but it is 3-4 times slower and no smaller. So trying to make Kogo more
like Go so that we can do away entirely with Go is not on the agenda",
and "the simplicity of the Kogo calling model seems central to me".

- **It reverses** "kogo.table" of 12 Dec 2026 (Greg's calls of
  13 Dec), the port's go-ahead of 16 Dec 2026 (DEV-1813) and the
  changes taken for them: the Kogo parser (DEV-1669) and checker
  (DEV-1825 to DEV-1836), `Table`, `Pile`, `Cell`, the word `change`,
  and the rules `table-kept`, `table-key`, `table-in-tx` and
  `change-word`. Each such section above points here. `var-in-tx`
  stands whole.
- **The archive** is the branch `selfhost-archive`, `main` at f40917f,
  the last commit with the self-host and the tables.
- **What stays** is what any program may use: the data classes' `==`,
  DEV-1814's names, `!is`, `is` on a sealed interface and `-ext`. The
  names that came in for the self-host and nothing uses now stay too
  (Greg, 17 Dec 2026); DEV-1843 moves `Utf8`, `fromCodePoint` and the
  `unicode` names to `kogox`.
- **Shared state is the database's** (Greg, 17 Dec 2026), reached
  through a `Tx`; what the prelude keeps in memory is Go's, behind its
  own bindings, and an extension stays pure as 13.1 says. Not taken:
  13.1 letting an extension keep state of its own in Go, about 3 lines
  of spec, which brings a counter in Go called inside a transaction
  that runs again, with nothing to catch it.
- **A lambda that keeps a `var`** is a value that changes, and spec 7
  names it rather than refuse it (Greg, 17 Dec 2026): no program is
  known to write one. Not taken: a rule refusing such a lambda anywhere
  but straight in a parameter of function type, about 40 / 15, which
  would still need a sentence for a fun that takes the lambda and keeps
  it. A program found writing one reopens this.

Reopens if a program of the request shape needs changing state in
memory, as a cache or a limiter, which neither Postgres nor a binding
of the prelude's gives.

## The prelude's map is `prelude/README.md` (DEV-1842), 17 Dec 2026

The map an author is pointed at is `prelude/README.md`'s table, by
Greg's ruling of 11 Dec 2026 (DEV-1658: a reader finds what the
library has in one place), which `prelude_test.go` holds to the files.
What Greg asked for on 17 Dec 2026, that an author not pay to know
what they do not use, adds to it a column of whose meanings a
package's names carry, and section 12's rule: an author reads `kogo`'s
two files and the file of each package a file imports.

- Not taken: a second table in section 12, whose descriptions drift
  from README's, as `kogo.text`'s two already did.
- Not taken: the tested table moved into `spec.md`, about 5 / 5,
  since each tier's directory listing its own packages is the form
  `kogox` copies (DEV-1843).
- `kogo`'s two rows split the cell they shared: `kogo.kg`'s names are
  Kotlin's, `either.kg`'s Arrow's.

Reopens if `kogox`'s list is found to want the same table as
`kogo`'s.

## `kogox`: packages a program opts into (DEV-1843, DEV-1846), 17 Dec 2026

Greg, 17 Dec 2026: "I suspect over time we WILL need niche
functionality, and core Kogo need not become bloated for it", and a
part of Kogo "that can be opted into by authors on a case by case
basis and which has its own test suite". He said "Build kogox" the
same day, on the totals of `doc/plans/kogox.md`, section 5, which
holds the how. Slice 1 (DEV-1846) is `kogo`'s lookup and the checker's
`kept`; `x/` itself is slice 2's.

Greg's seven rulings, 17 Dec 2026:

1. The name is `kogox`, after `kotlinx.*` and `golang.org/x`: a
   program writes `import kogox.scan.Utf8`.
2. A directory `x/` in this repository is a Go module of its own: its
   binding files, its Go and its tests.
3. Core's `go test ./...` does not enter it. It has its own test run
   and its own CI job, which runs only when it must.
4. A program opts in twice, both visible: the import in the file, and
   the module in the application's `go.mod`.
5. Its files are bindings Kogo maintains, as the prelude's are, and
   may declare what the prelude's may (`Utf8` is an `external class`,
   which 13.1 refuses an application's extension). No marker.
6. What goes where: core holds what a program of the request shape
   needs; `kogox` what is general but outside that shape; an
   application's own extension (13.1) what is one application's.
7. `kogox.scan` is first: `Utf8` and its ten names, `fromCodePoint`
   and the three `unicode` names, moved out of `kogo.text` with their
   Go and tests. Nothing is cut. The Kotlin names the lexer wanted
   (`isDigit`, `indexOf` from an offset, `Re2.replace` with a lambda
   and the rest of `DEV-1841`'s list) stay in core.

The lead's three, 17 Dec 2026, the plan's Open:

- **`x` is pinned at Kogo's own commit.** `kogo` compares the last
  twelve digits of the two versions `go list -m` gives, and refuses a
  difference as `kogox-version`; a `replace` by a directory replaces
  both, `x` by Kogo's directory's `x`. Not taken: letting the two
  drift, with `x`'s require as a floor, which checks binding files of
  one commit with the checker of another, and shows the fault as a
  `go build` error that names nothing the author wrote. Reopens if
  Kogo tags releases, since a tag carries no commit.
- **`x/`'s job runs on a path list**: a PR that touches `x/`,
  `syntax/`, `check/`, `emit/`, `rt/`, `prelude/`, `cmd/kogo/` or
  `go.mod`, about a second on a merge check. Not taken: on `x/` alone,
  where a core change that breaks `x/` lands green; nor on every PR
  not only `.md`, which fails ruling 3's "only when it must".
- **Spec section 1 takes the third source** as the plan's section 4
  words it, which follows from rulings 1 and 4.

The plan's other answers, each with what was not taken:

- **`kogo` finds `x/` from the application's go.mod**, by `go list
  -m` in the directory it runs in, which honours `replace` and
  `-modfile`, and only when a file imports a `kogox.` package: any
  other program runs no `go` command. It downloads `x` when the module
  cache lacks it, since `go tool kogo` fetches Kogo's module alone.
  Its files are the prelude's to the checker and extensions to the
  emitter. Not taken: a second `-ext`, a third opt-in of a module
  cache's path on every build line, under whose 13.1 rules `x/scan`
  gave 16 refusals; a flag of its own, `-x <dir>`, the same path
  without the refusals; embedding the files in `kogo`, which needs
  core to require `x`, a cycle.
- **A missing module is `kogox-module`**, at each import, before the
  checker runs, from `cmd/kogo`, since `syntax` and `check` know no
  go.mod (rule 3). Not taken: the checker's `unknown-import`, which
  tells the author the package does not exist when it does.
- **`x/`'s Go may import `rt`, `prelude/kogo/...` and another kogox
  package's Go**, and its tests `syntax`, `check`, `emit` and
  `prelude`; emitted Go imports `github.com/Cloud-Limo/kogo/x/<name>`.
  Not taken: `x/` importing nothing of core, which copies
  `prelude/kogo`; an exported test harness in core for `x/`, 109
  lines core then keeps for `x/`'s sake.
- **`mise run kotlin` and `mise run leaks` do not change.** Not taken:
  teaching `kotlin` about `x/` before any kogox name takes a Kotlin
  name.
- **`kogox` promises what the prelude does**: a name is held to
  principle 3. Not taken: a lesser promise, under which an import
  would not say whether `kogox.foo.bar` means Kotlin's `bar`.
- **One predicate, `kept`**, is the checker's test for a package Kogo
  keeps, `kogo`, `kogo.` and `kogox.`, at its four places, so
  overloads by a lambda's result resolve in a kogox file and no program
  or extension takes a kogox name.

Slice 1's own calls (DEV-1846):

- `kogo` runs `go env GOMOD` before `go list -m`, to tell a directory
  in no module from one that lacks `x` and to name the go.mod in the
  message, relative to where `kogo` runs. Not taken: reading `go
  list`'s error, whose words are `go`'s and change between releases.
- An import of a `kogox.` package by an application's binding file
  (`-ext`) asks for `x` as a program's does. Not taken: the program's
  files alone, which leaves an extension's import an `unknown-import`.
- `kept` is `kogo`, `kogo.` and `kogox.`, as the plan words it: a
  package named `kogox` alone is a program's. Not taken: `kogox` too,
  a name no kogox file takes.
- Where Kogo is replaced by a directory and `x` is not required, the
  message says to require `x` and replace it by that directory's `x`,
  since there is no commit to `go get`.
- Where go.mod does not require Kogo at all, the import is
  `kogox-module` in the words section 3 gives outside a module: run
  kogo as `go tool kogo` from the module that requires Kogo. Not
  taken: `go get` Kogo, which `go tool kogo` already presumes.
- A module `go list -m` gives no object for (it leaves out what
  go.mod does not list when go.sum lacks its lines) is not required,
  whether it is Kogo or `x`. Not taken: a `read` failure, which says
  nothing an author can act on.

Reopens if a program needs a kogox package pinned apart from Kogo,
or if `go list` stops being the way an application's modules are read.

Slice 2's own calls (DEV-1847), which moved `Utf8` and its ten names,
`fromCodePoint`, `unicodeLetter`, `unicodeLower` and `unicodeUpper`
from `kogo.text` to `kogox.scan`, `x/scan`:

- `x/`'s harness, `x/internal/kgtest`, checks against the whole real
  prelude with `x`'s files added, as `kogo` hands them over, and emits
  with them as extensions. So `TestUtf8Byte` now runs on the real
  prelude, where it ran on `check`'s small test prelude with
  `text.kg` pasted in. Not taken: copying `check`'s test prelude into
  `x/`, which is core's to change.
- `x/README.md`'s test reads `x`'s files through the harness, which
  takes what `kogo` takes (no `_test.kg`, nothing under `testdata`),
  and lives at `x/`'s root, as package `x`, which holds only it. Not
  taken: a package of its own under `internal`, away from the README.
- The `isDigit` case that stays in core's `TestTextByChar` is a
  function of its own, `digits`, over `x1٣_`, with U+0663 a digit as
  `nameEnd`'s case had it. Not taken: keeping `nameEnd` in core on
  Kotlin's `isLetter`, which Kogo does not have.
- `prelude/kogo.kg`'s comment on `isDigit` names `kogox.scan` and
  `x/scan/scan.kg` but not `unicodeLetter`, so that no core file names
  the five. Not taken: `kogox.scan`'s `unicodeLetter`, as the plan's
  section 4 wrote it, which its own Done when's grep refuses.
- `doc/plans/kogox.md` still names the five: it is the record of the
  plan. Not taken: rewriting it to pass the grep.

## Kogo's merge check is its own command (DEV-1855), 17 Dec 2026

`mise run merge-check` runs what the pipeline's clerk ran for a Kogo
PR (its `linear-merge-check` at e7578f3), in its order and on its
conditions, so that a new check is a change here (DEV-1850, ruling 6).
`internal/mergecheck` tests it with a stub `mise`.

- The cusoon2 checkout comes from the environment, `CUSOON2`, and only
  a PR that changes more than `.md` files needs it; without it the
  command fails before any check, naming test-kogo. Not taken: an
  argument, or a default path, which differs between the dev VM
  (`~/Dev/cusoon2-tasks`) and a run's VM (`~/cusoon2`).
- The base is `origin/main`, as `mise run leaks` has it. Not taken: an
  argument, which no caller needs.
- Left to the caller, as fetching and merging `main` are: `mise
  install`, the `git pull --ff-only` of the cusoon2 checkout, and
  `mise run kotlin` run again on `main` to tell whether the PR is the
  cause, which needs a checkout of `main` the command does not have.
  Not taken: each inside the command.
- A failure's last line is `merge-check: fail: <check>: <why>`, the
  clerk's own `fail:` wording with the check names it used (`mise run
  testdb`, `go test`, `mise run x`, `mise run leaks`, `mise run
  kotlin`, `test-kogo`). A pass ends with `merge-check: pass`, after
  the lines the clerk quoted on a pass: kotlin's three counts and
  test-kogo's last line.

Reopens if the clerk's check changes again before it calls this one
(DEV-1864), or if a caller needs another base.

## A run's box is set up by Kogo's own command (DEV-1866), 17 Dec 2026

`mise run box-setup` does what the pipeline's wrapper did for a Kogo
run (its `kogo_setup`), and `--beside` what it did for Kogo cloned
beside a cusoon2 run (`kogo_beside`'s `mise install go`), so that a
setup step added here reaches a run with no pipeline PR (DEV-1856,
slice 1b). Nothing calls it until DEV-1856's slice 1c.

- `mise trust`, the clone and the failure policy stay the wrapper's;
  the command assumes a trusted tree. Not taken: trusting itself,
  which is the caller's call to make.
- It is called as `mise run --skip-tools box-setup [--beside]`, with
  the tree as the working directory: mise's `task.run_auto_install`,
  on by default, would install every tool `.mise.toml` pins before
  the script starts, Java and Kotlin on a cusoon2 box that `--beside`
  exists to keep them off, and a failed download there ends in mise
  with no line of ours. Not taken: `task.run_auto_install = false`
  in `.mise.toml`, which would change every Kogo task for everyone.
- A failing step's last line of ours is `box-setup: fail: <the
  command>` (mise adds its own after), exit 1, in `merge-check`'s
  wording; an argument other than `--beside` is refused with exit 2.
  Not taken: ignoring it.

Reopens if Kogo beside a cusoon2 run comes to need more than Go.

## Five refusals say what to write (DEV-1872), 17 Dec 2026

DEV-1870's read of the runs found five refusals that stood a second
round or sent their author to a lookup. Each keeps its code and its
place; nothing the checker accepts or refuses moves. Each new message
beside the one it replaces:

- `no-common-type`, the arguments of a call: "... are Int, Long?, which
  have no common type: write each Int as a Long, as 1L or n.toLong()",
  for "...: there is no Any". It now looks through `?`, as the old
  hint "write each whole number as a Long, 1L" did not. Not taken:
  the same change in the `if` / `?:` form ("the values here are"),
  which the logs did not show standing; reopen when they do.
- `type-mismatch` where two types of one declaration differ in a
  number among their type arguments, at any depth: "this is a
  List<Int> where a List<Long> is wanted: write each Int in it as a
  Long, with .toLong() where it is made", for nothing after "wanted".
  Only where the number is the one argument that differs: a
  Map<String, Int> where a Map<Int, Long> is wanted keeps the plain
  words.
  Not taken: `.map { it.toLong() }`, which fits a `List` alone.
- `arguments`, where the one function of the name is called on a
  receiver it does not take: "a String has no function drop: the one
  drop is fun <T> List<T>.drop(n: Int): List<T>", for "drop is not
  called on a String: it is ...". Where several of the name are
  declared, `no-overload` lists them, unchanged.
- `unknown-name`, a function a prelude type lacks: "a LocalDate has no
  function minusWeeks: the ones Kogo has are declared in
  prelude/time.kg", the file that declares the type. The checker holds
  no list of Kotlin's names per type for a prelude class, so it cannot
  tell a typo from a name Kogo lacks; the file answers both. A builtin
  (`String`, `Int`) has no file, and its message is unchanged. Not
  taken: listing the functions the type has, many for `String`.
- `sql-rejected` for Postgres's 42P01: "relation \"x\" does not exist:
  spell it as the schema does, or migrate the database DATABASE_URL
  names, which may not have it yet", the refusal's own words kept
  before it. Only a message beginning "relation " gets it: Postgres
  gives 42P01 for "missing FROM-clause entry" too, which a migration
  does not mend. Not taken: asking
  the database whether any migration ran, which the pass does not know
  how to tell.

Reopens if the logs show one of the five standing a second round again.

## The README's section for Rust and Go programmers (DEV-1874), 18 Dec 2026

- **Its build figures are cusoon2's port, not `examples/`.** The
  examples, 1,400 lines, build in 0.1 s warm and say nothing; the port,
  about 30,000 lines of Kogo, is the biggest program there is. Measured
  on an 8-core AMD EPYC 9B14, Go 1.27.5, modules already downloaded:
  `kogo check` 0.6 s, `kogo emit` 0.4 s, `go build` 11.7 s with an
  empty build cache, and the three 3.5 s after a one-line edit. The
  README gives those and no figure for Rust, which nothing here
  measured. "Principle 7 is precise errors, not a fast loop" stands:
  3.5 s is no faster than the Gradle loop it names.
- **Each answer points to a section, not a copy of it**: Checkability
  and No exceptions above, `spec.md` section 3 for values. Not taken:
  an example of a Go `if err != nil` beside a `.bind()`, which "No
  exceptions" already makes with Kotlin.

Reopens if the port's build, measured again, moves either README figure
by a second or more, or a Rust build is measured beside it.

## SQL written at run time is not Kogo's to run (DEV-1960), 20 Dec 2026

Greg, 20 Dec 2026: "when staff query the DB they are ... querying the
DB (somehow), not writing a Kogo program. It is possible that we want
to **facilitate** their querying with code of our own written in Kogo,
but that is a later step, iff we need it." So SQL that staff or their
agents write at run time goes through a door outside the language,
walled by the Postgres login role it connects as, and spec 10.1 stands
whole. Not taken: a way for a Kogo program to run SQL text given at run
time, which would leave `doc/design.md`'s "every statement is a
constant, checked by asking Postgres to prepare it" true of some
statements only. A staff question that earns a place in the application
is written there again as a checked query. Reopens when a product needs
Kogo code of its own to help staff query.

## A queue is imported as a val is (DEV-2075), 23 Dec 2026

- **A queue's name is declared before imports are read**, so an import
  finds it as it finds any `val`: `import cusoon.daemon.chargeCard`,
  the line the message for a name out of scope already said to add.
  Kotlin has the form, an import of a top-level `val`, so nothing is
  new to read. Not taken: a table of queues beside the one of `api`
  lists, which would say every rule of an import a second time.
- **Any file may import one, not a test file alone.** A queue's name
  has been a value in every file of its own package since `serve`, and
  an import only carries that to another package. A work list still
  names a queue with no import. Not taken: `test-only`, as an `api`
  list's import is outside a test, which would refuse in one package
  what the queue's own package may write.
- **An import that takes the name of the file's own package's queue is
  `own-import`**, as with a `val`. Before, it hid the queue in silence.

Reopens if a program outside its tests is found handing queues about.

## A refused call's `wrote()` was never a read (DEV-2075), 23 Dec 2026

The issue asked that `wrote()` count towards `unread-writes` only on a
call that was not refused. That rule already held, since DEV-1628's
entry above, and spec/16-tests.md 16.7 already says it, so nothing
changed. The evidence is a run of `main` in the review of PR 433: where
one test leaves an answered call's write unread and another reads
`wrote()` of a refused call of the same operation, the run fails, in
either order of the two. `desk.unread` in `TestCallWrote` is its test.

Not taken: failing a run that reads a refused call's list where no call
of the operation answered and wrote. No program has met that hole, it
is one of several ways an operation can pass with no test showing that
it writes, and closing it fails tests of operations that only read.
Reopens when an operation that writes is found to have passed so.

## What the check passed and a later step refused (DEV-2074), 23 Dec 2026

- **A work list's queues are steps of `import-cycle`.** The Go of a list
  names each queue's package, so a list whose queue's package imports
  the list's own passed `kogo check`, and `go build` refused it. The
  message names the list and its queues, since no line of the file says
  `import`, and says to give the list a package of its own: nothing
  imports a list, so that always opens the circle a list closes. It says
  so once however many lists are in the circle, since moving any one of
  them opens it. Where an import in the same file closes the same
  circle, the import is told. Not taken: an import required for a queue
  of another package, which would show the circle in the source but
  change every such list.
- **`x?.let { raise(it) }` is emitted, not refused.** It settles `let`'s
  `R` as `Nothing`, which the emitter refused for any fun that takes a
  function, since the function might be handed a value whose Go type
  holds `Nothing`. `let`'s block is handed `x` alone, so nothing holds
  one, and `rt.Nothing` is the block's Go result. It is Kotlin's
  meaning: the block raises, and a null `x` runs none. The rule names
  the prelude's `let`, all the issue asks for. Not taken: a rule by the
  block's shape, `(T) -> R` whose `R` is the call's own result, which is
  as sound but longer, and gives a program's own fun little, since the
  check refuses `raise` in a block passed to one (`raise-escape`); and a
  refusal in the check that says to write an `if`. Every other fun that
  takes a function is still `not-yet-emitted` where a type argument is
  settled as `Nothing`, on DEV-847.

Reopens if another form names a package that no import does, or a port
needs another fun than `let` with a block that never returns.

## A test run of named files (DEV-2069), 23 Dec 2026

- **The files are arguments after `<main>`, not a variable.** A task
  passes them on with `"$@"`, which is nothing, and so a full run,
  when it was given none. A variable left exported would reach every
  `kogo test` under it, the merge check's among them, and make each
  partial. `kogo test` hands the names to the runner in
  `KOGO_TEST_ONLY`, as it hands the test files, and sets it even when
  empty, so that one in the caller's environment does nothing. Not
  taken: the variable of DEV-2067's sketch.
- **A name is a file's path or the end of it, from a whole name on**,
  and one that names no file with a test stops the run, exit 2, before
  any test, whatever the other names match. Not taken: any part of a
  path, the sketch's, where `book_test.kg` runs `rebook_test.kg` too.
- **The last line says partial when a test failed too**, where a full
  run prints none: failures alone would read as all there are. A full
  run's line has its count before `tests ran` and ends `passed`; this
  one, `partial run, 1 of 61 test files: tests ran 4, failed 0`, does
  neither.
- **A partial run that passes exits 0.** Not taken: a code of its own,
  which a task would have to tell from a failure in the edit loop.
- **`Unread` and `Unreached` are not asked of a partial run**: they
  would fail it for what the files left out test.

Reopens if a partial run is ever taken for a full one.

## `go-name` in `kogo check`, and a typealias that builds (DEV-1079), 25 Dec 2026

Both were parked on 22 Nov 2026; this ends the named deviation from
"`kogo check` is the only gate" recorded there.

- **`kogo check` runs the emitter and keeps its `go-name` refusals**, as
  `kogo ts` and `kogo table` do, writing nothing. The Go names are the
  emitter's to make, so package `check` alone gives no `go-name` but the
  interface's `string()`: the gate is the command. It costs about 40%
  more time in each check (the lead's ruling, 25 Dec 2026: kept). Not
  taken: a copy of the naming in `check` (about 250 lines); a pass that
  writes the types alone, which could miss what `kogo emit` refuses.
  Reopen if another caller of `check.CheckWith` needs the refusal.
- **`not-yet-emitted` stays `kogo emit`'s**: a debt and no rule.
- **An alias that names a type alone stands for it** (spec 3.5): it
  builds its value, names its constants and its data object, and is
  tested for by `is`. A variant, `A.Ok`, is refused, as in Kotlin
  ("unresolved reference 'Ok'"). A
  call passes over an alias its file cannot see, so an `internal` one
  beside a public fun of its name is `internal`, as a constructor is.
  Asked of `internal typealias PRow = Row` beside `fun PRow(n: Long): Int`
  in package `b`, kotlinc 2.4.21 takes both and reads another package's
  `PRow(1)` as the alias's: "return type mismatch: expected 'Int',
  actual 'Row'", where Kogo would call the fun.
- **An alias's constructor meets a fun by the alias's file and the
  constructor's visibility** (the lead's ruling, 25 Dec 2026, which took
  back one that went by the alias's visibility). kotlinc 2.4.21 was asked
  of a public `data class Row(val n: Int)` with `private typealias PRow =
  Row` in one file and `private fun PRow(n: Int): Int` in another:
  "conflicting overloads: constructor(n: Int): Row", at the fun. It takes
  the two where `Row` or its constructor is private, unless the alias is
  in the fun's own file: "conflicting overloads: fun PRow(n: Int): Int",
  at the alias. Kogo reports each at the fun.
- **No constructor is compared as the JVM has it** (the same ruling).
  kotlinc 2.4.21 takes `fun Row(xs: List<String>)` beside `data class
  Row(val xs: List<Int>)`, and `fun PRow(xs: List<String>)` beside an
  alias of it, with no error, and a call of each reaches its own, as in
  the Go. Not taken: refusing the pair, a limit the emitter does not need.
- **An alias with a type argument or a `?` builds nothing**, though
  Kotlin builds through both: the class's own constructor would accept
  `IntBox("x")`, which Kotlin refuses ("actual type is 'String', but
  'Int' was expected"). Reopen when a port meets one.
- **An import written twice is `duplicate`, at the second** (the lead's
  ruling, 25 Dec 2026, which ends "an import without `as` repeated stays
  accepted" of DEV-1076). kotlinc 2.4.21 refuses it for a type:
  "conflicting import: imported name 'Row' is ambiguous". It takes it for
  a fun or a val, with no error, so there it is a limit of the subset.
  Not taken: refusing a type alone, where the check would ask what a name
  declares, for a repeat no file has.

## An extension named for a member of an outside type (DEV-1683), 25 Dec 2026

- **Seventeen names join `kotlinMembers`**, each for the class Kotlin
  gives it: ByteArray, Uuid, Either with `Either.Left` and
  `Either.Right` (Arrow's), MatchResult, Re2 (`Regex`, which Kogo
  names so), Decimal (`BigDecimal`), and `java.time`'s Instant,
  LocalDate, LocalTime, Duration, ZoneId, ZonedDateTime, Clock,
  DayOfWeek and `TemporalAdjuster`: 433 names. Not taken: only the six
  the issue named, which left `fun <E, A> Either<E, A>.map` and
  `val ZonedDateTime.zone` meaning two things. The prelude's other
  classes (Db, Tx, Request, Queue and the like) are Kogo's own and
  have no class of Kotlin's to read.
- **A Java class's functions are read by kotlinc's reflection**, as a
  Kotlin class's are, since Kotlin renames some: `BigDecimal` is a
  `Number`, whose `longValue()` is `toLong()` in Kotlin, so kotlinc
  calls the member for `fun Decimal.toLong()` and the extension for
  `fun Decimal.longValue()`. The same holds of Int, Double, Float,
  Short and Byte, and `toChar` is a member too. Not taken: the JVM's
  reflection for the functions, which had those 13 names wrong.
- **A Java class's properties are read by the JVM's reflection**,
  since kotlinc's lists none for a getter: `x` for each `getX()` of no
  parameter and `isX` for each boolean `isX()`. kotlinc 2.4.21 on
  JDK 21 calls the member for `val LocalDate.year`,
  `val Duration.isZero` and `fun LocalDate.getYear()`, and the
  extension for `fun LocalDate.year()` and `val Decimal.scale`
  (`scale()` is no getter). Left out, as Kotlin calls the extension: a
  static (`fun LocalDate.of`), Object's methods (`getClass`, `wait`,
  `notify`), and for DayOfWeek what every enum has
  (`getDeclaringClass`, and `name` and `ordinal`, which are already
  Enum's). The generator stops at a getter whose name begins with two
  capitals, which Kotlin lowers by another rule; none has one today.
- **A Kotlin class's members are the public ones**: `Regex`'s private
  `nativePattern`, `_options`, `readObject` and `writeReplace`, and
  `Uuid`'s internal `mostSignificantBits` and `leastSignificantBits`
  and its two private ones, are out, since Kotlin calls the extension
  there. The first dozen types' lists did not change by it.
- **The list is the JDK's as well as Kotlin's**: made on JDK 21, it
  lacks what a later JDK adds (`Instant.until(Instant)`), as the
  first dozen's already did for `String` and `List`.
- **A prelude type is one that is not the application's**, the test
  `this-member` uses, where `extension-member` asked for a built-in or
  a type of package `kogo`: `kogo.time`'s were neither. A prelude's
  enum is told against Enum's list and its own name's (DayOfWeek's
  `plus`), and a program's own `data class Decimal` against neither.
  `componentN` is told by any data class's own properties, a prelude's
  too (`kogo.mail`'s `Address`), since the lists hold only Kotlin's
  and the JVM's classes.
- **No member is added to the prelude**: cusoon2's port and the
  examples trip no new refusal, so nothing calls one that is lacking.
- **`this-member`'s list is not changed**: `receivers.kt` reads no
  `isX()` as a property (`isLeapYear` in a `LocalDate`'s extension),
  which is another check's gap and not this issue's.

Reopens if a port needs one of these names, or the JDK or Arrow moves.

## Three more forms Kotlin reads as a member (DEV-2119), 25 Dec 2026

- **`receivers.kt` reads a Java class's functions by kotlinc's
  reflection**, as `members.kt` does since DEV-1683, and its
  properties by the JVM's: `x` for each `getX()` and `isX` for each
  boolean `isX()` of no parameter. Decimal gains `toByte`, `toChar`,
  `toDouble`, `toFloat`, `toInt`, `toLong` and `toShort` and loses
  the six `xValue` names Kotlin hides; LocalDate gains the property
  `isLeapYear`, and Duration `isNegative`, `isPositive` and `isZero`.
  No other list moved. Not taken: a list by hand for Decimal beside
  the JVM's reading, which would be right for one class only.
- **`invoke` is refused on a bare type parameter too**, `fun <T>
  T.invoke()`, as every other member's name is there: with it
  declared, kotlinc 2.4.21 still calls the function for `f.invoke()`.
  Not taken: the function type alone, which the issue named.
- **`invoke` is refused whatever its parameters**, so `fun ((Int) ->
  Int).invoke()` is too, though Kotlin calls that extension for
  `f.invoke()`: refusal by name on any signature is DEV-1220's.

Reopens if Kogo comes to call `invoke` on a function by name, or the
JDK moves.
