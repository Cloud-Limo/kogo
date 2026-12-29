# Kogo v0 specification

Draft of 2026-11-15. Kogo is a small language in Kotlin's
syntax that compiles to Go. This document and the files under `spec/` are the
whole language: a construct that is not described in them does not exist, even
when Kotlin has it. Section 14 lists the Kotlin habits that are most often
reached for by mistake, each with its replacement.

Source files end in `.kg`.

**Reading it.** This file is the language every author needs: sections 1
to 12 and 14. A form of the language's own that only some programs write
has a file of its own under `spec/`, which keeps the section's number, so
"15.4" is in `spec/15-operations.md`. Read this file, then the file of
each form you write:

| Section | File | For whoever writes |
| -- | -- | -- |
| 1 to 12, 14 | `spec.md` | any Kogo |
| 13 Bindings, 13.1 an application's extensions, 13.2 what an application's Go may name | `spec/13-bindings.md` | a binding, an extension, or Go that names the program |
| 15 Operations | `spec/15-operations.md` | an `api` list and its operations |
| 16 Tests | `spec/16-tests.md` | a test file's tests and their environment |
| 17 Commands | `spec/17-commands.md` | a `commands` list |
| 18 Workers | `spec/18-workers.md` | a `job`, an `effect` and a `work` list |

The library is not here: section 12 gives its rules and its corners,
and `prelude/README.md` its packages, a line each; a package's
reference is its file, `prelude/<name>.kg` for `kogo.<name>`, its
declarations and the comments beside them. Read `kogo`'s files,
`prelude/kogo.kg` and `prelude/either.kg`, and the file of each
`kogo.` or `kogox.` package a file imports.

## 1. The one rule

Where a construct is valid in both Kotlin and Kogo it means the same thing,
but for the one gap 5.2 names.
A Kogo file need not compile as Kotlin. A Kogo file imports only from
its own application, from `kogo.` packages and from the `kogox.`
packages its application requires (section 12), whose names keep
Kotlin's, `java.time`'s and Arrow's spelling and meaning, but for the
corners section 12 lists: `kogo.time.Instant` is `java.time.Instant`,
`kogo.test.assertEquals` is `kotlin.test.assertEquals`. Kogo has four kinds of
deliberate deviation from Kotlin, its own forms, and kotlinc refuses
each (`mise run kotlin` holds this). The one exception is a binding
file of bare `external fun`s, which kotlinc takes for JNI functions;
only bindings write `external` (section 13), so no author meets it:

- the `sql"""..."""` literal (section 10);
- the `external` binding declarations (section 13);
- the lists, `api` (section 15) and `commands` (section 17), and a
  worker's forms, `job`, `effect` and `work` (section 18);
- a test and its file's `environment` (section 16);
- `action fun`, a function that changes something outside (7.1).

Beside them, what kotlinc refuses Kogo refuses, whatever Go would make
of it: `kotlin/refused/` holds a file of each such form that `kogo
check` once passed, and `mise run kotlin` checks that both refuse each.

## 2. Files, packages, visibility

```kotlin
package example.model

import example.pricing.Cents
import kogo.time.Instant
```

- One `package` line, then imports, then declarations. No wildcard imports.
  A package is the files that share a package line, wherever they lie. An
  import names one declaration of another package; a name of the file's
  own package needs none.
- In a package, a type, a typealias, a marker and a top-level `val` each
  take a name no other of them has, in any file, as in Kotlin: `private`
  limits who may name a declaration, not where its name is taken. Two
  `private val`s in two files do not meet, as two `private fun`s do not
  (5.2). Funs share names (5.2), and a fun may be named for a type or a
  val. Two names of a package that differ only in the case of the first
  letter may be one name in Go, as may two members of a type, or two
  declarations an application's Go may name (13). So may a name with a
  `_` and a constant or a variant, which Go joins to its type's name by
  one: `Kind_a` beside the `a` of `enum class Kind`, `O_Ok` beside
  `O.Ok`. `kogo check` refuses them (`go-name`), though Kotlin takes
  them. It refuses an interface's `fun string()` or `fun String()` with
  no parameter, which would be Go's `String` method, so a template would
  write what it returns instead of its data class's text.
- A name is written as it is declared or imported, never with its
  package: `example.model.Booking` in code is an error. An import names a
  top-level name and brings every declaration of it; a nested type comes
  with its outer one, `import shop.Outcome` and then `Outcome.Ok`. An
  extension is imported by its own name.
- `import example.schema.Area as AreaRow` gives the declaration another
  name in this file, as in Kotlin: the file writes `AreaRow`, also for its
  constructor, constants and variants. Any import may take one, a `kogo.`
  one included. The name is the file's alone: `kogo emit` and `kogo ts`
  write the declared one, and an `api` list names a fun by that (15.1). No
  name comes into a file twice: one name imported from two packages is an
  error at the second, two funs included, though Kotlin overloads those.
  Give one `as`.
- An import does not name what the file's own package declares as a
  type, a typealias, a top-level `val`, a queue (18.1) or, in a test
  file, an `api` list, though in Kotlin the import wins: give it another
  name with `as`, or rename one. A fun of that name is one more
  candidate (5.2), and an imported `val` that holds a function comes
  before it.
- Packages do not import each other, directly or through others, though
  Kotlin allows it (`import-cycle`). A work list counts as an import of
  each package whose queues it names (18.1).
- A file holds any number of top-level declarations: functions, `val`
  constants, types, typealiases, marker annotations, `api` lists
  (section 15), `commands` lists (section 17), the worker's `job`,
  `effect` and `work` (section 18) and, in a test file, tests and its
  `environment` (section 16).
- `private` means this file. `internal` means this package. No modifier
  means public. There is no `protected`. Kotlin's `internal` is the
  module's, so an `internal` fun or constructor named as a public
  fun, constructor or `val` that holds a function of its package, or
  an `internal` `val` named as a public `val` or data object, is
  refused: `internal`. A typealias counts as the constructor or the data
  object it names (3.5). In Kotlin another package's call or read of the
  name could mean the internal one. Rename it, or make it public.
- Comments: `//`, `/* */` and `/** */`. KDoc is kept as a comment.
- The declarations of package `kogo` (section 12, and the functions of
  sections 8 and 9) are in scope in every file. The prelude's other
  packages, as `kogo.time`, are imported by name. A program's package is
  not `kogo`, or under `kogo` or `kogox`. A package's own type or val is meant before one
  of package `kogo` or a built-in type, as in Kotlin.
- A file named `_test.kg` is a test file (section 16). It is in its
  package as any file is, but only a test file may name what one
  declares, or import from `kogo.test`. In a test file an import may
  name an `api` list (16.5).

## 3. Types

| Type | Meaning |
| --- | --- |
| `Boolean` | true or false |
| `Int` | 32-bit signed, wraps on overflow |
| `Long` | 64-bit signed, wraps on overflow |
| `Double` | IEEE 754 binary64 |
| `String` | immutable UTF-16 text, as in Kotlin |
| `Char` | one UTF-16 code unit |
| `Unit` | the single value `Unit` |
| `Nothing` | no value; the type of `raise`, `error` and `return` |
| `Uuid`, `Instant`, `LocalDate`, `LocalTime`, `ZoneId`, `ZonedDateTime`, `Duration`, `Decimal` | prelude types, section 12 |
| `List<T>`, `Set<T>`, `Map<K, V>`, `Pair<A, B>`, `Triple<A, B, C>` | immutable collections, `prelude/kogo.kg` |
| `ByteArray` | bytes that are made, carried and counted, and never read: below |
| `T?` | `T` or `null` |
| `(A, B) -> R` | function type |
| `Either<E, A>` | a failure `E` or a value `A`, section 9 |

Numeric literals: `1` is `Int`, `1L` is `Long`, `1.0` is `Double`,
`10_000` allowed; there are no hex, binary or exponent forms. There are no implicit numeric conversions; write
`.toLong()`, `.toInt()`, `.toDouble()`. `Int / Int` and `Long / Long`
truncate toward zero. `Long * Int` and the other mixed `Int`/`Long`
operators give `Long`, as in Kotlin, and `< <= > >=` compare an `Int`
with a `Long`; `==` between them is an error, as in Kotlin. A
whole-number literal is a `Long` where a `Long` is expected (a declared
type, a parameter, a return): `val total: Cents = 0`. Everywhere else it
is an `Int`, so `cents == 0L`. A whole-number literal must fit the type
it is read as: `3000000000` read as an `Int` is an error, though Kotlin
reads it as a `Long`; write `3000000000L`. A minus is taken with its
literal, so `-2147483648` is an `Int`. Digits past 9223372036854775807
are an error, as in Kotlin, even after a minus: `-9223372036854775808L`
is refused. `Int` or `Long` mixed with `Double` is an
error in arithmetic and in comparison, though Kotlin allows it: write
`.toDouble()`, so that the place where a whole number becomes a
floating-point one is visible.

