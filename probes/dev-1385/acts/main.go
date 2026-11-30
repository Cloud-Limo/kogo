// A sketch for DEV-1385 of the smallest useful "no mark" tool: for
// each fun that acts or opens a transaction, the lines where it does,
// in the order they are written; and DEV-1385's ordering rule, which
// fires where a db.tx is written after an action in one fun. It
// prints no file and no line number, so that the output can be
// checked in and an edit elsewhere is no diff; -lines prints both.
//
//	DATABASE_URL=... go run ./probes/dev-1385/acts [-lines] <dir>
package main

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Cloud-Limo/kogo/check"
	"github.com/Cloud-Limo/kogo/prelude"
	"github.com/Cloud-Limo/kogo/sqlpass"
	"github.com/Cloud-Limo/kogo/syntax"
)

func main() {
	lines := len(os.Args) > 2 && os.Args[1] == "-lines"
	dir := os.Args[len(os.Args)-1]
	pre, err := prelude.Files()
	if err != nil {
		panic(err)
	}
	var files []*syntax.File
	filepath.WalkDir(dir+"/", func(file string, d fs.DirEntry, err error) error {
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
	acting := map[string]bool{} // file and fun: it calls an action
	for _, o := range info.Outside {
		acting[o.File+" "+o.Fun] = acting[o.File+" "+o.Fun] || o.Kind == "acts"
	}
	funs, sites, fired := 0, 0, 0
	last, acted := "", false
	for _, o := range info.Outside {
		key := o.File + " " + o.Fun
		if !acting[key] {
			continue
		}
		if key != last {
			if fmt.Print(o.Fun); lines {
				fmt.Print("  ", o.File)
			}
			fmt.Println()
			last, acted = key, false
			funs++
		}
		note := ""
		if o.Kind == "acts" {
			acted = true
			sites++
		} else if acted {
			note = "   <- a transaction after an action"
			fired++
		}
		if fmt.Print("    "); lines {
			fmt.Printf("%4d  ", o.Line)
		}
		fmt.Println(strings.TrimRight(fmt.Sprintf("%-5s %s%s", o.Kind, strings.TrimPrefix(o.Name, "tx"), note), " "))
	}
	fmt.Printf("%d funs that act, %d calls of an action, %d transactions written after one\n", funs, sites, fired)
}
