package test

// Kotlin's assertions, in Kogo's package kogo.test
// (prelude/test.kg). One that fails panics with the message Kotlin's
// gives, which fails the test that called it.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// said gives Kotlin's message: the caller's, a full stop and what the
// assertion says.
func said(message **string, what string) string {
	if message != nil && *message != nil {
		return **message + ". " + what
	}
	return what
}

// or gives the caller's message alone where it has one, as Kotlin's
// assertTrue, assertFalse and fail do.
func or(message **string, what string) string {
	if message != nil && *message != nil {
		return **message
	}
	return what
}

func AssertEquals[T any](expected, actual T, message **string) rt.Unit {
	if !rt.Equal(expected, actual) {
		panic(said(message, "Expected <"+rt.ToString(expected)+">, actual <"+rt.ToString(actual)+">."))
	}
	return rt.Unit{}
}

func AssertNotEquals[T any](illegal, actual T, message **string) rt.Unit {
	if rt.Equal(illegal, actual) {
		panic(said(message, "Illegal value: <"+rt.ToString(actual)+">."))
	}
	return rt.Unit{}
}

func AssertTrue(actual bool, message **string) rt.Unit {
	if !actual {
		panic(or(message, "Expected value to be true."))
	}
	return rt.Unit{}
}

func AssertFalse(actual bool, message **string) rt.Unit {
	if actual {
		panic(or(message, "Expected value to be false."))
	}
	return rt.Unit{}
}

func AssertNull[T any](actual *T, message **string) rt.Unit {
	if actual != nil {
		panic(said(message, "Expected value to be null, but was: <"+rt.ToString(*actual)+">."))
	}
	return rt.Unit{}
}

func AssertNotNull[T any](actual *T, message **string) T {
	if actual == nil {
		panic(said(message, "Expected value to be not null."))
	}
	return *actual
}

func AssertContains_ListT_T_StringOrNull[T any](iterable []T, element T, message **string) rt.Unit {
	if !slices.ContainsFunc(iterable, func(x T) bool { return rt.Equal(x, element) }) {
		panic(said(message, "Expected the collection to contain the element.\nCollection <"+rt.ToString(iterable)+">, element <"+rt.ToString(element)+">."))
	}
	return rt.Unit{}
}

func AssertContains_String_String_StringOrNull(charSequence, other string, message **string) rt.Unit {
	if !strings.Contains(charSequence, other) {
		panic(said(message, "Expected the char sequence to contain the substring.\nCharSequence <"+charSequence+">, substring <"+other+">, ignoreCase <false>."))
	}
	return rt.Unit{}
}

// Fail panics with the message, or with Kotlin's null where there is
// none.
func Fail(message **string) rt.Nothing { panic(or(message, "null")) }

// AssertContentEquals is Kotlin's for two ByteArrays: their bytes
// compared one by one, and written as Kotlin writes a byte, signed.
func AssertContentEquals(expected, actual kogo.ByteArray, message **string) rt.Unit {
	text := func(b kogo.ByteArray) string {
		s := make([]string, len(b))
		for i, x := range b {
			s[i] = strconv.Itoa(int(int8(x)))
		}
		return "[" + strings.Join(s, ", ") + "]"
	}
	both := "\nExpected <" + text(expected) + ">, actual <" + text(actual) + ">."
	if len(expected) != len(actual) {
		panic(said(message, fmt.Sprintf("Array sizes differ. Expected size is %d, actual size is %d.", len(expected), len(actual))+both))
	}
	for i := range expected {
		if expected[i] != actual[i] {
			panic(said(message, fmt.Sprintf("Array elements differ at index %d. Expected element <%d>, actual element <%d>.", i, int8(expected[i]), int8(actual[i]))+both))
		}
	}
	return rt.Unit{}
}
