package check

import (
	"slices"
	"strings"
	"testing"

	"github.com/Cloud-Limo/kogo/syntax"
)

const narrowDecls = `
sealed interface S {
    data class A(val n: Int) : S
    data object B : S
}
data class P(val n: Int?, val s: S)
fun need(x: Int): Int = x
fun wide(x: Int?): Int = 0
fun wide(x: Int): Int = 0
fun two(a: Int, b: Int): Int = a + b
fun some(b: P): Int = 0
`

// Section 4: a narrowing holds after what shows it, and where the ways
// round it meet, as Kotlin has it (kotlin/builtins/hunted/narrow.kg runs
// the forms beside kotlinc).
func TestNarrowingAfter(t *testing.T) {
	var srcs []string
	for _, body := range []string{
		"require(x != null && y != null) { \"no\" }\nreturn x + y",
		"val p = x ?: return 0\nreturn x + p",
		"val p = if (x != null) x else return 0\nreturn x + p",
		"val k = when (s) {\n    is S.A -> 1\n    else -> return 0\n}\nreturn s.n + k",
		"when (s) {\n    is S.B -> return 0\n    is S.A -> {}\n}\nreturn s.n",
		"while (x == null) {\n    return 0\n}\nreturn x",
		"while (true) {\n    if (x != null) break else return 0\n}\nreturn x",
		"if (c) {\n    if (x == null) return 0\n} else {\n    require(x != null) { \"no\" }\n}\nreturn x",
		"when {\n    x == null -> return 0\n    c -> {}\n    else -> {}\n}\nreturn x",
		"val ok = x != null\nreturn if (ok) x else 0",
		"return if ((x == null) == false) x else 0",
		"return if (x == 5) x else if (x != y || y == null) 0 else y",
		"return when (x) {\n    null, 7 -> 0\n    else -> x\n}",
		"return when (x) {\n    5 -> x\n    else -> 0\n}",
		"return if ((x != null && c) || (x != null && y == 1)) x else 0",
		"return if (c && (x ?: error(\"no\")) > 0) x else 0",
		"return x?.let { need(x) } ?: 0",
		"return if (x?.let { 1 } != null) x else 0",
		"return if (5 == x) x else 0",
		"return if (c || (x ?: error(\"no\")) > 0) 0 else x",
		"if ((x == null || c) && (x == null || y == 1)) return 0\nreturn x",
		"when (x) {\n    null -> return 0\n}\nreturn x",
		"return if (p?.n != null) some(p) + p.n else 0",
		"return if (p?.s is S.A) p.s.n else 0",
		"val n = p?.n ?: return 0\nreturn some(p) + p.n + n",
		"val q = x\nreturn if (q != null) x else 0",
		"val q = x\nreturn if (x != null) q else 0",
		"return two(b = x ?: error(\"no\"), a = x)",
	} {
		srcs = append(srcs, "fun f(x: Int?, y: Int?, s: S, c: Boolean, p: P?): Int {\n"+body+"\n}\n"+narrowDecls)
	}
	passes(t, append(srcs,
		"fun f(x: Int?): Int {\n    check(x != null) { \"no\" }\n    return x\n}\n---\npackage kogo\nexternal fun check(value: Boolean, lazyMessage: () -> String)",
		"fun f(x: Int?): Either<String, Int> = either {\n    ensure(x != null) { \"no\" }\n    x\n}",
		"fun f(x: Int?): Either<String, Int> = either {\n    val p = ensureNotNull(x) { \"no\" }\n    x + p\n}",
		"fun P.f(): Int = if (n != null) n else 0"+narrowDecls,
		"fun on(b: Boolean): Int = 0\nfun f(b: Boolean?, d: Boolean?): Int = if (b == true) on(b) else if (d ?: true) 0 else on(d)",
		"fun f(b: Boolean?): Int = if (b ?: false) on(b) else 0\nfun on(b: Boolean): Int = 0",
		// What is known already is not lost to a test that shows less.
		"fun f(s: S?): Int {\n    val ok = s != null\n    if (s is S.A && ok) return s.n\n    return if (s is S.A) (if (ok) s.n else 0) else 0\n}"+narrowDecls,
		"fun P.f(): Int = if (s is S.A) s.n + (if (this.n != null) n else 0) else 0"+narrowDecls,
	)...)

	// Where one way does not show it, nothing after them knows it: wide
	// is refused as ambiguous where its argument is an Int.
	for _, body := range []string{
		"if (c) {\n    require(x != null) { \"no\" }\n}\nreturn wide(x)",
		"if (c && (x ?: error(\"no\")) > 0) return 0\nreturn wide(x)",
		"while (c) {\n    if (x != null) break\n    return 0\n}\nreturn wide(x)",
		"while (x == null || c) {\n    if (x != null) break\n    return 0\n}\nreturn wide(x)", // Kotlin's, with a break
		"for (i in 0 until 3) {\n    require(x != null) { \"no\" }\n}\nreturn wide(x)",
		"val z = y ?: (x ?: error(\"no\"))\nreturn wide(x) + z",
		"val z = p?.copy(n = x ?: error(\"no\"))\nreturn if (z == null) wide(x) else 0",
		"val q: Int? = x\nreturn if (q != null) wide(x) else 0",
		"return if (x != null || c) wide(x) else 0",
		"return if (x == y) wide(x) else 0",
		"return if (c != (x != null)) wide(x) else 0",
		"return when {\n    x != null -> 0\n    else -> wide(x)\n}",
		"return two(wide(x), x ?: error(\"no\"))",
		"fun g(a: Int = x ?: error(\"no\")): Int = wide(x) + a\nreturn g()",
		"return if (p?.n != null) wide(p?.n) else 0",
		"when (x) {\n    5 -> require(y != null) { \"no\" }\n}\nreturn wide(y)",
		"var ok = x != null\nreturn if (ok) wide(x) else 0",
	} {
		passes(t, "fun f(x: Int?, y: Int?, s: S, c: Boolean, p: P?): Int {\n"+body+"\n}\n"+narrowDecls)
	}
	passes(t,
		// An operand read twice (spec.md 5.2) shows nothing by the reading refused.
		"fun f(xs: List<Int>, x: Int?): List<Int> = xs + two(wide(x), x ?: error(\"no\"))"+narrowDecls+"\n---\npackage kogo\nexternal fun <T> List<T>.plus(elements: List<T>): List<T>",
		"data class D(val a: Int?, val b: Int = a ?: error(\"no\"), val c: Int = wide(a))"+narrowDecls,
		// A fun of the program's that has a form's name shows nothing.
		"fun f(x: Int?): Int {\n    ensureNotNull(x)\n    return wide(x)\n}\nfun ensureNotNull(x: Int?): Unit {\n}"+narrowDecls,
	)
}

