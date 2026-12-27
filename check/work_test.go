package check

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/Cloud-Limo/kogo/sqlpass"
	"github.com/Cloud-Limo/kogo/syntax"
)

// The tables of these tests, by name: what the SQL pass would answer
// for the statements the checker builds over an effect's table.
var tables = map[string]string{
	"q": "id: Uuid, attempts: Int, next_attempt_at: Instant, claimed_at: Instant?, last_error: String?, failed: Boolean, " +
		"done_at: Instant?, not_after: Instant?, parcel_id: Uuid, express_since: Instant?, tracking: String?",
	"plain": "id: Uuid, parcel_id: Uuid",
	"odd": "id: Uuid, attempts: String, next_attempt_at: Instant, claimed_at: Instant?, last_error: String?, failed: Boolean, " +
		"done_at: Instant?, not_after: Instant?, parcel_id: Uuid",
	"loose": "id: Uuid, attempts: Int, next_attempt_at: Instant?, claimed_at: Instant?, last_error: String?, failed: Boolean, " +
		"done_at: Instant?, not_after: Instant?, parcel_id: Uuid",
}

func init() {
	tables["twice"] = tables["q"] // q with no unique index on id
	tables["short"] = tables["q"] // q whose last_error is a varchar(n)
}

var selectFrom = regexp.MustCompile(`^select (.*) from (\w+)$`)

// tableSelect answers for a statement of the checker's own, select
// columns from table, over one of tables: a column the table lacks is
// refused as Postgres refuses it.
func tableSelect(lit *syntax.SQL) (*sqlpass.Statement, error, bool) {
	m := selectFrom.FindStringSubmatch(lit.Text)
	if m == nil || tables[m[2]] == "" {
		return nil, nil, false
	}
	st := &sqlpass.Statement{SQL: lit.Text, Tables: []sqlpass.Table{{Name: m[2], Unique: []string{"id"}}}}
	if m[2] == "twice" {
		st.Tables[0].Unique = []string{"parcel_id"}
	}
	for _, name := range strings.Split(m[1], ", ") {
		_, rest, found := strings.Cut(", "+tables[m[2]]+",", ", "+name+": ")
		if !found {
			return nil, &sqlpass.Error{Code: "sql-rejected", Message: `column "` + name + `" does not exist`}, true
		}
		t, _, _ := strings.Cut(rest, ",")
		base, null := strings.CutSuffix(t, "?")
		st.Columns = append(st.Columns, sqlpass.Column{Name: name, Type: sqlpass.Type{Name: base}, Nullable: null, Postgres: "text"})
		if m[2] == "short" {
			st.Columns[len(st.Columns)-1].Postgres = "character varying"
		}
	}
	return st, nil, true
}

// workHead is a program of the funs a queue names, after the prelude's
// part of kogo.time and kogo.work it reads.
var workHead = `package kogo.time
external class Clock
---
package kogo.work
sealed interface Act<out R> {
    data class Success<R>(val result: R) : Act<R>
    data class Unknown(val why: String) : Act<Nothing>
}
sealed interface Failure {
    data class Declined(val why: String) : Failure
}
data class Alert(val queue: String)
external class Queue<E>
action external fun ring()
---
import kogo.time.Clock
import kogo.work.Act
import kogo.work.Alert
import kogo.work.Failure
import kogo.work.ring
import kogo.work.Queue
data class Env(val n: Int, val clock: Clock)
data class Row(val id: Uuid, val parcelId: Uuid)
fun prep(tx: Tx, env: Env, row: Row): Either<String, Int> = either { 1 }
action fun send(env: Env, n: Int): Act<String> {
    ring()
    return Act.Success("x")
}
fun rec(tx: Tx, env: Env, row: Row, s: String): Either<String, Unit> = either { }
fun bad(tx: Tx, env: Env, row: Row, why: Failure) { }
fun words(tx: Tx, env: Env, row: Row, why: Failure): String? = null
fun next(tx: Tx, env: Env): Row? = null
fun go(tx: Tx, env: Env, row: Row) { }
fun gone(tx: Tx, env: Env, row: Row, why: String) { }
fun values(tx: Tx, env: Env): List<String> = listOf("a")
fun into(tx: Tx, env: Env, v: String) { }
action fun tell(env: Env, alert: Alert): Either<String, Unit> = either { ring() }
`

