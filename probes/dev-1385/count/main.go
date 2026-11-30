// Count, for DEV-1385's second claim, the calls in a Kogo program that
// are actions and the calls that Roc's rule would mark: any call that
// can reach the outside. Kogo has no globals (spec.md 7), so a fun
// reaches the outside only through a handle it is passed, or through
// newId and randomString. A call is counted for Roc when its receiver
// or an argument's parameter holds a handle at any depth, which is an
// upper bound: a fun may take a handle and not use it.
//
//	DATABASE_URL=... go run ./probes/dev-1385/count <dir>
package main

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Cloud-Limo/kogo/check"
	"github.com/Cloud-Limo/kogo/prelude"
	"github.com/Cloud-Limo/kogo/sqlpass"
	"github.com/Cloud-Limo/kogo/syntax"
)

var handles = []string{"Tx", "SerializableTx", "Db", "Clock", "Http", "Console"}

func holds(t check.Type, seen []string) bool {
	switch t := t.(type) {
	case *check.Nullable:
		return holds(t.Elem, seen)
	case *check.FuncType:
		return slices.ContainsFunc(t.Params, func(p check.Type) bool { return p != nil && holds(p, seen) }) || t.Result != nil && holds(t.Result, seen)
	case *check.Named:
		if slices.Contains(handles, t.Decl.Name) {
			return true
		}
		if slices.Contains(seen, t.String()) {
			return false
		}
		seen = append(seen, t.String())
		for _, a := range t.Args {
			if holds(a, seen) {
				return true
			}
		}
		for _, p := range t.Decl.Props {
			if holds(p.Type, seen) {
				return true
			}
		}
	}
	return false
}

func main() {
	pre, err := prelude.Files()
	if err != nil {
		panic(err)
	}
	var files []*syntax.File
	filepath.WalkDir(os.Args[1]+"/", func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(file, ".kg") {
			return err
		}
		src, _ := os.ReadFile(file)
		tree, err := syntax.Parse(file, src)
		if err != nil {
			panic(err)
		}
		files = append(files, tree)
		return nil
	})
	ctx := context.Background()
	db, err := sqlpass.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		panic(err)
	}
	defer db.Close(ctx)
	info, faults := check.Check(pre, files, check.Signer(ctx, db))
	if len(faults) > 0 {
		panic(faults[0])
	}
	all, acts, reach := 0, 0, 0
	by := map[string]int{}
	for _, call := range info.Calls {
		f := call.Func
		if f == nil || f.Kind != check.Fun && f.Kind != check.Getter && f.Kind != check.Method {
			continue // a constructor, a copy, a toString: a value is made
		}
		all++
		if f.Action {
			acts++
			by["action "+f.Name]++
		}
		outside := f.Name == "newId" || f.Name == "randomString" || f.Receiver != nil && holds(f.Receiver, nil) ||
			slices.ContainsFunc(f.Params, func(p *check.Var) bool { return p.Type != nil && holds(p.Type, nil) })
		if outside {
			reach++
			if f.External {
				by["binding "+f.Name]++
			}
		}
	}
	fmt.Printf("calls of a fun: %d\nof an action: %d\nthat reach the outside, as Roc would mark: %d\nsql literals, each one statement on a Tx: %d\n", all, acts, reach, len(info.SQL))
	var names []string
	for n := range by {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Printf("  %-28s %d\n", n, by[n])
	}
}
