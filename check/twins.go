package check

import (
	"maps"
	"slices"

	"github.com/Cloud-Limo/kogo/syntax"
)

// twins refuses the two shapes of declaration by which a value Kotlin
// narrows and Kogo does not could name another declaration (spec.md 4):
// a top-level fun or an extension val whose receiver and parameters
// each fit another's of its name, or a constructor's, or the reverse,
// among those one file can see, and an extension on a sealed interface,
// or on any type, named for a member of a variant. thisMember and
// extended refuse the third, a bare name.
func (c *checker) twins(files []*syntax.File) {
	var every []*Named // each type with its variants, for an extension on any type
	for _, pkg := range slices.Sorted(maps.Keys(c.pkgs)) {
		types := c.pkgs[pkg].types
		for _, name := range slices.Sorted(maps.Keys(types)) {
			every = append(every, self(types[name]))
		}
	}
	for _, f := range files {
		c.enter(f, c.pkgOf(f.Package.Name))
		imports, names := map[string]*syntax.Import{}, map[string]bool{}
		for _, imp := range f.Imports {
			imports[imp.Local()] = imp
			names[imp.Local()] = true
		}
		for _, fs := range []map[string][]*Func{c.pkg.funcs, c.members, c.pkgs["kogo"].funcs} {
			for name := range fs {
				names[name] = true
			}
		}
		for _, name := range slices.Sorted(maps.Keys(names)) {
			fs := c.funcs(name)
			if k := c.ctor(name); k != nil {
				fs = append(fs, k)
			}
			c.pairs(fs, name, imports[name])
			for _, g := range fs {
				on := every
				if n, _ := g.Receiver.(*Named); n != nil {
					on = []*Named{n}
				} else if !onBare(g) {
					continue
				}
				at, in, fix := syntax.Node(g.Decl), g.file, "name the extension otherwise"
				if g.Name != name { // brought by an import with as
					at, in, fix = imports[name], f, "import it as another name"
				}
				for _, n := range on {
					v := variantHas(n, name, g.Kind == Getter, true)
					switch {
					case v == nil:
					case in == f && !c.told(f, at):
						c.errorf(at, "narrowed-twin", "%s has a member %s, which Kotlin reads over this extension wherever it knows the value is one, and Kogo only where its own test narrows it (spec.md 4): %s", v.Name, name, fix)
					case !c.own[g.file] && c.own[v.file] && !c.told(v.file, v.Decl):
						c.file = v.file
						c.errorf(v.Decl, "narrowed-twin", "%s has a member %s, which Kotlin calls over package %s's extension %s on any type wherever it knows the value is one, and Kogo only where its own test narrows it (spec.md 4): name the member otherwise", v.Name, name, g.Pkg, name)
						c.file = f
					}
				}
			}
		}
	}
}

// pairs refuses each of fs, the funs and the constructor a file sees by
// one name, that another covers. Two that meet by imp, the file's import
// of the name, are refused there, and any other at the narrower, or at
// the wider where the narrower is the prelude's or a constructor.
func (c *checker) pairs(fs []*Func, name string, imp *syntax.Import) {
	file := c.file
	defer func() { c.file = file }()
	from := c.imports[file][name]
	brought := func(f *Func) bool {
		return from != nil && (slices.Contains(from.funcs[name], f) || f.Kind == Constructor && (from.types[name] != nil || from.aliases[name] != nil))
	}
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
			case !c.own[n.file] || n.Kind == Constructor && c.own[w.file]:
				at, on = w.Decl, w.file
			}
			if c.told(on, at) {
				continue
			}
			c.file = on
			c.errorf(at, "narrowed-twin", "%s of package %s fits wherever %s of package %s does, in a call both take, so a call that fits both is ambiguous in Kogo (spec.md 5.2), and Kotlin calls the second where it knows the narrower type: %s", describe(w, nil), w.Pkg, describe(n, nil), n.Pkg, fix)
		}
	}
}

// told reports whether the line of at, in f, is refused already, by
// another file or for another reason.
func (c *checker) told(f *syntax.File, at syntax.Node) bool {
	return slices.ContainsFunc(c.errs, func(e *syntax.Error) bool { return e.File == f.Name && e.Line == at.At().Line })
}

