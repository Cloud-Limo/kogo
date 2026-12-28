package check

import (
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Cloud-Limo/kogo/prelude"
	"github.com/Cloud-Limo/kogo/sqlpass"
	"github.com/Cloud-Limo/kogo/syntax"
)

// A prelude of the tests' own: spec/13-bindings.md lets the checker be
// tested against any bindings.
const bindings = `package kogo
external class List<out T>
external class Map<K, out V>
external class Pair<out A, out B>
external class Triple<out A, out B, out C>
external fun <A, B, C> Triple(first: A, second: B, third: C): Triple<A, B, C>
external fun <T> listOf(vararg elements: T): List<T>
external fun <T> emptyList(): List<T>
external fun <K, V> mapOf(vararg pairs: Pair<K, V>): Map<K, V>
external val <T> List<T>.size: Int
external fun <T> List<T>.first(): T
external fun <T, R> List<T>.map(transform: (T) -> R): List<R>
external fun <T> List<T>.forEach(action: (T) -> Unit)
external fun <T> List<T>.sumOf(selector: (T) -> Int): Int
external fun <T> List<T>.sumOf(selector: (T) -> Long): Long
external fun <T> List<T>.plus(element: T): List<T>
external fun <T> List<T>.contains(element: T): Boolean
external fun <T> List<T>.get(index: Int): T
external fun <K, V> Map<K, V>.get(key: K): V?
external fun <A, B> A.to(that: B): Pair<A, B>
external fun <T, R> List<T>.zip(other: List<R>): List<Pair<T, R>>
external fun <T> List<T>.withIndex(): List<Pair<Int, T>>
external val String.length: Int
external fun String.plus(other: String): String
external fun String.compareTo(other: String): Int
external fun String.toIntOrNull(): Int?
external fun String.ifEmpty(defaultValue: () -> String): String
external fun String.ifEmpty(defaultValue: () -> String?): String?
external fun Int.toLong(): Long
external fun Int.toDouble(): Double
external fun <T, R> T.let(block: (T) -> R): R
external fun require(value: Boolean, lazyMessage: () -> String)
external fun error(message: String): Nothing
external class Uuid
external class ByteArray
external val ByteArray.size: Int
external object Text {
    fun of(n: Int): String
}
`

// split gives the files of src: one, or several separated by a line
// of ---. A file with no package line is in package t.
func split(src string) []string {
	files := strings.Split(src, "\n---\n")
	for i, text := range files {
		if !strings.HasPrefix(text, "package ") && !strings.HasPrefix(text, "@file:") {
			files[i] = "package t\n" + text
		}
	}
	return files
}

// fileName names the i'th file: f<i>.kg, or f<i>_test.kg, a test
// file (spec/16-tests.md), where its text holds /*test*/.
func fileName(i int, text string) string {
	if strings.Contains(text, "/*test*/") {
		return fmt.Sprintf("f%d_test.kg", i)
	}
	return fmt.Sprintf("f%d.kg", i)
}

// run checks src with the tests' prelude, which is f0.kg and the real
// prelude's either.kg; the files of src are f1.kg and on. A file of
// src in package kogo, or one under it, joins the prelude, to hold
// bindings of the test's own.
func run(t *testing.T, src string) (*Info, []*syntax.Error) {
	t.Helper()
	text, err := os.ReadFile("../prelude/either.kg")
	if err != nil {
		t.Fatal(err)
	}
	either, err := syntax.Parse("prelude/either.kg", text)
	if err != nil {
		t.Fatal(err)
	}
	pre, program := []*syntax.File{either}, []*syntax.File(nil)
	for i, text := range append([]string{bindings}, split(src)...) {
		f, err := syntax.Parse(fileName(i, text), []byte(text))
		if err != nil {
			t.Fatalf("%s\n%v", text, err)
		}
		if name := f.Package.Name; name == "kogo" || strings.HasPrefix(name, "kogo.") {
			pre = append(pre, f)
		} else {
			program = append(program, f)
		}
	}
	return Check(pre, program, signature)
}

// signature answers for the SQL pass in the tests: a literal's text is
// its own signature, as "$a: Int, ${b.c}: Kind{x y} -> id: Uuid, n:
// List<Long>?", the parameters in the pass's order, a name once,
// Kind{x y} an enum of the constants x and y, and t(a: Int, b: Uuid?)
// the composite type t of fields a and b; a column of a type T?? is
// null only through an outer join. A literal holding « is
// refused there. A word @person:update says the statement needs
// update of the table person, and @person that it reads it;
// @utility:LOCKSTMT that it is the utility statement Postgres tags so.
func signature(lit *syntax.SQL) (*sqlpass.Statement, error) {
	if st, err, ok := tableSelect(lit); ok {
		return st, err
	}
	if i := strings.Index(lit.Text, "«"); i >= 0 {
		return nil, &sqlpass.Error{Offset: i, Code: "sql-rejected", Message: "Postgres refused this"}
	}
	// split cuts a list at the commas outside parentheses.
	split := func(s string) (parts []string) {
		depth, start := 0, 0
		for i, r := range s {
			switch {
			case r == '(':
				depth++
			case r == ')':
				depth--
			case r == ',' && depth == 0:
				parts, start = append(parts, s[start:i]), i+1
			}
		}
		return append(parts, s[start:])
	}
	var typ func(string) sqlpass.Type
	var columns func(string) []sqlpass.Column
	typ = func(s string) sqlpass.Type {
		if name, fields, ok := strings.Cut(s, "("); ok {
			return sqlpass.Type{Name: name, Fields: columns(strings.TrimSuffix(fields, ")"))}
		}
		if elem, ok := strings.CutPrefix(s, "List<"); ok {
			t := typ(strings.TrimSuffix(elem, ">"))
			t.List = true
			return t
		}
		if name, labels, ok := strings.Cut(s, "{"); ok {
			return sqlpass.Type{Name: name, Enum: true, Labels: strings.Fields(strings.TrimSuffix(labels, "}"))}
		}
		return sqlpass.Type{Name: s}
	}
	columns = func(s string) []sqlpass.Column {
		cols := []sqlpass.Column{}
		for _, col := range split(s) {
			if name, t, ok := strings.Cut(strings.TrimSpace(col), ": "); ok {
				t, joined := strings.CutSuffix(t, "??")
				base, null := strings.CutSuffix(t, "?")
				col := sqlpass.Column{Name: name, Type: typ(base), Nullable: null || joined, Joined: joined}
				if joined {
					col.Joins = []string{"t"}
				}
				cols = append(cols, col)
			}
		}
		return cols
	}
	text, tables, utility := lit.Text, []sqlpass.Table(nil), ""
	for _, w := range strings.Fields(text) {
		if name, need, _ := strings.Cut(w, ":"); name == "@utility" {
			utility, text = need, strings.Replace(text, w, "", 1)
		} else if w[0] == '@' {
			tables, text = append(tables, sqlpass.Table{Name: name[1:], Needs: strings.Fields(need), Reads: need == ""}), strings.Replace(text, w, "", 1)
		}
	}
	params, cols, _ := strings.Cut(text, "->")
	st := &sqlpass.Statement{SQL: lit.Text, Columns: columns(cols), Tables: tables, Utility: utility}
	for _, p := range strings.Split(params, ",") {
		if source, t, ok := strings.Cut(strings.TrimSpace(p), ": "); ok {
			st.Params = append(st.Params, sqlpass.Param{Source: source, Type: typ(t)})
		}
	}
	return st, nil
}

// refused checks that each program is refused once, where ‸ stands,
// with the code and a message that says what to write instead.
func refused(t *testing.T, cases [][3]string) {
	t.Helper()
	for _, c := range cases {
		src, code, fix := c[0], c[1], c[2]
		want := ""
		for i, text := range split(src) {
			if before, _, found := strings.Cut(text, "‸"); found {
				column := len([]rune(before[strings.LastIndexByte(before, '\n')+1:])) + 1
				want = fmt.Sprintf("%s:%d:%d: %s: ", fileName(i+1, text), strings.Count(before, "\n")+1, column, code)
			}
		}
		_, errs := run(t, strings.Replace(src, "‸", "", 1))
		if len(errs) != 1 || !strings.HasPrefix(errs[0].Error(), want) || !strings.Contains(errs[0].Message, fix) {
			t.Errorf("%s\n got %v\nwant %s...%s...", src, errs, want, fix)
		}
	}
}

// passes checks that each program has no error.
func passes(t *testing.T, cases ...string) {
	t.Helper()
	for _, src := range cases {
		if _, errs := run(t, src); errs != nil {
			t.Errorf("%s\n got %v, want no error", src, errs)
		}
	}
}

// Section 2: packages, imports and visibility.
func TestNames(t *testing.T) {
	passes(t,
		"package a\nimport b.PRow\nimport b.K as Kind\nimport b.So\nfun f(): PRow = PRow(1)\nfun g(): List<Kind> = Kind.entries\nfun g(k: Kind): Boolean = k == Kind.x || k == Kind.valueOf(\"x\")\nfun h(): So = So\n---\npackage b\ndata class Row(val n: Int)\ntypealias PRow = Row\nenum class Kind { x }\ntypealias K = Kind\ndata object Solo\ntypealias So = Solo",
		// A call passes over an alias its file cannot see.
		"package a\nfun f(): Int = PRow(\"x\")\n---\npackage a\ndata class Row(val n: Int)\nprivate typealias PRow = Row\n---\npackage a\nfun PRow(n: String): Int = 1",
		// A private type's constructor does not meet another file's private
		// fun through an alias, and none is compared as the JVM has it.
		"package a\nprivate data class Row(val n: Int)\nprivate typealias PRow = Row\n---\npackage a\nprivate fun PRow(n: Int): Int = n\nfun g(): Int = PRow(1)",
		"data class Row(val xs: List<Int>)\ntypealias PRow = Row\nfun PRow(xs: List<String>): Row = Row(listOf(1))",
		"data object Solo\ntypealias A = Solo\nfun Solo.hi(): Int = 1\nfun f(): Int = A.hi()",
		"sealed interface S {\n    data class Ok(val n: Int) : S\n    data object No : S\n}\ntypealias O = S.Ok\nfun f(s: S): Int = if (s is O) s.n else 0",
		"package a\nimport b.Money\nimport b.double\nimport b.rate\nfun f(m: Money): Money = double(m) * rate\n---\npackage b\ntypealias Money = Long\nfun double(m: Money): Money = m * 2\nval rate: Long = 3",
		"package a\nfun f(): Int = g()\ninternal fun g(): Int = 1\n---\npackage a\nprivate fun h(): Int = 2\nfun k(): Int = g() + h()\n---\npackage a\nprivate fun h(): Int = 3\nfun m(): Int = h()",
		"package a\nimport kogo.time.ZoneId\nfun f(s: String): List<ZoneId> = listOf(ZoneId.of(\"Zulu\"), ZoneId.of(\"UTC\"), ZoneId.of(s), ZoneId.of(\"$s+1\"))\n---\npackage kogo.time\nexternal class ZoneId\nexternal object ZoneId {\n    fun of(name: String): ZoneId\n}",
		"package a\nimport kogo.time.Stamp\nfun f(s: Stamp, xs: List<Int>): Int = s.seconds() + xs.size\n---\npackage kogo.time\nexternal class Stamp\nexternal fun Stamp.seconds(): Int",
		"package a\nimport kogo.time.Instant\nfun f(xs: List<Instant>): Instant? = xs.sortedBy { it }.maxByOrNull { it } ?: xs.minByOrNull { it } ?: xs.maxOrNull() ?: xs.minBy { it }\nfun g(ys: List<Instant?>): List<Instant?> = ys.sortedByDescending { it }\n---\npackage kogo\nexternal fun <T, R> List<T>.sortedBy(selector: (T) -> R): List<T>\nexternal fun <T, R> List<T>.sortedByDescending(selector: (T) -> R): List<T>\nexternal fun <T, R> List<T>.maxByOrNull(selector: (T) -> R): T?\nexternal fun <T, R> List<T>.minByOrNull(selector: (T) -> R): T?\nexternal fun <T> List<T>.maxOrNull(): T?\nexternal fun <T, R> List<T>.minBy(selector: (T) -> R): T\n---\npackage kogo.time\nexternal class Instant",
		"package a\nimport kogo.text.Re2\nfun f(s: String): List<Re2> = listOf(Re2(\"(?=$s)\"), Re2(s), Re2(\"[a-z]+\"))\n---\npackage kogo.text\nexternal class Re2\nexternal fun Re2(pattern: String): Re2",
		// A program's own Regex is its own, and not refused as Kotlin's.
		"data class Regex(val p: String)\nfun f(r: Regex): Regex = Regex(r.p)",
		// One table of names (spec.md 2): a file's private val is its own,
		// and the package's own val or type is meant before the prelude's.
		"private val limit: Int = 50\nfun f(): Int = limit\n---\npackage t\nprivate val limit: String = \"\"\nfun g(): String = limit",
		"data class Either(val n: Int)\nfun f(): Either = Either(1)\nval limit: Int = 50\n---\npackage kogo\nval limit: String = \"\"\n---\npackage t\nfun h(): Int = limit",
		"typealias Money = Long\ndata class P(val n: Int?, val s: String, val m: Money)\nfun f(xs: List<P>): List<P> = xs.sortedBy { it.n }.sortedBy { it.s }.sortedBy { it.m }.sortedBy { it.m < 0 }\n---\npackage kogo\nexternal fun <T, R> List<T>.sortedBy(selector: (T) -> R): List<T>",
		"fun f(s: Set<List<Int>>, xs: List<Int>, ys: Set<Int>): Set<List<Int>> = s - setOf(xs) + listOf(xs)\nfun g(ys: Set<Int>, xs: List<Int>, ns: List<Int?>): Int? = (ys + 1 - xs - ys).toList().maxOrNull() ?: ns.filterNotNull().maxOrNull()\n---\npackage kogo\nexternal class Set<out T>\nexternal fun <T> Set<T>.plus(element: T): Set<T>\nexternal fun <T> Set<T>.plus(elements: List<T>): Set<T>\nexternal fun <T> Set<T>.minus(elements: List<T>): Set<T>\nexternal fun <T> Set<T>.minus(elements: Set<T>): Set<T>\nexternal fun <T> Set<T>.minus(element: T): Set<T>\nexternal fun <T> setOf(vararg elements: T): Set<T>\nexternal fun <T> Set<T>.toList(): List<T>\nexternal fun <T> List<T?>.filterNotNull(): List<T>\nexternal fun <T> List<T>.maxOrNull(): T?",
		"package a\nimport b.twice\nfun f(): Int = 2.twice()\n---\npackage b\nfun Int.twice(): Int = this * 2",
		"package a\nimport b.Shape\nfun f(s: Shape): Int = when (s) {\n    is Shape.Dot -> 0\n    is Shape.Line -> s.length\n}\nfun g(): Shape = Shape.Line(2)\n---\npackage b\nsealed interface Shape {\n    data object Dot : Shape\n    data class Line(val length: Int) : Shape\n}",
	)
	refused(t, [][3]string{
		{"fun f(): Int = ‸g()", "unknown-name", "nothing named g is declared here, in package t or in the prelude"},
		{"fun f(x: ‸Money): Int = 1", "unknown-name", "nothing named Money"},
		{"package a\nfun f(): Int = ‸g()\n---\npackage b\nfun g(): Int = 1", "unknown-name", "add import b.g"},
		{"package a\nfun f(s: ‸Stamp): Int = 1\n---\npackage kogo.time\nexternal class Stamp", "unknown-name", "add import kogo.time.Stamp"},
		{"package a\nimport ‸b.g\n---\npackage c\nfun g(): Int = 1", "unknown-import", "no package b"},
		{"package a\nimport ‸c.h\n---\npackage c\nfun g(): Int = 1", "unknown-import", "package c declares nothing named h"},
		// Kotlin's imports, and the one Kogo has instead.
		{"package a\nimport ‸java.time.Instant\n---\npackage kogo.time\nexternal class Instant", "unknown-import", "no package java.time in Kogo: import kogo.time.Instant instead"},
		{"package a\nimport ‸kotlin.test.assertEquals\n---\npackage kogo.test\nexternal fun assertEquals(a: Int, b: Int)", "unknown-import", "no package kotlin.test in Kogo: import kogo.test.assertEquals instead"},
		{"package a\nimport ‸java.util.UUID", "unknown-import", "Uuid needs no import: remove this one and write Uuid"},
		{"package a\nimport ‸arrow.core.Either", "unknown-import", "Either needs no import: remove this one"},
		{"package a\nimport ‸arrow.core.raise.ensure", "unknown-import", "ensure needs no import: remove this one"},
		{"package a\nimport ‸kotlin.math.abs\n---\npackage kogo\nexternal fun abs(n: Long): Long", "unknown-import", "abs needs no import: remove this one"},
		{"package a\nimport ‸kotlin.math.sin\n---\npackage kogo.math\nexternal fun sin(x: Double): Double", "unknown-import", "no package kotlin.math in Kogo: import kogo.math.sin instead"},
		// Section 12: an offset ID written as a literal is outside the subset.
		{"package a\nimport kogo.time.ZoneId\nfun f(): ZoneId = ZoneId.of(‸\"+05:30\")\n---\npackage kogo.time\nexternal class ZoneId\nexternal object ZoneId {\n    fun of(name: String): ZoneId\n}", "zone-offset", "ZoneId.of takes a region name, such as Australia/Melbourne; offsets are not supported (prelude/time.kg)"},
		{"package a\nimport kogo.time.ZoneId\nfun f(): ZoneId = ZoneId.of(‸\"Z\")\n---\npackage kogo.time\nexternal class ZoneId\nexternal object ZoneId {\n    fun of(name: String): ZoneId\n}", "zone-offset", "offsets are not supported"},
		// A literal pattern is compiled by Go's regexp at check (spec.md 12).
		{"package a\nimport kogo.text.Re2\nfun f(): Re2 = Re2(‸\"a(?=b)\")\n---\npackage kogo.text\nexternal class Re2\nexternal fun Re2(pattern: String): Re2", "regex-pattern", "Go cannot read this pattern: invalid or unsupported Perl syntax: `(?=`. An Re2's pattern is RE2's, as Go reads it, not Kotlin's: write it in Go's syntax (spec 12)"},
		{"package a\nimport kogo.text.Re2\nfun f(): Re2 = Re2(‸\"\"\"(a)\\1\"\"\")\n---\npackage kogo.text\nexternal class Re2\nexternal fun Re2(pattern: String): Re2", "regex-pattern", "invalid escape sequence: `\\1`"},
		{"package a\nimport kogo.text.Re2\nfun f(): Re2 = Re2(‸\"[a A\")\n---\npackage kogo.text\nexternal class Re2\nexternal fun Re2(pattern: String): Re2", "regex-pattern", "missing closing ]: `[a A`"},
		// Kotlin's Regex is refused, naming Kogo's Re2 (spec.md 12), as a
		// call and as a type; a program's own Regex is its own.
		{"fun f(): Boolean = ‸Regex(\"a+\").matches(\"aa\")\n---\npackage kogo.text\nexternal class Re2\nexternal fun Re2(pattern: String): Re2", "kotlin-regex", "Regex is not Kogo: write Re2, with import kogo.text.Re2, whose pattern is RE2's, as Go reads it, and not Kotlin's; s.replace(regex, t) is re.replace(s, t) (spec 12)"},
		{"fun f(r: ‸Regex): Int = 1\n---\npackage kogo.text\nexternal class Re2\nexternal fun Re2(pattern: String): Re2", "kotlin-regex", "Regex is not Kogo: write Re2"},
		// Section 12: sortedBy orders by a key of these types alone.
		{"data class P(val n: Int)\nfun f(xs: List<P>): List<P> = xs.sortedBy ‸{ it }\n---\npackage kogo\nexternal fun <T, R> List<T>.sortedBy(selector: (T) -> R): List<T>", "sort-key", "this key is a P, and sortedBy orders only by an Int, a Long, a Double, a String, a Char, a Boolean or an Instant, or one of these that may be null: give it one of these, such as a field of the P (spec 12)"},
		{"enum class E { a }\nfun f(xs: List<Int>): List<Int> = xs.sortedBy(selector = ‸{ E.a })\n---\npackage kogo\nexternal fun <T, R> List<T>.sortedBy(selector: (T) -> R): List<T>", "sort-key", "this key is an E"},
		{"fun f(xs: List<List<Int>>): List<List<Int>> = xs.sortedBy ‸{ it }\n---\npackage kogo\nexternal fun <T, R> List<T>.sortedBy(selector: (T) -> R): List<T>", "sort-key", "this key is a List<Int>"},
		{"data class P(val n: Int)\nfun f(xs: List<P>): List<P> = xs.sortedByDescending ‸{ it }\n---\npackage kogo\nexternal fun <T, R> List<T>.sortedByDescending(selector: (T) -> R): List<T>", "sort-key", "this key is a P, and sortedByDescending orders only by"},
		// maxOrNull takes the largest of these, and none that may be null, as Kotlin's.
		{"enum class E { a }\nfun f(xs: List<E>): E = xs.minBy ‸{ it }\n---\npackage kogo\nexternal fun <T, R> List<T>.minBy(selector: (T) -> R): T", "sort-key", "this key is an E, and minBy orders only by an Int, a Long, a Double, a String, a Char, a Boolean or an Instant: give it one of these, such as a field of the E (spec 12)"},
		{"fun f(xs: List<Int?>): Int? = xs.minBy ‸{ it }\n---\npackage kogo\nexternal fun <T, R> List<T>.minBy(selector: (T) -> R): T", "sort-key", "this key is an Int?, and minBy orders only by an Int, a Long, a Double, a String, a Char, a Boolean or an Instant: give it a default with ?: (spec 12)"},
		{"fun f(xs: List<Long?>): Long? = xs.‸maxOrNull()\n---\npackage kogo\nexternal fun <T> List<T>.maxOrNull(): T?", "sort-key", "this list's element is a Long?, and maxOrNull finds the largest only of an Int, a Long, a Double, a String, a Char, a Boolean or an Instant: map the list to one of these first, as mapNotNull does to drop a null (spec 12)"},
		{"enum class E { a }\nfun f(xs: List<E>): E? = xs.‸maxOrNull()\n---\npackage kogo\nexternal fun <T> List<T>.maxOrNull(): T?", "sort-key", "this list's element is an E"},
		{"fun f(xs: List<Int?>): Int? = xs.‸minOrNull()\n---\npackage kogo\nexternal fun <T> List<T>.minOrNull(): T?", "sort-key", "this list's element is an Int?, and minOrNull finds the smallest only of"},
		{"enum class E { a }\nfun f(xs: List<E>): E? = xs.maxByOrNull ‸{ it }\n---\npackage kogo\nexternal fun <T, R> List<T>.maxByOrNull(selector: (T) -> R): T?", "sort-key", "this key is an E, and maxByOrNull orders only by an Int, a Long, a Double, a String, a Char, a Boolean or an Instant: give it one of these, such as a field of the E (spec 12)"},
		{"fun f(xs: List<Int?>): Int? = xs.minByOrNull ‸{ it }\n---\npackage kogo\nexternal fun <T, R> List<T>.minByOrNull(selector: (T) -> R): T?", "sort-key", "this key is an Int?, and minByOrNull orders only by"},
		{"package a\nimport kogo.time.LocalDate\nfun f(xs: List<LocalDate>): List<LocalDate> = xs.sortedBy ‸{ it }\n---\npackage kogo\nexternal fun <T, R> List<T>.sortedBy(selector: (T) -> R): List<T>\n---\npackage kogo.time\nexternal class LocalDate", "sort-key", "this key is a LocalDate, and sortedBy orders only by an Int, a Long, a Double, a String, a Char, a Boolean or an Instant, or one of these that may be null"},
		// A Set's + or - of one element that is a collection: Kotlin
		// reads it as the elements to add or remove.
		{"fun f(s: Set<List<Int>>, xs: List<Int>): Set<List<Int>> = s ‸- xs\n---\npackage kogo\nexternal class Set<out T>\nexternal fun <T> Set<T>.minus(element: T): Set<T>\nexternal fun <T> Set<T>.minus(elements: List<T>): Set<T>", "set-operand", "this is a List<Int>, and Kotlin takes a List or a Set after a Set's + or - as the elements to add or remove: write setOf(...) around it to add or remove it whole (spec 12)"},
		{"fun f(s: Set<Set<Int>>, xs: Set<Int>): Set<Set<Int>> = s.‸plus(xs)\n---\npackage kogo\nexternal class Set<out T>\nexternal fun <T> Set<T>.plus(element: T): Set<T>", "set-operand", "this is a Set<Int>"},
		{"fun f(s: Set<List<Int>?>, xs: List<Int>): Set<List<Int>?> = s ‸+ xs\n---\npackage kogo\nexternal class Set<out T>\nexternal fun <T> Set<T>.plus(element: T): Set<T>", "set-operand", "this is a List<Int>, and"},
		{"fun f(xs: List<List<Int>>, ys: List<Int>): List<List<Int>> = xs ‸+ ys\n---\npackage kogo\nexternal fun <T> List<T>.plus(elements: List<T>): List<T>", "list-operand", "this is a List<Int>, and Kotlin takes a List or a Set after a List's + as the elements to add: write listOf(...) around it to add it whole (spec 12)"},
		{"fun f(xs: List<Set<Int>>, s: Set<Int>): List<Set<Int>> = xs.‸plus(s)\n---\npackage kogo\nexternal class Set<out T>", "list-operand", "this is a Set<Int>"},
		{"package a\nimport ‸kogo.time.seconds\n---\npackage kogo.time\nexternal class Stamp\nexternal fun Stamp.seconds(): Int", "member-import", "seconds is a member, in scope wherever a value of its receiver's type is: remove this import"},
		// Section 13: only the prelude declares bindings, and an
		// external object holds funs.
		{"external ‸fun String.shout(): String", "external", "only the prelude and an application's binding files declare bindings (spec/13-bindings.md): give this a body in Kogo, or move it to a binding file under kogo -ext <dir>"},
		{"package kogo\nexternal object Zone {\n    ‸val utc: Long\n}", "external-object", "an external object holds funs only (spec/13-bindings.md): declare fun utc(): ... instead"},
		{"package a\nimport ‸c.g\n---\npackage c\nprivate fun g(): Int = 1", "not-visible", "g is private to f2.kg: remove private"},
		{"package a\nimport ‸c.g\n---\npackage c\ninternal fun g(): Int = 1", "not-visible", "g is internal to package c: remove internal"},
		{"package a\nfun f(): Int = ‸g()\n---\npackage a\nprivate fun g(): Int = 1", "not-visible", "g is private to f2.kg"},
		{"package a\nfun f(x: ‸P): Int = 1\n---\npackage a\nprivate data class P(val n: Int)", "not-visible", "P is private to f2.kg"},
		{"package a\nimport c.P\nfun f(): P = ‸P(1)\n---\npackage c\ndata class P internal constructor(val n: Int)", "not-visible", "P's constructor is internal to package c"},
		// copy builds a value as the constructor does, and needs what it needs.
		{"package a\nimport c.P\nimport c.make\nfun f(): P = make().‸copy(n = 2)\n---\npackage c\ndata class P internal constructor(val n: Int)\nfun make(): P = P(1)", "not-visible", "P's constructor is internal to package c"},
		{"data class P(val n: Int)\n‸typealias P = Int", "duplicate", "package t already declares P at f1.kg:2: rename one"},
		{"typealias Cents = Long\n---\npackage t\n\n‸typealias Cents = Long", "duplicate", "package t already declares Cents at f1.kg:2: rename one"},
		{"val n: Int = 1\n---\npackage t\n‸val n: Int = 2", "duplicate", "already declares n"},
		{"data class Area(val n: Int)\n---\npackage t\n‸private data class Area(val code: String)", "duplicate", "already declares Area"},
		{"private val n: Int = 1\n---\npackage t\n‸val n: Int = 2", "duplicate", "already declares n"},
		{"val n: Int = 1\n---\npackage t\nprivate ‸val n: Int = 2", "duplicate", "already declares n"},
		{"private val n: Int = 1\nprivate ‸val n: Int = 2", "duplicate", "already declares n"},
		{"private val n: Int = 1\n---\npackage t\nprivate val n: Int = 2\nprivate ‸val n: Int = 3", "duplicate", "already declares n"},
		// A name is written bare, an import names a top-level name, and
		// an extension is imported by its own.
		{"package a\nfun f(): Int = ‸b.g()\n---\npackage b\nfun g(): Int = 1", "unknown-name", "a package is not written in code: import b.g and write g"},
		{"package a\nfun f(): Int = ‸b.O.Ok(1).n\n---\npackage b\nsealed interface O {\n    data class Ok(val n: Int) : O\n}", "unknown-name", "import b.O and write O.Ok"},
		{"package a\nimport ‸b.Shape.Dot\n---\npackage b\nsealed interface Shape {\n    data object Dot : Shape\n}", "unknown-import", "no package b.Shape: import b.Shape and write Shape.Dot"},
		{"package a\nfun f(): Int = 2.‸twice()\n---\npackage b\nfun Int.twice(): Int = this * 2", "unknown-name", "an Int has no function twice: add import b.twice"},
		{"package a\nfun f(): Int = 2.‸twice()\n---\npackage b\nfun String.twice(): String = this\n---\npackage c\nfun Int.twice(): Int = this * 2", "unknown-name", "an Int has no function twice: add import c.twice"},
		// A typealias builds a value and names a constant where it names
		// a type alone, as in Kotlin (spec.md 3.5).
		{"data class Box<T>(val v: T)\ntypealias IntBox = Box<Int>\nfun f(): IntBox = ‸IntBox(1)", "unknown-name", "IntBox is a typealias, which builds a value only where it names a data class and nothing more, no type argument and no ?: write Box, the type's own name"},
		{"data class Row(val n: Int)\ntypealias NRow = Row?\nfun f(): NRow = ‸NRow(1)", "unknown-name", "write Row, the type's own name"},
		{"data class Row(val n: Int)\ntypealias PRow = Row\n‸fun PRow(n: Int): Int = n", "duplicate", "the constructor of PRow takes these parameter types: rename this fun"},
		{"data class Row(val n: Int)\nprivate typealias PRow = Row\n---\nprivate ‸fun PRow(n: Int): Int = n", "duplicate", "the constructor of PRow takes these parameter types: rename this fun"},
		{"data class Row private constructor(val n: Int)\n---\nprivate typealias PRow = Row\nprivate ‸fun PRow(n: Int): Int = n", "duplicate", "the constructor of PRow takes these parameter types"},
		{"data class Row(val n: Int)\n‸internal typealias PRow = Row\nfun PRow(n: Long): Int = 1", "internal", "PRow is internal and a public PRow"},
		{"fun f(): String = ‸K.x.name\n---\nprivate enum class K { x }", "not-visible", "K is private to f2.kg"},
		{"fun f(): String = ‸PK.valueOf(\"x\").name\n---\nprivate enum class K { x }\ntypealias PK = K", "not-visible", "K is private to f2.kg"},
		{"fun f(): String = ‸PK.x.name\n---\nenum class K { x }\nprivate typealias PK = K", "not-visible", "PK is private to f2.kg"},
		{"fun f(): Int = ‸PRow(1).n\n---\ndata class Row private constructor(val n: Int)\ntypealias PRow = Row", "not-visible", "Row's constructor is private to f2.kg"},
		{"sealed interface S {\n    data class Ok(val n: Int) : S\n}\nfun f(s: S): Boolean = s is ‸O\n---\nprivate typealias O = S.Ok", "not-visible", "O is private to f2.kg"},
		{"sealed interface S {\n    data class Ok(val n: Int) : S\n}\ntypealias A = S\nfun f(): S = A.‸Ok(1)", "unknown-name", "A has no function Ok"},
		{"package a\nfun f(): Int = ‸PRow(1).n\n---\npackage b\ndata class Row(val n: Int)\ntypealias PRow = Row", "unknown-name", "PRow is not in scope: add import b.PRow"},
		{"package a\nfun f(): Int = ‸PRow(1).n\n---\npackage a\ndata class Row(val n: Int)\nprivate typealias PRow = Row", "not-visible", "PRow is private to f2.kg"},
		{"package a\nfun f(x: ‸b.P): Int = 1\n---\npackage b\ndata class P(val n: Int)", "unknown-name", "a package is not written in code: import b.P and write P"},
		{"package a\nimport b.g\nimport ‸c.g\n---\npackage b\nfun g(): Int = 1\n---\npackage c\nfun g(): Int = 2", "duplicate", "g is already imported from package b"},
		// Section 6: the scope functions that do not exist.
		{"fun f(x: Int): Int = x.‸apply { 1 }", "kotlin-scope-function", "name the value and call it"},
		{"fun f(x: Int?): Int = ‸requireNotNull(x) { \"none\" }", "kotlin-not-null-assertion", "requireNotNull is not Kogo: write x ?: error(\"why\"), or assertNotNull(x) in a test file"},
		{"fun f(x: Int?): Int = ‸checkNotNull(x)", "kotlin-not-null-assertion", "checkNotNull is not Kogo: write x ?: error(\"why\")"},
		{"fun f(x: Int): Int? = x.‸takeUnless { it > 1 }", "kotlin-scope-function", "use takeIf"},
		// Section 14: the prelude has no nullable receiver.
		{"fun f(s: String?): Boolean = s.‸isNullOrBlank()", "nullable-receiver", "isNullOrBlank is not Kogo: write x == null || x.isBlank()"},
		{"fun f(xs: List<Int>?): List<Int> = xs.‸orEmpty()", "nullable-receiver", "orEmpty is not Kogo: write x ?: emptyList()"},
	})
	// A hint names only an import Kogo has.
	for src, want := range map[string]string{
		"package a\nimport java.time.OffsetDateTime\n---\npackage kogo.time\nexternal class Instant":          "there is no package java.time",
		"package a\nimport kotlin.test.assertIs\n---\npackage kogo.test\nexternal fun assertTrue(b: Boolean)": "there is no package kotlin.test",
	} {
		if _, errs := run(t, src); len(errs) != 1 || errs[0].Message != want {
			t.Errorf("%s\n got %v, want %s alone", src, errs, want)
		}
	}
}

