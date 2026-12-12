package check

import (
	"reflect"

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
// is checked, so a generic fun's Table is checked where it is called.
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
		switch k := t.Args[0].(type) {
		case *Named:
			if k.Decl.Kind == "enum class" || k.Decl == c.prelude("Uuid") || k.Decl.Kind == "builtin" && (k.Decl.Name == "String" || k.Decl.Name == "Int" || k.Decl.Name == "Long") {
				return
			}
		case *TypeParam:
			return // the fun's caller names K, and its call is checked
		}
		c.errorf(at, "table-key", "a Table's key is a String, an Int, a Long, a Uuid or an enum, and %s is none (spec.md 7.2): key it by one, such as a number given to each", t.Args[0])
	}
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
	ok, callee := map[syntax.Node]bool{}, map[syntax.Node]bool{}
	walk(reflect.ValueOf(body), func(n syntax.Node) { // a parent before its children
		call := c.info.Calls[n]
		if call != nil && call.Receiver != nil && c.tableRead(call, n, ok) {
			ok[call.Receiver] = true
		}
		if call != nil && call.Receiver == nil && call.Func != nil && call.Func.Receiver != nil && named(nonNull(call.Func.Receiver)) != c.prelude("Raise") && thisHolds != "" && !c.tableRead(call, n, ok) {
			at := n
			if cl, isCall := n.(*syntax.Call); isCall {
				at = cl.Fun
			}
			c.errorf(at, "table-in-tx", "%s is called on this, which is from outside this block, which holds a Tx, and is a %s%s: a transaction may roll back or run again and a write is not undone, so read it here by a binding not marked change, hand it to nothing, and write it after the block with what the block answers (spec.md 7.2)", call.Func.Name, this, held)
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
	for _, e := range names {
		if !ok[e] {
			t := c.info.Types[e]
			_, held := c.holdsTable(t)
			c.errorf(e, "table-in-tx", "%s is from outside this block, which holds a Tx, and is a %s%s: a transaction may roll back or run again and a write is not undone, so read it here by a binding not marked change, hand it to nothing, and write it after the block with what the block answers (spec.md 7.2)", e.Name, t, held)
		}
	}
}
