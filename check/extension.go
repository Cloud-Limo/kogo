package check

import (
	"strings"

	"github.com/Cloud-Limo/kogo/syntax"
)

// extensions holds an application's binding files to spec.md 13: each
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
				if cd, ok := d.(*syntax.ClassDecl); !ok || !(cd.Kind == "data class" || cd.Kind == "data object" || cd.Kind == "enum class" || cd.Kind == "sealed interface" || cd.Kind == "annotation class") {
					c.errorf(d, "extension-decl", "an application's binding file declares external funs, data classes and objects, enums, sealed interfaces and markers alone (spec.md 13): move this into the program")
				}
				continue
			}
			fn := c.info.Funcs[fd]
			if fn == nil {
				continue
			}
			if fn.Action {
				c.errorf(fd, "extension-action", "an extension is pure, and %s cannot be an action fun (spec.md 13): remove action, and leave what changes something outside to the prelude", fd.Name)
			}
			if len(fn.markers) == 0 {
				c.errorf(fd, "extension-marker", "an extension carries a marker of the application's (spec.md 13): put @Name before it, Name declared @RequiresOptIn annotation class Name")
			}
			types := []Type{fn.Receiver}
			for _, p := range fn.Params {
				types = append(types, p.Type)
			}
			for _, t := range types {
				for _, h := range [][2]string{{"kogo", "Db"}, {"kogo", "Tx"}, {"kogo", "SerializableTx"}, {"kogo", "Raise"},
					{"kogo.http", "Http"}, {"kogo.io", "Console"}, {"kogo.time", "Clock"}, {"kogo.rpc", "Request"}, {"kogo.test", "Test"}} {
					if p := c.pkgs[h[0]]; t != nil && p != nil && p.types[h[1]] != nil && holdsFunc(t, p.types[h[1]], map[*TypeDecl]bool{}) != "" {
						c.errorf(fd, "extension-handle", "an extension takes values and no handle, and %s takes a %s (spec.md 13): pass it what the %s answers instead", fd.Name, h[1], h[1])
					}
				}
			}
		}
	}
}
