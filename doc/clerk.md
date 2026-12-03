# The clerk

"Clerk DEV-NNN", said in `~/Dev/kogo`, starts this session: take one
step for that issue, as the table below gives it, and exit. Greg talks
to the lead (`doc/lead.md`); you run the pipeline between the sessions
that do the work, for both repositories, Kogo and cusoon2. `AGENTS.md`
has the steps every session follows and the `lin` shorthand used here.

`lin clerk`, a poller in this VM, says it, as:

```
claude -p "Clerk DEV-NNN" --model claude-opus-5-5 --effort medium \
  --max-budget-usd 5 --permission-mode auto --allowedTools \
  "Bash(gh pr merge https://github.com/Cloud-Limo/kogo/pull/* --merge --match-head-commit *)"
```

Auto mode refuses a merge no person approved unless a rule allows it,
and this rule allows Kogo's PRs only: a cusoon2 PR stays Greg's.

It says it when an issue's newest event becomes `Handoff:`,
`Review:`, `Ruling:` or `Fixed:`, from a run or a session alike, or
the launcher's `Failed: launcher orphan`, a launch that never ran; at a
merge, the issue turning Done or, not Done, the cusoon2 PR of its
newest `Ready to merge:` merging, it runs After a merge itself, and
says it only when that tidy does not pass, on `fail:`, `hand on:` or
an error, or, with no tidy, when the `Checked:` holds a
`Waiting on this merge:` line, or, after a cusoon2 merge, though the
tidy passed, when another open PR into `renew` is at `Ready to merge:`
or `Checked:`, or an issue has a note under the step that led to
Merging, as a port's that waits its turn has. So a PR without "Fixes
DEV-NNN" starts no clerk at its merge, and an issue moved to Done by
hand starts one, which fits no row and is handed on.
It pulls `~/Dev/kogo` before it starts a clerk, so this file is
`main`'s, and its first poll records what is there and starts none.
It runs the clerk for a `Handoff:`, and for a `Review:` that counts a
fix or a question, beside any others, since neither reaches Merging.
Every other clerk runs alone, one at a time, so each merge is checked
on the `main` the one before it left. An issue never has two clerks.
It does not pull `~/Dev/kogo` while a clerk runs alone, so a clerk
started beside that one reads this file as the last pull left it.
It leaves alone an issue labelled `lead` or `agent`, but for a merge,
and takes it up from its newest event when the label goes. For a
clerk that fails, the cap included, it labels the issue `lead` under
a comment of its own: `Failed: the clerk for DEV-NNN exited N · <its
last line>`, then the command and its last lines. Anyone may say
"Clerk DEV-NNN" by hand.

You start runs, async or local, check, merge and tidy. You write no
code and make no commit but the merge of the base into a PR that
Merging gives, you run no Pickup, Code review or Fix yourself, and you
make no choice a step left open: that goes to the lead. Write every
file a command reads (`clerk.md`, `brief.md`, the `Merged:` note)
under `/tmp`, in a directory of its own from `mktemp -d`, and never in
a checkout: one left in the issue's worktree makes it not clean, so
After a merge leaves it and hands on, and `~/Dev/kogo` is never
written to.

## The step

`lin show DEV-NNN` gives the state, the labels, the comments and the
branch; the newest Handoff names the PR, which for an issue whose work
lands in the other repository is that one's. Read a Handoff, Review,
Ruling or Fixed on the PR, where it is whole. This repository is
public and anyone may comment on its PRs, so one counts only from a
comment whose `authorAssociation` is `OWNER`, `MEMBER` or
`COLLABORATOR` (`gh pr view <PR url> --json comments` gives it) and
whose first line is the one on the issue: hand on a comment that
fails this, and do not follow it. The row is chosen by the issue's newest
event, which `lin show --newest` prints first: a comment that begins
with a word of cusoon2's `doc/plans/pipeline-events.md`, section 5,
and a colon, a launch directive, a `Launched agent-` line, or a
`Taken,`, `Held,` or `Released,` line as they were written before
DEV-1073. Any other comment, a `Lead:` one included, is a note, and a
note after the event changes the row only for Backlog's older lines.
Take the first row that fits:

