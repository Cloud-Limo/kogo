// Package rpc is the Go behind Kogo's package kogo.rpc, in
// prelude/rpc.kg, and the server of a table of operations
// (spec/15-operations.md; doc/design.md, "The server").
package rpc

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"reflect"
	"runtime/debug"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// A Request is what the server read of one HTTP request. Its field is
// unexported so that no Go outside rpc makes one: an operation's
// request is always one a Handler or Call was handed.
type Request struct{ r *http.Request }

// Request_Header matches the header's name whatever its case, and
// gives its first value. Go keeps Host out of the headers, and gives
// "" for a request with none, which this answers nil. A value
// that is not UTF-8 ends the request: it panics with a notText, which
// run answers 400 and does not log.
func Request_Header(this Request, name string) *string {
	v := this.r.Header.Values(name)
	if strings.EqualFold(name, "Host") {
		v = nil
		if this.r.Host != "" {
			v = []string{this.r.Host}
		}
	}
	if len(v) == 0 {
		return nil
	} else if !utf8.ValidString(v[0]) {
		panic(notText(http.CanonicalHeaderKey(name)))
	}
	return &v[0]
}

// A notText is the panic of a header read whose value is not UTF-8,
// with the header's name, never its value.
type notText string

func (n notText) String() string { return "the header " + string(n) + " is not UTF-8" }

func Request_Cookie(this Request, name string) *string {
	if c, err := this.r.Cookie(name); err == nil {
		return &c.Value
	}
	return nil
}

// Request_ClientAddress is the address of what connected to the
// server, without its port. Behind a proxy, main sets the request's
// RemoteAddr from the proxy's header before the Handler sees it.
func Request_ClientAddress(this Request) string {
	if host, _, err := net.SplitHostPort(this.r.RemoteAddr); err == nil {
		return host
	}
	return this.r.RemoteAddr
}

// SameSite, Cookie and Reply are prelude/rpc.kg's, written here as
// the emitter would write them.
type SameSite string

const (
	SameSite_Strict SameSite = "Strict"
	SameSite_Lax    SameSite = "Lax"
	SameSite_None   SameSite = "None"
)

var SameSite_entries = []SameSite{SameSite_Strict, SameSite_Lax, SameSite_None}

type Cookie struct {
	_             struct{} `kogo:"Cookie"`
	Name          string   `kogo:"name"`
	Value         string   `kogo:"value"`
	Path          string   `kogo:"path"`
	MaxAgeSeconds int64    `kogo:"maxAgeSeconds"`
	SameSite      SameSite `kogo:"sameSite"`
	Secure        bool     `kogo:"secure"`
	HttpOnly      bool     `kogo:"httpOnly"`
}

type Reply[A any] struct {
	_       struct{}          `kogo:"Reply"`
	Answer  A                 `kogo:"answer"`
	Cookies kogo.List[Cookie] `kogo:"cookies"`
}

// Refused is prelude/rpc.kg's too: an operation's refusal, its words
// and the key of the input they are about, or nil. Call gives it as its
// error.
type Refused struct {
	_     struct{} `kogo:"Refused"`
	Words string   `kogo:"words"`
	Field *string  `kogo:"field"`
}

func (r Refused) Error() string { return r.Words }

// A Left is what an operation refuses with: words alone, or a Refused.
type Left interface{ string | Refused }

// refusal gives l as a Refused.
func refusal[L Left](l L) Refused {
	if words, ok := any(l).(string); ok {
		return Refused{Words: words}
	}
	return any(l).(Refused)
}

func (r Reply[A]) reply() (reflect.Value, kogo.List[Cookie]) {
	return reflect.ValueOf(&r.Answer).Elem(), r.Cookies
}

// browserRefuses says why a browser drops c, or "" when it keeps it.
// Browsers read the prefixes in any case.
func browserRefuses(c Cookie) string {
	name := strings.ToLower(c.Name)
	switch {
	case c.SameSite == SameSite_None && !c.Secure:
		return "SameSite None needs secure"
	case strings.HasPrefix(name, "__secure-") && !c.Secure:
		return "the prefix __Secure- needs secure"
	case strings.HasPrefix(name, "__host-") && (!c.Secure || c.Path != "/"):
		return `the prefix __Host- needs secure and the path "/"`
	}
	return ""
}

