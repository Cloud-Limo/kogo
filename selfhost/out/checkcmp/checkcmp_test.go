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

// covered holds the codes slices 1 to 5 raise: the declarations',
// the expressions', calls' and statements', the markers' and
// Kotlin's refusals, the effects' and the application's lists'. An
// error of one of them is compared where it stands at a node the
// slices read (coveredNodes); any other is not yet covered. Of slice
// 2's files, regex-pattern and moment-text read Go's own regexp and
// time: not yet. Of slice 4's, gate-writes reads slice 6's
// statements; of slice 5's, effect-table, soonest, effect-row and
// sql-check are the SQL pass's, slice 6's.
var covered = codes("kogo-package", "external", "extension-decl", "extension-action",
	"extension-handle", "duplicate", "unknown-import", "test-import", "test-only", "own-import", "member-import",
	"nested-type", "marker", "for-host", "change-word", "val-type", "internal", "type-params", "override",
	"action-kept", "external-object", "interface-fun", "go-name", "variance", "function-receiver",
	"type-arguments", "raise-receiver", "not-a-type", "unknown-name", "not-visible", "typealias", "nested-short",
	"import-cycle", "kotlin-scope-function", "nullable-receiver", "kotlin-not-null-assertion", "with-error",
	"kotlin-regex",
	// slice 2's
	"ambiguous-call", "arguments", "buried-jump", "bytes-text", "char-text", "class-ref",
	"destructure", "either-constructor", "either-dropped", "either-unread", "function-equality",
	"function-text", "handle-text", "if-needs-else", "is-variant", "layout-empty", "layout-kind", "layout-literal", "layout-word", "kotlin-lambda-return", "lambda-parameters",
	"local-fun", "moment-literal", "needs-serializable", "no-common-type", "no-overload", "not-a-value",
	"not-callable", "nullable", "number-mix", "number-range", "outside-loop", "raise-escape", "raise-scope",
	"raise-this", "raise-type", "range-not-value", "sort-key", "sql-placement", "underscore", "uninitialized",
	"val-assigned", "value-unused", "var-in-tx", "when-branch", "when-needs-else", "when-not-exhaustive",
	"with-index", "zone-offset", "missing-return", "return-type",
	// slice 3's
	"extension-marker", "opt-in", "const", "exposed", "visibility", "data-class",
	"extension-member", "this-member", "val-order",
	// slice 4's
	"unmarked-action", "action-in-tx", "action-tx", "idle-action", "tx-escapes", "table-kept",
	"table-key", "table-in-tx", "test-file", "environment", "env-db", "duplicate-test", "plain-serve",
	// slice 5's
	"panics-on-input", "wire-row", "action-gate", "holds-tx", "wire-name", "operation", "no-check",
	"check-shape", "gate", "wire", "command", "command-input", "alert", "work", "unserved", "clock",
	"step", "queue-part", "part-order", "tx-kind", "act-db")

// notYet holds what begins or ends the message of each error a later
// slice raises at a declaration with a code of covered: its fun is
// not yet ported. Each slice takes off the lines of its funs.
var notYet = []string{}

func later(message string) bool {
	return slices.ContainsFunc(notYet, func(s string) bool { return strings.Contains(message, s) })
}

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
// parser and checker; testdata/bindings, a program with a binding
// file; and cusoon2's port under $KOGO_CHECK_PORT.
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
	// A program with a binding file, as kogo check -ext reads one.
	bindings := filepath.Join(root, "testdata", "bindings")
	in = append(in, input{"testdata/bindings", pre, kgFiles(t, filepath.Join(bindings, "ext"), bindings), kgFiles(t, filepath.Join(bindings, "program"), bindings), nil})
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

// coveredNodes gives the nodes of a file whose facts and errors
// slices 1 to 5 make: its opt-ins, package and imports, every node
// of its declarations, bodies, values, defaults and markers included,
// its environment and tests, and its lists, jobs and effects.
func coveredNodes(f *syntax.File) []syntax.Node {
	var nodes []syntax.Node
	for _, a := range f.OptIn {
		syntax.Walk(a, func(n syntax.Node) { nodes = append(nodes, n) })
	}
	nodes = append(nodes, f.Package)
	for _, imp := range f.Imports {
		nodes = append(nodes, imp)
	}
	for _, d := range f.Decls {
		syntax.Walk(d, func(n syntax.Node) { nodes = append(nodes, n) })
	}
	if f.Env != nil {
		syntax.Walk(f.Env, func(n syntax.Node) { nodes = append(nodes, n) })
	}
	for _, t := range f.Tests {
		syntax.Walk(t, func(n syntax.Node) { nodes = append(nodes, n) })
	}
	for _, l := range []any{f.APIs, f.Queues, f.Works, f.Cmds} {
		syntax.Walk(l, func(n syntax.Node) { nodes = append(nodes, n) })
	}
	return nodes
}

