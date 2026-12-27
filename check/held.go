package check

import (
	"cmp"
	"slices"
	"strings"

	"github.com/Cloud-Limo/kogo/syntax"
)

// A transaction used after it ended (spec/15-operations.md 15.7; doc/gates.md). A
// value may hold its transaction in a plain property and pass it on.
// What is refused is the two places a value outlives the transaction
// it holds: the answer of a gate whose work is an action fun, and
// the answer of a db.tx block.

// holdsTx spells the path, as call.tx or Tx, by which t holds a
// transaction, and the type whose property it is, nil for a type
// argument or a function's result; or gives "". It looks at any
// depth: properties, type arguments, a sealed interface's variants
// and a function's result.
func (c *checker) holdsTx(t Type, seen []string) (string, *TypeDecl) {
	held := func(t Type, name string, holder *TypeDecl) (string, *TypeDecl) {
		if c.isTx(nonNull(t)) {
			return cmp.Or(name, t.String()), holder
		}
		path, in := c.holdsTx(t, seen)
		if path == "" {
			return "", nil
		}
		return strings.Trim(strings.ReplaceAll(name+"."+path, ".()", "()"), "."), in
	}
	switch t := nonNull(t).(type) {
	case *FuncType:
		return held(t.Result, "()", nil)
	case *Named:
		// Keyed on the type with its arguments: List<List<Call>> reads
		// its inner List. Properties are read before substitution, so
		// a type that holds itself, X<List<T>> in X<T>, still ends.
		if slices.Contains(seen, t.String()) {
			return "", nil
		}
		seen = append(seen, t.String())
		for _, a := range t.Args {
			if path, in := held(a, "", nil); path != "" {
				return path, in
			}
		}
		for _, p := range t.Decl.Props {
			if path, in := held(p.Type, p.Name, t.Decl); path != "" {
				return path, in
			}
		}
		for _, v := range t.Decl.Variants {
			if path, in := c.holdsTx(&Named{Decl: v}, seen); path != "" {
				return path, in
			}
		}
	}
	return "", nil
}

// outlives refuses t, the answer that outlives its transaction, where
// it is one or holds one. who is what answers or raises it, at at, with
// its verb, and why says
// when the transaction ends and what to answer.
func (c *checker) outlives(at syntax.Node, code, who string, t Type, why string) {
	path, in := c.holdsTx(t, nil)
	switch {
	case c.isTx(nonNull(t)):
		path = "the transaction itself"
	case path == "":
		return
	case in == nil:
		path = "which holds a transaction, " + path
	default:
		path = "which holds a transaction, " + path + ", a property of " + in.Name
	}
	c.errorf(at, code, "%s %s, %s: %s", who, t, path, why)
}

// envHolds refuses a list whose environment holds, anywhere in its
// type, a function, a Db or a Tx, or a data class, but its own, whose
// constructor is marked or not public: every fun of the list reaches
// what it holds (spec/15-operations.md 15.2). list is the list as a
// message says it. The walk reads a nullable, type arguments, a data
// class's or an interface's properties and a sealed interface's
// variants, and follows no value.
func (c *checker) envHolds(at syntax.Node, list string, env Type) {
	own, seen := named(env), map[*TypeDecl]bool{}
	bad := func(what, path, why string) bool {
		c.errorf(at, "env-holds", "%s's environment holds %s, at %s: %s (spec/15-operations.md 15.2)", list, what, path, why)
		return true
	}
	var walk func(t Type, path string) bool // whether it refused
	walk = func(t Type, path string) bool {
		if _, ok := nonNull(t).(*FuncType); ok {
			return bad("a function", path, "kogo check cannot see what it does, a write in a gate among it, so take it out, and call a fun by its name")
		}
		n, _ := nonNull(t).(*Named)
		if n == nil {
			return false
		}
		d := n.Decl
		if d == c.prelude("Db") || c.isTx(n) {
			return bad("a "+d.Name, path, "what it writes is outside the transaction of the fun that uses it, so take it out, and use the Tx or Db the fun is handed, or the one its call holds")
		} else if by := wall(d); by != "" && d != own {
			return bad("a "+d.Name, path, "its constructor is "+by+", and the application's Go or its configuration file would make one unchecked, so hold what it is made from, and make it with the function that checks it")
		}
		if slices.ContainsFunc(n.Args, func(a Type) bool { return walk(a, path) }) {
			return true
		} else if seen[d] {
			return false
		}
		seen[d] = true
		return slices.ContainsFunc(d.Props, func(p *Var) bool { return walk(p.Type, path+"."+p.Name) }) ||
			slices.ContainsFunc(d.Variants, func(v *TypeDecl) bool { return walk(&Named{Decl: v}, path) })
	}
	if own != nil {
		walk(env, own.Name)
	}
}

// wall says what keeps d's constructor from any file, as marked @M or
// private; or "" for a public one, and for a type with none.
func wall(d *TypeDecl) string {
	switch {
	case d.Ctor == nil:
		return ""
	case len(d.Ctor.markers) > 0:
		return "marked @" + d.Ctor.markers[0].Name
	}
	return d.Ctor.visibility
}