// An answered is an answer's JSON and the cookies it sets, with the
// value itself, which Call gives.
type answered struct {
	body    []byte
	cookies []*http.Cookie
	value   any
}

// An Operation is one row of a table: its name on the wire and its
// fun, which Tx and Db take with its Go type, so that Go checks it.
type Operation[Env any] struct {
	Name  string
	input reflect.Type
	run   func(db kogo.Db, again func(*pgconn.PgError) bool, env Env, r Request, input any) kogo.Either[Refused, answered]
}

// Tx is the row of an operation that takes a SerializableTx or a Tx,
// as serializable says: it runs in one transaction at SERIALIZABLE or
// at READ COMMITTED, run again on a conflict for as long as again
// says, which an answer commits and a refusal or a panic rolls
// back. The answer is written inside it, so that one that has no JSON
// rolls back too.
func Tx[Env, I, A any, L Left](name string, serializable bool, f func(kogo.Tx, Env, Request, I) kogo.Either[L, A]) Operation[Env] {
	return Operation[Env]{name, reflect.TypeFor[I](), func(db kogo.Db, again func(*pgconn.PgError) bool, env Env, r Request, input any) kogo.Either[Refused, answered] {
		return kogo.Either_fun(func(raise kogo.Raise[Refused]) answered {
			return kogo.InTx(db, serializable, again, func(tx kogo.Tx) answered {
				return answer(name, bind[A, L](f(tx, env, r, input.(I)), raise))
			})
		})
	}}
}

// Db is the row of an operation that takes a Db and runs in no
// transaction of the server's.
func Db[Env, I, A any, L Left](name string, f func(kogo.Db, Env, Request, I) kogo.Either[L, A]) Operation[Env] {
	return Operation[Env]{name, reflect.TypeFor[I](), func(db kogo.Db, _ func(*pgconn.PgError) bool, env Env, r Request, input any) kogo.Either[Refused, answered] {
		return kogo.Either_fun(func(raise kogo.Raise[Refused]) answered {
			return answer(name, bind[A, L](f(db, env, r, input.(I)), raise))
		})
	}}
}

// Gated is a gated row: the gate runs in the operation's transaction
// and answers a call, or facts, or a refusal, and the work takes that
// answer where an ungated operation takes the request (doc/gates.md). A refusal of
// either is the operation's, and rolls back. The transaction is of
// the kind serializable says, as the gate's first parameter names.
func Gated[Env, I, P, A any, L Left](name string, serializable bool, gate func(kogo.Tx, Env, Request, I) kogo.Either[string, P],
	work func(Env, P, I) kogo.Either[L, A]) Operation[Env] {
	return Operation[Env]{name, reflect.TypeFor[I](), func(db kogo.Db, again func(*pgconn.PgError) bool, env Env, r Request, input any) kogo.Either[Refused, answered] {
		in := input.(I)
		return kogo.Either_fun(func(raise kogo.Raise[Refused]) answered {
			return kogo.InTx(db, serializable, again, func(tx kogo.Tx) answered {
				given := bind[P, string](reading(tx, serializable, func() kogo.Either[string, P] { return gate(tx, env, r, in) }), raise)
				return answer(name, bind[A, L](work(env, given, in), raise))
			})
		})
	}}
}

// Outside is a gated row whose work is an action fun, so that it runs
// with no transaction open (doc/gates.md, "Work that changes
// something outside"): the gate runs once, in a transaction that commits
// before the work is called, of the kind serializable says. A refusal of either is the operation's.
func Outside[Env, I, P, A any, L Left](name string, serializable bool, gate func(kogo.Tx, Env, Request, I) kogo.Either[string, P], work func(Env, P, I) kogo.Either[L, A]) Operation[Env] {
	return Operation[Env]{name, reflect.TypeFor[I](), func(db kogo.Db, again func(*pgconn.PgError) bool, env Env, r Request, input any) kogo.Either[Refused, answered] {
		in := input.(I)
		return kogo.Either_fun(func(raise kogo.Raise[Refused]) answered {
			given := kogo.InTx(db, serializable, again, func(tx kogo.Tx) P {
				return bind[P, string](reading(tx, serializable, func() kogo.Either[string, P] { return gate(tx, env, r, in) }), raise)
			})
			return answer(name, bind[A, L](work(env, given, in), raise))
		})
	}}
}

