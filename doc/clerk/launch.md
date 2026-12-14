# The clerk: starting a run

A part of `doc/clerk.md`: read that first.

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
  by hand. A key written in backticks is named, not sent. For any step
  but a Code review, a Review or a Fix, the issue's own description and
  comments go first in the document, an older `Start:` marked as
  superseded, so a note left for the brief reaches the run. So point a
  review or a fix at the PR, where the Handoff, the Review and its
  Rulings are whole, and quote none.
- The Review and Fix briefs name the step in `AGENTS.md` and add only
  what is particular to this PR. A port's Review brief names
  `doc/porting.md`'s "Keep the Kotlin's shape", and asks that each
  oddity the Handoff names has its entry in the list of findings.
- A Fix brief for a cusoon2 PR ends: before you push, `git fetch`
  and, if the branch does not hold `origin/renew`, merge it into the
  branch; leave `kogo/go/go.mod` alone unless this brief says
  otherwise, and on a conflict there keep the newer Kogo pin of the
  two; say in the `Fixed:` which `renew` you merged. A
  Kogo PR's Fix needs none: the merge check merges `main` itself.
- A run clones the repository of its issue's project, Kogo for Kogo
  and cusoon2 for any other. When the PR is in the other one, the
  step is a local run, below.
- A cusoon2 run has Kogo's `main` cloned beside its clone, for its
  documents, and its prompt names the commit.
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
or "Fix DEV-NNN": a Fix reads the Review and its Rulings on the PR.
A Fix with a cusoon2 PR adds to the phrase the `renew` sentence an
async Fix's brief ends with, naming that PR and, for a Kogo issue,
its clone `~/Dev/cusoon2-dev-NNN`: without it, a local Fix merges no
`renew`. Put that phrase in single quotes, since double quotes run
its backticks; nothing else goes in it. It returns at once,
with the model and effort of the step's run; then exit, since the
session's comment starts the next clerk. When it refuses, a clone
another issue holds or a session already running for the issue, hand
on with its line.
