package emit

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Cloud-Limo/kogo/check"
	"github.com/Cloud-Limo/kogo/prelude"
	"github.com/Cloud-Limo/kogo/sqlpass"
	"github.com/Cloud-Limo/kogo/syntax"
)

// $DATABASE_URL names the test database to emit and to the programs
// build runs. It is set once here, since t.Setenv panics in a test
// that runs in parallel.
func TestMain(m *testing.M) {
	os.Setenv("DATABASE_URL", cmp.Or(os.Getenv("KOGO_TEST_DATABASE_URL"), "postgres://kogo:kogo@127.0.0.1/kogo_test"))
	os.Exit(m.Run())
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// emit checks the files of a program, t1.kg and on, against the real
// prelude and gives what the emitter makes of them, as written under
// a directory whose import path is root: build's, which lies in this
// package's directory under the last element of root.
func emit(t *testing.T, root string, sources ...string) (*emitter, map[string][]byte, []*syntax.Error) {
	t.Helper()
	pre, err := prelude.Files()
	if err != nil {
		t.Fatal(err)
	}
	var program []*syntax.File
	for i, src := range sources {
		f, err := syntax.Parse(fmt.Sprintf("t%d.kg", i+1), []byte(src))
		if err != nil {
			t.Fatalf("%s\n%v", src, err)
		}
		program = append(program, f)
	}
	// A sql literal is checked against the test database, which the
	// driver then runs it against: $DATABASE_URL names it to both.
	var sigs check.Signatures
	if slices.ContainsFunc(program, func(f *syntax.File) bool { return f.SQL != nil }) {
		ctx := context.Background()
		db, err := sqlpass.Connect(ctx, os.Getenv("DATABASE_URL"))
		if err != nil {
			t.Fatalf("no test database, create it with `mise run testdb`: %v", err)
		}
		defer db.Close(ctx)
		sigs = check.Signer(ctx, db)
	}
	info, errs := check.Check(pre, program, sigs)
	if errs != nil {
		t.Fatalf("%s\n%v", strings.Join(sources, "\n---\n"), errs)
	}
	e, files, errs := emitAll(info, pre, program, root, filepath.Base(root))
	return e, files, errs
}

// build writes Go files under a new directory of this package, which
// lies in the module that holds rt and the prelude's Go, and runs
// them as a program, main.go's, which it writes to cmd/, since the
// facade's kogo.go is the directory's own package. In main.go ROOT
// stands for the directory's import path. It gives what the program prints, with its panic's
// trace when it ends in one, then its exit status when not 0, as go
// run gave it; or why it does not build. The build is apart from the
// run, so that what go says about the build, such as the modules it
// downloads, is never read as the program's output.
func build(t *testing.T, files func(root string) map[string][]byte) string {
	t.Helper()
	dir, err := os.MkdirTemp(".", "emitted")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	root := "github.com/Cloud-Limo/kogo/emit/" + filepath.Base(dir)
	for name, text := range files(root) {
		if name == "main.go" {
			name = "cmd/main.go"
		}
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.ReplaceAll(string(text), "ROOT", root)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prog := filepath.Join(dir, "prog")
	if out, err := exec.Command("go", "build", "-o", prog, "./"+dir+"/cmd").CombinedOutput(); err != nil {
		return string(out)
	}
	out, err := exec.Command(prog).CombinedOutput()
	if err != nil {
		out = fmt.Appendf(out, "%v\n", err)
	}
	return string(out)
}

// run emits a program and runs a driver that prints the value of each
// Go expression of calls, in package t, a line each as toString()
// writes it, or the panic it ends in, its newlines written \n. more
// is Go that the driver declares, and setup Go that it runs first.
func run(t *testing.T, more, setup string, calls []string, sources ...string) []string {
	t.Helper()
	out := build(t, func(root string) map[string][]byte {
		_, files, errs := emit(t, root, sources...)
		if errs != nil {
			t.Fatalf("%v", errs)
		}
		driver := "package main\nimport (\n\"fmt\"\n\"strings\"\n\"github.com/Cloud-Limo/kogo/rt\"\n\"ROOT/internal/t\"\n)\n" + more + `
func show(value func() any) {
defer func() {
if p := recover(); p != nil {
fmt.Println("panics:", strings.ReplaceAll(fmt.Sprint(p), "\n", "\\n"))
}
}()
fmt.Println(rt.ToString(value()))
}
func main() {
` + setup
		for _, call := range calls {
			driver += "show(func() any { return " + call + " })\n"
		}
		files["main.go"] = []byte(driver + "}\n")
		return files
	})
	return strings.Split(strings.TrimSuffix(out, "\n"), "\n")
}

// expect runs each case's Go expression against the program and
// compares what it gives, as text, with what the Kogo says it gives.
func expect(t *testing.T, cases [][2]string, sources ...string) {
	t.Helper()
	expectWith(t, "", "", cases, sources...)
}

func expectWith(t *testing.T, more, setup string, cases [][2]string, sources ...string) {
	t.Helper()
	var calls []string
	for _, c := range cases {
		calls = append(calls, c[0])
	}
	got := run(t, more, setup, calls, sources...)
	if len(got) != len(cases) {
		t.Fatalf("%d lines, want %d:\n%s", len(got), len(cases), strings.Join(got, "\n"))
	}
	for i, c := range cases {
		if got[i] != c[1] {
			t.Errorf("%s\n got %s\nwant %s", c[0], got[i], c[1])
		}
	}
}

// Evaluation is left to right where Go does not promise it: Go reads
// a variable when it likes beside a call that changes it, and reads
// arguments in the order of the parameters, not as they are written.
// x in c is c.contains(x), and Kotlin reads c first.
func TestOrder(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{"t.ReadThenCall()", "11"},
		{"t.Named()", "12 21"},
		{"t.Within()", "abcb true"},
		{"t.Defaults()", "12 Span(from=2, to=1, step=9)"},
		{"t.Copied()", "12 Span(from=2, to=1, step=0)"},
		{"t.Earlier()", "123 Trip(from=2, to=1, fare=3, back=-1) Trip(from=5, to=6, fare=7, back=1) Trip(from=-1, to=0, fare=7, back=1)"},
	}, `package t

fun readThenCall(): Int {
    var n = 1
    val bump = { n = n * 10; n }
    return n + bump()
}

fun join(a: String, b: String): String = a + b

fun named(): String {
    var log = ""
    val note = { s: String -> log += s; s }
    val r = join(b = note("1"), a = note("2"))
    return log + " " + r
}

fun within(): String {
    var log = ""
    val note = { s: String -> log += s; s }
    val found = note("b") in note("abc")
    return "$log $found"
}

data class Span(val from: Int, val to: Int, val step: Int = 9)

fun defaults(): String {
    var log = ""
    val note = { n: Int -> log += "$n"; n }
    val s = Span(to = note(1), from = note(2))
    return "$log $s"
}

// A default reads the properties before it as the call gives them,
// not the top-level val of that name (DEV-1792), after the arguments
// as written and in the constructor's order.
val from: Int = 100
data class Trip(val from: Int, val to: Int = from + 1, val fare: Int = to + 1, val back: Int = to - from)

fun earlier(): String {
    var log = ""
    val note = { n: Int -> log += "$n"; n }
    val a = Trip(to = note(1), from = note(2), fare = note(3))
    return "$log $a ${Trip(5)} ${Trip(fare = 7, from = -1)}"
}

fun copied(): String {
    var log = ""
    val note = { n: Int -> log += "$n"; n }
    val s = Span(0, 0, 0).copy(to = note(1), from = note(2))
    return "$log $s"
}
`)
}

