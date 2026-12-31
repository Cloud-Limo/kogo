// Package http is the Go behind Kogo's package kogo.http, in
// prelude/http.kg: the prelude's one outbound call. Where Go's
// net/http has a default that file does not state, it is turned off
// here, and a test shows it.
package http

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"maps"
	"math"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// An Encoding is how a handle's fields travel in a body. A GET's
// travel in the query, whatever the handle says.
type Encoding int

const (
	Form Encoding = iota + 1
	JSON
)

// A Service is what main states of one outside service. Headers and
// Query go with every call and hold its credentials, which no Kogo
// code sees; neither is ever logged.
type Service struct {
	Address   string // scheme and host, with no path: "https://api.example.com"
	Encoding  Encoding
	MaxAnswer int64             // the most bytes of an answer that are read
	Timeout   time.Duration     // of one call, from its start to the end of its answer
	Headers   map[string]string // sent with every call
	Query     map[string]string // added to every call's query
	Log       *slog.Logger      // where each failed call is written; nil is slog.Default(), and Go's own default is text on standard error
}

// An Http is a handle for one service.
type Http struct {
	s       *Service
	base    *url.URL
	client  *http.Client
	headers http.Header
	serves  kogo.Call    // the call it is made for, none as main makes it
	log     *slog.Logger // main's, with that call's names
}

// For is h for one call (kogo.For): a call out ends at that call's
// time where its own Timeout is longer, and each line names it.
func (h Http) For(c kogo.Call) any {
	if h.s != nil { // Go's zero Http, which reaches nothing
		h.serves, h.log = c, h.s.Log.With(c.Log...)
	}
	return h
}

// dropped is where Go's standard logger writes once a handle is made:
// nowhere, with a line on the handle's log that something was dropped.
type dropped struct{ log *slog.Logger }

func (d dropped) Write(line []byte) (int, error) {
	d.log.Warn("kogo.http: dropped a line of Go's standard logger")
	return len(line), nil
}

