package rpc

// DEV-2222: probes of the server, kept on the run's own branch. Each
// test prints what was sent and what came back; a probe that shows a
// fault says FAULT in its line and does not fail the test, so that
// the whole battery runs.

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Cloud-Limo/kogo/internal/testdb"
	"github.com/Cloud-Limo/kogo/prelude/kogo"
	khttp "github.com/Cloud-Limo/kogo/prelude/kogo/http"
	klog "github.com/Cloud-Limo/kogo/prelude/kogo/log"
	ktime "github.com/Cloud-Limo/kogo/prelude/kogo/time"
	"github.com/Cloud-Limo/kogo/rt"
)

type atkKind string

type atkLine struct {
	_      struct{}          `kogo:"Line"`
	Note   string            `kogo:"note"`
	Amount int64             `kogo:"amount"`
	Tags   kogo.List[string] `kogo:"tags"`
}

type atkIn struct {
	_     struct{}           `kogo:"In"`
	Id    kogo.Uuid          `kogo:"id"`
	Day   ktime.LocalDate    `kogo:"day"`
	At    ktime.LocalTime    `kogo:"at"`
	N     int32              `kogo:"n"`
	L     int64              `kogo:"l"`
	D     float64            `kogo:"d"`
	B     bool               `kogo:"b"`
	Kind  atkKind            `kogo:"kind"`
	Note  *string            `kogo:"note"`
	Lines kogo.List[atkLine] `kogo:"lines"`
}

type atkEnv struct {
	_   struct{}   `kogo:"Env"`
	Idp khttp.Http `kogo:"idp"`
	Log klog.Log   `kogo:"log"`
}

func atkText(tx kogo.Tx, sql string, args ...any) string {
	return kogo.Tx_QuerySingle(tx, sql, func(s kogo.Scan) (x string) { s(&x); return }, args...)
}

// atkStore sends every value of its input to Postgres and reads it
// back, as an operation that stores its input would.
func atkStore(tx kogo.Tx, _ atkEnv, _ Request, in atkIn) kogo.Either[string, string] {
	out := atkText(tx, "select $1::uuid::text", in.Id)
	day := kogo.Tx_QuerySingle(tx, "select $1::date", func(s kogo.Scan) (x ktime.LocalDate) { s(&x); return }, in.Day)
	at := kogo.Tx_QuerySingle(tx, "select $1::time", func(s kogo.Scan) (x ktime.LocalTime) { s(&x); return }, in.At)
	out += " " + day.String() + " " + at.String()
	out += " " + atkText(tx, "select ($1::int)::text || ' ' || ($2::bigint)::text || ' ' || ($3::float8)::text", in.N, in.L, in.D)
	if in.Note != nil {
		out += " " + atkText(tx, "select $1::text", *in.Note)
	}
	for _, l := range in.Lines {
		out += " " + atkText(tx, "select $1::text || $2::bigint::text", l.Note, l.Amount)
		for _, tag := range l.Tags {
			out += atkText(tx, "select $1::text", tag)
		}
	}
	return kogo.Either_Right[string]{Value: out}
}

func atkUnit(_ kogo.Db, _ atkEnv, _ Request, _ rt.Unit) kogo.Either[string, string] {
	return kogo.Either_Right[string]{Value: "unit"}
}

func atkPass(kogo.Tx, atkEnv, Request) kogo.Either[string, rt.Unit] {
	return kogo.Either_Right[rt.Unit]{}
}

func atkPool(t *testing.T) (pool kogo.Db, h func(ops []Operation[atkEnv], env atkEnv, log *slog.Logger) *Handler[atkEnv], c func(ops []Operation[atkEnv], env atkEnv, log *slog.Logger) *Calls[atkEnv]) {
	t.Setenv("DATABASE_URL", cmp.Or(os.Getenv("KOGO_TEST_DATABASE_URL"), "postgres://kogo:kogo@127.0.0.1/kogo_test"))
	p, drop := testdb.Open(context.Background(), "../../../testdata/schema.sql")
	t.Cleanup(drop)
	enums := []any{[]atkKind{"Plain", "Odd"}}
	return kogo.NewDb(context.Background(), p), func(ops []Operation[atkEnv], env atkEnv, log *slog.Logger) *Handler[atkEnv] {
			return NewHandler(NewTable(atkPass, ops, enums), p, env, log)
		}, func(ops []Operation[atkEnv], env atkEnv, log *slog.Logger) *Calls[atkEnv] {
			return NewCalls(NewUnserved(ops, enums), p, env, log)
		}
}

// logged gives the log's lines since the last call, as maps.
func atkLines(out *bytes.Buffer) (lines []map[string]any) {
	for l := range strings.Lines(out.String()) {
		var m map[string]any
		json.Unmarshal([]byte(l), &m)
		lines = append(lines, m)
	}
	out.Reset()
	return lines
}

func atkMsgs(lines []map[string]any) string {
	var msgs []string
	for _, l := range lines {
		msg := fmt.Sprint(l["msg"])
		if l["msg"] == "served" {
			msg += "=" + fmt.Sprint(l["outcome"])
		}
		if l["msg"] == "service" {
			msg += fmt.Sprintf("(%v: %v)", l["service"], l["error"])
		}
		if l["msg"] == "database" {
			msg += fmt.Sprintf("(%v)", l["error"])
		}
		if l["msg"] == "panic" {
			msg += fmt.Sprintf("(%.200v)", l["message"])
		}
		msgs = append(msgs, msg)
	}
	return strings.Join(msgs, ", ")
}

