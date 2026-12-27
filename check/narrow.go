package check

import (
	"maps"

	"github.com/Cloud-Limo/kogo/syntax"
)

// How what a test shows reaches the lines after it (spec.md section
// 4). A scope holds what is known where the checker is. A place that
// may not run, a branch, a loop's body or the right side of && or ?:,
// is read in a scope of its own; where the ways meet again, what each
// of them left knowing holds.

// facts are what is known of names at some place: the type each is
// narrowed to.
type facts map[*Var]Type

// An origin is what a local was last given: what a test of the local
// shows, it shows of the names in value too. stated is set where the
// local's own type was written.
type origin struct {
	value  syntax.Expr
	stated bool
}

func tighter(t, than Type) bool { return fits(t, than) && !fits(than, t) }

// and gives what holds where both a and b do.
func and(a, b facts) facts {
	out := maps.Clone(a)
	if out == nil {
		out = facts{}
	}
	for v, t := range b {
		if out[v] == nil || !fits(out[v], t) {
			out[v] = t
		}
	}
	return out
}

// fact gives what is known of v here: its own type, where nothing is.
func (c *checker) fact(v *Var) Type {
	for s := c.scope; s != nil; s = s.parent {
		if t := s.known[v]; t != nil {
			return t
		}
	}
	return v.Type
}

// typeOf gives a name's type where the checker is: narrowed, when a
// test has shown more than its declaration says.
func (c *checker) typeOf(v *Var) Type {
	if t := c.fact(c.real(v)); tighter(t, v.Type) {
		return t
	}
	return v.Type
}

// real gives the name or path v is another name of, as q is x's after
// val q = x, or v.
func (c *checker) real(v *Var) *Var {
	if x := c.alias[v]; x != nil {
		return x
	}
	return v
}

// assume records what a test shows here, for the rest of the scope.
func (c *checker) assume(known facts) {
	for v, t := range known {
		if tighter(t, c.fact(v)) {
			c.learn(v, t)
		}
	}
}

func (c *checker) learn(v *Var, t Type) {
	if c.scope.known == nil {
		c.scope.known = facts{}
	}
	c.scope.known[v] = t
}

// or gives what holds where one of ways does, and which is not known.
func (c *checker) or(ways ...facts) facts {
	out := facts{}
	for _, way := range ways {
		for v := range way {
			var all Type = tNothing
			for _, w := range ways {
				t := w[v]
				if t == nil {
					t = c.fact(v)
				}
				var ok bool
				if all, ok = join(all, t); !ok {
					all = v.Type
					break
				}
			}
			out[v] = all
		}
	}
	return out
}

// meet records what holds after a place that each of ways leaves,
// each with what is known on it: a var assigned there is known anew.
func (c *checker) meet(ways []facts) {
	for v, t := range c.or(ways...) {
		c.learn(v, t)
	}
}

// since gives what was learned in the scopes inside outer.
func (c *checker) since(outer *scope) facts {
	out := facts{}
	for s := c.scope; s != outer; s = s.parent {
		for v, t := range s.known {
			if out[v] == nil {
				out[v] = t
			}
		}
	}
	return out
}

// given notes what a local, v, is last given: from here a test of one
// shows the same of the other. Kotlin takes v as another name of value
// only where v's own type is not stated.
func (c *checker) given(v *Var, value syntax.Expr, stated bool) {
	if x := c.narrowable(value); x != nil && !stated {
		c.alias[v] = x
	}
	c.origins[v] = origin{value, stated}
}

// forget drops what is known of v, a var about to change, of the paths
// read from it and of what was made from it. A name that is no longer
// another's keeps what was known of the two.
func (c *checker) forget(v *Var) {
	for q, x := range c.alias {
		if q != v && x != v {
			continue
		}
		for s := c.scope; s != nil; s = s.parent {
			if t := s.known[x]; t != nil && tighter(t, q.Type) {
				s.known[q] = t
			}
		}
		delete(c.alias, q)
	}
	c.learn(v, v.Type)
	delete(c.origins, v)
	maps.DeleteFunc(c.origins, func(_ *Var, o origin) bool {
		held := false
		syntax.Walk(o.value, func(n syntax.Node) { held = held || c.info.Uses[n] == Object(v) })
		return held
	})
	for k, p := range c.paths {
		if k.root == v {
			c.forget(p)
		}
	}
}

// turns forgets each var that loop, about to be read, assigns: its
// second turn begins with what the first left.
func (c *checker) turns(loop syntax.Node) {
	syntax.Walk(loop, func(n syntax.Node) {
		if a, ok := n.(*syntax.Assign); ok {
			if v, ok := c.scope.lookup(a.Target.(*syntax.Ident).Name).(*Var); ok && v.Mutable {
				c.forget(v)
			}
		}
	})
}

// ofVar reports whether e is a var or a path read from one.
func (c *checker) ofVar(e syntax.Expr) bool {
	for {
		s, ok := e.(*syntax.Select)
		if !ok {
			v, _ := c.info.Uses[e].(*Var)
			return v != nil && v.Mutable
		}
		e = s.X
	}
}