// reading runs a gate held to reading (doc/gates.md, "A gate reads
// and decides; it does not write"): in a savepoint that Postgres
// holds read-only, where it refuses a write, nextval and a row lock,
// and a panic is the gate's bug. The savepoint is released before the
// work, which writes again, and a setting the gate made stays. A gate
// on a Tx may lock, which Postgres's read-only mode refuses with a
// write, so it runs as it is, held by kogo check alone.
func reading[P any](tx kogo.Tx, serializable bool, gate func() kogo.Either[string, P]) kogo.Either[string, P] {
	if !serializable {
		return gate()
	}
	// A read-only first snapshot can leave the whole transaction out
	// of Postgres's serialization checks, also after it writes.
	kogo.Tx_Execute(tx, "select 1")
	return kogo.Tx_Atomically(tx, func() kogo.Either[string, P] {
		kogo.Tx_Execute(tx, "set local transaction_read_only = on")
		return gate()
	})
}

// bind gives what e holds, or raises its refusal as a Refused.
func bind[A any, L Left](e kogo.Either[L, A], raise kogo.Raise[Refused]) A {
	return kogo.Either_Bind[L, A](e, raise, refusal[L])
}

// Shared makes a gate that reads no input the gate of a row whose
// input is I.
func Shared[I, Env, P any](gate func(kogo.Tx, Env, Request) kogo.Either[string, P]) func(kogo.Tx, Env, Request, I) kogo.Either[string, P] {
	return func(tx kogo.Tx, env Env, r Request, _ I) kogo.Either[string, P] { return gate(tx, env, r) }
}

// answer writes a, or the answer of a Reply with its cookies. A
// cookie that HTTP cannot carry, or that a browser drops without a
// word, is a bug, and panics. Max-Age is the
// cookie's seconds, and 0 or less ends it.
func answer[A any](op string, a A) answered {
	var b bytes.Buffer
	var cookies []*http.Cookie
	v := reflect.ValueOf(&a).Elem()
	if r, ok := any(a).(interface {
		reply() (reflect.Value, kogo.List[Cookie])
	}); ok {
		var cs kogo.List[Cookie]
		v, cs = r.reply()
		for _, c := range cs {
			cookies = append(cookies, httpCookie("the answer of "+op, c))
		}
	}
	b.WriteString(`{"type":"ok","value":`)
	write(&b, v, op, "value")
	b.WriteString("}")
	return answered{b.Bytes(), cookies, a}
}

// httpCookie gives c as net/http writes it, or panics, naming who set it.
func httpCookie(who string, c Cookie) *http.Cookie {
	hc := &http.Cookie{Name: c.Name, Value: c.Value, Path: c.Path, MaxAge: int(c.MaxAgeSeconds), Secure: c.Secure, HttpOnly: c.HttpOnly,
		SameSite: map[SameSite]http.SameSite{SameSite_Strict: http.SameSiteStrictMode, SameSite_Lax: http.SameSiteLaxMode, SameSite_None: http.SameSiteNoneMode}[c.SameSite]}
	if hc.MaxAge <= 0 {
		hc.MaxAge = -1
	}
	if err := hc.Valid(); err != nil {
		panic(fmt.Sprintf("%s sets a cookie HTTP cannot carry: %v", who, err))
	}
	if refused := browserRefuses(c); refused != "" {
		panic(fmt.Sprintf("%s sets a cookie %s that a browser refuses: %s", who, c.Name, refused))
	}
	return hc
}

// SetCookies writes a Reply's cookies to w, for a route that answers
// in Go what Call gave it. It panics on a cookie the server refuses.
func SetCookies(w http.ResponseWriter, cookies kogo.List[Cookie]) {
	for _, c := range cookies {
		http.SetCookie(w, httpCookie("rpc.SetCookies", c))
	}
}

// A Table is what the emitter writes for an api list that names its
// check: the check, its operations and the entries (Name_entries) of
// each enum they reach. NewHandler needs those of each enum an input
// reaches, and panics without them. Its fields are unexported, so the
// check is no fun an application's Go can call (doc/way.md, "Go").
type Table[Env any] struct {
	check      func(kogo.Tx, Env, Request) kogo.Either[string, rt.Unit]
	operations []Operation[Env]
	enums      []any
}