// A work list takes each queue's package with no import, and closes a
// cycle as an import does (18.1). An import in the same file that
// closes it is told first, and a list is told with its queues.
func TestWorkCycles(t *testing.T) {
	list := "work w alertedBy tell { ‸j, k }\n---\n"
	j := "job j {\n    next next\n    run go\n    failed gone\n}\n"
	k := strings.Replace(j, "job j", "job k", 1)
	jobs := j + k
	mend := "give a work list named here a package of its own, since it takes its queues' packages with no import, or move what one package takes"
	uses := "import t.next\nimport t.go\nimport t.gone\n"
	refused(t, [][3]string{
		{workHead + list + "package u\n" + uses + jobs, "import-cycle",
			"packages import each other: f3.kg:24 in t names u.j, u.k in work w; f4.kg:2 in u imports t.next, t.go, t.gone; " + mend},
		{workHead + "---\npackage u\n" + uses + "import t.tell\nwork a alertedBy tell { ‸k }\n" + j + "---\npackage v\n" + uses + "import t.tell\nwork b alertedBy tell { j }\n" + k, "import-cycle",
			"packages import each other: f4.kg:6 in u names v.k in work a; f5.kg:6 in v names u.j in work b; " + mend},
		{strings.Replace(workHead, "data class Env", "import ‸u.one\ndata class Env", 1) + strings.Replace(list, "‸", "", 1) + "package u\n" + uses + "fun one(): Int = 1\n" + jobs, "import-cycle", "in t imports u.one; f4.kg:2 in u imports t.next, t.go, t.gone; move what"},
	})
	// The import that closes it may be a test's, of a queue or of a val.
	for _, name := range []string{"h", "limit"} {
		refused(t, [][3]string{{workHead + "---\npackage low\n" + uses + j + "---\npackage high\n" + uses + "import t.tell\nval limit: Int = 1\nwork w alertedBy tell { ‸j, h }\n" + strings.Replace(j, "job j", "job h", 1) + "---\npackage low\n/*test*/\nimport high." + name, "import-cycle",
			"packages import each other: f5.kg:7 in high names low.j in work w; f6_test.kg:3 in low imports high." + name + "; " + mend}})
	}
	passes(t, strings.Replace(workHead+"---\npackage u\n"+uses+jobs+"---\npackage w\nimport t.tell\n"+list, "‸", "", 1)+"package z\nfun z(): Int = 1\n")
}

