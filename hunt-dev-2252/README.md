# DEV-2252: probes for four answers to a `var` that requests share

Research only, on this branch: nothing here goes to `main`.

- `count/`: `go run ./hunt-dev-2252/count <dir> <ext>`, with
  `DATABASE_URL` set, checks a program and lists each `var` by who
  reads and assigns it, and each top-level `val` that holds a function.
- `answer1.patch`: no `var` at all, with `fold` added to the prelude.
- `answer2.patch`: `var-captured`, no lambda or local fun assigns a
  `var` declared outside it; `var-in-tx` and `check/tx.go` go.
- `answer3.patch`: `val-fun`, no top-level `val` holds a function.
  Each patch is the code alone, on `6be0dc5`: the tests that then fail
  are not changed.
- `iface/`: DEV-2224's `r6` with its lambda behind an interface. It
  passes `answer3.patch`, and one caller is still answered with
  another's text. `r6`'s own `main.go.txt` and `client.go.txt` drive it.
- `localfun/`: the same `var`, assigned by a local fun.
- `rerun/`: three ways round `var-in-tx` that pass today.
