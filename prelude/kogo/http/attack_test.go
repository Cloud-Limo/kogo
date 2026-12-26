package http

// DEV-2225's attacks on the handle: a customer's text in a request, a
// hostile service, and a secret in the open. Each test passes as the
// code stands and logs what it saw; one that shows a fault says FAULT
// in its log, and asserts the fault so that a mend fails it.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	stdlog "log"
	"log/slog"
	"math/rand"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

const (
	secretHeader = "HEADER-CREDENTIAL"
	secretQuery  = "QUERY-CREDENTIAL"
)

// raw is a server of bytes: each connection is handed to serve with
// the request it sent, read to the end of its headers and body.
func raw(t *testing.T, s Service, serve func(c net.Conn, request string)) (Http, *bytes.Buffer, string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				r := bufio.NewReader(c)
				var req strings.Builder
				length := 0
				for {
					line, err := r.ReadString('\n')
					req.WriteString(line)
					if err != nil {
						return
					}
					if v, ok := strings.CutPrefix(strings.ToLower(line), "content-length:"); ok {
						fmt.Sscan(strings.TrimSpace(v), &length)
					}
					if line == "\r\n" {
						break
					}
				}
				body := make([]byte, length)
				io.ReadFull(r, body)
				req.Write(body)
				serve(c, req.String())
			}()
		}
	}()
	log := &bytes.Buffer{}
	s.Address, s.Log = "http://"+l.Addr().String(), slog.New(slog.NewTextHandler(log, nil))
	if s.MaxAnswer == 0 {
		s.MaxAnswer = 1 << 10
	}
	if s.Encoding == 0 {
		s.Encoding = Form
	}
	if s.Timeout == 0 {
		s.Timeout = 2 * time.Second
	}
	if s.Headers == nil {
		s.Headers = map[string]string{"Authorization": "Bearer " + secretHeader}
		s.Query = map[string]string{"key": secretQuery}
	}
	h, err := New(s)
	if err != nil {
		t.Fatal(err)
	}
	return h, log, l.Addr().String()
}

func ok(c net.Conn, _ string) {
	io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\n{}")
}

var hostile = []string{
	"/", "?", "#", "%2e%2e", "%2f", "..", ".", "", "../..", "..%2f..", "a/../../b", "a?b=c&key=x", "a#b",
	"a\nb", "a\r\nHost: evil.example\r\n\r\n", "a\x00b", "a b", "a HTTP/1.1\r\nX: y", "//evil.example/", "@evil.example",
	":80", "\\..\\", ";x=y", "%", "%zz", "é", "\xff\xfe", "\u2028", "a\tb", "http://evil.example/", "..;/x", "%00", "+",
}

// Item 1: an id in a path. Whatever the id, the request line is the
// written path with the id as one escaped piece, the query is the
// handle's alone, the host is the handle's and no header is added.
func TestAttackIdInPath(t *testing.T) {
	seen := make(chan string, 1)
	h, _, addr := raw(t, Service{}, func(c net.Conn, req string) { seen <- req; ok(c, req) })
	ids := append([]string{}, hostile...)
	r := rand.New(rand.NewSource(1))
	const alphabet = "/?#%.\r\n\x00 :@\\;&=+é\xff\u2028a2eEfF\"'<>{}|^`[]~!$*(),"
	for range 3000 {
		b := make([]byte, 1+r.Intn(12))
		for i := range b {
			b[i] = alphabet[r.Intn(len(alphabet))]
		}
		ids = append(ids, string(b))
	}
	sent := 0
	for _, id := range ids {
		for _, after := range []string{"", "/confirm"} {
			var e Lookup
			if after == "" {
				e = Lookup_String_String_String("GET", "/v1/things/", id)
			} else {
				e = Lookup_String_String_String_String("GET", "/v1/things/", id, after)
			}
			got := Http_Ask(h, e, kogo.List[Field]{Field_String_String("q", id)})
			if id == "" || id == "." || id == ".." {
				if _, notSent := got.(kogo.Either_Left[HttpFailure]).Value.(HttpFailure_NotSent); !notSent {
					t.Errorf("id %q: %s", id, rt.ToString(got))
				}
				continue
			}
			req := <-seen
			sent++
			lines := strings.Split(req, "\r\n")
			wantLine := "GET /v1/things/" + url.PathEscape(id) + after + "?key=" + secretQuery + "&q=" + url.QueryEscape(id) + " HTTP/1.1"
			if lines[0] != wantLine {
				t.Errorf("id %q:\n sent %q\n want %q", id, lines[0], wantLine)
			}
			// The path the service reads has as many pieces as were written.
			path, _, _ := strings.Cut(strings.Fields(lines[0])[1], "?")
			if n := strings.Count(path, "/"); n != 3+strings.Count(after, "/") {
				t.Errorf("id %q: the path %q has %d pieces", id, path, n)
			}
			if lines[1] != "Host: "+addr {
				t.Errorf("id %q: %q", id, lines[1])
			}
			var names []string
			for _, l := range lines[1:] {
				if l == "" {
					break
				}
				name, _, _ := strings.Cut(l, ":")
				names = append(names, name)
			}
			if strings.Join(names, ",") != "Host,Authorization" {
				t.Errorf("id %q: headers %q", id, names)
			}
		}
	}
	t.Logf("held: %d ids sent, each one escaped piece of the written path, the host and the headers the handle's", sent)
}

