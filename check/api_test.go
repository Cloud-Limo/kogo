package check

import (
	"fmt"
	"strings"
	"testing"
)

// rpc gives the few lines of kogo.rpc that operations need, and the
// head of a program: its imports, an environment and an operation.
func rpc(imports ...string) string {
	return "package kogo.rpc\nexternal class Request\naction external fun ring()\n---\nimport kogo.rpc.Request\n" + strings.Join(imports, "") +
		"data class Env(val n: Int)\nfun me(tx: Tx, env: Env, request: Request, input: Unit): Either<String, Unit> = either { }\n"
}

// op declares the operation f with input in and answer out.
func op(in, out string) string {
	return fmt.Sprintf("fun f(tx: Tx, env: Env, request: Request, input: %s): Either<String, %s> = either { raise(\"no\") }\n", in, out)
}

// Section 15: what an api list names, an operation's shape, and the
// wire.
func TestOperations(t *testing.T) {
	passes(t,
		rpc()+"api ops unchecked { me ungated, f ungated, g ungated, }\napi other unchecked { me ungated }\n"+op("Ask", "Job?")+
			"fun g(db: Db, env: Env, request: Request, input: Tree): Either<String, List<Job>> = either { raise(\"no\") }\n"+
			"data class Job(val id: Uuid, val n: Int, val big: Long, val x: Double, val ok: Boolean, val tags: List<String>, val state: State, val notes: String?)\n"+
			"enum class State { Open, Done }\ndata class Ask(val kind: Kind, val code: String?)\nenum class Kind { ForBusiness, Alone }\n"+
			"data class Tree(val label: String, val kids: List<Tree>, val up: Tree?)",
		// An operation of another package, imported.
		"package kogo.rpc\nexternal class Request\n---\npackage a\nimport b.me\napi ops unchecked { me ungated }\n---\npackage b\nimport kogo.rpc.Request\ndata class E(val n: Int)\nfun me(db: Db, env: E, request: Request, input: Unit): Either<String, Unit> = either { }",
		// A LocalDate and a LocalTime cross as their text, in an input and an answer.
		rpc("import kogo.time.LocalDate\nimport kogo.time.LocalTime\n")+"api ops unchecked { f ungated }\ndata class At(val day: LocalDate, val clock: LocalTime?, val days: List<LocalDate>)\n"+op("At", "LocalTime")+
			"\n---\npackage kogo.time\nexternal class LocalDate\nexternal class LocalTime",
	)
	// An operation, ungated or gated work, may refuse with a Refused,
	// which names the input's key; a gate and a check refuse in words.
	named := strings.Replace(rpc(), "external class Request\n", "external class Request\ndata class Refused(val words: String, val field: String?)\n", 1)
	named = strings.Replace(named, "import kogo.rpc.Request\n", "import kogo.rpc.Request\nimport kogo.rpc.Refused\n", 1)
	gated := "data class P(val n: Int)\nfun g(tx: Tx, env: Env, request: Request): Either<String, P> = either { P(1) }\n" +
		"fun w(env: Env, p: P, input: Ask): Either<Refused, Unit> = either { raise(Refused(\"Say who.\", \"who\")) }\ndata class Ask(val who: String)\n"
	passes(t,
		named+"api ops unchecked { f ungated, w gatedBy g }\n"+gated+
			"fun f(db: Db, env: Env, request: Request, input: Ask): Either<Refused, Unit> = either { ensure(input.who != \"\") { Refused(\"Say who.\", null) } }",
	)
	time := "\n---\npackage kogo.time\nexternal class Instant\nexternal class Duration"
	refused(t, [][3]string{
		{named + "api ops unchecked { w gatedBy ‸h }\n" + gated + "fun h(tx: Tx, env: Env, request: Request): Either<Refused, P> = either { P(1) }",
			"gate", "h returns Either<Refused, P>: a gate returns Either<String, Call>"},
		{named + "fun c(tx: Tx, env: Env, request: Request): Either<Refused, Unit> = either { }\napi ops checkedBy ‸c { me ungated }",
			"check-shape", "c returns Either<Refused, Unit>: a list's check returns Either<String, Unit>"},
		// Only kogo.rpc's Refused: another of the name is any other type.
		{rpc() + "data class Refused(val words: String)\nfun f(tx: Tx, env: Env, request: Request, input: Unit): Either<Refused, Unit> = either { }\napi ops unchecked { ‸f ungated }",
			"operation", "f returns Either<Refused, Unit>: an ungated operation returns Either<String, A> or Either<Refused, A>"},
		{rpc() + "api ops unchecked { ‸nope ungated }", "unknown-name", "nothing named nope"},
		// The name on the wire is the fun's own, so the list writes it.
		{"package kogo.rpc\nexternal class Request\n---\npackage a\nimport b.me as other\napi ops unchecked { ‸other ungated }\n---\npackage b\nimport kogo.rpc.Request\ndata class E(val n: Int)\nfun me(db: Db, env: E, request: Request, input: Unit): Either<String, Unit> = either { }",
			"operation", "me is imported as other: a list names an operation by its fun's own name, its name on the wire, so write me in a file that imports it by that name"},
		{rpc() + "val v: Int = 1\napi ops unchecked { ‸v ungated }", "operation", "v is not a top-level fun"},
		{rpc() + "api ops unchecked { me ungated, ‸me ungated }", "duplicate", "me is already in api ops"},
		{rpc() + "fun me(s: String): Int = 1\napi ops unchecked { ‸me ungated }", "operation", "2 funs called me are in scope"},
		{rpc() + "fun f(tx: Tx, env: Env, request: Request): Either<String, Unit> = either { }\napi ops unchecked { ‸f ungated }", "operation", "f takes 3 parameters: an ungated operation takes four"},
		{rpc() + "fun f(s: String, env: Env, request: Request, input: Unit): Either<String, Unit> = either { }\napi ops unchecked { ‸f ungated }", "operation", "takes a String first: an ungated operation takes a SerializableTx or a Tx, or a Db"},
		{rpc() + "fun f(tx: Tx, env: Env, request: Int, input: Unit): Either<String, Unit> = either { }\napi ops unchecked { ‸f ungated }", "operation", "takes an Int third: an ungated operation takes a Request"},
		{rpc() + "fun f(tx: Tx, env: Env, request: Request, input: Unit): Either<Int, Unit> = either { }\napi ops unchecked { ‸f ungated }", "operation", "returns Either<Int, Unit>: an ungated operation returns Either<String, A>"},
		{rpc() + "fun <T> f(tx: Tx, env: Env, request: Request, input: Unit): Either<String, Unit> = either { }\napi ops unchecked { ‸f ungated }", "operation", "has type parameters"},
		{rpc() + "fun f(tx: Tx, env: Env, request: Request, input: Int = 1): Either<String, Unit> = either { }\napi ops unchecked { ‸f ungated }", "operation", "gives input a default value"},
		{rpc() + "data class E(val n: Int)\nfun f(tx: Tx, env: E, request: Request, input: Unit): Either<String, Unit> = either { }\napi ops unchecked { me ungated, ‸f ungated }", "operation", "f takes the environment E, and me takes Env"},
		{rpc() + "fun f(tx: Tx, env: Env?, request: Request, input: Unit): Either<String, Unit> = either { }\napi ops unchecked { ‸f ungated }", "operation", "f takes an Env? second: an ungated operation takes the list's environment there, a data class"},
		{rpc() + "fun f(tx: Tx, env: (Int) -> Int, request: Request, input: Unit): Either<String, Unit> = either { }\napi ops unchecked { ‸f ungated }", "operation", "takes a (Int) -> Int second"},
		{rpc() + "fun f(tx: Tx, env: Env, request: Request, input: Unit) = Unit\napi ops unchecked { ‸f ungated }", "operation", "f does not state its return type: an ungated operation returns Either<String, A>"},
		{rpc() + "api ops unchecked { ‸tx ungated }", "operation", "tx is not a top-level fun"},
		{rpc() + "‸api ops unchecked { }", "operation", "api ops names no fun"},
		{rpc() + "api ops unchecked { me ungated }\n‸api ops unchecked { me ungated }", "duplicate", "api ops is already declared at f2.kg:5: kogo ts writes each list to the file of its name, ops.ts"},
		{rpc() + "api ops unchecked { me ungated }\n---\npackage b\nimport t.me\n‸api ops unchecked { me ungated }", "duplicate", "api ops is already declared at f2.kg:5"},
		{rpc() + "api ops unchecked { me ungated }\n‸api Ops unchecked { me ungated }", "duplicate", "api Ops is declared at f2.kg:5 as api ops: kogo ts writes each list to the file of its name, and Ops.ts and ops.ts are one file where case is ignored"},
		{rpc() + "‸api outcome unchecked { me ungated }", "wire-name", "api outcome's interface in TypeScript would be Outcome, the answer's own type: rename the list"},
		{rpc("import kogo.time.Instant\n") + "api ops unchecked { ‸f ungated }\ndata class In(val n: Int, val at: Instant)\n" + op("In", "Unit") + time,
			"wire", "f's input holds In.at: Instant, which does not cross the wire: send text the server has formatted"},
		{rpc("import kogo.time.Duration\n") + "api ops unchecked { ‸f ungated }\n" + op("Unit", "List<Duration>") + time,
			"wire", "f's answer holds a Duration, which does not cross the wire"},
		{rpc("import kogo.time.DayOfWeek\n") + "api ops unchecked { ‸f ungated }\n" + op("Unit", "DayOfWeek") + "\n---\npackage kogo.time\nenum class DayOfWeek { MONDAY }",
			"wire", "f's answer is a DayOfWeek, which does not cross the wire: send text the server has formatted"},
		// Only kogo.time's: another package's LocalDate is an external class like any other.
		{rpc("import kogo.other.LocalDate\n") + "api ops unchecked { ‸f ungated }\n" + op("LocalDate", "Unit") + "\n---\npackage kogo.other\nexternal class LocalDate",
			"wire", "f's input is a LocalDate, which does not cross the wire"},
		{rpc() + "api ops unchecked { ‸f ungated }\n" + op("Unit", "List<Map<String, Int>>"), "wire", "f's answer holds a Map<String, Int>, which does not cross"},
		{rpc() + "api ops unchecked { ‸f ungated }\n" + op("Unit", "Char"), "wire", "f's answer is a Char, which does not cross"},
		{rpc() + "api ops unchecked { ‸f ungated }\ndata class In(val logo: ByteArray)\n" + op("In", "Unit"),
			"wire", "f's input holds In.logo: ByteArray, and bytes do not cross the wire: keep them in a row, and answer what the page shows of them"},
		{rpc() + "api ops unchecked { ‸f ungated }\n" + op("Unit", "ByteArray"), "wire", "f's answer is a ByteArray, and bytes do not cross the wire"},
		{rpc() + "api ops unchecked { ‸f ungated }\ndata class In(val s: S)\nsealed interface S {\n    data class A(val n: Int) : S\n}\n" + op("In", "Unit"),
			"wire", "f's input holds In.s: S, and no sealed interface or variant of one crosses the wire: send a data class, with an enum that says which case it is"},
		{rpc() + "api ops unchecked { ‸f ungated }\nsealed interface S {\n    data class A(val n: Int) : S\n}\n" + op("Unit", "List<S.A>"), "wire", "f's answer holds a S.A, and no sealed interface or variant of one crosses"},
		{rpc() + "api ops unchecked { ‸f ungated }\nsealed interface S {\n    data object O : S\n}\n" + op("Unit", "S.O?"), "wire", "f's answer is a S.O?, and no sealed interface or variant of one crosses"},
		{rpc() + "api ops unchecked { ‸f ungated }\ndata object Done\n" + op("Unit", "Done"), "wire", "f's answer is a Done, which does not cross the wire: send an enum, or Unit as the whole input or answer"},
		{rpc() + "api ops unchecked { ‸f ungated }\ndata class In(val u: Unit)\n" + op("In", "Unit"), "wire", "f's input holds In.u: Unit"},
		{rpc() + "api ops unchecked { ‸f ungated }\ndata class In(val g: () -> Int)\n" + op("In", "Unit"), "wire", "holds In.g: () -> Int, which does not cross"},
		{rpc() + "api ops unchecked { ‸f ungated }\ndata class Page<T>(val items: List<T>)\n" + op("Unit", "Page<Int>"), "wire", "and a type on the wire has no type parameters"},
		{rpc("import b.Box\n") + "api ops unchecked { ‸f ungated }\ndata class Out(val x: Item, val y: Box)\ndata class Item(val n: Int)\n" + op("Unit", "Out") +
			"\n---\npackage b\ndata class Box(val i: Item)\nenum class Item { One }",
			"wire-name", "f's answer reaches b.Item, and api ops reaches t.Item: two wire types of one name in a list are one type in TypeScript"},
		{rpc() + "api ops unchecked { ‸f ungated }\ndata class Outcome(val n: Int)\n" + op("Unit", "Outcome"), "wire-name", "Outcome is the answer's own type in TypeScript"},
		{rpc() + "api ops unchecked { ‸f ungated }\ndata class In(val ops: Ops)\nenum class Ops { One }\n" + op("In", "Unit"), "wire-name", "f's input reaches Ops, and Ops is api ops's interface in TypeScript: rename it"},
		{rpc() + "api ops unchecked { ‸f ungated }\ndata class string(val n: Int)\n" + op("string", "Unit"), "wire-name", "f's input reaches string, and a wire type's name begins with an upper-case letter"},
		// Case is Unicode's: é is lower case, and api élan's interface is Élan.
		{rpc() + "api ops unchecked { ‸f ungated }\ndata class élan(val n: Int)\n" + op("élan", "Unit"), "wire-name", "f's input reaches élan, and a wire type's name begins with an upper-case letter"},
		{rpc() + "api élan unchecked { ‸f ungated }\ndata class Élan(val n: Int)\n" + op("Élan", "Unit"), "wire-name", "f's input reaches Élan, and Élan is api élan's interface in TypeScript: rename it"},
	})
}

