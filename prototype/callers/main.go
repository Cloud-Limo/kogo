// Command callers counts, over a Kogo program, the lines DEV-1424's
// other ways change: a call passed along to every line that logs or
// calls out ("value"), and a handle that takes the call where it is
// read from the environment ("handle").
//
//	callers <ext> <dir>
package main

import (
	"context"
	"fmt"
	"io/fs"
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

func parse(dir string) (files []*syntax.File) {
	must(0, filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(p, ".kg") {
			files = append(files, must(syntax.Parse(p, must(os.ReadFile(p)))))
		}
		return err
	}))
	return files
}

type site struct {
	file string
	line int
}

func main() {
	ctx := context.Background()
	db := must(sqlpass.Connect(ctx, os.Getenv("DATABASE_URL")))
	files := parse(os.Args[2])
	info, faults := check.CheckWith(must(prelude.Files()), parse(os.Args[1]), files, check.Signer(ctx, db))
	if len(faults) > 0 {
		panic(fmt.Sprint(len(faults), faults[0]))
	}
	handles := []string{"Http", "Log", "Smtp"}
	isHandle := func(t check.Type) bool {
		n, ok := t.(*check.Named)
		return ok && slices.Contains(handles, n.Decl.Name)
	}
	type fact struct {
		callee *check.Func // nil for a handle read from the environment
		at     site
	}
	body := map[*check.Func][]fact{} // of each fun, and of nil for a test's
	file := map[*check.Func]string{}
	uses := []fact{}  // calls of a handle's own funs
	reads := []fact{} // handles read from a data class
	see := func(f *check.Func, name string, tree any) {
		syntax.Walk(tree, func(n syntax.Node) {
			line := n.At().Line
			at := site{name, line}
			if c := info.Calls[n]; c != nil && c.Func != nil {
				body[f] = append(body[f], fact{c.Func, at})
				if c.Func.External && c.Func.Receiver != nil && isHandle(c.Func.Receiver) && c.Func.Name != "withHeader" {
					uses = append(uses, fact{f, at})
				}
			}
			if v, ok := info.Uses[n].(*check.Var); ok && v.Kind == check.Property && isHandle(v.Type) {
				reads = append(reads, fact{f, at})
			}
		})
	}
	for _, f := range files {
		for _, d := range f.Decls {
			if fun := info.Funcs[d]; fun != nil {
				file[fun] = f.Name
				see(fun, f.Name, d)
			}
		}
		for _, t := range f.Tests {
			see(nil, f.Name, t)
		}
	}
	roots := map[*check.Func]string{}
	for _, a := range info.APIs {
		for _, op := range a.Ops {
			roots[op.Func] = "operation"
			if op.Gate != nil {
				roots[op.Func] = "gated work"
				roots[op.Gate] = "gate"
			}
		}
	}
	for _, q := range info.Queues {
		for _, f := range q.Funcs {
			roots[f] = "queue step"
		}
	}
	for _, c := range info.Commands {
		for _, d := range c.Commands {
			roots[d.Func] = "command"
		}
	}
	for way, start := range map[string][]fact{"value": uses, "handle": reads} {
		in := map[*check.Func]bool{}
		lines := map[site]bool{}
		for _, u := range start {
			if u.callee == nil && way == "handle" {
				continue // a test may hand on the handle as it is
			}
			lines[u.at] = true
			if u.callee != nil {
				in[u.callee] = true
			}
		}
		for grew := true; grew; {
			grew = false
			for f, facts := range body {
				for _, x := range facts {
					if in[x.callee] {
						lines[x.at] = true
						if f != nil && !in[f] {
							in[f], grew = true, true
						}
					}
				}
			}
		}
		given := map[string]bool{} // what the gates of the work among them answer
		for _, a := range info.APIs {
			for _, op := range a.Ops {
				if op.Gate != nil && in[op.Func] {
					given[op.Given.String()] = true
				}
			}
		}
		by := map[string]int{}
		funs := 0
		for f := range in {
			if test := strings.HasSuffix(file[f], "_test.kg"); !test {
				funs++
				if r := roots[f]; r != "" {
					by[r]++
				} else {
					by["other"]++
				}
			}
			line := f.Decl.At().Line
			lines[site{file[f], line}] = true
		}
		code, tests := 0, 0
		names := map[string]bool{}
		for l := range lines {
			if strings.HasSuffix(l.file, "_test.kg") {
				tests++
			} else {
				code++
				names[l.file] = true
			}
		}
		fmt.Printf("%s: starts at %d places; %d funs take the call %v; lines changed %d code in %d files, %d tests; gates answer %d types\n", way, len(start), funs, by, code, len(names), tests, len(given))
	}
}
