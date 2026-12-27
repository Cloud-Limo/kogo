package check

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Cloud-Limo/kogo/syntax"
)

// call checks a call: of a value of a function type, of a local fun,
// or of the one function its name and arguments choose.
func (c *checker) call(e *syntax.Call, want Type) Type {
	var (
		recv  syntax.Expr
		rt    Type // the receiver's type: recv's, or this's when none is written
		cands []*Func
		name  string
		safe  bool
		local bool // name is a local fun's
	)
	switch fun := e.Fun.(type) {
	case *syntax.Ident:
		name = fun.Name
		if c.scope.lookup(name) == nil && slices.ContainsFunc(c.unready, func(p *syntax.Param) bool { return p.Name == name }) {
			return c.callValue(e, c.expr(fun, nil)) // ident refuses it as uninitialized
		}
		switch o := c.scope.lookup(name).(type) {
		case *Var:
			return c.callValue(e, c.expr(fun, nil))
		case *Func:
			cands, local = []*Func{o}, true
		default:
			if c.shortVariant(fun, name) {
				return unknown
			}
			if rt = c.this(); rt != nil {
				cands = c.methods(rt, name)
			}
			if cands == nil {
				switch ok, v, clash := c.invoked(rt, false, name); {
				case clash != nil:
					c.loose(e.Args, nil)
					return c.errorf(fun, "ambiguous-call", "package %s declares both fun %s and val %s, and Kotlin calls the val where the fun's parameters do not fit: rename one", clash.name, name, name)
				case v != nil:
					if !c.thisMember(fun, name, false, len(e.Args), v.vis) {
						c.extended(fun, name, func(f *Func) bool { return called(f, e.Args) })
					}
					c.bindsAll(fun, name, rt, len(e.Args))
					c.see(fun, name, v.vis)
					c.demand(fun, name, v.vis)
					c.info.Uses[fun], c.info.Types[fun] = v, v.Type
					c.read(v)
					return c.callValue(e, v.Type)
				case ok:
					c.scopeFirst(fun, name, false, len(e.Args), func(f *Func) bool { return f.Kind == Fun && called(f, e.Args) })
					return c.callValue(e, c.expr(fun, nil))
				}
			}
			// this's interface fun comes before an extension, but in a
			// raise scope not before the core's forms (spec.md 9).
			member := cands != nil
			for _, f := range c.funcs(name) {
				if f.Kind == Fun && !c.otherTx(f) && (!member || f.Receiver == nil || c.form(f)) {
					cands = append(cands, f)
				}
			}
			if f := c.ctor(name); f != nil {
				cands = append(cands, f)
			}
		}
	case *syntax.Select:
		if len(e.Args) == 1 {
			if lit, ok := e.Args[0].Value.(*syntax.SQL); ok {
				return c.sql(e, lit)
			}
		}
		name = fun.Name
		if q := c.qualifier(fun.X); q != "" {
			c.notThis(fun.X)
			if d, _ := c.findType(q + "." + name); d != nil && d.Ctor != nil && c.visible(d.Ctor.vis) {
				cands = []*Func{d.Ctor}
			} else if d != nil && d.Ctor != nil {
				c.loose(e.Args, nil)
				if outer, _ := c.findType(q); outer == c.prelude("Either") {
					return c.errorf(fun, "either-constructor", "an Either is built with e.left() or a.right(), not with its constructor")
				}
				c.see(fun, q+"."+name+"'s constructor", d.Ctor.vis)
				return unknown
			} else if o := c.findObject(q); o != nil {
				cands = slices.DeleteFunc(slices.Clone(o.Methods), func(f *Func) bool { return f.Name != name })
			} else if d, a := c.built(q); d != nil && d.Kind == "enum class" && name == "valueOf" {
				c.seeBuilt(fun.X, q, d, a)
				if d.valueOf == nil {
					d.valueOf = &Func{Kind: ValueOf, Name: name, Params: []*Var{{Kind: Param, Name: "value", Type: tString}}, Result: self(d), Owner: d, vis: d.vis}
				}
				cands = []*Func{d.valueOf}
			}
			if len(cands) == 0 {
				c.loose(e.Args, nil)
				return c.errorf(fun, "unknown-name", "%s has no function %s", q, name)
			}
			break
		}
		recv, safe = fun.X, fun.Safe
		if c.packaged(fun) {
			c.loose(e.Args, nil)
			return unknown
		}
		if name != "toString" { // Raise's own in Kotlin: this stands as a value
			c.recv = recv
		}
		if rt = c.expr(recv, nil); rt == unknown {
			c.loose(e.Args, nil)
			return unknown
		}
		if safe {
			rt = nonNull(rt)
		}
		cands = c.methods(rt, name)
		// In Kotlin, this inside either { } is the Raise, and
		// this.raise(...) the scope's form (spec.md 9).
		if x, ok := recv.(*syntax.Ident); ok && x.Name == "this" && cands != nil && slices.ContainsFunc(c.funcs(name), c.form) {
			c.loose(e.Args, nil)
			return c.errorf(fun, "ambiguous-call", "in Kotlin this.%s inside either { } is the raise scope's %s, not %s's: rename %s's %s", name, name, rt, rt, name)
		}
		if ok, _, _ := c.invoked(rt, true, name); cands == nil && !ok {
			for _, f := range c.funcs(name) {
				if f.Kind == Fun && f.Receiver != nil && !c.otherTx(f) {
					cands = append(cands, f)
				}
			}
		}
	default:
		return c.callValue(e, c.expr(e.Fun, nil))
	}
	switch {
	case len(cands) > 0:
	case !c.holds(rt, recv != nil, name):
		c.loose(e.Args, nil)
		return c.noFunc(e.Fun, name, rt, recv != nil)
	case recv == nil:
		return c.callValue(e, c.expr(e.Fun, nil)) // a val of a function type
	default:
		// A property of a function type: its receiver is read already.
		t, _ := c.member(e.Fun, recv, rt, name)
		c.scopeFirst(implicit(e.Fun), name, false, len(e.Args), func(f *Func) bool { return f.Kind == Fun && called(f, e.Args) })
		if c.info.Types[e.Fun] = t; safe {
			c.info.Types[e.Fun] = nullable(t)
			return nullable(c.callValue(e, t))
		}
		return c.callValue(e, t)
	}
	t := c.resolve(e, e.Fun, name, cands, recv, rt, e.TypeArgs, e.Args, want)
	if call := c.info.Calls[e]; call != nil {
		c.info.Uses[e.Fun] = call.Func
		if f := call.Func; recv == nil && !local && (f.Kind == Fun && f.Receiver == nil && f.Owner == nil || f.Kind == Constructor) {
			// An extension fun on this was a candidate; an extension
			// val was not, nor a fun the raise scope alone takes, nor
			// one on a variant this may be.
			if !c.thisMember(e.Fun, name, false, len(e.Args), f.vis) {
				c.extended(e.Fun, name, func(f *Func) bool {
					_, was := c.receives(f, rt, true)
					return called(f, e.Args) && (f.Kind == Getter || rt == nil && onBare(f) || !was && c.raised(f.Receiver) == nil)
				})
			}
		} else if !local && (f.Kind == Method || f.Kind == Copy || f.Kind == Fun && f.Receiver != nil && !onBare(f) && c.raised(f.Receiver) == nil) {
			c.scopeFirst(implicit(e.Fun), name, false, len(e.Args), func(g *Func) bool { return g.Kind == Fun && onBare(g) && called(g, e.Args) })
		}
		if c.own[call.Func.file] {
			c.bindsAll(e.Fun, name, rt, len(e.Args))
		}
		c.fails(e, call)
		c.zoneOffset(e, call.Func)
		c.regexPattern(e, call.Func)
		c.layoutExample(e, call.Func)
		c.momentText(e, call.Func)
		c.sortKey(e, call)
		if IsWithIndex(call) && c.forIter != syntax.Expr(e) {
			c.errorf(e.Fun, "with-index", "withIndex() is only the subject of a for, as for ((i, x) in xs.withIndex()): Kotlin's gives an Iterable of IndexedValue, which Kogo has not; use mapIndexed { i, x -> ... }")
		}
		if f := call.Func; preludes(f) && (f.Name == "require" || f.Name == "check") {
			for _, a := range e.Args {
				if !isLambda(a) {
					c.panicsOnInput(e.Fun, f.Name, a.Value, "ensure, which takes the same arguments and")
				}
			}
		}
		if len(e.Args) == 1 {
			c.setOperand(e.Fun, call, e.Args[0].Value)
		}
		if id, ok := e.Fun.(*syntax.Ident); ok && call.Func.Receiver != nil && c.raised(call.Func.Receiver) == nil {
			c.narrowedThis(id)
		}
		// In Kotlin an extension on a type parameter, called on this
		// or on none, takes the Raise, as toString() does (spec.md 9).
		_, anyRecv := call.Func.Receiver.(*TypeParam)
		if x, ok := recv.(*syntax.Ident); ok && x.Name == "this" && c.raiseThis && anyRecv {
			c.raiseThisAt(x, rt)
		} else if id, ok := e.Fun.(*syntax.Ident); ok && c.raiseThis && (anyRecv || call.Func.Kind == ToString) {
			if v, ok := c.scope.lookup("this").(*Var); ok {
				c.raiseThisAt(id, v.Type)
			}
		}
	}
	if safe {
		t = nullable(t)
	}
	return t
}

