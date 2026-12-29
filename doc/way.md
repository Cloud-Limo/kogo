# The Kogo way: how an application is built

What an application in Kogo is made of and how it is changed, so that
every one reads the same to a person or an agent who has seen another.
Each rule here is Greg's: ruled on 10 Dec 2026 (DEV-1637, revised
the same day by DEV-1644, after a reading of cusoon2) and on 11 Dec
(the Conduit sketch, DEV-1641), ruled earlier where a date says so,
or carried over from cusoon2's `AGENTS.md` where it says so.
`decisions.md` has what was not taken for each. Most are
conventions, kept by the Code review; a few are checked, and "What
holds what" at the end says which.

It is a first draft, to be tried three ways: its rules run over
cusoon2, and two applications built to it. Each may change it.
A rule earns its place by Greg's tests: every application meets it,
and no spec section, prelude comment or example already shows it (if
one does, no words); it states the general choice, not one instance,
and what it makes simpler; where cusoon2's habit is sound it
describes that habit rather than making cusoon2 an exception; and it
points into no file of cusoon2's, which a public reader cannot open.

cusoon2 is the worked example throughout. It got its shape from the
Kotlin it was ported from; an application begun in Kogo has only this
document.

## The givens

- Postgres holds the data. Kogo, compiled to Go, is the server.
  TypeScript is the browser's side, and the calls between them are
  typed by `kogo ts` (spec 15.6).
- One application owns one database, and the two are coupled on
  purpose. No layer hides the tables from the rules or the rules from
  the tables.
- **Where files lie.** The row classes are package `<app>.schema`. A
  test file sits beside the file it tests. A table's file is under
  `tables/`. For the rest, the Conduit example's layout is the one to
  copy: `conduit/` of github.com/Cloud-Limo/kogo-examples.

## Schema

- **Postgres holds what is true of the data; Kogo holds what is
  decided** (Greg, 25 Nov 2026). A fact that would hold whoever wrote
  the row is the schema's: `NOT NULL`, `UNIQUE`, `CHECK`, a foreign
  key, a generated column. Whatever decides stays in Kogo: a price,
  who may act, what happens next, the words a user reads, anything of
  time or an outside service. A view decides nothing either: it holds
  no length of time, price or rate, and does not read Postgres's
  clock. **No column has a default: the program writes every value**,
  a time from the clock it is handed, and `kogo check` refuses an
  insert that leaves a required one out. An application that inherited
  defaults keeps them, each excused by name in its check.
- **A table's key is what makes a row the only one of its kind.** A
  thing the application makes, as a booking or a person, has a uuid
  `id`, and a name it goes by is a `UNIQUE` column, so that it can
  change. A table that joins two things is keyed by their two ids. A
  log has no key. Another table points at a row by an `id`, never by
  a name the application can change. A list of plain values that
  belongs to one row, as an article's tags, is an array column of
  that row.
- **A column is null where "none" is the truth.** No value stands in
  for none: not 1900-01-01 for no date, nor `''` for no text. So a
  reader's type says whether there may be none, and `kogo check`
  holds every reader to it. A typed box crosses the wire as a
  `String`, whatever it holds, and the server reads it with its
  kind's reader, which makes a blank optional box null and refuses a
  blank required one.
- **A column's digits join the word before them**, as `address_line1`
  and `last4`, never `address_line_1`. A read fills the property
  `addressLine1` from the column `address_line1` (spec 10.3). So only
  a name against Kotlin's style, `addressLine_1`, reads
  `address_line_1`, and `kogo schema` leaves its table out (Greg, 12
  Dec 2026).
- **No trigger, and no function with a branch, without Greg's word.**
  Row-level security is the one exception (`doc/gates.md`, "Postgres
  beneath").

## Migrations

- **Numbered SQL files, forward only**, applied in order by `kogo
  migrate` at a deploy, with the program stopped. A few seconds down at
  a deploy is accepted, so a migration need not work with the program
  before it. There is no migration back: a bad one is mended by the
  next, or by restoring. It refuses an applied file that was edited, a
  file numbered below one applied, and a database ahead of the release;
  a file that begins or ends a transaction, since each is applied whole
  in one, on a connection of its own; and to run while a role other than
  its own may write its record, which fails too the run whose file
  grants it (`doc/commands.md`).
  **Views are kept whole in one file, with the functions they call**,
  applied again after the numbered files whenever it changes, so that a
  change shows as the lines that changed. Removing one is a numbered
  file, as is a change that `CREATE OR REPLACE` refuses.
- **A migration that production's rows could break is weighed
  against them first.** One habit covers two cases. A migration that
  rewrites data says how its failure was weighed: before it is
  released to production, its PR records what was considered and what
  was done about it, as a count on production, a check of its own
  result, a backup, a run on a copy, or why none is needed. A
  constraint moved into the schema has its issue say to count
  production's rows against it before it ships (Greg, 7 Dec 2026, for
  cusoon2), since a row that breaks it stops the deploy itself.
