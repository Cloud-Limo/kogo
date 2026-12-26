# DEV-2221: programs that show a fault

Research, not part of Kogo: each directory is a program that `kogo
check` passes and should not, or that shows the printed table or the
emitted Go saying less than it promises. The run's report says what
each shows; the letters are its findings'.

Check one with the test database (`mise run testdb`):

    DATABASE_URL=postgres://kogo:kogo@127.0.0.1/kogo_test kogo check attack/dev-2221/<dir>

| Directory | Finding | What to see |
| -- | -- | -- |
| `marked-in-list` | A | `kogo check` passes: `api.kg` names four marked funs and opts in to nothing |
| `table-same-bytes` | B | `kogo table` twice, with `api.kg`'s nine imports from `app.strict.desk` and then from `app.loose.desk`: the same bytes, `table.txt` |
| `gate-imported-as` | B | `kogo check` passes; the table prints `fromOurPage` and `mayAct`, the Go runs `app.loose`'s |
| `forhost-sealed/reflect`, `forhost-sealed/asserted` | C | `kogo emit` into a Go module, then `main.go.txt` as a `main` in another directory of it calls `wipe` |
| `env-reaches-held` | D | as C: `main.go.txt` makes a `Held` and a `Priv` from JSON and by the builder |
| `marked-text` | E | `kogo check` passes: `ts.kg` reads a marked property's text |
| `env-db` | F | `kogo table` prints no write for the check; `main.go.txt` serves the list and shows both writes stay |
| `gate-answers-nullable` | G | `kogo check` passes |
| `var-in-tx-alias` | H | `kogo check` refuses `e18` alone; `e15` is the finding, `e16` and `e17` are limits spec 10.7 names |

A `main.go.txt` is Go kept as text so that no tool of this repository
builds it: it imports the facade of the program emitted beside it, in a
module that requires Kogo. `env-db`'s deletes every row of `invoice`
and `look` in the database it is given.
