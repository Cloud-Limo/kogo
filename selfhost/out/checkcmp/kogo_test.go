//go:build selfhost

package checkcmp

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Cloud-Limo/kogo/check"
	"github.com/Cloud-Limo/kogo/prelude"
	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/prelude/kogo/text"
	kc "github.com/Cloud-Limo/kogo/selfhost/out/internal/selfhost/check"
	kg "github.com/Cloud-Limo/kogo/selfhost/out/internal/selfhost/syntax"
	"github.com/Cloud-Limo/kogo/syntax"
)

// kogoParse parses each file with the parser in Kogo, for the slice.
func kogoParse(t testing.TB, paths ...string) []kg.File {
	var out []kg.File
	for _, p := range paths {
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		r, ok := kg.Parse(filepath.Base(p), text.Utf8_fun(string(src))).(kogo.Either_Right[kg.File])
		if !ok {
			t.Fatalf("%s does not parse", p)
		}
		out = append(out, r.Value)
	}
	return out
}

// inputs gives the prelude, as the Go checker reads it with its core
// first, and the program: selfhost/syntax's four files.
func inputs(t testing.TB) (pre, program []kg.File) {
	pres := []string{filepath.Join(root, "check", "core.kg")}
	entries, _ := os.ReadDir(filepath.Join(root, "prelude"))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".kg") {
			pres = append(pres, filepath.Join(root, "prelude", e.Name()))
		}
	}
	prog, _ := filepath.Glob(filepath.Join(root, "selfhost", "syntax", "*.kg"))
	return kogoParse(t, pres...), kogoParse(t, prog...)
}

const rounds = 20

// TestSameFacts holds the slice's facts against the Go checker's for
// the same nodes, and counts the Go's the slice does not record.
func TestSameFacts(t *testing.T) {
	pre, program := inputs(t)
	got := map[string]string{}
	for _, l := range kc.Lines(kc.Check(pre, program)) {
		f := strings.SplitN(l, " ", 4)
		got[strings.Join(f[:3], " ")] = f[3]
	}
	gpre, _ := prelude.Files()
	files := input(t)
	info, _ := check.Check(gpre, files, nil)
	want := goFacts(info, files)
	agree, differ, missing, extra := 0, 0, 0, 0
	kinds := map[string][3]int{}
	var diffs []string
	for k, w := range want {
		kind := strings.Fields(k)[2]
		c := kinds[kind]
		g, ok := got[k]
		switch {
		case !ok:
			missing++
			c[2]++
		case g == w:
			agree++
			c[0]++
		default:
			differ++
			c[1]++
			diffs = append(diffs, k+": Go "+w+", Kogo "+g)
		}
		kinds[kind] = c
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			extra++
		}
	}
	// The slice is a sketch: it is held to the share it reached, 97%,
	// so that a change that breaks what it covers shows.
	if float64(agree) < 0.97*float64(len(want)) {
		t.Errorf("the slice agrees on %d of the Go's %d types, under 97%%", agree, len(want))
	}
	slices.Sort(diffs)
	os.WriteFile(filepath.Join(os.TempDir(), "checkcmp-diffs.txt"), []byte(strings.Join(diffs, "\n")+"\n"), 0o644)
	t.Logf("Go records %d types on the program's nodes: the slice agrees on %d, differs on %d, records none for %d; it records %d the Go does not", len(want), agree, differ, missing, extra)
	var ks []string
	for k := range kinds {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	for _, k := range ks {
		c := kinds[k]
		t.Logf("  %-10s agree %5d  differ %4d  none %4d", k, c[0], c[1], c[2])
	}
}

// TestSpeed times the slice and the Go checker on the same trees,
// each parsed before the clock starts, the least of rounds runs each.
func TestSpeed(t *testing.T) {
	pre, program := inputs(t)
	gpre, _ := prelude.Files()
	files := input(t)
	best := func(f func()) time.Duration {
		least := time.Duration(1 << 62)
		for range rounds {
			start := time.Now()
			f()
			least = min(least, time.Since(start))
		}
		return least
	}
	goTime := best(func() { check.Check(gpre, files, nil) })
	kogoTime := best(func() { kc.Check(pre, program) })
	t.Logf("the least of %d rounds:\n  Go checker:  %v\n  Kogo slice:  %v (%.1f times Go's)", rounds, goTime, kogoTime, float64(kogoTime)/float64(goTime))
}

// TestKogoOnly runs the slice alone, for a profile.
func TestKogoOnly(t *testing.T) {
	pre, program := inputs(t)
	for range 100 {
		kc.Check(pre, program)
	}
}

// kgUnder gives the .kg files under dir, tests' files left out as
// kogo check leaves them.
func kgUnder(dir string) []string {
	var out []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".kg") && !strings.HasSuffix(p, "_test.kg") {
			out = append(out, p)
		}
		return nil
	})
	return out
}

func goParse(t testing.TB, paths []string) []*syntax.File {
	var fs []*syntax.File
	for _, n := range paths {
		src, err := os.ReadFile(n)
		if err != nil {
			t.Fatal(err)
		}
		f, err := syntax.Parse(filepath.Base(n), src)
		if err != nil {
			t.Fatal(err)
		}
		fs = append(fs, f)
	}
	return fs
}

// TestPort does TestSameFacts' and TestSpeed's work on cusoon2's port,
// under $KOGO_CHECK_PORT (its kogo directory): the Go checker with no
// database, so that each sql literal is refused and its call's type
// unknown, and the slice, which reads no sql.
func TestPort(t *testing.T) {
	dir := os.Getenv("KOGO_CHECK_PORT")
	if dir == "" {
		t.Skip("no $KOGO_CHECK_PORT")
	}
	ext, prog := kgUnder(filepath.Join(dir, "go")), kgUnder(filepath.Join(dir, "port"))
	pre, _ := inputs(t)
	kpre := append(pre, kogoParse(t, ext...)...)
	kprog := kogoParse(t, prog...)
	gpre, _ := prelude.Files()
	gext, gprog := goParse(t, ext), goParse(t, prog)
	lines := 0
	for _, p := range prog {
		src, _ := os.ReadFile(p)
		lines += strings.Count(string(src), "\n")
	}
	info, errs := check.CheckWith(gpre, gext, gprog, nil)
	codes := map[string]int{}
	for _, e := range errs {
		codes[e.Code]++
	}
	t.Logf("the Go checker's errors with no database, by code: %v", codes)
	want := goFacts(info, gprog)
	got := map[string]string{}
	for _, l := range kc.Lines(kc.Check(kpre, kprog)) {
		f := strings.SplitN(l, " ", 4)
		got[strings.Join(f[:3], " ")] = f[3]
	}
	agree, differ, missing := 0, 0, 0
	for k, w := range want {
		g, ok := got[k]
		switch {
		case !ok:
			missing++
		case g == w:
			agree++
		default:
			differ++
		}
	}
	t.Logf("%d files, %d lines; the Go checker gives %d errors with no database; it records %d types: the slice agrees on %d, differs on %d, records none for %d",
		len(prog), lines, len(errs), len(want), agree, differ, missing)
	best := func(f func()) time.Duration {
		least := time.Duration(1 << 62)
		for range rounds {
			start := time.Now()
			f()
			least = min(least, time.Since(start))
		}
		return least
	}
	goTime := best(func() { check.CheckWith(gpre, gext, gprog, nil) })
	kogoTime := best(func() { kc.Check(kpre, kprog) })
	t.Logf("the least of %d rounds:\n  Go checker:  %v\n  Kogo slice:  %v (%.1f times Go's)", rounds, goTime, kogoTime, float64(kogoTime)/float64(goTime))
}