const atkGood = `{"id":"00000000-0000-0000-0000-000000000001","day":"2026-12-27","at":"10:30","n":1,"l":2,"d":1.5,"b":true,"kind":"Plain","note":null,"lines":[{"note":"a","amount":1,"tags":["x"]}]}`

// Item 3: what a caller sends, and whether any of it is a 500.
func TestAttackWire(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&out, nil))
	_, handler, _ := atkPool(t)
	h := handler([]Operation[atkEnv]{Tx("store", true, atkStore), Db("unit", atkUnit)}, atkEnv{}, log)
	with := func(key, value string) string { // atkGood with one key's value replaced
		var m map[string]json.RawMessage
		json.Unmarshal([]byte(atkGood), &m)
		m[key] = json.RawMessage(value)
		b, _ := json.Marshal(m)
		return string(b)
	}
	deep := strings.Repeat(`[`, 20000)
	cases := []struct{ what, body string }{
		{"the good body", atkGood},
		{"a key twice at depth, the last a good value", strings.Replace(atkGood, `"note":"a",`, `"note":"first","note":"a",`, 1)},
		{"a key twice at depth, the last of another type", strings.Replace(atkGood, `"note":"a",`, `"note":"a","note":7,`, 1)},
		{"a key twice at depth, the first of another type", strings.Replace(atkGood, `"note":"a",`, `"note":7,"note":"a",`, 1)},
		{"a key twice at depth, the first with U+0000", strings.Replace(atkGood, `"note":"a",`, `"note":"a\u0000","note":"a",`, 1)},
		{"a key twice at depth, the first with half a pair", strings.Replace(atkGood, `"note":"a",`, `"note":"\ud800","note":"a",`, 1)},
		{"an unknown key with U+0000 in its name", strings.Replace(atkGood, `"note":"a",`, `"note":"a","no\u0000te":1,`, 1)},
		{"an unknown key of half a pair", strings.Replace(atkGood, `"note":"a",`, `"note":"a","\udc00":1,`, 1)},
		{"U+0000 in a list of data classes", strings.Replace(atkGood, `"note":"a"`, `"note":"a\u0000b"`, 1)},
		{"U+0000 in a list in a list of data classes", strings.Replace(atkGood, `["x"]`, `["x","\u0000"]`, 1)},
		{"a raw NUL byte in a string", strings.Replace(atkGood, `"note":"a"`, "\"note\":\"a\x00b\"", 1)},
		{"half a pair, high, in a list of data classes", strings.Replace(atkGood, `"note":"a"`, `"note":"a\ud83db"`, 1)},
		{"half a pair, low alone", strings.Replace(atkGood, `"note":"a"`, `"note":"\udc00"`, 1)},
		{"two halves in the wrong order", strings.Replace(atkGood, `"note":"a"`, `"note":"\udc00\ud83d"`, 1)},
		{"a pair, escaped in upper case", strings.Replace(atkGood, `"note":"a"`, `"note":"\uD83D\uDE00"`, 1)},
		{"a high half then an escaped backslash-u", strings.Replace(atkGood, `"note":"a"`, `"note":"\ud83d\\udc00"`, 1)},
		{"an escaped backslash then ud800", strings.Replace(atkGood, `"note":"a"`, `"note":"\\ud800"`, 1)},
		{"a surrogate as raw UTF-8 bytes", strings.Replace(atkGood, `"note":"a"`, "\"note\":\"\xed\xa0\x80\"", 1)},
		{"an overlong UTF-8 slash", strings.Replace(atkGood, `"note":"a"`, "\"note\":\"\xc0\xaf\"", 1)},
		{"U+FFFF and U+10FFFF", strings.Replace(atkGood, `"note":"a"`, "\"note\":\"\uffff\U0010ffff\"", 1)},
		{"U+0001 escaped", strings.Replace(atkGood, `"note":"a"`, `"note":"\u0001"`, 1)},
		{"Int at its top", with("n", "2147483647")},
		{"Int past its top", with("n", "2147483648")},
		{"Int at its bottom", with("n", "-2147483648")},
		{"Int past its bottom", with("n", "-2147483649")},
		{"Int -0", with("n", "-0")},
		{"Int 1.0", with("n", "1.0")},
		{"Int 1e0", with("n", "1e0")},
		{"Int of 30,000 digits", with("n", strings.Repeat("9", 30000))},
		{"Long at its top", with("l", "9007199254740991")},
		{"Long past its top", with("l", "9007199254740992")},
		{"Long at its bottom", with("l", "-9007199254740991")},
		{"Long past its bottom", with("l", "-9007199254740992")},
		{"Long 2^63", with("l", "9223372036854775808")},
		{"Double at its top", with("d", "1.7976931348623157e308")},
		{"Double past its top", with("d", "1.8e308")},
		{"Double 1e999999999999", with("d", "1e999999999999")},
		{"Double smallest", with("d", "5e-324")},
		{"Double below smallest", with("d", "1e-999")},
		{"Double -0.0", with("d", "-0.0")},
		{"Double of 30,000 digits", with("d", strings.Repeat("9", 30000))},
		{"Double NaN", with("d", "NaN")},
		{"Double as a string", with("d", `"1"`)},
		{"LocalDate year 0000", with("day", `"0000-01-01"`)},
		{"LocalDate year 9999", with("day", `"9999-12-31"`)},
		{"LocalDate 29 Feb of 1900", with("day", `"1900-02-29"`)},
		{"LocalDate with U+0000", with("day", `"2026-12-27\u0000"`)},
		{"LocalTime to nine digits", with("at", `"23:59:59.999999999"`)},
		{"LocalTime 23:59:59.9999995", with("at", `"23:59:59.9999995"`)},
		{"LocalTime 24:00", with("at", `"24:00"`)},
		{"Uuid in upper case", with("id", `"ABCDEF00-0000-0000-0000-000000000001"`)},
		{"Uuid without dashes", with("id", `"abcdef00000000000000000000000001"`)},
		{"Uuid in braces", with("id", `"{abcdef00-0000-0000-0000-000000000001}"`)},
		{"enum in another case", with("kind", `"plain"`)},
		{"enum with U+0000", with("kind", `"Plain\u0000"`)},
		{"Boolean as 1", with("b", `1`)},
		{"lines null", with("lines", `null`)},
		{"lines an object", with("lines", `{}`)},
		{"a line null", with("lines", `[null]`)},
		{"20,000 arrays deep", deep},
		{"9,000 arrays deep where lines is", with("lines", strings.Repeat("[", 9000)+strings.Repeat("]", 9000))},
		{"a byte order mark first", "\xef\xbb\xbf" + atkGood},
		{"two values", atkGood + atkGood},
		{"a value then a NUL", atkGood + "\x00"},
		{"nothing", ""},
		{"null", "null"},
		{"an array", "[]"},
		{"UTF-16", "\xff\xfe{\x00}\x00"},
	}
	for _, c := range cases {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/store", strings.NewReader(c.body))
		r.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(w, r)
		lines := atkLines(&out)
		fault := ""
		if w.Code >= 500 {
			fault = "FAULT "
		}
		t.Logf("%s%s -> %d %.160q [%s]", fault, c.what, w.Code, w.Body.String(), atkMsgs(lines))
	}
}

