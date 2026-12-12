package rpc

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"strings"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// A test's call (spec/16-tests.md 16.5): a test calls an operation through its
// list's row, by the code a Handler serves a browser's call with: the
// id, the limit, the list's check, the row's gate and work, the commit
// or the rollback, and the reruns. One thing is handed in the pool's
// place, the test's Db.

// A Row is a row of an api list as a test names it, desk.withdraw:
// the emitter's TableRow or UnservedRow, with the input's and the
// answer's types, so that Go checks a call as Kogo did.
type Row[Env, I, A any] struct {
	check func(kogo.Tx, Env, Request) kogo.Either[string, rt.Unit]
	ops   []Operation[Env]
	enums []any
	list  string // the list's name, after its package's
	name  string
}

// TableRow is the row name of the checked list t, named list.
func TableRow[I, A, Env any](t Table[Env], list, name string) Row[Env, I, A] {
	return Row[Env, I, A]{t.check, t.operations, t.enums, list, name}
}

// UnservedRow is the row name of the unchecked list u, named list.
func UnservedRow[I, A, Env any](u Unserved[Env], list, name string) Row[Env, I, A] {
	return Row[Env, I, A]{nil, u.operations, u.enums, list, name}
}

// List and Name are the row's list, after its package's name, and its
// operation's name.
func (r Row[Env, I, A]) List() string { return r.list }
func (r Row[Env, I, A]) Name() string { return r.name }

// An ApiList is an api list as a test names it, desk: its name after
// its package's, and its rows' names in order.
type ApiList struct {
	Name string
	Rows []string
}

// TableList and UnservedList are the ApiList of a checked list and of
// an unchecked one.
func TableList[Env any](t Table[Env], list string) ApiList { return apiList(list, t.operations) }
func UnservedList[Env any](u Unserved[Env], list string) ApiList {
	return apiList(list, u.operations)
}

func apiList[Env any](list string, ops []Operation[Env]) ApiList {
	l := ApiList{Name: list}
	for _, op := range ops {
		l.Rows = append(l.Rows, op.Name)
	}
	return l
}

// A Called is how a test's call ended: at 200 an answer with its
// cookies, or a refusal in Words about the input's key Field or none;
// at 403 the check's Words.
type Called[A any] struct {
	Status  int
	Refused bool
	Words   string
	Field   *string
	Value   A
	Cookies kogo.List[Cookie]
}

// CallRow runs row once with input for the request r, as a Handler
// runs a browser's call, over db. A panic that a browser would be
// answered 500 for is panicked again, so that it fails the test where
// it was raised; any status but 200 and the check's 403 is a panic
// that says what a browser would have been answered, and what the
// server logged of it as a warning or an error. A refusal that names a
// key the input has not is a panic too, which says so (key.go).
func CallRow[Env, I, A any](db kogo.Db, env Env, r Request, row Row[Env, I, A], input I) Called[A] {
	var log bytes.Buffer
	h := newServer(row.check, row.ops, row.enums, db, env, slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelWarn})))
	h.rethrow = true
	res := h.run(r.r, row.name, func(Operation[Env]) (any, result) {
		if err := h.read.valid(reflect.ValueOf(&input).Elem(), "input"); err != nil {
			return nil, result{status: http.StatusBadRequest, text: row.name + ": " + err.Error()}
		}
		return input, result{}
	})
	switch {
	case res.status == http.StatusForbidden:
		return Called[A]{Status: res.status, Words: res.text}
	case res.status != http.StatusOK:
		said := fmt.Sprintf("%s would be answered %d %s", row.name, res.status, res.text)
		if logged := strings.TrimSpace(log.String()); logged != "" {
			said += ": " + logged
		}
		panic(said)
	case res.refused && res.field != nil:
		if fault := keyFault(row.name, reflect.ValueOf(input), *res.field); fault != "" {
			panic(fault)
		}
		fallthrough
	case res.refused:
		return Called[A]{Status: res.status, Refused: true, Words: res.text, Field: res.field}
	}
	called := Called[A]{Status: res.status}
	if reply, ok := res.answer.value.(interface {
		reply() (reflect.Value, kogo.List[Cookie])
	}); ok {
		v, cookies := reply.reply()
		called.Value, called.Cookies = v.Interface().(A), cookies
	} else {
		called.Value = res.answer.value.(A)
	}
	return called
}

// NewRequest is a request that a test makes: a POST of JSON from
// address, with no other header and no cookie, as a Handler serves
// one. Nothing else makes a Request: an operation's is one that a
// Handler, Call or a test's call was handed.
func NewRequest(address string) Request {
	return Request{&http.Request{Method: http.MethodPost, Header: http.Header{"Content-Type": {"application/json"}}, RemoteAddr: address}}
}

// Remade gives r as a test changes it: from address where that is not
// "", with the header given in the place of its own of that name, and
// the cookie given in the place of its own of that name, as a browser
// keeps one cookie a name. A header or a cookie whose name is "" is
// none.
func Remade(r Request, address, header, value, cookie, cookieValue string) Request {
	to := r.r.Clone(context.Background())
	if address != "" {
		to.RemoteAddr = address
	}
	if strings.EqualFold(header, "Host") {
		to.Host = value
	} else if header != "" {
		to.Header.Set(header, value)
	}
	if cookie != "" {
		kept := to.Cookies()
		to.Header.Del("Cookie")
		for _, c := range kept {
			if c.Name != cookie {
				to.AddCookie(c)
			}
		}
		to.AddCookie(&http.Cookie{Name: cookie, Value: cookieValue})
	}
	return Request{to}
}
