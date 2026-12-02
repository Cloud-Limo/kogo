package test

import (
	"testing"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// Each assertion that fails panics with the message Kotlin's
// gives (2.2, DefaultAsserter), and one that holds does nothing.
func TestMessages(t *testing.T) {
	said := rt.Ptr(rt.Ptr("the total"))
	for want, assert := range map[string]func(){
		"Expected <1>, actual <2>.":                 func() { AssertEquals[int32](1, 2, nil) },
		"the total. Expected <a>, actual <null>.":   func() { AssertEquals(rt.Ptr("a"), nil, said) },
		"Illegal value: <[1, 2]>.":                  func() { AssertNotEquals([]int32{1, 2}, []int32{1, 2}, nil) },
		"Expected value to be true.":                func() { AssertTrue(false, nil) },
		"the total":                                 func() { AssertTrue(false, said) },
		"Expected value to be false.":               func() { AssertFalse(true, nil) },
		"Expected value to be null, but was: <7>.":  func() { AssertNull(rt.Ptr(int32(7)), nil) },
		"Expected value to be not null.":            func() { AssertNotNull[int32](nil, nil) },
		"the total. Expected value to be not null.": func() { AssertNotNull[int32](nil, said) },
		"Expected the collection to contain the element.\nCollection <[1, 2]>, element <3>.": func() {
			AssertContains_ListT_T_StringOrNull([]int32{1, 2}, 3, nil)
		},
		"Expected the char sequence to contain the substring.\nCharSequence <abc>, substring <d>, ignoreCase <false>.": func() {
			AssertContains_String_String_StringOrNull("abc", "d", nil)
		},
		"Array elements differ at index 1. Expected element <-1>, actual element <98>.\nExpected <[97, -1]>, actual <[97, 98]>.": func() {
			AssertContentEquals(kogo.ByteArray{97, 255}, kogo.ByteArray("ab"), nil)
		},
		"the total. Array sizes differ. Expected size is 1, actual size is 0.\nExpected <[97]>, actual <[]>.": func() {
			AssertContentEquals(kogo.ByteArray("a"), kogo.ByteArray{}, said)
		},
		"no such case": func() { Fail(rt.Ptr(rt.Ptr("no such case"))) },
		"null":         func() { Fail(nil) },
		"": func() { // each holds
			AssertEquals([]int32{1}, []int32{1}, nil)
			AssertNotEquals[int32](1, 2, nil)
			AssertTrue(true, nil)
			AssertFalse(false, nil)
			AssertNull[int32](nil, nil)
			AssertEquals(int32(7), AssertNotNull(rt.Ptr(int32(7)), nil), nil)
			AssertContains_ListT_T_StringOrNull([]string{"a"}, "a", nil)
			AssertContains_String_String_StringOrNull("abc", "bc", nil)
			AssertContentEquals(kogo.ByteArray("ab"), kogo.ByteArray("ab"), nil)
		},
	} {
		func() {
			defer func() {
				if got := recover(); got != nil && got != want || got == nil && want != "" {
					t.Errorf("got %v, want %q", got, want)
				}
			}()
			assert()
		}()
	}
}