// Item 3: the path, the method, the type and the cookies, over a real
// connection, so that Go's own reader of a request is in the path.
func TestAttackBoundary(t *testing.T) {
	var out bytes.Buffer
	var mu sync.Mutex
	log := slog.New(slog.NewJSONHandler(&lockedWriter{&mu, &out}, nil))
	_, handler, _ := atkPool(t)
	echo := func(_ kogo.Db, _ atkEnv, r Request, _ rt.Unit) kogo.Either[string, string] {
		return kogo.Either_Right[string]{Value: fmt.Sprintf("cookie=%s host=%s origin=%s addr=%s", rt.ToString(Request_Cookie(r, "SID")), rt.ToString(Request_Header(r, "Host")), rt.ToString(Request_Header(r, "Origin")), Request_ClientAddress(r))}
	}
	h := handler([]Operation[atkEnv]{Tx("store", true, atkStore), Db("unit", atkUnit), Db("echo", echo)}, atkEnv{}, log)
	mux := http.NewServeMux()
	mux.Handle("/rpc/", http.StripPrefix("/rpc", h))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	raw := func(request string) string {
		conn, err := net.Dial("tcp", srv.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		io.WriteString(conn, request)
		answer, _ := io.ReadAll(conn)
		head, body, _ := strings.Cut(string(answer), "\r\n\r\n")
		status, _, _ := strings.Cut(head, "\r\n")
		location := ""
		for l := range strings.SplitSeq(head, "\r\n") {
			if strings.HasPrefix(l, "Location:") || strings.HasPrefix(l, "Allow:") {
				location += " " + l
			}
		}
		return fmt.Sprintf("%s%s %.120q", status, location, body)
	}
	post := func(path, headers, body string) string {
		return fmt.Sprintf("POST %s HTTP/1.1\r\nHost: shop.example\r\nConnection: close\r\n%sContent-Length: %d\r\n\r\n%s", path, headers, len(body), body)
	}
	json := "Content-Type: application/json\r\n"
	many := strings.Repeat("SID=first; ", 1) + strings.Repeat("SID=later; ", 3200)
	cases := []struct{ what, request string }{
		{"the good request", post("/rpc/unit", json, "")},
		{"a name in another case", post("/rpc/UNIT", json, "")},
		{"a name with a letter escaped", post("/rpc/%75nit", json, "")},
		{"a second slash", post("/rpc//unit", json, "")},
		{"a slash after", post("/rpc/unit/", json, "")},
		{"dots", post("/rpc/x/../unit", json, "")},
		{"dots out of the mount", post("/rpc/../rpc/unit", json, "")},
		{"an escaped slash", post("/rpc%2Funit", json, "")},
		{"an escaped slash in the name", post("/rpc/x%2F..%2Funit", json, "")},
		{"escaped dots", post("/rpc/%2e%2e/rpc/unit", json, "")},
		{"a query", post("/rpc/unit?x=1", json, "")},
		{"a name of 6,000 bytes", post("/rpc/"+strings.Repeat("a", 6000), json, "")},
		{"a name with a newline escaped", post("/rpc/unit%0d%0aX:1", json, "")},
		{"a name with U+0000 escaped", post("/rpc/unit%00", json, "")},
		{"a name not UTF-8", post("/rpc/unit%ff", json, "")},
		{"the absolute form, another host", post("http://evil.example/rpc/echo", json, "")},
		{"GET", strings.Replace(post("/rpc/unit", json, ""), "POST", "GET", 1)},
		{"post in lower case", strings.Replace(post("/rpc/unit", json, ""), "POST", "post", 1)},
		{"OPTIONS", strings.Replace(post("/rpc/unit", json, ""), "POST", "OPTIONS", 1)},
		{"type in upper case", post("/rpc/unit", "Content-Type: APPLICATION/JSON\r\n", "")},
		{"type with a charset", post("/rpc/unit", "Content-Type: application/json; charset=utf-16\r\n", "")},
		{"type with a broken parameter", post("/rpc/unit", "Content-Type: application/json;;;=\r\n", "")},
		{"type with a parameter twice", post("/rpc/unit", "Content-Type: application/json; a=1; a=2\r\n", "")},
		{"text/plain with json as a parameter", post("/rpc/unit", "Content-Type: text/plain; application/json\r\n", "")},
		{"two types in one header, json first", post("/rpc/unit", "Content-Type: application/json, text/plain\r\n", "")},
		{"two types in one header, json last", post("/rpc/unit", "Content-Type: text/plain, application/json\r\n", "")},
		{"two type headers, text first", post("/rpc/unit", "Content-Type: text/plain\r\nContent-Type: application/json\r\n", "")},
		{"two type headers, json first", post("/rpc/unit", "Content-Type: application/json\r\nContent-Type: text/plain\r\n", "")},
		{"application/jsonx", post("/rpc/unit", "Content-Type: application/jsonx\r\n", "")},
		{"application/json+x", post("/rpc/unit", "Content-Type: application/json+x\r\n", "")},
		{"a type with a space before the slash", post("/rpc/unit", "Content-Type: application /json\r\n", "")},
		{"no type", post("/rpc/unit", "", "")},
		{"3,201 cookies of one name", post("/rpc/echo", json+"Cookie: "+many+"\r\n", "")},
		{"two cookie headers of one name", post("/rpc/echo", json+"Cookie: SID=first\r\nCookie: SID=second\r\n", "")},
		{"a cookie not UTF-8", post("/rpc/echo", json+"Cookie: SID=\xff\xfe\r\n", "")},
		{"a cookie in quotes", post("/rpc/echo", json+"Cookie: SID=\"quoted\"\r\n", "")},
		{"two Origin headers", post("/rpc/echo", json+"Origin: https://shop.example\r\nOrigin: https://evil.example\r\n", "")},
		{"an Origin not UTF-8", post("/rpc/echo", json+"Origin: \xff\r\n", "")},
		{"two Host headers", strings.Replace(post("/rpc/echo", json, ""), "Host: shop.example\r\n", "Host: shop.example\r\nHost: evil.example\r\n", 1)},
		{"a Host not UTF-8", strings.Replace(post("/rpc/echo", json, ""), "Host: shop.example", "Host: \xff\xfe", 1)},
		{"no Host, HTTP/1.0", strings.Replace(strings.Replace(post("/rpc/echo", json, ""), "Host: shop.example\r\n", "", 1), "HTTP/1.1", "HTTP/1.0", 1)},
		{"a body past the limit for an operation that reads none", post("/rpc/unit", json, strings.Repeat("x", 70000))},
		{"a body shorter than its length", "POST /rpc/store HTTP/1.1\r\nHost: shop.example\r\nConnection: close\r\n" + json + "Content-Length: 500\r\n\r\n{\"id\":"},
		{"a chunked body, good", "POST /rpc/store HTTP/1.1\r\nHost: shop.example\r\nConnection: close\r\n" + json + "Transfer-Encoding: chunked\r\n\r\n" + fmt.Sprintf("%x\r\n%s\r\n0\r\n\r\n", len(atkGood), atkGood)},
		{"a chunked body, broken", "POST /rpc/store HTTP/1.1\r\nHost: shop.example\r\nConnection: close\r\n" + json + "Transfer-Encoding: chunked\r\n\r\nzz\r\n"},
	}
	for _, c := range cases {
		answer := raw(c.request)
		mu.Lock()
		lines := atkLines(&out)
		mu.Unlock()
		fault := ""
		if strings.Contains(answer, " 500 ") {
			fault = "FAULT "
		}
		operation := ""
		if len(lines) > 0 {
			operation = fmt.Sprintf(" operation=%.40q", lines[len(lines)-1]["operation"])
		}
		t.Logf("%s%s -> %s [%s]%s", fault, c.what, answer, atkMsgs(lines), operation)
	}
}

type lockedWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// Item 2: 500 or 503.
func TestAttackService(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&out, nil))
	_, handler, _ := atkPool(t)
	handle := func(address string) khttp.Http {
		h, err := khttp.New(khttp.Service{Address: address, Encoding: khttp.JSON, MaxAnswer: 1 << 20, Timeout: 2 * time.Second, Log: log})
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	// A port that nothing listens on.
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	gone := "http://" + l.Addr().String()
	l.Close()
	lookup := khttp.Lookup_String_String("GET", "/me")
	// copes asks a service that is down, goes on without it, and then
	// sends the caller's text to Postgres as a number: the program's
	// own bug, which Postgres answers quoting the text.
	copes := func(tx kogo.Tx, e atkEnv, _ Request, p Person) kogo.Either[string, string] {
		khttp.Http_Ask(e.Idp, lookup, nil) // the answer is not needed: a cache's refresh
		return kogo.Either_Right[string]{Value: atkText(tx, "select ($1::text)::int::text", p.Name)}
	}
	// headed sets a header from the input, as a storefront's account is one.
	headed := func(_ kogo.Db, e atkEnv, _ Request, p Person) kogo.Either[string, string] {
		got := khttp.Http_Ask(khttp.Http_WithHeader(e.Idp, "X-Account", p.Name), lookup, nil)
		if _, ok := got.(kogo.Either_Right[khttp.Json]); !ok {
			panic("idp: " + rt.ToString(got))
		}
		return kogo.Either_Right[string]{Value: "asked"}
	}
	demands := func(_ kogo.Db, e atkEnv, _ Request, _ rt.Unit) kogo.Either[string, string] {
		got := khttp.Http_Ask(e.Idp, lookup, nil)
		if _, ok := got.(kogo.Either_Right[khttp.Json]); !ok {
			panic("idp: " + rt.ToString(got))
		}
		return kogo.Either_Right[string]{Value: "asked"}
	}
	ops := []Operation[atkEnv]{Tx("copes", false, copes), Db("headed", headed), Db("demands", demands)}
	post := func(h http.Handler, name, body string) (int, string, []map[string]any) {
		out.Reset()
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/"+name, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String(), atkLines(&out)
	}
	down := handler(ops, atkEnv{Idp: handle(gone)}, log)
	// First, what the service's silence reads as, to learn the why.
	_, _, lines := post(down, "demands", "")
	why := ""
	for _, l := range lines {
		if l["msg"] == "service" {
			why = fmt.Sprint(l["error"])
		}
	}
	t.Logf("a service that is down, and a program that panics with its failure -> [%s]", atkMsgs(lines))
	code, body, lines := post(down, "copes", `{"name":"x"}`)
	t.Logf("the program's bug, a service down beside it, the caller's text plain -> %d %q [%s]", code, body, atkMsgs(lines))
	text, _ := json.Marshal("(why=" + why + ")")
	code, body, lines = post(down, "copes", `{"name":`+string(text)+`}`)
	fault := ""
	if code == 503 {
		fault = "FAULT "
	}
	t.Logf("%sthe same bug, the caller's text %s -> %d %q [%s]", fault, text, code, body, atkMsgs(lines))

	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("X-Mode") {
		case "502":
			w.WriteHeader(502)
		default:
			w.Write([]byte("{}"))
		}
	}))
	defer up.Close()
	live := handler(ops, atkEnv{Idp: handle(up.URL)}, log)
	code, body, lines = post(live, "headed", `{"name":"acct_1"}`)
	t.Logf("a header from the input, a good value, a service that answers -> %d %q [%s]", code, body, atkMsgs(lines))
	code, body, lines = post(live, "headed", `{"name":"acct_1\nX-Other: 1"}`)
	fault = ""
	if code == 503 {
		fault = "FAULT "
	}
	t.Logf("%sa header from the input with a newline, a service that answers -> %d %q [%s]", fault, code, body, atkMsgs(lines))

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(502) }))
	defer bad.Close()
	code, body, lines = post(handler(ops, atkEnv{Idp: handle(bad.URL)}, log), "demands", "")
	t.Logf("a service whose proxy answers 502 -> %d %q [%s]", code, body, atkMsgs(lines))

	// A service that answers bytes that are no HTTP, of its choosing.
	noise, _ := net.Listen("tcp", "127.0.0.1:0")
	defer noise.Close()
	go func() {
		for {
			c, err := noise.Accept()
			if err != nil {
				return
			}
			go func() {
				buf := make([]byte, 4096)
				c.Read(buf)
				io.WriteString(c, "HTTP/1.1 "+strings.Repeat("A", 200000)+"\r\n\r\n")
				c.Close()
			}()
		}
	}()
	code, body, lines = post(handler(ops, atkEnv{Idp: handle("http://" + noise.Addr().String())}, log), "demands", "")
	size := 0
	for _, l := range lines {
		if l["msg"] == "service" || l["msg"] == "kogo.http: failed" {
			size += len(fmt.Sprint(l["error"])) + len(fmt.Sprint(l["why"]))
		}
	}
	t.Logf("a service that answers 200,000 bytes of no HTTP -> %d %q, %d lines, %d bytes of its text in the log", code, body, len(lines), size)
}

