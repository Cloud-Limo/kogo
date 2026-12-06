# The pipeline's housekeeping

What only the lead, the clerk, a guide or a session reading with Greg
acts on: who those sessions are, how work is filed and parked, how
Greg's questions on a PR are answered, how a run is started. The steps
every session follows are in `AGENTS.md`, the same in cusoon2's, with
the `lin` shorthand used here. This file is Kogo's alone and holds for
both repositories.

## The sessions

**Lead.** "Lead", said in `~/Dev/kogo`, starts the session Greg
talks to: read Kogo's `doc/lead.md` and follow it. It decides, and
answers what the clerk hands on; it starts an issue's first step,
waits on no run and merges nothing. No other session needs that
file.

**Clerk.** "Clerk DEV-NNN", said in `~/Dev/kogo`, takes one step of
the pipeline for that issue and exits: read Kogo's `doc/clerk.md`
and follow it. `lin clerk`, a poller in this VM, says it, so no
session reports a step back. It starts the Code review and the Fix,
checks and tidies.
What it cannot settle it hands to the lead: a `Clerk:` comment,
which `lin step` posts with the label `lead`. The label wakes a lead
whose `lin watch` runs; with none, both wait for Greg's next "Lead".
It leaves an issue labelled `lead` alone.

The poller says it when an issue's newest event becomes `Handoff:`,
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
It pulls `~/Dev/kogo` before it starts a clerk, so `doc/clerk.md` is
`main`'s, and its first poll records what is there and starts none.
It runs the clerk for a `Handoff:`, and for a `Review:` that counts a
fix or a question, beside any others, since neither reaches Merging.
Every other clerk runs alone, one at a time, so each merge is checked
on the `main` the one before it left. An issue never has two clerks.
It does not pull `~/Dev/kogo` while a clerk runs alone, so a clerk
started beside that one reads that file as the last pull left it.
It leaves alone an issue labelled `lead` or `agent`, but for a merge,
and takes it up from its newest event when the label goes. For a
clerk that fails, the cap included, it labels the issue `lead` under
a comment of its own: `Failed: the clerk for DEV-NNN exited N · <its
last line>`, then the command and its last lines. Anyone may say
"Clerk DEV-NNN" by hand.

`lin clerk` is this VM's systemd user service `lin-clerk`, run from
`~/Dev/cusoon2-tasks`, a checkout kept on `renew` for these tasks.
Start it for good with `systemctl --user enable --now
~/Dev/cusoon2-tasks/infra/dev/lin-clerk.service`. A pull there that
changes `mise-tasks/linear-clerk` takes effect only at a restart of
`lin-clerk`, the lead's `lin restart-clerk` (`doc/lead.md`, Rare
cases). `journalctl --user -u lin-clerk` shows each clerk's start,
output and exit; `systemctl --user stop lin-clerk` stops the poller
and the clerk it is running.

**Guide.** "Guide DEV-NNN", said in the repository the design is
about, starts a session that takes Greg through a design to his
rulings: read Kogo's `doc/guide.md` and follow it. It ends with one
comment on the issue for the lead, and posts no step's comment,
launches nothing and merges nothing. Greg starts it, since it is a
conversation; it reads, or takes a worktree of its own, and holds no
stack. No other session needs that file.

## Reading with Greg

What `AGENTS.md` says of such a session stands. The form of each word
of Greg's:

- "File that": new work, or a question larger than this PR, is an
  issue, as File says, naming the PR it came from.
- "Comment that": anything about an issue that exists (a doubt about
  its PR, a fact its next step needs, a correction to its Scope) is
  one comment on that issue. Its first line is `Found: <what, in a
  line> · holds the PR` or `· holds nothing`; under it, context that
  stands on its own, what was checked and how, and the session's
  lean. It is posted with `lin comment`, then `lin label DEV-NNN
  lead`: a run reads no comment of its issue, so a note without the
  label reaches nobody.
- It tells Greg the key each time, and he carries nothing to the
  lead.

## Filing, and the Backlog

