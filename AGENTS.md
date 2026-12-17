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
- `doc/roadmap.md` is the order of the work that moves cusoon2 onto
  Kogo and then continues operator money, with the reasons.
- `doc/porting.md` is how a port of a Kotlin module stays close to it
  and is checked against it: read it before porting.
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
   package changes its file's comments in the same commit, and a new
   package adds its row to `spec.md` section 12's table.
6. Test what the language promises. See each new test fail with its
   fix taken out, never the old test run against the new code, and say
   how under Verified. A change does not loosen a test or a check in
   order to pass (an assertion, a lint, a CI step), unless the
   handoff's Decided says so and why.

## Workflow

Kept the same as cusoon2's `AGENTS.md` between the markers below, but
for Where a step works and Who merges; change both in the same day's
PRs.

`lin X` below is short for `mise -C ~/Dev/cusoon2-tasks run linear-X`,
a cusoon2 checkout kept on `renew` for these tasks alone: other
sessions switch branches in `~/Dev/cusoon2`, and the tasks go missing
with them. Since DEV-1261's switch on 26 Nov 2026 `lin` posts as the
Linear app "Cloud Limo VM", from `~/.config/linear_vm_app`, and Greg's
personal key is to be revoked.

<!-- Workflow, shared: begin -->
Linear holds the state of every piece of work and GitHub holds its
code. The PR holds each step's comment in full, and the issue the
first line of each, which is all the board shows, with the PR's
address in Linear's review view under it. An issue goes Todo, In
Progress, In Review, Done, and the first line of its newest event
says what happens next. An event is a comment that begins with a word
of cusoon2's `doc/plans/pipeline-events.md`, section 5, and a colon;
any other is a note, which no reader takes for a step. A session
posts an event with `lin step DEV-NNN < comment.md`, which refuses a
first line that does not fit its word's form, posts the whole where
the word says and its first line on the issue, and does what goes
with the word; a note goes with `lin comment`. Each step
below can run in Zed, as an async run or as a local run, in any mix.
So whatever a later step needs is on the issue, the PR or the pushed
branch, never only in a session or a worktree.

A time said to Greg or written in a comment is Sydney's, as
`2026-12-12 21:00`, and carries no zone; a time in UTC is always
marked `UTC` or ends in `Z`.

One lead, started in `~/Dev/kogo`, directs the work of both
repositories. Kogo's issues are in the Linear project Kogo and its PRs
go into `main`; cusoon2's are in Cloud Limo Relaunch and go into
`renew`. Both are in team DEV.

- **Where a step works.** Kogo: a worktree per issue,
  `~/Dev/kogo-dev-NNN`, with `<where>` `kogo-dev-NNN`. Pickup makes it,
  or `lin local` before it: `git -C ~/Dev/kogo fetch origin`, then `git
  worktree add -b <branch> ~/Dev/kogo-dev-NNN origin/main`; a later
  step that finds it missing fetches and makes it from
  `origin/<branch>`. `~/Dev/kogo` stays on `main` for Greg, the lead
  and the clerk: never edit, commit or switch branch there, and never
  work in another issue's worktree.
- **Lead, Clerk, Guide.** "Lead" and "Clerk DEV-NNN", said in
  `~/Dev/kogo`, and "Guide DEV-NNN", said in the repository the design
  is about, each start the session of that name: read Kogo's
  `doc/lead.md`, `doc/clerk.md` or `doc/guide.md` and follow it. No
  other session needs those files. `lin clerk` says "Clerk DEV-NNN" at
  each step's comment, so no session reports a step back. What each of
  the three does is in Kogo's `doc/pipeline.md`, with whatever else
  only they act on: a bullet below that names it says when to read it.
- **Reading with Greg.** A session Greg starts to be talked through a
  PR, an issue or the code, and that is no step, lead, clerk or guide,
  changes nothing and starts nothing. What comes up that someone must
  act on is not left in the session or in a file: it goes on the
  board on Greg's word, "File that" or "Comment that", or he asks the
  session to decide which. On that word, read Kogo's
  `doc/pipeline.md`, Reading with Greg, for the form of each.
- **Search.** Before treating a question about an outside service, or
  one that sounds answered before, as open, run `lin search "<words>"`:
  evidence is in Linear's comments, where no grep finds it.
- **Outside reports.** A report to an outside project, a bug in a
  library or a service, goes out under Greg's name, and he posts it.
  A run finds where it goes and whether it is known, and drafts it in
  a short plain paragraph, as a person would write it, with nothing of
  ours in it; Greg refines it and sends it by hand. No session posts
  one.
- **File.** New work is an issue, filed with `lin file` as Kogo's
  `doc/pipeline.md`, Filing, says: read it first. File what you find
  worth doing; nobody screens issues first.
