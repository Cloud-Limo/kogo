package check

import (
	"slices"
	"strings"
	"testing"

	"github.com/Cloud-Limo/kogo/prelude"
	"github.com/Cloud-Limo/kogo/syntax"
)

// Section 7.1: a fun that calls an action is an action fun, which
// takes no Tx, acts in no block that holds one, and is not kept in a
// value.
func TestActions(t *testing.T) {
	head := "package kogo.io\nexternal class Bell\naction external fun Bell.ring()\nexternal fun Bell.heard(): Boolean\n---\nimport kogo.io.Bell\n" +
		"action fun f(b: Bell) {\n    b.ring()\n}\n"
	actHead := "package kogo.io\nexternal class Bell\naction external fun Bell.ring()\nexternal fun <A> act(block: () -> A): A\n---\nimport kogo.io.Bell\nimport kogo.io.act\n" +
		"action fun f(b: Bell) {\n    b.ring()\n}\n"
	passes(t,
		actHead+"action fun g(b: Bell, names: List<String>) {\n    names.forEach { act { f(b) } }\n}",
		// The word is carried up, and a binding that says nothing is allowed anywhere.
		head+"action fun g(b: Bell) = f(b)\nfun h(tx: Tx, b: Bell): Boolean = b.heard()",
		// It acts between its transactions, and in a block of the prelude's.
		head+"action fun g(db: Db, b: Bell): Either<String, Int> = either {\n    val n = db.tx { tx -> tx.execute(sql\"\") }.bind()\n    f(b)\n    n\n}",
		// A local fun's body does not end the lambdas of the fun around it.
		head+"action fun g(b: Bell): Either<String, Int> = either {\n    f(b)\n    fun local(): Int = 1\n    local()\n}",
	)
	refused(t, [][3]string{
		{head + "fun g(b: Bell) = ‸f(b)", "unmarked-action", "g calls f, an action: make g an action fun, or move the call"},
		{head + "fun g(b: Bell) {\n    b.‸ring()\n}", "unmarked-action", "g calls ring, an action: make g an action fun"},
		{head + "val Bell.rung: Unit\n    get() = ‸f(this)", "unmarked-action", "f is an action, and only an action fun calls one: move the call into an action fun"},
		{head + "action ‸fun g(b: Bell): Boolean = b.heard()", "idle-action", "g is an action fun and calls no action: leave the word out, fun g"},
		{head + "fun g(b: Bell): Int {\n    fun h(): Int {\n        ‸f(b)\n        return 1\n    }\n    return h()\n}", "unmarked-action", "h calls f, an action, and only a top-level fun is an action fun: move the call out of h, into the action fun around it"},
		{head + "action fun g(b: Bell) {\n    b.‸ring(1)\n}", "arguments", "ring takes 0 arguments"},
		{head + "action ‸fun Tx.g(b: Bell) = f(b)", "action-tx", "g is an action fun on a Tx"},
		{head + "action fun g(‸tx: Tx, b: Bell) = f(b)", "action-tx", "g is an action fun and takes a Tx, tx: an action runs with no transaction open, so take a Db"},
		{head + "action fun g(‸tx: SerializableTx, b: Bell) = f(b)", "action-tx", "g is an action fun and takes a SerializableTx, tx"},
		{head + "action ‸fun SerializableTx.g(b: Bell) = f(b)", "action-tx", "g is an action fun on a SerializableTx"},
		{head + "action fun g(db: Db, b: Bell): Int = db.tx(serializable = true) { tx ->\n    ‸f(b)\n    1\n}", "action-in-tx", "f is an action, called in a block that holds a Tx"},
		{head + "action fun g(db: Db, b: Bell): Int = db.tx { tx ->\n    ‸f(b)\n    1\n}", "action-in-tx", "f is an action, called in a block that holds a Tx: a transaction may roll back or run again and the action cannot, so move the call before or after the block"},
		{head + "action fun g(b: Bell) {\n    val h = ::‸f\n    f(b)\n}", "action-kept", "::f names an action fun, and an action is not kept in a value: call f where it is wanted"},
		{head + "fun later(block: () -> Unit) = block()\naction fun g(b: Bell) = later ‸{ f(b) }", "action-kept", "this lambda calls f, an action, and is not passed straight to a parameter of function type of a fun of the prelude"},
		{head + "action fun g(b: Bell) {\n    val h = ‸{ f(b) }\n    h()\n}", "action-kept", "this lambda calls f, an action"},
		// Read twice, by ranked's trial of the List form and then as an element.
		{head + "fun later(block: () -> Int): Int = block()\naction fun g(b: Bell): List<Int> = listOf(1) + later ‸{\n    f(b)\n    1\n}" + "\n---\npackage kogo\nexternal fun <T> List<T>.plus(elements: List<T>): List<T>", "action-kept", "this lambda calls f, an action"},
		{head + "action fun g(b: Bell) {\n    val hs = listOf(‸{ f(b) })\n    hs.forEach { it() }\n}", "action-kept", "this lambda calls f, an action, and is not passed straight to a parameter of function type of a fun of the prelude"},
		{head + "action fun g(b: Bell) {\n    val p = 1 to ‸{ f(b) }\n    f(b)\n}", "action-kept", "this lambda calls f, an action"},
		// act { }, decided on 1 Dec 2026 and not built, as a binding: a lambda around it still acts.
		{actHead + "action fun g(b: Bell) {\n    val hs = listOf(‸{ act { f(b) } })\n    hs.forEach { it() }\n}", "action-kept", "this lambda calls f, an action"},
		{head + "interface I {\n    action ‸fun act()\n}", "action-kept", "act is a member of I, and a member is not an action fun"},
		{"package kogo.io\nexternal class Bell\naction external fun Bell.ring()\n---\n" + "/*test*/import kogo.io.Bell\nenvironment Bell\ntest \"a\" { db, b -> b.‸ring() }", "unmarked-action", "ring is an action, and a test calls none: it would act for real, on whatever the environment's handles reach, so test the ordinary funs it calls, and move what it decides into one"},
	})
}

