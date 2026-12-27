// Command count checks the program under a directory as kogo check
// does and prints each var in it with every use of it a lambda or a
// local fun makes, and each top-level val whose type holds a function
// (DEV-2252). Usage: count <dir> <ext>, with DATABASE_URL set.
package main

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Cloud-Limo/kogo/check"
	"github.com/Cloud-Limo/kogo/prelude"
	"github.com/Cloud-Limo/kogo/sqlpass"
	"github.com/Cloud-Limo/kogo/syntax"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func parse(dir, skip string) (files []*syntax.File) {
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && p == skip {
			return filepath.SkipDir
		}
		if err == nil && strings.HasSuffix(p, ".kg") {
			files = append(files, must(syntax.Parse(p, must(os.ReadFile(p)))))
		}
		return err
	})
	return files
}

type found struct {
	at       string
	reads    int      // by the block that declares it, loops and branches included
	assigns  int      // the same
	closures []string // each use from a lambda or a local fun inside
	kind     string
}

func main() {
	ctx := context.Background()
	dir, ext := os.Args[1], os.Args[2]
	files := parse(dir, ext)
	info, faults := check.CheckWith(must(prelude.Files()), parse(ext, ""), files, check.Signer(ctx, must(sqlpass.Connect(ctx, os.Getenv("DATABASE_URL")))))
	for _, f := range faults {
		fmt.Println("FAULT", f)
	}
	vars := map[*check.Var]*found{}
	home := map[*check.Var]syntax.Node{} // the innermost closure round the declaration
	outer := map[syntax.Node]syntax.Node{}
	tops, funs, lambdas := 0, 0, 0
	for _, f := range files {
		syntax.Walk(f, func(n syntax.Node) { // parents first, so a nested closure's outer is set last
			var body syntax.Node
			switch n := n.(type) {
			case *syntax.Lambda:
				body = n
				lambdas++
			case *syntax.FunDecl:
				body = n
			default:
				return
			}
			syntax.Walk(body, func(m syntax.Node) {
				if m != body {
					outer[m] = body
				}
			})
		})
		for _, d := range f.Decls {
			if v, ok := d.(*syntax.ValDecl); ok && v.Receiver == nil {
				tops++
				if t := info.Vars[v][0].Type; holdsFun(t, map[*check.TypeDecl]bool{}) {
					funs++
					fmt.Printf("top-level val with a function: %s:%d %s %s\n", f.Name, v.Line, v.Name, t)
				}
			}
		}
		syntax.Walk(f, func(n syntax.Node) {
			if d, ok := n.(*syntax.ValDecl); ok && d.Var {
				for _, v := range info.Vars[d] {
					vars[v], home[v] = &found{at: fmt.Sprintf("%s:%d %s %s", f.Name, d.Line, v.Name, v.Type), kind: "1 no closure"}, outer[d]
				}
			}
		})
	}
	for _, f := range files {
		assigned := map[syntax.Expr]string{}
		syntax.Walk(f, func(n syntax.Node) {
			if a, ok := n.(*syntax.Assign); ok {
				assigned[a.Target] = a.Op
			}
		})
		syntax.Walk(f, func(n syntax.Node) {
			id, ok := n.(*syntax.Ident)
			if !ok {
				return
			}
			v, _ := info.Uses[id].(*check.Var)
			g := vars[v]
			if g == nil {
				return
			}
			op, isAssign := assigned[id]
			if outer[id] == home[v] {
				if isAssign {
					g.assigns++
				} else {
					g.reads++
				}
				return
			}
			who, verb := "lambda", "reads"
			for c := outer[id]; c != home[v]; c = outer[c] {
				if _, ok := c.(*syntax.FunDecl); ok {
					who = "local fun"
				}
			}
			if isAssign {
				verb = "assigns " + op
			}
			g.closures = append(g.closures, fmt.Sprintf("%s %s at %d", who, verb, id.Line))
			switch {
			case isAssign:
				g.kind = "3 a " + who + " assigns"
			case g.kind[0] == '1':
				g.kind = "2 a " + who + " reads"
			}
		})
	}
	kinds := map[string][]string{}
	for _, g := range vars {
		kinds[g.kind] = append(kinds[g.kind], fmt.Sprintf("  %s, itself reads %d assigns %d %s", g.at, g.reads, g.assigns, strings.Join(g.closures, "; ")))
	}
	for _, k := range slices.Sorted(maps.Keys(kinds)) {
		slices.Sort(kinds[k])
		fmt.Printf("%s: %d\n%s\n", k, len(kinds[k]), strings.Join(kinds[k], "\n"))
	}
	fmt.Println(len(files), "files,", len(vars), "vars,", tops, "top-level vals,", funs, "of them hold a function,", lambdas, "lambdas")
}

func holdsFun(t check.Type, seen map[*check.TypeDecl]bool) bool {
	switch t := t.(type) {
	case *check.Nullable:
		return holdsFun(t.Elem, seen)
	case *check.FuncType:
		return true
	case *check.Named:
		if slices.ContainsFunc(t.Args, func(a check.Type) bool { return holdsFun(a, seen) }) {
			return true
		}
		if seen[t.Decl] {
			return false
		}
		seen[t.Decl] = true
		return slices.ContainsFunc(t.Decl.Props, func(v *check.Var) bool { return holdsFun(v.Type, seen) })
	}
	return false
}
