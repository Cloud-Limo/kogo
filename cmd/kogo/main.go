// Command kogo checks Kogo programs and writes their Go and the
// TypeScript of their operations.
//
//	kogo check <dir>        check the .kg files under dir as one program
//	kogo emit <dir> <out>   check them and, when they pass, write their Go under out
//	kogo ts <dir> <out>     check them and, when they pass, write out/<name>.ts for each api list
//	kogo table <dir> <file> check them and, when they pass, write the table a reviewer reads into file
//	kogo test <dir> <out> <main> [<file>...]
//	                        check them and, when they pass, write their Go under out with
//	                        their tests and run the Go main package in the directory main:
//	                        every test file, or those named alone
//	kogo migrate <dir>      apply the migrations in dir to the database (package migrate)
//	kogo schema <app> <file>
//	                        write into file the package <app>.schema of the database's
//	                        tables, enums and domains (package schema)
//
// Each command takes -ext <ext> after its name: the .kg files under
// ext are the application's own binding files (spec/13-bindings.md), and the Go
// behind each is the Go package in its own directory, so that
// directory lies in a Go module. A program's walk passes over ext.
//
// A program that imports a kogox. package (spec.md 12) is checked
// with kogox's binding files, which kogo finds with go list -m from
// the Go module it runs in. That module requires
// github.com/Cloud-Limo/kogo/x at the commit it requires Kogo at, and
// kogo refuses each such import otherwise (kogox-module,
// kogox-version). Any other program runs no go command.
//
// A file named _test.kg is a test file (spec/16-tests.md): check and test
// read it, and emit and ts leave it out of the program, as Go leaves
// out a _test.go, and so does table. test builds and runs <main>, the application's own
// Go, which makes the environment and the pool and hands them to
// test.Run of github.com/Cloud-Limo/kogo/prelude/kogo/test.
// That program's output is test's, one JSON object a line for each
// test that failed, or when none did one plain line of how many ran,
// and so is its exit status, which it makes 1 when a
// test failed; a main that does not build is 2. Test files named after
// <main> run alone, and the last line then says the run was partial,
// whatever failed; a name that is no test file's is 2. Give test an <out> of
// its own: the Go it writes there holds the tests.
//
// It prints one JSON object a line for each error (file, line, column,
// code, message) and exits 0 when there are none, 1 when there are
// some, 2 when it could not run. A file that does not parse stops the
// check: the files that parse are only parsed. A program that holds a
// sql literal is checked against the database $DATABASE_URL names, or
// the PG* variables when that is unset; one that holds none, against
// none.
//
// emit writes one Go package for each Kogo package, a.b's at
// <out>/internal/a/b/kogo.go, and <out>/kogo.go, the one package Go
// outside <out> may import (spec/13-bindings.md 13.2). The Go imports
// github.com/Cloud-Limo/kogo/rt and
// github.com/Cloud-Limo/kogo/prelude/..., and its own packages by the
// import path of <out>, which is read from the go.mod above it: so
// <out> lies in a Go module that requires this one. emit refuses,
// writing nothing, when <out> holds a kogo.go that it wrote, by its
// header, for a package the program no longer has; it leaves every
// other file there alone.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Cloud-Limo/kogo/check"
	"github.com/Cloud-Limo/kogo/emit"
	"github.com/Cloud-Limo/kogo/migrate"
	"github.com/Cloud-Limo/kogo/prelude"
	"github.com/Cloud-Limo/kogo/schema"
	"github.com/Cloud-Limo/kogo/sqlpass"
	"github.com/Cloud-Limo/kogo/syntax"
	"github.com/Cloud-Limo/kogo/table"
	"github.com/Cloud-Limo/kogo/ts"
	"github.com/jackc/pgx/v5"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	// JSON as it reads: List<Uuid>, not List<Uuid>.
	out, fatal := json.NewEncoder(stdout), json.NewEncoder(stderr)
	out.SetEscapeHTML(false)
	fatal.SetEscapeHTML(false)
	extDir := ""
	if len(args) > 2 && args[1] == "-ext" {
		extDir, args = args[2], append([]string{args[0]}, args[3:]...)
	}
	if len(args) == 2 && args[0] == "migrate" {
		return migrateDir(args[1], out, fatal)
	}
	if len(args) == 3 && args[0] == "schema" {
		return writeSchema(args[1], args[2], fatal)
	}
	if !(len(args) == 2 && args[0] == "check" || len(args) == 3 && (args[0] == "emit" || args[0] == "ts" || args[0] == "table") || len(args) >= 4 && args[0] == "test") {
		fatal.Encode(syntax.Error{Code: "usage", Message: "usage: kogo check <dir>, kogo emit <dir> <out>, kogo ts <dir> <out>, kogo table <dir> <file>, or kogo test <dir> <out> <main> [<file>...], each with -ext <ext> after its name for an application's binding files, or kogo migrate <dir>, or kogo schema <app> <file>"})
		return 2
	}
	pre, err := prelude.Files()
	if err != nil {
		fatal.Encode(syntax.Error{Code: "prelude", Message: err.Error()})
		return 2
	}
	var exts []emit.Extension
	extFiles, failed, err := parse(extDir, "", out, func(string) bool { return true })
	if err != nil {
		fatal.Encode(syntax.Error{Code: "read", Message: err.Error()})
		return 2
	}
	for _, f := range extFiles {
		path, err := importPath(filepath.Dir(f.Name))
		if err != nil {
			fatal.Encode(syntax.Error{File: f.Name, Code: "no-module", Message: err.Error()})
			return 2
		}
		exts = append(exts, emit.Extension{File: f, Path: path})
	}
	files, failedProgram, err := parse(args[1], extDir, out, func(file string) bool {
		return !strings.HasSuffix(file, "_test.kg") || args[0] != "emit" && args[0] != "ts" && args[0] != "table" // a test file is no part of the program
	})
	failed = failed || failedProgram
	if err != nil {
		fatal.Encode(syntax.Error{Code: "read", Message: err.Error()})
		return 2
	}
	if failed {
		// Checked without a file's declarations, the others would show
		// false errors: each name it declares would be unknown.
		return 1
	}
	if len(files) == 0 { // a mistyped <dir> would pass
		fatal.Encode(syntax.Error{Code: "no-source", Message: fmt.Sprintf("no .kg file lies under %s: give the directory that holds the program", args[1])})
		return 2
	}
	var only []string // the test files named, as kogo names them; none for a full run
	for _, name := range args[min(len(args), 4):] {
		found := false
		for _, f := range files {
			if len(f.Tests) > 0 && strings.HasSuffix("/"+filepath.ToSlash(f.Name), "/"+filepath.ToSlash(name)) {
				found, only = true, append(only, f.Name)
			}
		}
		if !found { // a mistyped name would pass
			fatal.Encode(syntax.Error{Code: "no-test-file", Message: fmt.Sprintf("no file under %s that holds a test is named %q: give a test file's path, that directory included, or the end of it from a whole name on, as rebook_test.kg", args[1], name)})
			return 2
		}
	}
	lib, xexts, failed, err := kogox(append(slices.Clip(extFiles), files...), out)
	if err != nil {
		fatal.Encode(syntax.Error{Code: "read", Message: err.Error()})
		return 2
	}
	if failed { // the checker would add only unknown names
		return 1
	}
	exts = append(exts, xexts...)
	var sigs check.Signatures
	var lost error // a failure to ask the database, which stops the check
	// An effect's table is checked against the database too, though its
	// file may hold no literal.
	if slices.ContainsFunc(files, func(f *syntax.File) bool { return f.SQL != nil || f.Queues != nil }) {
		ctx := context.Background()
		db, err := sqlpass.Connect(ctx, os.Getenv("DATABASE_URL"))
		if err != nil {
			fatal.Encode(syntax.Error{Code: "sql-connect", Message: fmt.Sprintf("cannot use the development database, which DATABASE_URL or the PG* variables must name: %v", err)})
			return 2
		}
		defer db.Close(ctx)
		ask := check.Signer(ctx, db)
		sigs = func(lit *syntax.SQL) (*sqlpass.Statement, error) {
			st, err := ask(lit)
			var fault *sqlpass.Error
			if err != nil && !errors.As(err, &fault) && lost == nil {
				lost = err
			}
			return st, err
		}
	}
	info, faults := check.CheckWith(append(slices.Clip(pre), lib...), extFiles, files, sigs)
	if lost != nil {
		fatal.Encode(syntax.Error{Code: "sql-check", Message: lost.Error()})
		return 2
	}
	var written map[string][]byte
	// Two names that are one in Go are found where the Go names are
	// made, so every other command has the emitter look, and keeps none
	// of what it writes: a refusal of what is not emitted yet stays
	// kogo emit's, a debt and no rule.
	if len(faults) == 0 && args[0] != "emit" && args[0] != "test" {
		_, refused := emit.Emit(info, pre, files, "check", args[1], exts...)
		for _, f := range refused {
			if f.Code == "go-name" {
				faults = append(faults, f)
			}
		}
	}
	if len(faults) == 0 && (args[0] == "emit" || args[0] == "test") {
		root, err := importPath(args[2])
		if err != nil {
			fatal.Encode(syntax.Error{Code: "no-module", Message: err.Error()})
			return 2
		}
		written, faults = emit.Emit(info, pre, files, root, args[2], exts...)
		if len(faults) == 0 {
			stale, err := staleFile(args[2], written)
			if err != nil {
				fatal.Encode(syntax.Error{Code: "read", Message: err.Error()})
				return 2
			}
			if stale != "" {
				fatal.Encode(syntax.Error{File: stale, Code: "stale-output", Message: fmt.Sprintf("%s was written by kogo emit for a package this program no longer has, and the Go under %s would build it beside the new: remove it, or emit into another directory", stale, args[2])})
				return 2
			}
		}
	}
	if len(faults) == 0 && args[0] == "ts" {
		written = ts.Files(info)
		stale, err := staleTS(args[2], written)
		if err != nil {
			fatal.Encode(syntax.Error{Code: "read", Message: err.Error()})
			return 2
		}
		if stale != "" {
			fatal.Encode(syntax.Error{File: stale, Code: "stale-output", Message: fmt.Sprintf("%s was written by kogo ts for an api list this program no longer has, and a page that imports it would still compile: remove it, or write into another directory", stale)})
			return 2
		}
	}
	for _, f := range faults {
		out.Encode(f)
	}
	if len(faults) > 0 {
		return 1
	}
	if args[0] == "table" {
		if err := os.WriteFile(args[2], table.Print(info), 0o644); err != nil {
			fatal.Encode(syntax.Error{Code: "write", Message: err.Error()})
			return 2
		}
		return 0
	}
	for name, text := range written {
		file := filepath.Join(args[2], filepath.FromSlash(name))
		err := os.MkdirAll(filepath.Dir(file), 0o755)
		if err == nil {
			err = os.WriteFile(file, text, 0o644)
		}
		if err != nil {
			fatal.Encode(syntax.Error{Code: "write", Message: err.Error()})
			return 2
		}
	}
	if args[0] == "test" {
		// Built apart from the run, so that Go's own words are not the
		// tests' output, and a main that does not build is not a test
		// that failed.
		dir, err := os.MkdirTemp("", "kogo-test")
		if err != nil {
			fatal.Encode(syntax.Error{Code: "write", Message: err.Error()})
			return 2
		}
		defer os.RemoveAll(dir)
		build := exec.Command("go", "build", "-o", filepath.Join(dir, "tests"), ".")
		build.Dir = args[3]
		if said, err := build.CombinedOutput(); err != nil {
			fatal.Encode(syntax.Error{Code: "go-build", Message: fmt.Sprintf("go build in %s, the test main, failed: %v\n%s", args[3], err, said)})
			return 2
		}
		tests := exec.Command(filepath.Join(dir, "tests"))
		tests.Dir, tests.Stdout, tests.Stderr = args[3], stdout, stderr
		var lists []string // each test file the runner must find linked: file, package, line, column
		for _, f := range files {
			if len(f.Tests) > 0 && f.Env != nil {
				lists = append(lists, fmt.Sprintf("%s\t%s\t%d\t%d", f.Name, f.Package.Name, f.Env.Line, f.Env.Column))
			}
		}
		var rows []string // each row of each api list: file, line, column, list.row
		for _, f := range files {
			for _, d := range f.APIs {
				for _, r := range d.Rows {
					rows = append(rows, fmt.Sprintf("%s\t%d\t%d\t%s.%s.%s", f.Name, r.Op.Line, r.Op.Column, info.APIs[d].Pkg, d.Name, r.Op.Name))
				}
			}
		}
		// KOGO_TEST_ONLY is set even when empty, so that one in the
		// caller's environment never makes a full run partial.
		tests.Env = append(os.Environ(), "KOGO_TEST_FILES="+strings.Join(lists, "\n"), "KOGO_TEST_ROWS="+strings.Join(rows, "\n"), "KOGO_TEST_ONLY="+strings.Join(only, "\n"))
		var exit *exec.ExitError
		if err := tests.Run(); errors.As(err, &exit) {
			return exit.ExitCode()
		} else if err != nil {
			fatal.Encode(syntax.Error{Code: "run", Message: fmt.Sprintf("the test main in %s did not run: %v", args[3], err)})
			return 2
		}
	}
	return 0
}