// IsWithIndex reports whether a call is the prelude's withIndex().
func IsWithIndex(call *Call) bool {
	return call != nil && call.Func != nil && call.Func.Pkg == "kogo" && call.Func.Name == "withIndex"
}

// IsError reports whether a call is the prelude's error(message).
func IsError(call *Call) bool {
	return call != nil && call.Func != nil && preludes(call.Func) && call.Func.Name == "error"
}

// preludes reports whether f is a top-level fun of the package kogo.
func preludes(f *Func) bool { return f.Pkg == "kogo" && f.Receiver == nil && f.Owner == nil }

// panicsOnInput refuses, in a fun an api list names, a panic on what
// the caller sent, which an operation refuses instead
// (spec/15-operations.md 15.5): the prelude's require or check whose
// argument reads the operation's input, and x ?: error(message) whose
// x does. at is what panics, name how the author knows it, tested the
// value it tests and instead what to write. It is one form, read where
// it is written: a value found from the input, or a helper's argument,
// is not followed.
func (c *checker) panicsOnInput(at syntax.Node, name string, tested syntax.Expr, instead string) {
	fn, _ := c.owner.(*Func)
	in := c.inputs[fn]
	if in == nil {
		return
	}
	reads := false
	syntax.Walk(tested, func(n syntax.Node) {
		if id, ok := n.(*syntax.Ident); ok && c.info.Uses[id] == Object(in) {
			reads = true
		}
	})
	if reads {
		c.errorf(at, "panics-on-input", "%s panics on what %s's caller sent, and the server answers a 500: refuse instead, with %s answers the message to the caller", name, fn.Name, instead)
	}
}

// zoneOffset refuses kogo.time's ZoneId.of on a string literal that
// is an offset ID, outside Kogo's subset (prelude/time.kg); any other
// string is refused when the program runs.
func (c *checker) zoneOffset(e *syntax.Call, f *Func) {
	if f.Pkg != "kogo.time" || f.Owner == nil || f.Owner.Name != "ZoneId" || f.Name != "of" || len(e.Args) != 1 {
		return
	}
	if s, ok := e.Args[0].Value.(*syntax.StringLit); ok && len(s.Parts) == 1 {
		if l, ok := s.Parts[0].(*syntax.Literal); ok && offsetID.MatchString(l.Value) {
			c.errorf(s, "zone-offset", "ZoneId.of takes a region name, such as Australia/Melbourne; offsets are not supported (prelude/time.kg)")
		}
	}
}

// regexPattern refuses kogo.text's Re2 on a string literal that
// Go's regexp, which reads the pattern when the program runs, cannot
// compile (spec.md 12); a pattern built by a template is not read.
func (c *checker) regexPattern(e *syntax.Call, f *Func) {
	if f.Pkg != "kogo.text" || f.Owner != nil || f.Receiver != nil || f.Name != "Re2" || len(e.Args) != 1 {
		return
	}
	if s, ok := e.Args[0].Value.(*syntax.StringLit); ok && len(s.Parts) == 1 {
		if l, ok := s.Parts[0].(*syntax.Literal); ok {
			if _, err := regexp.Compile(l.Value); err != nil {
				c.errorf(s, "regex-pattern", "Go cannot read this pattern: %s. An Re2's pattern is RE2's, as Go reads it, not Kotlin's: write it in Go's syntax (spec 12)", strings.TrimPrefix(err.Error(), "error parsing regexp: "))
			}
		}
	}
}

