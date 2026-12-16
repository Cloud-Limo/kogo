package text

import (
	"math"
	"strings"
	"testing"

	"github.com/Cloud-Limo/kogo/rt"
)

// A Double is written as its shortest digits, with no exponent and no
// trailing ".0", as Java's BigDecimal chain writes it.
func TestPlain(t *testing.T) {
	for _, c := range []struct {
		value float64
		want  string
	}{
		{5, "5"},
		{100, "100"},
		{12.5, "12.5"},
		{0.30000000000000004, "0.30000000000000004"},
		{0.0005, "0.0005"},
		{1.5e-7, "0.00000015"},
		{10_000_000, "10000000"},
		{1e22, "1" + strings.Repeat("0", 22)},
		{-2.75, "-2.75"},
		{math.Copysign(0, -1), "0"},
		// Java writes these two as 49 and 99, ending one place later.
		{math.SmallestNonzeroFloat64, "0." + strings.Repeat("0", 323) + "5"},
		{2 * math.SmallestNonzeroFloat64, "0." + strings.Repeat("0", 322) + "1"},
	} {
		if got := Plain(c.value); got != c.want {
			t.Errorf("Plain(%v) = %s, want %s", c.value, got, c.want)
		}
	}
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Plain(%v) does not panic", v)
				}
			}()
			Plain(v)
		}()
	}
}

// A text's hash is what Postgres gives for it, so a row a program
// keeps by sha256(token) is found from psql the same way.
func TestSha256(t *testing.T) {
	for text, want := range map[string]string{
		"":      "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		"abc":   "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		"Zoë é": "705cde5975f66cd88430290181c3e7e892d6202143a7427c821ec686e625e0ae",
	} {
		if got := Sha256(text); got != want {
			t.Errorf("Sha256(%q) = %s, want %s", text, got, want)
		}
	}
}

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
