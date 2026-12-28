package check

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Cloud-Limo/kogo/prelude/kogo/work"
	"github.com/Cloud-Limo/kogo/sqlpass"
	"github.com/Cloud-Limo/kogo/syntax"
)

// Workers (spec/18-workers.md). A job and an effect each name
// top-level funs by their part's word, and a work list names the
// queues a worker serves and the fun that alerts.

// A Queue is a job or an effect as the checker read it.
type Queue struct {
	Env      Type             // the environment every fun of the queue takes
	Row      Type             // the row its steps take: what next gives, or the data class read from an effect's table
	Funcs    map[string]*Func // by its part's word
	Prepared Type             // an effect's: what prepare gives and act takes
	Result   Type             // an effect's: the R of act's Act<R>, which record takes
	Value    Type             // what over lists and enter takes; nil where the queue names neither
	Attempts int              // an effect's; 0 for unlimited
	Soonest  string           // an effect's column, or ""
	// Select reads an effect's row from its table, select <columns>
	// from <table>, to which the runner adds where id = $1 for update:
	// built from the row's properties, and checked by Postgres.
	Select       *Query
	SelectText   string
	Serializable bool   // a job's transactions, as next's first parameter says
	Pkg          string // the package that declares it
	// What the queue's funs reach, for the printed table (doc/work.md,
	// "The list of work"): the tables, by Postgres's answer, of each
	// statement reached from a fun that takes a Tx, act left out; and
	// each fun of the program that calls Http.ask, true where a Tx is
	// open, or an action binding, named by its Full. Set once the
	// program has no error.
	Reads, Writes, Locks      []string
	Inserts, Updates, Deletes []string // as Reached's
	Asks                      map[string]bool
	Acts                      []string
}

// A WorkList is a work list as the checker read it.
type WorkList struct {
	Env    Type
	Alert  *Func
	InTx   bool // the alert takes the transaction that fails the row, first
	Queues []*syntax.Queue
}

// The words of an effect and of a job, in the order they run.
var (
	effectWords = []string{"over", "enter", "soonest", "attempts", "prepare", "act", "record", "failed", "recovery"}
	jobWords    = []string{"over", "enter", "next", "run", "failed", "recovery"}
)

// queueVals declares each queue's name as a val of its package, before
// imports are read, since a file may import one as any val: a
// Queue<Env>, which a test hands to serve (spec/18-workers.md 18.1).
// works gives it its type, and refuses one whose name a val has.
func (c *checker) queueVals(program []*syntax.File) {
	for _, f := range program {
		p := c.pkgOf(f.Package.Name)
		for _, d := range f.Queues {
			if p.vals[d.Name] == nil {
				p.vals[d.Name] = &Var{Kind: Global, Name: d.Name, Type: unknown, Decl: d, vis: vis{Pkg: p.name, file: f}}
			}
		}
	}
}