// == is structural for every type: Go would compare a T? by its
// address and refuses to compare a list.
func TestEquality(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Same(t.Leg{From: "A", Via: rt.Ptr("B"), Stops: []int32{1, 2}}, t.Leg{From: "A", Via: rt.Ptr("B"), Stops: []int32{1, 2}})`, "true"},
		{`t.Same(t.Leg{From: "A", Via: rt.Ptr("B")}, t.Leg{From: "A"})`, "false"},
		{`t.Same(t.Leg{From: "A", Stops: []int32{1, 2}}, t.Leg{From: "A", Stops: []int32{1, 3}})`, "false"},
		{`t.Differ(t.Leg{From: "A"}, t.Leg{From: "A"})`, "false"},
		{"t.IsFive(rt.Ptr[int32](5))", "true"},
		{"t.IsFive(nil)", "false"},
		{"t.Mixed()", "true true false true"},
		{"t.Kind(nil)", "none"},
		{"t.Kind(rt.Ptr[t.Shape](t.Shape_Line{Length: 3}))", "line 3"},
		{"t.LengthOf(t.Shape_Dot{})", "0"},
		{`t.Via(t.Trip{Leg: rt.Ptr(t.Leg{Via: rt.Ptr("B")}), Shape: t.Shape_Line{Length: 4}})`, "B! 4"},
		{`t.Via(t.Trip{Leg: rt.Ptr(t.Leg{}), Shape: t.Shape_Dot{}})`, "- 0"},
		{`t.Via(t.Trip{Shape: t.Shape_Dot{}})`, "- 0"},
	}, `package t

data class Leg(val from: String, val via: String?, val stops: List<Int>)

fun same(a: Leg, b: Leg): Boolean = a == b
fun differ(a: Leg, b: Leg): Boolean = a != b
fun isFive(n: Int?): Boolean = n == 5

sealed interface Shape {
    data object Dot : Shape
    data class Line(val length: Int) : Shape
}

// A test narrows a name: a T? is read through its pointer, and a
// sealed interface as its variant.
fun kind(s: Shape?): String = when (s) {
    null -> "none"
    is Shape.Dot -> "dot"
    is Shape.Line -> "line ${s.length}"
}

fun lengthOf(s: Shape): Int = if (s is Shape.Line) s.length else 0

// And a path of properties read from a name, two steps deep.
data class Trip(val leg: Leg?, val shape: Shape)

fun via(trip: Trip): String {
    val v = if (trip.leg != null && trip.leg.via != null) trip.leg.via + "!" else "-"
    return "$v ${if (trip.shape is Shape.Line) trip.shape.length else 0}"
}

fun mixed(): String {
    val line: Shape = Shape.Line(2)
    val dot: Shape? = Shape.Dot
    return "${line == Shape.Line(2)} ${dot == Shape.Dot} ${line == dot} ${listOf(1.5, 2.0) == listOf(1.5, 2.0)}"
}
`)
}

// A path narrowed two nullable steps deep is read through one pointer:
// Go reads a field through a pointer to a struct as through the struct.
func TestNarrowedPath(t *testing.T) {
	t.Parallel()
	const src = `package t

data class B(val c: Int?)
data class A(val b: B?)

fun deep(a: A): Int = if (a.b != null && a.b.c != null) a.b.c else 0
`
	_, files, errs := emit(t, "x", src)
	text := string(files["internal/t/kogo.go"])
	if errs != nil || !strings.Contains(text, "(*a_.B.C)") || strings.Contains(text, "(*(*") {
		t.Errorf("no (*a_.B.C) in:\n%s\n%v", text, errs)
	}
	expect(t, [][2]string{
		{"t.Deep(t.A{B: rt.Ptr(t.B{C: rt.Ptr[int32](3)})})", "3"},
		{"t.Deep(t.A{B: rt.Ptr(t.B{})})", "0"},
		{"t.Deep(t.A{})", "0"},
	}, src)
}

// A value is used as a wider type (spec.md 5.1): a list is copied,
// since Go has no wider type for a slice, a T becomes a T?, and a
// function is wrapped.
// A Double product is rounded before it is added, as Kotlin rounds it:
// Go may fuse x*y + z into one instruction, and does on arm64. The
// driver reads x through a function that is not inlined, so the
// compiler cannot work the sum out exactly instead.
func TestFused(t *testing.T) {
	t.Parallel()
	out := build(t, func(root string) map[string][]byte {
		_, files, errs := emit(t, root, `package t

fun inline(x: Double, y: Double, z: Double): Double = x * y + z

fun across(x: Double, y: Double, z: Double): Double {
    val p = x * y
    return p + z
}
`)
		if errs != nil {
			t.Fatalf("%v", errs)
		}
		files["main.go"] = []byte(`package main
import (
"fmt"
"ROOT/internal/t"
)
//go:noinline
func x() float64 { return 1 + 1.0/(1<<30) }
func main() {
fmt.Println(t.Inline(x(), x(), -1) == 1.0/(1<<29), t.Across(x(), x(), -1) == 1.0/(1<<29))
}
`)
		return files
	})
	if out != "true true\n" {
		t.Errorf("x*y + z is rounded once: %s", out)
	}
}

func TestWidening(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{"t.Oks()", "3"},
		{"t.NoNulls()", "0"},
		{"t.Wrapped()", "Ok(value=4)"},
		{"t.Refusal()", "0"},
		{"t.Maybe(true)", "7"},
		{"t.Maybe(false)", "null"},
	}, `package t

sealed interface Outcome<out T> {
    data class Ok<T>(val value: T) : Outcome<T>
    data class Refused(val message: String) : Outcome<Nothing>
}

// this is narrowed, and value is read on it unwritten.
fun Outcome<Int>.orZero(): Int = when (this) {
    is Outcome.Ok -> value
    is Outcome.Refused -> 0
}

fun total(outcomes: List<Outcome<Int>>): Int = outcomes.sumOf { it.orZero() }

fun oks(): Int {
    val oks = listOf(Outcome.Ok(1), Outcome.Ok(2))
    return total(oks)
}

fun countNulls(xs: List<Int?>): Int = xs.sumOf { if (it == null) 1 else 0 }
fun noNulls(): Int = countNulls(listOf(1, 2))

fun double(o: Outcome<Int>): Outcome.Ok<Int> = Outcome.Ok(o.orZero() * 2)

fun wrapped(): Outcome<Int> {
    val f: (Outcome.Ok<Int>) -> Outcome<Int> = ::double
    return f(Outcome.Ok(2))
}

fun refused(): Outcome<Nothing> = Outcome.Refused("no")
fun refusal(): Int = total(listOf(refused()))

fun maybe(c: Boolean): Int? {
    val n: Int? = if (c) 7 else null
    return n
}
`)
}

// A String counts UTF-16 units, and half of a surrogate pair is
// U+FFFD (spec.md section 3).
func TestStrings(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{"t.FaceLength()", "2"},
		{"t.HalfFace()", "a\uFFFD"},
		{"t.Chars()", "[true, false, false, true]"},
		{"t.Numbers()", "1.0 5.0 0.3333333333333333 1.0 3 -1 Infinity 1.0E7"},
		{"t.Units()", "ab kotlin.Unit"},
	}, `package t

fun faceLength(): Int = "😀".length
fun halfFace(): String = "a😀b".substring(0, 2)
fun chars(): List<Boolean> = "a😀a".map { it == 'a' }
fun numbers(): String = "${1.0} ${2.5 * 2.0} ${1.0 / 3.0} ${10.0 % 3.0} ${7 / 2} ${-7 % 3} ${1.0 / 0.0} ${10000000.0}"

fun units(): String {
    var out = ""
    "a".let { out += it }
    val u = "b".let { out += it }
    return "$out $u"
}
`)
}

// A for, and a Set's forEach, walk a Map's entries and a Set's keys in
// insertion order (spec.md section 6, prelude/kogo.kg).
func TestForMapSet(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{{`t.Walk([]string{"pear", "fig", "apple", "fig"})`, "pear4 fig3 apple5 3 1 2 0 pear fig apple"}}, `package t

fun walk(words: List<String>): String {
    val m = words.associate { it to it.length }
    var out = ""
    for ((w, n) in m) out += "$w$n "
    for (x in setOf(3, 1, 2) + 1 + 0) out += "$x "
    words.toSet().forEach { out += "$it " }
    return out.trim()
}
`)
}

// A for over xs.withIndex() is Go's indexed loop over xs, with no
// Pair made for each element; on an implicit this it calls withIndex.
func TestForWithIndex(t *testing.T) {
	t.Parallel()
	const src = `package t

fun walk(xs: List<String>): String {
    var out = ""
    for ((i, x) in xs.withIndex()) out += "$i$x "
    return out + xs.again()
}

fun List<String>.again(): String {
    var out = ""
    for ((i, x) in withIndex()) out += "$x$i"
    return out
}
`
	_, files, errs := emit(t, "x", src)
	text := string(files["internal/t/kogo.go"])
	if errs != nil || !regexp.MustCompile(`for t\d+, t\d+ := range xs_ \{`).MatchString(text) || strings.Count(text, "List_WithIndex") != 1 {
		t.Errorf("no indexed loop over xs_, or withIndex called but once, in:\n%s\n%v", text, errs)
	}
	expect(t, [][2]string{{`t.Walk([]string{"a", "b"})`, "0a 1b a0b1"}}, src)
}

// x !in c is !(x in c), on a Set, a List, a range and a when's branch.
func TestNotIn(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{"t.NotIn(3)", "true true true true out"},
		{"t.NotIn(1)", "false false false false low"},
	}, `package t

fun notIn(n: Int): String {
    val w = when (n) {
        !in 0..2 -> "out"
        else -> "low"
    }
    return "${n !in setOf(1, 2)} ${n !in listOf(1)} ${n !in 0 until 3} ${n.toLong() !in 0L..2L} $w"
}
`)
}

// A function of a kogo. package is imported by name and called as
// any other (spec.md section 12).
func TestPreludeImport(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{{"t.Percent(12.5)", "12.5%"}, {"t.Percent(5.0)", "5%"}}, `package t

import kogo.text.plain

fun percent(rate: Double): String = "${plain(rate)}%"
`)
}

// A program hashes a password and verifies it; a wrong one does not
// verify (prelude/password.kg).
func TestPassword(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{{`t.Check("pw", "pw")`, "true"}, {`t.Check("pw", "pW")`, "false"}}, `package t

import kogo.password.hash
import kogo.password.verify

fun check(set: String, typed: String): Boolean = verify(typed, hash(set))
`)
}

// The rest of sections 3 to 6, each through the Go it becomes.
func TestLanguage(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{"t.Fares()", "Fare(base=100, tip=0, note=none) Fare(base=100, tip=5, note=none) 105 true"},
		{"t.Greetings()", "Hello, AnnH Hello, Bob! Yo, CyY"},
		{"t.U1(3, nil)", "a3"},
		{"t.Band(0) + t.Band(2) + t.Band(9) + t.Band(10)", "zerofewsomemany"},
		{"t.Sign(-5)", "-1"},
		{"t.Sign(0)", "0"},
		{"t.Go(rt.Ptr(t.Light_green))", "true"},
		{"t.Go(nil)", "false"},
		{"t.Lights()", "[red, green] red"},
		{"t.Loops([]int32{1, 2, 3, 4, 5})", "12301x1x3p11 3"},
		{"t.PhoneLength(nil)", "1"},
		{`t.PhoneLength(&t.Rider{Name: "Ann", Phone: rt.Ptr("0400")})`, "5"},
		{`t.Rider_Shout(t.Rider{Name: "Ann"})`, "Ann!"},
		{"t.FlatQuote()", "flat 13"},
		{"t.Boxed()", "7"},
		{"t.ViaHelper()", "3"},
		{"t.Sizes()", "intstring"},
		{`t.Size(1) + t.Size_String("a")`, "intstring"},
		{"t.Tally_fun(3)", "Tally(n=3)"},
		{"t.Lone_fun_f1(5)", "Lone(n=5)"},
		{"t.Factorial(5)", "120"},
		{"t.Four()", "4"},
		{"t.Limit", "3"},
		{"t.Pick(true)", "1"},
		{"t.Through()", "4"},
		{"t.Next(nil)", "0"},
		{"t.Next(rt.Ptr[int32](4))", "5"},
		{"t.Scoped()", "9"},
	}, `package t

import b.make
import b.take

// A value of package c's passes through this file, which never names c.
fun through(): Int = take(make())

data class Fare(val base: Long, val tip: Long = 0, val note: String = "none")

fun fares(): String {
    val a = Fare(100)
    val b = a.copy(tip = 5)
    val (base, tip) = b
    return "$a $b ${base + tip} ${a == b.copy(tip = 0)}"
}

fun greet(name: String, greeting: String = "Hello", mark: String = greeting.substring(0, 1)): String =
    "$greeting, $name$mark"

// A default that its fun never reads builds.
fun u1(x: Int, y: Int = 0): String = "a$x"

fun greetings(): String = greet("Ann") + " " + greet("Bob", mark = "!") + " " + greet(greeting = "Yo", name = "Cy")

fun band(n: Int): String = when (n) {
    0 -> "zero"
    1, 2 -> "few"
    in 3..9 -> "some"
    else -> "many"
}

fun sign(n: Long): Int = when {
    n < 0 -> -1
    n == 0L -> 0
    else -> 1
}

enum class Light { red, green }

fun go(light: Light?): Boolean = when (light) {
    Light.green -> true
    Light.red, null -> false
}

fun lights(): String = "${Light.entries} ${Light.red.name}"

fun loops(xs: List<Int>): String {
    var out = ""
    for (i in 1..3) out += "$i"
    for (i in 0 until 2) out += "$i"
    for (x in xs) {
        when {
            x == 2 -> continue
            x > 3 -> break
            else -> out += "x$x"
        }
    }
    for ((a, b) in xs.zip(xs)) {
        if (a + b > 2) break
        out += "p$a$b"
    }
    var n = 0
    while (n < 3) n += 1
    return "$out $n"
}

data class Rider(val name: String, val phone: String?)

fun phoneLength(r: Rider?): Int = (r?.phone?.length ?: 0) + 1

val Rider.shout: String
    get() = name + "!"

interface Regime<K> {
    val label: String
    fun rate(key: K): Long
}

data class Flat(override val label: String, val cents: Long) : Regime<String> {
    override fun rate(key: String): Long = cents + key.length
}

fun quote(r: Regime<String>, key: String): String = "${r.label} ${r.rate(key)}"
fun flatQuote(): String = quote(Flat("flat", 10), "abc")

interface Holder<T> {
    fun held(): T
}

data class Box<T>(val v: T) : Holder<T> {
    override fun held(): T = v
}

fun <T> unbox(h: Holder<T>): T = h.held()
fun boxed(): Int = unbox(Box(7))

private fun helper(): Int = 1
fun viaHelper(): Int = helper() + other()

private data class Lone(val n: Int)
private fun lone(n: Int): Lone = Lone(n)

fun size(x: Int): String = "int"
fun size(x: String): String = "string"
fun sizes(): String = size(1) + size("a")

data class Tally(val n: Int)
fun tally(n: Int): Tally = Tally(n)

fun factorial(n: Long): Long {
    fun go(k: Long, acc: Long): Long = if (k <= 1) acc else go(k - 1, acc * k)
    return go(n, 1)
}

fun twice(f: (Int) -> Int, x: Int): Int = f(f(x))
fun inc(x: Int): Int = x + 1
fun four(): Int = twice(::inc, 2)

val limit: Int = if (four() > 3) 3 else 0

fun next(x: Int?): Int {
    x ?: return 0
    return x + 1
}

// Names that Go keeps for itself, and a local that hides a parameter.
fun pick(type: Boolean): Int {
    val func = 1
    val nil = 2
    if (type) {
        val type = func
        return type
    }
    return nil
}
`, `package t

private fun helper(): Int = 2
fun other(): Int = helper()
`, "package b\n\nimport c.Thing\n\nfun make(): Thing = Thing(4)\nfun take(x: Thing): Int = x.n\n", "package c\n\ndata class Thing(val n: Int)\n",
		// A marker is checked and then written nowhere (spec.md 11).
		"@file:OptIn(Unscoped::class)\npackage t\n\n@RequiresOptIn\nannotation class Unscoped\n\n@Unscoped\nfun unscoped(): Int = 9\nfun scoped(): Int = unscoped()\n")
}

// A jump may stand where a value goes straight into a val (spec 6),
// and a destructuring val is one.
func TestDestructuringJump(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{"t.Swap(nil)", "P(a=7, b=8)"},
		{"t.Swap(&t.P{A: 1, B: 2})", "P(a=2, b=1)"},
		{"t.Sums()", "3 7"},
	}, `package t

data class P(val a: Int, val b: Int)

fun none(): P? = null

fun swap(p: P?): P {
    val (a, b) = p ?: return P(7, 8)
    return P(b, a)
}

fun sums(): String {
    val ps: List<P?> = listOf(P(1, 2), null, P(3, 4), P(5, 6))
    var out = ""
    for (q in ps) {
        val (a, b) = q ?: continue
        if (a > 3) {
            val (c, d) = none() ?: break
            out += "$c$d"
        }
        out += "${a + b} "
    }
    return out.trim()
}
`)
}

// A constructor's default is written at the call, with the call's
// type arguments for the class's type parameters.
func TestGenericDefault(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{"t.Page1()", "Page(items=[], n=2)"},
		{"t.Page2()", "Page(items=[a], n=0)"},
	}, `package t

data class Page<T>(val items: List<T> = listOf(), val n: Int = 0)

fun page1(): Page<String> = Page(n = 2)
fun page2(): Page<String> = Page(listOf("a"))
`)
}

// A bare T may stand for a nullable type: ?: and ?. test it for null
// as == null does (spec 5.1), and a fun that only carries its T takes
// a nullable one.
func TestGenericNull(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{"t.Nulls()", "7 0 9 null null"},
		{"t.Values()", "3 1 4 2 2"},
	}, `package t

data class Wrap<T>(val value: T)

fun <T> orElse(v: T, fallback: T): T = v ?: fallback
fun <T> has(v: T): Int = v?.let { 1 } ?: 0
fun <T> Wrap<T>.valueOr(d: T): T = value ?: d
fun <T> carry(block: () -> T): T = block()
fun <T> run2(v: T): T = carry { v }

fun none(): Long? = null
fun nulls(): String = "${orElse(none(), 7L)} ${has(none())} ${Wrap(none()).valueOr(9L)} ${carry { none() }} ${run2(none())}"
fun values(): String = "${orElse(3L, 7L)} ${has(3L)} ${Wrap(4L).valueOr(9L)} ${carry { 2L }} ${run2(2L)}"
`)
}

// A type parameter without a Go name in scope is the emitter's own
// mistake: it stops, rather than write a type with no name.
func TestForeignTypeParam(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Error("a type parameter with no Go name gave a type")
		}
	}()
	e := &emitter{fn: &scope{names: map[any]string{}, used: map[string]bool{}}}
	t.Error(e.typ(&check.TypeParam{Name: "T"}))
}

// Arithmetic on literals wraps an Int or a Long and gives Infinity for
// a Double, as at run time: Go would fold it as a constant and refuse
// the overflow. A minus on a literal is one literal, so Int.MIN_VALUE
// is written as Kotlin writes it, and -0.0 keeps its sign.
func TestConstants(t *testing.T) {
	t.Parallel()
	e200 := "1" + strings.Repeat("0", 200) + ".0" // Kogo writes no exponent
	expect(t, [][2]string{
		{"t.Big()", "-2147483648"},
		{"t.MsPerYear()", "1471228928"},
		{"t.BigLong()", "-9223372036854775808"},
		{"t.Huge()", "Infinity"},
		{"t.MinInt()", "-2147483648"},
		{"t.Negated()", "-2147483648"},
		{"t.NegZero()", "-0.0"},
	}, `package t

fun big(): Int = 2147483647 + 1
fun msPerYear(): Int = 1000 * 60 * 60 * 24 * 365
fun bigLong(): Long = 9223372036854775807L + 1L
fun huge(): Double = `+e200+` * `+e200+`
fun minInt(): Int = -2147483648
fun negated(): Int = -(-2147483648)
fun negZero(): Double = -0.0
`)
}

// == between two values that are each a Double or a Double? is IEEE's,
// as in Kotlin: NaN is not equal to itself and 0.0 is equal to -0.0.
// Inside a data class it is Kotlin's equals, which says the opposite.
func TestDoubleEquality(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{"t.Nz(rt.Ptr(0.0))", "true"},
		{"t.Nz(nil)", "false"},
		{"t.NotNaN()", "false"},
		{"t.Both(nil, nil)", "true"},
		{"t.Both(rt.Ptr(1.5), nil)", "false"},
		{"t.Zero(nil) + t.ZeroOfNeg()", "otherzero"},
		{"t.Boxed()", "true false"},
	}, `package t

fun nz(x: Double?): Boolean = x == -0.0

fun notNaN(): Boolean {
    val n: Double? = 0.0 / 0.0
    return n == n
}

fun both(a: Double?, b: Double?): Boolean = a == b

fun zero(x: Double?): String = when (x) {
    0.0 -> "zero"
    else -> "other"
}

fun zeroOfNeg(): String = zero(-0.0)

data class D(val v: Double)

fun boxed(): String = "${D(0.0 / 0.0) == D(0.0 / 0.0)} ${D(0.0) == D(-0.0)}"
`)
}

// A data class's == and a sealed interface's, written field by field
// for each type an == or a when compares, agree with rt.Equal on every
// pair of values: of each kind of property, a Double's NaN and -0.0,
// and a null where Kogo holds none, which hand-written Go may leave.
// A class whose member is Equal in Go keeps rt.Equal.
func TestFieldEquality(t *testing.T) {
	t.Parallel()
	const more = `
func values() []t.All {
	zero := 0.0
	nan, inner := zero/zero, t.Inner{N: 1, S: rt.Ptr("x")}
	base := func(f func(*t.All)) t.All {
		a := t.All{I: 1, S: "s", K: t.Kind_a, D: 1.5, Inner: inner, Shape: t.Shape_Dot{}, Two: t.Two[float64]{First: 1, Second: 2}, List: []t.Inner{inner}}
		f(&a)
		return a
	}
	return []t.All{
		base(func(a *t.All) {}),
		base(func(a *t.All) { a.I = 2 }),
		base(func(a *t.All) { a.S = "" }),
		base(func(a *t.All) { a.K = t.Kind_b }),
		base(func(a *t.All) { a.D = nan }),
		base(func(a *t.All) { a.D = zero }),
		base(func(a *t.All) { a.D = -zero }),
		base(func(a *t.All) { a.Inner.S = nil }),
		base(func(a *t.All) { a.Inner.N = 2 }),
		base(func(a *t.All) { a.Shape = t.Shape_Line{Length: nan} }),
		base(func(a *t.All) { a.Shape = t.Shape_Line{Length: zero} }),
		base(func(a *t.All) { a.Shape = t.Shape_Line{Length: -zero} }),
		base(func(a *t.All) { a.Shape = nil }),
		base(func(a *t.All) { a.Two.First = nan }),
		base(func(a *t.All) { a.List = nil }),
		base(func(a *t.All) { a.List = []t.Inner{} }),
		base(func(a *t.All) { a.List = []t.Inner{{N: 1}} }),
		base(func(a *t.All) { a.Maybe = &inner }),
		base(func(a *t.All) { a.Nd = &nan }),
		base(func(a *t.All) { a.Nd = &zero }),
	}
}

func agree() string {
	xs, ys := values(), values()
	agreed, equal := 0, 0
	for _, x := range xs {
		for _, y := range ys {
			want := rt.Equal(x, y)
			if t.Same(x, y) == want && t.Differ(x, y) != want && t.SameShape(x.Shape, y.Shape) == rt.Equal(x.Shape, y.Shape) {
				agreed++
			}
			if want {
				equal++
			}
		}
	}
	return fmt.Sprintf("%d of %d agree, %d equal", agreed, len(xs)*len(ys), equal)
}
`
	expectWith(t, more, "", [][2]string{
		{"agree()", "400 of 400 agree, 22 equal"},
		{"t.Spot{X: 1}.Equal(t.Spot{X: 1})", "true"},
		{"t.Origin(t.Spot{})", "true"},
		{"t.SameWeird(t.Weird{Equal: 1}, t.Weird{Equal: 1})", "true"},
		{"t.SameS(t.S_V{N: 1}, t.S_V{N: 1})", "true"},
		{"t.SameG(t.G_W[int]{X: 1}, t.G_W[int]{X: 2})", "false"},
	}, `package t

enum class Kind { a, b }

sealed interface Shape {
    data object Dot : Shape
    data class Line(val length: Double) : Shape
}

data class Inner(val n: Int, val s: String?)
data class Two<T>(val first: T, val second: T)

data class All(
    val i: Int, val s: String, val k: Kind, val d: Double, val dot: Shape.Dot, val inner: Inner,
    val shape: Shape, val two: Two<Double>, val list: List<Inner>, val maybe: Inner?, val nd: Double?,
)

fun same(a: All, b: All): Boolean = a == b
fun differ(a: All, b: All): Boolean = a != b
fun sameShape(a: Shape, b: Shape): Boolean = a == b

data class Spot(val x: Int)

fun origin(s: Spot): Boolean = when (s) {
    Spot(0) -> true
    else -> false
}

data class Weird(val equal: Int)

fun sameWeird(a: Weird, b: Weird): Boolean = a == b

sealed interface S<out T> {
    data class V(val n: Int) : S<Int>
}

fun sameS(a: S<Int>, b: S<Int>): Boolean = a == b

sealed interface G {
    data class W<T>(val x: T) : G
}

fun sameG(a: G, b: G): Boolean = a == b
`)
	// A package whose == is all its own uses rt only to record it.
	expect(t, [][2]string{{"t.Same(t.P{X: 1}, t.P{X: 1})", "true"}}, `package t

data class P(val x: Int)

fun same(a: P, b: P): Boolean = a == b
`)
}

// A T? of a data class or a sealed interface is compared by a nil test
// and the type's own ==, and so are the elements of contains, distinct,
// a set and a map's keys: the answers are rt.Equal's on every pair, a
// null on either side or both, a NaN and a -0.0 among them, and no
// rt.Equal is left in the package's Go.
func TestNullableEquality(t *testing.T) {
	t.Parallel()
	const src = `package t

sealed interface Sh {
    data object Dot : Sh
    data class Line(val n: Double) : Sh
}

data class P(val x: Int, val d: Double, val sh: Sh?)

fun same(a: P?, b: P?): Boolean = a == b
fun differ(a: P?, b: P?): Boolean = a != b
fun sameLeft(a: P?, b: P): Boolean = a == b
fun sameRight(a: P, b: P?): Boolean = b == a
fun sameSh(a: Sh?, b: Sh?): Boolean = a == b
fun has(xs: List<P>, x: P): Boolean = xs.contains(x)
fun hasIn(xs: List<P>, x: P): Boolean = x in xs.toSet()
fun kinds(xs: List<P>): Int = xs.distinct().size + 10 * xs.groupBy { it }.size
`
	_, files, errs := emit(t, t.TempDir(), src)
	if errs != nil {
		t.Fatal(errs)
	}
	all := ""
	for name, b := range files {
		if strings.Contains(string(b), "rt.Equal(") {
			t.Errorf("%s compares by rt.Equal:\n%s", name, b)
		}
		all += string(b)
	}
	// The prelude compares a P's and a Sh's elements by these.
	for _, own := range []string{"rt.Own(P.Equal)", "rt.Own(Sh_equal)"} {
		if !strings.Contains(all, own) {
			t.Errorf("no file records %s", own)
		}
	}
	const more = `
func values() []*t.P {
	zero := 0.0
	nan := zero / zero
	p := func(x int32, d float64, sh t.Sh) *t.P { return &t.P{X: x, D: d, Sh: rt.Ptr(sh)} }
	return []*t.P{nil, p(1, 1, t.Sh_Dot{}), p(2, 1, t.Sh_Dot{}), p(1, nan, t.Sh_Dot{}), p(1, zero, t.Sh_Dot{}), p(1, -zero, t.Sh_Dot{}),
		p(1, 1, t.Sh_Line{N: nan}), p(1, 1, t.Sh_Line{N: -zero}), {X: 1, D: 1}}
}

func agree() string {
	xs, ys := values(), values()
	agreed, equal, n := 0, 0, 0
	for _, x := range xs {
		for _, y := range ys {
			want := rt.Equal(x, y)
			n++
			ok := t.Same(x, y) == want && t.Differ(x, y) != want
			if y != nil {
				ok = ok && t.SameLeft(x, *y) == want && t.SameRight(*y, x) == want
			}
			if x != nil && y != nil {
				ok = ok && t.SameSh(x.Sh, y.Sh) == rt.Equal(x.Sh, y.Sh)
				ok = ok && t.Has([]t.P{*x}, *y) == want && t.HasIn([]t.P{*x}, *y) == want
				ok = ok && t.Kinds([]t.P{*x, *y}) == map[bool]int32{true: 11, false: 22}[want]
			}
			if ok {
				agreed++
			}
			if want {
				equal++
			}
		}
	}
	return fmt.Sprintf("%d of %d agree, %d equal", agreed, n, equal)
}
`
	expectWith(t, more, "", [][2]string{{"agree()", "81 of 81 agree, 9 equal"}}, src)
}

// A data class whose own method equal is Go's Equal has no == of the
// emitter's, and its elements compare by value: the prelude reads only
// the == the emitter recorded, never a method that has its name.
func TestUserEqual(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{{"t.Answers()", "false 2 false"}}, `package t

interface Eq<T> {
    fun equal(other: T): Boolean
}

data class P(val x: Int, val y: Int) : Eq<P> {
    override fun equal(other: P): Boolean = x == other.x
}

fun answers(): String =
    "${listOf(P(1, 1)).contains(P(1, 2))} ${listOf(P(1, 1), P(1, 2)).distinct().size} ${setOf(P(1, 1)).contains(P(1, 2))}"
`)
}

// A function behind a type parameter, which check cannot see, is not
// compared (spec.md 3): == panics once it reaches the function, and
// answers false where an earlier part differs.
func TestFunctionEquality(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{"t.Same()", "panics: a function cannot be compared"},
		{"t.Holds()", "panics: a function cannot be compared"},
		{"t.Differ()", "false"},
		{"t.Plain()", "true"},
	}, `package t

data class Rule(val name: String, val test: (Int) -> Boolean)

fun <T> eq(a: T, b: T): Boolean = a == b

fun same(): Boolean {
    val r = Rule("pos", { n -> n > 0 })
    return eq(r, r)
}

fun holds(): Boolean {
    val r = Rule("pos", { n -> n > 0 })
    return setOf(r).contains(r)
}

fun differ(): Boolean {
    val test = { n: Int -> n > 0 }
    return eq(Rule("a", test), Rule("b", test))
}

fun plain(): Boolean = eq(listOf("a"), listOf("a"))
`)
}

// Half of a surrogate pair, which no String holds, panics where it
// becomes text behind a type parameter or an interface, which check
// cannot see (spec.md 3); a whole character there is Kotlin's text.
func TestCharTextHidden(t *testing.T) {
	t.Parallel()
	const half = "panics: half of a surrogate pair, U+D83D, cannot become text, since a String never holds one: build the text from the String the Char came from (spec.md section 3)"
	expect(t, [][2]string{
		{`t.Show("😀")`, half},
		{`t.Shown("😀")`, half},
		{`t.Show("é")`, "é"},
		{`t.Shown("é")`, "<E(c=é)>"},
	}, `package t

interface I

data class E(val c: Char) : I

fun <T> text(x: T): String = "$x"

fun said(i: I): String = "<$i>"

fun show(s: String): String = text(s.map { it }.first())

fun shown(s: String): String = said(E(s.map { it }.first()))
`)
}

// A panic's trace names the Kogo file and line (principle 5): the
// line of a statement, the line of a call that is further down than
// the statement begins, and that of a parameter of SQL that runs on
// to further lines, whose Go comes after the newlines of the
// statement's raw string. x ?: error is one call in any position,
// traced to error's line, and a panic in x to its own.
func TestLine(t *testing.T) {
	t.Parallel()
	out := build(t, func(root string) map[string][]byte {
		_, files, errs := emit(t, root, "package t\n\nfun explode(p: String?): String =\n    \"x\" +\n        (p ?: error(\"no p\"))\n\nfun divide(a: Int, b: Int): Int {\n    val q = a / b\n    return q\n}\n"+
			"\nfun remove(tx: Tx, a: Int, b: Int): Int =\n    tx.execute(sql\"\"\"delete from person where ${a / b} > 0\n        and false\"\"\")\n"+
			"\nsealed interface S {\n    data class A(val n: Int) : S\n}\n\nfun found(a: S.A?, b: Int): S {\n    a ?: error(\"no a\")\n    return known(a, a.n / b)\n        ?: error(\"no row\")\n}\n\nfun known(a: S.A, n: Int): S.A? = a.takeIf { n > 0 }\n")
		if errs != nil {
			t.Fatalf("%v", errs)
		}
		if text := string(files["internal/t/kogo.go"]); strings.Count(text, ".RequireNotNull[") != 3 || strings.Contains(text, "unreachable") {
			t.Errorf("x ?: error(...) is not one call in:\n%s", text)
		}
		files["main.go"] = []byte(`package main
import (
"os"
"runtime/debug"
"github.com/Cloud-Limo/kogo/prelude/kogo"
"ROOT/internal/t"
)
func trace(f func()) {
defer func() { recover(); os.Stdout.Write(debug.Stack()) }()
f()
}
func main() {
trace(func() { t.Explode(nil) })
trace(func() { t.Divide(1, 0) })
trace(func() { t.Remove(kogo.Tx{}, 1, 0) })
trace(func() { t.Found(nil, 1) })
trace(func() { t.Found(&t.S_A{N: 1}, 0) })
trace(func() { t.Found(&t.S_A{N: 1}, 2) })
}
`)
		return files
	})
	// The Go is in <out>/t/, two directories below t1.kg, which it
	// names by a relative path that Go resolves from there.
	src := regexp.QuoteMeta(must(filepath.Abs("t1.kg")))
	for _, line := range []string{"5", "8", "13", "21", "22", "23"} {
		if !regexp.MustCompile(src + `:` + line + `\D`).MatchString(out) {
			t.Errorf("no trace names t1.kg:%s:\n%s", line, out)
		}
	}
}

// A Go function ends in panic("unreachable") only where Go cannot see
// that no path reaches its end: after a call that never returns, and
// not after an if, a when or a ?: whose every branch returns.
func TestUnreachable(t *testing.T) {
	t.Parallel()
	const src = `package t

enum class E { A, B }

fun never(n: Int): Int {
    if (n > 0) return n
    error("not positive")
}

fun sign(n: Int): Int = if (n > 0) 1 else if (n < 0) -1 else 0

fun named(e: E): String = when (e) {
    E.A -> "a"
    E.B -> "b"
}

fun or(s: String?): String = s ?: "none"
`
	_, files, errs := emit(t, "x", src)
	if text := string(files["internal/t/kogo.go"]); errs != nil || strings.Count(text, `panic("unreachable")`) != 1 {
		t.Errorf("not one panic(\"unreachable\"), after error(...), in:\n%s\n%v", text, errs)
	}
	expect(t, [][2]string{
		{"t.Never(2)", "2"},
		{"t.Never(0)", "panics: not positive"},
		{"t.Sign(-5)", "-1"},
		{"t.Named(t.E_B)", "b"},
		{"t.Or(nil)", "none"},
	}, src)
}

// A local is read once by _ = name only where the Go reads it
// nowhere else, which Go would refuse: a val, a var only stored to,
// a parameter's default and a local fun, unread; and not one read in
// a closure, in a call or in its own next value.
func TestUnread(t *testing.T) {
	t.Parallel()
	const src = `package t

fun unread(n: Int, m: Int = 2): Int {
    val a = n + 1
    var b = n
    b = 3
    fun c(): Int = n
    val (_, d) = n to n
    return n
}

fun read(n: Int, m: Int = 2): Int {
    val a = n + 1
    var b = a
    b = b + m
    fun c(): Int = b
    val f = { c() }
    return f()
}
`
	_, files, errs := emit(t, "x", src)
	text := string(files["internal/t/kogo.go"])
	var held []string
	for _, m := range regexp.MustCompile(`(?m)\t_ = (\w+)$`).FindAllStringSubmatch(text, -1) {
		held = append(held, m[1])
	}
	if want := []string{"m_", "a_", "b_", "c_", "__", "d_"}; errs != nil || !slices.Equal(held, want) {
		t.Errorf("_ = for %v, want %v, in:\n%s\n%v", held, want, text, errs)
	}
	expect(t, [][2]string{{"t.Unread(1, nil)", "1"}, {"t.Read(1, nil)", "4"}}, src)
}

// A string template of one part is that part, of two or more their
// sum in parentheses.
func TestTemplateParts(t *testing.T) {
	t.Parallel()
	const src = "package t\n\nfun a(): String = \"x\"\n\nfun b(n: Int): String = \"$n\"\n\nfun c(n: Int): String = \"n=$n\"\n"
	_, files, errs := emit(t, "x", src)
	text := string(files["internal/t/kogo.go"])
	for _, want := range []string{`\treturn "x"\n`, `\treturn \w+\.ToString\(n_\)\n`, `\treturn \("n=" \+ \w+\.ToString\(n_\)\)\n`} {
		if errs != nil || !regexp.MustCompile(want).MatchString(text) {
			t.Errorf("no %s in:\n%s\n%v", want, text, errs)
		}
	}
	expect(t, [][2]string{{"t.A()", "x"}, {"t.B(1)", "1"}, {"t.C(2)", "n=2"}}, src)
}

// A when is one Go switch, its subject declared in the switch's own
// statement, or only read where no branch reads it, and the default
// that a when covering every case panics in at its cases' depth.
func TestWhenSwitch(t *testing.T) {
	t.Parallel()
	const src = `package t

enum class E { A, B }

fun named(e: E): String = when (e) {
    E.A -> "a"
    E.B -> "b"
}

fun only(n: Int): Int = when (n) {
    else -> 1
}

fun sign(n: Int): String = when {
    n > 0 -> "pos"
    else -> "not"
}
`
	_, files, errs := emit(t, "x", src)
	text := regexp.MustCompile(`(?m)^/\*line [^*]*\*/ *`).ReplaceAllString(string(files["internal/t/kogo.go"]), "")
	for _, want := range []string{`\n\tswitch t1 := e_; \{\n\tcase `, `\n\tdefault:\n\t\tpanic\(`, `\n\tswitch _ = n_; \{\n\tdefault:\n`, `\n\tswitch \{\n\tcase `} {
		if errs != nil || !regexp.MustCompile(want).MatchString(text) {
			t.Errorf("no %s in:\n%s\n%v", want, text, errs)
		}
	}
	expect(t, [][2]string{{"t.Named(t.E_B)", "b"}, {"t.Only(5)", "1"}, {"t.Sign(0)", "not"}}, src)
}

// An extension fun with no parameters takes its receiver alone.
func TestLoneReceiver(t *testing.T) {
	t.Parallel()
	_, files, errs := emit(t, "x", "package t\n\nfun String.twice(): String = this + this\n\nfun String.with(n: String): String = this + n\n")
	if text := string(files["internal/t/kogo.go"]); errs != nil || !strings.Contains(text, "func String_Twice(this_ string) string {") || !strings.Contains(text, "func String_With(this_ string, n_ string) string {") {
		t.Errorf("no receiver alone in:\n%s\n%v", text, errs)
	}
}

// A test that a T? is not null is Go's !=, never the negation of ==;
// a bare T, which may stand for a nullable type, is still asked by rt.
func TestNotNil(t *testing.T) {
	t.Parallel()
	const src = `package t

fun set(x: Long?): Boolean = x != null
fun or(x: Long?): Long = x ?: 0
fun safe(x: String?): Int? = x?.length
fun <T> given(v: T): Boolean = v != null
fun some(): Long? = 4L
fun all(): String = "${set(null)} ${set(1L)} ${or(null)} ${or(2L)} ${safe(null)} ${safe("abc")} ${given(some())} ${given<Long?>(null)}"
`
	_, files, errs := emit(t, "x", src)
	text := string(files["internal/t/kogo.go"])
	for _, want := range []string{`return \(x_ != nil\)`, `; t1 != nil \{`, `return \(!rt\.Equal\(v_, `} {
		if errs != nil || !regexp.MustCompile(want).MatchString(text) {
			t.Errorf("no %s in:\n%s\n%v", want, text, errs)
		}
	}
	if strings.Contains(text, "== nil)") {
		t.Errorf("a null test negated in:\n%s", text)
	}
	expect(t, [][2]string{{"t.All()", "false true 0 2 null 3 true false"}}, src)
}

// Two plain values are unequal by Go's !=, never the negation of ==;
// a Double NaN is unequal to itself under both, as in Kotlin. Other
// values are still asked by rt and negated.
func TestNotEqual(t *testing.T) {
	t.Parallel()
	const src = `package t

enum class E { A, B }

fun ints(a: Int, b: Int): Boolean = a != b
fun kinds(a: E, b: E): Boolean = a != b
fun nan(): Boolean {
    val x = 0.0 / 0.0
    return x != x
}
fun texts(a: String?, b: String): Boolean = a != b
fun all(): String = "${ints(1, 1)} ${ints(1, 2)} ${kinds(E.A, E.A)} ${kinds(E.A, E.B)} ${nan()} ${texts("a", "a")} ${texts(null, "a")}"
`
	_, files, errs := emit(t, "x", src)
	text := string(files["internal/t/kogo.go"])
	for _, want := range []string{`return \(a_ != b_\)\n`, `return \(x_ != x_\)`, `return \(!rt\.Equal\(a_, `} {
		if errs != nil || !regexp.MustCompile(want).MatchString(text) {
			t.Errorf("no %s in:\n%s\n%v", want, text, errs)
		}
	}
	if strings.Contains(text, "(!(") {
		t.Errorf("a plain == negated in:\n%s", text)
	}
	expect(t, [][2]string{{"t.All()", "false true false true true false true"}}, src)
}

// x ?: y inside a larger expression is one call of rt.Or, or of
// rt.OrNull where y may be null, and keeps Kotlin's order: the
// operands before it, then x, then y only when x is null, then the
// operands after it; a var read in x after a call that changes it.
func TestOrCall(t *testing.T) {
	t.Parallel()
	const src = `package t

fun order(): String {
    var log = ""
    val note = { s: String -> log += s; s }
    val maybe = { s: String?, tag: String -> log += tag; s }
    val r = note("a") + (maybe(null, "b") ?: note("c")) + (maybe("d", "e") ?: note("f")) + note("g")
    val n = "${maybe(null, "h") ?: maybe(null, "i")}" + "${maybe("j", "k") ?: maybe(null, "l")}"
    return "$log $r $n"
}

fun after(): String {
    var p: String? = null
    val set = { p = "x"; "s" }
    return set() + (p ?: "none")
}

data class Dog(val name: String) : Animal
sealed interface Animal

fun wider(d: Dog?, a: Animal): String = "${d ?: a}"
`
	_, files, errs := emit(t, "x", src)
	text := regexp.MustCompile(`/\*line [^*]*\*/ *`).ReplaceAllString(string(files["internal/t/kogo.go"]), "")
	for _, want := range []string{`, rt\.Or\[string\]\(maybe_\(\(\*string\)\(nil\), "b"\), func\(\) string \{ return note_\("c"\) \}\)\)`,
		`rt\.OrNull\[string\]\(`, `rt\.Or\[string\]\(rt\.Val\(p_\), func\(\) string \{ return "none" \}\)`, `rt\.Or\[Animal\]\(rt\.Widen\(d_, `} {
		if errs != nil || !regexp.MustCompile(want).MatchString(text) {
			t.Errorf("no %s in:\n%s\n%v", want, text, errs)
		}
	}
	if strings.Contains(text, "}()") {
		t.Errorf("a function called on the spot in:\n%s", text)
	}
	expect(t, [][2]string{
		{"t.Order()", "abceghik acdg nullj"},
		{"t.After()", "sx"},
		{"t.Wider(nil, t.Dog{Name: \"a\"})", "Dog(name=a)"},
		{"t.Wider(rt.Ptr(t.Dog{Name: \"d\"}), t.Dog{Name: \"a\"})", "Dog(name=d)"},
	}, src)
}

// x?.member inside a larger expression is one call of rt.Safe and
// keeps Kotlin's order: the operands before it, then x, then the
// member's arguments only when x is not null, then the operands after
// it; a var read in x after a call that changes it.
func TestSafeCall(t *testing.T) {
	t.Parallel()
	const src = `package t

data class Rider(val phone: String?)

fun phoneLength(r: Rider?): Int = (r?.phone?.length ?: 0) + 1

fun order(): String {
    var log = ""
    val note = { s: String -> log += s; s }
    val maybe = { s: String?, tag: String -> log += tag; s }
    val r = note("a") + "${maybe(null, "b")?.plus(note("c"))}" + "${maybe("d", "e")?.plus(note("f"))}" + note("g")
    return "$log $r"
}

fun after(): String {
    var p: String? = null
    val set = { p = "x"; "s" }
    return set() + "${p?.length}"
}
`
	_, files, errs := emit(t, "x", src)
	text := regexp.MustCompile(`/\*line [^*]*\*/ *`).ReplaceAllString(string(files["internal/t/kogo.go"]), "")
	for _, want := range []string{`return \(rt\.Or\[int32\]\(rt\.Safe\[string, int32\]\(rt\.Safe\[Rider, string\]\(r_, func\(t\d+ Rider\) \*string \{ return t\d+\.Phone \}\), func\(t\d+ string\) \*int32 \{ return rt\.Ptr\[int32\]\(kogo\.String_Length\(t\d+\)\) \}\), `,
		`rt\.Safe\[string, int32\]\(rt\.Val\(p_\), func\(`} {
		if errs != nil || !regexp.MustCompile(want).MatchString(text) {
			t.Errorf("no %s in:\n%s\n%v", want, text, errs)
		}
	}
	if strings.Contains(text, "}()") {
		t.Errorf("a function called on the spot in:\n%s", text)
	}
	expect(t, [][2]string{
		{"t.PhoneLength(nil)", "1"},
		{"t.PhoneLength(rt.Ptr(t.Rider{}))", "1"},
		{`t.PhoneLength(rt.Ptr(t.Rider{Phone: rt.Ptr("123")}))`, "4"},
		{"t.Order()", "abefg anulldfg"},
		{"t.After()", "s1"},
	}, src)
}

// A val whose value is an expression is one line, var x T = v, never
// x := v, which would give x v's type; so are a destructuring's parts
// and a for's variable. A val that is an if, a when, a ?: or a ?. is
// declared, then stored by each branch.
func TestValLine(t *testing.T) {
	t.Parallel()
	const src = `package t

sealed interface S
data class A(val n: Int) : S

fun f(n: Int, s: String?): String {
    val m = n * 2
    val unread = m + 1
    val wide: S = A(m)
    val big = if (m > 4) "big" else "small"
    val len = s?.length
    val (k) = A(n)
    var sum = 0
    for (i in 1..k) {
        sum += i
    }
    return "$m $big $len $sum ${wide is A}"
}

fun back(n: Int): Int {
    val z: Int = return n
    return z
}
`
	_, files, errs := emit(t, "x", src)
	text := regexp.MustCompile(`(?m)^/\*line [^*]*\*/ *`).ReplaceAllString(string(files["internal/t/kogo.go"]), "")
	for _, want := range []string{`\tvar m_ int32 = \(n_ \* int32\(2\)\)\n`, `\tvar unread_ int32 = \(m_ \+ int32\(1\)\)\n\t_ = unread_\n`,
		`\tvar wide_ S = A\{`, `\tvar big_ string\n\tif `, `\tvar len_ \*int32\n\tif t\d+ := s_; t\d+ != nil \{`,
		`\tvar (t\d+) A = A\{.*\n\tvar k_ int32 = t\d+\.N\n`, `\n\t\tvar i_ int32 = t\d+\n`} {
		if errs != nil || !regexp.MustCompile(want).MatchString(text) {
			t.Errorf("no %s in:\n%s\n%v", want, text, errs)
		}
	}
	if regexp.MustCompile(`_ :=`).MatchString(text) {
		t.Errorf("a local declared by := in:\n%s", text)
	}
	expect(t, [][2]string{{`t.F(3, rt.Ptr("ab"))`, "6 big 2 6 true"}, {"t.F(1, nil)", "2 small null 1 true"}, {"t.Back(5)", "5"}}, src)
}

// A Go package is called by the last element of its path, or its last
// two where another shares it or it is reserved.
func TestAliases(t *testing.T) {
	t.Parallel()
	got := aliases([]string{rtPath, preludePath + "kogo", preludePath + "kogo/time", "x/a/time", "x/a/go", "x/b/string", "x/c/t1", "x/d/scan", "x/Big-Name", "x/a_b/c", "x/a/b_c", "x/e/f", "x/g/a0"})
	want := map[string]string{rtPath: "rt", preludePath + "kogo": "kogo", preludePath + "kogo/time": "kogo_time", "x/a/time": "a_time", "x/a/go": "a_go",
		"x/b/string": "b_string", "x/c/t1": "c_t1", "x/d/scan": "d_scan", "x/Big-Name": "big_name", "x/a_b/c": "c", "x/a/b_c": "b_c",
		"x/e/f": "e_f", "x/g/a0": "g_a0"}
	if !maps.Equal(got, want) {
		t.Errorf("aliases\n got %v\nwant %v", got, want)
	}
	if got := aliases([]string{"a_b/c", "a/b_c"}); len(got) != 2 || got["a_b/c"] == got["a/b_c"] {
		t.Errorf("two paths spelled alike share an alias: %v", got)
	}
}

// The emitted Go names its source by a path relative to itself, and
// starts each line's code at one column, after the line's directive,
// indented a tab for each block or closure it is in. A closure whose
// body is one return sits on its line, the body traced to its own,
// but for a lambda that takes a parameter, it included.
func TestLayout(t *testing.T) {
	t.Parallel()
	_, files, errs := emit(t, "x", "package t\n\n\n\n\n\n\nfun f(n: Int): Int {\n    val g = { x: Int ->\n        val y = x + n\n        y\n    }\n"+
		"    val h = { x: Int ->\n        x * n\n    }\n    val k = {\n        n * 2\n    }\n"+
		"    val m = n.let {\n        it * 2\n    }\n    return g(2) + h(3) + k() + m\n}\n")
	if errs != nil {
		t.Fatalf("%v", errs)
	}
	text := string(files["internal/t/kogo.go"])
	if cwd := must(os.Getwd()); strings.Contains(text, cwd) {
		t.Errorf("an absolute path, %s, in:\n%s", cwd, text)
	}
	column, inner := 0, ""
	for _, line := range strings.Split(text, "\n") {
		dir := regexp.MustCompile(`^/\*line \.\./\.\./\.\./t1\.kg:\d+\*/ +`).FindString(line)
		if dir == "" {
			continue
		}
		if column == 0 {
			column = len(dir)
		}
		if len(dir) != column {
			t.Errorf("code at column %d, not %d: %q", len(dir), column, line)
		}
		if strings.Contains(line, "x_ + n_") {
			inner = line[len(dir):]
		}
	}
	if column == 0 || !strings.HasPrefix(inner, "\t\tvar y_ int32 = ") {
		t.Errorf("no line in a closure in a fun two tabs in:\n%s", text)
	}
	if !strings.Contains(text, "\tvar h_ func(int32) int32 = func(x_2_ int32) int32 {\n/*line ../../../t1.kg:14*/ \t\treturn (x_2_ * n_)\n") {
		t.Errorf("no lambda with a parameter on lines of its own in:\n%s", text)
	}
	if !strings.Contains(text, "\tvar k_ func() int32 = func() int32 { /*line ../../../t1.kg:17*/return (n_ * int32(2)) /*line ../../../t1.kg:16*/}\n") {
		t.Errorf("no lambda of one return and no parameter on one line in:\n%s", text)
	}
	if !strings.Contains(text, "func(it_ int32) int32 {\n/*line ../../../t1.kg:20*/ \t\treturn (it_ * int32(2))\n") {
		t.Errorf("no lambda with it on lines of its own in:\n%s", text)
	}
}

// A lexer reads its source by UTF-16 unit: text[i], indexOf and
// startsWith from an offset, isDigit and code, with Kotlin's answers,
// a letter by kogo.text's unicodeLetter, and turns an escape's code
// point into text with fromCodePoint.
func TestTextByChar(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.NameEnd("ab1 c", 0)`, "3"},
		{`t.NameEnd("1ab", 0)`, "0"},
		{`t.NameEnd("x é٣_😀", 0)`, "1"},
		{`t.NameEnd("x é٣_😀", 2)`, "5"},
		{`t.NameEnd("ꟋA", 0)`, "2"},
		{`t.CommentEnd("a // b\nc", 2)`, "6"},
		{`t.CommentEnd("a // b", 2)`, "6"},
		{`t.CommentEnd("a /* b */ c", 2)`, "9"},
		{`t.CommentEnd("a b", 2)`, "2"},
		{`t.Codes("a😀\n")`, "[97, 55357, 56832, 10]"},
		{`t.Escape(0x1F600)`, "😀 2"},
		{`t.Escape(0xD83D)`, "null"},
		{`t.Escape(0x41)`, "A 1"},
		{`t.Escape(0x110000)`, "null"},
		{`t.Escape(-1)`, "null"},
	}, `package t

import kogo.text.fromCodePoint
import kogo.text.unicodeLetter

fun nameEnd(text: String, start: Int): Int {
    var off = start
    while (off < text.length && (unicodeLetter(text[off].code) || text[off] == '_' || off > start && text[off].isDigit())) {
        off += 1
    }
    return off
}

// The offset after a comment at start, or start where there is none.
fun commentEnd(text: String, start: Int): Int =
    if (text.startsWith("//", start)) {
        val i = text.indexOf('\n', start)
        if (i >= 0) i else text.length
    } else if (text.startsWith("/*", start)) {
        text.indexOf("*/", start) + 2
    } else {
        start
    }

fun codes(text: String): List<Int> = text.map { it.code }

fun escape(code: Int): String? = fromCodePoint(code)?.let { "$it ${it.length}" }
`)
}

// A Utf8 is read by byte offset (prelude/text.kg): a byte as an Int,
// a code point and its size, a search, a prefix and a slice, each at
// an offset in bytes; == and text are its String's.
func TestUtf8(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Bytes("aé/")`, "4 [97, 195, 169, 47] 1"},
		{`t.Chars("aé😀z")`, "[97/1, 233/2, 128512/4, 122/1]"},
		{`t.CommentEnd("a // é\nc", 2)`, "7"},
		{`t.CommentEnd("a // b", 2)`, "6"},
		{`t.CommentEnd("a /* é */ c", 2)`, "10"},
		{`t.CommentEnd("a b", 2)`, "2"},
		{`t.Same("aé", "aé")`, "true aé aé"},
		{`t.Same("aé", "ae")`, "false aé ae"},
		{`t.Slice("aéz", 1, 3)`, "é"},
		{`t.Slice("aéz", 4, 4)`, ""},
		{`t.Slice("aéz", 2, 3)`, "panics: slice: offset 2 is inside a character"},
		{`t.Slice("aéz", 0, 5)`, "panics: Range [0, 5) out of bounds for length 4"},
		{`t.Byte("aé", 3)`, "panics: Index 3 out of bounds for length 3"},
		{`t.Byte("aé", -1)`, "panics: Index -1 out of bounds for length 3"},
		{`t.CodePoint("aé", 2)`, "panics: codePointAt: offset 2 is inside a character"},
		{`t.Slice("aéz", 0, 2)`, "panics: slice: offset 2 is inside a character"},
		{`t.Step("aé", 2)`, "panics: codePointSize: offset 2 is inside a character"},
		{`t.CodePoint("aé", 3)`, "panics: Index 3 out of bounds for length 3"},
		{`t.From("ab", 3)`, "panics: Index 3 out of bounds for length 2"},
		{`t.From("ab", 2)`, "true -1"},
		{`t.Count("aé😀z", 0, 8)`, "4"},
		{`t.Count("aé😀z", 3, 7)`, "1"},
		{`t.Count("aé😀z", 8, 8)`, "0"},
		{`t.Count("aé😀z", 0, 5)`, "panics: codePointCount: offset 5 is inside a character"},
		{`t.Count("aé😀z", 2, 3)`, "panics: codePointCount: offset 2 is inside a character"},
		{`t.Count("aé", 0, 4)`, "panics: Range [0, 4) out of bounds for length 3"},
	}, `package t

import kogo.text.Utf8
import kogo.text.utf8

fun bytes(text: String): String {
    val src = utf8(text)
    var all = listOf<Int>()
    for (off in 0 until src.size) {
        all = all + src[off]
    }
    return "${src.size} $all ${all.count { it == '/'.code }}"
}

fun chars(text: String): List<String> {
    val src = utf8(text)
    var off = 0
    var out = listOf<String>()
    while (off < src.size) {
        out = out + "${src.codePointAt(off)}/${src.codePointSize(off)}"
        off += src.codePointSize(off)
    }
    return out
}

// The offset after a comment at start, or start where there is none.
fun commentEnd(text: String, start: Int): Int {
    val src = utf8(text)
    return if (src.startsWith("//", start)) {
        val i = src.indexOf("\n", start)
        if (i >= 0) i else src.size
    } else if (src.startsWith("/*", start)) {
        src.indexOf("*/", start) + 2
    } else {
        start
    }
}

fun same(a: String, b: String): String {
    val x: Utf8 = utf8(a)
    return "${x == utf8(b)} $x ${utf8(b).toString()}"
}

fun slice(text: String, start: Int, end: Int): String = utf8(text).slice(start, end)

fun byte(text: String, off: Int): Int = utf8(text)[off]

fun codePoint(text: String, off: Int): Int = utf8(text).codePointAt(off)

fun step(text: String, off: Int): Int = utf8(text).codePointSize(off)

fun count(text: String, start: Int, end: Int): Int = utf8(text).codePointCount(start, end)

fun from(text: String, off: Int): String = "${utf8(text).startsWith("", off)} ${utf8(text).indexOf("b", off)}"
`)
}

// A failure (spec.md 9) is recovered by its own raise scope: raised in
// a lambda, through the prelude's Go that calls the lambda, and not by
// a scope inside it. That a failure passes a scope it is raised inside
// but not on, which no program can write, is prelude/kogo's test.
func TestFailures(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Total("12")`, "Either.Right(3)"},
		{`t.Total("1x2")`, "Either.Left(no digit)"},
		{"t.Nested(1)", "Either.Left(outer)"},
		{"t.Nested(2)", "Either.Right(2 Either.Left(inner))"},
		{"t.Nested(3)", "Either.Right(3 Either.Right(3))"},
		{"t.Lifted(4)", "Either.Right(4)"},
		{`t.Found(rt.Ptr("abc"))`, "Either.Right(3)"},
		{"t.Found(nil)", "Either.Left(none)"},
		{"t.Wider(0)", "Either.Left(A(n=0))"},
		{"t.Wider(1)", "Either.Right(2)"},
	}, `package t

fun digit(c: Char): Either<String, Int> = either {
    ensure(c != 'x') { "no digit" }
    c.digitToInt()
}

fun total(s: String): Either<String, Int> = either { s.map { digit(it).bind() }.sumOf { it } }

fun nested(n: Int): Either<String, String> = either {
    val passed = n.let { if (it == 1) raise("outer") else it }
    val own = either<String, Int> { if (n == 2) raise("inner") else n }
    "$passed $own"
}

fun found(p: String?): Either<String, Int> = either {
    val q = p.let { ensureNotNull(it) { "none" } }
    q.length
}

sealed interface S {
    data class A(val n: Int) : S
}

fun a(n: Int): Either<S.A, Int> = if (n > 0) n.right() else S.A(n).left()

fun wider(n: Int): Either<S, Int> = either { a(n).bind() + 1 }

// An Either<Nothing, Int>, bound in a scope of String.
fun lifted(n: Int): Either<String, Int> = either { n.right().bind() }
`)
}

// x ?: raise(r) is one call as a val, a whole body, an argument and a
// statement. r is read only when x is null, and is the scope's E, which
// may be wider. A raise inside an if keeps the general ?:.
func TestOrRaise(t *testing.T) {
	t.Parallel()
	const src = `package t

sealed interface S {
    data class A(val n: Int) : S
}

fun local(p: Int?, n: Int): Either<S, Int> = either {
    val q = p ?: raise(S.A(10 / n))
    q + 1
}

fun body(p: String?): Either<String?, String> = either { p ?: raise("none") }

fun argument(p: Int?): Either<String, String> = either {
    p ?: raise("none")
    label(1, listOf<Int?>(p).first() ?: raise("never"))
}

fun label(a: Int, b: Int): String = "$a $b"

fun block(p: Int?): Either<String, Int> = either {
    p ?: if (p == null) {
        raise("no")
    } else {
        0
    }
}
`
	_, files, errs := emit(t, "x", src)
	if text := string(files["internal/t/kogo.go"]); errs != nil || strings.Count(text, ".Raise_EnsureNotNull[") != 4 || strings.Count(text, ".Raise_Raise[") != 1 {
		t.Errorf("x ?: raise(...) is not one call in:\n%s\n%v", text, errs)
	}
	expect(t, [][2]string{
		{"t.Local(rt.Ptr(int32(1)), 0)", "Either.Right(2)"},
		{"t.Local(nil, 5)", "Either.Left(A(n=2))"},
		{`t.Body(rt.Ptr("a"))`, "Either.Right(a)"},
		{"t.Body(nil)", "Either.Left(none)"},
		{"t.Argument(rt.Ptr(int32(2)))", "Either.Right(1 2)"},
		{"t.Argument(nil)", "Either.Left(none)"},
		{"t.Block(nil)", "Either.Left(no)"},
	}, src)
}

// A panic that is not a failure is a bug (spec.md 8): it passes every
// raise scope untouched, and its trace names the line it began at.
func TestBugInScope(t *testing.T) {
	t.Parallel()
	out := build(t, func(root string) map[string][]byte {
		_, files, errs := emit(t, root, "package t\n\nfun inner(n: Int): Either<String, Int> = either {\n    check(n > 0) { \"broken\" }\n    n\n}\n\nfun outer(): Either<String, Int> = either { inner(0).bind() }\n")
		if errs != nil {
			t.Fatalf("%v", errs)
		}
		files["main.go"] = []byte(`package main
import (
"fmt"
"runtime/debug"
"ROOT/internal/t"
)
func main() {
defer func() { fmt.Printf("recovered %q\n%s", recover(), debug.Stack()) }()
t.Outer()
}
`)
		return files
	})
	if !strings.HasPrefix(out, `recovered "broken"`) || !regexp.MustCompile(`/t1\.kg:4\D`).MatchString(out) {
		t.Errorf("the panic of check does not reach the driver as it was, from t1.kg:4:\n%s", out)
	}
}

// A set compares its keys as == does, and two sets regardless of
// order; xs + ys and x in set are their bindings' calls.
func TestCollections(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{"t.Counted(rt.Ptr[int64](9), []t.Line{{Kind: t.Kind_item, Cents: 5}, {Kind: t.Kind_voucher, Cents: 7}})", "[9, 5]"},
		{"t.Counted(nil, nil)", "[]"},
		{"t.Sets()", "[discount, voucher] true false true"},
		{"t.Capped(-5, 3) + t.Capped(10, 3) + t.Capped(10, 30)", "13"},
		{"t.Taken(5, 2)", "3"},
		{"t.Second([]int64{10, 20}, 15)", "35"},
		{"func() (s any) { defer func() { s = recover() }(); return t.Taken(1, 2) }()", "taking 2 leaves less than none of 1"},
	}, `package t

enum class Kind { item, discount, voucher }

data class Line(val kind: Kind, val cents: Long)

data class Tag(val name: String, val note: String?)

val off: Set<Kind> = setOf(Kind.discount, Kind.voucher, Kind.discount)

fun counted(base: Long?, lines: List<Line>): List<Long> =
    listOfNotNull(base) + lines.filter { !(it.kind in off) }.map { it.cents }

fun sets(): String {
    val note = "B".takeIf { true }
    return "$off ${off == setOf(Kind.voucher, Kind.discount)} ${off == setOf(Kind.voucher)} ${Tag("A", note) in setOf(Tag("A", "B"))}"
}

fun capped(net: Long, fee: Long): Long = fee.coerceAtMost(net.coerceAtLeast(0L))

fun second(nets: List<Long>, n: Int): Long = nets[1] + n.toLong()

fun taken(stock: Long, amount: Long): Long {
    require(amount <= stock) { "taking $amount leaves less than none of $stock" }
    return stock - amount
}
`)
}

// What the stage-1 ports call, through the Go each becomes.
func TestPortCalls(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Handle(" Blue Heron Draft ")`, "blue-heron"},
		{`t.Handle("!!")`, "untitled"},
		{`t.Tally([]string{"a", " ", "b"})`, "(2, a b)"},
		{`t.Words("a_b, 12,c")`, "a b|#12|c"},
	}, `package t

import kogo.text.Re2

fun handle(name: String): String =
    Re2("[^a-z0-9]+").replace(Re2("""\bdraft$""").replace(name.trim().lowercase(), ""), "-").trim('-').ifEmpty { "untitled" }

fun words(s: String): String =
    Re2(",\\s*").split(Re2("[0-9]+").replace(s.replace("_", " ")) { "#" + it.groupValues[0] }).joinToString("|")

fun tally(words: List<String>): Pair<Int, String> {
    var n = 0
    var out = ""
    words.filter { it.isNotBlank() }.forEach { w ->
        n += 1
        out = if (out.isNotEmpty()) "$out $w" else w
    }
    return n to out
}
`)
}

// A Triple is built, read, printed, compared, widened and taken apart
// as Kotlin's is.
func TestTriple(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Show(4)`, "(4, x, null) null 4xnull 4y3 (4, y, 3) true false"},
	}, `package t

fun three(n: Int, s: String): Triple<Int, String, Long?> = Triple(n, s, null)

fun show(n: Int): String {
    val t = three(n, "x")
    val (a, b, c) = t
    val wide: Triple<Int, String?, Long?> = Triple(n, "y", 3L)
    val parts = listOf(Triple(n, "y", 3L)).map { (p, q, r) -> "$p$q$r" }
    return "$t ${t.third} $a$b$c ${parts.first()} $wide ${wide == Triple(n, "y", 3L)} ${t == Triple(n, "x", 1L)}"
}
`)
}

// Any number of _ stand in one block, each a Go name of its own.
func TestUnderscores(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Show(4)`, "3 y5 ab"},
	}, `package t

data class P(val n: Int, val s: String)

fun show(n: Int): String {
    val (_, _, c) = Triple(n, "x", 3L)
    val parts = listOf(Triple(n, "y", 5L)).map { (_, _, r) -> "y$r" }
    val (_, a) = P(n, "a")
    val (_, b) = n to "b"
    return "$c ${parts.first()} $a$b"
}
`)
}

// Uuid.parseOrNull is the prelude's object fun: a good text gives its id,
// and a bad one null.
func TestUuidParseOrNull(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Id("01934f2a-bcde-7f01-89ab-CDEF01234567")`, "01934f2a-bcde-7f01-89ab-cdef01234567"},
		{`t.Id("01934f2a-bcde-7f01-89ab")`, "null"},
	}, `package t

fun id(text: String): Uuid? = Uuid.parseOrNull(text)
`)
}

// atStartOfDay gives a zoned time, as java.time's does, and toInstant
// its instant: here the end of a skipped midnight.
func TestAtStartOfDay(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Start(1541340000)`, "2018-11-04T01:00-02:00[America/Sao_Paulo] 2018-11-04T03:00:00Z"},
	}, `package t

import kogo.time.Instant
import kogo.time.ZoneId

fun start(second: Long): String {
    val zone = ZoneId.of("America/Sao_Paulo")
    val day = Instant.ofEpochSecond(second, 0L).atZone(zone).toLocalDate().atStartOfDay(zone)
    return "$day ${day.toInstant()}"
}
`)
}

// LocalTime's parts, the parses, minusYears, withDayOfMonth and the
// weekday adjusters give what java.time gives, each value and message
// Kotlin 2.4's (prelude/time.kg). 2026-12-13 is a Sunday.
func TestDateParts(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Of(9, 5)`, "09:05 9 5"},
		{`t.Of(23, 59)`, "23:59 23 59"},
		{`t.Of(24, 0)`, "panics: Invalid value for HourOfDay (valid values 0 - 23): 24"},
		{`t.Of(-1, 0)`, "panics: Invalid value for HourOfDay (valid values 0 - 23): -1"},
		{`t.Of(10, 60)`, "panics: Invalid value for MinuteOfHour (valid values 0 - 59): 60"},
		{`t.Time("13:45:30.120")`, "13:45:30.120 13 45"},
		{`t.Time("13:45:30.")`, "13:45:30 13 45"},
		{`t.Time("24:00")`, "panics: Text '24:00' could not be parsed"},
		{`t.Time("1:45")`, "panics: Text '1:45' could not be parsed"},
		{`t.Date("2024-02-29")`, "2024-02-29"},
		{`t.Date("0000-01-01")`, "0000-01-01"},
		{`t.Date("2026-02-29")`, "panics: Text '2026-02-29' could not be parsed"},
		{`t.Date("2026-2-3")`, "panics: Text '2026-2-3' could not be parsed"},
		{`t.Date("2026-01-01T00:00")`, "panics: Text '2026-01-01T00:00' could not be parsed"},
		{`t.MinusYears("2024-02-29", 1)`, "2023-02-28"},
		{`t.MinusYears("2024-02-29", 4)`, "2020-02-29"},
		{`t.MinusYears("2026-11-15", -3)`, "2029-11-15"},
		{`t.MinusYears("2026-11-15", 1000002025)`, "-999999999-11-15"},
		{`t.MinusYears("2026-11-15", 1000002026)`, "panics: Invalid value for Year (valid values -999999999 - 999999999): -1000000000"},
		{`t.MinusYears("2026-11-15", -9223372036854775808)`, "panics: Invalid value for Year (valid values -999999999 - 999999999): -9223372036854773783"},
		{`t.MinusYears("2026-11-15", 9223372036854775807)`, "panics: Invalid value for Year (valid values -999999999 - 999999999): -9223372036854773781"},
		{`t.FirstTwoYearsBack("2026-11-15")`, "2024-11-01"},
		{`t.WithDay("2024-02-15", 29)`, "2024-02-29"},
		{`t.WithDay("2026-02-15", 29)`, "panics: Invalid date 'February 29' as '2026' is not a leap year"},
		{`t.WithDay("2026-02-15", 30)`, "panics: Invalid date 'FEBRUARY 30'"},
		{`t.WithDay("2026-04-15", 31)`, "panics: Invalid date 'APRIL 31'"},
		{`t.WithDay("2026-04-15", 32)`, "panics: Invalid value for DayOfMonth (valid values 1 - 28/31): 32"},
		{`t.WithDay("2026-04-15", 0)`, "panics: Invalid value for DayOfMonth (valid values 1 - 28/31): 0"},
		{`t.Sundays("2026-12-13")`, "2026-12-20 2026-12-06"},
		{`t.Sundays("2026-12-12")`, "2026-12-13 2026-12-06"},
		{`t.Around("2026-12-12", 0)`, "2026-12-14 2026-12-11"},
		{`t.Around("2026-12-31", -999997973)`, "panics: Invalid value for Year (valid values -999999999 - 999999999): 1000000000"},
		{`t.Around("2026-01-01", 1000002025)`, "panics: Invalid value for EpochDay (valid values -365243219162 - 365241780471): -365243219165"},
		{`t.Same()`, "panics: a TemporalAdjuster cannot be compared: Kotlin compares it by identity, not by what it holds"},
		{`t.Text()`, "panics: a TemporalAdjuster has no text: write what it answers, or the other properties"},
	}, `package t

import kogo.time.DayOfWeek
import kogo.time.LocalDate
import kogo.time.LocalTime
import kogo.time.TemporalAdjusters

fun of(hour: Int, minute: Int): String {
    val at = LocalTime.of(hour, minute)
    return "$at ${at.hour} ${at.minute}"
}

fun time(text: String): String {
    val at = LocalTime.parse(text)
    return "$at ${at.hour} ${at.minute}"
}

fun date(text: String): LocalDate = LocalDate.parse(text)

fun minusYears(text: String, years: Long): LocalDate = LocalDate.parse(text).minusYears(years)

fun firstTwoYearsBack(text: String): LocalDate = LocalDate.parse(text).minusYears(2L).withDayOfMonth(1)

fun withDay(text: String, day: Int): LocalDate = LocalDate.parse(text).withDayOfMonth(day)

fun sundays(text: String): String {
    val day = LocalDate.parse(text)
    return "${day.with(TemporalAdjusters.next(DayOfWeek.SUNDAY))} ${day.with(TemporalAdjusters.previous(DayOfWeek.SUNDAY))}"
}

fun around(text: String, years: Long): String {
    val day = LocalDate.parse(text).minusYears(years)
    return "${day.with(TemporalAdjusters.next(DayOfWeek.MONDAY))} ${day.with(TemporalAdjusters.previous(DayOfWeek.FRIDAY))}"
}

// Behind a type parameter check cannot see the adjuster, so == and the
// text panic at run time.
fun <T> equal(a: T, b: T): Boolean = a == b

fun same(): Boolean = equal(TemporalAdjusters.next(DayOfWeek.SUNDAY), TemporalAdjusters.next(DayOfWeek.SUNDAY))

fun <T> textOf(a: T): String = "$a"

fun text(): String = textOf(TemporalAdjusters.previous(DayOfWeek.SUNDAY))
`)
}

// kogo.time's moment gives the instant its RFC 3339 text names, in UTC
// or at an offset (prelude/time.kg).
func TestMoment(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Moments()`, "2025-07-31T14:01:00Z 1753970460 2016-04-30T14:00:00Z"},
	}, `package t

import kogo.time.moment

fun moments(): String {
    val at = moment("2025-07-31T14:01:00Z")
    return "$at ${at.epochSecond} ${moment("2016-05-01T00:00:00+10:00")}"
}
`)
}

// An enum's valueOf gives its constant, and panics for another name
// with Kotlin's message, which names the enum with its package.
func TestValueOf(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Pick("green")`, "green true"},
		{`t.Pick("Green")`, "panics: No enum constant t.Light.Green"},
	}, `package t

enum class Light { red, green }

fun pick(name: String): String = "${Light.valueOf(name)} ${Light.valueOf(name) == Light.green}"
`)
}

