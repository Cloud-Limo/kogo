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
- `decisions.md` records each choice with its reason and what reopens it.
  Add to it whenever you choose something the spec or the issue did not.
- `doc/design.md` is the design: principles, pipeline, the SQL pass.
- `doc/roadmap.md` is the order of the work left to cusoon2's
  release, operator money among it, with the reasons, and the record
  of how cusoon2 moved onto Kogo.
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
   for secrets.
2. Refuse features the task does not need. Every line costs, tests
   included; give sizes (code / tests) with any proposal, in lines
   and never in days: agents write all of Kogo, and a guess in days
   assumes a person. Where time matters, give the pace the git log
   shows, and name apart what that pace does not shrink: Greg's
   calls, and a cost that lasts after the work lands.
3. Each component (SQL pass, parser, checker, emitter) is a separate Go
   package with its own tests, usable without the others.
4. Errors are machine-readable (file, line, column, code, message) and
   say what to change.
5. A change to the language changes `spec.md`, or the `spec/` file of
   the form it touches, in the same commit; a change to a prelude
   package changes its file's comments in the same commit.
6. Test what the language promises. See each new test fail with its
   fix taken out, never the old test run against the new code, and say
   how under Verified. A change does not loosen a test or a check in
   order to pass (an assertion, a lint, a CI step), unless the
   handoff's Decided says so and why.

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
  and the clerk: never edit, commit or switch branch there, and never
  work in another issue's worktree.
- **Who merges.** Kogo: the clerk, and no other session. After Code
  review and Fix it reads the fixes and runs the checks the pipeline's
  `doc/clerk.md` names. It merges when every one passes and nothing is
  Open, and otherwise hands the PR to the lead. Greg does not review
  Kogo's PRs on GitHub: review is the Code review step.

`.claude/settings.json` turns off the harness's own attribution.
Nothing but you holds a commit to the steps' rules: Kogo has no git
hooks and wants none, though cusoon2 has them.

- Go is pinned in `.mise.toml`; run it as `mise exec -- go ...`. Prefer
  a dependency release at least seven days old.
- Postgres 18 runs in this VM; `sudo -n -u postgres psql` is the
  superuser. Tests use their own database and a schema kept in this repo:
  `mise run testdb` creates it. Always run `mise exec -- go test
  -count=1`, since Go's test cache sees neither the Go a test builds
  against nor the database: while iterating, on the packages touched,
  with `./emit/... ./cmd/kogo/...` too whenever `rt`, the prelude's Go
  or the schema changed; before the handoff, `mise run testdb` and then
  `./...`. Each worktree `kogo-dev-NNN` has its own database,
  `kogo_test_NNN` (`.mise.toml`).
  `cusoon` and `cusoon_b` belong to cusoon2's two stacks and are
  re-created all the time. Reading them is fine; for anything that
  writes, cleans or migrates, use a database of your own and pass its
  name explicitly. Writing to one by mistake loses nothing that matters,
  though it can break a test run in flight there: say so in your step's
  comment and carry on.
