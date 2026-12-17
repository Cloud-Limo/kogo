package scan_test

import (
	"testing"

	"github.com/Cloud-Limo/kogo/x/internal/kgtest"
)

// A Utf8's byte is an Int (scan.kg), so the likeliest mistake with
// one, reading it as a character, is refused; two Utf8 compare.
func TestUtf8Byte(t *testing.T) {
	head := "import kogox.scan.Utf8\nimport kogox.scan.utf8\n"
	kgtest.Passes(t, head+"fun f(src: Utf8, off: Int): Boolean = src[off] == 47 && src == utf8(\"/\")")
	kgtest.Refused(t, [][3]string{
		{head + "fun f(src: Utf8, off: Int): Boolean = src[off].‸isLetter()", "unknown-name", "an Int has no function isLetter"},
		{head + "fun f(src: Utf8, off: Int): Boolean = src[off] ‸== '/'", "type-mismatch", "== compares an Int with a Char, which are never equal"},
	})
}
