# The checker's port to Kogo

DEV-1813, 16 Dec 2026. A plan on paper; no code lands with it. Greg
ruled on 16 Dec 2026 that the port goes ahead, on DEV-1811's sketch:
the shape is clean and well under 3 times the Go checker's time. His
rule for what it asks of Kogo: "We should make any change to Kogo
required to facilitate the port of the checker that does not make
gross Kogo, or pushes hard against its existing nature." Greg ruled
on each of the plan's choices on 16 Dec 2026, in the sitting of
DEV-1813's `Guide:` note, and the plan is folded to his rulings,
listed at its end.

Read at `main` efde0f2, the sketch at `research-dev-1811` fb83fa0
(`selfhost/check/*.kg`, 939 lines), cusoon2 `renew` 6f852350821b.
`check/` is 7,989 lines outside tests, 6,685 without comments.

## 1. The design

The Go checker keys facts by tree pointers, links symbols by pointers
filled in later, and changes one `checker` struct from every fun. The
Kogo checker does each another way, as the sketch did:

- **Nodes are numbered by their place**: `Node(file, offset, kind)`,
  `file` the file's index in the check. Both checkers compute it, the
  parser is unchanged, and the comparison is a join on it. The harness
  asserts that no two nodes share one.
- **Every fact is in a `Table` keyed by the node.**
- **A symbol links to another by a key looked up.** A type by package
  and name (`a.Outcome.Ok`); a fun or a var by the node that declares
  it, a destructured var with its index; what has no node (a data
  class's `copy` and `toString`, an enum's `valueOf` and entries,
  `this`) by its owner's name and its kind.
- **The tables are passed in one value, `Ctx`.**

**The tables.** The brief's six are the sketch's `Types` and the five
it left out, `Uses`, `Calls`, `Vars`, `Funcs` and `Narrowed`;
`check/info.go` has fourteen, and all are ported under their Go names,
keyed by `Node`. `Types`, `Narrowed` and `Fails` hold a `Ty`; `Uses` a
`Ref` (`VarRef`, `FunRef`, `TypeRef` or `RowRef`, each a key but
`VarRef`, which slice 2 built holding the `VarSym` itself, since an
enum's entries, `this` and a path of properties have no node to key
it by; a `Var` is found by `==`, field by field);
`Calls` a `CallFact` (the fun's key, type arguments, receiver node,
argument nodes per parameter); `Vars` a `List<VarSym>`, always put
whole and never appended (section 2); `Funcs` and `Classes` the
symbol's key; `SQL`, `APIs`, `Queues`, `Works`, `Commands` and `Envs`
what the Go's hold, keys for pointers, `Envs` by file index.

`Ty` is a sealed interface: `Named(decl, args)`, `Nullable(elem)`,
`FuncTy(receiver, params, result)`, `Param(owner, name)`, `Unknown`.
A type parameter carries its fun's or class's key, which mends the
sketch's shortcut of telling an open one by `name.length == 1`.

**`Ctx`** holds three things. The handles: `decls`, `facts`, and what
flows up and out, the errors (a `Pile<Error>`), the graph of reads, the
vals holding an unread `Either`, the lambdas that act, each owner's SQL
literals and the calls refused in a `Tx` (`txCalled`). Where the checker
is: the Go struct's other fields (file, package, owner, `result`,
`raise`, `inTx`, `straight`, `buried`, `lambdas` and the rest), plain
properties changed by `copy` on the way down. The scope: locals and what
is known of them, which slice 2 built as a `Scope` in `Ctx`, pushed
by `copy` on the way down, whose `names` `Table` and `known` `Cell` a
block's statements write as the Go writes its scope's maps, so that
`stmt` gives a type alone, not a `Ctx` beside it as the
`cx = cx.with(name, v)` first planned here would. So
`push`/`pop`, `defer` and the queued closures (`later`, `sigs`,
`bodies`) go. The phases are loops over the declarations in
`CheckWith`'s order (declare; imports and opt-ins; import cycles; tests;
signatures; bindings, overloads and internals; the lists; bodies; vals;
the whole-program rules), each in the order the Go queues it, which
decides the order of two errors at one place. The one flag a body sends
up, `acted`, is a `Cell<Boolean>` made for each body.

