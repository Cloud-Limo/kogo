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
	passes(t,
		head+kept+"fun f(k: Kept): Int {\n    val p: Pile<Kept> = pile()\n    p.add(k)\n    val c = cell(k)\n    c.set(Kept(\"b\", table()))\n    k.counts.put(\"a\", 1)\n    return p.toList().size + (k.counts[\"a\"] ?: 0)\n}"+pkg,
		// In a block handed a Tx, a handle from outside is read by a
		// binding not marked change, and a property of what holds one
		// that holds none is read; a handle of the block's own is free.
		head+kept+"enum class Kind { A }\nfun f(db: Db, k: Kept, c: Cell<Int>): Int = db.tx { tx ->\n    val own = table<Int, Int>()\n    own.put(1, c.get())\n    listOf(1).forEach { k.counts.get(\"a\") }\n    (k.counts[k.name] ?: 0) + c.get() + listOf(k.counts.toMap()).size\n}\nfun g(db: Db, kinds: Table<Kind, Long>): Long? = db.tx { tx -> kinds[Kind.A] }"+pkg,
	)
	refused(t, [][3]string{
		{"change ‸fun f(): Int = 1", "change-word", "change is written in the prelude's binding file alone"},
		{head + "fun f(db: Db, t: Table<String, Int>): Int = db.tx { tx ->\n    ‸t.put(\"a\", 1)\n    1\n}" + pkg, "table-in-tx", "t is from outside this block, which holds a Tx, and is a Table<String, Int>: a transaction may roll back"},
		{head + "fun f(db: Db, p: Pile<Int>): Int = db.tx { tx -> listOf(1).forEach { ‸p.add(it) }\n    1\n}" + pkg, "table-in-tx", "p is from outside this block"},
		{head + kept + "fun g(k: Kept): Int = 1\nfun f(db: Db, k: Kept): Int = db.tx { tx -> g(‸k) }" + pkg, "table-in-tx", "k is from outside this block, which holds a Tx, and is a Kept, and Kept's property counts holds a Table"},
		{head + kept + "fun f(db: Db, k: Kept): Int = db.tx { tx ->\n    ‸k.counts.put(\"a\", 1)\n    1\n}" + pkg, "table-in-tx", "hand it to nothing, and write it after the block"},
		{head + "fun Cell<Int>.bump(): Int = 1\nfun f(db: Db, c: Cell<Int>): Int = db.tx { tx -> ‸c.bump() }" + pkg, "table-in-tx", "c is from outside"},
		{head + "‸val shared: Table<String, Int> = table()" + pkg, "table-kept", "the top-level val shared is a Table<String, Int>: it outlives one request"},
		{head + "fun f(): Int = 1\n---\n/*test*/" + head + "‸environment Env\ndata class Env(val seen: Pile<String>)\ntest \"a\" { tx, env -> }" + pkg, "table-kept", "this environment is an Env, and Env's property seen holds a Pile: it outlives one request"},
		{"package kogo.rpc\nexternal class Request\n---\n" + head + "import kogo.rpc.Request\ndata class Env(val seen: Cell<Int>)\nfun me(tx: Tx, env: Env, request: Request, input: Unit): Either<String, Unit> = either { }\napi ops unchecked { ‸me ungated }" + pkg, "table-kept", "this environment is an Env, and Env's property seen holds a Cell"},
		{head + "data class P(val n: Int)\nfun f(): Table<P, Int> = table‸()" + pkg, "table-key", "a Table's key is a String, an Int, a Long, a Uuid or an enum, and P is none"},
		{head + "fun f(a: Cell<Int>, b: Cell<Int>): Boolean = a ‸== b" + pkg, "handle-equality", "== compares a Cell<Int>, which Kotlin compares by identity"},
		{head + "fun f(t: Table<Int, Int>): String = \"${‸t}\"" + pkg, "handle-text", "a Table is a handle, not a value"},
	})
}