// Workers (spec/18-workers.md): what the checker holds of a job, an
// effect and a work list. Each code has a case here.
func TestWork(t *testing.T) {
	head := workHead
	effect := func(parts ...string) string {
		return "effect e on q {\n    " + strings.Join(parts, "\n    ") + "\n}\n"
	}
	steps := []string{"prepare prep", "act send", "record rec"}
	whole := effect(append([]string{"over values", "enter into", "soonest express_since", "attempts 1"}, append(steps, "failed bad", "recovery words")...)...)
	plain := effect(append([]string{"attempts unlimited"}, steps...)...)
	job := "job j {\n    next next\n    run go\n    failed gone\n}\n"
	list := "work w alertedBy tell { e, j }\n"
	with := func(decl string) string { return head + decl }
	passes(t,
		head+whole+job+list,
		head+plain+job+"work w alertedBy tell {\n    e\n    j,\n}\n",
		// A job on a SerializableTx, whose other steps take a Tx or the same.
		head+plain+"fun n2(tx: SerializableTx, env: Env): Row? = null\nfun f2(tx: SerializableTx, env: Env, row: Row, why: String) { }\njob j {\n    next n2\n    run go\n    failed f2\n}\n"+list,
		// The alert may be a plain fun: one that wants silence does nothing.
		with("fun quiet(env: Env, alert: Alert): Either<String, Unit> = either { }\n")+plain+job+"work w alertedBy quiet { e, j }\n",
		// The alert may take the transaction that fails the row, first.
		with("fun note(tx: Tx, env: Env, alert: Alert): Either<String, Unit> = either { }\n")+plain+job+"work w alertedBy note { e, j }\n",
		// A queue's name is a value of type Queue<Env>.
		with("fun named(): Queue<Env> = e\n")+plain+job+list,
		// A job's name is one too, and needs no database, where an effect's
		// table is read by Postgres.
		with("fun named(): Queue<Env> = j\n")+job+"work w alertedBy tell { j }\n",
		// Another package's file imports it as any val, under as too.
		with(plain+job+list+"---\npackage u\n/*test*/\nimport kogo.work.Queue\nimport t.Env\nimport t.e\nimport t.j as job\nfun one(): Queue<Env> = e\nfun two(): Queue<Env> = job\n"),
		// A list names a queue of another package by its name alone.
		with(plain+job+"---\npackage u\nimport t.tell\nwork w alertedBy tell { e, j }\n"),
		// A file that opts in names a marked fun.
		strings.Replace(head, "action external fun ring()\n---\n", "action external fun ring()\n---\n@file:OptIn(Tenant::class)\npackage t\n", 1)+("@RequiresOptIn annotation class Tenant\n@Tenant fun bind(tx: Tx, env: Env, v: String) { }\n")+
			"job j {\n    over values\n    enter bind\n    next next\n    run go\n    failed gone\n}\n"+plain+list,
	)
	refused(t, [][3]string{
		{with(plain + job + list + "---\npackage u\nimport ‸t.e\nval e: Int = 1\n"), "own-import", "package u declares e, which this import would hide"},
		{with(plain + job + list + "---\npackage u\n/*test*/\nfun one(): Int {\n    val q = ‸e\n    return 1\n}\n"), "unknown-name", "e is not in scope: add import t.e"},
		{head + "‸" + effect(steps...) + job + list, "queue-part", "effect e states no attempts"},
		{head + effect("attempts 1", "‸find q", "prepare prep", "act send", "record rec") + job + list, "queue-part", "find is no part of an effect"},
		{head + effect("‸over values", "attempts 1", "prepare prep", "act send", "record rec") + job + list, "queue-part", "effect e states over alone: a queue states over and enter together"},
		{head + plain + "‸job j {\n    next next\n    run go\n}\n" + list, "queue-part", "job j states no failed"},
		{head + effect("attempts 1", "act send", "‸prepare prep", "record rec") + job + list, "part-order", "prepare comes before act"},
		{head + plain + "job j {\n    run go\n    ‸next next\n    failed gone\n}\n" + list, "part-order", "next comes before run: a job's parts"},
		{head + "‸" + plain + job + "work w alertedBy tell { j }\n", "unserved", "e is in no work list"},
		{head + plain + job + list + "work v alertedBy tell { ‸e }\n", "duplicate", "e is already in a work list"},
		{head + plain + "‸" + strings.Replace(plain, "on q", "on plain", 1) + job + list, "duplicate", "queue e is already declared"},
		{with("val e: Int = 1\n") + "‸" + plain + job + list, "duplicate", "e is a val of package t too"},
		{head + plain + strings.Replace(strings.Replace(plain, "effect e", "effect e2", 1), "on q", "on ‸q", 1) + job + "work w alertedBy tell { e, e2, j }\n", "duplicate", "effect e is on q too: a table is one effect's"},
		{head + plain + strings.Replace(strings.Replace(plain, "effect e", "effect e2", 1), "on q", "on ‸public.q", 1) + job + "work w alertedBy tell { e, e2, j }\n", "duplicate", "effect e is on public.q too"},
		{head + plain + job + "work w alertedBy tell { e, j, ‸k }\n", "work", "k is no job or effect"},
		{with("data class Other(val clock: Clock)\nfun into2(tx: Tx, env: Other, v: String) { }\nfun next2(tx: Tx, env: Other): Row? = null\nfun go2(tx: Tx, env: Other, row: Row) { }\nfun gone2(tx: Tx, env: Other, row: Row, why: String) { }\n") +
			plain + "job k {\n    next next2\n    run go2\n    failed gone2\n}\n" + "work w alertedBy tell { e, ‸k }\n", "work", "k's funs take the environment Other, and work w's take Env"},
		{head + plain + job + "‸work w { e, j }\n", "alert", "work w names no alert"},
		{with("fun loud(env: Env, alert: Alert): String = \"\"\n") + plain + job + "work w alertedBy ‸loud { e, j }\n", "alert", "a work list's alert returns Either<E, Unit>"},
		{with("fun inTx(tx: Tx, alert: Alert): Either<String, Unit> = either { }\n") + plain + job + "work w alertedBy ‸inTx { e, j }\n", "alert", "a work list's alert takes the environment there"},
		{with("fun note(tx: Tx, env: Env, why: String): Either<String, Unit> = either { }\n") + plain + job + "work w alertedBy ‸note { e, j }\n", "alert", "a work list's alert takes an Alert there, with import kogo.work.Alert, as fun note(tx: Tx, env: Env, alert: Alert)"},
		{with("fun note(tx: SerializableTx, env: Env, alert: Alert): Either<String, Unit> = either { }\n") + plain + job + "work w alertedBy ‸note { e, j }\n", "tx-kind", "note takes a SerializableTx"},
		{strings.Replace(head, "val clock: Clock", "val since: Int", 1) + plain + job + "‸" + list, "clock", "holds no Clock"},
		{strings.Replace(head, "val clock: Clock", "val clock: Clock, val other: Clock", 1) + plain + job + "‸" + list, "clock", "holds 2 Clocks, clock, other"},
		{with("fun plainSend(env: Env, n: Int): Act<String> = Act.Success(\"x\")\n") + effect("attempts 1", "prepare prep", "act ‸plainSend", "record rec") + job + list,
			"step", "an effect's act is an action fun"},
		{with("action fun other(env: Env, n: String): Act<String> {\n    ring()\n    return Act.Success(n)\n}\n") + effect("attempts 1", "prepare prep", "act ‸other", "record rec") + job + list,
			"step", "other takes a String second, and prepare gives an Int: act takes what prepare gives"},
		{with("fun rec2(tx: Tx, env: Env, row: Row, n: Long): Either<String, Unit> = either { }\n") + effect("attempts 1", "prepare prep", "act send", "record ‸rec2") + job + list,
			"step", "rec2 takes a Long fourth, and act answers an Act<String>: record takes what act answers"},
		{with("fun recO(tx: Tx, env: Env, row: Env, s: String): Either<String, Unit> = either { }\n") + effect("attempts 1", "prepare prep", "act send", "record ‸recO") + job + list,
			"step", "the steps of one queue take one row type"},
		{with("fun into3(tx: Tx, env: Env, v: Int) { }\n") + effect("over values", "enter ‸into3", "attempts 1", "prepare prep", "act send", "record rec") + job + list,
			"step", "into3 takes an Int third, and over lists String"},
		{with("fun prep2(tx: SerializableTx, env: Env, row: Row): Either<String, Int> = either { 1 }\n") + effect("attempts 1", "prepare ‸prep2", "act send", "record rec") + job + list,
			"tx-kind", "prep2 takes a SerializableTx"},
		{with("fun f2(tx: SerializableTx, env: Env, row: Row, why: String) { }\n") + plain + "job j {\n    next next\n    run go\n    failed ‸f2\n}\n" + list,
			"tx-kind", "f2 takes a SerializableTx, and the job's next takes a Tx"},
		// A job's row goes from next's transaction into failed's.
		{with("data class HeldRow(val tx: Tx, val id: Uuid)\nfun nextH(tx: Tx, env: Env): HeldRow? = null\nfun goH(tx: Tx, env: Env, row: HeldRow) { }\nfun goneH(tx: Tx, env: Env, row: HeldRow, why: String) { }\n") +
			plain + "job j {\n    next ‸nextH\n    run goH\n    failed goneH\n}\n" + list, "holds-tx", "nextH answers HeldRow, which holds a transaction, tx, a property of HeldRow: where run panics"},
		// A job's row that fails is written as text, and a handle has none.
		{with("data class Dialled(val clock: Clock, val id: Uuid)\nfun nextD(tx: Tx, env: Env): Dialled? = null\nfun goD(tx: Tx, env: Env, row: Dialled) { }\nfun goneD(tx: Tx, env: Env, row: Dialled, why: String) { }\n") +
			plain + "job j {\n    next ‸nextD\n    run goD\n    failed goneD\n}\n" + list, "handle-text", "nextD answers a Dialled, which has no text, and Dialled's property clock holds a Clock: where run panics"},
		// Nor does prepare hand act its transaction.
		{with("data class Held(val tx: Tx, val n: Int)\nfun prepH(tx: Tx, env: Env, row: Row): Either<String, Held> = either { Held(tx, 1) }\naction fun sendH(env: Env, h: Held): Act<String> {\n    ring()\n    return Act.Success(\"x\")\n}\n") +
			effect("attempts 1", "prepare ‸prepH", "act sendH", "record rec") + job + list, "holds-tx", "prepH answers Held, which holds a transaction, tx, a property of Held: the runner commits prepare's transaction"},
		// act reaches no database: its environment holds no Db.
		{strings.Replace(head, "data class Env(val n: Int, val clock: Clock)", "data class Handles(val db: Db)\ndata class Env(val handles: Handles, val clock: Clock)", 1) +
			effect("attempts 1", "prepare prep", "act ‸send", "record rec") + job + list, "act-db", "send's environment holds a Db, at Env.handles"},
		{head + strings.Replace(plain, "attempts unlimited", "soonest ‸tracking\n    attempts 1", 1) + job + list, "soonest", "q.tracking is a String, and soonest names a timestamptz"},
		{head + strings.Replace(plain, "attempts unlimited", "soonest ‸gone_at\n    attempts 1", 1) + job + list, "soonest", `column "gone_at" does not exist`},
		{head + strings.Replace(plain, "on q", "on ‸plain", 1) + job + list, "effect-table", "an effect's table has the runner's columns"},
		{head + strings.Replace(plain, "on q", "on ‸odd", 1) + job + list, "effect-table", "odd.attempts is a String, and the runner's attempts is an Int"},
		// A due time that may be null is never due: its row would wait unseen.
		{head + strings.Replace(plain, "on q", "on ‸loose", 1) + job + list, "effect-table", "loose.next_attempt_at is an Instant?, and the runner's next_attempt_at is an Instant"},
		// A cause that does not fit would leave its row claimed, and act called again.
		{head + strings.Replace(plain, "on q", "on ‸short", 1) + job + list, "effect-table", "short.last_error is a character varying, and the runner writes a cause of any length there: declare it text"},
		// Two rows of one id are one to the runner.
		{head + strings.Replace(plain, "on q", "on ‸twice", 1) + job + list, "effect-table", "twice has no unique index on id alone"},
		{with("data class Wide(val id: Uuid, val weight: Int)\nfun prepW(tx: Tx, env: Env, row: Wide): Either<String, Int> = either { 1 }\nfun recW(tx: Tx, env: Env, row: Wide, s: String): Either<String, Unit> = either { }\n") +
			"effect e on ‸q {\n    attempts 1\n    prepare prepW\n    act send\n    record recW\n}\n" + job + list, "effect-row", `column "weight" does not exist`},
		{with("fun prepS(tx: Tx, env: Env, row: String): Either<String, Int> = either { 1 }\nfun recS(tx: Tx, env: Env, row: String, s: String): Either<String, Unit> = either { }\n") +
			"effect e on ‸q {\n    attempts 1\n    prepare prepS\n    act send\n    record recS\n}\n" + job + list, "effect-row", "the row is a data class the application declares"},
		// Naming a marked fun is a use of it.
		{with("@RequiresOptIn annotation class Tenant\n@Tenant fun bind(tx: Tx, env: Env, v: String) { }\n") +
			"job j {\n    over values\n    enter ‸bind\n    next next\n    run go\n    failed gone\n}\n" + plain + list, "opt-in", "bind is marked @Tenant"},
	})
}