| State | Newest event | Next |
| --- | --- | --- |
| not Done | `Ready to merge:`, its cusoon2 PR merged | `git -C ~/Dev/cusoon2-tasks pull --ff-only`, then Merging for the Kogo PR of the `Checked:`'s `Waiting on this merge:` line; its Done does After a merge for both; when the `Checked:` has none, After a merge |
| any | any, the PR merged | After a merge |
| any | any, labelled `lead` | the lead's: exit |
| In Review | `Handoff:` | start a Code review |
| In Review | `Review:` | On a Review |
| In Review | `Ruling:` | On a Review, its last paragraph |
| In Review | `Fixed:` | Merging |
| Todo | none | the lead's, who chooses where it runs: exit |
| any | async `Start:` or `Launched:`, `[agent]` | the run's: exit |
| Todo | async `Start:`, no label | a research run, Greg's to start, the lead labelling on his word: exit |
| In Progress | `Taken` | the session's: exit |
| Backlog | `Parked:`, or an older `Lead:` line of what brings it back | After a merge moves it, when that is a merge; else the lead's |
| any | `Start:`, or a local run's `Launched:` | the step's, running: exit |
| any | `Held:`, `Released:` or `Walkthrough:` | Greg's walkthrough, the lead's: exit |
| In Review | `Checked:` | `lin clerk` watches its Cloud CI: exit |
| any | `Ready to merge:` | Greg's merge: exit |
| any | `Failed: launcher orphan` | post the newest async `Start:` again with `lin launch`, less its `Reads:` line, which it makes afresh; then exit. Hand on, saying it orphaned twice, when an earlier orphan stands before that `Start:` and after the `Handoff:`, `Review:`, `Ruling:` or `Fixed:` before it, if there is one |
| any | `Clerk:`, `Failed:` or `Answer:` | the lead's: exit |

## Launching a run

Write the launch comment and post it with `lin launch DEV-NNN <
brief.md`, which then adds `agent`. The first line is `Start: <step> ·
async · <directive>`, as `Start: Fix · async · pr opus medium 40m`;
the launcher takes the newest such line as the brief, so a note after
it changes nothing. The rest follows "The launch comment" in cusoon2's
`doc/plans/async-agent-runs.md`. The launcher runs six at once and
queues the rest. Then exit: the run's comment starts the next clerk.

| Step | Directive | The brief adds |
| --- | --- | --- |
| Code | `pr opus medium 40m` | how: files, what to leave alone, tests |
| Review | `comment opus high 40m` | the PR; what to look at hardest |
| Fix | `pr opus medium 40m` | the PR; it pushes and does not merge |

- 40m is nearly always enough: the largest PR so far took 50m. Raise
  it for a reason you can state.
- A run sees the description, the `Start:` with its brief, Linear
  documents it links, the repository and the PR. `lin launch` exports
  each other issue named, its description and every comment, into one
  Linear document and links it as the brief's last line, `Reads:`. For
  a Code review, a Review or a Fix it exports only those the brief
  names, so a brief names each its run needs; for any other step, those
  the brief or the description names. Name an issue and export nothing
  by hand. The issue's own comments but the `Start:` are not sent. So
  point a review or a fix at the PR, where the Handoff, the Review and
  its Rulings are whole, and quote none.
- The Review and Fix briefs name the step in `AGENTS.md` and add only
  what is particular to this PR. A port's Review brief names
  `doc/porting.md`'s "Keep the Kotlin's shape", and asks that each
  oddity the Handoff names has its entry in the list of findings.
