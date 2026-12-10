package rt

import (
	"math"
	"reflect"
	"slices"
	"testing"
)

type leg struct {
	_     struct{} `kogo:"Leg"`
	From  string   `kogo:"from"`
	Via   *string  `kogo:"via"`
	Stops []int32  `kogo:"stops"`
}

type dot struct {
	_ struct{} `kogo:"Dot,object"`
}

type box[T any] struct {
	_     struct{} `kogo:"Box"`
	Value T        `kogo:"value"`
}

// bag is a data class whose members are named as a collection's are.
type bag struct {
	_    struct{} `kogo:"Bag"`
	Id   int32    `kogo:"id"`
	Tags []any    `kogo:"tags"`
}

func (b bag) Elements() []any     { return b.Tags }
func (b bag) Keys() reflect.Value { return reflect.ValueOf(b.Tags) }

// pile is a collection Go implements whose keys == compares in any order.
type pile struct {
	Unordered
	keys []int32
}

func (p pile) Keys() reflect.Value { return reflect.ValueOf(p.keys) }

// == walks both values (spec.md section 3): a T? is its value or
// null, and never its address.
func TestEqual(t *testing.T) {
	a, b := "B", "B"
	var none *int32
	var shape any = dot{}
	nan := math.NaN()
	for _, c := range []struct {
		a, b any
		want bool
	}{
		{leg{From: "A", Via: &a, Stops: []int32{1}}, leg{From: "A", Via: &b, Stops: []int32{1}}, true},
		{leg{From: "A", Via: &a}, leg{From: "A"}, false},
		{leg{Stops: []int32{1, 2}}, leg{Stops: []int32{1}}, false},
		{Ptr(int32(5)), int32(5), true}, // an Int? and an Int
		{none, nil, true},
		{none, int32(0), false},
		{&shape, dot{}, true},                                   // a Shape? holding Dot, and Dot
		{box[any]{Value: int32(1)}, box[int32]{Value: 1}, true}, // an Ok<Int> held as an Outcome<Int?>
		{box[int32]{Value: 1}, dot{}, false},
		{nan, nan, true}, // as Kotlin's equals has it, for a Double inside a value
		{0.0, math.Copysign(0, -1), false},
		{Char('a'), Char('a'), true},
		{bag{Id: 1, Tags: []any{"a"}}, bag{Id: 2, Tags: []any{"a"}}, false}, // not a set
		{pile{keys: []int32{1, 2}}, pile{keys: []int32{2, 1}}, true},
		{pile{keys: []int32{1, 2}}, pile{keys: []int32{1, 3}}, false},
		{pile{keys: []int32{1}}, pile{keys: []int32{1, 2}}, false},
		{[]Unit{{}}, []Unit{{}}, true}, // a type with no fields has one value
	} {
		if got := Equal(c.a, c.b); got != c.want {
			t.Errorf("Equal(%v, %v) is %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

// handle is a type Go implements with no exported field, as a Db or a
// Regex is: Kotlin compares one by identity, so == panics on it rather
// than answer true for any two.
type handle struct{ name string }

func TestEqualHandle(t *testing.T) {
	defer func() {
		if p := recover(); p != "a handle cannot be compared: Kotlin compares it by identity, not by what it holds" {
			t.Errorf("== on two handles panics with %v", p)
		}
	}()
	Equal([]handle{{"a"}}, []handle{{"b"}})
	t.Error("== on two handles answers")
}

// Nor is one written: its Go fields are no text, and may panic or
// cycle, so a handle behind a type parameter, or another type with no
// text, panics in its own words.
func TestToStringHandle(t *testing.T) {
	defer func() {
		if p := recover(); p != "a handle has no text: write what it answers, or the other properties" {
			t.Errorf("the text of a handle panics with %v", p)
		}
	}()
	ToString([]handle{{"a"}})
	t.Error("the text of a handle is written")
}

// toString() writes what Kotlin writes.
func TestToString(t *testing.T) {
	via, tenth := "B", 0.1 // a variable, so that Go adds as a program does
	for _, c := range []struct {
		x    any
		want string
	}{
		{leg{From: "A", Via: &via, Stops: []int32{1, 2}}, "Leg(from=A, via=B, stops=[1, 2])"},
		{leg{From: "A"}, "Leg(from=A, via=null, stops=[])"},
		{dot{}, "Dot"},
		{nil, "null"},
		{true, "true"},
		{int64(-7), "-7"},
		{Char('x'), "x"},
		{Char(0xE9), "é"},
		{Unit{}, "kotlin.Unit"},
		{1.0, "1.0"},
		{tenth + 0.2, "0.30000000000000004"},
		{-0.0015, "-0.0015"},
		{0.0001, "1.0E-4"},
		{9999999.0, "9999999.0"},
		{1.0e7, "1.0E7"},
		{1.5e300, "1.5E300"},
		{math.SmallestNonzeroFloat64, "4.9E-324"}, // Java's closest two digits
		{-2 * math.SmallestNonzeroFloat64, "-9.9E-324"},
		{20 * math.SmallestNonzeroFloat64, "9.9E-323"},
		{math.Copysign(0, -1), "-0.0"},
		{math.NaN(), "NaN"},
		{math.Inf(-1), "-Infinity"},
	} {
		if got := ToString(c.x); got != c.want {
			t.Errorf("ToString(%v) is %s, want %s", c.x, got, c.want)
		}
	}
}

// A range holds both its ends, an until not its last, and neither
// runs past the largest Int.
func TestRanges(t *testing.T) {
	for _, c := range []struct {
		got  []int32
		want []int32
	}{
		{slices.Collect(Range[int32](1, 3)), []int32{1, 2, 3}},
		{slices.Collect(Until[int32](1, 3)), []int32{1, 2}},
		{slices.Collect(Range[int32](3, 1)), nil},
		{slices.Collect(Range[int32](math.MaxInt32-1, math.MaxInt32)), []int32{math.MaxInt32 - 1, math.MaxInt32}},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("got %v, want %v", c.got, c.want)
		}
	}
	if !In(1, 3, 3) || InUntil(1, 3, 3) || In(1, 3, 0) {
		t.Error("In holds both ends, and InUntil not its last")
	}
}

// A whole number divided by zero panics with Kotlin's message (spec.md
// section 8); a Double divided by zero is an infinity or NaN.
func TestByZero(t *testing.T) {
	for name, f := range map[string]func(){
		"Int /":  func() { Div[int32](7, 0) },
		"Int %":  func() { Rem[int32](7, 0) },
		"Long /": func() { Div[int64](7, 0) },
		"Long %": func() { Rem[int64](7, 0) },
	} {
		func() {
			defer func() {
				if p := recover(); p != "/ by zero" {
					t.Errorf("%s 0 panics with %v, want / by zero", name, p)
				}
			}()
			f()
		}()
	}
	if got := Div(1.0, 0); !math.IsInf(got, 1) {
		t.Errorf("1.0 / 0.0 is %v, want Infinity", got)
	}
	if got := Div(0.0, 0); !math.IsNaN(got) {
		t.Errorf("0.0 / 0.0 is %v, want NaN", got)
	}
}

// Or and OrNull give the left side when it is not null, and only
// then leave the right side uncalled.
func TestOr(t *testing.T) {
	calls := 0
	right := func() int32 { calls++; return 2 }
	if got := Or(Ptr[int32](1), right); got != 1 || calls != 0 {
		t.Errorf("Or(1, right) = %d with %d calls, want 1 with none", got, calls)
	}
	if got := Or(nil, right); got != 2 || calls != 1 {
		t.Errorf("Or(nil, right) = %d with %d calls, want 2 with one", got, calls)
	}
	x, calls := Ptr[int32](1), 0
	rightNull := func() *int32 { calls++; return nil }
	if got := OrNull(x, rightNull); got != x || calls != 0 {
		t.Errorf("OrNull(x, right) = %v with %d calls, want x with none", got, calls)
	}
	if got := OrNull(nil, rightNull); got != nil || calls != 1 {
		t.Errorf("OrNull(nil, right) = %v with %d calls, want nil with one", got, calls)
	}
}

// Safe calls the member with the receiver's value only when the
// receiver is not null.
func TestSafe(t *testing.T) {
	calls := 0
	member := func(n int32) *int32 { calls++; return Ptr(n + 1) }
	if got := Safe(Ptr[int32](1), member); got == nil || *got != 2 || calls != 1 {
		t.Errorf("Safe(1, member) = %v with %d calls, want 2 with one", got, calls)
	}
	if got := Safe(nil, member); got != nil || calls != 1 {
		t.Errorf("Safe(nil, member) = %v with %d calls, want nil with none more", got, calls)
	}
}