// Item 1: a field's name and value, in a form, a query and JSON, are
// read back by a reader of each as what was written and nothing more.
func TestAttackFields(t *testing.T) {
	for _, encoding := range []Encoding{Form, JSON} {
		seen := make(chan string, 1)
		h, _, _ := raw(t, Service{Encoding: encoding}, func(c net.Conn, req string) { seen <- req; ok(c, req) })
		for _, text := range hostile {
			fields := kogo.List[Field]{Field_String_String("name", text), Field_String_String(text+"x", "v"),
				Group("metadata", kogo.List[Field]{Field_String_String(text+"y", text)}), Field_String_ListString("list", kogo.List[string]{text, "b"})}
			for _, method := range []string{"GET", "POST"} {
				if method == "GET" {
					Http_Ask(h, Lookup_String_String("GET", "/thing"), fields)
				} else {
					Http_Perform(h, Action_String_String("POST", "/thing"), fields)
				}
				req := <-seen
				head, body, _ := strings.Cut(req, "\r\n\r\n")
				if n := strings.Count(head, "\r\n"); method == "POST" && n != 4 || method == "GET" && n != 2 {
					t.Errorf("%q: %d header lines: %q", text, n, head)
				}
				if method == "GET" || encoding == Form {
					if method == "GET" {
						_, body, _ = strings.Cut(strings.Fields(head)[1], "?")
					}
					got, err := url.ParseQuery(body)
					want := url.Values{"name": {text}, text + "x": {"v"}, "metadata[" + text + "y]": {text}, "list[]": {text, "b"}}
					if method == "GET" {
						want["key"] = []string{secretQuery}
					}
					if err != nil || fmt.Sprint(got) != fmt.Sprint(want) {
						t.Errorf("%s %q: read back %q (%v), want %q", method, text, got, err, want)
					}
					continue
				}
				var got map[string]any
				if err := json.Unmarshal([]byte(body), &got); err != nil {
					t.Errorf("%q: %v: %s", text, err, body)
					continue
				}
				clean := strings.Map(func(r rune) rune { return r }, text) // each byte that is no UTF-8 is U+FFFD
				want := map[string]any{"name": clean, clean + "x": "v", "metadata": map[string]any{clean + "y": clean}, "list": []any{clean, "b"}}
				if fmt.Sprint(got) != fmt.Sprint(want) {
					t.Errorf("%q: read back %v, want %v", text, got, want)
				}
			}
		}
	}
}