// An operation whose result is not written gets the error of its
// body, not one that says it returns Unit.
func TestOperationResultUnwritten(t *testing.T) {
	_, errs := run(t, rpc()+"api ops unchecked { f ungated }\nfun f(tx: Tx, env: Env, request: Request, input: Unit) = either<String, Unit> { }")
	if len(errs) != 2 || errs[0].Code != "operation" || !strings.Contains(errs[0].Message, "f does not state its return type") || errs[1].Code != "return-type" {
		t.Errorf("got %v", errs)
	}
}

// The facts of a list: its operations in order, their kinds, and the
// wire types they reach.
func TestOperationFacts(t *testing.T) {
	info, errs := run(t, rpc()+"api ops unchecked { g ungated, f ungated, me ungated }\n"+op("Ask", "List<Job>?")+
		"fun g(db: Db, env: Env, request: Request, input: Job): Either<String, Unit> = either { }\n"+"data class Job(val state: State, val next: Job?)\n"+
		"enum class State { Open }\ndata class Ask(val kind: Kind, val code: String?)\nenum class Kind { ByCode, Alone }")
	if errs != nil || len(info.APIs) != 1 {
		t.Fatalf("got %v and %d lists", errs, len(info.APIs))
	}
	var got []string
	for _, a := range info.APIs {
		got = append(got, "env "+a.Env.String())
		for _, o := range a.Ops {
			got = append(got, fmt.Sprintf("%s tx=%v %s -> %s", o.Func.Name, o.Tx, o.Input, o.Answer))
		}
		for _, d := range a.Types {
			got = append(got, d.Kind+" "+d.Name)
		}
	}
	want := "env Env; g tx=false Job -> Unit; f tx=true Ask -> List<Job>?; me tx=true Unit -> Unit; data class Job; enum class State; data class Ask; enum class Kind"
	if strings.Join(got, "; ") != want {
		t.Errorf("got  %s\nwant %s", strings.Join(got, "; "), want)
	}
}