// Section 12, kogo.log: a Log's calls are no action, so a plain fun,
// a transaction's block and an operation make them; a Log is a handle.
func TestLog(t *testing.T) {
	pre, err := prelude.Files()
	if err != nil {
		t.Fatal(err)
	}
	head := "package t\nimport kogo.log.Log\nimport kogo.rpc.Request\ndata class Env(val log: Log)\n"
	for _, c := range [][2]string{
		{"api ops unchecked {\n    op ungated\n}\nfun f(log: Log) = log.info(\"a\")\nfun g(db: Db, log: Log): Either<String, Int> = db.tx { tx ->\n    log.warn(\"b\")\n    1\n}\n" +
			"fun op(tx: Tx, env: Env, request: Request, input: Unit): Either<String, Unit> = either {\n    env.log.error(\"c\")\n}", ""},
		{"fun f(a: Log, b: Log): Boolean = a == b", "5:36: handle-equality: "},
	} {
		f, err := syntax.Parse("t.kg", []byte(head+c[0]))
		if err != nil {
			t.Fatal(err)
		}
		_, errs := Check(pre, []*syntax.File{f}, nil)
		if c[1] == "" && errs != nil || c[1] != "" && (len(errs) != 1 || !strings.HasPrefix(errs[0].Error(), "t.kg:"+c[1])) {
			t.Errorf("%s\n got %v\nwant %q", c[0], errs, c[1])
		}
	}
}

