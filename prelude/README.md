# The prelude

Every package of Kogo's library, a line each: what it is for, and
whose meanings its names carry. A package's reference is its file: its
declarations, and its rules in the comments beside them.
`prelude_test.go` fails when this table and the `*.kg` files disagree.
`kogox`'s packages, which a program opts into, are listed in
`x/README.md`.

| Package | File | For | Its names mean |
| -- | -- | -- | -- |
| `kogo` | `kogo.kg` | Kotlin's core names, which every file has with no import | Kotlin's |
| `kogo` | `either.kg` | working with an Either value | Arrow's |
| `kogo.http` | `http.kg` | calling an outside service over HTTP | Kogo's own |
| `kogo.id` | `id.kg` | making an id | Kogo's own |
| `kogo.io` | `io.kg` | standard input and output, as the Console effect | Kotlin's, called on the effect |
| `kogo.log` | `log.kg` | the application's own log lines | Kogo's own |
| `kogo.mail` | `mail.kg` | building a message as EML, and sending it by SMTP | Kogo's own |
| `kogo.math` | `math.kg` | Kotlin's kotlin.math names | Kotlin's, with Go's results |
| `kogo.password` | `password.kg` | hashing a password, and checking one against its hash | Kogo's own, over Go's argon2 |
| `kogo.rpc` | `rpc.kg` | what an operation is handed of a request, and answers | Kogo's own |
| `kogo.sql` | `sql.kg` | what a statement gives: Postgres's `numeric` | Kogo's own |
| `kogo.test` | `test.kg` | what a test file is written with | `kotlin.test`'s assertions; the rest Kogo's own |
| `kogo.text` | `text.kg` | text that Kotlin would have Java's library write | Kogo's own; a pattern is Go's RE2, its functions Kotlin's `Regex`'s |
| `kogo.time` | `time.kg` | java.time's instants, durations, dates and zones | `java.time`'s; Kogo's own, over Go's, for a time written or read as text |
| `kogo.work` | `work.kg` | what a worker's runner hands a queue, and its answers | Kogo's own |