Equality `==` is structural for every type. There is no `===`. One of
its two sides must fit where the other's type is wanted (section 5.1),
`?` aside, so `x == null` passes and `Int == Long` and `String == Int`
are errors.
A handle of the prelude's (`Db`, `Tx`, `SerializableTx`, `Http`,
`Console`, `Log`, `Clock`, `Request`, `Raise`, `Smtp`), an `Re2`, a
`MatchResult` and a `TemporalAdjuster` are the exception: Kotlin
compares each by identity (an `Re2` as its `Regex`), so `==` on one,
or on a value whose type holds one, is an error where check sees it
(`handle-equality`, `regex-equality`, `function-equality`), as for a
`ByteArray` below, and panics where it does not (section 14). A
handle has no text: in a template or `toString()`, a handle or a value
whose type holds one is an error (`handle-text`), as is a job's row
that holds one (18.2), and panics where
check does not see it, behind a type parameter: write what the handle
answers, or the other properties. The prelude's other types with no
text of their own (`MatchResult`, `TemporalAdjuster`, `rpc.Row`, and
`kogo.test`'s `StandIn`, `SmtpStandIn`, `Answer` and `Sent`) panic
too, at run time alone, saying the type has no text.

A value that holds a function is not compared, though Kotlin compares
functions by reference. `==` and `!=` are an error where either side's
type holds one: a function type, a data class with a property whose type
holds one, a sealed interface with such a variant, and a `T?` or a type
argument of any of these, as `List<Rule>`, and an interface that
declares a function `val`; so is a `when` branch that compares its
subject with such a value. Comparing with `null` is allowed. Where the
type does not show the function, behind a type parameter or an
interface, the comparison panics once it reaches the function, and
answers `false` where a part before it differs, `contains`, `distinct`
and a `Set`'s or `Map`'s keys included. In a template or `toString()` a
value whose type holds one, through the same types, is an error
(`function-text`):
Kotlin writes a function as its class and an identity that changes
every run, so no program can rest on its text.

A `ByteArray` is bytes, as a `bytea` column holds them (10.4) and a
binding makes or takes them. Kogo code names the type, reads a value
from a row, binds it into a statement, passes it, holds it in a data
class, hands it to a binding, takes and answers it in an operation,
makes one with `"ffd8".hexToByteArray()`, `text.encodeToByteArray()`,
which is UTF-8, or `bytes.copyOf(newSize)`, cut short or filled with
zeros, and reads its `size`, how many bytes it holds, all as Kotlin's,
and nothing else: it has no index, no `set` and no constructor, so it
is the one array Kogo has and it cannot change. `==` and `!=` are an
error (`bytes-equality`) where either side's type is or holds one, as for a
function above and through the same types, since Kotlin compares a
`ByteArray` by identity and a data class by its properties': compare the
other properties, or what the bytes were made from. Comparing with
`null` is allowed. Where check cannot see one compared, behind a type
parameter or in `contains`, `in`, `distinct` or a `Set`'s or `Map`'s
keys, `==` compares it as Kotlin does, by identity: an array is equal to
itself and to no other of the same bytes. Two of no bytes are equal,
where Kotlin's two made apart are not. In a template it is an error
(`bytes-text`): Kotlin writes its identity, `[B@` and a number that
changes every run. Inside a data class's text it is written as Kotlin's
`toString` writes it, its bytes signed: `F(name=x, data=[97, 0, -1])`.
It crosses an operation's wire as base64 text (15.4).

A `String` counts as Kotlin's does: `length`, `substring`, `take`,
`padStart` and reading it as `Char`s count UTF-16 units, so
`"😀".length` is 2. Reading one by index, `text[i]`, walks the text
from its start to count them, so a long text read by index is read as
a `Utf8` from `kogox.scan` (`x/scan/scan.kg`), whose `src[off]` is the
byte at a byte offset, an `Int`, at Go's own speed. A `String` never
holds half of a surrogate pair, though Kotlin's can, so half of one
lives only in a `Char`, and a `Char` made into text has one of four
outcomes:

- **Kotlin's text.** The prelude's functions that take text apart and
  build it again, as `filter`, `replace`, `trim` and `split`, where the
  halves meet again; and a `Char` literal, in a template or as
  `padStart`'s `padChar`, as `"${'$'}5"` or `padStart(2, '0')`, since
  a literal is never half of a pair (section 6).
- **An error at `kogo check` (`char-text`).** Any other `Char` made
  into text where the checker sees it: a template, `toString()`, `+`,
  `joinToString` without a transform, a `padChar` that is no literal,
  and a type that holds a `Char`, as `List<Char>`, `Pair<Int, Char>`
  or a data class, in a template or `toString()`. The error says to
  build the text from the `String` the `Char` came from, with
  `replace`, `filter`, `take` or `substring`: the walk
  `value.map { if (it == '&') "&amp;" else "$it" }.joinToString("")`
  is `value.replace("&", "&amp;")`.
- **A panic that names the limit.** Half of a pair made into text where
  the type does not show the `Char`, behind a type parameter or an
  interface: `fun <T> show(x: T) = "$x"` given one. A whole character
  there is written as Kotlin writes it. The same panic ends
  `digitToInt` on a half, in place of its message, and the failure of
  a `kogo.test` assertion that would write one.
- **U+FFFD, the one deviation.** A cut through a pair, as
  `"😀".take(1)`, `"😀".substring(0, 1)` or `"😀".split("")`, and
  half of one as `trim(char)`'s `char`, leaves U+FFFD in its place,
  which also counts as one unit.

There is no fifth.

### 3.1 Data classes

```kotlin
data class Discount(val description: String, val amount: Cents, val struck: Boolean = false)
```

- Every property is a `val` in the primary constructor. There is no
  `init` and no secondary constructor. The body, when there is one, holds
  only the `override fun`s of the interfaces it implements; an interface's
  `val` is implemented in the constructor (`override val label: String`).
- Default values and named arguments work as in Kotlin. A default reads
  the properties before it, as the call gives them, ahead of a top-level
  name; the call reads its arguments as written, then each default left
  out, in the constructor's order. A default that reads or calls its own
  or a later parameter, of a constructor or of a fun, is `uninitialized`.
- `copy(...)`, `==`, `toString()` and destructuring (`val (a, b) = pair`)
  are provided. `copy` builds a value as the constructor does, so it may
  be called only where the constructor may.
- A data class may implement interfaces: `data class Ok<T>(val value: T) : Outcome<T>`.
- A constructor may carry a visibility or a marker (section 11):
  `data class Held internal constructor(val id: ID)`.

### 3.2 Sealed interfaces

```kotlin
sealed interface Outcome<out T> {
    data class Ok<T>(val value: T) : Outcome<T>
    data class Refused(val message: String) : Outcome<Nothing>
}
```

The variants are data classes or `data object`s nested in the body or
declared in the same file. Only a sealed interface holds types, and each
implements it. A nested one is named in full everywhere,
`Outcome.Ok`, also inside the body, where Kotlin allows `Ok`. In the
body of a sealed interface, and of each type nested in it, a short name
that is also a type nested there is refused, `nested-short`, since
Kotlin reads it as the nested one: write `Outcome.Ok`. `out` on a
type parameter of a sealed interface
is the only variance annotation in the language, a binding's external
class aside (section 13).

An `out` type parameter is only given back, as in Kotlin: it may be the
type of a `val` or of what a `fun` returns, never of a `fun`'s parameter,
where a `Box<Int>` used as a `Box<Int?>` could be given `null`. Inside a
type, positions turn as in Kotlin: `fun each(f: (T) -> Unit)` gives a
`T` back, and `Map<T, Int>`, whose key is not `out`, both takes and gives
one, so it is refused anywhere. Write a fun that takes one as an
extension: `fun <T> Box<T>.put(value: T): Box<T>`.

### 3.3 Enums

```kotlin
enum class InviteType { InHouse, Outside }
```

Constants only: no constructor, no body. `.name` gives the constant's
name, `InviteType.entries` the list of constants and
`InviteType.valueOf(name)` the constant of that name; another name
panics, as Kotlin's throws, with Kotlin's message, `No enum constant
shop.InviteType.Other`.

### 3.4 Interfaces

```kotlin
interface Regime<K> {
    val label: String
    fun card(key: K): Card
}
```

An interface declares abstract `val`s and `fun`s. No default bodies. An
interface's `fun` takes no type parameters and has no default values,
though Kotlin allows both: make it a top-level fun that takes the value,
or state the argument at each call. Only
data classes and `data object`s implement interfaces. A `data object` has no
constructor to implement a `val` in, so it implements only interfaces
that declare `fun`s alone. An interface holds no types: declare each at
the top level. There are no other
classes, no inheritance, no `object`, no `companion object`, no anonymous
`object :` expressions. Use a lambda where Kotlin would use an anonymous
object.

### 3.5 Typealias

`typealias Cents = Long`: an alias stands where a type is written. One
that names a type alone, `typealias PRow = Row` with no type argument
and no `?`, also builds its value, `PRow(1)`, and names an enum's
constants, its `entries` and `valueOf`, and a data object, as in
Kotlin. Any other alias builds nothing, though Kotlin builds through
`typealias IntBox = Box<Int>`, and none names a variant, in Kotlin
either: write the type's own name.

## 4. Absence

There is one absent value, `null`, and it only inhabits `T?`.

- `x?.f()`, `x ?: y`, `x ?: return y`, `x ?: raise(e)`.
- A test narrows a name (a smart cast): where `x != null` is known to
  hold, `x` of type `T?` is a `T`, and where `x is V` is, `x` of a sealed
  interface type is its variant `V`. So does a path of properties read
  from a name, such as `input.id` or `booking.row.price`. A name is a
  local `val` or a parameter, a lambda's included, or `this`;
  a property is a `val` of a data class's constructor. What may differ
  at its next read does not narrow: a `var`, an extension `val` (its
  getter runs each time), an interface's `val` (an override may give it
  a getter, and Kotlin does not narrow it), a call's result, and a path
  with `?.` in it. Nor does the `value` of an `Either.Left` or an
  `Either.Right`, which is Arrow's property: Kotlin narrows no other
  module's. Nor does a member of `this` written bare, `price`
  for `this.price`, though Kotlin narrows it: write `this.price`. The
  checker names which of these a path is: bind it to a `val` first.
- The tests are `x != null`, `x == null` and `x is T`, joined by `&&`,
  `||` and `!`, and the `is` and `null` branches of `when (x)`. In
  `a && b`, `b` is read knowing `a` holds; in `a || b`, knowing it does
  not.
- A narrowing holds in the branch where the test's outcome is known.
  Two statements narrow for the rest of the block: an `if` whose other
  branch cannot finish, and a `?:` whose right side cannot, as
  `x ?: return y` and `x ?: error("why")`. After
  `if (x == null) return y`, or either of those statements, `x` is a
  `T`. Nothing used as a value narrows past itself, though Kotlin's
  does: after `val p = x ?: return y` it is `p` that is a `T`, and `x`
  is still a `T?`. Inside `x?.let { }` the lambda's parameter is a `T`.
- `require`, `check` and `ensure` do not narrow, though Kotlin's do:
  write `val y = x ?: error("why")`, or `?: raise(e)`.
- Where Kotlin narrows and Kogo does not, a line both accept could name
  another declaration in each, so what allows it is refused where it
  stands, but for the gap 5.2 names. Two declarations are
  `narrowed-twin`: a `fun` or an extension `val` that another fits
  wherever it does, or a `fun` that so meets a constructor (5.2); and an
  extension on a sealed interface, or on any type, a bare `T`, named for
  a member of a variant, a `val` for a property, and a `fun` for a
  `fun`, `copy` and `componentN` among them, or for a property that
  holds a function. Where that extension is the prelude's, as `also` is,
  the variant is refused, and where a file's `import ... as` gives an
  extension the member's name, the import. The third is a bare name, in
  an extension on a sealed interface, that reaches the top level:
  `this-member` where a variant has such a member, and `ambiguous-call`
  where an extension on a variant has the name, an extension `fun` where
  it takes the call's arguments by their count and names.
- `x ?: error("message")` gives a `T` or panics: null there is a bug
  (section 8). `!!`, `requireNotNull` and `checkNotNull` do not exist,
  and a test file has `assertNotNull(x)` (`prelude/test.kg`).

## 5. Functions

```kotlin
fun shareOf(cents: Cents, percent: Int): Cents = cents * percent / 100

fun Booking.supplierPay(extras: List<BookingExtraCharge>): Cents? { ... }

val InvoiceRow.owingCents: Cents
    get() = totalCents - amountPaidCents - amountCreditedCents

fun <T> firstOr(items: List<T>, fallback: T): T = items.firstOrNull() ?: fallback
```

- Top-level functions, extension functions and extension `val`s with a
  getter. Local functions are allowed inside a function body, without
  type parameters, though Kotlin allows them: declare a generic one at
  the top level. An
  extension's receiver is not nullable, a binding's included (section
  13): `fun String?.f()` does not exist; take the value as a parameter.
  Nor is it a typealias of a nullable type, as `fun Thunk.f()` with
  `typealias Thunk = (() -> Int)?`: both are `nullable-receiver`.
  An extension, a program's or a binding file's, is not named for a
  member Kotlin has on its receiver, which Kotlin calls over it:
  `extension-member`. An extension fun is refused for a member function
  of its name (`fun <T> List<T>.indexOf(element: T)`), an extension
  `val` for a member property (`val <T> List<T>.size`), on List, Set,
  Map, Pair, Triple, String, Int, Long, Double, Boolean, Char and any
  enum, and on each type of the prelude that is a class of Kotlin's or
  the JVM's there: ByteArray, Uuid, Decimal (`BigDecimal`), Either and
  its Left and Right, Re2 (`Regex`), MatchResult, and `kogo.time`'s
  Instant, LocalDate, LocalTime, Duration, ZoneId, ZonedDateTime,
  Clock, DayOfWeek and TemporalAdjuster. A Java class's members are
  its public methods by the names Kotlin gives them (`fun
  Decimal.compareTo(o: Decimal)`, and `toLong` where `BigDecimal` has
  `longValue`), and a property `x` for each `getX()` and `isX` for each
  `isX()` (`val LocalDate.year`); `check/members_gen.go` lists the
  names. A program's own type of such a name has none of them. An
  extension on a bare type parameter, `fun <T> T.indexOf(element:
  Long)`, is any type's, so it is refused for a member of any type of
  that list, and as any `componentN`, which some data class may have. An
  extension fun named `toString`, `equals` or `hashCode` is refused on
  any receiver, and `component1` to `componentN` on a data class of N
  properties, the prelude's included, which has them as members. One
  named `invoke` is refused on a function type, `fun (() ->
  Int).invoke()`, whose member `invoke` is the call itself, and on a
  bare type parameter. A name
  Kotlin has only as an extension, as `List<T>.first()`, or as a member
  of the other kind, as `fun Pair<A, B>.first()`, is free. The prelude's
  own extensions stand in for members and are not refused.
- Every top-level function states its parameter types and its return type.
  The return type may be omitted only for `Unit`. Inference works inside a
  function body only, so a top-level `val` states its type too.
- Default arguments and named arguments as in Kotlin. No `vararg`.
- Generic functions take plain type parameters: no bounds, no `where`, no
  `reified`, no `inline`.
- Functions, and extension `val`s, may share a name; section 5.2 says
  how a call chooses among them.
- No `operator`, `infix`, `tailrec` or `suspend`.
- Lambdas: `{ a, b -> ... }` and `it`. A parameter may state its type,
  `{ e: StoreError -> ... }`, and a pair, a triple or a data class may be
  destructured, `{ (d, w) -> d * w }`. A lambda is a value of a function
  type. Trailing-lambda call syntax as in Kotlin. Function references
  `::name` to top-level functions are allowed, and to a local fun,
  which comes before a top-level one of its name as in a call.