// Item 1: a header's value with a CR, an LF or a NUL in it is not
// sent, and neither it nor the handle's own headers are in why.
func TestAttackHeaderValue(t *testing.T) {
	seen := make(chan string, 10)
	h, log, _ := raw(t, Service{}, func(c net.Conn, req string) { seen <- req; ok(c, req) })
	for _, value := range []string{"k1\r\nX-Injected: 1", "k1\nX-Injected: 1", "k1\rX-Injected: 1", "k1\x00", "k1\r\n\r\nGET /other HTTP/1.1\r\nHost: evil.example\r\n\r\n"} {
		got := rt.ToString(Http_Perform(Http_WithHeader(h, "Idempotency-Key", value), post, nil))
		want(t, fmt.Sprintf("%q", value), got, `Either.Left(NotSent(why=net/http: invalid header field value for "Idempotency-Key"))`)
	}
	// What Go lets through as a value: a tab, bytes past ASCII, spaces at either end (trimmed).
	for _, value := range []string{"a\tb", "é\xff", "  a  ", "a: b", strings.Repeat("a", 1<<20)} {
		rt.ToString(Http_Perform(Http_WithHeader(h, "Idempotency-Key", value), post, nil))
		req := <-seen
		head, _, _ := strings.Cut(req, "\r\n\r\n")
		if n := strings.Count(head, "\r\n"); n != 5 {
			t.Errorf("%.20q: %d header lines", value, n)
		}
	}
	select {
	case req := <-seen:
		t.Errorf("a request left: %q", req)
	default:
	}
	if strings.Contains(log.String(), secretHeader) || strings.Contains(log.String(), secretQuery) || strings.Contains(log.String(), "X-Injected") {
		t.Errorf("the log: %s", log)
	}
	// A header Go writes itself cannot be set by the name.
	for _, name := range []string{"Host", "Content-Length", "Transfer-Encoding"} {
		Http_Perform(Http_WithHeader(h, name, "evil.example"), post, kogo.List[Field]{Field_String_String("a", "b")})
		if req := <-seen; strings.Contains(req, "evil.example") {
			t.Errorf("%s: %q", name, req)
		}
	}
}

// heap is the bytes in use after a collection.
func heap() uint64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// peak samples the heap while f runs and gives its greatest growth.
func peak(f func()) (grew uint64, took time.Duration) {
	before := heap()
	done := make(chan struct{})
	top := make(chan uint64)
	go func() {
		var most uint64
		for {
			select {
			case <-done:
				top <- most
				return
			case <-time.After(5 * time.Millisecond):
				var m runtime.MemStats
				runtime.ReadMemStats(&m)
				most = max(most, m.HeapAlloc)
			}
		}
	}()
	start := time.Now()
	f()
	took = time.Since(start)
	close(done)
	if most := <-top; most > before {
		grew = most - before
	}
	return grew, took
}

