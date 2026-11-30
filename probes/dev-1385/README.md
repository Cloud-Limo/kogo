# DEV-1385's probes

The programs and sketches DEV-1385's answer quotes. This branch is not
for `main`: it has no PR, and the sketch in `check/` has no Go behind
`act`, so a program that calls it cannot be emitted.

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
- `login/`: the shape of spec 15.3's `completeLogin`, on which the
  ordering rule fires.
- `kotlinc/`: `refund` in each form, as plain Kotlin, for `kotlinc`
  to accept or refuse.
- `count/`: `go run ./probes/dev-1385/count <dir>` counts the calls of
  an action against the calls Roc's rule would mark.
- `acts/`: `go run ./probes/dev-1385/acts <dir>` prints, for each fun
  that acts, its transactions and actions in the order written, and
  marks a transaction written after an action.

The sketch in `check/`: `Info.Outside` records each action call and
each `db.tx` (`call.go`); `act` is declared in `core.kg`; `bare-action`
and `idle-act` are in `action.go` and `call.go`, off unless
`KOGO_SKETCH=block`.