// An ungated operation may answer a Reply: its answer is the wire's,
// and the Reply and its cookies are not. Nothing else crosses as one.
func TestReply(t *testing.T) {
	head := "package kogo.rpc\nexternal class Request\ndata class Cookie(val name: String)\ndata class Reply<A>(val answer: A, val cookies: List<Cookie>)\n---\n" +
		"import kogo.rpc.Request\nimport kogo.rpc.Reply\ndata class Env(val n: Int)\ndata class Job(val n: Int)\ndata class P(val n: Int)\n" +
		"fun g(tx: Tx, env: Env, request: Request): Either<String, P> = either { raise(\"no\") }\n"
	info, errs := run(t, head+"api ops unchecked { f ungated }\n"+op("Unit", "Reply<Job?>"))
	if errs != nil {
		t.Fatal(errs)
	}
	for _, a := range info.APIs {
		if got := fmt.Sprint(a.Ops[0].Answer, " ", len(a.Types), " ", a.Types[0].Name); got != "Job? 1 Job" {
			t.Errorf("got %s", got)
		}
	}
	why := "only an ungated operation answers with a Reply, its whole answer"
	refused(t, [][3]string{
		{head + "api ops unchecked { ‸f ungated }\n" + op("Reply<Job>", "Unit"), "wire", "f's input is a Reply<Job>, and " + why},
		{head + "api ops unchecked { ‸f ungated }\n" + op("Unit", "List<Reply<Job>>"), "wire", "f's answer holds a Reply<Job>, and " + why},
		{head + "api ops unchecked { ‸w gatedBy g }\nfun w(env: Env, p: P, input: Unit): Either<String, Reply<Unit>> = either { raise(\"no\") }", "wire", "w's answer is a Reply<Unit>, and " + why},
	})
}

