package scan

import (
	"testing"

	"github.com/Cloud-Limo/kogo/rt"
)

// fromCodePoint is the text of a code point, and null for a half of a
// surrogate pair and for no code point at all.
func TestFromCodePoint(t *testing.T) {
	for _, c := range []struct {
		code int32
		want string
	}{
		{0x41, "A"}, {0, "\x00"}, {0xE9, "é"}, {0xD7FF, "퟿"}, {0xE000, ""},
		{0x1F600, "😀"}, {0x10FFFF, "\U0010FFFF"},
		{0xD83D, "null"}, {0xD800, "null"}, {0xDFFF, "null"}, {-1, "null"}, {0x110000, "null"},
	} {
		if got := rt.ToString(FromCodePoint(c.code)); got != c.want {
			t.Errorf("fromCodePoint(%#x) = %q, want %q", c.code, got, c.want)
		}
	}
}

// unicodeLetter is Go's table: a letter Java 21 lacks is one, so is a
// letter past U+FFFF, and a digit, a half of a pair or no code point
// is not.
func TestUnicodeLetter(t *testing.T) {
	for _, c := range []struct {
		code int32
		want bool
	}{
		{'a', true}, {'ǅ', true}, {'中', true}, {0xA7CB, true}, {0x1D400, true},
		{'7', false}, {'_', false}, {'Ⅻ', false}, {0xD835, false}, {-1, false}, {0x110000, false},
	} {
		if got := UnicodeLetter(c.code); got != c.want {
			t.Errorf("unicodeLetter(%U) = %v, want %v", c.code, got, c.want)
		}
	}
}

// unicodeLower and unicodeUpper are Go's tables: a letter past ASCII
// has its case, a title-case letter is not lower, and a code with no
// upper case or no character comes back as it is.
func TestUnicodeCase(t *testing.T) {
	for _, c := range []struct {
		code  int32
		lower bool
		upper int32
	}{
		{'a', true, 'A'}, {'é', true, 'É'}, {'É', false, 'É'}, {'ǅ', false, 'Ǆ'},
		{0x1D41A, true, 0x1D41A}, {'7', false, '7'}, {'_', false, '_'}, {-1, false, -1}, {0x110000, false, 0x110000},
	} {
		if got := UnicodeLower(c.code); got != c.lower {
			t.Errorf("unicodeLower(%U) = %v, want %v", c.code, got, c.lower)
		}
		if got := UnicodeUpper(c.code); got != c.upper {
			t.Errorf("unicodeUpper(%U) = %U, want %U", c.code, got, c.upper)
		}
	}
}
