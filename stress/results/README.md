# The rounds behind DEV-1566's Answer

One JSON line a round, as the harness wrote it on 4 Dec 2026: the
round's seed, its profile, what it did (`did`), and each promise that
broke with how many rows (`broken`) and the first of them (`examples`).
The file's name says the batch: the program, the effects' `attempts`
or the ledger's operations, and the first seed.

## The rounds of DEV-2226

`dev-2226/` holds the same lines for the run of 27 Dec 2026 on the
runner as it stood at `9b2b3ba`, by the harness as this branch has it
(`stress/build.sh`, the promises to Q25, the time-limit profile). A
file's name says the batch: the profile where it is not the seed's
choice (`postgres`, `limits`, `cancelled`, `deadlocks`, `order`), the
effects' `attempts`, the alert's form (`desk`, an action fun sent after
the commit; `tx`, a row written in the transaction that fails the
row), and the first seed. The `dir` of a line was the round's files on
the machine that ran it, which are not kept.