// emitted is how a Go file kogo emit wrote begins.
const emitted = "// Code generated by kogo emit"

// staleFile gives the first file under out, in lexical order, that
// kogo emit wrote and this emit would not: a kogo.go beginning with
// its header, for a package the program no longer has. Every other
// file is the user's, and so is anything that cannot be read. It
// gives "" when there is none, and names the file under out as given.
func staleFile(out string, written map[string][]byte) (string, error) {
	root, err := filepath.EvalSymlinks(out) // WalkDir does not follow a linked root
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil // nothing written there yet
	}
	if err != nil {
		return "", err
	}
	stale := ""
	err = filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			if file == root {
				return err
			}
			return nil // the user's, and unreadable: pass over it
		}
		if d.IsDir() || d.Name() != "kogo.go" {
			return nil
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		if _, ok := written[filepath.ToSlash(rel)]; ok {
			return nil
		}
		if !begins(file, emitted) {
			return nil
		}
		stale = filepath.Join(out, rel)
		return fs.SkipAll
	})
	return stale, err
}

// staleTS gives the first file in out, in lexical order, that kogo ts
// wrote and this run would not: a .ts directly in out, or a link
// there, that begins with its header, for a list the program no longer
// has. Every other file is the frontend's, and so is anything that
// cannot be read. It gives "" when there is none.
func staleTS(out string, written map[string][]byte) (string, error) {
	entries, err := os.ReadDir(out)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil // nothing written there yet
	}
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		file := filepath.Join(out, e.Name())
		if _, ok := written[e.Name()]; !ok && strings.HasSuffix(e.Name(), ".ts") && begins(file, ts.Header) {
			return file, nil
		}
	}
	return "", nil
}