// layoutExample holds kogo.time's layout to its limits (prelude/time.kg):
// its example is a literal, read here as Go's Format reads it, a piece
// at a time and the longest first, and holds only the pieces Kogo
// lists, at least one, and none its first argument's type lacks.
func (c *checker) layoutExample(e *syntax.Call, f *Func) {
	if f.Pkg != "kogo.time" || f.Name != "layout" || f.Receiver != nil || len(f.Params) != 2 || len(e.Args) != 2 {
		return
	}
	at, _ := f.Params[0].Type.(*Named)
	if at == nil {
		return
	}
	arg := e.Args[1]
	if e.Args[0].Name == "example" {
		arg = e.Args[0]
	}
	s, ok := arg.Value.(*syntax.StringLit)
	text := ""
	for i := 0; ok && i < len(s.Parts); i++ {
		var l *syntax.Literal
		if l, ok = s.Parts[i].(*syntax.Literal); ok {
			text += l.Value
		}
	}
	if !ok {
		c.errorf(arg.Value, "layout-literal", "layout takes its example as a string literal with no template in it, as layout(day, \"02 Jan 2006\"): put any words in a template around the call (prelude/time.kg)")
		return
	}
	var pieces []string
	stray := ""
	for i := 0; i < len(text); {
		p := layoutPiece(text[i:])
		r, n := utf8.DecodeRuneInString(text[i:])
		switch {
		case p != "":
			pieces, n = append(pieces, p), len(p)
		case r == '_' && strings.HasPrefix(text[i+1:], "_2"):
			stray = cmp.Or(stray, "__2")
		case r == '_' && strings.HasPrefix(text[i+1:], "2") && !strings.HasPrefix(text[i+1:], "2006"):
			stray = cmp.Or(stray, "_2")
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			stray = cmp.Or(stray, string(r))
		}
		i += n
	}
	switch {
	case pieces == nil:
		c.errorf(s, "layout-empty", "layout's example holds no piece of Go's reference layout, the moment Monday 2 January 2006, 3:04:05 pm, MST, -0700 written the way the answer should look, as \"02 Jan 2006\" (prelude/time.kg)")
		return
	case stray != "":
		c.errorf(s, "layout-word", "%q is no piece of layout's example, which holds only the pieces prelude/time.kg lists, spaces and punctuation (Go would read the 5 of \"Top 5\" as the second): put the words in a template around the call, as \"Top 5 for ${layout(day, \"2 Jan\")}\"", stray)
		return
	}
	for _, p := range pieces {
		kind := layoutKinds[p]
		if (at.Decl.Name == "LocalDate" && kind != "date") || (at.Decl.Name == "LocalTime" && kind != "time") {
			c.errorf(s, "layout-kind", "a %s has no %s, and %s in layout's example writes one: take it out, or write a ZonedDateTime (prelude/time.kg)", at.Decl.Name, kind, p)
			return
		}
	}
}

// momentText holds kogo.time's moment to a string literal, with no
// template in it, that Go's time.Parse reads as RFC 3339: the one call
// Moment makes when the program runs (prelude/time.kg).
func (c *checker) momentText(e *syntax.Call, f *Func) {
	if f.Pkg != "kogo.time" || f.Name != "moment" || f.Receiver != nil || f.Owner != nil || len(e.Args) != 1 {
		return
	}
	const shown = "as moment(\"2025-07-31T14:01:00Z\") or moment(\"2016-05-01T00:00:00+10:00\") (prelude/time.kg)"
	s, ok := e.Args[0].Value.(*syntax.StringLit)
	var l *syntax.Literal
	if ok && len(s.Parts) == 1 {
		l, ok = s.Parts[0].(*syntax.Literal)
	}
	if !ok || len(s.Parts) > 1 {
		c.errorf(e.Args[0].Value, "moment-literal", "moment takes its text as a string literal with no template in it, %s", shown)
		return
	}
	text := ""
	if l != nil {
		text = l.Value
	}
	if _, err := time.Parse(time.RFC3339, text); err != nil {
		why := err.Error()
		var pe *time.ParseError
		if errors.As(err, &pe) {
			why = cmp.Or(strings.TrimPrefix(pe.Message, ": "), fmt.Sprintf("cannot read %q where it expects %q", pe.ValueElem, pe.LayoutElem))
		}
		c.errorf(s, "moment-text", "Go cannot read this as RFC 3339 (%s): write a date, a time to the second and an offset, %s", why, shown)
	}
}

// layoutKinds are the pieces of Go's reference layout that Kogo takes,
// each with what it writes.
var layoutKinds = map[string]string{
	"2006": "date", "06": "date", "January": "date", "Jan": "date", "01": "date", "1": "date",
	"02": "date", "2": "date", "Monday": "date", "Mon": "date",
	"15": "time", "03": "time", "3": "time", "04": "time", "05": "time", "PM": "time", "pm": "time",
	"MST": "zone", "-07:00": "zone", "-0700": "zone", "-07": "zone",
}

// layoutPiece gives the piece of Kogo's list that text begins with, by
// Go's rules (time.nextStdChunk): the longest first, and Jan or Mon only
// when no lower-case letter follows. Any other of Go's pieces begins
// with a letter or digit that is none of Kogo's, but _2 and __2.
func layoutPiece(text string) string {
	for _, p := range []string{"January", "Monday", "MST", "2006", "-07:00", "-0700", "-07", "15", "PM", "pm"} {
		if strings.HasPrefix(text, p) {
			return p
		}
	}
	for _, p := range []string{"Jan", "Mon"} {
		if rest, ok := strings.CutPrefix(text, p); ok && (rest == "" || rest[0] < 'a' || rest[0] > 'z') {
			return p
		}
	}
	switch {
	case len(text) >= 2 && text[0] == '0' && text[1] >= '1' && text[1] <= '6':
		return text[:2]
	case text[0] == '1' || text[0] == '2' || text[0] == '3':
		return text[:1]
	}
	return ""
}

// sortKey refuses the prelude's sortedBy, sortedByDescending, minBy,
// maxByOrNull and minByOrNull on a key, and maxOrNull and minOrNull on
// an element, whose type Kogo does not order (spec.md 12), where
// Kotlin orders any Comparable and refuses the rest at compile time.
// minBy's, maxByOrNull's and minByOrNull's key and the element may not
// be null, as in Kotlin, where a T? is not Comparable.
func (c *checker) sortKey(e *syntax.Call, call *Call) {
	f := call.Func
	if f.Pkg != "kogo" || f.Receiver == nil {
		return
	}
	var k Type
	var at syntax.Node
	what, orders, may, fix := "key", "orders only by", ", or one of these that may be null", "give it one of these, such as a field of the %[2]s"
	switch {
	case (f.Name == "sortedBy" || f.Name == "sortedByDescending") && len(call.TypeArgs) == 2 && len(e.Args) == 1:
		k, at = nonNull(call.TypeArgs[1]), e.Args[0].Value
	case (f.Name == "minBy" || f.Name == "maxByOrNull" || f.Name == "minByOrNull") && len(call.TypeArgs) == 2 && len(e.Args) == 1:
		k, at, may = call.TypeArgs[1], e.Args[0].Value, ""
		if _, ok := k.(*Nullable); ok {
			fix = "give it a default with ?:"
		}
	case (f.Name == "maxOrNull" || f.Name == "minOrNull") && len(call.TypeArgs) == 1 && len(e.Args) == 0:
		k, at, what, orders, may, fix = call.TypeArgs[0], e.Fun, "list's element", "finds the "+map[string]string{"maxOrNull": "largest", "minOrNull": "smallest"}[f.Name]+" only of", "", "map the list to one of these first, as mapNotNull does to drop a null"
	default:
		return
	}
	if k == unknown || is(k, tInt) || is(k, tLong) || is(k, tDouble) || is(k, tString) || is(k, tChar) || is(k, tBoolean) {
		return
	}
	if d := named(k); d != nil && d.Pkg == "kogo.time" && d.Name == "Instant" {
		return
	}
	c.errorf(at, "sort-key", "this %[1]s is a %[2]s, and %[3]s %[4]s an Int, a Long, a Double, a String, a Char, a Boolean or an Instant%[5]s: "+fix+" (spec 12)", what, k, f.Name, orders, may)
}

