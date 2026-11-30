# DEV-1385's probes

The programs and sketches DEV-1385's answer quotes. This branch is not
for `main`: it has no PR, and neither sketch reaches the emitter, so a program that
uses `act` or the word at a call cannot be emitted.

Each directory is one program for `kogo check <dir>`, with
`DATABASE_URL=postgres://kogo:kogo@127.0.0.1/kogo_test`.

- `refund/`: the function the answer carries through, as Kogo reads
  it today.
- `case1-before/`, `case1-after-call/`, `case1-after-helper/`: the
  first claim. A second action is called in `refund`; and a fun that
  `refund` already calls becomes an action fun. `kogo check` passes
  all three.
- `block/`, `block-wrong/`: the block option, checked with
  `KOGO_SKETCH=block`: an action is called in an `act` block
  (`bare-action`), and an `act` block calls one (`idle-act`).
- `word/`, `word-wrong/`: the word option, checked with
  `KOGO_SKETCH=word`: an action is called after the word `action`
  (`bare-action`), and the word goes before nothing else
  (`idle-action`). `kogo check` only: the emitter does not know the
  form.
- `login/`: the shape of spec 15.3's `completeLogin`, on which the
  ordering rule fires.
- `kotlinc/`: `refund` in each form, as plain Kotlin, for `kotlinc`
  to accept or refuse.
- `count/`: `go run ./probes/dev-1385/count <dir>` counts the calls of
  an action against the calls Roc's rule would mark.
- `acts/`: `go run ./probes/dev-1385/acts <dir>` prints, for each fun
  that acts, its transactions and actions in the order written, and
  marks a transaction written after an action.

The sketches: `Info.Outside` records each action call and each
`db.tx` (`check/call.go`); `act` is declared in `check/core.kg`;
`bare-action` and `idle-act` are in `check/action.go` and
`check/call.go`, off unless `KOGO_SKETCH=block`; the word is read in
`syntax/parse.go`, as a `Unary` whose `Op` is `action`, and checked in
`check/expr.go`, off unless `KOGO_SKETCH=word`.
