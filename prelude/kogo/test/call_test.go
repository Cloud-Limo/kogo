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
		{func() any { return CalledA_Refused_ListString[int32](refused, nil) }, "Sign in."},
		{func() any { return CalledA_Ok_fun[int32](refused) }, "the call was refused: Sign in."},
		{func() any { return Called_Cookies[int32](forbidden) }, "the call was refused by its list's check: Open the page."},
		{func() any { return CalledA_Refused_ListString[int32](forbidden, nil) }, "the call was refused by its list's check: Open the page."},
		{func() any { return CalledA_Refused_ListString[int32](ok, nil) }, "the call was not refused: it answered 7"},
		{func() any { return CalledA_Refused_ListString[int32](refused, &kogo.List[string]{"+ shop"}) }, plain},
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

// A test's request() is a POST of JSON, as a browser's call must send
// (spec 15.5), so an operation that reads the type sees what it would
// be served.
func TestRequestSendsJSON(t *testing.T) {
	got := rpc.Request_Header(Request(), "Content-Type")
	if got == nil {
		t.Fatal("request() has no Content-Type, want application/json")
	} else if *got != "application/json" {
		t.Errorf("request()'s Content-Type is %q, want application/json", *got)
	}
}
