# The Kogo way: how an application is built

What an application in Kogo is made of and how it is changed, so that
every one reads the same to a person or an agent who has seen another.
Greg ruled on each rule here on 10 Dec 2026 (DEV-1637), or earlier
where a date says so. Most are conventions, kept by the Code review; a
few are checked, and "What holds what" at the end says which.

It is a first draft, to be tried three ways: its rules run over
cusoon2, and two applications built to it. Each may change it.

cusoon2 is the worked example throughout. It got its shape from the
Kotlin it was ported from; an application begun in Kogo has only this
document.

## The givens

- Postgres holds the data. Kogo, compiled to Go, is the server.
  TypeScript and React are the browser's side, and the calls between
  them are typed by `kogo ts` (spec 15.6).
- One application owns one database, and the two are coupled on
  purpose. No layer hides the tables from the rules or the rules from
  the tables.

## Schema

- **Postgres holds what is true of the data; Kogo holds what is
  decided** (Greg, 25 Nov 2026). A fact that would hold whoever wrote
  the row is the schema's: `NOT NULL`, `UNIQUE`, `CHECK`, a foreign
  key, a generated column. Whatever decides stays in Kogo: a price,
  who may act, what happens next, the words a user reads, anything of
  time or an outside service.
- **A table's key is a uuid `id`.** A natural key, as a nickname, is
  a unique column, so that it can change.
- **A column is null where "none" is the truth.** No value stands in
  for none, as 1900-01-01 for no date.
- **No trigger, and no function with a branch, without Greg's word.**
  Row-level security is the one exception (`doc/gates.md`, "Postgres
  beneath").

## Migrations

- **Numbered SQL files, forward only**, applied in order at a deploy,
  with the program stopped. A few seconds down at a deploy is
  accepted, so a migration need not work with the program before it.
  There is no migration back: a bad one is mended by the next, or by
  restoring.
- **A migration that rewrites data is run on a copy of production
  before it is deployed.**
- **A migration commits with what is written from the schema**: the
  TypeScript of `kogo ts` and, once `kogo schema` is built (DEV-1632),
  `schema.kg`. The application's checks write each again and fail
  when `git diff` shows a change.
- **Where two PRs take one number, the later renumbers.**
- **A migration that needs a person's judgement has no form of its
  own.** Where the rows are few, the mapping is written into the
  migration as SQL and read in the PR. Where they are not, it is two
  ordinary changes: a column that may be null with a page to fill it,
  then a migration that forbids null and fails while a row has none.

## Types

- **A class named for its table is the whole row, read with `select
  *`** (spec 10.3). Any other class is named for what it is for and
  lists its columns: `School` is the row, `FeeLine` a line of a
  report.
- **A row class never crosses the wire.** What the database holds and
  what the API answers are two different things. An operation takes
  and answers classes named for their purpose, so a column added to a
  table reaches no browser, and no browser sets it, until someone
  writes it into such a class.

## Rules

- **A subject's rules and its SQL are in one file.** There is no
  repository layer and no model apart from the tables.
- **Plumbing is apart from rules.** Each outside service has one file
  where its calls are made and their answers read. A function that
  decides takes values of the application's own: never a `Json`, an
  `Http` or a `Request`.
- **A constraint Postgres refuses is a bug**, and stays a panic (spec
  8, 10.6). It is never the way a user is told.
- **A constraint on a column a caller sets has its `ensure`**, with
  the words the user reads, before the write, and a test that sends
  the value it refuses. All three come in the PR that adds the
  constraint. So such a rule is written twice, in Postgres and in
  Kogo, and never a third time.
- **The browser decides no rule.** It shows the refusal the server
  gives.

## Tests

How a test runs is the language's (spec 16): a real Postgres, a copy
of the database for each committing test, the program's own commits,
a stand-in server for each outside service. What a test checks is the
application's, by the rules Greg set for cusoon2 on 7 Dec 2026 from
the review of its tests (DEV-1609), carried here on 10 Dec:

1. **No coverage figure.** The measure is bugs planted by hand and
   counted.
2. **A test's sentence says its rule**, and a new test is seen to
   fail without its fix.
3. **An operation is tested as the server runs it**: through its
   list's row, in a committing test (16.5).
4. **An operation that writes has one test of what it leaves on each
   of its main paths**, `wrote()`, and no more; its other tests keep
   to their own point. A refused call wrote nothing, which
   `refused()` holds. With `test.Unread` set, the run fails for an
   operation whose writes no test read (16.7). A list is read against
   the rule, line by line, never pasted from a failure.
5. **Each list has one table of every operation against every kind
   of caller**, ending in `uncalled(list)` (16.5).
6. **Each comparison has a test that stands on its limit.** A script
   moves each comparison a PR changed by one and lists those no test
   fails for; each is a test to write, or a line saying why none can
   stand there. It is cusoon2's `mise run kogo-flips` until DEV-1636
   moves it here.
7. **A test builds its own premise**, with builders, and names no
   row by an id. The seed holds reference rows alone.
8. **The clock is fixed unless a test says otherwise.**

## Front end

- **One calling layer, written by hand and typed by `kogo ts`**:
  `call` for a write, `useCall` for a read that asks again. cusoon2's
  `frontend/src/rpc.ts` is the worked example, about 110 lines.
- **A call ends one of three ways**: an answer; a refusal, whose
  words the page shows; or a failure that is not the page's, which
  goes to the error boundary.
- **React and Vite, and Playwright for tests.** Nothing joins them
  without a decision.
- **A page is built by hand.** Nothing holds a page to a table's
  columns.
- **One smoke test an application**: sign in, load a page, make one
  write, see it. **One Playwright test for each page that writes**:
  fill it, save, see the result, and see one refusal shown. A page
  that only reads has none.

## A change

One PR carries the whole of a change: the migration, what is written
again from the schema, the Kogo and its tests, the page and its test.
Nothing lands half of one.

## What holds what

| Rule | Held by |
| --- | --- |
| SQL fits the schema; a `select *` fills its row class exactly | `kogo check` (spec 10) |
| The TypeScript is the lists' as they are | CI: `kogo ts`, then `git diff` |
| `schema.kg` is the tables' as they are | CI, once `kogo schema` is built (DEV-1632) |
| No row class crosses the wire | the Code review, until DEV-1632 has `kogo check` refuse it |
| A page calls only what a list serves, with its types | `tsc` |
| An operation's writes are read by a test | `kogo test`, with `test.Unread` |
| Every operation is in its list's table of callers | the test, by `uncalled` |
| A limit has a test | the Code review, by the flip script |
| Everything else here | the Code review |

## Not yet decided

- **Where an application's files lie**: its migrations, its Kogo, its
  front end, its `main`.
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
