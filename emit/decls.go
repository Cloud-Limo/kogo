package emit

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Cloud-Limo/kogo/check"
	"github.com/Cloud-Limo/kogo/syntax"
)

// decl writes a top-level declaration. A typealias is written
// nowhere: the checker has already put its type in its place.
func (e *emitter) decl(d syntax.Decl) {
	defer e.enter(d)()
	e.fn = &scope{names: map[any]string{}, used: map[string]bool{"this_": true}}
	e.this, e.result, e.loops, e.raise = nil, nil, nil, nil
	e.out.WriteString(e.unhold(e.capture(func() { e.declOwn(d) })))
	if c, ok := d.(*syntax.ClassDecl); ok {
		for _, m := range c.Body {
			if nested, ok := m.(*syntax.ClassDecl); ok {
				e.decl(nested)
			}
		}
	}
}

// declOwn writes a top-level declaration but for the types nested in it.
func (e *emitter) declOwn(d syntax.Decl) {
	switch d := d.(type) {
	case *syntax.ClassDecl:
		e.class(d)
	case *syntax.FunDecl:
		f := e.info.Funcs[d]
		tps, _ := e.typeParams(f.TypeParams)
		params, names, defaults := e.params(d, f)
		if f.Receiver != nil {
			params = strings.TrimSuffix("this_ "+e.typ(f.Receiver)+", "+params, ", ")
			names = append([]string{"this_"}, names...)
		}
		if x := e.twins[f]; x != nil {
			e.twin(f, x, tps, params, names, defaults)
			return
		}
		e.open("func %s%s(%s) %s {", e.names[f], tps, params, e.typ(f.Result))
		e.body(d, f, defaults)
	case *syntax.ValDecl:
		if f := e.info.Funcs[d]; f != nil { // an extension val
			tps, _ := e.typeParams(f.TypeParams)
			e.open("func %s%s(this_ %s) %s {", e.names[f], tps, e.typ(f.Receiver), e.typ(f.Result))
			e.this, e.result = f.Receiver, f.Result
			e.into(d.Getter, dest{ret, "", f.Result})
			e.end(f.Result)
			e.shut("}")
		} else if v := e.info.Vars[d][0]; true {
			e.w("var %s %s = %s", e.names[v], e.typ(v.Type), e.value(d.Value, v.Type))
		}
	}
}

// params declares a fun's parameters and gives them as Go writes
// them. One with a default is a pointer, nil when the call leaves it
// out; defaults writes the Go that then gives it its value. names
// are the parameters' Go names, in order.
func (e *emitter) params(d *syntax.FunDecl, f *check.Func) (params string, names []string, defaults func()) {
	var ps []string
	late := map[int]string{}
	for i, v := range f.Params {
		if d.Params[i].Default == nil {
			names = append(names, e.local(v, v.Name))
			ps = append(ps, names[i]+" "+e.typ(v.Type))
		} else {
			late[i] = e.temp()
			names = append(names, late[i])
			ps = append(ps, late[i]+" *"+e.typ(v.Type))
		}
	}
	return strings.Join(ps, ", "), names, func() {
		for i, v := range f.Params {
			if arg, ok := late[i]; ok {
				name := e.local(v, v.Name)
				e.w("var %s %s", name, e.typ(v.Type))
				e.hold(name)
				e.open("if %s != nil {", arg)
				e.w("%s = *%s", name, arg)
				e.turn("} else {")
				e.into(d.Params[i].Default, dest{set, name, v.Type})
				e.shut("}")
			}
		}
	}
}