// covers reports whether w fits wherever n does, in the calls of some
// form both take, and the two differ there: so many arguments by place,
// the rest by name, the last a trailing lambda or not. Two that
// overloads refuses are not told again.
func covers(w, n *Func) bool {
	if (w.Kind == Getter) != (n.Kind == Getter) || (w.Receiver == nil) != (n.Receiver == nil) {
		return false
	}
	ew, _ := shape(w, true)
	en, _ := shape(n, true)
	if w.file == n.file && ew == en && w.Kind != Constructor && n.Kind != Constructor {
		return false
	}
	for k := range min(len(w.Params), len(n.Params)) + 1 {
		for _, also := range append([]*Var{{}}, w.Params[k:]...) {
			for _, trailing := range []bool{false, true} {
				w1, n1 := *w, *n
				var ok bool
				if w1.Params, n1.Params, ok = meet(w.Params, n.Params, k, also.Name, trailing); !ok {
					continue
				}
				sw, okw := shape(&w1, false)
				sn, okn := shape(&n1, false)
				if okw && okn && sw != sn && takes(&w1, &n1) {
					return true
				}
			}
		}
	}
	return false
}

// meet gives the parameters of w and of n that one call fills, each
// beside the other's that the same argument fills: the first k by place,
// the last of each where a lambda trails, and by name each that either
// must have, and also. ok is false where the two take no such call.
func meet(w, n []*Var, k int, also string, trailing bool) (pw, pn []*Var, ok bool) {
	pw, pn, w, n = slices.Clone(w[:k]), slices.Clone(n[:k]), w[k:], n[k:]
	if trailing {
		if len(w) == 0 || len(n) == 0 {
			return nil, nil, false
		}
		i, j := len(w)-1, len(n)-1
		if _, fn := nonNull(n[j].Type).(*FuncType); !fn {
			return nil, nil, false
		}
		pw, pn, w, n = append(pw, w[i]), append(pn, n[j]), w[:i], n[:j]
	}
	for _, p := range slices.Concat(w, n) {
		if p.Decl.(*syntax.Param).Default != nil && p.Name != also {
			continue
		}
		named := func(q *Var) bool { return q.Name == p.Name }
		i, j := slices.IndexFunc(w, named), slices.IndexFunc(n, named)
		if i < 0 || j < 0 {
			return nil, nil, false
		}
		pw, pn = append(pw, w[i]), append(pn, n[j]) // twice where both must have it, which changes nothing
	}
	return pw, pn, true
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

// variants gives the types of t's variants, where t is a sealed
// interface: what its arguments make of each one's parameters.
func variants(t Type) []*Named {
	n, ok := t.(*Named)
	if !ok {
		return nil
	}
	var out []*Named
	for _, v := range n.Decl.Variants {
		b := binding{}
		for _, p := range v.Params {
			b[p] = nil
		}
		unify(lift(self(v), n.Decl), n, b, func(p *TypeParam, t Type) { b[p] = t })
		out = append(out, subst(self(v), b).(*Named))
	}
	return out
}

// variantHas gives the variant of n, a sealed interface, that has a
// member name, or nil: for a val any property, and for a fun a fun,
// Kotlin's copy and componentN among them, or a property that holds a
// function or null, or that could where filled says a type parameter may
// be one.
func variantHas(n *Named, name string, val, filled bool) *TypeDecl {
	j := componentN(name)
	for _, t := range variants(n) {
		v := t.Decl
		if slices.ContainsFunc(v.Props, func(p *Var) bool {
			held := nonNull(subst(p.Type, bind(v.Params, t.Args)))
			_, called := held.(*FuncType)
			_, open := held.(*TypeParam)
			return p.Name == name && (val || called || filled && open)
		}) || !val && (slices.ContainsFunc(v.Methods, func(m *Func) bool { return m.Name == name }) ||
			v.Kind == "data class" && (name == "copy" || j > 0 && j <= len(v.Props))) {
			return v
		}
	}
	return nil
}