// works checks the job and effect forms and the work lists. A list
// names a queue by its name alone, which is unique across the
// program, so a list may name a queue of another package.
func (c *checker) works(program []*syntax.File) {
	errs := len(c.errs)
	queues, tables := map[string]*syntax.Queue{}, map[string]string{} // by name; and by table, the effect on it
	for _, f := range program {
		c.enter(f, c.pkgOf(f.Package.Name))
		for _, d := range f.Queues {
			if queues[d.Name] != nil {
				c.errorf(d, "duplicate", "queue %s is already declared: a work list names a queue by its name alone, so rename one (spec/18-workers.md 18.1)", d.Name)
				continue
			}
			queues[d.Name] = d
			if c.pkgs["kogo.work"] == nil {
				c.errorf(d, "work", "the prelude has no kogo.work")
				continue
			}
			if d.Effect {
				// One key text for every effect, <table>-<id>, and one
				// worker a queue: a second effect would share both.
				// The key drops the schema, as the runner's does.
				table := d.Table.Name[strings.LastIndexByte(d.Table.Name, '.')+1:]
				if other := tables[table]; other != "" {
					c.errorf(d.Table, "duplicate", "effect %s is on %s too: a table is one effect's, since the runner claims its rows by its own rule and keys each by the table's name and the row's id; give %s a table of its own", other, d.Table.Name, d.Name)
					continue
				}
				tables[table] = d.Name
			}
			c.info.Queues[d] = c.queue(d)
			if v := c.pkg.vals[d.Name]; v.Decl != d {
				c.errorf(d, "duplicate", "%s is a val of package %s too, and a queue's name is a value, which a test hands to serve: rename one", d.Name, c.pkg.name)
			} else if q, kind := c.info.Queues[d], c.pkgs["kogo.work"].types["Queue"]; q != nil && q.Env != nil && kind != nil {
				v.Type = &Named{kind, []Type{q.Env}}
				c.info.Vars[d] = []*Var{v}
			}
		}
	}
	listed := map[*syntax.Queue]bool{}
	for _, f := range program {
		c.enter(f, c.pkgOf(f.Package.Name))
		for _, d := range f.Works {
			l := &WorkList{}
			c.info.Works[d] = l
			if d.Alert == nil {
				c.errorf(d, "alert", "work %s names no alert: write work %s alertedBy <alert>, a fun or an action fun that takes the environment and an Alert and tells someone a row failed for good, or a fun that takes a Tx before them and writes a row that does; one that wants silence names a fun that does nothing", d.Name, d.Name)
			} else if f := c.alert(d.Alert); f != nil {
				if e := c.either(f.Result); e == nil || !is(f.Result.(*Named).Args[1], tUnit) {
					c.errorf(d.Alert, "alert", "%s returns %s: a work list's alert returns Either<E, Unit>, its own failure or nothing, which the runner logs", d.Alert.Name, f.Result)
				}
				l.Alert, l.InTx, l.Env = f, len(f.Params) == 3, f.Params[len(f.Params)-2].Type
			}
			for _, id := range d.Queues {
				q := queues[id.Name]
				switch info := c.info.Queues[q]; {
				case q == nil:
					c.errorf(id, "work", "%s is no job or effect: a work list names queues, each declared as job %s { ... } or effect %s on <table> { ... }", id.Name, id.Name, id.Name)
				case listed[q]:
					c.errorf(id, "duplicate", "%s is already in a work list: a queue has one worker, so name it once", id.Name)
				default:
					listed[q] = true
					l.Queues = append(l.Queues, q)
					switch {
					case info == nil: // refused already
					case l.Env == nil:
						l.Env = info.Env
					case !same(info.Env, l.Env):
						c.errorf(id, "work", "%s's funs take the environment %s, and work %s's take %s: a list's queues and its alert take one environment type", id.Name, info.Env, d.Name, l.Env)
					}
				}
			}
			if l.Env != nil {
				c.oneClock(d, l.Env)
				if len(c.errs) == errs { // a queue's act-db says it first
					c.envHolds(d, "work "+d.Name, l.Env)
				}
			}
		}
	}
	for _, f := range program {
		c.enter(f, c.pkgOf(f.Package.Name))
		for _, d := range f.Queues {
			if !listed[d] && queues[d.Name] == d && c.info.Queues[d] != nil {
				c.errorf(d, "unserved", "%s is in no work list, so no worker would serve its rows: add it to a list, as work daemon alertedBy <alert> { %s }", d.Name, d.Name)
			}
		}
	}
}

// alert finds the fun a work list's alertedBy names: one that takes
// the environment and an Alert, called after the commit that fails the
// row, or a Tx before them, that transaction.
func (c *checker) alert(id *syntax.Ident) *Func {
	const what, as = "a work list's alert", "env: Env, alert: Alert): Either<E, Unit>"
	if fs := c.funcs(id.Name); len(fs) != 1 || len(fs[0].Params) != 3 {
		return c.part(id, "alert", what, as, "env", "Alert")
	}
	f := c.part(id, "alert", what, "tx: Tx, "+as, "tx", "env", "Alert")
	if f != nil && c.serializable(f.Params[0].Type) {
		c.errorf(id, "tx-kind", "%s takes a SerializableTx: the runner calls %s in the transaction that fails a row, which is an effect's at READ COMMITTED, so take a Tx", id.Name, what)
		return nil
	}
	return f
}

// A Reached is what funs reach, for the printed table (spec/15-operations.md
// 15.8): the tables, by Postgres's answer, of each statement reached;
// and each fun of the program that calls Http.ask, true where a Tx is
// open, or an action binding, named by its Full.
// PerRow holds those of the tables that are read, written or locked
// from inside a loop (again).
type Reached struct {
	Reads, Writes, Locks []string
	// Writes by Postgres's own verb: Info.Guards has what guards each.
	Inserts, Updates, Deletes []string
	PerRow                    []string
	Asks                      map[string]bool
	Acts                      []string
}

