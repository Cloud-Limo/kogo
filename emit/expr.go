package emit

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Cloud-Limo/kogo/check"
	"github.com/Cloud-Limo/kogo/syntax"
)

// value gives the Go for x as a value of the type want.
func (e *emitter) value(x syntax.Expr, want check.Type) string {
	if l, ok := x.(*syntax.Literal); ok && l.Kind == "Null" && want != nil {
		return "(" + e.typ(want) + ")(nil)"
	}
	code := e.expr(x)
	defer func(at syntax.Node) { e.at = at }(e.at)
	e.at = x // where a use that is not emitted yet is reported
	return e.convert(code, e.info.Types[x], want)
}

// expr gives a Go expression for x, of the Go type of x's own type.
// What Go writes as a statement is wrapped in a function called on
// the spot; the checker has refused a jump inside one.
func (e *emitter) expr(x syntax.Expr) string {
	switch x := x.(type) {
	case *syntax.Literal:
		switch x.Kind {
		case "Int", "Long":
			return e.typ(e.info.Types[x]) + "(" + digits(x.Value) + ")"
		case "Double":
			return "float64(" + x.Value + ")"
		case "Char":
			return fmt.Sprintf("%s.Char(%d)", e.rt(), []rune(x.Value)[0])
		case "Boolean":
			return x.Value
		case "Null":
			return "(*" + e.rt() + ".Nothing)(nil)"
		}
		return strconv.Quote(x.Value)
	case *syntax.StringLit:
		var parts []string
		for _, p := range x.Parts {
			if code := e.expr(p); builtin(e.info.Types[p], "String") {
				parts = append(parts, code)
			} else {
				parts = append(parts, e.rt()+".ToString("+code+")")
			}
		}
		switch len(parts) {
		case 0:
			return `""`
		case 1:
			return parts[0]
		}
		return "(" + strings.Join(parts, " + ") + ")"
	case *syntax.Ident:
		return e.ident(x)
	case *syntax.Select:
		if x.Safe {
			return e.safeCall(x, x.X, func(recv *operand, t check.Type) (string, check.Type) { return e.sel(x, recv, t) })
		}
		code, t := e.sel(x, nil, nil)
		if n := e.info.Narrowed[x]; n != nil {
			code = e.narrow(code, t, n)
		}
		return code
	case *syntax.Unary:
		if l, ok := x.X.(*syntax.Literal); ok && x.Op == "-" && (l.Kind == "Int" || l.Kind == "Long") {
			// One literal, so that -2147483648 is an Int.
			return e.typ(e.info.Types[x]) + "(-" + digits(l.Value) + ")"
		}
		code := e.expr(x.X)
		if x.Op == "-" && constant(x.X) {
			// Go's constants have no -0.0, and -(-2147483648) overflows.
			code = e.rt() + ".Val(" + code + ")"
		}
		return "(" + x.Op + code + ")"
	case *syntax.Binary:
		return e.binary(x)
	case *syntax.Is:
		return e.is(e.expr(x.X), e.info.Types[x.X], e.info.Types[x.Type])
	case *syntax.Call:
		if sel, ok := x.Fun.(*syntax.Select); ok && sel.Safe {
			return e.safeCall(x, sel.X, func(recv *operand, t check.Type) (string, check.Type) { return e.callExpr(x, recv, t) })
		}
		code, _ := e.callExpr(x, nil, nil)
		return code
	case *syntax.Index:
		code, _ := e.call(x, e.info.Calls[x], nil, nil)
		return code
	case *syntax.Lambda:
		return e.lambda(x)
	case *syntax.If, *syntax.When:
		return e.wrap(x)
	case *syntax.FuncRef:
		f := e.info.Uses[x].(*check.Func)
		if d, ok := f.Decl.(*syntax.FunDecl); ok && slices.ContainsFunc(d.Params, func(p *syntax.Param) bool { return p.Default != nil }) {
			e.notYet(x, "a reference to a fun with a default value", "pass a lambda that calls it")
		}
		if name := e.fn.names[f]; name != "" { // a local fun
			return name
		}
		return e.qualify(f.Pkg, e.names[f])
	}
	e.notYet(x, "this expression", "bind it to a val first")
	return "nil"
}

// digits gives a whole number's digits as Go reads them: Go reads
// 010 as eight.
func digits(v string) string {
	if n, err := strconv.ParseUint(v, 10, 64); err == nil {
		return strconv.FormatUint(n, 10)
	}
	return v
}

