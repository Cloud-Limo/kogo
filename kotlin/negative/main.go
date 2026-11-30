// Command negative feeds Kotlin's own refused test files to kogo check
// and fails on one it passes that kotlinc refuses (kotlin/README.md).
//
//	negative <kogo binary> <kotlin clone> <work dir>
//
// Each .kt under sources is a program of its own: its markers
// stripped, `package kt` added to a part with no package line. One
// kogo check refuses whole is reduced (reduce) until it passes or no
// line that carried a marker is left. What passes, whole or reduced,
// kotlinc compiles; it fails the run when kotlinc refuses it and
// allowed does not name it. The clone is only read, never run.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// sources are the directories of Kotlin's diagnostic tests, in the
// clone, whose files are written to fail.
var sources = []string{
	"compiler/testData/diagnostics/tests",
	"compiler/testData/diagnostics/testsWithStdLib",
	"compiler/testData/diagnostics/testsWithAnyBackend",
	"compiler/tests-spec/testData/diagnostics",
}

// allowed are the files, by their path in the clone, that kogo check
// passes and kotlinc refuses and that are kept on purpose: each with
// its reason.
var allowed = map[string]string{}

// A file of several modules is skipped. Other directives, which change
// the language, the options or the target, are ignored: kotlinc with
// no flags still decides the file.
var module = set("MODULE", "DEPENDS_ON")

var (
	directive = regexp.MustCompile(`(?m)^// ?!?([A-Z][A-Z0-9_]+)\b(.*)$`)
	filePart  = regexp.MustCompile(`(?m)^// ?FILE: ?(\S+).*$`)
	// <!NAME!>, <!A, B!>, <!NAME("arg", ...)!>: an opening marker ends
	// at the first !> after its name; <!> closes one.
	marker  = regexp.MustCompile(`<![A-Z][A-Z0-9_]*.*?!>`)
	pkg     = regexp.MustCompile(`(?m)^\s*package\s`)
	code    = regexp.MustCompile(`(?m)^\s*[^/\s]`)
	closer  = regexp.MustCompile(`^\s*[})\]]`)
	kotlinc = regexp.MustCompile(`(?m)^.*: error: .*$`)
)

func set(names ...string) map[string]bool {
	m := map[string]bool{}
	for _, n := range names {
		m[n] = true
	}
	return m
}

// skip says why a file is not a program to feed to kogo check, or ""
// when it is one.
func skip(text string) string {
	names, till := map[string]bool{}, ""
	for _, m := range directive.FindAllStringSubmatch(text, -1) {
		names[m[1]] = true
		if m[1] == "RUN_PIPELINE_TILL" {
			till = strings.Trim(m[2], " :")
		}
	}
	for n := range names {
		if module[n] {
			return "several modules"
		}
	}
	if !strings.Contains(text, "<!") {
		return "no marker"
	}
	// The spec's tests carry no RUN_PIPELINE_TILL: their header says
	// which expect an error.
	if till == "" && strings.Contains(text, "SPEC TEST (NEGATIVE)") {
		till = "FRONTEND"
	}
	if till != "FRONTEND" {
		return "no error expected (pipeline runs past the frontend)"
	}
	return ""
}

func strip(text string) string {
	return strings.ReplaceAll(marker.ReplaceAllString(text, ""), "<!>", "")
}

type part struct{ name, body string }

// parts are the file's parts by // FILE:, or nil when they don't split
// cleanly: a part not .kt, code before the first, or a name twice.
func parts(text string) []part {
	found := filePart.FindAllStringSubmatchIndex(text, -1)
	if found == nil {
		return []part{{"main.kt", text}}
	}
	if code.MatchString(text[:found[0][0]]) {
		return nil
	}
	var out []part
	seen := map[string]bool{}
	for i, m := range found {
		end := len(text)
		if i+1 < len(found) {
			end = found[i+1][0]
		}
		name := text[m[2]:m[3]]
		base := filepath.Base(name)
		if !strings.HasSuffix(name, ".kt") || seen[base] {
			return nil
		}
		seen[base] = true
		out = append(out, part{base, text[m[1]:end]})
	}
	return out
}

// A line of a program: id is its line among all the file's parts, -1
// for a package line added.
type line struct {
	id   int
	text string
}

func indent(s string) int {
	col := 0
	for _, r := range s {
		switch r {
		case ' ':
			col++
		case '\t':
			col = (col/4 + 1) * 4
		default:
			return col
		}
	}
	return col
}