// Item 3: a hostile service. Each answer is held to the handle's
// limit of bytes and of time; the table says what each came to.
func TestAttackHostileService(t *testing.T) {
	flood := func(prefix, unit string) func(net.Conn, string) {
		return func(c net.Conn, _ string) {
			io.WriteString(c, prefix)
			chunk := strings.Repeat(unit, 1+(64<<10)/len(unit))
			for {
				if _, err := io.WriteString(c, chunk); err != nil {
					return
				}
			}
		}
	}
	drip := func(prefix string) func(net.Conn, string) {
		return func(c net.Conn, _ string) {
			io.WriteString(c, prefix)
			for {
				if _, err := io.WriteString(c, "a"); err != nil {
					return
				}
				time.Sleep(200 * time.Millisecond)
			}
		}
	}
	deep := strings.Repeat(`{"a":`, 200000) + "1" + strings.Repeat("}", 200000)
	arrays := `{"a":` + strings.Repeat("[", 500000) + strings.Repeat("]", 500000) + "}"
	for _, c := range []struct {
		what    string
		max     int64
		serve   func(net.Conn, string)
		want    string // a prefix of the result
		heapMax uint64
	}{
		{"a body with no end, past the limit", 1 << 10, flood("HTTP/1.1 200 OK\r\n\r\n", "a"), "Either.Left(Unknown(why=the answer is longer than 1024 bytes))", 1 << 20},
		{"a chunked body with no end", 1 << 10, flood("HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n", "1\r\na\r\n"), "Either.Left(Unknown(why=the answer is longer than 1024 bytes))", 1 << 20},
		{"a Content-Length of 1 TiB", 1 << 10, flood("HTTP/1.1 200 OK\r\nContent-Length: 1099511627776\r\n\r\n", "a"), "Either.Left(Unknown(why=the answer is longer than 1024 bytes))", 1 << 20},
		{"one header with no end", 1 << 10, flood("HTTP/1.1 200 OK\r\nX-A: ", "a"), "Either.Left(Unknown(why=net/http: HTTP/1.x transport connection broken: net/http: server response headers exceeded 1024 bytes", 4 << 20},
		{"headers with no end", 1 << 10, flood("HTTP/1.1 200 OK\r\n", "X-A: a\r\n"), "Either.Left(Unknown(why=net/http: HTTP/1.x transport connection broken: net/http: server response headers exceeded 1024 bytes", 4 << 20},
		{"a status line with no end", 1 << 10, flood("HTTP/1.1 200 ", "a"), "Either.Left(Unknown(why=", 4 << 20},
		{"a flood of 100 Continue", 1 << 10, flood("", "HTTP/1.1 100 Continue\r\n\r\n"), "Either.Left(Unknown(why=", 4 << 20},
		{"a flood of 103 with headers", 1 << 10, flood("", "HTTP/1.1 103 Early Hints\r\nLink: </a>; rel=preload\r\n\r\n"), "Either.Left(Unknown(why=", 4 << 20},
		{"a body of one byte each 200 ms", 1 << 10, drip("HTTP/1.1 200 OK\r\n\r\n"), "Either.Left(Unknown(why=the answer broke off: context deadline exceeded))", 1 << 20},
		{"headers of one byte each 200 ms", 1 << 10, drip("HTTP/1.1 200 OK\r\nX-A: "), "Either.Left(Unknown(why=context deadline exceeded))", 1 << 20},
		{"no answer at all", 1 << 10, func(c net.Conn, _ string) { time.Sleep(5 * time.Second) }, "Either.Left(Unknown(why=context deadline exceeded))", 1 << 20},
		{"a 302 to another host", 1 << 10, func(c net.Conn, _ string) {
			io.WriteString(c, "HTTP/1.1 302 Found\r\nLocation: http://127.0.0.1:1/elsewhere\r\nContent-Length: 0\r\n\r\n")
		}, "Either.Left(Unknown(why=the service answered 302))", 1 << 20},
		{"a status and no body", 1 << 10, func(c net.Conn, _ string) { io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n") }, "Either.Right({})", 1 << 20},
		{"a 204", 1 << 10, func(c net.Conn, _ string) { io.WriteString(c, "HTTP/1.1 204 No Content\r\n\r\n") }, "Either.Right({})", 1 << 20},
		{"a status line alone, cut", 1 << 10, func(c net.Conn, _ string) { io.WriteString(c, "HTTP/1.1 200") }, "Either.Left(Unknown(why=", 1 << 20},
		{"a status of 99999", 1 << 10, func(c net.Conn, _ string) { io.WriteString(c, "HTTP/1.1 99999 X\r\n\r\n") }, "Either.Left(Unknown(why=", 1 << 20},
		{"a status of 000", 1 << 10, func(c net.Conn, _ string) { io.WriteString(c, "HTTP/1.1 000 X\r\nContent-Length: 2\r\n\r\n{}") }, "Either.Left(Unknown(why=", 1 << 20},
		{"a body shorter than its length", 1 << 10, func(c net.Conn, _ string) { io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 10\r\n\r\n{}") }, "Either.Left(Unknown(why=the answer broke off: unexpected EOF))", 1 << 20},
		{"objects nested 200,000 deep", 4 << 20, func(c net.Conn, _ string) {
			fmt.Fprintf(c, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n%s", len(deep), deep)
		}, "Either.Left(Unreadable(why=the answer is not a JSON object))", 64 << 20},
		{"arrays nested 500,000 deep", 4 << 20, func(c net.Conn, _ string) {
			fmt.Fprintf(c, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n%s", len(arrays), arrays)
		}, "Either.Left(Unreadable(why=the answer is not a JSON object))", 64 << 20},
		{"a gzip body nobody asked for", 1 << 10, func(c net.Conn, _ string) {
			io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Encoding: gzip\r\nContent-Length: 4\r\n\r\n\x1f\x8b\x08\x00")
		}, "Either.Left(Unreadable(why=the answer is not a JSON object))", 1 << 20},
	} {
		h, log, _ := raw(t, Service{MaxAnswer: c.max, Timeout: time.Second}, c.serve)
		var got string
		grew, took := peak(func() { got = rt.ToString(Http_Ask(h, look, nil)) })
		verdict := "held"
		if !strings.HasPrefix(got, c.want) || took > 4*time.Second || grew > c.heapMax+8<<20 { // 8 MiB of room for what else the test holds
			verdict = "FAULT"
			t.Errorf("%s", c.what)
		}
		if strings.Contains(log.String(), secretHeader) || strings.Contains(log.String(), secretQuery) || strings.Contains(got, secretHeader) || strings.Contains(got, secretQuery) {
			verdict = "FAULT: a secret is out"
			t.Errorf("%s: %s", c.what, log)
		}
		t.Logf("%s: %s: %.130s; %v, heap +%d KiB, log %d bytes", verdict, c.what, got, took.Round(time.Millisecond), grew>>10, log.Len())
	}
}

// Item 4: what a service says back can put the handle's query in the
// log and in the failure a program is given. A service that answers
// with the bytes it was sent (an echo, or a port that speaks no HTTP
// and repeats its input) has its first line, the request's own, quoted
// in Go's error, and why is that error.
func TestAttackSecretEchoed(t *testing.T) {
	for _, c := range []struct {
		what  string
		serve func(net.Conn, string)
	}{
		{"the request, echoed", func(c net.Conn, req string) { io.WriteString(c, req) }},
		{"a status line, then the request echoed", func(c net.Conn, req string) { io.WriteString(c, "HTTP/1.1 200 OK\r\n"+req) }},
		{"a status line, then the request's headers, a space before each", func(c net.Conn, req string) {
			io.WriteString(c, "HTTP/1.1 200 OK\r\n "+strings.Join(strings.Split(req, "\r\n")[1:], "\r\n "))
		}},
	} {
		h, log, _ := raw(t, Service{}, c.serve)
		got := rt.ToString(Http_Ask(h, look, nil))
		out := func(s string) string {
			var found []string
			for _, secret := range []string{secretQuery, secretHeader} {
				if strings.Contains(s, secret) {
					found = append(found, secret)
				}
			}
			return strings.Join(found, " and ")
		}
		t.Logf("%s:\n  the failure: %s\n  the log: %s  in the failure: [%s]; in the log: [%s]", c.what, got, log, out(got), out(log.String()))
	}
}

// Item 4 and 3: why is logged whole, and given to the program whole.
// A first line of the handle's limit, 1 MiB as cusoon2 states it, is
// quoted in Go's error: a log line and a failure of megabytes.
func TestAttackWhyHasNoLimit(t *testing.T) {
	h, log, _ := raw(t, Service{MaxAnswer: 1 << 20}, func(c net.Conn, _ string) {
		io.WriteString(c, strings.Repeat("\x01", 1<<20-100)+"\r\n\r\n")
	})
	got := rt.ToString(Http_Ask(h, look, nil))
	t.Logf("the failure is %d bytes and its log line %d: %.90s", len(got), log.Len(), got)
	if len(got) < 1<<20 {
		t.Errorf("mended? the failure is %d bytes", len(got))
	}
}

// Item 4: each failure a handle with credentials can come to, and
// what of them is in its text and its log line.
func TestAttackSecretInFailures(t *testing.T) {
	closed, _ := net.Listen("tcp", "127.0.0.1:0")
	closedAt := closed.Addr().String()
	closed.Close()
	h, log, _ := raw(t, Service{Timeout: 300 * time.Millisecond}, func(c net.Conn, _ string) { time.Sleep(time.Second) })
	say := func(what string, h Http, log *bytes.Buffer) {
		t.Helper()
		got := rt.ToString(Http_Perform(h, post, kogo.List[Field]{Field_String_String("card", "tok_CUSTOMERS")}))
		for _, secret := range []string{secretQuery, secretHeader, "tok_CUSTOMERS", "NEWLINESECRET"} {
			if strings.Contains(got, secret) || strings.Contains(log.String(), secret) {
				t.Errorf("FAULT: %s: %s is out: %s %s", what, secret, got, log)
			}
		}
		t.Logf("%s: %s | %s", what, got, strings.TrimSpace(log.String()))
		log.Reset()
	}
	say("no answer in time", h, log)
	at := func(address string) Http {
		at, err := h.At(address)
		if err != nil {
			t.Fatal(err)
		}
		at.log = h.log
		return at
	}
	say("nothing listens", at("http://"+closedAt), log)
	say("TLS asked of a plain server", at("https://"+h.base.Host), log)
	// A credential read from a file with its line end.
	bad, err := New(Service{Address: "http://" + closedAt, Encoding: Form, MaxAnswer: 1, Timeout: time.Second, Log: h.log,
		Headers: map[string]string{"Authorization": "Bearer NEWLINESECRET\n"}, Query: map[string]string{"key": "NEWLINESECRET\n"}})
	if err != nil {
		t.Fatal(err)
	}
	say("a credential that ends in a line end", bad, log)
	// Where main's own address holds a login, New's refusal of it quotes it.
	_, err = New(Service{Address: "https://user:NEWLINESECRET@example.com/path", Encoding: Form, MaxAnswer: 1, Timeout: time.Second})
	t.Logf("an address with a login and a path: %v", err)
	_, err = New(Service{Address: "https://user:NEWLINESECRET@example.com", Encoding: Form, MaxAnswer: 1, Timeout: time.Second})
	t.Logf("an address with a login: %v", err)
	// rt.ToString of a handle panics, with no field of it.
	func() {
		defer func() { t.Logf("rt.ToString of a handle: panic %v", recover()) }()
		rt.ToString(h)
	}()
	func() {
		defer func() { t.Logf("withHeader of a header it has: panic %v", recover()) }()
		Http_WithHeader(h, "authorization", "x")
	}()
}

// Item 3: each read of an answer parses the answer again. The most a
// hostile answer of the handle's limit, 1 MiB, costs one read.
func TestAttackCostOfARead(t *testing.T) {
	var b strings.Builder
	b.WriteString("{")
	for i := 0; b.Len() < 1<<20-40; i++ {
		fmt.Fprintf(&b, `"%d":0,`, i)
	}
	b.WriteString(`"id":"x"}`)
	j := Json_Parse(b.String())
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	for range 10 {
		Json_StringOrNull(*j, "id")
	}
	took := time.Since(start) / 10
	runtime.ReadMemStats(&after)
	t.Logf("an object of 1 MiB and %d keys: a read takes %v and allocates %d KiB", strings.Count(b.String(), ":"), took.Round(time.Millisecond), (after.TotalAlloc-before.TotalAlloc)/10>>10)
}

// Item 4: the text of each type a program can put in a template.
func TestAttackTextOfEachType(t *testing.T) {
	h, _, _ := raw(t, Service{}, ok)
	body := Json{Text: `{"error":{"message":"No such token: tok_CUSTOMERS","payment_intent":{"client_secret":"pi_1_secret_2"}}}`}
	for what, v := range map[string]any{
		"an Http": h, "a Lookup": Lookup_String_String_String("GET", "/v1/intents/", "pi_1"), "a Field": Field_String_String("source", "tok_CUSTOMERS"),
		"a Refused": HttpFailure_Refused{Status: 402, Body: &body}, "a Json": body, "an Unknown": HttpFailure_Unknown{Why: "context deadline exceeded"},
	} {
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Logf("%s: panic: %v", what, p)
				}
			}()
			t.Logf("%s: %s", what, rt.ToString(v))
		}()
	}
}

// Item 3, more: what a chunked answer can stretch.
func TestAttackChunks(t *testing.T) {
	endless := func(prefix, unit string) func(net.Conn, string) {
		return func(c net.Conn, _ string) {
			io.WriteString(c, prefix)
			chunk := strings.Repeat(unit, 1+(64<<10)/len(unit))
			for {
				if _, err := io.WriteString(c, chunk); err != nil {
					return
				}
			}
		}
	}
	chunked := "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n"
	for _, c := range []struct {
		what  string
		serve func(net.Conn, string)
	}{
		{"trailers with no end", endless(chunked+"2\r\n{}\r\n0\r\n", "X-T: a\r\n")},
		{"one trailer with no end", endless(chunked+"2\r\n{}\r\n0\r\nX-T: ", "a")},
		{"a chunk's size with no end", endless(chunked, "0")},
		{"a chunk's extension with no end", endless(chunked+"1;", "a=b;")},
		{"chunks of one byte, each with a long extension", endless(chunked, "1;"+strings.Repeat("a", 900)+"\r\n{\r\n")},
		{"many small headers, under the limit, then {}", func(c net.Conn, _ string) {
			io.WriteString(c, "HTTP/1.1 200 OK\r\n"+strings.Repeat("A:\r\n", 200)+"Content-Length: 2\r\n\r\n{}")
		}},
	} {
		h, log, _ := raw(t, Service{MaxAnswer: 1 << 10, Timeout: time.Second}, c.serve)
		var got string
		grew, took := peak(func() { got = rt.ToString(Http_Ask(h, look, nil)) })
		if took > 4*time.Second || grew > 16<<20 || log.Len() > 1<<10 {
			t.Errorf("FAULT: %s", c.what)
		}
		t.Logf("%s: %.150s; %v, heap +%d KiB, log %d bytes", c.what, got, took.Round(time.Millisecond), grew>>10, log.Len())
	}
}

// Item 4, more: a server whose certificate cannot be checked is sent
// nothing: no path, no query and no header.
func TestAttackUncheckedCertificate(t *testing.T) {
	seen := make(chan string, 1)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.URL.String() + " " + r.Header.Get("Authorization")
	}))
	defer server.Close()
	server.Config.ErrorLog = stdlog.New(io.Discard, "", 0)
	log := &bytes.Buffer{}
	h, err := New(Service{Address: server.URL, Encoding: Form, MaxAnswer: 1 << 10, Timeout: time.Second, Log: slog.New(slog.NewTextHandler(log, nil)),
		Headers: map[string]string{"Authorization": "Bearer " + secretHeader}, Query: map[string]string{"key": secretQuery}})
	if err != nil {
		t.Fatal(err)
	}
	got := rt.ToString(Http_Perform(h, post, nil))
	select {
	case s := <-seen:
		t.Errorf("FAULT: the server was sent %s", s)
	default:
	}
	if !strings.HasPrefix(got, "Either.Left(NotSent(why=tls: failed to verify certificate") || strings.Contains(log.String(), secretQuery) {
		t.Errorf("%s %s", got, log)
	}
	t.Logf("held: %s; the server was sent nothing", got)
}

