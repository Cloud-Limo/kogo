package check

import (
	"slices"

	"github.com/Cloud-Limo/kogo/syntax"
)

// Markers (spec.md section 11). A marker is declared @RequiresOptIn
// annotation class Name; a fun, a val or a constructor that carries
// it may be used only in a file that begins with
// @file:OptIn(Name::class).

func (c *checker) declareMarker(d *syntax.ClassDecl, name string, v vis, taken func(string) bool) {
	if d.Name == ForHost {
		c.errorf(d, "marker", "ForHost is Kogo's own annotation (spec/13-bindings.md 13.2): name the marker otherwise")
	}
	if len(d.Mods.Annotations) != 1 || d.Mods.Annotations[0].Name != "RequiresOptIn" {
		c.errorf(d, "marker", "a marker is declared with @RequiresOptIn and nothing else: @RequiresOptIn annotation class %s", d.Name)
	}
	td := &TypeDecl{Kind: d.Kind, Name: name, Decl: d, vis: v}
	c.info.Classes[d] = td
	if !taken(name) {
		c.pkg.types[name] = td
	}
}

// ForHost is the annotation that puts a top-level val in the package
// an application's Go may name (spec/13-bindings.md 13.2). It is no
// marker, and the emitter reads it.
const ForHost = "ForHost"

// marks reads the markers a declaration carries; a binding's @go is
// the emitter's to read. A top-level val's @ForHost is taken off
// before: see hosts.
func (c *checker) marks(m syntax.Modifiers) []*TypeDecl {
	var out []*TypeDecl
	for _, a := range m.Annotations {
		if a.Name == "go" {
			continue
		}
		if a.Name == ForHost {
			c.forHostOnlyOnVal(a)
			continue
		}
		if d := c.marker(a, a.Name); d != nil {
			out = append(out, d)
		}
	}
	return out
}

// marker finds the marker called name.
func (c *checker) marker(at syntax.Node, name string) *TypeDecl {
	d, _ := c.findType(name)
	switch {
	case d == nil && name == "RequiresOptIn":
		c.errorf(at, "marker", "@RequiresOptIn declares a marker, and goes only on one: @RequiresOptIn annotation class Name")
	case d == nil:
		c.missing(at, name)
	case d.Kind != "annotation class":
		c.errorf(at, "marker", "%s is not a marker: a marker is declared @RequiresOptIn annotation class %s", name, name)
	default:
		c.see(at, name, d.vis)
		return d
	}
	return nil
}

// optIn reads the markers a file opts in to.
func (c *checker) optIn(f *syntax.File) {
	c.optIns[f] = map[*TypeDecl]bool{}
	for _, a := range f.OptIn {
		for _, arg := range a.Args {
			ref := arg.(*syntax.ClassRef) // the parser takes nothing else
			if d := c.marker(ref, ref.Name); d != nil {
				c.optIns[f][d] = true
				c.info.Uses[ref] = d
			}
		}
	}
}

// demand reports a use of a marked declaration in a file that does not
// opt in to each of its markers.
func (c *checker) demand(at syntax.Node, name string, v vis) {
	for _, m := range v.markers {
		if !c.optIns[c.file][m] {
			c.errorf(at, "opt-in", "%s is marked @%s: begin this file with @file:OptIn(%s::class)", name, m.Name, m.Name)
		}
	}
}

// builds reports a value of the data class d made other than by
// calling its constructor, by copy or from a sql row, in a file that
// could not call it (spec.md 3.1, 10.3 and 11).
func (c *checker) builds(at syntax.Node, d *TypeDecl) {
	c.see(at, d.Name+"'s constructor", d.Ctor.vis)
	c.demand(at, d.Name, d.Ctor.vis)
}

func (c *checker) forHostOnlyOnVal(a *syntax.Annotation) {
	c.errorf(a, "for-host", "@ForHost goes only on a top-level val, which the application's Go reads: put the value in one, @ForHost val name: Type = ..., or take @ForHost off")
}

// hosts gives a top-level val's modifiers without its @ForHost, which
// it refuses on a val that Go cannot be given: a private one, and an
// external one, which is Go's already.
func (c *checker) hosts(d *syntax.ValDecl) syntax.Modifiers {
	m := d.Mods
	m.Annotations = nil
	for _, a := range d.Mods.Annotations {
		switch {
		case a.Name != ForHost:
			m.Annotations = append(m.Annotations, a)
		case d.Mods.Visibility == "private":
			c.errorf(a, "for-host", "@ForHost hands %s to the application's Go, and a private val is its file's alone: take private off, or @ForHost", d.Name)
		case d.Mods.External:
			c.errorf(a, "for-host", "%s is external, Go's own already: take @ForHost off", d.Name)
		}
	}
	return m
}

// hostsNoFun refuses @ForHost on a val whose type holds a function,
// through a nullable, a type's arguments, a data class's properties
// and a sealed interface's variants: Go could call it with a Db of its
// own, around a list's check. An interface's methods stay a reviewer's
// (spec/13-bindings.md 13.2). It runs once every class is read.
func (c *checker) hostsNoFun(d *syntax.ValDecl, t Type) {
	i := slices.IndexFunc(d.Mods.Annotations, func(a *syntax.Annotation) bool { return a.Name == ForHost })
	if i < 0 || d.Mods.Visibility == "private" || d.Mods.External {
		return
	}
	seen := map[*TypeDecl]bool{}
	var fun func(t Type) bool
	fun = func(t Type) bool {
		switch t := nonNull(t).(type) {
		case *FuncType:
			return true
		case *Named:
			if slices.ContainsFunc(t.Args, fun) {
				return true
			}
			if seen[t.Decl] {
				return false
			}
			seen[t.Decl] = true
			if slices.ContainsFunc(t.Decl.Variants, func(v *TypeDecl) bool { return fun(&Named{Decl: v}) }) {
				return true
			}
			return t.Decl.Ctor != nil && slices.ContainsFunc(t.Decl.Ctor.Params, func(p *Var) bool { return fun(p.Type) })
		}
		return false
	}
	if fun(t) {
		c.errorf(d.Mods.Annotations[i], "for-host", "@ForHost hands %s to the application's Go, and its type holds a function, which Go could call with a Db of its own: hand Go a value, not a fun, or take @ForHost off", d.Name)
	}
}
