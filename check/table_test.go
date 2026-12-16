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
	nodes := "data class Node(val file: Int, val offset: Int, val kind: Int)\n"
	distinct := "fun <K> distinct(xs: List<K>): Int {\n    val t = table<K, Int>()\n    for (x in xs) t.put(x, 1)\n    return 0\n}\nfun <T> twice(xs: List<T>): Int = distinct(xs)\n"
	passes(t,
		// A generic fun that keys its own Table by K is called with a key.
		head+distinct+"fun f(): Int = distinct(listOf(\"a\")) + twice(listOf(1L))"+pkg,
		// A data class whose every property is a key keys a Table, where
		// the Table's type names it.
		head+nodes+"data class Qual(val pkg: String, val name: String)\ndata class Use(val at: Node, val index: Int)\nenum class Kind { A }\ndata class Box<T>(val held: T)\nfun f(a: Table<Node, Int>, b: Table<Qual, Int>, c: Table<Use, Kind>, d: Table<Box<Kind>, Int>): Int? = a[Node(1, 2, 3)] ?: b[Qual(\"p\", \"n\")] ?: d[Box(c[Use(Node(1, 2, 3), 0)] ?: Kind.A)]\nfun g(): Table<Box<Uuid>, Int> = table()"+pkg,
		// A data class that holds itself in a growing type ends, as a value.
		head+"data class B<T>(val x: B<B<T>>)\nfun f(): Table<Int, B<Int>> = table()"+pkg,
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
		// Read twice, by ranked's trial of the List form and then as an element.
		{head + "fun g(t: Table<String, Int>): Int = 1\nfun f(db: Db, t: Table<String, Int>): List<Int> = db.tx { tx -> listOf(1) + g(‸t) }" + pkg, "table-in-tx", "t is from outside this block, which holds a Tx"},
		{head + "fun f(db: Db, t: Table<String, Int>): List<Int> = db.tx { tx ->\n    fun bump(): Int {\n        t.put(\"a\", 1)\n        return 1\n    }\n    listOf(1) + ‸bump()\n}" + pkg, "table-in-tx", "bump writes or hands on t"},
		{head + "fun f(db: Db, p: Pile<Int>): Int = db.tx { tx -> listOf(1).forEach { ‸p.add(it) }\n    1\n}" + pkg, "table-in-tx", "p is from outside this block"},
		{head + kept + "fun g(k: Kept): Int = 1\nfun f(db: Db, k: Kept): Int = db.tx { tx -> g(‸k) }" + pkg, "table-in-tx", "k is from outside this block, which holds a Tx, and is a Kept, and Kept's property counts holds a Table"},
		{head + kept + "fun f(db: Db, k: Kept): Int = db.tx { tx ->\n    ‸k.counts.put(\"a\", 1)\n    1\n}" + pkg, "table-in-tx", "hand it to nothing, and write it after the block"},
		{head + "fun f(db: Db, t: Table<String, Int>): Int = db.tx { tx ->\n    ‸t.getOrPut(\"a\") { 1 }\n}" + pkg, "table-in-tx", "t is from outside this block, which holds a Tx, and is a Table<String, Int>"},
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
		{head + "fun f(): Table<Boolean, Int> = table‸()" + pkg, "table-key", "a Table's key is a String, an Int, a Long, a Uuid, an enum, or a data class whose every property is one, and Boolean is none (spec.md 7.2)"},
		// A data class each of whose properties is no key, by name and why.
		{head + nodes + "data class Slot(val at: Node, val name: String?)\nfun f(): Table<Slot, Int> = table‸()" + pkg, "table-key", "and Slot is none: its property name is a String?, and a null is no key (spec.md 7.2)"},
		{head + "data class Span(val from: Double, val to: Double)\nfun f(): Table<Span, Int> = table‸()" + pkg, "table-key", "and Span is none: its property from is a Double, whose NaN Go's == finds unequal to itself"},
		{head + "data class Ty(val n: Int)\ndata class Args(val types: List<Ty>)\nfun f(): Table<Args, Int> = table‸()" + pkg, "table-key", "and Args is none: its property types is a List<Ty>, which Go cannot hash"},
		{head + nodes + "data class Slot(val name: String?)\ndata class Deep(val n: Node, val s: Slot)\nfun f(): Table<Deep, Int> = table‸()" + pkg, "table-key", "and Deep is none: its property s is a Slot: its property name is a String?"},
		// A generic data class keys a Table where its argument is a key,
		// and so not where it is a type parameter, whose Go Go cannot hash.
		{head + "data class Box<T>(val held: T)\nfun <T> f(): Table<Box<T>, Int> = table‸()" + pkg, "table-key", "and Box<T> is none: its property held is a T"},
		{head + "data class Box<T>(val held: T)\nfun f(): Table<Box<Double>, Int> = table‸()" + pkg, "table-key", "its property held is a Double"},
		{head + "data class P(val xs: List<Int>)\nfun <K> mk(): Table<K, Int> = table()\nfun f() { mk‸<P>().put(P(listOf(1)), 1) }" + pkg, "table-key", "and P is none"},
		// A generic fun's own Table is checked at its call, through a second
		// generic fun too, and a third declared before them.
		{head + distinct + "data class P(val n: Int)\nfun f(): Int = distinct‸(listOf(P(1)))" + pkg, "table-key", "distinct keys a Table by its K, which this call makes P, and a Table's key is a String, an Int, a Long, a Uuid, an enum, or a data class whose every property is one; a data class keys one only where the Table's type names it (spec.md 7.2): call it with one"},
		{head + distinct + "data class P(val n: Double)\nfun f(): Int = distinct‸(listOf(P(1.0)))" + pkg, "table-key", "which this call makes P, and a Table's key is a String, an Int, a Long, a Uuid, an enum, or a data class whose every property is one: its property n is a Double"},
		{head + distinct + "data class P(val n: Int)\nfun f(): Int = twice‸(listOf(P(1)))" + pkg, "table-key", "twice keys a Table by its T in distinct, which this call makes P"},
		{head + distinct + "data class P(val n: Int)\nfun f(): List<Int> = listOf(1) + distinct‸(listOf(P(1)))" + pkg, "table-key", "distinct keys a Table by its K, which this call makes P"},
		{head + "data class P(val n: Int)\nfun f(): Int = thrice‸(listOf(P(1)))\nfun <A> thrice(xs: List<A>): Int = twice(xs)\nfun <T> twice(xs: List<T>): Int = distinct(xs)\nfun <K> distinct(xs: List<K>): Int {\n    val t = table<K, Int>()\n    return 0\n}" + pkg, "table-key", "thrice keys a Table by its A in distinct, which this call makes P"},
		// A generic fun that reads a Table handed in keys it by its K.
		{head + nodes + "fun <K, V> look(t: Table<K, V>, k: K): V? = t[k]\nfun f(t: Table<Node, Int>): Int? = look‸(t, Node(1, 2, 3))" + pkg, "table-key", "look keys a Table by its K, which this call makes Node"},
		// One whose key holds its type parameter is refused at the read.
		{head + "data class Wrap<T>(val held: T)\nfun <K, V> look(t: Table<Wrap<K>, V>, k: K): V? = t‸[Wrap(k)]" + pkg, "table-key", "and Wrap<K> is none: its property held is a K"},
		{head + "data class B<T>(val x: B<B<T>>)\nfun f(): Table<B<Int>, Int> = table‸()" + pkg, "table-key", "and B<Int> is none: its property x is a B<B<Int>>"},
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