// Section 2: import ... as gives a declaration another name in the
// file, for its type, constructor, constants and variants; and an
// import does not hide what the file's own package declares.
func TestImportAs(t *testing.T) {
	rows := "\n---\npackage b\ndata class Area(val id: Int, val label: String)\nenum class Tone { warm, cold }\nsealed interface O {\n    data class Ok(val n: Int) : O\n}\nfun g(): Int = 1\nval limit: Int = 2"
	passes(t,
		"package a\nimport b.Area as AreaRow\ndata class Area(val label: String)\nfun f(r: AreaRow): Area = Area(r.label)\nfun h(): AreaRow = AreaRow(1, \"x\")"+rows,
		"package a\nimport b.Tone as T\nimport b.O as Out\nimport b.g as bg\nimport b.limit as cap\nfun f(o: Out): T = when (o) {\n    is Out.Ok -> T.warm\n}\nfun h(): Int = bg() + cap + Out.Ok(1).n"+rows,
		"package a\nimport kogo.Either as KogoEither\ndata class Either(val n: Int)\nfun f(e: Either): KogoEither<String, Int> = e.n.right()",
		// A fun of the package's own name is one more candidate.
		"package a\nimport b.g\nfun g(n: Int): Int = n\nfun f(): Int = g() + g(1)"+rows,
	)
	refused(t, [][3]string{
		{"package a\nimport ‸b.Area\ndata class Area(val label: String)" + rows, "own-import", "package a declares Area, which this import would hide: give the import another name, import b.Area as Other, or rename one"},
		{"package a\nimport ‸b.limit\ntypealias limit = Int" + rows, "own-import", "package a declares limit"},
		{"package a\nimport ‸b.g as Area\nval Area: Int = 1" + rows, "own-import", "package a declares Area"},
		{"package a\nimport ‸a.Area\n---\npackage a\ndata class Area(val n: Int)", "own-import", "Area is package a's own, which needs no import: remove this import"},
		{"package a\nimport c.g\nimport ‸b.g\n---\npackage c\nfun g(n: Int): Int = n" + rows, "duplicate", "g is already imported from package c: give one another name, import b.g as Other"},
		{"package a\nimport b.g\nimport ‸b.g" + rows, "duplicate", "b.g is imported twice: remove this import"},
		{"package a\nimport b.Area as g\nimport ‸b.g" + rows, "duplicate", "g is already imported from package b"},
		{"package a\nimport b.g\nimport ‸b.Area as g" + rows, "duplicate", "g is already imported from package b"},
		{"package a\nimport b.Area as R\nfun f(): R = ‸Area(1, \"x\")" + rows, "unknown-name", "Area is not in scope"},
		{"package a\nimport b.Area as R\ndata class Area(val label: String)\nfun f(r: R?): Area? = ‸r" + rows, "type-mismatch", "this is a b.Area? where a a.Area? is wanted"},
	})
}

// A whole-number literal inside an argument is what the parameter wants
// in Kotlin, which tries an import before the file's own fun and that
// before the prelude's, so another candidate that differs by Int and
// Long may be the one it calls (spec.md 5.2). The first ten rows are
// DEV-2223's cases, a call of each.
func TestLiteralInArgument(t *testing.T) {
	src := func(far, own, call string) string {
		return "package a\nimport b.g\n" + own + "\nfun <T> same(v: T): T = v\nfun f(n: Int, x: Long, s: String): String = " + call + "\n---\npackage b\ntypealias Cents = Long\n" + far
	}
	const long, int = "fun g(x: Long): String = \"far\"", "fun g(x: Int): String = \"own\""
	const either = "bind that argument to a val first, or rename one of fun g(x: Int): String; fun g(x: Long): String"
	passes(t,
		src(long, int, "g(n) + g(x) + g(1L + 2L) + g(n + n) + g(x + 1)"),
		src(long, int, "\"${max(n + 1, 2)} ${max(x + 1, 2)}\"")+"\n---\npackage kogo\nexternal fun max(a: Int, b: Int): Int\nexternal fun max(a: Long, b: Long): Long", // the prelude's own pair
		src("fun g(x: List<Long>, k: String): String = k", "fun g(x: List<Int>, k: Int): String = \"\"", "g(listOf(1), n)"),
		src(long, int, "g(if (s == \"\") n else n)"),
		src("fun g(x: Long, k: Long): String = \"\"", int+"\nfun g(x: Int, k: () -> Int): String = \"\"", "g(1 + 2) { 3 }"),
	)
	refused(t, [][3]string{
		{src("fun g(xs: List<Long>): String = \"far\"", "fun g(xs: List<Int>): String = \"own\"", "‸g(listOf(1, 2))"), "ambiguous-call", "bind that argument to a val first, or rename one of fun g(xs: List<Int>): String; fun g(xs: List<Long>): String"},
		{src(long, int, "‸g(1 + 2)"), "ambiguous-call", either},
		{src(long, int, "‸g(same(1))"), "ambiguous-call", either},
		{src("fun g(xs: Map<String, Long>): String = \"far\"", "fun g(xs: Map<String, Int>): String = \"own\"", "‸g(mapOf(\"a\" to 1))"), "ambiguous-call", ""},
		{src("fun g(xs: List<Long?>): String = \"far\"", "fun g(xs: List<Int?>): String = \"own\"", "‸g(listOf(1, null))"), "ambiguous-call", ""},
		{src("data class g(val xs: List<Long>)", "fun g(xs: List<Int>): String = \"own\"", "\"${‸g(listOf(1, 2))}\""), "ambiguous-call", ""},
		{src(long, "fun String.take(n: Long): String = \"own\"", "s.‸take(if (n > 0) 1 else 2)") + "\n---\npackage kogo\nexternal fun String.take(n: Int): String", "ambiguous-call", ""},
		{src("fun g(c: Cents): String = \"far\"", int, "‸g(100 * 5)"), "ambiguous-call", ""},
		{src(long, int, "‸g(x = 1 + 2)"), "ambiguous-call", either},
		{src("fun g(x: Long, k: Int = 0): String = \"far\"", int, "‸g(1 + 2)"), "ambiguous-call", ""},
		// A parameter that takes more than the other's.
		{src("fun g(x: Long?): String = \"far\"", int, "‸g(1 + 2)"), "ambiguous-call", ""},
		// Beside an argument that fits both, and a lambda, still read.
		{src("fun g(x: Long, k: String): String = k", "fun g(x: Int, k: String): String = k", "‸g(1 + 2, s)"), "ambiguous-call", ""},
		{src("fun g(x: Long, k: () -> Int): String = \"\"", "fun g(x: Int, k: () -> Int): String = \"\"", "‸g(1 + 2) { 3 }"), "ambiguous-call", ""},
		{src("fun <T> g(x: Long, k: T): String = \"\"", "fun g(x: Int, k: () -> Int): String = \"\"", "‸g(1 + 2) { 3 }"), "ambiguous-call", ""},
		// An Int that both take, beside the one they differ by.
		{src("fun g(p: Pair<Int, Long>): String = \"far\"", "fun g(p: Pair<Int, Int>): String = \"own\"", "‸g(n to 1)"), "ambiguous-call", ""},
		// A literal that a lambda in the argument returns.
		{src("fun g(xs: List<() -> Long>): String = \"far\"", "fun g(xs: List<() -> Int>): String = \"own\"", "‸g(listOf({ 1 }))"), "ambiguous-call", ""},
		{src("fun g(k: () -> Long): String = \"far\"", "fun g(k: () -> Int): String = \"own\"", "‸g(same({ 1 }))"), "ambiguous-call", ""},
		// A function whose parameter the literal settles.
		{src("fun g(k: (Long) -> String): String = \"far\"", "fun g(k: (Int) -> String): String = \"own\"\nfun <T> eater(v: T): (T) -> String = { \"e\" }", "‸g(eater(1))"), "ambiguous-call", ""},
	})
	if _, errs := run(t, src("fun g(x: Long, k: () -> Int): String = \"\"", "fun g(x: Int, k: () -> Int): String = \"\"", "g(1 + 2) { none }")); len(errs) != 2 {
		t.Errorf("the lambda's own error is not told: %v", errs)
	}
}

// An imported val that holds a function is called before the file's
// own fun; an import that also has a receiver-less fun of its name is
// refused, since Kotlin calls that fun only where it fits (spec.md
// 5.2). An extension of the import's is no such fun.
func TestImportedInvoke(t *testing.T) {
	g := "\n---\npackage g\nval gate: (Long) -> Boolean = { it > 0L }\n"
	passes(t,
		"package a\nimport g.gate\nfun gate(v: Long): Boolean = false\nfun f(): Boolean = gate(1L)"+g+"fun Long.gate(): Boolean = false",
		"package a\nimport g.gate\nfun gate(v: Long): Boolean = false\ndata class H(val gate: Long)\nfun H.f(): Boolean = gate(gate)"+g,
	)
	refused(t, [][3]string{
		{"package a\nimport g.gate\nfun gate(v: Long): Boolean = false\nfun f(): Boolean = ‸gate(1L)" + g + "fun gate(v: Long, w: Long): Boolean = false", "ambiguous-call", "package g declares both fun gate and val gate, and Kotlin calls the val where the fun's parameters do not fit: rename one"},
	})
}

// A program's file is not the prelude's for claiming its package, and
// a program's package is not kogo, or under kogo or kogox (spec.md 2).
func TestBindingsOnlyInPrelude(t *testing.T) {
	for src, want := range map[string][]string{
		"package kogo\nexternal class Box\n":   {"kogo-package", "external"},
		"package kogo.time\nval n: Int = 1\n":  {"kogo-package"},
		"package kogox.scan\nval n: Int = 1\n": {"kogo-package"},
		"package shop.kogo\nval n: Int = 1\n":  nil,
	} {
		f, err := syntax.Parse("p.kg", []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		_, errs := Check(nil, []*syntax.File{f}, nil)
		var got []string
		for _, e := range errs {
			got = append(got, e.Code)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s\n got %v, want %v", src, errs, want)
		}
	}
}

// Section 2: packages do not import each other, directly or through
// others. One error for each group, at its shortest cycle.
func TestImportCycles(t *testing.T) {
	passes(t,
		"package a\nimport b.g\nfun f(): Int = g()\n---\npackage b\nfun g(): Int = 1",
		"package a\nimport a.g\nfun f(): Int = g()\n---\npackage a\nfun g(): Int = 1",
	)
	tie := "package a\nimport ‸c.h\nimport b.g\nfun f(): Int = 1\n---\npackage b\nimport a.f\nfun g(): Int = 1\n---\npackage c\nimport a.f\nfun h(): Int = 1"
	refused(t, [][3]string{
		{"package a\nimport ‸b.g\nimport b.h\nfun f(): Int = g() + h()\n---\npackage b\nimport a.f\nfun g(): Int = 1\nfun h(): Int = 2\nfun k(): Int = f()",
			"import-cycle", "packages import each other: f1.kg:2 in a imports b.g, b.h; f2.kg:2 in b imports a.f; move what one package takes from another into a package both may import"},
		// The cycle runs through an import with as, to package b.
		{"package a\nimport ‸b.g as bg\nfun f(): Int = bg()\n---\npackage b\nimport a.f\nfun g(): Int = 1\nfun k(): Int = f()", "import-cycle", ": f1.kg:2 in a imports b.g;"},
		{"package a\nimport ‸b.g\nfun f(): Int = 1\n---\npackage b\nimport c.h\nfun g(): Int = 1\n---\npackage c\nimport a.f\nfun h(): Int = 1",
			"import-cycle", ": f1.kg:2 in a imports b.g; f2.kg:2 in b imports c.h; f3.kg:2 in c imports a.f;"},
		// a takes from c and b, both of which take from a: of the two
		// cycles, the one whose imports come first is told.
		{tie, "import-cycle", ": f1.kg:2 in a imports c.h; f3.kg:2 in c imports a.f;"},
		// A ring of three that holds a cycle of two: the two is told.
		{"package a\nimport b.g\nfun f(): Int = 1\n---\npackage b\nimport ‸c.h\nfun g(): Int = 1\n---\npackage c\nimport a.f\nimport b.g\nfun h(): Int = 1",
			"import-cycle", ": f2.kg:2 in b imports c.h; f3.kg:3 in c imports b.g;"},
	})
	_, errs := run(t, "package a\nimport b.g\nfun f(): Int = 1\n---\npackage b\nimport a.f\nfun g(): Int = 1\n---\npackage c\nimport d.k\nfun h(): Int = 1\n---\npackage d\nimport c.h\nfun k(): Int = 1")
	if len(errs) != 2 || !strings.HasPrefix(errs[0].Error(), "f1.kg:2:8: import-cycle") || !strings.HasPrefix(errs[1].Error(), "f3.kg:2:8: import-cycle") {
		t.Errorf("two separate cycles: got %v, want an error at each", errs)
	}
}

// A kogox file is the prelude's for overloads: two that differ only in
// a lambda's result resolve by it, as sumOf's do (spec.md 5.2, 12).
func TestKogoxOverloads(t *testing.T) {
	pre, err := prelude.Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, pkg := range []string{"kogo.sums", "kogox.sums"} {
		var files []*syntax.File
		for _, src := range []string{
			"package " + pkg + "\nexternal fun total(f: (Int) -> Int): Int\nexternal fun total(f: (Int) -> Long): Long\n",
			"package app\nimport " + pkg + ".total\nfun f(): Long = total { it.toLong() }\nfun g(): Int = total { it }\n",
		} {
			f, err := syntax.Parse(pkg+".kg", []byte(src))
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, f)
		}
		if _, errs := Check(append(slices.Clip(pre), files[0]), files[1:], nil); len(errs) > 0 {
			t.Errorf("%s: %v", pkg, errs)
		}
	}
}

// Imports rank in the order the files were given, not by name, and a
// program's file in a package of the prelude's is on a cycle like any.
func TestImportCyclesAgainstPrelude(t *testing.T) {
	pre, err := prelude.Files()
	if err != nil {
		t.Fatal(err)
	}
	check := func(files ...string) []*syntax.Error {
		var program []*syntax.File
		for i := 0; i < len(files); i += 2 {
			f, err := syntax.Parse(files[i], []byte(files[i+1]))
			if err != nil {
				t.Fatal(err)
			}
			program = append(program, f)
		}
		_, errs := Check(pre, program, nil)
		return errs
	}
	errs := check("z.kg", "package b\nimport a.f\nfun g(): Int = 1", "a.kg", "package a\nimport b.g\nfun f(): Int = 1")
	if len(errs) != 1 || !strings.HasPrefix(errs[0].Error(), "z.kg:2:8: import-cycle") {
		t.Errorf("given z.kg first: got %v, want the error in z.kg", errs)
	}
	errs = check("a.kg", "package a\nimport kogo.time.Instant\nfun f(): Int = 1", "t.kg", "package kogo.time\nimport a.f\nfun g(): Int = 1")
	if !slices.ContainsFunc(errs, func(e *syntax.Error) bool { return e.Code == "import-cycle" }) {
		t.Errorf("a cycle through kogo.time: got %v, want an import-cycle", errs)
	}
}

// randomString is Kogo's own, imported from kogo.text, and its String
// goes wherever a String does (prelude/text.kg).
func TestRandomString(t *testing.T) {
	preludeCases(t, [][2]string{
		{"import kogo.text.randomString\ndata class S(val token: String)\nfun f(n: Int): Boolean {\n    val s = S(randomString(n))\n    return \"${randomString(2)}\".length + s.token.length > 0 && randomString(1) != \"a\"\n}\nfun g(): String = randomString(20).let { it + it }", ""},
		{"import kogo.text.randomString\nfun f(): Int = randomString(1)", "t.kg:3:16: type-mismatch: this is a String where an Int"},
		{"import kogo.text.randomString\nfun f(): String = randomString(\"1\")", "t.kg:3:32: type-mismatch: this is a String where an Int"},
	})
}

// randomDigits is Kogo's own as randomString is (prelude/text.kg).
func TestRandomDigits(t *testing.T) {
	preludeCases(t, [][2]string{
		{"import kogo.text.randomDigits\nfun f(n: Int): Boolean = randomDigits(n).length == n && randomDigits(6) != \"004217\"", ""},
		{"import kogo.text.randomDigits\nfun f(): Int = randomDigits(6)", "t.kg:3:16: type-mismatch: this is a String where an Int"},
	})
}

// Every name of Kogo's own is imported: each used without its import is
// refused with the import to write (doc/design.md, principle 3, point 6).
func TestOwnNamesImported(t *testing.T) {
	preludeCases(t, [][2]string{
		{"fun f(): Uuid = newId()", "t.kg:2:17: unknown-name: newId is not in scope: add import kogo.id.newId"},
		{"fun f(): String = randomString(40)", "t.kg:2:19: unknown-name: randomString is not in scope: add import kogo.text.randomString"},
		{"fun f(): String = randomDigits(6)", "t.kg:2:19: unknown-name: randomDigits is not in scope: add import kogo.text.randomDigits"},
		{"data class P(val hours: Decimal)", "t.kg:2:25: unknown-name: Decimal is not in scope: add import kogo.sql.Decimal"},
	})
}

// kogo.time's layout is a plain function imported by name, and its
// example, read as Go reads it, holds only the pieces prelude/time.kg lists,
// at least one, and none its first argument's type lacks. Each limit
// has a case that fails it and, beside it, one that passes.
func TestLayout(t *testing.T) {
	pre, err := prelude.Files()
	if err != nil {
		t.Fatal(err)
	}
	head := "package t\nimport kogo.time.LocalDate\nimport kogo.time.LocalTime\nimport kogo.time.ZonedDateTime\nimport kogo.time.layout\nfun f(z: ZonedDateTime, d: LocalDate, t: LocalTime, s: String): String = "
	for _, c := range [][3]string{
		{`layout(z, "02 January 2006 - 03:04 pm") + layout(d, "Monday, Jan 02") + layout(t, "3:04:05 PM")`},
		{`layout(z, "Mon 2 Jan 06 15:04:05 pm MST -07:00 -0700 -07") + layout(d, "1/2/2006, _2006 Jan.") + "Top 5 for ${layout(d, "2 Jan")}"`},
		{`layout(z, ‸s)`, "layout-literal", "a string literal with no template in it"},
		{`layout(z, ‸"02 Jan $s")`, "layout-literal", "put any words in a template around the call"},
		{`layout(z, ‸"dd MMM yyyy")`, "layout-empty", `Go's reference layout, the moment Monday 2 January 2006, 3:04:05 pm, MST, -0700 written the way the answer should look, as "02 Jan 2006"`},
		{`layout(d, ‸"")`, "layout-empty", `as "02 Jan 2006"`},
		{`layout(d, ‸"Top 5 for 2 Jan")`, "layout-word", `"T" is no piece of layout's example`},
		{`layout(t, ‸"15:4")`, "layout-word", `"4" is no piece`},
		{`layout(d, ‸"Janet 2")`, "layout-word", `"J" is no piece`},
		{`layout(d, ‸"Janpm 2")`, "layout-word", `"J" is no piece`},
		{`layout(d, ‸"2 Jan, Ünter")`, "layout-word", `"Ü" is no piece`},
		{`layout(d, ‸"_2 Jan")`, "layout-word", `"_2" is no piece`},
		{`layout(d, ‸"__2006")`, "layout-word", `"__2" is no piece`},
		{`layout(d, ‸"002 2006")`, "layout-word", `"0" is no piece`},
		{`layout(z, ‸"15:04:05.000")`, "layout-word", `"0" is no piece`},
		{`layout(z, ‸"02 Jan -07:00:00")`, "layout-word", `put the words in a template around the call`},
		{`layout(d, ‸"02 Jan 15:04")`, "layout-kind", "a LocalDate has no time, and 15 in layout's example writes one"},
		{`layout(d, ‸"02 Jan MST")`, "layout-kind", "a LocalDate has no zone, and MST"},
		{`layout(t, ‸"15:04 Jan")`, "layout-kind", "a LocalTime has no date, and Jan"},
		{`layout(t, ‸"15:04 -0700")`, "layout-kind", "a LocalTime has no zone, and -0700"},
		{`layout(example = ‸"02 Jan 15:04", at = d)`, "layout-kind", "a LocalDate has no time"},
		{"package t\nimport kogo.time.ZonedDateTime\nfun f(z: ZonedDateTime): String = ‸layout(z, \"2 Jan\")", "unknown-name", "add import kogo.time.layout"},
		{`z.‸layout("2 Jan")`, "unknown-name", "a ZonedDateTime has no function layout: the ones Kogo has are declared in prelude/time.kg"},
	} {
		src := head + c[0]
		if strings.HasPrefix(c[0], "package") {
			src = c[0]
		}
		before, _, _ := strings.Cut(src, "‸")
		want := fmt.Sprintf("t.kg:%d:%d: %s: ", strings.Count(before, "\n")+1, len([]rune(before[strings.LastIndexByte(before, '\n')+1:]))+1, c[1])
		f, err := syntax.Parse("t.kg", []byte(strings.Replace(src, "‸", "", 1)))
		if err != nil {
			t.Fatal(err)
		}
		_, errs := Check(pre, []*syntax.File{f}, nil)
		if c[1] == "" && errs != nil || c[1] != "" && (len(errs) != 1 || !strings.HasPrefix(errs[0].Error(), want) || !strings.Contains(errs[0].Message, c[2])) {
			t.Errorf("%s\n got %v\nwant %s...%s", c[0], errs, want, c[2])
		}
	}
}