// reaches sets what each queue's funs reach, each operation, its
// gate and its list's check, and each command. It reads every body,
// so it runs after them.
func (c *checker) reaches(program []*syntax.File) {
	mine := map[*syntax.File]bool{}
	for _, f := range program {
		mine[f] = true
	}
	alerts := map[*syntax.Queue]*Func{} // by queue, the alert that writes in its transaction
	for _, l := range c.info.Works {
		for _, d := range l.Queues {
			if l.InTx {
				alerts[d] = l.Alert
			}
		}
	}
	for d, q := range c.info.Queues {
		if q == nil {
			continue
		}
		var r Reached
		if f := alerts[d]; f != nil {
			c.collect(&r, f, true, true, mine)
		}
		for word, f := range q.Funcs {
			c.collect(&r, f, word != "act", word != "act", mine)
		}
		q.Reads, q.Writes, q.Locks, q.Asks, q.Acts = r.Reads, r.Writes, r.Locks, r.Asks, r.Acts
		q.Inserts, q.Updates, q.Deletes = r.Inserts, r.Updates, r.Deletes
	}
	for _, l := range c.info.APIs {
		if l.Check != nil {
			var r Reached
			c.collect(&r, l.Check, true, true, mine)
			l.CheckReads = r.Reads
		}
		// Gated work runs in its gate's transaction, but for an action
		// fun's; an ungated operation in the one its first parameter
		// names, and on a Db in none of its own.
		for _, op := range l.Ops {
			c.collect(&op.Reached, op.Func, op.Gate != nil && !op.Func.Action || op.Tx, true, mine)
			if op.Gate != nil {
				c.collect(&op.GateReached, op.Gate, true, true, mine)
			}
		}
	}
	for _, l := range c.info.Commands {
		for _, cmd := range l.Commands {
			c.collect(&cmd.Reached, cmd.Func, false, true, mine)
		}
	}
}

// collect adds to r what f reaches: the tables of each statement where
// tables is set, and each call to ask, in a transaction where inTx is
// set or the fun that asks takes a Tx.
func (c *checker) collect(r *Reached, f *Func, inTx, tables bool, mine map[*syntax.File]bool) {
	if r.Asks == nil {
		r.Asks = map[string]bool{}
	}
	add := func(list *[]string, name string) {
		if !slices.Contains(*list, name) {
			*list = append(*list, name)
		}
	}
	perRow := func(lit *syntax.SQL) {
		if st := c.info.SQL[lit]; tables && st != nil && st.Stmt != nil {
			for _, t := range st.Stmt.Tables {
				if t.Reads || len(t.Needs) > 0 {
					add(&r.PerRow, t.Name)
				}
			}
		}
	}
	looped := map[Object]bool{}
	c.walk(f, map[Object]bool{}, func(o Object) {
		lits, objs := c.again(o)
		for _, lit := range lits {
			perRow(lit)
		}
		for _, g := range objs {
			c.walk(g, looped, func(o Object) {
				for _, s := range c.stmts[o] {
					perRow(s.lit)
				}
			})
		}
		for _, s := range c.stmts[o] {
			if st := c.info.SQL[s.lit]; tables && st != nil && st.Stmt != nil {
				for _, t := range st.Stmt.Tables {
					if t.Reads {
						add(&r.Reads, t.Name)
					}
					for _, need := range t.Needs {
						if need == "lock" {
							add(&r.Locks, t.Name)
							continue
						}
						add(&r.Writes, t.Name)
						add(map[string]*[]string{"insert": &r.Inserts, "update": &r.Updates, "delete": &r.Deletes}[need], t.Name)
						if c.info.Guards[t.Name] == nil {
							c.info.Guards[t.Name] = map[string][]string{}
						}
						c.info.Guards[t.Name][need] = t.Guards(need)
					}
				}
			}
		}
		f, _ := o.(*Func)
		if f == nil || !mine[f.file] {
			return
		}
		name := f.Full()
		for _, g := range c.reads[o] {
			switch g, _ := g.(*Func); {
			case g == nil || !g.External:
			case g.Action:
				add(&r.Acts, name)
			case g.Pkg == "kogo.http" && g.Name == "ask":
				r.Asks[name] = r.Asks[name] || inTx || slices.ContainsFunc(f.Params, func(p *Var) bool { return c.isTx(p.Type) })
			}
		}
	})
	for _, list := range [][]string{r.Reads, r.Writes, r.Inserts, r.Updates, r.Deletes, r.Locks, r.PerRow, r.Acts} {
		slices.Sort(list)
	}
}

