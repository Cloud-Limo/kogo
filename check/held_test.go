package check

import (
	"strings"
	"testing"
)

// Section 15.7: a value holds its transaction in a plain property and
// passes it on; what outlives its transaction holds none, which is the
// answer of a gate whose work is an action fun, and of a db.tx block.
func TestHeldTransactions(t *testing.T) {
	model := "package kogo.rpc\nexternal class Request\nexternal class Bell\naction external fun Bell.ring()\n---\n" +
		"package t\nimport kogo.rpc.Request\nimport kogo.rpc.Bell\n" +
		"data class Env(val bell: Bell)\ndata class Person private constructor(val id: Int)\n" +
		"data class Call private constructor(val tx: SerializableTx, val person: Person)\n" +
		"data class Facts(val id: Int)\n" +
		"fun gate(tx: SerializableTx, env: Env, request: Request): Either<String, Call> = either { Call(tx, Person(1)) }\n" +
		"fun facts(tx: SerializableTx, env: Env, request: Request): Either<String, Facts> = either { Facts(gate(tx, env, request).bind().person.id) }\n" +
		"fun save(tx: Tx, person: Person, n: Int): Int = tx.execute(sql\"${person.id}: Int, $n: Int\")\n"
	work := "fun w(env: Env, call: Call, input: Unit): Either<String, Int> = either "
	out := "action fun out(env: Env, c: Clerk, input: Unit): Either<String, Unit> = either { env.bell.ring() }\n"
	passes(t,
		// A gate answers a data class with a plain SerializableTx and a
		// private constructor, and the work passes that transaction on.
		model+work+"{ save(call.tx, call.person, 1) }\napi a unchecked { w gatedBy gate }",
		// It is kept in a name, destructured to names and returned.
		model+work+"{\n    val tx = call.tx\n    val (held, person) = call\n    save(held, person, 1) + save(tx, call.person, 2)\n}\napi a unchecked { w gatedBy gate }",
		model+"fun txOf(call: Call): Tx = call.tx\nfun again(call: Call): Call = call.copy(tx = call.tx)",
		// Work that is an action fun takes the facts its gate answers.
		model+"api a unchecked { out gatedBy facts }\n"+
			"action fun out(env: Env, f: Facts, input: Unit): Either<String, Int> = either {\n    env.bell.ring()\n    f.id\n}",
		// A type that holds itself ends, and holds none.
		model+out+"data class Clerk(val n: Int, val next: Clerk?)\nfun g(tx: Tx, env: Env, request: Request): Either<String, Clerk> = either { raise(\"no\") }\napi a unchecked { out gatedBy g }",
		model+out+"data class X<T>(val v: T, val next: X<List<T>>?)\ntypealias Clerk = X<Int>\nfun g(tx: Tx, env: Env, request: Request): Either<String, Clerk> = either { raise(\"no\") }\napi a unchecked { out gatedBy g }",
		// A db.tx block answers facts, and a nested block does not end the transaction.
		model+"fun f(db: Db, env: Env, request: Request): Either<String, Int> = either {\n    val id = db.tx(serializable = true) { tx -> gate(tx, env, request).bind().person.id }.bind()\n    id\n}",
		model+"fun f(call: Call): Tx = call.tx.atomically { call.tx }",
	)
	refused(t, [][3]string{
		// A row whose work is an action fun names a gate whose answer holds no transaction.
		{model + "api a unchecked { out gatedBy ‸gate }\naction fun out(env: Env, call: Call, input: Unit): Either<String, Unit> = either { env.bell.ring() }", "action-gate",
			"out is an action fun, and its gate gate answers Call, which holds a transaction, tx, a property of Call: the server ends the gate's transaction before work that is an action fun runs, so name a gate that answers the facts out needs, or make out a fun, which runs in the transaction"},
		// ... at any depth: a nullable, a type argument, a sealed variant, a function's result.
		{model + out + gives("data class Clerk(val n: Int, val call: Call?)"), "action-gate", "answers Clerk, which holds a transaction, call.tx, a property of Call"},
		{model + out + gives("interface Clerk {\n    val tx: Tx\n}"), "action-gate", "tx, a property of Clerk"},
		{model + out + gives("data class Clerk(val xs: List<Call>)"), "action-gate", "xs.tx, a property of Call"},
		{model + out + gives("data class Box<T>(val v: T)\ntypealias Clerk = Box<Tx>"), "action-gate", "answers Box<Tx>, which holds a transaction, Tx:"},
		{model + out + gives("data class Clerk(val calls: List<List<Call>>)"), "action-gate", "calls.tx, a property of Call"},
		{model + out + gives("sealed interface Clerk {\n    data class V(val tx: Tx) : Clerk\n}"), "action-gate", "tx, a property of Clerk.V"},
		{model + out + gives("data class Clerk(val f: () -> Tx)"), "action-gate", "which holds a transaction, f():"},
		// A db.tx block answers nothing that holds a transaction.
		{model + "fun f(db: Db): Int {\n    val kept = db.‸tx(serializable = true) { tx -> tx }\n    return kept.execute(sql\"\")\n}", "tx-escapes",
			"this db.tx block answers SerializableTx, the transaction itself: the transaction ends with the block, so answer the facts the lines after it need"},
		{model + "fun f(db: Db): Tx = db.‸tx { tx -> tx }", "tx-escapes", "this db.tx block answers Tx, the transaction itself"},
		{model + "fun f(db: Db, env: Env, request: Request): Either<String, Call> = db.‸tx(serializable = true) { tx -> gate(tx, env, request).bind() }", "tx-escapes",
			"this db.tx block answers Call, which holds a transaction, tx, a property of Call: the transaction ends with the block"},
		{model + "data class Box<T>(val v: T)\nfun f(db: Db): Box<Box<Tx>> = db.‸tx { tx -> Box(Box(tx)) }", "tx-escapes", "answers Box<Box<Tx>>, which holds a transaction, Tx"},
		{model + "data class Kept(val n: Int, val tx: Tx?)\nfun f(db: Db): Kept = db.‸tx { tx -> Kept(1, tx) }", "tx-escapes", "answers Kept, which holds a transaction, tx, a property of Kept"},
		// ... nor raises one: the E of its second form is a type argument too.
		{model + "data class Raised(val tx: Tx)\nfun f(db: Db): Either<Raised, Int> = db.‸tx<Raised, Int> { tx -> raise(Raised(tx)) }", "tx-escapes", "this db.tx block raises Raised, which holds a transaction, tx, a property of Raised"},
		// A private constructor is its file's: no other makes a call (section 2).
		{model + "---\npackage u\nimport t.Call\nimport t.Person\nfun f(tx: SerializableTx, p: Person): Call = ‸Call(tx, p)", "not-visible", "Call's constructor is private to f2.kg"},
	})
}