// kogo.time's moment takes a string literal, with no template in it,
// that Go reads as RFC 3339, and refuses any other at kogo check
// with a message that shows a text Go reads (prelude/time.kg).
func TestMoment(t *testing.T) {
	head := "import kogo.time.Instant\nimport kogo.time.moment\nfun f(text: String): Instant = "
	shown := `as moment("2025-07-31T14:01:00Z") or moment("2016-05-01T00:00:00+10:00") (prelude/time.kg)`
	preludeCases(t, [][2]string{
		{head + `moment("2025-07-31T14:01:00Z")`, ""},
		{head + `moment("2016-05-01T00:00:00+10:00")`, ""},
		{head + `moment("2025-02-30T00:00:00Z")`, "t.kg:4:39: moment-text: Go cannot read this as RFC 3339 (day out of range): write a date, a time to the second and an offset, " + shown},
		{head + `moment(text)`, "t.kg:4:39: moment-literal: moment takes its text as a string literal with no template in it, " + shown},
		{head + `moment("2025-07-31T14:01Z")`, `t.kg:4:39: moment-text: Go cannot read this as RFC 3339 (cannot read "Z" where it expects ":"): write a date, a time to the second and an offset, ` + shown},
		{head + `listOf(text).map(::moment).first()`, `t.kg:4:51: moment-literal: ::moment would take its text when the program runs, and moment takes a string literal: call moment("2025-07-31T14:01:00Z") where the instant is wanted (prelude/time.kg)`},
	})
}

// toString is Int's, Long's, Double's and Decimal's, as prelude/kogo.kg
// and prelude/sql.kg declare it, and no other built-in type's.
func TestNumberToString(t *testing.T) {
	preludeCases(t, [][2]string{
		{"import kogo.sql.Decimal\nfun f(n: Long): String = n.toString()\nfun g(n: Int, d: Double, m: Decimal): String = n.toString() + d.toString() + m.toString()", ""},
		{"data class P(val a: Int)\nfun f(p: P): String = p.toString() + p.a.toString()", ""},
		{"fun f(b: Boolean): String = b.toString()", "t.kg:2:31: no-overload: no toString on a Boolean fits this call with (): the candidates are fun Int.toString()"},
		{"fun f(b: Boolean): Long = b.toLong()", "t.kg:2:29: no-overload: no toLong on a Boolean fits this call with (): the candidates are fun Int.toLong(): Long; fun Double.toLong(): Long"},
	})
}

// A message says "an" before a type whose name begins with a vowel
// sound, and "a" before the rest (decls.go errorf).
func TestArticles(t *testing.T) {
	preludeCases(t, [][2]string{
		{"import kogo.time.Instant\nfun f(n: Int): Instant = n", "t.kg:3:26: type-mismatch: this is an Int where an Instant is wanted"},
		{"import kogo.time.Instant\nimport kogo.time.ZonedDateTime\nfun f(z: ZonedDateTime): Instant = z", "t.kg:4:36: type-mismatch: this is a ZonedDateTime where an Instant is wanted"},
	})
}

// joinToString takes a lambda giving each element's String, which a
// List<String> alone may leave out (prelude/kogo.kg).
func TestJoinToString(t *testing.T) {
	preludeCases(t, [][2]string{
		{"fun f(ns: List<Long>): String = ns.joinToString(\",\")", "t.kg:2:36: no-overload: no joinToString fits this call with (String): the candidates are fun List<String>.joinToString(separator: String): String; fun <T> List<T>.joinToString("},
	})
}

// preludeCases checks each case's source, after "package t", against
// the real prelude: it passes when the case wants "", and otherwise
// gives one error that starts with what the case wants.
func preludeCases(t *testing.T, cases [][2]string) {
	t.Helper()
	pre, err := prelude.Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		f, err := syntax.Parse("t.kg", []byte("package t\n"+c[0]))
		if err != nil {
			t.Fatal(err)
		}
		_, errs := Check(pre, []*syntax.File{f}, nil)
		if c[1] == "" && errs != nil || c[1] != "" && (len(errs) != 1 || !strings.HasPrefix(errs[0].Error(), c[1])) {
			t.Errorf("%s\n got %v\nwant %q", c[0], errs, c[1])
		}
	}
}

// Section 3: the types, the number rules and what each declaration
// may hold.
func TestTypes(t *testing.T) {
	passes(t,
		"typealias Cents = Long\nval zero: Cents = 0\nfun f(a: Cents, n: Int): Cents = a * n / 100 - -1\nfun g(a: Cents): Boolean = a == 0L && a < 1 && 1 <= a\nfun h(a: Cents?): Cents = a ?: 0\nfun k(): Cents { return 0 }",
		"fun f(a: Double, n: Int): Double = a * n.toDouble() + 1.5",
		"fun f(c: Char, s: String, b: Boolean, u: Unit): String = \"$s $b ${f(c, s, !b, Unit)}\" + \"\"\"raw\"\"\"",
		"typealias Pairs<T> = List<Pair<T, T>>\nfun f(ps: Pairs<Int>): Pair<Int, Int> = ps.first()",
		"fun f(t: Triple<Int, String, Long>): Long {\n    val (a, b, c) = t\n    return a + b.length + c\n}\nfun g(): List<Long> = listOf(Triple(1, \"x\", 2L)).map { (_, b, c) -> c + b.length }",
		// Any number of _ stand in one block, as in Kotlin.
		"fun f(t: Triple<Int, String, Long>): Long {\n    val (_, _, c) = t\n    return c\n}\nfun g(): List<Long> = listOf(Triple(1, \"x\", 2L)).map { (_, _, c) -> c }",
		"data class P(val a: Int, val b: String)\nfun f(p: P, q: Pair<Int, String>): Int {\n    val (_, x) = p\n    val (_, y) = q\n    return x.length + y.length\n}",
		"val a: String = \"\"\ndata class P(val a: Int, val b: Int = a * 2, val c: List<Int> = listOf(a, b))\nfun f(): Int = P(1).b + P(c = listOf(), a = 2).c.size",
		"data class G<T>(val item: T, val items: List<T> = listOf(item))\nfun f(): List<String> = G(\"a\").items",
		"data class P(val a: Int, val b: String = \"\")\nfun f(p: P): P = p.copy(b = p.toString())\nfun g(p: P): Int {\n    val (a, b) = p\n    return a + b.length\n}\nfun h(): Boolean = P(1) == P(b = \"x\", a = 2)",
		"enum class E { a, b }\nfun f(e: E): String = e.name + E.a.name\nfun g(): List<E> = E.entries\nfun h(s: String): E = E.valueOf(value = s)",
		"interface I<K> {\n    val label: String\n    fun card(key: K): Int\n}\ndata class D(override val label: String, val n: Int) : I<Int> {\n    override fun card(key: Int): Int = key + n + label.length\n}\ninterface J {\n    fun size(): Int\n}\ndata object O : J {\n    override fun size(): Int = 0\n}\nfun f(i: I<Int>, d: D, j: J): Int = i.card(1) + d.card(2) + i.label.length + j.size() + O.size()",
		// An out type parameter is given back: in a val, a result, a list, a lambda's parameter.
		"sealed interface B<out T> {\n    val all: List<T>\n    fun each(f: (T) -> Unit): B<T>\n}",
		"sealed interface S<out T>\ndata class A<T>(val v: T) : S<T>\ndata object B : S<Nothing>\nfun f(c: Boolean): S<Int> = if (c) A(1) else B\nfun g(c: Boolean): Int {\n    val s = if (c) A(1) else B\n    return when (s) {\n        is A -> s.v\n        B -> 0\n    }\n}",
		"fun f(g: (Int, String) -> Long, h: (() -> Unit)?): Long = g(1, \"\")",
		// A value fits a wider type: T? for T, and through an out parameter.
		"fun f(xs: List<Int>, m: Map<String, Int>): Map<String, Int?> = g(xs, m)\nfun g(xs: List<Int?>, m: Map<String, Int?>): Map<String, Int?> = m",
		// A minus is taken with its literal; a Long's digits stand alone.
		"val min: Int = -2147483648\nval big: Long = 3000000000L\nval wide: Long = -3000000000\nval low: Long = -9223372036854775807L",
		"interface I {\n    fun card(key: Int): Int\n}\nfun <T> card(i: I, key: T, n: Int = 0): T = key",
	)
	refused(t, [][3]string{
		// Section 3.2: only a sealed interface holds types, its variants.
		{"interface GoogleMaps {\n    ‸data class Place(val id: String)\n}", "nested-type", "declare Place at the top level"},
		{"sealed interface O {\n    data class Ok(val id: Int) : O\n    ‸data class Note(val text: String)\n}", "nested-type", "O.Note is not a variant of O"},
		{"interface I {\n    ‸typealias N = Int\n}", "nested-type", "a typealias is declared at the top level"},
		{"fun f(n: Int): Long = ‸n", "type-mismatch", "this is an Int where a Long is wanted: write .toLong()"},
		{"fun f(xs: List<Int>): List<Long> = ‸xs", "type-mismatch", "this is a List<Int> where a List<Long> is wanted: write each Int in it as a Long, with .toLong() where it is made"},
		{"fun f(m: Map<String, List<Int?>>): Map<String, List<Long?>> = ‸m", "type-mismatch", "write each Int in it as a Long, with .toLong() where it is made"},
		{"fun f(n: Long): Int = ‸n", "type-mismatch", "write .toInt()"},
		{"fun f(): Double = ‸1", "type-mismatch", "this is an Int where a Double is wanted: write .toDouble()"},
		{"fun f(a: Long): Boolean = a ‸== 0", "type-mismatch", "== compares a Long with an Int, which are never equal: write the literal with L"},
		{"fun f(a: Long, d: Double): Double = a ‸* d", "number-mix", "* mixes a Long with a Double: write .toDouble()"},
		{"fun f(n: Int, d: Double): Boolean = d ‸< n", "number-mix", "< mixes a Double with an Int: write .toDouble()"},
		{"fun f(n: Int, s: String): Int = n + ‸s", "type-mismatch", "+ takes a number here, and this is a String"},
		{"fun f(s: String): Int = ‸-s", "type-mismatch", "- takes a number"},
		{"fun f(s: String): String = s + ‸1", "type-mismatch", "this is an Int where a String is wanted"},
		{"fun f(a: Boolean, b: Boolean): Boolean = a ‸< b", "no-overload", "not defined for a Boolean: no binding declares compareTo for it"},
		{"fun f(n: Int): Boolean = n ‸!in 5", "no-overload", "not defined for an Int: no binding declares contains for it"},
		{"fun f(s: String, n: Int): Boolean = s ‸== n", "type-mismatch", "== compares a String with an Int, which are never equal"},
		{"fun f(n: Int): Boolean = ‸n && true", "type-mismatch", "this is an Int where a Boolean is wanted"},
		{"fun f(xs: ‸List): Int = 1", "type-arguments", "List takes 1 type arguments, and 0 are written"},
		{"‸typealias A = List<A>", "type-arguments", "typealias A names itself"},
		{"data class P(val a: Int)\nfun f(): P = P(‸\"x\")", "type-mismatch", "this is a String where an Int is wanted"},
		{"data class P(val a: Int, val b: Int = 0)\nfun f(): P = ‸P(b = 1)", "arguments", "P needs an argument for a"},
		{"data class P(val a: Int)\nfun f(p: P): P = p.‸copy(c = 1)", "arguments", "copy has no parameter named c"},
		{"data class P(val a: Int)\nfun f(p: P): Int {\n    ‸val (a, b) = p\n    return a\n}", "destructure", "2 names are written for a P, which has 1 parts"},
		{"fun f(): Int {\n    ‸val (a, b, c, d) = Triple(1, \"x\", 2L)\n    return a\n}", "destructure", "4 names are written for a Triple<Int, String, Long>, which has 3 parts: only a data class, a Pair and a Triple come apart"},
		{"fun f(t: Pair<Int, Long>): Long {\n    val (_, c) = t\n    return ‸_ + c\n}", "underscore", "_ stands for a value that is not read: give it a name to read it"},
		{"fun f(): List<Int> = listOf(1 to 2).map { (_, b) -> ‸_ + b }", "underscore", "_ stands for a value that is not read"},
		{"data class P(val a: Int = ‸\"x\")", "type-mismatch", "this is a String where an Int is wanted"},
		// A default reads only the parameters before it, as kotlinc
		// does, ahead of a top-level val of a later one's name (DEV-1792).
		{"val b: Int = 1\ndata class P(val a: Int = ‸b, val b: Int = 0)", "uninitialized", "b is declared after a, and a default reads only the parameters before it, as in Kotlin: move b before a"},
		{"val a: Int = 1\ndata class P(val a: Int = ‸a + 1)", "uninitialized", "a's default reads a itself"},
		{"val b: Int = 1\nfun f(a: Int = ‸b, b: Int = 0): Int = a", "uninitialized", "move b before a"},
		{"fun b(): Int = 1\ndata class P(val a: Int = ‸b(), val b: () -> Int = { 0 })", "uninitialized", "move b before a"},
		{"fun b(): Int = 1\nfun f(a: Int = ‸b(), b: () -> Int = { 0 }): Int = a", "uninitialized", "move b before a"},
		{"data class P(val a: Int)\nfun f(p: P): Int = p.‸b", "unknown-name", "a P has no property b"},
		{"enum class E { a, b }\nfun f(): E = E.‸c", "unknown-name", "E has no constant c: its constants are a, b"},
		{"enum class E { a }\nfun f(): E = ‸E", "not-a-value", "E is a type, not a value"},
		{"enum class E { a }\nfun f(): E = ‸E()", "not-callable", "only a data class is made by calling its name"},
		{"enum class E { a }\nfun f(): E = E.valueOf(‸1)", "type-mismatch", "this is an Int where a String is wanted"},
		{"enum class E { a }\nfun f(): E = E.‸values().first()", "unknown-name", "E has no function values"},
		{"interface I { val label: String }\n‸data class D(val n: Int) : I", "override", "D implements I: give its constructor override val label: String"},
		{"interface I { val label: String }\n‸data object O : I", "override", "a data object has no constructor to give val label: make O a data class, or label a fun in I"},
		{"sealed interface B<out T> {\n    fun put(‸value: T): B<T>\n}", "variance", "T is out in B, so a B gives a T back and takes none (spec.md 3.2): remove out, or make put an extension of B<T>"},
		{"sealed interface B<out T> {\n    ‸fun each(): (T) -> Unit\n}", "variance", "make each an extension of B<T>"},
		{"sealed interface B<out T> {\n    ‸val keys: Map<T, Int>\n}", "variance", "T is out in B"},
		{"interface I { fun card(key: Int): Int }\n‸data class D(val n: Int) : I", "override", "D implements I: give it override fun card(key: Int): Int"},
		{"interface I<K> { fun card(key: K): Int }\ndata class D(val n: Int) : I<Int> {\n    override ‸fun card(key: String): Int = 1\n}", "override", "this does not match I<Int>: write override fun card(key: Int): Int"},
		{"interface I\ndata class D(val n: Int) : I {\n    override ‸fun card(): Int = 1\n}", "override", "no interface of D declares fun card(): Int"},
		{"interface I\ndata class D(‸override val n: Int) : I", "override", "no interface of D declares a val n of this type: remove override"},
		{"data class P(val n: Int)\ndata class D(val n: Int) : ‸P", "override", "P is not an interface"},
		{"sealed interface S\n---\npackage t\ndata object O : ‸S", "override", "S is sealed: declare its variant O in f1.kg"},
		{"fun f(m: Map<String, Int>): Map<String?, Int> = ‸m", "type-mismatch", "this is a Map<String, Int> where a Map<String?, Int> is wanted"},
		{"‸val n = 1", "val-type", "a top-level val states its type: val n: Type"},
		{"data class P(val n: Int)\nfun f(p: P?): Int = p.‸n", "nullable", "this P? may be null: write ?.n, or test it for null first"},
		{"fun big(): Int = ‸3000000000", "number-range", "past an Int's range, where Kotlin reads it as a Long (spec.md 3): write 3000000000L"},
		{"fun big(): Double = ‸3000000000", "number-range", "write 3000000000L"},
		{"fun big(x: Long): Boolean = x == ‸3000000000", "number-range", "write 3000000000L"},
		{"val n: Int = ‸-2147483649", "number-range", "write -2147483649L"},
		{"val n: Long = ‸9223372036854775808L", "number-range", "past a Long's range"},
		{"val n: Long = ‸-9223372036854775808", "number-range", "even after a minus"},
		{"interface I {\n    ‸fun <T> card(key: T): Int\n}", "interface-fun", "make card a top-level fun that takes the value"},
		{"interface I {\n    fun card(‸key: Int = 0): Int\n}", "interface-fun", "state key at each call, or add a top-level fun that does"},
		{"interface Texty {\n    ‸fun string(): String\n}", "go-name", "fun string() with no parameter becomes Go's String method"},
		{"interface I {\n    ‸fun String(): String\n}", "go-name", "fun String() with no parameter becomes Go's String method"},
	})
	// Where a second type argument differs too, the number's advice would not be all of it.
	if _, errs := run(t, "fun f(m: Map<String, Int>): Map<Int, Long> = m"); len(errs) != 1 || errs[0].Message != "this is a Map<String, Int> where a Map<Int, Long> is wanted" {
		t.Errorf("got %v, want the plain type-mismatch alone", errs)
	}
}

// A value that holds a function is not compared (spec.md 3), where the
// type shows one: Kotlin compares functions by reference, Go not at all.
func TestFunctionEquality(t *testing.T) {
	rule := "data class Rule(val name: String, val test: (Int) -> Boolean)\n"
	passes(t,
		"data class P(val n: Int, val next: P?, val all: List<P>)\nfun f(a: P, b: P?): Boolean = a == b || b != null",
		"fun f(g: (() -> Unit)?): Boolean = g == null",
		"fun f(g: (() -> Unit)?): Int = when (g) {\n    null -> 1\n    else -> 2\n}",
		"interface I { val n: Int }\nfun f(a: I, b: I): Boolean = a == b",
	)
	refused(t, [][3]string{
		{"fun f(g: (Int) -> Boolean): Boolean = g ‸== g", "function-equality", "== compares a (Int) -> Boolean, a function, which is never compared: compare a name kept beside it"},
		{"fun f(a: List<() -> Unit>): Boolean = a ‸== a", "function-equality", "== compares a List<() -> Unit>, which holds a function, which is never compared"},
		{rule + "fun f(r: Rule, o: Rule): Int = when (r) {\n    ‸o -> 1\n    else -> 2\n}", "function-equality", "this when compares a Rule, and Rule's property test holds a function"},
		{"interface I { val f: () -> Unit }\nfun f(a: I, b: I): Boolean = a ‸== b", "function-equality", "I's property f"},
		{rule + "fun f(r: Rule): Boolean = r ‸!= r", "function-equality", "!= compares a Rule, and Rule's property test holds a function, which is never compared: compare the other properties"},
		{rule + "sealed interface S {\n    data object A : S\n    data class B(val r: Rule) : S\n}\nfun f(s: S): Boolean = s ‸== S.A", "function-equality", "compares a S, and Rule's property test"},
		{rule + "fun f(a: List<Rule>, b: List<Rule>): Boolean = a ‸== b", "function-equality", "compares a List<Rule>, and Rule's property test"},
		{rule + "fun f(a: Rule?, b: Rule): Boolean = a ‸== b", "function-equality", "compares a Rule?, and Rule's property test"},
		{rule + "fun f(a: Pair<String, Rule>, b: Pair<String, Rule>): Boolean = a ‸== b", "function-equality", "Rule's property test"},
		{"data class N(val next: N?, val f: () -> Unit)\nfun f(a: N): Boolean = a ‸== a", "function-equality", "N's property f"},
		// java.time's adjuster is a function, so Kotlin compares it by identity.
		{"import kogo.time.TemporalAdjuster\nfun f(a: TemporalAdjuster, b: TemporalAdjuster): Boolean = a ‸== b\n---\npackage kogo.time\nexternal class TemporalAdjuster", "function-equality", "== compares a TemporalAdjuster, which Kotlin compares by identity, not by the DayOfWeek it was made from: compare those"},
	})
}

// Nor is a ByteArray, which Kotlin compares by identity (spec.md 3):
// it is named, passed, held and counted, and nothing else.
func TestByteArray(t *testing.T) {
	file := "data class File(val name: String, val data: ByteArray)\n"
	passes(t, file+"fun f(a: ByteArray, b: ByteArray?): File? = if (b == null) File(\"a\", a) else null",
		"fun f(a: ByteArray?): Int = a?.size ?: 0")
	refused(t, [][3]string{
		{"fun f(a: ByteArray, b: ByteArray): Boolean = a ‸== b", "bytes-equality", "== compares a ByteArray, which Kotlin compares by identity, not by its bytes: compare the other properties, or what the bytes were made from"},
		{file + "fun f(a: File, b: File): Boolean = a ‸!= b", "bytes-equality", "!= compares a File, and File's property data holds a ByteArray, which Kotlin compares by identity"},
		{file + "fun f(a: List<File?>, b: List<File?>): Boolean = a ‸== b", "bytes-equality", "File's property data holds a ByteArray"},
		{"fun f(a: ByteArray): Int = a‸[0]", "no-overload", "this operator is not defined for a ByteArray"},
		{"fun f(a: ByteArray?): String = \"x ${‸a}\"", "bytes-text", "a ByteArray? in a template is written as Kotlin writes its identity, [B@ and a number that changes every run: write a name or a size kept beside it"},
	})
}

// No String is made of a Char, which may be half of a surrogate pair
// that no String holds (spec.md 3): each way the checker sees.
func TestCharText(t *testing.T) {
	pre, err := prelude.Files()
	if err != nil {
		t.Fatal(err)
	}
	ok, fix := "fun f(s: String): String = s.filter { it != 'a' }.padStart(3, '0') + \"${s.map { it == ' ' }}${'$'}\"", " makes a String of a Char, and a Char may be half of a surrogate pair, which no String holds: build the text from the String the Char came from, with replace, filter, take or substring (spec 3)"
	for _, c := range [][3]string{
		{"t.kg", ok, ""},
		{"t.kg", "fun f(value: String): String = value.map { when (it) { '&' -> \"&amp;\"; else -> \"$it\" } }.joinToString(\"\")", "t.kg:2:82: char-text: a Char in a template" + fix},
		{"t.kg", "fun f(value: String): String = value.map { c -> \"\".padStart(1, c) }.joinToString(\"\")", "t.kg:2:64: char-text: a Char as padStart's padChar" + fix},
		{"t.kg", "fun f(s: String, c: Char): String = s.padStart(3, padChar = c)", "t.kg:2:61: char-text: a Char as padStart's padChar"},
		{"t.kg", "fun f(c: Char?): String = \"${c}\"", "t.kg:2:30: char-text: a Char? in a template"},
		{"t.kg", "fun f(s: String): String = \"${s.map { it }.toSet()}\"", "t.kg:2:49: char-text: a Set<Char> in a template"},
		{"t.kg", "fun f(m: Map<Char, Int>): String = \"$m\"", "t.kg:2:38: char-text: a Map<Char, Int> in a template"},
		{"t.kg", "fun f(c: Char): String = \"${1 to c}\"", "t.kg:2:31: char-text: a Pair<Int, Char> in a template"},
		{"t.kg", "data class D(val n: Int, val c: Char)\nfun f(d: List<D>): String = \"$d\"", "t.kg:3:31: char-text: a List<D> in a template (D's property c)"},
		{"t.kg", "data class D(val c: Char)\nfun f(d: D): String = d.toString()", "t.kg:3:25: char-text: a D by toString() (D's property c)"},
		{"t.kg", "fun f(c: Char): String = c.toString()", "t.kg:2:28: char-text: a Char by toString()"},
		{"t.kg", "fun f(s: String): String = s.map { it }.joinToString(\"\")", "t.kg:2:41: char-text: a List<Char> by joinToString()"},
		{"t.kg", "fun f(c: Char): String = \"a\" + c", "t.kg:2:32: char-text: a Char where a String is wanted"},
		{"t.kg", "fun f(c: Char): String = c + \"a\"", "t.kg:2:28: char-text: a Char before +"},
		{"t.kg", "fun f(c: Char) = require(c == 'a') { \"$c\" }", "t.kg:2:40: char-text: a Char in a template"},
		{"t.kg", "fun f(c: Char): Nothing = error(c)", "t.kg:2:33: char-text: a Char where a String is wanted"},
	} {
		f, err := syntax.Parse(c[0], []byte("package t\n"+c[1]))
		if err != nil {
			t.Fatal(err)
		}
		_, errs := Check(pre, []*syntax.File{f}, nil)
		if c[2] == "" && errs != nil || c[2] != "" && (len(errs) != 1 || !strings.HasPrefix(errs[0].Error(), c[2])) {
			t.Errorf("%s\n got %v\nwant %q", c[1], errs, c[2])
		}
	}
}

// Nor is an Re2, as Kotlin compares a Regex by identity (spec.md 14).
func TestRegexEquality(t *testing.T) {
	re := "\n---\npackage kogo.text\nexternal class Re2\nexternal fun Re2(pattern: String): Re2\nexternal class MatchResult"
	rule := "import kogo.text.Re2\nimport kogo.text.MatchResult\ndata class Rule(val name: String, val re: Re2)\n"
	passes(t, rule+"fun f(a: Rule, b: Re2?): Boolean = a.name == \"x\" && b != null && \"$b\" == \"a+\""+re)
	refused(t, [][3]string{
		{rule + "fun f(): Boolean = Re2(\"a+\") ‸== Re2(\"a+\")" + re, "regex-equality", "== compares a Re2, which Kotlin compares by identity, not by its pattern: compare the patterns, as strings"},
		{rule + "fun f(a: Rule, b: Rule): Boolean = a ‸!= b" + re, "regex-equality", "!= compares a Rule, and Rule's property re holds a Re2"},
		{rule + "fun f(a: List<Rule>, b: List<Rule>): Boolean = a ‸== b" + re, "regex-equality", "Rule's property re holds a Re2"},
		{rule + "fun f(a: MatchResult?, b: MatchResult?): Boolean = a ‸== b" + re, "regex-equality", "== compares a MatchResult?, which Kotlin compares by identity, not by its groupValues: compare those"},
	})
}