// again gives what the fun o runs once a row: the sql literals, and
// the funs and vals referred to, inside a for's or a while's body, a
// while's condition, or a lambda or a ::fun given to a binding that
// runs it for each element (eachElement).
func (c *checker) again(o Object) (lits []*syntax.SQL, objs []Object) {
	f, _ := o.(*Func)
	if f == nil || f.Decl == nil {
		return nil, nil
	}
	inside := func(n syntax.Node) {
		if lit, ok := n.(*syntax.SQL); ok {
			lits = append(lits, lit)
		}
		if used := c.info.Uses[n]; used != nil {
			objs = append(objs, used)
		}
	}
	syntax.Walk(f.Decl, func(n syntax.Node) {
		switch n := n.(type) {
		case *syntax.For:
			syntax.Walk(n.Body, inside)
		case *syntax.While:
			syntax.Walk(n.Cond, inside)
			syntax.Walk(n.Body, inside)
		case *syntax.Call:
			if call := c.info.Calls[n]; call != nil && c.eachElement(call.Func) {
				for _, a := range n.Args {
					switch a.Value.(type) {
					case *syntax.Lambda, *syntax.FuncRef:
						syntax.Walk(a.Value, inside)
					}
				}
			}
		}
	})
	return lits, objs
}

// eachElement reports whether f runs the function it is given once for
// each element of its receiver: a binding on a List, a Set, a Map or a
// String, as map and forEach. A function it hands nothing, as
// ifEmpty's, runs once at most.
func (c *checker) eachElement(f *Func) bool {
	if f == nil || !f.External {
		return false
	}
	n, _ := f.Receiver.(*Named)
	if n == nil || n.Decl.Pkg != "kogo" || !slices.Contains([]string{"List", "Set", "Map", "String"}, n.Decl.Name) {
		return false
	}
	return slices.ContainsFunc(f.Params, func(p *Var) bool {
		fn, _ := p.Type.(*FuncType)
		return fn != nil && len(fn.Params) > 0
	})
}

// walk calls visit once with each object reached from o, o first:
// through the funs and vals each refers to, and through every override
// of an interface's fun it calls (overrides). The gate's refusal and
// the printed table read it alike.
func (c *checker) walk(o Object, seen map[Object]bool, visit func(Object)) {
	if seen[o] {
		return
	}
	seen[o] = true
	visit(o)
	for _, r := range c.reads[o] {
		c.walk(r, seen, visit)
	}
	if m, _ := o.(*Func); m != nil && m.Kind == Method {
		for _, g := range c.overrides(m) {
			c.walk(g, seen, visit)
		}
	}
}

// overrides gives each override of the interface fun m, in the
// types that implement its interface: a call of m may run any.
func (c *checker) overrides(m *Func) []*Func {
	var fs []*Func
	for _, k := range slices.Sorted(maps.Keys(c.pkgs)) {
		for _, td := range c.pkgs[k].types {
			if slices.ContainsFunc(td.Supers, func(s *Named) bool { return s.Decl == m.Owner }) {
				for _, f := range td.Methods {
					if f.Name == m.Name {
						fs = append(fs, f)
					}
				}
			}
		}
	}
	return fs
}

// oneClock holds a work list's environment to one property of type
// Clock, which the runner reads the time from.
func (c *checker) oneClock(d *syntax.Work, env Type) {
	n, _ := env.(*Named)
	if n == nil {
		return
	}
	var clocks []string
	for _, p := range n.Decl.Props {
		if t := named(p.Type); t != nil && t.Pkg == "kogo.time" && t.Name == "Clock" && p.Type == nonNull(p.Type) {
			clocks = append(clocks, p.Name)
		}
	}
	switch len(clocks) {
	case 1:
	case 0:
		c.errorf(d, "clock", "work %s's environment %s holds no Clock, and the runner reads the time from the environment's one: give %s a property of type Clock (spec/18-workers.md 18.1)", d.Name, env, env)
	default:
		c.errorf(d, "clock", "work %s's environment %s holds %d Clocks, %s, and the runner reads the time from one: keep one, so that the runner and the queues tell a row's time by the same clock (spec/18-workers.md 18.1)", d.Name, env, len(clocks), strings.Join(clocks, ", "))
	}
}

