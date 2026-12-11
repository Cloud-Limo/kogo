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
  as `Tx` and `Db` are, so the signature shows it. The request's
  deadline (15.5) is on its `Db`; `Http` does not carry it yet, and has
  its own `Timeout` alone. Nothing checks that a binding keeps to this;
  it is the rule for whoever writes one.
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
  `Console`, `Log`, `Clock`, `Request`, `Smtp`, `Test`), nor a value that holds one,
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
    would meet in Go, a lone function takes `_fun` (`Regex_fun`); of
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
