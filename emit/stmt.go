package emit

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Cloud-Limo/kogo/check"
	"github.com/Cloud-Limo/kogo/syntax"
)

// A dest is where a value goes: nowhere, out of the Go function as
// its result, into a variable, or into a local it declares. An if, a
// when, a ?: and a ?. are statements in Go, written toward the dest
// with each branch storing or returning (doc/design.md, "The
// emitter"); toward a local, declared first.
type dest struct {
	kind int
	name string     // of the variable
	typ  check.Type // of the result or the variable
}

const (
	drop = iota
	ret
	set
	decl
)

// put sends code, a Go expression of the type from, to d. With no
// from it already has d's type.
func (e *emitter) put(d dest, code string, from check.Type) {
	switch d.kind {
	case drop:
		e.w("_ = %s", code)
	case ret:
		e.w("return %s", e.convert(code, from, d.typ))
	case set:
		e.w("%s = %s", d.name, e.convert(code, from, d.typ))
	case decl: // var x T = v is var x T and then x = v, by Go's spec
		e.w("var %s %s = %s", d.name, e.typ(d.typ), e.convert(code, from, d.typ))
		e.hold(d.name)
	}
}

// stored gives d as a variable each branch of a statement stores to:
// a local d declares is declared first, held in case nothing reads it.
func (e *emitter) stored(d dest) dest {
	if d.kind == decl {
		e.w("var %s %s", d.name, e.typ(d.typ))
		e.hold(d.name)
		d.kind = set
	}
	return d
}

// block writes a block's statements. Its last is its value, sent to
// d, unless nothing or a Unit is wanted: then, as the checker reads
// it, every statement is only a statement.
func (e *emitter) block(b *syntax.Block, d dest) {
	wanted := d.kind != drop && !builtin(d.typ, "Unit")
	for i, s := range b.Stmts {
		if x, ok := s.(syntax.Expr); ok && wanted && i == len(b.Stmts)-1 {
			back := e.enter(s)
			e.into(x, d)
			back()
			return
		}
		e.stmt(s)
	}
	if d.kind != drop && !wanted {
		e.put(d, e.rt()+".Unit{}", nil)
	}
}

// declare gives the dest that declares a local, named now, before
// its value names anything.
func (e *emitter) declare(v *check.Var) dest {
	return dest{decl, e.local(v, v.Name), v.Type}
}

// parts declares the names of a destructuring, from the Go value
// code of type t: a data class's properties in order, or else First,
// Second and Third, a Triple's three, a Pair's two or, where t is a
// Map, its entry's.
func (e *emitter) parts(vars []*check.Var, code string, t check.Type) {
	n := t.(*check.Named)
	for i, v := range vars {
		field := []string{"First", "Second", "Third"}[min(i, 2)]
		if n.Decl.Kind == "data class" {
			field = export(n.Decl.Props[i].Name)
		}
		e.put(e.declare(v), code+"."+field, nil)
	}
}