// Section 10.7: a block that holds a Tx may rerun or roll back, and
// assigns no var declared outside it.
func TestVarInTx(t *testing.T) {
	passes(t,
		"fun count(db: Db, ids: List<Long>): Either<String, Int> = either {\n    val seen = db.tx(serializable = true) { tx -> ids.size }.bind()\n    seen\n}",
		// A var of the block's own is assigned freely, in a loop and a lambda of it too.
		"fun count(db: Db, ids: List<Long>): Int = db.tx { tx ->\n    var n = 0\n    for (id in ids) {\n        n += 1\n    }\n    ids.forEach { n = n + 1 }\n    n\n}",
		// The outer block's scope comes back after an inner Tx lambda.
		"fun count(db: Db): Int = db.tx { tx ->\n    var n = 0\n    db.tx { t -> 1 }\n    n += 1\n    n\n}",
	)
	refused(t, [][3]string{
		{"fun count(db: Db, ids: List<Long>): Either<String, Int> = either {\n    var seen = 0\n    db.tx(serializable = true) { tx ->\n        ‸seen = seen + ids.size\n        seen\n    }.bind()\n    seen\n}", "var-in-tx", "seen is a var declared outside this block, which holds a Tx: a transaction may roll back or run again and the assignment is not undone, so answer the value from the block and assign it after"},
		{"fun count(db: Db, ids: List<Long>): Int {\n    var n = 0\n    db.tx { tx -> ids.forEach { ‸n += 1 } }\n    return n\n}", "var-in-tx", "n is a var declared outside this block"},
		// The innermost lambda handed a Tx counts, not the outermost.
		{"fun count(db: Db): Int = db.tx { tx ->\n    var n = 0\n    db.tx { t -> ‸n += 1 }\n    n\n}", "var-in-tx", "n is a var declared outside this block"},
	})
}

// Section 10.7: a local fun or a kept lambda that a block holding a Tx
// calls is held to the block's rules, and one that such a fun calls.
func TestVarInTxCalled(t *testing.T) {
	passes(t,
		// A fun that only reads the var, or assigns its own, is free.
		"fun f(db: Db): Int {\n    var sent = 0\n    fun read(): Int = sent + 1\n    fun own(): Int {\n        var n = sent\n        n += 1\n        return n\n    }\n    val keep = { m: Int -> var k = m\n        k += 1\n        k }\n    return db.tx { tx -> read() + own() + keep(1) }\n}",
		// A function handed in is not seen into.
		"fun f(db: Db, g: () -> Unit) { db.tx { tx -> g() } }",
		// A local fun nested in the called one and not called is not
		// read, as one made in the block is not; a recursive one ends.
		"fun f(db: Db): Int {\n    var sent = 0\n    fun g(): Int {\n        fun h() { sent += 1 }\n        return 1\n    }\n    fun r(n: Int): Int = if (n == 0) 0 else r(n - 1)\n    return db.tx { tx -> g() + r(2) }\n}",
	)
	refused(t, [][3]string{
		{"fun f(db: Db): Int {\n    var sent = 0\n    fun count() { sent = sent + 1 }\n    db.tx { tx -> ‸count() }\n    return sent\n}", "var-in-tx", "count assigns sent, a var declared outside this block, which holds a Tx: a transaction may roll back or run again and the assignment is not undone, so answer the value from the block and assign it after (spec.md 10.7)"},
		{"fun f(db: Db): Int {\n    var sent = 0\n    val count = { sent += 1 }\n    db.tx { tx -> ‸count() }\n    return sent\n}", "var-in-tx", "count assigns sent"},
		{"fun f(db: Db): Int {\n    var sent = 0\n    fun count() { sent = sent + 1 }\n    fun twice() {\n        count()\n        count()\n    }\n    db.tx { tx -> listOf(1).forEach { ‸twice() } }\n    return sent\n}", "var-in-tx", "twice calls count, which assigns sent"},
		// Blocks nested: the call is refused once.
		{"fun f(db: Db): Int {\n    var sent = 0\n    fun count() { sent = sent + 1 }\n    db.tx { tx -> db.tx { t -> ‸count() } }\n    return sent\n}", "var-in-tx", "count assigns sent"},
		// Read on trial, as the argument of List's plus, and bound to a val first.
		{"fun f(db: Db, xs: List<Int>): List<Int> {\n    var sent = 0\n    fun count() { sent = sent + 1 }\n    return xs + db.tx { tx ->\n        ‸count()\n        listOf(1)\n    }\n}\n---\npackage kogo\nexternal fun <T> List<T>.plus(elements: List<T>): List<T>", "var-in-tx", "count assigns sent"},
		{"fun f(db: Db, xs: List<Int>): List<Int> {\n    var sent = 0\n    fun count() { sent = sent + 1 }\n    val ys = db.tx { tx ->\n        ‸count()\n        listOf(1)\n    }\n    return xs + ys\n}\n---\npackage kogo\nexternal fun <T> List<T>.plus(elements: List<T>): List<T>", "var-in-tx", "count assigns sent"},
	})
}