// New makes a handle. It checks what it is given and touches no
// network. It sends Go's standard logger nowhere, for the whole
// process, and the last handle made has the log that says so: a main
// that calls slog.SetDefault, which moves that logger too, does it
// before it makes a handle. From then on what main itself writes with
// package log is dropped too, and with slog while its default is Go's
// own: main writes with a logger it made. Log's handler never writes
// through Go's standard logger: New replaces Go's own default, but one
// that wraps it hangs at its first line.
func New(s Service) (Http, error) {
	base, err := url.Parse(s.Address)
	switch {
	case err != nil || base.Scheme != "http" && base.Scheme != "https" || base.Host == "" || strings.Trim(base.Path, "/") != "" || base.RawQuery != "":
		return Http{}, fmt.Errorf("kogo.http: the address %q is not http:// or https:// and a host, with no path", s.Address)
	case s.Encoding != Form && s.Encoding != JSON:
		return Http{}, fmt.Errorf("kogo.http: %s states no encoding: Form or JSON", s.Address)
	case s.MaxAnswer <= 0:
		return Http{}, fmt.Errorf("kogo.http: %s states no MaxAnswer, the most bytes of an answer to read", s.Address)
	case s.Timeout <= 0:
		return Http{}, fmt.Errorf("kogo.http: %s states no Timeout, the longest one call may take", s.Address)
	}
	base.Path = ""
	if s.Log == nil {
		s.Log = slog.Default()
	}
	// Go's own default handler writes through the standard logger, so
	// dropped would wait for ever on the lock its caller holds.
	if fmt.Sprintf("%T", s.Log.Handler()) == "*slog.defaultHandler" {
		s.Log = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	// Go's transport writes there what a service sends unasked on a kept
	// connection, up to 4 KiB: when that is the request sent back, the
	// handle's credentials. Greg, 27 Dec 2026: "I am just wary of turning
	// the Go logging off. We do not need it now, but may need it later. I
	// agree to this but put my reservation as a comment for our future
	// selves." Needing a line of Go's own reopens it (decisions.md,
	// DEV-2279).
	log.SetOutput(dropped{s.Log})
	headers := http.Header{}
	for name, value := range s.Headers {
		headers.Set(name, value)
	}
	// A Transport of our own and not Go's default one, whose Proxy
	// reads HTTP_PROXY and its kin: here Proxy is nil, so nothing of
	// the environment says where a call goes. HTTP/1.1 only: the rules
	// for a second send below are that protocol's. No Accept-Encoding
	// is added, so an answer arrives as the service wrote it, and its
	// headers are held to the answer's limit, not Go's 10 MiB.
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	client := &http.Client{
		Transport: &http.Transport{Proxy: nil, Protocols: protocols, DisableCompression: true, MaxResponseHeaderBytes: s.MaxAnswer},
		// No redirect is followed: a 3xx is the answer.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return Http{s: &s, base: base, client: client, headers: headers, log: s.Log}, nil
}

// Local says whether the handle's service is on this machine: its
// address localhost or a loopback one. The test runner asks it of each
// handle a test's environment holds (prelude/kogo/test, Reaching).
func (h Http) Local() (address string, local bool) {
	if h.base == nil {
		return "", true // Go's zero Http, which reaches nothing
	}
	host := h.base.Hostname()
	ip := net.ParseIP(host)
	return h.base.String(), host == "localhost" || ip != nil && ip.IsLoopback()
}

// At gives the handle as it would be for the same service at another
// address: its encoding, limits and headers kept. It is how a test's
// stand-in is reached (prelude/kogo/test).
func (h Http) At(address string) (Http, error) {
	s := *h.s
	s.Address = address
	at, err := New(s)
	if err == nil {
		at.headers = h.headers.Clone()
	}
	return at, err
}

// Http_WithHeader is a new handle with one more header. One that the
// handle has, from main or from an earlier call, cannot be set again.
func Http_WithHeader(this Http, name, value string) Http {
	if _, has := this.headers[http.CanonicalHeaderKey(name)]; has {
		panic(fmt.Sprintf("withHeader: the handle already has the header %s", name))
	}
	this.headers = this.headers.Clone()
	this.headers.Set(name, value)
	return this
}

// An Endpoint is a method and a path, with any id in it escaped. Its
// fields are exported, as Field's are, for rt's == to compare. notSent
// is why it cannot be sent, an id that names no resource of its own,
// which ask and perform give as NotSent.
type Endpoint struct {
	Method, Path string
	notSent      string
}

// A Lookup asks and changes nothing; an Action changes something
// outside. They are two types so that ask and perform each take one
// alone.
type Lookup struct{ Endpoint }
type Action struct{ Endpoint }

// path joins the parts as written and escapes the id alone, so an id
// that holds a / or a ? stays one piece of the path. A written part
// holds nothing to escape: Go would otherwise escape the whole path
// again, the id's %2F by then a /.
func path(method, before string, id *string, after string) Endpoint {
	for piece := range strings.SplitSeq(before+after, "/") {
		if piece != url.PathEscape(piece) {
			panic(fmt.Sprintf("an endpoint's path is written as it is sent, and %q is not: %q", piece, before+after))
		}
	}
	switch method {
	case "GET", "POST", "PUT", "PATCH", "DELETE":
	default:
		panic(fmt.Sprintf("an endpoint's method is GET, POST, PUT, PATCH or DELETE, not %q", method))
	}
	if !strings.HasPrefix(before, "/") {
		panic(fmt.Sprintf("an endpoint's path begins with /: %q", before))
	}
	if id == nil {
		return Endpoint{Method: method, Path: before}
	}
	switch {
	case !strings.HasSuffix(before, "/"):
		panic(fmt.Sprintf("the path before an id ends in /: %q", before))
	case after != "" && !strings.HasPrefix(after, "/"):
		panic(fmt.Sprintf("the path after an id begins with /: %q", after))
	}
	e := Endpoint{Method: method, Path: before + url.PathEscape(*id) + after}
	if *id == "" || *id == "." || *id == ".." { // from a caller or a row, so no panic
		e.notSent = fmt.Sprintf("an id in a path is not %q", *id)
	}
	return e
}

func Lookup_String_String(method, path_ string) Lookup { return Lookup{path(method, path_, nil, "")} }
func Lookup_String_String_String(method, before, id string) Lookup {
	return Lookup{path(method, before, &id, "")}
}
func Lookup_String_String_String_String(method, before, id, after string) Lookup {
	if after == "" {
		panic(`the path after an id begins with /: ""`)
	}
	return Lookup{path(method, before, &id, after)}
}
func Action_String_String(method, path_ string) Action { return Action{path(method, path_, nil, "")} }
func Action_String_String_String(method, before, id string) Action {
	return Action{path(method, before, &id, "")}
}
func Action_String_String_String_String(method, before, id, after string) Action {
	return Action{Lookup_String_String_String_String(method, before, id, after).Endpoint}
}

// HttpFailure is prelude/http.kg's, written here as the emitter would
// write it.
type HttpFailure interface{}

type HttpFailure_NotSent struct {
	_   struct{} `kogo:"NotSent"`
	Why string   `kogo:"why"`
}

type HttpFailure_Refused struct {
	_      struct{} `kogo:"Refused"`
	Status int32    `kogo:"status"`
	Body   *Json    `kogo:"body"`
}

type HttpFailure_Unknown struct {
	_   struct{} `kogo:"Unknown"`
	Why string   `kogo:"why"`
}

type HttpFailure_Unreadable struct {
	_   struct{} `kogo:"Unreadable"`
	Why string   `kogo:"why"`
}

// Http_Ask sends a lookup. Go may send it a second time, at once,
// when a kept connection fails before any answer: a lookup changes
// nothing, so whatever its method it is marked as safe to repeat.
func Http_Ask(this Http, endpoint Lookup, fields kogo.List[Field]) kogo.Either[HttpFailure, Json] {
	return sorted(this.send(endpoint.Endpoint, fields, true))
}

// Http_Perform sends an action, once.
func Http_Perform(this Http, endpoint Action, fields kogo.List[Field]) kogo.Either[HttpFailure, Json] {
	return sorted(this.send(endpoint.Endpoint, fields, false))
}

// sorted is a call's end by how far it got and its status: never
// left is NotSent; a 4xx is Refused; a 2xx that is not a JSON object
// is Unreadable; and a 3xx, a 5xx or no whole answer is Unknown, since
// an action may have been done: a 303 says it was.
func sorted(answer *Json, f *failed) kogo.Either[HttpFailure, Json] {
	switch {
	case f == nil:
		return kogo.Either_Right[Json]{Value: *answer}
	case f.refused:
		return kogo.Either_Left[HttpFailure]{Value: HttpFailure_Refused{Status: f.status, Body: f.body}}
	case f.unreadable:
		return kogo.Either_Left[HttpFailure]{Value: HttpFailure_Unreadable{Why: f.why}}
	case !f.left:
		return kogo.Either_Left[HttpFailure]{Value: HttpFailure_NotSent{Why: f.why}}
	}
	return kogo.Either_Left[HttpFailure]{Value: HttpFailure_Unknown{Why: f.why}}
}

// maxLogged is the most of a why that is logged, a client's or a
// failed call's, whose failure holds no more of it either.
const maxLogged = 4 << 10

// A failed send: refused, a 4xx, with the service's body; or why,
// with whether it left and whether a 2xx came that is not a JSON
// object. status is the answer's, 0 when none came, and length the
// bytes of its body read.
type failed struct {
	refused    bool
	status     int32
	body       *Json
	left       bool
	unreadable bool
	why        string
	length     int
}

// send makes the call and logs it when it fails: its method, path,
// status when an answer came, why, and the length of the body read.
// Never the body, which may echo what was sent, nor the query or the
// handle's headers: the path is the endpoint's, which holds no query.
// An answer, and a refusal's body, remember the call, for a read that
// finds another type to be logged.
func (h Http) send(e Endpoint, fields kogo.List[Field], again bool) (*Json, *failed) {
	answer, f := h.call(e, fields, again)
	from := &origin{h.log, e.Method, e.Path}
	if answer != nil {
		answer.from = from
	}
	if f != nil && f.body != nil {
		f.body.from = from
	}
	if f != nil {
		args := []any{"method", e.Method, "path", e.Path}
		if f.status != 0 {
			args = append(args, "status", f.status)
		}
		args = append(args, "why", f.why)
		if f.status != 0 {
			args = append(args, "bytes", f.length)
		}
		h.log.Warn("kogo.http: failed", args...)
	}
	return answer, f
}

// Http_LogRefusal and its Action twin log a no that a
// service said inside a 2xx, which its client read and raised: the
// endpoint's method and path, as a failed call is logged, and why,
// the client's word, cut at 4 KiB. It is no action, as
// ask's own logging is not.
func Http_LogRefusal(this Http, endpoint Lookup, why string) rt.Unit {
	return this.refused(endpoint.Endpoint, why)
}
func Http_LogRefusal_Action_String(this Http, endpoint Action, why string) rt.Unit {
	return this.refused(endpoint.Endpoint, why)
}

func (h Http) refused(e Endpoint, why string) rt.Unit {
	h.log.Warn("kogo.http: refused in a 2xx", "method", e.Method, "path", e.Path, "why", cut(why))
	return rt.Unit{}
}

// cut is what of a text is logged: its first 4 KiB, with a mark
// where it is cut, and no part of a character cut in two, which
// Postgres would not store.
func cut(s string) string {
	if len(s) > maxLogged {
		return fmt.Sprintf("%s [cut: the first %d of %d bytes]", strings.ToValidUTF8(s[:maxLogged], ""), maxLogged, len(s))
	}
	return s
}

func (h Http) call(e Endpoint, fields kogo.List[Field], again bool) (*Json, *failed) {
	if e.notSent != "" {
		return nil, &failed{why: e.notSent}
	}
	u := *h.base
	u.RawPath = e.Path // keeps an escaped id as it was written
	u.Path, _ = url.PathUnescape(e.Path)
	var query, body []byte
	for _, name := range slices.Sorted(maps.Keys(h.s.Query)) {
		query = pair(query, name, h.s.Query[name])
	}
	contentType := ""
	switch {
	case e.Method == "GET":
		query = form(query, "", fields)
	case e.Method == "DELETE" && len(fields) == 0:
		// No body and no Content-Type, as most clients send a DELETE.
	case h.s.Encoding == Form:
		body, contentType = form(nil, "", fields), "application/x-www-form-urlencoded"
	default:
		body, contentType = object(fields), "application/json"
	}
	u.RawQuery = string(query)

	sends, tried := 0, false
	ctx, cancel := context.WithDeadline(context.Background(), h.serves.Within(h.s.Timeout))
	defer cancel()
	// A send has left once it has a connection to write on.
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GetConn: func(string) { tried = true },
		GotConn: func(httptrace.GotConnInfo) { sends++ },
	})
	req, err := http.NewRequestWithContext(ctx, e.Method, u.String(), bytes.NewReader(body))
	if err != nil {
		return nil, &failed{why: "the request could not be made: " + err.Error()}
	}
	maps.Copy(req.Header, h.headers)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "") // Go sends its own unless one is set, and none for an empty one
	}
	// Go takes a request for keyed when the header is there at all,
	// empty or not, so the test here is the same.
	_, k1 := req.Header["Idempotency-Key"]
	_, k2 := req.Header["X-Idempotency-Key"]
	keyed := k1 || k2
	switch {
	case again && !keyed:
		// Go's own mark of a request it may repeat; an empty one is
		// not sent on the wire.
		req.Header["Idempotency-Key"] = []string{}
	case again:
	case len(body) > 0 || keyed || e.Method == "GET":
		// Go repeats a request that failed on a kept connection when
		// it can make its body again and takes it for safe: a GET, or
		// one with an Idempotency-Key header. With a body it cannot
		// make again, it never does. An empty POST, PUT or PATCH with
		// no key is left as it is: Go does not repeat one, and a body
		// of unknown length would be sent chunked.
		req.GetBody = nil
		req.Body = io.NopCloser(bytes.NewReader(body))
	}
	resp, err := h.client.Do(req)
	if sends > 1 {
		h.log.Warn("kogo.http: sent a second time", "method", e.Method, "path", e.Path)
	}
	if err != nil {
		f := &failed{left: sends > 0, why: h.reason(err, sends > 0)}
		// A request Go refuses to send, as for a header it cannot
		// carry, says nothing of the service.
		if h.serves.NoAnswer != nil && (tried || ctx.Err() != nil) {
			h.serves.NoAnswer(h.base.Host, f.why)
		}
		return nil, f
	}
	defer resp.Body.Close()
	// After a 101 Go hands over the connection as the body and no longer
	// ends its read with ctx.
	defer context.AfterFunc(ctx, func() { resp.Body.Close() })()
	text, err := io.ReadAll(io.LimitReader(resp.Body, h.s.MaxAnswer+1))
	status := resp.StatusCode
	answered := fmt.Sprintf("the service answered %d", status)
	if err != nil && ctx.Err() != nil {
		err = ctx.Err() // not that the body was closed
	}
	switch {
	case err != nil:
		return nil, &failed{left: true, status: int32(status), length: len(text), why: "the answer broke off: " + h.reason(err, true)}
	case int64(len(text)) > h.s.MaxAnswer:
		return nil, &failed{left: true, status: int32(status), length: len(text), why: fmt.Sprintf("the answer is longer than %d bytes", h.s.MaxAnswer)}
	}
	answer := Json_Parse(string(text))
	switch {
	case status >= 400 && status < 500:
		return nil, &failed{refused: true, status: int32(status), body: answer, length: len(text), why: answered}
	case status < 200 || status >= 300:
		return nil, &failed{left: true, status: int32(status), length: len(text), why: answered}
	case len(bytes.TrimSpace(text)) == 0:
		return &Json{Text: "{}"}, nil // done, with nothing to say
	case answer == nil:
		return nil, &failed{left: true, unreadable: true, status: int32(status), length: len(text), why: "the answer is not a JSON object"}
	}
	return answer, nil
}