// begins says whether file begins with head: one that is shorter,
// or cannot be read, is not shown to be kogo's.
func begins(file, head string) bool {
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, len(head))
	_, err = io.ReadFull(f, b)
	return err == nil && string(b) == head
}

// The modules of Kogo's core and of kogox, its library outside the
// core (spec.md 12).
const (
	kogoModule  = "github.com/Cloud-Limo/kogo"
	kogoxModule = "github.com/Cloud-Limo/kogo/x"
)

// A listed module, as go list -m -json gives it.
type listed struct {
	Path, Version, Dir string
	Replace            *struct{ Version, Dir string }
	Error              *struct{ Err string }
}

// kogox gives the binding files of kogox when one of files imports a
// kogox. package, and as extensions, which the emitter takes them for.
// It finds them from the Go module kogo runs in, which must require
// kogox at the commit it requires Kogo at, and downloads kogox when the
// module cache lacks it. Otherwise it writes to out one refusal an
// import, and fails. A program that imports no kogox. package runs no
// go command.
func kogox(files []*syntax.File, out *json.Encoder) (lib []*syntax.File, exts []emit.Extension, failed bool, err error) {
	var imports []syntax.Error
	for _, f := range files {
		for _, i := range f.Imports {
			if strings.HasPrefix(i.Name, "kogox.") {
				imports = append(imports, syntax.Error{File: f.Name, Line: i.Line, Column: i.Column, Message: i.Name[:strings.LastIndexByte(i.Name, '.')]})
			}
		}
	}
	refuse := func(code, why string) ([]*syntax.File, []emit.Extension, bool, error) {
		for _, e := range imports {
			e.Code, e.Message = code, "package "+e.Message+" is kogox's, which "+why
			if !strings.HasPrefix(why, "this application's") {
				e.Message = why
			}
			out.Encode(e)
		}
		return nil, nil, true, nil
	}
	if len(imports) == 0 {
		return nil, nil, false, nil
	}
	gomod, err := goSays("env", "GOMOD")
	if err != nil {
		return refuse("kogox-module", "go env GOMOD failed: "+err.Error())
	}
	mod := strings.TrimSpace(string(gomod))
	if mod == "" || mod == os.DevNull {
		return refuse("kogox-module", "kogo runs in no Go module: run it as go tool kogo from the module that requires "+kogoModule)
	}
	if wd, err := os.Getwd(); err == nil { // as the author would find it
		if rel, err := filepath.Rel(wd, mod); err == nil {
			mod = rel
		}
	}
	said, err := goSays("list", "-m", "-e", "-json", kogoModule, kogoxModule)
	if err != nil {
		return refuse("kogox-module", fmt.Sprintf("go list -m %s %s failed in %s: %v", kogoModule, kogoxModule, filepath.Dir(mod), err))
	}
	var core, x listed
	version := func(m listed) string {
		if m.Replace != nil {
			return m.Replace.Version // "" for a directory
		}
		return m.Version
	}
	// Without go.sum's lines go list leaves out what go.mod does not
	// list, so a module it gives no object for is not required.
	notRequired := &struct{ Err string }{"not required"}
	core.Error, x.Error = notRequired, notRequired
	for dec := json.NewDecoder(bytes.NewReader(said)); dec.More(); {
		var m listed
		if err := dec.Decode(&m); err != nil {
			return nil, nil, false, err
		}
		switch m.Path {
		case kogoModule:
			core = m
		case kogoxModule:
			x = m
		}
	}
	commit := version(core)
	if len(commit) > 12 {
		commit = commit[len(commit)-12:]
	}
	if core.Error != nil {
		return refuse("kogox-module", fmt.Sprintf("this application's go.mod (%s) does not require %s: run kogo as go tool kogo from the module that requires %s", mod, kogoModule, kogoModule))
	}
	if missing := fmt.Sprintf("this application's go.mod (%s) does not require: ", mod); x.Error != nil && version(core) == "" {
		return refuse("kogox-module", missing+fmt.Sprintf("require it there, and replace it by %s, the directory x of %s's", filepath.Join(core.Dir, "x"), kogoModule))
	} else if x.Error != nil {
		return refuse("kogox-module", missing+fmt.Sprintf("run go get %s@%s there, the commit it pins %s at", kogoxModule, commit, kogoModule))
	}
	kv, xv := version(core), version(x)
	switch {
	case kv == "" || xv == "": // a replace by a directory
		if kv != "" || xv != "" || !sameDir(x.Dir, filepath.Join(core.Dir, "x")) {
			return refuse("kogox-version", fmt.Sprintf("this application's go.mod (%s) replaces %s and %s apart: kogox is read by the kogo of its own commit, so replace both, %s by the directory x of %s's", mod, kogoModule, kogoxModule, kogoxModule, kogoModule))
		}
	case kv != xv && (len(kv) < 12 || len(xv) < 12 || kv[len(kv)-12:] != xv[len(xv)-12:]):
		return refuse("kogox-version", fmt.Sprintf("this application's go.mod (%s) requires %s at %s and %s at %s: kogox is read by the kogo of its own commit, so run go get %s@%s there", mod, kogoxModule, xv[max(0, len(xv)-12):], kogoModule, commit, kogoxModule, commit))
	}
	if x.Dir == "" { // not in the module cache yet
		said, err := goSays("mod", "download", "-json", kogoxModule)
		var got struct{ Dir, Error string } // Error is a string here
		if json.Unmarshal(said, &got) != nil || got.Dir == "" {
			why := fmt.Sprint(err)
			if got.Error != "" {
				why = got.Error
			}
			return refuse("kogox-module", "this application's go.mod requires, but go mod download "+kogoxModule+" failed: "+why)
		}
		x.Dir = got.Dir
	}
	lib, failed, err = parse(x.Dir, "", out, func(file string) bool {
		rel, _ := filepath.Rel(x.Dir, file)
		return !strings.HasSuffix(file, "_test.kg") && !slices.Contains(strings.Split(filepath.ToSlash(rel), "/"), "testdata")
	})
	for _, f := range lib {
		path, err := importPath(filepath.Dir(f.Name))
		if err != nil {
			return nil, nil, false, err
		}
		exts = append(exts, emit.Extension{File: f, Path: path})
	}
	return lib, exts, failed, err
}