// part finds the one top-level fun that a job, an effect or a work
// list names at id for word, and checks its parameters: kinds are tx,
// env, a type of kogo.work by its name, or "" for any type. It gives
// nil where it reports an error. Naming a marked fun is a use of it,
// which the file must opt in to, as it would to call it.
func (c *checker) part(id *syntax.Ident, word, what, as string, kinds ...string) *Func {
	code := "step"
	if word == "alert" {
		code = "alert"
	}
	var fs []*Func
	for _, f := range c.funcs(id.Name) {
		if f.Kind == Fun && f.Receiver == nil {
			fs = append(fs, f)
		}
	}
	if len(fs) != 1 {
		c.errorf(id, code, "%s is not one top-level fun in scope (%d are): %s is a fun declared in a file, with no receiver, as fun %s(%s", id.Name, len(fs), what, id.Name, as)
		return nil
	}
	f, errs := fs[0], len(c.errs)
	c.info.Uses[id] = f
	c.demand(id, f.Name, f.vis)
	if len(f.TypeParams) > 0 {
		c.errorf(id, code, "%s has type parameters: %s has none, so write its types out", id.Name, what)
	}
	if len(f.Params) != len(kinds) {
		c.errorf(id, code, "%s takes %d parameters: %s takes %d, as fun %s(%s", id.Name, len(f.Params), what, len(kinds), id.Name, as)
		return nil
	}
	for i, kind := range kinds {
		t := f.Params[i].Type
		d := named(t)
		switch {
		case t == unknown || kind == "":
		case kind == "tx" && !c.isTx(t):
			c.errorf(id, code, "%s takes a %s as parameter %d: %s takes a Tx there, the transaction the runner calls it in, as fun %s(%s", id.Name, t, i+1, what, id.Name, as)
		case kind == "env" && (d == nil || d.Kind != "data class"):
			c.errorf(id, code, "%s takes a %s as parameter %d: %s takes the environment there, a data class of the application's, as fun %s(%s", id.Name, t, i+1, what, id.Name, as)
		case kind != "tx" && kind != "env" && (d == nil || d.Pkg != "kogo.work" || d.Name != kind):
			c.errorf(id, code, "%s takes a %s as parameter %d: %s takes a %s there, with import kogo.work.%s, as fun %s(%s", id.Name, t, i+1, what, kind, kind, id.Name, as)
		}
	}
	if len(c.errs) > errs {
		return nil
	}
	return f
}