// gives is a gate g that answers the Clerk that decl declares, and a
// row whose work is the action fun out.
func gives(decl string) string {
	return decl + "\nfun g(tx: Tx, env: Env, request: Request): Either<String, Clerk> = either { raise(\"no\") }\n" +
		"api a unchecked { out gatedBy ‸g }"
}

// Section 15.2: what a list's environment holds, anywhere in its type.
func TestEnvironmentHolds(t *testing.T) {
	api := "package kogo.rpc\nexternal class Request\n---\nimport kogo.rpc.Request\n@RequiresOptIn\nannotation class M\n" +
		"data class Marked @M constructor(val n: Int)\ndata class Private private constructor(val n: Int)\ndata class Internal internal constructor(val n: Int)\n" +
		"data class Box<T>(val v: T)\ninterface Regime {\n    fun rate(n: Int): Int\n}\n" +
		op("Unit", "Unit") + "‸api ops unchecked { f ungated }\n"
	function := "a function, at Env.%: kogo check cannot see what it does, a write in a gate among it, so take it out, and call a fun by its name (spec/15-operations.md 15.2)"
	handle := ": what it writes is outside the transaction of the fun that uses it, so take it out, and use the Tx or Db the fun is handed, or the one its call holds"
	made := ", and the application's Go or its configuration file would make one unchecked, so hold what it is made from, and make it with the function that checks it"
	for _, c := range [][2]string{
		{"data class Env(val hook: (Tx) -> Int)", strings.Replace(function, "%", "hook", 1)},
		{"data class Env(val hook: (() -> Int)?)", strings.Replace(function, "%", "hook", 1)},
		// The second Box is read for what it is a Box of.
		{"data class Env(val a: Box<Int>, val b: Box<() -> Int>)", strings.Replace(function, "%", "b", 1)},
		{"data class Env(val s: Settings)\ndata class Settings(val way: Way)\nsealed interface Way {\n    data object None : Way\n    data class By(val f: () -> Int) : Way\n}", strings.Replace(function, "%", "s.way.f", 1)},
		{"data class Env(val b: Base)\ninterface Base {\n    val hook: () -> Int\n}", strings.Replace(function, "%", "b.hook", 1)},
		{"data class Env(val db: Db)", "a Db, at Env.db" + handle},
		{"data class Env(val tx: SerializableTx?)", "a SerializableTx, at Env.tx" + handle},
		{"data class Env(val h: Marked)", "a Marked, at Env.h: its constructor is marked @M" + made},
		{"data class Env(val s: Settings)\ndata class Settings(val hs: List<Private>)", "a Private, at Env.s.hs: its constructor is private" + made},
		{"data class Env(val h: Internal)", "an Internal, at Env.h: its constructor is internal" + made},
	} {
		refused(t, [][3]string{{api + c[0], "env-holds", "api ops's environment holds " + c[1]}})
	}
	pass := strings.Replace(api, "‸", "", 1)
	passes(t,
		// An interface's funs are a reviewer's, and a type that holds itself ends.
		pass+"data class Env(val n: Int, val regimes: List<Regime>, val tree: Tree)\ndata class Tree(val kids: List<Tree>)",
		// The environment's own constructor may be walled.
		pass+"data class Env private constructor(val n: Int)",
	)
	refused(t, [][3]string{
		{strings.Replace(cmd("Unit"), "val n: Int", "val hook: () -> Int", 1) + "‸commands admin { f }", "env-holds", "commands admin's environment holds a function, at Env.hook"},
		{strings.Replace(workHead, "val n: Int, val clock", "val hook: () -> Int, val clock", 1) + "job j {\n    next next\n    run go\n    failed gone\n}\n‸work w alertedBy tell { j }", "env-holds", "work w's environment holds a function, at Env.hook"},
	})
}