func (e *emitter) stmt(s syntax.Stmt) {
	defer e.enter(s)()
	switch s := s.(type) {
	case *syntax.ValDecl:
		vars := e.info.Vars[s]
		if s.Destructure != nil {
			// Written toward a variable, as any val's value is, so
			// that a jump in it is a statement (spec 6).
			t, vt := e.temp(), e.info.Types[s.Value]
			e.into(s.Value, dest{decl, t, vt})
			e.parts(vars, t, vt)
		} else {
			e.into(s.Value, e.declare(vars[0]))
		}
	case *syntax.FunDecl:
		f := e.info.Funcs[s]
		name := e.local(f, f.Name)
		params, _, defaults := e.params(s, f)
		e.w("var %s func(%s) %s", name, params, e.typ(f.Result))
		e.hold(name)
		e.open("%s = func(%s) %s {", name, params, e.typ(f.Result))
		e.body(s, f, defaults)
	case *syntax.Assign:
		v := e.info.Uses[s.Target].(*check.Var)
		name := e.fn.names[v]
		if s.Op == "=" {
			e.into(s.Value, dest{set, name, v.Type})
		} else if c := e.info.Calls[s]; c != nil { // n += x is n = n.plus(x)
			code, t := e.call(s, c, nil, nil)
			e.put(dest{set, name, v.Type}, code, t)
		} else {
			e.w("%s = %s", name, e.arith(s.Op[:1], e.expr(s.Target), v.Type, e.expr(s.Value), e.info.Types[s.Value]))
		}
	case *syntax.For:
		vars := e.info.Vars[s]
		elem, item := vars[0].Type, e.temp()
		iter := ""
		if c := e.info.Calls[s.Iter]; check.IsWithIndex(c) && c.Receiver != nil {
			// for ((i, x) in xs.withIndex()) walks xs itself, making no Pair.
			i, head := e.temp(), item
			if len(vars) == 1 { // for ((i) in ...): Go refuses an unused x
				head = "_"
			}
			e.loop(fmt.Sprintf("for %s, %s := range %s {", i, head, e.expr(c.Receiver)), func() {
				for k, v := range vars {
					e.put(e.declare(v), []string{"int32(" + i + ")", item}[k], nil)
				}
				e.block(s.Body, dest{})
			})
			return
		}
		if r, ok := s.Iter.(*syntax.Binary); ok && (r.Op == ".." || r.Op == "until") {
			fn := map[string]string{"..": "Range", "until": "Until"}[r.Op]
			iter = fmt.Sprintf("%s := range %s.%s(%s, %s)", item, e.rt(), fn, e.num(e.expr(r.X), e.info.Types[r.X], elem), e.num(e.expr(r.Y), e.info.Types[r.Y], elem))
		} else if t := e.info.Types[s.Iter].(*check.Named); t.Decl.Name == "List" {
			iter = fmt.Sprintf("_, %s := range %s", item, e.expr(s.Iter))
			elem = t.Args[0]
		} else { // a Set's keys, or a Map's entries as Pairs, in insertion order (prelude/kogo.kg)
			walk := map[string]string{"Set": "Set_Elements", "Map": "Map_Entries"}[t.Decl.Name]
			iter = fmt.Sprintf("_, %s := range %s(%s)", item, e.qualify("kogo", walk), e.expr(s.Iter))
			elem = map[string]check.Type{"Set": t.Args[0], "Map": t}[t.Decl.Name] // parts reads an entry as a Pair
		}
		e.loop("for "+iter+" {", func() {
			if s.Destructure != nil {
				e.parts(vars, item, elem)
			} else {
				e.put(e.declare(vars[0]), item, nil)
			}
			e.block(s.Body, dest{})
		})
	case *syntax.While:
		e.loop("for "+e.expr(s.Cond)+" {", func() { e.block(s.Body, dest{}) })
	case syntax.Expr:
		e.into(s, dest{})
	}
}

// loop writes a Go loop. A when is a Go switch, which a plain break
// would leave, so break and continue name the loop: its label is
// written only when one does, since Go refuses a label nothing uses.
func (e *emitter) loop(head string, body func()) {
	l := &loop{label: "L" + e.temp()}
	e.loops = append(e.loops, l)
	text := e.inner(body)
	e.loops = e.loops[:len(e.loops)-1]
	if l.used {
		e.w("%s:", l.label)
	}
	e.w("%s", head)
	e.out.WriteString(text)
	e.w("}")
}