// goSays runs go with args and gives what it writes out, or go's own
// words when it fails.
func goSays(args ...string) ([]byte, error) {
	said, err := exec.Command("go", args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(strings.TrimSpace(string(exit.Stderr))) > 0 {
		err = errors.New(strings.TrimSpace(string(exit.Stderr)))
	}
	return said, err
}

// importPath gives the import path of the directory out: that of the
// module whose go.mod lies above it, and the way down from there.
func importPath(out string) (string, error) {
	abs, err := filepath.Abs(out)
	if err != nil {
		return "", err
	}
	for dir := abs; ; dir = filepath.Dir(dir) {
		mod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		for _, line := range strings.Split(string(mod), "\n") {
			if name, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok && err == nil {
				rel, err := filepath.Rel(dir, abs)
				return path.Join(strings.Trim(name, `" `), filepath.ToSlash(rel)), err
			}
		}
		if dir == filepath.Dir(dir) {
			return "", fmt.Errorf("no go.mod lies above %s: write the Go inside a Go module that requires github.com/Cloud-Limo/kogo, whose rt and prelude it imports", out)
		}
	}
}

// sameDir reports whether a and b name one directory.
func sameDir(a, b string) bool {
	x, err1 := os.Stat(a)
	y, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(x, y)
}

// parse parses the .kg files under dir that keep passes, and passes
// over the directory skip. It writes to out each that does not parse.
func parse(dir, skip string, out *json.Encoder, keep func(string) bool) (files []*syntax.File, failed bool, err error) {
	if dir == "" {
		return nil, false, nil
	}
	// The separator makes the walk follow a dir that is a link.
	err = filepath.WalkDir(dir+string(filepath.Separator), func(file string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && skip != "" && sameDir(file, skip) {
			return filepath.SkipDir
		}
		if err != nil || d.IsDir() || !strings.HasSuffix(file, ".kg") || !keep(file) {
			return err
		}
		src, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		tree, err := syntax.Parse(file, src)
		var bad *syntax.Error
		if errors.As(err, &bad) { // the other files are still parsed
			failed = true
			return out.Encode(bad)
		}
		files = append(files, tree)
		return err
	})
	return files, failed, err
}

// migrateDir applies the migrations in dir to the database
// $DATABASE_URL names, or the PG* variables when that is unset.
func migrateDir(dir string, out, fatal *json.Encoder) int {
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		fatal.Encode(syntax.Error{Code: "sql-connect", Message: fmt.Sprintf("no database to migrate, set DATABASE_URL or the PG* variables: %v", err)})
		return 2
	}
	defer conn.Close(ctx)
	_, faults, err := migrate.Run(ctx, conn, dir, time.Now)
	for _, f := range faults {
		out.Encode(f)
	}
	if err != nil {
		fatal.Encode(syntax.Error{File: dir, Code: "migrate", Message: err.Error()})
		return 2
	}
	if len(faults) > 0 {
		return 1
	}
	return 0
}