- Lambdas with receivers (`T.() -> R`) do not exist. A function type
  with a receiver is not written: take the value as a parameter, or
  return an `Either`.

### 5.1 Type arguments

A call to a generic function may write its type arguments, all of them:
`emptyList<Int>()`. Where it writes none, each type parameter is settled
by the first of these that mentions it:

1. the receiver: `xs` in `xs.map { ... }`;
2. the arguments that are not lambdas; when several mention it, their
   common type;
3. the type the result must have: a declared type, a parameter's type,
   the function's return type; for a call with no lambda argument on
   the right of `?:` where none of these is known, the type of the left
   made non-null, so that `xs ?: emptyList()` is a `List<Long>` for
   `xs: List<Long>?` (a call with a lambda argument there is settled by
   its lambdas, and `?:` takes the common type of its two sides);
4. what a lambda argument returns, lambdas taken left to right.

Every argument and the result are then checked against what was
settled. Nothing is settled twice and there is no search. A lambda's
parameter types must be settled before its body is read; where they are
not, state them: `{ e: StoreError -> ... }`. A type parameter that
nothing settles is an error: write the type arguments.

The common type of two types is the wider one when one of them fits
where the other is wanted (below): the type itself for two the same,
`T?` for `T` and `null`, the other for `Nothing`. Two variants have
their sealed interface. No other two types have one, since there is no
`Any`. The branches of an `if` or a `when` used as a value, and
the two sides of `?:`, need a common type in the same way, unless the
type the result must have is known, when each is checked against that.

A value fits where its own type or a wider one is wanted: `T` fits `T?`,
a variant fits its sealed interface, a data class fits an interface it
implements, `Nothing` fits anything, and for an `out` type parameter
`Outcome<A>` fits `Outcome<B>` when `A` fits `B`.

Kotlin infers more. These are errors in Kogo, each with its fix:

| Kotlin accepts | In Kogo |
| --- | --- |
| `val r = either { ... }`, nothing stating its type | `either<String, Int> { ... }` |
| `listOf(1, "a")`, a `List<Any>` | no such list; there is no `Any` |
| a lambda parameter typed by a later argument | `{ e: StoreError -> ... }` |
| `val xs: List<Long> = listOf(1, 2)`: the arguments settle `T` first, and there a literal is an `Int` | `listOf<Long>(1, 2)`, or `1L` |

A type parameter may be settled as a nullable type, and then a bare
`T` may be null: `?:`, `?.`, `== null` and `when` test it for null as
Kotlin does, so `fun <T> orElse(v: T, fallback: T): T = v ?: fallback`
gives the fallback for a null `v`. Kotlin's `T?` of a nullable `T` holds
one null where Go would hold two, so a nullable type is refused for a
type parameter that its function or type makes a `T?` of: in its
signature, or anywhere in its body: a `T?` it writes (`val r: T? = v`,
`if (c) v else null`, a type whose field is `T?`), or a call that gives
one, as `firstOrNull`, `lastOrNull`, `getOrNull` and `takeIf` do, or a
generic function that does so in turn. `firstOr` above, called on a
`List<Long?>` `holes`, is refused by `kogo emit` (`not-yet-emitted`):
pass a type that is not nullable and keep the null outside,
`firstOr(holes.mapNotNull { it }, 5L)`. A
function that only carries its `T`, as one that runs a block and returns
its answer, takes a nullable type.

### 5.2 Overloads

A call keeps the candidates of its name whose receiver and arguments
that are not lambdas fit: their count, their names and their types. A
lambda fits any parameter of a function type and takes no part in the
choice. Exactly one candidate must be left. None left is an error that
lists the candidates; several left is an error that names them and says
to rename one. Nothing is ranked as more specific, so with `f(x: Int)`
beside `f(x: Int?)` no call could choose the first, though Kotlin picks
it for an `Int`. The first is refused where it is declared,
`narrowed-twin`: so is any top-level `fun`, or extension `val`, whose
receiver and parameters each fit another's of its name, among those one
file can see, in any form of call both take: so many arguments by place,
the rest by name, and the last a trailing lambda or not. So
`f(a: Long?, b: String)` beside `f(b: String, a: Long)` is refused, for
`f(a = x, b = "")`. A constructor counts as a `fun` of its type's name,
or of a typealias's that builds by it, and the `fun` beside it is the
one refused, or the type where that `fun` is the prelude's. Where a
file's import brings the two together, the import is refused. Neither
these refusals nor those below reach every pair: where two declarations
of one name, a member and an extension included, could both take a call
or a read, Kogo may choose another than Kotlin does, a gap known and
left open (`decisions.md`, DEV-2354).

Two `fun`s, or two extension `val`s, of one name in one package whose
receiver and parameter types are the same are an error at the second,
since no call could choose between them. So are two `fun`s of one name
in an interface, and a `fun` named for a data class, or for a typealias
that builds one (3.5), with its constructor's parameter types, reported
at the `fun`. Parameter names, results, and the names and order of type
parameters do not tell them apart; two `private` ones in different files
do not meet. A constructor reached by a typealias counts as in the
alias's file, and as `private` only where the type or its constructor
is, whatever the alias is, as in Kotlin. Nor does a
`?` on a type parameter, so `<A> f(a: A?)` beside `<B> f(b: B)` is an
error. Within one file, nor do type arguments, a `?` but on a number,
a `Boolean` or a `Char`, or the types inside a function type, unless
the results differ the same way: the JVM holds two that differ only so
as one signature, and kotlinc refuses them, so `f(xs: List<Int>): Int`
beside `f(xs: List<Long>): Int` in one file is an error in a program,
and in two files is not. A constructor is not compared so, by its
type's name or a typealias's, since the JVM keeps it in its class:
`fun Row(xs: List<String>)` may stand beside
`data class Row(val xs: List<Int>)`, as in Kotlin. Bindings with
a receiver are one group across packages, whatever their visibility, as
they are in scope everywhere.

One exception: when the candidates left differ only in what one lambda
parameter returns, as the prelude's `sumOf` does for `Int`, `Long` and
`Double`, the lambda is read once and what it returns chooses. Where
it fits several, the narrowest chooses, the one whose type fits each
other's, as Kotlin infers: `s.ifEmpty { "x" }` is a `String` and
`s.ifEmpty { null }` a `String?`. That is
the prelude's alone, as kotlinc chooses so only in its library: the
program's own pair is ambiguous at such a call.

A second, Kotlin's ranking of a collection before an element: where
the prelude's forms of one parameter left include an element form,
whose parameter is a bare `T`, as a `List`'s `+` and a `Set`'s `+` and
`-` do, the argument is read as each other form wants it, in the order
the prelude declares them, and the first it fits with no error is
taken. Only when it fits none is it read on its own, as below. So
`xs + emptyList()` adds nothing, `ys.map { it }` after a `List<Int?>`'s
`+` gives a `List<Int?>`, and `ys` after a `List<List<Int>>`'s `+` is
an element, which section 12 refuses.

Where the receiver, the count and the names leave one candidate, each
argument is read as that candidate's parameter wants it, so a whole-number literal
is a `Long` for a `Long` parameter. Where they leave several, each
argument is read on its own first. There `1 + 2` and `listOf(1, 2)`
hold `Int`s, where Kotlin may give them the `Long`s that a parameter
wants. So where one candidate is left, and another would fit too were
`Int` and `Long` one type in each argument with a whole-number literal
anywhere in it and an `Int` in its type, the call is `ambiguous-call`,
unless both are the prelude's: bind the argument to a `val` first, or
rename one. Kotlin finds a common type for any two, `Any` at the last,
where Kogo has only 5.1's. So a call is `ambiguous-call` too where one
candidate would take it, a generic one would fit had its arguments a
common type, and Kotlin finds the generic one first, as it finds an
imported fun before the package's own, and an extension on `this`
before a fun with no receiver: give them one type, or rename one. The
receiver counts there as one of the arguments, where its type lets
Kotlin widen what it settles, as a `List<T>` or a bare `T` does and a
data class's `Box<T>` does not: `xs.g(1L)` on a `List<Int>` fits an
imported `fun <T> List<T>.g(b: T)` in Kotlin. And where Kotlin finds the
two at once, as in one package, it calls the narrower, or the one that
is no generic, or, where each is as narrow as the other, the one that
leaves fewer defaults out. Where both are generic and the one Kogo would
call is not the one so chosen, the call is `ambiguous-call`: Kotlin calls
the other, or refuses the call where neither is the narrower, or where
each is as narrow and they leave out as many. A
name in a body is a local before it is anything declared outside, and
a value's own property or interface `fun` before an extension of the same name. So, as in
Kotlin, a call `name(x)` or `v.name(x)` of a property that holds a
function, its type a type parameter's included where a function fills
it, calls the property before an extension or a top-level fun of its
name, `this`'s property included where `this` is not written. Where
`this` has no such property, `name(x)` looks at the import, then the
file's own package, then the prelude, and at the first that declares
the name stops: a `fun` there with no receiver is called, and else a
`val` there that holds a function, if Kotlin finds no extension of the
name on `this` first (below). An import that names both a `fun`
with no receiver and such a `val` is an error, since Kotlin calls its
`fun` only where the arguments fit it, and its `val` where not: rename
one.

