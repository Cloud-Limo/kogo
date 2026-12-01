package test

import (
	"fmt"
	"testing"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/prelude/kogo/rpc"
)

// Each reader of a call's answer gives what it names, or fails the
// test and says what was answered instead.
func TestCalledReaders(t *testing.T) {
	var ok Called[int32] = Called_Ok[int32]{Value: 7, Cookies: kogo.List[rpc.Cookie]{{Name: "desk"}}}
	var refused Called[int32] = Called_Refused{Message: "Sign in."}
	var forbidden Called[int32] = Called_Forbidden{Message: "Open the page."}
	for _, c := range []struct {
		read func() any
		want string
	}{
		{func() any { return CalledA_Ok_fun[int32](ok) }, "7"},
		{func() any { return Called_Cookies[int32](ok)[0].Name }, "desk"},
		{func() any { return CalledA_Refused_fun[int32](refused) }, "Sign in."},
		{func() any { return CalledA_Ok_fun[int32](refused) }, "the call was refused: Sign in."},
		{func() any { return Called_Cookies[int32](forbidden) }, "the call was refused by its list's check: Open the page."},
		{func() any { return CalledA_Refused_fun[int32](forbidden) }, "the call was refused by its list's check: Open the page."},
		{func() any { return CalledA_Refused_fun[int32](ok) }, "the call was not refused: it answered 7"},
	} {
		got := func() (got any) {
			defer func() {
				if p := recover(); p != nil {
					got = p
				}
			}()
			return c.read()
		}()
		if fmt.Sprint(got) != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}
