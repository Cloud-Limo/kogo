package kogo

import (
	"context"
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Cloud-Limo/kogo/rt"
)

// A String counts UTF-16 units, as Kotlin's does, and an operation
// that would leave half of a surrogate pair leaves U+FFFD (spec.md 3).
func TestStringUnits(t *testing.T) {
	if n := String_Length("a😀é"); n != 4 {
		t.Errorf(`"a😀é".length is %d, want 4`, n)
	}
	for _, c := range [][2]string{
		{String_Substring_Int_Int("a😀b", 0, 2), "a�"},
		{String_Substring_Int_Int("a😀b", 1, 3), "😀"},
		{String_Substring("a😀b", 2), "�b"},
		{String_Substring("a😀b", 4), ""},
		{rt.ToString(String_Map("😀", func(c rt.Char) string { return String_Filter("😀", func(d rt.Char) bool { return d == c }) })), "[�, �]"},
	} {
		if c[0] != c[1] {
			t.Errorf("got %q, want %q", c[0], c[1])
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("a substring past the end does not panic")
		}
	}()
	String_Substring("ab", 3)
}

// Where Kotlin and Go differ, the prelude follows Kotlin.
func TestAsKotlin(t *testing.T) {
	// U+0085 is whitespace to Go and not to Kotlin; U+001F the other way.
	if got := String_Trim("\u001F  a b\t\n\u0085"); got != "a b\t\n\u0085" {
		t.Errorf("trim gives %q", got)
	}
	for _, c := range []struct {
		d    float64
		want int64
	}{{2.9, 2}, {-2.9, -2}, {math.NaN(), 0}, {1e300, math.MaxInt64}, {math.Inf(-1), math.MinInt64}} {
		if got := Double_ToLong(c.d); got != c.want {
			t.Errorf("%v.toLong() is %d, want %d", c.d, got, c.want)
		}
	}
	for _, c := range []struct {
		d    float64
		want int32
	}{{2.9, 2}, {-2.9, -2}, {math.NaN(), 0}, {3e9, math.MaxInt32}, {-3e9, math.MinInt32}, {1e30, math.MaxInt32}, {math.Inf(-1), math.MinInt32}} {
		if got := Double_ToInt(c.d); got != c.want {
			t.Errorf("%v.toInt() is %d, want %d", c.d, got, c.want)
		}
	}
	// roundToLong is Java's Math.round, whose edges are where
	// floor(d + 0.5) and Go's math.Round go wrong.
	for _, c := range []struct {
		d    float64
		want int64
	}{
		{2.5, 3}, {-2.5, -2}, {0.5, 1}, {-0.5, 0}, {1.5, 2}, {-1.5, -1}, {2.4, 2}, {-2.6, -3},
		{0.49999999999999994, 0}, {-0.49999999999999994, 0}, {math.Copysign(0, -1), 0},
		{1 << 52, 1 << 52}, {1<<52 + 1, 1<<52 + 1}, {1<<52 - 0.5, 1 << 52}, {-(1<<52 - 0.5), -(1<<52 - 1)},
		{1<<63 - 1024, 1<<63 - 1024}, {1 << 63, math.MaxInt64}, {-(1 << 63), math.MinInt64}, {1e300, math.MaxInt64},
		{math.Inf(1), math.MaxInt64}, {math.Inf(-1), math.MinInt64},
	} {
		if got := Double_RoundToLong(c.d); got != c.want {
			t.Errorf("%v.roundToLong() is %d, want %d", c.d, got, c.want)
		}
	}
	func() {
		defer func() {
			if p := recover(); p != "Cannot round NaN value." {
				t.Errorf("NaN.roundToLong() panics with %v", p)
			}
		}()
		Double_RoundToLong(math.NaN())
	}()
	// Decimal digits come in runs of ten from a zero, which is what
	// digitToInt counts on.
	for _, r := range unicode.Nd.R16 {
		if r.Stride != 1 || (r.Hi-r.Lo+1)%10 != 0 {
			t.Errorf("the digits %U to %U are not runs of ten", r.Lo, r.Hi)
		}
	}
	if Char_DigitToInt('7') != 7 || Char_DigitToInt('٣') != 3 {
		t.Error("digitToInt misreads 7 or the Arabic-Indic 3")
	}
	// Kotlin lowercases U+0130 to i and a combining dot, Go to a bare i.
	for _, c := range []struct{ s, want string }{{"İ", "i\u0307"}, {"İvy@X.com", "i\u0307vy@x.com"}} {
		if got := String_Lowercase(c.s); got != c.want {
			t.Errorf("%q.lowercase() is %q, want %q", c.s, got, c.want)
		}
	}
	re := Regex_fun("[0-9]{2}|a")
	if !Regex_Matches(re, "12") || Regex_Matches(re, "123") || Regex_Matches(re, "ab") {
		t.Error("matches is of the whole input")
	}
	if m := Regex_Find(Regex_fun("(b)|(c)"), "acb"); m == nil || !slices.Equal(MatchResult_GroupValues(*m), []string{"c", "", "c"}) {
		t.Errorf("find is %v, want the first match, and \"\" for b's group", m)
	}
	if m := Regex_Find(re, "b"); m != nil {
		t.Errorf("find with no match is %v, want nil", m)
	}
	// Kotlin's answers, from a Kotlin 2.4 run, but for the two spec.md
	// 12 names: an empty match where a match ends, and in a pair.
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
		if got := String_Replace_Regex_MatchResultToString(c.s, Regex_fun(c.re), show); got != c.want {
			t.Errorf("%q.replace(Regex(%q)) { <it> } is %q, want %q", c.s, c.re, got, c.want)
		}
	}
	groups := func(m MatchResult) string { return fmt.Sprint(m.groups) + "$1\\" }
	if got := String_Replace_Regex_MatchResultToString("a1b", Regex_fun(`([a-z])|(\d+)`), groups); got != `[a a ]$1\[1  1]$1\[b b ]$1\` {
		t.Errorf("replace with groups is %q: want each group, \"\" for one that took no part, and $ and \\ as they are", got)
	}
}

func TestLists(t *testing.T) {
	xs := ListOf[int64](3, 4, 5)
	odd := List_Filter(xs, func(x int64) bool { return x%2 == 1 })
	indexed := List_MapIndexed(xs, func(i int32, x int64) int64 { return int64(i) * x })
	pairs := List_Zip(xs, ListOf("a", "b"))
	if !slices.Equal(odd, []int64{3, 5}) || !slices.Equal(indexed, []int64{0, 4, 10}) || rt.ToString(pairs) != "[(3, a), (4, b)]" {
		t.Errorf("filter %v, mapIndexed %v, zip %v", odd, indexed, rt.ToString(pairs))
	}
	if List_Sum(xs) != 12 || List_SumOf(pairs, func(p Pair[int64, string]) int32 { return String_Length(p.Second) }) != 2 {
		t.Error("sum or sumOf is wrong")
	}
	wide := List_widen(xs, func(x int64) *int64 { return &x })
	if xs[0] = 9; *wide[0] != 3 || *wide[2] != 5 || rt.ToString(Pair_widen(pairs[0], rt.Ptr[int64], rt.Ptr[string])) != "(3, a)" {
		t.Error("a widened list is not a copy, or a widened pair is not the pair")
	}
	if List_Size(xs) != 3 {
		t.Error("size is wrong")
	}
	if got := T_TakeIf("a", String_IsNotEmpty); got == nil || T_TakeIf("", String_IsNotEmpty) != nil || T_Let(2, func(n int) int { return n * 2 }) != 4 {
		t.Error("takeIf or let is wrong")
	}
	seen := 0
	if T_Also(3, func(n int) rt.Unit { seen = n; return rt.Unit{} }) != 3 || seen != 3 {
		t.Error("also is wrong")
	}
}

// An index outside a list panics with Kotlin's message (spec.md
// section 8).
func TestIndexOutOfBounds(t *testing.T) {
	for i, want := range map[int32]string{
		5:  "Index 5 out of bounds for length 3",
		3:  "Index 3 out of bounds for length 3",
		-1: "Index -1 out of bounds for length 3",
	} {
		func() {
			defer func() {
				if p := recover(); p != want {
					t.Errorf("list[%d] panics with %v, want %s", i, p, want)
				}
			}()
			List_Get(ListOf[int32](1, 2, 3), i)
		}()
	}
}

func TestMoreLists(t *testing.T) {
	five, xs := int64(5), make(List[int64], 1, 4)
	if got := ListOfNotNull(nil, &five, nil); !slices.Equal(got, []int64{5}) {
		t.Errorf("listOfNotNull gives %v", got)
	}
	if got := List_Map(ListOf[int64](1, 2), func(x int64) string { return rt.ToString(x * 2) }); !slices.Equal(got, []string{"2", "4"}) {
		t.Errorf("map gives %v", got)
	}
	a, b := List_Plus(xs, ListOf[int64](1)), List_Plus(xs, ListOf[int64](2))
	if !slices.Equal(a, []int64{0, 1}) || !slices.Equal(b, []int64{0, 2}) {
		t.Errorf("one plus wrote over another: %v %v", a, b)
	}
	if List_Plus(List[int64]{}, nil) == nil {
		t.Error("an empty plus an empty is nil, which pgx and JSON write as null")
	}
	if List_Get(a, 1) != 1 || Int_ToLong(-3) != -3 {
		t.Error("get or toLong is wrong")
	}
	if Long_CoerceAtLeast(-1, 0) != 0 || Long_CoerceAtLeast(3, 0) != 3 || Long_CoerceAtMost(9, 4) != 4 || Long_CoerceAtMost(2, 4) != 2 {
		t.Error("coerceAtLeast or coerceAtMost is wrong")
	}
	defer func() {
		if recover() != "no" {
			t.Error("a require that fails does not panic with its message")
		}
	}()
	Require(true, func() string { return "yes" })
	Require(false, func() string { return "no" })
}

// A set holds each key once, in the order first given, finds a key as
// == does, and is equal to a set of the same keys in any order.
func TestSets(t *testing.T) {
	b1, b2 := "B", "B"
	s := SetOf(Pair[string, *string]{"A", &b1}, Pair[string, *string]{"C", nil}, Pair[string, *string]{"A", &b2})
	if got := rt.ToString(s); got != "[(A, B), (C, null)]" {
		t.Errorf("a set's text is %s", got)
	}
	if !Set_Contains(s, Pair[string, *string]{"A", rt.Ptr("B")}) || Set_Contains(s, Pair[string, *string]{"A", nil}) {
		t.Error("contains does not compare as == does")
	}
	ints := SetOf[int32](1, 2, 3)
	for _, c := range []struct {
		a, b any
		want bool
	}{
		{ints, SetOf[int32](3, 1, 2), true},
		{ints, SetOf[int32](1, 2), false},
		{ints, SetOf[int32](1, 2, 4), false},
		{ints, ListOf[int32](1, 2, 3), false},
		{SetOf[int32](), SetOf[int32](), true},
		{Set_widen(ints, rt.Ptr[int32]), ints, true},
	} {
		if got := rt.Equal(c.a, c.b); got != c.want {
			t.Errorf("%s == %s is %v", rt.ToString(c.a), rt.ToString(c.b), got)
		}
	}
	if got := rt.ToString(SetOf[int32]()); got != "[]" {
		t.Errorf("an empty set's text is %s", got)
	}
}

// A set's none and all ask the predicate of each key, as a list's do.
func TestSetNoneAll(t *testing.T) {
	big := func(x int32) bool { return x > 2 }
	for _, c := range []struct {
		s         Set[int32]
		none, all bool
	}{
		{SetOf[int32](), true, true},
		{SetOf[int32](1, 2), true, false},
		{SetOf[int32](1, 3), false, false},
		{SetOf[int32](3, 4), false, true},
	} {
		if Set_None(c.s, big) != c.none || Set_All(c.s, big) != c.all {
			t.Errorf("%s.none and .all of > 2 are %v and %v", rt.ToString(c.s), Set_None(c.s, big), Set_All(c.s, big))
		}
	}
}

type shade string

type point struct{ X, Y int32 }

// A key of a plain kind is found through a Go map and any other by
// the walk, and each answers as the walk alone does: contains, get,
// distinctBy and == of two sets. A list's contains answers the same,
// and for a plain kind compares by Go's == with no allocation.
func TestSetKinds(t *testing.T) {
	nan := math.NaN()
	agrees(t, true, []string{"a", "b", "a", ""}, "c")
	agrees(t, true, []int32{1, 2, 1, 0}, 3)
	agrees(t, true, []int64{1, 2, 1, 0}, 3)
	agrees(t, true, []bool{true, true}, false)
	agrees(t, true, []Uuid{{1}, {2}, {1}}, Uuid{3})
	agrees(t, true, []shade{"red", "blue", "red"}, "green")
	agrees(t, false, []float64{nan, 0.0, math.Copysign(0, -1), nan, 1}, 2)
	agrees(t, false, []point{{1, 2}, {2, 1}, {1, 2}}, point{2, 2})
	agrees(t, false, []Decimal{"1.0", "1.00", "1.0"}, "2")
}

func agrees[K any](t *testing.T, mapped bool, keys []K, absent K) {
	t.Helper()
	var walk []K // the keys as the walk alone keeps them
	for _, k := range keys {
		if !slices.ContainsFunc(walk, func(x K) bool { return rt.Equal(x, k) }) {
			walk = append(walk, k)
		}
	}
	s := SetOf(keys...)
	if (s.at != nil) != mapped {
		t.Errorf("a set of %T is found through a map: %v", absent, s.at != nil)
	}
	m := List_GroupBy(keys, func(k K) K { return k })
	if !rt.Equal(s.keys, walk) || !rt.Equal(m.keys, walk) || !rt.Equal(List_DistinctBy(keys, func(k K) K { return k }), walk) {
		t.Errorf("%s holds %s, not the walk's %s", rt.ToString(keys), rt.ToString(s.keys), rt.ToString(walk))
	}
	for i, k := range walk {
		if !Set_Contains(s, k) || len(*Map_Get(m, k)) != len(slices.DeleteFunc(slices.Clone(keys), func(x K) bool { return !rt.Equal(x, k) })) {
			t.Errorf("%s: key %d, %s, is not found as the walk finds it", rt.ToString(keys), i, rt.ToString(k))
		}
	}
	if !rt.Equal(List_Distinct(keys), walk) || !rt.Equal(Map_Keys(List_AssociateBy(keys, func(k K) K { return k })).keys, walk) ||
		!rt.Equal(SetT_Plus_ListT(SetOf(walk[0]), keys).keys, walk) || !rt.Equal(Set_Minus(s, walk[0]).keys, walk[1:]) {
		t.Errorf("%s: distinct, associateBy, a set's plus or minus keeps other than the walk's %s", rt.ToString(keys), rt.ToString(walk))
	}
	if Set_Contains(s, absent) || Map_Get(m, absent) != nil || List_Contains(keys, absent) {
		t.Errorf("%s holds %s", rt.ToString(keys), rt.ToString(absent))
	}
	for _, k := range walk {
		if !List_Contains(keys, k) {
			t.Errorf("%s: the list does not contain %s", rt.ToString(keys), rt.ToString(k))
		}
	}
	if allocs := testing.AllocsPerRun(10, func() { List_Contains(keys, absent) }); mapped && allocs != 0 {
		t.Errorf("%s: contains of a plain kind allocates %v times", rt.ToString(keys), allocs)
	}
	if !rt.Equal(s, SetOf(List_Reversed(walk)...)) || rt.Equal(s, SetOf(walk[1:]...)) {
		t.Errorf("%s == of two sets does not answer as the walk does", rt.ToString(keys))
	}
}

// An id is written as a UUID is, sorts after one made earlier, and is
// equal to itself and to no other.
func TestIds(t *testing.T) {
	a := NewId()
	time.Sleep(2 * time.Millisecond)
	b := NewId()
	if s := rt.ToString(a); !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(s) || s >= rt.ToString(b) {
		t.Errorf("%s then %s", a, b)
	}
	if !rt.Equal(a, a) || rt.Equal(a, b) {
		t.Error("an id is equal to itself alone")
	}
	defer func() {
		if recover() != "no" {
			t.Error("a check that fails does not panic with its message")
		}
	}()
	Check(true, func() string { return "yes" })
	Check(false, func() string { return "no" })
}

// Kogo's own ids increase within a process however fast they are
// made, and ids made at once from several goroutines are all different
// and in order as each goroutine saw them.
func TestOwnIdsIncrease(t *testing.T) {
	last := NewId()
	for range 100000 {
		id := NewId()
		if id.String() <= last.String() {
			t.Fatalf("%s then %s", last, id)
		}
		last = id
	}
	var wg sync.WaitGroup
	ids := make([][]Uuid, 8)
	for g := range ids {
		wg.Go(func() {
			for range 10000 {
				id := NewId()
				if n := len(ids[g]); n > 0 && id.String() <= ids[g][n-1].String() {
					t.Errorf("%s then %s", ids[g][n-1], id)
				}
				ids[g] = append(ids[g], id)
			}
		})
	}
	wg.Wait()
	seen := map[Uuid]bool{}
	for _, id := range slices.Concat(ids...) {
		if seen[id] {
			t.Fatalf("%s twice", id)
		}
		seen[id] = true
	}
}

// A maker handed over before any id is made gives newId()'s ids; one
// handed over twice, or after an id was made, is a panic.
func TestMakeIdsWith(t *testing.T) {
	defer idMaker.Store(nil)
	panics := func(want string) {
		t.Helper()
		defer func() {
			if got := recover(); got == nil || !strings.Contains(got.(string), want) {
				t.Errorf("MakeIdsWith panics with %v, want %q", got, want)
			}
		}()
		MakeIdsWith(func() Uuid { return Uuid{} })
	}
	idMaker.Store(nil)
	MakeIdsWith(func() Uuid { return Uuid{15: 7} })
	if id := NewId(); id != (Uuid{15: 7}) {
		t.Errorf("newId() gives %s", id)
	}
	panics("twice")
	idMaker.Store(nil)
	NewId()
	panics("after an id was made")
}

// randomString gives its length in letters and digits, each of the 62
// within 6 deviations of n/62 over 200,000 draws, a new string each
// call, and panics on a negative length (prelude/kogo.kg). A byte taken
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
// among them, and panics on a negative length (prelude/kogo.kg). A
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

// Uuid.parseOrNull reads what a template writes, hex of either case, and
// nothing else: anything else is null, never a panic (prelude/kogo.kg).
func TestUuidParseOrNull(t *testing.T) {
	want := Uuid{0x01, 0x93, 0x4f, 0x2a, 0xbc, 0xde, 0x7f, 0x01, 0x89, 0xab, 0xcd, 0xef, 0x01, 0x23, 0x45, 0x67}
	for _, s := range []string{"01934f2a-bcde-7f01-89ab-cdef01234567", "01934F2A-BCDE-7F01-89AB-CDEF01234567"} {
		if u := Uuid_ParseOrNull(s); u == nil || *u != want {
			t.Errorf("Uuid.parseOrNull(%q) = %v", s, u)
		}
	}
	for _, s := range []string{"", "01934f2a-bcde-7f01-89ab-cdef0123456", "01934f2a-bcde-7f01-89ab-cdef012345678",
		"01934f2a0bcde-7f01-89ab-cdef01234567", "01934f2a-bcde07f01-89ab-cdef01234567", "01934f2a-bcde-7f01089ab-cdef01234567",
		"01934f2a-bcde-7f01-89ab0cdef01234567", "01934f2a-bcde-7f01-89ab-cdef0123456g", "{01934f2a-bcde-7f01-89ab-cdef01234567}",
		"01934f2abcde7f0189abcdef01234567"} {
		if u := Uuid_ParseOrNull(s); u != nil {
			t.Errorf("Uuid.parseOrNull(%q) = %v, want null", s, u)
		}
	}
	id := NewId()
	if u := Uuid_ParseOrNull(id.String()); u == nil || *u != id {
		t.Errorf("Uuid.parseOrNull(\"%s\") = %v", id, u)
	}
}

// A raise scope recovers only the failures raised on its own handle: one
// raised on an outer scope's, inside an inner scope of the same E,
// passes the inner one. The checker keeps a program from writing it,
// but db.tx's raise scope may run inside another's.
func TestRaiseScopes(t *testing.T) {
	got := Either_fun(func(outer Raise[string]) string {
		inner := Either_fun(func(Raise[string]) int32 { Raise_Raise(outer, "outer"); return 1 })
		return "inner gave " + rt.ToString(inner)
	})
	if s := rt.ToString(got); s != "Either.Left(outer)" {
		t.Errorf("got %s, want Either.Left(outer)", s)
	}
}

// The functions on an Either value (spec.md section 9). Go cannot
// read E and A off an Either, so a call writes them, as the emitter
// always does.
func TestEither(t *testing.T) {
	var right Either[string, int32] = A_Right(int32(2))
	var left Either[string, int32] = E_Left("no")
	show := func(e any) string { return rt.ToString(e) }
	double := func(n int32) int32 { return n * 2 }
	for _, c := range [][2]string{
		{show(right), "Either.Right(2)"},
		{show(Either_Map[string, int32, int32](right, double)), "Either.Right(4)"},
		{show(Either_Map[string, int32, int32](left, double)), "Either.Left(no)"},
		{show(Either_MapLeft[string, int32, int32](left, String_Length)), "Either.Left(2)"},
		{show(Either_MapLeft[string, int32, int32](right, String_Length)), "Either.Right(2)"},
		{show(Either_FlatMap[string, int32, int32](right, func(n int32) Either[string, int32] { return E_Left("gone") })), "Either.Left(gone)"},
		{show(Either_Fold[string, int32, int32](left, String_Length, double)), "2"},
		{show(Either_GetOrElse[string, int32](left, String_Length)), "2"},
		{show(Either_GetOrNull[string, int32](right)), "2"},
		{show(Either_GetOrNull[string, int32](left)), "null"},
	} {
		if c[0] != c[1] {
			t.Errorf("got %s, want %s", c[0], c[1])
		}
	}
}

// A Regex's pattern is Go's: Kogo's column of spec.md 12's table of
// patterns both engines read and Kotlin reads otherwise.
func TestRegexIsGos(t *testing.T) {
	for _, c := range []struct {
		pattern, input string
		want           bool
	}{
		{"a.c", "a\rc", true},
		{`\s`, "\v", false},
		{"(?i)k", "\u212A", true},
		{"[[:alpha:]]", "z", true},
		{"[a-c&&[b]]", "a]", true},
		{`(?U)\w`, "é", false},
	} {
		if got := Regex_Matches(Regex_fun(c.pattern), c.input); got != c.want {
			t.Errorf("Regex(%q).matches(%q) is %v, want %v", c.pattern, c.input, got, c.want)
		}
	}
	if got := String_Replace("ab\n", Regex_fun("$"), "!"); got != "ab\n!" {
		t.Errorf("replace of $ is %q, want %q", got, "ab\n!")
	}
}

// What the stage-1 ports call, each giving what Kotlin 2.4 gives.
func TestPortCalls(t *testing.T) {
	re := func(p string) Regex { return Regex_fun(p) }
	ws := func(c rt.Char) bool { return Char_IsWhitespace(c) }
	for _, c := range [][2]string{
		{String_Replace("a1b22", re(`([a-z])(\d+)`), `<$2\$1>`), "<1$1><22$1>"},
		{String_Replace("a1b22", re(`(?P<l>[a-z])(\d+)`), `${l}$12`), "aa2bb2"},
		{String_Replace("Heron Draft", re(`\bdraft$`), ""), "Heron Draft"},
		{String_Replace("heron draft", re(`\bdraft$`), "") + "|" + String_Replace("herondraft", re(`\bdraft$`), ""), "heron |herondraft"},
		{String_Trim_Char("--a-b--", '-'), "a-b"},
		{String_Trim_Char("😀", 0xD83D) + String_Trim_Char("😀", 0xDE00), "\uFFFD\uFFFD"},
		{String_IfEmpty("", func() string { return "e" }) + String_IfEmpty("x", func() string { return "e" }), "ex"},
		{rt.ToString(String_IfEmpty_ToStringOrNull("", func() *string { return nil })) + rt.ToString(String_IfEmpty_ToStringOrNull("x", func() *string { return nil })), "nullx"},
		{rt.ToString(List_FilterNot(ListOf[int32](1, 2, 3, 4), func(x int32) bool { return x%2 == 0 })), "[1, 3]"},
		{rt.ToString(Set_Filter(SetOf[int32](3, 1, 2), func(x int32) bool { return x > 1 })) + rt.ToString(Set_ToList(SetOf[int32](2, 1, 2))), "[3, 2][2, 1]"},
		{rt.ToString(MapOf(Pair[string, int32]{"b", 1}, Pair[string, int32]{"a", 2}, Pair[string, int32]{"b", 3})), "{b=3, a=2}"},
		{rt.ToString(List_MinBy(ListOf("bb", "a", "c", "dd"), String_Length)) + List_MinBy(ListOf("x"), func(string) int32 { panic("called") }), "ax"},
		{rt.ToString(List_MaxByOrNull(ListOf(1.0, math.NaN(), 2.0), func(x float64) float64 { return x })) + rt.ToString(List_MinByOrNull(ListOf(math.NaN(), 1.0), func(x float64) float64 { return x })) +
			rt.ToString(List_MaxByOrNull(ListOf("bb", "a", "dd"), String_Length)) + *List_MinByOrNull(ListOf("x"), func(string) int32 { panic("called") }) + rt.ToString(List_MaxByOrNull(List[string]{}, String_Length)), "NaN1.0bbxnull"},
		{rt.ToString([]bool{String_Contains_String_Boolean("Rue DE l'Ile", "L'İLE", true), String_Contains_String_Boolean("ΟΔΟΣ", "δος", true), String_Contains_String_Boolean("ab", "", true), String_Contains_String_Boolean("Straße", "SS", true), String_Contains_String_Boolean("Ab", "a", false)}), "[true, true, true, false, false]"},
		{rt.ToString([]bool{String_IsEmpty(""), String_IsEmpty(" ")}), "[true, false]"},
		{rt.ToString(List_Minus(ListOf[int32](3, 1, 3, 2, 1), ListOf[int32](1, 4))) + rt.ToString(List_Minus(ListOf[int32](1), nil)), "[3, 3, 2][1]"},
		{String_FilterNot("1 2\t3", ws) + String_FilterNot("a😀b", func(c rt.Char) bool { return c == 'b' }), "123a😀"},
		{rt.ToString(List_SingleOrNull(EmptyList[int32]())) + rt.ToString(List_SingleOrNull(ListOf[int32](1, 2))), "nullnull"},
		{rt.ToString(List_SingleOrNull(ListOf[int32](3))) + rt.ToString(List_FirstOrNull(ListOf[int32](4, 5))), "34"},
		{rt.ToString(List_FirstOrNull(EmptyList[int32]())), "null"},
		{rt.ToString(List_ToSet(ListOf[int32](2, 1, 2, 3))), "[2, 1, 3]"},
		{rt.ToString(A_To[int32, string](1, "a")), "(1, a)"},
		{rt.ToString(Decimal("1.50")) + " " + rt.ToString(Decimal_ToDouble(Decimal("1.50"))), "1.50 1.5"},
		// Go's regexp skips an empty match just after a match, where
		// Kotlin's gives "-a--c-" (spec.md 12).
		{String_Replace("abc", re("b*"), "-"), "-a-c-"},
	} {
		if c[0] != c[1] {
			t.Errorf("got %q, want %q", c[0], c[1])
		}
	}
	if !String_IsBlank("  \t") || !String_IsBlank("") || String_IsBlank("\u0085") || !String_IsNotBlank("a ") {
		t.Error("isBlank is not Kotlin's: whitespace is Unicode's separators and Java's controls")
	}
	// equals(ignoreCase) is Java's equalsIgnoreCase, one character at a
	// time: İ and ı are an i, a final sigma a sigma, ß no ss.
	if !String_Equals("İı", rt.Ptr("iI"), true) || !String_Equals("ΟΔΟΣ", rt.Ptr("οδος"), true) || String_Equals("ß", rt.Ptr("ss"), true) ||
		String_Equals("a", nil, true) || String_Equals("a", rt.Ptr("A"), false) || !String_Equals("a", rt.Ptr("a"), false) {
		t.Error("equals(ignoreCase) is not Java's equalsIgnoreCase")
	}
	if !String_StartsWith("+61 4", "+") || String_StartsWith("61", "+") || !List_IsNotEmpty(ListOf(1)) || List_IsNotEmpty(EmptyList[int]()) {
		t.Error("startsWith or isNotEmpty")
	}
	if !String_EndsWith("a.test/", "/") || String_EndsWith("a.test", "/") || !String_EndsWith("", "") {
		t.Error("endsWith")
	}
	// A list holds a value equal to one of its elements, as == has it.
	if l := ListOf(rt.Ptr("a"), nil); !List_Contains(l, rt.Ptr("a")) || !List_Contains(l, nil) || List_Contains(l, rt.Ptr("b")) || List_Contains(EmptyList[string](), "") {
		t.Error("contains on a list")
	}
	if EmptyList[int]() == nil || !math.IsInf(Decimal_ToDouble(Decimal("1e400")), 1) {
		t.Error("emptyList is nil, or a numeric past Double is not Infinity")
	}
	if rt.Equal(Decimal("1.50"), Decimal("1.5")) || !rt.Equal(Decimal("1.50"), Decimal("1.50")) {
		t.Error("a Decimal's == is not Java's, which counts the scale")
	}
	list := ListOf[int32](1, 2)
	*List_FirstOrNull(list), *List_SingleOrNull(list[1:]) = 8, 9
	*ListT_FirstOrNull_TToBoolean(list, func(x int32) bool { return x == 2 }) = 7
	if !slices.Equal(list, []int32{1, 2}) {
		t.Errorf("firstOrNull or singleOrNull gives a pointer into the list, which now holds %v", list)
	}
	var seen []int32
	List_ForEach(ListOf[int32](1, 2), func(x int32) rt.Unit { seen = append(seen, x); return rt.Unit{} })
	if !slices.Equal(seen, []int32{1, 2}) {
		t.Errorf("forEach saw %v", seen)
	}
	seen = nil
	Set_ForEach(Set_Plus(SetOf[int32](3, 1, 3), 2), func(x int32) rt.Unit { seen = append(seen, x); return rt.Unit{} })
	if !slices.Equal(seen, []int32{3, 1, 2}) {
		t.Errorf("a set's forEach saw %v", seen)
	}
	if got := RequireNotNull(rt.Ptr("x"), func() string { return "" }); got != "x" {
		t.Errorf("RequireNotNull gives %q", got)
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
			String_Replace("ab", re("(?P<l>a)"), c.replacement)
		}()
	}
	defer func() {
		if recover() == nil {
			t.Error("RequireNotNull of nil does not panic")
		}
	}()
	RequireNotNull[int](nil, func() string { return "gone" })
}

// split, padStart, toIntOrNull and toLongOrNull at their corners, each
// as Kotlin 2.4 gives it but for split("😀", ""): Kotlin's gives two
// lone surrogates, where a Kogo String never holds one (spec 3).
func TestSplitPadParseCorners(t *testing.T) {
	split := func(s, d string) string {
		return rt.ToString(String_Split(s, d)) + rt.ToString(int32(len(String_Split(s, d))))
	}
	zero := rt.Char('0')
	for _, c := range [][2]string{
		{split("", ","), "[]1"},
		{split(",", ","), "[, ]2"},
		{split("a::b", "::"), "[a, b]2"},
		{split("ab", ""), "[, a, b, ]4"},
		{split("😀", ""), "[, \uFFFD, \uFFFD, ]4"},
		{String_PadStart("😀", 3, &zero) + String_PadStart("abc", 2, nil) + String_PadStart("", 0, nil), "0😀abc"},
	} {
		if c[0] != c[1] {
			t.Errorf("got %q, want %q", c[0], c[1])
		}
	}
	for s, want := range map[string]string{
		"": "null", " 1": "null", "1 ": "null", "+": "null", "-": "null", "+-1": "null", "1.0": "null", "0x1": "null",
		"+7": "7", "-0": "0", "007": "7", "٣": "3", "2147483647": "2147483647", "2147483648": "null",
		"-2147483648": "-2147483648", "-2147483649": "null",
	} {
		if got := rt.ToString(String_ToIntOrNull(s)); got != want {
			t.Errorf("%q.toIntOrNull() is %s, want %s", s, got, want)
		}
	}
	for s, want := range map[string]string{
		"": "null", "-": "null", "9223372036854775807": "9223372036854775807", "9223372036854775808": "null",
		"-9223372036854775808": "-9223372036854775808", "-9223372036854775809": "null", "99999999999999999999": "null",
	} {
		if got := rt.ToString(String_ToLongOrNull(s)); got != want {
			t.Errorf("%q.toLongOrNull() is %s, want %s", s, got, want)
		}
	}
	defer func() {
		if got := recover(); got != "Desired length -1 is less than zero." {
			t.Errorf("padStart(-1) panics %v", got)
		}
	}()
	String_PadStart("a", -1, nil)
}

// A Decimal is a numeric as Postgres writes it, digit for digit, and
// goes back as it came. A null is no Decimal and no Uuid. The rest of
// db.go needs a database: emit's tests run it.
func TestPostgres(t *testing.T) {
	for _, text := range []string{"12.50", "-0.001", "1500", "NaN", "Infinity", "-Infinity"} {
		var back Decimal
		if n, err := Decimal(text).NumericValue(); err != nil || back.ScanNumeric(n) != nil || string(back) != text {
			t.Errorf("%s comes back as %s (%v)", text, back, err)
		}
	}
	if new(Decimal).ScanNumeric(pgtype.Numeric{}) == nil || new(Uuid).ScanUUID(pgtype.UUID{}) == nil {
		t.Error("a null is read as a value")
	}
}

// first, last, single, single { }, take, drop, dropLast, lastOrNull { },
// toMap and withIndex give Kotlin's values and panic
// with Kotlin's messages (spec.md section 8).
func TestListEnds(t *testing.T) {
	xs, none := ListOf[int32](1, 2, 3), EmptyList[int32]()
	if List_First(xs) != 1 || List_Last(xs) != 3 || List_Single(ListOf[int32](7)) != 7 || List_LastOrNull(none) != nil || *List_LastOrNull(xs) != 3 {
		t.Error("first, last, single or lastOrNull is wrong")
	}
	if !slices.Equal(List_Take(xs, 2), []int32{1, 2}) || !slices.Equal(List_Take(xs, 9), xs) || !slices.Equal(List_Drop(xs, 1), []int32{2, 3}) || len(List_Drop(xs, 9)) != 0 {
		t.Error("take or drop is wrong")
	}
	if !slices.Equal(List_DropLast(xs, 1), []int32{1, 2}) || len(List_DropLast(xs, 9)) != 0 || !slices.Equal(List_DropLast(xs, 0), xs) {
		t.Error("dropLast is wrong")
	}
	if *ListT_LastOrNull_TToBoolean(xs, func(x int32) bool { return x < 3 }) != 2 || ListT_LastOrNull_TToBoolean(none, func(int32) bool { return true }) != nil {
		t.Error("lastOrNull { } is wrong")
	}
	if m := List_ToMap(ListOf(Pair[int32, string]{1, "a"}, Pair[int32, string]{2, "b"}, Pair[int32, string]{1, "c"})); !slices.Equal(m.keys, []int32{1, 2}) || !slices.Equal(m.values, []string{"c", "b"}) {
		t.Errorf("toMap gives %v", m)
	}
	if w := List_WithIndex(ListOf("a", "b")); !slices.Equal(w, []Pair[int32, string]{{0, "a"}, {1, "b"}}) {
		t.Errorf("withIndex gives %v", w)
	}
	if List_Plus(List_Take(xs, 1), ListOf[int32](9)); !slices.Equal(xs, []int32{1, 2, 3}) {
		t.Errorf("plus on a take wrote into its list: %v", xs)
	}
	odd, big := func(x int32) bool { return x%2 == 1 }, func(x int32) bool { return x > 2 }
	if ListT_Single_TToBoolean(xs, big) != 3 || *ListT_SingleOrNull_TToBoolean(xs, big) != 3 || ListT_SingleOrNull_TToBoolean(xs, odd) != nil || ListT_SingleOrNull_TToBoolean(none, odd) != nil {
		t.Error("single { } or singleOrNull { } is wrong")
	}
	calls := 0
	yes := func(int32) bool { calls++; return true }
	func() { defer func() { recover() }(); ListT_Single_TToBoolean(xs, yes) }()
	if ListT_SingleOrNull_TToBoolean(xs, yes); calls != 4 {
		t.Errorf("single { } and singleOrNull { } called the predicate %d times, not 2 each, so one goes on past a second match", calls)
	}
	empty, more, negative := "List is empty.", "List has more than one element.", "Requested element count -1 is less than zero."
	for _, c := range []struct {
		f    func()
		want string
	}{
		{func() { List_First(none) }, empty},
		{func() { List_MinBy(none, func(x int32) int32 { return x }) }, empty},
		{func() { List_Last(none) }, empty},
		{func() { List_Single(none) }, empty},
		{func() { List_Single(xs) }, more},
		{func() { ListT_Single_TToBoolean(xs, func(x int32) bool { return x > 3 }) }, "Collection contains no element matching the predicate."},
		{func() { ListT_Single_TToBoolean(xs, odd) }, "Collection contains more than one matching element."},
		{func() { List_Take(xs, -1) }, negative},
		{func() { List_Drop(xs, -1) }, negative},
		{func() { List_DropLast(xs, -1) }, negative},
		{func() { String_Substring_Int_Int("abc", 5, 3) }, "Range [5, 3) out of bounds for length 3"},
		{func() { String_Substring_Int_Int("abc", 2, 1) }, "Range [2, 1) out of bounds for length 3"},
		{func() { String_Substring("abc", -1) }, "Range [-1, 3) out of bounds for length 3"},
		{func() { String_Substring("a😀", 4) }, "Range [4, 3) out of bounds for length 3"},
	} {
		func() {
			defer func() {
				if p := recover(); p != c.want {
					t.Errorf("panics with %v, want %s", p, c.want)
				}
			}()
			c.f()
		}()
	}
}

// firstOrNull with a predicate and contains(char), as Kotlin's:
// contains looks by UTF-16 units.
func TestOverloads(t *testing.T) {
	list := ListOf[int32](1, 2, 3)
	odd := func(x int32) bool { return x%2 == 1 }
	big := func(x int32) bool { return x > 1 }
	for _, c := range [][2]string{
		{rt.ToString(ListT_FirstOrNull_TToBoolean(list, odd)) + rt.ToString(ListT_FirstOrNull_TToBoolean(list, big)) + rt.ToString(ListT_FirstOrNull_TToBoolean(list, func(x int32) bool { return x > 3 })), "12null"},
		{rt.ToString(ListT_FirstOrNull_TToBoolean(EmptyList[int32](), odd)), "null"},
		{rt.ToString([]bool{String_Contains_Char("a@b", '@'), String_Contains_Char("ab", '@'), String_Contains_Char("😀", 0xDE00), String_Contains_Char("", 'a')}), "[true, false, true, false]"},
	} {
		if c[0] != c[1] {
			t.Errorf("got %q, want %q", c[0], c[1])
		}
	}
}

// A plain db.tx is rerun on a deadlock, as the server's Tx is, and on
// no other conflict: a serialization failure in it is a panic (spec.md
// 10.7).
func TestPlainTxRerunsDeadlock(t *testing.T) {
	ctx, pool := testPool(t)
	db := NewDb(ctx, pool)
	runs := 0
	got := Db_Tx(db, nil, func(Tx) int {
		if runs++; runs < 3 {
			panic(&pgconn.PgError{Code: "40P01"})
		}
		return runs
	})
	if got != 3 {
		t.Errorf("a plain db.tx deadlocked twice gave %d, want its third run's 3", got)
	}
	runs = 0
	defer func() {
		if p, _ := recover().(*pgconn.PgError); p == nil || p.Code != "40001" || runs != 1 {
			t.Errorf("a serialization failure in a plain db.tx ran it %d times and panicked with %v", runs, p)
		}
	}()
	Db_Tx(db, nil, func(Tx) rt.Unit {
		runs++
		panic(&pgconn.PgError{Code: "40001"})
	})
}

// A test's transaction is SERIALIZABLE, as RolledBack states it
// (spec/16-tests.md 16.2).
func TestRolledBackIsSerializable(t *testing.T) {
	ctx, pool := testPool(t)
	var level string
	RolledBack(NewDb(ctx, pool), func(tx Tx) {
		must(0, tx.tx.QueryRow(ctx, "show transaction_isolation").Scan(&level))
	})
	if level != "serializable" {
		t.Errorf("a test's transaction is at %q, want serializable", level)
	}
}

// testPool connects to the test database, closing it when t ends.
func testPool(t *testing.T) (context.Context, *pgxpool.Pool) {
	url := os.Getenv("KOGO_TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://kogo:kogo@127.0.0.1/kogo_test"
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return ctx, pool
}

// What the Kotlin check (kotlin/README.md) does not reach: Long's
// least value, a String key ordered by UTF-16 units as Kotlin's, a
// key Kotlin cannot compare, a list left as it was, and a map
// compared by its values as well as its keys.
func TestListCorners(t *testing.T) {
	if Abs(math.MinInt64) != math.MinInt64 || Abs(-3) != 3 || Long_ToInt(1<<32+5) != 5 {
		t.Error("abs or toInt is not Kotlin's")
	}
	// U+FFFD is one unit above a surrogate, and before an emoji in UTF-8.
	xs := ListOf("😀", "�", "a")
	if got := rt.ToString(List_SortedBy(xs, func(s string) string { return s })); got != "[a, 😀, �]" {
		t.Errorf("sortedBy orders strings as %s", got)
	}
	if rt.ToString(xs) != "[😀, �, a]" || List_Reversed(List[int32]{}) == nil || List_SortedBy(List[int32]{}, func(x int32) int32 { return x }) == nil {
		t.Error("reversed or sortedBy changed its list or gave nil")
	}
	if got := rt.ToString(List_DistinctBy(ListOf[int32](1, 2, 3, 4), func(x int32) Pair[bool, *int32] { return Pair[bool, *int32]{x > 2, nil} })); got != "[1, 3]" {
		t.Errorf("distinctBy gives %s", got)
	}
	if got := Set_MapNotNull(SetOf[int32](1, 2, 3), func(x int32) *int32 {
		if x == 2 {
			return nil
		}
		return rt.Ptr(x * 2)
	}); !slices.Equal(got, []int32{2, 6}) {
		t.Errorf("a set's mapNotNull gives %v", got)
	}
	a := List_GroupBy(ListOf[int32](1, 2), func(x int32) bool { return x > 1 })
	b := List_GroupBy(ListOf[int32](1, 3), func(x int32) bool { return x > 1 })
	if rt.Equal(a, b) || !rt.Equal(a, List_GroupBy(ListOf[int32](2, 1), func(x int32) bool { return x > 1 })) {
		t.Error("two maps compare by their keys alone, or by their order")
	}
	defer func() {
		if p := recover(); p == nil || !strings.HasPrefix(p.(string), "sortedBy, sortedByDescending and maxOrNull order by an Int") {
			t.Errorf("sortedBy by a list panics with %v", p)
		}
	}()
	List_SortedBy(ListOf[int32](1, 2), func(x int32) List[int32] { return ListOf(x) })
}

// execute gives an Int, and Postgres counts rows in 64 bits: a count
// past an Int is a panic that says so, never the Int its low bits
// make, which for 2,200,000,000 rows was -2094967296 (spec.md 10.4).
func TestAffectedPastInt(t *testing.T) {
	if got := affected(math.MaxInt32); got != math.MaxInt32 {
		t.Errorf("got %d", got)
	}
	defer func() {
		if p, want := recover(), "execute changed 2200000000 rows, more than the Int it gives can hold (spec.md 10.4)"; p != want {
			t.Errorf(" got %v\nwant %s", p, want)
		}
	}()
	affected(2_200_000_000)
}

// A pool is refused, naming the setting, unless every connection is
// in UTC and has a longest life (spec/15-operations.md 15.5, the database handle).
func TestCheckPool(t *testing.T) {
	for _, c := range []struct {
		edit func(*pgxpool.Config)
		want string
	}{
		{func(*pgxpool.Config) {}, "<nil>"},
		{func(c *pgxpool.Config) { delete(c.ConnConfig.RuntimeParams, "timezone") }, `the pool does not set timezone to UTC`},
		{func(c *pgxpool.Config) { c.ConnConfig.RuntimeParams["timezone"] = "Pacific/Chatham" }, `the pool does not set timezone to UTC`},
		{func(c *pgxpool.Config) {
			delete(c.ConnConfig.RuntimeParams, "timezone")
			c.ConnConfig.RuntimeParams["TimeZone"] = "UTC"
		}, "<nil>"},
		{func(c *pgxpool.Config) { c.ConnConfig.RuntimeParams["TimeZone"] = "Pacific/Chatham" }, `the pool does not set timezone to UTC`},
		{func(c *pgxpool.Config) { c.MaxConnLifetime = 0 }, "the pool's MaxConnLifetime is not above 0"},
	} {
		cfg := must(pgxpool.ParseConfig("postgres://kogo:kogo@127.0.0.1/kogo_test?timezone=UTC"))
		c.edit(cfg)
		pool := must(pgxpool.NewWithConfig(context.Background(), cfg)) // it connects when first asked
		func() {
			defer func() {
				if p := fmt.Sprint(recover()); !strings.HasPrefix(p, c.want) {
					t.Errorf("CheckPool says %s, want %s", p, c.want)
				}
			}()
			CheckPool(pool)
		}()
		pool.Close()
	}
}

// == on a Regex panics where the checker cannot see one compared, as
// in a list's contains: Kotlin compares two by identity, not pattern.
func TestRegexEqual(t *testing.T) {
	defer func() {
		if p := recover(); p != "a Regex cannot be compared: Kotlin compares it by identity, not by what it holds" {
			t.Errorf("== on two Regexes panics with %v", p)
		}
	}()
	List_Contains(ListOf(Regex_fun("a+")), Regex_fun("a+"))
	t.Error("== on two Regexes answers")
}

// db.tx, both forms, reruns once on a unique violation (spec.md 10.7).
func TestTxRerunsUniqueOnce(t *testing.T) {
	ctx, pool := testPool(t)
	for _, serializable := range []*bool{nil, new(true)} {
		runs := 0
		got := Db_Tx(NewDb(ctx, pool), serializable, func(Tx) int {
			if runs++; runs == 1 {
				panic(&pgconn.PgError{Code: "23505"})
			}
			return runs
		})
		if got != 2 {
			t.Errorf("db.tx(serializable = %v) that met a unique violation once gave %d, want its second run's 2", serializable != nil, got)
		}
	}
}

// The names DEV-1418 added, each at the corner Kotlin gives it: sumOf
// of Doubles, coerceIn's empty range, minOf's NaN and -0.0, lines'
// three line breaks and last "", split's empty ends, and a Uuid's
// lower case.
func TestDaemonPdfStripeNames(t *testing.T) {
	half := func(x int32) float64 { return float64(x) / 2 }
	id := Uuid_ParseOrNull("01934F2A-BCDE-7F01-89AB-CDEF01234567")
	for _, c := range [][2]string{
		{rt.ToString(ListT_SumOf_TToDouble(ListOf[int32](1, 2), half)) + " " + rt.ToString(ListT_SumOf_TToDouble(EmptyList[int32](), half)), "1.5 0.0"},
		{rt.ToString(Long_CoerceIn(5, 0, 3)) + rt.ToString(Long_CoerceIn(-5, 0, 3)) + rt.ToString(Int_CoerceIn(2, 2, 2)), "302"},
		{rt.ToString(MinOf(0.0, math.Copysign(0, -1))) + " " + rt.ToString(MinOf(math.Copysign(0, -1), 0.0)) + " " + rt.ToString(MinOf(1, math.NaN())), "-0.0 -0.0 NaN"},
		{rt.ToString(String_Lines("a\r\nb\rc\n")) + rt.ToString(String_Lines("")) + rt.ToString(String_Lines("\r\r\n\n")), "[a, b, c, ][][, , , ]"},
		{rt.ToString(Regex_fun(`\s+`).Split(" a  b ")) + rt.ToString(Regex_fun("a").Split("")) + rt.ToString(Regex_fun(",").Split("x")), "[, a, b, ][][x]"},
		{fmt.Sprint(len(String_Lines("")), len(Regex_fun("a").Split(""))), "1 1"},
		{rt.ToString(Regex_fun("b*").Split("abc")), "[, a, c, ]"},
		{rt.ToString(Regex_fun("").Split("😀")), "[, 😀, ]"},
		{Uuid_ToString(*id), "01934f2a-bcde-7f01-89ab-cdef01234567"},
	} {
		if c[0] != c[1] {
			t.Errorf("got %q, want %q", c[0], c[1])
		}
	}
	for _, empty := range []func(){func() { Long_CoerceIn(1, 3, 2) }, func() { Int_CoerceIn(1, 3, 2) }} {
		func() {
			defer func() {
				if got := recover(); got != "Cannot coerce value to an empty range: maximum 2 is less than minimum 3." {
					t.Errorf("coerceIn(3, 2) panics %v", got)
				}
			}()
			empty()
		}()
	}
}

// A String is read by UTF-16 unit, with Java's answers: indexOf and
// startsWith from an offset, a half of a pair found inside it, and
// text[i]'s message for an index outside the text.
func TestTextByChar(t *testing.T) {
	from := func(n int32) *int32 { return &n }
	for _, c := range [][2]string{
		{rt.ToString([]int32{Char_Code(String_Get("a😀b", 0)), Char_Code(String_Get("a😀b", 1)), Char_Code(String_Get("a😀b", 3))}), "[97, 55357, 98]"},
		{rt.ToString([]int32{String_IndexOf_String_Int("abc", "", from(5)), String_IndexOf_String_Int("abc", "", from(-2)), String_IndexOf_String_Int("a😀b", "b", from(1)), String_IndexOf_String_Int("abcabc", "bc", nil), String_IndexOf_String_Int("abcabc", "bc", from(2)), String_IndexOf_String_Int("ab", "abc", nil)}), "[3, 0, 3, 1, 4, -1]"},
		{rt.ToString([]int32{String_IndexOf("a😀b", 0xDE00, from(0)), String_IndexOf("abc", 'c', from(-5)), String_IndexOf("abc", 'a', from(1)), String_IndexOf("abc", 'a', from(9)), String_IndexOf("", 'a', nil)}), "[2, 2, -1, -1, -1]"},
		{rt.ToString([]bool{String_StartsWith_String_Int("abc", "", 3), String_StartsWith_String_Int("abc", "", 4), String_StartsWith_String_Int("abc", "a", -1), String_StartsWith_String_Int("a😀b", "b", 3), String_StartsWith_String_Int("a😀b", "😀", 1), String_StartsWith_String_Int("abc", "bcd", 1)}), "[true, false, false, true, true, false]"},
	} {
		if c[0] != c[1] {
			t.Errorf("got %q, want %q", c[0], c[1])
		}
	}
	for _, i := range []int32{4, -1} {
		func() {
			defer func() {
				if want := fmt.Sprintf("Index %d out of bounds for length 4", i); recover() != want {
					t.Errorf("text[%d] does not panic with %s", i, want)
				}
			}()
			String_Get("a😀b", i)
		}()
	}
}

// isDigit, isWhitespace and digitToInt read Go's Unicode 17.0 tables,
// which agree with Java 21's, 15.0, on every UTF-16 unit, as found by
// running both over all 65536: a Go of another Unicode fails here, and
// the three are compared with Java 21's again before this test changes.
func TestCharTables(t *testing.T) {
	if unicode.Version != "17.0.0" {
		t.Fatalf("Go's Unicode is %s: compare isDigit, isWhitespace and digitToInt with Java 21's again", unicode.Version)
	}
	for _, c := range []struct {
		c     rt.Char
		digit bool
	}{
		{'7', true}, {'٣', true}, {'a', false}, {'_', false}, {' ', false},
		{'Ⅻ', false}, {'²', false}, {0xD83D, false}, {0xDE00, false},
	} {
		if Char_IsDigit(c.c) != c.digit {
			t.Errorf("%U: isDigit %v, want %v", rune(c.c), Char_IsDigit(c.c), c.digit)
		}
	}
}
