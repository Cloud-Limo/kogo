package check

import (
	"fmt"
	"maps"
	"slices"

	"github.com/Cloud-Limo/kogo/syntax"
)

// The rules of kogo.table's handles (spec.md 7.2; prelude/table.kg).

// tableHandles are kogo.table's three, as handles names them.
var tableHandles = []string{"table.Table", "table.Pile", "table.Cell"}

// holdsTable gives the name of the kogo.table handle that t is or holds
// and the clause that says where, as holdsPrelude does; or "".
func (c *checker) holdsTable(t Type) (name, held string) {
	if t == nil {
		return "", ""
	}
	for _, h := range tableHandles {
		if name, held, ok := c.holdsPrelude(t, h); ok {
			return name, held
		}
	}
	return "", ""
}

// keptEnv and keptTable refuse a table held where it outlives one request: a
// top-level val, or an environment, as what names. An environment's
// properties are read once they have their types.
func (c *checker) keptEnv(at syntax.Node, t Type) {
	c.later(&c.bodies, func() { c.keptTable(at, t, "this environment") })
}

func (c *checker) keptTable(at syntax.Node, t Type, what string) {
	if name, held := c.holdsTable(t); name != "" {
		c.errorf(at, "table-kept", "%s is a %s%s: it outlives one request, and two requests at once would write one Go map, which takes no lock, so make the %s in a fun and pass it (spec.md 7.2)", what, t, held, name)
	}
}

// tableKey refuses a Table, in t or in its type arguments, whose key
// Go's map would not hash as Kotlin's equals compares it. A call's type
// is checked, so a generic fun's Table is checked where it is called;
// and one a generic fun keeps to itself is checked by keyCalls.
func (c *checker) tableKey(at syntax.Node, t Type) {
	switch t := t.(type) {
	case *Nullable:
		c.tableKey(at, t.Elem)
	case *FuncType:
		for _, p := range t.Params {
			c.tableKey(at, p)
		}
		c.tableKey(at, t.Result)
	case *Named:
		for _, a := range t.Args {
			c.tableKey(at, a)
		}
		if p := c.pkgs["kogo.table"]; len(t.Args) != 2 || p == nil || t.Decl != p.types["Table"] {
			return
		}
		c.key(at, t.Args[0])
	}
}

// key refuses k, a Table's key at at, where it is no key, once
// keyParam has noted a type parameter.
func (c *checker) key(at syntax.Node, k Type) {
	if !c.keyParam(k) {
		return
	} else if no, why := c.keyRefusal(k, nil); no {
		c.keyRefused[at] = true
		c.errorf(at, "table-key", "%s, and %s is none%s (spec.md 7.2): key it by one, such as a number given to each", keyRule, k, why)
	}
}

// keyParam notes k, where it is a type parameter of the fun being
// read, as keying a Table in its body, for keyCalls, and tells whether
// k is a type to check as a key. A Table of a data class key is read
// by funs of its own in Go, so a generic fun that only reads or puts
// to a Table handed in keys it too (tableKeyed).
func (c *checker) keyParam(k Type) bool {
	p, ok := k.(*TypeParam)
	if f, inFun := c.owner.(*Func); ok && inFun && c.keyed[p] == "" {
		c.keyed[p] = f.Name // the fun's caller names K: keyCalls
	}
	return !ok
}

// tableKeyed notes the type parameter that keys the Table a call of
// kogo.table's reads or writes, as keyParam does, and refuses its key
// where that holds the fun's type parameter, as Wrap<K>, which Go
// cannot hash; any other key was checked where its Table's type was.
func (c *checker) tableKeyed(at syntax.Node, call *Call) {
	if call.Func.Pkg != "kogo.table" || call.Func.Receiver == nil || len(call.TypeArgs) != 2 {
		return
	}
	k := call.TypeArgs[0]
	if f, ok := c.owner.(*Func); c.keyParam(k) && ok && slices.ContainsFunc(f.TypeParams, func(p *TypeParam) bool { return mentions(k, p) }) {
		c.key(at, k)
	}
}

// keyDepth is how deep in data classes a key's property is looked for.
const keyDepth = 8

// keyRule is what a Table's key may be, as keyRefusal has it.
const keyRule = "a Table's key is a String, an Int, a Long, a Uuid, an enum, or a data class whose every property is one"