### Packages, imports and visibility

The sketch looked names up flat; its Answer puts its 23% of disagreeing
facts on cusoon2's port down to packages and SQL. The port follows the
Go's `pkg`, `imports`, `homes`, `findType`, `visible`, `see` and
`importAll`. A package's declarations are in tables keyed by `Qual(pkg,
name)`. A file's imports are a `Table<Imp, Qual>` keyed by `Imp(file,
local)`, so `import ... as` is one entry and not the Go's renamed copy
of the package. `homes` gives the import's `Qual`, the file's package,
then `kogo`. Each symbol carries `Vis(pkg, file, visibility, markers)`,
read by the same `visible` and `see`; private vals are keyed by
`Imp(file, name)`, as the Go's `privKey`.

### The rules and their errors

A rule's check stays in the fun where the Go makes it, under its name,
with its code and message word for word: 341 calls of `errorf`, with
138 codes written in them. `Ctx.error` adds a `selfhost.syntax.Error`
with the line and column of the node's `Pos`, which the Kogo tree
already carries, after the Go's `an` regex ("a Int" to "an Int"); the
pile is sorted stably by file order, line and column at the end, as
`CheckWith` does. The rule `return-type`, from `body` in
`check/decls.go`:

```go
case d.Expr != nil && d.Result == nil:
	if t := c.expr(d.Expr, nil); !fits(t, tUnit) {
		c.errorf(d, "return-type", "%s gives a %s: state its return type, fun %s(...): %s", d.Name, t, d.Name, t)
	}
```

```kotlin
d.expr != null && d.result == null -> {
    val t = cx.expr(d.expr, null)
    if (!fits(t, tUnit)) {
        cx.error(d.pos, "return-type", "${d.name} gives a ${t.text()}: state its return type, fun ${d.name}(...): ${t.text()}")
    }
}

// error records an error at pos in the file at hand, and answers
// unknown, so that what reads the value says no more.
fun Ctx.error(pos: Pos, code: String, message: String): Ty {
    errs.add(Error(file.name, pos.line, pos.column, code, articled(message)))
    return Unknown
}
```

`d.expr` narrows as a path of a parameter's properties (spec 4). A
message names a type by `text()`, never `"$t"`, which prints the data
class; the comparison catches a slip. The Go asks whether a step added
an error, `len(c.errs) == errs`, in seven places: in Kogo the pile's
size (C6).

### The application's forms and the SQL pass

`api.go`, `work.go`, `commands.go` and `tests.go` read the lists'
declarations against the funs' signatures. They port as the rest, into
their tables, and come late (slices 4 and 5): nothing else reads them.

The SQL pass stays Go: it prepares text the checked program holds,
which principle 4 and spec 10.1 keep out of Kogo (DEV-1668). The Go
checker takes it as `Signatures`, a Go func; the Kogo checker takes a
function value, `(SqlAt) -> Signed`, `SqlAt` the literal's node, text
and parameter spans, `Signed` a data class mirroring
`sqlpass.Statement` or its error. The Go that runs the Kogo checker
(the harness, later `kogo`) wraps `sqlpass.Checker` in about 60 lines.
Postgres stays the type checker for SQL, and its 427 ms of a check of
cusoon2's port does not move.

## 2. Trial readings

The Go reads an expression a second time in three places, and undoes
what it recorded in one. Found by reading each of the 67 calls of
`c.expr`, `c.value`, `c.lambda` and `c.raiseBlock` in `check/` against
its callers:

1. **`ranked`** (`check/call.go`), the one trial with an undo. On a
   `+` or `-` of a `List` or a `Set` where the prelude's element form
   and collection forms are left, the operand is read against each
   collection form in turn, `c.trials` raised, and the first it fits
   with no error is taken. After a form it does not fit, the Go puts
   back four things: the errors, the owner's SQL literals (`c.stmts`),
   `acted`, and the `Vars` that `local` appended (listed in `tried`).
   Nothing else: `Types`, `Uses`, `Calls`, `Narrowed`, `Fails`,
   `reads`, `unread` and `acting` keep the failed reading's entries,
   which the next reading of the same nodes overwrites. And
   `txCalled`, the one it is wrong to keep: `txCalls`
   (`check/table.go`) marks a call it refused in a block that holds a
   `Tx`, the undo drops the error but not the mark, and the next
   reading skips the call. So `xs + db.tx { tx -> count(); listOf(1)
   }`, `count` a local fun assigning an outer `var`, passes, where the
   same lambda bound to a `val` first gets `var-in-tx`.
2. **`resolve` after every form failed** (`check/call.go`): the operand
   is read once more with no type wanted, as any argument; nothing is
   undone.
3. **`apply`'s whole literal** (`check/call.go`): one that fits a
   `Long` parameter but not as read is read again as a `Long`; only its
   `Types` entry changes.

Not trials: `byLambda` reads its lambda once, with the parameter types
every candidate shares, and `apply` keeps that reading (`typed`);
`loose` reads only arguments nothing has read.

**The Kogo checker types again, as the Go does, and undoes nothing**,
because every fact is put whole under its node. A second reading
writes the same keys. `Vars` is the one table the Go appends to: in
Kogo a destructuring puts its list once, so a second reading
overwrites it, and `tried` and `trials` go. What is not keyed by node,
the errors, `acted` and the owner's SQL literals, a trial gets of its
own, and so does `txCalled`, a guard a second reading reads rather
than overwrites:

```kotlin
// trial is a place to read an operand on trial: its facts stay, and
// the next reading of the operand writes over them, but its errors,
// action flag, SQL literals and refused Tx calls are its own.
fun Ctx.trial(): Ctx =
    copy(errs = pile(), acted = cell(false), stmts = pile(), txCalled = table())

