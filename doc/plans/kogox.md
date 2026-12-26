# kogox: packages a program opts into

DEV-1843, 17 Dec 2026. A plan on paper. Its first section is what an
author sees, and the rest is how. Greg's seven rulings in the issue
are taken as given. Read at `main` d84fdd6, with cusoon2 `renew` at
eb0ff925210f, and its sizes re-measured at `main` a0013d2 (section 5).
Every size below was measured by making the change in a scratch clone
and running it, or is marked as counted. None of that code is
committed.

## 1. What an author does

A program that wants `Utf8` writes the import, as it would for any
package:

```kotlin
package app.lexer

import kogox.scan.Utf8
import kogox.scan.utf8

fun size(text: String): Int = utf8(text).size
```

Its application then requires kogox in the Go module that `go tool kogo`
runs in, at the commit it already pins Kogo by, which must hold `x/`.
In cusoon2 that module is `kogo/go`:

```
go get github.com/Cloud-Limo/kogo@<commit> github.com/Cloud-Limo/kogo/x@<commit>
```

Nothing else changes: no flag, no marker, no `@file:OptIn`. The
emitted Go imports `github.com/Cloud-Limo/kogo/x/scan`, which `go
build` fetches like any other module.

If the import is there and the `go get` is not, `kogo check` (and
`emit`, `ts`, `table` and `test`) prints one error per import and exits 1.
It does not run the checker, which would only add `unknown-name`s:

```
{"file":"port/lexer/lex.kg","line":3,"column":8,"code":"kogox-module","message":"package kogox.scan is kogox's, which this application's go.mod (kogo/go/go.mod) does not require: run go get github.com/Cloud-Limo/kogo/x@<commit> there, the commit it pins github.com/Cloud-Limo/kogo at"}
```

If the module is required at another commit than Kogo, the code is
`kogox-version` and the message reads `... requires github.com/Cloud-Limo/kogo/x
at 0123abcd4567 and github.com/Cloud-Limo/kogo at <commit>: kogox
is read by the kogo of its own commit, so run go get
github.com/Cloud-Limo/kogo/x@<commit> there`. A program that
imports no `kogox.` package pays nothing: `kogo` reads no go.mod for
it and runs no `go` command.

## 2. What goes where

Greg's ruling 6: core holds what a program of the request shape needs;
`kogox` what is general but outside that shape; an application's own
extension (13.1) what is one application's.

The plan sharpens "general" and does not narrow it: what a `kogox`
package answers is no application's choice. Where a standard fixes
an answer, as UTF-8 and Unicode's tables do, the package follows the
standard; a standard is the common case, not the test.

So `kogo.mail` is core, because a request's rules send mail. `Utf8`
and the `unicode` names are `kogox`, because no request reads text by
byte, and no application chose what they answer. cusoon2's `pdf` is
cusoon2's: its four fonts and five marks are what its invoices draw. A
PDF package in `kogox` would be a new package that follows PDF's own
definition, not that one moved.

## 3. The answers

**How `kogo` finds `x/`'s binding files: from the application's
go.mod.** When a file imports a `kogox.` package, `cmd/kogo` runs `go
list -m -e -json github.com/Cloud-Limo/kogo github.com/Cloud-Limo/kogo/x`
in its working directory. Under `go tool kogo` that is the
application's module by construction, and `go list` honours its
`replace` lines and `GOFLAGS=-modfile`, which cusoon2's `test-kogo`
uses. `kogo` then parses every `.kg` file under the module's `Dir`,
leaving out `_test.kg` and, as Go does, `testdata/`. For the checker it adds them to the prelude's
files, and for the emitter it passes them as `emit.Extension`s whose
path is `importPath` of their directory. Done this way in the scratch
clone, `kogo check` passed and `kogo emit`'s Go built against `x/scan`.
The checker needs one change: it tells the prelude by the prefix
`kogo.`, which `kogox.scan` lacks, at four places (`fromPrelude` in
`check/call.go`, which gates `byLambda` and `ranked`; the erasure
clash and `kogo-package` in `check/decls.go`; `kogo-package` in
`check/extension.go`). One predicate, `kept`, true for `kogo`, `kogo.`
and `kogox.`, serves all four. Without it two overloads that differ in
a lambda's result, as `sumOf`'s do, are `ambiguous-call` in a kogox
file, and an extension or a program could take a `kogox.` package's
name. With it, both are as for the prelude: measured, +11 −4 in
`check` and a 33-line test that fails with `kept` taken out.