// Item 4, more: a login in the handle's address. New takes it, Go
// sends it as Basic auth where the handle has no Authorization of its
// own, and Local, which the test runner prints, gives it whole.
func TestAttackLoginInAddress(t *testing.T) {
	seen := make(chan string, 1)
	h, _, addr := raw(t, Service{Headers: map[string]string{"X": "y"}}, func(c net.Conn, req string) { seen <- req; ok(c, req) })
	at, err := h.At("http://user:ADDRESS-PASSWORD@" + addr)
	if err != nil {
		t.Fatal(err)
	}
	Http_Ask(at, look, nil)
	req := <-seen
	address, _ := at.Local()
	t.Logf("sent: %q; Local gives %s", strings.Split(req, "\r\n")[1:4], address)
	if !strings.Contains(req, "Authorization: Basic") || !strings.Contains(address, "ADDRESS-PASSWORD") {
		t.Errorf("mended? %q %s", req, address)
	}
}

// Item 3, the fault: a 101 with an Upgrade header, after which Go
// hands the connection over as the body and no longer ends its reads
// when the call's time is up. The call is out for as long as the
// service holds the connection: 3 s here, against a limit of 500 ms,
// and with no end if the service never closes.
func TestAttackSwitchingProtocols(t *testing.T) {
	const upgrade = "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: x\r\n\r\n"
	for _, c := range []struct {
		what  string
		held  bool
		serve func(net.Conn, string)
	}{
		{"a 101 with Upgrade, then silence for 3 s", true, func(c net.Conn, _ string) {
			io.WriteString(c, upgrade)
			time.Sleep(3 * time.Second)
		}},
		{"a 101 with Upgrade, then a byte each 200 ms for 3 s", true, func(c net.Conn, _ string) {
			io.WriteString(c, upgrade)
			for range 15 {
				io.WriteString(c, "a")
				time.Sleep(200 * time.Millisecond)
			}
		}},
		{"a 101 with no Upgrade, then silence for 3 s", false, func(c net.Conn, _ string) {
			io.WriteString(c, "HTTP/1.1 101 Switching Protocols\r\n\r\n")
			time.Sleep(3 * time.Second)
		}},
		{"a 200 with Upgrade, then silence for 3 s", false, func(c net.Conn, _ string) {
			io.WriteString(c, "HTTP/1.1 200 OK\r\nConnection: Upgrade\r\nUpgrade: x\r\n\r\n")
			time.Sleep(3 * time.Second)
		}},
	} {
		for _, method := range []string{"ask", "perform"} {
			h, log, _ := raw(t, Service{MaxAnswer: 1 << 10, Timeout: 500 * time.Millisecond}, c.serve)
			start := time.Now()
			var got string
			if method == "ask" {
				got = rt.ToString(Http_Ask(h, look, nil))
			} else {
				got = rt.ToString(Http_Perform(h, post, nil))
			}
			took := time.Since(start)
			verdict := "held to its limit"
			if took > 2*time.Second {
				verdict = "FAULT, out past its limit of 500 ms"
			}
			if c.held && took <= 2*time.Second {
				t.Errorf("mended? %s: %v", c.what, took)
			}
			if !c.held && took > 2*time.Second {
				t.Errorf("FAULT: %s: %v", c.what, took)
			}
			t.Logf("%s: %s, %s: %s after %v; logged: %s", verdict, method, c.what, got, took.Round(10*time.Millisecond), strings.TrimSpace(log.String()))
		}
	}
}

