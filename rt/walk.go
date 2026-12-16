package rt

import (
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf16"
)

// A data class is a struct whose first field is blank and tagged
// kogo:"Name", or kogo:"Name,object" for a data object, and whose
// other fields are tagged with their property's name. A type that Go
// implements is compared by its exported fields, unless it embeds
// Unordered, and has a String method for its text. One with fields
// and none exported, a handle or an Re2, is compared by identity in
// Kotlin and panics here: no two of them are quietly equal.

// Unordered, embedded in a collection that Go implements, has == compare
// the collection's Keys, each held once, regardless of order. Only a
// type that embeds it is such a collection, so a data class with a
// keys() member is still compared by its properties.
type Unordered struct{}

func (Unordered) unordered() {}

type unordered interface {
	unordered()
	Keys() reflect.Value // a slice
}

// Equal is a == b for any two Kogo values (spec.md section 3): null
// is nil, a T? holding a value is equal to that T, lists and data
// classes are compared part by part, sets regardless of order, and a
// Double as Kotlin's equals compares it, so NaN is equal to NaN and
// 0.0 is not equal to -0.0. A ByteArray is equal only to itself, as
// Kotlin compares one by identity: the same bytes in memory, and any
// two of no bytes, which Go cannot tell apart. A function, an Re2, a
// MatchResult or a handle panics, as Kotlin compares none by what it
// holds. The checker refuses == where it sees any of these, and cannot
// see one behind a type parameter or in a contains, an in, or a Set's
// or a Map's keys.
func Equal(a, b any) bool { return equal(reflect.ValueOf(a), reflect.ValueOf(b)) }

// EqualDouble is a == b for two Double? values as Kotlin compares
// two that are each a Double or a Double?: IEEE's ==, so NaN is not
// equal to NaN and 0.0 is equal to -0.0, once neither is null.
func EqualDouble(a, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// EqualBy is a == b for two T? values, each a T that has its own ==,
// eq: a null is equal to null alone, and two values are compared by eq.
func EqualBy[T any](a, b *T, eq func(T, T) bool) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return eq(*a, *b)
}

// owns holds the == the emitter wrote for each type of the program's
// that a collection compares, keyed by the type; init fills it.
var owns = map[reflect.Type]any{}

// Own records eq as the == of T's values, for OwnEqual to give: the
// emitter calls it from init for each data class and sealed interface
// it wrote an == for.
func Own[T any](eq func(T, T) bool) { owns[reflect.TypeFor[T]()] = eq }

// OwnEqual gives T's own ==, as Own recorded it, or nil where none was:
// a type Go implements, or one no collection compares.
func OwnEqual[T any]() func(T, T) bool {
	eq, _ := owns[reflect.TypeFor[T]()].(func(T, T) bool)
	return eq
}

// SameDouble is a == b for two Doubles as a data class's == compares
// them, by Kotlin's equals: NaN is equal to NaN, and 0.0 is not equal
// to -0.0.
func SameDouble(a, b float64) bool {
	return a == b && math.Signbit(a) == math.Signbit(b) || a != a && b != b
}

// strip gives the value inside pointers and interfaces, or the zero
// Value for null.
func strip(v reflect.Value) reflect.Value {
	for v.IsValid() && (v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface) {
		if v.IsNil() {
			return reflect.Value{}
		}
		v = v.Elem()
	}
	return v
}

// origin names a type without its type arguments: an Ok<Int> held as
// an Outcome<Int?> is still an Ok.
func origin(t reflect.Type) string {
	name, _, _ := strings.Cut(t.Name(), "[")
	return t.PkgPath() + "." + name
}

// sameKeys is whether two slices, each holding a key once, hold the
// same keys in any order.
func sameKeys(xs, ys reflect.Value) bool {
	if xs.Len() != ys.Len() {
		return false
	}
next:
	for i := range xs.Len() {
		for j := range ys.Len() {
			if equal(xs.Index(i), ys.Index(j)) {
				continue next
			}
		}
		return false
	}
	return true
}