- **A rule put on rows that already exist is a migration of its own,
  with a comment on its column that says the rule in words.** Carried
  over from cusoon2.
- **A migration commits with what is written from the schema**: the
  TypeScript of `kogo ts` and the `schema.kg` of `kogo schema`. The
  application's checks write each again and fail when `git diff`
  shows a change. Carried over from cusoon2, whose
  migrations commit with their regenerated jOOQ sources. The Go that
  `kogo emit` writes is not committed: each step that compiles it
  emits first.
- **Where two PRs take one number, the later renumbers.** A
  migration's number is the main hazard where two agents work at
  once: look at the highest on the main line and in open PRs before
  taking one. Carried over from cusoon2.
- **A migration that needs a person's judgement has no form of its
  own.** Where the rows are few, the mapping is written into the
  migration as SQL and read in the PR. Where they are not, it is two
  ordinary changes: a column that may be null with a page to fill it,
  then a migration that forbids null and fails while a row has none.

## Types

- **The row class is named for its table and is the whole row, read
  with `select *`** (spec 10.3); `kogo schema` writes it, in package
  `<app>.schema`. **An answer
  is named as the browser thinks of the thing**, which may be the
  table's own name. A file that holds both imports the row as
  `BookingRow`. Any other class is named for what it is for and lists
  its columns. `kogo check` holds a `select *` into a row class to
  its table: every property filled, every column used.
- **A row class never crosses the wire.** What the database holds and
  what the API answers are two different things. An operation takes
  and answers classes named for their purpose, so a column added to a
  table reaches no browser, and no browser sets it, until someone
  writes it into such a class. `kogo check` refuses an input or an
  answer that reaches a data class of the file `kogo schema` wrote
  (`wire-row`).

## Rules

- **A subject's rules and its SQL are in one file**: a statement
  lives beside the rule that uses it. When a second subject needs the
  same statement, it moves to a file named for its table, under
  `tables/`, and both
  call it. Nothing in that file decides. There is no layer of SQL
  beneath the rules, and no model apart from the tables. For now:
  Greg reviews it over time.
- **Plumbing is apart from rules.** Each outside service has one file
  where its calls are made and their answers read into values of the
  application's own. Nothing of the service's leaves that file: not
  its `Json`, its status words nor its HTTP codes. A function that
  takes an `Http` may call the service, and says so by taking it.
- **A constraint Postgres refuses is a bug**, and stays a panic (spec
  8, 10.6). It is never the way a user is told.
- **A constraint on a column a caller sets has its check before the
  write**, with the words the user reads: an `ensure`, or for a unique
  key the idiom of spec 10.6, `on conflict do nothing returning *`
  under `queryOne` for an insert and `tx.exists` for an update. It has
  a test that sends the value it refuses. All three come in the PR
  that adds the constraint. The two are not twins. The `CHECK` is the
  floor, true whoever writes the row; the `ensure` is what this
  caller is told: it refuses everything the `CHECK` would, and may
  refuse more. Where the author cannot see at a glance that it does,
  the `CHECK` is made plainer until they can. The rule is never
  written a third time. Where the box is told as the user leaves it,
  its reader holds the check, a `tx.exists`, and the save reads the
  box with it before an insert and an update alike. Two saves at once
  end in Postgres's refusal, on which the server calls the operation
  again, once, and the reader refuses in words.
- **The browser decides no rule.** It sends what a typed box holds
  as text, and shows the refusal the server gives beside the box it
  names. It checks nothing itself and changes nothing the user typed.
  Where the user must know sooner, it asks the box's reader, the fun
  the save reads it with, as the user leaves the box, and for every
  box of a form when a Save that does not itself reach the server is
  pressed. Or an answer the page already asks as they go carries the
  save's refusal, from the same function. A box says nothing until
  the user has left it or pressed Save. What is required is the server's answer, and so is what a
  caller may do to a thing, as `canCancel`, each from the same
  function the operation checks with; the page marks the box or shows
  the control, and works out nothing.
  The page learns who is signed in from an answer of the server's, as
  `me`, and keeps no session of its own.

## Tests

How a test runs is the language's (spec 16, and `doc/tests.md` for
why): a real Postgres, a copy of the database for each committing
test, the program's own commits, a stand-in server for each outside
service. What a test checks is the application's, by the rules Greg
set for cusoon2 between 1 and 7 Dec 2026, the last of them from the
review of its tests (DEV-1609, DEV-1610), and carried here as they
stand on 10 Dec. The last sentence of 5 and the last but one of 7
are Greg's of 11 Dec (DEV-1641), for an application begun in Kogo;
the end of 2 and the queues of 4 are of 12 Dec (DEV-1705), and the
last of 7 of 12 Dec (DEV-1639):

