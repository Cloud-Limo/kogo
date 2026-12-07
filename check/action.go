package check

import (
	"slices"

	"github.com/Cloud-Limo/kogo/syntax"
)

// Actions (spec.md 7.1; doc/gates.md, "A function that acts says so"). An action fun
// changes something outside, which no transaction rolls back. The
// word is carried up: a fun that calls one is one. It takes no Tx,
// calls none where a block holds a Tx, and is not kept in a value.
// Each call of one is marked where it is made: it is the one call an
// act block holds, and the block stands alone (DEV-1389's sketch).

// isAct reports whether f is the prelude's act, which runs its block
// at once and gives its value.
func isAct(f *Func) bool {
	return f.Pkg == "kogo.io" && f.Name == "act" && f.Receiver == nil && f.Owner == nil
}

// IsAct reports whether a call is an act block.
func IsAct(call *Call) bool { return call != nil && call.Func != nil && isAct(call.Func) }

// Held gives the one call an act block, written as the call at, holds,
// or nil when it holds anything else.
func Held(at syntax.Node) *syntax.Call {
	if x, ok := at.(*syntax.Call); ok && len(x.Args) == 1 {
		if l, ok := x.Args[0].Value.(*syntax.Lambda); ok && len(l.Params) == 0 && len(l.Body.Stmts) == 1 {
			held, _ := l.Body.Stmts[0].(*syntax.Call)
			return held
		}
	}
	return nil
}

// answered gives what is left of e without the calls on its answer:
// the block of act { f(x) }.bind().
func answered(e syntax.Expr) syntax.Expr {
	for {
		call, _ := e.(*syntax.Call)
		if call == nil {
			return e
		}
		sel, _ := call.Fun.(*syntax.Select)
		if sel == nil {
			return e
		}
		e = sel.X
	}
}

// actBlock reads the act block written as the call at, whose name is
// where: it stands alone, and holds one call of an action and nothing
// else. What it gives is run once the block is read.
func (c *checker) actBlock(at, where syntax.Node) func() {
	if c.alone != at {
		c.errorf(where, "act-buried", "this act block is buried in a larger expression: give it a line of its own, as val v = act { ... }, and use v there, so that the line that cannot be undone stands alone (spec.md 7.1)")
	}
	seen, errs := c.actSeen, len(c.errs)
	c.inAct, c.actSeen = c.inAct+1, 0
	return func() {
		n := c.actSeen
		c.inAct, c.actSeen = c.inAct-1, seen
		held := Held(at)
		switch {
		case len(c.errs) != errs: // what it holds is refused already
		case n == 0:
			c.errorf(where, "idle-act", "this act block calls no action: leave act out, so that the line reads as one that may run again (spec.md 7.1)")
		case n > 1 || !(held != nil && c.info.Calls[held] != nil && c.info.Calls[held].Func != nil && c.info.Calls[held].Func.Action):
			c.errorf(where, "act-one", "an act block holds one call of an action and nothing else: write what else it holds before the block or after it, as act { f(x) }.bind() (spec.md 7.1)")
		}
	}
}

// stands reports whether the call at would stand alone in a block: it
// is the expression that goes straight, or what is left of it without
// the calls on its answer and, where elvis, without a ?: after it.
func (c *checker) stands(at syntax.Node, elvis bool) bool {
	for e := c.straight0; e != nil; {
		if e == at {
			return true
		}
		switch x := e.(type) {
		case *syntax.Call:
			sel, _ := x.Fun.(*syntax.Select)
			if sel == nil {
				return false
			}
			e = sel.X
		case *syntax.Binary:
			if !elvis || x.Op != "?:" {
				return false
			}
			e = x.X
		default:
			return false
		}
	}
	return false
}

// acts reads a call to f, written at at.
func (c *checker) acts(call, at syntax.Node, f *Func) {
	if !f.Action {
		return
	}
	c.acted = true
	c.actSeen++
	switch owner, _ := c.owner.(*Func); {
	case owner == nil && c.file.IsTest():
		c.errorf(at, "unmarked-action", "%s is an action, and a test calls none: it would act for real, on whatever the environment's handles reach, so test the ordinary funs it calls, and move what it decides into one (spec/16-tests.md 16.1)", f.Name)
	case owner == nil || owner.Kind != Fun:
		c.errorf(at, "unmarked-action", "%s is an action, and only an action fun calls one: move the call into an action fun (spec.md 7.1)", f.Name)
	case !owner.Action && (owner.Owner != nil || !slices.Contains(c.file.Decls, syntax.Decl(owner.Decl.(*syntax.FunDecl)))):
		c.errorf(at, "unmarked-action", "%s calls %s, an action, and only a top-level fun is an action fun: move the call out of %s, into the action fun around it (spec.md 7.1)", owner.Name, f.Name, owner.Name)
	case !owner.Action:
		c.errorf(at, "unmarked-action", "%s calls %s, an action: make %s an action fun, or move the call (spec.md 7.1)", owner.Name, f.Name, owner.Name)
	case c.inTx > 0:
		c.errorf(at, "action-in-tx", "%s is an action, called in a block that holds a Tx: a transaction may roll back or run again and the action cannot, so move the call before or after the block (spec.md 7.1)", f.Name)
	case c.inAct == 0:
		how := "NESTED"
		if c.stands(call, false) {
			how = "STANDS"
		} else if c.stands(call, true) {
			how = "BEFORE ?:"
		}
		c.errorf(at, "bare-action", how+": %s is an action, called outside an act block: write act { %s(...) }, so that the line shows what cannot be undone (spec.md 7.1)", f.Name, f.Name)
	default:
		for _, l := range c.lambdas {
			c.acting[l] = f.Name
		}
	}
}

// keepsOut refuses an action fun that takes a Tx.
func (c *checker) keepsOut(f *Func, d *syntax.FunDecl) {
	isTx := func(t Type) bool { return t != nil && c.isTx(nonNull(t)) }
	if !f.Action {
		return
	}
	if isTx(f.Receiver) {
		c.errorf(d, "action-tx", "%s is an action fun on a %s: an action runs with no transaction open, so take a Db and call the action between its transactions, or move the action out of %s (spec.md 7.1)", f.Name, nonNull(f.Receiver), f.Name)
	}
	for i, p := range f.Params {
		if isTx(p.Type) {
			c.errorf(d.Params[i], "action-tx", "%s is an action fun and takes a %s, %s: an action runs with no transaction open, so take a Db and call the action between its transactions, or move the action out of %s (spec.md 7.1)", f.Name, nonNull(p.Type), p.Name, f.Name)
		}
	}
}

// ran reads the lambda a, passed to f's parameter p. One that acts
// goes straight to a parameter of function type of a fun of the
// prelude, which runs it before it returns.
func (c *checker) ran(f *Func, p *Var, a syntax.Expr) {
	if _, fn := nonNull(p.Type).(*FuncType); fn && f.External {
		l, _ := a.(*syntax.Lambda)
		delete(c.acting, l)
	}
}

// actionKept refuses each lambda of the fun just read that acts and
// was not passed straight to a parameter of function type of a fun of
// the prelude.
func (c *checker) actionKept() {
	for l, name := range c.acting {
		c.errorf(l, "action-kept", "this lambda calls %s, an action, and is not passed straight to a parameter of function type of a fun of the prelude, which runs it at once: an action is not kept in a value, so call %s where it is wanted or write an action fun and call that (spec.md 7.1)", name, name)
	}
	clear(c.acting)
}