// Nor is a handle, which Kotlin compares by identity (spec.md 3).
func TestHandleEquality(t *testing.T) {
	env := "data class Env(val name: String, val clock: Clock)\n"
	clock := "\n---\npackage kogo.time\nexternal class Clock"
	passes(t, "fun f(db: Db?): Boolean = db == null")
	refused(t, [][3]string{
		{"fun f(a: Db, b: Db): Boolean = a ‸== b", "handle-equality", "== compares a Db, which Kotlin compares by identity, not by what it holds: compare the other properties"},
		{"import kogo.time.Clock\n" + env + "fun f(a: Env, b: Env): Boolean = a ‸!= b" + clock, "handle-equality", "!= compares an Env, and Env's property clock holds a Clock"},
		{"import kogo.mail.Smtp\nfun f(a: Smtp, b: Smtp): Boolean = a ‸== b\n---\npackage kogo.mail\nexternal class Smtp", "handle-equality", "== compares a Smtp, which Kotlin compares by identity"},
	})
}

// A handle has no text, in a template or by toString() (spec.md 3).
func TestHandleText(t *testing.T) {
	http := "\n---\npackage kogo.http\nexternal class Http"
	refused(t, [][3]string{
		{"import kogo.http.Http\nfun f(h: Http): String = \"${‸h}\"" + http, "handle-text", "a Http in a template has no text: a Http is a handle, not a value, so write what it answers, or the other properties"},
		{"import kogo.http.Http\nfun f(h: List<Http>): String = \"$‸h\"" + http, "handle-text", "a List<Http> in a template has no text, which holds a Http: a Http is a handle"},
		{"import kogo.time.Clock\nfun f(c: Clock): String = \"$‸c\"\n---\npackage kogo.time\nexternal class Clock", "handle-text", "a Clock in a template has no text: a Clock is a handle"},
		{"fun f(d: Db?): String = \"db $‸d\"", "handle-text", "a Db? in a template has no text: a Db is a handle"},
		{"data class Call(val tx: Tx, val n: Int)\nfun f(c: List<Call>): String = \"$‸c\"", "handle-text", "a List<Call> in a template has no text, and Call's property tx holds a Tx: a Tx is a handle"},
		{"data class Call(val tx: Tx, val n: Int)\nfun f(c: Call): String = c.‸toString()", "handle-text", "a Call in toString() has no text, and Call's property tx holds a Tx"},
	})
}

// Section 4: absence and narrowing.
func TestNarrowing(t *testing.T) {
	passes(t,
		// Each test narrows a name where its outcome is known.
		"fun f(x: Int?, y: Int?): Int = if (x != null && y != null) x + y else 0",
		"fun f(x: Int?): Int = if (x == null) 0 else x",
		"fun f(x: Int?): Int = if (x == null || x < 0) 0 else x",
		"fun f(x: Int?): Int = if (!(x == null)) x else 0",
		"fun f(x: Int?): Boolean = x != null && x > 0",
		"fun f(x: Int?): Int = when {\n    x == null -> 0\n    else -> x\n}",
		"fun f(x: Int?): Int = when (x) {\n    null -> 0\n    else -> x\n}",
		// And for the rest of the block when the other branch cannot finish.
		"fun f(x: Int?): Int {\n    if (x == null) return 0\n    return x\n}",
		"fun f(x: Int?): Int {\n    if (x != null) {\n    } else {\n        error(\"none\")\n    }\n    return x\n}",
		"fun f(x: Int?): Int {\n    x ?: return 0\n    return x\n}",
		"fun f(xs: List<Int?>): Int {\n    var n = 0\n    for (x in xs) {\n        if (x == null) continue\n        n += x\n    }\n    return n\n}",
		// A lambda's parameter narrows; a safe call's lambda has the value.
		"fun f(xs: List<Int?>): List<Int> = xs.map { if (it != null) it else 0 }",
		"fun f(x: Int?): Int = x?.let { it + 1 } ?: 0",
		"fun f(x: Int?): Int = (x ?: error(\"none\")) + 1",
		"fun f(x: Int?): Int {\n    x ?: error(\"none\")\n    return x + 1\n}",
		"sealed interface S {\n    data class A(val n: Int) : S\n    data object B : S\n}\nfun f(s: S?): Int = if (s is S.A) s.n else 0\nfun g(s: S): Int {\n    if (s is S.B) return 0\n    return 1\n}",
		// x !is T is !(x is T), and narrows as it does.
		"sealed interface S {\n    data class A(val n: Int) : S\n    data object B : S\n}\nfun f(s: S): Int? {\n    if (s !is S.A) return null\n    return s.n\n}\nfun g(s: S): Int = if (s !is S.A) 0 else s.n",
		// A path of properties read from a name narrows as the name does.
		"data class P(val n: Int?)\nfun f(p: P): Int = if (p.n != null) p.n else 0",
		"data class P(val n: Int?)\nfun f(p: P): Int = if (p.n == null || p.n < 0) 0 else p.n",
		"data class P(val n: Int?)\nfun f(p: P, q: P): Int = if (p.n != null && q.n != null) p.n + q.n else 0",
		"data class P(val n: Int?)\nfun f(p: P): Int = when (p.n) {\n    null -> 0\n    else -> p.n\n}",
		"data class P(val n: Int?)\nfun f(p: P): Int {\n    if (p.n == null) return 0\n    return p.n + 1\n}",
		"data class P(val n: Int?)\nfun f(p: P?): Int = if (p != null && p.n != null) p.n else 0",
		"data class P(val n: Int?)\nfun f(ps: List<P>): List<Int> = ps.map { if (it.n != null) it.n else 0 }",
		"data class P(val n: Int?)\nfun P.f(): Int = if (this.n != null) this.n else 0",
		"data class P(val n: Int?)\ndata class Q(val p: P?)\nfun f(q: Q): Int = if (q.p != null && q.p.n != null) q.p.n else 0",
		"sealed interface S {\n    data class A(val n: Int) : S\n    data object B : S\n}\ndata class H(val s: S)\nfun f(h: H): Int = if (h.s is S.A) h.s.n else 0",
	)
	refused(t, [][3]string{
		{"fun f(): Int = ‸null", "type-mismatch", "this is a Nothing? where an Int is wanted"},
		{"fun f(x: Int?): Int = ‸x", "type-mismatch", "it may be null, so test it first, or give the value to use instead with ?:"},
		{"fun f(x: Int?): Int = ‸x + 1", "nullable", "this Int? may be null: test it for null first, or give the value to use instead with ?:"},
		{"fun f(s: String?): String = ‸s + \"\"", "nullable", "this String? may be null"},
		{"fun f(x: Int?): Int = if (x != null) 0 else ‸x", "type-mismatch", "this is an Int? where an Int is wanted"},
		{"fun f(x: Int?, y: Int?): Int = if (x != null || y != null) ‸x else 0", "type-mismatch", "this is an Int? where an Int is wanted"},
		// A var never narrows, nor what may differ at its next read,
		// nor does require; each says which and why.
		{"fun f(a: Int?): Int {\n    var x = a\n    if (x != null) return ‸x\n    return 0\n}", "type-mismatch", "this is an Int? where an Int is wanted: x is a var, which may change, so no test narrows it (spec.md 4): bind it to a val and test that, or give the value to use instead with ?:"},
		{"data class P(val n: Int?)\nfun f(a: P): Int {\n    var p = a\n    return if (p.n != null) ‸p.n else 0\n}", "type-mismatch", "this is an Int? where an Int is wanted: in p.n, p is a var, which may change, so no test narrows it"},
		{"data class P(val n: Int?)\nval P.m: Int?\n    get() = n\nfun f(p: P): Int = if (p.m != null) ‸p.m else 0", "type-mismatch", "this is an Int? where an Int is wanted: p.m is an extension val, read anew each time, so no test narrows it (spec.md 4): bind it to a val and test that"},
		{"data class P(val n: Int?)\nfun g(): P = P(1)\nfun f(): Int = if (g().n != null) ‸g().n else 0", "type-mismatch", "in g().n, g() is a call's result, which may differ at each call, so no test narrows it"},
		{"data class P(val n: Int?)\ndata class Q(val p: P?)\nfun f(q: Q): Int = if (q.p?.n != null) ‸q.p?.n else 0", "type-mismatch", "q.p?.n has ?. in it, so no test narrows it"},
		{"interface I {\n    val n: Int?\n}\nfun f(i: I): Int = if (i.n != null) ‸i.n else 0", "type-mismatch", "i.n is an interface's val, which an override may give a getter, so no test narrows it"},
		{"data class P(val n: Int?)\nfun P.f(): Int = if (n != null) ‸n else 0", "type-mismatch", "this is an Int? where an Int is wanted: n is a member of this written bare, so no test narrows it (spec.md 4): write this.n, or give the value to use instead with ?:"},
		{"interface I {\n    val n: Int?\n}\nfun I.f(): Int = if (n != null) ‸n else 0", "type-mismatch", "this is an Int? where an Int is wanted: n is an interface's val, which an override may give a getter, so no test narrows it (spec.md 4): bind it to a val and test that"},
		// Nor does an Either's value, Arrow's property.
		{"fun f(e: Either<String, Int?>): Int = if (e is Either.Right && e.value != null) ‸e.value else 0", "type-mismatch", "this is an Int? where an Int is wanted: e.value is an Either's value, which Kotlin does not narrow, so no test narrows it (spec.md 4): bind it to a val and test that"},
		{"val top: Int? = null\nfun f(): Int = if (top != null) ‸top else 0", "type-mismatch", "this is an Int? where an Int is wanted: top is a top-level val, and only a local val or a parameter narrows, so no test narrows it (spec.md 4): bind it to a val and test that"},
		{"data class P(val n: Int?)\nval top: P = P(1)\nfun f(): Int = if (top.n != null) ‸top.n else 0", "type-mismatch", "this is an Int? where an Int is wanted: in top.n, top is a top-level val, and only a local val or a parameter narrows, so no test narrows it"},
		{"sealed interface S {\n    data class A(val n: Int) : S\n    data object B : S\n}\nfun g(): S = S.B\nfun h(a: S.A): Int = a.n\nfun f(): Int = if (g() is S.A) h(‸g()) else 0", "type-mismatch", "this is a S where a S.A is wanted: g() is a call's result, which may differ at each call, so no test narrows it (spec.md 4): bind it to a val and test that"},
		{"data class P(val n: Int?)\nval P.m: Int?\n    get() = n\nfun f(p: P): Int = if (p.m != null) p.‸m + 1 else 0", "nullable", "this Int? may be null: p.m is an extension val, read anew each time, so no test narrows it"},
		{"fun f(x: Int?): Int {\n    require(x != null) { \"none\" }\n    return ‸x\n}", "type-mismatch", "this is an Int? where an Int is wanted"},
		// The narrowing ends with the block that the test rules.
		{"fun f(x: Int?): Int {\n    if (x != null) {\n        val y = x + 1\n    }\n    return ‸x\n}", "type-mismatch", "this is an Int? where an Int is wanted"},
		{"interface I\ndata class D(val n: Int) : I\nfun f(i: I): Boolean = i is ‸D", "is-variant", "is tests for a variant of a sealed interface, and this value is an I"},
		{"sealed interface S\ndata object A : S\ndata object O\nfun f(s: S): Boolean = s is ‸O", "is-variant", "O is not a variant of S: its variants are A"},
	})
}

// Of a List's two forms of +, the collection's is tried first and its
// operand read as it wants (spec.md 5.2): a widened map is typed as the
// wanted List, an untyped emptyList() is settled, and an element whose
// reading against the List failed is read again with one Var a lambda.
func TestRanked(t *testing.T) {
	src := "fun f(xs: List<Int?>, ys: List<Int>, x: Int, c: Boolean): List<Int?> = xs + ys.map { it } + x.let { it } + emptyList() + if (c) ys else listOf()\n---\npackage kogo\nexternal fun <T> List<T>.plus(elements: List<T>): List<T>"
	info, errs := run(t, src)
	if errs != nil {
		t.Fatalf("%s\n%v", src, errs)
	}
	for n, t2 := range info.Types {
		if c, ok := n.(*syntax.Call); ok && info.Calls[c] != nil && info.Calls[c].Func.Name == "map" && t2.String() != "List<Int?>" {
			t.Errorf("ys.map { it } is a %s, want a List<Int?>", t2)
		}
	}
	for n, vs := range info.Vars {
		if _, ok := n.(*syntax.Lambda); ok && len(vs) != 1 {
			t.Errorf("a lambda at %d:%d declares %d Vars, want 1", n.At().Line, n.At().Column, len(vs))
		}
	}
}

// Section 5: functions, type arguments (5.1) and overloads (5.2).
func TestCalls(t *testing.T) {
	passes(t,
		// 5.1: the receiver, the plain arguments, the wanted type, then
		// each lambda, settle a type parameter in that order.
		"fun f(xs: List<Int>): List<String> = xs.map { \"$it\" }",
		"fun f(): List<Int?> = listOf(1, null)",
		"fun f(): List<Long> = emptyList()\nfun g(): List<Long> = listOf<Long>(1, 2)\nfun h(xs: List<Long>?): List<Long> = xs ?: emptyList()",
		"fun f(): Int = emptyList<Int>().size + listOf(1).map { it }.first()",
		// The left of ?: settles a call's on its right.
		"fun f(xs: List<Long>?): Int {\n    val ys = xs ?: emptyList()\n    return ys.size + (xs ?: emptyList()).size\n}",
		// but not one with a lambda argument, whose lambda settles it.
		"sealed interface S {\n    data class A(val v: Long) : S\n    data class B(val v: Long) : S\n}\nfun <R> make(block: () -> R): R = block()\nfun f(a: S.A?, b: S.B): S {\n    val s = a ?: make { b }\n    return s\n}",
		"fun <T> twice(use: (T) -> Int, make: () -> T): Int = use(make())\nfun f(): Int = twice({ x: String -> x.length }, { \"\" })",
		"fun <T> firstOr(items: List<T>, fallback: T): T = if (items.size > 0) items.first() else fallback\nfun f(xs: List<Long>): Long = firstOr(xs, 0L) + firstOr(emptyList<Long>(), 0L)",
		"sealed interface S<out T> {\n    data class A<T>(val v: T) : S<T>\n    data object B : S<Nothing>\n}\nfun f(): List<S<Int>> = listOf(S.A(1), S.B)",
		// 5.2: the count, the names and the types choose; then what one lambda returns.
		"fun g(a: Int): Int = a\nfun g(a: String): Int = 0\nfun g(a: Int, b: Int): Int = a + b\nfun f(): Int = g(1) + g(\"\") + g(1, 2)",
		"fun g(a: Int): Int = a\nfun g(b: String): Int = 0\nfun f(): Int = g(b = \"\")",
		"fun g(a: Long): Long = a\nfun g(a: String): Long = 0\nfun f(): Long = g(1) + g(-1)",
		"fun f(xs: List<String>): Long = xs.sumOf { it.length } + xs.sumOf { 1L }",
		// Of the lambda's fits, the narrowest: a String gives a String.
		"fun f(s: String): Int = s.ifEmpty { \"x\" }.length + (s.ifEmpty { null } ?: \"\").length",
		// Types of one name in two packages are not the same type.
		"package a\ndata class Foo(val n: Int)\n---\npackage b\ndata class Foo(val n: Int)\n---\npackage t\nimport a.Foo\nfun g(x: Foo): Int = 1\n---\npackage t\nimport b.Foo\nfun g(x: Foo): Int = 2",
		"fun g(a: Long, b: Int = 2, c: () -> Int): Long = a + b + c()\nfun f(): Long = g(1) { 3 } + g(1, c = { 3 }) + g(a = 1, b = 2, c = { 3 })",
		"fun Int.double(): Int = this * 2\nval Int.half: Int\n    get() = this / 2\nfun Int.f(): Int = double() + half + 1.double() + 2.half",
		"fun f(xs: List<Int>): Int {\n    fun inner(n: Int): Int = if (n > 0) inner(n - 1) else xs.size\n    return inner(3)\n}",
		"fun g(n: Int): Int = n\nfun f(xs: List<Int>): List<Int> {\n    val h: (Int) -> Int = ::g\n    val k = { a: Int, b: Int -> a + b }\n    return xs.map(h).map { k(it, 1) }.zip(xs).map { (a, b) -> a + b }.map { n -> n }\n}",
		"fun f(): String = Text.of(1)",
		"val Int.half: Int\n    get() = this / 2\nval Long.half: Long\n    get() = this / 2\nfun f(a: Int, b: Long): Long = a.half + b.half",
		"data class D(val step: (Int) -> Int)\nval twice: (Int) -> Int = { it * 2 }\nfun D.f(): Int = step(1) + twice(2) + this.step(3)",
		"data class D(val step: (Int) -> Int)\nfun f(d: D?): Int? = d?.step(1)",
		// this's interface fun comes before an extension of its name.
		"interface I {\n    fun cost(n: Long): Long\n}\ndata class D(val k: Long) : I {\n    override fun cost(n: Long): Long = n * k\n}\nfun D.cost(n: Long): Long = n\nfun D.total(): Long = cost(1L) + this.cost(2L)",
		"fun <T> List<T>.second(): T = this[1]\nfun <T> pick(xs: List<T>, n: Int): T = if (n == 1) xs.second() else pick(xs, n - 1)",
	)
	refused(t, [][3]string{
		// The three rows of the table in 5.1.
		{"fun f(): Int {\n    val xs = ‸emptyList()\n    return 1\n}", "type-arguments", "nothing settles emptyList's type parameter T: write its type arguments, emptyList<...>"},
		{"fun f(): Int = ‸listOf(1, \"a\").size", "no-common-type", "the arguments that settle T are Int, String, which have no common type: there is no Any"},
		{"fun <T> twice(use: (T) -> Int, make: () -> T): Int = use(make())\nfun f(): Int = twice({ ‸x -> 1 }, { \"\" })", "lambda-parameters", "nothing settles the type of x before this lambda is read: state it, as { x: Type -> ... }"},
		{"fun <T> twice(use: (T) -> Int, make: () -> T): Int = use(make())\nfun f(): Int = twice(‸{ 1 }, { \"\" })", "lambda-parameters", "nothing settles the type of it"},
		{"fun f(): Int = ‸emptyList<Int, Int>().size", "type-arguments", "emptyList has 1 type parameters: write all of its type arguments, or none"},
		// A literal is an Int unless a Long is expected of it, and the
		// arguments settle T before the type the result must have.
		{"fun f(): List<Long> = ‸listOf(1, 2)", "type-mismatch", "this is a List<Int> where a List<Long> is wanted"},
		{"fun f(n: Long): List<Long> = ‸listOf(n, 2)", "no-common-type", "the arguments that settle T are Long, Int, which have no common type: write each Int as a Long, as 1L or n.toLong()"},
		{"fun f(a: Int, b: Long?): List<Long?> = ‸listOf(a, b)", "no-common-type", "the arguments that settle T are Int, Long?, which have no common type: write each Int as a Long, as 1L or n.toLong()"},
		{"fun f(c: Boolean): Int {\n    val x = ‸if (c) 1 else \"a\"\n    return 1\n}", "no-common-type", "the values here are Int, String, which have no common type: state the type the result must have"},
		{"fun f(n: Long?): Long {\n    val x = n ‸?: 0\n    return x\n}", "no-common-type", "the values here are Long, Int, which have no common type: write the whole number as a Long, 0L"},
		// Both errors of 5.2.
		{"fun g(a: Int): Int = a\nfun g(a: String): Int = 0\nfun f(): Int = ‸g(1L)", "no-overload", "no g fits this call with (Long): the candidates are fun g(a: Int): Int; fun g(a: String): Int"},
		{"fun g(a: Int, b: Int?): Int = a\nfun g(a: Int?, b: Int): Int = b\nfun f(): Int = ‸g(1, 2)", "ambiguous-call", "2 declarations of g fit this call and nothing ranks them: rename one of fun g(a: Int, b: Int?): Int; fun g(a: Int?, b: Int): Int"},
		// Two declarations no call could choose between are refused where declared.
		{"fun g(a: Int): Int = a\n‸fun g(b: Int): Long = 0", "duplicate", "fun g(a: Int): Int is already declared in package t with this receiver and these parameter types: rename one"},
		{"fun <T> h(xs: List<T>): Int = 1\n‸fun <U> h(ys: List<U>): Int = 2", "duplicate", "fun <T> h(xs: List<T>): Int is already declared"},
		{"val Int.half: Int\n    get() = this / 2\n---\npackage t\n‸val Int.half: Long\n    get() = 0", "duplicate", "val Int.half: Int is already declared"},
		{"package kogo.x\nexternal fun Int.twice(): Int\n---\npackage kogo.y\nexternal ‸fun Int.twice(): Long", "duplicate", "fun Int.twice(): Int is already declared in package kogo.x"},
		{"private fun g(a: Int): Int = a\n---\n‸fun g(a: Int): Long = 0", "duplicate", "fun g(a: Int): Int is already declared"},
		{"fun <T, U> h(a: T, b: U): Int = 1\n‸fun <U, T> h(a: T, b: U): Int = 2", "duplicate", "fun <T, U> h(a: T, b: U): Int is already declared"},
		{"interface I {\n    fun card(key: Int): Int\n    ‸fun card(k: Int): Long\n}", "duplicate", "fun card(key: Int): Int is already declared in I"},
		{"data class P(val a: Int)\n‸fun P(b: Int): Int = b", "duplicate", "the constructor of P takes these parameter types: rename this fun"},
		// A type that failed to read causes no second error.
		{"typealias A = ‸Foo\nfun g(a: A): Int = 1\nfun g(b: A): Int = 2", "unknown-name", "Foo"},
		{"fun f(xs: List<String>): Int = xs.‸sumOf { \"\" }", "no-overload", "no sumOf fits this call with (a lambda giving String)"},
		{"fun f(xs: List<String>): Long = xs.‸sumOf { error(\"x\") }", "ambiguous-call", "2 declarations of sumOf fit"},
		{"fun f(s: String): Int = s.ifEmpty { null }.‸length", "nullable", "this String? may be null"},
		{"fun g(a: Int): Int = a\nfun f(): Int = ‸g(1, 2)", "arguments", "g takes 1 arguments, and 2 are written: it is fun g(a: Int): Int"},
		{"fun g(a: Int): Int = a\nfun f(): Int = ‸g(b = 1)", "arguments", "g has no parameter named b"},
		{"fun g(a: Int): Int = a\nfun f(): Int = ‸g(1, a = 2)", "arguments", "g is given a twice"},
		{"fun f(xs: List<Int>): Int = xs.‸first(1)", "arguments", "first takes 0 arguments, and 1 are written"},
		{"fun f(n: Int): Int = n.‸size", "unknown-name", "an Int has no property size"},
		{"fun f(n: Int): Int = n.‸first()", "arguments", "an Int has no function first: the one first is fun <T> List<T>.first(): T"},
		{"package kogo\nexternal fun <T> List<T>.drop(n: Int): List<T>\n---\nfun f(s: String): String = s.‸drop(1)", "arguments", "a String has no function drop: the one drop is fun <T> List<T>.drop(n: Int): List<T>"},
		{"fun f(n: Int): Int = n.‸nope()", "unknown-name", "an Int has no function nope"},
		{"fun Int.double(): Int = this * 2\nfun f(): Int = ‸double()", "arguments", "double is called on a value: it is fun Int.double(): Int"},
		{"fun f(s: String?): Int = s.‸compareTo(\"\")", "nullable", "this String? may be null: write ?.compareTo, or test it for null first"},
		{"fun f(n: Int): Int = ‸n(1)", "not-callable", "this is an Int, which is not a function"},
		// Kotlin calls the function job past the local; Kogo's local hides it (spec.md 6).
		{"fun job(): Int = 1\nfun f(): Int {\n    val job = 2\n    return ‸job() + job\n}", "not-callable", "this is an Int, which is not a function"},
		{"fun f(g: (Int) -> Int): Int = ‸g(1, 2)", "arguments", "is called with its 1 arguments in order"},
		{"data class D(val step: () -> Long)\nfun d(n: Long): D = D { n }\nfun f(): Long = d(‸\"s\").step()", "type-mismatch", "this is a String where a Long is wanted"},
		{"fun f(xs: List<Int>): List<Int> = xs.map ‸{ a, b -> a }", "lambda-parameters", "this lambda names 2 parameters where 1 are passed to it"},
		{"fun f(xs: List<Int>): List<Int> = xs.map { x: ‸String -> 1 }", "type-mismatch", "this parameter is passed an Int, which is not a String"},
		{"fun f(xs: List<Int>): List<Int> = xs.map { ‸\"a\" }", "type-mismatch", "this is a String where an Int is wanted"},
		// A fun states its return type unless it is Unit.
		{"‸fun f() = 1", "return-type", "f gives an Int: state its return type, fun f(...): Int"},
		{"‸fun f(c: Boolean): Int {\n    if (c) return 1\n}", "missing-return", "f can reach its end without a value: end it with return and an Int"},
		{"fun f(): Int {\n    ‸return\n}", "type-mismatch", "return needs a value here: an Int"},
		{"fun f() {\n    return ‸1\n}", "type-mismatch", "this is an Int where a Unit is wanted"},
		{"fun g(): Int = 1\nfun g(a: Int): Int = a\nval h: () -> Int = ::‸g", "unknown-name", "::g needs one top-level fun g"},
		{"fun f(): Int = ‸this", "unknown-name", "there is no this here"},
	})
}

// Section 6: statements and expressions.
// A val on a cycle still has its own read of a val below told.
func TestValOnCycleReadsBelow(t *testing.T) {
	_, errs := run(t, "val a: Int = x\n---\npackage t\nval x: Int = a + y\nval y: Int = 1")
	if len(errs) != 2 || !strings.Contains(errs[0].Message, "a refers to a itself, through x") || !strings.Contains(errs[1].Message, "declare y above x") {
		t.Errorf("got %v, want a's cycle and x's read of y", errs)
	}
}

