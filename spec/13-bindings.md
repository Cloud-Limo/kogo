# Kogo v0 specification: bindings

## 13. Bindings

A binding declares what Go code provides. It compiles to nothing. The
prelude is written as bindings, so its signatures are Kogo source: the
checker reads them like any other file, and so can an author.

```kotlin
external class Http
external fun Http.ask(endpoint: Lookup, fields: List<Field>): Either<HttpFailure, Json>
action external fun Http.perform(endpoint: Action, fields: List<Field>): Either<HttpFailure, Json>

external object Uuid {
    fun parseOrNull(text: String): Uuid?
}

external class List<out T>
external fun <T> listOf(vararg elements: T): List<T>
external val <T> List<T>.size: Int
external fun <T, R> List<T>.map(transform: (T) -> R): List<R>
external fun <T> List<T>.firstOrNull(): T?
external fun List<Long>.sum(): Long
```

- `external object` holds functions called on its name:
  `Uuid.parseOrNull(text)`. They have no effect: an object is reachable from
  anywhere, and section 7 has effects arrive as parameters.
- A binding with an effect, an outbound call, takes a handle: an
  external class such as `Http`, passed to the function that calls out
  as `Tx` and `Db` are, so the signature shows it. Nothing checks that
  a binding keeps to this; it is the rule for whoever writes one.
- `main` makes each handle once, and each request, queue's row and
  command is served with a copy of the environment whose `Http`, `Log`
  and `Smtp` know which call they serve. A line that `Http` or `Log`
  writes names it: `request` and `operation`, `queue` and an effect's
  row's `id`, or `command`. A call out ends at the handle's own
  `Timeout`, or when the time of the call it serves is up (15.5, 18.4)
  if that is sooner. Kogo code writes nothing for this.
- So a handle is a property of the environment, nullable or not, or of
  a data class that is itself such a property and not nullable. One
  held anywhere else, as in a list, stops the start with a panic that
  names the property. The start cannot see one that a function of the
  environment captured: it keeps its own `Timeout` and names no call.
- A binding runs a lambda it is handed before it returns, or hands it
  a `Tx`, as `db.tx` does (7.1). `committing` (16.1) is the
  exception: it hands its lambda to the test runner, which runs it
  once with a `Db`; an action in it is a test's, refused as
  `unmarked-action`.
- `external class Name<T>` names a type that Go implements. It has no
  body, and Kogo code cannot construct or implement it. An external
  object may share its name, which gives `Uuid.parseOrNull(text)`.
  `kogo.rpc`'s `Row<E, I, A>` and `ApiList` are the one place Kogo
  code makes a value of one, by a name: in a test file, an api list's
  name is its `ApiList`, and `list.operation` its row (16.5).
- `external fun` and `external val` declare a function and a property
  with no body. Every member of an external class is declared this way,
  with the class as the receiver. One with a receiver is a member: it is
  in scope wherever a value of that type is, and is never imported.
- Two things are allowed in a binding and nowhere else: `out` on an
  external class's type parameter, and `vararg` on a parameter, which
  then takes any number of arguments. A binding's receiver is not
  nullable either (section 5).
- `action external fun` marks a binding that changes something
  outside (7.1): `Console.println` and `Http.perform` are actions.
  Any other binding says nothing, `Console.readln`, `Clock.now` and
  `Http.ask` among them, and nothing checks that it is right to.
- `@go("package")` names the Go package of the declaration it precedes.