// Item 4: what rpc.Call lets through that the strict reader refuses.
func TestAttackCall(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&out, nil))
	_, handler, calls := atkPool(t)
	// keeps is an operation whose whole input is a String, as a
	// webhook's body is: it reads it as JSON would be kept, as text.
	keeps := func(tx kogo.Tx, _ atkEnv, _ Request, body string) kogo.Either[string, string] {
		return kogo.Either_Right[string]{Value: atkText(tx, "select $1::text", body)}
	}
	parses := func(_ kogo.Db, _ atkEnv, _ Request, body string) kogo.Either[string, string] {
		j := khttp.Json_Parse(body)
		if j == nil {
			return kogo.Either_Left[string]{Value: "no JSON"}
		}
		return kogo.Either_Right[string]{Value: rt.ToString(khttp.Json_String(*j, "to"))}
	}
	ops := []Operation[atkEnv]{Tx("keeps", false, keeps), Db("parses", parses), Tx("store", true, atkStore)}
	c := calls(ops, atkEnv{}, log)
	h := handler(ops, atkEnv{}, log)
	r := httptest.NewRequest("POST", "/hook", nil)
	for _, s := range []struct{ what, text string }{
		{"plain text", "abc"},
		{"U+0000", "a\x00b"},
		{"bytes that are not UTF-8", "caf\xe9"},
		{"a surrogate's bytes", "\xed\xa0\x80"},
	} {
		got, err := Call(c, r, NewOp[atkEnv, string, string]("keeps"), s.text)
		fault := ""
		if f, ok := err.(Failed); ok && f.Status == 500 {
			fault = "FAULT "
		}
		t.Logf("%sCall keeps %s -> %q, %v [%s]", fault, s.what, got, err, atkMsgs(atkLines(&out)))
		w := httptest.NewRecorder()
		quoted := `"` + strings.NewReplacer("\x00", `\u0000`).Replace(s.text) + `"`
		hr := httptest.NewRequest("POST", "/keeps", strings.NewReader(quoted))
		hr.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(w, hr)
		t.Logf("  the Handler, the same text as a body -> %d %q [%s]", w.Code, w.Body.String(), atkMsgs(atkLines(&out)))
	}
	got, err := Call(c, r, NewOp[atkEnv, string, string]("parses"), "{\"to\":\"caf\xe9@example.com\"}")
	fault := ""
	if strings.Contains(got, "\ufffd") {
		fault = "FAULT "
	}
	t.Logf("%sCall parses a body whose address is not UTF-8 -> %q, %v", fault, got, err)
	atkLines(&out)
	// What else Go may hand over that no body could say.
	nan := atkIn{Day: ktime.LocalDate{Year: 2026, Month: 12, Day: 27}, D: 0, L: 1 << 60, Kind: "Plain", Lines: nil}
	_, err = Call(c, r, NewOp[atkEnv, atkIn, string]("store"), nan)
	t.Logf("Call store with a Long of 2^60 and a nil list -> %v [%s]", err, atkMsgs(atkLines(&out)))
	nan.L, nan.Day = 1, ktime.LocalDate{Year: 2026, Month: 2, Day: 31}
	got, err = Call(c, r, NewOp[atkEnv, atkIn, string]("store"), nan)
	t.Logf("Call store with 31 Feb -> %q %v [%s]", got, err, atkMsgs(atkLines(&out)))
	nan.Kind = "plain"
	_, err = Call(c, r, NewOp[atkEnv, atkIn, string]("store"), nan)
	t.Logf("Call store with an enum that is none -> %v [%s]", err, atkMsgs(atkLines(&out)))
}