`go list -m` gives no `Dir` for a module not yet in the module cache,
and `go tool kogo` downloads Kogo's module only: `x` would otherwise
arrive with the `go build` of the emitted Go, after `kogo emit`. So
when `Dir` is empty and the version is there, `kogo` runs `go mod
download github.com/Cloud-Limo/kogo/x` and lists again; when that
fails, each import gets `kogox-module` with "go mod download
github.com/Cloud-Limo/kogo/x failed: " and `go`'s own words. The
lookup with that download is 88 lines in `cmd/kogo/main.go`. Not
taken:

- A second `-ext`. Price: each of cusoon2's five `go tool kogo` lines that take `-ext`
  must name the module cache's path,
  `-ext $(go list -m -f '{{.Dir}}' github.com/Cloud-Limo/kogo/x)`,
  which would be a third opt-in. And `-ext` runs 13.1's rules: on
  `x/scan` they gave 16 refusals (13 `extension-marker`, 2
  `extension-decl` for `external class Utf8` and its `val`, 1
  `extension-member` for `toString`), so `-ext` would have to learn to
  tell kogox from the application by the package's name.
- A flag of its own, `-x <dir>`. The same price without the 16
  refusals: a path in every build line, and one more place to keep at
  Kogo's commit.
- Embedding the files in the `kogo` binary. That needs core's module to
  require `x`'s, which is a cycle, and core would then carry x after all.

**What `kogo check` says when the module is missing: the error of
section 1.** Neither `syntax` nor `check` knows of go.mod (rule 3), so
it is caught in `cmd/kogo`, after parsing and before checking, as
`-ext`'s `no-module` is. The code is `kogox-module`, given once for each
import of a `kogox.` package, at the import, and the exit status is 1.
`kogo` running outside any Go module gets the same code, with the
message "kogo runs in no Go module: run it as go tool kogo from the
module that requires github.com/Cloud-Limo/kogo". A package the module
does not hold, such as `import kogox.nope.X`, keeps the checker's
`unknown-import`: "there is no package kogox.nope". Not taken: letting
the checker refuse it as `unknown-import`, as it does today. That
costs nothing in code, but the author is told the package does not
exist when it does.

**How an application pins `x/`: at Kogo's own commit, and `kogo`
refuses any other.** `x/` is a module in this repository, so its
version is a pseudo-version of the same commit:
`v0.0.0-<time>-<sha12>`. `kogo` compares the last twelve digits of the
two `go list` versions, and refuses a difference as `kogox-version`. A
`replace` by a directory, as in `test-kogo` with `KOGO`, must replace
both, with `x` at `<kogo's dir>/x`. If it replaces only one, that is
`kogox-version` too, and it tells the application to replace both.
That costs cusoon2 one line in `test-kogo`, written by the slice that
first imports a `kogox.` package there. Then the merge check runs a PR's
`x/` against the same PR's core. `x/go.mod` requires the commit before
the one that makes it, with `replace github.com/Cloud-Limo/kogo => ../`
for its own tests. Go ignores a dependency's `replace`, and minimal
version selection keeps the application's newer pin. Not taken: letting
the two drift, with `x`'s require as a floor. Price: binding files at
one commit checked by a checker at another, and `x`'s Go built against
another `rt`. The fault would show as a `go build` error in emitted Go,
or as a check error in a file under the module cache, and neither names
anything the author wrote. The pin the plan takes costs one more
argument on the `go get` the application already runs. It reopens if
Kogo tags releases, since a tag such as `x/v0.1.0` carries no commit.

**When `x/`'s job runs: when a PR changes `x/`, or anything `x/` is
built from.** Kogo has no CI (`mise-tasks/leaks` says so). The job is
a step of `lin merge-check`, in the pipeline's
`mise-tasks/linear-merge-check`, which already picks its checks by the
PR's paths (`md_only`). It runs `mise run x` when the diff touches
`x/`, `syntax/`, `check/`, `emit/`, `rt/`, `prelude/`, `cmd/kogo/` or
`go.mod`. Those decide what a binding file may say, how a binding is
emitted, and the Go that `x/` imports. Under this answer most core PRs pay
for `x/`'s run, and section 5 says what it costs. Not taken: running it on `x/`
alone. That is six path prefixes cheaper, but a core change that
breaks `x/` would land green and be found by the next `x/` PR,
written by someone else. Also not taken: every PR that is not only
`.md`. That costs no path list, but it fails Greg's ruling 3, "only
when it must", on a PR to `sqlpass/` or `kotlin/`.