// keyRefusal tells whether a Table may not be keyed by k, the one
// place that says what a key may be, and why: for a data class, its
// first property that is no key, and what that is. Go's == on each
// key compares as Kotlin's equals does. seen holds the data
// classes the property is in, so one that holds itself ends, and
// keyDepth ends one that holds itself in a growing type, as
// data class B<T>(val x: B<B<T>>).
func (c *checker) keyRefusal(k Type, seen []string) (no bool, why string) {
	n, ok := k.(*Named)
	switch {
	case len(seen) == keyDepth:
		return true, fmt.Sprintf(", %d data classes down", keyDepth)
	case ok && (n.Decl.Kind == "enum class" || n.Decl == c.prelude("Uuid") || n.Decl.Kind == "builtin" && (n.Decl.Name == "String" || n.Decl.Name == "Int" || n.Decl.Name == "Long")):
		return false, ""
	case !ok || n.Decl.Kind != "data class" || slices.Contains(seen, n.String()):
		return true, ""
	}
	seen = append(seen, n.String())
	for _, p := range n.Decl.Props {
		t := Subst(p.Type, n.Decl.Params, n.Args)
		no, inner := c.keyRefusal(t, seen)
		if !no {
			continue
		}
		switch _, null := t.(*Nullable); {
		default:
			why = inner
		case null:
			why = ", and a null is no key"
		case isNamed(t, "Double"):
			why = ", whose NaN Go's == finds unequal to itself, as Kotlin's equals does not"
		case isNamed(t, "List"):
			why = ", which Go cannot hash"
		}
		return true, fmt.Sprintf(": its property %s is a %s%s", p.Name, t, why)
	}
	return false, ""
}

func isNamed(t Type, name string) bool {
	n, ok := t.(*Named)
	return ok && n.Decl.Name == name
}

// A keyCall is a call of a generic fun, read again by keyCalls: a call
// in a trial reading may be read again as another fun's, so its Call is
// taken from info then.
type keyCall struct {
	at   syntax.Node
	file *syntax.File
	pkg  *pkg
}

// keyCalls refuses, once every body is read, a call that binds a type
// parameter keying a Table in the fun's body, directly or through a
// generic fun it hands it to, to a type no key may be. A parameter is
// keyed once tableKey meets it as a Table's key, or a call binds a
// keyed one to it; keyed names the fun whose body keys the Table.
func (c *checker) keyCalls() {
	for more := true; more; {
		more = false
		for _, k := range c.keyCallList {
			call := c.keyCallOf(k)
			for i, p := range call.Func.TypeParams[:min(len(call.Func.TypeParams), len(call.TypeArgs))] {
				if q, ok := call.TypeArgs[i].(*TypeParam); ok && c.keyed[p] != "" && c.keyed[q] == "" {
					c.keyed[q], more = c.keyed[p], true
				}
			}
		}
	}
	for _, k := range c.keyCallList {
		call := c.keyCallOf(k)
		for i, p := range call.Func.TypeParams[:min(len(call.Func.TypeParams), len(call.TypeArgs))] {
			a := call.TypeArgs[i]
			if c.keyed[p] == "" || c.keyRefused[k.at] || isTypeParam(a) || a == unknown {
				continue
			}
			no, why := c.keyRefusal(a, nil)
			if n, ok := a.(*Named); ok && !no && n.Decl.Kind == "data class" {
				no, why = true, "; a data class keys one only where the Table's type names it"
			}
			if no {
				in := ""
				if c.keyed[p] != call.Func.Name {
					in = " in " + c.keyed[p]
				}
				c.enter(k.file, k.pkg)
				c.errorf(k.at, "table-key", "%s keys a Table by its %s%s, which this call makes %s, and %s%s (spec.md 7.2): call it with one, such as a number given to each", call.Func.Name, p.Name, in, a, keyRule, why)
				break
			}
		}
	}
}

// keyCallOf gives k's Call, or one of no type parameters.
func (c *checker) keyCallOf(k keyCall) *Call {
	if call := c.info.Calls[k.at]; call != nil && call.Func != nil {
		return call
	}
	return &Call{Func: &Func{}}
}

