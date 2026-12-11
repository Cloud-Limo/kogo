# The clerk: after a merge

A part of `doc/clerk.md`: read that first.

## After a merge

`lin merge-check DEV-NNN --tidy`, and again with the other PR after
`DEV-NNN` when a line names one. It asks GitHub whether the PR is
merged, then removes the issue's worktree and its branch, pulls
`~/Dev/kogo`, and leaves the labels as they are; it can be said twice. On
`fail:`, which a worktree not clean is, hand on with its lines. For
an example's PR, in Cloud-Limo/kogo-examples, it removes the clone
`~/Dev/kogo-examples-dev-NNN` and the branch on origin, and when the
Handoff names no Kogo PR, Kogo's worktree the step ran in and its
branch too, each only when it holds no commit of its own; and once
each other PR the Handoff names has merged, it moves the issue to
Done, which a merge there does not, nor Kogo's beside it. On a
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
number,headRefName,mergeable`. Take each PR
whose issue, `DEV-MMM` from its branch, is not labelled `lead` and has
as its newest event `Ready to merge:` or `Checked:`. Of those, catch up
one GitHub calls `CONFLICTING`. Leave every other PR alone. If GitHub
says `UNKNOWN`, which it does for some seconds after a merge, ask git:
after `git -C ~/Dev/cusoon2-tasks fetch origin`, `git -C
~/Dev/cusoon2-tasks merge-tree --write-tree origin/renew
origin/<branch>` exits 1 on a conflict. For each PR caught up, run
`lin merge-check DEV-MMM` and do as Merging says for its first line.
For these that line is `fix:`, and its Fix starts the way DEV-MMM's
newest `Start:` ran. Start each such Fix and go on; exit, or hand on
the tidy's lines, only after the last.