func kind(n syntax.Node) string { return fmt.Sprintf("%T", n)[len("*syntax."):] }

// allFacts counts the facts the Go checker holds for the nodes of
// the program's files, in every table check_test.go's dump writes,
// and the lines of Envs and of the application's tables.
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
	for _, f := range program {
		if _, ok := info.Envs[f]; ok {
			n++
		}
		n += len(lists(info, f))
	}
	return n
}

// goDump is check_test.go's dump, a line for each fact, keyed by the
// node's offset and kind.
func goDump(info *check.Info, nodes []syntax.Node) []string {
	var lines []string
	for _, n := range nodes {
		key := fmt.Sprintf("%d %s ", n.At().Offset, kind(n))
		if t, ok := info.Types[n]; ok {
			lines = append(lines, key+": "+t.String())
		}
		if o, ok := info.Uses[n]; ok {
			lines = append(lines, key+"is "+object(o))
		}
		if _, ok := info.Narrowed[n]; ok {
			lines = append(lines, key+"narrowed from "+info.Uses[n].(*check.Var).Type.String())
		}
		if call := info.Calls[n]; call != nil {
			on := "no receiver"
			if call.Receiver != nil {
				on = "on its receiver"
			} else if call.Func != nil && call.Func.Receiver != nil {
				on = "on this"
				if r, ok := call.Func.Receiver.(*check.Named); ok && r.Decl.Name == "Raise" {
					on = "on the raise scope"
				}
			}
			var args []string
			for _, as := range call.Args {
				args = append(args, fmt.Sprint(len(as)))
			}
			if call.Func == nil {
				lines = append(lines, key+"calls a value, arguments per parameter ["+strings.Join(args, " ")+"]")
			} else {
				with := ""
				if len(call.TypeArgs) > 0 {
					var ts []string
					for _, t := range call.TypeArgs {
						ts = append(ts, t.String())
					}
					with = " with <" + strings.Join(ts, ", ") + ">"
				}
				lines = append(lines, key+"calls "+object(call.Func)+with+", "+on+", arguments per parameter ["+strings.Join(args, " ")+"]")
			}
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
		if t, ok := info.Fails[n]; ok {
			lines = append(lines, key+"fails with "+t.String())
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
		return []string{"", "", "method ", "constructor ", "copy ", "toString ", ""}[o.Kind] + check.Describe(o)
	case *check.TypeDecl:
		return "type " + o.Name
	}
	return ""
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

// panicked holds the sources the Kogo parser panics on: a difference,
// not a skip, since the parsers' comparison is not handed every source
// this one reads.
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
	all := slices.Concat(in.prelude, in.ext, in.program)
	if i := slices.IndexFunc(all, func(s source) bool { return panicked[s] }); i >= 0 {
		return []string{"the Kogo parser panics on " + all[i].Name}, 0, 0, 0, ""
	}
	if !ok1 || !ok2 || !ok3 || kcore == nil {
		return nil, 0, 0, 0, "the Kogo parser refuses it"
	}
	info, goErrs := check.CheckWith(pre, ext, program, in.sigs)
	// A database that refuses the program's SQL leaves every literal
	// an error and no fact to compare: the comparison would pass empty.
	if i := slices.IndexFunc(goErrs, func(e *syntax.Error) bool { return e.Code == "sql-rejected" }); in.sigs != nil && i >= 0 {
		e := goErrs[i]
		return []string{fmt.Sprintf("the database of $KOGO_CHECK_DATABASE does not answer the program's SQL, as at %s:%d:%d: %s; look at its search_path and the role's grants", e.File, e.Line, e.Column, e.Message)}, 0, 0, 0, ""
	}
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
	keepErr := func(e *syntax.Error) bool {
		return keep(e.File, e.Line, e.Column, e.Code) && !later(e.Message)
	}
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
		checked = kg.CheckWith(*kcore, kpre, kext, kprogram, in.sigs != nil)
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
		if t, ok := info.Envs[f]; ok { // tests.go's table, keyed by the file
			want = append(want, fmt.Sprintf("%d Environment env: %s", f.Env.At().Offset, t))
		}
		want = append(want, lists(info, f)...)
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

// lists writes a line for each entry of the application's tables,
// APIs, Queues, Works and Commands, and for each operation and
// command, as the Kogo's dump.kg writes them: what slice 5 covers.
// What the statements reach is slice 6's.
func lists(info *check.Info, f *syntax.File) []string {
	ty := func(t check.Type) string {
		if t == nil {
			return "-"
		}
		return t.String()
	}
	fn := func(f *check.Func) string {
		if f == nil {
			return "-"
		}
		return f.Name
	}
	decls := func(ds []*check.TypeDecl) string {
		var out []string
		for _, d := range ds {
			out = append(out, d.Pkg+"."+d.Name)
		}
		return strings.Join(out, " ")
	}
	done := func(r check.Reached, set bool) string {
		if !set {
			return ""
		}
		var asks []string
		for _, k := range slices.Sorted(maps.Keys(r.Asks)) {
			asks = append(asks, fmt.Sprintf("%s=%t", k, r.Asks[k]))
		}
		return fmt.Sprintf(", asks [%s], acts [%s]", strings.Join(asks, " "), strings.Join(r.Acts, " "))
	}
	var out []string
	for _, d := range f.APIs {
		a := info.APIs[d]
		if a == nil {
			continue
		}
		out = append(out, fmt.Sprintf("%d API api %s: env %s, check %s, types [%s], pkg %s", d.Offset, d.Name, ty(a.Env), fn(a.Check), decls(a.Types), a.Pkg))
		for _, op := range a.Ops {
			set := op.Reached.Asks != nil
			out = append(out, fmt.Sprintf("%d API op %s: gate %s, tx %t, serializable %t, given %s, input %s, answer %s%s%s", d.Offset, op.Func.Name, fn(op.Gate), op.Tx, op.Serializable, ty(op.Given), ty(op.Input), ty(op.Answer), done(op.Reached, set), done(op.GateReached, set && op.Gate != nil)))
		}
	}
	for _, d := range f.Queues {
		q := info.Queues[d]
		if q == nil {
			continue
		}
		var funcs []string
		for w, g := range q.Funcs {
			funcs = append(funcs, w+"="+g.Name)
		}
		slices.Sort(funcs)
		r := check.Reached{Asks: q.Asks, Acts: q.Acts}
		out = append(out, fmt.Sprintf("%d Queue queue: env %s, row %s, value %s, prepared %s, result %s, attempts %d, soonest %s, serializable %t, pkg %s, funcs [%s]%s", d.Offset, ty(q.Env), ty(q.Row), ty(q.Value), ty(q.Prepared), ty(q.Result), q.Attempts, q.Soonest, q.Serializable, q.Pkg, strings.Join(funcs, " "), done(r, q.Asks != nil)))
	}
	for _, d := range f.Works {
		l := info.Works[d]
		if l == nil {
			continue
		}
		var names []string
		for _, q := range l.Queues {
			names = append(names, q.Name)
		}
		out = append(out, fmt.Sprintf("%d Work work: env %s, alert %s, queues [%s]", d.Offset, ty(l.Env), fn(l.Alert), strings.Join(names, " ")))
	}
	for _, d := range f.Cmds {
		l := info.Commands[d]
		if l == nil {
			continue
		}
		out = append(out, fmt.Sprintf("%d Commands commands: env %s, enums [%s], pkg %s", d.Offset, ty(l.Env), decls(l.Enums), l.Pkg))
		for _, cmd := range l.Commands {
			out = append(out, fmt.Sprintf("%d Commands command %s: input %s%s", d.Offset, cmd.Func.Name, ty(cmd.Input), done(cmd.Reached, cmd.Reached.Asks != nil)))
		}
	}
	return out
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
	for _, g := range []string{"case", "examples/", "kotlin/", "selfhost", "testdata/", "cusoon2's"} {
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
