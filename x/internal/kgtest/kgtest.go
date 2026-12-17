// Package kgtest checks, emits and runs Kogo programs against core's
// prelude and kogox's own binding files, for x/'s tests: what core's
// check and emit tests do for the prelude, on emit.Emit with x's
// files as extensions, as kogo hands them over (doc/plans/kogox.md,
// section 3). It is x's own, so that core keeps no harness for x.
package kgtest

import (
	"bufio"
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Cloud-Limo/kogo/check"
	"github.com/Cloud-Limo/kogo/emit"
	"github.com/Cloud-Limo/kogo/prelude"
	"github.com/Cloud-Limo/kogo/syntax"
)

// Module gives x's directory, the one that holds its go.mod above the
// test's own, and its module's path.
func Module(t *testing.T) (dir, path string) {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		text, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil {
			line, _, _ := strings.Cut(string(text), "\n")
			return dir, strings.TrimSpace(strings.TrimPrefix(line, "module"))
		}
		if dir == filepath.Dir(dir) {
			t.Fatal("no go.mod above the test's directory")
		}
		dir = filepath.Dir(dir)
	}
}

// Files parses x's binding files, as kogo reads them: every .kg file
// under x but a _test.kg and those under testdata, each with the import
// path of its directory, the Go behind it.
func Files(t *testing.T) []emit.Extension {
	t.Helper()
	dir, mod := Module(t)
	var exts []emit.Extension
	err := filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() && d.Name() == "testdata" {
			return cmp.Or(err, filepath.SkipDir)
		}
		if d.IsDir() || !strings.HasSuffix(file, ".kg") || strings.HasSuffix(file, "_test.kg") {
			return nil
		}
		text, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, file)
		f, err := syntax.Parse(filepath.ToSlash(rel), text)
		if err != nil {
			return err
		}
		exts = append(exts, emit.Extension{File: f, Path: mod + "/" + filepath.ToSlash(filepath.Dir(rel))})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return exts
}

// Check checks the program's files, t1.kg and on, split at a line
// "---" and in package t where one names none, against the prelude
// and x's files. It gives too what Emit takes: the prelude, the
// program, and x's files as extensions.
func Check(t *testing.T, sources ...string) (*check.Info, []*syntax.File, []*syntax.File, []emit.Extension, []*syntax.Error) {
	t.Helper()
	pre, err := prelude.Files()
	if err != nil {
		t.Fatal(err)
	}
	lib, exts := pre, Files(t)
	for _, x := range exts {
		lib = append(slices.Clip(lib), x.File)
	}
	var program []*syntax.File
	for i, src := range sources {
		if !strings.HasPrefix(src, "package ") {
			src = "package t\n" + src
		}
		f, err := syntax.Parse(fmt.Sprintf("t%d.kg", i+1), []byte(src))
		if err != nil {
			t.Fatalf("%s\n%v", src, err)
		}
		program = append(program, f)
	}
	info, errs := check.Check(lib, program, nil)
	return info, pre, program, exts, errs
}

// Passes checks that each program, its files split at "\n---\n", has
// no error.
func Passes(t *testing.T, programs ...string) {
	t.Helper()
	for _, src := range programs {
		if _, _, _, _, errs := Check(t, strings.Split(src, "\n---\n")...); errs != nil {
			t.Errorf("%s\n got %v, want no error", src, errs)
		}
	}
}

// Refused checks that each case's program, its files split at
// "\n---\n", has one error: of the code, at the place ‸ marks, with
// a message that holds the fix.
func Refused(t *testing.T, cases [][3]string) {
	t.Helper()
	for _, c := range cases {
		src, code, fix := c[0], c[1], c[2]
		files := strings.Split(src, "\n---\n")
		want := ""
		for i, text := range files {
			if !strings.HasPrefix(text, "package ") {
				text = "package t\n" + text
			}
			if before, _, found := strings.Cut(text, "‸"); found {
				column := len([]rune(before[strings.LastIndexByte(before, '\n')+1:])) + 1
				want = fmt.Sprintf("t%d.kg:%d:%d: %s: ", i+1, strings.Count(before, "\n")+1, column, code)
			}
			files[i] = strings.Replace(files[i], "‸", "", 1)
		}
		_, _, _, _, errs := Check(t, files...)
		if len(errs) != 1 || !strings.HasPrefix(errs[0].Error(), want) || !strings.Contains(errs[0].Message, fix) {
			t.Errorf("%s\n got %v\nwant %s...%s...", src, errs, want, fix)
		}
	}
}

// Expect emits the program, t1.kg and on, and runs a driver that
// prints the value of each case's Go expression, in package t, as
// toString() writes it, or the panic it ends in; and compares that
// with what the case says it gives. The Go is written under a new
// directory of the test's own, in x's module, and builds against x's
// Go and the core its go.mod requires.
func Expect(t *testing.T, cases [][2]string, sources ...string) {
	t.Helper()
	info, pre, program, exts, errs := Check(t, sources...)
	if errs != nil {
		t.Fatalf("%s\n%v", strings.Join(sources, "\n---\n"), errs)
	}
	dir, err := os.MkdirTemp(".", "emitted")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	xdir, mod := Module(t)
	here, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	rel, _ := filepath.Rel(xdir, here)
	root := mod + "/" + filepath.ToSlash(rel)
	files, errs := emit.Emit(info, pre, program, root, dir, exts...)
	if errs != nil {
		t.Fatalf("%v", errs)
	}
	driver := "package main\nimport (\n\"fmt\"\n\"strings\"\n\"github.com/Cloud-Limo/kogo/rt\"\n\"" + root + "/internal/t\"\n)\n" + `
func show(value func() any) {
defer func() {
if p := recover(); p != nil {
fmt.Println("panics:", strings.ReplaceAll(fmt.Sprint(p), "\n", "\\n"))
}
}()
fmt.Println(rt.ToString(value()))
}
func main() {
`
	for _, c := range cases {
		driver += "show(func() any { return " + c[0] + " })\n"
	}
	files["cmd/main.go"] = []byte(driver + "}\n")
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, text, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The build is apart from the run, so that what go says about the
	// build is never read as the program's output.
	prog := filepath.Join(here, "prog")
	if out, err := exec.Command("go", "build", "-o", prog, "./"+dir+"/cmd").CombinedOutput(); err != nil {
		t.Fatalf("%s", out)
	}
	out, _ := exec.Command(prog).CombinedOutput()
	var got []string
	for s := bufio.NewScanner(strings.NewReader(string(out))); s.Scan(); {
		got = append(got, s.Text())
	}
	if len(got) != len(cases) {
		t.Fatalf("%d lines, want %d:\n%s", len(got), len(cases), out)
	}
	for i, c := range cases {
		if got[i] != c[1] {
			t.Errorf("%s\n got %s\nwant %s", c[0], got[i], c[1])
		}
	}
}