// Item 1: one request's handle, deadline and log names under load.
// Two Handlers share one environment and differ in their Limit; every
// operation logs its own name and calls a service that waits. Run it
// with -race.
func TestAttackFor(t *testing.T) {
	var out bytes.Buffer
	var mu sync.Mutex
	log := slog.New(slog.NewJSONHandler(&lockedWriter{&mu, &out}, nil))
	_, handler, _ := atkPool(t)
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(700 * time.Millisecond):
			w.Write([]byte(`{"path":"` + r.URL.Path + `"}`))
		}
	}))
	defer idp.Close()
	handle, err := khttp.New(khttp.Service{Address: idp.URL, Encoding: khttp.JSON, MaxAnswer: 1 << 10, Timeout: 5 * time.Second, Log: log})
	if err != nil {
		t.Fatal(err)
	}
	env := atkEnv{Idp: handle, Log: klog.New(log)}
	var ops []Operation[atkEnv]
	for i := range 20 {
		name := fmt.Sprintf("op%d", i)
		ops = append(ops, Db(name, func(_ kogo.Db, e atkEnv, _ Request, _ rt.Unit) kogo.Either[string, string] {
			klog.Log_Info(e.Log, name)
			return kogo.Either_Right[string]{Value: rt.ToString(khttp.Http_Ask(e.Idp, khttp.Lookup_String_String("GET", "/"+name), nil))}
		}))
	}
	short, long := handler(ops, env, log), handler(ops, env, log)
	short.Limit, long.Limit = 300*time.Millisecond, 10*time.Second
	var wg sync.WaitGroup
	var wrong sync.Map
	n := 0
	for round := range 3 {
		for i := range 20 {
			for _, h := range []*Handler[atkEnv]{short, long} {
				n++
				wg.Add(1)
				go func() {
					defer wg.Done()
					name := fmt.Sprintf("op%d", i)
					start, w := time.Now(), httptest.NewRecorder()
					r := httptest.NewRequest("POST", "/"+name, nil)
					r.Header.Set("Content-Type", "application/json")
					h.ServeHTTP(w, r)
					took, body := time.Since(start), w.Body.String()
					switch {
					case h == short && (!strings.Contains(body, "context deadline exceeded") || took > 650*time.Millisecond):
						wrong.Store(fmt.Sprint(round, name, " short"), fmt.Sprint(took, body))
					case h == long && (!strings.Contains(body, `/`+name+`\"`) || took < 650*time.Millisecond):
						wrong.Store(fmt.Sprint(round, name, " long"), fmt.Sprint(took, body))
					}
				}()
			}
		}
	}
	wg.Wait()
	bad := 0
	wrong.Range(func(k, v any) bool { bad++; t.Logf("FAULT %v: %v", k, v); return true })
	mu.Lock()
	lines := atkLines(&out)
	mu.Unlock()
	byRequest := map[any][]map[string]any{}
	for _, l := range lines {
		if l["request"] == nil {
			bad++
			t.Logf("FAULT a line names no request: %v", l)
		}
		byRequest[l["request"]] = append(byRequest[l["request"]], l)
	}
	for id, ls := range byRequest {
		app, served, failed := 0, 0, 0
		for _, l := range ls {
			if l["operation"] != ls[0]["operation"] {
				bad++
				t.Logf("FAULT request %v has lines of two operations: %v", id, ls)
			}
			switch {
			case l["by"] == "application":
				app++
				if l["msg"] != l["operation"] {
					bad++
					t.Logf("FAULT the application's line of %v is under %v", l["msg"], l["operation"])
				}
			case l["msg"] == "served":
				served++
			case l["msg"] == "kogo.http: failed":
				failed++
				if l["path"] != "/"+fmt.Sprint(l["operation"]) {
					bad++
					t.Logf("FAULT the failed call to %v is under %v", l["path"], l["operation"])
				}
			}
		}
		if app != 1 || served != 1 || failed > 1 {
			bad++
			t.Logf("FAULT request %v has %d application lines, %d served, %d failed", id, app, served, failed)
		}
	}
	t.Logf("%d requests on two Handlers of one environment, %d ids, %d lines, %d wrong", n, len(byRequest), len(lines), bad)
	// What main made is as it was: a call out on it knows no request.
	if got := rt.ToString(khttp.Http_Ask(env.Idp, khttp.Lookup_String_String("GET", "/main"), nil)); !strings.Contains(got, "/main") {
		t.Logf("FAULT main's own handle, after the load, answers %s", got)
	}

	// The shapes of an environment: which does For reach, and which
	// does CheckHandles refuse at the start.
	type inner struct {
		_   struct{}   `kogo:"Inner"`
		Idp khttp.Http `kogo:"idp"`
	}
	shapes := map[string]any{
		"a handle":                        handle,
		"a nullable handle":               struct{ Idp *khttp.Http }{&handle},
		"a data class's handle":           struct{ In inner }{inner{Idp: handle}},
		"a nullable data class's handle":  struct{ In *inner }{&inner{Idp: handle}},
		"a list of handles":               struct{ Idps kogo.List[khttp.Http] }{kogo.List[khttp.Http]{handle}},
		"a list of data classes' handles": struct{ Ins kogo.List[inner] }{kogo.List[inner]{{Idp: handle}}},
		"an interface's handle":           struct{ Idp any }{handle},
		"an interface's data class":       struct{ In any }{inner{Idp: handle}},
		"a Go map's handle":               struct{ Idps map[string]khttp.Http }{map[string]khttp.Http{"a": handle}},
		"a function's":                    struct{ Idp func() khttp.Http }{func() khttp.Http { return handle }},
		"an unexported property's":        struct{ idp khttp.Http }{handle},
		"a pointer to the environment":    &atkEnv{Idp: handle},
	}
	for what, e := range shapes {
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Logf("%s: refused at the start", what)
				}
			}()
			kogo.CheckHandles(e)
			t.Logf("%s: served", what)
		}()
	}
}