// body writes a fun's body after its opening line, and closes it.
func (e *emitter) body(d *syntax.FunDecl, f *check.Func, defaults func()) {
	defer func(this, result check.Type, loops []*loop, r *raise) {
		e.this, e.result, e.loops, e.raise = this, result, loops, r
	}(e.this, e.result, e.loops, e.raise)
	// A local fun is in no raise scope (spec.md 9).
	if e.result, e.loops, e.raise = f.Result, nil, nil; f.Receiver != nil {
		e.this = f.Receiver
	}
	defaults()
	switch {
	case d.Expr != nil && d.Result == nil:
		e.into(d.Expr, dest{})
	case d.Expr != nil:
		e.into(d.Expr, dest{ret, "", f.Result})
	default:
		e.block(d.Body, dest{})
	}
	e.end(f.Result)
	e.shut("}")
}

// twin writes a fun whose body is the either x as two: the fun,
// whose either calls the twin with its handle, and the twin, which
// takes the handle after the fun's parameters and is the block.
func (e *emitter) twin(f *check.Func, x *syntax.Call, tps, params string, args []string, defaults func()) {
	c := e.info.Calls[x]
	l := c.Args[0][0].(*syntax.Lambda)
	ft := e.info.Types[l].(*check.FuncType)
	defer func(this, result check.Type, loops []*loop, r *raise) {
		e.this, e.result, e.loops, e.raise = this, result, loops, r
	}(e.this, e.result, e.loops, e.raise)
	e.this, e.result, e.loops = f.Receiver, f.Result, nil
	e.raise = &raise{e.local(ft, "raise"), ft.Receiver.(*check.Named)}
	args = append(args, e.raise.handle)
	use := ""
	if len(f.TypeParams) > 0 {
		var us []string
		for _, tp := range f.TypeParams {
			us = append(us, e.fn.names[tp])
		}
		use = "[" + strings.Join(us, ", ") + "]"
	}
	e.instantiate(x, c.Func, c.TypeArgs)
	either := e.qualify(c.Func.Pkg, e.names[c.Func]) + "[" + e.typs(c.TypeArgs) + "]"
	call := fmt.Sprintf("%s(func(%s %s) %s { return %s%s(%s) })", either, e.raise.handle, e.typ(ft.Receiver), e.typ(ft.Result),
		e.names[twin{f}], use, strings.Join(args, ", "))
	e.open("func %s%s(%s) %s {", e.names[f], tps, params, e.typ(f.Result))
	e.w("return %s", e.convert(call, e.info.Types[x], f.Result))
	e.shut("}")
	e.open("func %s%s(%s) %s {", e.names[twin{f}], tps, strings.TrimPrefix(params+", "+e.raise.handle+" "+e.typ(ft.Receiver), ", "), e.typ(ft.Result))
	defaults()
	e.block(l.Body, dest{ret, "", ft.Result})
	e.end(ft.Result)
	e.shut("}")
}

// end writes the last statement of a Go function, unless Go sees that
// none is reached: a function that returns no Unit ends in a panic
// that is never reached, such as after a call that never returns.
func (e *emitter) end(result check.Type) {
	if e.done {
		return
	}
	if builtin(result, "Unit") {
		e.w("return %s.Unit{}", e.rt())
	} else {
		e.w(`panic("unreachable")`)
	}
}