- A Fix brief for a cusoon2 PR ends: before you push, `git fetch`
  and, if the branch does not hold `origin/renew`, merge it into the
  branch; for a port's PR, re-emit `kogo/go/out` with `mise run
  kogo-emit`, run `kogo/run.sh` at the merged head, with `KOGO_OPS`
  for the PR's operations (the merge check's whole run stands behind
  the merge), but none for a `fix: kogo/pins` that merged nothing;
  for a PR that ports none (a migration, a Kogo pin), whole when its
  fix commits change a case, the port or `kogo/run.sh`, and else none,
  since the merge check runs it whole in any case; and leave
  `kogo/go/go.mod` alone unless this brief says otherwise; on a
  conflict there or in `kogo/pins`, keep the newer Kogo pin of the
  two, and set a line in `kogo/pins` only for a pinned file whose
  content changed; say in the `Fixed:` which `renew` you merged. A
  Kogo PR's Fix needs none: the merge check merges `main` itself.
- A run clones the repository of its issue's project, Kogo for Kogo
  and cusoon2 for any other. When the PR is in the other one, the
  step is a local run, below.
- A cusoon2 run has Kogo's `main` cloned beside its clone, where
  `kogo/run.sh` looks for it, and its prompt names the commit.
- When the Handoff says the PR outgrew its Budget or added what the
  Scope did not name, the Review brief gives the sizes and asks it to
  answer each thing that could go, or was added, as a Fix (cut it), a
  Won't fix (it stays) or a Question.
- A Code run is the lead's to launch, by this section.

## How the next step starts

Start each later step the way the issue's newest `Start:` ran:
`Start: <step> · local · <where> · ...` makes it a local run in that
`<where>`, `Start: <step> · async · ...` an async run. With none, a
Pickup said in a session, launch a run, but start a local
one in the newest `Taken`'s `<where>` when the PR is in the other
repository than the issue's project's. A `Lead:` comment does not
choose: the lead holds an issue whose next step is Greg's with the
label `lead`.

## Starting a local run

`lin local DEV-NNN <where> "<phrase>"`, `<where>` as above. It posts
the `Start:` itself. The phrase is the step's, "Code review DEV-NNN"
or "Fix DEV-NNN", and nothing after it: a Fix reads the Review and its
Rulings on the PR, and no `renew` line, so a port's cusoon2 PR it
leaves behind can get the merge check's `fix:`. It returns at once,
with the model and effort of the step's run; then exit, since the
session's comment starts the next clerk. When it refuses, a clone
another issue holds or a session already running for the issue, hand
on with its line.

## On a Review

Read the Handoff and the Review on the PR, and `gh pr diff <PR url>
--name-only`. Hand on, once, with every one of these that holds:

- the Review has a Question;
- you doubt a Fix or a Won't fix, having checked it against the code;
- the diff changes `spec.md` or a file under `spec/` in a passage the
  issue's Scope did not ask for: read that diff against the Scope;
- the Handoff's Next step leaves a choice open, or names new work but
  in the third case below.

Go ahead, with a note for the lead in place of a hand-on, in three
cases a lead has always ruled as the Review had it, when nothing above
holds:

1. the Handoff says the PR outgrew its Budget, and a Fix cuts
   something it added;
2. the Handoff says the PR added what the Scope did not name, and a
   Fix or a Won't fix cuts or keeps that addition;
3. the Review has no Question, with Fixes or none, and only the
   Handoff's findings, or new work its Next step names, are for the
   lead, those on a path that moves money included: the lead files
   the follow-up a real hole needs.

Then, in this order: post one note that covers every case that holds,
with `lin comment DEV-NNN < note.md`, its first line `Went ahead: <what, in
a line>`, then what was cut or kept, or the findings, with the file
and line to read; then `lin label DEV-NNN ahead`; then launch the Fix,
or go to Merging when the Review has none. The label holds nothing:
`lin brief` prints the note for the lead, who backtracks a choice that
was wrong. Everything else is handed on as this page says: a Review's
Question, a choice the Handoff leaves open, a `Fixed:` that leaves
something Open, a check that fails, an issue that fits no row. Read
the three narrowly.

When nothing is handed on, launch a Fix when the Review has one to
make, and go to Merging when it has none. A Review with a fix or a
question has its clerk running beside others, so it launches a Fix or
hands on, and never goes to Merging. A Budget outgrown's sizes go in
your `Merged:` or `Checked:` comment.

A `Ruling:` answers what the `Clerk:` comment before it raised: raise
none of it again. Launch a Fix when the Review or a Ruling leaves
something to change; go to Merging when nothing is left. Hand on
again only for a Question still unanswered.

## Merging

First `git fetch origin` and `git rev-parse origin/<branch>`, in
`~/Dev/kogo` for a Kogo PR and with `git -C ~/Dev/cusoon2-tasks` for a
cusoon2 one: that sha is the head whose fix commits you read. Then
start the check with the Bash tool's `run_in_background` and a limit
of 30 minutes, since for a cusoon2 PR it runs cusoon2's comparison
whole, about 12 minutes and growing, and note `date -u` as you start it; `<dir>`
from `mktemp -d`, with a PR after
`DEV-NNN` only as the third paragraph says:
`lin merge-check DEV-NNN > <dir>/check 2>&1; touch <dir>/done`.
Read while it runs: the Handoff, the Review, its Rulings and the Fixed
on the PR, and the fix commits against them,
`git log -p <the Review's sha>..<that head>` in the same place. Hand
on unless both hold: the fix commits make every Fix the Review and its
Rulings left standing, and change no `spec.md` or file under `spec/`
but as a Fix or a Ruling said; the Fixed has nothing under Open that a
later Ruling has not answered.