func TestStatements(t *testing.T) {
	passes(t,
		"fun f(xs: List<Int>): Int {\n    var n = 0\n    for ((i, x) in xs.map { y ->\n        var m = y\n        for ((j, z) in xs.withIndex()) m += j + z\n        m\n    }.withIndex()) n += i + x\n    for ((_, x) in xs.withIndex()) n += x\n    return n\n}",
		"enum class E { a, b }\nfun f(e: E, c: Boolean, n: Int): Int = when (e) {\n    E.a -> when (c) {\n        true -> 1\n        false -> 2\n    }\n    E.b -> when (n) {\n        0, 1 -> 3\n        in 2..9 -> 4\n        else -> 5\n    }\n}",
		"enum class E { a, b }\nfun f(e: E?): Int {\n    when (e) {\n        E.a -> return 1\n        E.b -> return 2\n        null -> return 3\n    }\n}",
		"fun f(n: Int, s: String) {\n    when (n) {\n        1 -> require(n > 0) { s }\n    }\n    if (n > 0) require(n > 1) { s }\n}",
		"fun f(xs: List<Int>, m: Map<String, Int>, n: Long): Long {\n    var total = 0L\n    for (x in xs) total += x\n    for (i in 0 until n) total += i\n    for ((k, v) in m) total += k.length + v\n    for (i in 1..3) {\n        if (i in 2..3 || i in xs) break\n    }\n    while (total > 100) total -= 1\n    return total\n}",
		"fun f(xs: List<Int>, m: Map<String, Int>): Int? {\n    var all = xs + 1\n    all += 2\n    val p = \"a\" to all[0]\n    val (name, n) = p\n    return m[name]\n}",
		"fun f(c: Boolean, s: String?): String {\n    val t = s ?: return \"\"\n    xs(c)\n    return if (c) t else \"no\"\n}\nfun xs(c: Boolean): Int = if (c) 1 else if (!c) 2 else 3",
		"fun f(xs: List<Int>) {\n    xs.forEach { g(it) }\n    xs.forEach { if (it > 0) g(it) }\n}\nfun g(n: Int): Int = n",
		// A lambda whose value is a wanted Unit may end with Unit.
		"fun f(xs: List<Int>) {\n    xs.forEach {\n        g(it)\n        Unit\n    }\n}\nfun g(n: Int): Int = n",
		// A for's name that holds an Either and is read.
		"fun g(n: Int): Either<String, Int> = either { n }\nfun f(ns: List<Int>): Either<String, Unit> = either { for (r in ns.map { g(it) }) r.bind() }",
		"fun f(a: String, b: String): Boolean = a < b && a >= b",
		"fun f(): Int {\n    fun g(x: Int): Int = x\n    return g(1)\n}",
		// A val reads one above it, one in another file, or a fun.
		"val a: Int = 1\nval b: Int = a + f()\nval c: Int = d\nfun f(): Int = a\n---\npackage t\nval d: Int = 1",
		// A data class is not its file's, and a file may use one that
		// uses it.
		"val a: Int = P(1).n\n---\npackage t\ndata class P(val n: Int)\nval c: Int = a",
		"val a: Int = f()\n---\npackage t\nfun f(): Int = 1\nfun g(): Int = a",
	)
	refused(t, [][3]string{
		{"enum class E { a, b, c }\nfun f(e: E): Int = ‸when (e) {\n    E.a -> 1\n}", "when-not-exhaustive", "this when over an E does not cover b, c: add a branch for each, or an else"},
		{"sealed interface S {\n    data class A(val n: Int) : S\n    data object B : S\n}\nfun f(s: S): Int = ‸when (s) {\n    is S.A -> 1\n}", "when-not-exhaustive", "does not cover S.B"},
		{"fun f(c: Boolean): Int = ‸when (c) {\n    true -> 1\n}", "when-not-exhaustive", "does not cover false"},
		{"enum class E { a }\nfun f(e: E?): Int = ‸when (e) {\n    E.a -> 1\n}", "when-not-exhaustive", "this when over an E? does not cover null"},
		{"enum class E { a }\ndata class P(val e: E?)\nfun P.f(): Int = if (e == null) 0 else ‸when (e) {\n    E.a -> 1\n}", "when-not-exhaustive", "this when over an E? does not cover null: e is a member of this written bare, so no test narrows it (spec.md 4): write this.e, or add a branch for each, or an else"},
		{"enum class E { a, b }\ndata class P(val e: E?)\nfun P.f(): Int = ‸when (e) {\n    E.a -> 1\n    null -> 0\n}", "when-not-exhaustive", "this when over an E? does not cover b: add a branch for each, or an else"},
		{"fun f(c: Boolean): Int = ‸when {\n    c -> 1\n}", "when-needs-else", "a when with no subject needs an else branch"},
		{"fun f(n: Int): Int = ‸when (n) {\n    1 -> 1\n}", "when-needs-else", "a when over an Int that is used as a value needs an else branch"},
		{"fun f(n: Int): Int = when (n) {\n    ‸\"a\" -> 1\n    else -> 2\n}", "type-mismatch", "this String is never equal to the when's subject, an Int"},
		{"fun f(n: Int, xs: List<Int>): Int = when (n) {\n    ‸in xs -> 1\n    else -> 2\n}", "range-not-value", "a when's in takes a range: in a..b"},
		{"fun f(n: Int, xs: List<Int>): Int = when (n) {\n    ‸!in xs -> 1\n    else -> 2\n}", "range-not-value", "a when's in takes a range: in a..b"},
		{"fun f(s: String): Int = when (s) {\n    ‸!in 1..2 -> 1\n    else -> 2\n}", "type-mismatch", "a range holds Ints or Longs"},
		{"fun f(): Int = when {\n    !in 0‸..9 -> 1\n    else -> 2\n}", "range-not-value", "a range is not a value"},
		{"fun f(c: Boolean): Int = ‸if (c) 1", "if-needs-else", "an if that is used as a value needs an else"},
		{"fun f(c: Int): Int = if (‸c) 1 else 2", "type-mismatch", "this is an Int where a Boolean is wanted"},
		{"fun f(n: Int) {\n    val x = 1\n    ‸x = n\n}", "val-assigned", "x is not a local var: declare it with var"},
		{"fun f(n: Int) {\n    ‸n += 1\n}", "val-assigned", "n is not a local var"},
		{"fun f() {\n    var x = 1\n    x = ‸\"a\"\n}", "type-mismatch", "this is a String where an Int is wanted"},
		{"fun f(n: Long) {\n    var x = 1\n    ‸x += n\n}", "type-mismatch", "this is a Long where an Int is wanted"},
		{"fun f() {\n    val x = 1\n    ‸val x = 2\n}", "duplicate", "x is already declared in this block"},
		{"fun f(): Int {\n    ‸break\n}", "outside-loop", "break is written in a for or a while"},
		{"fun f(xs: List<Int>) {\n    for (x in xs) xs.forEach { ‸continue }\n}", "outside-loop", "and not in a lambda there"},
		{"fun f(n: Int) {\n    for (x in ‸n) {}\n}", "type-mismatch", "for goes over a List, a Set, a Map or a range, and this is an Int"},
		{"fun f(m: Map<String, Int>) {\n    ‸for (e in m) {}\n}", "destructure", "a for over a Map takes each entry apart, as for ((k, v) in map)"},
		{"fun f(xs: List<Int>) {\n    ‸for (e in xs.withIndex()) {}\n}", "with-index", "a for over withIndex() takes each element apart, as for ((i, x) in xs.withIndex())"},
		{"fun f(xs: List<Int>) {\n    val ys = xs.‸withIndex()\n}", "with-index", "withIndex() is only the subject of a for"},
		{"fun f(xs: List<Int>) {\n    for ((i, x) in xs.‸withIndex().map { it }) {}\n}", "with-index", "withIndex() is only the subject of a for"},
		{"fun f(xs: List<Int>) {\n    for ((i, x) in xs.withIndex()) for ((j, y) in xs.‸withIndex().plus(0 to x)) {}\n}", "with-index", "withIndex() is only the subject of a for"},
		{"fun f(d: Double) {\n    for (x in 0 ‸.. d) {}\n}", "type-mismatch", "a range runs between Ints or Longs, and these are an Int and a Double"},
		{"fun f(): Int {\n    val r = 1 ‸.. 3\n    return 1\n}", "range-not-value", "a range is not a value: write it after in"},
		{"fun f(s: String): Boolean = ‸s in 1..3", "type-mismatch", "a range holds Ints or Longs, and this is a String"},
		{"fun f(n: Int): Boolean = n ‸in 3", "no-overload", "this operator is not defined for an Int: no binding declares contains for it"},
		{"fun f(a: Boolean, b: Int): Boolean = ‸a to b", "type-mismatch", "this is a Pair<Boolean, Int> where a Boolean is wanted"},
		// A statement that is only a value.
		{"fun f(a: Int, b: Int): Int {\n    val y = a\n    ‸- b\n    return y\n}", "value-unused", "this statement is only a value, which nothing uses"},
		{"fun f(a: Int) {\n    ‸a\n}", "value-unused", "assign it, return it or remove it"},
		{"fun f(xs: List<Int>) {\n    ‸xs.size\n}", "value-unused", "only a value"},
		{"fun f(xs: List<Int>) {\n    xs.forEach { ‸it }\n}", "value-unused", "only a value"},
		{"fun f(c: Boolean, a: Int) {\n    if (c) ‸a else g()\n}\nfun g() {}", "value-unused", "only a value"},
		{"fun f(a: Int?, b: Int) {\n    ‸a ?: b\n}", "value-unused", "only a value"},
		{"fun f(): Int {\n    ‸fun <T> id(x: T): T = x\n    return id(1)\n}", "local-fun", "a local fun takes no type parameters (spec.md 5): declare id at the top level"},
		{"‸val a: Int = b\nval b: Int = 1", "val-order", "the value of a refers to b, which is declared below it in this file (spec.md 6): declare b above a"},
		{"‸val a: Int = f()\nfun f(): Int = g { b }\nfun g(h: () -> Int): Int = 1\nval b: Int = 1", "val-order", "refers to b, through f, which"},
		// A call on an interface's value is a call of the fun of each type
		// that implements it.
		{"interface I {\n    fun card(): Int\n}\ndata class P(val n: Int) : I {\n    override fun card(): Int = c\n}\nfun f(i: I): Int = i.card()\n‸val c: Int = f(P(1))", "val-order", "the value of c refers to c itself, through f, I.card, P.card (spec.md 6)"},
		{"interface Src {\n    fun num(): Long\n}\ndata object Later : Src {\n    override fun num(): Long = later\n}\nfun pick(): Src = Later\n‸val early: Long = pick().num() + 1L\nval later: Long = 5L", "val-order", "the value of early refers to later, through Src.num, Later.num, which is declared below it in this file (spec.md 6): declare later above early"},
		{"‸val c: Int = g()\nfun g(): Int = c", "val-order", "the value of c refers to c itself, through g (spec.md 6): compute it without c, or make one of these a fun"},
		{"‸val a: Int = b\n---\npackage t\nval b: Int = a", "val-order", "refers to a itself, through b"},
		// A cycle in one file is told once, as a cycle.
		{"‸val a: Int = b\nval b: Int = a", "val-order", "the value of a refers to a itself, through b"},
		// A local fun's body is the body of the fun around it.
		{"‸val c: Int = f()\nfun f(): Int {\n    fun g(): Int = c\n    return 1\n}", "val-order", "refers to c itself, through f, g"},
		// An interface's fun called on a data class is its override.
		{"interface I {\n    fun card(): Int\n    fun size(): Int\n}\ndata class P(val n: Int) : I {\n    override fun card(): Int = c\n    override fun size(): Int = card()\n}\n‸val c: Int = P(1).size()", "val-order", "refers to c itself, through P.size, P.card"},
		// Files whose vals use each other, by a val or by a fun.
		{"‸val a: Int = b\n---\npackage t\nval b: Int = 1\nval c: Int = a", "val-order", "the vals of f1.kg, f2.kg use each other's files (spec.md 6): a refers to b in f2.kg; c refers to a in f1.kg"},
		{"‸val a: Int = f()\n---\npackage t\nfun f(): Int = 1\nval c: Int = g()\nfun g(): Int = a", "val-order", "a refers to f in f2.kg; c refers to a in f1.kg, through g"},
	})
}

// Section 6: a jump stands where a value goes straight to a val, an
// assignment, a return or a result, and nowhere inside a larger
// expression, which the emitter wraps in a Go function.
func TestJumps(t *testing.T) {
	passes(t,
		"fun f(s: String?, c: Boolean): String {\n    val t = s ?: return \"\"\n    var u = t\n    u = if (c) t else return \"x\"\n    return when (c) {\n        true -> s ?: return \"y\"\n        false -> u\n    }\n}",
		"fun f(s: String?): String = s ?: return \"none\"",
		"fun f(xs: List<Int?>, limit: Int?): Int {\n    var n = 0\n    for (x in xs) {\n        val y = x ?: continue\n        n = if (y > 0) n + y else break\n    }\n    return n\n}",
		"fun f(xs: List<Int>): Int = xs.first().let {\n    fun half(n: Int): Int {\n        if (n < 2) return 0\n        return n / 2\n    }\n    half(it)\n}",
		// A loop inside the larger expression holds its own break.
		"fun g(n: Int): Int = n\nfun f(xs: List<Int>, c: Boolean): Int = g(if (c) {\n    var n = 0\n    for (x in xs) {\n        if (x > 2) break\n        n += x\n    }\n    n\n} else 0)",
	)
	fix := "bind the value to a val first"
	refused(t, [][3]string{
		{"fun g(n: Int): Int = n\nfun f(x: Int?): Int = g(x ?: ‸return 0)", "buried-jump", fix},
		{"fun f(x: Int?): Int {\n    val y = 1 + (x ?: ‸return 0)\n    return y\n}", "buried-jump", "this return is buried in a larger expression"},
		{"fun f(x: Int?, c: Boolean): Int {\n    if (c && (x ?: ‸return 0) > 1) return 1\n    return 2\n}", "buried-jump", fix},
		{"fun g(n: Int): Int = n\nfun f(c: Boolean): Int = g(if (c) {\n    ‸return 1\n} else 2)", "buried-jump", fix},
		{"fun g(n: Int): Int = n\nfun f(xs: List<Int?>): Int {\n    var n = 0\n    for (x in xs) n += g(x ?: ‸continue)\n    return n\n}", "buried-jump", "val v = x ?: continue"},
		{"fun f(xs: List<Int?>): Int {\n    for (x in xs) {\n        val y = (x ?: ‸break) + 1\n    }\n    return 1\n}", "buried-jump", "this break is buried"},
		// A lambda holds no return; a local fun inside one does.
		{"fun f(xs: List<Int>): Int {\n    xs.forEach { if (it > 1) ‸return it }\n    return 0\n}", "kotlin-lambda-return", "end the lambda with its value, and return after the call that runs it"},
		{"fun f(x: Int?): Int = x?.let { ‸return it } ?: 0", "kotlin-lambda-return", "a lambda holds no return"},
		// n += v is n = n + v: the value is an operand.
		{"fun f(xs: List<Int?>): Int {\n    var n = 0\n    for (x in xs) n += x ?: ‸break\n    return n\n}", "buried-jump", fix},
	})
}

// Section 9: expected failures. Each row of both tables, then each
// rule broken.
func TestFailures(t *testing.T) {
	const lost = "fun g(n: Int): Either<String, Int> = either { n }\nfun log() {}\nfun h(n: Int) {}\nfun f(ns: List<Int>) {\n"
	passes(t,
		lost+"    ns.map { g(it) }.forEach { r -> ns.forEach { n -> h(r.getOrElse { n }) } }\n}",
		// The forms of a raise scope, either's block.
		"fun f(n: Int): Either<String, Int> = either {\n    if (n < 0) raise(\"negative\")\n    n\n}",
		"fun f(n: Int): Either<String, Int> = either {\n    ensure(n > 0) { \"not positive\" }\n    n\n}",
		"fun f(n: Int?): Either<String, Int> = either { ensureNotNull(n) { \"none\" } + 1 }",
		"fun g(): Either<String, Int> = either { 1 }\nfun f(): Either<String, Int> = either { g().bind() + 1 }",
		// An Either of a variant is bound where its sealed interface is raised.
		"sealed interface S {\n    data object A : S\n}\nfun g(): Either<S.A, Int> = either { raise(S.A) }\nfun f(): Either<S, Int> = either { g().bind() }",
		// The type arguments are written, or settled by the type wanted.
		"fun f(): Int? = either<String, Int> { 1 }.getOrNull()",
		// A lambda inside a raise scope is in it.
		"fun g(n: Int): Either<String, Int> = either { n }\nfun f(xs: List<Int>): Either<String, List<Int>> = either { xs.map { g(it).bind() } }",
		// A fun of the program's takes a lambda that fails into no
		// scope around it, or only into one inside it.
		"fun <T> here(block: () -> T): T = block()\nfun f(n: Int): Either<String, Int> = either { here { either<String, Int> { raise(\"no\") }.getOrNull() } ?: raise(\"none\") }",
		// In a raise scope a member of this does not hide the core's
		// forms: where only one fits, it is the call. Outside one, the
		// member is.
		"interface V {\n    fun raise(r: Int): Int\n}\nfun V.f(): Either<String, Int> = either { raise(\"no\") }",
		"interface V {\n    fun raise(r: Int): Int\n}\nfun V.f(): Either<String, Int> = either { raise(1) }",
		"interface V {\n    fun ensure(n: Int): Boolean\n}\nfun V.f(n: Int): Either<String, Int> = either {\n    ensure(n > 0) { \"negative\" }\n    n\n}",
		"interface V {\n    fun raise(r: String): Int\n}\nfun V.f(): Int = raise(\"no\")",
		// Working with an Either value.
		"fun f(c: Boolean): Either<String, Int> = if (c) 1.right() else \"no\".left()",
		"fun f(x: Either<String, Int>): String = x.fold({ e -> e }, { n -> \"$n\" })",
		"fun f(x: Either<Int, Int>): Either<String, Int> = x.mapLeft { \"$it\" }",
		"fun f(x: Either<String, Int>): Either<String, Long> = x.map { it.toLong() }",
		"fun f(x: Either<String, Int>): Either<String, String> = x.flatMap { if (it > 0) \"$it\".right() else \"no\".left() }",
		"fun f(x: Either<String, Int>): Int = x.getOrElse { 0 } + (x.getOrNull() ?: 1)",
		"fun f(x: Either<String, Int>): String = when (x) {\n    is Either.Left -> x.value\n    is Either.Right -> \"${x.value}\"\n}",
	)
	refused(t, [][3]string{
		// A failure of the wrong type.
		{"fun f(): Either<String, Int> = either { raise(‸1) }", "type-mismatch", "this is an Int where a String is wanted"},
		{"fun f(): Either<String, Int> = either {\n    ensure(true) { ‸1 }\n    1\n}", "type-mismatch", "this is an Int where a String is wanted"},
		{"fun g(): Either<Int, Int> = either { 1 }\nfun f(): Either<String, Int> = either { g().‸bind() }", "raise-type", "bind can fail with an Int, and this raise scope fails with a String: convert the failure, .mapLeft { e -> ... }.bind()"},
		{"interface V {\n    fun raise(r: String): Int\n}\nfun V.f(): Either<String, Int> = either { ‸raise(\"no\") }", "ambiguous-call", "both the raise scope's raise and V's fit this call, and nothing ranks them: rename V's raise"},
		{"interface V {\n    fun raise(r: String): Int\n}\nfun V.f(): Either<String, Int> = either { this.‸raise(\"no\") }", "ambiguous-call", "in Kotlin this.raise inside either { } is the raise scope's raise, not V's: rename V's raise"},
		{"interface V {\n    fun ensure(c: Boolean, f: () -> String)\n}\nfun V.f(): Either<String, Int> = either {\n    this.‸ensure(true) { \"no\" }\n    1\n}", "ambiguous-call", "rename V's ensure"},
		{"interface V {\n    fun ensureNotNull(n: Int?, f: () -> String): Int\n}\nfun V.f(n: Int?): Either<String, Int> = either { this.‸ensureNotNull(n) { \"none\" } }", "ambiguous-call", "rename V's ensureNotNull"},
		// The forms outside a raise scope.
		{"fun g(): Either<String, Int> = either { 1 }\nfun f(): Int = g().‸bind()", "raise-scope", "bind can fail with a String, and this is not a raise scope: wrap it in either<String, ...> { }"},
		{"fun f(): Int = ‸raise(\"no\")", "raise-scope", "raise can fail with a String"},
		// A lambda that fails into the raise scope around it is not
		// kept as a value, which could run outside the scope.
		{"fun f(): Either<String, () -> Int> = either { ‸{ raise(\"no\") } }", "raise-escape", "this lambda fails into the raise scope around it, and is kept as a value, which could run outside the scope: pass it straight to the call that runs it, or make it return an Either<String, A>"},
		{"fun g(): Either<String, Int> = either { 1 }\nfun f(): Either<String, () -> Int> = either { ‸{ g().bind() } }", "raise-escape", "pass it straight to the call"},
		{"fun f(): Either<String, Int> = either {\n    val g: () -> Int = ‸{ raise(\"no\") }\n    g()\n}", "raise-escape", "pass it straight to the call"},
		// Nor is it passed to a fun of the program's, which could keep
		// it: the prelude's funs run it first.
		{"fun <T> later(block: () -> T): () -> T = block\nfun f(): Either<String, () -> Int> = either { later ‸{ raise(\"no\") } }", "raise-escape", "this lambda fails into the raise scope around it, and is passed to later, which could keep it and run it outside the scope: only the prelude's funs are known to run it first; make it return an Either<String, A>, and bind what later gives"},
		{"fun <T> here(block: () -> T): T = block()\nfun f(xs: List<Int>): Either<String, List<Int>> = either { here ‸{ xs.map { if (it < 0) raise(\"no\") else it } } }", "raise-escape", "is passed to here"},
		// A local fun is not in the raise scope around it.
		{"fun f(): Either<String, Int> = either {\n    fun g(): Int = ‸raise(\"no\")\n    g()\n}", "raise-scope", "this is not a raise scope"},
		// A dropped Either.
		{"fun g(): Either<String, Int> = either { 1 }\nfun f() {\n    ‸g()\n}", "either-dropped", "this Either<String, Int> is dropped, and a failure with it: bind it, fold it, return it or assign it"},
		{"fun g(n: Int): Either<String, Int> = either { n }\nfun f(xs: List<Int>) {\n    xs.forEach { ‸g(it) }\n}", "either-dropped", "is dropped"},
		// Inside the statement's type, and in a local never read.
		{"fun g(n: Int): Either<String, Int> = either { n }\nfun f(xs: List<Int>): Either<String, Int> = either {\n    ‸xs.map { g(it) }\n    xs.size\n}", "either-dropped", "this List<Either<String, Int>> holds an Either that is dropped, and a failure with it: bind each where it is made, with .bind(), or return it or assign it"},
		{"fun g(n: Int): Either<String, Int> = either { n }\nfun f(n: Int) {\n    ‸mapOf(n to g(n))\n}", "either-dropped", "this Map<Int, Either<String, Int>> holds an Either"},
		{"fun g(n: Int): Either<String, Int> = either { n }\nfun f(n: Int): Either<String, Int> = either {\n    ‸val saved = g(n)\n    n\n}", "either-unread", "saved is never read, and a failure in its Either<String, Int> is lost with it: bind it where it is made, with .bind(), or read it"},
		{"fun g(n: Int): Either<String, Int> = either { n }\nfun f(n: Int): Int {\n    ‸val (_, m) = g(n) to n\n    return m\n}", "either-unread", "this _ holds an Either<String, Int> that is dropped, and a failure with it: bind it where it is made, with .bind(), or name it and read it"},
		{"fun g(n: Int): Either<String, Int> = either { n }\nfun f(n: Int): Int {\n    ‸var r = g(n)\n    return n\n}", "either-unread", "r is never read, and a failure in its Either<String, Int> is lost with it"},
		{"fun g(n: Int): Either<String, Int> = either { n }\nfun f(ns: List<Int>): Int {\n    ‸val (a, b) = ns.map { g(it) } to 1\n    return b\n}", "either-unread", "a is never read, and a failure in its List<Either<String, Int>> is lost"},
		{"fun g(n: Int): Either<String, Int> = either { n }\nfun f(ns: List<Int>, c: Boolean) {\n    if (c) ‸for (r in ns.map { g(it) }) {}\n}", "either-unread", "r is never read, and a failure in its Either<String, Int> is lost with it"},
		// A for already refused says no more.
		{"fun g(n: Int): Either<String, Int> = either { n }\nfun f(ns: List<Int>) {\n    ‸for (r in ns.map { g(it) }.withIndex()) {}\n}", "with-index", "takes each element apart"},
		{"fun g(n: Int): Either<String, Int> = either { n }\nfun f(ns: List<Int>): Int {\n    var all = 0\n    ‸for ((n, _) in ns.map { it to g(it) }) all += n\n    return all\n}", "either-unread", "this _ holds an Either<String, Int> that is dropped"},
		// A lambda's parameter, it included, is such a name.
		{lost + "    ns.map { g(it) }.forEach { ‸r -> log() }\n}", "either-unread", "r is never read, and a failure in its Either<String, Int> is lost with it"},
		{lost + "    ns.map { g(it) }.forEach ‸{ log() }\n}", "either-unread", "it is never read"},
		{lost + "    ns.map { it to g(it) }.forEach { ‸(n, _) -> h(n) }\n}", "either-unread", "this _ of a lambda holds an Either<String, Int> that nothing reads: name it and read it, or, where it is a part of a value, take the value whole and read the part you want, as it.first"},
		{lost + "    ns.forEach { r: ‸Either<String, Int> -> log() }\n}", "type-mismatch", "this parameter is passed an Int"},
		// Nothing settles what either's block raises: spec.md 5.1's first row.
		{"fun f(): Int {\n    val r = ‸either { 1 }\n    return 1\n}", "type-arguments", "nothing settles either's type parameter E before its block is read: write its type arguments, either<...> { ... }"},
		// A program writes no Raise<E>, and a fun with that receiver
		// says no more of what its body raises. Either is built with
		// left and right.
		{"fun ‸Raise<String>.f(): Int = raise(\"no\")", "raise-receiver", "Raise<String> is not written in a program (spec.md 9): return an Either<String, A> from either<String, A> { ... }, and bind it where it is called"},
		{"fun f(r: ‸Raise<String>) {}", "raise-receiver", "return an Either<String, A>"},
		{"fun g(): Either<Int, Int> = either { 1 }\nfun f(): Either<String, Int> = either { ‸withError({ n: Int -> \"$n\" }) { g().bind() } }", "with-error", "withError is not Kogo: convert the failure of a block with either<E2, A> { ... }.mapLeft { e -> ... }.bind()"},
		{"package b\nfun withError(x: Int): Int = x\n---\nfun f(): Int = ‸withError(1)", "unknown-name", "withError is not in scope: add import b.withError"},
		{"fun f(g: ‸Raise<String>.() -> Int) {}", "function-receiver", "a function type has no receiver (spec.md 5): take the value as a parameter, or for Raise<E> return an Either<E, A>"},
		{"fun f(g: ‸Int.() -> Int) {}", "function-receiver", "take the value as a parameter"},
		{"fun f(): Either<String, Int> = Either.‸Left(\"no\")", "either-constructor", "an Either is built with e.left() or a.right()"},
		{"sealed interface S {\n    data class P private constructor(val n: Int) : S\n}\n---\nfun f(): S = S.‸P(1)", "not-visible", "S.P's constructor is private to f1.kg"},
		// A block is a lambda, and a call that fails says no more of it.
		{"fun f(g: () -> Int): Either<String, Int> = either(‸g)", "type-mismatch", "this is a () -> Int where a Raise<String>.() -> Int is wanted"},
		{"fun f(): Either<String, Int> = ‸either(1) { raise(\"no\") }", "arguments", "either is given block twice"},
	})
	// A this that stands as a value inside a raise scope is Kotlin's
	// Raise and Kogo's receiver, so it is refused; a member read through
	// it, which kotlinc refuses, and one named before the block are not.
	acct := "data class Acct(val name: String)\nfun g(a: Acct): String = a.name\n"
	rename := "in Kotlin this inside either { } or db.tx { } is the raise scope, not this Acct: name it in a val before the block, as val acct = this, and use that"
	refused(t, [][3]string{
		{acct + "fun Acct.f(): Either<String, String> = either { \"I am $‸this\" }", "raise-this", rename},
		{acct + "fun Acct.f(): Either<String, String> = either { g(‸this) }", "raise-this", rename},
		{acct + "fun Acct.f(): Either<String, String> = either { ‸this.toString() }", "raise-this", rename},
		{acct + "fun Acct.f(): Either<String, String> = either { ‸this.let { \"I am $it\" } }", "raise-this", rename},
		{acct + "fun Acct.f(): Either<String, String> = either { \"I am ${‸this.right()}\" }", "raise-this", rename},
		{acct + "fun Acct.f(): Either<String, String> = either { ‸toString() }", "raise-this", rename},
		{acct + "fun Acct.f(): Either<String, String> = either { ‸let { \"I am $it\" } }", "raise-this", rename},
		{acct + "fun Acct.f(): Either<String, List<String>> = either { listOf(1).map { g(‸this) } }", "raise-this", rename},
		{acct + "fun Acct.f(db: Db): Either<String, String> = db.tx { tx -> g(‸this) }", "raise-this", rename},
		// A local fun is not in the raise scope, and Kotlin's this there is still the Raise.
		{acct + "fun Acct.f(): Either<String, String> = either {\n    fun h(): String = g(‸this)\n    h()\n}", "raise-this", rename},
		{"interface Shown {\n    fun show(): Either<String, String>\n}\ndata class Box(val n: Int) : Shown {\n    override fun show(): Either<String, String> = either { \"box $‸this\" }\n}", "raise-this", "not this Box: name it in a val before the block, as val box = this"},
	})
	// An Either held and read, or returned, is no forgotten bind.
	passes(t, "fun g(n: Int): Either<String, Int> = either { n }\nfun f(ns: List<Int>): Pair<String, List<Either<String, Int>>> {\n    val saved = g(1)\n    val all = ns.map { g(it) }\n    return \"$saved\" to all\n}")
	passes(t, acct+"fun Acct.f(): Either<String, String> = either { this.name + name + this.f2() }\nfun Acct.f2(): String = \"I am $this\"\nfun Acct.f3(): Either<String, String> {\n    val acct = this\n    return either { g(acct) }\n}")
	// Only a refused Raise<E> receiver keeps quiet about the body: an
	// unknown type there still lets raise-scope be said.
	if _, errs := run(t, "fun Foo.f(): Int = raise(\"no\")"); len(errs) != 2 || errs[0].Code != "unknown-name" || errs[1].Code != "raise-scope" {
		t.Errorf("an unknown receiver: got %v, want unknown-name then raise-scope", errs)
	}
}