func isTypeParam(t Type) bool {
	_, ok := t.(*TypeParam)
	return ok
}

// txHandle notes a name read in a block handed a Tx that is, or holds,
// a handle of kogo.table from outside the block, for txTables.
func (c *checker) txHandle(e *syntax.Ident, t Type) {
	if c.inTx > 0 {
		if name, _ := c.holdsTable(t); name != "" {
			c.txNames = append(c.txNames, e)
		}
	}
}

// tableRead tells whether call, at n, is a binding of kogo.table not
// marked change whose answer holds no handle: a read that lets nothing
// out. One whose answer holds a handle is a read only if what it
// answers is read so in turn, as ok says.
func (c *checker) tableRead(call *Call, n syntax.Node, ok map[syntax.Node]bool) bool {
	if call == nil || call.Func == nil || call.Func.Pkg != "kogo.table" || call.Func.Change {
		return false
	}
	name, _ := c.holdsTable(c.info.Types[n])
	return name == "" || ok[n]
}

// txTables refuses each name txHandle noted in body, a block handed a
// Tx, but where it is read by a binding of kogo.table not marked
// change: its receiver, or a property read on the way there, or a
// property whose value holds no handle. A call on an unwritten this
// that holds a handle is refused but for such a read.
func (c *checker) txTables(body *syntax.Block, names []*syntax.Ident) {
	this := c.this()
	thisHolds, held := c.holdsTable(this)
	if len(names) == 0 && thisHolds == "" {
		return
	}
	ok := c.tableReads(body, thisHolds, func(at syntax.Node, call *Call) {
		c.errorf(at, "table-in-tx", "%s is called on this, which is from outside this block, which holds a Tx, and is a %s%s: a transaction may roll back or run again and a write is not undone, so read it here by a binding not marked change, hand it to nothing, and write it after the block with what the block answers (spec.md 7.2)", call.Func.Name, this, held)
	})
	for _, e := range names {
		if !ok[e] {
			t := c.info.Types[e]
			_, held := c.holdsTable(t)
			c.errorf(e, "table-in-tx", "%s is from outside this block, which holds a Tx, and is a %s%s: a transaction may roll back or run again and a write is not undone, so read it here by a binding not marked change, hand it to nothing, and write it after the block with what the block answers (spec.md 7.2)", e.Name, t, held)
		}
	}
}

// tableReads marks each node of body read as txTables allows, and hands
// refused each call on an unwritten this that holds a handle, as
// thisHolds says, that is no such read.
func (c *checker) tableReads(body syntax.Node, thisHolds string, refused func(syntax.Node, *Call)) map[syntax.Node]bool {
	ok, callee := map[syntax.Node]bool{}, map[syntax.Node]bool{}
	syntax.Walk(body, func(n syntax.Node) { // a parent before its children
		call := c.info.Calls[n]
		if call != nil && call.Receiver != nil && c.tableRead(call, n, ok) {
			ok[call.Receiver] = true
		}
		if call != nil && call.Receiver == nil && call.Func != nil && call.Func.Receiver != nil && named(nonNull(call.Func.Receiver)) != c.prelude("Raise") && thisHolds != "" && !c.tableRead(call, n, ok) {
			at := n
			if cl, isCall := n.(*syntax.Call); isCall {
				at = cl.Fun
			}
			refused(at, call)
		}
		switch n := n.(type) {
		case *syntax.Call:
			callee[n.Fun] = true
		case *syntax.Select:
			if !callee[n] && c.info.Calls[n] == nil {
				if name, _ := c.holdsTable(c.info.Types[n]); ok[n] || name == "" {
					ok[n.X] = true
				}
			}
		}
	})
	return ok
}

// txCalls refuses a call, in body, a block handed a Tx, of a local fun
// or a lambda kept in a val made outside the block, whose body, or that
// of one it calls so, does what var-in-tx or table-in-tx refuse written
// in the block. A function handed in as a parameter is not seen into.
func (c *checker) txCalls(body *syntax.Block) {
	block := nodes(body)
	syntax.Walk(body, func(n syntax.Node) {
		if cl, isCall := n.(*syntax.Call); isCall && !c.txCalled[cl] {
			if name, d := c.callee(cl, block); d != nil {
				if code, what := c.txBreach(d, block, nil, nil); code != "" {
					if c.trials == 0 { // a trial that errs is undone, and its reading again must err too
						c.txCalled[cl] = true
					}
					c.errorf(cl.Fun, code, "%s %s, which holds a Tx: a transaction may roll back or run again and %s", name, what, txFix[code])
				}
			}
		}
	})
}