1. **No coverage figure.** The measure is bugs planted by hand and
   counted. This one is Greg's of 10 Dec, for an application begun
   in Kogo.
2. **A test's sentence says its rule**, and a new test is seen to
   fail with its fix taken out: the test against the code as it was,
   never the old test against the new code.
3. **An operation is tested as the server runs it**: through its
   list's row, in a committing test (16.5).
4. **An operation or a queue that writes has one test of what it
   leaves on each of its main paths**, `wrote()`, and no more; its
   other tests keep to their own point. A refused call wrote nothing,
   which `refused()` holds. The test main sets `test.Unread = true`
   from the application's first test, and names in `test.Unlisted`
   what no operation decides, so the run fails for an operation or a
   queue whose writes no test read (16.7); and it sets
   `test.Unreached = true` beside it, so the run fails for an
   operation no test called through its row (16.5). A list is read
   against the rule, line by line, never pasted from a failure.
5. **Each list has one table of every operation against every kind
   of caller**, ending in `uncalled(list)` (16.5). An operation open
   to every caller, or one that reads only the caller's own and takes
   nothing, may be named beside the table with its reason in place of
   a row; `uncalled` is held against the table and the names
   together. A builder's call counts as a call. So `uncalled` shows
   only an operation the whole test forgot; that each operation has
   a row for each kind of caller is read in the Code review.
6. **Each comparison has a test that stands on its limit.** A script
   moves each comparison a PR changed by one and lists those no test
   fails for; each is a test to write, or a line saying why no test
   can or need stand there. The script is Kogo's `flips/flips.py`
   (`doc/commands.md`, Flips), which the Code review runs.
7. **A test builds its own premise**, with builders, and names no
   row by an id but a reference row of the seed. The seed holds the
   reference rows and the people the tests act as, and nothing a test
   is about. Where the application has sign-up, its people are made
   by a builder that signs up, not kept in the seed. Where it has no
   sign-up, its people are made by the command an operator makes them
   with, which a builder calls.
8. **The clock is fixed unless a test says otherwise.**
9. **Arithmetic on money is tested over its whole range.** Beside the
   known answers, one test loops upward over every small amount, so
   that its first failure is the smallest, and asserts what must
   always hold: that the parts sum to the whole and, since a part
   that is the rest makes any sum hold, that each other part is
   less than a cent from its exact share. This one is Greg's of
   26 Dec 2026 (DEV-2148). The sum's loop:

   ```kotlin
   for (cents in 0L..100000L) {
       for (percent in 0..100) {
           assertEquals(cents, split(cents, percent).sum(), "$cents at $percent")
       }
   }
   ```

## Front end

- **One calling layer, written by hand and typed by `kogo ts`.**
  Every call to the server goes through it: a `POST` of JSON, with
  `Content-Type: application/json`, to the operation's name under the
  list's path (spec 15.5). A 200 holds the `Outcome` of 15.6, `ok` or
  `refused`; any other status is a failure. It is usually two
  functions: one makes a call once, and one asks again when its input
  changes, and so is only for what is harmless to repeat. An outside
  service's own browser library, as a card field or a map, calls its
  service directly. The Conduit example's `web/src/api/call.ts`, about
  60 lines, is the worked example.
- **A call ends one of three ways**: an answer; a refusal, whose
  words the page shows; or a failure that is not the page's. A
  failure goes to one place the application wires once, which tells
  the user. A page catches nothing and routes nothing.
- **A package joins the front end by a decision the application
  records, with its reason.**
- **A page is built by hand.** Nothing holds a page to a table's
  columns.
- **One smoke test an application**: sign in, load a page, make one
  write, see it. Beyond it, **a page that writes should have one
  browser test**, as Playwright's: fill it, save, see the result, and
  see one refusal shown; one test a page, not one a button. This is a
  lean and not a rule. Browser tests are slow, and the speed of CI
  comes first: write one where a failure would cost money or go
  unseen. A page that only reads has none.
- **The application's CI runs every browser test it has.** The one
  exception is a test that needs an outside service's real answer, as
  a card charged in its sandbox: it runs by a task of its own, and its
  first lines say why.

## Go

**Kogo decides and Go hosts** (Greg, 12 Dec 2026). Kogo holds what
touches the database, what acts outside, who may act, and every
business rule. Go holds the process, the socket, its limits and its
drain, the pool, a handle for each outside service, and pure
computation where Go is clearly simpler.

The limit on a body is Go's, set for a whole list: `MaxBody`, 64 KiB
unless `main` raises it. **A list with a larger limit names a check
that asks for a login**, as cusoon2's photo list does. The server reads
the body, runs the list's check, parses the body, then runs the gate: a
gate alone lets a stranger's body take many times its size in memory.

Kogo and Go meet three ways, and only these:

