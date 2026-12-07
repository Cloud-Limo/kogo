# DEV-1389's sketch

The `act { }` block carried through to the emitter, for cusoon2's
port to be rewritten against (cusoon2's branch `sketch-dev-1389`).
This branch is a sketch and not for `main`: it has no PR, the spec
does not state the rule, and the tests a real build owes are not
written. The rule is on for every program, so the tests whose
programs call an action bare fail (11, in `check`, `emit` and
`cmd/kogo`); `examples/` is rewritten and passes.

What is here:

- `prelude/action.kg`: `act`, in the package `kogo.action`, which is
  a stand-in. The package is Greg's to choose, with DEV-1361's.
- `check/action.go`: `bare-action`, an action called outside a block;
  `idle-act`, a block that calls no action; `act-one`, a block that
  holds anything but one call of an action; `act-buried`, a block
  that does not stand alone. The last rests on the checker's
  `straight`, which is where a jump may stand (spec.md 6), with the
  calls on its answer taken off.
- `emit/expr.go`, `held`: the Go of a block is the call it holds.
- `table/table.go`, `Order`, and `kogo acts <dir>`: each fun that
  acts, with its transactions and its actions in the order written.

Each directory is one program, checked with
`DATABASE_URL=postgres://kogo:kogo@127.0.0.1/kogo_test_1389`:

- `refund/`: DEV-1385's `refund` in blocks. `kogo check` passes it
  and `kogo acts` prints its order.
- `wrong/`: each line the new rules refuse, with its code beside it,
  and three that stand. `import.kg` is `act` with no import.
- `stands/`: the new rules beside the old: an action in a
  transaction and one in a plain fun are refused by the old rule
  alone; an argument that raises and an assignment pass; `?:` after
  a block is refused.