// into writes Go that gives the value of x to d. An if, a when, a ?:
// and a ?. become Go statements whose branches store or return; a
// jump is a statement whatever d is.
func (e *emitter) into(x syntax.Expr, d dest) {
	x = e.held(x)
	switch x := x.(type) {
	case *syntax.Jump:
		e.stored(d) // a local named after it is still declared
		switch {
		case x.Op != "return":
			l := e.loops[len(e.loops)-1]
			l.used = true
			e.w("%s %s", x.Op, l.label)
		case x.Value != nil:
			e.into(x.Value, dest{ret, "", e.result})
		default:
			e.w("return %s.Unit{}", e.rt())
		}
		return
	case *syntax.If:
		d = e.stored(d)
		e.open("if %s {", e.expr(x.Cond))
		if x.Else == nil { // a statement, whatever d is: its value is Unit
			e.block(x.Then, dest{})
			e.shut("}")
			if d.kind != drop {
				e.put(d, e.rt()+".Unit{}", nil)
			}
			return
		}
		e.block(x.Then, d)
		done := e.done
		e.turn("} else {")
		e.block(x.Else, d)
		done = done && e.done
		e.shut("}")
		e.done = done
		return
	case *syntax.When:
		e.when(x, e.stored(d))
		return
	case *syntax.Binary:
		if x.Op == "?:" {
			e.elvis(x, d)
			return
		}
	case *syntax.Select:
		if x.Safe {
			e.safe(x.X, d, func(recv *operand, t check.Type) (string, check.Type) { return e.sel(x, recv, t) })
			return
		}
	case *syntax.Call:
		if sel, ok := x.Fun.(*syntax.Select); ok && sel.Safe {
			e.safe(sel.X, d, func(recv *operand, t check.Type) (string, check.Type) { return e.callExpr(x, recv, t) })
			return
		}
	}
	if d.kind == drop {
		e.put(d, e.expr(x), nil)
	} else {
		e.put(d, e.value(x, d.typ), nil)
	}
}

// elvis writes x ?: y toward d: y is read only when x is null. A
// bare T may stand for a nullable type, and is tested as == null does.
func (e *emitter) elvis(x *syntax.Binary, d dest) {
	if code, t := e.orFail(x); t != nil {
		e.put(d, code, t)
		return
	}
	xt := e.info.Types[x.X]
	n, ok := xt.(*check.Nullable)
	if _, bare := xt.(*check.TypeParam); !ok && !bare {
		e.into(x.X, d)
		return
	}
	d = e.stored(d)
	t := e.temp()
	e.open("if %s := %s; %s {", t, e.expr(x.X), e.notNull(t, xt))
	if _, null := d.typ.(*check.Nullable); null || !ok {
		e.put(d, t, xt)
	} else if d.kind != drop {
		e.put(d, "(*"+t+")", n.Elem)
	}
	done := e.done
	e.turn("} else {")
	e.into(x.Y, d)
	done = done && e.done
	e.shut("}")
	e.done = done
}

// orFail gives x ?: error(message) and x ?: raise(r), x being a T?, as
// one call of the prelude's RequireNotNull or Raise_EnsureNotNull, and
// its type, T; else no type. The call is traced to the line of error,
// and x to its own; a raise leaves no trace. message or r is read only
// when x is null.
func (e *emitter) orFail(x *syntax.Binary) (string, check.Type) {
	n, _ := e.info.Types[x.X].(*check.Nullable)
	y, _ := x.Y.(*syntax.Call)
	if n == nil || builtin(n.Elem, "Nothing") || y == nil {
		return "", nil
	}
	c := e.info.Calls[y]
	var call, given string // given is the Go type of message or r
	var fail func() string
	switch {
	case check.IsError(c):
		call, given = e.qualify("kogo", "RequireNotNull")+"["+e.typ(n.Elem)+"](", "string"
		fail = func() string { return e.expr(c.Args[0][0]) }
	case e.info.Fails[y] != nil && c.Func.Name == "raise":
		err := e.raise.typ.Args[0]
		given = e.typ(err)
		call = e.qualify("kogo", "Raise_EnsureNotNull") + "[" + given + ", " + e.typ(n.Elem) + "](" + e.raise.handle + ", "
		fail = func() string { return e.value(c.Args[0][0], err) }
	default:
		return "", nil
	}
	back := ""
	if line := y.At().Line; line != e.line && check.IsError(c) {
		call, back = fmt.Sprintf("/*line %s:%d*/%s", e.path, line, call), fmt.Sprintf("/*line %s:%d*/", e.path, e.line)
	}
	value := back + e.expr(x.X)
	body := e.inner(func() {
		defer e.enter(y)()
		e.w("return %s", fail())
	})
	return call + value + ", " + e.closure("func() "+given, body) + ")", n.Elem
}