func NewTable[Env any](check func(kogo.Tx, Env, Request) kogo.Either[string, rt.Unit], operations []Operation[Env], enums []any) Table[Env] {
	return Table[Env]{check, operations, enums}
}

// An Unserved is what the emitter writes for an unchecked list. No
// handler takes one and its fields are unexported, so it cannot be
// mounted for a browser (spec/15-operations.md 15.1).
type Unserved[Env any] struct {
	operations []Operation[Env]
	enums      []any
}

func NewUnserved[Env any](operations []Operation[Env], enums []any) Unserved[Env] {
	return Unserved[Env]{operations, enums}
}

// A Handler serves a table at the names of its operations, POST
// /name, under the path where main mounts it with http.StripPrefix.
type Handler[Env any] struct {
	*server[Env]
	// MaxBody is the most bytes of a body the Handler reads: 64 KiB
	// unless main sets it. Past it the answer is 413. A body is built
	// whole into a tree before its type is checked, so until it is
	// answered one request can take up to 35 times MaxBody in memory:
	// 2 MB at the default, 35 MB at 1 MiB.
	MaxBody int64
}

// A server is what a Handler and Calls share: a list, its check if
// it has one, and what its operations run with.
type server[Env any] struct {
	// Limit is how long a request may take, from its start to its
	// answer: past it, what it waits on ends and the answer is 503.
	Limit time.Duration
	check func(kogo.Tx, Env, Request) kogo.Either[string, rt.Unit]
	ops   map[string]Operation[Env]
	read  reader
	// db opens each transaction of a request: the pool's, or for a
	// test's call (CallRow) the test's own database.
	db  kogo.Db
	env Env
	log *slog.Logger
	// rethrow panics again with a panic that would be answered 500:
	// a test's call, which the panic fails where it was raised.
	rethrow bool
}

// NewHandler serves t over pool with env, and logs to log. Its Limit
// is 90 seconds and its MaxBody 64 KiB. It panics if t has no check,
// or lacks an enum's entries that an input reaches, or on a pool
// kogo.CheckPool refuses or an env kogo.CheckHandles does.
func NewHandler[Env any](t Table[Env], pool *pgxpool.Pool, env Env, log *slog.Logger) *Handler[Env] {
	if t.check == nil {
		panic("the table has no check: a list that a browser calls names one, api name checkedBy check")
	}
	return &Handler[Env]{newServer(t.check, t.operations, t.enums, pooled(pool), env, log), 64 << 10}
}

// pooled is the Db of a server over pool, which it checks.
func pooled(pool *pgxpool.Pool) kogo.Db {
	if pool != nil {
		kogo.CheckPool(pool, true)
	}
	return kogo.NewDb(context.Background(), pool)
}

func newServer[Env any](check func(kogo.Tx, Env, Request) kogo.Either[string, rt.Unit], ops []Operation[Env], enums []any, db kogo.Db, env Env, log *slog.Logger) *server[Env] {
	kogo.CheckHandles(env)
	h := &server[Env]{90 * time.Second, check, map[string]Operation[Env]{}, newReader(enums), db, env, log, false}
	for _, op := range ops {
		h.read.check(op.input, map[reflect.Type]bool{})
		h.ops[op.Name] = op
	}
	return h
}

