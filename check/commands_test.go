package check

import "testing"

// cmd gives the head of a program with a commands list: an
// environment, a command that takes no flag, and the command f whose
// input is in.
func cmd(in string) string {
	return "data class Env(val n: Int)\nfun none(db: Db, env: Env, input: Unit): Either<String, String> = either { \"done\" }\n" +
		"fun f(db: Db, env: Env, input: " + in + "): Either<String, String> = either { raise(\"no\") }\n"
}

const kogoTime = "\n---\npackage kogo.time\nexternal class LocalDate\nexternal class LocalTime\nenum class DayOfWeek { MONDAY }"

// Section 17: what a commands list names, a command's one shape, and
// the types its flags take.
func TestCommands(t *testing.T) {
	passes(t,
		"import kogo.time.LocalDate\nimport kogo.time.LocalTime\n"+cmd("In")+"commands admin { none, f, }\ncommands other { none }\n"+
			"data class In(val on: Boolean, val n: Int, val big: Long, val x: Double, val s: String, val id: Uuid, val day: LocalDate, val at: LocalTime?, val kind: Kind, val note: String?)\n"+
			"enum class Kind { Small, Large }"+kogoTime,
		// A command of another package, imported; commands stays a name elsewhere.
		"package a\nimport b.none\ncommands admin { none }\nval commands: Int = 1\n---\npackage b\ndata class E(val n: Int)\nfun none(db: Db, env: E, input: Unit): Either<String, String> = either { \"done\" }",
	)
	refused(t, [][3]string{
		{cmd("Unit") + "commands admin { ‸nope }", "unknown-name", "nothing named nope"},
		{"package a\nimport b.none as other\ncommands admin { ‸other }\n---\npackage b\ndata class E(val n: Int)\nfun none(db: Db, env: E, input: Unit): Either<String, String> = either { \"done\" }",
			"command", "none is imported as other: a list names a command by its fun's own name, the name it is run by, so write none"},
		{cmd("Unit") + "val v: Int = 1\ncommands admin { ‸v }", "command", "v is not a top-level fun: a commands list names funs declared in a file, with no receiver (spec/17-commands.md)"},
		{cmd("Unit") + "fun none(s: String): Int = 1\ncommands admin { ‸none }", "command", "2 funs called none are in scope, and a commands list names a fun by its name alone"},
		{cmd("Unit") + "commands admin { none, ‸none }", "duplicate", "none is already in commands admin: a command is run by its fun's name, so name it once"},
		{cmd("Unit") + "commands admin { none }\n‸commands admin { f }", "duplicate", "commands admin is already declared at f1.kg:5: main runs a list by its name, so rename one"},
		{cmd("Unit") + "‸commands admin { }", "command", "commands admin names no fun: name its commands"},
		{cmd("Unit") + "fun g(db: Db, env: Env): Either<String, String> = either { \"\" }\ncommands admin { ‸g }", "command", "g takes 2 parameters: a command takes three, as fun g(db: Db, env: Env, input: Input), with a data class for its input, a flag for each property, or Unit for none (spec/17-commands.md)"},
		{cmd("Unit") + "fun g(tx: Tx, env: Env, input: Unit): Either<String, String> = either { \"\" }\ncommands admin { ‸g }", "command", "g takes a Tx first: a command takes a Db, with which it opens its own transactions (spec/17-commands.md)"},
		{cmd("Unit") + "fun g(db: Db, env: Int, input: Unit): Either<String, String> = either { \"\" }\ncommands admin { ‸g }", "command", "g takes an Int second: a command takes the list's environment there, a data class"},
		{cmd("Unit") + "fun g(db: Db, env: Env, input: Unit): Either<String, Int> = either { 1 }\ncommands admin { ‸g }", "command", "g returns Either<String, Int>: a command returns Either<String, String>, its refusal or what it did, in words"},
		{cmd("Unit") + "fun g(db: Db, env: Env, input: Unit): String = \"\"\ncommands admin { ‸g }", "command", "g returns String: a command returns Either<String, String>"},
		{cmd("Unit") + "fun g(db: Db, env: Env, input: Unit = Unit): Either<String, String> = either { \"\" }\ncommands admin { ‸g }", "command", "g gives input a default value: a command has none"},
		{cmd("Unit") + "data class E(val n: Int)\nfun g(db: Db, env: E, input: Unit): Either<String, String> = either { \"\" }\ncommands admin { none, ‸g }", "command", "g takes the environment E, and none takes Env: the commands of one list take one environment type"},
		{cmd("String") + "commands admin { ‸f }", "command-input", "f's input is a String: a command's input is a data class, a flag for each property, or Unit for none (spec/17-commands.md)"},
		{cmd("Kind") + "enum class Kind { A }\ncommands admin { ‸f }", "command-input", "f's input is a Kind: a command's input is a data class"},
		{cmd("In?") + "data class In(val n: Int)\ncommands admin { ‸f }", "command-input", "f's input is an In?: a command's input is a data class"},
		{cmd("Box<Int>") + "data class Box<T>(val v: T)\ncommands admin { ‸f }", "command-input", "f's input Box<Int> has type parameters"},
		{cmd("In") + "data class In private constructor(val n: Int)\ncommands admin { ‸f }", "command-input", "f's input In has a constructor that is private, and no flag makes one"},
		{cmd("In") + "data class In(val n: Int = 1)\ncommands admin { ‸f }", "command-input", "f's input gives In.n a default value, which a flag left out does not take: remove it, and make it nullable for a flag that may be left out"},
		{cmd("In") + "data class In(val ns: List<Int>)\ncommands admin { ‸f }", "command-input", "f's input holds In.ns: List<Int>, and a flag holds one value: a Boolean, an Int, a Long, a Double, a String, a Uuid, a LocalDate, a LocalTime or an enum, nullable for a flag that may be left out (spec/17-commands.md)"},
		{cmd("In") + "data class In(val inner: Inner)\ndata class Inner(val n: Int)\ncommands admin { ‸f }", "command-input", "f's input holds In.inner: Inner, and a flag holds one value"},
		{cmd("In") + "data class In(val b: ByteArray?)\ncommands admin { ‸f }", "command-input", "f's input holds In.b: ByteArray?, and a flag holds one value"},
		{"import kogo.time.DayOfWeek\n" + cmd("In") + "data class In(val d: DayOfWeek)\ncommands admin { ‸f }" + kogoTime, "command-input", "f's input holds In.d: DayOfWeek, and a flag holds one value"},
	})
}
