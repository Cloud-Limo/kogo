package check

import "testing"

// The three declarations by which a value Kotlin narrows and Kogo does
// not could name another (spec.md 4), each refused where it stands.
func TestNarrowedTwins(t *testing.T) {
	const v = "sealed interface V {\n    data class C(val label: String, val act: (Long) -> String) : V\n    data object No : V\n}\n"
	const wide, thin = "fun g(x: Long?): String = \"w\"", "fun g(x: Long): String = \"n\""
	const two = "interface A {\n    fun g(x: Long?): Int\n}\ninterface B {\n    ‸fun g(x: Long): Int\n}\n"
	b := func(decls string) string { return "\n---\npackage b\n" + decls }
	kogo := func(decls string) string { return "\n---\npackage kogo\n" + decls }
	refused(t, [][3]string{
		// 1. A fun that another fits wherever it does.
		{wide + "\n‸" + thin, "narrowed-twin", "fun g(x: Long?): String of package t fits wherever fun g(x: Long): String of package t does"},
		{"‸" + thin + "\n" + wide, "narrowed-twin", "rename one"},
		{v + "val V.k: Int\n    get() = 1\n‸val V.C.k: Int\n    get() = 2", "narrowed-twin", "val V.k: Int"},
		{v + "fun V.k(x: Long): Int = 1\n‸fun V.C.k(x: Long): Int = 2", "narrowed-twin", ""},
		{"fun <T> g(x: T): Int = 1\n‸" + thin, "narrowed-twin", ""},
		{"fun <T> g(x: List<T>?): Int = 1\n‸fun g(x: List<Long>): String = \"\"", "narrowed-twin", ""},
		{wide + "\n‸fun g(x: Long, k: Int = 0): Int = k", "narrowed-twin", ""},
		{"interface I {\n    fun g(x: Long?): Int\n    ‸fun g(x: Long): Int\n}", "narrowed-twin", ""},
		{two + "data class D(val n: Int) : A, B {\n    override fun g(x: Long?): Int = 1\n    override fun g(x: Long): Int = 2\n}", "narrowed-twin", ""},
		// Two that one file sees, by its import; and once where others do too.
		{"package a\nimport ‸b.g\n" + wide + b(thin), "narrowed-twin", "import it as another name"},
		{"package a\nimport ‸b.h as g\n" + thin + b("fun h(x: Long?): Int = 1"), "narrowed-twin", ""},
		{"package a\nimport ‸b.h as cut" + b("fun String.h(n: Int?): String = this") + kogo("external fun String.cut(n: Int): String"), "narrowed-twin", ""},
		{"package a\nimport b.cut" + b("‸fun String.cut(n: Int?): String = this") + kogo("external fun String.cut(n: Int): String"), "narrowed-twin", ""},
		{"package a\nimport b.g" + b(wide+"\n‸"+thin), "narrowed-twin", ""},
		// A pair refused already, or a type that failed to read.
		{v + "fun g(x: V): Int = 1\n‸fun g(x: V?): Int = 2", "duplicate", ""},
		{thin + "\nfun g(x: ‸Nope): Int = 1", "unknown-name", ""},
		// 2. An extension named for a variant's member.
		{v + "‸val V.label: String\n    get() = \"\"", "narrowed-twin", "V.C has a member label"},
		{v + "‸val V.act: Int\n    get() = 1", "narrowed-twin", ""},
		{v + "‸fun V.act(x: Long): String = \"\"", "narrowed-twin", ""},
		{v + "‸fun V.copy(label: String): Int = 1", "narrowed-twin", ""},
		{v + "‸fun V.component2(): Int = 1", "narrowed-twin", ""},
		{two[:len("interface A {\n    fun g(x: Long?): Int\n}\n")] + "sealed interface W {\n    data class C(val n: Int) : W, A {\n        override fun g(x: Long?): Int = 1\n    }\n}\n‸fun W.g(x: Long?): Int = 2", "narrowed-twin", ""},
		{"sealed interface W<T> {\n    data class C<T>(val f: T) : W<T>\n}\n‸fun W<() -> Int>.f(): Int = 1", "narrowed-twin", ""},
		// 3. A bare name that passes over a variant's member.
		{v + "val label: String = \"top\"\nfun V.f(): String {\n    require(this is V.C) { \"no\" }\n    return ‸label\n}", "this-member", "label here is V.C's own"},
		{v + "fun act(x: Long): String = \"top\"\nfun V.f(): String = ‸act(1L)", "this-member", ""},
		{v + "fun act(x: Long): String = \"top\"\nfun V.f(): (Long) -> String = ::‸act", "this-member", ""},
		{v + "fun V.f(): String = ‸act(1L)" + kogo("external fun act(x: Long): String"), "this-member", ""},
	})
	passes(t,
		"fun g(x: Long, y: Long?): Int = 1\nfun g(x: Long?, y: Long): Int = 2",
		wide+"\nfun g(x: Long, k: Int): Int = k",
		thin+"\nfun g(x: Long, k: Int = 0): Int = k",
		"private "+wide+"\n---\npackage t\nprivate "+thin,
		v+"fun k(): Int = 1\nfun V.k(): Int = 2",
		v+"val V.k: Int\n    get() = 1\nfun V.C.k(): Int = 2",
		"package a\nimport kogo.time.g\n---\npackage kogo.time\nexternal fun g(x: Long?): Int"+kogo("external fun g(x: Long): Int"),
		v+"fun V.label(): Int = 1\nfun V.component3(): Int = 1\nfun V.No.act(x: Long): Int = 1",
		"interface A {\n    fun g(): Int\n}\nsealed interface W {\n    data class C(val n: Int) : W, A {\n        override fun g(): Int = 1\n    }\n}\nval W.g: Int\n    get() = 2",
		"sealed interface W<T> {\n    data class C<T>(val f: T) : W<T>\n}\nfun W<Int>.f(): Int = 1",
		v+"val label: String = \"top\"\nfun V.f(): String = if (this is V.C) label else if (this is V.No) label else \"\"\nfun V.C.g(): String = label",
	)
}
