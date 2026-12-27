package check

import (
	"slices"

	"github.com/Cloud-Limo/kogo/syntax"
)

// twins refuses the two shapes of declaration by which a value Kotlin
// narrows and Kogo does not could name another declaration (spec.md
// 4): a fun or an extension val whose receiver and parameters each fit
// another's of its name, among those one file can see, and an extension
// on a sealed interface named for a member of one of its variants.
// thisMember refuses the third, a bare name.
func (c *checker) twins(files []*syntax.File) {
	for _, f := range files {
		c.enter(f, c.pkgOf(f.Package.Name))
		imports, names := map[string]*syntax.Import{}, map[string]bool{}
		for _, imp := range f.Imports {
			imports[imp.Local()] = imp
			names[imp.Local()] = true
		}
		for name := range c.pkg.funcs {
			names[name] = true
		}
		for name := range c.members {
			names[name] = true
		}
		for name := range names {
			fs := c.funcs(name)
			c.pairs(fs, name, imports[name])
			for _, g := range fs {
				if n, _ := g.Receiver.(*Named); n != nil && g.file == f {
					if v := variantHas(n, name, g.Kind == Getter); v != "" {
						c.errorf(g.Decl, "narrowed-twin", "%s has a member %s, which Kotlin reads over this extension wherever it knows the value is one, and Kogo only where its own test narrows it (spec.md 4): name the extension otherwise", v, name)
					}
				}
			}
		}
		for _, d := range c.pkg.types {
			if d.file != f {
				continue
			}
			methods := slices.Clone(d.Methods)
			for _, s := range d.Supers {
				methods = append(methods, s.Decl.Methods...)
			}
			for name := range byName(methods) {
				c.pairs(c.methods(self(d), name), "", nil)
			}
		}
	}
}

// pairs refuses each of fs, the funs a file sees by one name, that
// another covers. Two that meet by imp, the file's import of the name,
// are refused there, and any other at the narrower, or at the wider
// where the narrower is the prelude's.
func (c *checker) pairs(fs []*Func, name string, imp *syntax.Import) {
	file := c.file
	defer func() { c.file = file }()
	from := c.imports[file][name]
	brought := func(f *Func) bool { return from != nil && slices.Contains(from.funcs[name], f) }
	for _, n := range fs {
		for _, w := range fs {
			if !covers(w, n) {
				continue
			}
			at, on, fix := n.Decl, n.file, "rename one"
			switch {
			case brought(n) && brought(w):
				continue // refused in their own package
			case brought(n) || brought(w):
				other := n
				if brought(n) {
					other = w
				}
				if imp.As == nil && other.Pkg != c.pkg.name {
					continue // the import's own package sees both
				}
				at, on, fix = imp, file, "import it as another name, or rename one"
			case !c.own[n.file] && !c.own[w.file]:
				continue
			case !c.own[n.file]:
				at, on = w.Decl, w.file
			}
			if pos := at.At(); slices.ContainsFunc(c.errs, func(e *syntax.Error) bool {
				return e.File == on.Name && e.Line == pos.Line && e.Column == pos.Column
			}) {
				continue // told, by another file or for another reason
			}
			c.file = on
			c.errorf(at, "narrowed-twin", "%s of package %s fits wherever %s of package %s does, so no call of Kogo's chooses the second (spec.md 5.2), and Kotlin calls it where it knows the narrower type: %s", describe(w, nil), w.Pkg, describe(n, nil), n.Pkg, fix)
		}
	}
}

// covers reports whether w fits wherever n does, in a call of a count
// both take, and the two differ there. Two that overloads refuses are
// not told again.
func covers(w, n *Func) bool {
	if w == n || (w.Kind == Getter) != (n.Kind == Getter) || (w.Receiver == nil) != (n.Receiver == nil) {
		return false
	}
	if w.Owner != nil { // two members of one value, of two interfaces maybe
		w1, n1 := *w, *n
		w1.Receiver, n1.Receiver = nil, nil
		w, n = &w1, &n1
	}
	k := min(len(w.Params), len(n.Params))
	for _, f := range []*Func{w, n} {
		for _, p := range f.Params[k:] {
			if d, _ := p.Decl.(*syntax.Param); d == nil || d.Default == nil {
				return false
			}
		}
	}
	cut := func(f *Func) string {
		g := *f
		g.Params = f.Params[:k]
		s, ok := shape(&g, false)
		if !ok {
			return ""
		}
		return s
	}
	ew, _ := shape(w, true)
	en, _ := shape(n, true)
	if sw, sn := cut(w), cut(n); sw == "" || sn == "" || sw == sn || w.file == n.file && ew == en {
		return false
	}
	b := binding{}
	for _, p := range w.TypeParams {
		b[p] = nil
	}
	over := func(wt, nt Type) bool {
		if _, bare := nonNull(wt).(*TypeParam); bare {
			return true
		}
		unify(wt, nt, b, func(p *TypeParam, t Type) { b[p] = t })
		return fits(nt, subst(wt, b))
	}
	if w.Receiver != nil && !over(w.Receiver, n.Receiver) {
		return false
	}
	for i := range k {
		if !over(w.Params[i].Type, n.Params[i].Type) {
			return false
		}
	}
	return true
}

// variantHas names the variant of n, a sealed interface, that has a
// member name, or "": for a val any property, and for a fun a fun,
// Kotlin's copy and componentN among them, or a property that holds a
// function.
func variantHas(n *Named, name string, val bool) string {
	for _, v := range n.Decl.Variants {
		b := binding{} // what n's arguments make of v's parameters
		for _, p := range v.Params {
			b[p] = nil
		}
		unify(lift(self(v), n.Decl), n, b, func(p *TypeParam, t Type) { b[p] = t })
		j := componentN(name)
		if slices.ContainsFunc(v.Props, func(p *Var) bool {
			_, called := subst(p.Type, b).(*FuncType)
			return p.Name == name && (val || called)
		}) || !val && (slices.ContainsFunc(v.Methods, func(m *Func) bool { return m.Name == name }) ||
			v.Kind == "data class" && (name == "copy" || j > 0 && j <= len(v.Props))) {
			return v.Name
		}
	}
	return ""
}