// constant reports whether Go reads the Go of x as a constant: a
// number literal, or a whole one with a minus. Go works out arithmetic
// on two constants exactly and refuses a result outside the type,
// where Kotlin wraps an Int or a Long and gives a Double Infinity.
func constant(x syntax.Expr) bool {
	switch x := x.(type) {
	case *syntax.Literal:
		return x.Kind == "Int" || x.Kind == "Long" || x.Kind == "Double"
	case *syntax.Unary:
		l, ok := x.X.(*syntax.Literal)
		return ok && x.Op == "-" && (l.Kind == "Int" || l.Kind == "Long")
	}
	return false
}

// wrap gives x, which Go writes as statements, as an expression: a
// function called on the spot, whose branches return.
func (e *emitter) wrap(x syntax.Expr) string {
	return e.thunk(x, e.info.Types[x]) + "()"
}

// thunk gives a Go function that gives the value of x as a t.
func (e *emitter) thunk(x syntax.Expr, t check.Type) string {
	body := e.inner(func() {
		e.into(x, dest{ret, "", t})
		if !e.done {
			e.w(`panic("unreachable")`)
		}
	})
	return e.closure("func() "+e.typ(t), body)
}

// or gives x ?: y inside a larger expression as one call of rt, Or or,
// where the result may be null, OrNull: y is a function, called only
// when x is null. Go reads x as the call's first argument and calls
// the function after, the order of the if that elvis writes. A bare T
// x, which may stand for a nullable type, keeps that if.
func (e *emitter) or(x *syntax.Binary) string {
	xt, t := e.info.Types[x.X], e.info.Types[x]
	if _, ok := xt.(*check.Nullable); !ok {
		if _, bare := xt.(*check.TypeParam); bare {
			return e.wrap(x)
		}
		return e.convert(e.expr(x.X), xt, t) // never null, so y is never read
	}
	fn, elem := "Or", t
	if n, ok := t.(*check.Nullable); ok {
		fn, elem = "OrNull", n.Elem
	}
	left := e.convert(e.expr(x.X), xt, &check.Nullable{Elem: elem})
	return fmt.Sprintf("%s.%s[%s](%s, %s)", e.rt(), fn, e.typ(elem), left, e.thunk(x.Y, t))
}

// safeCall gives x, recv?.member, inside a larger expression as one
// call of rt.Safe: the member is a function of the receiver, called
// only when it is not null, after Go has read recv as the call's first
// argument. rest gives the Go for the member, as safe takes it. A bare
// T receiver, which may stand for a nullable type, keeps the if that
// safe writes.
func (e *emitter) safeCall(x, recv syntax.Expr, rest func(*operand, check.Type) (string, check.Type)) string {
	rt, t := e.info.Types[recv], e.info.Types[x]
	n, ok := rt.(*check.Nullable)
	u, null := t.(*check.Nullable)
	if !ok || !null {
		if _, bare := rt.(*check.TypeParam); bare || ok {
			return e.wrap(x)
		}
		code, ct := rest(&operand{x: recv, code: e.expr(recv)}, rt) // never null
		return e.convert(code, ct, t)
	}
	left, p := e.expr(recv), e.temp()
	body := e.inner(func() {
		code, ct := rest(&operand{code: p}, n.Elem)
		e.put(dest{ret, "", t}, code, ct)
	})
	member := e.closure("func("+p+" "+e.typ(n.Elem)+") "+e.typ(t), body)
	return fmt.Sprintf("%s.Safe[%s, %s](%s, %s)", e.rt(), e.typ(n.Elem), e.typ(u.Elem), left, member)
}

// apiValue writes an api list as a test names it, an rpc.ApiList, or
// a row of one, an rpc.Row (spec/16-tests.md 16.5): its table and its
// name are its own package's, whichever package's test names it, so
// that uncalled counts the calls of every package for the list.
func (e *emitter) apiValue(o *check.Row) string {
	a := e.info.APIs[o.List]
	of := "Table"
	if a.Check == nil {
		of = "Unserved"
	}
	table, name := e.qualify(a.Pkg, e.names[o.List]), strconv.Quote(a.Pkg+"."+o.List.Name)
	if o.Op == nil {
		return fmt.Sprintf("%s(%s, %s)", e.qualify("kogo.rpc", of+"List"), table, name)
	}
	return fmt.Sprintf("%s[%s, %s](%s, %s, %q)", e.qualify("kogo.rpc", of+"Row"), e.typ(o.Op.Input), e.typ(o.Op.Answer), table, name, o.Op.Func.Name)
}

