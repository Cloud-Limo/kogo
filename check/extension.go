package check

import (
	"strings"

	"github.com/Cloud-Limo/kogo/syntax"
)

// handles are the prelude's handles, each after its package under kogo.
var handles = []string{"Db", "Tx", "SerializableTx", "Raise", "http.Http", "io.Console", "log.Log", "time.Clock", "rpc.Request", "mail.Smtp", "table.Table", "table.Pile", "table.Cell"}

// handlePkg splits a name of handles into its package and its name.
func handlePkg(h string) (pkg, name string) {
	if i := strings.LastIndexByte(h, '.'); i >= 0 {
		return "kogo." + h[:i], h[i+1:]
	}
	return "kogo", h
}

// extensions holds an application's binding files to spec/13-bindings.md: each
// declares marked, pure external funs, and the types they take.
func (c *checker) extensions(ext []*syntax.File) {
	for _, f := range ext {
		c.file = f
		if name := f.Package.Name; name == "kogo" || strings.HasPrefix(name, "kogo.") || name == "kotlin" || strings.HasPrefix(name, "kotlin.") {
			c.errorf(f.Package, "kogo-package", "package %s is the prelude's or Kotlin's, and an extension's is not kogo, kotlin or under them: rename it", name)
		}
		for _, d := range f.Decls {
			fd, ok := d.(*syntax.FunDecl)
			if !ok || !fd.Mods.External {
				cd, ok := d.(*syntax.ClassDecl)
				if !ok || !(cd.Kind == "data class" || cd.Kind == "data object" || cd.Kind == "enum class" || cd.Kind == "sealed interface" || cd.Kind == "annotation class") {
					c.errorf(d, "extension-decl", "an application's binding file declares external funs, data classes and objects, enums, sealed interfaces and markers alone (spec/13-bindings.md): move this into the program")
					continue
				}
				for _, m := range cd.Body {
					if _, ok := m.(*syntax.FunDecl); ok {
						c.errorf(m, "extension-decl", "a type in an application's binding file has no funs, since their Go has no rule (spec/13-bindings.md 13.1): make it a top-level external fun")
					}
				}
				continue
			}
			fn := c.info.Funcs[fd]
			if fn == nil {
				continue
			}
			if fn.Action {
				c.errorf(fd, "extension-action", "an extension is pure, and %s cannot be an action fun (spec/13-bindings.md): remove action, and leave what changes something outside to the prelude", fd.Name)
			}
			if len(fn.markers) == 0 {
				c.errorf(fd, "extension-marker", "an extension carries a marker of the application's (spec/13-bindings.md): put @Name before it, Name declared @RequiresOptIn annotation class Name")
			}
			if len(fn.TypeParams) > 0 {
				c.errorf(fd, "extension-handle", "an extension takes values and no handle, and %s's type parameter could be handed one (spec/13-bindings.md): name the type it takes", fd.Name)
			}
			types := []Type{fn.Receiver, fn.Result}
			for _, p := range fn.Params {
				types = append(types, p.Type)
			}
			for _, t := range types {
				for _, h := range handles {
					pkg, name := handlePkg(h)
					if p := c.pkgs[pkg]; t != nil && p != nil && p.types[name] != nil && holdsFunc(t, p.types[name], map[*TypeDecl]bool{}) != "" {
						c.errorf(fd, "extension-handle", "an extension takes and gives values and no handle, and %s takes or gives a %s (spec/13-bindings.md): pass it, or have it give, what the %s answers instead", fd.Name, name, name)
					}
				}
			}
		}
	}
}