// setOperand refuses a Set's + or - of one element, arg, where that
// is a List or a Set (spec.md 12): Kotlin reads such an operand as the
// elements to add or remove, through its Iterable<Any> overload. A
// List's + of one element is refused so too, with list-operand.
func (c *checker) setOperand(at syntax.Node, call *Call, arg syntax.Expr) {
	f := call.Func
	r, ok := f.Receiver.(*Named)
	if f.Pkg != "kogo" || !ok || f.Name != "plus" && f.Name != "minus" || len(f.Params) != 1 {
		return
	}
	code, what, does := "set-operand", "a Set's + or -", "add or remove"
	switch {
	case r.Decl == c.prelude("List") && f.Name == "plus":
		code, what, does = "list-operand", "a List's +", "add"
	case r.Decl != c.prelude("Set"):
		return
	}
	if _, one := f.Params[0].Type.(*TypeParam); !one {
		return
	}
	if n, ok := c.info.Types[arg].(*Named); ok && (n.Decl == c.prelude("List") || n.Decl == c.prelude("Set")) {
		c.errorf(at, code, "this is a %[1]s, and Kotlin takes a List or a Set after %[2]s as the elements to %[3]s: write %[4]sOf(...) around it to %[3]s it whole (spec 12)", n, what, does, strings.ToLower(r.Decl.Name))
	}
}

// offsetID is java.time's rule for an ID that ZoneId.of reads as an
// offset: Z, a sign, or UTC, GMT or UT and then a sign.
var offsetID = regexp.MustCompile(`^(Z$|[+-]|(UTC|GMT|UT)[+-])`)

// holds reports whether name is a val: a property of a value of type
// rt, or when the call names no receiver, a top-level val.
func (c *checker) holds(rt Type, written bool, name string) bool {
	if n, ok := rt.(*Named); ok && slices.ContainsFunc(n.Decl.Props, func(v *Var) bool { return v.Name == name }) {
		return true
	}
	return !written && slices.ContainsFunc(c.homes(name), func(p *pkg) bool { return c.val(p, name) != nil })
}

// invoked reports whether Kotlin calls name(...) as a val that holds a
// function, before any fun of that name not a member (spec.md 5.2): a
// property of rt; or, when the call names no receiver and rt has no
// such property, the first of homes' levels with a function-typed val
// and no receiver-less fun, top. clash is an import that holds both,
// whose fun Kotlin calls only where it fits.
func (c *checker) invoked(rt Type, written bool, name string) (ok bool, top *Var, clash *pkg) {
	if n, isNamed := rt.(*Named); isNamed {
		for _, v := range n.Decl.Props {
			if v.Name == name {
				_, ok = subst(v.Type, bind(n.Decl.Params, n.Args)).(*FuncType)
				if ok || written {
					return ok, nil, nil
				}
			}
		}
	}
	if written {
		return false, nil, nil
	}
	for _, p := range c.homes(name) {
		fun := slices.ContainsFunc(p.funcs[name], func(f *Func) bool {
			return f.Kind == Fun && f.Receiver == nil && c.visible(f.vis)
		})
		v := c.val(p, name)
		if v != nil {
			_, isFunc := v.Type.(*FuncType)
			if !isFunc {
				v = nil
			}
		}
		switch {
		case fun && v != nil && p == c.imports[c.file][name] && p != c.pkg:
			return false, nil, p
		case fun:
			return false, nil, nil
		case v != nil:
			return true, v, nil
		}
	}
	return false, nil, nil
}

// noFunc reports a call of a name that no function in scope has.
func (c *checker) noFunc(at syntax.Node, name string, rt Type, member bool) Type {
	for _, p := range c.homes(name) {
		for _, f := range p.funcs[name] {
			if !c.visible(f.vis) {
				c.see(at, name, f.vis)
				return unknown
			}
		}
	}
	d, a := c.built(name)
	switch {
	case member && notKogo[name][0] == "":
		var homes []string
		for _, p := range c.pkgs {
			if slices.ContainsFunc(p.funcs[name], func(f *Func) bool { _, ok := c.receives(f, rt, true); return ok && c.visible(f.vis) }) {
				homes = append(homes, p.name+"."+name)
			}
		}
		if slices.Sort(homes); homes != nil {
			return c.errorf(at, "unknown-name", "a %s has no function %s: add import %s", rt, name, strings.Join(homes, " or import "))
		}
		if d := named(nonNull(rt)); d != nil && d.file != nil && strings.HasPrefix(d.file.Name, "prelude/") {
			return c.errorf(at, "unknown-name", "a %s has no function %s: the ones Kogo has are declared in %s", rt, name, d.file.Name)
		}
		return c.errorf(at, "unknown-name", "a %s has no function %s", rt, name)
	case a != nil && !member && !c.visible(a.vis):
		c.see(at, name, a.vis)
		return unknown
	case a != nil && !member && d == nil:
		t := c.aliased(a).String()
		if n := named(nonNull(c.aliased(a))); n != nil {
			t = n.Name
		}
		return c.errorf(at, "unknown-name", "%s is a typealias, which builds a value only where it names a data class and nothing more, no type argument and no ?: write %s, the type's own name", name, t)
	case member || d == nil:
		return c.missing(at, name)
	case d.Ctor != nil:
		c.see(at, d.Name+"'s constructor", d.Ctor.vis)
		return unknown
	}
	return c.errorf(at, "not-callable", "%s is a type with no constructor: only a data class is made by calling its name", name)
}

// methods gives the members called name of a value of type rt: its
// interfaces' funs, and a data class's copy and toString.
func (c *checker) methods(rt Type, name string) []*Func {
	n, ok := rt.(*Named)
	if !ok {
		return nil
	}
	var out []*Func
	decls := []*TypeDecl{n.Decl}
	for _, s := range n.Decl.Supers {
		decls = append(decls, s.Decl)
	}
	for _, d := range decls {
		for _, f := range d.Methods {
			if f.Kind == Method && f.Name == name {
				out = append(out, f)
			}
		}
	}
	if d := n.Decl; out == nil && d.Kind == "data class" && (name == "copy" || name == "toString") {
		if d.copy == nil {
			f := Func{TypeParams: d.Params, Receiver: self(d), Owner: d, vis: d.vis, owners: len(d.Params)}
			d.copy, d.toString = &f, &Func{}
			*d.toString = f
			d.copy.vis = d.Ctor.vis // copy builds a value, as the constructor does
			d.copy.Kind, d.copy.Name, d.copy.Params, d.copy.Result = Copy, "copy", d.Props, self(d)
			d.toString.Kind, d.toString.Name, d.toString.Result = ToString, "toString", tString
		}
		out = []*Func{d.copy}
		if name == "toString" {
			out = []*Func{d.toString}
		}
	}
	return out
}