// ServeHTTP gives each request an id, before any rerun, and logs one
// line for it with its outcome, its reruns and its time, one more
// for a database that is down or cut off, with the driver's error,
// or for a service that did not answer (kogo.Call.NoAnswer), with the
// panic's message, and one for a panic, with its message and trace.
// Each names the operation, or the first 64 bytes of a path that is
// none's. It logs no input, answer or refusal.
func (h *Handler[Env]) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	// The body is read whole first, whatever the operation, since Go
	// watches for a client that leaves only once it is: one that left
	// during the check or a Unit operation is then 499 at once.
	body, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, h.MaxBody))
	res := h.run(r, name, func(op Operation[Env]) (any, result) {
		input := reflect.ValueOf(rt.Unit{})
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			return nil, result{status: http.StatusMethodNotAllowed}
		} else if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
			return nil, result{status: http.StatusUnsupportedMediaType, text: name + ": the body is not application/json"}
		} else if op.input != input.Type() {
			var err error
			var tooLarge *http.MaxBytesError
			if input, err = h.read.readBody(op.input, io.MultiReader(bytes.NewReader(body), errReader{readErr})); errors.As(err, &tooLarge) {
				return nil, result{status: http.StatusRequestEntityTooLarge, text: fmt.Sprintf("%s: the input is past %d bytes", name, tooLarge.Limit)}
			} else if err != nil {
				return nil, result{status: http.StatusBadRequest, text: name + ": " + err.Error()}
			}
		}
		return input.Interface(), result{}
	})
	switch {
	case res.status != http.StatusOK:
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(res.status)
		w.Write([]byte(res.text))
	case res.refused:
		w.Header().Set("Content-Type", "application/json")
		field := "null"
		if res.field != nil {
			field = quote(*res.field)
		}
		w.Write([]byte(`{"type":"refused","message":` + quote(res.text) + `,"field":` + field + `}`))
	default:
		w.Header().Set("Content-Type", "application/json")
		for _, c := range res.answer.cookies {
			http.SetCookie(w, c)
		}
		w.Write(res.answer.body)
	}
}

// An errReader gives the error that ended the body's read, or io.EOF.
type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, cmp.Or(e.err, io.EOF) }

// statusLeft is the status of a request whose client left before it
// was answered, which nobody reads: nginx's, so that its log and the
// served line agree.
const statusLeft = 499

// A result is how one call ended: at 200 an answer, or a refusal
// whose words are text, about the input's key field or none; at any
// other status, text is what a browser is answered.
type result struct {
	status  int
	text    string
	field   *string
	refused bool
	answer  answered
}

// run is what a browser's call and Call share: the id, the log's
// lines, the list's check, the limit and the reruns. input gives the
// operation's input, or how the call ends without one. One deadline,
// Limit from the start, is on the context of everything inside: the
// wait for a connection, each statement, the pause before a rerun. The
// environment's handles are bound to the call (kogo.For), and a call
// out ends at that deadline too, though not when the client leaves.
func (h *server[Env]) run(r *http.Request, name string, input func(Operation[Env]) (any, result)) (res result) {
	start := time.Now()
	id := kogo.NewId().String()
	op, found := h.ops[name]
	logged := name
	if !found { // the caller's text, as long as it likes
		logged = name[:min(len(name), 64)]
	}
	called := kogo.Call{By: start.Add(h.Limit), Log: []any{"request", id, "operation", logged}}
	// The newest call out that got no answer, for the 503 of a panic
	// whose text holds that failure as rt.ToString writes it: one the
	// program met and dealt with does not make a later panic of its
	// own a 503, even one whose text holds the bare why, such as "EOF".
	// error(...) panics with a string: an error, as Postgres's, may
	// quote a caller's text and is never that failure.
	// limited says that the request's limit, and not the service, ended it.
	service, why, limited := "", "", ""
	called.NoAnswer = func(host, w string) {
		service, why, limited = host, w, ""
		if !time.Now().Before(called.By) {
			limited = "the request's limit ended the call: "
		}
	}
	log, env := h.log.With(called.Log...), kogo.For(h.env, called)
	reruns := 0
	defer func() {
		outcome := fmt.Sprint(res.status)
		if res.status == http.StatusOK {
			outcome = map[bool]string{false: "ok", true: "refused"}[res.refused]
		}
		log.Info("served", "outcome", outcome, "reruns", reruns, "duration", time.Since(start))
	}()
	ctx, cancel := context.WithDeadline(r.Context(), called.By)
	defer cancel()
	r = r.WithContext(ctx)
	ranOut := false
	defer func() {
		p := recover()
		said, _ := p.(string)
		noAnswer := why != "" && strings.Contains(said, "(why="+why+")")
		err, _ := p.(error)
		var pg *pgconn.PgError
		code := ""
		if errors.As(err, &pg) {
			code = pg.Code
		}
		ended := errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || code == "57014"
		switch header, ok := p.(notText); {
		case p == nil:
		case ok:
			res = result{status: http.StatusBadRequest, text: name + ": " + header.String()}
		case (ranOut || ended) && ctx.Err() == context.Canceled:
			res = result{status: statusLeft}
		case (ranOut || ended) && ctx.Err() != nil:
			res = result{status: http.StatusServiceUnavailable, text: "request " + id}
		case code == "57014" || kogo.Ended(p):
			log.Error("database", "error", err.Error())
			res = result{status: http.StatusServiceUnavailable, text: "request " + id}
		case noAnswer:
			log.Error("service", "service", service, "error", limited+why, "message", fmt.Sprintf("%.4096s", said))
			res = result{status: http.StatusServiceUnavailable, text: "request " + id}
		case h.rethrow:
			panic(p)
		default:
			log.Error("panic", "message", fmt.Sprint(p), "trace", string(debug.Stack()))
			res = result{status: http.StatusInternalServerError, text: "request " + id}
		}
	}()
	// The list's check runs first, once, in a read-only transaction
	// of its own: its refusal is a 403 with its words. An unchecked
	// list has none, and only Call reaches it.
	db := h.db.With(ctx)
	if h.check != nil {
		checked := kogo.ReadOnlyTx(db, func(tx kogo.Tx) kogo.Either[string, rt.Unit] { return h.check(tx, env, Request{r}) })
		if refusal, refused := checked.(kogo.Either_Left[string]); refused {
			return result{status: http.StatusForbidden, text: refusal.Value}
		}
	}
	if !found {
		return result{status: http.StatusNotFound}
	}
	in, stop := input(op)
	if stop.status != 0 {
		return stop
	}
	again := func(*pgconn.PgError) bool {
		if ranOut = ctx.Err() != nil; !ranOut {
			reruns++
		}
		return !ranOut
	}
	switch got := op.run(db, again, env, Request{r}, in).(type) {
	case kogo.Either_Left[Refused]:
		return result{status: http.StatusOK, text: got.Value.Words, field: got.Value.Field, refused: true}
	case kogo.Either_Right[answered]:
		res = result{status: http.StatusOK, answer: got.Value}
	}
	return res
}