// txFix ends txCalls' error for each code, as the rule says.
var txFix = map[string]string{
	"var-in-tx":   "the assignment is not undone, so answer the value from the block and assign it after (spec.md 10.7)",
	"table-in-tx": "a write is not undone, so answer from the block what it reads and write it after the block (spec.md 7.2)",
}

// callee gives the name and declaration of the local fun, or the lambda
// kept in a val and made outside block, that cl calls; or nil.
func (c *checker) callee(cl *syntax.Call, block map[syntax.Node]bool) (string, syntax.Node) {
	if call := c.info.Calls[cl]; call != nil && call.Func != nil {
		if d, ok := call.Func.Decl.(*syntax.FunDecl); ok && c.localFuns[d] {
			return d.Name, d
		}
		return "", nil
	}
	id, _ := cl.Fun.(*syntax.Ident)
	if v, ok := c.info.Uses[id].(*Var); ok && id != nil && v.Kind == Local {
		if d, ok := v.Decl.(*syntax.ValDecl); ok && !d.Var {
			if l, ok := d.Value.(*syntax.Lambda); ok && !block[l] {
				return id.Name, l
			}
		}
	}
	return "", nil
}

// txBreach gives the code and what for the error when d, a local fun or a
// kept lambda called in block, or one it calls, assigns a var or uses a
// handle declared outside block and outside each of them other than as
// table-in-tx allows. chain holds those that call d, and own their
// nodes. A local fun nested in d is read only where it is called.
func (c *checker) txBreach(d syntax.Node, block map[syntax.Node]bool, chain []syntax.Node, own map[syntax.Node]bool) (code, what string) {
	if slices.Contains(chain, d) {
		return "", "" // recursion: d is read already
	}
	chain, own = append(chain, d), maps.Clone(own)
	if own == nil {
		own = map[syntax.Node]bool{}
	}
	maps.Copy(own, nodes(d))
	outside := func(decl syntax.Node) bool { return !block[decl] && !own[decl] }
	var names []*syntax.Ident
	skip := map[syntax.Node]bool{}
	syntax.Walk(d, func(n syntax.Node) {
		if f, ok := n.(*syntax.FunDecl); ok && f != d {
			maps.Copy(skip, nodes(f))
		}
		if code != "" || skip[n] {
			return
		}
		switch n := n.(type) {
		case *syntax.Assign:
			if v, ok := c.info.Uses[n.Target].(*Var); ok && v.Kind == Local && v.Mutable && outside(v.Decl) {
				code, what = "var-in-tx", "assigns "+v.Name+", a var declared outside this block"
			}
		case *syntax.Ident:
			if v, ok := c.info.Uses[n].(*Var); ok && outside(v.Decl) {
				if name, _ := c.holdsTable(c.info.Types[n]); name != "" {
					names = append(names, n)
				}
			}
		case *syntax.Call:
			if name, inner := c.callee(n, block); inner != nil {
				if code, what = c.txBreach(inner, block, chain, own); code != "" {
					what = "calls " + name + ", which " + what
				}
			}
		}
	})
	if code != "" {
		return code, what
	}
	this := c.this()
	thisHolds, _ := c.holdsTable(this)
	ok := c.tableReads(d, thisHolds, func(_ syntax.Node, call *Call) {
		if code == "" {
			code, what = "table-in-tx", "calls "+call.Func.Name+", no read, on this, a "+this.String()+" from outside this block"
		}
	})
	for _, e := range names {
		if !ok[e] && code == "" {
			code, what = "table-in-tx", "writes or hands on "+e.Name+", a "+c.info.Types[e].String()+" from outside this block"
		}
	}
	return code, what
}

// nodes gives the set of the nodes in n, n with them.
func nodes(n syntax.Node) map[syntax.Node]bool {
	set := map[syntax.Node]bool{}
	syntax.Walk(n, func(n syntax.Node) { set[n] = true })
	return set
}