// callValue checks a call of a value of a function type.
func (c *checker) callValue(e *syntax.Call, t Type) Type {
	ft, ok := t.(*FuncType)
	named := slices.ContainsFunc(e.Args, func(a *syntax.Arg) bool { return a.Name != "" })
	switch {
	case t == unknown:
		c.loose(e.Args, nil)
		return unknown
	case !ok:
		c.loose(e.Args, nil)
		return c.errorf(e.Fun, "not-callable", "this is a %s, which is not a function and cannot be called", t)
	case len(e.Args) != len(ft.Params) || named || e.TypeArgs != nil:
		c.loose(e.Args, nil)
		return c.errorf(e.Fun, "arguments", "this %s is called with its %d arguments in order, with no names and no type arguments", ft, len(ft.Params))
	}
	call := &Call{}
	for i, a := range e.Args {
		c.value(a.Value, ft.Params[i])
		call.Args = append(call.Args, []syntax.Expr{a.Value})
	}
	c.info.Calls[e] = call
	return ft.Result
}

// loose checks the arguments of a call that failed, each on its own,
// leaving out those in done.
func (c *checker) loose(args []*syntax.Arg, done map[syntax.Expr]Type) {
	for _, a := range args {
		if _, ok := done[a.Value]; ok {
			continue
		}
		if l, ok := a.Value.(*syntax.Lambda); ok {
			params := make([]Type, max(len(l.Params), 1))
			for i := range params {
				params[i] = unknown
			}
			outer := c.raise // it may be a raise scope's block: say no more
			c.raise = unknown
			c.lambda(l, params, nil)
			c.raise = outer
		} else if t := c.expr(a.Value, nil); done != nil {
			done[a.Value] = t
		}
	}
}

// A candidate is a function that a call may mean, the type parameters
// settled for it so far, and what fills each of its parameters.
type candidate struct {
	f      *Func
	b      binding
	placed [][]syntax.Expr
}

// resolve chooses among the functions called name the one that a call
// means (spec.md 5.2), settles its type arguments (5.1) and gives the
// call's type. at is the call, where is its name, recv its receiver
// when one is written, and rt the type it is called on, or nil.
func (c *checker) resolve(at, where syntax.Node, name string, cands []*Func, recv syntax.Expr, rt Type, typeArgs []syntax.Type, args []*syntax.Arg, want Type) Type {
	// Keep the candidates whose receiver fits, and the count and the
	// names of whose arguments fit.
	var left []candidate
	why, bare := "", false // why one dropped out; whether one would fit the receiver were it not null
	for _, f := range cands {
		b, ok := c.receives(f, rt, recv != nil)
		if _, null := rt.(*Nullable); !ok && null && !bare {
			_, bare = c.receives(f, nonNull(rt), recv != nil)
		}
		if !ok && rt == nil {
			why = "is called on a value"
			continue
		} else if !ok {
			why = fmt.Sprintf("is not called on a %s", rt)
			continue
		}
		placed, fault := place(f, args)
		if fault != "" {
			why = fault
			continue
		}
		left = append(left, candidate{f, b, placed})
	}
	// When several are left, Kotlin's order may choose; else the types
	// of the arguments that are not lambdas; else what one lambda returns.
	typed := map[syntax.Expr]Type{}
	if k, t, ok := c.ranked(left, args); ok {
		left, typed[args[0].Value] = []candidate{k}, t
	}
	if len(left) > 1 {
		for _, a := range args {
			if _, lambda := a.Value.(*syntax.Lambda); !lambda {
				typed[a.Value] = c.expr(a.Value, nil)
			}
		}
		all := slices.Clone(left)
		left = slices.DeleteFunc(left, func(k candidate) bool { return !c.accepts(k, typed, false) })
		omits := func(k candidate) int { // the defaults it leaves out
			return len(slices.DeleteFunc(slices.Clone(k.placed), func(as []syntax.Expr) bool { return as != nil }))
		}
		for _, k := range all {
			if slices.ContainsFunc(left, func(l candidate) bool {
				return !c.nearer(name, k.f, l.f) && (c.nearer(name, l.f, k.f) || c.beats(l, k) && (k.f == l.f || fromPrelude(l) || omits(l) < omits(k) || !c.beats(k, l)))
			}) {
				continue
			}
			if why := c.unjoined(k, typed); why != "" && len(left) > 0 {
				c.loose(args, typed)
				does := "Kotlin calls the first of these and Kogo would call the second"
				if !c.nearer(name, k.f, left[0].f) {
					does = "both of these fit in Kotlin, which calls the first or, where neither is the narrower, refuses the call"
				}
				return c.errorf(where, "ambiguous-call", "%s, for which Kotlin finds a common type and Kogo does not (spec.md 5.2), so %s: give them one type, or rename one of %s", why, does, describe(k.f, nil)+"; "+describe(left[0].f, nil))
			}
		}
		if len(left) == 1 {
			for _, k := range all {
				if k.f != left[0].f && !(fromPrelude(k) && fromPrelude(left[0])) && c.accepts(k, typed, true) {
					c.loose(args, typed)
					return c.errorf(where, "ambiguous-call", "in Kotlin a whole number written inside an argument here may be an Int or a Long, so either of these may be the one called: bind that argument to a val first, or rename one of %s", describe(left[0].f, nil)+"; "+describe(k.f, nil))
				}
			}
		}
		if len(left) > 1 && !slices.ContainsFunc(left, func(k candidate) bool { return !fromPrelude(k) }) {
			left = c.byLambda(left, typed) // only the prelude's, as only Kotlin's library (spec.md 5.2)
		}
	}
	sigs := func(fs []*Func) string { // for the errors only
		var out []string
		for _, f := range fs {
			out = append(out, describe(f, nil))
		}
		return strings.Join(out, "; ")
	}
	vague := func(t Type) bool {
		f, ok := t.(*FuncType)
		return t == unknown || ok && f.Result == unknown
	}
	switch {
	case len(left) == 1:
		return c.apply(at, where, left[0], recv, typeArgs, typed, want)
	case len(left) > 1 && slices.ContainsFunc(slices.Collect(maps.Values(typed)), vague):
		c.loose(args, typed)
		return unknown // an argument failed, so nothing chooses: say no more
	case len(left) > 1:
		c.loose(args, typed)
		var fs []*Func
		for _, k := range left {
			fs = append(fs, k.f)
		}
		if slices.ContainsFunc(fs, c.form) && slices.ContainsFunc(fs, func(f *Func) bool { return f.Kind == Method }) {
			return c.errorf(where, "ambiguous-call", "both the raise scope's %s and %s's fit this call, and nothing ranks them: rename %s's %s", name, rt, rt, name)
		}
		return c.errorf(where, "ambiguous-call", "%d declarations of %s fit this call and nothing ranks them: rename one of %s", len(left), name, sigs(fs))
	case bare:
		c.loose(args, typed)
		return c.errorf(where, "nullable", "this %s may be null: %s", rt, c.nullFix(recv, "write ?."+name+", or test it for null first"))
	case len(cands) == 1 && rt != nil && strings.HasPrefix(why, "is not called on"):
		c.loose(args, typed)
		return c.errorf(where, "arguments", "a %s has no function %s: the one %s is %s", rt, name, name, sigs(cands))
	case len(cands) == 1:
		c.loose(args, typed)
		return c.errorf(where, "arguments", "%s %s: it is %s", name, why, sigs(cands))
	}
	c.loose(args, typed)
	if (name == "toString" || name == "joinToString") && rt != nil && c.charText(where, rt, "by "+name+"()") {
		return unknown
	}
	var types []string
	for _, a := range args {
		if _, lambda := a.Value.(*syntax.Lambda); !lambda {
			types = append(types, typed[a.Value].String())
		} else if got, ok := typed[a.Value].(*FuncType); ok {
			types = append(types, "a lambda giving "+got.Result.String())
		} else {
			types = append(types, "a lambda")
		}
	}
	on := ""
	if rt != nil && !slices.ContainsFunc(cands, func(f *Func) bool { _, ok := c.receives(f, rt, recv != nil); return ok }) {
		on = fmt.Sprintf(" on a %s", rt) // no candidate takes this receiver: say which it is
	}
	return c.errorf(where, "no-overload", "no %s%s fits this call with (%s): the candidates are %s", name, on, strings.Join(types, ", "), sigs(cands))
}