// class writes a type. A data class is a struct whose first field
// holds its name for toString, and each property's tag its name; an
// interface's val is a method, since a Go field and method may not
// share a name; an enum is a named string.
func (e *emitter) class(d *syntax.ClassDecl) {
	td := e.info.Classes[d]
	name := e.names[td]
	tps, args := e.typeParams(td.Params)
	members := map[string]bool{}
	claim := func(at syntax.Node, n string) string {
		if members[n] {
			e.refuse(at, "go-name", "two members of %s are both %s in Go: rename one", td.Name, n)
		}
		members[n] = true
		return n
	}
	switch d.Kind {
	case "interface", "sealed interface":
		out := slices.ContainsFunc(td.Params, func(p *check.TypeParam) bool { return p.Out })
		if td.Supers != nil || out && len(td.Props)+len(td.Methods) > 0 {
			e.notYet(d, "an interface that implements another, or has members and an out type parameter", "declare the members on each data class")
		}
		e.open("type %s%s interface {", name, tps)
		for _, v := range td.Props {
			e.w("%s() %s", claim(v.Decl, "Get"+export(v.Name)), e.typ(v.Type))
		}
		for _, m := range td.Methods {
			var ps []check.Type
			for _, p := range m.Params {
				ps = append(ps, p.Type)
			}
			e.w("%s(%s) %s", claim(m.Decl, export(m.Name)), e.typs(ps), e.typ(m.Result))
		}
		e.shut("}")
		if e.compared[td] {
			e.sealedEqual(td, name)
			e.w("func init() { %s.Own(%s) }", e.rt(), e.names[equalFn{td}])
		}
	case "enum class":
		e.w("type %s string", name)
		var all []string
		for _, v := range td.Entries {
			e.w("const %s %s = %q", e.names[v], name, v.Name)
			all = append(all, e.names[v])
		}
		e.w("var %s = []%s{%s}", e.names[entries{td}], name, strings.Join(all, ", "))
	case "data class", "data object":
		simple := td.Simple()
		if d.Kind == "data object" {
			simple += ",object"
		}
		e.open("type %s%s struct {", name, tps)
		e.w("_ struct{} `kogo:%q`", simple)
		for _, v := range td.Props {
			e.w("%s %s `kogo:%q`", claim(v.Decl, export(v.Name)), e.typ(v.Type), v.Name)
		}
		e.shut("}")
		if e.compared[td] {
			e.dataEqual(td, name+args)
			if len(td.Params) == 0 {
				e.w("func init() { %s.Own(%s.Equal) }", e.rt(), name)
			}
		}
		e.chain(td, name, tps, args)
		recv := fmt.Sprintf("func (this_ %s%s) ", name, args)
		getters := map[string]bool{} // one for a val that two interfaces declare
		for _, s := range td.Supers {
			for _, p := range s.Decl.Props {
				i := slices.IndexFunc(td.Props, func(v *check.Var) bool { return v.Name == p.Name })
				if n := "Get" + export(p.Name); i >= 0 && !getters[n] {
					getters[n] = true
					want := check.Subst(p.Type, s.Decl.Params, s.Args)
					e.w("%s%s() %s { return %s }", recv, claim(td.Props[i].Decl, n), e.typ(want), e.convert("this_."+export(p.Name), td.Props[i].Type, want))
				}
			}
		}
		for _, m := range td.Methods {
			md := m.Decl.(*syntax.FunDecl)
			back := e.enter(md)
			params, _, defaults := e.params(md, m)
			e.open("%s%s(%s) %s {", recv, claim(md, export(m.Name)), params, e.typ(m.Result))
			e.body(md, m, defaults)
			back()
		}
	}
}

// dataEqual writes a data class's ==, its method Equal, which compares
// its properties in order, each on a line of its own. Its caller
// records it with rt.Own, for the prelude to compare a collection's
// elements by, unless the class is generic.
func (e *emitter) dataEqual(td *check.TypeDecl, typ string) {
	e.open("func (a %s) Equal(b %s) bool {", typ, typ)
	for i, v := range td.Props {
		back := e.enter(v.Decl)
		f := export(v.Name)
		part, and := e.equal("a."+f, "b."+f, v.Type), " &&"
		if i == len(td.Props)-1 {
			and = ""
		}
		if i == 0 {
			e.w("return %s%s", part, and)
			e.depth++
		} else {
			e.w("%s%s", part, and)
		}
		back()
	}
	e.depth--
	e.shut("}")
}

