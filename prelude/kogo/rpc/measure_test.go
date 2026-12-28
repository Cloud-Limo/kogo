package rpc

// DEV-2389's sketch: what a body costs the reader in memory, by its
// shape and size. Not for merging: it measures and asserts nothing.
// Run: KOGO_MEASURE=1 go test -count=1 -run 'TestMeasure' -v ./prelude/kogo/rpc/

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Cloud-Limo/kogo/internal/testdb"
)

type photoInput struct {
	_        struct{} `kogo:"PhotoInput"`
	Operator string   `kogo:"operator"`
	Number   string   `kogo:"number"`
	Owes     int64    `kogo:"owes"`
	Photo    *string  `kogo:"photo"`
}

func fill(unit string, n int) string { return strings.Repeat(unit, n/len(unit)) }

func shapes(n int) map[string]string {
	photo := `{"operator":"acme","number":"1","owes":1,"photo":"`
	return map[string]string{
		"objs  [{},{},…]":     "[" + fill("{},", n-4) + "{}]",
		"nums  [0,0,…]":       "[" + fill("0,", n-3) + "0]",
		"nest  [[[[…]]]]":     strings.Repeat("[", n/2) + strings.Repeat("]", n/2),
		"photo one long text": photo + strings.Repeat("A", n-len(photo)-2) + `"}`,
	}
}

// measure runs f once and gives what it allocated in all, and what was
// still held when it returned (after a collection), in bytes.
func measure(f func() any) (total, held uint64) {
	var a, b runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&a)
	kept := f()
	runtime.ReadMemStats(&b)
	total = b.TotalAlloc - a.TotalAlloc
	runtime.GC()
	runtime.ReadMemStats(&b)
	held = b.HeapAlloc - min(a.HeapAlloc, b.HeapAlloc)
	runtime.KeepAlive(kept)
	return
}

// walk reads body's tokens and keeps none: the least a reader that
// checks the type as it reads could hold.
func walk(body []byte) any {
	d := json.NewDecoder(bytes.NewReader(body))
	d.UseNumber()
	for {
		if _, err := d.Token(); err != nil {
			return err
		}
	}
}

// walkText is walk with encoding/json/jsontext.
func walkText(body []byte) any {
	d := jsontext.NewDecoder(bytes.NewReader(body))
	for {
		if _, err := d.ReadToken(); err != nil {
			return err
		}
	}
}

func TestMeasureReader(t *testing.T) {
	if os.Getenv("KOGO_MEASURE") == "" {
		t.Skip("set KOGO_MEASURE=1")
	}
	r := newReader(nil)
	for _, n := range []int{64 << 10, 1 << 20} {
		for name, text := range shapes(n) {
			body := []byte(text)
			total, held := measure(func() any { j, _ := decode(bytes.NewReader(body), "the input"); return j })
			typedTotal, _ := measure(func() any {
				v, err := r.readBody(reflect.TypeFor[photoInput](), bytes.NewReader(body))
				return []any{v, err}
			})
			walked, _ := measure(func() any { return walk(body) })
			walkedText, _ := measure(func() any { return walkText(body) })
			x := func(b uint64) string { return fmt.Sprintf("%5.1fx", float64(b)/float64(len(body))) }
			t.Logf("%8d bytes %-20s tree: allocated %s held %s | readBody allocated %s | Token walk allocated %s | jsontext walk allocated %s",
				len(body), name, x(total), x(held), x(typedTotal), x(walked), x(walkedText))
		}
	}
}

func hwm() (hwm, rss int) {
	status, _ := os.ReadFile("/proc/self/status")
	for _, l := range strings.Split(string(status), "\n") {
		fmt.Sscanf(l, "VmHWM: %d kB", &hwm)
		fmt.Sscanf(l, "VmRSS: %d kB", &rss)
	}
	return hwm / 1024, rss / 1024
}