Bindings are written by whoever maintains the prelude, and by an
application for its own extensions (13.1). A program's code never
contains `external` and never names a Go symbol. (`@go` is the
binding's own syntax, not an annotation in the sense of section 11.)

Kogo's `kogox` packages (section 12) are written as the prelude's
are, and may declare what the prelude's may; 13.1's rules are an
application's alone. `kogo` reads them only when a file imports one.

### 13.1 An application's own extensions

An application may wrap Go of its own, with no effect, in binding
files of its own: its extensions. Each command of `kogo` takes
`-ext <dir>` after its name; every `.kg` file under that directory is
such a file, and a program's own walk passes over it. The Go behind a
binding file is the Go package in that file's directory, which lies in
a Go module, the application's: Kogo's `go.mod` does not change. An
extension documents itself in its binding files' comments, as the
prelude does (section 12).

```kotlin
// geometry/geometry.kg, beside geometry/geometry.go
package example.geometry

@RequiresOptIn
annotation class Extension

enum class Turn { Left, Right, Straight }
sealed interface Corner
data class Point(val x: Double, val y: Double) : Corner
data object Origin : Corner
data class Polygon(val name: String, val corners: List<Corner>)

@Extension external fun area(polygon: Polygon): Double
@Extension external fun bend(a: Point, b: Point, c: Point): Turn
```

- A binding file declares `external fun`s, data classes, data objects,
  enums, sealed interfaces and markers, and nothing else, and its types
  declare no funs (`extension-decl`).
- **Pure only.** An extension takes values and gives a value. It takes
  and gives no handle (`Db`, `Tx`, `SerializableTx`, `Raise`, `Http`,
  `Console`, `Log`, `Clock`, `Request`, `Smtp`, `Test`), nor a value
  that holds one,
  and has no type parameter, which could be handed one
  (`extension-handle`); it is not an `action fun` (`extension-action`).
  What reaches a database, a network or a clock is the prelude's. That
  its Go keeps to this is its author's word.
- **Marked.** Each `external fun` carries a marker (section 11) that
  the application declares, by any name (`extension-marker`), so a file
  that calls one begins with `@file:OptIn(Extension::class)`.
- **Its types are written in Go by hand**, as `kogo emit` writes the
  same declaration made in a program, and a mismatch fails `go build`:
  - A Go name is the Kogo name with its first letter in upper case
    (`area` is `Area`, `polygon.corners` is `Corners`); a type nested
    in another joins it with `_` (`HttpFailure_NotSent`). Where names
    would meet in Go, a lone function takes `_fun` (`Re2_fun`); of
    overloads, the first declared keeps its name (`Max`) and each later
    one is spelled with its types (`Max_Long_Long`), so a new overload
    goes after the ones it joins.
  - A data class is a struct whose first field is `_ struct{}` tagged
    `kogo:"Name"`, then one field a property, in order, tagged
    `kogo:"property"`, of the Go type `kogo emit` gives that property's
    type (`Int` is `int32`, `Double` is `float64`, `T?` is `*T`,
    `List<T>` is `kogo.List[T]` of `prelude/kogo`). A data object is a struct of
    the one field `_ struct{}` tagged `kogo:"Name,object"`.
  - An enum is `type Turn string`, a constant `Turn_Left Turn = "Left"`
    an entry, and `var Turn_entries = []Turn{...}` in order.
  - A sealed interface is `type Corner interface{}`; its variants are
    the data classes and objects that name it.
  - A function takes the Go types of its parameters, in order, and
    gives its result's.
  - A function with a receiver is `Type_name`, its receiver first:
    `external fun Point.norm()` is `func Point_Norm(this Point)`.
  - A parameter with a default is a pointer, `nil` when a call leaves
    it out: `by: Int = 2` is `by *int32`, and the Go gives the default.

  The surest way to write them is to emit the same declarations from
  a program's package and copy them.

### 13.2 What an application's Go may name

Kogo decides and Go hosts. An application's Go hands Kogo its tools
and serves the lists Kogo declares; it never calls a fun of the
program, which could be handed a `Db` of Go's own and so go around a
list's check. `kogo emit` writes the program's packages under Go's
`<out>/internal/`, which Go lets no package outside `<out>` import,
and beside them one package at `<out>`: what Go may name.

- each `api`, `commands` and `work` list, by its name;
- each `_op` value of an `unchecked` list (15.7);
- each data class and enum that a list's environment or an
  `unchecked` operation's input reaches, under its own name, with its
  chain where Go builds one;
- each top-level `val` marked `@ForHost`;
- when `kogo test` emits, each test file's environment and what it
  reaches, with its chain as a list's environment has, and every
  package that holds tests, so that a test main that imports this one
  package links them all.

```kotlin
@ForHost const val stripeVersion: String = "2026-02-25.clover"
```

```go
import app "ledger/out"

rpc.NewHandler(app.OpsApi, pool, env, log)
stripe := khttp.Service{Headers: map[string]string{"Stripe-Version": app.StripeVersion}}
```

- `@ForHost` goes on a top-level `val` that is neither private nor
  external, and on nothing else (`for-host`). The `val`'s type holds
  no function, through a nullable, a type's arguments, a data
  class's or an interface's properties or a sealed interface's
  variants, since Go could
  call one with a `Db` of its own (`for-host`). It is no marker (section 11): it demands nothing of a
  file that reads the `val`, and no marker is named `ForHost`
  (`marker`).
- Two names that would meet in that package, as two packages'
  environments both called `Env`, are refused (`go-name`): rename
  one.
- What it does not hold: the pool, which `main` opens and could query;
  a fun reached as a method of a value Go holds; an environment
  written as a struct literal with a property left out, where its
  chain would not compile; Go placed inside `<out>` by hand; the
  test's call (16.5), `rpc.CallRow`, which is exported, so that Go
  beside `main` can call a list's row with a request it made, with no
  power that `main`'s pool does not hold. Those stay a reviewer's.
