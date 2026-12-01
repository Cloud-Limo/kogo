package test

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	khttp "github.com/Cloud-Limo/kogo/prelude/kogo/http"
	"github.com/Cloud-Limo/kogo/prelude/kogo/rpc"
	ktime "github.com/Cloud-Limo/kogo/prelude/kogo/time"
	"github.com/Cloud-Limo/kogo/prelude/kogo/work"
	"github.com/Cloud-Limo/kogo/rt"
)

// A stand-in (DEV-1141, run 1 of 1 Dec 2026): research, not for
// merging. It is a local server that a test makes in the place of an
// outside service: the test scripts its answers, hands its handle
// over in the environment, and reads what it was sent. It sits behind
// the wire, so the application's own client code runs against it.

// An Answer is one scripted answer.
type Answer struct {
	status int // 0 for no answer
	body   string
	hangUp bool           // close the connection unanswered; else no answer is silence
	first  func() rt.Unit // run before it answers
}

func Answer_Int_String(status int32, body string) Answer {
	return Answer{status: int(status), body: body}
}
func Silence() Answer { return Answer{} }
func HangUp() Answer  { return Answer{hangUp: true} }
func Answer_First(this Answer, block func() rt.Unit) Answer {
	this.first = block
	return this
}

// A Sent is one request a stand-in was sent.
type Sent struct {
	line, body string
	header     http.Header
}

func Sent_Line(this Sent) string { return this.line }
func Sent_Body(this Sent) string { return this.body }
func Sent_Header(this Sent, name string) *string {
	if v := this.header.Values(name); len(v) > 0 {
		return rt.Ptr(strings.Join(v, ", "))
	}
	return nil
}

// A StandIn is the server, its script and what it has seen.
type StandIn struct{ *standIn }

type standIn struct {
	mu      sync.Mutex
	answers []Answer
	seen    []Sent
	wrong   []string // what a test must be told: a request past the script, a first that panicked
	handle  khttp.Http
	server  *http.Server
	closed  chan struct{}
}

// the stand-ins of the test at hand, which run ends
var standIns []*standIn

// the Db of the pool the tests run on
var pool kogo.Db

// StandIn_Http_ListAnswer is standIn(like, answers): a server on a
// port of this machine that gives the answers in order, one a
// request, and a handle to it that is like in everything but its
// address: its encoding, its limits and its headers.
func StandIn_Http_ListAnswer(like khttp.Http, answers kogo.List[Answer]) StandIn {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	s := &standIn{answers: answers, closed: make(chan struct{})}
	if s.handle, err = like.At("http://" + l.Addr().String()); err != nil {
		panic(err)
	}
	s.server = &http.Server{Handler: http.HandlerFunc(s.serve)}
	go s.server.Serve(l)
	standIns = append(standIns, s)
	return StandIn{s}
}

func StandIn_Http(this StandIn) khttp.Http { return this.handle }

func StandIn_Seen(this StandIn) kogo.List[Sent] {
	this.mu.Lock()
	defer this.mu.Unlock()
	return append(kogo.List[Sent]{}, this.seen...)
}

func (s *standIn) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	line := r.Method + " " + r.URL.RequestURI()
	s.mu.Lock()
	s.seen = append(s.seen, Sent{line, string(body), r.Header})
	if len(s.answers) == 0 {
		s.wrong = append(s.wrong, fmt.Sprintf("a stand-in was sent %s after its last scripted answer", line))
		s.mu.Unlock()
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	a := s.answers[0]
	s.answers = s.answers[1:]
	s.mu.Unlock()
	if a.first != nil {
		// The test is waiting on this answer, so its transaction is
		// free: the block runs where another session's commit would
		// land, between two of the runner's transactions.
		func() {
			defer func() {
				if p := recover(); p != nil {
					s.mu.Lock()
					s.wrong = append(s.wrong, fmt.Sprintf("the block to run before a stand-in answered %s panicked: %v", line, p))
					s.mu.Unlock()
				}
			}()
			a.first()
		}()
	}
	switch {
	case a.status != 0:
		w.WriteHeader(a.status)
		io.WriteString(w, a.body)
	case a.hangUp:
		if c, _, err := w.(http.Hijacker).Hijack(); err == nil {
			c.Close()
		}
	default: // silence: the caller's own limit ends the call
		select {
		case <-s.closed:
		case <-r.Context().Done():
		}
	}
}

// endStandIns closes the stand-ins of the test that just ended and
// gives what was wrong with them: an answer scripted and never asked
// for is a call the test expected and the code did not make.
func endStandIns() (wrong []string) {
	for _, s := range standIns {
		close(s.closed)
		s.server.Close()
		s.mu.Lock()
		wrong = append(wrong, s.wrong...)
		if n := len(s.answers); n > 0 {
			wrong = append(wrong, fmt.Sprintf("a stand-in was scripted %d more answers than it was asked for: it saw %d requests", n, len(s.seen)))
		}
		s.mu.Unlock()
	}
	standIns = nil
	return wrong
}