// sealedEqual writes a sealed interface's ==, a function that compares
// two values of the same variant as the variant does, which its caller
// records with rt.Own. A null, which
// only hand-written Go leaves in a field, is equal to null alone.
func (e *emitter) sealedEqual(td *check.TypeDecl, name string) {
	e.open("func %s(a, b %s) bool {", e.names[equalFn{td}], name)
	head := "switch a.(type) {" // Go refuses an a that no case reads
	if slices.ContainsFunc(td.Variants, func(v *check.TypeDecl) bool { return v.Kind != "data object" }) {
		head = "switch a := a.(type) {"
	}
	e.open("%s", head)
	for _, v := range td.Variants {
		t := &check.Named{Decl: v}
		e.turn("case %s:", e.typ(t))
		if v.Kind == "data object" {
			e.w("_, ok := b.(%s)", e.typ(t))
			e.w("return ok")
		} else {
			e.w("b, ok := b.(%s)", e.typ(t))
			e.w("return ok && %s", e.equal("a", "b", t))
		}
	}
	e.shut("}")
	e.w("return a == nil && b == nil")
	e.shut("}")
}

// equality gives the type whose own == compares values of the type t,
// field by field: a data class of the program's, unless a member of
// it is Equal in Go, or a sealed interface of the program's with no
// type parameters, nor any of its variants. It gives nil for any
// other type, which rt.Equal compares.
func (e *emitter) equality(t check.Type) *check.TypeDecl {
	n, ok := t.(*check.Named)
	if !ok || e.bound[n.Decl.Pkg] != "" {
		return nil
	}
	td, own := n.Decl, func(name string) bool { return export(name) == "Equal" }
	switch {
	case td.Kind == "data class" && !slices.ContainsFunc(td.Props, func(v *check.Var) bool { return own(v.Name) }) &&
		!slices.ContainsFunc(td.Methods, func(m *check.Func) bool { return own(m.Name) }):
		return td
	case td.Kind == "sealed interface" && len(td.Params) == 0 &&
		!slices.ContainsFunc(td.Variants, func(v *check.TypeDecl) bool { return len(v.Params) > 0 }):
		return td
	}
	return nil
}

// elementwise names the prelude's funs that compare their elements
// or keys by ==: the type argument a call of one compares, its K's if
// it has one and else its T's, gets its own ==.
var elementwise = map[string]bool{
	"contains": true, "distinct": true, "distinctBy": true, "minus": true, "toSet": true, "setOf": true,
	"mapOf": true, "toMap": true, "groupBy": true, "associate": true, "associateBy": true,
}

// compares marks the types whose own == compares their values: each
// that an == or a != compares with a value of its own type or its T?,
// or a when with a constant, each that a call of the prelude's that
// compares elements is given, and each that a property of a marked
// data class holds, as a T or a T?, or a variant of a marked sealed
// interface is.
func (e *emitter) compares(program []*syntax.File) {
	var mark func(t check.Type)
	mark = func(t check.Type) {
		if n, ok := t.(*check.Nullable); ok {
			t = n.Elem
		}
		td := e.equality(t)
		if td == nil || e.compared[td] {
			return
		}
		e.compared[td] = true
		// A sealed interface's properties are its abstract vals,
		// which hold nothing to compare.
		if td.Kind == "data class" {
			for _, v := range td.Props {
				mark(v.Type)
			}
		}
		for _, v := range td.Variants {
			mark(&check.Named{Decl: v})
		}
	}
	named := func(t check.Type) (*check.Named, bool) {
		if n, ok := t.(*check.Nullable); ok {
			t = n.Elem
		}
		n, ok := t.(*check.Named)
		return n, ok
	}
	both := func(a, b syntax.Expr) {
		x, okx := named(e.info.Types[a])
		y, oky := named(e.info.Types[b])
		if okx && oky && x.Decl == y.Decl {
			mark(x)
		}
	}
	// The prelude compares the elements of a list's contains and
	// distinct, and the keys of a set or a map, by their own == where
	// they have one.
	for _, c := range e.info.Calls {
		if c.Func == nil || !c.Func.External || !elementwise[c.Func.Name] {
			continue
		}
		key := slices.IndexFunc(c.Func.TypeParams, func(p *check.TypeParam) bool { return p.Name == "K" })
		if key < 0 {
			key = slices.IndexFunc(c.Func.TypeParams, func(p *check.TypeParam) bool { return p.Name == "T" })
		}
		if key >= 0 && key < len(c.TypeArgs) {
			mark(c.TypeArgs[key])
		}
	}
	for _, f := range program {
		syntax.Walk(f, func(n syntax.Node) {
			switch n := n.(type) {
			case *syntax.Binary:
				if n.Op == "==" || n.Op == "!=" {
					both(n.X, n.Y)
				}
			case *syntax.When:
				for _, b := range n.Branches {
					for _, c := range b.Conds {
						if n.Subject != nil && c.Op == "" {
							both(n.Subject, c.X)
						}
					}
				}
			}
		})
	}
}