// writeSchema writes into file the package app.schema, a data class
// for each table of the database $DATABASE_URL names, or the PG*
// variables when that is unset, and an enum for each of its enums. It
// refuses a file that kogo schema did not write, by its header, so
// that a hand-written one is not lost. It says on stderr, left-out,
// each table and enum the file leaves out, where its comment says why.
func writeSchema(app, file string, fatal *json.Encoder) int {
	if !begins(file, check.SchemaHeader) {
		if _, err := os.Stat(file); !errors.Is(err, fs.ErrNotExist) {
			fatal.Encode(syntax.Error{File: file, Code: "not-written", Message: fmt.Sprintf("%s was not written by kogo schema, which would write over it: remove it, keeping the classes that are no table's in another file, or name another file", file)})
			return 2
		}
	}
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	conn, err := pgx.Connect(ctx, url)
	if err == nil {
		defer conn.Close(ctx)
	}
	var db *sqlpass.Checker
	if err == nil {
		db, err = sqlpass.Connect(ctx, url)
	}
	if err != nil {
		fatal.Encode(syntax.Error{Code: "sql-connect", Message: fmt.Sprintf("cannot read the database, which DATABASE_URL or the PG* variables must name: %v", err)})
		return 2
	}
	defer db.Close(ctx)
	text, err := schema.Write(ctx, conn, db, app+".schema")
	if err == nil {
		err = os.WriteFile(file, text, 0o644)
	}
	if err != nil {
		fatal.Encode(syntax.Error{File: file, Code: "schema", Message: err.Error()})
		return 2
	}
	for i, l := range strings.Split(string(text), "\n") { // say what the file's comments leave out
		if strings.HasPrefix(l, "// The ") && strings.Contains(l, " is left out: ") {
			fatal.Encode(syntax.Error{File: file, Line: i + 1, Column: 1, Code: "left-out", Message: strings.TrimPrefix(l, "// ")})
		}
	}
	return 0
}