// Items 1, 3, 4 and 5: the probes added after the first battery.
func TestAttackMore(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&out, nil))
	db, handler, calls := atkPool(t)
	// A refusal that names a key the caller chose.
	names := func(_ kogo.Db, _ atkEnv, _ Request, p Person) kogo.Either[Refused, string] {
		return kogo.Either_Left[Refused]{Value: Refused{Words: "no", Field: &p.Name}}
	}
	// An answer worked out from two numbers the caller chose.
	sums := func(_ kogo.Db, _ atkEnv, _ Request, in atkIn) kogo.Either[string, int64] {
		return kogo.Either_Right[int64]{Value: in.L + in.L}
	}
	doubles := func(_ kogo.Db, _ atkEnv, _ Request, in atkIn) kogo.Either[string, float64] {
		return kogo.Either_Right[float64]{Value: in.D * 2}
	}
	// A webhook's: the body as one String, a member of it stored.
	stores := func(tx kogo.Tx, _ atkEnv, _ Request, body string) kogo.Either[string, string] {
		j := khttp.Json_Parse(body)
		if j == nil {
			return kogo.Either_Left[string]{Value: "no JSON"}
		}
		reason := khttp.Json_StringOrNull(*j, "message")
		return kogo.Either_Right[string]{Value: atkText(tx, "select $1::text", *reason)}
	}
	// A bug of an application's own Go, a binding that reads a file
	// that is cut short and panics with Go's error for it.
	breaks := func(_ kogo.Db, _ atkEnv, _ Request, _ rt.Unit) kogo.Either[string, string] {
		panic(fmt.Errorf("pdf: reading the logo: %w", io.ErrUnexpectedEOF))
	}
	ops := []Operation[atkEnv]{Db("names", names), Db("sums", sums), Db("doubles", doubles), Tx("stores", false, stores), Db("breaks", breaks)}
	h := handler(ops, atkEnv{}, log)
	post := func(name, body string) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/"+name, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(w, r)
		fault, valid := "", ""
		if w.Code >= 500 {
			fault = "FAULT "
		}
		if w.Code == 200 && !json.Valid(w.Body.Bytes()) {
			fault, valid = "FAULT ", " (no JSON)"
		}
		t.Logf("%s%s %.90s -> %d %.200q%s [%s]", fault, name, body, w.Code, w.Body.String(), valid, atkMsgs(atkLines(&out)))
	}
	post("names", `{"name":"x\",\"type\":\"ok\",\"a\":\""}`)
	post("names", `{"name":"line\nbreak \u2028 </script> \u0001"}`)
	post("sums", strings.Replace(atkGood, `"l":2`, `"l":9007199254740991`, 1))
	post("doubles", strings.Replace(atkGood, `"d":1.5`, `"d":1.7976931348623157e308`, 1))
	post("breaks", "")

	c := calls(ops, atkEnv{}, log)
	r := httptest.NewRequest("POST", "/hook", nil)
	for _, body := range []string{`{"message":"mailbox full"}`, `{"message":"mailbox\u0000full"}`, `{"message":"mailbox\ud800full"}`} {
		got, err := Call(c, r, NewOp[atkEnv, string, string]("stores"), body)
		fault := ""
		if f, ok := err.(Failed); ok && f.Status == 500 || strings.Contains(got, "\ufffd") {
			fault = "FAULT "
		}
		t.Logf("%sCall stores %s -> %q, %v [%s]", fault, body, got, err, atkMsgs(atkLines(&out)))
	}

	// The test's call: keys that a refusal might name.
	row := Row[atkEnv, atkIn, string]{nil, []Operation[atkEnv]{Db("refuses", func(_ kogo.Db, _ atkEnv, _ Request, in atkIn) kogo.Either[Refused, string] {
		return kogo.Either_Left[Refused]{Value: Refused{Words: "no", Field: in.Note}}
	})}, []any{[]atkKind{"Plain", "Odd"}}, "list", "refuses"}
	for _, key := range []string{"note", "", ".", "[", "lines[", "lines[0", "lines[0]x", "lines[-0]", "lines[99999999999999999999]", "lines[0].tags[0]", "lines[0].tags[0][0]", "lines..note", "id.x", "day.Year", "note.x", "lines[0].note.", "LINES"} {
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Logf("the test's call, a refusal naming %q -> panics: %.150v", key, p)
				}
			}()
			in := atkIn{Kind: "Plain", Note: &key}
			got := CallRow(db, atkEnv{}, NewRequest("127.0.0.1"), row, in)
			t.Logf("the test's call, a refusal naming %q -> passes, field %q", key, *got.Field)
		}()
	}
}

