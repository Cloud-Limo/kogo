package test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	khttp "github.com/Cloud-Limo/kogo/prelude/kogo/http"
	kmail "github.com/Cloud-Limo/kogo/prelude/kogo/mail"
	"github.com/Cloud-Limo/kogo/prelude/kogo/mail/smtptest"
	ktime "github.com/Cloud-Limo/kogo/prelude/kogo/time"
	"github.com/Cloud-Limo/kogo/rt"
)

// A stand-in (spec/16-tests.md 16.4) is a server on this machine that a test
// makes in the place of an outside service: the test scripts its
// answers, hands its handle over in the environment, and reads what
// it was sent. It sits behind the wire, so the application's own
// client code runs against it.

// An Answer is one scripted answer.
type Answer struct {
	status int // 0 for no answer
	body   string
	hangUp bool           // close the connection unanswered; else no answer is silence
	first  func() rt.Unit // run before it answers
	at     string         // an SMTP stand-in's stage, "" for the message's end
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

// Answer_At is answer.at(command): an SMTP stand-in's answer given
// at a stage of the conversation, every other stage saying yes.
func Answer_At(this Answer, command string) Answer {
	this.at = command
	return this
}

// A Sent is one request a stand-in was sent, or one conversation of
// an SMTP stand-in's.
type Sent struct {
	line, body string
	header     http.Header
	from       string
	to         kogo.List[string]
}

func Sent_Line(this Sent) string          { return this.line }
func Sent_Body(this Sent) string          { return this.body }
func Sent_From(this Sent) string          { return this.from }
func Sent_To(this Sent) kogo.List[string] { return this.to }
func Sent_Header(this Sent, name string) *string {
	if v := this.header.Values(name); len(v) > 0 {
		return rt.Ptr(strings.Join(v, ", "))
	}
	return nil
}

// A StandIn is the server, its script and what it has seen.
type StandIn struct{ *standIn }

type standIn struct {
	at      string // the Kogo line that made it
	mu      sync.Mutex
	answers []Answer
	seen    []Sent
	wrong   []fault // what the test must be told
	handle  khttp.Http
	server  *http.Server
	closed  chan struct{}
}

// A fault is what was wrong with a stand-in, and the Kogo line it
// was wrong at.
type fault struct{ message, at string }

// the stand-ins of the test at hand, which run ends: each closes and
// says what was wrong with it
var standIns []interface{ end() []fault }

// StandIn_Http_ListAnswer is standIn(like, answers): a server on a
// port of this machine that gives the answers in order, one a
// request, and a handle to it that is like in everything but its
// address: its encoding, its limits and its headers.
func StandIn_Http_ListAnswer(like khttp.Http, answers kogo.List[Answer]) StandIn {
	for _, a := range answers {
		if a.at != "" {
			panic(fmt.Sprintf("an HTTP stand-in's answer is at %q: at is an SMTP stand-in's, so leave it out", a.at))
		}
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	s := &standIn{at: kogoLine(), answers: answers, closed: make(chan struct{})}
	if s.handle, err = like.At("http://" + l.Addr().String()); err != nil {
		panic(err)
	}
	s.server = &http.Server{Handler: http.HandlerFunc(s.serve)}
	// Each request on a connection of its own: on a kept one, Go's
	// transport takes a hangUp() for a stale connection and asks again,
	// which the script would read as a request past it.
	s.server.SetKeepAlivesEnabled(false)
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
	s.seen = append(s.seen, Sent{line: line, body: string(body), header: r.Header})
	if len(s.answers) == 0 {
		s.wrong = append(s.wrong, fault{fmt.Sprintf("a stand-in was sent %s after its last scripted answer: script an answer for it, or find why the code asked", line), s.at})
		s.mu.Unlock()
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	a := s.answers[0]
	s.answers = s.answers[1:]
	s.mu.Unlock()
	if a.first != nil {
		// The test is waiting on this answer, so its transaction is
		// free. A panic of the block is kept with its own Kogo line,
		// which kogoLine finds on the stack of the panic.
		func() {
			defer func() {
				if p := recover(); p != nil {
					f := fault{fmt.Sprintf("the block run before a stand-in answered %s failed: %v", line, p), kogoLine()}
					s.mu.Lock()
					s.wrong = append(s.wrong, f)
					s.mu.Unlock()
				}
			}()
			aside(func() { a.first() }) // its writes are the test's, in no call's list
		}()
		// A block that ran past the handle's limit shared the test's
		// transaction with it, and its answer came too late.
		if r.Context().Err() != nil {
			s.mu.Lock()
			s.wrong = append(s.wrong, fault{fmt.Sprintf("the block run before a stand-in answered %s ran past the handle's limit, so the code gave up on the answer while the block used the test's transaction: make the block shorter, or the handle's limit longer", line), s.at})
			s.mu.Unlock()
		}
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
func endStandIns() (wrong []fault) {
	for _, s := range standIns {
		wrong = append(wrong, s.end()...)
	}
	standIns = nil
	return wrong
}

func (s *standIn) end() []fault {
	close(s.closed)
	s.server.Shutdown(context.Background()) // waits for a first block
	s.mu.Lock()
	defer s.mu.Unlock()
	return append(s.wrong, unasked(len(s.seen), len(s.answers), s.at)...)
}

// unasked is the fault of a stand-in that was asked for fewer answers
// than its script: a call the test expected and the code did not make.
func unasked(asked, left int, at string) []fault {
	if left == 0 {
		return nil
	}
	return []fault{{fmt.Sprintf("a stand-in was asked for %d of the %d answers scripted for it: script fewer, or find why the code did not ask", asked, asked+left), at}}
}

// An SmtpStandIn is an SMTP server on this machine that plays an
// answer a conversation, through the binding's own test server: each
// answer a reply, a hang-up or a silence at one stage, the message's
// end where it names none, and a yes at every other.
type SmtpStandIn struct{ *smtpStandIn }

type smtpStandIn struct {
	at     string
	server *smtptest.Server
	handle kmail.Smtp
	mu     sync.Mutex
	left   int     // answers not yet asked for
	wrong  []fault // a conversation past the script
}

func StandIn_Smtp_ListAnswer(like kmail.Smtp, answers kogo.List[Answer]) SmtpStandIn {
	s := &smtpStandIn{at: kogoLine(), left: len(answers)}
	var scripts []smtptest.Script
	for _, a := range answers {
		sc := smtptest.Script{At: a.at, Do: fmt.Sprintf("%d %s", a.status, a.body)}
		if sc.At == "" {
			sc.At = "end"
		}
		switch {
		case a.first != nil:
			panic("an SMTP stand-in's answer has a first block, which only an HTTP stand-in's may: leave it out")
		case !slices.Contains(smtptest.Stages, sc.At):
			panic(fmt.Sprintf("an SMTP stand-in's answer is at %q, which is none of %s", sc.At, strings.Join(smtptest.Stages, ", ")))
		case a.hangUp:
			sc.Do = "hang up"
		case a.status == 0:
			sc.Do = "silent"
		}
		scripts = append(scripts, sc)
	}
	server, err := smtptest.Start(func() smtptest.Script {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.left == 0 {
			s.wrong = append(s.wrong, fault{"an SMTP stand-in was sent a message after its last scripted answer: script an answer for it, or find why the code sent", s.at})
			return smtptest.Script{At: "greeting", Do: "554 no answer is scripted"}
		}
		s.left--
		return scripts[len(scripts)-s.left-1]
	})
	if err != nil {
		panic(err)
	}
	s.server, s.handle = server, like.AtStandIn(server.Port)
	standIns = append(standIns, s)
	return SmtpStandIn{s}
}

func SmtpStandIn_Smtp(this SmtpStandIn) kmail.Smtp { return this.handle }

// SmtpStandIn_Seen is each conversation, in order: its envelope as
// far as it came, and the message where it was read.
func SmtpStandIn_Seen(this SmtpStandIn) kogo.List[Sent] {
	seen := kogo.List[Sent]{}
	for _, h := range this.server.Heard() {
		seen = append(seen, Sent{from: h.From, to: append(kogo.List[string]{}, h.To...), body: h.Data})
	}
	return seen
}

func (s *smtpStandIn) end() []fault {
	s.server.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	return append(s.wrong, unasked(len(s.server.Heard())-len(s.wrong), s.left, s.at)...)
}

// FixedClock is fixedClock(at).
func FixedClock(at ktime.Instant) ktime.Clock { return ktime.FixedClock(at) }

// A Reaching is a handle that reaches a service, and says where:
// khttp.Http today, and each later handle of the prelude's that can
// reach past this machine, the mail sender's among them. outside asks
// the interface and not a type, so that such a handle is not missed.
type Reaching interface {
	Local() (address string, local bool)
}

// outside names the first handle of env, or of a value it holds,
// whose service is not on this machine; "" where there is none.
func outside(env reflect.Value, list string) string {
	return reaches(env, list, map[uintptr]bool{})
}

// reaches is outside, past the pointers in seen, which a cycle of
// pointers would otherwise follow for ever.
func reaches(env reflect.Value, list string, seen map[uintptr]bool) string {
	if !env.IsValid() || (env.Kind() == reflect.Pointer || env.Kind() == reflect.Interface) && env.IsNil() {
		return "" // a nullable handle that is null reaches nothing
	}
	if env.CanInterface() {
		switch h := env.Interface().(type) {
		case Reaching:
			if address, local := h.Local(); !local {
				return fmt.Sprintf("the environment of the tests of %s holds a handle to %s: a test's handles reach this machine alone, so give the test main's environment an address on localhost, and a test a stand-in", list, address)
			}
			return ""
		case interface{ Keys() reflect.Value }: // a Set's elements, a Map's entries
			return reaches(h.Keys(), list, seen)
		}
	}
	switch env.Kind() {
	case reflect.Slice, reflect.Array:
		for i := range env.Len() {
			if where := reaches(env.Index(i), list, seen); where != "" {
				return where
			}
		}
	case reflect.Pointer:
		if !seen[env.Pointer()] {
			seen[env.Pointer()] = true
			return reaches(env.Elem(), list, seen)
		}
	case reflect.Interface:
		return reaches(env.Elem(), list, seen)
	case reflect.Struct:
		for i := range env.NumField() {
			if f := env.Field(i); f.CanInterface() {
				if where := reaches(f, list, seen); where != "" {
					return where
				}
			}
		}
	}
	return ""
}