// groupBy gives a Map, which keeps its keys in the order first given,
// is read by map[k], writes itself as Kotlin's does, compares its
// entries in any order and widens as a List does.
func TestGroupBy(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Groups([]int64{3, 1, 4, 1, 5})`, "{1=[3, 1, 1, 5], 0=[4]} [4] null true"},
		{`t.Groups(nil)`, "{} null null true"},
		{`t.Wide([]int64{2, 7})`, "{0=[2], 1=[7]} [7]"},
	}, `package t

fun groups(xs: List<Long>): String {
    val byParity = xs.groupBy { it % 2L }
    val evensFirst = xs.filter { it % 2L == 0L } + xs.filter { it % 2L != 0L }
    return "$byParity ${byParity[0L]} ${byParity[2L]} ${byParity == evensFirst.groupBy { it % 2L }}"
}

fun wide(xs: List<Long>): String {
    val m: Map<Long, List<Long?>> = xs.groupBy { it % 2L }
    return "$m ${m[1L]}"
}
`)
}

// The second firstOrNull and contains sit beside the first.
func TestOverloads(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Named(rt.Ptr(" "), "a@b")`, "false true"},
		{`t.Named(nil, "ab")`, "false false"},
		{`t.Named(rt.Ptr("Bo"), "")`, "true false"},
		{`t.Over([]int64{1, 4, 6})`, "4 1 null"},
	}, `package t

fun named(name: String?, email: String): String = "${name != null && name.isNotBlank()} ${email.contains('@')}"

fun over(xs: List<Long>): String = "${xs.firstOrNull { it > 2L }} ${xs.firstOrNull()} ${xs.firstOrNull { it > 9L }}"
`)
}

