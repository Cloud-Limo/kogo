//go:build selfhost

package checkcmp

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Cloud-Limo/kogo/check"
	"github.com/Cloud-Limo/kogo/prelude"
	"github.com/Cloud-Limo/kogo/syntax"
)

const root = "../../.."

func input(t testing.TB) []*syntax.File {
	names, _ := filepath.Glob(filepath.Join(root, "selfhost", "syntax", "*.kg"))
	var fs []*syntax.File
	for _, n := range names {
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

func TestGoOnly(t *testing.T) {
	pre, err := prelude.Files()
	if err != nil {
		t.Fatal(err)
	}
	files := input(t)
	least := time.Duration(1 << 62)
	var info *check.Info
	for range 100 {
		start := time.Now()
		i, errs := check.Check(pre, files, nil)
		least = min(least, time.Since(start))
		if len(errs) > 0 {
			t.Fatal(errs[0])
		}
		info = i
	}
	t.Logf("Go checker: %v, %d types", least, len(info.Types))
}

// goFacts gives each type the Go checker records for a node of the
// program's files, as "file offset Kind type", the Kind the node's Go
// type: the Kogo slice keys its facts by the same three.
func goFacts(info *check.Info, files []*syntax.File) map[string]string {
	out := map[string]string{}
	for i, f := range files {
		var walk func(v reflect.Value)
		walk = func(v reflect.Value) {
			switch v.Kind() {
			case reflect.Interface:
				if !v.IsNil() {
					walk(v.Elem())
				}
			case reflect.Pointer:
				if v.IsNil() {
					return
				}
				if n, ok := v.Interface().(syntax.Node); ok {
					if t, ok := info.Types[n]; ok {
						out[fmt.Sprintf("%d %d %s", i, n.At().Offset, v.Elem().Type().Name())] = t.String()
					}
				}
				walk(v.Elem())
			case reflect.Slice:
				for j := range v.Len() {
					walk(v.Index(j))
				}
			case reflect.Struct:
				for j := range v.NumField() {
					if v.Type().Field(j).IsExported() {
						walk(v.Field(j))
					}
				}
			}
		}
		walk(reflect.ValueOf(f))
	}
	return out
}

func TestGoFacts(t *testing.T) {
	pre, _ := prelude.Files()
	files := input(t)
	info, _ := check.Check(pre, files, nil)
	facts := goFacts(info, files)
	var lines []string
	for k, v := range facts {
		lines = append(lines, k+" "+v)
	}
	slices.Sort(lines)
	os.WriteFile(filepath.Join(os.TempDir(), "gofacts.txt"), []byte(strings.Join(lines, "\n")+"\n"), 0o644)
	t.Logf("%d facts of %d", len(facts), len(info.Types))
}
