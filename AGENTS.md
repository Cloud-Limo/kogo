# Agent instructions

Durable rules for coding agents working on Kogo. Project state (scope,
progress, next steps) lives in Linear, project "Kogo", team DEV.

## What this is

Kogo is a small language in Kotlin's syntax that compiles to Go, for one
shape of program: request in, rules, SQL, response out, on Postgres. Greg
is building it because he wants to; do not argue whether it is practical.

- `spec.md` and `spec/` are the whole language: `spec.md` holds what
  every author needs and a map, and `spec/` a file for each of the
  language's own forms (bindings, operations, tests, commands), which
  keeps its section's number. `prelude/*.kg` is its library's
  reference: each package's declarations, with its rules in the
  comments beside them. `examples/` are programs in it.
- `decisions/` records each choice with its reason and what reopens it,
  a file an issue, `decisions/DEV-NNN.md`, which a later PR of the issue
  adds to. `decisions.md` is the record up to 28 Dec 2026: add
  nothing to it. Look an entry up in both, since either alone misses some:
  `grep -rn "<word>" decisions.md decisions/`.
  Record a choice that changes what the language or a prelude package
  takes, refuses or means, or one a later session would undo for want of
  its reason; any other stays in the Handoff's Decided.
  A PR that reverses an entry, or makes its reopen condition true,
  deletes that entry, or the part of it that no longer stands, and the
  new entry says in a line what it replaced and why; git keeps the old
  text.
- `doc/design.md` is the design: principles, pipeline, the SQL pass.
- "The roadmap" is cusoon2's `doc/roadmap.md`: the order of the work
  left to its release, and the record of how it moved onto Kogo.
- `doc/porting.md` is how a port of a Kotlin module stays close to it
  and is checked against it, its rules drawn from cusoon2's finished
  port: read it before porting.
- `doc/way.md` is how an application in Kogo is built: its schema,
  migrations, types, rules, tests and front end. Read it before
  beginning one, or changing one that was begun in Kogo.

## Rules

1. The eight principles in `doc/design.md` settle design questions. The
   two that bite most: Postgres is the type checker for SQL (never
   re-implement SQL typing), and nothing specific to cusoon2 enters this
   repo's code or tests. Kogo is public: docs may use cusoon2 as the
   worked example, but no secrets, personal data, prices or commercial
   terms go anywhere, PR comments included. `mise run leaks` looks
   for secrets. Once you have committed and before you push, run it.
2. Refuse features the task does not need. Every line costs, tests
   included; give sizes (code / tests) with any proposal.
3. Each component (SQL pass, parser, checker, emitter) is a separate Go
   package with its own tests, usable without the others.
4. Errors are machine-readable (file, line, column, code, message) and
   say what to change.
5. A change to the language changes `spec.md`, or the `spec/` file of
   the form it touches, in the same commit; a change to a prelude
   package changes its file's comments in the same commit.
6. Test what the language promises.

## Workflow

The steps every session follows are the pipeline's, the same for every
repository: read `../pipeline/steps.md` before anything else, and
follow it. What differs here:

- **Where a step works.** Kogo: a worktree per issue,
  `~/Dev/kogo-dev-NNN`, with `<where>` `kogo-dev-NNN`. Pickup makes it,
  or `lin local` before it: `git -C ~/Dev/kogo fetch origin`, then `git
  worktree add -b <branch> ~/Dev/kogo-dev-NNN origin/main`; a later
  step that finds it missing fetches and makes it from
  `origin/<branch>`. `~/Dev/kogo` stays on `main` for Greg, the lead
  and the poller: never edit, commit or switch branch there, and never
  work in another issue's worktree.
- **Who merges.** Kogo: the poller, and no session: only a PR whose
  Code review, check (`mise run merge-check`, in a run) and, unless
  that review was clean at the PR's head, Read it launched
  itself, the last two passed at that head (the pipeline's
  `doc/pipeline.md`, The poller). What does not pass it hands to the
  lead. Greg does not review Kogo's PRs on GitHub: review is the Code
  review step.

`.claude/settings.json` turns off the harness's own attribution.
Nothing but you holds a commit to the steps' rules: Kogo has no git
hooks and wants none, though cusoon2 has them.

- Go is pinned in `.mise.toml`; run it as `mise exec -- go ...`. A Go
  dependency has no cool-down. One that cusoon2 links too, or a higher
  `go` line, moves in cusoon2's `kogo/go/go.mod` first, which is what
  production builds from, then in Kogo's root and `x/`: the merge check's
  `test-kogo` fails a Kogo that moved first.
- Postgres 18 runs in this VM; `sudo -n -u postgres psql` is the
  superuser. Tests use their own database and a schema kept in this repo:
  `mise run testdb` creates it. Always run `mise exec -- go test
  -count=1`, since Go's test cache sees neither the Go a test builds
  against nor the database: while iterating, on the packages touched,
  with `./emit/... ./cmd/kogo/...` too whenever `rt`, the prelude's Go
  or the schema changed; before a Pickup's handoff, `mise run testdb`
  and then the same on the packages the diff touched, and `mise run
  kotlin` for a diff that touches `kotlin/`. Not `./...`: the review's
  machine runs `mise run merge-check` before its model starts, and the
  poller checks `main` after the merge. A Fix runs the same. Each
  worktree `kogo-dev-NNN` has its own database, `kogo_test_NNN`
  (`.mise.toml`).
  The VM's other databases are not Kogo's: reading them is fine, but
  for anything that writes, cleans or migrates, use a database of your
  own and pass its name explicitly. Writing to another by mistake can
  break a test run in flight there: say so in your step's comment and
  carry on.
