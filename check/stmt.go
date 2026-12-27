package check

import (
	"slices"

	"github.com/Cloud-Limo/kogo/syntax"
)

// block checks a block's statements in a scope of their own, where
// known holds. When used, its last statement is its value, checked
// against want. It gives the block's type: Nothing when a statement
// of it cannot finish, and leaves in c.left what is known at its end.
func (c *checker) block(b *syntax.Block, want Type, used bool, known facts) Type {
	c.push(known)
	defer func() {
		c.left = c.scope.known
		c.pop()
	}()
	unit := used && is(want, tUnit) // its last statement may be any statement, or the value Unit
	used = used && !unit
	var last Type = tUnit
	value, dead := false, false
	for i, s := range b.Stmts {
		e, ok := s.(syntax.Expr)
		if x, isIf := s.(*syntax.If); isIf && x.Else == nil && want == nil {
			ok = false // with no else and nothing wanted it is a statement, as in Kotlin
		}
		if value = ok && used && i == len(b.Stmts)-1; value {
			c.straight = e
			last = c.value(e, want)
		} else {
			last = c.stmt(s, unit && i == len(b.Stmts)-1)
		}
		dead = dead || is(last, tNothing)
	}
	for _, s := range b.Stmts {
		for _, v := range c.info.Vars[s] {
			switch {
			case c.unread[v] && v.Name == "_":
				c.errorf(s, "either-unread", "this _ holds an %s that is dropped, and a failure with it: bind it where it is made, with .bind(), or name it and read it", v.Type)
			case c.unread[v]:
				c.errorf(s, "either-unread", "%s is never read, and a failure in its %s is lost with it: bind it where it is made, with .bind(), or read it", v.Name, v.Type)
			}
		}
	}
	switch {
	case dead:
		return tNothing
	case value:
		return last
	case used && want != nil && !fits(tUnit, want):
		c.errorf(b, "type-mismatch", "this block ends without a value where a %s is wanted: end it with one", want)
	}
	return tUnit
}

// stmt checks a statement whose value nothing uses. It gives Nothing
// when the statement cannot finish. A unit statement ends a block
// whose value is a wanted Unit, and so may be a value of type Unit.
func (c *checker) stmt(s syntax.Stmt, unit bool) Type {
	switch s := s.(type) {
	case *syntax.ValDecl:
		var t Type = unknown
		errs := len(c.errs)
		switch {
		case s.Receiver != nil:
			c.errorf(s, "val-type", "an extension val is declared at the top level of a file")
		case s.Value == nil:
			c.errorf(s, "val-type", "a local %s is given its value where it is declared", s.Name)
		case s.Type != nil:
			t = c.typ(s.Type)
			c.straight = s.Value
			c.value(s.Value, t)
		default:
			c.straight = s.Value
			t = c.expr(s.Value, nil)
		}
		if s.Destructure != nil {
			c.destructure(s, s.Destructure, t)
		} else {
			c.local(s, s.Name, t, s.Var)
			if vs := c.info.Vars[s]; s.Value != nil && len(vs) > 0 {
				c.given(vs[len(vs)-1], s.Value, s.Type != nil)
			}
		}
		c.unreadYet(s, errs)
	case *syntax.FunDecl:
		f := &Func{Kind: Fun, Name: s.Name, Decl: s, vis: vis{Pkg: c.pkg.name, file: c.file}}
		c.info.Funcs[s] = f
		if s.Receiver != nil {
			c.errorf(s, "unknown-name", "a local fun has no receiver: declare an extension at the top level")
		}
		if s.TypeParams != nil {
			c.errorf(s, "local-fun", "a local fun takes no type parameters (spec.md 5): declare %s at the top level", s.Name)
		}
		c.signature(f, s, nil)
		c.define(s, f)
		c.body(f, s)
		c.read(f) // what its body refers to, the fun around it does, as in Go
	case *syntax.Assign:
		c.assign(s)
	case *syntax.For:
		var elem Type = unknown
		errs := len(c.errs)
		if r := c.rangeOf(s.Iter); r != nil {
			elem = r
		} else {
			outer := c.forIter
			c.forIter = s.Iter
			t := c.expr(s.Iter, nil)
			c.forIter = outer
			if IsWithIndex(c.info.Calls[s.Iter]) && s.Destructure == nil {
				c.errorf(s, "with-index", "a for over withIndex() takes each element apart, as for ((i, x) in xs.withIndex()): Kotlin gives an IndexedValue, which Kogo has not")
			}
			switch n, _ := t.(*Named); {
			case t == unknown:
			case n != nil && (n.Decl == c.prelude("List") || n.Decl == c.prelude("Set")):
				elem = n.Args[0]
			case n != nil && n.Decl == c.prelude("Map") && c.prelude("Pair") != nil:
				elem = &Named{c.prelude("Pair"), n.Args}
				if s.Destructure == nil { // Kotlin's would be a Map.Entry
					c.errorf(s, "destructure", "a for over a Map takes each entry apart, as for ((k, v) in map): Kotlin gives a Map.Entry, which Kogo has not")
				}
			default:
				c.errorf(s.Iter, "type-mismatch", "for goes over a List, a Set, a Map or a range, and this is a %s", t)
			}
		}
		c.turns(s.Body)
		c.push(nil)
		if s.Destructure != nil {
			c.destructure(s, s.Destructure, elem)
		} else {
			c.local(s, s.Name, elem, false)
		}
		c.unreadYet(s, errs)
		c.loop(s.Body, nil)
		c.pop()
	case *syntax.While:
		c.turns(s.Body)
		c.value(s.Cond, tBoolean)
		holds, not := c.test(s.Cond)
		ways := c.loop(s.Body, holds)
		if l, ok := s.Cond.(*syntax.Literal); !ok || l.Value != "true" {
			if ways != nil {
				not = nil // Kotlin drops it where the loop has a break
			}
			ways = append(ways, not)
		}
		c.meet(ways)
	case *syntax.If:
		return c.ifExpr(s, nil, false)
	case *syntax.When:
		return c.when(s, nil, false)
	case syntax.Expr:
		c.straight = s
		t := c.expr(s, nil)
		b, _ := s.(*syntax.Binary)
		switch {
		case b != nil && b.Op == "?:" && is(c.info.Types[b.Y], tNothing):
			// It is a statement for what it shows: after x ?: return y, x is not null.
		case t != unknown && onlyValue(s) && !(unit && is(t, tUnit)):
			c.errorf(first(s), "value-unused", "this statement is only a value, which nothing uses: assign it, return it or remove it")
		case c.either(nonNull(t)) != nil:
			c.errorf(first(s), "either-dropped", "this %s is dropped, and a failure with it: bind it, fold it, return it or assign it", t)
		case c.holdsEither(t):
			c.errorf(first(s), "either-dropped", "this %s holds an Either that is dropped, and a failure with it: bind each where it is made, with .bind(), or return it or assign it", t)
		}
		return t
	}
	return tUnit
}