**What `x/`'s Go may import, and what emitted Go imports.** A kogox
package's own Go may import `rt` and `prelude/kogo/...`, as an
application's extension may, since `kogo.List` and the failures live
there. It may also import another kogox package's Go. `x/`'s tests may
also import `syntax`, `check`, `emit` and `prelude`, which drive the
pipeline. Core never imports `x`. Emitted Go imports
`github.com/Cloud-Limo/kogo/x/<name>` for `kogox.<name>`, aliased as
the emitter aliases any path (`x_scan` in the scratch emit). Not taken:
`x/`'s Go importing nothing of core. Price: a kogox function could
take and give no `List` and fail with none of the prelude's failures,
so `x/` would copy `prelude/kogo`. Also not taken: an exported test
harness in core (`emit/emittest`) for `x/` to share. That is 109 lines
moved out of `emit_test.go` into an API that core then keeps for
`x/`'s sake. `x/` writes its own on `emit.Emit` instead (section 5).

**`mise run kotlin` and `mise run leaks`: neither changes.** `leaks`
scans `git archive HEAD`, which holds `x/`. `kotlin` holds Kotlin's
names, and no `kogox.scan` name is one: the grep of `kotlin/` for
`Utf8`, `fromCodePoint` and `unicode` finds nothing. The first `kogox`
name that takes a Kotlin name adds `x/`'s files to `kotlin`'s builtins
in its own issue, about 10 lines in `mise-tasks/kotlin`. Not taken:
teaching `kotlin` about `x/` now, which is lines for no case.

**What kogox promises: the same as the prelude.** In one sentence: a
`kogox` name is held to principle 3 as a prelude name is, so a known
name means what it means in Kotlin, `java.time` or Arrow, or is
refused, and the only difference is who pays for its tests. Not taken:
a lesser promise, under which an author could not tell from an import
whether `kogox.foo.bar` means Kotlin's `bar`. Since a kogox file
declares what a prelude file may (ruling 5), the promise is also the
prelude's.

## 4. The text as it would land

**`spec.md` section 1**, its sentence "A Kogo file imports only from
its own application and from `kogo.` packages" becomes "... from
`kogo.` packages and the `kogox.` packages its application requires
(section 12)". **The map**: by DEV-1842's Ruling the one tested table
of packages is `prelude/README.md`'s, and `spec.md` holds none. So
`kogox` has its own, `x/README.md`, a row a file in the prelude's four
columns:

| Package | File | For | Its names mean |
| -- | -- | -- | -- |
| `kogox.scan` | `scan/scan.kg` | text read by byte offset, and Unicode's tables | Kogo's own, on Go's tables |

A test in `x/` holds it to `x/`'s files as `prelude_test.go`'s
`TestReadme` holds the prelude's, and `prelude/README.md` gains a line:
"`kogox`'s packages, which a program opts into, are listed in
`x/README.md`." `spec.md`'s map, "the file of each `kogo.` package a
file imports" (its opening and section 12), becomes "each `kogo.` or
`kogox.` package"; and `kogo.text`'s row in `prelude/README.md` loses
"code points" from its For, in slice 2.

**Section 12, after "Package `kogo.<name>` is ...":**

> `kogox` is a library Kogo keeps outside its core, for what is
> general but outside the request shape: package `kogox.<name>` is
> `x/<name>/*.kg`, beside its Go, in the Go module
> `github.com/Cloud-Limo/kogo/x`. A program uses one in two steps:
> a file imports from it, and the application's go.mod requires
> that module at the commit it requires `github.com/Cloud-Limo/kogo`
> at. A file that imports from it without that is refused
> (`kogox-module`, `kogox-version`). Its names keep the prelude's
> promise, and its files are its reference, as the prelude's are.

**Section 13**, after "Bindings are written by whoever maintains the
prelude":

> Kogo's `kogox` packages (section 12) are written as the prelude's
> are, and may declare what the prelude's may; 13.1's rules are an
> application's alone. `kogo` reads them only when a file imports one.

**`doc/design.md`, principle 8** gains: "Three tiers: core, for what a
program of the request shape needs; `kogox`, which Kogo keeps and a
program opts into, for what is general but outside that shape; an
application's extension for what is its own."

