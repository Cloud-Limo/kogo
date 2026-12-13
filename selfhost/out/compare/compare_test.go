//go:build selfhost

// Package compare runs the parser written in Kogo, selfhost/syntax,
// beside the Go one, package syntax: both print the same tree, or the
// same error, for every input, and the time each takes to parse
// cusoon2's Kogo is logged side by side. The Kogo's Go is what kogo
// emit writes beside this directory; mise run selfhost writes it and
// runs this, which only that build tag lets build.
package compare

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/prelude/kogo/text"
	kg "github.com/Cloud-Limo/kogo/selfhost/out/internal/selfhost/syntax"
	"github.com/Cloud-Limo/kogo/syntax"
)

const root = "../../.."

// $KOGO_SELFHOST_SRC names more directories of Kogo, colon-separated,
// as cusoon2's checkout: each .kg under them is an input, and what
// TestSpeed times.
func extra() []string {
	if s := os.Getenv("KOGO_SELFHOST_SRC"); s != "" {
		return strings.Split(s, ":")
	}
	return nil
}

type input struct {
	name string
	src  []byte
}

func kgFiles(t testing.TB, dirs ...string) []input {
	var in []input
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".git" || path == filepath.Join(root, "selfhost", "out")) {
				return filepath.SkipDir
			}
			if !d.IsDir() && strings.HasSuffix(path, ".kg") {
				src, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				in = append(in, input{path, src})
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return in
}

// snippets gives each string literal of the Go parser's tests, the
// sources they parse or refuse, without the ‸ that marks a fault, as a file's declarations and as a
// function's body.
func snippets(t *testing.T) []input {
	var in []input
	files, _ := filepath.Glob(filepath.Join(root, "syntax", "*_test.go"))
	for _, file := range files {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				s, _ := strconv.Unquote(lit.Value)
				s = strings.Replace(s, "‸", "", 1) // where reject_test.go's error must be
				in = append(in, input{"t.kg", []byte(s)}, input{"t.kg", []byte("package t\n" + s)},
					input{"t.kg", []byte("package t\nfun f() {\n" + s + "\n}")})
			}
			return true
		})
	}
	return in
}

// cuts gives each file cut short at every 100th character, which ends
// most of them in a fault.
func cuts(files []input) []input {
	var in []input
	for _, f := range files {
		for off, n := 0, 0; off < len(f.src); n++ {
			if n%100 == 0 {
				in = append(in, input{f.name, f.src[:off]})
			}
			_, size := utf8.DecodeRune(f.src[off:])
			off += size
		}
	}
	return in
}

func goTree(name string, src []byte) string {
	f, err := syntax.Parse(name, src)
	if err != nil {
		return err.Error()
	}
	return syntax.Tree(f)
}

func kogoTree(name string, src []byte) (s string) {
	defer func() {
		if r := recover(); r != nil {
			s = fmt.Sprintf("panic: %v", r)
		}
	}()
	return kg.ParseTree(name, string(src))
}

// Both parsers print the same tree, or the same error, for every input.
func TestSameTree(t *testing.T) {
	files := kgFiles(t, append([]string{root}, extra()...)...)
	inputs := slices.Concat(files, snippets(t), cuts(files))
	t.Logf("%d files of Kogo, %d inputs in all", len(files), len(inputs))
	failed, seen := 0, map[string]bool{}
	for _, in := range inputs {
		name := filepath.Base(in.name)
		want, got := goTree(name, in.src), kogoTree(name, in.src)
		if got == want || seen[in.name] {
			continue
		}
		seen[in.name] = true // its first difference alone
		if failed++; failed > 10 {
			t.Fatalf("and more")
		}
		wantLines, gotLines := strings.Split(want, "\n"), strings.Split(got, "\n")
		for i := range min(len(wantLines), len(gotLines)) {
			if wantLines[i] != gotLines[i] {
				t.Errorf("%s, %d bytes, line %d:\n  Go: %s\nKogo: %s", in.name, len(in.src), i+1, wantLines[i], gotLines[i])
				break
			}
		}
		if len(wantLines) != len(gotLines) {
			t.Errorf("%s: Go prints %d lines, Kogo %d", in.name, len(wantLines), len(gotLines))
		}
	}
}

// TestSpeed logs the time each parser takes to parse every file of
// $KOGO_SELFHOST_SRC, the least of rounds runs, side by side. The time
// is the parse alone, the tree not printed.
func TestSpeed(t *testing.T) {
	if len(extra()) == 0 {
		t.Skip("no $KOGO_SELFHOST_SRC to time")
	}
	files := kgFiles(t, extra()...)
	bytes, lines := 0, 0
	for _, f := range files {
		bytes += len(f.src)
		lines += strings.Count(string(f.src), "\n")
	}
	const rounds = 20
	best := func(parse func(input)) time.Duration {
		least := time.Duration(1 << 62)
		for range rounds {
			start := time.Now()
			for _, f := range files {
				parse(f)
			}
			least = min(least, time.Since(start))
		}
		return least
	}
	goTime := best(func(f input) {
		if _, err := syntax.Parse(f.name, f.src); err != nil {
			t.Fatal(err)
		}
	})
	kogoTime := best(func(f input) {
		if _, left := kg.Parse(f.name, text.Utf8_fun(string(f.src))).(kogo.Either_Left[kg.Error]); left {
			t.Fatal(kogoTree(f.name, f.src))
		}
	})
	t.Logf("%d files, %d lines, %d bytes; the least of %d rounds:\n  Go:   %v\n  Kogo: %v (%.1f times Go's)",
		len(files), lines, bytes, rounds, goTime, kogoTime, float64(kogoTime)/float64(goTime))
}

// BenchmarkGo and BenchmarkKogo parse every file of $KOGO_SELFHOST_SRC
// once an iteration, for a profile: go test -tags selfhost -bench .
// -cpuprofile.
func BenchmarkGo(b *testing.B) {
	files := kgFiles(b, extra()...)
	for b.Loop() {
		for _, f := range files {
			syntax.Parse(f.name, f.src)
		}
	}
}

func BenchmarkKogo(b *testing.B) {
	files := kgFiles(b, extra()...)
	for b.Loop() {
		for _, f := range files {
			kg.Parse(f.name, text.Utf8_fun(string(f.src)))
		}
	}
}
