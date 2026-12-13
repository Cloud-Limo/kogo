package check

import (
	"os"
	"strings"
	"testing"
)

// A Utf8's byte is an Int (prelude/text.kg), so the likeliest mistake
// with one, reading it as a character, is refused; two Utf8 compare.
func TestUtf8Byte(t *testing.T) {
	text, err := os.ReadFile("../prelude/text.kg")
	if err != nil {
		t.Fatal(err)
	}
	_, decls, _ := strings.Cut(string(text), "\npackage ")
	pkg := "\n---\npackage " + decls
	head := "import kogo.text.Utf8\nimport kogo.text.utf8\n"
	passes(t, head+"fun f(src: Utf8, off: Int): Boolean = src[off] == 47 && src == utf8(\"/\")"+pkg)
	refused(t, [][3]string{
		{head + "fun f(src: Utf8, off: Int): Boolean = src[off].‸isLetter()" + pkg, "unknown-name", "an Int has no function isLetter"},
		{head + "fun f(src: Utf8, off: Int): Boolean = src[off] ‸== '/'" + pkg, "type-mismatch", "== compares an Int with a Char, which are never equal"},
	})
}