// ident reads a name: a local, a member of this, a top-level val, a
// data object or Unit.
func (e *emitter) ident(x *syntax.Ident) string {
	if c := e.info.Calls[x]; c != nil { // an extension val of this
		code, _ := e.call(x, c, nil, nil)
		return code
	}
	switch o := e.info.Uses[x].(type) {
	case *check.Row: // an api list, as a value in a test
		return e.apiValue(o)
	case *check.Var:
		switch o.Kind {
		case check.Property:
			code, _ := e.thisAt(x)
			return e.prop(code, o)
		case check.Global:
			if q, ok := o.Decl.(*syntax.Queue); ok { // a queue's name, as a value
				return e.qualify(o.Pkg, e.names[q])
			}
			return e.qualify(o.Pkg, e.names[o])
		}
		code := e.fn.names[o]
		if code == "" {
			code = "this_"
		}
		if o.Mutable {
			// Go orders calls left to right, and not the read of a
			// variable beside a call that changes it.
			code = e.rt() + ".Val(" + code + ")"
		}
		if t := e.info.Narrowed[x]; t != nil {
			code = e.narrow(code, o.Type, t)
		}
		return code
	case *check.TypeDecl:
		return e.typ(&check.Named{Decl: o}) + "{}"
	}
	panic("emit: " + x.Name + " refers to nothing")
}

// thisAt gives this, and its type, where the name id reads a member
// of it unwritten.
func (e *emitter) thisAt(id *syntax.Ident) (string, check.Type) {
	if t := e.info.Narrowed[id]; t != nil {
		return e.narrow("this_", e.this, t), t
	}
	return "this_", e.this
}

// prop reads a property of the Go value code.
func (e *emitter) prop(code string, v *check.Var) string {
	switch v.Owner.Kind {
	case "enum class": // its name
		return "string(" + code + ")"
	case "interface", "sealed interface":
		return code + ".Get" + export(v.Name) + "()"
	}
	return deref(code) + "." + export(v.Name)
}

// deref gives code, a pointer read as (*p), as p alone, since Go reads
// a field through a pointer to a struct the same; other code is kept.
func deref(code string) string {
	if !strings.HasPrefix(code, "(*") {
		return code
	}
	depth := 0
	for i, r := range code {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth == 0 {
			if i == len(code)-1 {
				return code[2:i]
			}
			return code
		}
	}
	return code
}

// sel reads x.name, and gives its type. recv, when set, stands for
// x: the receiver of a ?. once it is known not to be null.
func (e *emitter) sel(x *syntax.Select, recv *operand, rt check.Type) (string, check.Type) {
	if c := e.info.Calls[x]; c != nil { // an extension val
		return e.call(x, c, recv, rt)
	}
	switch o := e.info.Uses[x].(type) {
	case *check.Row: // a row of an api list, as a value in a test
		return e.apiValue(o), e.info.Types[x]
	case *check.TypeDecl: // a data object
		return e.typ(&check.Named{Decl: o}) + "{}", e.info.Types[x]
	case *check.Var:
		switch {
		case o.Kind == check.Entry:
			return e.qualify(o.Owner.Pkg, e.names[o]), o.Type
		case o.Decl == nil && o.Name == "entries":
			return e.entries(o.Owner), o.Type
		}
		if recv == nil {
			recv, rt = &operand{code: e.expr(x.X)}, e.info.Types[x.X]
		}
		return e.prop(recv.code, o), check.Subst(o.Type, o.Owner.Params, rt.(*check.Named).Args)
	}
	panic("emit: ." + x.Name + " refers to nothing")
}

// lambda writes a lambda as a Go function value: one that takes a
// parameter, it included, on lines of its own, as its author's logic;
// one that takes none as closure lays it out. The block of a raise
// scope, whose receiver is Raise<E>, takes the scope's handle first;
// the lambdas inside it capture the handle.
func (e *emitter) lambda(l *syntax.Lambda) string {
	ft := e.info.Types[l].(*check.FuncType)
	var params []string
	defer func(r *raise) { e.raise = r }(e.raise)
	if ft.Receiver != nil {
		e.raise = &raise{e.local(ft, "raise"), ft.Receiver.(*check.Named)}
		params = append(params, e.raise.handle+" "+e.typ(ft.Receiver))
	}
	var destructured []func()
	if len(l.Params) == 0 && len(ft.Params) == 1 {
		params = append(params, e.local(e.info.Vars[l][0], "it")+" "+e.typ(ft.Params[0]))
	}
	for i, p := range l.Params {
		if vars := e.info.Vars[p]; p.Destructure == nil {
			params = append(params, e.local(vars[0], p.Name)+" "+e.typ(ft.Params[i]))
		} else {
			t := e.temp()
			params = append(params, t+" "+e.typ(ft.Params[i]))
			destructured = append(destructured, func() { e.parts(vars, t, ft.Params[i]) })
		}
	}
	body := e.inner(func() {
		for _, declare := range destructured {
			declare()
		}
		e.block(l.Body, dest{ret, "", ft.Result})
		e.end(ft.Result)
	})
	head := "func(" + strings.Join(params, ", ") + ") " + e.typ(ft.Result)
	if len(ft.Params) > 0 {
		return e.unfolded(head, body)
	}
	return e.closure(head, body)
}