// Sections 15.1 and 15.2: a list's check and a row's gate, and that what one gives is what the next takes.
func TestGates(t *testing.T) {
	head := rpc("import kogo.rpc.ring\n") + `data class P(val n: Int)
data class Q(val n: Int)
data class In(val n: Int)
data class E2(val n: Int)
fun ours(tx: Tx, env: Env, request: Request): Either<String, Unit> = either { }
fun g(tx: Tx, env: Env, request: Request): Either<String, P> = either { P(1) }
fun own(tx: SerializableTx, env: Env, request: Request, input: In): Either<String, P> = either { P(input.n) }
fun w(env: Env, p: P, input: In): Either<String, Int> = either { p.n }
fun v(env: Env, p: P, input: Unit): Either<String, Unit> = either { }
`
	info, errs := run(t, head+"api ops checkedBy ours {\n    w gatedBy own\n    v gatedBy g\n    me ungated\n}\napi more unchecked { w gatedBy g, v gatedBy g }")
	if errs != nil {
		t.Fatal(errs)
	}
	for d, a := range info.APIs {
		got := fmt.Sprint(a.Check != nil, a.Env)
		for _, op := range a.Ops {
			got += fmt.Sprintf(" %s %v %v %v %v %v", op.Func.Name, op.Gate != nil, op.Given, op.Input, op.Tx, op.Serializable)
		}
		// The first parameter of the gate, or of an ungated fun, names
		// the transaction the server opens.
		want := map[string]string{
			"ops":  "true Env w true P In false true v true P Unit false false me false <nil> Unit true false",
			"more": "false Env w true P In false false v true P Unit false false",
		}[d.Name]
		if got != want {
			t.Errorf("api %s:\n got %s\nwant %s", d.Name, got, want)
		}
	}
	fun := func(decl string) string { return head + "fun " + decl + " = either { raise(\"no\") }\n" }
	answers := func(p string) string {
		return fun("x(tx: Tx, env: Env, request: Request): Either<String, "+p+">") + "fun y(env: Env, p: " + p + ", input: Unit): Either<String, Unit> = either { }\napi ops unchecked { y gatedBy ‸x }"
	}
	// What work must give itself, it is not handed.
	for _, p := range []string{"(Tx) -> Unit", "(() -> Tx) -> Unit", "(List<Tx>) -> Unit"} {
		passes(t, strings.Replace(answers(p), "‸", "", 1))
	}
	refused(t, [][3]string{
		// The head.
		{head + "‸api ops { me ungated }", "no-check", "api ops names no check: write api ops checkedBy <check>, with the fun the server runs before every row, or api ops unchecked"},
		{head + "api ops checkedBy ‸nope { me ungated }", "unknown-name", "nothing named nope"},
		{fun("c(db: Db, env: Env, request: Request): Either<String, Unit>") + "api ops checkedBy ‸c { me ungated }", "check-shape", "c takes a Db first: a list's check takes a Tx"},
		{fun("c(tx: Tx, env: Env, request: Request, input: Unit): Either<String, Unit>") + "api ops checkedBy ‸c { me ungated }", "check-shape", "c takes 4 parameters: a list's check takes three, as fun c(tx: Tx, env: Env, request: Request)"},
		{fun("c(tx: Tx, env: Env, request: Request): Either<String, Int>") + "api ops checkedBy ‸c { me ungated }", "check-shape", "c returns Either<String, Int>: a list's check returns Either<String, Unit>"},
		{fun("c(tx: Tx, env: E2, request: Request): Either<String, Unit>") + "api ops checkedBy c { ‸me ungated }", "operation", "me takes the environment Env, and c takes E2"},
		// A gate.
		{head + "api ops unchecked { w gatedBy ‸nope }", "unknown-name", "nothing named nope"},
		{head + "fun x(tx: Tx, env: Env, request: Request): P = P(1)\napi ops unchecked { v gatedBy ‸x }", "gate", "x returns P: a gate returns Either<String, Call>"},
		{fun("x(db: Db, env: Env, request: Request): Either<String, P>") + "api ops unchecked { v gatedBy ‸x }", "gate", "x takes a Db first: a gate takes a SerializableTx or a Tx"},
		{fun("x(tx: SerializableTx, env: Env, request: Request): Either<String, Unit>") + "api ops checkedBy ‸x { me ungated }", "check-shape", "x takes a SerializableTx first: a list's check takes a Tx"},
		{fun("x(tx: Tx, env: Env): Either<String, P>") + "api ops unchecked { v gatedBy ‸x }", "gate", "x takes 2 parameters: a gate takes three, as fun x(tx: Tx, env: Env, request: Request), and its operation's input fourth where it reads it"},
		{fun("x(tx: Tx, env: E2, request: Request): Either<String, P>") + "api ops unchecked { me ungated, v gatedBy ‸x }", "gate", "x takes the environment E2, and me takes Env"},
		{fun("x(tx: Tx, env: Env, request: Request, input: Unit): Either<String, P>") + "api ops unchecked { w gatedBy ‸x }", "gate", "x reads a Unit, and w's input is an In: a gate that reads an input takes its operation's"},
		{fun("w2(env: Env, p: P, input: In): Either<String, Unit>") + "api ops unchecked { w gatedBy own, w2 gatedBy ‸own }", "gate", "own is w's gate too, and it reads an input: a gate that more than one row names reads none, so write w2 a gate of its own or take the input out of own"},
		{fun("x(tx: Tx, env: Env, request: Request): Either<String, Tx>") + "fun y(env: Env, tx: Tx, input: Unit): Either<String, Unit> = either { }\n" + "api ops unchecked { y gatedBy ‸x }", "gate", "x answers a Tx: gated work is handed no bare transaction, Db or Request, so answer a call, a data class that holds the transaction and what the gate found, or the facts alone"},
		{fun("x(tx: Tx, env: Env, request: Request): Either<String, Db>") + "fun y(env: Env, db: Db, input: Unit): Either<String, Unit> = either { }\n" + "api ops unchecked { y gatedBy ‸x }", "gate", "x answers a Db: gated work is handed no bare transaction, Db or Request"},
		{fun("x(tx: Tx, env: Env, request: Request): Either<String, Request>") + "fun y(env: Env, r: Request, input: Unit): Either<String, Unit> = either { }\n" + "api ops unchecked { y gatedBy ‸x }", "gate", "x answers a Request: gated work is handed no bare transaction, Db or Request"},
		// Nor one that is nullable, or in a type's argument.
		{answers("Tx?"), "gate", "x answers a Tx?: gated work is handed no bare transaction, Db or Request"},
		{answers("Pair<Int, Request>"), "gate", "x answers a Pair<Int, Request>: gated work is handed no bare"},
		{answers("List<Db?>"), "gate", "x answers a List<Db?>: gated work is handed no bare"},
		// Nor a function that answers one.
		{answers("() -> Tx"), "gate", "x answers a () -> Tx: gated work is handed no bare"},
		{answers("(() -> List<Db>)?"), "gate", "gated work is handed no bare"},
		{answers("List<() -> Request>"), "gate", "gated work is handed no bare"},
		// Nor one that calls back with one.
		{answers("((Tx) -> Unit) -> Unit"), "gate", "x answers a ((Tx) -> Unit) -> Unit: gated work is handed no bare"},
		// A .bind() forgotten in the gate.
		{answers("Either<String, P>"), "gate", "x answers an Either<String, P>, and work is handed no Either, which may be a refusal: unwrap it in the gate, with .bind()"},
		{answers("List<Either<String, P>>"), "gate", "x answers a List<Either<String, P>>, and work is handed no Either"},
		// Gated work.
		{head + "api ops unchecked { ‸me gatedBy g }", "operation", "me takes 4 parameters: gated work takes three, as fun me(env: Env, call: Call, input: Input)"},
		{fun("x(tx: Tx, p: P, input: Unit): Either<String, Unit>") + "api ops unchecked { ‸x gatedBy g }", "operation", "x takes a Tx first: gated work takes the list's environment there"},
		{fun("x(env: Env, q: Q, input: Unit): Either<String, Unit>") + "api ops unchecked { ‸x gatedBy g }", "operation", "x takes a Q second, and its gate g answers a P: gated work takes what its gate answers, so take a P or name the gate that answers a Q"},
		// Ungated work takes no gate's answer.
		{head + "api ops unchecked { ‸v ungated }", "operation", "v takes 3 parameters: an ungated operation takes four, as fun v(tx: Tx, env: Env, request: Request, input: Input), with a Db for the Tx to open its own transactions and Unit for no input; work that takes what a gate answers names the gate in its row, with gatedBy"},
	})
}