// The names the logins' port needs (DEV-990): each one's value and
// each panic's message, and a call whose T is settled as Nothing,
// orThrow(what, left), which never returns.
func TestLoginsNames(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Texts(" ", "https://a.b/c")`, "[x, a.b/c, https://a.b/c, https:, \tab, , 😀]"},
		{`t.Take(-1)`, "panics: Requested character count -1 is less than zero."},
		{`t.Times(2)`, "[PT48H, PT-1.5S, PT1.5S, 1]"},
		{`t.Times(106751991167301)`, "panics: long overflow"},
		{`t.Lists([]int64{1, 2})`, "true false"},
		{`t.Fail(true)`, "panics: FusionAuth create failed: 404"},
		{`t.Fail(false)`, "7"},
	}, `package t

import kogo.time.Duration
import kogo.time.Instant

fun texts(blank: String, url: String): List<String> =
    listOf(blank.ifBlank { "x" }, url.substringAfter("://"), url.substringAfter("@"), url.take(6),
        "\tab \n".trimEnd(), "".take(3), "😀😀".take(2))

fun take(n: Int): String = "ab".take(n)

fun times(days: Long): List<String> {
    val start = Instant.ofEpochSecond(10L, 500000000L)
    val end = Instant.ofEpochSecond(9L, 0L)
    return listOf("${Duration.ofDays(days)}", "${Duration.between(start, end)}", "${Duration.between(end, start)}",
        "${Duration.between(end, start).seconds}")
}

fun lists(xs: List<Long>): String = "${xs.none { it > 2L }} ${xs.none { it > 1L }}"

fun <T> orThrow(what: String, answer: Either<Int, T>): T =
    when (answer) {
        is Either.Right -> answer.value
        is Either.Left -> error("FusionAuth $what failed: ${answer.value}")
    }

fun fail(left: Boolean): Int {
    val created: Either<Int, Int> = if (left) 404.left() else 7.right()
    if (created is Either.Left) {
        orThrow("create", created)
    }
    return orThrow("read", created)
}
`)
}

// A sort by an Instant orders as Kotlin's Instant.compareTo, equal
// keys in the order they came; each result is what Kotlin 2.4 gives.
func TestSortByInstant(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Order()`, "[b, f, e, d, a, c] [a, c, d, e, b, f] a b b 1970-01-01T00:00:05.000000002Z null [e, b, f, d, a, c]"},
	}, `package t

import kogo.time.Instant

data class R(val name: String, val from: Instant)

fun order(): String {
    val rs = listOf(R("a", Instant.ofEpochSecond(5L, 2L)), R("b", Instant.ofEpochSecond(-1L, 999999999L)), R("c", Instant.ofEpochSecond(5L, 2L)),
        R("d", Instant.ofEpochSecond(5L, 1L)), R("e", Instant.ofEpochSecond(0L, 0L)), R("f", Instant.ofEpochSecond(-1L, 999999999L)))
    return "${rs.sortedBy { it.from }.map { it.name }} ${rs.sortedByDescending { it.from }.map { it.name }} ${rs.maxByOrNull { it.from }?.name} " +
        "${rs.minByOrNull { it.from }?.name} ${rs.minBy { it.from }.name} ${rs.map { it.from }.maxOrNull()} ${listOf<R>().maxByOrNull { it.from }} " +
        "${rs.sortedBy { if (it.name == "e") null else it.from }.map { it.name }}"
}
`)
}