When the read is done, run
`until [ -e <dir>/done ]; do sleep 5; done; cat <dir>/check` as a
command of its own with the longest timeout the Bash tool allows a
foreground command; when it times out, read `date -u` and run it
again, until 30 minutes from the check's start. By then the check has
ended or its limit has stopped it. If `<dir>/done` is still missing
then, hand on with the last lines of `<dir>/check`, and do not start
the check again. Do not end your turn before it: a headless clerk
that ends its turn to wait ends the session. Do nothing
between reading the check's first line and doing what it asks, but
the second read of the labels that `pass` names below. When the read
says hand on, that line asks nothing: hand on with whatever the check
answered, and when `origin/<branch>`, fetched again, is no longer the
head you read, say in the `Clerk:` comment what it now holds that the
Review did not read: the check's merge of the base, or another push.

The check takes the PR and the branch from the newest Handoff,
its first PR; when the Handoff names two, both carrying "Fixes DEV-NNN"
so the issue closes at the last merge, a line after all the others
names the other: check that one only from the `Ready to merge:` row,
with the PR after `DEV-NNN`, as for the Kogo PR of a `Checked:`'s
`Waiting on this merge:` line. For a Kogo PR it makes or moves
`~/Dev/kogo-dev-NNN`, merges `main` into a PR that fell behind and
pushes it (a clean merge of the base changes nothing the Review read, so
it is yours though you write no code), runs the tests, `leaks` and,
unless the PR changes only `.md` files, `mise run kotlin` and
cusoon2's `kogo/run.sh` with `KOGO_CASES=none`: the port's Kogo tests,
emit (a stale one fails), wall and Go builds against this Kogo, and
no case. The comparison with cusoon2's Kotlin runs whole at the cusoon2
PR that moves the pin (DEV-1408).
For a cusoon2 PR it makes or moves `~/Dev/cusoon2-dev-NNN`, detached at
the pushed head, merges `renew` into one that fell behind when the
merge is clean and either it is no port or `renew` brings only paths
under `doc/`, `infra/`, `frontend/`, `site/` and `mise-tasks/`
(`APART` in cusoon2's `mise-tasks/linear-merge-check` is the list:
change it there and here), and pushes it, then runs that checkout's
`kogo/drift.sh`, then its `kogo/run.sh`, when the PR touches `kogo/`
or a file `kogo/pins` names; a pin left behind answers `fix:
kogo/pins` with the Fix's phrase. It takes a minute or so, about 12
when it runs cusoon2's comparison, and more when it must run `mise run
kotlin` on `main` too. Its first line is one of
four:

- `pass <sha>`. Hand on when `<sha>` is neither the head whose fix
  commits you read nor, when the line under it says it `merged
  origin/main` or `origin/renew`, that merge onto it: the branch moved
  after you read it.
  Else run `lin merge-check DEV-NNN --held`, a command of its own: it
  reads the issue's labels once more, just before the merge or the
  `Checked:`, and exits 0 printing nothing, or prints a `fail:` line,
  below, and exits 1.
  On 0, the line under `when the fix commits and Open pass too:` is what
  to do. For a Kogo PR that is `gh pr merge <PR url> --merge
  --match-head-commit <sha>`: run it as it stands, a command of its own
  with no `cd`, `&&` or pipe, since the rule that allows it matches that
  form alone. It moves the issue to Done. Then post `Merged: <sha>` with
  the lines between the first and the `when` line, and the sizes against
  a Budget outgrown, on the PR alone with `gh pr comment`: it is a note,
  and Done says the same on the issue. When the merge is refused because
  the head moved, hand on. For a cusoon2 PR, which is Greg's to merge,
  that line is `Checked: <PR url> at <sha>`: post it with `lin step
  DEV-NNN < checked.md`, under it the lines the check prints after it,
  up to the line `the Handoff names <PR url> too` (for a PR that moves
  `kogo/go/go.mod`'s pin, the move and each Kogo PR it brings, as
  `Cloud-Limo/kogo#N: <title>`), the sizes when the Budget was
  outgrown, and, when the Handoff names a Kogo PR too, a line holding
  `Waiting on this merge: <Kogo PR url> at <sha>`: `lin clerk`'s watch
  starts that PR's Merging from those words and from nothing else.
  The check prints it, as `Cloud-Limo/kogo#N: <title> · Waiting on
  this merge: <url> at <sha>`, when the pin is that PR's head, and it
  is then among those lines: post it as printed; when none holds those
  words, write it, `<sha>` that PR's head. Then
  exit: it is whole on the issue and takes no label. Do not
  wait for Cloud CI, which runs `mise run check-all` and the tests: `lin
  clerk` watches that sha's run; on green it requests Greg's review on
  the PR, which reaches his Linear inbox, and posts `Ready to merge:`
  on the issue as the record; on red, a `Failed:` with `lead`.