- **Pickup.** "Pickup DEV-NNN" is `lin pickup DEV-NNN <where>`, with
  `<where>` as Where a step works says: read its output and start
  there, on the branch that output gives.
- **Decide.** Make the calls the issue and the plan or spec left open
  and record each, with the alternative not taken, under Decided in
  the handoff and where the repository keeps them (Kogo's
  `decisions.md`, the plan a cusoon2 issue links): Decided is what
  Greg reads first. A choice that changes what the product or the
  language is, or how its parts fit, is not yours: leave it open and
  name it in the handoff's Next step.
- **Handoff.** Commit, push with `git push -u origin HEAD` and open
  a PR into the repository's main line with `gh pr create --base
  <main or renew>`. Write one comment: the first line `Handoff: <PR
  url> · <branch>`, then Landed / Verified / Decided / Next step /
  Gotcha. Post it with `lin step DEV-NNN < handoff.md`, which puts it
  on the PR, its first line on the issue, and moves the issue to In
  Review; print it, and stop. A PR that outgrows its Budget, or adds
  what the Scope did not name, says so in the handoff.
- **Code review.** "Code review DEV-NNN": `lin show DEV-NNN` and take
  the PR and branch from the newest Handoff; its text is on the PR.
  Work as Where a step works says, on the branch fast-forwarded with
  `git pull --ff-only`, or made from `origin/<branch>` when missing.
  Read the whole diff against the issue and this file (in Kogo,
  `spec.md` too), and run the tests. Change no code. Write one
  comment: the first line `Review: <PR url> at <sha> · N fix, N won't
  fix, N question`, then a numbered list. Each item is a **Fix** (what
  is wrong, the change, its size as code / tests), a **Won't fix** (one
  line: the finding and why it stays) or a **Question** (a choice that
  is Greg's or the lead's: the options and which you lean to). Post it
  with `lin step DEV-NNN < review.md`, print it, and stop.
- **Fix.** "Fix DEV-NNN": in the same place, fast-forwarded or made as
  in Code review when missing, make every Fix of the newest Review,
  read on the PR, as further commits. A `Ruling:` comment after it, on
  the PR too, answers its Questions and overrides the Review where
  they differ, a Fix included. Rewrite the PR description if the work
  moved. Push. Write one comment: the first line `Fixed: <PR url> at
  <sha>`, then what was done for each numbered item, and under
  **Open** any Question without a Ruling and any choice the fixes
  raised. Post it with `lin step DEV-NNN < fixed.md` (it stays In
  Review), print it, and stop. Do not merge: see Who merges.
- **Who merges.** Kogo: the clerk, and no other session. After Code
  review and Fix it reads the fixes and runs the checks `doc/clerk.md`
  names. It merges when every one passes and nothing is Open, and
  otherwise hands the PR to the lead. Greg does not review Kogo's PRs
  on GitHub: review is the Code review step.
- **Async runs.** A run has no Linear access and its clone is its
  worktree; Kogo's `doc/pipeline.md` says how one is started.
  Write the step's comment, in full, as the run's `answer.md`, and post
  it with `agent-step < answer.md`: it refuses a first line that does
  not fit its word, as `lin step` does, and posts on the PR the line
  names with the run's marker line last. The wrapper posts on the
  issue the first line and the PR's address in Linear's review view
  when the PR has that text, and `answer.md` whole when not: what an
  interrupted run leaves behind. Its own comment begins `Answer:` for
  a run that is no step, `Failed:` for one that ended with no answer.
  A review or fix run leaves its tree clean: whatever is left is
  pushed to the PR's branch. No run merges.
- **Local runs.** A step that needs this VM, a stack or the other
  repository runs here as a headless session, which `lin local`
  starts as Kogo's `doc/pipeline.md` says. It ends with its step's
  comment as any session does; one that ends without it is handed to
  the lead.
- Never rebase or force-push a pushed branch: reviews hold its shas.
- A PR description is three parts and nothing else: one or two
  sentences of what it does, verb first, carrying "Fixes DEV-NNN"; one
  or two of why, in plain words; bullets for the major pieces only.
  What and why are the issue's, updated where the work diverged.
  Verification goes in the handoff comment, not the description. When
  more work lands on the branch, rewrite the description; don't append.
- Commit subject <= 50 chars, body lines <= 72, with a short body saying
  why.
- No AI attribution anywhere: no AI Co-Authored-By trailers, no
  "generated with" lines in commits, PR bodies, PR comments, issues or
  Linear comments.
<!-- Workflow, shared: end -->

`.claude/settings.json` turns off the harness's own attribution.
Nothing but you holds a commit to the rules above: Kogo has no git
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