// plain reports whether Go's == compares values of the type t as
// Kogo's does: a number, a String, a Boolean, a Char, an enum or a
// data object.
func plain(t check.Type) bool {
	n, ok := t.(*check.Named)
	return ok && (n.Decl.Kind == "enum class" || n.Decl.Kind == "data object" || n.Decl.Kind == "builtin" && n.Decl.Name != "Unit" && n.Decl.Name != "Nothing")
}

// equal gives x == y for two values of the type t as a data class
// compares its properties: by the type's own == where compares marked
// it, and so for a T? of such a type once neither is null, by Go's ==
// for a plain value but a Double, which Kotlin's equals compares, and
// by rt.Equal for any other.
func (e *emitter) equal(x, y string, t check.Type) string {
	switch td := e.equality(t); {
	case td != nil && e.compared[td] && td.Kind == "sealed interface":
		return e.qualify(td.Pkg, e.names[equalFn{td}]) + "(" + x + ", " + y + ")"
	case td != nil && e.compared[td]:
		return x + ".Equal(" + y + ")"
	case e.own(t) != "":
		return e.rt() + ".EqualBy(" + x + ", " + y + ", " + e.own(t) + ")"
	case builtin(t, "Double"):
		return e.rt() + ".SameDouble(" + x + ", " + y + ")"
	case plain(t):
		return x + " == " + y
	}
	return e.rt() + ".Equal(" + x + ", " + y + ")"
}

// own gives the Go function that compares two values of t, a T? whose
// T has its own ==, once neither is null: the data class's method
// Equal, as T.Equal, or the sealed interface's function. It gives ""
// for any other type.
func (e *emitter) own(t check.Type) string {
	n, ok := t.(*check.Nullable)
	if !ok {
		return ""
	}
	switch td := e.equality(n.Elem); {
	case td == nil || !e.compared[td]:
		return ""
	case td.Kind == "sealed interface":
		return e.qualify(td.Pkg, e.names[equalFn{td}])
	}
	return e.typ(n.Elem) + ".Equal"
}

// double gives t's Double when t is Double or Double?, and nil when
// it is neither.
func double(t check.Type) check.Type {
	if n, ok := t.(*check.Nullable); ok {
		t = n.Elem
	}
	if builtin(t, "Double") {
		return t
	}
	return nil
}

// nullable gives t as a T?: t itself when it is one.
func nullable(t check.Type) check.Type {
	if _, ok := t.(*check.Nullable); ok || t == nil {
		return t
	}
	return &check.Nullable{Elem: t}
}

// equals gives a op y, a being Go of the type at and op == or !=.
// Two values that are each a Double or a Double? are compared by
// IEEE's ==, as Kotlin compares them, once neither is null. Two plain
// values are compared by Go's == or !=, which is its negation, and two
// of a type that compares marked by the type's own ==, once neither is
// null where either is a T?, by rt.EqualBy. Anything else
// is compared by rt's walk: Go compares a pointer by its address, and
// slices not at all.
func (e *emitter) equals(a string, at check.Type, op string, y syntax.Expr) string {
	if l, ok := y.(*syntax.Literal); ok && l.Kind == "Null" && op == "==" {
		return e.isNull(a, at)
	}
	b, bt := e.expr(y), e.info.Types[y]
	if plain(at) && e.same(at, bt) {
		return "(" + a + " " + op + " " + b + ")"
	}
	var code string // and rt imported only where it is read
	switch td := e.equality(at); {
	case double(at) != nil && double(bt) != nil:
		opt := &check.Nullable{Elem: double(at)}
		code = e.rt() + ".EqualDouble(" + e.convert(a, at, opt) + ", " + e.convert(b, bt, opt) + ")"
	case td != nil && e.compared[td] && e.same(at, bt):
		code = e.equal(a, b, at)
	case e.own(nullable(at)) != "" && e.same(nullable(at), nullable(bt)):
		opt := nullable(at)
		code = e.equal(e.convert(a, at, opt), e.convert(b, bt, opt), opt)
	default:
		code = e.rt() + ".Equal(" + a + ", " + b + ")"
	}
	if op == "!=" {
		code = "(!" + code + ")"
	}
	return code
}