// Section 15.5: an operation refuses what its caller sent; require,
// check and ?: error on its input panic, a 500, so they are refused
// there, in the work, an ungated fun and a gate that reads the input.
func TestPanicsOnInput(t *testing.T) {
	head := rpc() + "data class In(val n: Int, val note: String?)\ndata class P(val n: Int)\nfun h(n: Int): Int {\n    require(n > 0) { \"a helper's own argument\" }\n    return n\n}\n"
	checks := "\n---\npackage kogo\nexternal fun check(value: Boolean, lazyMessage: () -> String)"
	share := func(body string) string {
		return head + "api ops unchecked { f ungated }\nfun f(tx: Tx, env: Env, request: Request, input: In): Either<String, String> = either {\n" + body + "\n}"
	}
	passes(t,
		share("    ensure(input.n in 0..100) { \"Enter a percentage from 0 to 100.\" }\n    val note = ensureNotNull(input.note) { \"Enter a note.\" }\n    note"),
		// A helper's argument, a value found from the input, and the
		// input in the message only, are not the rule's.
		share("    val n = h(input.n)\n    val note = listOf(\"a\", null).first() ?: error(\"found: ${input.note}\")\n    require(n > 0) { \"n\" }\n    note"),
		// A program's own require is not the prelude's.
		head+"api ops unchecked { f ungated }\nfun require(s: String?): Either<String, String> = either { s ?: raise(\"none\") }\nfun f(tx: Tx, env: Env, request: Request, input: In): Either<String, String> = either { require(input.note).bind() }",
		// A fun no list names may require what it is handed.
		head+"api ops unchecked { me ungated }\nfun f(tx: Tx, env: Env, request: Request, input: In): Either<String, Int> = either {\n    require(input.n > 0) { \"n\" }\n    input.n\n}",
	)
	refused(t, [][3]string{
		{share("    ‸require(input.n in 0..100) { \"Enter a percentage from 0 to 100.\" }\n    \"\""), "panics-on-input",
			"require panics on what f's caller sent, and the server answers a 500: refuse instead, with ensure, which takes the same arguments"},
		{share("    val note = input.note?.let { it + \"a\" } ?: ‸error(\"Enter a note.\")\n    note"), "panics-on-input",
			"?: error panics on what f's caller sent, and the server answers a 500: refuse instead, with ?: raise, which answers the message to the caller"},
		{share("    input.note ?: ‸error(\"Enter a note.\")\n    \"\""), "panics-on-input", "?: error panics on what f's caller sent"},
		// Gated work, and a gate that reads the input.
		{head + "fun g(tx: Tx, env: Env, request: Request): Either<String, P> = either { P(1) }\nfun w(env: Env, p: P, input: In): Either<String, Int> = either {\n    ‸require(input.n > p.n) { \"n\" }\n    p.n\n}\napi ops unchecked { w gatedBy g }",
			"panics-on-input", "require panics on what w's caller sent"},
		{head + "fun g(tx: Tx, env: Env, request: Request, input: In): Either<String, P> = either { P((input.note ?: ‸error(\"no\")).length) }\nfun w(env: Env, p: P, input: In): Either<String, Int> = either { p.n }\napi ops unchecked { w gatedBy g }",
			"panics-on-input", "?: error panics on what g's caller sent"},
		// check panics as require does.
		{share("    ‸check(input.n > 0) { \"n\" }\n    \"\"") + checks, "panics-on-input", "check panics on what f's caller sent, and the server answers a 500: refuse instead, with ensure,"},
		// Read on trial, as the argument of List's plus: refused once.
		{share("    val xs = listOf(\"a\") + listOf(input.note ?: ‸error(\"Enter a note.\"))\n    xs.first()") + "\n---\npackage kogo\nexternal fun <T> List<T>.plus(elements: List<T>): List<T>",
			"panics-on-input", "?: error panics on what f's caller sent"},
	})
}