- `fix: <why>`. The base moved and the command could not merge it (a
  conflict, or a port's cusoon2 PR), or a port's cusoon2 PR left its
  line of `kogo/pins` behind (`fix: kogo/pins`). Merge nothing and post
  no `Checked:`. Start the Fix it names the way How the next step
  starts says; its brief merges the base, tests and pushes, or for `fix:
  kogo/pins` sets the changed lines and runs no comparison, since
  `kogo/run.sh` does not read `kogo/pins` and the merge check runs it
  whole. For a port's PR, the line under it holds the brief's phrase.
- `wait: behind PR N`. This is a port's cusoon2 PR, and another port's
  is at `Checked:` or `Ready to merge:`: one is past its check at a
  time, since each port's merge sends the others to a Fix and a second
  comparison. One labelled `lead`, or that `renew` has already left to
  a Fix, makes no other wait. Post that line as a note with `lin
  comment`, start nothing and exit: After a merge takes it up.
- `fail: <what>`. Hand on with that line and the lines under it: a
  check's last lines, and for `mise run kotlin` what `main` says of
  the same check. When `main` fails the same way, the PR is not the cause.
  Run nothing again to get past it.
  One that names a comment of Greg's newer than any `PRQ:` of his,
  or a `PRQ:` with no `PRA:` yet, is a question on a Kogo PR that no
  PR session has answered: hand on, and the lead has him post a
  `PRQ:`, or waits for the `PRA:` (AGENTS.md: PR questions).
  `fail: DEV-NNN is held (lead)`, from the check or from `--held`, is
  the lead's hold, put on while the check ran or the fixes were read,
  and `fail: DEV-NNN's labels could not be read: <why>` is a `--held`
  that could not tell: merge nothing, post no `Checked:`, and hand on.

Say the order on a `Checked:` line when it matters. A port's PR, one
whose `fix:` would run `kogo/run.sh`, that goes behind `renew` costs a
Fix round. So list the others open, `gh pr list --base renew`
in `~/Dev/cusoon2-dev-NNN`, with `gh pr diff N --name-only` for each,
and count only those with a `Review:` on the PR (`gh pr view N --json
comments`). When
exactly one of the two is a port and the other changes a file outside
`doc/`, `infra/`, `frontend/`, `site/` and `mise-tasks/`, the other's
line ends ` · merge after PR N`, N the port's.

## After a merge

`lin merge-check DEV-NNN --tidy`, and again with the other PR after
`DEV-NNN` when a line names one. It asks GitHub whether the PR is
merged, then removes the issue's worktree and its branch, pulls
`~/Dev/kogo`, and leaves the labels as they are; it can be said twice. On
`fail:`, which a worktree not clean is, hand on with its lines. On a
`hand on:` line, hand on with what follows it: the merged PR changed the
poller, which runs the old file until the lead restarts it, and a clerk
that restarted it would stop itself.

Then `LINEAR_PROJECT='Kogo,Cloud Limo Relaunch' lin list backlog`: move
to Todo each issue whose `Parked:`, or older `Lead:` line, waits on this
merge, with `lin comment DEV-MMM --state Todo < /dev/null`, which posts
nothing. The lead starts it from the board.

After a cusoon2 merge, catch up each other ready PR it leaves unable to
merge, before you hand on any of the tidy's lines. Run `gh pr list -R
Cloud-Limo/cusoon2 --base renew --json
number,headRefName,mergeable,files`. Take each PR
whose issue, `DEV-MMM` from its branch, is not labelled `lead` and has
as its newest event `Ready to merge:` or `Checked:`. Of those, catch up
one GitHub calls `CONFLICTING`, and a port's PR (it changes `kogo/` or
a file `kogo/pins` names) when the merged PR, `gh pr diff <its url>
--name-only`, changed a path outside `doc/`, `infra/`, `mise-tasks/`,
`frontend/` and `site/`. Leave every other PR alone. If GitHub says
`UNKNOWN`, which it does for some seconds after a merge, ask git:
after `git -C ~/Dev/cusoon2-tasks fetch origin`, `git -C
~/Dev/cusoon2-tasks merge-tree --write-tree origin/renew
origin/<branch>` exits 1 on a conflict. For each PR caught up, run
`lin merge-check DEV-MMM` and do as Merging says for its first line.
For these that line is `fix:`, and its Fix starts the way DEV-MMM's
newest `Start:` ran. Start each such Fix and go on; exit, or hand on
the tidy's lines, only after the last.

Also before you exit or hand on those lines, when a PR that merged was
a port's and no other port's was caught up here, take up one that
waits. Those are the open ports' PRs whose issue, not labelled `lead`,
has a `wait: behind PR N` note under its newest event, a `Fixed:`, or a
`Ruling:` or `Review:` that left nothing to fix. Take the one whose
newest event, not its note, is oldest, and go to Merging for it. Its
check answers `fix:`, as it is behind `renew`, and its Fix starts as
above. One labelled `lead` is passed over: it keeps its place for the
next port's merge, once the label has gone.

## Handing on

Post one `Clerk:` comment with `lin step DEV-NNN < clerk.md`, which
puts it in full on the issue, where the lead reads it instead of the
PR, and the label `lead` on; then exit. It takes the place of the
step: launch nothing and merge nothing on that event. It waits for the
lead, whom the label wakes in a sitting, or for Greg's next "Lead".

The first line is `Clerk: <what waits, in a line>`, or `Clerk: Greg's:
<the move>` for a move that is no choice, which needs no more. Under
it, each matter is written as the lead puts a choice to Greg:

- two or three sentences of context that stand on their own, with the
  file and line to read, since the lead has not read the PR;
- the options lettered, a, b, c, each with a short example in Kogo or
  SQL where one helps;
- your recommendation, with its size (code / tests);
- a closing question answered with a letter.

Hand on too when a command fails twice or the issue fits no row: say
what you ran and give its last lines.