// isNull gives the test that code, of the type t, is null: a T? is
// nil, and a bare T, which may stand for a nullable type, is asked as
// it is compared with null.
func (e *emitter) isNull(code string, t check.Type) string {
	if _, ok := t.(*check.Nullable); ok {
		return "(" + code + " == nil)"
	}
	return e.rt() + ".Equal(" + code + ", (*" + e.rt() + ".Nothing)(nil))"
}

// notNull gives the test that code, of the type t, is not null, with
// no brackets of its own: a T? is not nil, and a bare T is asked as
// isNull asks it.
func (e *emitter) notNull(code string, t check.Type) string {
	if _, ok := t.(*check.Nullable); ok {
		return code + " != nil"
	}
	return "!" + e.isNull(code, t)
}

// is gives the test that code, of the type t, is the variant v.
func (e *emitter) is(code string, t, v check.Type) string {
	if n, ok := t.(*check.Nullable); ok {
		return fmt.Sprintf("%s.IsNullable[%s, %s](%s)", e.rt(), e.typ(v), e.typ(n.Elem), code)
	}
	return fmt.Sprintf("%s.Is[%s](%s)", e.rt(), e.typ(v), code)
}

// inRange gives code in a..b or code in a until b. It is a call, so
// that the ends are read, in order, before code, as Kotlin reads them.
func (e *emitter) inRange(code string, r *syntax.Binary) string {
	fn := map[string]string{"..": "In", "until": "InUntil"}[r.Op]
	return fmt.Sprintf("%s.%s(int64(%s), int64(%s), int64(%s))", e.rt(), fn, e.expr(r.X), e.expr(r.Y), code)
}

// num gives a whole number as the type to: an Int beside a Long is
// a Long.
func (e *emitter) num(code string, from, to check.Type) string {
	if builtin(from, "Int") && builtin(to, "Long") {
		return "int64(" + code + ")"
	}
	return code
}

// arith gives a op b for two numbers (spec.md section 3). Division is
// a call, so that a division by zero panics in source order. A Double
// product is converted, which stops Go fusing it with an addition into
// one instruction that rounds once: Kotlin rounds each.
func (e *emitter) arith(op, a string, at check.Type, b string, bt check.Type) string {
	t := at
	if builtin(bt, "Long") {
		t = bt
	}
	a, b = e.num(a, at, t), e.num(b, bt, t)
	switch {
	case op == "/":
		return e.rt() + ".Div(" + a + ", " + b + ")"
	case op == "%" && builtin(t, "Double"):
		return e.rt() + ".Mod(" + a + ", " + b + ")"
	case op == "%":
		return e.rt() + ".Rem(" + a + ", " + b + ")"
	case op == "*" && builtin(t, "Double"):
		return "float64(" + a + " * " + b + ")"
	}
	return "(" + a + " " + op + " " + b + ")"
}

func (e *emitter) binary(x *syntax.Binary) string {
	switch x.Op {
	case "&&", "||":
		return "(" + e.expr(x.X) + " " + x.Op + " " + e.expr(x.Y) + ")"
	case "?:":
		if code, t := e.orFail(x); t != nil {
			return e.convert(code, t, e.info.Types[x])
		}
		return e.or(x)
	case "==", "!=":
		a, b := x.X, x.Y
		if l, ok := a.(*syntax.Literal); ok && l.Kind == "Null" {
			a, b = b, a
		}
		if l, ok := b.(*syntax.Literal); ok && l.Kind == "Null" && x.Op == "!=" {
			return "(" + e.notNull(e.expr(a), e.info.Types[a]) + ")"
		}
		return e.equals(e.expr(a), e.info.Types[a], x.Op, b)
	case "in":
		if r, ok := x.Y.(*syntax.Binary); ok && (r.Op == ".." || r.Op == "until") {
			return e.inRange(e.expr(x.X), r)
		}
	}
	if c := e.info.Calls[x]; c != nil { // an operator that is a binding
		code, _ := e.call(x, c, nil, nil)
		if strings.ContainsAny(x.Op, "<>") {
			code = "(" + code + " " + x.Op + " 0)"
		}
		return code
	}
	a := e.expr(x.X)
	if constant(x.X) && constant(x.Y) { // then Go would work it out
		a = e.rt() + ".Val(" + a + ")"
	}
	return e.arith(x.Op, a, e.info.Types[x.X], e.expr(x.Y), e.info.Types[x.Y])
}

