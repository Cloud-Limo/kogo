package check

import (
	"maps"
	"slices"

	"github.com/Cloud-Limo/kogo/syntax"
)

// The rule var-in-tx for a local fun or a kept lambda called in a
// block handed a Tx (spec.md 10.7).

// txCalls refuses a call, in body, a block handed a Tx, of a local fun
// or a lambda kept in a val made outside the block, whose body, or that
// of one it calls so, does what var-in-tx refuses written in the block.
// A function handed in as a parameter is not seen into.
func (c *checker) txCalls(body *syntax.Block) {
	block := nodes(body)
	syntax.Walk(body, func(n syntax.Node) {
		if cl, isCall := n.(*syntax.Call); isCall && !c.txCalled[cl] {
			if name, d := c.callee(cl, block); d != nil {
				if code, what := c.txBreach(d, block, nil, nil); code != "" {
					if c.trials == 0 { // a trial that errs is undone, and its reading again must err too
						c.txCalled[cl] = true
					}
					c.errorf(cl.Fun, code, "%s %s, which holds a Tx: a transaction may roll back or run again and the assignment is not undone, so answer the value from the block and assign it after (spec.md 10.7)", name, what)
				}
			}
		}
	})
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

// txBreach gives the code and what for the error when d, a local fun or
// a kept lambda called in block, or one it calls, assigns a var
// declared outside block and outside each of them. chain holds those
// that call d, and own their nodes. A local fun nested in d is read
// only where it is called.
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
		case *syntax.Call:
			if name, inner := c.callee(n, block); inner != nil {
				if code, what = c.txBreach(inner, block, chain, own); code != "" {
					what = "calls " + name + ", which " + what
				}
			}
		}
	})
	return code, what
}

// nodes gives the set of the nodes in n, n with them.
func nodes(n syntax.Node) map[syntax.Node]bool {
	set := map[syntax.Node]bool{}
	syntax.Walk(n, func(n syntax.Node) { set[n] = true })
	return set
}
