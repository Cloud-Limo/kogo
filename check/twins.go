package check

import (
	"maps"
	"slices"

	"github.com/Cloud-Limo/kogo/syntax"
)

// twins refuses the two shapes of declaration by which a value Kotlin
// narrows and Kogo does not could name another declaration (spec.md
// 4): a top-level fun or an extension val whose receiver and parameters each fit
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
			if slices.ContainsFunc(c.errs, func(e *syntax.Error) bool {
				return e.File == on.Name && e.Line == at.At().Line
			}) {
				continue // told, by another file or for another reason
			}
			c.file = on
			c.errorf(at, "narrowed-twin", "%s of package %s fits wherever %s of package %s does, at a count of arguments both take, so a call that fits both is ambiguous in Kogo (spec.md 5.2), and Kotlin calls the second where it knows the narrower type: %s", describe(w, nil), w.Pkg, describe(n, nil), n.Pkg, fix)
		}
	}
}

// covers reports whether w fits wherever n does, in the calls of some
// count both take, and the two differ there. Two that overloads refuses
// are not told again.
func covers(w, n *Func) bool {
	if (w.Kind == Getter) != (n.Kind == Getter) || (w.Receiver == nil) != (n.Receiver == nil) {
		return false
	}
	ew, _ := shape(w, true)
	en, _ := shape(n, true)
	if w.file == n.file && ew == en {
		return false
	}
	required := func(p *Var) bool { return p.Decl.(*syntax.Param).Default == nil }
	for k := min(len(w.Params), len(n.Params)); k >= 0; k-- {
		if slices.ContainsFunc(w.Params[k:], required) || slices.ContainsFunc(n.Params[k:], required) {
			return false
		}
		w1, n1 := *w, *n
		w1.Params, n1.Params = w.Params[:k], n.Params[:k]
		sw, okw := shape(&w1, false)
		sn, okn := shape(&n1, false)
		if okw && okn && sw != sn && takes(&w1, &n1) {
			return true
		}
	}
	return false
}

// takes reports whether w, which has as many parameters as n, can be
// called with a value of each of n's types. As in a call, the receiver
// settles w's type parameters first, and the arguments settle the rest,
// each by their common type (spec.md 5.1).
func takes(w, n *Func) bool {
	b, met := binding{}, binding{}
	for _, p := range w.TypeParams {
		b[p] = nil
	}
	if w.Receiver != nil {
		unify(w.Receiver, n.Receiver, b, func(p *TypeParam, t Type) { b[p] = t })
		if !fits(n.Receiver, subst(w.Receiver, b)) {
			return false
		}
	}
	ok := true
	for i, p := range w.Params {
		unify(p.Type, n.Params[i].Type, b, func(p *TypeParam, t Type) {
			if met[p] != nil {
				var joined bool
				t, joined = join(met[p], t)
				ok = ok && joined
			}
			met[p] = t
		})
	}
	maps.Copy(b, met)
	for i, p := range w.Params {
		ok = ok && fits(n.Params[i].Type, subst(p.Type, b))
	}
	return ok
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