// A lambda that acts goes to a binding's parameter of function type
// on the promise that the binding runs it before it returns
// (spec/13-bindings.md). Each binding of the core and the prelude with such a parameter
// is sorted here by how it runs its lambda, so that one which keeps it,
// or reruns it, comes in seen.
func TestBindingsRunTheirLambdas(t *testing.T) {
	sorted := map[string][]string{
		"in place": {"Either.flatMap", "Either.fold", "Either.getOrElse", "Either.map", "Either.mapLeft", "either", "Raise.ensure", "Raise.ensureNotNull",
			"Tx.atomically", "check", "require", "T.also", "T.let", "T.takeIf", "String.filter", "String.filterNot",
			"String.ifBlank", "String.ifEmpty", "String.ifEmpty", "String.map", "Re2.replace", "Table.getOrPut", "Set.all", "Set.filter", "Set.forEach", "Set.mapNotNull", "Set.none", "List.all",
			"List.any", "List.associate", "List.associateBy", "List.count", "List.distinctBy", "List.filter", "List.filterNot", "List.firstOrNull",
			"List.flatMap", "List.forEach", "List.groupBy", "List.joinToString", "List.lastOrNull", "List.map", "List.mapIndexed", "List.mapNotNull", "List.maxByOrNull", "List.minBy", "List.minByOrNull", "List.none",
			"List.single", "List.singleOrNull", "List.sumOf", "List.sumOf", "List.sumOf"}, // one entry for each form
		"more than once for each element": {"List.sortedBy", "List.sortedByDescending"},
		"with a Tx":                       {"Db.tx", "Db.tx"}, // one entry for each form
		// Kept, and run once, later, by a stand-in before its answer
		// (spec/16-tests.md 16.4). A block there that acts would be in an
		// action fun, and a test, which alone makes a stand-in answer,
		// calls none (16.1).
		"kept until a stand-in answers": {"Answer.first"},
	}
	pre, err := prelude.Files()
	if err != nil {
		t.Fatal(err)
	}
	info, errs := Check(pre, nil, nil)
	if errs != nil {
		t.Fatal(errs)
	}
	found, listed := map[string]int{}, map[string]int{}
	for _, f := range info.Funcs {
		if f.External && slices.ContainsFunc(f.Params, func(p *Var) bool { _, fn := nonNull(p.Type).(*FuncType); return fn }) {
			name := f.Name
			if f.Receiver != nil {
				recv, _, _ := strings.Cut(f.Receiver.String(), "<")
				name = recv + "." + name
			}
			found[name]++
		}
	}
	for _, names := range sorted {
		for _, name := range names {
			listed[name]++
		}
	}
	for name, n := range found {
		if listed[name] != n {
			t.Errorf("%s has %d forms that take a function and is listed %d times: say how each runs it, in place, more than once for each element or with a Tx, and if it keeps it or runs it again, refuse a lambda that acts there (spec/13-bindings.md)", name, n, listed[name])
		}
	}
	for name, n := range listed {
		if found[name] == 0 {
			t.Errorf("%s is listed %d times and is no binding with a function parameter", name, n)
		}
	}
}