// reason is an error's text without the URL that Go puts before it,
// whose query may hold a credential, cut at 4 KiB. Once the call has
// left, Go's text may quote what came, which may be the request sent
// back: it is kept only for an error known to quote nothing, the
// time's end, the connection's, or one of two texts.
func (h Http) reason(err error, left bool) string {
	var u *url.Error
	if errors.As(err, &u) {
		err = u.Err
	}
	root := err
	for next := errors.Unwrap(root); next != nil; next = errors.Unwrap(root) {
		root = next
	}
	var ofNet net.Error
	switch {
	case !left, errors.As(err, &ofNet), root == io.EOF, root == io.ErrUnexpectedEOF,
		root.Error() == "http: server closed idle connection",
		root.Error() == fmt.Sprintf("net/http: server response headers exceeded %d bytes; aborted", h.s.MaxAnswer):
		return cut(err.Error())
	}
	return "what came cannot be read as HTTP"
}

// A Field is one name and its value: text, or the fields of a group,
// or a list of strings or of groups, or a JSON object sent as it is.
// Its fields are exported for rt's == to compare, as Json's text is.
type Field struct {
	Name  string
	Text  string  // a form's value
	JSON  string  // JSON's, when it is not a group or a list
	Group []Field // a group's fields, or a list's groups, each with no name
	List  []string
	Kind  int32 // 0 a value, isGroup, isList or isGroups; an int32, as rt compares
}