// An operand of a call: its receiver or an argument.
type operand struct {
	x    syntax.Expr // nil for a receiver already read, and for a default
	code string
	late bool // a constructor's default: read after the arguments written
}

// ordered gives the Go that build makes of the operands, read in the
// order they are written. Go reads a call's operands in the order of
// their slots, which named arguments do not follow: then each is read
// into a temporary first.
func (e *emitter) ordered(ops []operand, result check.Type, build func(codes []string) string) string {
	var codes []string
	var written []int
	last, late, inOrder := -1, false, true
	for i, o := range ops {
		codes = append(codes, o.code)
		if _, lambda := o.x.(*syntax.Lambda); o.late {
			late = true
		} else if o.x != nil && !lambda {
			at := first(o.x).Offset
			inOrder = inOrder && !late && at > last
			last = max(last, at)
			written = append(written, i)
		}
	}
	if inOrder {
		return build(codes)
	}
	slices.SortFunc(written, func(i, j int) int { return first(ops[i].x).Offset - first(ops[j].x).Offset })
	body := e.inner(func() {
		for _, i := range written {
			t := e.temp()
			e.w("%s := %s", t, codes[i])
			codes[i] = t
		}
		e.w("return %s", build(codes))
	})
	return e.closure("func() "+e.typ(result), body) + "()"
}

// callExpr writes a call, traced to its own line when a statement
// runs over several.
func (e *emitter) callExpr(x *syntax.Call, recv *operand, rt check.Type) (string, check.Type) {
	code, t := e.call(x, e.info.Calls[x], recv, rt)
	if line := x.At().Line; line != e.line {
		code = fmt.Sprintf("/*line %s:%d*/%s", e.path, line, code)
	}
	return code, t
}