**Section 3** (`Utf8`'s paragraph) and **section 14**'s two `unicode`
rows name `kogox.scan` for `kogo.text`, and so does
`prelude/kogo.kg`'s comment on `isDigit`.

## 5. The build

Measured in the scratch clone, or counted where the totals say. "Moved" lines leave one file and arrive
in another unchanged, apart from the package line. Sizes are given as
code / tests.

**Slice 1. Kogo reads kogox from the application's go.mod.**
*What:* `cmd/kogo` finds `github.com/Cloud-Limo/kogo/x` by `go list -m`
when a file imports a `kogox.` package, refuses as section 1 says, and
hands the files to the checker as prelude and to the emitter as
extensions, downloading `x` when its `Dir` is empty (section 3). The
checker's `kept` takes `kogox.` as the prelude's at its four places,
so a program's or an extension's `package kogox...` is `kogo-package`.
*Scope:* `cmd/kogo/main.go`, `check/call.go`, `check/decls.go`,
`check/extension.go`, spec 1, 12 and 13, `doc/design.md`,
`decisions.md`. Its tests make a stand-in `x` module in a temporary
directory with one binding file. They do not use `x/`, so core's run
never enters it. *Budget:* 99 / 98 written, and about 25 of spec and
docs. *Done when:* the three cases of section 1 (passes, `kogox-module`,
`kogox-version`) are tests that fail with the lookup taken out; a
cold module cache (an empty `GOMODCACHE`, a `file://` `GOPROXY`) finds
`x` by download; two overloads that differ in a lambda's result
resolve in a `kogox.` file as in a `kogo.` one, and are refused with
`kept` taken out; and a program that imports no `kogox.` package runs
no `go` command.

**Slice 2. `kogox.scan`, moved.** *What:* make `x/` with `go.mod`,
`README.md` and its test, `scan/scan.kg`, `scan/scan.go`, its tests, a
harness `internal/kgtest` and the mise task `x`, and move Greg's ruling
7's fifteen names there. *Scope:* `prelude/text.kg` loses 73 lines and
`prelude/kogo/text/text.go` 110 (and three imports).
`text_test.go`'s three tests (55) move. `check/utf8_test.go` (24) is
rewritten in `x/` on the harness (22). `emit_test.go`'s `TestUtf8` (88) moves, and
`TestTextByChar` (50) splits: `nameEnd` and `escape` move, while
`commentEnd`, `codes` and an `isDigit` case stay in core. Spec 3 and 14
and `kogo.kg`'s comment follow, as do the list of checks in
`mise-tasks/merge-check`, which the poller runs,
`prelude/README.md`'s line and `kogo.text`'s For. *Budget:*
written 34 / 255, and moved 184 / 164 (section 5's totals). *Done
when:* `mise exec -- go test -count=1 ./...` passes in core and in
`x/`, `x/README.md`'s test fails on a file it does not list, no file
outside `x/`, the spec and `decisions.md` names `Utf8`,
`fromCodePoint`, `unicodeLetter`, `unicodeLower` or `unicodeUpper`, and
cusoon2's `test-kogo` and `kogo-emit-diff` show no change.

**Slice 3 (cusoon2). The merge check runs `x/`.** *What:*
`linear-merge-check` runs `mise run x` on the paths of section 3,
when the PR's tree holds `x/go.mod`. *Scope:* that task and its test.
*Budget:* 11 / 25, counted and not built. *Done when:* a Kogo PR that
touches `emit/` runs it, one that touches `kotlin/` alone does not,
and a tree without `x/` skips the step. It lands before slice 2
merges, and until then skips.

**Totals**, as code / tests. Written: 144 / 378 (slice 1 99 / 98,
slice 2 34 / 255, slice 3 11 / 25), and about 40 of spec and docs.
Moved: 184 / 164, all in slice 2. Measured in a scratch clone of
`main` a0013d2: slice 1's `main.go` (88) and `check` (+11 −4) and their
tests (40, 33); slice 2's `go.mod` (16), mise task (6), `scan.go`'s
and `scan.kg`'s heads (12), harness (174), rewritten check test (22),
and every moved line but `TestTextByChar`'s. Counted from the code
and not built: slice 1's cold-cache test (25), slice 2's README test
(47, as `TestReadme`), `TestTextByChar`'s split (20 moved, 12
written), and slice 3. Most of the tests written is the harness, on
`emit.Emit` with `x`'s files as extensions.

**The seconds.** `mise run x` (`go vet` and `go test -count=1` in
`x/`) took 0.67 s in three runs with Go's build cache warm, 0.78 s
after a core change the core run had already compiled, 1.34 s after
one it had not, and 11.3 s with an empty `GOCACHE`; on this VM's
8 cores. So the path list adds about a second to a core PR's merge
check, which runs core's tests first in the same cache.

## Ruled

The lead's Ruling of 17 Dec 2026 settled the three that were Open:
`x` is pinned at Kogo's commit, refused otherwise as `kogox-version`
(section 3); the job runs on section 3's path list, at section 5's
seconds; and section 1 of the spec takes the third source as section 4
words it, which follows from Greg's rulings 1 and 4.

## Open

Nothing.
