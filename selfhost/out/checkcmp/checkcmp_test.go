//go:build selfhost

// Package checkcmp runs the checker written in Kogo, selfhost/check,
// beside the Go one, package check, on the same sources
// (doc/plans/checker-port.md, section 5). It compares every error the
// slices written so far cover, as its whole line and in order, and on
// an input with no error every fact they cover, as the dump's text.
// It fails on any difference there, and counts the rest as not yet
// covered. The Kogo's Go is what kogo emit writes beside this
// directory; mise run selfhost-check writes it and runs this, which
// only that build tag lets build.
package checkcmp

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Cloud-Limo/kogo/check"
	kg "github.com/Cloud-Limo/kogo/selfhost/out/internal/selfhost/check"
	kgsyntax "github.com/Cloud-Limo/kogo/selfhost/out/internal/selfhost/syntax"
	"github.com/Cloud-Limo/kogo/sqlpass"
	"github.com/Cloud-Limo/kogo/syntax"
)

const root = "../../.."

// covered holds the codes slice 1 raises: the declarations'. An error
// of one of them is compared where it stands at a node the slice
// reads (coveredNodes); any other is not yet covered.
// extension-marker is not yet: it reads the markers marks reads, slice 3's.
var covered = codes("kogo-package", "external", "extension-decl", "extension-action",
	"extension-handle", "duplicate", "unknown-import", "test-import", "test-only", "own-import", "member-import",
	"nested-type", "marker", "for-host", "change-word", "val-type", "internal", "type-params", "override",
	"action-kept", "external-object", "interface-fun", "go-name", "variance", "function-receiver",
	"type-arguments", "raise-receiver", "not-a-type", "unknown-name", "not-visible", "typealias", "nested-short",
	"import-cycle", "kotlin-scope-function", "nullable-receiver", "kotlin-not-null-assertion", "with-error",
	"kotlin-regex")

// notYet holds what begins or ends the message of each error a later
// slice raises at a declaration with a code of covered: its fun is
// not yet ported. Each slice takes off the lines of its funs.
var notYet = []string{
	"not a typealias: remove @",                  // kotlin.go's topLevel, slice 3
	"override goes on a data class's member",     // kotlin.go's topLevel
	"an interface's member is not external",      // kotlin.go's interfaceMember
	"which this would hide without override",     // kotlin.go's interfaceMember
	" twice: rename one", " twice: name it once", // kotlin.go's twice
	"declares a marker, and goes only on one", "is not a marker: a ", // marker.go's marks
	"and a private val is its file's alone", "Go's own already: take @ForHost off", // marker.go's hosts
	"its type holds a function, which Go could call", // marker.go's hostsNoFun
}

func later(message string) bool {
	return slices.ContainsFunc(notYet, func(s string) bool { return strings.Contains(message, s) })
}

// The fact tables slice 1 fills, by the word the dump begins a fact
// of each with.
var tables = []string{": ", "declares "}

func codes(cs ...string) map[string]bool {
	m := map[string]bool{}
	for _, c := range cs {
		m[c] = true
	}
	return m
}

type source struct{ Name, Text string }

// An input is one check: the prelude's files, and the program's.
type input struct {
	name                  string
	prelude, ext, program []source
	sigs                  check.Signatures // nil, or the port's database
}