// Section 10: the five calls, their result types and their parameters,
// each rule broken. The literals spell their own signatures, as
// signature reads them.
func TestSQL(t *testing.T) {
	passes(t,
		`data class Row(val id: Uuid, val legalName: String, val abn: String?)
fun f(tx: Tx, id: Uuid): List<Row> = tx.query<Row>(sql"$id: Uuid -> id: Uuid, legal_name: String, abn: String?")
fun g(tx: Tx): Row? = tx.queryOne<Row>(sql" -> abn: String, legal_name: String, id: Uuid")
fun h(tx: Tx): String? = tx.querySingle<String?>(sql" -> abn: String?")
fun j(tx: Tx): List<String?> = tx.query<String?>(sql" -> abn: String?")
fun k(tx: Tx): Long = tx.querySingle<Long>(sql" -> n: Long")
fun m(tx: Tx, id: Uuid): Boolean = tx.exists(sql"$id: Uuid -> v: Void")
fun n(tx: Tx): Int = tx.execute(sql" -> v: Void")`,
		// What sql-column-unused advises for address_line_1 (DEV-1696).
		"data class A(val addressLine1: String)\nfun f(tx: Tx): List<A> = tx.query<A>(sql\" -> address_line1: String\")",
		// Nested data classes, one on the absent side of an outer join.
		`data class Tenant(val id: Uuid, val slug: String)
data class Row(val id: Uuid, val tenant: Tenant?, val owner: Tenant)
fun f(tx: Tx): List<Row> = tx.query<Row>(sql" -> id: Uuid, tenant_id: Uuid??, tenant_slug: String??, owner_id: Uuid, owner_slug: String")`,
		// On the absent side, a column never null (a coalesce) or
		// asserted ("name!") fills a property that may not be null,
		// and the class is told there by a column null only through
		// the join, in itself or in a class it holds that is not
		// nullable.
		`data class Tenant(val id: Uuid, val slug: String)
data class Shop(val tenant: Tenant, val note: String?)
data class Row(val tenant: Tenant?, val shop: Shop?)
fun f(tx: Tx): List<Row> = tx.query<Row>(sql" -> tenant_id: Uuid??, tenant_slug: String, shop_tenant_id: Uuid??, shop_tenant_slug: String??, shop_note: String?")`,
		// Whole rows of a join, one on the absent side, a column of a
		// type made with create type, whose fields may be null, and a
		// row holding one.
		`data class Business(val id: Uuid, val legalName: String, val abn: String?)
data class Tenant(val id: Uuid, val slug: String)
data class Amount(val cents: Long?, val currency: String?)
data class Quote(val id: Uuid, val deposit: Amount?)
data class Listing(val business: Business, val storefront: Tenant?, val total: Amount, val quote: Quote)
fun f(tx: Tx): List<Listing> = tx.query<Listing>(sql" -> business: business(id: Uuid, legal_name: String, abn: String?), storefront: tenant(slug: String, id: Uuid)?, total: amount(cents: Long?, currency: String?), quote: quote(id: Uuid, deposit: amount(cents: Long?, currency: String?)?)")`,
		// A T? parameter, an enum by its constants, lists, a name
		// written twice, a typealias and a type of kogo.time.
		`import kogo.time.Instant
enum class Kind { b, a }
typealias Cents = Long
data class P(val ids: List<Uuid>, val kind: Kind, val at: Instant)
fun f(tx: Tx, kind: Kind?, ids: List<Uuid?>, p: P, active: Boolean?, total: Cents): List<P> =
    tx.query<P>(sql"$active: Boolean, $kind: K{a b}, $ids: List<Uuid>, ${p.ids}: List<Uuid>, $total: Long, $active -> ids: List<Uuid>, kind: K{a b}, at: Instant")
---
package kogo.time
external class Instant`,
		// $s.text on a String is a cast Postgres takes, not a property.
		`fun f(tx: Tx, s: String): Int = tx.execute(sql"$s.text: String")`,
	)
	cart := "data class Cart(val id: Uuid, val name: String)\n"
	refused(t, [][3]string{
		{"data class Row(val id: Uuid)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> id: Uuid, legal_name: String\")", "sql-column-unused",
			"column legal_name fills no property of Row: add a property legalName, or leave the column out"},
		// No property reads address_line_1 (DEV-1696): the advice is
		// the name one does, and following it leaves no error.
		{"data class Row(val id: Uuid)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> id: Uuid, address_line_1: String\")", "sql-column-unused",
			"column address_line_1 fills no property of Row: select it as address_line1 and add a property addressLine1, or leave the column out"},
		{"data class Row(val id: Uuid)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> id: Uuid, _legal_name: String\")", "sql-column-unused",
			"column _legal_name fills no property of Row: select it as legal_name and add a property legalName, or leave the column out"},
		{"data class Row(val id: Uuid, val legalName: String)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> id: Uuid\")", "sql-column-missing",
			"no column fills Row.legalName: select one named legal_name, with as legal_name if need be"},
		{"data class T(val id: Uuid, val slug: String)\ndata class Row(val tenant: T?)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> tenant_id: Uuid??\")", "sql-column-missing",
			"no column fills T.slug: select one named tenant_slug"},
		// A nested property whose column name passes 63 bytes, which
		// Postgres cuts: the column given is the name cut.
		{"data class C(val legalNameAsTheRegistryWritesIt: String)\ndata class Row(val businessThatHoldsTheStorefront: C)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> business_that_holds_the_storefront_legal_name_as_the_registry_w: String\")", "sql-column-missing",
			"no column fills C.legalNameAsTheRegistryWritesIt: its column would be named business_that_holds_the_storefront_legal_name_as_the_registry_writes_it, which passes the 63 bytes Postgres keeps of a name: shorten the name of a property on its path"},
		{"data class B(val id: Uuid)\ndata class Row(val businessThatHoldsTheStorefrontAndTheRegistryWritesItAsSuchAndMore: B)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> business_that_holds_the_storefront_and_the_registry_writes_it_a: b(id: Uuid)\")", "sql-column-missing",
			"its column would be named business_that_holds_the_storefront_and_the_registry_writes_it_as_such_and_more, which passes the 63 bytes"},
		{"data class Row(val id: Uuid)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> id: Long\")", "sql-column-type",
			"column id is a Long, and fills Row.id, a Uuid: make that a Long, or cast the column in the statement"},
		{"enum class Kind { a, b }\nfun f(tx: Tx): Kind = tx.querySingle<Kind>(‸sql\" -> kind: K{a c}\")", "sql-column-type",
			`column kind is an enum, and fills the result, a Kind: its label "c" is not in Kind, and Kind has constant b that it lacks: make the constants of Kind its labels`},
		{"enum class Kind { a }\nfun f(tx: Tx): List<Kind> = tx.query<Kind>(‸sql\" -> kind: K{a b c}\")", "sql-column-type",
			`its labels "b", "c" are not in Kind: make the constants of Kind its labels`},
		// An enum with a label that is no name has no Kogo type, whatever it fills.
		{"enum class Kind { a, in_house }\nfun f(tx: Tx): Kind? = tx.queryOne<Kind>(‸sql\" -> kind: K{a in-house b}\")", "sql-column-type",
			`column kind is an enum with label "in-house", which cannot name a constant (spec.md 10.4), and so has no Kogo type: rename it in Postgres, or cast the column to text and read it as a String`},
		{"data class Row(val kind: String)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> kind: K{in-house x.y}\")", "sql-column-type",
			`enum with labels "in-house", "x.y", which cannot name a constant (spec.md 10.4), and so has no Kogo type: rename them in Postgres, or cast`},
		{"fun f(tx: Tx): List<String> = tx.querySingle<List<String>>(‸sql\" -> kinds: List<K{a in}>\")", "sql-column-type",
			`enum with label "in", which cannot name a constant (spec.md 10.4), and so has no Kogo type: rename it in Postgres, or cast the column to text[] and read it as a List<String>`},
		{"enum class Kind { a }\nfun f(tx: Tx): Kind = tx.querySingle<Kind>(‸sql\" -> kind: K{a _}\")", "sql-column-type",
			`enum with label "_", which cannot name a constant`},
		{"data class Row(val abn: String)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> abn: String?\")", "sql-nullable",
			`column abn may be null, and fills Row.abn, a String: make that a String?, or if the column is never null, name it as "abn!"`},
		{"fun f(tx: Tx): String = tx.querySingle<String>(‸sql\" -> abn: String?\")", "sql-nullable", "fills the result, a String: make that a String?"},
		// Inside a nullable data class, a column null in its table fills
		// only a T?, and the class needs a column null only through the
		// join in a property that is not nullable.
		{"data class T(val id: Uuid, val slug: String)\ndata class Row(val tenant: T?)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> tenant_id: Uuid??, tenant_slug: String?\")", "sql-nullable",
			`column tenant_slug may be null even where its outer join finds a row, and fills T.slug, a String, in a nullable data class that is null where that join finds none: make that a String?, or if the column is never null, name it as "tenant_slug!"`},
		{"data class T(val id: Uuid?, val abn: String?)\ndata class Row(val tenant: T?)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> tenant_id: Uuid??, tenant_abn: String?\")", "sql-absent",
			"Row.tenant, a T?, has no property that is not nullable filled by a column null only through an outer join, so a row of nulls would read as no T: " +
				"select a NOT NULL column of the joined table for one, as in t.id as tenant_id, or the table's whole row, as in select t as tenant"},
		// A nullable data class whose columns no outer join can null, as
		// returning * gives, is refused whole, in words that name no join.
		{"data class C(val amount: Long, val currency: String?)\ndata class Row(val price: C?)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> price_amount: Long?, price_currency: String?\")", "sql-absent",
			"Row.price, a C?, is filled by columns that may each be null on their own: read each as a T? property of Row in its place, and build the C from them in Kogo"},
		{"data class T(val slug: String)\ndata class S(val t: T?)\ndata class Row(val s: S?)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> s_t_slug: String??\")", "sql-absent",
			"Row.s, a S?, has no property"},
		{"fun f(tx: Tx): Long = tx.querySingle<Long>(‸sql\" -> a: Long, b: Long\")", "sql-columns",
			"this statement gives 2 columns, and a Long is one: read them into a data class with a property for each, or select one column"},
		{"fun f(tx: Tx): List<Long> = tx.query<Long>(‸sql\"\")", "sql-columns", "this statement gives no columns: call execute, or add returning"},
		{"data class Row(val n: Long)\nfun f(tx: Tx): Row? = tx.queryOne<Row?>(‸sql\" -> n: Long\")", "sql-columns", "a row is never null: write Row, not Row?"},
		// queryOne<String?>'s one null would be both no row and a null
		// column (DEV-1388), a typealias of String? too.
		{"fun f(tx: Tx): String? = tx.queryOne<‸String?>(sql\" -> abn: String?\")", "sql-columns",
			"queryOne<String?> gives the same null where no row is found and where column abn is null: read the column into a data class of one property, as data class Row(val abn: String?), whose queryOne<Row> is null only where no row is found, or call querySingle<String?>, which panics where no row is found"},
		{"typealias Abn = String?\nfun f(tx: Tx): Abn = tx.queryOne<‸Abn>(sql\" -> abn: String?\")", "sql-columns", "queryOne<String?> gives the same null"},
		// Over a column never null, the null is no row alone.
		{"fun f(tx: Tx): String? = tx.queryOne<‸String?>(sql\" -> legal_name: String\")", "sql-columns",
			"column legal_name is never null, so queryOne<String> is null only where no row is found: write queryOne<String>"},
		// queryOne<String> over a nullable column is not sent to String?.
		{"fun f(tx: Tx): String? = tx.queryOne<‸String>(sql\" -> abn: String?\")", "sql-nullable",
			"column abn may be null, and queryOne<String?> would give the same null where no row is found and where it is null: read the column into a data class of one property, as data class Row(val abn: String?), whose queryOne<Row> is null only where no row is found, or call querySingle<String?>, which panics where no row is found, or if the column is never null, name it as \"abn!\""},
		// No parameter is a data class (10.3): $cart.id meant ${cart.id}.
		{cart + "fun f(tx: Tx, cart: Cart): Int = tx.execute(sql\"where id = ‸$cart.id\")", "sql-parameter-type",
			"$cart is a Cart, which no parameter can be: write ${cart.id} for its property id"},
		{cart + "fun f(tx: Tx, cart: Cart?): Int = tx.execute(sql\"where name = ‸$cart.name\")", "sql-parameter-type", "write ${cart.name} for its property name"},
		{cart + "fun f(tx: Tx, cart: Cart): Int = tx.execute(sql\"\"\"where id = ‸«$cart.\"id\"\"\"\")", "sql-rejected", "Postgres refused this"},
		{"fun f(tx: Tx, id: String): Int = tx.execute(sql\"‸$id: Uuid, $id\")", "sql-parameter-type",
			"$id is a String, and Postgres takes a Uuid there: pass a Uuid, or cast it in the statement from text, as $id::text::uuid"},
		// A cast on a parameter is its type to Postgres, so the cast
		// that converts comes second (DEV-1607).
		{"fun f(tx: Tx, day: String): Int = tx.execute(sql\"‸${day}::date: LocalDate\")", "sql-parameter-type",
			"${day} is a String, and Postgres takes a LocalDate there, since a cast written on a parameter gives its type: pass a LocalDate, or cast it in the statement from text, as ${day}::text::date"},
		{"fun f(tx: Tx, kind: String): Int = tx.execute(sql\"‸${kind}::Debt_kind: DebtKind{a b}\")", "sql-parameter-type",
			"pass a enum class DebtKind { a, b }, or cast it in the statement from text, as ${kind}::text::Debt_kind"},
		{"fun f(tx: Tx, n: Int): Int = tx.execute(sql\"‸$n:: double precision: Double\")", "sql-parameter-type", "from integer, as $n::integer::double precision"},
		{"fun f(tx: Tx, at: String): Int = tx.execute(sql\"‸$at::timestamp with time zone: Instant\")", "sql-parameter-type", "as $at::text::timestamp with time zone"},
		{"fun f(tx: Tx, s: String): Int = tx.execute(sql\"‸$s::date[]: List<LocalDate>\")", "sql-parameter-type", "as $s::text::date[]"},
		{"fun f(tx: Tx, ns: List<Int>): Int = tx.execute(sql\"‸$ns::bigint[]: List<Long>\")", "sql-parameter-type", "pass a List<Long>, or cast it in the statement, as $ns::type"},
		{"fun f(tx: Tx, ids: List<Int>): Int = tx.execute(sql\"‸${ids}: List<Long>\")", "sql-parameter-type", "${ids} is a List<Int>, and Postgres takes a List<Long> there"},
		{"enum class Kind { a, b }\nfun f(tx: Tx): Int = tx.execute(sql\"any(${listOf(Kind.a, Kind.‸c)}): List<K{a b}>\")", "unknown-name", "Kind has no constant c: its constants are a, b"},
		// A composite type's fields fill a data class as columns do.
		{"data class B(val id: Uuid, val name: String)\ndata class Row(val business: B)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> business: business(id: Uuid)\")",
			"sql-field-missing", "no field of column business fills B.name: business has no field name; name the property after one of its fields, or select columns"},
		{"data class B(val id: Uuid)\ndata class Row(val business: B)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> business: business(id: Uuid, legal_name: String)\")",
			"sql-field-unused", "field legal_name of column business fills no property of B: add a property legalName, or select the columns you want"},
		{"data class B(val id: Uuid)\ndata class Row(val business: B)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> business: business(id: Uuid, address_line_1: String)\")",
			"sql-field-unused", "field address_line_1 of column business fills no property of B: rename it to address_line1 and add a property addressLine1, or select the columns you want"},
		{"data class B(val id: Long)\ndata class Row(val business: B)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> business: business(id: Uuid)\")",
			"sql-column-type", "field id of column business is a Uuid, and fills B.id, a Long: make that a Uuid"},
		{"data class A(val cents: Long)\ndata class Row(val total: A)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> total: amount(cents: Long?)\")",
			"sql-nullable", "field cents of column total may be null, and fills A.cents, a Long: make that a Long?"},
		{"data class T(val id: Uuid)\ndata class Row(val storefront: T)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> storefront: tenant(id: Uuid)?\")",
			"sql-nullable", `column storefront may be null, and fills Row.storefront, a T: make that a T?, or if the column is never null, name it as "storefront!"`},
		{"data class Row(val business: String)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> business: business(id: Uuid)\")",
			"sql-column-type", "column business is a row of business, and fills Row.business, a String: make that a data class with a property for each of its fields"},
		// select b.*, where the whole row was meant.
		{"data class B(val id: Uuid, val legalName: String)\ndata class Row(val business: B)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> id: Uuid, legal_name: String\")",
			"sql-column-missing", "no column fills Row.business, a B: select a table's whole row as business, as in select b as business"},
		// A sibling's own column, business_id, is not the prefix form.
		{"data class B(val id: Uuid, val legalName: String)\ndata class Row(val id: Uuid, val businessId: Uuid, val business: B)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> id: Uuid, business_id: Uuid, legal_name: String\")",
			"sql-column-missing", "no column fills Row.business, a B: select a table's whole row as business"},
		{"data class B(val legalName: String, val legal_name: String)\ndata class Row(val business: B)\nfun f(tx: Tx): List<Row> = tx.query<Row>(‸sql\" -> business: business(legal_name: String)\")",
			"sql-field-missing", "field legal_name of column business would fill two properties, B.legal_name among them: rename one of them"},
		// Reading a row builds R and each data class in it, as their
		// constructors do.
		{"package a\nimport c.H\nfun f(tx: Tx): List<H> = tx.query<H>(‸sql\" -> b_n: Int\")\n---\npackage c\ndata class B internal constructor(val n: Int)\ndata class H(val b: B)",
			"not-visible", "B's constructor is internal to package c"},
		// The SQL pass's refusal, at its place in the literal.
		{"fun f(tx: Tx): Int = tx.execute(sql\"\"\"\n    select\n    ‸«\"\"\")", "sql-rejected", "Postgres refused this"},
		{"fun f(db: Db): Int = ‸db.execute(sql\"\")", "type-mismatch", "this is a Db where a Tx is wanted"},
		// A Tx runs no utility statement, as commit or set, in a test
		// file too (Postgres's tags, sqlpass.TestTables).
		{"fun f(tx: Tx): Int = tx.execute(‸sql\"@utility:TRANSACTIONSTMT\")", "sql-utility", "(Postgres's TRANSACTIONSTMT), and a Tx runs select, insert, update, delete and merge alone: db.tx begins and ends the transaction"},
		{"fun f(tx: Tx): Boolean = tx.exists(‸sql\"@utility:VARIABLESETSTMT\")", "sql-utility", "a setting is bound with select set_config('name', $value, true)"},
		{"/*test*/\nfun f(tx: Tx): List<Int> = tx.query<Int>(‸sql\"@utility:VARIABLESETSTMT\")", "sql-utility", "(Postgres's VARIABLESETSTMT)"},
	})
	// A data class with no column at all hides only the columns it
	// would take, not one that no property takes.
	src := "data class T(val slug: String)\ndata class Row(val id: Uuid, val owner: T)\nfun f(tx: Tx): List<Row> = tx.query<Row>(sql\" -> id: Uuid, slug: String, typo: Int\")"
	if _, errs := run(t, src); len(errs) != 2 || errs[0].Code != "sql-column-missing" || !strings.HasPrefix(errs[1].Message, "column typo fills no property") {
		t.Errorf("a missing data class: got %v, want sql-column-missing then typo unused", errs)
	}
}

// TestUnreadName checks the advice for a column, or a field, that no
// property can read, where the property it should fill is there: each
// error names the alias or the rename, and none says to add the
// property (DEV-1696).
func TestUnreadName(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"data class Row(val addressLine1: String)\nfun f(tx: Tx): List<Row> = tx.query<Row>(sql\" -> address_line_1: String\")",
			"sql-column-unused: column address_line_1 fills no property of Row: select it as address_line1, which Row.addressLine1 reads, or leave the column out"},
		{"data class B(val id: Uuid, val addressLine1: String)\ndata class Row(val business: B)\nfun f(tx: Tx): List<Row> = tx.query<Row>(sql\" -> business: business(id: Uuid, address_line_1: String)\")",
			"sql-field-missing: no field of column business fills B.addressLine1: business has no field address_line1; rename the field address_line_1 to address_line1, which B.addressLine1 reads, or select columns"},
		{"data class B(val id: Uuid, val addressLine1: String)\ndata class Row(val business: B)\nfun f(tx: Tx): List<Row> = tx.query<Row>(sql\" -> business: business(id: Uuid, address_line_1: String)\")",
			"sql-field-unused: field address_line_1 of column business fills no property of B: rename it to address_line1, which B.addressLine1 reads, or select the columns you want"},
	} {
		_, errs := run(t, c.src)
		if !slices.ContainsFunc(errs, func(e *syntax.Error) bool { return strings.HasSuffix(e.Error(), c.want) }) {
			t.Errorf("%s\n got %v\nwant one ending %s", c.src, errs, c.want)
		}
	}
}

// Section 10.7: db.tx, whose block is a raise scope where the
// enclosing fun returns an Either, and tx.atomically.
func TestTransactions(t *testing.T) {
	passes(t,
		"fun f(db: Db): Int = db.tx { tx -> tx.execute(sql\"\") }",
		"fun f(db: Db): Int = db.tx(serializable = true) { tx -> tx.execute(sql\"\") }",
		"fun f(db: Db, n: Int): Either<String, Int> = db.tx { tx ->\n    if (n < 0) raise(\"negative\")\n    tx.execute(sql\"\")\n}",
		// The enclosing fun settles E, though nothing is wanted.
		"fun f(db: Db): Either<String, Int> {\n    val r = db.tx { tx -> raise(\"no\") }\n    return r\n}",
		"fun f(db: Db, n: Int): Either<String, Int> = db.tx { tx ->\n    tx.atomically {\n        ensure(n > 0) { \"not positive\" }\n        n\n    }\n}",
		"fun f(tx: Tx): Int = tx.atomically { tx.execute(sql\"\") }",
		"fun Db.f(): Either<String, Int> = tx { tx -> raise(\"no\") }",
		// A SerializableTx fits a Tx, and db.tx(serializable = true)
		// hands its block one, in either form.
		"fun g(tx: Tx): Int = tx.execute(sql\"\")\nfun h(tx: SerializableTx): Int = g(tx) + tx.execute(sql\"\")\nfun f(db: Db): Int = db.tx(serializable = true) { tx -> h(tx) }",
		"fun h(tx: SerializableTx): Int = 1\nfun f(db: Db): Either<String, Int> = db.tx(serializable = true) { tx -> ensure(h(tx) > 0) { \"no\" }\n    1\n}",
	)
	refused(t, [][3]string{
		{"fun h(tx: SerializableTx): Int = 1\nfun f(tx: Tx): Int = h(‸tx)", "needs-serializable", "h takes a SerializableTx and this is a Tx, which is not rerun on a conflict: call a function that locks, take a SerializableTx, or open"},
		{"fun h(tx: SerializableTx): Int = 1\nfun f(db: Db): Int = db.tx { tx -> h(‸tx) }", "needs-serializable", "h takes a SerializableTx and this is a Tx, which is not rerun on a conflict: call a function that locks, take a SerializableTx, or open"},
		{"fun f(db: Db): Int = db.tx { tx -> ‸raise(\"no\") }", "raise-scope", "this is not a raise scope"},
		{"fun f(db: Db): Either<String, Int> = db.tx { tx -> raise(‸1) }", "type-mismatch", "this is an Int where a String is wanted"},
		{"fun f(db: Db): Either<String, Int> {\n    ‸db.tx { tx -> 1 }\n    return 1.right()\n}", "either-dropped", "this Either<String, Int> is dropped"},
	})
}

