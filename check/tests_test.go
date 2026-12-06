package check

import "testing"

// kt gives the few lines of kogo.test that tests need, and the head
// of a test file: an environment, stated.
const kt = "package kogo.test\nexternal class Refusal\nexternal val Refusal.sqlState: String\n" +
	"---\n/*test*/environment Env\ndata class Env(val n: Int)\n"

// Section 16.1: a test is a declaration of a test file, its env of
// the file's environment, its sentence its own.
func TestTests(t *testing.T) {
	passes(t,
		// The environment gives env its type, tx.refusal a Refusal? and
		kt+"test \"a\" { tx, env ->\n    require(env.n > 0) { \"n\" }\n}\n"+
			"test \"b\" { tx, env ->\n    val r = tx.refusal(sql\"\")\n    require(r?.sqlState == \"23505\") { \"r\" }\n}"+
			// tx.attempt an Either<Refusal, Int>.
			"\ntest \"c\" { tx, env ->\n    val n: Int = tx.attempt(sql\"\").fold({ it.sqlState.length }, { it })\n}",
		// A committing test takes a Db, and a test a SerializableTx,
		// which a fun that takes a Tx takes; test and committing stay
		// names in a test file, and the block may end on a value.
		kt+"fun f(tx: Tx): Int = 1\nfun g(db: Db): Int = 1\nval test: Int = 1\nfun committing(): Int = test\n"+
			"test \"a\" { tx, env -> f(tx) }\ncommitting \"b\" { db, env -> g(db) }",
		"/*test*/environment Unit\ntest \"a\" { tx, env -> }",
		// A test file's declarations, used by another test file; a
		// test file with no test needs no environment.
		"/*test*/fun f(): Int = g()\n---\n/*test*/fun g(): Int = 1",
		// Two files may have a sentence each, and two tests may use
		// one val (spec.md 2).
		kt+"private val a: Int = 1\ntest \"one\" { tx, env -> require(a == 1) { \"a\" } }\n---\n/*test*/environment Env\nprivate val a: Int = 2\ntest \"one\" { tx, env -> require(a == 2) { \"a\" } }",
		// A test reads a val declared below it: it runs once every
		// val has its value.
		kt+"test \"a\" { tx, env -> require(b == 1) { \"b\" } }\nval b: Int = 1",
		// A committing test serves a queue on its own db (16.6).
		"package kogo.test\nexternal fun serve(db: Db, n: Int): Int\n---\n/*test*/import kogo.test.serve\nenvironment Unit\ncommitting \"a\" { db, env -> serve(db, 1) }",
		// An environment that holds a Db, where no test commits.
		"/*test*/environment Env\ndata class Env(val db: Db)\ntest \"a\" { tx, env -> }",
	)
	refused(t, [][3]string{
		{"data class Env(val n: Int)\n‸test \"a\" { tx, env -> }", "test-file", "f1.kg holds a test or an environment, which stand in a file named _test.kg alone"},
		{"‸environment Unit\nfun f() {\n}", "test-file", "f1.kg holds a test or an environment"},
		{"/*test*/‸test \"a\" { tx, env -> }", "environment", "this file holds tests and does not say what their env is: write environment Env after the imports"},
		{"/*test*/‸environment Unit\nfun f() {\n}", "environment", "this file holds no test, and environment says what a test's env is: remove the line, or add a test"},
		{kt + "test \"a\" { tx, env -> }\ntest ‸\"a\" { tx, env -> }", "duplicate-test", "the test on line 4 says this too"},
		{kt + "test \"a\" { tx, env -> env.‸m }", "unknown-name", "m"},
		{kt + "test \"a\" { db: ‸Db, env -> }", "type-mismatch", "this parameter is passed a SerializableTx, which is not a Db"},
		{kt + "test \"a\" { tx, env -> }\n‸val b = 1", "val-type", "a top-level val states its type: val b: Type"},
		{"package kogo.test\nexternal class Refusal\n---\nimport ‸kogo.test.Refusal", "test-import", "package kogo.test is for test files, those named _test.kg"},
		{"package kogo.test\nfun assertTrue(actual: Boolean) {\n}\n---\nfun f() {\n    ‸assertTrue(true)\n}", "test-only", "assertTrue is a test file's, one named _test.kg"},
		{"fun f(tx: Tx) {\n    tx.‸refusal(sql\"\")\n}", "test-only", "tx.refusal is a test file's, one named _test.kg"},
		{"fun f(tx: Tx) {\n    tx.‸attempt(sql\"\")\n}", "test-only", "tx.attempt is a test file's, one named _test.kg"},
		{"fun f(): Int = ‸g()\n---\n/*test*/fun g(): Int = 1", "not-visible", "g is declared in the test file f2_test.kg, which kogo emit leaves out"},
		// The runner commits, and a plain test's writes roll back (16.6).
		{"package kogo.test\nexternal fun serveEach(db: Db, n: Int): Int\n---\n/*test*/import kogo.test.serveEach\nenvironment Env\ndata class Env(val db: Db)\ntest \"a\" { tx, env -> ‸serveEach(env.db, 1) }", "plain-serve",
			"serveEach commits the transactions the runner opens, and a plain test's writes roll back: make this test committing"},
		// A committing test's own db is a copy, and the environment's Db is not.
		{"/*test*/‸environment Env\ndata class Handles(val db: Db)\ndata class Env(val handles: Handles)\ntest \"a\" { tx, env -> }\ncommitting \"b\" { db, env -> }", "env-db",
			"this file's environment holds a Db, at Env.handles, and the file holds a committing test, on line 6: that Db is the test main's database"},
	})
}

// assertEquals and assertNotEquals compare as == does (prelude/test.kg), so
// two ByteArrays, which Kotlin compares by identity, are refused there
// as they are by ==, and assertContentEquals compares their bytes.
func TestAssertBytes(t *testing.T) {
	asserts := "package kogo.test\nexternal fun <T> assertEquals(expected: T, actual: T)\nexternal fun <T> assertNotEquals(illegal: T, actual: T)\n" +
		"external fun assertContentEquals(expected: ByteArray, actual: ByteArray)\n---\n/*test*/import kogo.test.assertEquals\nimport kogo.test.assertNotEquals\nimport kogo.test.assertContentEquals\n" +
		"data class File(val name: String, val data: ByteArray)\n"
	passes(t, asserts+"fun f(a: ByteArray, b: ByteArray, x: File) {\n    assertContentEquals(a, b)\n    assertEquals(x.name, \"a\")\n}")
	refused(t, [][3]string{
		{asserts + "fun f(a: ByteArray, b: ByteArray) {\n    ‸assertEquals(a, b)\n}", "bytes-equality", "assertEquals compares a ByteArray, which Kotlin compares by identity, not by its bytes: compare them with assertContentEquals"},
		{asserts + "fun f(a: File, b: File) {\n    ‸assertNotEquals(a, b)\n}", "bytes-equality", "assertNotEquals compares a File, and File's property data holds a ByteArray"},
	})
}