// chain writes what hand-written Go builds a data class by, where it
// builds one: a list's environment, or a class an input reaches. Name_()
// begins it, and a step for each property, named for it and in the
// class's order, gives a type that has only the next step, the last
// one the class. So a property left out, misplaced or misnamed does
// not compile, and Go's error names the step's type, which names the
// property it needs. Emitted Go itself writes the keyed literal.
func (e *emitter) chain(td *check.TypeDecl, name, tps, args string) {
	if !e.chained[td] || len(td.Props) == 0 {
		return
	}
	next := func(i int) string {
		if i == len(td.Props) {
			return name + args
		}
		return e.names[step{td, i}] + args
	}
	e.w("func %s_%s() %s { return %s{} }", name, tps, next(0), next(0))
	for i, v := range td.Props {
		e.w("type %s%s struct{ v %s%s }", e.names[step{td, i}], tps, name, args)
		give := "s.v"
		if i+1 < len(td.Props) {
			give = next(i+1) + "(s)"
		}
		e.w("func (s %s) %s(x %s) %s { s.v.%s = x; return %s }", next(i), export(v.Name), e.typ(v.Type), next(i+1), export(v.Name), give)
	}
}

// chains marks the data classes that hand-written Go builds: each
// list's environment, an api's, a work's or a commands', each test
// file's, which kogo test alone emits, and each data class an
// operation's input reaches.
func (e *emitter) chains() {
	var reach func(t check.Type)
	reach = func(t check.Type) {
		switch t := t.(type) {
		case *check.Nullable:
			reach(t.Elem)
		case *check.Named:
			for _, a := range t.Args {
				reach(a)
			}
			if t.Decl.Kind == "data class" && !e.chained[t.Decl] {
				e.chained[t.Decl] = true
				for _, v := range t.Decl.Props {
					reach(v.Type)
				}
			}
		}
	}
	for _, a := range e.info.APIs {
		reach(a.Env)
		for _, op := range a.Ops {
			reach(op.Input)
		}
	}
	for _, l := range e.info.Works {
		reach(l.Env)
	}
	for _, l := range e.info.Commands {
		reach(l.Env)
	}
	for _, t := range e.info.Envs {
		reach(t)
	}
}

