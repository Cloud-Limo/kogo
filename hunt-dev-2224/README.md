# DEV-2224 — programs that show a fault

Each directory is one program, checked and emitted with Kogo at `9b2b3ba`,
built with `go build -race` and run against a throwaway database with two
tables (`hunt_log (id, note unique)`, `hunt_pair (k, v int)`). They are not
part of the module's build: `go test ./...` does not reach them. To run one,
make a Go module beside it that replaces `github.com/Cloud-Limo/kogo` with a
checkout, emit `src/` into `out/`, put the driver (`main.go.txt`, renamed to
`main.go`) under `out/cmd/`, and `go run ./out/cmd` with `DATABASE_URL` set.
The driver files carry a `.txt` suffix so the module's own `go build ./...`
does not reach them. The report (this run's document) says what each shows.

- `r6/`, `r7/` — finding 1: a lambda kept in a top-level `val` is shared
  between requests; one caller read another's text (`r6`), and a sealed
  value in the `var` ended the process at a caller-chosen address (`r7`).
- `n2/` — finding 2: a package whose name ends in `_` meets a local.
- `n3/` — finding 3: a package named `b` meets `Equal`'s parameter.
- `p3/` — finding 4: a recursion, `padStart` or a doubling to a caller's
  number ends the process. `probe.sh` drives it.
- `tx/`, `dl/` — item 1, transactions: all sound. `dl` is a real deadlock
  and a nested `db.tx`.
- `eq/` — item 4, equality against kotlinc: identical (`kogo.out`, `main.kt`).
- `b5/`, `a5/` — item 5, bindings and `@ForHost`/actions: sound.
