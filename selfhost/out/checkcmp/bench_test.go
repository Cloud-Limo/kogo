//go:build selfhost

// Scratch for DEV-1837, not for main: times both checkers, and both
// parser-and-checker pairs, on cusoon2's port, as the median of
// $KOGO_BENCH_N runs each. KOGO_BENCH_ONLY=kogo|go|kogowhole|gowhole
// runs one of them alone, for a profile.
package checkcmp

import (
	"context"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Cloud-Limo/kogo/check"
	kg "github.com/Cloud-Limo/kogo/selfhost/out/internal/selfhost/check"
	kgsyntax "github.com/Cloud-Limo/kogo/selfhost/out/internal/selfhost/syntax"
	"github.com/Cloud-Limo/kogo/sqlpass"
	"github.com/Cloud-Limo/kogo/syntax"
)

func median(ds []time.Duration) time.Duration {
	slices.Sort(ds)
	return ds[len(ds)/2]
}

func TestBench(t *testing.T) {
	dir := os.Getenv("KOGO_CHECK_PORT")
	if dir == "" {
		t.Skip("no port")
	}
	n, _ := strconv.Atoi(os.Getenv("KOGO_BENCH_N"))
	if n == 0 {
		n = 5
	}
	only := os.Getenv("KOGO_BENCH_ONLY")
	pre := thePrelude(t)
	ext := kgFiles(t, os.Getenv("KOGO_CHECK_EXT"), os.Getenv("KOGO_CHECK_EXT"))
	program := kgFiles(t, dir, dir)
	if os.Getenv("KOGO_BENCH_NOTESTS") != "" {
		program = slices.DeleteFunc(program, func(s source) bool { return strings.HasSuffix(s.Name, "_test.kg") })
	}
	var sigs check.Signatures
	var ksigs *func(kg.SqlAt) kg.Signed
	if url := os.Getenv("KOGO_CHECK_DATABASE"); url != "" {
		ctx := context.Background()
		db, err := sqlpass.Connect(ctx, url)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close(ctx)
		sigs = check.Signer(ctx, db)
		k := signer(ctx, db)
		ksigs = &k
	}
	gpre, _ := parseGo(pre)
	gext, _ := parseGo(ext)
	gprog, _ := parseGo(program)
	kpre, _ := parseKogo(pre)
	kext, _ := parseKogo(ext)
	kprog, _ := parseKogo(program)
	kcore := kg.Parsed("check/core.kg", core)
	runs := map[string]func(){
		"go": func() { check.CheckWith(gpre, gext, gprog, sigs) },
		"kogo": func() { kg.CheckWith(*kcore, kpre, kext, kprog, ksigs) },
		"gowhole": func() {
			var fs [3][]*syntax.File
			for i, srcs := range [][]source{pre, ext, program} {
				for _, s := range srcs {
					f, _ := syntax.Parse(s.Name, []byte(s.Text))
					fs[i] = append(fs[i], f)
				}
			}
			check.CheckWith(fs[0], fs[1], fs[2], sigs)
		},
		"kogowhole": func() {
			var fs [3][]kgsyntax.File
			for i, srcs := range [][]source{pre, ext, program} {
				for _, s := range srcs {
					fs[i] = append(fs[i], *kg.Parsed(s.Name, s.Text))
				}
			}
			c := kg.Parsed("check/core.kg", core)
			kg.CheckWith(*c, fs[0], fs[1], fs[2], ksigs)
		},
		"goparse": func() {
			for _, srcs := range [][]source{pre, ext, program} {
				for _, s := range srcs {
					syntax.Parse(s.Name, []byte(s.Text))
				}
			}
		},
		"kogoparse": func() {
			for _, srcs := range [][]source{pre, ext, program} {
				for _, s := range srcs {
					kg.Parsed(s.Name, s.Text)
				}
			}
			kg.Parsed("check/core.kg", core)
		},
	}
	names := []string{"go", "kogo", "goparse", "kogoparse", "gowhole", "kogowhole"}
	if only != "" {
		names = strings.Split(only, ",")
	}
	for _, name := range names {
		run := runs[name]
		run() // warm
		var ds []time.Duration
		var ms0, ms1 runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&ms0)
		for range n {
			s := time.Now()
			run()
			ds = append(ds, time.Since(s))
		}
		runtime.ReadMemStats(&ms1)
		t.Logf("BENCH %-10s median %6.1f ms of %d (min %6.1f) alloc %5.0f MB/run, %4.1f GCs/run, gc pause %.1f ms/run",
			name, float64(median(ds).Microseconds())/1000, n, float64(ds[0].Microseconds())/1000,
			float64(ms1.TotalAlloc-ms0.TotalAlloc)/1e6/float64(n), float64(ms1.NumGC-ms0.NumGC)/float64(n),
			float64(ms1.PauseTotalNs-ms0.PauseTotalNs)/1e6/float64(n))
	}
}