// Section 11: a marked fun, val or constructor is used only in a file
// that opts in to its marker.
func TestMarkers(t *testing.T) {
	marked := "package a\n@RequiresOptIn\nannotation class M\n@M\nfun f(): Int = 1\n@M\nval limit: Int = 2\ndata class H @M constructor(val n: Int)\n---\n"
	lists := "import kogo.rpc.Request\n@RequiresOptIn\nannotation class M\ndata class E(val n: Int)\n" +
		"@M fun c(tx: Tx, env: E, request: Request): Either<String, Unit> = either { }\n" +
		"@M fun g(tx: Tx, env: E, request: Request): Either<String, Int> = either { 1 }\n" +
		"@M fun o(db: Db, env: E, request: Request, input: Unit): Either<String, Unit> = either { }\n" +
		"@M fun k(db: Db, env: E, input: Unit): Either<String, String> = either { \"\" }\n" +
		"fun u(db: Db, env: E, request: Request, input: Unit): Either<String, Unit> = either { }\n" +
		"fun w(env: E, n: Int, input: Unit): Either<String, Unit> = either { }\n"
	list := func(l string) string { return "package kogo.rpc\nexternal class Request\n---\n" + lists + l }
	passes(t,
		"package kogo.rpc\nexternal class Request\n---\n@file:OptIn(M::class)\npackage t\n"+lists+"api l checkedBy c { o ungated, w gatedBy g }\ncommands m { k }",
		marked+"@file:OptIn(M::class)\npackage b\nimport a.M\nimport a.f\nimport a.limit\nfun g(): Int = f() + limit",
		marked+"package b\nimport a.H\nfun g(h: H): Int = h.n",
	)
	refused(t, [][3]string{
		{marked + "package b\nimport a.f\nfun g(): Int = ‸f()", "opt-in", "f is marked @M: begin this file with @file:OptIn(M::class)"},
		{marked + "package b\nimport a.limit\nfun g(): Int = ‸limit", "opt-in", "limit is marked @M"},
		{marked + "package a\nfun g(): Int = ‸f()", "opt-in", "f is marked @M"},
		// Naming a marked fun in a list is a use of it.
		{list("api l checkedBy ‸c { u ungated }"), "opt-in", "c is marked @M"},
		{list("api l unchecked { ‸o ungated }"), "opt-in", "o is marked @M"},
		{list("api l unchecked { w gatedBy ‸g }"), "opt-in", "g is marked @M"},
		{list("commands l { ‸k }"), "opt-in", "k is marked @M"},
		{"data class X(val n: Int)\n‸@X\nfun f() {}", "marker", "X is not a marker: a marker is declared @RequiresOptIn annotation class X"},
		{"@file:OptIn(‸X::class)\npackage t\ndata class X(val n: Int)", "marker", "X is not a marker"},
		{"‸@Marker\nfun f() {}", "unknown-name", "nothing named Marker"},
		{"‸annotation class M", "marker", "@RequiresOptIn annotation class M"},
		{"@RequiresOptIn\nannotation class M\n‸@M\ndata class X(val n: Int)", "marker", "a marker goes on a fun, a val or a constructor"},
		{"@RequiresOptIn\nannotation class M\nfun f(m: ‸M) {}", "not-a-type", "M is a marker, not a type"},
	})
}

// @ForHost goes on a top-level val that Go may be given, and nowhere
// else (spec/13-bindings.md 13.2); beside a marker it is no marker.
func TestForHost(t *testing.T) {
	passes(t,
		"package a\n@ForHost const val version: String = \"v1\"\n@ForHost\nval limit: Int = 2",
		"package a\n@RequiresOptIn\nannotation class M\n@ForHost @M\nval limit: Int = 2\n---\n@file:OptIn(M::class)\npackage b\nimport a.M\nimport a.limit\nfun g(): Int = limit",
	)
	only := "@ForHost goes only on a top-level val, which the application's Go reads: put the value in one, @ForHost val name: Type = ..., or take @ForHost off"
	refused(t, [][3]string{
		{"‸@ForHost\nfun f(): Int = 1", "for-host", only},
		{"‸@ForHost\ndata class X(val n: Int)", "for-host", only},
		{"data class X ‸@ForHost constructor(val n: Int)", "for-host", only},
		{"data class X(@property:‸ForHost val n: Int)", "for-host", only},
		{"interface I {\n    ‸@ForHost val n: Int\n}", "for-host", only},
		{"‸@ForHost\nval Int.twice: Int get() = this * 2", "for-host", only},
		{"‸@ForHost\nprivate val n: Int = 1", "for-host", "@ForHost hands n to the application's Go, and a private val is its file's alone: take private off, or @ForHost"},
		{"package kogo\n‸@ForHost external val n: Int", "for-host", "n is external, Go's own already: take @ForHost off"},
		{"‸@RequiresOptIn\nannotation class ForHost", "marker", "ForHost is Kogo's own annotation (spec/13-bindings.md 13.2): name the marker otherwise"},
	})
	// A val whose type holds a function hands Go a fun to call.
	fun := "its type holds a function, which Go could call with a Db of its own: hand Go a value, not a fun, or take @ForHost off"
	refused(t, [][3]string{
		{"‸@ForHost\nval f: (Int) -> Int = { n -> n }", "for-host", "@ForHost hands f to the application's Go, and " + fun},
		{"‸@ForHost\nval f: ((Int) -> Int)? = null", "for-host", fun},
		{"‸@ForHost\nval fs: List<(Int) -> Int> = listOf()", "for-host", fun},
		{"data class Box(val n: Int, val inner: Inner?)\ndata class Inner(val f: (Int) -> Int)\n‸@ForHost\nval b: Box = Box(1, null)", "for-host", fun},
		{"data class Box<T>(val t: T)\n‸@ForHost\nval b: Box<(Int) -> Int> = Box { n: Int -> n }", "for-host", fun},
		{"sealed interface Way {\n    data object None : Way\n    data class By(val f: (Int) -> Int) : Way\n}\n‸@ForHost\nval w: Way = Way.None", "for-host", fun},
		{"interface Base {\n    val hook: (Int) -> Int\n}\ndata class R(val b: Base?)\n‸@ForHost\nval r: R = R(null)", "for-host", fun},
	})
	passes(t,
		"data class Tree(val n: Int, val kids: List<Tree>)\n@ForHost\nval t: Tree = Tree(1, listOf())",
		"interface Regime {\n    fun rate(n: Int): Int\n}\ndata class R(val r: Regime?)\n@ForHost\nval r: R = R(null)",
		"sealed interface Way {\n    data object None : Way\n    data class Then(val next: Way) : Way\n}\n@ForHost\nval w: Way = Way.None",
	)
}

// The guarantee a marked constructor makes (spec.md 11): each way of
// making a value of the data class, refused in a file without the
// opt-in, and with it the ones the opt-in allows. A new way of making
// a data class adds a row here and a clause to section 11.
func TestMarkedConstructor(t *testing.T) {
	head := "package kogo.rpc\nexternal class Request\n---\npackage a\n@RequiresOptIn\nannotation class M\ndata class H @M constructor(val n: Int)\n---\n"
	body := "package b\nimport a.H\nimport a.M\nimport kogo.rpc.Request\ndata class Env(val n: Int)\n"
	opt := "H is marked @M: begin this file with @file:OptIn(M::class)"
	wire := "whose constructor is marked @M, and no request makes one: take the id or the slug in the input and make the value with the function that checks it"
	for _, c := range []struct{ src, code, fix, withOptIn string }{
		{"fun g(): H = ‸H(1)", "opt-in", opt, ""},
		{"fun g(h: H): H = h.‸copy(n = 2)", "opt-in", opt, ""},
		{"fun g(tx: Tx): List<H> = tx.query<H>(‸sql\" -> n: Int\")", "opt-in", opt, ""},
		// The wire stays shut with the opt-in: a request is not trusted.
		{"api ops unchecked { ‸f ungated }\n" + op("H", "Unit"), "wire", "f's input is a H, " + wire, wire},
		{"data class In(val h: H?)\napi ops unchecked { ‸f ungated }\n" + op("In", "Unit"), "wire", "f's input holds In.h: H?, " + wire, wire},
		{"api ops unchecked { ‸f ungated }\n" + op("List<H>", "Unit"), "wire", "f's input holds a H, " + wire, wire},
		// An answer reaches In first; the input is walked still.
		{"data class In(val h: H)\napi ops unchecked { g ungated, ‸f ungated }\n" + op("In", "Unit") + strings.ReplaceAll(op("Unit", "In"), "fun f", "fun g"), "wire", "f's input holds In.h: H, " + wire, wire},
	} {
		refused(t, [][3]string{{head + body + c.src, c.code, c.fix}})
		if src := head + "@file:OptIn(M::class)\n" + body + c.src; c.withOptIn == "" {
			passes(t, strings.Replace(src, "‸", "", 1))
		} else {
			refused(t, [][3]string{{src, c.code, c.withOptIn}})
		}
	}
	// Answering with one makes none.
	passes(t, head+body+"api ops unchecked { f ungated }\n"+op("Unit", "H"))
}

// A constructor that is private or internal is a wall as a marked one
// is (spec/15-operations.md 15.4): no input holds its class, alone, nested or in a
// List, and an answer may.
func TestWalledConstructorOnTheWire(t *testing.T) {
	head := "package kogo.rpc\nexternal class Request\n---\nimport kogo.rpc.Request\ndata class Env(val n: Int)\n"
	why := ", and no request makes one: take the id or the slug in the input and make the value with the function that checks it"
	for _, wall := range []string{"private", "internal"} {
		h := "data class H " + wall + " constructor(val n: Int)\n"
		ctor := "whose constructor is " + wall + why
		refused(t, [][3]string{
			{head + h + "api ops unchecked { ‸f ungated }\n" + op("H", "Unit"), "wire", "f's input is a H, " + ctor},
			{head + h + "data class In(val h: H?)\napi ops unchecked { ‸f ungated }\n" + op("In", "Unit"), "wire", "f's input holds In.h: H?, " + ctor},
			{head + h + "api ops unchecked { ‸f ungated }\n" + op("List<H>", "Unit"), "wire", "f's input holds a H, " + ctor},
		})
		passes(t, head+h+"api ops unchecked { f ungated }\n"+op("Unit", "H"))
	}
}

// For each literal, what each parameter binds and the property each
// column fills.
func TestSQLFacts(t *testing.T) {
	info, errs := run(t, `data class Tenant(val id: Uuid, val slug: String)
data class Row(val id: Uuid, val tenant: Tenant?)
fun f(tx: Tx, id: Uuid, n: Int): List<Row> = tx.query<Row>(sql"$id: Uuid, ${n + 1}: Int, $id -> tenant_slug: String??, id: Uuid, tenant_id: Uuid??")`)
	if errs != nil {
		t.Fatal(errs)
	}
	for lit, q := range info.SQL {
		if q.Row.String() != "Row" || fmt.Sprint(q.Paths) != "[[1 1] [0] [1 0]]" {
			t.Errorf("row %s filled by %v, want Row by [[1 1] [0] [1 0]]", q.Row, q.Paths)
		}
		if len(q.Args) != 2 || q.Args[0] != lit.Params[0].Expr || q.Args[1] != lit.Params[1].Expr || info.Uses[q.Args[0]].(*Var).Kind != Param {
			t.Errorf("arguments %v, want $id, the parameter, and ${n + 1}", q.Args)
		}
	}
}

// Section 9: what can fail, line by line, leaving out either's block,
// which is a raise scope.
func TestFailsFacts(t *testing.T) {
	src := `fun parsePercent(text: String): Either<String, Int> = either {
    val n = text.toIntOrNull() ?: raise("Enter a number.")
    ensure(n in 0..100) { "Enter a percentage from 0 to 100." }
    n
}
fun twice(text: String): Either<String, Int> = either {
    val n = parsePercent(text).bind()
    listOf(1, 2).map { parsePercent(text).bind() }.size + n
}`
	want := `2 call String
3 call String
7 call String
8 call String
8 lambda String
fun parsePercent String
fun twice String`
	info, errs := run(t, src)
	if errs != nil {
		t.Fatalf("%s\n%v", src, errs)
	}
	var got []string
	for n, e := range info.Fails {
		switch n := n.(type) {
		case *syntax.FunDecl:
			if info.Funcs[n].Pkg == "t" {
				got = append(got, fmt.Sprintf("fun %s %s", n.Name, e))
			}
		case *syntax.Call:
			got = append(got, fmt.Sprintf("%d call %s", n.At().Line-1, e))
		case *syntax.Lambda:
			if info.Types[n].(*FuncType).Receiver == nil {
				got = append(got, fmt.Sprintf("%d lambda %s", n.At().Line-1, e))
			}
		}
	}
	if slices.Sort(got); strings.Join(got, "\n") != want {
		t.Errorf("%s\n got %s\nwant %s", src, strings.Join(got, "\n"), want)
	}
	// A lambda that returns an Either does not fail: its value is the
	// Either, which its type says.
	info, _ = run(t, "fun f(x: Either<String, Int>): Either<String, Int> = x.flatMap { it.right() }")
	for n, e := range info.Fails {
		if _, ok := n.(*syntax.Lambda); ok {
			t.Errorf("the lambda of flatMap: got %v, want it not to fail", e)
		}
	}
	// A call that fails in a lambda of a call that failed leaves the
	// raise scope around it as it was.
	info, _ = run(t, "fun g(): Either<String, Int> = either { 1 }\nfun f(): Either<String, Int> = either<String, Int> { h(1) { g().bind() } }")
	for n, e := range info.Fails {
		if l, ok := n.(*syntax.Lambda); ok && info.Types[l].(*FuncType).Receiver != nil && e.String() != "String" {
			t.Errorf("either's block: got %v, want it to fail with String", e)
		}
	}
}

var update = flag.Bool("update", false, "rewrite testdata/*.facts from the checker")

