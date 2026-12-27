package check

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/Cloud-Limo/kogo/syntax"
)

// The forms of this file are refused because kotlinc refuses them
// (spec.md 1); kotlin/refused holds a file of each.

// topLevel refuses what no top-level declaration of a program has:
// override, and a marker on a typealias.
func (c *checker) topLevel(d syntax.Decl) {
	var m syntax.Modifiers
	switch d := d.(type) {
	case *syntax.FunDecl:
		m = d.Mods
	case *syntax.ValDecl:
		m = d.Mods
	case *syntax.ClassDecl:
		m = d.Mods
	case *syntax.TypeAlias:
		m = d.Mods
		for _, a := range m.Annotations {
			c.errorf(a, "marker", "a marker goes on a fun, a val or a constructor, not a typealias: remove @%s", a.Name)
		}
	}
	if m.Override {
		c.errorf(d, "override", "override goes on a data class's member, and this is declared at the top level: remove it")
	}
}

// constant refuses a const val that is not a number, a Boolean, a
// Char or a String, or whose value is not made of literals and other
// const vals.
func (c *checker) constant(d *syntax.ValDecl, t Type) {
	ok := slices.ContainsFunc([]*Named{tInt, tLong, tDouble, tBoolean, tChar, tString}, func(n *Named) bool { return is(t, n) })
	if _, null := t.(*Nullable); !ok || null {
		c.errorf(d, "const", "a const val is an Int, a Long, a Double, a Boolean, a Char or a String, and this one is a %s: remove const", t)
		return
	}
	var fixed func(e syntax.Expr) bool
	fixed = func(e syntax.Expr) bool {
		switch e := e.(type) {
		case *syntax.Literal:
			return true
		case *syntax.StringLit:
			return !slices.ContainsFunc(e.Parts, func(p syntax.Expr) bool { return !fixed(p) })
		case *syntax.Unary:
			return fixed(e.X)
		case *syntax.Binary:
			return !slices.Contains([]string{"?:", "..", "until", "to", "in"}, e.Op) && fixed(e.X) && fixed(e.Y)
		case *syntax.Ident:
			v, _ := c.info.Uses[e].(*Var)
			if v == nil || v.Kind != Global {
				return false
			}
			vd, _ := v.Decl.(*syntax.ValDecl)
			return vd != nil && vd.Mods.Const
		}
		return false
	}
	if d.Value != nil && !fixed(d.Value) {
		c.errorf(d.Value, "const", "a const val's value is made of literals and other const vals: remove const, or write the value")
	}
}

// exposed refuses a type narrower than a declaration that shows it:
// a private type in a public fun's parameter, say.
func (c *checker) exposed(at syntax.Node, v vis, t Type) {
	switch t := t.(type) {
	case *Nullable:
		c.exposed(at, v, t.Elem)
	case *FuncType:
		for _, p := range append(slices.Clone(t.Params), t.Receiver, t.Result) {
			c.exposed(at, v, p)
		}
	case *Named:
		if narrower(t.Decl.visibility, v.visibility) && c.visible(t.Decl.vis) {
			c.errorf(at, "exposed", "%s is %s and what shows it here is %s, which kotlinc refuses: make it %s too, or %s wider", t.Decl.Name, t.Decl.visibility, cmp.Or(v.visibility, "public"), t.Decl.visibility, t.Decl.Name)
			return
		}
		for _, a := range t.Args {
			c.exposed(at, v, a)
		}
	}
}

// narrower reports whether visibility a is narrower than b.
func narrower(a, b string) bool {
	rank := map[string]int{"": 0, "internal": 1, "private": 2}
	return rank[a] > rank[b]
}

// shows refuses a type in f's signature narrower than v.
func (c *checker) shows(f *Func, v vis) {
	if f.Receiver != nil && f.Owner == nil {
		c.exposed(f.Decl, v, f.Receiver)
	}
	for _, p := range f.Params {
		c.exposed(p.Decl, v, p.Type)
	}
	c.exposed(f.Decl, v, f.Result)
}

// interfaceMember refuses what an interface's member does not have:
// a visibility, external, and the names of Any's members.
func (c *checker) interfaceMember(m syntax.Decl, mods syntax.Modifiers, name string, params int) {
	switch {
	case mods.Visibility != "":
		c.errorf(m, "visibility", "an interface's member has its interface's visibility, and kotlinc refuses %s here: remove it", mods.Visibility)
	case mods.External:
		c.errorf(m, "external", "an interface's member is not external: remove the word")
	case params == 0 && (name == "toString" || name == "hashCode"):
		c.errorf(m, "override", "every value has %s(), which this would hide without override, as kotlinc has it: rename it", name)
	}
}