const (
	isGroup = iota + 1
	isList
	isGroups
)

func quote(s string) string { return string(encode(s)) }

func Field_String_String(name, value string) Field {
	return Field{Name: name, Text: value, JSON: quote(value)}
}
func Field_String_Long(name string, value int64) Field {
	s := strconv.FormatInt(value, 10)
	return Field{Name: name, Text: s, JSON: s}
}

// Field_String_Double writes a number as Kogo's toString() does. JSON
// has no NaN and no infinity, so neither is a field.
func Field_String_Double(name string, value float64) Field {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		panic(fmt.Sprintf("field: %s is %s, which no service reads", name, rt.ToString(value)))
	}
	return Field{Name: name, Text: rt.ToString(value), JSON: rt.ToString(value)}
}
func Field_String_Boolean(name string, value bool) Field {
	s := strconv.FormatBool(value)
	return Field{Name: name, Text: s, JSON: s}
}
func Field_String_ListString(name string, values kogo.List[string]) Field {
	return Field{Name: name, List: values, Kind: isList}
}
func Field_String_Json(name string, json Json) Field {
	return Field{Name: name, Text: json.Text, JSON: json.Text}
}
func Group(name string, fields kogo.List[Field]) Field {
	return Field{Name: name, Group: fields, Kind: isGroup}
}
func Groups(name string, values kogo.List[kogo.List[Field]]) Field {
	f := Field{Name: name, Kind: isGroups}
	for _, fields := range values {
		f.Group = append(f.Group, Group("", fields))
	}
	return f
}