// unreadYet marks each name s declares that holds an Either, for the end
// of the block to refuse if nothing reads it. A statement refused since
// there were errs errors says no more.
func (c *checker) unreadYet(s syntax.Stmt, errs int) {
	for _, v := range c.info.Vars[s] {
		if c.holdsEither(v.Type) && len(c.errs) == errs {
			c.unread[v] = true
		}
	}
}

// holdsEither reports whether t is an Either or holds one in a type
// argument, as a List, a Map's values or a Pair do.
func (c *checker) holdsEither(t Type) bool {
	n, ok := nonNull(t).(*Named)
	return ok && (c.either(n) != nil || slices.ContainsFunc(n.Args, c.holdsEither))
}

// loop checks the body of a for or a while, where break and continue
// may stand. It gives what is known at each break.
func (c *checker) loop(body *syntax.Block, known facts) []facts {
	defer func(b bool, s *scope, w []facts) { c.buriedLoop, c.around, c.breaks = b, s, w }(c.buriedLoop, c.around, c.breaks)
	c.buriedLoop, c.around, c.breaks = false, c.scope, nil
	c.loops++
	c.block(body, nil, false, known)
	c.loops--
	return c.breaks
}

// onlyValue reports whether an expression does nothing but give a
// value (spec.md section 6): a call and a jump do more.
func onlyValue(e syntax.Expr) bool {
	switch e.(type) {
	case *syntax.Call, *syntax.Jump:
		return false
	}
	return true
}

func (c *checker) assign(s *syntax.Assign) {
	id := s.Target.(*syntax.Ident) // the parser takes only a name
	if s.Op == "=" {
		c.target = id // it is not read, so what is known of it does not matter
	}
	c.expr(id, nil)
	v, _ := c.info.Uses[id].(*Var)
	t := c.info.Types[id]
	if v != nil && t != unknown {
		t = v.Type
		c.info.Types[id] = t
		delete(c.info.Narrowed, id)
	}
	switch {
	case t == unknown:
		c.expr(s.Value, nil)
		return
	case v == nil || v.Kind != Local || !v.Mutable:
		c.errorf(id, "val-assigned", "%s is not a local var: declare it with var to give it another value", id.Name)
	case c.captured(id.Name, v):
		c.errorf(id, "var-captured", "%s is a var declared outside this lambda or local fun, which may not assign it: write a for in place of the lambda, or answer the value and assign it after (spec.md 7)", id.Name)
	}
	if s.Op == "=" {
		c.straight = s.Value
		got := c.value(s.Value, t)
		if v == nil || !v.Mutable {
			return
		}
		c.forget(v)
		if tighter(got, t) && !is(nonNull(got), tNothing) {
			c.learn(v, got)
		}
		if c.scope.names[id.Name] == v { // and not on one way of several
			c.given(v, s.Value, false)
		}
		return
	}
	// What += takes is never null nor of a sealed interface, so nothing
	// is known of v to forget.
	if got := c.operate(s, s.Op[:1], id, t, s.Value, t); !fits(got, t) {
		c.mismatch(id, got, t)
	}
}

// captured reports whether v, named name, is declared outside the
// innermost lambda or fun around this place.
func (c *checker) captured(name string, v *Var) bool {
	for s := c.scope; s.names[name] != v; s = s.parent {
		if s.closure {
			return true
		}
	}
	return false
}

// destructure declares names for the parts of a value of type t: a
// data class's properties in order, a Pair's two or a Triple's three.
func (c *checker) destructure(at syntax.Node, names []string, t Type) {
	var parts []Type
	if n, ok := t.(*Named); ok && n.Decl.Kind == "data class" {
		for i, p := range n.Decl.Props {
			if i < len(names) {
				c.demand(at, p.Name, p.vis) // Kotlin asks the opt-in of a _ too
			}
			parts = append(parts, subst(p.Type, bind(n.Decl.Params, n.Args)))
		}
	} else if ok && (n.Decl == c.prelude("Pair") || n.Decl == c.prelude("Triple")) {
		parts = n.Args
	}
	if t != unknown && len(parts) < len(names) {
		c.errorf(at, "destructure", "%d names are written for a %s, which has %d parts: only a data class, a Pair and a Triple come apart", len(names), t, len(parts))
	}
	for i, name := range names {
		var part Type = unknown
		if i < len(parts) {
			part = parts[i]
		}
		c.local(at, name, part, false)
	}
}