// twice refuses a property or a supertype a type names twice.
func (c *checker) twice(td *TypeDecl) {
	seen := map[string]bool{}
	for _, p := range td.Props {
		if seen[p.Name] {
			c.errorf(p.Decl, "duplicate", "%s declares %s twice: rename one", td.Name, p.Name)
		}
		seen[p.Name] = true
	}
	names := map[string]bool{}
	for _, s := range td.Decl.Supers {
		if n, ok := s.(*syntax.NamedType); ok && names[n.Name] {
			c.errorf(s, "duplicate", "%s names %s twice: name it once", td.Name, n.Name)
		} else if ok {
			names[n.Name] = true
		}
	}
	if td.Kind == "data class" && len(td.Decl.Params) == 0 {
		c.errorf(td.Decl, "data-class", "a data class has at least one property, as kotlinc has it: write data object %s", td.Name)
	}
}

// inferredCycles refuses funs that take their result types from one
// another: an = body with no stated result whose calls reach itself
// through such funs alone.
func (c *checker) inferredCycles() {
	inferred := func(o Object) bool {
		f, ok := o.(*Func)
		if !ok {
			return false
		}
		d, _ := f.Decl.(*syntax.FunDecl)
		return d != nil && d.Expr != nil && d.Result == nil
	}
	for _, f := range c.info.Funcs {
		if !inferred(f) {
			continue
		}
		seen := map[Object]bool{}
		for queue := slices.Clone(c.reads[f]); len(queue) > 0; queue = queue[1:] {
			o := queue[0]
			if seen[o] || !inferred(o) {
				continue
			}
			if seen[o] = true; o == f {
				c.file = f.file
				c.errorf(f.Decl, "return-type", "%s takes its return type from a fun that takes its own from %s, which kotlinc refuses: state it, fun %s(): Type", f.Name, f.Name, f.Name)
				break
			}
			queue = append(queue, c.reads[o]...)
		}
	}
}

// mentions reports whether t holds the type parameter p.
func mentions(t Type, p *TypeParam) bool {
	switch t := t.(type) {
	case *TypeParam:
		return t == p
	case *Nullable:
		return mentions(t.Elem, p)
	case *Named:
		return slices.ContainsFunc(t.Args, func(a Type) bool { return mentions(a, p) })
	case *FuncType:
		return slices.ContainsFunc(append(slices.Clone(t.Params), t.Receiver, t.Result), func(a Type) bool { return mentions(a, p) })
	}
	return false
}

// overMember refuses an application's extension fun named for a member
// function Kotlin has on its receiver, or extension val named for a
// member property, which Kotlin calls over the extension wherever it
// fits: the text would mean one thing to Kotlin and another to Kogo.
// toString, equals and hashCode are member functions of every type, and
// invoke of a function type. The prelude's own extensions are its
// members' stand-ins, and pass.
func (c *checker) overMember(at syntax.Node, name string, recv Type, val bool) {
	if !c.own[c.file] || recv == unknown {
		return
	}
	kind, i := "function", 0
	if val {
		kind, i = "property", 1
	}
	_, fn := recv.(*FuncType)
	member := !val && (name == "toString" || name == "equals" || name == "hashCode" || fn && name == "invoke")
	if _, ok := recv.(*TypeParam); ok && !member {
		if name == "invoke" && !val {
			c.errorf(at, "extension-member", "%s is any type, and a function type has a member function invoke in Kotlin, which Kotlin calls over an extension of that name wherever it fits, so the text can mean two things: name the extension otherwise", recv)
			return
		}
		// A bare T is any type, so it has every type's members, and
		// componentN for some program's data class of N properties.
		if j := componentN(name); j > 0 && !val {
			c.errorf(at, "extension-member", "%s is any type, and a data class of %d properties has a member function %s in Kotlin, which Kotlin calls over an extension of that name wherever it fits, so the text can mean two things: name the extension otherwise", recv, j, name)
			return
		}
		for _, t := range slices.Sorted(maps.Keys(kotlinMembers)) {
			if slices.Contains(kotlinMembers[t][i], name) {
				c.errorf(at, "extension-member", "%s is any type, and %s has a member %s %s in Kotlin, which Kotlin calls over an extension of that name wherever it fits, so the text can mean two things: name the extension otherwise", recv, t, kind, name)
				return
			}
		}
	}
	if n, ok := recv.(*Named); ok && !member {
		d := n.Decl
		if d.Kind == "enum class" {
			member = slices.Contains(kotlinMembers["Enum"][i], name)
		}
		// A data class has componentN for each property.
		j := componentN(name)
		member = member || !val && j > 0 && j <= len(d.Props) && d.Kind == "data class" ||
			!c.own[d.file] && slices.Contains(kotlinMembers[d.Name][i], name)
	}
	if member {
		c.errorf(at, "extension-member", "%s has a member %s %s in Kotlin, which Kotlin calls over an extension of that name wherever it fits, so the text can mean two things: name the extension otherwise", recv, kind, name)
	}
}