// unit is the ids of the lines around lines[i] that go together by
// indentation: the line, the lines indented under it, and a closing
// line or a .call that continues it. A closing line belongs to the
// statement it closes.
func unit(lines []line, i int) map[int]bool {
	blank := func(k int) bool { return strings.TrimSpace(lines[k].text) == "" }
	cont := func(k int) bool {
		return closer.MatchString(lines[k].text) || strings.HasPrefix(strings.TrimLeft(lines[k].text, " \t"), ".")
	}
	s := i
	for s > 0 && cont(s) && !blank(s) {
		k := s - 1
		for k > 0 && (blank(k) || indent(lines[k].text) > indent(lines[s].text)) {
			k--
		}
		s = k
	}
	ind := indent(lines[s].text)
	under := func(e int) int {
		for e < len(lines) && (blank(e) || indent(lines[e].text) > ind) {
			e++
		}
		return e
	}
	e := under(s + 1)
	for e < len(lines) && indent(lines[e].text) == ind && cont(e) {
		e = under(e + 1)
	}
	ids := map[int]bool{}
	for k := s; k < e; k++ {
		ids[lines[k].id] = true
	}
	return ids
}

// A file is one test file and what became of it.
type file struct {
	rel     string // its path in the clone
	verdict string // "whole" or "reduced" when kogo check passes it, else why not
	kotlinc string // kotlinc's first error on what passed, "" when it compiles
	dir     string // where what passed was written
}

// check runs kogo check on the program in dir and returns its exit
// code and its errors.
func check(kogo, dir string) (int, []map[string]any, string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var out, errs bytes.Buffer
	cmd := exec.CommandContext(ctx, kogo, "check", dir)
	cmd.Stdout, cmd.Stderr = &out, &errs
	err := cmd.Run()
	rc := 0
	if err != nil {
		rc = -1
		if x, ok := err.(*exec.ExitError); ok {
			rc = x.ExitCode()
		}
	}
	var found []map[string]any
	for _, l := range strings.Split(out.String(), "\n") {
		var e map[string]any
		if json.Unmarshal([]byte(l), &e) == nil {
			found = append(found, e)
		}
	}
	return rc, found, strings.TrimSpace(errs.String())
}

// reduce feeds the file's program to kogo check, whole and then, for
// each error, without the unit the error lies in, until it passes or
// no line that carried a marker is left. A Kotlin test file is mostly
// refused at its first class or annotation, which hides the rest.
func reduce(kogo string, f *file, ps []part) {
	var files [][]line
	marked, keep, id := map[int]bool{}, map[int]bool{}, 0
	for _, p := range ps {
		var ls []line
		if !pkg.MatchString(p.body) {
			ls = append(ls, line{-1, "package kt"})
		}
		for _, l := range strings.Split(p.body, "\n") {
			if strings.Contains(l, "<!") && !strings.HasPrefix(strings.TrimLeft(l, " \t"), "//") {
				marked[id] = true
			}
			ls = append(ls, line{id, strip(l)})
			keep[id] = true
			id++
		}
		files = append(files, ls)
	}
	left := func() bool {
		for k := range marked {
			if keep[k] {
				return true
			}
		}
		return false
	}
	f.verdict = "stopped: cap"
	for round := 0; round < 400; round++ {
		if round > 0 && !left() {
			f.verdict = "stopped: no marked line left"
			return
		}
		os.RemoveAll(f.dir)
		os.MkdirAll(f.dir, 0o755)
		shown := map[string][]line{}
		written := map[string][]line{}
		for i, ls := range files {
			path := filepath.Join(f.dir, strings.TrimSuffix(ps[i].name, ".kt")+".kg")
			var s []line
			var b strings.Builder
			for _, l := range ls {
				if l.id < 0 || keep[l.id] {
					s = append(s, l)
					b.WriteString(l.text + "\n")
				}
			}
			os.WriteFile(path, []byte(b.String()), 0o644)
			shown[path], written[path] = s, ls
		}
		rc, errs, stderr := check(kogo, f.dir)
		if rc == 0 {
			f.verdict = "reduced"
			if round == 0 {
				f.verdict = "whole"
			}
			return
		}
		if rc != 1 {
			f.verdict = fmt.Sprintf("kogo check exit %d: %.100s", rc, stderr)
			return
		}
		drop := map[int]bool{}
		for _, e := range errs {
			path, _ := e["file"].(string)
			s, ok := shown[path]
			n, _ := e["line"].(float64)
			if !ok || n < 1 || int(n) > len(s) || s[int(n)-1].id < 0 {
				continue
			}
			var live []line
			for _, l := range written[path] {
				if l.id >= 0 && keep[l.id] {
					live = append(live, l)
				}
			}
			k := slices.IndexFunc(live, func(l line) bool { return l.id == s[int(n)-1].id })
			maps.Copy(drop, unit(live, k))
		}
		dropped := false
		for k := range drop {
			dropped = dropped || keep[k]
			delete(keep, k)
		}
		if !dropped {
			f.verdict = "stopped: an error not placed"
			return
		}
	}
}

