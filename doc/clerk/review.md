# The clerk: on a Review

A part of `doc/clerk.md`: read that first.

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
was wrong. Everything else is handed on as `doc/clerk.md` says: a
Review's Question, a choice the Handoff leaves open, a `Fixed:` that leaves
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