// split, padStart, toIntOrNull and toLongOrNull, checked, emitted and run.
func TestSplitPadParse(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Names(",a,,b,")`, "[[, a, , b, ], 00,a,,b,, <  7>, null, null]"},
		{`t.Names("-2147483648")`, "[[-2147483648], -2147483648, <  7>, -2147483648, -2147483648]"},
		{`t.Names("")`, "[[], 00000000, <  7>, null, null]"},
	}, `package t

fun names(s: String): List<String> =
    listOf("${s.split(",")}", s.padStart(8, '0'), "<${"7".padStart(3)}>", "${s.toIntOrNull()}", "${s.toLongOrNull()}")
`)
}

// toDoubleOrNull reads Java's Double.valueOf grammar, as Kotlin's
// does; each value is what Kotlin 2.4 gives (prelude/kogo.kg).
func TestToDoubleOrNull(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Read([]string{" 1.5 ", "\x00\t-1\n", "-0", ".5", "5.", "1E-2", "1.0e+00010", "1e400", "-1e400", "1e-400", "-1e-400", "4.9e-324", "1.7976931348623159e308", "2.2250738585072012e-308"})`,
			"[1.5, -1.0, -0.0, 0.5, 5.0, 0.01, 1.0E10, Infinity, -Infinity, 0.0, -0.0, 4.9E-324, Infinity, 2.2250738585072014E-308]"},
		{`t.Read([]string{"NaN", "-NaN", " NaN ", "+Infinity", "-Infinity", "0x1p3", "0X1.8P1", "0x.8p1", "0x1p-1075", "0x1.fffffffffffff8p1023", "1f", "1.5F", "1d", "1e1D", "0x1p3f"})`,
			"[NaN, NaN, NaN, Infinity, -Infinity, 8.0, 3.0, 1.0, 0.0, Infinity, 1.0, 1.5, 1.0, 10.0, 8.0]"},
		{`t.Read([]string{"", " ", ".", "\u00a01", "1e", "1e+", "nan", "inf", "infinity", "INFINITY", "0x1", "0x.p1", "0x1p", "1p3", "1fd", "NaNf", "Infinityd", "1_000", "0x1_0p1", "\u0661", "1,5", "+-1", "e1", "1 1", "1e1 d"})`,
			"[null, null, null, null, null, null, null, null, null, null, null, null, null, null, null, null, null, null, null, null, null, null, null, null, null]"},
	}, `package t

fun read(texts: List<String>): List<String> = texts.map { "${it.toDoubleOrNull()}" }
`)
}