// FixedClock is fixedClock(at).
func FixedClock(at ktime.Instant) ktime.Clock { return ktime.FixedClock(at) }

// Serve and ServeEach are serve(tx, env, queue) and serveEach: the
// runner's own entry for a test (prelude/kogo/work).
func Serve_SerializableTx_E_QueueE[E any](tx kogo.Tx, env E, queue work.Queue[E]) work.Served {
	return work.Serve(tx, env, queue)
}
func ServeEach_SerializableTx_E_QueueE[E any](tx kogo.Tx, env E, queue work.Queue[E]) kogo.List[work.Served] {
	return work.ServeEach(tx, env, queue)
}

// Serve_Db_E_QueueE and ServeEach_Db_E_QueueE are serve(db, env, queue)
// and serveEach in a committing test (run 4 of 1 Dec 2026): the
// runner's own transactions on the test's database, each committed.
func Serve_Db_E_QueueE[E any](db kogo.Db, env E, queue work.Queue[E]) work.Served {
	return work.ServeOn(db, env, queue)
}
func ServeEach_Db_E_QueueE[E any](db kogo.Db, env E, queue work.Queue[E]) kogo.List[work.Served] {
	return work.ServeEachOn(db, env, queue)
}

// A test's call through a list's row (DEV-1141, run 3 of 1 Dec 2026):
// research, not for merging.

// Called and its three variants are prelude/test.kg's, written here
// as the emitter would write them.
type Called[A any] interface{}

type Called_Ok[A any] struct {
	_       struct{}              `kogo:"Ok"`
	Value   A                     `kogo:"value"`
	Cookies kogo.List[rpc.Cookie] `kogo:"cookies"`
}

type Called_Refused struct {
	_       struct{} `kogo:"Refused"`
	Message string   `kogo:"message"`
}

type Called_Forbidden struct {
	_       struct{} `kogo:"Forbidden"`
	Message string   `kogo:"message"`
}

// Call is call(tx, env, request, row, input): the server's own code
// for one request (rpc.Within), over a Db whose every transaction is
// a savepoint of the test's.
func Call_SerializableTx_E_Request_RowEIA_I[E, I, A any](tx kogo.Tx, env E, request rpc.Request, row rpc.Row[E, I, A], input I) Called[A] {
	db := kogo.Within(tx)
	if os.Getenv("KOGO_TEST_DB") == "commits" {
		// Spec 16.2 as it stands, for the run that shows the choice: the
		// server's transactions are the pool's own, and commit.
		db = pool
	}
	return called(rpc.Within(db, env, request, row, input))
}

// Call_Db_E_Request_RowEIA_I is call(db, env, request, row, input) in a
// committing test (run 4 of 1 Dec 2026): the server's own code on the
// test's database, its transactions committed or rolled back as the
// server's are, and a conflict run again as the server runs it.
func Call_Db_E_Request_RowEIA_I[E, I, A any](db kogo.Db, env E, request rpc.Request, row rpc.Row[E, I, A], input I) Called[A] {
	return called(rpc.Within(db, env, request, row, input))
}

// called gives the server's answer as the test reads it.
func called[A any](c rpc.Called[A]) Called[A] {
	switch {
	case c.Status == 403:
		return Called_Forbidden{Message: c.Words}
	case c.Refused:
		return Called_Refused{Message: c.Words}
	default:
		if c.Cookies == nil {
			c.Cookies = kogo.List[rpc.Cookie]{}
		}
		return Called_Ok[A]{Value: c.Value, Cookies: c.Cookies}
	}
}

// CalledA_Ok_fun is called.ok(): the value, or a failed test.
func CalledA_Ok_fun[A any](this Called[A]) A {
	switch c := this.(type) {
	case Called_Ok[A]:
		return c.Value
	case Called_Refused:
		panic("the call was refused: " + c.Message)
	case Called_Forbidden:
		panic("the call was refused by its list's check: " + c.Message)
	}
	panic(fmt.Sprintf("a call gave a %T, which is no Called", this))
}

// A request a test makes: who calls.
func Request() rpc.Request { return rpc.NewRequest("127.0.0.1", nil, nil) }
func Request_From(this rpc.Request, clientAddress string) rpc.Request {
	return rpc.Remade(this, clientAddress, nil, nil)
}
func Request_With(this rpc.Request, header, value string) rpc.Request {
	return rpc.Remade(this, "", []string{header, value}, nil)
}
func Request_WithCookie(this rpc.Request, name, value string) rpc.Request {
	return rpc.Remade(this, "", nil, []string{name, value})
}

// Nested is nested(tx): the Db a test hands a fun that takes one.
func Nested(tx kogo.Tx) kogo.Db { return kogo.Within(tx) }
