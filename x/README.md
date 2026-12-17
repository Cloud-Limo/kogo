# kogox

Kogo's packages kept outside its core, for what is general but
outside the request shape, a line each: what it is for, and whose
meanings its names carry. A program opts into one by importing it,
with its application's go.mod requiring this module at the commit it
requires Kogo at (`spec.md` section 12). A package's reference is its
file, as the prelude's is. `readme_test.go` fails when this table and
the `*.kg` files disagree.

| Package | File | For | Its names mean |
| -- | -- | -- | -- |
| `kogox.scan` | `scan/scan.kg` | text read by byte offset, and Unicode's tables | Kogo's own, on Go's tables |