// A read of a var is refused where Kotlin knows more of it than its
// type, from a test or an assignment, and nowhere else.
func TestVarNarrowed(t *testing.T) {
	const head = "fun f(a: Int?, b: Int?, s: S, c: Boolean, p: P): Int {\n"
	for _, body := range []string{
		"var x = a\nif (x == null) x = 1\nreturn wide(‸x)",
		"var x = a\nreturn if (x != null) wide(‸x) else 0",
		"var x: Int? = null\nx = 1\nreturn wide(‸x)",
		"var x: Int? = null\nx = a\nreturn if (a != null) wide(‸x) else 0",
		"var x = a\nif (c) {\n    x = 1\n} else {\n    x = 2\n}\nreturn wide(‸x)",
		"var x = a\nval ok = x != null\nreturn if (ok) wide(‸x) else 0",
		"var x = a\nwhile (x == null) {\n    x = b\n}\nreturn wide(‸x)",
		"var v = s\nreturn when (v) {\n    is S.A -> ‸v.n\n    else -> 0\n}",
		"var q = p\nreturn if (q.n != null) wide(q.‸n) else 0",
	} {
		refused(t, [][3]string{{head + body + "\n}\n" + narrowDecls, "var-narrowed", "here, from a test or an assignment above, and Kogo narrows no var (spec.md 4): bind the value to a val, and test and read that"}})
	}
	var free []string
	for _, body := range []string{
		"var x = a\nif (x == null) return 0\nx = b\nreturn wide(x)",
		"var x = a\nif (x == null) return 0\nif (c) x = b\nreturn wide(x)",
		"var x = a\nif (x == null) return 0\nvar n = 0\nwhile (c) {\n    n += wide(x)\n    x = b\n}\nreturn n",
		"var x = a\nif (x == null) return 0\nvar n = 0\nfor (i in 0 until 3) {\n    n += wide(x)\n    x = b\n}\nreturn n",
		"var x = a\nval ok = x != null\nx = b\nreturn if (ok) wide(x) else 0",
		"var x = a\nval q = x\nx = b\nreturn if (x != null) wide(q) else 0",
		"var x: Int? = a\nval q = x\nx = b\nreturn if (x != null) wide(q) else 0",
		"var x: Int? = a\nval q = x\nif (x == null) return 0\nx = b\nreturn need(q)",
		"var x = a\nx = null\nreturn wide(x)",
		"var x = a\nif (c) x = b\nreturn if (x != null) wide(a) + wide(b) else 0",
		"var q = p\nif (q.n == null) return 0\nq = P(b, s)\nreturn wide(q.n)",
		"var q = P(a, s)\nif (q.n == null) return 0\nq = P(b, s)\nreturn wide(q.n)",
		"var q = P(a, s)\nval n = q.n\nq = P(b, s)\nreturn if (q.n != null) wide(n) else 0",
		"var q = p\nval n = q.n\nq = P(b, s)\nreturn if (q.n != null) wide(n) else 0",
		"var x = a\nif (x != null) x = null\nreturn wide(x)",
		"var x = a\nval y = x\nreturn if (y != null) need(y) else 0",
	} {
		free = append(free, head+body+"\n}\n"+narrowDecls)
	}
	passes(t, free...)
}

// b?.n is a T? where a test narrows b.n, and is not in Narrowed.
func TestNarrowedSafe(t *testing.T) {
	info, errs := run(t, "fun f(p: P?): Int? = if (p?.n != null) p?.n else 0"+narrowDecls)
	if errs != nil {
		t.Fatal(errs)
	}
	for n, ty := range info.Narrowed {
		if _, ok := n.(*syntax.Select); ok {
			t.Errorf("p?.n is in Narrowed as %s", ty)
		}
	}
}

// Narrowed and This tell a member of this that is narrowed from one
// read on a this that is.
func TestNarrowedThis(t *testing.T) {
	src := "sealed interface S {\n    data class A(val n: Int?) : S\n    data object B : S\n}\nfun S.f(): Int = if (this is S.A && n != null) n else 0"
	info, errs := run(t, src)
	if errs != nil {
		t.Fatal(errs)
	}
	var this, own []string
	for _, ty := range info.This {
		this = append(this, ty.String())
	}
	for _, ty := range info.Narrowed {
		own = append(own, ty.String())
	}
	if slices.Sort(this); strings.Join(this, " ") != "S.A S.A" || strings.Join(own, " ") != "Int" {
		t.Errorf("This holds %v, want S.A twice; Narrowed holds %v, want Int", this, own)
	}
}