// safe writes recv?.member toward d. rest gives the Go for the member
// of a receiver that is not null, and its type.
func (e *emitter) safe(recv syntax.Expr, d dest, rest func(*operand, check.Type) (string, check.Type)) {
	rt := e.info.Types[recv]
	n, ok := rt.(*check.Nullable)
	if _, bare := rt.(*check.TypeParam); !ok && !bare {
		code, t := rest(&operand{x: recv, code: e.expr(recv)}, rt)
		e.put(d, code, t)
		return
	}
	d = e.stored(d)
	t := e.temp()
	e.open("if %s := %s; %s {", t, e.expr(recv), e.notNull(t, rt))
	inner, it := t, rt
	if ok {
		inner, it = "(*"+t+")", n.Elem
	}
	code, typ := rest(&operand{code: inner}, it)
	e.put(d, code, typ)
	done := e.done
	if d.kind != drop {
		e.turn("} else {")
		e.put(d, "("+e.typ(d.typ)+")(nil)", nil)
	}
	done = done && e.done && d.kind != drop
	e.shut("}")
	e.done = done
}

// when writes a when toward d as one Go switch over conditions: an
// is a type test, a constant an ==, a range a call. The checker has
// shown that the branches cover every case where they must.
func (e *emitter) when(x *syntax.When, d dest) {
	subject, head := "", "switch {"
	var st check.Type
	others := slices.ContainsFunc(x.Branches, func(b *syntax.Branch) bool { return b.Conds == nil })
	if x.Subject != nil {
		subject, st = e.temp(), e.info.Types[x.Subject]
		head = fmt.Sprintf("switch %s := %s; {", subject, e.expr(x.Subject))
		if len(x.Branches) == 1 && others { // which nothing reads
			head = fmt.Sprintf("switch _ = %s; {", e.expr(x.Subject))
		}
	}
	e.open("%s", head)
	done := true // every branch ends what runs, and one is the default
	for _, b := range x.Branches {
		back := e.enter(b)
		e.depth-- // a case and its conditions are at the switch's level
		var conds []string
		for _, c := range b.Conds {
			switch {
			case subject == "":
				conds = append(conds, e.expr(c.X))
			case c.Op == "is":
				conds = append(conds, e.is(subject, st, e.info.Types[c.Type]))
			case c.Op == "in":
				conds = append(conds, e.inRange(subject, c.X.(*syntax.Binary)))
			case c.Op == "!in":
				conds = append(conds, "!"+e.inRange(subject, c.X.(*syntax.Binary)))
			default:
				conds = append(conds, e.equals(subject, st, "==", c.X))
			}
		}
		if conds == nil {
			e.w("default:")
		} else {
			e.w("case %s:", strings.Join(conds, " || "))
		}
		e.depth++
		e.block(b.Body, d)
		done = done && e.done
		back()
	}
	if name := covers(st); name != "" && !others {
		e.turn("default:")
		e.w("panic(%q + %s.ToString(%s))", "when: no branch for "+name+" ", e.rt(), subject)
		others = true
	}
	e.shut("}")
	e.done = done && others
}

// covers gives the name of the type a when's subject is of when the
// when must cover every case of it, as the checker has shown it does:
// an enum, a sealed interface or a Boolean, or one of them nullable.
// A value none of the branches names, such as a label a row holds
// that the enum lacks, then panics (spec.md 8).
func covers(t check.Type) string {
	if n, ok := t.(*check.Nullable); ok {
		t = n.Elem
	}
	n, ok := t.(*check.Named)
	if !ok || !(n.Decl.Kind == "enum class" || n.Decl.Kind == "sealed interface" || builtin(n, "Boolean")) {
		return ""
	}
	return n.String()
}