// An Op is one operation as hand-written Go calls it: its name on the
// wire with its input's and its answer's types, which the emitter
// writes beside the operation's table as Name_op.
type Op[Env, I, A any] struct{ name string }

func NewOp[Env, I, A any](name string) Op[Env, I, A] { return Op[Env, I, A]{name} }

// Calls runs the operations of an unchecked list for main's routes.
// It shares a Handler's server but has no ServeHTTP, and so is no
// http.Handler: no browser reaches the list, and only Call does. Its
// Limit is a Handler's. Its blank field keeps it from converting to a
// Handler outside this package.
type Calls[Env any] struct {
	*server[Env]
	_ struct{}
}

// NewCalls is NewHandler for an unchecked list.
func NewCalls[Env any](u Unserved[Env], pool *pgxpool.Pool, env Env, log *slog.Logger) *Calls[Env] {
	return &Calls[Env]{server: newServer(nil, u.operations, u.enums, pooled(pool), env, log)}
}

// Failed is the error Call gives where a browser would be answered
// other than 200: the status, for a route to answer, and the text.
type Failed struct {
	Status int
	Text   string
}

func (f Failed) Error() string { return fmt.Sprintf("%d %s", f.Status, f.Text) }

// Call runs op of c's list with input for the request r, as a Handler
// runs a browser's call: with a request id, the served line, the
// limit and the reruns. It reads no body: the input is Go's, and only
// its enums and its Strings can be wrong, which Call checks as the
// strict reader does. Its error is a Refused, with the field where the
// operation named one, or a Failed with the
// status and text a browser would be answered: 400 for an enum, a
// String that holds U+0000 or is not UTF-8 or a header that is not,
// 404 for an operation not of the list, 499 where r's client left,
// 500 with the request's id for a panic, 503 with it past the limit
// or where the database or a service is down.
func Call[Env, I, A any](c *Calls[Env], r *http.Request, op Op[Env, I, A], input I) (A, error) {
	res := c.run(r, op.name, func(Operation[Env]) (any, result) {
		if err := c.read.valid(reflect.ValueOf(&input).Elem(), "input"); err != nil {
			return nil, result{status: http.StatusBadRequest, text: op.name + ": " + err.Error()}
		}
		return input, result{}
	})
	var none A
	switch {
	case res.status != http.StatusOK:
		return none, Failed{res.status, res.text}
	case res.refused:
		return none, Refused{Words: res.text, Field: res.field}
	}
	return res.answer.value.(A), nil
}