// receiver reads an extension's receiver, which is not nullable: the
// parser refuses a written ?, and this one a typealias holds.
func (c *checker) receiver(t syntax.Type) Type {
	r := c.typ(t)
	if _, null := r.(*Nullable); null {
		c.errorf(t, "nullable-receiver", "an extension's receiver is not nullable, and this one is a typealias of %s: take the value as a parameter", r)
	}
	return r
}

// componentN gives N for a name a data class's componentN could have,
// componentN with N a whole number from 1 written without a leading 0,
// and 0 for any other name.
func componentN(name string) int {
	k, ok := strings.CutPrefix(name, "component")
	if !ok || k == "" || k[0] == '0' {
		return 0
	}
	j, err := strconv.Atoi(k)
	if err != nil || j < 1 {
		return 0
	}
	return j
}

// thisMember refuses a bare name, read through an implicit this, that
// reached found, the application's own top-level declaration or one it
// imports, where Kotlin finds a member of this's type of that name or
// an extension of its library on it, which the prelude does not declare:
// Kotlin reads the receiver's and Kogo the top-level one (spec.md 5.2).
// Every type has what Any has, a data class its componentN too, and a
// function type invoke; on a bare T equals is a member once this !=
// null narrows it. The raise scope of either { } or db.tx { } is an
// implicit this as well. val tells a property read from a function
// called, one a top-level val holds included, and args is the call's
// count, or -1 where nothing is called. It reports whether it refused.
func (c *checker) thisMember(at syntax.Node, name string, val bool, args int, found vis) bool {
	this := c.this()
	// A variant's member, which Kotlin reads wherever it knows this is
	// that variant, after a test Kogo does not narrow by (spec.md 4).
	if n, ok := this.(*Named); ok {
		if v := variantHas(n, name, val, false); v != nil {
			c.errorf(at, "this-member", "in Kotlin %s here is %s's own wherever it knows this is one, after a test Kogo does not narrow by (spec.md 4), and Kogo reads the top-level %s: rename one, or write this.%s inside a test of this", name, v.Name, name, name)
			return true
		}
	}
	if this == unknown || !c.own[found.file] {
		return false
	}
	i, kind := 0, "function"
	if val {
		i, kind = 1, "property"
	}
	ok := c.onAny(name, val, args)
	switch this := this.(type) {
	case nil:
		ok = false
	case *FuncType:
		ok = ok || !val && name == "invoke"
	case *Named:
		d, n := this.Decl, componentN(name)
		ok = ok || d.Kind == "enum class" && slices.Contains(kotlinReceivers["Enum"][i], name) ||
			!c.own[d.vis.file] && slices.Contains(kotlinReceivers[d.Name][i], name) ||
			!val && d.Kind == "data class" && n > 0 && n <= len(d.Props)
	}
	switch {
	case ok:
		c.errorf(at, "this-member", "in Kotlin %s here can be this %s's %s %s, a member or its library's extension, which the prelude lacks, so Kogo reads the top-level %s instead: rename the top-level %s, or pass the value in as a parameter", name, this, kind, name, name, name)
	case c.raiseThis && c.onAny(name, val, args):
		ok = true
		c.errorf(at, "this-member", "in Kotlin %s here can be the raise scope's %s %s, since this inside either { } or db.tx { } is the scope, and Kogo reads the top-level %s instead: rename the top-level %s", name, kind, name, name, name)
	}
	return ok
}

// onAny reports whether Kotlin finds name on a value of any type, for a
// call of args arguments, and the prelude does not declare it so, as it
// does let. hashCode and toString take none, and each other fun one.
func (c *checker) onAny(name string, val bool, args int) bool {
	i, takes := 0, 1
	if val {
		i = 1
	} else if name == "hashCode" || name == "toString" {
		takes = 0
	}
	return (val || args < 0 || args == takes) && slices.Contains(kotlinReceivers["Any"][i], name) && !slices.ContainsFunc(c.funcs(name), func(f *Func) bool { return onBare(f) && !c.own[f.file] })
}

// onBare reports whether f is an extension on a bare type parameter.
func onBare(f *Func) bool {
	_, bare := f.Receiver.(*TypeParam)
	return bare
}

// scopes reports whether the raise scope around this place takes f, one
// of the core's forms or an extension on a bare type parameter.
func (c *checker) scopes(f *Func) bool {
	return c.raiseThis && (onBare(f) || c.raised(f.Receiver) != nil)
}

