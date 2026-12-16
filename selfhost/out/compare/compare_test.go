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
	"reflect"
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

// wide holds literals with a character of more than one byte before a
// $ template and at the literal's end, raw sql and strings both: the
// Kogo lexer once stepped a sql literal a byte at a time, and placed
// its template in the middle of the character (DEV-1830).
var wide = []input{
	{"sql-select.kg", []byte("package t\nfun f() {\n    tx.execute(sql\"\"\"\n    select\n    «\"\"\")\n}")},
	{"sql-where.kg", []byte("package t\nfun f() {\n    tx.execute(sql\"\"\"where id = «$cart.\"id\"\"\"\")\n}")},
	{"sql-plain.kg", []byte("package t\nfun f() {\n    tx.execute(sql\"é $a ${b} é\")\n}")},
	{"string.kg", []byte("package t\nval s = \"é $a ${b} é\"")},
	{"raw-string.kg", []byte("package t\nval s = \"\"\"é $a ${b} «\"\"\"")},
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
	inputs := slices.Concat(files, snippets(t), cuts(files), wide)
	t.Logf("%d files of Kogo, %d inputs in all", len(files), len(inputs))
	failed, seen := 0, map[string]bool{}
	for _, in := range inputs {
		name := filepath.Base(in.name)
		want, got := goTree(name, in.src), kogoTree(name, in.src)
		if got == want {
			want, got = goPlaces(name, in.src), kogoPlaces(name, in.src)
		}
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

// The printed trees leave out every place, and the file's head, its
// line count and its sql list: goPlaces and kogoPlaces print those, so
// that both parsers are held to the same. Each Pos in the tree, as
// line:column:offset, sorted, since the two trees differ in shape;
// then the head, the lines, and each sql literal's call and the offset
// of its text, in order.
func goPlaces(name string, src []byte) string {
	f, err := syntax.Parse(name, src)
	if err != nil {
		return err.Error()
	}
	sql := make([]string, len(f.SQL))
	for i, q := range f.SQL {
		sql[i] = fmt.Sprintf("%s@%d", q.Call, q.TextPos.Offset)
	}
	return places(reflect.ValueOf(f), f.Head, f.Lines, sql)
}

func kogoPlaces(name string, src []byte) (s string) {
	defer func() {
		if r := recover(); r != nil {
			s = fmt.Sprintf("panic: %v", r)
		}
	}()
	r, ok := kg.Parse(name, text.Utf8_fun(string(src))).(kogo.Either_Right[kg.File])
	if !ok {
		return kogoTree(name, src)
	}
	f := r.Value
	sql := make([]string, len(f.Sql))
	for i, q := range f.Sql {
		sql[i] = fmt.Sprintf("%s@%d", q.Call, q.TextPos.Offset)
	}
	return places(reflect.ValueOf(f), f.Head, int(f.Lines), sql)
}

func places(tree reflect.Value, head string, lines int, sql []string) string {
	var pos []string
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Interface, reflect.Pointer:
			if !v.IsNil() {
				walk(v.Elem())
			}
		case reflect.Slice:
			for i := range v.Len() {
				walk(v.Index(i))
			}
		case reflect.Struct:
			if v.Type().Name() == "Pos" {
				pos = append(pos, fmt.Sprintf("%d:%d:%d", v.FieldByName("Line").Int(), v.FieldByName("Column").Int(), v.FieldByName("Offset").Int()))
				return
			}
			for i := range v.NumField() {
				walk(v.Field(i))
			}
		}
	}
	walk(tree)
	slices.Sort(pos)
	return fmt.Sprintf("head %q\nlines %d\nsql %s\npos %s", head, lines, strings.Join(sql, " "), strings.Join(pos, "\npos "))
}

// TestSpeed logs the time each parser takes to parse every file of
// $KOGO_SELFHOST_SRC, the least of rounds runs, side by side. The time
// is the parse alone, the tree not printed. For a profile, run it with
// -cpuprofile; pprof's -focus selfhost/syntax keeps the Kogo's apart.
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