func read(t *testing.T, path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// kgFiles gives the .kg files under dir, named from root.
func kgFiles(t *testing.T, dir, from string) []source {
	var out []source
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".git" || d.Name() == "out") {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(path, ".kg") {
			name, _ := filepath.Rel(from, path)
			out = append(out, source{name, read(t, path)})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// thePrelude is prelude.Files' files, by the same names.
func thePrelude(t *testing.T) []source {
	names, _ := filepath.Glob(filepath.Join(root, "prelude", "*.kg"))
	var out []source
	for _, n := range names {
		out = append(out, source{"prelude/" + filepath.Base(n), read(t, n)})
	}
	return out
}

// inputs are section 5's: the cases check's tests hand to run, which
// mise run selfhost-check writes to $KOGO_CHECK_CORPUS; each example,
// as TestFacts reads them; each of kotlin/refused; selfhost, the Kogo
// parser and checker; and cusoon2's port under $KOGO_CHECK_PORT.
func inputs(t *testing.T) []input {
	var in []input
	if dir := os.Getenv("KOGO_CHECK_CORPUS"); dir != "" {
		names, _ := filepath.Glob(filepath.Join(dir, "*.json"))
		slices.Sort(names)
		for _, n := range names {
			var c map[string][]source
			if err := json.Unmarshal([]byte(read(t, n)), &c); err != nil {
				t.Fatal(err)
			}
			in = append(in, input{"case " + filepath.Base(n)[:12], c["prelude"], nil, c["program"], nil})
		}
	}
	pre := thePrelude(t)
	for _, dir := range []string{"examples", "kotlin/refused"} {
		names, _ := filepath.Glob(filepath.Join(root, dir, "*.kg"))
		for _, n := range names {
			name := dir + "/" + filepath.Base(n)
			in = append(in, input{name, pre, nil, []source{{filepath.Base(n), read(t, n)}}, nil})
		}
	}
	in = append(in, input{"selfhost", pre, nil, kgFiles(t, filepath.Join(root, "selfhost"), root), nil})
	if dir := os.Getenv("KOGO_CHECK_PORT"); dir != "" {
		var ext []source // its binding files, as kogo check -ext reads them
		if e := os.Getenv("KOGO_CHECK_EXT"); e != "" {
			ext = kgFiles(t, e, e)
		}
		port := input{"cusoon2's port", pre, ext, kgFiles(t, dir, dir), nil}
		// The Go checker asks the database of $KOGO_CHECK_DATABASE for
		// its literals' signatures, so that its facts are compared.
		if url := os.Getenv("KOGO_CHECK_DATABASE"); url != "" {
			ctx := context.Background()
			db, err := sqlpass.Connect(ctx, url)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { db.Close(ctx) })
			port.sigs = check.Signer(ctx, db)
		}
		in = append(in, port)
	}
	return in
}

// coveredNodes gives the nodes of a file whose facts and errors slice
// 1 makes: its package and imports, and each declaration's head, its
// written types and parameters, but no body, value or default.
func coveredNodes(f *syntax.File) []syntax.Node {
	nodes := []syntax.Node{f.Package}
	for _, imp := range f.Imports {
		nodes = append(nodes, imp)
	}
	var typ func(t syntax.Type)
	typ = func(t syntax.Type) {
		if t == nil || t == syntax.Type(nil) {
			return
		}
		nodes = append(nodes, t)
		switch t := t.(type) {
		case *syntax.NamedType:
			for _, a := range t.Args {
				typ(a)
			}
		case *syntax.FuncType:
			if t.Receiver != nil {
				typ(t.Receiver)
			}
			for _, p := range t.Params {
				typ(p)
			}
			typ(t.Result)
		}
	}
	mods := func(m syntax.Modifiers) {
		for _, a := range m.Annotations {
			nodes = append(nodes, a)
		}
	}
	params := func(ps []*syntax.Param) {
		for _, p := range ps {
			nodes = append(nodes, p)
			typ(p.Type)
		}
	}
	var decl func(d syntax.Decl)
	decl = func(d syntax.Decl) {
		nodes = append(nodes, d)
		switch d := d.(type) {
		case *syntax.ClassDecl:
			mods(d.Mods)
			params(d.Params)
			for _, s := range d.Supers {
				typ(s)
			}
			for _, m := range d.Body {
				decl(m)
			}
			for _, e := range d.Entries {
				nodes = append(nodes, e)
			}
		case *syntax.FunDecl:
			if d.Receiver != nil {
				typ(d.Receiver)
			}
			params(d.Params)
			if d.Result != nil {
				typ(d.Result)
			}
		case *syntax.ValDecl:
			if d.Receiver != nil {
				typ(d.Receiver)
			}
			if d.Type != nil {
				typ(d.Type)
			}
		case *syntax.TypeAlias:
			typ(d.Type)
		}
	}
	for _, d := range f.Decls {
		decl(d)
	}
	return nodes
}

func kind(n syntax.Node) string { return fmt.Sprintf("%T", n)[len("*syntax."):] }

// allFacts counts the facts the Go checker holds for the nodes of
// the program's files, in every table check_test.go's dump writes.
func allFacts(info *check.Info, program []*syntax.File) int {
	mine := map[syntax.Node]bool{}
	for _, f := range program {
		syntax.Walk(f, func(n syntax.Node) { mine[n] = true })
	}
	n := 0
	count := func(at syntax.Node, k int) {
		if mine[at] {
			n += k
		}
	}
	for at := range info.Types {
		count(at, 1)
	}
	for at := range info.Uses {
		count(at, 1)
	}
	for at := range info.Narrowed {
		count(at, 1)
	}
	for at := range info.Calls {
		count(at, 1)
	}
	for at, vs := range info.Vars {
		count(at, len(vs))
	}
	for at := range info.Funcs {
		count(at, 1)
	}
	for d := range info.Classes {
		count(d, 1)
	}
	for at := range info.Fails {
		count(at, 1)
	}
	return n
}

// goDump is check_test.go's dump of the tables slice 1 fills, a line
// for each fact, keyed by the node's offset and kind.
func goDump(info *check.Info, nodes []syntax.Node) []string {
	var lines []string
	for _, n := range nodes {
		key := fmt.Sprintf("%d %s ", n.At().Offset, kind(n))
		if t, ok := info.Types[n]; ok {
			lines = append(lines, key+": "+t.String())
		}
		for _, v := range info.Vars[n] {
			lines = append(lines, key+"declares "+object(v)+": "+v.Type.String())
		}
		if fn := info.Funcs[n]; fn != nil {
			lines = append(lines, key+"declares "+object(fn))
		}
		if d, ok := n.(*syntax.ClassDecl); ok && info.Classes[d] != nil {
			lines = append(lines, key+"declares type "+info.Classes[d].Name)
		}
	}
	return lines
}

func object(o check.Object) string {
	switch o := o.(type) {
	case *check.Var:
		kind := []string{"local", "parameter", "property", "top-level val", "constant"}[o.Kind]
		if o.Owner != nil {
			return kind + " " + o.Owner.Name + "." + o.Name
		}
		return kind + " " + o.Name
	case *check.Func:
		return []string{"", "", "method ", "constructor ", "copy ", "toString ", ""}[o.Kind] + describe(o)
	}
	return ""
}

// describe is check's, read from Func's exported fields: of a member's
// type parameters, its owner's come first, but for a constructor's.
func describe(f *check.Func) string {
	s := "fun "
	if f.Kind == check.Getter {
		s = "val "
	}
	owners := 0
	if f.Owner != nil && f.Kind != check.Constructor {
		owners = len(f.Owner.Params)
	}
	var tps []string
	for _, p := range f.TypeParams[owners:] {
		tps = append(tps, p.String())
	}
	if len(tps) > 0 {
		s += "<" + strings.Join(tps, ", ") + "> "
	}
	if f.Receiver != nil && f.Owner == nil {
		s += f.Receiver.String() + "."
	}
	s += f.Name
	if f.Kind != check.Getter {
		var ps []string
		for _, p := range f.Params {
			ps = append(ps, p.Name+": "+p.Type.String())
		}
		s += "(" + strings.Join(ps, ", ") + ")"
	}
	return s + ": " + f.Result.String()
}

// A result is what one checker said of an input: its covered errors
// as lines, its covered facts by file, and what it said beyond them.
type result struct {
	errs      []string
	facts     map[string][]string
	uncovered int
	panic     string
}

type place struct {
	file         string
	line, column int
}

func errLine(file string, line, column int, code, message string) string {
	b, _ := json.Marshal(syntax.Error{File: file, Line: line, Column: column, Code: code, Message: message})
	return string(b)
}

// Each parser reads a source once: the prelude is every input's.
var goParsed, kogoParsed = map[source]*syntax.File{}, map[source]*kgsyntax.File{}

func parseGo(srcs []source) ([]*syntax.File, error) {
	var out []*syntax.File
	for _, s := range srcs {
		f, seen := goParsed[s]
		if !seen {
			f, _ = syntax.Parse(s.Name, []byte(s.Text))
			goParsed[s] = f
		}
		if f == nil {
			return nil, fmt.Errorf("refused")
		}
		out = append(out, f)
	}
	return out, nil
}

// panicked holds the sources the Kogo parser panics on: a fault of
// its own, which the parsers' comparison is to hold.
var panicked = map[source]bool{}

func parseKogo(srcs []source) (out []kgsyntax.File, ok bool) {
	var at source
	defer func() {
		if recover() != nil {
			panicked[at] = true
			out, ok = nil, false
		}
	}()
	for _, s := range srcs {
		f, seen := kogoParsed[s]
		at = s
		if !seen {
			kogoParsed[s] = nil // should it panic
			f = kg.Parsed(s.Name, s.Text)
			kogoParsed[s] = f
		}
		if f == nil {
			return nil, false
		}
		out = append(out, *f)
	}
	return out, true
}

var core = func() string {
	b, err := os.ReadFile(filepath.Join(root, "check", "core.kg"))
	if err != nil {
		panic(err)
	}
	return string(b)
}()

// compare checks one input with both checkers and gives the
// differences in what slice 1 covers, and the count not covered.
// uncovered counts the errors not yet covered, and on an input with
// no error the facts.
func compare(in input, kogoTime *time.Duration) (diffs []string, errs, facts, uncovered int, skip string) {
	pre, err := parseGo(in.prelude)
	if err != nil {
		return nil, 0, 0, 0, "the Go parser refuses it"
	}
	program, err := parseGo(in.program)
	if err != nil {
		return nil, 0, 0, 0, "the Go parser refuses it"
	}
	ext, err := parseGo(in.ext)
	if err != nil {
		return nil, 0, 0, 0, "the Go parser refuses it"
	}
	kpre, ok1 := parseKogo(in.prelude)
	kext, ok3 := parseKogo(in.ext)
	kprogram, ok2 := parseKogo(in.program)
	kcore := kg.Parsed("check/core.kg", core)
	if slices.ContainsFunc(slices.Concat(in.prelude, in.ext, in.program), func(s source) bool { return panicked[s] }) {
		return nil, 0, 0, 0, "the Kogo parser panics"
	}
	if !ok1 || !ok2 || !ok3 || kcore == nil {
		return nil, 0, 0, 0, "the Kogo parser refuses it"
	}
	info, goErrs := check.CheckWith(pre, ext, program, in.sigs)
	// The places slice 1 reads, by file name, and the nodes of the
	// program's files.
	places := map[place]bool{}
	nodes := map[string][]syntax.Node{}
	for _, f := range slices.Concat(pre, ext, program) {
		for _, n := range coveredNodes(f) {
			p := n.At()
			places[place{f.Name, p.Line, p.Column}] = true
		}
	}
	for _, f := range program {
		nodes[f.Name] = coveredNodes(f)
	}
	keep := func(file string, line, column int, code string) bool {
		return covered[code] && places[place{file, line, column}]
	}
	keepErr := func(e *syntax.Error) bool { return keep(e.File, e.Line, e.Column, e.Code) && !later(e.Message) }
	var want, got []string
	for _, e := range goErrs {
		if keepErr(e) {
			want = append(want, errLine(e.File, e.Line, e.Column, e.Code, e.Message))
		} else {
			uncovered++
		}
	}
	start := time.Now()
	var checked kg.Checked
	if p := func() (p any) {
		defer func() { p = recover() }()
		checked = kg.CheckWith(*kcore, kpre, kext, kprogram)
		return nil
	}(); p != nil {
		return []string{fmt.Sprintf("the Kogo checker panics: %v", p)}, 0, 0, uncovered, ""
	}
	*kogoTime += time.Since(start)
	for _, e := range checked.Errs {
		if keepErr(&syntax.Error{File: e.File, Line: int(e.Line), Column: int(e.Column), Code: e.Code, Message: e.Message}) {
			got = append(got, errLine(e.File, int(e.Line), int(e.Column), e.Code, e.Message))
		}
	}
	errs = len(want)
	for i := range max(len(want), len(got)) {
		if i >= len(want) || i >= len(got) || want[i] != got[i] {
			diffs = append(diffs, fmt.Sprintf("error %d:\n  go:   %s\n  kogo: %s", i+1, at(want, i), at(got, i)))
			break
		}
	}
	if len(goErrs) > 0 {
		return diffs, errs, 0, uncovered, ""
	}
	// Facts, where there is no error.
	for i, f := range program {
		index := int32(1 + len(pre) + len(ext) + i)
		mine := map[string]bool{}
		for _, n := range nodes[f.Name] {
			mine[fmt.Sprintf("%d %s", n.At().Offset, kind(n))] = true
		}
		want := goDump(info, nodes[f.Name])
		var got []string
		for _, line := range kg.Dump(checked, index) {
			parts := strings.SplitN(line, " ", 3)
			if mine[parts[0]+" "+parts[1]] {
				got = append(got, line)
			}
		}
		slices.Sort(want)
		slices.Sort(got)
		facts += len(want)
		for j := range max(len(want), len(got)) {
			if j >= len(want) || j >= len(got) || want[j] != got[j] {
				diffs = append(diffs, fmt.Sprintf("facts of %s, line %d:\n  go:   %s\n  kogo: %s", f.Name, j+1, at(want, j), at(got, j)))
				break
			}
		}
	}
	return diffs, errs, facts, uncovered + allFacts(info, program) - facts, ""
}

func at(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return "(the end)"
}

// Both checkers give the same covered errors, in order, and the same
// covered facts, on every input.
func TestSameCheck(t *testing.T) {
	failed := 0
	totals := map[string]int{}
	var kogoTime time.Duration
	skips := map[string]int{}
	start := time.Now()
	for _, in := range inputs(t) {
		diffs, errs, facts, uncovered, skip := compare(in, &kogoTime)
		group := strings.SplitN(in.name, " ", 2)[0]
		if strings.Contains(in.name, "/") {
			group = strings.SplitN(in.name, "/", 2)[0] + "/"
		}
		if in.name == "selfhost" || strings.HasPrefix(in.name, "cusoon2") {
			t.Logf("%s: %d errors and %d facts compared, %d errors or facts not yet covered, %d differences%s", in.name, errs, facts, uncovered, len(diffs), map[bool]string{true: ", skipped: " + skip}[skip != ""])
		}
		totals[group+" inputs"]++
		totals[group+" errors"] += errs
		totals[group+" facts"] += facts
		totals[group+" uncovered"] += uncovered
		if skip != "" {
			totals[group+" skipped"]++
			skips[group+" "+skip]++
			continue
		}
		if len(diffs) > 0 {
			totals[group+" differing"]++
			if failed++; failed <= 20 {
				t.Errorf("%s: %s", in.name, strings.Join(diffs, "\n"))
			}
		}
	}
	for _, g := range []string{"case", "examples/", "kotlin/", "selfhost", "cusoon2's"} {
		if totals[g+" inputs"] > 0 {
			t.Logf("%-10s %4d inputs, %d differing, %d skipped: %d errors and %d facts compared, %d errors or facts not yet covered",
				g, totals[g+" inputs"], totals[g+" differing"], totals[g+" skipped"], totals[g+" errors"], totals[g+" facts"], totals[g+" uncovered"])
		}
	}
	for _, why := range slices.Sorted(maps.Keys(skips)) {
		t.Logf("skipped, %s: %d", why, skips[why])
	}
	t.Logf("in all %v, the Kogo checker %v of it", time.Since(start).Round(time.Millisecond), kogoTime.Round(time.Millisecond))
	if failed > 20 {
		t.Errorf("and %d inputs more", failed-20)
	}
}