// keep takes a trial's flag, literals and refused calls once its form
// is taken: only a trial that raised no error is, so there are no
// errors to take, and no refused calls either while that holds.
fun Ctx.keep(trial: Ctx) {
    if (trial.acted.get()) {
        acted.set(true)
    }
    trial.stmts.toList().forEach { stmts.add(it) }
    trial.txCalled.toMap().keys.forEach { txCalled.put(it, true) }
}
```

**The Go is mended first**, in an issue of its own the lead files:
`ranked` puts `txCalled` back with the rest (about 6 / 4), so that
the comparison does not hold the Kogo checker to the bug.

**Is typing again right?** At places 2 and 3 the Go itself types again.
At place 1 it does too, and undoes only the lists it appends to and a
flag, which the trial's own handles replace. Typing again is wrong at
one place only, `txCalled` above, which is a guard and not a fact; the
trial's own table mends it. Nested trials need nothing more: an inner
trial keeps into the outer trial's handles, which the outer drops if its
form fails, as the Go's `tried` spans `c.trials`. As in the Go, a
reading that ends in an error may keep a fact a failed trial wrote:
facts are promised, and compared, only on a program with no errors
(section 5).

**Cost.** A `Ctx` copy, two `Pile`s and a `Cell` per trial; the
readings are exactly the Go's. With a scratch counter in `ranked`, not
committed:

| Input | Trials | Failed forms | Deepest | Typed nodes |
| --- | --- | --- | --- | --- |
| `selfhost/syntax` | 26 | 17 | 1 | 10,810 |
| cusoon2's port, 152 files with tests, no database | 125 | 11 | 2 | 72,607 |

Neither read a whole literal again. **Where overloads with lambdas
nest:** `ranked` refuses a lambda operand, so no lambda is on trial
itself. A lambda inside an operand, `xs + ys.map { f(it) }`, is read
with each reading of it: at most 2 on a `List` (one form, then
`resolve`), 3 on a `Set`, multiplied by each trial nested in its
body, so 3^d at depth d. Both checkers pay that; the port changes
neither the count nor its bound.

## 3. The changes to Kogo the port wants

Sizes are code / tests. Kinds: (K) a name of Kotlin's with Kotlin's
meaning; (S) a limit of the subset; (O) a name or form of Kogo's own;
(E) what the emitter writes; (G) the prelude's Go alone. Landed, and
not planned here: DEV-1814 (K), `withIndex`, `dropLast`, `lastOrNull`,
`toMap`, for the sketch's ten `mapIndexed { i, x -> i to x }`;
DEV-1815 (G), `Table`'s Go map keyed by `K`, the sketch's largest
cost.

**C1. A `Table` keyed by a data class. (O) and (E). Ruled yes,
DEV-1821.** Use: `facts.types.put(Node(file, e.at().offset,
kindOf(e)), t)`, and `Imp` and `Qual` as keys, in most of the checker's
tables. Today: the sketch's `file.toLong() * 1099511627776L +
offset.toLong() * 32L + kind`, unpacked for the dump, and
`"$file:$local"` strings. Change, the whole rule: a key is a `String`,
an `Int`, a `Long`, a `Uuid`, an enum, or a data class whose every
property is a key, so a key inside a key is one; a nullable property,
a `Double` and a `List` stay refused. Where the table's type names a
data class as its key, the emitter writes the key's type, and the
prelude's Go keeps a real `map[K]int` for it (`Keyed_fun`,
`Keyed_Get`, `Keyed_Put`); a table keyed as today keeps `Table_fun`,
`Table_Get` and `Table_Put` untouched. Not through a generic fun's
type parameter, whose type the emitter cannot write: `table-key` goes
on refusing a generic fun's call that binds a keying parameter to a
data class (DEV-1816), said in spec 7.2 and the error. Measured in a
scratch copy, a `get` by a three-`Int` key takes 10.8 ns and a `Long`
key's does not slow. Spec 7.2 and `prelude/table.kg`'s comment
change. About 65 / 60.

**C2. `Table.getOrPut(key) { default }`. (O, on `MutableMap`'s name
and meaning.) Ruled yes, DEV-1824, after DEV-1821.** Use: the Go's
three symbols "made when first called" (`copy`, `toString`,
`valueOf`) and an alias's type once read, `made.getOrPut(key) {
copyOf(d) }`. Today: `made[key] ?: copyOf(d).also { made.put(key, it)
}`. It does not mend the sketch's own case, a list appended under a
key, which stays `t.put(k, (t[k] ?: listOf()) + f)`. Change: a `change
external fun` with a lambda, run only when the key is not there, whose
result is stored and answered, held to `put`'s rules; its Go is
written for `Table_` and `Keyed_` both, so it follows C1. About 18 /
20.

**C3. `!is`. (S) Ruled yes, in an expression only, DEV-1822.** Use:
`if (a !is Lambda) return null`, where the Go has about 20 `x, ok :=
e.(*T)` lines tested by `!ok`. Today: `!(a is Lambda)`, which already
narrows after the `return`. Change: `x !is T` in an expression is
parsed to the tree `!(x is T)` gives, as `!in` is, in both parsers
kept equal; the checker and the emitter learn nothing. As a branch of
a `when` it stays refused. Spec 6's "There is no ... `!is`" changes.
About 20 / 25.

**C4. `is` on a sealed interface that is not a variant. Ruled no.**
Kogo is not changed. Where the Go has `s.(syntax.Expr)`, `case
syntax.Expr:` and `at.(syntax.Expr)`, the port writes `fun
Stmt.asExpr(): Expr?`, a `when` with a line for each variant, `this`
for each of the 16 kinds of expression and `null` for each statement,
and no `else`: so a new variant of `Stmt` is refused by
`when-not-exhaustive` until it has a line, where the sketch's `else ->
null` hid it.

**C5. A field-by-field `==` for data classes. (E) Landed as
DEV-1819.** `unify`, `fits` and `join` compare `Ty`s constantly, and
`rt.Equal` by reflection was 9 to 13% of the sketch's time; an `==` on
a data class or a sealed interface now compares field by field.

**C6. `Pile.size`. (O, on `MutableList`'s name.) Ruled yes, DEV-1823.**
Use: `if (cx.errs.size == before)`, the Go's seven places, and a trial's
"raised no error". Today: `errs.toList().size`, a copy of the pile at
each local `val` (`check/stmt.go`), quadratic in a program with many
errors. Change: `external val <T> Pile<T>.size: Int`, a read, allowed
wherever `toList()` is. 4 / 6.

**C7. `String.replace(regex) { m -> ... }`. (K) Landed as DEV-1818;
moved onto `Re2` as `re.replace(input) { m -> ... }` by DEV-1354.**
For the Go's `an`, in every message.

**No change needed.** A smart cast after an early `return`: spec 4 has
it, and a probe at efde0f2 passes `kogo check` with `if (!(e is Lit)) {
return 0 }` then `return e.n`, and with `val x = e ?: return 0`. The
sketch's 69 differing facts came in some part from its own checker not
narrowing there, and in part from type parameters it left unbound. A
smart cast on a local `var` stays refused (spec 4); the port binds a
`val`.

**Ruled no: Kotlin's inference of `listOf()` from an `if`'s other
branch** (sketch gap 8, `type-arguments`). (S) Kogo stays as it is.
It needs a second reading of a branch, a new trial site with its
cost, and `listOf<Ty>()` is plain Kotlin, needed twice in 939 lines.

## 4. The slices, in order

Each slice lands on `main` in `selfhost/check/`, in the Go's file
names, beside the Go checker and compared with it (section 5); none
changes what an author sees, since `kogo` runs the Go checker. Sizes
are Kogo code / Go harness and test lines, the Kogo taken as line for
line with the Go it replaces, as the sketch's projection (6,000 to
7,500) did.

| # | Covers | Go it replaces, lines without comments | Size | Waits on |
| --- | --- | --- | --- | --- |
| 1, DEV-1825 | The frame: `Node`, `Ctx`, the fourteen tables, `error`, the dump. The declarations: packages, imports, visibility, `declare`, signatures, classes, `conform`, `overloads`, `internals`, aliases, written types, import cycles, binding files | `info`, `decls`, `types`, `cycles`, `extension`: 1,752 | 1,800 / 300 | C1 (or the packed `Long`) |
| 2 | Expressions, calls and statements: names, operators, narrowing, `when`, overloads and `ranked`'s trial, lambdas, raise scopes, `Fails` | `expr`, `call`, `stmt`, `raise`: 2,573 | 2,500 / 60 | C3, C6 soft |
| 3 | Markers and Kotlin's refusals, with the two generated tables, which `members.kt` and `receivers.kt` would write as `.kg` too | `marker`, `kotlin`, the two `_gen`: 407 | 400 / 30 | none |
| 4 | The effects: actions, `Table`'s rules, transactions held too long, gates, rows, tests | `action`, `table`, `held`, `gate`, `rows`, `tests`: 427 | 450 / 20 | none |
| 5 | The application's lists | `api`, `work`, `commands`: 1,030 | 1,000 / 40 | none |
| 6 | SQL: the five calls, rows and parameters, through the Go wrapper | `sql`: 496 | 500 / 120 | none |

About 6,650 / 570 in all. **Slice 1 is first** because every later
slice finds a name through its lookups, records into its tables,
reports through its `error`, and copies its form: the keys, `Ctx`, the
dump's line, the harness. Its facts are also the ones the sketch got
wrong. Slice 2 is the largest and may land as two PRs split by file
(`expr`, `stmt` and `raise`, then `call`), the first held to its
agreement rising until the second lands. Its wait on C3 and C6 is
soft: should either not have landed, it writes today's form (`!(x is
T)`, `errs.toList().size`). `Stmt.asExpr()` is its form, C4 being
refused.

**The sketch's code is written again, not grown.** Its keys, its
flat lookup and its `Ty(name, args)` all change under section 1, so
slices 1 and 2 start from the Go, in the Go's file names; the
sketch's `apply` and `unify` are the starting draft for theirs.

**The pace**, from the log: the sketch's 939 lines took one run of 11
minutes, so the writing does not set the time. What the pace does not
shrink: Greg's calls, all made on 16 Dec 2026 but the switch's, and
a cost that lasts, two checkers kept in step until a switch or until
the Kogo one is dropped.

**Where this departs from `doc/porting.md`.** Its rule is to
transliterate, and this port cannot: the Go's shape is what Kogo
refuses. It keeps the Go's file names, fun names and order, its
comments, and each rule's message word for word, so the two read side
by side fun by fun. It departs where section 1 says: a map write by
pointer becomes a `put` under a `Node`, a pointer link a key looked
up, the struct's fields `Ctx`'s properties or handles; `push`/`pop`,
`defer`, `later` and the trial's undo go; a type switch is a `when`.
Each slice's handoff lists every fun not the Go's and every fun three
or more lines longer than its Go, each with its cause, as `porting.md`
asks.

## 5. How each slice is held to the Go checker

The sketch's harness compared `Types` on four files and asserted 97%.
It becomes `selfhost/out/checkcmp` on `main`, under the `selfhost`
tag, run by `mise run selfhost-check`, with both checkers on the same
parsed trees:

- **Every error**, as its whole JSON line (file, line, column, code,
  message), in order, on every input.
- **Every fact**, as the text `check_test.go`'s `dump` writes for
  `TestFacts` (each node's type, use, call, narrowing, vars, fun,
  class and failure), `TestSQLFacts`'s for `SQL`, and a line per entry
  for the five application tables; the Kogo checker writes the same
  text from its tables. Facts are compared only where there is no
  error, as the emitter reads them only there.

The inputs: every source `check`'s tests hand to `run`, about 730
cases marked with an error's place and those that pass, each with the
tests' own bindings, written with the Go's errors to a directory by a
hook of about 20 lines in `run` when `KOGO_CHECK_CORPUS` names one;
`examples/*.kg`, as `TestFacts` reads them; `kotlin/refused/` (59
files); `selfhost/syntax` and `selfhost/check` itself; and cusoon2's
port under `KOGO_CHECK_PORT`, by hand at each slice's handoff as the
sketch did, with a database from slice 6.

Each slice names the tables and codes it covers. The harness fails on
any difference in what is covered and counts the rest as not yet
covered; no percentage is asserted. It adds nothing to `go test ./...`,
which the tag keeps it out of. `mise run selfhost-check` takes, as I
estimate and have not measured, about 30 s cold: an emit and build of
some 10,000 lines of emitted Go, and two checks of about 800 small
programs.

**The merge check, as Greg ruled.** It stays out until he is weighing
a switch, as DEV-1772's ruling 6 kept the parsers' comparison out.
Each slice's PR runs it first, mends whatever has drifted from the Go
checker of the day, and gives the result in its handoff; so does the
first PR of any later work on the Kogo compiler. When a switch is
weighed, it joins the merge check for every PR that touches either
checker or either parser (the checker comparison reads the Kogo
parser's tree), for a stretch Greg names before the switch (section
6, item 5). From then each checker change is made twice: the lasting
cost named in section 4.

## 6. The gate

Greg, 14 Dec 2026: "Go holds the parser ... we need the compiler to be
viable before leaning on the Kogo parser / lexer etc." No switch is
proposed here or at any slice. Before one is:

1. Every error and fact agree on every input of section 5, cusoon2's
   port with its database included.
2. A whole `kogo check` of cusoon2's port, with the Kogo parser and the
   Kogo checker, is measured beside the Go-built one and falls in
   Greg's band of 16 Dec 2026: within 2 to 3 times, or under 2 s.
3. The emitter reads the Kogo checker's tables, ported or through a
   bridge: a checker nothing downstream reads is not switched to alone.
4. The seed DEV-1668 left open, how the first Kogo-built compiler is
   built (its own emitted Go kept, or the Go compiler kept beside it),
   is ruled.
5. The merge check has held the two in step for a stretch Greg names.

## 7. What follows the checker

Unplanned here. The emitter, about 2,700 lines of Go reading `Info`,
would read the same fourteen tables by `Node`, building text with a
`Pile<String>` and `joinToString` where Go has `strings.Builder`. The
SQL pass stays Go behind its wrapper: its catalog queries could be
`sql` literals, its prepare and describe cannot. The command needs
files, directories, processes and exit codes, which DEV-1668 found to
be a package of Kogo's own, not a new form. Each waits on the gate and
wants its own plan.

## Greg's rulings, 16 Dec 2026

1. C1, a `Table` keyed by a data class: yes, the whole rule. DEV-1821.
2. C4, `is` on a sealed interface not a variant: no. `decisions.md`.
3. C3, `!is`: yes, in an expression only. DEV-1822.
4. C6, `Pile.size`: yes. DEV-1823.
5. C2, `Table.getOrPut`: yes, after C1. DEV-1824.
6. `listOf()` inferred from the other branch: no. `decisions.md`.
7. The comparison in the merge check: out until a switch is weighed.
   `decisions.md`.

Not Greg's, and landed: C5 (DEV-1819), C7 (DEV-1818). Slice 1 is
DEV-1825.