// extends reports whether Kotlin finds the extension f on an implicit
// this, the raise scope or the receiver around this place, or on a
// variant of it, which Kotlin may know this to be (spec.md 4).
func (c *checker) extends(f *Func) bool {
	this := c.this()
	if c.scopes(f) || this == nil || f.Receiver == nil || f.Receiver == unknown || c.raised(f.Receiver) != nil || c.otherTx(f) {
		return c.scopes(f)
	}
	_, ok := c.receives(f, this, true)
	return ok || slices.ContainsFunc(variants(this), func(v *Named) bool {
		_, ok := c.receives(f, v, true)
		return ok
	})
}

// called reports whether name(args) could call f, by the count and the
// names of the arguments, or the function that f, an extension val, holds.
func called(f *Func, args []*syntax.Arg) bool {
	if f.Kind == Getter {
		_, ok := f.Result.(*FuncType)
		return ok
	}
	_, fault := place(f, args)
	return f.Kind == Fun && fault == ""
}

// extended refuses a bare name that Kogo reads at the top level, where
// Kotlin first finds an extension of that name, one that fits says yes
// to, on an implicit this (spec.md 5.2). It reports whether it refused.
func (c *checker) extended(at syntax.Node, name string, fits func(*Func) bool) bool {
	for _, f := range c.funcs(name) {
		if fits(f) && c.extends(f) {
			on := "this"
			if c.scopes(f) {
				on = "the raise scope, which this is inside either { } or db.tx { }"
			} else if _, ok := c.receives(f, c.this(), true); !ok {
				on = f.Receiver.String() + ", which this may be after a test Kogo does not narrow by (spec.md 4)"
			}
			c.errorf(at, "ambiguous-call", "in Kotlin %s here can be the extension of that name on %s, and Kogo reads the top-level %s: rename one", name, on, name)
			return true
		}
	}
	return false
}

// scopeFirst refuses a name, bare or after a written this, that Kogo
// reads as a member of this or as an extension on it, where Kotlin
// first finds the raise scope's, one that fits says yes to or that
// every type has (spec.md 9). at is implicit's: nil on another receiver.
func (c *checker) scopeFirst(at *syntax.Ident, name string, val bool, args int, fits func(*Func) bool) {
	if at != nil && c.raiseThis && (c.onAny(name, val, args) || slices.ContainsFunc(c.funcs(name), func(f *Func) bool { return fits(f) && c.scopes(f) })) {
		if v, ok := c.scope.lookup("this").(*Var); ok {
			c.raiseThisAt(at, v.Type)
		}
	}
}

// implicit gives the name of a call or a property read on this, or
// this itself where it is written, and nil on any other receiver.
func implicit(e syntax.Expr) *syntax.Ident {
	if s, ok := e.(*syntax.Select); ok {
		if x, ok := s.X.(*syntax.Ident); !ok || x.Name != "this" {
			return nil
		}
		e = s.X
	}
	id, _ := e.(*syntax.Ident)
	return id
}

// bindsAll refuses a call of the application's own bindAll, or a
// ::bindAll, where Kotlin first finds Arrow's, a member of the raise
// scope on a List, a Set or a Map of Eithers. It does not compare their
// error type: Arrow's can be the scope's of an outer either { } too.
func (c *checker) bindsAll(at syntax.Node, name string, rt Type, args int) {
	n, ok := rt.(*Named)
	if ok && c.raiseThis && name == "bindAll" && args == 0 && slices.Contains([]*TypeDecl{c.prelude("List"), c.prelude("Set"), c.prelude("Map")}, n.Decl) && c.either(n.Args[len(n.Args)-1]) != nil {
		c.errorf(at, "this-member", "in Kotlin bindAll here can be Arrow's, which the raise scope has on a %s, and Kogo reads the application's: rename the application's", n)
	}
}

// shortVariant refuses a short name, in the declaration of a sealed
// interface or of a type nested in it, that is also a type nested
// there (spec.md 3.2): Kotlin reads it as the nested one, and Kogo as
// whatever else has the name.
func (c *checker) shortVariant(at syntax.Node, name string) bool {
	if c.within == nil || !c.own[c.file] || strings.Contains(name, ".") {
		return false
	}
	root, _, _ := strings.Cut(c.within.Name, ".")
	if d, _ := c.findType(root + "." + name); d == nil || d.Pkg != c.within.Pkg {
		return false
	}
	c.errorf(at, "nested-short", "in the body of %s Kotlin reads %s as %s.%s, nested there, and Kogo reads a short name as no nested type: write %s.%s in full (spec.md 3.2)", root, name, root, name, root, name)
	return true
}