// ctor gives the constructor that a call of name in the file at hand
// may mean, its type's or one a typealias of the name builds by, or nil.
func (c *checker) ctor(name string) *Func {
	d, a := c.built(name)
	if d == nil || d.Ctor == nil || !c.visible(d.Ctor.vis) || a != nil && !c.visible(a.vis) {
		return nil
	}
	return d.Ctor
}

func fromPrelude(k candidate) bool { return kept(k.f.Pkg) }

// kept reports whether a package's name is the prelude's or kogox's,
// which Kogo keeps (spec.md 12), and no program or extension takes.
func kept(pkg string) bool {
	return pkg == "kogo" || strings.HasPrefix(pkg, "kogo.") || strings.HasPrefix(pkg, "kogox.")
}

// ranked takes Kotlin's order where the prelude's forms of one
// parameter left include an element form, a bare T, as a List's +
// and a Set's + and - do (spec.md 5.2): the operand is read as each
// collection form wants it, in the order declared, and the first it
// fits without an error is taken. A form it does not fit leaves no
// error behind, and the operand is read again as resolve reads it.
func (c *checker) ranked(left []candidate, args []*syntax.Arg) (candidate, Type, bool) {
	elem := func(k candidate) bool { _, ok := k.f.Params[0].Type.(*TypeParam); return ok }
	other := func(k candidate) bool { return !fromPrelude(k) || len(k.f.Params) != 1 }
	if len(args) != 1 || !slices.ContainsFunc(left, elem) || slices.ContainsFunc(left, other) {
		return candidate{}, nil, false
	} else if _, lambda := args[0].Value.(*syntax.Lambda); lambda {
		return candidate{}, nil, false
	}
	for _, k := range left {
		want := subst(k.f.Params[0].Type, k.b)
		if elem(k) || open(want, k.b) {
			continue
		}
		errs, stmts, acted, tried := c.errs, c.stmts[c.owner], c.acted, len(c.tried)
		c.trials++
		t := c.expr(args[0].Value, want)
		c.trials--
		if len(c.errs) == len(errs) && c.accepts(k, map[syntax.Expr]Type{args[0].Value: t}, false) {
			if c.trials == 0 {
				c.tried = nil
			}
			return k, t, true
		}
		c.errs, c.acted = errs, acted
		if len(stmts) < len(c.stmts[c.owner]) {
			c.stmts[c.owner] = stmts
		}
		for i := len(c.tried) - 1; i >= tried; i-- { // the Vars it declared, which a second reading declares again
			at := c.tried[i]
			if c.info.Vars[at] = c.info.Vars[at][:len(c.info.Vars[at])-1]; len(c.info.Vars[at]) == 0 {
				delete(c.info.Vars, at)
			}
		}
		c.tried = c.tried[:tried]
	}
	return candidate{}, nil, false
}

// receives reports whether f can be called on a receiver of type rt,
// nil when there is none, and settles the type parameters that the
// receiver mentions (spec.md 5.1, rule 1).
func (c *checker) receives(f *Func, rt Type, written bool) (binding, bool) {
	b := binding{}
	for _, p := range f.TypeParams {
		b[p] = nil
	}
	if e := c.either(c.result); e != nil && c.txRaise(f) {
		b[f.TypeParams[0]] = e // the enclosing fun's (spec.md 10.7)
	}
	switch {
	case f.Receiver == nil:
		return b, !written
	case f.Receiver == unknown: // its declaration failed: say no more
		return b, true
	case !written && c.raised(f.Receiver) != nil:
		// Called on the raise scope around the call; fails checks it.
		if c.raise != nil {
			unify(c.raised(f.Receiver), c.raise, b, func(p *TypeParam, t Type) { b[p] = t })
		}
		return b, true
	case rt == nil:
		return b, false
	}
	unify(f.Receiver, rt, b, func(p *TypeParam, t Type) { b[p] = t })
	return b, fits(rt, subst(f.Receiver, b))
}

func vararg(p *Var) bool {
	d, ok := p.Decl.(*syntax.Param)
	return ok && d.Vararg
}

// place gives what fills each parameter of f, or says why the count
// or the names of the arguments do not fit it.
func place(f *Func, args []*syntax.Arg) ([][]syntax.Expr, string) {
	placed := make([][]syntax.Expr, len(f.Params))
	next, moved := 0, false // moved: a named argument stood out of its place
	for n, a := range args {
		i := next
		switch {
		case a.Name != "":
			if i = slices.IndexFunc(f.Params, func(p *Var) bool { return p.Name == a.Name }); i < 0 {
				return nil, "has no parameter named " + a.Name
			}
			moved = moved || i != n
		case moved && !a.Trailing:
			return nil, "is given an argument by place after one named out of its place, which kotlinc refuses: name this one too"
		case a.Trailing:
			i = len(f.Params) - 1
		case i < len(f.Params) && !vararg(f.Params[i]):
			next++
		}
		if i < 0 || i >= len(f.Params) {
			return nil, fmt.Sprintf("takes %d arguments, and %d are written", len(f.Params), len(args))
		}
		if placed[i] != nil && !vararg(f.Params[i]) {
			return nil, "is given " + f.Params[i].Name + " twice"
		}
		placed[i] = append(placed[i], a.Value)
	}
	for i, p := range f.Params {
		d, _ := p.Decl.(*syntax.Param)
		if placed[i] == nil && f.Kind != Copy && !vararg(p) && (d == nil || d.Default == nil) {
			return nil, "needs an argument for " + p.Name
		}
	}
	return placed, ""
}

// lambdaParam gives the function type of a parameter that a lambda
// fills, or nil when the argument is not a lambda or the parameter
// not of a function type.
func lambdaParam(p *Var, a syntax.Expr) *FuncType {
	ft, _ := nonNull(p.Type).(*FuncType)
	if _, ok := a.(*syntax.Lambda); !ok {
		return nil
	}
	return ft
}

