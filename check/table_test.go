package check

import (
	"os"
	"strings"
	"testing"
)

// Section 7.2: kogo.table's handles, refused where they would outlive
// a request or be written in a block that may run again.
func TestTables(t *testing.T) {
	text, err := os.ReadFile("../prelude/table.kg")
	if err != nil {
		t.Fatal(err)
	}
	_, decls, _ := strings.Cut(string(text), "\npackage ")
	pkg := "\n---\npackage " + decls
	head := "import kogo.table.Table\nimport kogo.table.table\nimport kogo.table.Cell\nimport kogo.table.cell\nimport kogo.table.Pile\nimport kogo.table.pile\n"
	kept := "data class Kept(val name: String, val counts: Table<String, Int>)\n"
	tx := func(params, line string) string {
		return head + kept + "fun f(db: Db, " + params + "): Int = db.tx { tx ->\n    " + line + "\n    1\n}" + pkg
	}
	work := strings.Replace(strings.Replace(workHead, "data class Env(val n: Int, ", "data class Env(val n: Int, val seen: Pile<Int>, ", 1), "import kogo.work.Queue\n", "import kogo.work.Queue\n"+head, 1)
	distinct := "fun <K> distinct(xs: List<K>): Int {\n    val t = table<K, Int>()\n    for (x in xs) t.put(x, 1)\n    return 0\n}\nfun <T> twice(xs: List<T>): Int = distinct(xs)\n"
	passes(t,
		// A generic fun that keys its own Table by K is called with a key.
		head+distinct+"fun f(): Int = distinct(listOf(\"a\")) + twice(listOf(1L))"+pkg,
		head+kept+"fun f(k: Kept): Int {\n    val p: Pile<Kept> = pile()\n    p.add(k)\n    val c = cell(k)\n    c.set(Kept(\"b\", table()))\n    k.counts.put(\"a\", 1)\n    return p.toList().size + (k.counts[\"a\"] ?: 0)\n}"+pkg,
		// In a block handed a Tx, a handle from outside is read by a
		// binding not marked change, and a property of what holds one
		// that holds none is read; a handle of the block's own is free.
		// A local fun that only reads a table, or writes its own, is called freely.
		head+"fun f(db: Db, t: Table<String, Int>): Int {\n    fun read(): Int = t[\"a\"] ?: 0\n    fun own(): Int {\n        val o = table<String, Int>()\n        o.put(\"a\", read())\n        return o[\"a\"] ?: 0\n    }\n    return db.tx { tx -> read() + own() }\n}"+pkg,
		head+kept+"enum class Kind { A }\nfun f(db: Db, k: Kept, c: Cell<Int>): Int = db.tx { tx ->\n    val own = table<Int, Int>()\n    own.put(1, c.get())\n    listOf(1).forEach { k.counts.get(\"a\") }\n    (k.counts[k.name] ?: 0) + c.get() + listOf(k.counts.toMap()).size\n}\nfun g(db: Db, kinds: Table<Kind, Long>): Long? = db.tx { tx -> kinds[Kind.A] }"+pkg,
		tx("p: Pile<Int>", "val n: Int = p.size + p.toList().size"),
	)
	refused(t, [][3]string{
		{"change ‸fun f(): Int = 1", "change-word", "change is written in the prelude's binding file alone"},
		{head + "fun f(db: Db, t: Table<String, Int>): Int = db.tx { tx ->\n    ‸t.put(\"a\", 1)\n    1\n}" + pkg, "table-in-tx", "t is from outside this block, which holds a Tx, and is a Table<String, Int>: a transaction may roll back"},
		{head + "fun f(db: Db, p: Pile<Int>): Int = db.tx { tx -> listOf(1).forEach { ‸p.add(it) }\n    1\n}" + pkg, "table-in-tx", "p is from outside this block"},
		{head + kept + "fun g(k: Kept): Int = 1\nfun f(db: Db, k: Kept): Int = db.tx { tx -> g(‸k) }" + pkg, "table-in-tx", "k is from outside this block, which holds a Tx, and is a Kept, and Kept's property counts holds a Table"},
		{head + kept + "fun f(db: Db, k: Kept): Int = db.tx { tx ->\n    ‸k.counts.put(\"a\", 1)\n    1\n}" + pkg, "table-in-tx", "hand it to nothing, and write it after the block"},
		{head + "fun Cell<Int>.bump(): Int = 1\nfun f(db: Db, c: Cell<Int>): Int = db.tx { tx -> ‸c.bump() }" + pkg, "table-in-tx", "c is from outside"},
		// What a read answers that holds a handle is read so in turn, and
		// a handle inside a List or a Map is handed on by its reads.
		{tx("c: Cell<Table<String, Int>>", "‸c.get().put(\"a\", 1)"), "table-in-tx", "c is from outside this block"},
		{tx("t: Table<Int, Pile<Int>>", "‸t[1]?.add(2)"), "table-in-tx", "t is from outside this block"},
		{tx("ks: List<Kept>", "‸ks.first().counts.put(\"a\", 1)"), "table-in-tx", "ks is from outside this block, which holds a Tx, and is a List<Kept>"},
		{tx("m: Map<String, Table<String, Int>>", "‸m[\"x\"]?.put(\"a\", 1)"), "table-in-tx", "m is from outside this block"},
		// An unwritten this, as a property's owner or as a receiver.
		{head + kept + "fun Kept.c(db: Db): Int = db.tx { tx ->\n    ‸counts.put(\"a\", 1)\n    1\n}" + pkg, "table-in-tx", "counts is from outside this block"},
		{head + "fun Table<String, Int>.b(db: Db): Int = db.tx { tx ->\n    ‸put(\"a\", 1)\n    1\n}" + pkg, "table-in-tx", "put is called on this, which is from outside this block, which holds a Tx, and is a Table<String, Int>"},
		{head + "‸val shared: Table<String, Int> = table()" + pkg, "table-kept", "the top-level val shared is a Table<String, Int>: it outlives one request"},
		{head + "fun f(): Int = 1\n---\n/*test*/" + head + "‸environment Env\ndata class Env(val seen: Pile<String>)\ntest \"a\" { tx, env -> }" + pkg, "table-kept", "this environment is an Env, and Env's property seen holds a Pile: it outlives one request"},
		{"package kogo.rpc\nexternal class Request\n---\n" + head + "import kogo.rpc.Request\ndata class Env(val seen: Cell<Int>)\nfun me(tx: Tx, env: Env, request: Request, input: Unit): Either<String, Unit> = either { }\napi ops unchecked { ‸me ungated }" + pkg, "table-kept", "this environment is an Env, and Env's property seen holds a Cell"},
		{head + "data class P(val n: Int)\nfun f(): Table<P, Int> = table‸()" + pkg, "table-key", "a Table's key is a String, an Int, a Long, a Uuid or an enum, and P is none"},
		{head + "data class P(val xs: List<Int>)\nfun <K> mk(): Table<K, Int> = table()\nfun f() { mk‸<P>().put(P(listOf(1)), 1) }" + pkg, "table-key", "and P is none"},
		// A generic fun's own Table is checked at its call, through a second
		// generic fun too, and a third declared before them.
		{head + distinct + "data class P(val n: Int)\nfun f(): Int = distinct‸(listOf(P(1)))" + pkg, "table-key", "distinct keys a Table by its K, which this call makes P, and a Table's key is a String, an Int, a Long, a Uuid or an enum (spec.md 7.2): call it with one"},
		{head + distinct + "data class P(val n: Int)\nfun f(): Int = twice‸(listOf(P(1)))" + pkg, "table-key", "twice keys a Table by its T in distinct, which this call makes P"},
		{head + "data class P(val n: Int)\nfun f(): Int = thrice‸(listOf(P(1)))\nfun <A> thrice(xs: List<A>): Int = twice(xs)\nfun <T> twice(xs: List<T>): Int = distinct(xs)\nfun <K> distinct(xs: List<K>): Int {\n    val t = table<K, Int>()\n    return 0\n}" + pkg, "table-key", "thrice keys a Table by its A in distinct, which this call makes P"},
		// ranked reads an operand twice; the call is refused once.
		{head + "data class P(val n: Int)\nfun <K> keep(x: K, f: (K) -> K): K {\n    val t = table<K, Int>()\n    return f(x)\n}\nfun f(xs: List<P>, p: P): List<P> = xs + keep‸(p) { it }" + pkg + "\n---\npackage kogo\nexternal fun <T> List<T>.plus(elements: List<T>): List<T>", "table-key", "keep keys a Table by its K, which this call makes P"},
		{strings.Replace(cmd("Unit"), "data class Env(val n: Int)", head+"data class Env(val n: Int, val seen: Table<String, Int>)", 1) + "commands admin { ‸none }" + pkg, "table-kept", "Env's property seen holds a Table"},
		{work + "job j {\n    next next\n    run go\n    failed gone\n}\nwork w alertedBy ‸tell { j }\n" + pkg, "table-kept", "Env's property seen holds a Pile"},
		{head + "fun f(a: Cell<Int>, b: Cell<Int>): Boolean = a ‸== b" + pkg, "handle-equality", "== compares a Cell<Int>, which Kotlin compares by identity"},
		{head + "fun f(t: Table<Int, Int>): String = \"${‸t}\"" + pkg, "handle-text", "a Table is a handle, not a value"},
		// A local fun or a kept lambda the block calls is held to its rule.
		{head + "fun f(db: Db, t: Table<String, Int>): Int {\n    fun bump() { t.put(\"a\", 1) }\n    return db.tx { tx ->\n        ‸bump()\n        1\n    }\n}" + pkg, "table-in-tx", "bump writes or hands on t, a Table<String, Int> from outside this block, which holds a Tx: a transaction may roll back or run again and a write is not undone, so answer from the block what it reads and write it after the block (spec.md 7.2)"},
		{head + "fun keep(t: Table<String, Int>) {}\nfun f(db: Db, t: Table<String, Int>): Int {\n    val hand: () -> Unit = { keep(t) }\n    return db.tx { tx ->\n        ‸hand()\n        1\n    }\n}" + pkg, "table-in-tx", "hand writes or hands on t"},
		{head + "fun Table<String, Int>.f(db: Db): Int {\n    fun bump() { put(\"a\", 1) }\n    return db.tx { tx ->\n        ‸bump()\n        1\n    }\n}" + pkg, "table-in-tx", "bump calls put, no read, on this, a Table<String, Int> from outside this block, which holds a Tx"},
	})
}
