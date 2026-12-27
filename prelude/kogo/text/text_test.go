package text

import (
	"math"
	"strings"
	"testing"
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

// randomString gives its length in letters and digits, each of the 62
// within 6 deviations of n/62 over 200,000 draws, a new string each
// call, and panics on a negative length (prelude/text.kg). A byte taken
// modulo 62 makes a to h 5/256 likely, about 4,000 draws against
// 3,226, and a rejection bound of 247 or 249 for 248 moves 9 or a
// about as far; a fair draw fails about once in 10 million runs.
func TestRandomString(t *testing.T) {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	if s := RandomString(0); s != "" {
		t.Errorf("randomString(0) = %q", s)
	}
	if RandomString(20) == RandomString(20) {
		t.Error("two calls gave the same string")
	}
	seen, n := map[rune]int{}, 200000.0
	for range 10000 {
		s := RandomString(20)
		if len(s) != 20 || strings.Trim(s, alphabet) != "" {
			t.Fatalf("randomString(20) = %q", s)
		}
		for _, c := range s {
			seen[c]++
		}
	}
	for _, c := range alphabet {
		if math.Abs(float64(seen[c])-n/62) > 6*math.Sqrt(n/62*61/62) {
			t.Errorf("%c drawn %d of %.0f", c, seen[c], n)
		}
	}
	defer func() {
		if r := recover(); r != "randomString's length -1 is negative" {
			t.Errorf("randomString(-1) panics with %v", r)
		}
	}()
	RandomString(-1)
}

// randomDigits gives its length in decimal digits, each of the 10
// within 6 deviations of n/10 over 4,000,000 draws, a leading zero
// among them, and panics on a negative length (prelude/text.kg). A
// byte taken modulo 10 makes 6 to 9 about 9,400 draws short of
// 400,000, and a rejection bound of 249 or 251 for 250 moves 9 or 0
// about 14,000, against 6 deviations of 3,600.
func TestRandomDigits(t *testing.T) {
	if s := RandomDigits(0); s != "" {
		t.Errorf("randomDigits(0) = %q", s)
	}
	seen, n, lead := map[rune]int{}, 4000000.0, false
	for range 200000 {
		s := RandomDigits(20)
		if len(s) != 20 || strings.Trim(s, "0123456789") != "" {
			t.Fatalf("randomDigits(20) = %q", s)
		}
		lead = lead || s[0] == '0'
		for _, c := range s {
			seen[c]++
		}
	}
	for _, c := range "0123456789" {
		if math.Abs(float64(seen[c])-n/10) > 6*math.Sqrt(n/10*9/10) {
			t.Errorf("%c drawn %d of %.0f", c, seen[c], n)
		}
	}
	if !lead {
		t.Error("no draw began with 0")
	}
	defer func() {
		if r := recover(); r != "randomDigits's length -1 is negative" {
			t.Errorf("randomDigits(-1) panics with %v", r)
		}
	}()
	RandomDigits(-1)
}

// A random text of 65,536 is made, and one longer panics (spec 8).
func TestRandomPastCap(t *testing.T) {
	for name, random := range map[string]func(int32) string{"randomString": RandomString, "randomDigits": RandomDigits} {
		if n := len(random(65536)); n != 65536 {
			t.Errorf("%s(65536) is %d long", name, n)
		}
		func() {
			defer func() {
				if r := recover(); r != name+"'s length 65537 is past 65536" {
					t.Errorf("%s(65537) panics with %v", name, r)
				}
			}()
			random(65537)
		}()
	}
}