type atkNode struct {
	_ struct{} `kogo:"Node"`
	C *atkNode `kogo:"c"`
}

// Item 3: a data class that holds itself, which kogo check accepts as
// an input, sent as deep as Go's reader of JSON allows. The reader
// names each value by its path, and each level holds its own.
func TestAttackDeep(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&out, nil))
	_, handler, _ := atkPool(t)
	depth := func(_ kogo.Db, _ atkEnv, _ Request, n atkNode) kogo.Either[string, int32] {
		d := int32(1)
		for at := n.C; at != nil; at = at.C {
			d++
		}
		return kogo.Either_Right[int32]{Value: d}
	}
	h := handler([]Operation[atkEnv]{Db("depth", depth)}, atkEnv{}, log)
	send := func(what, body string, n int) {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		var peak atomic.Uint64
		stop := make(chan struct{})
		go func() {
			var m runtime.MemStats
			for {
				select {
				case <-stop:
					return
				default:
					runtime.ReadMemStats(&m)
					if m.HeapAlloc > peak.Load() {
						peak.Store(m.HeapAlloc)
					}
				}
			}
		}()
		start := time.Now()
		var wg sync.WaitGroup
		codes := map[int]int{}
		var mu sync.Mutex
		for range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				w := httptest.NewRecorder()
				r := httptest.NewRequest("POST", "/depth", strings.NewReader(body))
				r.Header.Set("Content-Type", "application/json")
				h.ServeHTTP(w, r)
				mu.Lock()
				codes[w.Code]++
				mu.Unlock()
			}()
		}
		wg.Wait()
		took := time.Since(start)
		runtime.ReadMemStats(&after)
		close(stop)
		debug.FreeOSMemory()
		t.Logf("%s: %d at once, each a body of %d bytes -> %v in %v; %d MB allocated, %d MB a request, %.0f times its body; the heap in use rose to %d MB above where it began",
			what, n, len(body), codes, took.Round(time.Millisecond), (after.TotalAlloc-before.TotalAlloc)>>20, (after.TotalAlloc-before.TotalAlloc)>>20/uint64(n),
			float64(after.TotalAlloc-before.TotalAlloc)/float64(n)/float64(len(body)), (max(peak.Load(), before.HeapAlloc)-before.HeapAlloc)>>20)
		atkLines(&out)
	}
	nest := func(key string, levels int) string {
		return strings.Repeat(`{"`+key+`":`, levels) + "null" + strings.Repeat("}", levels)
	}
	flat := `{"c":null}` + strings.Repeat(" ", 59900)
	send("a body of spaces, one level", flat, 1)
	send("9,990 levels", nest("c", 9990), 1)
	send("9,990 levels", nest("c", 9990), 4)
	// The last level of another type: the reader's error is built at the bottom.
	send("9,990 levels, the last a number", strings.Replace(nest("c", 9990), "null", "7", 1), 1)
}

