package test

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/prelude/kogo/rpc"
)

// A test's call through a list's row (spec/16-tests.md 16.5).

// Called and its three variants are prelude/test.kg's, written here
// as the emitter would write them, but that an answer and a refusal
// carry the call's window of the record (wrote.go) in the field of the
// name's tag, which the emitter leaves blank: neither == nor a value's
// text reads it, as neither reads the blank field.
type Called[A any] interface{}

type Called_Ok[A any] struct {
	w       *window               `kogo:"Ok"`
	Value   A                     `kogo:"value"`
	Cookies kogo.List[rpc.Cookie] `kogo:"cookies"`
}

type Called_Refused struct {
	w       *window `kogo:"Refused"`
	Message string  `kogo:"message"`
}

type Called_Forbidden struct {
	_       struct{} `kogo:"Forbidden"`
	Message string   `kogo:"message"`
}

// calls holds each row the test at hand has called, by its list, and
// each the run has, list.row, which newCalls keeps.
var calls = struct {
	sync.Mutex
	rows map[string]map[string]bool
	ran  map[string]bool
}{rows: map[string]map[string]bool{}, ran: map[string]bool{}}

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
	calls.ran[row.List()+"."+row.Name()] = true
	calls.Unlock()
	w := open(held{name: row.List() + "." + row.Name()})
	c := rpc.CallRow(db, env, request, row, input)
	w.shut(c.Status != 403 && !c.Refused)
	switch {
	case c.Status == 403:
		return Called_Forbidden{Message: c.Words}
	case c.Refused:
		return Called_Refused{w: w, Message: c.Words}
	}
	if c.Cookies == nil {
		c.Cookies = kogo.List[rpc.Cookie]{}
	}
	return Called_Ok[A]{w: w, Value: c.Value, Cookies: c.Cookies}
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

// Unreached, set by the test main before test.Run, has the run fail,
// uncalled, for each operation of each api list that no call of the
// run reached through its row, but those Untested names. kogo test
// hands the runner each row, in KOGO_TEST_ROWS (spec/16-tests.md 16.5).
var Unreached bool

// Untested names an operation no test need call, as
// "example.parcels.desk.me", with the reason why, which is not empty.
var Untested map[string]string

// unreached is the run's end, where the test main set Unreached: each
// row no call reached and Untested does not name, at the row.
func unreached() []Failure {
	calls.Lock()
	defer calls.Unlock()
	var out []Failure
	for row := range strings.Lines(os.Getenv("KOGO_TEST_ROWS")) {
		f := strings.Split(strings.TrimSuffix(row, "\n"), "\t") // file, line, column, list.row
		if len(f) != 4 || calls.ran[f[3]] || Untested[f[3]] != "" {
			continue
		}
		line, _ := strconv.Atoi(f[1])
		column, _ := strconv.Atoi(f[2])
		out = append(out, Failure{File: f[0], Line: line, Column: column, Code: "uncalled",
			Message: fmt.Sprintf("no test calls %s through its row: call it in a test, or name it in test.Untested with the reason no test need", f[3])})
	}
	return out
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

// CalledA_Refused_ListString is called.refused(wrote): the refusal's
// words, or a failed test, as it is where the refused call left other
// than wrote says, nothing where it is left out (wrote.go).
func CalledA_Refused_ListString[A any](this Called[A], wrote *kogo.List[string]) string {
	if c, ok := this.(Called_Refused); ok {
		c.w.refused(wrote)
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
