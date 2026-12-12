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

// tableKey refuses a Table whose key Go's map would not hash as
// Kotlin's equals compares it.
func (c *checker) tableKey(at syntax.Node, t Type) {
	n, ok := t.(*Named)
	if !ok || len(n.Args) != 2 || n.Decl != c.pkgs["kogo.table"].types["Table"] {
		return
	}
	switch k := n.Args[0].(type) {
	case *Named:
		if k.Decl.Kind == "enum class" || k.Decl == c.prelude("Uuid") || k.Decl.Kind == "builtin" && (k.Decl.Name == "String" || k.Decl.Name == "Int" || k.Decl.Name == "Long") {
			return
		}
	case *TypeParam:
		return // the fun that names K is called with one, and checked there
	}
	c.errorf(at, "table-key", "a Table's key is a String, an Int, a Long, a Uuid or an enum, and %s is none (prelude/table.kg): key it by one, such as a number given to each", n.Args[0])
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

// txTables refuses each name txHandle noted in body, a block handed a
// Tx, but where it is read by a binding not marked change: its
// receiver, or a property read on the way there, or a property whose
// value holds no handle.
func (c *checker) txTables(body *syntax.Block, names []*syntax.Ident) {
	if len(names) == 0 {
		return
	}
	ok, callee := map[syntax.Node]bool{}, map[syntax.Node]bool{}
	walk(reflect.ValueOf(body), func(n syntax.Node) { // a parent before its children
		if call := c.info.Calls[n]; call != nil && call.Receiver != nil && call.Func != nil && call.Func.External && !call.Func.Change {
			ok[call.Receiver] = true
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