// The process's peak memory with KOGO_MEASURE_N requests in flight, each
// of KOGO_MEASURE_BYTES of KOGO_MEASURE_SHAPE, sent for KOGO_MEASURE_SECONDS.
// One process a row, since VmHWM never falls.
func TestMeasureHandler(t *testing.T) {
	if os.Getenv("KOGO_MEASURE") == "" {
		t.Skip("set KOGO_MEASURE=1")
	}
	var n, size, seconds int
	fmt.Sscan(cmp.Or(os.Getenv("KOGO_MEASURE_N"), "20"), &n)
	fmt.Sscan(cmp.Or(os.Getenv("KOGO_MEASURE_BYTES"), "1048576"), &size)
	fmt.Sscan(cmp.Or(os.Getenv("KOGO_MEASURE_SECONDS"), "3"), &seconds)
	shape := cmp.Or(os.Getenv("KOGO_MEASURE_SHAPE"), "objs")
	header := os.Getenv("KOGO_MEASURE_CHECK") // "refuse": the list's check refuses
	t.Setenv("DATABASE_URL", cmp.Or(os.Getenv("KOGO_TEST_DATABASE_URL"), "postgres://kogo:kogo@127.0.0.1/kogo_test"))
	pool, drop := testdb.Open(context.Background(), "../../../testdata/schema.sql")
	defer drop()
	h := NewHandler(table, pool, env{&sync.WaitGroup{}, &atomic.Int32{}, &atomic.Int32{}, &sync.Map{}, nobody()}, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	h.MaxBody = 1 << 20
	var body string
	for name, text := range shapes(size) {
		if strings.HasPrefix(name, shape) {
			body = text
		}
	}
	idleHwm, _ := hwm()
	var wg sync.WaitGroup
	var served atomic.Int32
	answers := sync.Map{}
	end := time.Now().Add(time.Duration(seconds) * time.Second)
	for range n {
		wg.Go(func() {
			for time.Now().Before(end) {
				w := httptest.NewRecorder()
				r := httptest.NewRequest("POST", "/add", strings.NewReader(body))
				r.Header.Set("Content-Type", "application/json")
				if header == "refuse" {
					r.Header.Set("X-Check", "check forged")
				}
				h.ServeHTTP(w, r)
				served.Add(1)
				answers.Store(fmt.Sprintf("%d %.40s", w.Code, w.Body.String()), true)
			}
		})
	}
	wg.Wait()
	peak, rss := hwm()
	var said []string
	answers.Range(func(k, _ any) bool { said = append(said, k.(string)); return true })
	t.Logf("%d in flight, %d bytes of %s, check %q: idle VmHWM %d MB, peak VmHWM %d MB, VmRSS %d MB; %d served in %ds; answers %q",
		n, len(body), shape, header, idleHwm, peak, rss, served.Load(), seconds, said)
}

type listInput struct {
	_     struct{} `kogo:"ListInput"`
	Names []string `kogo:"names"`
	Tips  []*int32 `kogo:"tips"`
}

// What the reader holds of a body that is of its type, where the type
// is a list of short values: the most a typed read can be made to keep.
func TestMeasureTyped(t *testing.T) {
	if os.Getenv("KOGO_MEASURE") == "" {
		t.Skip("set KOGO_MEASURE=1")
	}
	n := 1 << 20
	for name, text := range map[string]string{
		`names ["","",…]`:     `{"names":[` + fill(`"",`, n-30) + `""],"tips":[]}`,
		`tips  [null,null,…]`: `{"names":[],"tips":[` + fill(`null,`, n-30) + `null]}`,
		`tips  [0,0,…]`:       `{"names":[],"tips":[` + fill(`0,`, n-30) + `0]}`,
	} {
		body := []byte(text)
		total, held := measure(func() any {
			v, err := newReader(nil).readBody(reflect.TypeFor[listInput](), bytes.NewReader(body))
			if err != nil {
				t.Error(err)
			}
			return v.Interface()
		})
		t.Logf("%8d bytes %-22s readBody: allocated %5.1fx held %5.1fx", len(body), name, float64(total)/float64(len(body)), float64(held)/float64(len(body)))
	}
}
