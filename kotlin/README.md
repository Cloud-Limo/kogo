# The check against Kotlin

`mise run kotlin` tests the subset of `doc/design.md`, principle 3, in
each direction. Where both languages accept a program, `builtins/`
checks that it means the same in both; where kotlinc refuses one,
`refused/` checks that `kogo check` refuses it too, and two files
there that Kogo refuses what Kotlin would read otherwise. `deviations/`
checks the one way out of the subset, Kogo's own forms, which kotlinc
must refuse. It needs a JVM and is not part of `go test ./...`.

- `builtins/*.kg` is the shared source: Kogo, and Kotlin unchanged
  (kotlinc is given the same bytes under a `.kt` name, `time.kt`,
  which names `java.time`'s types `kogo.time`'s, `kogo.kt`, which
  names Kotlin's `Uuid` Kogo's, `text.kt`, which names Kotlin's `Regex`
  `kogo.text`'s `Re2`, `math.kt`, which names `kotlin.math`'s
  functions `kogo.math`'s, `round.kt`, which gives `roundToLong`, `max`
  and `min` the import kotlinc needs and Kogo does not, and `arrow.kt`,
  which gives Arrow's `Either` the names Kogo's prelude needs no
  import for; the task fetches Arrow's jar once). A directory under
  `builtins/`, as `builtins/gates/`, is a package of its own that the
  others import, and its files go to kotlinc too. Each branch of
  a `when` is one case, calling prelude functions singly or in a short
  chain, and its value is a template of what must agree.
  `builtins/constructs.kg` does the same for spec 6's constructs:
  each case calls helpers whose `when`, loops and jumps the inputs steer.
- A directory under `builtins/` holds a package of its own, for a
  case that needs its own top-level names (`hunted/defaults.kg`): its
  cases are named there and `call` reaches them through an import.
- `cases gen` writes the inputs, edges first and then random from a
  fixed seed, one case a line; `main.kt` and `driver/main.go` run each
  and print its result or its panic's message, then what the case gave
  `note`, which shows the order of calls; `cases diff` prints each
  case that differs and exits 1 if any does.
- A difference is fixed in the prelude, or listed in `cases/main.go`'s
  `kept` with where `spec.md` states it: the cases it applies to and a
  rewrite of both results, which must then agree; a rewrite that is a
  verb, as `%.10g`, rounds each number in them.
- An input outside Kogo's subset (principle 3) is listed in
  `cases/main.go`'s `refused`: the cases it applies to, the case that
  gives their input (`zoneId`), the rule an input outside the subset
  matches, and Kogo's limit message, which must be Kogo's whole result
  on such an input. It is counted as refused; the limit on any other
  input differs.

- `wire/main.go` and `wire.kt` hold the wire's text of a `LocalDate`
  and a `LocalTime` (spec/15-operations.md 15.4) to `java.time`: `wire gen` writes
  edges and generated texts, `wire.kt` reads each with `parse` and
  writes it with `toString`, and `wire diff` compares the reader's
  results. A date `java.time` reads and the reader refuses is counted
  as the limit when it is outside `YYYY-MM-DD`, and is a difference
  inside it.

- `deviations/*.kg` are Kogo's deliberate deviations (spec 1), one
  file each. kotlinc must refuse every one with an error on the line
  its first line names, `// kotlinc refuses line N`, so no Kotlin
  habit applies to one unnoticed (principle 3). A new deviation adds
  a file.

- `refused/*.kg` are forms kotlinc refuses that `kogo check` once
  passed (spec 1), one file each. kotlinc reads them and the
  deviations in one call, each copy in a package of its own, and
  again alone a file that call does not refuse on its line. Both must
  refuse it on the line its first line names, `// kotlinc refuses
  line N`, or, where the two place the fault apart, `// kotlinc
  refuses line N, kogo check line M`. A form found later adds a file.
  `narrowed-twins.kg` and `narrowed-five.kg` are the other way: kotlinc
  accepts them and `kogo check` refuses them (spec 4), on the lines the
  first line names,
  `// kotlinc accepts it, kogo check refuses lines N, M`.
  A file here that names `Either` goes to kotlinc with an import of
  Arrow's own on its package line.

To cover a function, add a branch: the generator reads the names from
the source. Everything written is under `kotlin/_work`.

`mise run kotlin-negative` feeds Kotlin's own diagnostic test files,
written to fail, at the tag of the bundled kotlinc, to `kogo check`,
with their directives ignored, whole and reduced to what it passes
(`negative/main.go` says how). It fails on each one `kogo check`
passes and kotlinc refuses, unless `negative/main.go`'s `allowed`
names it with its reason.