// varRead refuses a read of a var, or of a path from one, where Kotlin
// knows more of it than its type says: Kogo narrows no var.
func (c *checker) varRead(e syntax.Expr, t Type) Type {
	return c.errorf(e, "var-narrowed", "Kotlin reads %s as a %s here, from a test or an assignment above, and Kogo narrows no var (spec.md 4): bind the value to a val, and test and read that", pathText(e), t)
}

// names gives what a test of e tests: the name or path it is, and with
// one that is another's, both, since a var among them may change.
func (c *checker) names(e syntax.Expr) []*Var {
	v := c.place(e)
	if v == nil {
		return nil
	} else if own, _ := c.info.Uses[e].(*Var); c.alias[own] != nil {
		return []*Var{v, own}
	}
	return []*Var{v}
}

// present gives what a value of e, already read, shows by not being
// null: e is not, nor is what a ?. in it was read from.
func (c *checker) present(e syntax.Expr) facts {
	out := facts{}
	for _, v := range c.names(e) {
		out[v] = nonNull(c.fact(v))
	}
	switch e := e.(type) {
	case *syntax.Ident:
		v, _ := c.info.Uses[e].(*Var)
		if o, ok := c.origins[v]; ok {
			from := c.present(o.value)
			if o.stated { // not of the value itself, which v is no name of
				for _, x := range c.names(o.value) {
					delete(from, x)
				}
			}
			out = and(out, from)
		}
	case *syntax.Select:
		if e.Safe {
			out = and(out, c.present(e.X))
		}
	case *syntax.Call:
		if f, ok := e.Fun.(*syntax.Select); ok && f.Safe {
			out = and(out, c.present(f.X))
		}
	}
	return out
}

// equal gives what x == y shows where it holds and where it does not.
func (c *checker) equal(x, y syntax.Expr) (holds, not facts) {
	if l, ok := x.(*syntax.Literal); ok && (l.Kind == "Null" || l.Kind == "Boolean") {
		x, y = y, x
	}
	if l, ok := y.(*syntax.Literal); ok && l.Kind == "Null" {
		return nil, c.present(x)
	} else if ok && l.Kind == "Boolean" {
		if holds, not = c.test(x); l.Value == "false" {
			holds, not = not, holds
		}
		return and(holds, c.present(x)), not
	}
	for _, side := range [][2]syntax.Expr{{x, y}, {y, x}} {
		if t := c.info.Types[side[1]]; t != nil && t != unknown && nonNull(t) == t {
			holds = and(holds, c.present(side[0]))
		}
	}
	return holds, nil
}

// shown records what a call that has answered shows: require, check
// and ensure that their condition holds, and ensureNotNull that its
// value is not null.
func (c *checker) shown(call *Call) {
	f := call.Func
	if f.Pkg != "kogo" || f.Owner != nil || len(call.Args) == 0 || len(call.Args[0]) == 0 {
		return
	}
	switch arg := call.Args[0][0]; f.Name {
	case "require", "check", "ensure":
		holds, _ := c.test(arg)
		c.assume(holds)
	case "ensureNotNull":
		c.assume(c.present(arg))
	}
}

// test gives what a condition, already checked, shows of names when
// it holds and when it does not.
func (c *checker) test(e syntax.Expr) (holds, not facts) {
	switch e := e.(type) {
	case *syntax.Ident:
		if v, _ := c.info.Uses[e].(*Var); v != nil && !v.Mutable {
			if o, ok := c.origins[v]; ok {
				return c.test(o.value)
			}
		}
	case *syntax.Unary:
		if e.Op == "!" {
			not, holds = c.test(e.X)
		}
	case *syntax.Is:
		return c.isShows(e.X, c.info.Types[e.Type]), nil
	case *syntax.Binary:
		switch e.Op {
		case "&&":
			xh, xn := c.test(e.X)
			yh, yn := c.test(e.Y)
			return and(and(xh, c.right[e]), yh), c.or(xn, and(xh, yn))
		case "||":
			xh, xn := c.test(e.X)
			yh, yn := c.test(e.Y)
			return c.or(xh, and(xn, yh)), and(and(xn, c.right[e]), yn)
		case "==":
			return c.equal(e.X, e.Y)
		case "!=":
			not, holds = c.equal(e.X, e.Y)
		case "?:": // x ?: false holds, and x ?: true does not, only where x is not null
			if l, ok := e.Y.(*syntax.Literal); ok && l.Kind == "Boolean" {
				if holds = c.present(e.X); l.Value == "true" {
					holds, not = nil, holds
				}
			}
		}
	}
	return holds, not
}

// isShows gives what x being a t, a variant, shows.
func (c *checker) isShows(x syntax.Expr, t Type) facts {
	out := c.present(x)
	for _, v := range c.names(x) {
		if t != nil && t != unknown {
			out[v] = t
		}
	}
	return out
}