// toString on a number writes what a template of it writes (prelude/kogo.kg).
func TestNumberToString(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Texts(-2147483648, 9223372036854775807, 1.0, "1.50")`, "[-2147483648, 9223372036854775807, 1.0, 1.50]"},
	}, `package t

fun texts(n: Int, x: Long, d: Double, m: Decimal): List<String> =
    listOf(n.toString(), x.toString(), d.toString(), m.toString())
`)
}

// joinToString writes its separator between the elements, ", " when
// the call gives none (prelude/kogo.kg).
func TestJoinToString(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{
		{`t.Joined([]int64{1, -2})`, "[a,b, 1, -2, <1>|<-2>, , ]"},
	}, `package t

fun joined(ns: List<Long>): List<String> =
    listOf(listOf("a", "b").joinToString(","), ns.joinToString { "$it" }, ns.joinToString("|") { "<$it>" },
        listOf<String>().joinToString(), emptyList<Long>().joinToString("-") { "$it" })
`)
}

// What is not emitted yet is refused where it stands, never emitted
// wrongly, and so are two declarations that Go cannot tell apart,
// an enum's entries among them.
func TestRefused(t *testing.T) {
	t.Parallel()
	for _, c := range [][3]string{
		{"enum class Kind { in_house, outside }\nfun f(tx: Tx, kinds: List<Kind>): Int = tx.execute(sql\"delete from invite where kind = any($kinds)\")", "2:93: not-yet-emitted", "a parameter that is a list of an enum"},
		{"enum class Kind { in_house, outside }\nfun f(tx: Tx): List<Kind>? = tx.querySingle<List<Kind>?>(sql\"select array_agg(kind) as kinds from invite\")", "2:30: not-yet-emitted", "column kinds, which holds a list of an enum,"},
		{"fun f(x: Int?): Int? = x.takeIf { true }", "1:24: not-yet-emitted", "a nullable type argument for T, which is used as T?"},
		{"fun <T> firstOr(items: List<T>, fallback: T): T = items.firstOrNull() ?: fallback\nfun g(): Long? = firstOr(listOf<Long?>(null), 5L)", "2:18: not-yet-emitted", "used as T? in firstOr or a fun it calls, is not emitted yet: pass firstOr a type that is not nullable"},
		{"fun <U> via(items: List<U>): Boolean = first(items)\nfun <T> first(items: List<T>): Boolean = items.firstOrNull() == null\nfun g(): Boolean = via(listOf<Long?>(null))", "3:20: not-yet-emitted", "used as U? in via or a fun it calls"},
		{"fun <T> keep(v: T, fallback: T): T = v.takeIf { it != null } ?: fallback\nfun g(x: Long?): Long? = keep(x, 7L)", "2:26: not-yet-emitted", "used as T? in keep"},
		{"fun <T> none(x: T?): T? = x\nfun g(): Int? = none(null)", "2:17: not-yet-emitted", "write the type arguments, none<...>(...)"},
		{"sealed interface S<out T> {\n    data class A<T>(val v: T) : S<T>\n}\nfun f(s: S<S.A<Int>>): S<S<Int>> = s", "4:36: not-yet-emitted", "build the value with the wider type argument"},
		{"enum class Kind { a }\ndata class Kind_a(val n: Int)", "2:1: go-name", "are both Kind_a in Go"},
		{"data class D(val a: Int, val A: Int)", "1:26: go-name", "two members of D are both A in Go"},
		{"interface I {\n    val name: String\n}\ndata class D(override val name: String, val getName: String) : I", "4:14: go-name", "two members of D are both GetName in Go"},
	} {
		_, files, errs := emit(t, "x", "package t\n"+c[0])
		got := ""
		if len(errs) > 0 {
			got = fmt.Sprintf("%d:%d: %s: %s", errs[0].Line-1, errs[0].Column, errs[0].Code, errs[0].Message)
		}
		// One refusal, or with it those of what it holds.
		for _, err := range errs {
			if err.Code != "not-yet-emitted" && len(errs) > 1 {
				got = ""
			}
		}
		if files != nil || !strings.HasPrefix(got, c[1]) || !strings.Contains(got, c[2]) {
			t.Errorf("%s\n got %v\nwant %s ... %s", c[0], errs, c[1], c[2])
		}
	}
}

// Every declaration of prelude/ has Go behind it, of the name that
// the naming rule gives it and the type that its declaration states:
// a Go file that uses each one compiles.
func TestPrelude(t *testing.T) {
	t.Parallel()
	out := build(t, func(string) map[string][]byte {
		pre, err := prelude.Files()
		if err != nil {
			t.Fatal(err)
		}
		info, _ := check.Check(pre, nil, nil)
		e, _, _ := emitAll(info, pre, nil, "x", "x")
		e.pkg, e.imports, e.fn = "main", map[string]string{}, &scope{names: map[any]string{}, used: map[string]bool{}}
		uses, n := "", 0
		fun := func(f *check.Func) {
			var params []string
			for _, tp := range f.TypeParams {
				e.fn.names[tp] = "any"
			}
			if f.Receiver != nil {
				params = append(params, e.typ(f.Receiver))
			}
			for _, p := range f.Params {
				if d := p.Decl.(*syntax.Param); d.Vararg {
					params = append(params, "..."+e.typ(p.Type))
				} else if d.Default != nil { // null when the call leaves it out
					params = append(params, "*"+e.typ(p.Type))
				} else {
					params = append(params, e.typ(p.Type))
				}
			}
			name := e.qualify(f.Pkg, e.names[f])
			if f.TypeParams != nil {
				name += "[any" + strings.Repeat(", any", len(f.TypeParams)-1) + "]"
			}
			uses += fmt.Sprintf("var _ func(%s) %s = %s\n", strings.Join(params, ", "), e.typ(f.Result), name)
			n++
		}
		for _, f := range pre {
			e.file = f
			for _, d := range f.Decls {
				switch d := d.(type) {
				case *syntax.ClassDecl:
					td := e.info.Classes[d]
					for _, m := range td.Methods {
						fun(m)
					}
					if d.Kind == "external class" {
						args := ""
						if td.Params != nil {
							args = "[any" + strings.Repeat(", any", len(td.Params)-1) + "]"
						}
						uses += fmt.Sprintf("var _ %s%s\n", e.qualify(td.Pkg, e.names[td]), args)
						n++
					}
				default:
					if vs := e.info.Vars[d]; vs != nil { // a top-level val, as PI
						uses += fmt.Sprintf("var _ %s = %s\n", e.typ(vs[0].Type), e.qualify(vs[0].Pkg, e.names[vs[0]]))
						n++
						continue
					}
					fun(e.info.Funcs[d])
				}
			}
		}
		// Counted apart from the trees: each declaration begins a line.
		declared := 0
		for _, name := range must(filepath.Glob("../prelude/*.kg")) {
			declared += len(regexp.MustCompile(`(?m)^(((action|change) )?external (class|fun|val)|    fun) `).FindAll(must(os.ReadFile(name)), -1))
		}
		if n != declared || n == 0 {
			t.Errorf("%d declarations of the prelude are used, and it has %d", n, declared)
		}
		head := "package main\n"
		for path, alias := range e.imports {
			head += fmt.Sprintf("import %s %q\n", alias, path)
		}
		return map[string][]byte{"main.go": []byte(head + uses + "func main() {}\n")}
	})
	if out != "" {
		t.Errorf("the Go that uses every declaration of the prelude does not compile:\n%s", out)
	}
}

// Each api list is a table in its package: its check, its operations
// in order, by their names on the wire, an imported one among them,
// and the entries of each enum they reach. A gated row is its gate, a
// shared one given the row's input, and its work, whose types Go
// fits. An unchecked list is an rpc.Unserved, which no
// handler takes. A table whose name a type or a fun has takes _api,
// and a val named as an enum's entries takes _val.
func TestTables(t *testing.T) {
	t.Parallel()
	expectWith(t, "import \"reflect\"\nimport \"github.com/Cloud-Limo/kogo/prelude/kogo/rpc\"\n", "", [][2]string{
		{"fmt.Sprint(rpc.TableList(t.Ops, \"\").Rows, reflect.ValueOf(t.Ops).FieldByName(\"enums\"), !reflect.ValueOf(t.Ops).FieldByName(\"check\").IsNil())", "[me f held sent rung] [[Alone Shared] [Open Done]] true"},
		{"fmt.Sprint(rpc.TableList(t.Other_api, \"\").Rows, reflect.ValueOf(t.Other_api).FieldByName(\"enums\"))", "[g] [[S M]]"},
		{"fmt.Sprintf(\"%T\", t.Hooks)[:13]", "rpc.Unserved["},
		{"fmt.Sprint(t.Other_fun(4), t.Kind_entries_val)", "4 3"},
	}, tables, theirs)
	// A row's bool is the kind of transaction its first parameter names.
	_, files, errs := emit(t, "t", tables, theirs)
	if errs != nil {
		t.Fatal(errs)
	}
	var out string
	for _, f := range files {
		out += string(f)
	}
	for _, want := range []string{`Gated("held", true,`, `Gated("sent", false,`, `Outside("rung", true,`, `Tx("me", false,`} {
		if !strings.Contains(out, want) {
			t.Errorf("the emitted table has no %s", want)
		}
	}
}

const tables = `package t
import kogo.io.Console
import kogo.rpc.Request
import u.g
import u.theirs
api ops checkedBy ours { me ungated, f ungated, held gatedBy who, sent gatedBy asked, rung gatedBy who }
api other checkedBy theirs { g ungated }
api hooks unchecked { me ungated }
data class Who(val n: Int)
fun ours(tx: Tx, env: Env, request: Request): Either<String, Unit> = either { }
fun who(tx: SerializableTx, env: Env, request: Request): Either<String, Who> = either { Who(1) }
fun asked(tx: Tx, env: Env, request: Request, input: Ask): Either<String, Who> = either { Who(1) }
action fun rung(env: Env, who: Who, input: Unit): Either<String, Unit> = either { env.console.println("") }
fun held(env: Env, who: Who, input: Unit): Either<String, Unit> = either { }
fun sent(env: Env, who: Who, input: Ask): Either<String, State> = either { State.Done }
data class Env(val n: Int, val console: Console)
data class Other(val n: Int)
fun other(n: Int): Int = n
val kind_entries: Int = 3
data class Ask(val kind: Kind)
enum class Kind { Alone, Shared }
enum class State { Open, Done }
fun me(tx: Tx, env: Env, request: Request, input: Unit): Either<String, Unit> = either { }
fun f(db: Db, env: Env, request: Request, input: Ask): Either<String, State> = either { raise("no") }
`

const theirs = `package u
import kogo.rpc.Request
data class Their(val s: String)
enum class Size { S, M }
fun theirs(tx: Tx, env: Their, request: Request): Either<String, Unit> = either { }
fun g(tx: Tx, env: Their, request: Request, input: List<Size?>): Either<String, Unit> = either { }
`

// What an application's hand-written main needs of the emitted Go
// (doc/main.md): Env and an input built by the chain, the settings
// read from JSON, and an operation called by its typed value. Each
// mistake that must not compile is main with one edit, or the Kogo
// with a property renamed, and go build's own error.
func TestHandWrittenMain(t *testing.T) {
	t.Parallel()
	try := func(t *testing.T, source string, edits ...string) string {
		return build(t, func(root string) map[string][]byte {
			_, files, errs := emit(t, root, source)
			if errs != nil {
				t.Fatalf("%v", errs)
			}
			files["main.go"] = []byte(strings.NewReplacer(edits...).Replace(handWritten))
			return files
		})
	}
	for _, c := range []struct {
		what, want string
		edits      []string
		source     string
	}{
		{"main", "settings.old is not a key of Settings: ignored\nhello Ann: hi 3 <nil>\n", nil, routes},
		{"a missing setting", "settings.retries is missing\n", []string{`"retries":3,`, ``}, routes},
		{"an enum that is no entry", " 400 note: input.kind is not one of Short, Long\n", []string{"t.Kind_Short", `t.Kind("Wide")`}, routes},
		{"a step of Env left out", "t.Env_().Settings undefined (type t.Env_needsGreeting has no field or method Settings)", []string{`.Greeting("hello")`, ``}, routes},
		{"the last step of Env left out", "t.Env_needsSettings", []string{`.Settings(settings)`, ``}, routes},
		{"two steps exchanged", "(type t.Note_needsTo has no field or method Text)", []string{`.To("Ann").Text("hi")`, `.Text("hi").To("Ann")`}, routes},
		{"a property renamed in Kogo", "(type t.Note_needsRecipient has no field or method To)", nil, strings.ReplaceAll(routes, "to", "recipient")},
		{"an input of another type", "does not match inferred type", []string{"rpc.Call(calls, r, t.Note_op, in)", "rpc.Call(calls, r, t.Note_op, env)"}, routes},
		{"calls served to a browser", "cannot convert calls", []string{"in))", "in))\n\tfmt.Println((*rpc.Handler[t.Env])(calls))"}, routes},
		{"a checked list's operation", "undefined: t.Note_op", []string{"(t.Routes,", "(rpc.NewUnserved(nil, nil),"}, strings.Replace(routes, "unchecked", "checkedBy allow", 1) + "fun allow(tx: Tx, env: Env, request: Request): Either<String, Unit> = either { }\n"},
		{"a checked list's check", "t.Routes.Check undefined", []string{"(t.Routes,", "(rpc.NewUnserved(nil, nil),", "in))", "in))\n\tt.Routes.Check(nil, env, nil)"}, strings.Replace(routes, "unchecked", "checkedBy allow", 1) + "fun allow(tx: Tx, env: Env, request: Request): Either<String, Unit> = either { }\n"},
	} {
		t.Run(c.what, func(t *testing.T) {
			t.Parallel()
			if got := try(t, c.source, c.edits...); !strings.Contains(got, c.want) || c.edits == nil && c.source == routes && got != c.want {
				t.Errorf("%s gives\n%s\nwant %s", c.what, got, c.want)
			}
		})
	}
}

// newId() gives the ids of the maker a hand-written main hands over.
func TestIdsHandedOver(t *testing.T) {
	t.Parallel()
	got := build(t, func(root string) map[string][]byte {
		_, files, errs := emit(t, root, "package t\nfun id(): Uuid = newId()\n")
		if errs != nil {
			t.Fatalf("%v", errs)
		}
		files["main.go"] = []byte(`package main
import (
	"fmt"
	"ROOT/internal/t"
	"github.com/Cloud-Limo/kogo/prelude/kogo"
)
func main() {
	var n byte
	kogo.MakeIdsWith(func() kogo.Uuid { n++; return kogo.Uuid{0: 0xab, 15: n} })
	fmt.Println(t.Id(), t.Id())
}
`)
		return files
	})
	if want := "ab000000-0000-0000-0000-000000000001 ab000000-0000-0000-0000-000000000002\n"; got != want {
		t.Errorf("newId() gives %s, want %s", got, want)
	}
}

const routes = `package t
import kogo.rpc.Request
api routes unchecked { note ungated }
data class Settings(val origin: String, val retries: Int)
data class Env(val greeting: String, val settings: Settings)
data class Note(val to: String, val text: String, val kind: Kind)
enum class Kind { Short, Long }
fun note(db: Db, env: Env, request: Request, input: Note): Either<String, String> =
    either { "${env.greeting} ${input.to}: ${input.text} ${env.settings.retries}" }
`

const handWritten = `package main

import (
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"

	t "ROOT"
	"github.com/Cloud-Limo/kogo/prelude/kogo/rpc"
)

func main() {
	settings, err := rpc.ReadSettings[t.Settings]([]byte(` + "`" + `{"origin":"https://ops.example","retries":3,"old":true}` + "`" + `), os.Stdout)
	if err != nil {
		fmt.Println(err)
		return
	}
	env := t.Env_().Greeting("hello").Settings(settings)
	calls := rpc.NewCalls(t.Routes, nil, env, slog.New(slog.NewTextHandler(io.Discard, nil)))
	r := httptest.NewRequest("POST", "/a/route", nil)
	in := t.Note_().To("Ann").Text("hi").Kind(t.Kind_Short)
	fmt.Println(rpc.Call(calls, r, t.Note_op, in))
}
`

// A when that must cover every case panics on a value none of its
// branches names (spec.md 8), as a row's enum may hold a label the
// program lacks, in each form it is written in; a statement when over
// an Int, which need not cover every case, runs on.
func TestWhenNoBranch(t *testing.T) {
	t.Parallel()
	const want = "panics: when: no branch for InviteType Partner"
	p := `t.InviteType("Partner")`
	expect(t, [][2]string{
		{"t.Share(" + p + ")", want},
		{"t.Assigned(" + p + ")", want},
		{"t.Stated(" + p + ")", want},
		{"t.Result(" + p + ")", want},
		{"t.Wrapped(" + p + ")", want},
		{"t.Counted(3)", "0"},
	}, `package t

enum class InviteType { InHouse, Outside }

fun share(type: InviteType): Int {
    val share = when (type) { InviteType.InHouse -> 1; InviteType.Outside -> 2 }
    return share
}

fun assigned(type: InviteType): Int {
    var share = 0
    share = when (type) { InviteType.InHouse -> 1; InviteType.Outside -> 2 }
    return share
}

fun stated(type: InviteType): Int {
    var said = 0
    when (type) { InviteType.InHouse -> said = 1; InviteType.Outside -> said = 2 }
    return said
}

fun result(type: InviteType): Int = when (type) { InviteType.InHouse -> 1; InviteType.Outside -> 2 }

fun wrapped(type: InviteType): String = "is ${when (type) { InviteType.InHouse -> 1; InviteType.Outside -> 2 }}"

fun counted(n: Int): Int {
    var said = 0
    when (n) { 1 -> said = 1; 2 -> said = 2 }
    return said
}
`)
}

// A program makes, writes and reads each of kogo.table's three, and a
// copy of a handle is the one handle (prelude/table.kg).
func TestTable(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{{"t.Tally()", "{a=3, b=1}"}, {"t.Order()", "[b, a, b]"}, {"t.Count()", "3"}, {"t.Missing()", "true"}}, `package t

import kogo.table.Table
import kogo.table.table
import kogo.table.Pile
import kogo.table.pile
import kogo.table.Cell
import kogo.table.cell

data class Kept(val counts: Table<String, Int>)

fun add(kept: Kept, key: String) {
    kept.counts.put(key, (kept.counts[key] ?: 0) + 1)
}

fun tally(): Map<String, Int> {
    val kept = Kept(table())
    add(kept, "a")
    add(kept, "b")
    add(kept.copy(), "a")
    val shown = kept.counts.toMap()
    add(kept, "a")
    return if (shown["a"] == 2) kept.counts.toMap() else shown
}

fun order(): List<String> {
    val p: Pile<String> = pile()
    p.add("b")
    p.add("a")
    val shown = p.toList()
    p.add("b")
    return if (shown.size == 2 && p.size == 3) p.toList() else shown
}

fun count(): Int {
    val c = cell(0)
    listOf("x", "y", "z").forEach { c.set(c.get() + 1) }
    return c.get()
}

fun missing(): Boolean {
    val t = table<Int, String>()
    return t[1] == null
}
`)
}

// A data class whose every property is a key keys a Table, a key
// inside a key and a generic one too, and is found again by an equal
// value made apart (spec.md 7.2).
func TestTableKeyed(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{{"t.Found()", "[1, 2, 3, null]"}, {"t.Shown()", "{Qual(pkg=a, name=b)=3, Qual(pkg=a, name=c)=2}"}}, `package t

import kogo.table.Table
import kogo.table.table

enum class Kind { A, B }
data class Node(val file: Int, val offset: Long, val kind: Kind)
data class Qual(val pkg: String, val name: String)
data class Use(val at: Node, val index: Int)
data class Box<T>(val held: T)

fun read(t: Table<Use, Int>, u: Use): Int? = t[u]

fun found(): List<Int?> {
    val nodes: Table<Node, Int> = table()
    nodes.put(Node(1, 2L, Kind.A), 1)
    nodes.put(Node(1, 2L, Kind.B), 9)
    val uses = table<Use, Int>()
    uses.put(Use(Node(1, 2L, Kind.A), 0), 2)
    val boxes = table<Box<String>, Int>()
    boxes.put(Box("x"), 3)
    return listOf(nodes[Node(1, 2L, Kind.A)], read(uses, Use(Node(1, 2L, Kind.A), 0)), boxes[Box("x")], boxes[Box("y")])
}

fun shown(): Map<Qual, Int> {
    val quals = table<Qual, Int>()
    quals.put(Qual("a", "b"), 1)
    quals.put(Qual("a", "c"), 2)
    quals.put(Qual("a", "b"), 3)
    return quals.toMap()
}
`)
}

// getOrPut runs its block once for a key not there and not at all for
// one there, on a String key, a data class key and a null value, and
// its own put lands after the block's put of the same key, as Kotlin's
// getOrPut does (prelude/table.kg).
func TestTableGetOrPut(t *testing.T) {
	t.Parallel()
	expect(t, [][2]string{{"t.Plain()", "[1, 1, 1, 2]"}, {"t.Keyed()", "[1, 1, 1, 2]"}, {"t.Last()", "{a=2}"}, {"t.Nulls()", "[5, 1]"}}, `package t

import kogo.table.Table
import kogo.table.table
import kogo.table.cell

data class Qual(val pkg: String, val name: String)

fun plain(): List<Int> {
    val t = table<String, Int>()
    val runs = cell(0)
    val a = t.getOrPut("a") { runs.set(runs.get() + 1); 1 }
    val again = t.getOrPut("a") { runs.set(runs.get() + 1); 9 }
    return listOf(a, again, runs.get(), t.getOrPut("b") { 2 })
}

fun keyed(): List<Int> {
    val t: Table<Qual, Int> = table()
    val runs = cell(0)
    val a = t.getOrPut(Qual("p", "a")) { runs.set(runs.get() + 1); 1 }
    val again = t.getOrPut(Qual("p", "a")) { runs.set(runs.get() + 1); 9 }
    return listOf(a, again, runs.get(), t.getOrPut(Qual("p", "b")) { 2 })
}

fun last(): Map<String, Int> {
    val t = table<String, Int>()
    t.getOrPut("a") {
        t.put("a", 1)
        2
    }
    return t.toMap()
}

fun nulls(): List<Int?> {
    val t = table<String, Int?>()
    t.put("a", null)
    val runs = cell(0)
    val a = t.getOrPut("a") { runs.set(runs.get() + 1); 5 }
    return listOf(a, runs.get())
}
`)
}

// A fun whose body is one either has a twin, which takes the raise
// handle of the scope a bind on its call is in: a failure raised
// three twins down, or in another package, reaches that scope, and a
// bind whose E widens keeps Either_Bind.
func TestTwin(t *testing.T) {
	t.Parallel()
	src := []string{`package t

import u.deep

sealed interface S {
    data class A(val n: Int) : S
}

fun three(n: Int): Either<String, Int> = either {
    if (n == 0) raise("deep")
    n
}

fun two(n: Int): Either<String, Int> = either { three(n).bind() + 1 }

fun one(n: Int): Either<String, Int> = either { two(n).bind() + 1 }

fun own(n: Int): Either<String, String> = either {
    val inner = either<String, Int> { one(n).bind() }
    "$inner"
}

fun <T> tried(f: () -> Either<String, T>): T? = f().fold({ null }, { it })

fun probe(n: Int): Either<String, String> = either {
    val got = tried { either<String, Int> { one(n).bind() } }
    "$got"
}

fun narrow(n: Int): Either<S.A, Int> = either {
    if (n == 0) raise(S.A(n))
    n
}

fun wide(n: Int): Either<S, Int> = either { narrow(n).bind() + 1 }

fun far(n: Int): Either<String, Int> = either { deep(n).bind() * 10 }

fun two_r(): Int = 2

fun apply(n: Int, f: (Int, Int) -> Int, k: Int = 1): Either<String, Int> = either { f(n, k) }

fun applied(n: Int): Either<String, Int> = either { apply(n, { a, b -> a + b }).bind() }

fun side(n: Int): Int = n

fun pair(a: Int, b: Int): Either<String, Int> = either { a * 10 + b }

fun paired(n: Int): Either<String, Int> = either { pair(b = side(n), a = side(n + 1)).bind() }
`, `package u

fun deep(n: Int): Either<String, Int> = either {
    ensure(n != 1) { "far" }
    n
}
`}
	_, files, errs := emit(t, "x", src...)
	text := string(files["internal/t/kogo.go"])
	if errs != nil || !regexp.MustCompile(`(?m)^/\*line [./]*t1\.kg:14\*/ +func Two_r2\(`).MatchString(text) {
		t.Errorf("no twin traced to its fun's line in:\n%s\n%v", text, errs)
	}
	bare := regexp.MustCompile(`(?m)^/\*line [^*]*\*/ *`).ReplaceAllString(text, "")
	for _, want := range []string{`func Two(n_ int32) kogo.Either[string, int32] {
	return kogo.Either_fun[string, int32](func(raise_ kogo.Raise[string]) int32 { return Two_r2(n_, raise_) })
}
func Two_r2(n_ int32, raise_ kogo.Raise[string]) int32 {
	return (Three_r(n_, raise_) + int32(1))
}
`, "\treturn (u.Deep_r(n_, raise_) * int32(10))\n", "kogo.Either_Bind[S_A, int32, S](Narrow(n_), raise_, "} {
		if !strings.Contains(bare, want) {
			t.Errorf("no\n%s\nin:\n%s", want, bare)
		}
	}
	expect(t, [][2]string{
		{"t.One(3)", "Either.Right(5)"},
		{"t.One(0)", "Either.Left(deep)"},
		{"t.Own(0)", "Either.Right(Either.Left(deep))"},
		{"t.Probe(0)", "Either.Right(null)"},
		{"t.Probe(1)", "Either.Right(3)"},
		{"t.Wide(0)", "Either.Left(A(n=0))"},
		{"t.Wide(2)", "Either.Right(3)"},
		{"t.Far(1)", "Either.Left(far)"},
		{"t.Far(2)", "Either.Right(20)"},
		{"t.Two_r()", "2"},
		{"t.Applied(2)", "Either.Right(3)"},
		{"t.Paired(1)", "Either.Right(21)"},
	}, src...)
}
