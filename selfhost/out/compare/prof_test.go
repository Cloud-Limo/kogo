//go:build selfhost

package compare

import (
	"os"
	"testing"
	"time"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/prelude/kogo/text"
	kg "github.com/Cloud-Limo/kogo/selfhost/out/internal/selfhost/syntax"
	"github.com/Cloud-Limo/kogo/syntax"
)

// TestKogoOnly loops the Kogo parser alone (or the Go one with
// $PROF_GO) for a profile with nothing else in it.
func TestKogoOnly(t *testing.T) {
	files := kgFiles(t, extra()...)
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		for _, f := range files {
			if os.Getenv("PROF_GO") != "" {
				syntax.Parse(f.name, f.src)
			} else if _, left := kg.Parse(f.name, text.Utf8_fun(string(f.src))).(kogo.Either_Left[kg.Error]); left {
				t.Fatal(f.name)
			}
		}
	}
}