// call writes a call as the checker settled it, and gives the type
// of its value: at is the call, or the name or the operator that
// stands for one. recv, when set, stands for the receiver, of type
// rt: that of a ?. once it is known not to be null.
func (e *emitter) call(at syntax.Node, c *check.Call, recv *operand, rt check.Type) (string, check.Type) {
	if c == nil { // one of the five calls of spec.md 10.2, which the checker settles apart, on a Tx that is not null
		return e.sql(at.(*syntax.Call)), e.info.Types[at]
	}
	f, handle := c.Func, e.handle
	e.handle = ""
	// bind, raise, ensure and ensureNotNull are given the handle of
	// the raise scope they are in, and fail with its E (prelude/kogo).
	form, bind := e.info.Fails[at] != nil, ""
	if form && f.Name != "bind" { // called on the scope, in place of this
		args := slices.Clone(c.TypeArgs)
		args[0] = e.raise.typ.Args[0]
		c = &check.Call{Func: f, TypeArgs: args, Args: c.Args}
		recv, rt = &operand{code: e.raise.handle}, e.raise.typ
	}
	var ops []operand
	if f == nil { // a value of a function type is called
		x := at.(*syntax.Call)
		ft, ok := e.info.Types[x.Fun].(*check.FuncType)
		if !ok || recv != nil {
			e.notYet(at, "a ?. call of a property that holds a function", "bind the property to a val and test it for null")
			return "nil", e.info.Types[x]
		}
		ops = append(ops, operand{x: x.Fun, code: e.expr(x.Fun)})
		for i, as := range c.Args {
			ops = append(ops, operand{x: as[0], code: e.value(as[0], ft.Params[i])})
		}
		return e.ordered(ops, ft.Result, func(codes []string) string {
			return codes[0] + "(" + strings.Join(codes[1:], ", ") + ")"
		}), ft.Result
	}
	if form && f.Name == "bind" && recv == nil {
		if code, ok := e.direct(c); ok {
			return code, c.TypeArgs[1]
		}
	}
	e.instantiate(at, f, c.TypeArgs)
	sub := func(t check.Type) check.Type { return check.Subst(t, f.TypeParams, c.TypeArgs) }
	if f.Receiver != nil {
		switch {
		case recv != nil:
		case c.Receiver != nil:
			recv, rt = &operand{x: c.Receiver, code: e.expr(c.Receiver)}, e.info.Types[c.Receiver]
		default: // this, unwritten: at is the name, or the call of it
			id, _ := at.(*syntax.Ident)
			if x, ok := at.(*syntax.Call); ok {
				id = x.Fun.(*syntax.Ident)
			}
			code, t := e.thisAt(id)
			recv, rt = &operand{code: code}, t
		}
		if f.Kind == check.Fun || f.Kind == check.Getter {
			recv.code = e.convert(recv.code, rt, sub(f.Receiver))
		}
		ops = append(ops, *recv)
	}
	if f.Kind == check.Copy {
		return e.copied(c, ops[0].code, rt), rt
	}
	if f.Kind == check.Constructor && e.readsArgs(f.Owner) && slices.ContainsFunc(c.Args, func(as []syntax.Expr) bool { return len(as) == 0 }) {
		t := &check.Named{Decl: f.Owner, Args: c.TypeArgs}
		return e.built(c, f, sub, t), t
	}
	for i, p := range f.Params {
		pd, _ := p.Decl.(*syntax.Param)
		pt := sub(p.Type)
		for _, a := range c.Args[i] {
			code := e.value(a, pt)
			if pd != nil && pd.Default != nil && f.Kind != check.Constructor {
				code = fmt.Sprintf("%s.Ptr[%s](%s)", e.rt(), e.typ(pt), code)
			}
			ops = append(ops, operand{x: a, code: code})
		}
		switch {
		case len(c.Args[i]) > 0 || pd != nil && pd.Vararg:
		case f.Kind == check.Constructor:
			ops = append(ops, operand{code: e.atCall(f.TypeParams, c.TypeArgs, func() string { return e.value(pd.Default, pt) }), late: true})
		default: // the fun gives its parameter the default
			ops = append(ops, operand{code: "nil"})
		}
	}
	if form && f.Name == "bind" {
		scopeErr := e.raise.typ.Args[0]
		bind = ", " + e.typ(scopeErr)
		ops = append(ops, operand{code: e.raise.handle}, operand{code: e.widener(c.TypeArgs[0], scopeErr)})
	}
	if handle != "" {
		ops = append(ops, operand{code: handle})
	}
	result := sub(f.Result)
	if handle != "" { // the twin's call gives its A, not the fun's Either
		result = sub(e.info.Calls[e.twins[f]].TypeArgs[1])
	}
	build := func(codes []string) string {
		name := e.fn.names[f] // a local fun
		if name == "" && handle != "" {
			name = e.qualify(f.Pkg, e.names[twin{f}])
			if len(c.TypeArgs) > 0 {
				name += "[" + e.typs(c.TypeArgs) + "]"
			}
		} else if name == "" {
			name = e.qualify(f.Pkg, keyed(f, c.TypeArgs, e.names[f]))
			if len(c.TypeArgs) > 0 {
				name += "[" + e.typs(c.TypeArgs) + bind + "]"
			}
		}
		return name + "(" + strings.Join(codes, ", ") + ")"
	}
	switch f.Kind {
	case check.Constructor:
		result = &check.Named{Decl: f.Owner, Args: c.TypeArgs}
		build = func(codes []string) string {
			for i, p := range f.Params {
				codes[i] = export(p.Name) + ": " + codes[i]
			}
			return e.typ(result) + "{" + strings.Join(codes, ", ") + "}"
		}
	case check.ToString:
		build = func(codes []string) string { return e.rt() + ".ToString(" + codes[0] + ")" }
	case check.ValueOf:
		build = func(codes []string) string {
			return fmt.Sprintf("%s(%s, %s, %q)", e.qualify("kogo", "EnumValueOf"), e.entries(f.Owner), codes[0], f.Owner.Pkg+"."+f.Owner.Name)
		}
	case check.Method:
		build = func(codes []string) string {
			return codes[0] + "." + export(f.Name) + "(" + strings.Join(codes[1:], ", ") + ")"
		}
	}
	if b, ok := at.(*syntax.Binary); ok && b.Op == "in" { // c.contains(x): Kotlin reads c first, its slot's order
		for i := range ops {
			ops[i].x = nil
		}
	}
	return e.ordered(ops, result, build), result
}

// readsArgs says whether a default of td's constructor reads a
// property before it: the parameter its Param's second Var is.
func (e *emitter) readsArgs(td *check.TypeDecl) bool {
	if e.argsRead == nil {
		e.argsRead = map[*check.TypeDecl]bool{}
		for _, o := range e.info.Uses {
			if v, ok := o.(*check.Var); ok && v.Kind == check.Param && v.Owner != nil {
				e.argsRead[v.Owner] = true
			}
		}
	}
	return e.argsRead[td]
}

