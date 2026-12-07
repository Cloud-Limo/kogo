package test

import (
	"fmt"
	"sync"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/prelude/kogo/rpc"
)

// A test's call through a list's row (spec/16-tests.md 16.5).

// Called and its three variants are prelude/test.kg's, written here
// as the emitter would write them.
type Called[A any] interface{}

type Called_Ok[A any] struct {
	_       struct{}              `kogo:"Ok"`
	Value   A                     `kogo:"value"`
	Cookies kogo.List[rpc.Cookie] `kogo:"cookies"`
	w       *window               // the sketch's (called.go): where the call's writes are in the record
}

type Called_Refused struct {
	_       struct{} `kogo:"Refused"`
	Message string   `kogo:"message"`
	w       *window
}

type Called_Forbidden struct {
	_       struct{} `kogo:"Forbidden"`
	Message string   `kogo:"message"`
}

// calls holds each row the test at hand has called, by its list.
var calls = struct {
	sync.Mutex
	rows map[string]map[string]bool
}{rows: map[string]map[string]bool{}}

// newCalls forgets the calls of the test before.
func newCalls() {
	calls.Lock()
	calls.rows = map[string]map[string]bool{}
	calls.Unlock()
}

// Call is call(db, env, request, row, input): the server's own code
// for one request (rpc.CallRow), on the test's Db, its transactions
// committed or rolled back as the server's are.
func Call[E, I, A any](db kogo.Db, env E, request rpc.Request, row rpc.Row[E, I, A], input I) Called[A] {
	calls.Lock()
	if calls.rows[row.List()] == nil {
		calls.rows[row.List()] = map[string]bool{}
	}
	calls.rows[row.List()][row.Name()] = true
	calls.Unlock()
	w := open(row.List() + "." + row.Name())
	if w != nil && w.tag > 0 {
		request = rpc.Within(request, kogo.Tagged(w.w.ctx, fmt.Sprint(w.tag)))
	}
	c := rpc.CallRow(db, env, request, row, input)
	w.shut()
	switch {
	case c.Status == 403:
		return Called_Forbidden{Message: c.Words}
	case c.Refused:
		if w != nil {
			w.refusal = true
		}
		return Called_Refused{Message: c.Words, w: w}
	}
	if c.Cookies == nil {
		c.Cookies = kogo.List[rpc.Cookie]{}
	}
	return Called_Ok[A]{Value: c.Value, Cookies: c.Cookies, w: w}
}

// Uncalled is uncalled(list): the rows of list the test at hand has
// not called, so far.
func Uncalled(list rpc.ApiList) kogo.List[string] {
	calls.Lock()
	defer calls.Unlock()
	rows := kogo.List[string]{}
	for _, name := range list.Rows {
		if !calls.rows[list.Name][name] {
			rows = append(rows, name)
		}
	}
	return rows
}

// answered says what a call that was no answer was answered instead.
func answered(c any) string {
	switch c := c.(type) {
	case Called_Refused:
		return "the call was refused: " + c.Message
	case Called_Forbidden:
		return "the call was refused by its list's check: " + c.Message
	}
	return fmt.Sprintf("the call answered %v", c)
}

// CalledA_Ok_fun is called.ok(): the value, or a failed test.
func CalledA_Ok_fun[A any](this Called[A]) A {
	if c, ok := this.(Called_Ok[A]); ok {
		return c.Value
	}
	panic(answered(this))
}

// Called_Cookies is called.cookies(): the cookies an answer set, or a
// failed test.
func Called_Cookies[A any](this Called[A]) kogo.List[rpc.Cookie] {
	if c, ok := this.(Called_Ok[A]); ok {
		return c.Cookies
	}
	panic(answered(this))
}

// CalledA_Refused_ListString is called.refused(wrote): the refusal's words,
// or a failed test, as it is where the call wrote other than wrote
// says, which is nothing where it is left out (called.go).
func CalledA_Refused_ListString[A any](this Called[A], wrote *kogo.List[string]) string {
	if c, ok := this.(Called_Refused); ok {
		c.w.refused(c.Message, wrote)
		return c.Message
	}
	if c, ok := this.(Called_Ok[A]); ok {
		panic(fmt.Sprintf("the call was not refused: it answered %v", c.Value))
	}
	panic(answered(this))
}

// A request a test makes: who calls.
func Request() rpc.Request { return rpc.NewRequest("127.0.0.1") }
func Request_From(this rpc.Request, clientAddress string) rpc.Request {
	return rpc.Remade(this, clientAddress, "", "", "", "")
}
func Request_With(this rpc.Request, header, value string) rpc.Request {
	return rpc.Remade(this, "", header, value, "", "")
}
func Request_WithCookie(this rpc.Request, name, value string) rpc.Request {
	return rpc.Remade(this, "", "", "", name, value)
}