func equal(a, b reflect.Value) bool {
	a, b = strip(a), strip(b)
	if !a.IsValid() || !b.IsValid() {
		return a.IsValid() == b.IsValid()
	}
	if a.Kind() == reflect.Func || b.Kind() == reflect.Func {
		panic("a function cannot be compared")
	}
	if isBytes(a) || isBytes(b) {
		return isBytes(a) && isBytes(b) && a.Len() == b.Len() && (a.Len() == 0 || a.Pointer() == b.Pointer())
	}
	if a.Kind() != b.Kind() {
		return false
	}
	switch a.Kind() {
	case reflect.Bool:
		return a.Bool() == b.Bool()
	case reflect.Int32, reflect.Int64:
		return a.Int() == b.Int()
	case reflect.Uint16, reflect.Uint8: // a Char, and a byte of a Uuid
		return a.Uint() == b.Uint()
	case reflect.Float64:
		return SameDouble(a.Float(), b.Float())
	case reflect.String:
		return a.Type() == b.Type() && a.String() == b.String()
	case reflect.Slice, reflect.Array: // an array is a Uuid's bytes
		if a.Len() != b.Len() {
			return false
		}
		for i := range a.Len() {
			if !equal(a.Index(i), b.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Struct:
		if origin(a.Type()) != origin(b.Type()) {
			return false
		}
		if x, ok := a.Interface().(unordered); ok {
			return sameKeys(x.Keys(), b.Interface().(unordered).Keys())
		}
		if a.NumField() > 0 && isHandle(a.Type()) {
			panic("a " + strings.TrimPrefix(origin(a.Type()), a.Type().PkgPath()+".") + " cannot be compared: Kotlin compares it by identity, not by what it holds")
		}
		for i := range a.NumField() {
			if a.Type().Field(i).IsExported() && !equal(a.Field(i), b.Field(i)) {
				return false
			}
		}
		return true
	}
	return false
}

// isBytes reports whether v is a ByteArray (prelude/kogo), which this
// package cannot import.
func isBytes(v reflect.Value) bool {
	return v.Kind() == reflect.Slice && v.Type().Name() == "ByteArray" && v.Type().PkgPath() == "github.com/Cloud-Limo/kogo/prelude/kogo"
}

// isHandle reports whether a struct is no value of Kogo's, whose fields
// neither == nor its text reads: its first field has no kogo tag and
// none is exported. A handle is one (spec.md 3), and so is a type of
// the prelude's with no String, as a MatchResult: their Go fields may
// panic or cycle.
func isHandle(t reflect.Type) bool {
	for i := range t.NumField() {
		if i == 0 && t.Field(0).Tag.Get("kogo") != "" || t.Field(i).IsExported() {
			return false
		}
	}
	return true
}

// ToString is x.toString(), and the text of x in a string template,
// as Kotlin writes it. It panics at a handle, or another type with no
// text (spec.md 3), which check refuses where it sees one.
func ToString(x any) string { return text(reflect.ValueOf(x)) }

func text(v reflect.Value) string {
	if v = strip(v); !v.IsValid() {
		return "null"
	}
	if v.CanInterface() {
		if s, ok := v.Interface().(interface{ String() string }); ok {
			return s.String()
		}
	}
	switch v.Kind() {
	case reflect.Bool:
		return strconv.FormatBool(v.Bool())
	case reflect.Int32, reflect.Int64:
		return strconv.FormatInt(v.Int(), 10)
	case reflect.Float64:
		return double(v.Float())
	case reflect.String:
		return v.String()
	case reflect.Slice:
		parts := make([]string, v.Len())
		for i := range parts {
			if isBytes(v) { // as a data class's toString writes one
				parts[i] = strconv.Itoa(int(int8(v.Index(i).Uint())))
			} else {
				parts[i] = text(v.Index(i))
			}
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case reflect.Struct:
		t := v.Type()
		if isHandle(t) { // check refuses a handle where it sees one (spec.md 3)
			panic("a " + strings.TrimPrefix(origin(t), t.PkgPath()+".") + " has no text: write what it answers, or the other properties")
		}
		name, object := strings.CutSuffix(t.Field(0).Tag.Get("kogo"), ",object")
		if object {
			return name
		}
		var parts []string
		for i := 1; i < t.NumField(); i++ {
			parts = append(parts, t.Field(i).Tag.Get("kogo")+"="+text(v.Field(i)))
		}
		return name + "(" + strings.Join(parts, ", ") + ")"
	}
	return "function"
}

// String is a Char's text. check refuses each Char made into text
// that it sees, a literal aside (spec.md 3), so half of a surrogate
// pair reaches here only behind a type parameter or an interface: no
// String holds it, and it panics where Kotlin would answer the half.
func (c Char) String() string {
	if utf16.IsSurrogate(rune(c)) {
		panic(fmt.Sprintf("half of a surrogate pair, U+%04X, cannot become text, since a String never holds one: build the text from the String the Char came from (spec.md section 3)", uint16(c)))
	}
	return string(rune(c))
}

// double writes a Double as Kotlin does: the shortest digits that
// give the number back, with a point always, and with an exponent
// below 0.001 and from 10,000,000 up.
func double(f float64) string {
	switch {
	case f != f:
		return "NaN"
	case math.IsInf(f, 0):
		return strings.TrimPrefix(strconv.FormatFloat(f, 'f', -1, 64), "+") + "inity"
	case f == 0 || math.Abs(f) >= 1e-3 && math.Abs(f) < 1e7:
		s := strconv.FormatFloat(f, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			s += ".0"
		}
		return s
	}
	mantissa, exp, _ := strings.Cut(strconv.FormatFloat(f, 'e', -1, 64), "e")
	if !strings.Contains(mantissa, ".") { // Java writes the closest two digits
		mantissa, exp, _ = strings.Cut(strconv.FormatFloat(f, 'e', 1, 64), "e")
	}
	n, _ := strconv.Atoi(exp)
	return mantissa + "E" + strconv.Itoa(n)
}