1. **Kogo calls Go** through a binding file, an extension (spec
   13.1): values in, a value out.
2. **Go serves Kogo** by naming a list Kogo declares, an `api`, a
   `commands` or a `work`, and handing it to the prelude's runner.
3. **Go hands Kogo its tools**: the environment's handles, the clock,
   the settings, the id maker.

A fourth, Go calling a Kogo fun by its emitted name, is what the rule
refuses. **An application's Go names a list, an environment and the
settings, and never a fun**, as a program's code never names a Go
symbol (spec 13). A list's name brings its operations: a route calls
one by its `_op` value, with an input built by the emitter's chain
(`doc/gates.md`). A `val` Kogo declares, which `main` reads to make a
handle or the environment, is marked `@ForHost` and may be named.

The compiler holds the rule. `kogo emit` writes the program under
`<out>/internal/` and one package at `<out>` of what Go may name
(spec 13.2), so `main`, its Go tests and the test main import that
package alone, and Go that names a fun stops at `use of internal
package`. A Go test reaches what it tests through a list, as a route
does, or through the prelude. What the wall still lets through stays
the Code review's:

- the pool, which `main` opens and could query;
- a Kogo fun reached as a method of a value Go holds, as a member fun
  of a type in a `@ForHost` `val`;
- an environment written as a struct literal, where a property left
  out is its zero value: build it by its chain, never `app.Env{}`;
- Go placed inside `<out>` by hand.

When you reach for Go, it is one of these:

| You need | How |
| --- | --- |
| A pure computation, of your own or a Go library's | An extension with its binding file (spec 13.1) |
| A new outside service | A handle made in `main`, with its address, credential and timeout; the call is Kogo's (`prelude/http.kg`) |
| A request that is no browser's call: a webhook, a redirect | A route in `main` that translates, then calls an operation of an `unchecked` list through `rpc.Call` (`doc/gates.md`, "Routes that are not operations") |
| A value of configuration | A setting, Kogo's, unless it is a secret or makes a handle, which is a key of Go's. Go reads a missing key as zero, so `main` lists the keys of Go's own that must be present, and refuses to start without one |
| A tool that knows no rule of the application: a migration runner, a stand-in | Plain Go that imports no emitted package |
| Anything else | Stop: it is a question of the language, named in the handoff's Next step |

SQL that staff or their agents write at run time is no such question:
it is not Kogo's to run, since a literal cannot be built at run time
(spec 10.1), and it goes through a door outside the language, walled
by the Postgres login role it connects as, while a staff question that
earns a place in the application is written there again as a checked
query (`decisions.md`, DEV-1960).

## A change

One PR carries the whole of a change: the migration, what is written
again from the schema, the Kogo and its tests, the page and its test.
It is a habit, not a pedantry: a change too large to review as one is
split, so that each part leaves the tree whole.

## What holds what

| Rule | Held by |
| --- | --- |
| SQL fits the schema; a `select *` fills its row class exactly | `kogo check` (spec 10) |
| The TypeScript is the lists' as they are | CI: `kogo ts`, then `git diff` |
| `schema.kg` is the tables' as they are | CI: `kogo schema`, then `git diff` |
| No row class crosses the wire | `kogo check` (`wire-row`) |
| A page calls only what a list serves, with its types | `tsc` |
| An operation's or a queue's writes are read by a test | `kogo test`, with `test.Unread` |
| A refused call wrote nothing | the test, by `refused()` |
| Every operation of a list is called in its test, or named beside its table with its reason | the test, by `uncalled` |
| Each operation has a row in its list's table for each kind of caller | the Code review |
| A limit has a test | the Code review, by the flip script, `flips/flips.py` |
| A new test fails with its fix taken out | its author, who says how; measured, not checked (DEV-1705) |
| A constraint Postgres refuses is a panic | the language (spec 8) |
| Every operation is called by some test | `kogo test`, with `test.Unreached` |
| No column has a default, and no view reads Postgres's clock | the application's CI: a query of the catalog |
| A package is on the recorded list | the application's CI |
| Only the calling layer calls the server | the application's CI |
| An applied migration is never edited | `kogo migrate` |
| A migration is applied whole, and only the migrating role writes the record of it | `kogo migrate` |
| Everything else here | the Code review |

## Not yet decided

- **The shape of a list page and of an edit page.** Written down, as
  pages to copy, once a second application has three of them.
- **What of Kogo a plain application begins with**, and what brings
  in the rest: a held value (`doc/gates.md`), an `effect`
  (`doc/work.md`).
- **Words on a constraint.** `kogo check` could refuse a constraint
  of a written table that has neither words for a caller nor a line
  saying only a bug breaks it. Weighed on cusoon2's port and not
  taken (DEV-1631; `decisions.md`): it comes back if a forms
  application shows the `ensure` is often left out.