// settle applies rule 2 of spec.md 5.1: the arguments already read
// settle the type parameters they mention, several by their common
// type. It gives a type parameter whose arguments have none.
func settle(k candidate, typed map[syntax.Expr]Type) (*TypeParam, []Type) {
	found := map[*TypeParam][]Type{}
	for i, p := range k.f.Params {
		for _, a := range k.placed[i] {
			if t, ok := typed[a]; ok && lambdaParam(p, a) == nil {
				unify(p.Type, t, k.b, func(tp *TypeParam, t Type) { found[tp] = append(found[tp], t) })
			}
		}
	}
	for _, tp := range k.f.TypeParams {
		ts := found[tp]
		if ts == nil {
			continue
		}
		all := ts[0]
		for _, t := range ts[1:] {
			var ok bool
			if all, ok = join(all, t); !ok {
				return tp, ts
			}
		}
		k.b[tp] = all
	}
	return nil, nil
}

// wholeLiteral reports whether e is a whole-number literal, which is
// a Long where one is expected (spec.md section 3).
func wholeLiteral(e syntax.Expr) bool {
	if u, ok := e.(*syntax.Unary); ok && u.Op == "-" {
		e = u.X
	}
	l, ok := e.(*syntax.Literal)
	return ok && l.Kind == "Int"
}

// accepts reports whether the arguments read so far fit a candidate:
// a lambda fits any parameter of a function type. With long, Int and
// Long are one type in an argument that holds a whole-number literal
// and has an Int in its type: Kotlin types that literal by the
// parameter, and Kogo has read the argument on its own (spec.md 5.2).
func (c *checker) accepts(k candidate, typed map[syntax.Expr]Type, long bool) bool {
	if tp, _ := settle(k, typed); tp != nil {
		return false
	}
	for i, p := range k.f.Params {
		want := subst(p.Type, k.b)
		for _, a := range k.placed[i] {
			t, read := typed[a]
			_, lambda := a.(*syntax.Lambda)
			_, generic := p.Type.(*TypeParam)
			switch {
			case lambda && lambdaParam(p, a) == nil && !generic:
				return false
			case read && !fits(t, want) && !(wholeLiteral(a) && fits(tLong, want)) &&
				!(long && holdsWhole(a) && !same(t, longer(t)) && fits(longer(t), longer(want))):
				return false
			}
		}
	}
	return true
}

// nearer reports whether Kotlin finds f, called name, before g, and so
// calls it where both fit, however narrow g is: an extension, then a
// fun with no receiver, and of two of a kind the import's, then the
// package's own, then the prelude's.
func (c *checker) nearer(name string, f, g *Func) bool {
	rank := func(f *Func) int {
		home := slices.IndexFunc(c.homes(name), func(p *pkg) bool { return p.name == f.Pkg })
		if f.Receiver == nil {
			return home + 3 // after each of homes' three
		}
		return home
	}
	return rank(f) < rank(g)
}

// beats reports whether l is as narrow as k, where both fit and Kotlin
// finds neither first: l has no type parameters, or l's own types would
// each fit k. Where each beats the other, Kotlin calls the one that
// leaves fewer defaults out, and refuses the call where they leave out
// as many. The prelude's own always do: ranked has Kotlin's order for
// them.
func (c *checker) beats(l, k candidate) bool {
	if len(l.f.TypeParams) == 0 || fromPrelude(l) {
		return true
	}
	b, ok := c.receives(k.f, l.f.Receiver, l.f.Receiver != nil)
	as, typed := candidate{k.f, b, make([][]syntax.Expr, len(k.placed))}, map[syntax.Expr]Type{}
	for i, args := range l.placed {
		for _, a := range args {
			e := &syntax.Ident{} // stands for an argument of the type l takes a as
			typed[e] = l.f.Params[i].Type
			j := slices.IndexFunc(k.placed, func(as []syntax.Expr) bool { return slices.Contains(as, a) })
			as.placed[j] = append(as.placed[j], e)
		}
	}
	c.unjoined(as, typed)
	return ok && c.accepts(as, typed, false) && !slices.ContainsFunc(k.f.TypeParams, func(p *TypeParam) bool {
		return b[p] == unknown && slices.ContainsFunc(k.f.Params, func(v *Var) bool { return !widens(v.Type, p) })
	})
}

// widens reports whether t with a wider type for p takes all it took.
func widens(t Type, p *TypeParam) bool {
	return fits(subst(t, binding{p: tNothing}), subst(t, binding{p: tInt}))
}

// unjoined says which types settle a type parameter of k and have no
// common type, where k would accept the arguments if they had one, or
// gives "". Kogo settles by the receiver alone what it mentions; Kotlin
// widens that for an argument, where the receiver's type lets it.
func (c *checker) unjoined(k candidate, typed map[syntax.Expr]Type) string {
	on, why := maps.Clone(k.b), ""
	for p := range on {
		if widens(k.f.Receiver, p) {
			k.b[p] = nil
		}
	}
	clash := func(what string, p *TypeParam, ts []Type) {
		k.b[p] = unknown
		if why == "" {
			why = fmt.Sprintf("%s that settle %s are %s", what, p.Name, list("", ts, ""))
		}
	}
	for p, ts := settle(k, typed); p != nil; p, ts = settle(k, typed) {
		clash("the arguments", p, ts)
	}
	for _, p := range k.f.TypeParams {
		if t := k.b[p]; t != nil && on[p] != nil && !same(t, on[p]) {
			clash("the receiver and the argument", p, []Type{on[p], t})
		}
	}
	if !c.accepts(k, typed, true) {
		return ""
	}
	return why
}

// holdsWhole reports whether a whole-number literal is anywhere in e.
func holdsWhole(e syntax.Expr) bool {
	held := false
	syntax.Walk(e, func(n syntax.Node) {
		l, ok := n.(*syntax.Literal)
		held = held || ok && l.Kind == "Int"
	})
	return held
}

// longer gives t with Long for each Int in it.
func longer(t Type) Type {
	switch t := t.(type) {
	case *Nullable:
		return nullable(longer(t.Elem))
	case *Named:
		if is(t, tInt) {
			return tLong
		}
		args := make([]Type, len(t.Args))
		for i, a := range t.Args {
			args[i] = longer(a)
		}
		return &Named{t.Decl, args}
	case *FuncType:
		params := make([]Type, len(t.Params))
		for i, p := range t.Params {
			params[i] = longer(p)
		}
		return &FuncType{t.Receiver, params, longer(t.Result)}
	}
	return t
}