// queue checks a job or an effect: its words and their order, each
// fun's shape, and that what one step gives is what the next takes.
func (c *checker) queue(d *syntax.Queue) *Queue {
	q := &Queue{Funcs: map[string]*Func{}, Pkg: c.pkg.name}
	kind, a, words := "job", "a", jobWords
	if d.Effect {
		kind, a, words = "effect", "an", effectWords
	}
	parts, last, errs := map[string]*syntax.Part{}, -1, len(c.errs)
	for _, p := range d.Parts {
		i := slices.Index(words, p.Word)
		switch {
		case i < 0:
			c.errorf(p, "queue-part", "%s is no part of %s %s: its parts are %s, one a line", p.Word, a, kind, strings.Join(words, ", "))
		case parts[p.Word] != nil:
			c.errorf(p, "queue-part", "%s %s states %s twice: state it once", kind, d.Name, p.Word)
		case i < last:
			c.errorf(p, "part-order", "%s comes before %s: %s %s's parts stand in the order they run, %s", p.Word, words[last], a, kind, strings.Join(words, ", "))
		default:
			last = i
		}
		parts[p.Word] = p
	}
	need := func(word, why string) {
		if parts[word] == nil {
			c.errorf(d, "queue-part", "%s %s states no %s: %s", kind, d.Name, word, why)
		}
	}
	if d.Effect {
		need("attempts", "every effect says how many times the runner offers a row, as attempts 1, or attempts unlimited; there is no default")
		need("prepare", "it reads the row and gives what act takes, or refuses")
		need("act", "it is the effect's one outside write")
		need("record", "it writes the result of act")
	} else {
		need("next", "it claims one owed row, or none")
		need("run", "it does the row's work in next's transaction")
		need("failed", "it marks a row whose run panicked so that next no longer finds it; without it the row is claimed again on every pass")
	}
	// over and enter: two lines, first in the block, both or neither.
	if o, e := parts["over"], parts["enter"]; (o == nil) != (e == nil) {
		c.errorf(cmp.Or(o, e), "queue-part", "%s %s states %s alone: a queue states over and enter together, the values it is served for and how a transaction enters one, or neither", kind, d.Name, cmp.Or(o, e).Word)
	}
	if len(c.errs) > errs {
		return nil
	}
	env := func(id *syntax.Ident, f *Func, at int) {
		if t := f.Params[at].Type; q.Env == nil {
			q.Env = t
		} else if !same(t, q.Env) {
			c.errorf(id, "step", "%s takes the environment %s, and %s %s's other funs take %s: the funs of one queue take one environment type", id.Name, t, kind, d.Name, q.Env)
		}
	}
	// row holds each step to the one row type.
	row := func(id *syntax.Ident, t Type) {
		if q.Row == nil {
			q.Row = t
		} else if !same(t, q.Row) {
			c.errorf(id, "step", "%s takes the row as a %s, and %s %s's other steps as a %s: the steps of one queue take one row type", id.Name, t, kind, d.Name, q.Row)
		}
	}
	fun := func(word, what, as string, kinds ...string) *Func {
		p := parts[word]
		if p == nil {
			return nil
		}
		f := c.part(p.Name, word, what, as, kinds...)
		if f != nil {
			q.Funcs[word] = f
			env(p.Name, f, slices.Index(kinds, "env"))
			// The runner opens an effect's transactions at READ
			// COMMITTED, and a job's as its next says.
			if serializable := kinds[0] == "tx" && c.serializable(f.Params[0].Type); serializable && d.Effect {
				c.errorf(p.Name, "tx-kind", "%s takes a SerializableTx: the runner calls %s in a transaction at READ COMMITTED, so take a Tx and lock what it reads", f.Name, what)
				return nil
			} else if serializable && word != "next" && !q.Serializable {
				c.errorf(p.Name, "tx-kind", "%s takes a SerializableTx, and the job's next takes a Tx: the runner opens a job's transactions as its next's first parameter says, so take a Tx, or have next take a SerializableTx", f.Name)
				return nil
			}
		}
		return f
	}
	gives := func(word string, f *Func, want Type, as string) {
		if f != nil && !same(f.Result, want) {
			c.errorf(parts[word].Name, "step", "%s returns %s: %s returns %s", parts[word].Name.Name, f.Result, as, want)
		}
	}
	words2 := nullable(tString)
	if f := fun("over", "a queue's over", "tx: Tx, env: Env): List<Value>", "tx", "env"); f != nil {
		if n, ok := f.Result.(*Named); ok && n.Decl == c.prelude("List") {
			q.Value = n.Args[0]
		} else {
			c.errorf(parts["over"].Name, "step", "%s returns %s: a queue's over returns the values the queue is served for in turn, a List", f.Name, f.Result)
		}
	}
	if f := fun("enter", "a queue's enter", "tx: Tx, env: Env, value: Value)", "tx", "env", ""); f != nil {
		if q.Value != nil && !same(f.Params[2].Type, q.Value) {
			c.errorf(parts["enter"].Name, "step", "%s takes a %s third, and over lists %s: enter takes one value of over's", f.Name, f.Params[2].Type, q.Value)
		}
		gives("enter", f, tUnit, "a queue's enter")
	}
	if !d.Effect {
		if f := fun("next", "a job's next", "tx: Tx, env: Env): Row?", "tx", "env"); f != nil {
			if _, null := f.Result.(*Nullable); !null {
				c.errorf(parts["next"].Name, "step", "%s returns %s: a job's next returns its row or null, as Row?, with null where no row is owed", f.Name, f.Result)
			}
			q.Row, q.Serializable = nonNull(f.Result), c.serializable(f.Params[0].Type)
			before := len(c.errs)
			c.outlives(parts["next"].Name, "holds-tx", f.Name+" answers", q.Row,
				"where run panics the runner rolls next's transaction back and hands the row to failed in another, so give the row's facts and not the transaction")
			if name, held, ok := c.holdsHandle(q.Row); ok && len(c.errs) == before {
				c.errorf(parts["next"].Name, "handle-text", "%s answers a %s, which has no text%s: where run panics the runner writes the row as text, so give the row's facts, and take the %s from the environment", f.Name, q.Row, held, name)
			}
		}
		if f := fun("run", "a job's run", "tx: Tx, env: Env, row: Row)", "tx", "env", ""); f != nil {
			row(parts["run"].Name, f.Params[2].Type)
			gives("run", f, tUnit, "a job's run")
		}
		if f := fun("failed", "a job's failed", "tx: Tx, env: Env, row: Row, why: String)", "tx", "env", "", ""); f != nil {
			row(parts["failed"].Name, f.Params[2].Type)
			if !is(f.Params[3].Type, tString) {
				c.errorf(parts["failed"].Name, "step", "%s takes a %s fourth: a job's failed takes why its run panicked, a String", f.Name, f.Params[3].Type)
			}
			gives("failed", f, tUnit, "a job's failed")
		}
		if f := fun("recovery", "a job's recovery", "tx: Tx, env: Env, row: Row, why: String): String?", "tx", "env", "", ""); f != nil {
			row(parts["recovery"].Name, f.Params[2].Type)
			gives("recovery", f, words2, "a job's recovery")
		}
	} else {
		q.Attempts = parts["attempts"].Attempts
		if f := fun("prepare", "an effect's prepare", "tx: Tx, env: Env, row: Row): Either<String, Prepared>", "tx", "env", ""); f != nil {
			row(parts["prepare"].Name, f.Params[2].Type)
			if e := c.either(f.Result); e == nil || !is(e, tString) {
				c.errorf(parts["prepare"].Name, "step", "%s returns %s: an effect's prepare returns Either<String, Prepared>, a refusal in words or what act takes", f.Name, f.Result)
			} else {
				q.Prepared = f.Result.(*Named).Args[1]
				c.outlives(parts["prepare"].Name, "holds-tx", f.Name+" answers", q.Prepared,
					"the runner commits prepare's transaction before it calls act, which runs with none open, so give act the facts it needs and not the transaction")
			}
		}
		if f := fun("act", "an effect's act", "env: Env, prepared: Prepared): Act<Result>", "env", ""); f != nil {
			id := parts["act"].Name
			if path := c.reachesDb(f.Params[0].Type, map[*TypeDecl]bool{}); path != "" {
				c.errorf(id, "act-db", "%s's environment holds a Db, at %s: an effect's act reaches no database, so that prepare and record are the effect's only writes there; keep the Db out of the environment", f.Name, path)
			}
			if !f.Action {
				c.errorf(id, "step", "%s is a fun, and an effect's act is an action fun: it is the one place a worker acts, with no transaction open", f.Name)
			}
			if q.Prepared != nil && !same(f.Params[1].Type, q.Prepared) {
				c.errorf(id, "step", "%s takes a %s second, and prepare gives a %s: act takes what prepare gives", f.Name, f.Params[1].Type, q.Prepared)
			}
			if n := named(f.Result); n == nil || n.Pkg != "kogo.work" || n.Name != "Act" {
				c.errorf(id, "step", "%s returns %s: an effect's act returns Act<Result>, with import kogo.work.Act: Success with its result, Declined, NotMade, NotYet or Unknown", f.Name, f.Result)
			} else {
				q.Result = f.Result.(*Named).Args[0]
			}
		}
		if f := fun("record", "an effect's record", "tx: Tx, env: Env, row: Row, result: Result): Either<String, Unit>", "tx", "env", "", ""); f != nil {
			id := parts["record"].Name
			row(id, f.Params[2].Type)
			if q.Result != nil && !same(f.Params[3].Type, q.Result) {
				c.errorf(id, "step", "%s takes a %s fourth, and act answers an Act<%s>: record takes what act answers", f.Name, f.Params[3].Type, q.Result)
			}
			gives("record", f, &Named{c.prelude("Either"), []Type{tString, tUnit}}, "an effect's record")
		}
		if f := fun("failed", "an effect's failed", "tx: Tx, env: Env, row: Row, why: Failure)", "tx", "env", "", "Failure"); f != nil {
			row(parts["failed"].Name, f.Params[2].Type)
			gives("failed", f, tUnit, "an effect's failed")
		}
		if f := fun("recovery", "an effect's recovery", "tx: Tx, env: Env, row: Row, why: Failure): String?", "tx", "env", "", "Failure"); f != nil {
			row(parts["recovery"].Name, f.Params[2].Type)
			gives("recovery", f, words2, "an effect's recovery")
		}
		if s := parts["soonest"]; s != nil {
			q.Soonest = s.Name.Name
		}
		if len(c.errs) == errs {
			c.table(d, q, parts["soonest"])
		}
	}
	if len(c.errs) > errs {
		return nil
	}
	return q
}