// form adds fields to a form or a query, in the order given: a
// group's as group[name], a list's values each as name[], and a list
// of groups' as name[0][field].
func form(to []byte, outer string, fields []Field) []byte {
	for _, f := range fields {
		name := f.Name
		if outer != "" {
			name = outer + "[" + f.Name + "]"
		}
		switch f.Kind {
		case isList:
			for _, v := range f.List {
				to = pair(to, name+"[]", v)
			}
		case isGroup:
			to = form(to, name, f.Group)
		case isGroups:
			for i, g := range f.Group {
				to = form(to, fmt.Sprintf("%s[%d]", name, i), g.Group)
			}
		default:
			to = pair(to, name, f.Text)
		}
	}
	return to
}

func pair(to []byte, name, value string) []byte {
	if len(to) > 0 {
		to = append(to, '&')
	}
	return append(to, url.QueryEscape(name)+"="+url.QueryEscape(value)...)
}

// object writes fields as a JSON object, in the order given.
func object(fields []Field) []byte {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, f := range fields {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(encode(f.Name))
		b.WriteByte(':')
		switch f.Kind {
		case isList:
			b.Write(encode(append([]string{}, f.List...)))
		case isGroup:
			b.Write(object(f.Group))
		case isGroups:
			b.WriteByte('[')
			for i, g := range f.Group {
				if i > 0 {
					b.WriteByte(',')
				}
				b.Write(object(g.Group))
			}
			b.WriteByte(']')
		default:
			b.WriteString(f.JSON)
		}
	}
	b.WriteByte('}')
	return b.Bytes()
}