**File.** `lin file --project <project> --state <state> "Title" <
desc.md`, into the project of the repository the work lands in, Kogo
or Cloud Limo Relaunch, with no milestone, and in Todo if it is to
start within days, else in Backlog. The description has four
headings: What (one or two sentences, verb first), Why (one or two
sentences in plain words; for product work it may end "Without it:
<what an op or customer does instead>, about N times a year"), Scope
(ending with a Budget in code and test lines and a "Done when" a
reviewer can check in one look), Links. Write a file name as a repo
path in backticks: Linear turns a bare `audit.sh` into a link. File
what you find worth doing; nobody screens issues first.

An issue in Backlog says what it waits on with a label, a `Parked:`
line, or both when the line names open issues: never a line that only
repeats the label. A wait is never "the next change to a file", which
nothing brings back. An issue nobody would do is cancelled with a line
saying why, not kept.

- A phase is a label of the group `Waits on`, put on with `lin label
  DEV-NNN <label>`: `port` (wanted before the Kotlin is deleted),
  `launch` (wanted before the switch to the finished system),
  `"operator money"` (wanted with that work) or `Post-launch` (after
  the switch). An issue takes one, the last it waits on; the lead goes
  through a label's issues at its phase.
- Named open issues, someone's word, or an event the lead will see,
  are a `Parked: until <keys, or what>; then <what>` line, posted with
  `lin step`. When it names keys alone, the clerk moves the issue to
  Todo once all are Done.

## PR questions

**PR questions.** Greg comments on a PR in Linear's review view,
on a line, a file or the whole, and then posts a comment that
begins `PRQ:`, a question of its own or nothing more. `lin clerk`
starts a fresh headless session, "PR questions DEV-NNN <PR url>
<branch>" with his comments since the last `PRQ:` under it as JSON,
in `~/Dev/kogo` or `~/Dev/cusoon2-tasks`, fetched, at opus medium
$5. It reads `origin/<branch>` with `git show`, the PR and its
Handoff, and answers each comment: one with `"thread": true` in its
thread, `gh api repos/Cloud-Limo/<repo>/pulls/<n>/comments/<id>/replies
-f body=<answer>`, any other with `gh pr comment <PR url>`, the
answer under a quote of it. Each reply begins `PRA:`: one without
it is read as Greg's at his next `PRQ:`. Where the answer is "this
should change", it says what would change and its size: the change
is the lead's Ruling. It changes no code, posts no step's comment,
starts nothing and waits on no step. When it ends, the poller posts
`PRA: <PR url> · N answered` on the issue as the application, with
Linear's review-view address of the PR under it, a note that
reaches Greg's inbox; one that fails gets a `Failed:` with `lead`.
`lin merge-check` refuses a Kogo PR with a comment of his newer
than his newest `PRQ:`, or that `PRQ:` with no `PRA:` after it. A
comment with no `PRQ:` after it is not read.

## Starting a run

**Async runs.** The lead or the clerk starts one with `lin launch
DEV-NNN < brief.md`, the brief's first line `Start: <step> · async ·
<directive>`: it posts the `Start:` with the brief under it, then
adds the `agent` label; Greg may add or remove the label too. The
launcher takes the issue's newest async `Start:` as the brief, so a
note posted after it changes nothing. A run clones the
repository of its issue's project: Kogo for Kogo, cusoon2 for any
other. Work that lands in another repository than its issue's
project's runs as a local run.

**Local runs.** A step that needs this VM, a stack or the other
repository runs here as a headless session: the lead or the clerk
starts it with `lin local DEV-NNN <where> "<phrase>"`, which returns
at once, once it has posted `Start: <step> · local · <where> ·
<model> <effort> $<cap>` on the issue with the phrase under it: the
clerk starts each later step the way the newest `Start:` ran. Its
unit posts `Launched: step-dev-nnn · local · <where>` as the session
starts, as the launcher does for an async run, so a `Start:` with
nothing under it is a step not yet running. It
works in `~/Dev/<where>`, made first when that is a missing issue
worktree, with an async run's model and effort, a $25 cap and no
time limit, and ends with its step's comment as any
session does; one that ends without it is handed to the lead, as a
clerk that fails is. It refuses a `<where>` another issue holds: by
its newest `Taken` while that issue is In Progress or In Review, by
its session running there before that Taken is posted, or by the
lead's `Held: <where>` for a walkthrough until `Released: <where>`.
`lin local --list` shows each one running, with its minutes and its
log.

`lin local` starts each session as the transient user unit
`step-dev-nnn`, so one issue runs one session at a time; `systemctl
--user stop step-dev-nnn` stops it and posts nothing. A session uses
this VM's `claude` login.

A comment with no PR to hold it stays on the issue in full: a
`Start:`, a `Lead:` comment, an answer of Greg's
given before a PR exists. A `Clerk:` comment does too, PR or none:
the lead reads the issue.