In an extension's body, and in a data class's own `fun`, a bare name
is read through `this` before the top level. Kotlin finds there every
member of the receiver's Kotlin type and every extension its library
has on it; Kogo finds what the prelude declares. So a bare name that
reaches the program's own top-level declaration, or one it imports,
where Kotlin's receiver has a member (`Any`'s `hashCode` among them)
or a library extension of that name the prelude lacks, is
`this-member`: `val zone: ZoneId` read as `zone` in a
`ZonedDateTime`'s extension, `lastIndex` in a `List`'s, or
`component1()` in a data class's `fun`. A function type's members are
`invoke` and `Any`'s, and a bare type parameter's are `Any`'s:
`invoke()` in a `(() -> Int)`'s extension. A call of a top-level `val`
that holds a function is `this-member` where a `fun`'s is: with `val
toLong: () -> Long`, `toLong()` in a `Decimal`'s extension. A Java
class's members are read as section 5's list reads them: `toLong()` in
a `Decimal`'s extension, where `BigDecimal` has `longValue`, and
`isLeapYear` in a `LocalDate`'s, a property for its `isLeapYear()`.
Kotlin's extensions on any type are on every receiver: `run`, `apply`,
`takeUnless`, `runCatching` and the property `javaClass`; a call of
another count of arguments than these take, one, reaches the top level
in both. Rename the top-level declaration, or pass the value in as a
parameter.

An extension Kogo has is found on `this` first in Kotlin too. So where
a bare name would reach the top level past one, it is `ambiguous-call`:
a top-level `val` that holds a function, called where an extension
`fun` of its name takes as many arguments, `to(3L)` in a `Long`'s
extension beside `val to: (Long) -> String`; and a top-level `fun`, a
top-level `val` that holds a function or a type's constructor, called
where an extension `val` of its name holds a function. `::name` is held
to both rules, and to `this`'s own members, whatever their parameters:
`::toLong` in a `Decimal`'s extension. Inside `either { }`, and a
`db.tx { }` that is a raise scope, the scope is a `this` as well, in a
local `fun` there too: `hashCode()` that reaches a top-level `fun`, or
`raise("no")` a top-level `val`, is refused even where no receiver is
around it. The scope also has Arrow's `bindAll()`, on a `List`, a `Set`
or a `Map` of `Either`s: there a program's own `bindAll` is
`this-member`, called bare, as `xs.bindAll()` or named by `::bindAll`.
No other block has a receiver.

A type's or an object's name before a dot is held to the same: where
an implicit `this` has a property or an extension `val` spelled so,
Kotlin reads that, whatever follows the dot, and Kogo the type.
`Tier.Gold`, `Tier.valueOf(s)`, `Outcome.Ok(1)` and `ZoneId.of(s)` are
each refused there, `this-member` for a property and `ambiguous-call`
for an extension `val`: rename one.

## 6. Statements and expressions

- `val` everywhere. `var` only for locals inside a function body.
  Top-level `val` and `const val` hold constants; there is no top-level
  `var` and no other global state.
- A local hides a name declared outside it, an outer block's local and a
  type's name included, as in Kotlin. It hides a function of its name
  too, where Kotlin calls the function past a local that cannot be
  called: with a local `job` that holds an `Int`, `job()` is
  `not-callable`. Name the local otherwise.
- A top-level `val`'s value may not refer to the `val` itself, or to a
  `val` declared below it in its file, directly or through the `val`s
  and functions it refers to. A reference counts wherever it is
  written, in a lambda or a local function too, whether or not it
  runs. A call of an interface's function on a data class or a data
  object refers to that one's function; a call on a value of the
  interface's type refers to the function of that name in every type
  that implements it. Kotlin refuses a direct read of a
  `val` below, and through a function reads it before it holds its
  value: declare the one it reads above it.
- Nor may two files of a package use each other through their `val`s,
  directly or through other files. A file's `val`s use another file
  where their values refer, as above, to a top-level function or `val`
  declared in it. Kotlin sets up a file's `val`s when the file is first
  used, so what such a `val` holds depends on which file a program uses
  first; Go sets them up in one order. Move the `val`s into one file, or
  make one of them a function.
- `if`/`else` and `when` are expressions.
- `when (x) { ... }` over a sealed interface, an enum or a `Boolean` must
  cover every case or have `else`; the compiler rejects a missing case.
  `when { cond -> ... else -> ... }` requires `else`. Over any other type
  `when (x)` needs `else` where it is used as a value. Branch conditions:
  constants, `is Type`, `in range`, `!in range`, comma-separated
  alternatives.
- `is` checks and smart casts work on sealed interfaces. In an
  expression `x !is T` is `!(x is T)`, written with no space inside
  `!is`, and narrows as that does: after `if (x !is T) return`, `x` is
  a `T`. A `when` branch is not `!is T`: write the `is T` branch, or a
  `when` with no subject and `x !is T`.
- Loops: `for (x in list)`, `for (i in 0 until n)`, `for ((k, v) in map)`,
  `while`. `break` and `continue` without labels. A `for` over a `Map`
  takes each entry apart, as `for ((k, v) in map)`: Kotlin's entry is a
  `Map.Entry`, which Kogo has not. So does a `for` over a list's
  `withIndex()`, as `for ((i, x) in xs.withIndex())`, which is its
  one place (`with-index`): Kotlin's gives an `Iterable` of
  `IndexedValue`, which Kogo has not either.
- `return` leaves the enclosing `fun`. Labelled returns (`return@name`) do
  not exist; restructure with `if`/`else` or a local function. A lambda
  holds no `return`, though Kotlin allows one in a lambda it inlines:
  the lambda's last expression is its value, and the `fun` returns
  after the call that runs it.
- Ranges: `a..b`, `a until b`, `x in a..b`, between two `Int`s or two
  `Long`s. A range is written only after `in`: in a test, a `for` and a
  `when` condition. It is not a value and has no type.
- String templates `"$name"` and `"${expr}"`. Raw strings `"""..."""`.
- Operators: `+ - * / %`, `== !=`, `< <= > >=`, `&& || !`, `+=` and
  friends on a local `var`. On numbers they are section 3's. On any
  other type an operator is a binding (section 13), and the prelude says
  which types have it: `a + b` is `plus`, and so `minus`, `times`, `div`
  and `rem`; `a < b` and the other three are `compareTo`; `x in c` is
  `c.contains(x)`, and `x !in c` is `!(x in c)`, written with no space
  inside `!in`; `c[i]` is `c.get(i)`. Only a binding counts:
  application code defines no operator.
- Scope functions: `let`, `also` and `takeIf` only. `apply`, `run`, `with`
  and `takeUnless` do not exist.
- `to` builds a `Pair`: `a to b`, the binding `to`.
- A statement that is only a value is an error, where Kotlin warns: a
  name, a literal, a member read, a lambda, or an operator's result that
  nothing uses. A call, an assignment, `return` and the like, and
  `x ?: return y` are statements. So `- b` on a line of its own, which
  section 6.1 reads as a new statement, is refused.
- `return`, `break` and `continue` stand in a value's place only where
  that value goes straight into a `val`, an assignment with `=` or a
  `return`, or is the result of the function: the right side
  of `?:`, or a branch of an `if` or a `when` there, as
  `val p = x ?: return y`. Buried in a larger expression, as
  `f(x ?: return y)` or `n += x ?: break`, one is an error, though
  Kotlin allows it: bind the value to a `val` first.

### 6.1 Lines, operators and literals

Where Kotlin's own parser and its published grammar differ, Kogo follows
the parser.

- A statement ends at the end of its line or at `;`. It goes on to the
  next line when that line begins with `.`, `?.`, `?:`, `&&`, `||` or
  `else`, when its own line ends with an operator or a comma, and
  anywhere inside `( )` or `[ ]`. Inside `{ }` (a block or a lambda)
  lines end statements again, even within parentheses. So `a` and `- b`
  on two lines are two statements, and a call's `(`, `[`, `<` or trailing
  lambda starts on the line of what it applies to.
- Precedence, tightest first, as in Kotlin: postfix (`.`, `?.`, a call,
  `[i]`); prefix `-` and `!`; `* / %`; `+ -`; `..`; `until` and `to`;
  `?:`; `in`, `!in`, `is` and `!is`; `< <= > >=`; `== !=`; `&&`;
  `||`. Binary operators group to the left; comparisons do not chain (`a < b < c` is
  an error). Unary minus is an operator, so `-1` is `-` applied to `1`.
  There is no unary `+`, `++`, `--`, `as` or `===`, and no `!is` as a
  `when` branch (see `is` above).
- After a name, `<` opens type arguments when what follows reads as
  types closed by `>` and then `(` or `{`, as in `tx.query<Row>(...)`
  and `either<E, A> { }`; otherwise it is less than. As in Kotlin,
  `a < b > (c)` is therefore a call.
- A `{` after a call or a name on the same line is a trailing lambda;
  after the `)` of `if`, `for`, `while` or `when (...)`, or after `else`
  or `->`, it opens a block.
- `"..."` strings and `Char` literals (`'a'`) have Kotlin's escapes:
  `\t \b \n \r \' \" \\ \$` and `\uXXXX`. A raw string has none.
  A surrogate is written as a pair, `"\uD83D\uDE00"`, which only a string
  holds; half of one is refused.
  A `$` that does not begin a template is text. Templates nest:
  `"${if (a) "x" else "y"}"`.
- A list (arguments, parameters, type arguments, `when` conditions) may
  end with a comma. `;` also separates `when` branches. Block comments
  nest.

## 7. Effects

**Nothing a Kogo program holds changes.** A value is what it was made
as, and a call cannot change anything its caller holds. Two things
change: a local `var`, assigned only by the fun or the lambda that
declares it; and the world outside the program, which a fun reaches
only through a handle among its parameters, or a test through a
stand-in it makes (16.4). State that must change and be shared between
funs is the database's, reached through a `Tx` (section 10). What the
prelude keeps in memory is Go's, behind its own bindings.

**Requests run at the same time, and meet only in the database.** The
server runs each request by itself, many at once. Nothing a program
holds changes, so two requests share nothing in memory, and a program
has no thread, channel or lock of its own (section 14). Where two touch
the same rows, the transaction's kind settles it (10.7): a
`SerializableTx` is rerun on a conflict, and a function on a `Tx` locks
what it needs. Either may run more than once, which is why a
transaction's block has no effect outside it (7.1).

**A lambda or a local fun assigns no `var` declared outside it**
(`var-captured`), though it may read one. Kept in a top-level `val`, it
would be memory that every request changes at once, with no lock. The
block of an `either { }` or a `db.tx { }` is a lambda; the body of a
`for`, a `while`, an `if` or a `when` is not. So write a `for` where a
`forEach` would add up, and elsewhere answer the value and assign it
after.

A function can only do what its parameters let it do.

- There are no globals, singletons or ambient state. The clock, the
  database and outbound calls arrive as parameters. `newId()`, from
  `kogo.id`, and `randomString(n)` and `randomDigits(n)`, from
  `kogo.text`, are the three exceptions, because none's value changes
  what a program does.
- `Tx` is an open database transaction and `Db` is a connection pool
  (section 10). A function that touches the database has one of them,
  or a value that holds a `Tx` (15.7), as a parameter.
- `Clock` gives the time: `clock.now(): Instant`.
- `newId()` gives an id that no other call gives. Kogo's own sort by
  when they were made and increase within a process. An application's
  `main` may hand the runtime a maker of its own, in Go, before any id
  is made (`kogo.MakeIdsWith`); keeping that promise, and that order,
  is then its maker's. An id is not a secret: a secret is a
  `randomString`, and its row keeps the `sha256` of it (`kogo.text`).

### 7.1 Actions

A transaction is all or nothing and may run again; a call that
changes something outside is neither. So the call says what it is,
and so does every fun that makes it:

```kotlin
action fun announce(console: Console, message: String) {
    console.println(message)        // println is an action of the prelude's
}
```

- A binding that changes something outside says `action` before
  `external` (section 13). Any other binding says nothing and may be
  called anywhere, so a lookup is allowed anywhere; nothing checks
  that a binding is right to say nothing.
- A fun that calls an action, a binding or an `action fun`, is an
  `action fun`; one that is not is a compile error
  (`unmarked-action`), and so is the call in a val's value or getter.
  An `action fun` that calls no action is one too (`idle-action`).
- An `action fun` takes no `Tx`, as a parameter or a receiver
  (`action-tx`): it takes a `Db` and acts between its transactions.
  It calls no action in a block that is handed a `Tx`, as `db.tx`'s
  is (`action-in-tx`).
- An `action fun` that is a row's gated work is handed what its gate
  answered after the gate's transaction has ended (15.3). So that
  gate answers nothing that holds a transaction (`action-gate`,
  15.7).
- An action is not kept in a value (`action-kept`): there is no `::`
  reference to an `action fun`, no member of an interface or a data
  class is one, and a lambda that acts is passed straight to a
  parameter of function type of a fun of the prelude, which runs it
  before it returns: not to one that takes a value, as `listOf`'s or
  `to`'s. A fun that sorts by a selector, as `sortedBy`, runs it more
  than once for each element.
- `action` goes before a top-level `fun` only.
- A worker's alert, the fun a `work` list names, is a `fun` or an
  `action fun`: the runner calls it once the transaction that failed a
  row has committed, with none open, so it may send at once, or, where
  it is a `fun` that takes a `Tx`, in that transaction (18.4). An
  effect's `act` is an `action fun`, called with no transaction open
  (18.2).

## 8. Bugs are panics

A broken invariant is not an error value.

```kotlin
require(amountCents > 0) { "payment amount must be positive" }
check(updated == rows.size) { "invoice ${invoice.number}: $updated of ${rows.size} fees recorded" }
val share = invite.driverSharePercent ?: error("outside invite ${invite.id} has no share")
val time = pickupOf(tx, order.id) ?: error("order ${order.number} has no pickup")
error("unreachable")
```

Where null is a bug, write `x ?: error("why")`, the twin of
`x ?: raise("why")`, which says no to a user (section 9).

A message a program writes for a panic says what went wrong, and names
the row it broke on, where there is one, by its number or id. The
server logs the message with the request's id, the operation and a
trace that holds the `.kg` line (15.5), and not the input, so
`"an order has a pickup"` says which promise broke and not for which
order. The message is built only when the panic is, so the row costs
nothing until then.

A helper requires its own arguments, as here; an operation refuses
what its caller sent (15.5).
`require`, `check` and `error` panic, as do integer division by zero, an
index out of range and the list and string calls below. Code cannot
catch a panic.
An `Int` or `Long` `/` or `%` by zero panics with Kotlin's message,
`/ by zero`; a `Double` divided by zero is an infinity or NaN. `list[i]`
outside the list panics with `Index <i> out of bounds for length <size>`
(`listOf(1, 2, 3)[5]`: `Index 5 out of bounds for length 3`).
`first()`, `last()` and `single()` of an empty list panic with
`List is empty.`, and `single()` of two or more elements with
`List has more than one element.` (`listOf(1, 2).single()`).
`single { }` panics where no element matches with
`Collection contains no element matching the predicate.`, and where two
or more do with `Collection contains more than one matching element.`
`take(n)` and `drop(n)` of a negative `n` panic with
`Requested element count <n> is less than zero.` (`take(-1)`:
`Requested element count -1 is less than zero.`); an `n` past the end
takes or drops every element. A `String`'s `take(n)`, counted in UTF-16
units, panics with `Requested character count <n> is less than zero.`
`substring` outside the string, counted in UTF-16 units, panics with
`Range [<start>, <end>) out of bounds for length <length>`, where
`substring(start)` ends at the string's length
(`"abc".substring(5, 3)`: `Range [5, 3) out of bounds for length 3`).
`hexToByteArray()` panics at a character that is no hex digit with
`Expected a hexadecimal digit at index <i>, but was <c>`, and at the
last of an odd length with `Expected exactly 2 hexadecimal digits at
index <i>, but was "<c>" of length 1`. `copyOf(newSize)` of a `newSize`
below zero panics with the number alone, as `-1`.
A `when` that must cover every case (section 6) and has no `else`
panics, as Kotlin's throws, on a value none of its branches names, with
`when: no branch for <type> <value>` (`when: no branch for InviteType
Partner`), whether it is a value or a statement.
The server catches it at the request boundary, rolls the transaction back,
logs it and answers 500 (section 15).

A stack too deep or memory run out is no panic: the process ends, and
everything in flight with it, where Kotlin fails the one request. So an
operation bounds a number its caller sent, with `ensure`, before it
drives a recursion, a loop that builds a text or a list, the size of a
`copyOf`, or the length of a `padStart`, `randomString` or
`randomDigits`. Those last three panic on a length past 65,536; nothing
else that builds is capped. A text doubled 30 times is enough, so a
short list can drive a loop too far as well.

There is no `try`, `catch`, `finally`, `throw`, `runCatching` or
`Either.catch`, and no exception types.

## 9. Expected failures

An expected failure is a value. A function that can fail returns an
`Either`:

```kotlin
fun parsePercent(text: String): Either<String, Int> = either {
    val n = text.toIntOrNull() ?: raise("Enter a number.")
    ensure(n in 0..100) { "Enter a percentage from 0 to 100." }
    n
}
```

Inside an `either<E, A> { }` block (a *raise scope* for `E`):

| Form | Meaning |
| --- | --- |
| `raise(e)` | fail now with `e`; type `Nothing` |
| `ensure(cond) { e }` | fail with `e` unless `cond` |
| `ensureNotNull(x) { e }` | `x` as non-null, or fail with `e` |
| `x.bind()` | `x: Either<E, A>` gives its `A`, or fails with its `E` |

Outside a raise scope these forms are errors: wrap the code in
`either { }`.

- Every place a body can fail is marked in it: one of these forms, or
  a call with `.bind()`, so it reads without opening its callees. A
  forgotten `bind` leaves an `Either` of the wrong type, or one that
  is dropped or unread, and that is an error where the check looks:
  the `Either` is a statement's value, a type argument of that value,
  or what a local or a lambda's parameter holds and nothing reads,
  where a `var` given another value counts as read. A data class's property is not looked at.
- Each form fails with a type that fits the scope's `E`: `raise(e)`
  needs an `e` that is an `E`, and `bind` an `Either<E2, A>` whose `E2`
  fits `E`. Convert any other failure with `mapLeft`, of one call,
  `load(id).mapLeft { e -> ... }.bind()`, or of several,
  `either<E2, A> { ... }.mapLeft { e -> ... }.bind()`.
- A lambda inside a raise scope is in it, as in Kotlin:
  `either { ids.map { load(it).bind() } }`. A local `fun` is not.
  A lambda that fails into the scope is passed straight to a prelude
  fun that runs it: kept as a value, in a `val` or as a result, or
  passed to a fun of the program's, which could keep it, it could run
  outside the scope, and is refused.
- Inside a raise scope, a member of `this` named `raise`, `ensure` or
  `ensureNotNull` does not hide the form, as it hides an extension
  (section 5.2): both are candidates, and where both fit, the call is
  an error that says to rename the member. `this.raise(...)` on such a
  member is the same error, since in Kotlin `this` inside `either { }`
  is the raise scope.
- So, in an extension or a data class's fun, inside a raise scope's
  block or a local fun there, a `this` whose text Kotlin reads as the
  raise scope is a compile error (`raise-this`): it would mean the
  receiver here and the raise scope in Kotlin. That is a `this` that
  stands as a value, `"I am $this"`, and a call the raise scope takes
  as well, on `this` or on no receiver: `toString()` and an extension
  on a type parameter, `this.let { "$it" }`, `also`, `takeIf`,
  `right`, `left`. So is a name, bare or as `this.name`, that Kogo
  reads on the receiver here, a member or an extension, and Kotlin
  finds on the raise scope first: one named `run` or `javaClass`, or
  one that an extension on a type parameter shares. Name the receiver
  in a `val` before the block, `val acct = this`, and use the `val`.
  Any other `this.name` stays: kotlinc finds no such name on the raise
  scope and refuses the text, so it has one meaning. A type's name
  before a dot is refused here too, where an extension `val` on a type
  parameter is spelled the same (section 5.2).

  ```
  acct.kg:5:60 raise-this: in Kotlin this inside either { } or db.tx { } is the raise scope, not this Acct: name it in a val before the block, as val acct = this, and use that (spec.md 9)
  ```
- `either`'s `E` is settled as section 5.1 says, before its block is
  read: by the type wanted, or written, `either<String, Int> { ... }`.
- A program does not write `Raise<E>`. The forms' signatures are the
  checker's own, in `check/core.kg`, beside `Either` itself.

Working with an `Either` value:

| Form | Meaning |
| --- | --- |
| `a.right()`, `e.left()` | build one |
| `x.fold({ e -> ... }, { a -> ... })` | handle both cases |
| `x.mapLeft { e -> ... }` | convert the failure |
| `x.map { a -> ... }`, `x.flatMap { a -> ... }` | transform the value |
| `x.getOrElse { e -> ... }`, `x.getOrNull()` | leave Either |
| `when (x) { is Either.Left -> x.value; is Either.Right -> x.value }` | match |

An `Either` value that is computed and then dropped is a compile error:
bind it, fold it, return it or assign it.
So are a statement whose value holds one in a type argument, as the
`List` that `ns.map { save(it) }` gives where a `forEach` was meant,
and a local `val` or `var`, a `for`'s name, or a lambda's parameter,
`it` included, that holds one and that nothing reads (`either-unread`),
as Kotlin warns of an unused variable.

`Either.Left` and `Either.Right` are the variants of the sealed
interface `Either`, each with a `value`. An `Either` is built only with
`left()` and `right()`: `Either.Left(e)` is refused. It writes itself
as Arrow does, `Either.Left(value)`, not as a data class. The functions of
this table are the prelude's, in `prelude/either.kg`.

The error type `E` is any type. As a rule of thumb, a `String` failure
is words for a person, and any other failure keeps its type: a call
to a service fails with that service's failure, not with it as text.
An operation turns a typed failure into words with `mapLeft` (15.2),
and binding it there unconverted is refused (`raise-type`); a helper
that answers the service's failure as a `String` passes, and its
`bind` carries the service's text onto the page.
cusoon2 uses `String` at the RPC boundary and sealed interfaces
elsewhere.

Nothing else from Arrow exists: no `Raise<E>` receivers (section 14),
`withError`, `Option`, `NonEmptyList`, `zipOrAccumulate`, `recover`,
`nullable { }`, `Ior` or `Validated`.

## 10. SQL

SQL is written as Postgres SQL in a `sql"""..."""` literal and is checked
against the real schema when the program is compiled, in a database of
Postgres 18 or later whose encoding is UTF8; any other is refused.
A program is checked against one schema, and Kogo promises what it
reads only against that schema. After a change to a table, a column or
a type that its SQL names, check, build and start the program again:
what a running program does across such a change is not promised.

```kotlin
data class SupplierRow(val id: ID, val legalName: String, val driverSharePercent: Int)

fun suppliersOf(tx: Tx, operatorId: ID): List<SupplierRow> =
    tx.query<SupplierRow>(sql"""
        select b.id, b.legal_name, sa.driver_share_percent
        from supply_agreement sa
        join business b on b.id = sa.supplier_id
        where sa.operator_id = $operatorId
        order by b.legal_name
    """)
```

### 10.1 The literal

- `$name` and `${expr}` inside `sql"""` are bound parameters, never text.
  The value is sent to Postgres separately from the statement. A name
  written twice is one parameter; an expression is evaluated and bound
  each time it is written. `$1` is an error; any other `$` is SQL text.
  Each `$name` and `${expr}` must be where Postgres reads a parameter:
  one inside a quoted string, a name, a comment or a dollar
  quote's tag is an error, even where the same name is a parameter
  elsewhere. One Postgres reads and then drops as the equal of an
  expression it holds, as the second `n / $bucket` of `select n /
  $bucket as b from a group by n / $bucket`, is a parameter. A `$` as
  text before a name or a digit is written `chr(36)`, as in
  `'in ' || chr(36) || 'AUD'`, or bound as a parameter holding it;
  in a quoted name, `\0024` in a Unicode-escaped one, as in
  `U&"my\0024tbl"`.
- A statement that fits on one line may be written `sql"..."`. Neither
  form has escapes.
- A `sql"""` literal may only appear as the argument of one of the five
  calls below or, in a test file, of `tx.refusal` or `tx.attempt`
  (10.8). It is not a `String`, cannot be stored, concatenated or
  built at run time. There are no SQL fragments in v0.
- One statement per literal.

### 10.2 The five calls

| Call | Result | When the row count is wrong |
| --- | --- | --- |
| `tx.query<R>(sql"...")` | `List<R>` | any count is fine |
| `tx.queryOne<R>(sql"...")` | `R?` | more than one row panics |
| `tx.querySingle<R>(sql"...")` | `R` | anything but one row panics |
| `tx.exists(sql"...")` | `Boolean` | true when at least one row |
| `tx.execute(sql"...")` | `Int`, rows affected | |

Each is called on a `Tx` written before the dot: in a fun on `Tx`,
`this.execute(sql"...")`. `insert`/`update`/`delete ... returning` go through the query
calls. `exists` and `execute` discard the result's columns, so those columns are not typed
and need no type of section 10.4: `tx.execute(sql"select pg_advisory_xact_lock($key)")`
passes though `void` has none, and a `returning` under `execute` is ignored.

### 10.3 Result types

`R` is a data class, or a scalar type when the statement returns one
column.

- Columns are matched to the data class's properties **by name**: column
  `legal_name` fills property `legalName` (snake_case to camelCase). Every
  property must be filled and every column used; give a column a name with
  `as`.
- A query call sends its statement, a select, insert, update, delete
  or merge (10.7), as written, wrapped under a select of its columns by
  the names `kogo check` saw, less a trailing `;`: a select as
  `select "a", "b" from (...) _`, any other statement as
  `with _ as (...) select "a", "b" from _`. So a row is read by name
  even when the database served orders a table's columns otherwise than
  the one checked (a column dropped and added again) or has one more,
  and `select *` and `returning *` are safe. An `order by` in the
  statement is kept. Two columns of one name are an error. A statement
  whose own `with` writes is an error under a query call, since Postgres
  takes such a `with` only at the top level: run the write as a
  statement of its own. So is a write whose table has a rule Postgres
  takes in no `with`, a `do also` rule among them: run it under
  `tx.execute` and read its rows with a select of their own, or make
  the rule an `after` trigger, which a `with` takes. A column of a
  composite type (`select b as business`) is sent as its fields, each by the name
  `kogo check` saw, so a read does not depend on the order of a table's
  columns or a type's fields.
- A property may itself be a data class, written with a nullable or
  non-null type. It is filled from the columns whose names start with the
  property's name and an underscore:
  `select sa.driver_share_percent, b.id as business_id, b.legal_name as business_legal_name`
  fills `data class Supplier(val driverSharePercent: Int, val business: BusinessName)`.
  A nullable nested data class, on the absent side of an outer join, is
  told by its columns that are null only through the join: a `NOT NULL`
  column of the joined table, or its whole row. Such a column fills a
  property of it that may not be null; any other column that may be
  null fills only a `T?` there, as a field of a whole row does (10.5).
  Those columns share their outer joins, a full join's two sides
  counting as two: the class is told by the one with the fewest, then
  the one whose join the statement writes first, and any other that
  other outer joins can null, or whose joins `kogo check` cannot follow,
  as through `coalesce`, fills only a `T?` there, `"name!"` or not. Over `business b left join tenant t on
  t.business_id = b.id left join tenant_driver d on d.tenant_id = t.id`,
  `t.id as shop_id` tells a `Shop?` and `d.driver_id as shop_driver_id`
  fills only a `Uuid?` of it, as through a subquery on the nullable
  side with an outer join of its own. The class must have at least one
  property that is not nullable filled by such a column, in itself or
  in a data class it holds that is not nullable, and `kogo check`
  refuses one that has none: select one, as `t.id as storefront_id`, or
  the table's whole row. So a class whose columns no outer join can
  null, as `returning *` gives a table's own nullable columns, is
  refused too: read each column as a `T?` property and build the class
  from them in Kogo. The class is `null` when the columns that tell it,
  those filling a property that may not be null, are null, whatever its
  others hold, so `coalesce(n.text, '') as note_text` beside
  `n.id as note_id` reads as no note where there is none. A column
  asserted with `"name!"` that is null where the class is there panics
  (section 8).
- A property that is a data class may instead be filled by the one column
  of its name, of a composite type (10.4). A table's name or alias on its
  own is its whole row, so whole rows are read from a join as
  `select b as business, t as storefront from business b left join tenant t on t.business_id = b.id`
  into `data class Listing(val business: Business, val storefront: Tenant?)`.
  The prefix form is for chosen columns.
- Reading a row builds `R` and each data class in it, so it is allowed
  only where each one's constructor may be called (sections 2 and 11).
- A data class `R` is not written nullable, since a row is never null;
  `queryOne<R>` gives the `R?`. A scalar `R` is a `T?` where its column
  may be null, under `query` and `querySingle`: `querySingle<String?>`.
  Under `queryOne` it is an error, since its one `null` would stand both
  for no row and for a null column: read the column into a data class
  of one property, `queryOne<Abn>` of `data class Abn(val abn: String?)`,
  whose `null` is no row alone, or with `querySingle` where the row must
  be there, since it panics where no row is found. Over a column that is
  never null, `queryOne<String>` is the form.
- `select t.*` is allowed when the data class has exactly the table's
  columns. `kogo schema <app> <file>` writes `schema.kg`, package
  `<app>.schema`, with one such data class per table, named for it in
  PascalCase, one enum per Postgres enum, and one typealias per
  domain, `typealias Cents = Long`, which its columns are written
  with, each by the mapping of 10.4 (`doc/commands.md` says which it
  leaves out). It is ordinary
  source, checked in, and written again after each migration; its
  first line says what wrote it, and a data class of a file that
  begins so is a table's row, which never crosses the wire
  (spec/15-operations.md 15.4).

### 10.4 Type mapping

| Postgres | Kogo |
| --- | --- |
| `boolean` | `Boolean` |
| `integer` | `Int` |
| `bigint` | `Long` |
| `double precision`, `real` | `Double` |
| `numeric` | `Decimal`, from `kogo.sql` |
| `text`, `citext`, `varchar`, `character(n)` | `String` |
| `uuid` | `Uuid` |
| `timestamptz` | `Instant` |
| `date` | `LocalDate` |
| `time` | `LocalTime` |
| `interval` | `Duration` |
| `bytea` | `ByteArray` |
| an enum type | the enum of the same constants in `schema.kg` |
| `T[]` | `List<T>`, or `List<T?>` |
| a domain | its base type's mapping |
| a composite type | a data class |

A composite type is a table's row type or one made with `create type`.
Its fields fill the data class's properties as columns fill a row's
(10.3): field `legal_name` fills property `legalName`, every property
must be filled and every field used, and each field's type maps to its
property's. A parameter cannot be of a composite type, and an array of
one has no Kogo type. The whole row of a subquery or a CTE, like
`row(...)`, has the anonymous type `record`, which has none either:
select from a table, or name the columns.

Each label of an enum type must be a name a constant can have: a letter
or `_`, then letters, digits and `_`, neither a hard keyword such as
`in` nor underscores alone. An enum with any other label, one holding a
space or a hyphen, has no Kogo type, whatever it fills: rename the label
in Postgres, or cast the column to text and read it as a `String`.

An enum is read as the label the column holds, unchecked: a label the
program's enum lacks, one a migration added while an older program
runs, is passed on and compared with `==` as any other, and a `when`
over it panics (section 8).

A parameter's Kogo type must map to the type Postgres infers for it. When
Postgres cannot infer one, cast it: `$active::boolean`. A cast written
on a parameter gives Postgres its type and converts nothing, so a
`String` cast as `${day}::date` is still refused; to convert, cast it
first to its own type: `${day}::text::date`. A parameter or a result
column of a type that is not in the table is a compile error: cast it
in the statement.

A value goes to Postgres and comes back as it is, with these edges.
Postgres keeps microseconds, so an `Instant`, a `LocalTime` and a
`Duration` are sent cut to the microsecond. A `Duration` is sent as a
count of microseconds, and an `interval` read as one counts a day as 24
hours. What Postgres holds and the Kogo type does not is a panic when
it is read (section 8): `infinity` in a `timestamptz` or a `date`,
`24:00` in a `time`, and an `interval` with months, which has no fixed
length. A `Duration` too long for an `interval`'s microseconds is a
panic when it is sent, and so is an `Instant` or a `LocalDate` past
Postgres's range: -4713-11-24 to +294276-12-31 for a `timestamptz`,
to +5874897-12-31 for a `date`. A `Decimal` holds `NaN` and `Infinity` as well
as numbers, and a zero keeps its scale: `0.00`. An empty `List` is sent as an
empty array, never as `NULL`, and a `ByteArray` of no bytes as an empty
`bytea`. A `real` is read as a `Double`, widened exactly: 0.1 is read as
0.10000000149011612. A `Double` sent to a `real` is rounded to one, as
Kotlin's `toFloat()` rounds it: a value beyond a `real`'s range, about
±3.4e38, is stored as an infinity of its sign, and one nearer 0 than
about 7e-46 as 0, where Postgres's cast from a `double precision`
refuses with an overflow or an underflow. A
`character(n)` is read as Postgres sends it, padded with spaces to n:
`'A'::character(2)` is read as `"A "`. A `String` sent to one is
Postgres's to take: compared with a `character(n)` column, a parameter is
one too and its trailing spaces are ignored, but compared as `$v::text`
they count, and `$v::character(2)` cuts a longer value where an insert
refuses it.

Kogo reads a subset of what Postgres can send, and outside it refuses:
at `kogo check` where the catalog or the statement tells, else by a
panic that names the limit (section 8). It never gives another value.
`kogo check` refuses a type Postgres does not promise where a truthful
one exists (`String?`), unless the author asserts it with `"name!"`
(10.5), and Kogo panics naming the limit only where no truthful type
exists. An array's elements are the exception: there Postgres promises
nothing either way, so the author's `List<T>` is the assertion. The
limits, with those above:

- A type that is not in the table, an array of a composite type or of a
  domain over an array, a `record`, an enum with a label no constant
  can have: `kogo check`.
- A list of an enum, as a column: refused when the program is emitted,
  with the cast to write. As a parameter it is sent as any `List` is.
- An array of more than one dimension: a panic when it is read.
  Postgres's `integer[]` does not say how many dimensions a value has,
  and a `List` has one. A lower bound other than 1 is not kept, which
  loses nothing a `List` has.
- A `NULL` element read into a `List<T>`: a panic when it is read, which
  names the column. Postgres says nothing of an array's elements, so the
  author does: `List<T>` asserts that none is null and is held by this
  panic, as `"name!"` is for a column (10.5); `List<T?>` takes them.
  Write `List<T?>` where an element may be null, as in an `array_agg`
  over an outer join, which gives `{NULL}` for a row with none.
- `infinity` in a `timestamptz` or a `date`, `24:00` in a `time`, an
  `interval` with months: a panic when it is read.
- A `String` that holds U+0000, alone or in a `List`: a panic when it is
  sent, since Postgres's `text` holds none.
- A `Duration`, an `Instant` or a `LocalDate` past Postgres's range: a
  panic when it is sent.
- A count of more than 2,147,483,647 rows from `tx.execute`, whose
  result is an `Int`: a panic once the statement has run, which rolls
  the transaction back.

An array of a domain, and a domain over an array, are read as the array
of the base type is.

### 10.5 Nullability

- A result column is non-null only when Postgres can never make it
  null: a reference to a `NOT NULL` column of a table (not of a
  foreign table, nor of a table that reads a foreign child's rows,
  since Postgres does not enforce a foreign table's `NOT NULL`) or to
  a table's whole row, `count(...)` (over a window too, as
  `count(*) over ()`), `exists (...)`, a `coalesce(...)`
  with an argument non-null by this rule or a constant other than
  `null`, or a cast of any of these other than from `jsonb` or by a
  cast of the schema's; and none of it on the nullable side of an
  outer join. Every other column (other functions and aggregates, as `sum`,
  operators, scalar subqueries, outer-joined columns) is nullable.
- A composite value is null as a whole, never field by field: the whole
  row of an outer-joined table is null where the table is absent. Where
  it is there, a field that may be null fills only a `T?` property. A
  field of a table's whole row is non-null where the table's column is
  `NOT NULL` and neither it nor a child is foreign; every field of any other composite value (a column of a
  composite type, a cast, a function's result) may be null, since
  Postgres cannot declare a field of a type `NOT NULL`, and a table's
  constraints do not cover its row type stored elsewhere.
- The reference may pass through a subquery in `from` or a `group by`.
  A column of a CTE, a view or a `union` is nullable, and so is one
  nulled by a grouping set. A `where` that excludes the null rows of an
  outer join does not make its columns non-null.
- Override by naming the column `as "name!"` (assert non-null; a null at
  run time panics) or `as "name?"` (force nullable). A `"name!"` on a
  column that is non-null by the rules above is
  `sql-needless-assertion`: it asserts nothing, and would hide a null
  that a later edit lets in, so `count(*)::int as "count!"` is written
  `count(*)::int as count`. A field has no override: select it as a
  column of its own.
- A non-null column may fill a `T?` property. A nullable column filling a
  `T` property is a compile error, but for one null only through an
  outer join inside a nullable nested data class, which the class's
  absence covers (10.3). An array's elements are the author's to
  type (10.4).
- A parameter may be `T?`, sent as SQL `NULL`, but where it is written
  to a `NOT NULL` column, by an `insert`, an `update ... set` or a
  `merge`: that is `sql-null-written`, as is `null` itself, or an
  update's `default` where the column has none, whatever the
  statement's `where` says. A value is followed through casts, a
  subquery in `from` and a `values` list, as in `update a set name =
  v.x from (values (1, $x::text)) v(i, x)`. Settle it in Kogo first, as
  with `?:` or an `if`. An `insert` that gives no value for a `NOT
  NULL` column with no default is `sql-column-left-out`. A `NOT NULL`
  that is `NOT VALID` counts here, though not for a column read, since
  Postgres holds each new row to it. Both are read from Postgres's
  catalogue and its parse of the statement, and what those do not show
  passes, for Postgres to refuse when it runs: any other expression, a
  nullable column copied by `insert ... select` among them; and a table
  with a `before` trigger for each row on that write, which may fill
  the column, a view, a foreign table and one whose rule does something
  else instead. A trigger on a partition or child counts as the
  table's, and for an update of a partitioned table so does a `before
  insert` one, since a row may move to another partition. An identity
  column's value is passed over under `overriding user value`, where
  Postgres ignores it. A test's `tx.refusal` and `tx.attempt` take
  either (10.8).

### 10.6 Idioms that replace a query builder

- Optional filter: `where ($active::boolean is null or td.active = $active)`.
- A list: `where id = any($ids)`.
- A choice between two statements (with and without `for update`, two
  sort directions): write both literals in an `if`/`else`.
- A conflict that is an expected outcome: a constraint Postgres
  refuses is a panic (section 8), so say it in the statement.
  `insert ... on conflict do nothing returning *` under `queryOne`
  gives `null` when a unique constraint stood in the way, and where
  there are two, one `tx.exists` says which. An `update` has no
  `on conflict`: test each key with `tx.exists` first, then write
  plainly. A writer that takes the key between the test and the write
  is met by the rerun (10.7).
- Lists of a thing and its detail, shown the same way: each statement
  selects its ids, with `count(*) over () as total` for a page's
  total; one function, shared, reads the rows `where id = any($ids)
  order by array_position($ids, id)`.

### 10.7 Transactions

```kotlin
fun checkout(db: Db, cart: Cart): Either<OrderError, Order> =
    db.tx { tx ->
        val order = placeOrder(tx, cart).bind()
        chargeCard(tx, order).bind()
        order
    }
```

- `db.tx { tx -> ... }` runs the block in one transaction at READ
  COMMITTED, which the handle states and does not leave to the
  database's default. The block is a
  raise scope when the enclosing function returns `Either<E, ...>`, for
  that `E`, and `db.tx` then gives an `Either<E, A>` of the block's value
  `A`, wherever it is written; elsewhere it gives the block's value. It
  commits when the block finishes, and rolls back on a failure or a
  panic. It reruns the block from the start on a deadlock and, once,
  on a unique violation, as a server's `Tx` (15.3) is, and on nothing
  else.
- `db.tx(serializable = true) { ... }` runs at SERIALIZABLE and reruns the
  block from the start on a serialization failure or deadlock, and
  once on a unique violation.
- A unique violation may be a writer that took the key after the
  block tested it, which the second run's test sees. A second one, in
  the run after the first, is a bug and a panic (section 8).
- A rerun comes after a short random pause, and either form may rerun,
  so the block must have no effect outside the transaction
  (`action-in-tx`, section 7).
- The block is a lambda, so it assigns no `var` declared outside it
  (`var-captured`, section 7), nor does that of `tx.atomically { }`: a
  rerun would start from what the last run left, and a rollback would
  leave the `var` as assigned. It answers the value, and the line after
  it assigns it.
- The transaction ends with the block, so the block answers or raises
  nothing that holds one (`tx-escapes`, 15.7): not the `Tx`, and not a
  value with one in a property. It answers the facts the lines after
  it need.
- A transaction's kind is its handle's type. `Tx` is any transaction: a
  function that takes one assumes nothing, and locks what it needs.
  `SerializableTx` is one at SERIALIZABLE, where a conflict is a
  serialization failure and never a wrong read, so a function that
  takes one may read with no lock: the program's is rerun on a
  serialization failure, and a test's fails (16.2). A `SerializableTx` fits where a `Tx`
  is wanted, and not the other way. The block of `db.tx` is handed a
  `Tx`, and that of `db.tx(serializable = true)`, the literal `true`,
  a `SerializableTx`, as is a test's (16.1).

  ```
  invoices.kg:40:19 needs-serializable: invoice takes a SerializableTx and this is a Tx, which is not rerun on a conflict: call a function that locks, take a SerializableTx, or open the transaction with db.tx(serializable = true) (spec.md 10.7)
  ```
- `tx.atomically { ... }` runs a nested block in a savepoint and rolls
  back to it on a failure. The block is in the raise scope around it,
  as any lambda is. Where a session's time limit
  (`idle_in_transaction_session_timeout`, `transaction_timeout`) has
  ended the transaction by then, the rollback is a panic with that
  limit, and the failure is not answered.
- A `Tx` runs select, insert, update, delete and merge alone, by any of
  the five calls, `tx.refusal` and `tx.attempt`, in a test file too. Any
  other statement is what Postgres calls a utility statement, as
  `commit`, `rollback`, `set`, `set local`, `copy`, `lock table` or
  `discard`, and is a compile error, `sql-utility`, named by Postgres's
  own tag for it. `commit` or `rollback` would end the transaction
  `db.tx` holds, so the rest of the block runs outside one and a panic
  rolls nothing back; a `set` would reach later requests on the pooled
  connection. `db.tx` begins and ends the transaction, and a setting
  that lasts the transaction is bound with `select set_config('name',
  $value, true)`. The pass does not look into a function: one that sets
  a session's state, `set_config(..., false)` among them, is not seen.

  ```
  orders.kg:12:16 sql-utility: this is a utility statement (Postgres's TRANSACTIONSTMT), and a Tx runs select, insert, update, delete and merge alone: db.tx begins and ends the transaction, and a setting is bound with select set_config('name', $value, true) (spec.md 10.7)
  ```

### 10.8 A refused statement, in a test

A statement Postgres refuses is a bug (section 8), and where a caller
can meet the refusal the statement says so (10.6). A test of the
schema itself, of a constraint or of what one tenant may not touch,
wants to see the refusal. In a test file, and nowhere else:

```kotlin
val refusal = tx.refusal(sql"insert into invoice (id, number) values (${newId()}, 'INV-1')")
assertEquals("23505", refusal?.sqlState)
assertEquals("invoice_number_key", refusal?.constraint)
// another tenant's invoices: row security hides them, so none changes
assertEquals(0.right(), tx.attempt(sql"update invoice set number = 'INV-2' where tenant = 'other'"))
```

- `tx.refusal(sql"...")` runs one statement and gives a
  `kogo.test.Refusal?`: `null` when Postgres accepted the statement,
  and otherwise what it said, `sqlState: String` (the SQLSTATE, as
  `23505`), `constraint: String?` (the constraint's name, `null` where
  the refusal names none, as a `not null` does not) and
  `message: String`.
- `tx.attempt(sql"...")` runs one statement as `tx.refusal` does and
  gives an `Either<Refusal, Int>`: `Left` with that refusal, or
  `Right` with the count of rows `execute` would give, so a write a
  policy hides answers `Right(0)` and a `select` the rows it read. It
  follows every rule below.
- The statement runs in a savepoint. A refusal rolls back to it, so
  the transaction goes on and holds nothing of the statement; an
  accepted statement's changes stay.
- A statement Postgres stopped, rather than refused, is a panic: a
  timeout, a serialization failure or deadlock, a lost connection, a
  lack of resources or a system error (SQLSTATE classes 08, 40, 53,
  57, 58, XX). A test's transaction is SERIALIZABLE (16.2), and is
  not rerun: a serialization failure in it fails the test.
- Row-level security hides rows rather than refusing a statement: an
  update or delete of another tenant's rows is accepted and touches
  none, so a test asserts that `tx.attempt` gives `Right(0)`, as
  `execute` gives 0. Only a write that breaks a policy's `with check`
  is refused (`42501`).
- The literal is checked when the test is compiled, as `execute`'s is
  and with its columns discarded: a statement that does not parse or
  type is a compile error, not a `Refusal`. But a null written to a
  `NOT NULL` column, and one left out, are not errors here (10.5):
  Postgres's refusal, `23502`, is what the call waits for.
- It is a value, and nothing is caught: a refused statement anywhere
  else in a test is the panic it is in the program, and fails the
  test.

## 11. Markers

A marker is a named permission that a declaration demands of the file
that uses it. It is the one annotation form in the language, and it is
spelled as Kotlin's opt-in so that cusoon2's access walls port unchanged.

```kotlin
@RequiresOptIn
annotation class UnscopedRead

@UnscopedRead
fun business(tx: Tx, id: ID): Business? = ...

data class HeldBusiness @UnscopedRead constructor(val business: Business, val storefront: Tenant?, @property:UnscopedRead val tx: Tx)
```

A file may use a marked function, property or constructor only if it
begins with `@file:OptIn(UnscopedRead::class)`. Anything else is a
compile error. A `val` of an interface takes a marker before `val`. A
property of a data class takes it as `@property:Marker`, as Kotlin has
it: a bare `@Marker` there would mark the constructor's parameter,
which Kotlin refuses, and so does Kogo (`syntax`). Either is read, by
name or by destructuring (a `_` in its place included, as in Kotlin),
and overridden, as is a marked `fun` of an interface, only in such a
file. A value of a data class is made four ways, each held to
a marked constructor: a call of it; a `copy` and a row read into one
(10.3), which use it; and an operation's input, which is refused even
where the file opts in (15.4). A list's environment, which Go and a
configuration file fill, holds no such class (15.2). Only the file's opt-in counts: marking the function
that makes the use does not stand in for it, as it does in Kotlin, and
the file that declares a marked function opts in to use it too. An
`api`, `commands` or `work` list, a `job` and an `effect` use each
function they name. A marked property's value is still read as text, by
`toString()` or a template of the value that holds it, in a file with no
opt-in, as in Kotlin. A type
carries no marker; mark its constructor. Markers do nothing at run time.
No other annotation exists but `@ForHost`, which is no marker: it
hands a top-level `val` to the application's Go (13.2).

## 12. Prelude

The prelude is a library, not part of the core. Names match Kotlin's
standard library and `java.time` where the meaning is the same. Its
signatures are bindings (section 13) kept in `prelude/`, and those
files are its reference: the declarations say what each name takes
and gives, and the comments beside them what Kogo's rules add. A
name no file declares is not built, and is `unknown-name` from `kogo
check`; each is added when a program first needs it.

The prelude adds no function or property to a type that Kotlin has: on
a `Double`, a `String` or a `List`, every member is Kotlin's and means
what Kotlin's means. Where a Kotlin program would reach into Java's
library, for times or for printing a number, Kogo has a function or a
type of its own in a package `kogo.<name>`, imported by name as
`kogo.time` is, and so for input and output, where Kotlin's are
global functions and Kogo's an effect (section 7), and for `kogo.math`,
whose functions are Go's. So a file's imports show what in it is not
Kotlin's or Arrow's, with one exception: `Db`, `Tx` and
`SerializableTx` need no import. They are the handles a `sql`
statement runs on, part of the language as the literal is, which
needs none either (section 10.7). Every other name of Kogo's own is
imported: `newId` from `kogo.id`, `randomString` and `randomDigits`
from `kogo.text`, `Decimal` from `kogo.sql`. One used without its
import is `unknown-name`, and the message gives the line to add:
"newId is not in scope: add import kogo.id.newId".
The test for what is Kogo's own: a rule keeps the known name; data or
an engine is Go's or Postgres's under a name of Kogo's own
(`doc/design.md`, principle 3).
`ByteArray` (section 3) and `Uuid` are Kotlin's names and need no
import either: `Uuid.parseOrNull` is Kotlin's own (principle 3, point
3), with the corner its declaration in `prelude/kogo.kg` states.

Package `kogo.<name>` is `prelude/<name>.kg`, and `kogo` is
`prelude/kogo.kg` and `prelude/either.kg`.

`kogox` is a library Kogo keeps outside its core, for what is general
but outside the request shape: package `kogox.<name>` is
`x/<name>/*.kg`, beside its Go, in the Go module
`github.com/Cloud-Limo/kogo/x`. A program uses one in two steps: a
file imports from it, and the application's go.mod requires that
module at the commit it requires `github.com/Cloud-Limo/kogo` at. A
file that imports from it without that is refused (`kogox-module`,
`kogox-version`). Its names keep the prelude's promise, and its files
are its reference, as the prelude's are.

`prelude/README.md` lists the packages, a line each: what each is
for, and whose meanings its names carry. An author reads `kogo`'s
two files, and the file of each `kogo.` or `kogox.` package a file imports; a
package no file imports need not be read.

**Reading a package's file.** An `external` declaration is one Go
provides (section 13). An `external fun` or `val` with a receiver is a
member as Kotlin writes it, `xs.first()`, and an `external object`'s
functions are the type's own, `Uuid.parseOrNull(text)`. An `action
external fun` is an action (section 7.1). A `data class`, a `sealed
interface` or an `enum class` there is Kogo, as in any file. A
comment over a file's `package` speaks of the package; one over a
declaration speaks of it and of those after it up to a blank line or
the next comment. A name a comment does not mention means Kotlin's, or
`java.time`'s in `kogo.time`. What is not declared is not there,
overloads included: `List<Long>.sum()` is, `List<Int>.sum()` is not.
An operator is the function section 6 names, and an enum's `valueOf`
is the language's (section 3.3).

**Approved for a port and not built yet**: an `Re2`'s
`containsMatchIn`, `sorted`, `uppercase` and a `Map`'s `values`. Each
is Kotlin's, with Kotlin's meaning, and goes into its package's file
in `prelude/` when a program first needs it (`doc/porting.md`, "Add
what the prelude declares").

**A pattern is an `Re2`**, from `kogo.text`, and not Kotlin's
`Regex`: `Re2("[0-9]{11}").matches(abn)`, with `import kogo.text.Re2`.
The name says the pattern is RE2's, as Go's `regexp` reads it, and
nothing of Kotlin's is promised for it; its functions, `matches`,
`find`, `replace` and `split`, and `groupValues` of the `MatchResult`
that `find` gives, also `kogo.text`'s, keep the names and meanings of
Kotlin's `Regex`'s, in the same form: `re.replace(input, text)`,
`re.replace(input) { m -> ... }`, `re.split(input)`. No member of
`String` takes a pattern. `Regex`, called or written as a type, is
refused at `kogo check` with `kotlin-regex`, which names `Re2`. A
pattern Go cannot read (lookaround, a backreference, a possessive
repeat) is refused with `regex-pattern` when it is a string literal
with no template in it, and otherwise panics when the `Re2` is made.
A pattern ported from Kotlin may mean something else in Go; these are
the cases known, and not a promise that they are all:

| Pattern | Input | Kotlin | Kogo |
| -- | -- | -- | -- |
| `a.c` matches | `a\rc` | false | true: `.` stops only at `\n`; Kotlin's also at `\r`, U+0085, U+2028, U+2029 |
| `\s` matches | U+000B | true | false |
| `(?i)k` matches | U+212A | false | true: Go folds case by Unicode, Kotlin by ASCII |
| `[[:alpha:]]` matches | `z` | false | true: a POSIX class in Go, a nested class in Kotlin |
| `[a-c&&[b]]` matches | `a]` | false | true: Kotlin's `&&` intersects; Go reads the characters |
| `(?U)\w` matches | `é` | true | false: Kotlin's Unicode classes; Go's ungreedy flag |
| replace `$` with `!` | `ab\n` | `ab!\n!` | `ab\n!`: Kotlin's `$` also stands before a final line break |

Postgres's `~` reads a pattern differently again: U+000B is `\s`
in Postgres and not in Go; `é` is `\w` in Postgres, but under the
`C` collation, and not in Go; `^[0-9]{11}$` agrees.

**Where the prelude differs from Kotlin.** A name that Kotlin has means
what Kotlin's means in ordinary use. The corners where it does not are
all listed here:

- A `String` never holds half of a surrogate pair: section 3 gives
  the four outcomes of a `Char` made into text, and a cut through a
  pair, as `"😀".take(1)`, leaves U+FFFD where Kotlin's leaves the half.
- Two `ByteArray`s of no bytes are equal where `==` reaches them
  (section 3), where Kotlin's two made apart are not.
- `lowercase()` does not read the letters either side: a final `Σ`
  becomes `σ` where Kotlin's is `ς`.
- An `Re2`'s `replace(input, text)`, `replace(input) { ... }` and
  `split(input)` skip an empty match that starts where a match ends,
  as Go's walk does, where those of Kotlin's `Regex` do not (its
  `replace(input) { ... }` skips it too when that match ends the
  text): `Re2("b*").replace("abc", "-")` is `"-a-c-"` where Kotlin's is
  `"-a--c-"`, and `Re2("b*").split("abc")` is `[, a, c, ]` where
  Kotlin's is `[, a, , c, ]`. None finds an empty match between the
  halves of a surrogate pair: `Re2("").split("😀")` is `[, 😀, ]`
  where Kotlin's holds each half apart. The text of
  `replace(input, text)` is read as Kotlin reads it: `$1` and
  `${name}` are groups, and a backslash takes the next character as
  it is.
- `sortedBy` and `sortedByDescending` order by an `Int`, a `Long`, a
  `Double`, a `String`, a `Char`, a `Boolean` or an `Instant`, or one
  of these that may be null, as Kotlin does. A key of any other type,
  an enum or any other time among them, is refused at `kogo check`
  with `sort-key`, and so are `minBy`, `maxByOrNull` and `minByOrNull`
  by a key, and `maxOrNull` and `minOrNull` of a list, of any other
  type (and of one that may be null, which kotlinc refuses too). The
  list each sort gives is Kotlin's, equal keys in the order they came;
  how often and in what order it calls the selector is not, and Kotlin
  promises neither.
- A `Set`'s `+` or `-` of one element that is itself a `List` or a
  `Set` is refused at `kogo check` with `set-operand`: Kotlin takes a
  `List` or a `Set` there as the elements to add or remove, and gives
  a `Set<Any>`. Write `setOf(x)` to add or remove `x` whole. So is a
  `List`'s `+` of one such element, with `list-operand`: write
  `listOf(x)`.
- `padStart` panics on a length past 65,536 (section 8), which Kotlin
  pads to while memory lasts.
- `trim(char)` takes one `Char`, where Kotlin's takes any number.
- `split(delimiter)` takes one `String`, where Kotlin's also takes
  several, a `Char`, `ignoreCase` and `limit`; an `Re2`'s
  `split(input)` takes no `limit`, and `replace(oldValue, newValue)`
  no `ignoreCase`.
- `hexToByteArray()` takes no `format`, and `copyOf(newSize)` is not
  called without a size.
- A bug's message is Kotlin's but for these four. Kotlin words an index
  outside a list by the list's class, so `emptyList<Int>()[0]` is
  `Empty list doesn't contain element at index 0.` there and `Index 0
  out of bounds for length 0` here, as for every list; a `replace`
  whose text names no group says so in Kogo's words; `minBy` of an
  empty list says `List is empty.`, where Kotlin's exception has no
  message; and `LocalDate.parse` and `LocalTime.parse` say `Text '…'
  could not be parsed`, the start of `java.time`'s message, which goes
  on to say why.
- `sin`, `cos` and `asin` (`kogo.math`) are Go's.
- A `Decimal` writes the digits Postgres sent, where Java's `BigDecimal`
  writes an exponent for a small number: `0.0000001` is `1E-7` in
  Kotlin.
- `LocalDate.parse` reads a year of four digits, as the wire does, and
  panics on a signed or longer one, `+12026-01-01`, which `java.time`
  reads. `TemporalAdjusters` has `next` and `previous` alone, and
  `LocalDate.with` takes no other adjuster (`prelude/time.kg`).

## 14. Not in Kogo

Each of these is valid Kotlin and a compile error in Kogo.

| Kotlin habit | In Kogo |
| --- | --- |
| `x!!` | `x ?: error("why")` where null is a bug, or handle the null; in a test file, `assertNotNull(x)` |
| `requireNotNull(x) { "why" }`, `requireNotNull(x)` | `x ?: error("why")`; in a test file, `assertNotNull(x)` |
| `checkNotNull(x) { "why" }`, `checkNotNull(x)` | `x ?: error("why")`; in a test file, `assertNotNull(x)` |
| `try`/`catch`/`throw`, `runCatching` | return `Either`, or panic with `check`/`error` |
| `fun Raise<E>.f()`, `context(Raise<E>)` | return an `Either` and `bind` it |
| `class Foo { ... }`, `open`, `abstract`, inheritance | data class, sealed interface, top-level functions |
| `object`, `companion object` | top-level `val`s and functions |
| `object : Iface { ... }` | a data class implementing it, or a lambda |
| `lateinit`, top-level `var` | pass the value as a parameter |
| `apply { }`, `run { }`, `with(x) { }` | name the value and call it |
| `return@label` | `if`/`else` or a local function |
| a lambda that assigns a `var` from outside it, as `xs.forEach { total += it }` (`var-captured`) | `for (x in xs) total += x`, or answer the value (section 7) |
| `return` inside a lambda, as `xs.forEach { if (it < 0) return false }` | end the lambda with its value; return after the call |
| `suspend`, coroutines, `Flow`, threads | plain blocking code |
| `Sequence`, `generateSequence`, `MutableList`, arrays | a `while` loop with a local `var`, or the list functions |
| `bytes[i]`, `byteArrayOf(...)`, `a == b` on a `ByteArray` | `"ffd8".hexToByteArray()` or `text.encodeToByteArray()` makes one; its `size` is read, and a statement or a binding reads the bytes (section 3); in a test file, `assertContentEquals(a, b)` |
| `"$c"`, `c.toString()`, and a walk by `Char` that builds text, as `s.map { if (it == '&') "&amp;" else "$it" }.joinToString("")` (`char-text`) | `replace`, `filter`, `take` or `substring` on the `String` the `Char` came from (section 3) |
| `Regex("…")`, or the type `Regex` (`kotlin-regex`); `s.replace(regex, text)`, `s.split(regex)` | `Re2("…")`, from `kogo.text`, whose pattern is RE2's, as Go reads it; `re.replace(s, text)`, `re.split(s)` (section 12) |
| `a == b` on an `Re2` or a `MatchResult`, or on a value that holds one (`regex-equality`), which Kotlin compares by identity, as its `Regex` | compare the patterns, as strings, or the `groupValues`; where check cannot see one, `==` panics (section 3) |
| `a == b` on a handle (`Db`, `Clock`, ...), or on a value that holds one (`handle-equality`), which Kotlin compares by identity | compare the other properties; where check cannot see one, `==` panics (section 3) |
| `"$x"` or `x.toString()` where `x` is or holds a handle (`handle-text`), which has no text | write what the handle answers, or the other properties; where check cannot see one, it panics (section 3) |
| `java.time.*`, `java.util.UUID`, `BigDecimal` | `kogo.time.*`, `Uuid`, `Decimal`, from `kogo.sql` |
| `kotlin.test.*` | `kogo.test.*` |
| `kotlin.math.*`, `Math.toRadians(d)` | `kogo.math.*`, `d * (PI / 180.0)` |
| `BigDecimal.valueOf(x).stripTrailingZeros().toPlainString()` | `plain(x)`, from `kogo.text`, not `Decimal` |
| `MessageDigest.getInstance("SHA-256")` on a token's bytes, written as hex | `sha256(token)`, from `kogo.text`; a password's hash is not this |
| `c.isLetter()`, whose table moves with the JDK's Unicode | `unicodeLetter(c.code)`, from `kogox.scan`, Go's table: it answers some letters Java 21's does not, as U+A7CB |
| `c.isLowerCase()`, `c.uppercaseChar()`, whose tables move with the JDK's Unicode | `unicodeLower(c.code)` and `unicodeUpper(c.code)`, from `kogox.scan`, Go's tables, a code point in and out |
| `Instant.parse("2025-07-31T14:01:00Z")` | `moment("2025-07-31T14:01:00Z")`, a literal Go reads as RFC 3339 (`prelude/time.kg`) |
| `OffsetDateTime`, `LocalDateTime` | `Instant`, or `ZonedDateTime` with a named zone |
| jOOQ (`ctx.select...`, records, `.store()`, `into(X::class.java)`) | `sql"""` and a data class |
| `X::class`, reflection | nothing; the only `::class` is inside `@file:OptIn(...)` |
| annotations other than markers | nothing |
| `String.format`, `Locale`, `DateTimeFormatter` | string templates, `padStart`, or `plain`, or a prelude function; a date's or a time's words with `layout(at, "2 Jan 2006")` (`prelude/time.kg`) |
| `by lazy`, delegation | compute it once and pass it |
| `vararg`, `*spread` | a `List` |
| `fun T?.f()`, `x.orEmpty()`, `x.isNullOrBlank()` | a parameter; `x ?: emptyList()`; `x == null \|\| x.isBlank()` |
| `inline`, `reified`, `operator`, `infix` | a plain function |
| `println`, `readln` | a `Console` parameter, from `kogo.io` |
| SLF4J's `logger.info(...)`, `logger.warn(...)` | `log.info("… $x")`, `log.warn(...)`: one text, a string template for SLF4J's `{}` arguments, on the environment's `Log`, from `kogo.log` (`prelude/log.kg`) |
| value classes | `typealias`, in v0 |
| packages that import each other, directly or through others | move what one takes from the other into a package both may import |
| `fun <T> f(...)` or a default value in an interface's `fun` | a top-level fun that takes the value, or the argument at each call |
| `fun <T> f(...)` inside a function | declare it at the top level |
| `val n = 3000000000`, a `Long` | `3000000000L` |
| a top-level `val` that reads one below it through a function | declare the one it reads above it |
| two files whose top-level `val`s use each other's files | move the `val`s into one file, or make one a fun |
| `==` on a value that holds a function, as `rule == rule`, or a `TemporalAdjuster` (`function-equality`) | compare the other properties, or the `DayOfWeek` the adjuster was made from |
| two funs of one name imported from two packages | `import ... as` on one |
| an import of a name the file's own package declares | `import ... as`, or rename one |
| a call to a fun after a local of its name, as `val job = job(id)` then `job(2)` | name the local otherwise (section 6) |
| `a.b.Name` written in code | import it and write `Name` |
| `import a.b.Outer.Inner` | `import a.b.Outer`, and write `Outer.Inner` |
| a constructor through a typealias with a type argument or a `?`, `IntBox(1)` | the type's own name |
| a type nested in an interface as a namespace, `GoogleMaps.Place` | a top-level type, `GoogleMapsPlace` |
