package text

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// matches is of the whole input and find of the first match, as
// Kotlin's Regex's.
func TestRe2MatchesFind(t *testing.T) {
	re := Re2_fun("[0-9]{2}|a")
	if !Re2_Matches(re, "12") || Re2_Matches(re, "123") || Re2_Matches(re, "ab") {
		t.Error("matches is of the whole input")
	}
	if m := Re2_Find(Re2_fun("(b)|(c)"), "acb"); m == nil || !slices.Equal(MatchResult_GroupValues(*m), []string{"c", "", "c"}) {
		t.Errorf("find is %v, want the first match, and \"\" for b's group", m)
	}
	if m := Re2_Find(re, "b"); m != nil {
		t.Errorf("find with no match is %v, want nil", m)
	}
}

// replace with a lambda: Kotlin's answers, from a Kotlin 2.4 run, but
// for the two spec.md 12 names: an empty match where a match ends, and
// in a pair.
func TestRe2ReplaceLambda(t *testing.T) {
	show := func(m MatchResult) string { return "<" + m.groups[0] + ">" }
	for _, c := range []struct{ s, re, want string }{
		{"abc", "x", "abc"},
		{"aaa", "a", "<a><a><a>"},
		{"abc", "x*", "<>a<>b<>c<>"},
		{"", "x*", "<>"},
		{"abca", "a", "<a>bc<a>"},
		{"aa", "a*", "<aa>"},
		{"abc", "b*", "<>a<b>c<>"}, // Kotlin's <>a<b><>c<>
		{"😀", "", "<>😀<>"},         // Kotlin's holds each half apart
	} {
		if got := Re2_Replace_String_MatchResultToString(Re2_fun(c.re), c.s, show); got != c.want {
			t.Errorf("Re2(%q).replace(%q) { <it> } is %q, want %q", c.re, c.s, got, c.want)
		}
	}
	groups := func(m MatchResult) string { return fmt.Sprint(m.groups) + "$1\\" }
	if got := Re2_Replace_String_MatchResultToString(Re2_fun(`([a-z])|(\d+)`), "a1b", groups); got != `[a a ]$1\[1  1]$1\[b b ]$1\` {
		t.Errorf("replace with groups is %q: want each group, \"\" for one that took no part, and $ and \\ as they are", got)
	}
}

// An Re2's pattern is Go's: Kogo's column of spec.md 12's table of
// patterns both engines read and Kotlin reads otherwise.
func TestRe2IsGos(t *testing.T) {
	for _, c := range []struct {
		pattern, input string
		want           bool
	}{
		{"a.c", "a\rc", true},
		{`\s`, "\v", false},
		{"(?i)k", "K", true},
		{"[[:alpha:]]", "z", true},
		{"[a-c&&[b]]", "a]", true},
		{`(?U)\w`, "é", false},
	} {
		if got := Re2_Matches(Re2_fun(c.pattern), c.input); got != c.want {
			t.Errorf("Re2(%q).matches(%q) is %v, want %v", c.pattern, c.input, got, c.want)
		}
	}
	if got := Re2_Replace(Re2_fun("$"), "ab\n", "!"); got != "ab\n!" {
		t.Errorf("replace of $ is %q, want %q", got, "ab\n!")
	}
}

// replace(input, text) reads the text as Kotlin does, and split gives
// the text between matches, each as Kotlin 2.4 gives it but where
// spec.md 12 names Go's walk over empty matches.
func TestRe2ReplaceSplit(t *testing.T) {
	re := Re2_fun
	for _, c := range [][2]string{
		{Re2_Replace(re(`([a-z])(\d+)`), "a1b22", `<$2\$1>`), "<1$1><22$1>"},
		{Re2_Replace(re(`(?P<l>[a-z])(\d+)`), "a1b22", `${l}$12`), "aa2bb2"},
		{Re2_Replace(re(`\bdraft$`), "Heron Draft", ""), "Heron Draft"},
		{Re2_Replace(re(`\bdraft$`), "heron draft", "") + "|" + Re2_Replace(re(`\bdraft$`), "herondraft", ""), "heron |herondraft"},
		// Go's regexp skips an empty match just after a match, where
		// Kotlin's gives "-a--c-" (spec.md 12).
		{Re2_Replace(re("b*"), "abc", "-"), "-a-c-"},
		{rt.ToString(Re2_Split(re(`\s+`), " a  b ")) + rt.ToString(Re2_Split(re("a"), "")) + rt.ToString(Re2_Split(re(","), "x")), "[, a, b, ][][x]"},
		{fmt.Sprint(len(kogo.String_Lines("")), len(Re2_Split(re("a"), ""))), "1 1"},
		{rt.ToString(Re2_Split(re("b*"), "abc")), "[, a, c, ]"},
		{rt.ToString(Re2_Split(re(""), "😀")), "[, 😀, ]"},
	} {
		if c[0] != c[1] {
			t.Errorf("got %q, want %q", c[0], c[1])
		}
	}
	for _, c := range []struct{ replacement, panic string }{
		{"$9", "no group 9"}, {"$x", "illegal group reference"}, {`x\`, "character to be escaped is missing"},
		{"${y}", "no group"}, {"${l", "no group"},
	} {
		func() {
			defer func() {
				if p, _ := recover().(string); !strings.Contains(strings.ToLower(p), c.panic) {
					t.Errorf("replace with %q panics with %q, want %q", c.replacement, p, c.panic)
				}
			}()
			Re2_Replace(re("(?P<l>a)"), "ab", c.replacement)
		}()
	}
}

// == on an Re2 panics where the checker cannot see one compared, as
// in a list's contains: Kotlin compares a Regex by identity.
func TestRe2Equal(t *testing.T) {
	defer func() {
		if p := recover(); p != "a Re2 cannot be compared: Kotlin compares it by identity, not by what it holds" {
			t.Errorf("== on two Re2s panics with %v", p)
		}
	}()
	kogo.List_Contains(kogo.ListOf(Re2_fun("a+")), Re2_fun("a+"))
	t.Error("== on two Re2s answers")
}
