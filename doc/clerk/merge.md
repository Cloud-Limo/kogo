# The clerk: merging

A part of `doc/clerk.md`: read that first.

## Merging

First `git fetch origin` and `git rev-parse origin/<branch>`, in
`~/Dev/kogo` for a Kogo PR and with `git -C ~/Dev/cusoon2-tasks` for a
cusoon2 one, or `gh pr view <url> --json headRefOid` for one in
Cloud-Limo/kogo-examples: that sha is the head whose fix commits you
read, in `~/Dev/kogo-examples-dev-NNN` for that one. Then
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
later Ruling has not answered, but for one that only restates the
third paragraph's order.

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
its first PR. When that Handoff's first line names a Kogo PR and a
cusoon2 one, the second after `· and`, the cusoon2 one, pinned to the
Kogo one's head, merges first: while it is open, check it, its url
after `DEV-NNN` when it is the second. The fix commits you read stay
the Review's PR's, but `pass` is held to the checked PR's head, `gh pr
view <url> --json headRefOid`, and a `fix:` phrase for it gains `, the
pin on <Kogo PR url>'s head, never on main`. Once it has merged, check the
Kogo one from the `Ready to merge:` row, with the PR after `DEV-NNN`.
So too when the second is an example's, in Cloud-Limo/kogo-examples:
its PR says "Part of DEV-NNN", Kogo's "Fixes DEV-NNN", and while it is
open check it, its url after `DEV-NNN`. You merge it yourself, so once
it has merged go straight on to Merging for the Kogo PR, `lin
merge-check DEV-NNN` with no url, in the same session: no merge there
moves the issue or starts a clerk.
For a Kogo PR it makes or moves
`~/Dev/kogo-dev-NNN`, merges `main` into a PR that fell behind and
pushes it (a clean merge of the base changes nothing the Review read, so
it is yours though you write no code), runs the tests, `leaks` and,
unless the PR changes only `.md` files, `mise run kotlin` and
cusoon2's `kogo/run.sh` with `KOGO_CASES=none`: the port's Kogo tests,
emit, wall and Go builds against this Kogo, and
no case. The comparison with cusoon2's Kotlin runs whole at the cusoon2
PR that moves the pin (DEV-1408).
For an example's PR, as that repository has no CI, it makes or moves
`~/Dev/kogo-examples-dev-NNN`, a clone of its own on the branch,
merges `main` into a PR that fell behind and pushes it, and runs each
example's own `ci/check`, with `kogo` built at the commit the
example's `go.mod` pins and its database made again by `db/fresh`.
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
  to do. For a Kogo or an example's PR that is `gh pr merge <PR url>
  --merge --match-head-commit <sha>`: run it as it stands, a command of
  its own with no `cd`, `&&` or pipe, since the rule that allows it
  matches that form alone. A Kogo PR's moves the issue to Done, but
  for one whose Handoff names an example's PR too: Linear never sees
  that one merge, so it moves the issue to In Progress. Then
  post `Merged: <sha>` with the lines between the first and the `when`
  line, and the sizes against a Budget outgrown, on the PR alone with
  `gh pr comment`: it is a note, and Done says the same on the issue.
  An example's merge moves nothing: after its `Merged:`, go on to
  Merging for the Kogo PR the Handoff names too, or, with none, to
  After a merge (`doc/clerk/after-merge.md`), whose tidy moves the
  issue to Done. After that Kogo PR's merge go on to After a merge
  too, in the same session, as no Done starts a clerk for it. When
  the merge is refused because the head moved,
  hand on. For a cusoon2 PR, which is Greg's to merge,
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