// Section 16.5: a test file imports another package's list by name and
// names its rows; two lists may each hold a row of one name.
func TestImportedList(t *testing.T) {
	rpc := "package kogo.rpc\nexternal class Request\nexternal class ApiList\nexternal class Row<E, I, A>\n---\n"
	b := "package b\nimport kogo.rpc.Request\ndata class Env(val n: Int)\napi desk unchecked { f ungated }\nfun f(tx: Tx, env: Env, request: Request, input: Unit): Either<String, Int> = either { 1 }\n---\n"
	a := "package a\nimport kogo.rpc.Request\nimport b.Env\napi counter unchecked { f ungated }\nfun f(tx: Tx, env: Env, request: Request, input: Unit): Either<String, String> = either { \"x\" }\n---\n"
	test := "package a\n/*test*/\nimport kogo.rpc.Row\nimport b.Env\n"
	passes(t,
		rpc+b+a+test+"import b.desk\nfun g(): Row<Env, Unit, Int> = desk.f\nfun h(): Row<Env, Unit, String> = counter.f",
		rpc+b+a+test+"import b.desk as front\nfun g(): Row<Env, Unit, Int> = front.f",
		rpc+b+"package b\nfun desk(): Int = 2\n---\n"+a+test+"import b.desk\nfun g(): Row<Env, Unit, Int> = desk.f\nfun h(): Int = desk()",
	)
	refused(t, [][3]string{
		{rpc + b + a + test + "fun g(): Row<Env, Unit, Int> = ‸desk.f", "unknown-name", "desk is not in scope: add import b.desk"},
		{rpc + b + a + "package a\nimport ‸b.desk", "test-only", "api desk is a value in a test file alone"},
		{rpc + b + a + test + "import ‸a.counter", "own-import", "api counter is package a's own, which needs no import"},
		{rpc + b + a + test + "import ‸b.desk as counter", "own-import", "package a declares counter, which this import would hide"},
		{rpc + b + a + test + "import ‸b.Env as counter", "own-import", "package a declares counter, which this import would hide"},
		{rpc + b + a + test + "fun g(): Int {\n    val d = ‸desk\n    return 1\n}", "unknown-name", "desk is not in scope: add import b.desk"},
		{rpc + b + a + test + "fun g(): Int = ‸desk()", "unknown-name", "nothing named desk is declared here"},
		{rpc + b + a + test + "import b.desk\nfun g(): Int = ‸desk()", "unknown-name", "nothing named desk is declared here"},
		{rpc + b + a + test + "fun g(x: ‸desk): Int = 1", "unknown-name", "nothing named desk is declared here"},
		{rpc + b + strings.Replace(a, "import b", "import ‸b", 1) + "package b\n/*test*/\nimport a.counter", "import-cycle", ": f3.kg:3 in a imports b.Env; f4_test.kg:3 in b imports a.counter;"},
	})
}