// reachesDb gives the path to a Db or a Tx that a value of the type t
// holds in a property, or "" where it holds none.
func (c *checker) reachesDb(t Type, seen map[*TypeDecl]bool) string {
	n, _ := nonNull(t).(*Named)
	if n == nil || seen[n.Decl] {
		return ""
	}
	seen[n.Decl] = true
	if n.Decl == c.prelude("Db") || c.isTx(n) {
		return n.Decl.Name
	}
	for _, a := range n.Args {
		if path := c.reachesDb(a, seen); path != "" {
			return path
		}
	}
	if n.Decl.Kind == "data class" {
		for _, p := range n.Decl.Props {
			if path := c.reachesDb(p.Type, seen); path != "" {
				return n.Decl.Name + "." + p.Name
			}
		}
	}
	return ""
}

// table checks an effect's table by Postgres's answer: it has the
// runner's columns, work.Columns, and one row an id, soonest names a
// timestamptz of it, and the row's properties are its columns. Each is
// a statement the SQL pass prepares and never runs.
func (c *checker) table(d *syntax.Queue, q *Queue, soonest *syntax.Part) {
	table := d.Table.Name
	// asked gives the signature of a select of cols from the table, or
	// nil with the fault reported at at.
	asked := func(at syntax.Node, code, cols, what string) (*syntax.SQL, *sqlpass.Statement) {
		lit := &syntax.SQL{Pos: at.At(), Call: "querySingle", Text: "select " + cols + " from " + table, TextPos: at.At()}
		if c.signer == nil {
			c.errorf(at, "sql-check", "there is no database to check effect %s's table against", d.Name)
			return nil, nil
		}
		st, err := c.signer(lit)
		var fault *sqlpass.Error
		if errors.As(err, &fault) {
			c.errorf(at, code, "%s: Postgres refuses select %s from %s: %s", what, cols, table, fault.Message)
			return nil, nil
		} else if err != nil {
			c.errorf(at, "sql-check", "effect %s's table could not be checked: %v", d.Name, err)
			return nil, nil
		}
		return lit, st
	}
	var names []string
	for _, col := range work.Columns {
		names = append(names, col[0])
	}
	if _, st := asked(d.Table, "effect-table", strings.Join(names, ", "), fmt.Sprintf("an effect's table has the runner's columns, %s", strings.Join(names, ", "))); st != nil {
		for i, col := range st.Columns[:min(len(st.Columns), len(work.Columns))] {
			want, null := strings.CutSuffix(work.Columns[i][1], "?")
			got := col.Type.String()
			if col.Nullable {
				got += "?"
			}
			// A column the runner sets to null must take one, and one it
			// compares must hold a value, or its rows are never claimed.
			if want != "" && (col.Type.Name != want || col.Type.List || col.Nullable != null) || want == "" && col.Nullable {
				c.errorf(d.Table, "effect-table", "%s.%s is a %s, and the runner's %s is a %s: an effect's table declares it so, not null where there is no ?", table, col.Name, got, col.Name, cmp.Or(work.Columns[i][1], "column that is not null"))
			} else if col.Name == "last_error" && col.Postgres != "text" { // a cause that does not fit could not fail its row
				c.errorf(d.Table, "effect-table", "%s.last_error is a %s, and the runner writes a cause of any length there: declare it text, not a varchar(n), a char(n) or a domain", table, col.Postgres)
			}
		}
		if !slices.ContainsFunc(st.Tables, func(t sqlpass.Table) bool { return slices.Contains(t.Unique, "id") }) {
			c.errorf(d.Table, "effect-table", "%s has no unique index on id alone, and the runner claims, records and fails a row by its id: make id its primary key, or create unique index on %s (id), with no where", table, table)
		}
	}
	if soonest != nil {
		if _, st := asked(soonest.Name, "soonest", soonest.Name.Name, "soonest names a column of the effect's table"); st != nil && len(st.Columns) == 1 && (st.Columns[0].Type.Name != "Instant" || st.Columns[0].Type.List) {
			c.errorf(soonest.Name, "soonest", "%s.%s is a %s, and soonest names a timestamptz: rows with a time there go first, the soonest first", table, soonest.Name.Name, st.Columns[0].Type)
		}
	}
	cls := dataClass(q.Row)
	if cls == nil || q.Row != nonNull(q.Row) {
		c.errorf(d.Table, "effect-row", "effect %s's steps take the row as a %s: the row is a data class the application declares, whose properties are columns of %s, which the runner reads by id and locks", d.Name, q.Row, table)
		return
	}
	var cols []string
	for _, p := range cls.Decl.Props {
		cols = append(cols, Snake(p.Name))
	}
	if lit, st := asked(d.Table, "effect-row", strings.Join(cols, ", "), fmt.Sprintf("the properties of %s, the row effect %s's steps take, are plain columns of its table", q.Row, d.Name)); st != nil {
		q.Select, q.SelectText = &Query{Stmt: st, Row: q.Row, Args: []syntax.Expr{}}, lit.Text
		c.row(lit, q.Select)
	}
}