// The facts of whole examples, as the emitter will read them: one
// line for each node that has any, in source order.
func TestFacts(t *testing.T) {
	pre, err := prelude.Files()
	if err != nil {
		t.Fatal(err)
	}
	var files []*syntax.File
	names := []string{"00_cents", "00_booking", "01_pay", "02_discount", "03_abn", "04_sealed_when", "05_enum_when", "06_nullable",
		"07_either", "09_error_layers", "20_interface_loop_time"}
	for _, name := range names {
		src, err := os.ReadFile("../examples/" + name + ".kg")
		if err != nil {
			t.Fatal(err)
		}
		f, err := syntax.Parse(name+".kg", src)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	info, errs := Check(pre, files, nil)
	if errs != nil {
		t.Fatalf("examples 00 to 07, 09 and 20: %v", errs)
	}
	for _, name := range []string{"01_pay", "04_sealed_when", "06_nullable", "07_either"} {
		i := slices.IndexFunc(files, func(f *syntax.File) bool { return f.Name == name+".kg" })
		got, golden := dump(info, files[i]), "testdata/"+name+".facts"
		if *update {
			os.WriteFile(golden, []byte(got), 0o644)
		}
		want, _ := os.ReadFile(golden)
		gotLines, wantLines := strings.Split(got, "\n"), strings.Split(string(want), "\n")
		for i := range max(len(gotLines), len(wantLines)) {
			if i >= len(gotLines) || i >= len(wantLines) || gotLines[i] != wantLines[i] {
				t.Fatalf("line %d of %s:\n got %s\nwant %s", i+1, golden, at(gotLines, i), at(wantLines, i))
			}
		}
	}
}

func at(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return "(the end)"
}

// dump prints what info holds for the nodes of one file, a line for
// each fact, in source order.
func dump(info *Info, f *syntax.File) string {
	rows := map[syntax.Node][]string{}
	add := func(n syntax.Node, format string, args ...any) {
		rows[n] = append(rows[n], fmt.Sprintf(format, args...))
	}
	object := func(o Object) string {
		switch o := o.(type) {
		case *Var:
			kind := []string{"local", "parameter", "property", "top-level val", "constant"}[o.Kind]
			if o.Owner != nil {
				return kind + " " + o.Owner.Name + "." + o.Name
			}
			return kind + " " + o.Name
		case *Func:
			return []string{"", "", "method ", "constructor ", "copy ", "toString "}[o.Kind] + describe(o, nil)
		}
		return "type " + o.(*TypeDecl).Name
	}
	mine := map[syntax.Node]bool{}
	syntax.Walk(f, func(n syntax.Node) { mine[n] = true })
	for n, t := range info.Types {
		if mine[n] {
			add(n, ": %s", t)
		}
	}
	for n, o := range info.Uses {
		if mine[n] {
			add(n, "is %s", object(o))
		}
	}
	for n := range info.Narrowed {
		if mine[n] {
			add(n, "narrowed from %s", info.Uses[n].(*Var).Type)
		}
	}
	for n, call := range info.Calls {
		if !mine[n] {
			continue
		}
		on := "no receiver"
		if call.Receiver != nil {
			on = "on its receiver"
		} else if call.Func != nil && call.Func.Receiver != nil {
			on = "on this"
			if r, ok := call.Func.Receiver.(*Named); ok && r.Decl.Name == "Raise" {
				on = "on the raise scope"
			}
		}
		var args []string
		for _, as := range call.Args {
			args = append(args, fmt.Sprint(len(as)))
		}
		if call.Func == nil {
			add(n, "calls a value, arguments per parameter [%s]", strings.Join(args, " "))
		} else {
			add(n, "calls %s%s, %s, arguments per parameter [%s]", object(call.Func), list(" with <", call.TypeArgs, ">"), on, strings.Join(args, " "))
		}
	}
	for n, vs := range info.Vars {
		for _, v := range vs {
			if mine[n] {
				add(n, "declares %s: %s", object(v), v.Type)
			}
		}
	}
	for n, fn := range info.Funcs {
		if mine[n] {
			add(n, "declares %s", object(fn))
		}
	}
	for d, td := range info.Classes {
		if mine[d] {
			add(d, "declares type %s", td.Name)
		}
	}
	for n, e := range info.Fails {
		if mine[n] {
			add(n, "fails with %s", e)
		}
	}
	var lines []string
	for n, facts := range rows {
		slices.Sort(facts)
		pos := n.At()
		lines = append(lines, fmt.Sprintf("%3d:%-3d %s", pos.Line, pos.Column, fmt.Sprintf("%T ", n)[len("*syntax."):]+strings.Join(facts, "; ")))
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n") + "\n"
}

// What kotlinc refuses, kogo check refuses (spec.md 1): each form has
// its file in kotlin/refused, which mise run kotlin checks against
// both. These are the cases beside them: what stays accepted, and
// what kotlinc takes and Kogo refuses.
func TestKotlinRefuses(t *testing.T) {
	passes(t,
		"fun f(x: Int, y: Int): Boolean = x < (y + 1)",
		"fun f(x: Int, y: Int): Boolean = x < (if (y >= 115) 1 else 2)",
		"fun g(x: Int, y: Int?): Int = 1\nfun g(x: Int?, y: Int): Int = 2",
		"const val a: Int = 1\nconst val b: Int = -a + 1\nconst val s: String = \"x$b\"",
		"private data class H(val n: Int)\nprivate fun f(h: H): Int = h.n",
		"val <T> List<T>.two: Int\n    get() = 2",
		"fun f(x: List<Int>): Int = 1\n---\npackage t\nfun f(x: List<String>): Int = 2",
		"fun f(x: List<Int>): Int = 1\nfun f(x: List<String>): String = \"2\"",
		"fun f(x: Int): Boolean = x < (listOf<Int>(1).size)",
		"private sealed interface S {\n    data class A(val next: S?) : S\n}",
		// An extension Kotlin has only as an extension.
		"fun <T> List<T>.last(): T = this.get(0)",
		"fun Int.contains(x: Int): Boolean = true\nfun Boolean.second(): Int = 1",
		// A member JVM-only, which Kotlin hides, and a fun named for a
		// member val or a val for a member fun: Kotlin calls each extension.
		"fun String.strip(): String = this",
		"fun Int.describeConstable(): Int = 1",
		"enum class E { A }\nfun E.ordinal(): Int = 1",
		"fun Pair<Int, Int>.first(): Int = 1",
		"fun <T> List<T>.size(): Int = 1",
		"val <T> List<T>.isEmpty: Boolean\n    get() = true",
		// A function type's only member is invoke.
		"fun (() -> Int).call(): Int = 5",
	)
	outside := "\n---\npackage kogo\nexternal class Decimal\n---\npackage kogo.time\nexternal class LocalDate\nenum class DayOfWeek { MONDAY }"
	rule := "data class Rule(val name: String, val test: (Long) -> Boolean)\n"
	refused(t, [][3]string{
		{"fun f(): Int = when {\n    ‸is Int -> 33\n    else -> 34\n}", "when-branch", "is tests a when's subject, and this when has none"},
		{"fun f(g: () -> Int): String = \"${‸g}\"", "function-text", "a () -> Int in a template writes a function as Kotlin writes its class and an identity that changes every run: write a name"},
		{"val a: Int = 1\n‸fun f() = a + 1", "return-type", "state its return type, fun f(...): Int"},
		// A local fun in a lambda that a failed trial reads again is
		// refused once.
		{"fun f(xs: List<Int>): List<Int> {\n    return xs + listOf(2).map { n ->\n        ‸fun g() = g()\n        n\n    }.size\n}\n---\npackage kogo\nexternal fun <T> List<T>.plus(elements: List<T>): List<T>", "return-type", "g takes its return type from a fun that takes its own from g"},
		{"fun <A> f(a: A?): Int = 1\n---\npackage t\n‸fun <B> f(b: B): Int = 2", "duplicate", "rename one"},
		{"fun pick(f: () -> Int): Int = f()\nfun pick(f: () -> String): String = f()\nfun g(): Int = ‸pick { 1 }", "ambiguous-call", "rename one of"},
		{rule + "fun f(r: Rule): String = r.‸toString()", "function-text", "a Rule in toString() writes a function as Kotlin writes its class and an identity that changes every run, and Rule's property test holds one"},
		{rule + "fun f(r: Rule?): String = \"rule $‸r\"", "function-text", "a Rule? in a template writes a function as Kotlin writes its class and an identity that changes every run, and Rule's property test holds one"},
		// An extension named for a member Kotlin has: Kotlin calls the member.
		{"‸fun <T> List<T>.indexOf(element: T): Int = 0", "extension-member", "List<T> has a member function indexOf in Kotlin, which Kotlin calls over an extension of that name wherever it fits, so the text can mean two things: name the extension otherwise"},
		{"‸val <T> List<T>.size: Int\n    get() = 1", "extension-member", "List<T> has a member property size in Kotlin"},
		{"enum class E { A }\n‸val E.ordinal: Int\n    get() = 1", "extension-member", "E has a member property ordinal in Kotlin"},
		{"‸val Pair<Int, Int>.first: Int\n    get() = 1", "extension-member", "Pair<Int, Int> has a member property first in Kotlin"},
		{"‸fun String.isEmpty(): Boolean = true", "extension-member", "String has a member function isEmpty in Kotlin"},
		// The class Kotlin gives a type of the prelude has members too: a
		// Java one its methods, and a property for each getX() and isX().
		{"import kogo.Decimal\n‸fun Decimal.compareTo(o: Decimal): Int = 1" + outside, "extension-member", "Decimal has a member function compareTo in Kotlin"},
		{"import kogo.Decimal\n‸fun Decimal.toLong(): Long = 1L" + outside, "extension-member", "Decimal has a member function toLong in Kotlin"},
		{"import kogo.mail.Tag\n‸fun Tag.component1(): Int = 1\n---\npackage kogo.mail\ndata class Tag(val a: Int)", "extension-member", "Tag has a member function component1 in Kotlin"},
		{"import kogo.time.LocalDate\n‸val LocalDate.isLeapYear: Boolean\n    get() = true" + outside, "extension-member", "LocalDate has a member property isLeapYear in Kotlin"},
		{"import kogo.time.DayOfWeek\n‸fun DayOfWeek.plus(days: Long): Int = 1" + outside, "extension-member", "DayOfWeek has a member function plus in Kotlin"},
		{"‸fun <E, A> Either.Left<E>.getOrNull(): A? = null", "extension-member", "Either.Left<E> has a member function getOrNull in Kotlin"},
		// toString, equals and hashCode are members of every type.
		{"sealed interface S\n‸fun S.equals(o: S): Boolean = true", "extension-member", "S has a member function equals in Kotlin"},
		{"data class P(val a: Int)\n‸fun P.toString(): String = \"p\"", "extension-member", "P has a member function toString in Kotlin"},
		{"‸fun <T> T.hashCode(): Int = 1", "extension-member", "T has a member function hashCode in Kotlin"},
		{"‸fun (() -> Int).invoke(): Int = 5", "extension-member", "() -> Int has a member function invoke in Kotlin"},
		// A bare T is any type, and has every type's members.
		{"‸fun <T> T.invoke(): Int = 6", "extension-member", "T is any type, and a function type has a member function invoke in Kotlin"},
		{"‸fun <T> T.indexOf(element: Long): Int = -7", "extension-member", "T is any type, and List has a member function indexOf in Kotlin"},
		{"‸val <T> T.ordinal: Int\n    get() = -1", "extension-member", "T is any type, and Enum has a member property ordinal in Kotlin"},
		{"‸fun <T> T.containsKey(key: String): Boolean = false", "extension-member", "T is any type, and Map has a member function containsKey"},
		{"data class Quad(val a: Long, val b: Long, val c: Long, val d: Long)\n‸fun <T> T.component4(): String = \"mine\"", "extension-member", "T is any type, and a data class of 4 properties has a member function component4 in Kotlin"},
		// A program's data class has componentN for each property.
		{"data class Crate(val limit: Long)\n‸fun Crate.component1(): Long = -5L", "extension-member", "Crate has a member function component1 in Kotlin"},
		// An internal name beside a public one of its package (spec.md 2).
		{"package shop\nfun rate(x: Long): String = \"public\"\ninternal ‸fun rate(x: Int): String = \"internal\"", "internal", "rate is internal and a public rate of package shop shares its name; Kotlin's internal is the module's, so another package's use of rate could mean this one in Kotlin and never does in Kogo (spec.md 2): rename it, or make it public"},
		{"package shop\nval rate: Long = 1L\ninternal ‸val Long.rate: Long\n    get() = 2L", "internal", "rate is internal and a public rate"},
		{"package shop\ndata class Money(val c: Long)\ninternal ‸fun Money.badge(): String = \"i\"\n---\npackage shop\nfun Money.badge(prefix: String): String = prefix", "internal", "badge is internal and a public badge"},
		{"package shop\nval gate: (Long) -> Boolean = { it > 0L }\ninternal ‸fun gate(x: Long): Boolean = false", "internal", "gate is internal and a public gate"},
		// A short name in a sealed interface's body that is nested there (spec.md 3.2).
		{"val Gone: String = \"top\"\nsealed interface Trouble {\n    fun other(): String\n    data object Gone : Trouble {\n        override fun other(): String = ‸Gone\n    }\n}", "nested-short", "in the body of Trouble Kotlin reads Gone as Trouble.Gone, nested there, and Kogo reads a short name as no nested type: write Trouble.Gone in full (spec.md 3.2)"},
		{"fun Bad(why: String): String = why\nsealed interface Trouble {\n    fun more(): String\n    data class Bad(val why: String) : Trouble {\n        override fun more(): String = \"${‸Bad(\"x\")}\"\n    }\n}", "nested-short", "write Trouble.Bad in full"},
		{"data class Mark(val v: String)\nsealed interface Trouble {\n    data class Mark(val text: String) : Trouble\n    data class Holds(val m: ‸Mark) : Trouble\n}", "nested-short", "write Trouble.Mark in full"},
	})
	passes(t,
		// Two internal ones, or a private one, beside nothing public.
		"package shop\ninternal fun rate(x: Long): String = \"a\"\ninternal fun rate(x: Int): String = \"b\"\nprivate fun tag(): Int = 1",
		// A read of a val is never a call of a fun.
		"package shop\ndata class Row(val id: Long)\nval Row.admin: Boolean\n    get() = true\ninternal fun Row.admin(x: Long): Boolean = id == x",
		// A member of the other kind, a static and what Kotlin hides are free,
		// and so is the name on a program's own type.
		"import kogo.Decimal\nimport kogo.time.LocalDate\nval Decimal.scale: Int\n    get() = 1\nfun LocalDate.year(): Int = 1\nfun LocalDate.of(y: Int): Int = y\nfun LocalDate.getClass(): Int = 1\nfun Decimal.longValue(): Int = 1"+outside,
		"data class Decimal(val units: Long)\nfun Decimal.compareTo(o: Decimal): Int = 1\nenum class DayOfWeek { MONDAY }\nfun DayOfWeek.plus(days: Long): Int = 1",
		// componentN past a data class's properties is no member.
		"data class Crate(val limit: Long)\nfun Crate.component2(): Long = 1L",
		// In full, the nested one is meant, as in Kotlin.
		"val Gone: String = \"top\"\nsealed interface Trouble {\n    fun other(): String\n    data object Gone : Trouble {\n        override fun other(): String = \"${Trouble.Gone}\"\n    }\n}",
	)
}

// An extension's receiver is not nullable behind a typealias either
// (spec.md 5); the parser refuses a written ?.
func TestNullableReceiver(t *testing.T) {
	passes(t,
		"typealias Thunk = () -> Int\nfun Thunk.twice(): Int = this() * 2",
		"typealias Thunk = (() -> Int)?\nfun twice(t: Thunk): Int = if (t != null) t() * 2 else 0",
		"typealias Names = List<String?>\nfun Names.count(): Int = size",
	)
	refused(t, [][3]string{
		{"typealias Thunk = (() -> Int)?\nfun ‸Thunk.invoke(): Int = 5", "nullable-receiver", "an extension's receiver is not nullable, and this one is a typealias of (() -> Int)?: take the value as a parameter"},
		{"typealias Name = String?\nval ‸Name.n: Int\n    get() = 1", "nullable-receiver", "take the value as a parameter"},
	})
}

// A bare name read through an implicit this that Kotlin finds on the
// receiver, a member of its type or its library's extension, and Kogo
// at the top level, is refused (spec.md 5.2); DEV-1780's finding 2.
func TestThisMember(t *testing.T) {
	zdt := "\n---\npackage kogo.time\nexternal class ZoneId\nexternal class ZonedDateTime\nexternal class LocalDate\nexternal class Clock\nexternal class TemporalAdjuster\nenum class DayOfWeek { MONDAY }\nexternal val LocalDate.year: Int\nexternal fun ZonedDateTime.toLocalDate(): LocalDate\n---\npackage kogo\nexternal class Decimal"
	mail := "\n---\npackage kogo.mail\ndata class Address(val name: String, val address: String)"
	passes(t,
		// The prelude has it on the receiver: Kogo reads it there too.
		"package a\nimport kogo.time.LocalDate\nval year: Int = 1999\nfun LocalDate.y(): Int = year"+zdt,
		// Kotlin has none on the receiver: both read the top-level one.
		"package a\nimport kogo.time.ZonedDateTime\nval label: String = \"x\"\nfun ZonedDateTime.l(): String = label"+zdt,
		"val zone: Long = 1L\nfun Long.z(): Long = this + zone",
		// A local, a parameter, and a name written with its receiver.
		"fun List<Long>.f(indices: Long): Long = indices",
		"fun List<Long>.f(): Int {\n    val lastIndex = 0\n    return lastIndex\n}",
		"fun List<Long>.f(): Int {\n    fun indexOf(x: Long): Int = 0\n    return indexOf(1L)\n}",
		"fun indexOf(xs: List<Long>, x: Long): Int = 0\nfun g(xs: List<Long>): Int = indexOf(xs, 1L)",
		// A data class's properties are read there; component2 of a
		// class with one property is no member of it.
		"interface F {\n    fun f(): Long\n}\nfun component2(): Long = 1L\ndata class P(val n: Long) : F {\n    override fun f(): Long = n + component2()\n}",
		// The prelude's own top-level names are its stand-ins.
		"fun List<Long>.f(): List<Long> = listOf(1L)",
		// Kotlin hides BigDecimal's longValue, and isAfter() takes a
		// parameter, so it is no property: both read the top-level one.
		"package a\nimport kogo.Decimal\nfun longValue(): Long = 1L\nfun Decimal.f(): Long = longValue()"+zdt,
		"package a\nimport kogo.time.LocalDate\nval isAfter: Boolean = false\nfun LocalDate.f(): Boolean = isAfter"+zdt,
		// MutableList's sort is no extension Kotlin finds on a List.
		"fun sort(xs: List<Long>): Int = 0\nfun List<Long>.f(): Int = sort(this)",
		// A bare T has no invoke, and a function type no property.
		"fun invoke(): Int = -100\nfun <T> T.f(): Int = invoke()",
		"val invoke: Int = -100\nfun (() -> Int).f(): Int = invoke",
		// year is LocalDate's property, no function: year() is the val's.
		"package a\nimport kogo.time.ZonedDateTime\nval year: () -> Long = { -1L }\nfun ZonedDateTime.f(): Long = year()"+zdt,
		// What Kotlin hides or keeps internal, and a type of the program's own.
		"package a\nimport kogo.time.DayOfWeek\nfun getDeclaringClass(): Int = 1\nfun DayOfWeek.f(): Int = getDeclaringClass()"+zdt,
		"val mostSignificantBits: Long = -5L\nfun Uuid.f(): Long = mostSignificantBits",
		"data class Clock(val at: Long)\nfun millis(): Long = 1L\nfun Clock.f(): Long = millis()",
		"package a\nimport kogo.mail.Address\nfun component3(): Int = 1\nfun Address.f(): Int = component3()"+mail,
	)
	refused(t, [][3]string{
		{"package a\nimport kogo.time.ZoneId\nimport kogo.time.ZonedDateTime\nval zone: Int = 1\nfun ZonedDateTime.z(): Int = ‸zone" + zdt, "this-member", "in Kotlin zone here can be this ZonedDateTime's property zone, a member or its library's extension, which the prelude lacks, so Kogo reads the top-level zone instead: rename the top-level zone, or pass the value in as a parameter"},
		{"package a\nimport kogo.time.ZonedDateTime\nval year: Int = 1999\nfun ZonedDateTime.y(): Int = ‸year" + zdt, "this-member", "this ZonedDateTime's property year"},
		{"package a\nimport kogo.Decimal\nfun toLong(): Long = 1L\nfun Decimal.f(): Long = ‸toLong()" + zdt, "this-member", "this Decimal's function toLong"},
		{"package a\nimport kogo.time.LocalDate\nval isLeapYear: Boolean = false\nfun LocalDate.f(): Boolean = ‸isLeapYear" + zdt, "this-member", "this LocalDate's property isLeapYear"},
		{"enum class Tier { Gold }\nval ordinal: Int = -1\nfun Tier.rank(): Int = ‸ordinal", "this-member", "this Tier's property ordinal"},
		{"val values: List<Long> = listOf(1L)\nfun Map<String, Long>.all(): String = \"$‸values\"", "this-member", "this Map<String, Long>'s property values"},
		{"fun indexOf(x: Long): Int = -7\nfun List<Long>.where(v: Long): Int = ‸indexOf(v)", "this-member", "this List<Long>'s function indexOf"},
		{"fun isLeft(): Boolean = false\nfun Either<String, Long>.failed(): Boolean = ‸isLeft()", "this-member", "this Either<String, Long>'s function isLeft"},
		// Kotlin's library extensions, as well as members.
		{"val lastIndex: Int = 0\nfun String.f(): Int = ‸lastIndex", "this-member", "this String's property lastIndex"},
		{"val indices: String = \"\"\nfun List<Long>.f(): String = ‸indices", "this-member", "this List<Long>'s property indices"},
		{"fun asReversed(): List<Long> = listOf(1L)\nfun List<Long>.f(): List<Long> = ‸asReversed()", "this-member", "this List<Long>'s function asReversed"},
		// A data class's own fun, and an import.
		{"interface F {\n    fun f(): Long\n}\nfun component1(): Long = -6L\ndata class Tag(val n: Long) : F {\n    override fun f(): Long = ‸component1()\n}", "this-member", "this Tag's function component1"},
		// Under its Kotlin name, not its JVM one (maxOrThrow).
		{"fun max(): Long = -5L\nfun List<Long>.f(): Long = ‸max()", "this-member", "this List<Long>'s function max"},
		{"fun get(i: Int): Int = -1\nfun ByteArray.f(): Int = ‸get(0)", "this-member", "this ByteArray's function get"},
		// Any's members, on an application's own type.
		{"data class D(val n: Long)\nfun hashCode(): Int = -2\nfun D.g(): Int = ‸hashCode()", "this-member", "this D's function hashCode"},
		{"sealed interface S\nfun toString(): String = \"\"\nfun S.g(): String = ‸toString()", "this-member", "this S's function toString"},
		{"package a\nimport b.zone\nimport kogo.time.ZonedDateTime\nfun ZonedDateTime.z(): Int = ‸zone\n---\npackage b\nval zone: Int = 1" + zdt, "this-member", "the top-level zone"},
		// A function type's members, and what a bare T has: Any?'s
		// extensions, and equals where this is not null.
		{"fun invoke(): Int = -100\nfun (() -> Int).f(): Int = ‸invoke()", "this-member", "this () -> Int's function invoke"},
		{"fun equals(x: Long): Boolean = true\nfun (() -> Int).f(): Boolean = ‸equals(1L)", "this-member", "this () -> Int's function equals"},
		{"fun hashCode(): Int = -2\nfun <T> T.f(): Int = ‸hashCode()", "this-member", "this T's function hashCode"},
		{"fun equals(x: Long): Boolean = true\nfun <T> T.f(): Boolean = if (this != null) ‸equals(1L) else false", "this-member", "this T's function equals"},
		// A top-level val that holds a function.
		{"package a\nimport kogo.Decimal\nval toLong: () -> Long = { -1L }\nfun Decimal.f(): Long = ‸toLong()" + zdt, "this-member", "this Decimal's function toLong"},
		{"val invoke: () -> Int = { -100 }\nfun (() -> Int).f(): Int = ‸invoke()", "this-member", "this () -> Int's function invoke"},
		{"package a\nimport kogo.time.Clock\nfun millis(): Long = 1L\nfun Clock.f(): Long = ‸millis()" + zdt, "this-member", "this Clock's function millis"},
		{"package a\nimport kogo.time.TemporalAdjuster\nfun adjustInto(x: Long): Long = x\nfun TemporalAdjuster.f(): Long = ‸adjustInto(1L)" + zdt, "this-member", "this TemporalAdjuster's function adjustInto"},
		// A prelude's enum has its own names and every enum's.
		{"package a\nimport kogo.time.DayOfWeek\nfun getValue(): Int = 9\nfun DayOfWeek.f(): Int = ‸getValue()" + zdt, "this-member", "this DayOfWeek's function getValue"},
		{"package a\nimport kogo.time.DayOfWeek\nval ordinal: Int = 9\nfun DayOfWeek.f(): Int = ‸ordinal" + zdt, "this-member", "this DayOfWeek's property ordinal"},
		{"fun isLeft(): Boolean = false\nfun Either.Left<Int>.f(): Boolean = ‸isLeft()", "this-member", "this Either.Left<Int>'s function isLeft"},
		{"fun isLeft(): Boolean = false\nfun Either.Right<Int>.f(): Boolean = ‸isLeft()", "this-member", "this Either.Right<Int>'s function isLeft"},
		{"package a\nimport kogo.text.Re2\nval options: Int = 1\nfun Re2.f(): Int = ‸options\n---\npackage kogo.text\nexternal class Re2", "this-member", "this Re2's property options"},
		// The prelude's own types, which are no class of Kotlin's, and Unit.
		{"package a\nimport kogo.mail.Address\nfun hashCode(): Int = -2\nfun Address.f(): Int = ‸hashCode()" + mail, "this-member", "this Address's function hashCode"},
		{"package a\nimport kogo.mail.Address\nfun component1(): String = \"\"\nfun Address.f(): String = ‸component1()" + mail, "this-member", "this Address's function component1"},
		{"package a\nimport kogo.http.HttpFailure\nfun toString(): String = \"\"\nfun HttpFailure.f(): String = ‸toString()\n---\npackage kogo.http\nsealed interface HttpFailure", "this-member", "this HttpFailure's function toString"},
		{"package a\nimport kogo.http.Json\nfun hashCode(): Int = -2\nfun Json.f(): Int = ‸hashCode()\n---\npackage kogo.http\nexternal class Json", "this-member", "this Json's function hashCode"},
		{"fun hashCode(): Int = -2\nfun Unit.f(): Int = ‸hashCode()", "this-member", "this Unit's function hashCode"},
		// A receiver that failed says no more.
		{"fun hashCode(): Int = -2\nfun ‸Nope.f(): Int = hashCode()", "unknown-name", "Nope"},
	})
}

// More names Kotlin finds on an implicit this before the top level: an
// extension beside a val that holds a function, ::name, the library's
// inline extensions and extension vals, and what the raise scope has
// (spec.md 5.2 and 9).
func TestImplicitThis(t *testing.T) {
	passes(t,
		// An extension the count leaves out, and one on another type.
		"fun Long.mine(x: Long, y: Long): String = \"ext\"\nval mine: (Long) -> String = { \"top\" }\nfun Long.g(): String = mine(3L)",
		"fun String.mine(x: Long): String = \"ext\"\nval mine: (Long) -> String = { \"top\" }\nfun Long.g(): String = mine(3L)",
		"val to: (Long) -> String = { \"top\" }\nfun f(): String = to(3L)",
		// ::name of what this has not, and of a local fun.
		"fun other(): Long = -1L\nfun String.ref(): () -> Long = ::other",
		"fun String.ref(): () -> Long {\n    fun toLong(): Long = -1L\n    return ::toLong\n}",
		// Boolean has no toBoolean, and the prelude has Char's code.
		"fun toBoolean(): Boolean = false\nfun Boolean.f(): Boolean = toBoolean()",
		"val code: Int = -1\nfun Char.f(): Int = code\n---\npackage kogo\nexternal val Char.code: Int",
		"val declaringJavaClass: Int = -1\nfun Long.f(): Int = declaringJavaClass",
		// In a raise scope: bindAll takes a receiver of its own, a local
		// comes first, and db.tx outside a raise scope has no this.
		"fun bindAll(): Int = 1\nfun f(): Either<String, Int> = either { bindAll() }",
		"fun f(hashCode: () -> Int): Either<String, Int> = either { hashCode() }",
		"fun hashCode(): Int = -2\nfun f(db: Db): Int = db.tx { hashCode() }",
		// What every type has takes a count of its own: apply one.
		"fun apply(n: Int, f: (Int) -> Int): Int = f(n)\nfun f(): Either<String, Int> = either { apply(1) { it } }",
		"fun hashCode(n: Int): Int = n\nfun <T> T.f(): Int = hashCode(1)",
		"fun <T> T.tag(n: Int): String = \"ext\"\nfun tag(): String = \"top\"\nfun f(): Either<String, String> = either { tag() }",
		// In a raise scope: a count that is not the scope's, a receiver named
		// before the block, a property of its own name, a bindAll on no Eithers
		// or outside the scope, and a data object beside another type's val.
		"fun Long.run(n: Int, f: () -> Int): Int = f() + n\nfun Long.f(): Either<String, Int> = either { this.run(1) { 1 } }",
		"data class D(val javaClass: Int, val n: Int)\nfun D.f(): Either<String, Int> {\n    val d = this\n    return either { d.javaClass + this.n }\n}",
		"fun bindAll(): Int = 1\nfun List<Int>.f(): Either<String, String> = either { \"${bindAll()}\" }",
		"fun bindAll(): Int = 1\nfun List<Either<String, Int>>.f(): Int = bindAll()",
		"data object Gold\nval Long.Gold: String\n    get() = \"ext\"\nfun f(): Either<String, String> = either { \"$Gold\" }",
		"fun toUByteArray(): Int = -1\nfun String.f(): Int = toUByteArray()",
	)
	refused(t, [][3]string{
		// A top-level val that holds a function, beside an extension.
		{"fun Long.mine(x: Long): String = \"ext\"\nval mine: (Long) -> String = { \"top\" }\nfun Long.g(): String = ‸mine(3L)", "ambiguous-call", "in Kotlin mine here can be the extension of that name on this, and Kogo reads the top-level mine: rename one"},
		{"val to: (Long) -> String = { \"top\" }\nfun Long.f(): String = ‸to(3L)", "ambiguous-call", "the extension of that name on this"},
		{"val Long.mine: (Long) -> String\n    get() = { \"ext\" }\nfun mine(x: Long): String = \"top\"\nfun Long.g(): String = ‸mine(3L)", "ambiguous-call", "the extension of that name on this"},
		// ::name, of the library's, an extension and this's own.
		{"fun toLong(): Long = -1L\nfun String.ref(): () -> Long = ::‸toLong", "this-member", "this String's function toLong"},
		{"fun Long.two(): Long = 7L\nfun two(): Long = -1L\nfun Long.ref(): () -> Long = ::‸two", "ambiguous-call", "the extension of that name on this"},
		{"data class D(val n: Long)\nfun n(): Long = -1L\nfun D.ref(): () -> Long = ::‸n", "this-member", "in Kotlin ::n here is this D's own n"},
		// Kotlin's inline extensions, its extension vals and those on any type.
		{"fun toBoolean(): Boolean = false\nfun String.f(): Boolean = ‸toBoolean()", "this-member", "this String's function toBoolean"},
		{"val code: Int = -1\nfun Char.f(): Int = ‸code", "this-member", "this Char's property code"},
		{"enum class Tier { Gold }\nval declaringJavaClass: Int = -1\nfun Tier.f(): Int = ‸declaringJavaClass", "this-member", "this Tier's property declaringJavaClass"},
		{"data class D(val n: Long)\nval javaClass: Int = -1\nfun D.f(): Int = ‸javaClass", "this-member", "this D's property javaClass"},
		{"data class run(val f: () -> Int)\nfun Long.f(): run = ‸run { 1 }", "this-member", "this Long's function run"},
		{"data object javaClass\nfun Long.f(): javaClass = ‸javaClass", "this-member", "this Long's property javaClass"},
		// The raise scope, an implicit this of its own.
		{"fun hashCode(): Int = -2\nfun f(): Either<String, Int> = either { ‸hashCode() }", "this-member", "in Kotlin hashCode here can be the raise scope's function hashCode, since this inside either { } or db.tx { } is the scope, and Kogo reads the top-level hashCode instead: rename the top-level hashCode"},
		{"fun apply(x: Long): Long = x\nfun Long.f(): Long = ‸apply(1L)", "this-member", "this Long's function apply"},
		{"fun hashCode(): Int = -2\nfun f(db: Db): Either<String, Int> = db.tx { ‸hashCode() }", "this-member", "the raise scope's function hashCode"},
		{"fun hashCode(): Int = -2\nfun f(): Either<String, Int> = either {\n    fun h(): Int = ‸hashCode()\n    h()\n}", "this-member", "the raise scope's function hashCode"},
		{"fun hashCode(): Int = -2\nfun f(): Either<String, () -> Int> = either { ::‸hashCode }", "this-member", "the raise scope's function hashCode"},
		{"val raise: (String) -> Int = { 1 }\nfun f(): Either<String, Int> = either { ‸raise(\"x\") }", "ambiguous-call", "the extension of that name on the raise scope"},
		{"fun <T> T.tag(): String = \"ext\"\nfun tag(): String = \"top\"\nfun f(): Either<String, String> = either { ‸tag() }", "ambiguous-call", "the extension of that name on the raise scope"},
		{"val <T> T.tag: String\n    get() = \"ext\"\nval tag: String = \"top\"\nfun f(): Either<String, String> = either { ‸tag }", "ambiguous-call", "the extension of that name on the raise scope"},
		// Where Kogo reads this's own and Kotlin the scope's.
		{"val <T> T.tag: String\n    get() = \"ext\"\nfun Long.f(): Either<String, String> = either { ‸tag }", "raise-this", "not this Long"},
		{"interface V {\n    fun run(f: () -> Int): Int\n}\nfun V.f(): Either<String, Int> = either { ‸run { 1 } }", "raise-this", "not this V"},
		{"data class D(val raise: (String) -> Int)\nfun D.f(): Either<String, Int> = either { ‸raise(\"x\") }", "raise-this", "not this D"},
		{"data class D(val javaClass: Int)\nfun D.f(): Either<String, Int> = either { ‸javaClass }", "raise-this", "not this D"},
		// An extension on this, and what is written this.name, the same.
		{"fun Long.run(f: () -> Int): Int = 5\nfun Long.f(): Either<String, Int> = either { ‸run { 1 } }", "raise-this", "not this Long"},
		{"fun Long.run(f: () -> Int): Int = 5\nfun Long.f(): Either<String, Int> = either { ‸this.run { 1 } }", "raise-this", "not this Long"},
		{"interface V {\n    fun run(f: () -> Int): Int\n}\nfun V.f(): Either<String, Int> = either { ‸this.run { 1 } }", "raise-this", "not this V"},
		{"data class D(val run: (() -> Int) -> Int)\nfun D.f(): Either<String, Int> = either { ‸this.run { 1 } }", "raise-this", "not this D"},
		{"data class D(val javaClass: Int)\nfun D.f(): Either<String, String> = either { \"${‸this.javaClass}\" }", "raise-this", "not this D"},
		{"val Long.javaClass: Int\n    get() = 5\nfun Long.f(): Either<String, String> = either { \"${‸this.javaClass}\" }", "raise-this", "not this Long"},
		{"interface V {\n    fun to(x: Long): String\n}\nfun V.f(): Either<String, String> = either { \"${‸this.to(3L)}\" }", "raise-this", "not this V"},
		{"val <T> T.tag: String\n    get() = \"ext\"\ndata class D(val tag: String)\nfun D.f(): Either<String, String> = either { ‸this.tag }", "raise-this", "not this D"},
		// Arrow's bindAll, the raise scope's on a List, a Set or a Map.
		{"fun bindAll(): Int = 1\nfun List<Either<String, Int>>.f(): Either<String, String> = either { \"${‸bindAll()}\" }", "this-member", "in Kotlin bindAll here can be Arrow's, which the raise scope has on a List<Either<String, Int>>, and Kogo reads the application's: rename the application's"},
		{"fun bindAll(): Int = 1\nfun Set<Either<String, Int>>.f(): Either<String, String> = either { \"${‸bindAll()}\" }\n---\npackage kogo\nexternal class Set<out T>", "this-member", "on a Set<"},
		{"fun bindAll(): Int = 1\nfun Map<String, Either<String, Int>>.f(): Either<String, String> = either { \"${‸bindAll()}\" }", "this-member", "on a Map<"},
		{"val bindAll: () -> Int = { 1 }\nfun List<Either<String, Int>>.f(): Either<String, String> = either { \"${‸bindAll()}\" }", "this-member", "can be Arrow's"},
		{"fun List<Either<String, Int>>.bindAll(): Int = 1\nfun f(xs: List<Either<String, Int>>): Either<String, String> = either { \"${xs.‸bindAll()}\" }", "this-member", "can be Arrow's"},
		{"fun bindAll(): Int = 1\nfun List<Either<String, Int>>.f(): Either<String, () -> Int> = either { ::‸bindAll }", "this-member", "can be Arrow's"},
		// A data object beside an extension val, and an unsigned extension.
		{"val <T> T.Gold: String\n    get() = \"ext\"\ndata object Gold\nfun f(): Either<String, String> = either { \"$‸Gold\" }", "ambiguous-call", "the extension of that name on the raise scope"},
		{"fun toUByteArray(): Int = -1\nfun ByteArray.f(): String = \"${‸toUByteArray()}\"", "this-member", "this ByteArray's function toUByteArray"},
	})
}

// A type's or an object's name before a dot, which Kotlin reads as a
// property or an extension val of an implicit this (spec.md 5.2 and 9).
func TestQualifierOnThis(t *testing.T) {
	const decls = "\ndata class D(val Gold: Long)\nenum class Tier { Gold }\nsealed interface Out {\n    data class Ok(val n: Int) : Out\n    data object No : Out\n}\ndata class H(val Tier: D, val Out: D, val Zone: D)" +
		"\n---\npackage kogo\nexternal object Zone {\n    fun of(s: String): String\n}"
	const own = "is this H's own "
	const ext = "\nval Long.Tier: D\n    get() = D(this)\nval Long.Out: D\n    get() = D(this)" + decls
	const onThis = "the extension of that name on this, and Kogo reads the top-level "
	refused(t, [][3]string{
		{"fun H.f(): String = \"${‸Tier.Gold}\"" + decls, "this-member", "in Kotlin Tier here is this H's own Tier, and Kogo reads the top-level Tier: rename one"},
		{"fun H.f(): Tier = ‸Tier.valueOf(\"Gold\")" + decls, "this-member", own + "Tier"},
		{"fun H.f(): Out = ‸Out.Ok(1)" + decls, "this-member", own + "Out"},
		{"fun H.f(): String = ‸Zone.of(\"x\")" + decls, "this-member", own + "Zone"},
		{"fun Long.f(): String = \"${‸Tier.Gold}\"" + ext, "ambiguous-call", onThis + "Tier"},
		{"fun Long.f(): Out = ‸Out.Ok(1)" + ext, "ambiguous-call", onThis + "Out"},
		// A data class's own fun, a deeper name, once each, and a when.
		{"interface I {\n    fun f(): String\n}\ndata class M(val Tier: D) : I {\n    override fun f(): String = \"${‸Tier.Gold}\"\n}" + decls, "this-member", "this M's own Tier"},
		{"fun Out.hi(): Int = 1\nfun H.f(): Int = ‸Out.No.hi()" + decls, "this-member", own + "Out"},
		{"fun H.f(t: Tier): Int = when (t) { ‸Tier.Gold -> 1 }" + decls, "this-member", own + "Tier"},
		// A default, which Kotlin lets read a later parameter so.
		{"fun f(s: String = \"${‸Tier.Gold}\", Tier: D): String = s" + decls, "uninitialized", "move Tier before s"},
		{"data class K(val o: Out = ‸Out.Ok(1), val Out: D)" + decls, "uninitialized", "move Out before o"},
		// The library's property, and the raise scope's extension.
		{"enum class lastIndex { Gold }\nfun String.f(): lastIndex = ‸lastIndex.Gold", "this-member", "this String's property lastIndex"},
		{"val <T> T.Tier: D\n    get() = D(1L)\nfun f(): Either<String, String> = either { \"${‸Tier.Gold}\" }" + decls, "ambiguous-call", "on the raise scope"},
	})
	passes(t,
		// No receiver around it, a local, and a type's place.
		"fun f(h: H): String = \"${Tier.Gold} ${h.Tier.Gold}\""+decls,
		"fun H.f(Tier: D): Long = Tier.Gold"+decls,
		"fun H.f(o: Out): Boolean = o is Out.Ok"+decls,
		"fun String.f(): Out = Out.Ok(1)"+ext,
	)
}