// Item 3: a body that does not come. The Handler reads the body
// whole before the request's limit begins, so the limit does not end
// the wait for it: only the server's own ReadTimeout does, which this
// server, as doc/main.md's, has not set.
func TestAttackSlowBody(t *testing.T) {
	var out bytes.Buffer
	var mu sync.Mutex
	log := slog.New(slog.NewJSONHandler(&lockedWriter{&mu, &out}, nil))
	_, handler, _ := atkPool(t)
	h := handler([]Operation[atkEnv]{Tx("store", true, atkStore)}, atkEnv{}, log)
	h.Limit = 200 * time.Millisecond
	srv := httptest.NewServer(h)
	defer srv.Close()
	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	io.WriteString(conn, "POST /store HTTP/1.1\r\nHost: shop.example\r\nContent-Type: application/json\r\nContent-Length: 500\r\n\r\n{\"id\":")
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	start := time.Now()
	n, err := conn.Read(make([]byte, 1))
	mu.Lock()
	lines := atkLines(&out)
	mu.Unlock()
	t.Logf("a body 6 bytes of 500 and then nothing, the request's limit 200 ms -> %d bytes answered in %v (%v); the log so far: [%s]", n, time.Since(start).Round(100*time.Millisecond), err != nil, atkMsgs(lines))
}