// Item 3, more: a service that takes the connection and reads
// nothing, sent a body of 16 MiB. The handle's time ends the write.
func TestAttackServiceThatDoesNotRead(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			defer c.Close() // held, and never read
		}
	}()
	log := &bytes.Buffer{}
	h, err := New(Service{Address: "http://" + l.Addr().String(), Encoding: Form, MaxAnswer: 1 << 10, Timeout: time.Second, Log: slog.New(slog.NewTextHandler(log, nil))})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	got := rt.ToString(Http_Perform(h, post, kogo.List[Field]{Field_String_String("notes", strings.Repeat("a", 16<<20))}))
	took := time.Since(start)
	if got != "Either.Left(Unknown(why=context deadline exceeded))" || took > 4*time.Second || log.Len() > 1<<10 {
		t.Errorf("FAULT: %s after %v, a log of %d bytes", got, took, log.Len())
	}
	t.Logf("held: %s after %v, a log line of %d bytes", got, took.Round(10*time.Millisecond), log.Len())
}

// Item 4, more: a line that is not Kogo's. After a whole answer the
// connection is kept; what the service then says on it unasked, Go's
// transport writes to Go's standard logger, quoted: up to 4 KiB of
// the service's bytes, in a line no promise of prelude/http.kg names.
func TestAttackUnaskedBytes(t *testing.T) {
	std := &locked{}
	stdlog.SetOutput(std)
	defer stdlog.SetOutput(os.Stderr)
	h, log, _ := raw(t, Service{}, func(c net.Conn, req string) {
		io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\n{}")
		time.Sleep(100 * time.Millisecond) // the answer is read and the connection idle
		io.WriteString(c, req+strings.Repeat("x", 8<<10))
		time.Sleep(200 * time.Millisecond)
	})
	got := rt.ToString(Http_Ask(h, look, nil))
	out := ""
	for range 100 { // Go writes the line from a goroutine of its own
		if out = std.String(); out != "" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Logf("the call: %s; Kogo's log: %d bytes; Go's standard logger: %d bytes: %.200s", got, log.Len(), len(out), out)
	if !strings.Contains(out, secretQuery) || !strings.Contains(out, secretHeader) {
		t.Errorf("mended? Go's standard log holds neither credential: %q", out)
	} else {
		t.Logf("FAULT: both credentials of the handle are in Go's standard log, after a call that succeeded")
	}
}

// locked is a buffer two goroutines may use.
type locked struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *locked) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(p) }
func (l *locked) String() string              { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }
