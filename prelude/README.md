# The prelude

Every package of Kogo's library, a line each. A package's reference is
its file: its declarations, and its rules in the comments beside them.
`prelude_test.go` fails when this table and the `*.kg` files disagree.

| Package | File | For |
| -- | -- | -- |
| `kogo` | `kogo.kg` | Kotlin's core names, which every file has with no import |
| `kogo` | `either.kg` | working with an Either value |
| `kogo.http` | `http.kg` | calling an outside service over HTTP |
| `kogo.io` | `io.kg` | standard input and output, as the Console effect |
| `kogo.log` | `log.kg` | the application's own log lines |
| `kogo.mail` | `mail.kg` | building a message as EML, and sending it by SMTP |
| `kogo.math` | `math.kg` | Kotlin's kotlin.math names |
| `kogo.password` | `password.kg` | hashing a password, and checking one against its hash |
| `kogo.rpc` | `rpc.kg` | what an operation is handed of a request, and answers |
| `kogo.table` | `table.kg` | state that changes: a Table, a Pile and a Cell, made in a fun and passed |
| `kogo.test` | `test.kg` | what a test file is written with |
| `kogo.text` | `text.kg` | text that Kotlin would have Java's library write |
| `kogo.time` | `time.kg` | java.time's instants, durations, dates and zones |
| `kogo.work` | `work.kg` | what a worker's runner hands a queue, and its answers |