// What a queue's funs reach, for the printed table: the tables of each
// statement reached from a fun that takes a Tx, through the funs it
// calls, an interface fun's overrides among them; each fun of the
// program that calls ask, marked where a Tx is open; and each that
// calls an action binding, act's own tables left out (doc/work.md,
// "The list of work").
func TestReaches(t *testing.T) {
	src := strings.NewReplacer(
		"package kogo.work\n", "package kogo.http\nexternal class Http\nexternal fun Http.ask(): Int\n---\npackage kogo.work\n",
		"import kogo.time.Clock\n", "import kogo.time.Clock\nimport kogo.http.Http\n",
		"val clock: Clock)", "val clock: Clock, val http: Http)",
		"either { 1 }", "either { look(tx, env) + tx.execute(sql\"@q @parcel:lock\") }",
		"fun rec(tx: Tx, env: Env, row: Row, s: String): Either<String, Unit> = either { }", "fun rec(tx: Tx, env: Env, row: Row, s: String): Either<String, Unit> = either { tx.execute(sql\"@parcel:update\") }",
		"fun bad(tx: Tx, env: Env, row: Row, why: Failure) { }", "fun bad(tx: Tx, env: Env, row: Row, why: Failure) { tx.execute(sql\"@q:update\") }",
		"fun words(tx: Tx, env: Env, row: Row, why: Failure): String? = null", "fun words(tx: Tx, env: Env, row: Row, why: Failure): String? {\n    tx.execute(sql\"@clerk:delete\")\n    return null\n}",
		"    ring()\n", "    ring()\n    env.http.ask()\n",
	).Replace(workHead) + "fun look(tx: Tx, env: Env): Int {\n    STAMPS.forEach { s -> s.stamp(tx) }\n    return tx.execute(sql\"@depot:update\") + env.http.ask()\n}\n" +
		"interface Stamp {\n    fun stamp(tx: Tx)\n}\ndata object Booked : Stamp {\n    override fun stamp(tx: Tx) { tx.execute(sql\"@pallet:insert\") }\n}\nval STAMPS: List<Stamp> = listOf(Booked)\n" +
		"effect e on q {\n    attempts 1\n    prepare prep\n    act send\n    record rec\n    failed bad\n    recovery words\n}\n" +
		"job j {\n    next next\n    run go\n    failed gone\n}\nwork w alertedBy tell { e, j }\n"
	// An alert that takes a Tx writes in each of its list's queues.
	noted := strings.Replace(src, "alertedBy tell", "alertedBy note", 1) + "fun note(tx: Tx, env: Env, alert: Alert): Either<String, Unit> = either { tx.execute(sql\"@desk:insert\") }\n"
	for src, want := range map[string]map[string]string{
		src:   {"e": "[q] [clerk depot pallet parcel q] [parcel] map[t.look:true t.send:false] [t.send]", "j": "[] [] [] map[] []"},
		noted: {"e": "[q] [clerk depot desk pallet parcel q] [parcel] map[t.look:true t.send:false] [t.send]", "j": "[] [desk] [] map[] []"},
	} {
		info, errs := run(t, src)
		if len(errs) > 0 {
			t.Fatalf("%s\n%v", src, errs[0])
		}
		for d, q := range info.Queues {
			if got := fmt.Sprint(q.Reads, q.Writes, q.Locks, q.Asks, q.Acts); got != want[d.Name] {
				t.Errorf("%s reaches %s, want %s", d.Name, got, want[d.Name])
			}
		}
	}
}