// byLambda chooses among candidates that differ only in what one
// lambda returns, as sumOf's do: it reads the lambda once, and what
// it returns chooses; of several it fits, the narrowest, as ifEmpty's
// String before its String? (spec.md 5.2).
func (c *checker) byLambda(left []candidate, typed map[syntax.Expr]Type) []candidate {
	var l *syntax.Lambda
	for _, as := range left[0].placed {
		for _, a := range as {
			if x, ok := a.(*syntax.Lambda); ok && l != nil {
				return left
			} else if ok {
				l = x
			}
		}
	}
	var fts []*FuncType // for each candidate, the type of the parameter that the lambda fills
	for _, k := range left {
		i := slices.IndexFunc(k.placed, func(as []syntax.Expr) bool { return slices.Contains(as, syntax.Expr(l)) })
		if l == nil || lambdaParam(k.f.Params[i], l) == nil {
			return left
		}
		ft := subst(lambdaParam(k.f.Params[i], l), k.b).(*FuncType)
		if open(&FuncType{Params: ft.Params, Result: tUnit}, k.b) || fts != nil && list("", ft.Params, "") != list("", fts[0].Params, "") {
			return left
		}
		fts = append(fts, ft)
	}
	got := c.lambda(l, fts[0].Params, nil)
	typed[l] = got
	var fit []int
	for i := range left {
		if fits(got.Result, fts[i].Result) {
			fit = append(fit, i)
		}
	}
	var out []candidate
	for _, i := range fit { // the narrowest: its result fits every other's
		if !slices.ContainsFunc(fit, func(j int) bool { return !fits(fts[i].Result, fts[j].Result) }) {
			out = append(out, left[i])
		}
	}
	if out == nil {
		for _, i := range fit {
			out = append(out, left[i])
		}
	}
	return out
}

// apply settles a function's type arguments in the order of spec.md
// 5.1, checks every argument against them, records the call and
// gives its type. typed holds the arguments read while choosing.
func (c *checker) apply(at, where syntax.Node, k candidate, recv syntax.Expr, typeArgs []syntax.Type, typed map[syntax.Expr]Type, want Type) Type {
	f, b, params := k.f, k.b, c.handles(k)
	now := func(p *TypeParam, t Type) {
		if b[p] == nil {
			b[p] = t
		}
	}
	if own := f.TypeParams[f.owners:]; typeArgs != nil && len(typeArgs) != len(own) {
		c.errorf(where, "type-arguments", "%s has %d type parameters: write all of its type arguments, or none", f.Name, len(own))
		for _, p := range own {
			b[p] = unknown
		}
	} else if typeArgs != nil {
		for i, p := range own {
			b[p] = c.typ(typeArgs[i])
		}
	}
	// Rule 2: the arguments that are not lambdas.
	for i, p := range params {
		for _, a := range k.placed[i] {
			if _, read := typed[a]; read || lambdaParam(p, a) != nil {
				continue
			}
			var w Type
			if !open(p.Type, b) {
				w = subst(p.Type, b)
			}
			typed[a] = c.expr(a, w)
		}
	}
	if tp, ts := settle(k, typed); tp != nil {
		fix := "there is no Any"
		if !slices.ContainsFunc(ts, func(t Type) bool { return !whole(nonNull(t)) }) {
			fix = "write each Int as a Long, as 1L or n.toLong()"
		}
		c.errorf(where, "no-common-type", "the arguments that settle %s are %s, which have no common type: %s", tp.Name, list("", ts, ""), fix)
		b[tp] = unknown
	}
	// Rule 3: the type the result must have.
	if want != nil {
		unify(f.Result, want, b, now)
	}
	// Rule 4: what each lambda returns, left to right. Its own
	// parameters are settled by now, or it states them.
	for i, p := range params {
		for _, a := range k.placed[i] {
			ft := lambdaParam(p, a)
			if ft == nil {
				continue
			}
			got, read := typed[a].(*FuncType)
			if !read {
				lps := make([]Type, len(ft.Params))
				for j, pt := range ft.Params {
					if !open(pt, b) {
						lps[j] = subst(pt, b)
					}
				}
				var w Type
				if !open(ft.Result, b) {
					w = subst(ft.Result, b)
				}
				if r := c.raised(ft.Receiver); r == nil {
					got = c.lambda(a.(*syntax.Lambda), lps, w)
				} else {
					if open(r, b) { // it says what may be raised in the block
						c.errorf(where, "type-arguments", "nothing settles %s's type parameter %s before its block is read: write its type arguments, %s<...> { ... }", f.Name, r, f.Name)
						unify(r, unknown, b, now)
					}
					got = c.raiseBlock(a.(*syntax.Lambda), subst(ft.Receiver, b), lps, w)
				}
				typed[a] = got
			}
			for j := range min(len(ft.Params), len(got.Params)) {
				unify(ft.Params[j], got.Params[j], b, now)
			}
			unify(ft.Result, got.Result, b, now)
		}
	}
	for _, p := range f.TypeParams {
		if b[p] == nil {
			c.errorf(where, "type-arguments", "nothing settles %s's type parameter %s: write its type arguments, %s<...>", f.Name, p.Name, f.Name)
			b[p] = unknown
		}
	}
	// Every argument is checked against what was settled.
	call := &Call{Func: f, Receiver: recv, Args: k.placed}
	for i, p := range params {
		pt := subst(p.Type, b)
		for _, a := range k.placed[i] {
			c.kept(f, a)
			c.ran(f, p, a)
			switch t := typed[a]; {
			case f.vis.Pkg == "kogo" && f.Name == "padStart" && p.Name == "padChar" && !charLit(a) && c.charText(a, t, "as padStart's padChar"):
			case fits(t, pt):
			case wholeLiteral(a) && fits(tLong, pt):
				c.expr(a, tLong)
			case c.serializable(pt) && c.isTx(t):
				c.errorf(a, "needs-serializable", "%s takes a SerializableTx and this is a Tx, which is not rerun on a conflict: call a function that locks, take a SerializableTx, or open the transaction with db.tx(serializable = true) (spec.md 10.7)", f.Name)
			default:
				c.mismatch(a, t, pt)
			}
		}
	}
	for _, p := range f.TypeParams {
		call.TypeArgs = append(call.TypeArgs, b[p])
	}
	c.info.Calls[at] = call
	if f.vis.Pkg == "kogo.test" && (f.Name == "serve" || f.Name == "serveEach") && c.inTest != nil && !c.inTest.Committing {
		// The runner commits each transaction it opens, and a plain
		// test's own is one that rolls back.
		c.errorf(where, "plain-serve", "%s commits the transactions the runner opens, and a plain test's writes roll back: make this test committing, as committing \"...\" { db, env -> ... }, and hand %s its db (spec/16-tests.md 16.6)", f.Name, f.Name)
	}
	if f.vis.Pkg == "kogo.test" && (f.Name == "assertEquals" || f.Name == "assertNotEquals") && len(f.TypeParams) == 1 {
		// They compare as == does, so they refuse what == refuses.
		c.funcEquality(where, f.Name, b[f.TypeParams[0]], b[f.TypeParams[0]])
	}
	if f.Kind == Copy {
		c.builds(where, f.Owner)
	} else {
		if f.Kind == ToString && !c.charText(where, subst(f.Receiver, b), "by toString()") {
			c.functionText(where, subst(f.Receiver, b), "in toString()")
		}
		c.demand(where, f.Name, f.vis)
	}
	c.acts(where, f)
	if f.file == c.core && f.Name == "tx" {
		for _, p := range f.TypeParams { // the second form's E, raised, as well as its A
			who := "this db.tx block answers"
			if p.Name == "E" {
				who = "this db.tx block raises"
			}
			c.outlives(where, "tx-escapes", who, b[p],
				"the transaction ends with the block, so answer the facts the lines after it need (spec.md 10.7)")
		}
	}
	return subst(f.Result, b)
}
