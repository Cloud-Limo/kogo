# Kogo v0 specification: commands

## 17. Commands

A command is work that a person or a deploy script runs from the
command line: the binary runs a fun by name, and reads its flags into
the properties of the fun's input. Whoever runs the binary on the
server is trusted, so a command has no `Request` and no gate. Kogo's
own commands, `kogo migrate` among them, are not these:
`doc/commands.md` has them.

```kotlin
commands admin {
    recordAbn
    setPayid
}

data class AbnInput(val business: String, val abn: String, val gstRegistered: Boolean)

fun recordAbn(db: Db, env: Env, input: AbnInput): Either<String, String> = either {
    db.tx(serializable = true) { tx -> recordAbnCheck(tx, input.business, input.abn, input.gstRegistered) }.bind()
    "ABN checked: ${input.business}"
}
```

```
$ shop recordAbn --business acme --abn "51 824 753 556" --gstRegistered true
ABN checked: acme
```

### 17.1 The list

- `commands name { f, g }` is a top-level declaration, a list as `api`
  is (15.1), whose entries are separated as `api`'s are. `commands` is
  a name like any other elsewhere. Each entry is a fun's name and
  nothing more.
- Every fun a list names is one top-level fun in scope, as in an `api`
  list, named by its own name: a fun imported under another name is a
  compile error.
- A list names at least one fun, and no fun twice. A fun may stand in
  more than one list. No two lists of a package have one name.
- The list's name is what the application's Go `main` runs it by: the
  emitter writes `commands admin` as the Go value `Admin`, a
  `command.List` (package `github.com/Cloud-Limo/kogo/prelude/kogo/command`),
  and `main` runs it with
  `command.Run(db, env, admin.Admin, name, args, os.Stdout, os.Stderr)`,
  which gives the exit code.
- Each fun is an ordinary fun: any code may call it, and nothing but
  the list marks it.

### 17.2 The shape

Every fun a list names has one shape:

```kotlin
fun name(db: Db, env: Env, input: I): Either<String, String>
```

- It takes a `Db`, and opens its own transactions with `db.tx`, so it
  may act between them (7.1).
- `Env` is the application's environment, a data class, as an
  operation's is, and holds what one may (15.2, `env-holds`); the
  funs of one list take one `Env`.
- `I` is a data class, a flag for each property, or `Unit` for a
  command that takes no flag. It has no type parameters, and its
  constructor is not marked, private or internal (15.4).
- It returns `Either<String, String>`: a refusal, or what it did, in
  words.
- It has no type parameters and no default values.

Any other shape is a compile error, `command`, that says what to
change; an input that is not one of these, `command-input`.

### 17.3 The flags

- A command's name is its fun's name as written, and a flag is a
  property's name as written, after `--`: `recordAbn
  --gstRegistered true`, camelCase, so that a search for a property
  finds its flag.
- A flag's value is read as an operation's JSON value is (15.4), by
  the same reader. The value of a `Boolean`, an `Int`, a `Long` or a
  `Double` flag is `true`, `false` or a number written as JSON writes
  one, and is held to what that type holds there: `1.0` is no `Int`,
  `NaN` no `Double`. The value of any other flag is its text: a
  `String` as it is, a `Uuid`, a `LocalDate` (`2026-11-30`), a
  `LocalTime` (`10:30`) or an enum's constant's name read as 15.4
  reads that string.
- A property is a `Boolean`, an `Int`, a `Long`, a `Double`, a
  `String`, a `Uuid`, a `LocalDate`, a `LocalTime`, an enum of the
  application's, or one of them nullable. Any other, a `List` or a
  data class among them, is a compile error: a flag holds one value.
- A flag of a nullable property may be left out, and the property is
  then `null`; given, it is read as its type's. Every other flag is
  given. A property with a default value is a compile error, since a
  flag left out does not take it: make it nullable.
- Reading is strict. A flag that the input has not, any word that is
  not `--name value`, a flag given twice or with no value, a flag that
  is missing, and a value that does not read are each refused on
  stderr, before the command runs, with the command's flags listed,
  and the exit code is 1:

  ```
  setTotal: --colour is not a flag of the command
  setTotal's flags:
    --number
    --totalCents
    --status, or left out
    --checkedOn, or left out
    --notify
  ```

  A flag is listed by name, a nullable one with `, or left out`; what
  a value of a flag must be is said by the reader's refusal of it:
  `setTotal: --checkedOn is not a LocalDate, a day written
  YYYY-MM-DD`.

- A name that no command of the list has, the empty name among them,
  is refused with the list's commands named, and the exit code is 1:
  `"refund" is no command: name one of setTotal, showTotal`.

### 17.4 The outcome

The outcome is the exit code:

| The command | Printed | Exit code |
| -- | -- | -- |
| gives a `Right` | its text, on stdout | 0 |
| gives a `Left` | its text, on stderr | 1 |
| panics (section 8) | `panic:`, the panic and its trace, on stderr | 2 |

A panic is not recovered: what is printed for it and the exit code 2
are Go's runtime's own, and `main`'s deferred calls still run.

A flag or a name that is refused (17.3) is exit code 1, and the
command does not run. Nor does it on a pool that Kogo refuses (15.5),
which is a panic.