// compile gives what passed in f.dir to kotlinc, under .kt names, and
// sets f.kotlinc to its first error when it refuses it.
func compile(f *file) error {
	src, out := f.dir+".kt", f.dir+".classes"
	os.RemoveAll(src)
	os.RemoveAll(out)
	os.MkdirAll(src, 0o755)
	kgs, _ := filepath.Glob(filepath.Join(f.dir, "*.kg"))
	args := []string{"-nowarn", "-d", out}
	for _, kg := range kgs {
		b, _ := os.ReadFile(kg)
		kt := filepath.Join(src, strings.TrimSuffix(filepath.Base(kg), ".kg")+".kt")
		os.WriteFile(kt, b, 0o644)
		args = append(args, kt)
	}
	msg, err := exec.Command("kotlinc", args...).CombinedOutput()
	if err == nil {
		return nil
	}
	if first := kotlinc.Find(msg); first != nil {
		f.kotlinc = string(first)
		return nil
	}
	return fmt.Errorf("%s: kotlinc failed with no error line: %v\n%s", f.rel, err, msg)
}

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: negative <kogo binary> <kotlin clone> <work dir>")
		os.Exit(2)
	}
	kogo, clone, work := os.Args[1], os.Args[2], os.Args[3]
	read := 0
	skipped := map[string]int{}
	var files []*file
	var texts [][]part
	for _, src := range sources {
		err := filepath.WalkDir(filepath.Join(clone, src), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(clone, path)
			if strings.HasSuffix(path, ".kts") {
				read++
				skipped["script (.kts)"]++
				return nil
			}
			if !strings.HasSuffix(path, ".kt") {
				return nil
			}
			read++
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			text := strings.ToValidUTF8(string(b), "�")
			ps := parts(text)
			why := skip(text)
			if why == "" && ps == nil {
				why = "FILE parts that don't split cleanly"
			}
			if why != "" {
				skipped[why]++
				return nil
			}
			f := &file{rel: rel, dir: filepath.Join(work, fmt.Sprint(len(files)+1))}
			files, texts = append(files, f), append(texts, ps)
			return nil
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}

	// kogo check on all CPUs; kotlinc, a JVM a call, on half of them.
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failed []error
	jobs, jvm := make(chan int), make(chan bool, max(1, runtime.NumCPU()/2))
	for range runtime.NumCPU() {
		wg.Go(func() {
			for i := range jobs {
				f := files[i]
				if reduce(kogo, f, texts[i]); f.verdict != "whole" && f.verdict != "reduced" {
					os.RemoveAll(f.dir)
					continue
				}
				jvm <- true
				err := compile(f)
				<-jvm
				if err != nil {
					mu.Lock()
					failed = append(failed, err)
					mu.Unlock()
				}
			}
		})
	}
	for i := range files {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	fmt.Printf("Kotlin's refused test files under %s: %d read\n", strings.Join(sources, ", "), read)
	keys := slices.Sorted(maps.Keys(skipped))
	slices.SortStableFunc(keys, func(a, b string) int { return skipped[b] - skipped[a] })
	var by []string
	for _, k := range keys {
		by = append(by, fmt.Sprintf("%s %d", k, skipped[k]))
	}
	var whole, reduced, refWhole, refReduced int
	for _, f := range files {
		switch {
		case f.verdict == "whole" && f.kotlinc != "":
			refWhole++
			fallthrough
		case f.verdict == "whole":
			whole++
		case f.verdict == "reduced" && f.kotlinc != "":
			refReduced++
			fallthrough
		case f.verdict == "reduced":
			reduced++
		}
	}
	fmt.Printf("%d kept; kogo check passes %d whole, %d reduced; kotlinc refuses %d whole, %d reduced\n  skipped: %s\n",
		len(files), whole, reduced, refWhole, refReduced, strings.Join(by, ", "))
	for _, f := range files {
		if strings.HasPrefix(f.verdict, "kogo check exit") {
			failed = append(failed, fmt.Errorf("%s: %s: kogo check must exit 0 or 1: mend it", f.rel, f.verdict))
		}
	}

	seen := map[string]bool{}
	for _, f := range files {
		if f.kotlinc == "" {
			continue
		}
		seen[f.rel] = true
		if why, ok := allowed[f.rel]; ok {
			fmt.Printf("allowed: %s (%s): %s\n", f.rel, f.verdict, why)
			continue
		}
		failed = append(failed, fmt.Errorf("%s: kogo check passes it %s, as %s, and kotlinc refuses it: %s; refuse it in the checker, or list it in allowed with its reason",
			f.rel, f.verdict, f.dir, strings.TrimPrefix(f.kotlinc, f.dir+".kt/")))
	}
	for _, rel := range slices.Sorted(maps.Keys(allowed)) {
		if !seen[rel] {
			failed = append(failed, fmt.Errorf("%s: allowed, but kogo check refuses it or kotlinc passes it: remove it from allowed", rel))
		}
	}
	for _, err := range failed {
		fmt.Fprintln(os.Stderr, err)
	}
	if len(failed) > 0 {
		fmt.Fprintf(os.Stderr, "negative: %d to change, each as its line says (allowed is in kotlin/negative/main.go)\n", len(failed))
		os.Exit(1)
	}
}