// table writes an api list's rpc.Table: its check, each operation's
// name on the wire and its fun, or its gate and work, in the
// list's order, and the entries of each enum the operations reach, by
// which the server reads an input's enum. An unchecked list is an
// rpc.Unserved, which no handler takes. Beside it goes each of its
// operations' rpc.Op, the typed value that rpc.Call runs it by: its
// environment, its input and what its fun answers, a Reply whole. A
// checked list's operations have none: only a browser calls them.
func (e *emitter) table(d *syntax.API) {
	defer e.enter(d)()
	a := e.info.APIs[d]
	rpc := func(name string) string { return e.qualify("kogo.rpc", name) }
	fun := func(f *check.Func) string { return e.qualify(f.Pkg, e.names[f]) }
	var ops, enums []string
	for _, op := range a.Ops {
		kind, funs := "Db", fun(op.Func)
		if op.Tx {
			kind = "Tx"
		}
		if op.Gate != nil {
			// A gate that reads no input is shared: rpc.Shared gives
			// it the row's input.
			gate := fun(op.Gate)
			if len(op.Gate.Params) == 3 {
				gate = fmt.Sprintf("%s[%s](%s)", rpc("Shared"), e.typ(op.Input), gate)
			}
			if kind, funs = "Gated", gate+", "+funs; op.Func.Action {
				// Work that is an action fun runs after its gate's
				// transaction, with none open.
				kind = "Outside"
			}
		}
		if kind != "Db" { // the kind of transaction the server opens
			funs = fmt.Sprint(op.Serializable) + ", " + funs
		}
		ops = append(ops, fmt.Sprintf("%s(%q, %s)", rpc(kind), op.Func.Name, funs))
		if a.Check == nil {
			e.w("var %s = %s[%s, %s, %s](%q)", e.names[opValue{op}], rpc("NewOp"), e.typ(a.Env), e.typ(op.Input), e.typ(op.Func.Result.(*check.Named).Args[1]), op.Func.Name)
		}
	}
	for _, t := range a.Types {
		if t.Kind == "enum class" {
			enums = append(enums, e.entries(t))
		}
	}
	env := e.typ(a.Env)
	rows := fmt.Sprintf("[]%s[%s]{%s}, []any{%s}", rpc("Operation"), env, strings.Join(ops, ", "), strings.Join(enums, ", "))
	if a.Check == nil {
		e.w("var %s = %s(%s)", e.names[d], rpc("NewUnserved"), rows)
		return
	}
	e.w("var %s = %s[%s](%s, %s)", e.names[d], rpc("NewTable"), env, fun(a.Check), rows)
}

// tests writes each test of a test file as a Go function, and the
// file's test.List: each test with its sentence and its file, line and
// column, which kogo test prints when it fails, in the file's order.
// The file is named as kogo was given it.
func (e *emitter) tests(f *syntax.File) {
	env := e.typ(e.info.Envs[f])
	var tests []string
	for _, t := range f.Tests {
		func() {
			defer e.enter(t)()
			e.fn = &scope{names: map[any]string{}, used: map[string]bool{"this_": true}}
			e.this, e.result, e.loops, e.raise = nil, nil, nil, nil
			e.out.WriteString(e.unhold(e.capture(func() {
				e.w("func %s%s", e.names[t], strings.TrimPrefix(e.lambda(t.Body), "func"))
			})))
		}()
		kind := "Rolled"
		if t.Committing {
			kind = "Committing"
		}
		tests = append(tests, fmt.Sprintf("\t%s(%q, %q, %d, %d, %s),", e.qualify("kogo.test", kind), t.Text(), f.Name, t.Line, t.Column, e.names[t]))
	}
	defer e.enter(f.Env)()
	e.w("var %s = %s(%s[%s]{Name: %q, Line: %d, Column: %d, Tests: []%s[%s]{\n%s\n}})",
		e.names[f], e.qualify("kogo.test", "Register"), e.qualify("kogo.test", "List"), env, f.Name, f.Env.Line, f.Env.Column,
		e.qualify("kogo.test", "Placed"), env, strings.Join(tests, "\n"))
}

// commands writes a commands list's command.List: each command's name
// and its fun, in the list's order, and the entries of each enum their
// inputs reach, by which a flag's enum is read.
func (e *emitter) commands(d *syntax.Commands) {
	defer e.enter(d)()
	l := e.info.Commands[d]
	pkg := e.use(preludePath + "kogo/command")
	var cmds, enums []string
	for _, c := range l.Commands {
		cmds = append(cmds, fmt.Sprintf("%s.Of(%q, %s)", pkg, c.Func.Name, e.qualify(c.Func.Pkg, e.names[c.Func])))
	}
	for _, t := range l.Enums {
		enums = append(enums, e.entries(t))
	}
	env := e.typ(l.Env)
	e.w("var %s = %s.List[%s]{Commands: []%s.Command[%s]{%s}, Enums: []any{%s}}", e.names[d], pkg, env, pkg, env, strings.Join(cmds, ", "), strings.Join(enums, ", "))
}
