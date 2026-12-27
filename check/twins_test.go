package check

import (
	"fmt"
	"slices"
	"testing"

	"github.com/Cloud-Limo/kogo/syntax"
)

// The three declarations by which a value Kotlin narrows and Kogo does
// not could name another (spec.md 4), each refused where it stands.
func TestNarrowedTwins(t *testing.T) {
	const v = "sealed interface V {\n    data class C(val label: String, val act: (Long) -> String) : V\n    data object No : V\n}\n"
	const wide, thin = "fun g(x: Long?): String = \"w\"", "fun g(x: Long): String = \"n\""
	b := func(decls string) string { return "\n---\npackage b\n" + decls }
	kogo := func(decls string) string { return "\n---\npackage kogo\n" + decls }
	refused(t, [][3]string{
		// 1. A fun that another fits wherever it does.
		{wide + "\n‸" + thin, "narrowed-twin", "fun g(x: Long?): String of package t fits wherever fun g(x: Long): String of package t does"},
		{"‸" + thin + "\n" + wide, "narrowed-twin", "rename one"},
		{v + "val V.k: Int\n    get() = 1\n‸val V.C.k: Int\n    get() = 2", "narrowed-twin", "val V.k: Int"},
		{v + "fun V.k(x: Long): Int = 1\n‸fun V.C.k(x: Long): Int = 2", "narrowed-twin", ""},
		{"fun <T> g(x: T): Int = 1\n‸" + thin, "narrowed-twin", ""},
		{"fun <T> g(x: T, y: T, z: T): Int = 1\n‸fun g(x: Long, y: Long?, z: Long): Int = 2", "narrowed-twin", ""},
		{"fun <T> List<T>.g(y: T): Int = 1\n‸fun List<Long>.g(y: Long): Int = 2", "narrowed-twin", ""},
		{wide + "\n---\npackage t\n\n\n‸" + thin, "narrowed-twin", ""},
		{v + "fun g(x: V?): Int = 1\n---\npackage t\n‸fun g(x: V): Int = 2", "narrowed-twin", ""},
		{"fun <T> g(x: List<T>?): Int = 1\n‸fun g(x: List<Long>): String = \"\"", "narrowed-twin", ""},
		{wide + "\n‸fun g(x: Long, k: Int = 0): Int = k", "narrowed-twin", ""},
		{"fun g(x: Long?, k: Int = 0): String = \"w$k\"\n‸fun g(x: Long, k: String = \"\"): String = \"n$k\"", "narrowed-twin", "in a call both take"},
		{v + "fun V.k(x: Long = 1): Int = 1\n‸fun V.C.k(x: String = \"\"): Int = 2", "narrowed-twin", ""},
		// By name, in another order; and with a trailing lambda.
		{"fun g(k: Int, a: Long?, b: String): Int = 1\n‸fun g(j: Int, b: String, a: Long): Int = 2", "narrowed-twin", ""},
		{"fun g(b: Int = 0, a: Long? = null): Int = 1\n‸fun g(a: Long = 1, b: String = \"\"): Int = 2", "narrowed-twin", ""},
		{"fun g(x: Long?, f: () -> Int): Int = 1\n‸fun g(k: Int = 0, x: Long, h: () -> Int): Int = 2", "narrowed-twin", ""},
		{"fun g(x: Long?, f: (() -> Int)?): Int = 1\n‸fun g(x: Long, k: Int = 0, h: (() -> Int)?): Int = 2", "narrowed-twin", ""},
		// A constructor, its type's or a typealias's.
		{"data class G(val x: List<Long>)\n‸fun G(x: List<Long>?): G = error(\"\")", "narrowed-twin", ""},
		{"data class G(val x: List<Long>?)\n‸fun G(x: List<Long>): G = error(\"\")", "narrowed-twin", ""},
		{"package a\nimport ‸b.h as G" + b("fun h(x: Long?): Int = 1") + kogo("data class G(val x: Long)"), "narrowed-twin", ""},
		{"package a\nimport ‸b.G\nfun G(x: Long?): Int = 1" + b("data class G(val x: Long)"), "narrowed-twin", "import it as another name"},
		{"package a\nimport ‸b.G\nfun G(x: Long?): Int = 1" + b("data class R(val x: Long)\ntypealias G = R"), "narrowed-twin", ""},
		{"‸data class G(val x: Long)" + kogo("external fun G(x: Long?): Int"), "narrowed-twin", ""},
		// Two that one file sees, by its import; and once where others do too.
		{"package a\nimport ‸b.g\n" + wide + b(thin), "narrowed-twin", "import it as another name"},
		{"package a\nimport ‸b.h as g\n" + thin + b("fun h(x: Long?): Int = 1"), "narrowed-twin", ""},
		{"package a\nimport ‸b.g\n" + thin + b(wide), "narrowed-twin", ""},
		{"package a\nimport ‸b.h as g" + b("fun h(x: Long?): Int = 1") + kogo("external fun g(x: Long): Int"), "narrowed-twin", ""},
		{"package a\nimport b.g as k" + b(wide+"\n‸"+thin), "narrowed-twin", ""},
		{"package a\nimport b.cut" + b("‸fun String.cut(n: Int?): String = this") + kogo("external fun String.cut(n: Int): String"), "narrowed-twin", ""},
		{"package a\nimport b.g" + b(wide+"\n‸"+thin), "narrowed-twin", ""},
		// A pair refused already, or a type that failed to read.
		{v + "fun g(x: V): Int = 1\n‸fun g(x: V?): Int = 2", "duplicate", ""},
		{thin + "\nfun g(x: ‸Nope): Int = 1", "unknown-name", ""},
		{"typealias N = ‸Nope\n" + thin + "\nfun g(x: N): Int = 1", "unknown-name", ""},
		// 2. An extension named for a variant's member.
		{v + "‸val V.label: String\n    get() = \"\"", "narrowed-twin", "V.C has a member label"},
		{v + "‸val V.act: Int\n    get() = 1", "narrowed-twin", ""},
		{v + "‸fun V.act(x: Long): String = \"\"", "narrowed-twin", ""},
		{v + "‸fun V.copy(label: String): Int = 1", "narrowed-twin", ""},
		{v + "‸fun V.component2(): Int = 1", "narrowed-twin", ""},
		{"interface A {\n    fun g(x: Long?): Int\n}\nsealed interface W {\n    data class C(val n: Int) : W, A {\n        override fun g(x: Long?): Int = 1\n    }\n}\n‸fun W.g(x: Long?): Int = 2", "narrowed-twin", ""},
		{"sealed interface W<T> {\n    data class C<T>(val f: T) : W<T>\n}\n‸fun W<() -> Int>.f(): Int = 1", "narrowed-twin", ""},
		{v + "val a: Int = 1\n---\npackage t\n‸val V.label: String\n    get() = \"\"", "narrowed-twin", ""},
		{"sealed interface W<T> {\n    data class C<T>(val f: T) : W<T>\n}\n‸fun <T> W<T>.f(): Int = 1", "narrowed-twin", ""},
		// One on any type: the program's, and the prelude's.
		{v + "‸fun <T> T.act(x: Long): Int = 1", "narrowed-twin", "V.C has a member act"},
		{v + "‸val <T> T.label: Int\n    get() = 1", "narrowed-twin", ""},
		{v + "sealed interface W {\n    data class D(val label: Int) : W\n}\n‸val <T> T.label: Int\n    get() = 1", "narrowed-twin", "V.C"},
		{"sealed interface W {\n    ‸data class C(val also: (Int) -> Int) : W\n}\n---\npackage t\nval a: Int = 1" + kogo("external fun <T> T.also(x: Int): T"), "narrowed-twin", "W.C has a member also, which Kotlin calls over package kogo's extension"},
		// One that an import brings under the member's name; and a member that may be null.
		{"package a\nimport ‸b.k as act\n" + v + b("fun <T> T.k(): Int = 1"), "narrowed-twin", "import it as another name"},
		{"sealed interface W {\n    data class C(val f: (() -> Int)?) : W\n}\n‸fun W.f(): Int = 1", "narrowed-twin", "W.C has a member f"},
		// 3. A bare name that passes over a variant's member.
		{v + "val label: String = \"top\"\nfun V.f(): String {\n    require(this is V.C) { \"no\" }\n    return ‸label\n}", "this-member", "label here is V.C's own"},
		{v + "fun act(x: Long): String = \"top\"\nfun V.f(): String = ‸act(1L)", "this-member", ""},
		{v + "fun act(x: Long): String = \"top\"\nfun V.f(): (Long) -> String = ::‸act", "this-member", ""},
		{v + "fun V.f(): String = ‸act(1L)" + kogo("external fun act(x: Long): String"), "this-member", ""},
		// And one that passes over an extension on a variant.
		{v + "val k: Int = 1\nval V.C.k: Int\n    get() = 2\nfun V.f(): Int = ‸k", "ambiguous-call", "on V.C, which this may be after a test"},
		{v + "fun k(): Int = 1\nfun V.C.k(): Int = 2\nfun V.f(): Int = ‸k()", "ambiguous-call", ""},
		{v + "fun k(): Int = 1\nfun V.C.k(): Int = 2\nfun V.f(): () -> Int = ::‸k", "ambiguous-call", ""},
		{"sealed interface W<T> {\n    data class C<T>(val n: T) : W<T>\n}\nfun k(): Int = 1\nfun W.C<Int>.k(): Int = 2\nfun W<Int>.f(): Int = ‸k()", "ambiguous-call", ""},
	})
	passes(t,
		"fun g(x: Long, y: Long?): Int = 1\nfun g(x: Long?, y: Long): Int = 2",
		wide+"\nfun g(x: Long, k: Int): Int = k",
		thin+"\nfun g(x: Long, k: Int = 0): Int = k",
		"fun <T> g(x: List<T>, y: T): Int = 1\nfun g(x: List<Long>, y: String): Int = 2\nfun f(): Int = g(listOf(1L), \"a\")",
		"interface A {\n    fun k(): Int\n}\ndata class D(val n: Int) : A {\n    override fun k(): Int = 1\n}\ndata class E(val n: Int) : A {\n    override fun k(): Int = 1\n}\nfun <T> g(x: T, y: T, z: T, w: T): Int = 1\nfun g(x: D, y: E, z: A, w: A): Int = 2",
		"fun <T> g(x: T, y: T): Int = 1\nfun g(x: Long, y: String): Int = 2",
		"fun g(x: Long?, k: Int): Int = k\n"+thin,
		"fun <T> List<T>.g(y: T): Int = 1\nfun List<Long>.g(y: Long?): Int = 2\nfun f(y: Long?): Int = listOf(1L).g(y)", // the receiver settles T
		"private "+wide+"\n---\npackage t\nprivate "+thin,
		v+"fun k(): Int = 1\nfun V.k(): Int = 2",
		v+"val V.k: Int\n    get() = 1\nfun V.C.k(): Int = 2",
		"package a\nimport kogo.time.g\n---\npackage kogo.time\nexternal fun g(x: Long?): Int"+kogo("external fun g(x: Long): Int"),
		v+"fun V.label(): Int = 1\nfun V.component3(): Int = 1\nfun V.No.act(x: Long): Int = 1",
		"interface A {\n    fun g(): Int\n}\nsealed interface W {\n    data class C(val n: Int) : W, A {\n        override fun g(): Int = 1\n    }\n}\nval W.g: Int\n    get() = 2",
		"sealed interface W<T> {\n    data class C<T>(val f: T) : W<T>\n}\nfun W<Int>.f(): Int = 1",
		"sealed interface W {\n    data object A : W\n}\nfun W.copy(): Int = 1",
		"fun g(a: Long?, b: String): Int = 1\nfun g(b: String, c: Long): Int = 2",
		"fun g(x: Long?, f: () -> Int): Int = 1\nfun g(x: Long, k: Int, f: () -> Int): Int = 2",
		"fun g(x: Long?, y: Int): Int = 1\nfun g(x: Long, k: Int = 0, z: Int): Int = 2",
		"fun g(x: Long?): Int = 1\nfun g(f: () -> Int): Int = 2",
		"data class G(val x: List<Long>)\nfun G(x: List<String>): Int = 1",
		"package a\nimport b.G\nfun G(x: Long?): Int = 1"+b("data class G private constructor(val x: Long)"),
		"package a\nimport b.G\nval g: Int = G(1L)"+b("data class R(val x: Long)\nfun G(x: Long?): Int = 1"),
		v+"fun <T> T.label(): Int = 1\nfun <T> T.k(): Int = 1",
		"sealed interface W {\n    data class C(val also: Int) : W\n}"+kogo("external fun <T> T.also(x: Int): T"),
		"val a: Int = 1"+kogo("sealed interface W {\n    data class C(val also: (Int) -> Int) : W\n}\nexternal fun <T> T.also(x: Int): T"),
		"sealed interface W<T> {\n    data class C<T>(val f: T) : W<T>\n}\nfun f(): Int = 1\nfun <T> W<T>.g(): Int = f()",
		"fun raise(x: Int): Int = x\nfun String.f(): Either<String, Int> = either { raise(1) }",
		v+"fun k(x: Int): Int = x\nfun V.C.k(): Int = 2\nfun V.f(): Int = k(1)",
		v+"fun k(): Int = 1\nfun V.C.k(): Int = 2\nfun V.f(): Int = if (this is V.No) k() else 0",
		v+"fun k(x: String): Int = 1\nfun V.k(x: Int): Int = x\nfun V.f(): Int = k(\"\")",
		v+"val label: String = \"top\"\nfun V.f(): String = if (this is V.C) label else if (this is V.No) label else \"\"\nfun V.C.g(): String = label",
	)
	// Section 5.2: a generic whose arguments have no common type in Kogo,
	// where Kotlin finds it first, is Kotlin's choice: no other takes the
	// call. imp is in package b, which a's file imports g from.
	g := func(imp, own, f string) string {
		return "package a\nimport b.g\nfun " + own + ": Int = 2\nfun f(n: Int, x: Long): Int = " + f + b("fun "+imp+": Int = 1")
	}
	in := func(generic, own, f string) string {
		return "fun " + generic + ": Int = 1\nfun " + own + ": Int = 2\nfun " + f
	}
	const tt, il = "<T> g(a: T, b: T)", "g(a: Int, b: Long)"
	const two, lists = "<T> g(a: List<T>, b: List<T>)", "f(xs: List<Int>, ys: List<String>): Int = ‸g(xs, ys)"
	const bare = "String.f(n: Int, x: Long): Int = ‸g(n, x)"
	refused(t, [][3]string{
		{g(tt, il, "‸g(n, x)"), "ambiguous-call", "the arguments that settle T are Int, Long, for which Kotlin finds a common type and Kogo does not (spec.md 5.2), so Kotlin calls the first of these and Kogo would call the second: give them one type, or rename one of fun <T> g(a: T, b: T): Int; fun g(a: Int, b: Long): Int"},
		{g(tt, il, "‸g(1 + 2, x)"), "ambiguous-call", "Int, Long"},
		{g("<T> g(x: List<T>, y: T)", "g(x: List<Long>, y: String)", "‸g(listOf(1L), \"a\")"), "ambiguous-call", "Long, String"},
		{g("<A, B> g(a: A, b: A, c: B, d: B)", "g(a: Int, b: Long, c: Int, d: Long)", "‸g(n, x, n, x)"), "ambiguous-call", "settle A"},
		{g("<T> g(a: T, b: T, c: Long)", "g(a: Int, b: Long, c: Int)", "‸g(n, x, 1 + 2)"), "ambiguous-call", "settle T"},
		// The lambda is read still, so e is.
		{g("<T> g(a: T, b: T, c: () -> Int?)", "g(a: Int, b: Long, c: () -> Int?)", "either<String, Int> {\n    val e = either<String, Int> { n }\n    ‸g(n, x) { e.getOrNull() }\n}.getOrElse { 0 }"), "ambiguous-call", ""},
		// No other takes it.
		{g(tt, il, "‸g(n, \"a\")"), "no-overload", ""},
		// An extension on this comes before an import, and the prelude's last.
		{in("<T> String.g(a: T, b: T)", il, bare), "ambiguous-call", "settle T"},
		{"package a\nimport b.g\n" + in("<T> String.g(a: T, b: T)", "h()", bare) + b("fun "+il+": Int = 2"), "ambiguous-call", "settle T"},
		{in("<T> String.g(a: T, b: T)", "h()", "f(n: Int, x: Long): Int = \"\".‸g(n, x)") + kogo("external fun String."+il+": Int"), "ambiguous-call", "settle T"},
		// Kotlin widens what the receiver settles, where its type lets it.
		{g("<T> List<T>.g(b: T)", "List<Int>.g(b: Long)", "listOf(n).‸g(x)"), "ambiguous-call", "the receiver and the argument that settle T are Int, Long, for which Kotlin finds a common type and Kogo does not (spec.md 5.2), so Kotlin calls the first of these"},
		{g("<T> T.g(b: T)", "Int.g(b: Long)", "n.‸g(x)"), "ambiguous-call", "Int, Long"},
		{g("<T> T.g(b: T)", "Int.g(b: Int?)", "n.‸g(null)"), "ambiguous-call", "Int, Nothing?"},
		{g("<T> T.g(b: T)", "Int.g(b: Long)", "0\nfun Int.k(x: Long): Int = ‸g(x)"), "ambiguous-call", "Int, Long"},
		{"package a\nimport b.Box\nimport b.V\nimport b.g\nfun V.g(b: Box<V.C>): Int = 2\nfun f(v: V, c: V.C): Int = v.‸g(Box(c))" + b("data class Box<T>(val t: T)\nsealed interface V {\n    data class C(val n: Int) : V\n}\nfun <T> T.g(b: Box<T>): Int = 1"), "ambiguous-call", "settle T are V, V.C"},
		// Of two generics Kotlin finds at once it calls the narrower, and
		// refuses a call where neither is.
		{in(two, "<A> g(a: A, b: List<String>)", lists), "ambiguous-call", "the arguments that settle T are Int, String, for which Kotlin finds a common type and Kogo does not (spec.md 5.2), so both of these fit in Kotlin, which calls the first or, where neither is the narrower, refuses the call: give them one type, or rename one of fun <T> g(a: List<T>, b: List<T>): Int; fun <A> g(a: A, b: List<String>): Int"},
		{in("<T> g(a: T, b: T, c: (T) -> Int)", "<A> g(a: A, b: Long, c: (A) -> Int)", "f(n: Int, x: Long): Int = ‸g(n, x) { 1 }"), "ambiguous-call", "neither is the narrower"},
		{in("<T> List<T>.g(b: T)", "<A> A.g(b: Long)", "f(n: Int, x: Long): Int = listOf(n).‸g(x)"), "ambiguous-call", "neither is the narrower"},
		// Where each is as narrow, it calls the one that leaves fewer defaults
		// out, and refuses a call where they leave out as many.
		{in("<T> List<T>.g(b: T)", "<A> List<A>.g(b: A?, c: Int = 0)", "f(xs: List<Long>, x: Long?): Int = xs.‸g(x)"), "ambiguous-call", "which calls the first or"},
		{in("<T> List<T>.g(b: T, c: Int)", "<A> List<A>.g(c: Int, b: A?)", "f(xs: List<Long>, x: Long?): Int = xs.‸g(b = x, c = 1)"), "ambiguous-call", "neither is the narrower"},
	})
	passes(t,
		g(tt, il, "g(n.toLong(), x)"),
		// The generic is dropped for another argument too.
		g("<T> g(a: T, b: T, c: String)", "g(a: Int, b: Long, c: Int)", "g(n, x, n)"),
		// Kotlin, too, calls the one that is no generic: it finds that
		// one first, or both at once.
		in(tt, il, "f(n: Int, x: Long): Int = g(n, x)"),
		g(il, tt, "g(n, x)"),
		"package a\nimport b.g\nfun f(n: Int, x: Long): Int = g(n, x)"+b("fun "+tt+": Int = 1\nfun "+il+": Int = 2"),
		g(tt, "String."+il, "0\nfun String.k(n: Int, x: Long): Int = g(n, x)"),
		// A receiver of an invariant type is not widened.
		"package a\nimport b.Box\nimport b.g\nfun Box<Int>.g(b: Long): Int = 2\nfun f(n: Int, x: Long): Int = Box(n).g(x)"+b("data class Box<T>(val t: T)\nfun <T> Box<T>.g(b: T): Int = 1"),
		// The second is found first, is the narrower, or is no generic.
		g("<A> g(a: A, b: List<String>)", two, "g(listOf(n), listOf(\"a\"))"),
		"data class Box<T>(val t: T)\n"+in("<T, U> g(a: T, b: T, c: Box<U>)", "<A> g(a: Int, b: Long, c: Box<A>)", "f(n: Int, x: Long): Int = g(n, x, Box(n))"),
		in("<T> g(a: T, b: T)", "<A> g(a: A, b: Long)", "f(n: Int, x: Long): Int = g(n, x)"),
		in("<T> List<T>.g(b: T)", "<A> List<A>.g(b: Long)", "f(n: Int, x: Long): Int = listOf(n).g(x)"),
		in("<T> List<T>.g(b: T, c: Int = 0)", "<A> List<A>.g(b: A?)", "f(xs: List<Long>, x: Long?): Int = xs.g(x)"),
		in("<T> List<T>.g(b: T, c: Int = 0, d: Int = 0)", "<A> List<A>.g(b: A?, c: String = \"\")", "f(xs: List<Long>, x: Long?): Int = xs.g(x)"),
		in("<T> g(a: T, b: T)", "<A> g(a: A, b: Long, c: Int = 0)", "f(n: Int, x: Long): Int = g(n, x)"),
		in("List<Long?>.g(b: String)", "<A> List<A>.g(b: A, c: Int = 0)", "f(xs: List<Long?>, x: Long): Int = xs.g(x)"),
		in("<T> g(a: T, b: T, c: Int)", "g(a: Int, b: Long, c: Int?)", "f(n: Int, x: Long): Int = g(n, x, n)"),
		"fun listOf(a: Int, b: Long): Int = 2\nfun f(n: Int, x: Long): Int = listOf(n, x)",
	)
	// Each is told in its own file, whichever the other is in.
	_, errs := run(t, v+"fun V.act(x: Long): Int = 1\n"+wide+"\nfun k(x: Long?): Int = 1\nfun k(x: Long): Int = 2\n---\npackage t\n\n\n\n\n\n\nfun V.C.act(x: Long): Int = 2\n"+thin)
	var at []string
	for _, e := range errs {
		at = append(at, fmt.Sprint(e.File, ":", e.Line, " ", e.Code))
	}
	if want := []string{"f1.kg:6 narrowed-twin", "f1.kg:9 narrowed-twin", "f2.kg:8 narrowed-twin", "f2.kg:9 narrowed-twin"}; !slices.Equal(at, want) {
		t.Errorf("got %v, want %v", errs, want)
	}
	// The prelude's is told at the variant, in its own file, and the
	// program's of the same name in its.
	_, errs = run(t, "fun <T> T.also(x: String): Int = 1\n---\npackage t\n\nsealed interface W {\n    data class C(val also: (Int) -> Int) : W\n}"+kogo("external fun <T> T.also(x: Int): T"))
	if len(errs) != 2 || errs[0].File != "f1.kg" || errs[1].File != "f2.kg" || errs[1].Line != 4 {
		t.Errorf("the prelude's and the program's also: got %v", errs)
	}
	// A binding is in scope everywhere, so no name of the file's leads to it.
	var fs []*syntax.File
	for _, src := range []string{"package kogo\nexternal fun String.cut(n: Int): String", "package app\n@RequiresOptIn\nannotation class Go\n@Go external fun String.cut(n: Int?): String"} {
		f, err := syntax.Parse("b.kg", []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		fs = append(fs, f)
	}
	if _, errs := CheckWith(fs[:1], fs[1:], nil, nil); len(errs) != 1 || errs[0].Code != "narrowed-twin" {
		t.Errorf("a binding file's twin of the prelude's: got %v", errs)
	}
}
