package text

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
)

// An Re2 is a pattern as Go's regexp reads it. Kotlin compares its
// Regex by identity, so the fields are unexported and rt's == panics
// on one.
type Re2 struct {
	pattern   string
	whole, re *regexp.Regexp
}

func (r Re2) String() string { return r.pattern }

// Re2_fun is the fun Re2(pattern), named apart from the type.
func Re2_fun(pattern string) Re2 {
	return Re2{pattern, regexp.MustCompile(`\A(?:` + pattern + `)\z`), regexp.MustCompile(pattern)}
}

// Re2_Matches is whether the whole input matches, as Kotlin's matches;
// Go's MatchString is whether input contains a match.
func Re2_Matches(this Re2, input string) bool { return this.whole.MatchString(input) }

// A MatchResult is what Re2_Find found. Kotlin compares two by
// identity, as an Re2.
type MatchResult struct{ groups kogo.List[string] }

// Re2_Find is the first match, as Kotlin's find from the start, or
// nil.
func Re2_Find(this Re2, input string) *MatchResult {
	if m := this.re.FindStringSubmatch(input); m != nil {
		return &MatchResult{m}
	}
	return nil
}

// MatchResult_GroupValues is the whole match and then each group, ""
// for one that took no part, as Kotlin's.
func MatchResult_GroupValues(this MatchResult) kogo.List[string] { return this.groups }

// Re2_Replace reads replacement as Java does: $n is group n, ${name}
// a named group, and a backslash takes the character after it as it
// is. Go's own expansion differs in each. An empty match that starts
// where a match ends is skipped, as Go's walk skips it.
func Re2_Replace(this Re2, input, replacement string) string {
	var b strings.Builder
	last := 0
	for _, m := range this.re.FindAllStringSubmatchIndex(input, -1) {
		b.WriteString(input[last:m[0]])
		expand(&b, this.re, replacement, input, m)
		last = m[1]
	}
	b.WriteString(input[last:])
	return b.String()
}

// Re2_Replace_String_MatchResultToString replaces each match, the
// same matches as Re2_Replace's, by what transform gives for it.
func Re2_Replace_String_MatchResultToString(this Re2, input string, transform func(MatchResult) string) string {
	var b strings.Builder
	last := 0
	for _, m := range this.re.FindAllStringSubmatchIndex(input, -1) {
		groups := make(kogo.List[string], len(m)/2)
		for i := range groups {
			if m[2*i] >= 0 {
				groups[i] = input[m[2*i]:m[2*i+1]]
			}
		}
		b.WriteString(input[last:m[0]])
		b.WriteString(transform(MatchResult{groups}))
		last = m[1]
	}
	b.WriteString(input[last:])
	return b.String()
}

// Re2_Split is Kotlin's split(input): the text before each match, and
// after the last, an empty string at either end included. As in
// Re2_Replace, an empty match that starts where a match ends is
// skipped.
func Re2_Split(this Re2, input string) kogo.List[string] {
	out, last := kogo.List[string]{}, 0
	for _, m := range this.re.FindAllStringIndex(input, -1) {
		out, last = append(out, input[last:m[0]]), m[1]
	}
	return append(out, input[last:])
}

func expand(b *strings.Builder, re *regexp.Regexp, replacement, s string, m []int) {
	group := func(n int) {
		if m[2*n] >= 0 {
			b.WriteString(s[m[2*n]:m[2*n+1]])
		}
	}
	for i := 0; i < len(replacement); i++ {
		switch c := replacement[i]; {
		case c == '\\' && i+1 < len(replacement):
			i++
			b.WriteByte(replacement[i])
		case c == '\\':
			panic("character to be escaped is missing")
		case c != '$':
			b.WriteByte(c)
		case i+1 < len(replacement) && replacement[i+1] == '{':
			end := strings.IndexByte(replacement[i:], '}')
			n := -1
			if end > 0 {
				n = re.SubexpIndex(replacement[i+2 : i+end])
			}
			if n < 0 {
				panic("no group in " + strconv.Quote(replacement) + " at " + strconv.Itoa(i))
			}
			group(n)
			i += end
		case i+1 < len(replacement) && '0' <= replacement[i+1] && replacement[i+1] <= '9':
			// As Java: the first digit, then each next digit while the
			// number still names a group.
			i++
			n := int(replacement[i] - '0')
			if n > re.NumSubexp() {
				panic("no group " + strconv.Itoa(n))
			}
			for i+1 < len(replacement) && '0' <= replacement[i+1] && replacement[i+1] <= '9' {
				next := n*10 + int(replacement[i+1]-'0')
				if next > re.NumSubexp() {
					break
				}
				n, i = next, i+1
			}
			group(n)
		default:
			panic("illegal group reference in " + strconv.Quote(replacement))
		}
	}
}