// built writes a constructor's call that leaves out a default reading
// a property before it, in Kotlin's order: the arguments as written,
// each into a temporary, then each default left out, in the
// parameters' order, reading the temporaries of those before it.
func (e *emitter) built(c *check.Call, f *check.Func, sub func(check.Type) check.Type, t check.Type) string {
	codes := make([]string, len(f.Params))
	var written []int
	for i, as := range c.Args {
		if len(as) > 0 {
			codes[i] = e.value(as[0], sub(f.Params[i].Type))
			written = append(written, i)
		}
	}
	slices.SortFunc(written, func(i, j int) int { return first(c.Args[i][0]).Offset - first(c.Args[j][0]).Offset })
	body := e.inner(func() {
		for _, i := range written {
			tmp := e.temp()
			e.w("%s := %s", tmp, codes[i])
			codes[i] = tmp
		}
		for i, p := range f.Params {
			pd := p.Decl.(*syntax.Param)
			if len(c.Args[i]) == 0 {
				code := e.atCall(f.TypeParams, c.TypeArgs, func() string { return e.value(pd.Default, sub(p.Type)) })
				codes[i] = e.temp()
				e.w("%s := %s", codes[i], code)
			}
			e.fn.names[e.info.Vars[pd][1]] = codes[i]
		}
		for i, p := range f.Params {
			delete(e.fn.names, e.info.Vars[p.Decl.(*syntax.Param)][1])
			codes[i] = export(p.Name) + ": " + codes[i]
		}
		e.w("return %s{%s}", e.typ(t), strings.Join(codes, ", "))
	})
	return e.closure("func() "+e.typ(t), body) + "()"
}

// direct writes c, a bind, as a call of its receiver's twin, given
// the scope's handle, where the receiver is a call of a fun that has
// one and the twin's E and A are the bind's, with no widening: a
// Raise<E> is no Raise<F> in Go.
func (e *emitter) direct(c *check.Call) (string, bool) {
	x, ok := c.Receiver.(*syntax.Call)
	if !ok || e.info.Calls[x] == nil {
		return "", false
	}
	inner := e.info.Calls[x]
	either := e.twins[inner.Func]
	if either == nil {
		return "", false
	}
	sub := func(i int) check.Type { // the twin's E or A at this call
		return check.Subst(e.info.Calls[either].TypeArgs[i], inner.Func.TypeParams, inner.TypeArgs)
	}
	scope := e.raise.typ.Args[0]
	if !e.same(sub(0), scope) || !e.same(c.TypeArgs[0], scope) || !e.same(sub(1), c.TypeArgs[1]) {
		return "", false
	}
	e.handle = e.raise.handle
	code, _ := e.callExpr(x, nil, nil)
	return code, true
}

// atCall gives the Go that write makes of a declaration's own code
// written at a call of it, such as a constructor's default: each of
// its type parameters names the Go type of the call's type argument.
func (e *emitter) atCall(tps []*check.TypeParam, args []check.Type, write func() string) string {
	for i, tp := range tps {
		name, ok := e.fn.names[tp]
		e.fn.names[tp] = e.typ(args[i])
		defer func() {
			if ok {
				e.fn.names[tp] = name
			} else {
				delete(e.fn.names, tp)
			}
		}()
	}
	return write()
}

// copied writes x.copy(...): the value, with each property that the
// call names given its new value, in the order written.
func (e *emitter) copied(c *check.Call, recv string, t check.Type) string {
	n := t.(*check.Named)
	tmp := e.temp()
	var args []syntax.Expr
	field := map[syntax.Expr]*check.Var{}
	for i, p := range c.Func.Params {
		for _, a := range c.Args[i] {
			args = append(args, a)
			field[a] = p
		}
	}
	slices.SortFunc(args, func(a, b syntax.Expr) int { return first(a).Offset - first(b).Offset })
	body := e.inner(func() {
		e.w("%s := %s", tmp, recv)
		for _, a := range args {
			e.w("%s.%s = %s", tmp, export(field[a].Name), e.value(a, check.Subst(field[a].Type, n.Decl.Params, n.Args)))
		}
		e.w("return %s", tmp)
	})
	return e.closure("func() "+e.typ(t), body) + "()"
}

// keyed gives the Go name of table(), get, put or getOrPut on a Table
// keyed by a data class, whose Go map Go keys by the key's own type,
// written in the call: Keyed_fun for Table_fun. Any other call keeps name.
func keyed(f *check.Func, args []check.Type, name string) string {
	if f.Pkg != "kogo.table" || len(args) != 2 || !slices.Contains([]string{"table", "get", "put", "getOrPut"}, f.Name) {
		return name
	}
	if k, ok := args[0].(*check.Named); ok && k.Decl.Kind == "data class" {
		return strings.Replace(name, "Table_", "Keyed_", 1)
	}
	return name
}
