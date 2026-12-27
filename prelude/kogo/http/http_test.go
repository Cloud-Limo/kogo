package http

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	stdlog "log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// The environment names a proxy for the whole run: a local server
// that counts what it is sent and answers {}. Go's own client would
// send it every call to a host that is not this machine.
var proxied atomic.Int32

func TestMain(m *testing.M) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied.Add(1)
		io.WriteString(w, "{}")
	}))
	os.Setenv("HTTP_PROXY", proxy.URL)
	os.Setenv("http_proxy", proxy.URL)
	os.Exit(m.Run())
}

// serve starts a local server and gives a handle for it, with what
// the handle logs.
func serve(t *testing.T, s Service, handler http.HandlerFunc) (Http, *bytes.Buffer) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	log := &bytes.Buffer{}
	s.Address, s.Log = server.URL, slog.New(slog.NewTextHandler(log, nil))
	if s.MaxAnswer == 0 {
		s.MaxAnswer = 1 << 10
	}
	if s.Encoding == 0 {
		s.Encoding = Form
	}
	if s.Timeout == 0 {
		s.Timeout = 5 * time.Second
	}
	h, err := New(s)
	if err != nil {
		t.Fatal(err)
	}
	return h, log
}

func answer(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		io.WriteString(w, body)
	}
}

var (
	get  = Action_String_String("GET", "/thing")
	post = Action_String_String("POST", "/thing")
	look = Lookup_String_String("GET", "/thing")
)

// both sends a lookup and an action and writes each result as Kogo
// would.
func both(h Http) (asked, performed string) {
	return rt.ToString(Http_Ask(h, look, nil)), rt.ToString(Http_Perform(h, post, nil))
}

func want(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got %s\nwant %s", what, got, want)
	}
}

func panics(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		if got, _ := recover().(string); got != want {
			t.Errorf("panic %q, want %q", got, want)
		}
	}()
	f()
}

// A server that reads the second request it is sent, on the kept
// connection of the first, and drops the connection with no answer.
func TestSecondSend(t *testing.T) {
	for _, c := range []struct {
		what  string
		send  func(Http) any
		seen  int32
		left  string
		again bool
	}{
		{"perform of a GET", func(h Http) any { return Http_Perform(h, get, nil) }, 2, "Either.Left(Unknown(why=EOF))", false},
		{"perform under a key", func(h Http) any {
			return Http_Perform(Http_WithHeader(h, "Idempotency-Key", "k1"), post, nil)
		}, 2, "Either.Left(Unknown(why=EOF))", false},
		{"perform of an empty DELETE under an empty key", func(h Http) any {
			return Http_Perform(Http_WithHeader(h, "Idempotency-Key", ""), Action_String_String_String("DELETE", "/v1/things/", "t1"), nil)
		}, 2, "Either.Left(Unknown(why=EOF))", false},
		{"ask", func(h Http) any { return Http_Ask(h, look, nil) }, 3, "Either.Right({})", true},
		{"ask by a POST", func(h Http) any { return Http_Ask(h, Lookup_String_String("POST", "/search"), nil) }, 3, "Either.Right({})", true},
	} {
		var seen atomic.Int32
		h, log := serve(t, Service{}, func(w http.ResponseWriter, r *http.Request) {
			io.Copy(io.Discard, r.Body)
			if r.Header["Idempotency-Key"] != nil && r.Header.Get("Idempotency-Key") == "" && r.URL.Path != "/v1/things/t1" { // that one sets it empty
				t.Errorf("%s: the empty Idempotency-Key was sent", c.what)
			}
			if seen.Add(1) == 2 {
				conn, _, _ := w.(http.Hijacker).Hijack()
				conn.Close()
				return
			}
			io.WriteString(w, "{}")
		})
		want(t, c.what+", first", rt.ToString(c.send(h)), "Either.Right({})")
		want(t, c.what, rt.ToString(c.send(h)), c.left)
		if seen.Load() != c.seen {
			t.Errorf("%s: the server was sent %d requests, want %d", c.what, seen.Load(), c.seen)
		}
		if got := strings.Contains(log.String(), "sent a second time"); got != c.again {
			t.Errorf("%s: logged a second send: %v, want %v\n%s", c.what, got, c.again, log)
		}
	}
}

func TestNoRedirectIsFollowed(t *testing.T) {
	var followed atomic.Int32
	h, log := serve(t, Service{}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			followed.Add(1)
			return
		}
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	})
	asked, performed := both(h)
	want(t, "ask", asked, "Either.Left(Unknown(why=the service answered 302))")
	want(t, "perform", performed, "Either.Left(Unknown(why=the service answered 302))") // a 303 says an action was done
	if followed.Load() != 0 {
		t.Errorf("%d redirects were followed", followed.Load())
	}
	if !strings.Contains(log.String(), `msg="kogo.http: failed" method=POST path=/thing status=302 why="the service answered 302" bytes=`) || strings.Contains(log.String(), "body=") {
		t.Errorf("the redirect is not logged as one:\n%s", log)
	}
}

func TestNoProxyFromTheEnvironment(t *testing.T) {
	h, err := New(Service{Address: "http://service.invalid", Encoding: Form, MaxAnswer: 10, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if _, sent := Http_Perform(h, post, nil).(kogo.Either_Left[HttpFailure]).Value.(HttpFailure_NotSent); !sent || proxied.Load() != 0 {
		t.Errorf("a call to a host that does not exist: NotSent %v, and the environment's proxy was sent %d", sent, proxied.Load())
	}
}

func TestAnswerPastTheLimit(t *testing.T) {
	long := `{"a":"` + strings.Repeat("x", 400) + `"}`
	h, _ := serve(t, Service{MaxAnswer: int64(len(long))}, answer(200, long))
	asked, performed := both(h)
	want(t, "ask at the limit", asked, "Either.Right("+long+")")
	want(t, "perform at the limit", performed, "Either.Right("+long+")")
	h, _ = serve(t, Service{MaxAnswer: int64(len(long)) - 1}, answer(200, long))
	asked, performed = both(h)
	want(t, "ask", asked, "Either.Left(Unknown(why=the answer is longer than 407 bytes))")
	want(t, "perform", performed, "Either.Left(Unknown(why=the answer is longer than 407 bytes))")
}

func TestLongIsExact(t *testing.T) {
	j := *Json_Parse(`{"big": 9007199254740993, "min": -9223372036854775808, "past": 9223372036854775808, "half": 1.5, "e": 1e3}`)
	if got := Json_LongOrNull(j, "big"); got == nil || *got != 9007199254740993 {
		t.Errorf("big: %s, want 9007199254740993", rt.ToString(got))
	}
	if got := Json_LongOrNull(j, "min"); got == nil || *got != -9223372036854775808 {
		t.Errorf("min: %s", rt.ToString(got))
	}
	for _, key := range []string{"past", "half", "e"} {
		if got := Json_LongOrNull(j, key); got != nil {
			t.Errorf("%s: %d, want null", key, *got)
		}
	}
	want(t, "a double", rt.ToString(Json_DoubleOrNull(j, "half"))+" "+rt.ToString(Json_DoubleOrNull(j, "big")), "1.5 9.007199254740992E15")
}

// Each reader gives null for an absent key, a null and another type,
// and reads its own.
func TestReaders(t *testing.T) {
	j := *Json_Parse(` {"s": "a\"b", "n": 7, "d": 0.5, "b": true, "o": {"k": "v"}, "l": [{"k": 1}, {}], "null": null, "mixed": [{}, 1], "big": 1e999} `)
	readers := map[string]func(key string) any{
		"s": func(k string) any { return Json_StringOrNull(j, k) }, "n": func(k string) any { return Json_LongOrNull(j, k) },
		"d": func(k string) any { return Json_DoubleOrNull(j, k) }, "b": func(k string) any { return Json_BooleanOrNull(j, k) },
		"o": func(k string) any { return Json_AtOrNull(j, k) }, "l": func(k string) any { return Json_ListOrNull(j, k) },
	}
	own := map[string]string{"s": `a"b`, "n": "7", "d": "0.5", "b": "true", "o": `{"k": "v"}`, "l": `[{"k": 1}, {}]`}
	for name, reader := range readers {
		for key := range own {
			wanted := "null"
			if key == name || name == "d" && key == "n" {
				wanted = map[bool]string{true: own[key], false: "7.0"}[key == name]
			}
			want(t, name+" of "+key, rt.ToString(reader(key)), wanted)
		}
		for _, key := range []string{"absent", "null", "mixed", "big"} {
			want(t, name+" of "+key, rt.ToString(reader(key)), "null")
		}
	}
	want(t, "raw", Json_Raw(*Json_AtOrNull(j, "o")), `{"k": "v"}`)
	for _, text := range []string{"", "null", "[]", `"a"`, "{", "{} {}"} {
		if got := Json_Parse(text); got != nil {
			t.Errorf("parse(%q) is %s, want null", text, rt.ToString(got))
		}
	}
}

// Each plain reader gives its OrNull reader's value, or Unreadable
// naming the key where that gives null, and logs another type as it
// does.
func TestPlainReaders(t *testing.T) {
	h, log := serve(t, Service{}, answer(200, `{"s": "a", "n": 7, "d": 0.5, "b": true, "o": {}, "l": [{}], "t": ["x"]}`))
	j := Http_Ask(h, look, nil).(kogo.Either_Right[Json]).Value
	readers := map[string]func(key string) any{
		"s": func(k string) any { return Json_String(j, k) }, "n": func(k string) any { return Json_Long(j, k) },
		"d": func(k string) any { return Json_Double(j, k) }, "b": func(k string) any { return Json_Boolean(j, k) },
		"o": func(k string) any { return Json_At(j, k) }, "l": func(k string) any { return Json_List(j, k) },
		"t": func(k string) any { return Json_Strings(j, k) },
	}
	own := map[string]string{"s": "a", "n": "7", "d": "0.5", "b": "true", "o": "{}", "l": "[{}]", "t": "[x]"}
	for key, reader := range readers {
		want(t, key, rt.ToString(reader(key)), "Either.Right("+own[key]+")")
		want(t, "absent "+key, rt.ToString(reader("no "+key)), "Either.Left(Unreadable(why=the answer has no readable no "+key+"))")
	}
	want(t, "another type", rt.ToString(Json_Long(j, "s")), "Either.Left(Unreadable(why=the answer has no readable s))")
	if !strings.HasSuffix(log.String(), " key=s wanted=Long found=string\n") {
		t.Errorf("a plain read of another type is not logged:\n%s", log)
	}
}

// strings reads an array of strings, and gives null where the key is
// absent, is not an array, or holds an element that is not a string.
func TestStrings(t *testing.T) {
	j := *Json_Parse(`{"types": ["street_address", "", "é"], "none": [], "s": "a", "mixed": ["a", 1], "null": ["a", null]}`)
	want(t, "types", rt.ToString(Json_StringsOrNull(j, "types")), "[street_address, , é]")
	want(t, "none", rt.ToString(Json_StringsOrNull(j, "none")), "[]")
	for _, key := range []string{"absent", "s", "mixed", "null"} {
		want(t, key, rt.ToString(Json_StringsOrNull(j, key)), "null")
	}
}

// An id that is empty, . or .. would name the path it sits in or the
// one above, and may come from a caller or a row: ask and perform give
// NotSent naming it, log it as a failed call, and send nothing.
func TestBadId(t *testing.T) {
	var sent atomic.Int32
	h, log := serve(t, Service{}, func(w http.ResponseWriter, r *http.Request) { sent.Add(1); io.WriteString(w, "{}") })
	for _, id := range []string{"", ".", ".."} {
		notSent := fmt.Sprintf("Either.Left(NotSent(why=an id in a path is not %q))", id)
		want(t, "ask", rt.ToString(Http_Ask(h, Lookup_String_String_String("GET", "/v1/things/", id), nil)), notSent)
		want(t, "ask, then a part", rt.ToString(Http_Ask(h, Lookup_String_String_String_String("GET", "/v1/things/", id, "/parts"), nil)), notSent)
		want(t, "perform", rt.ToString(Http_Perform(h, Action_String_String_String("DELETE", "/v1/things/", id), nil)), notSent)
		want(t, "perform, then a part", rt.ToString(Http_Perform(h, Action_String_String_String_String("POST", "/v1/things/", id, "/parts"), nil)), notSent)
	}
	if sent.Load() != 0 || strings.Count(log.String(), `msg="kogo.http: failed"`) != 12 || !strings.Contains(log.String(), `path=/v1/things/.. why="an id in a path is not \"..\""`) {
		t.Errorf("%d sent, logged:\n%s", sent.Load(), log)
	}
}

func TestPath(t *testing.T) {
	want(t, "an id", Action_String_String_String_String("POST", "/v1/things/", "a/b?c d", "/parts").Path, "/v1/things/a%2Fb%3Fc%20d/parts")
	want(t, "an id last", Lookup_String_String_String("GET", "/v1/things/", "id_1").Path, "/v1/things/id_1")
	panics(t, `the path before an id ends in /: "/v1/things"`, func() { Lookup_String_String_String("GET", "/v1/things", "id_1") })
	panics(t, `the path after an id begins with /: "parts"`, func() { Action_String_String_String_String("POST", "/v1/things/", "id_1", "parts") })
	panics(t, `the path after an id begins with /: ""`, func() { Action_String_String_String_String("POST", "/v1/things/", "id_1", "") })
	panics(t, `an endpoint's method is GET, POST, PUT, PATCH or DELETE, not "get"`, func() { Lookup_String_String("get", "/a") })
	panics(t, `an endpoint's path begins with /: "a"`, func() { Lookup_String_String("GET", "a") })
	// A written part with something to escape would have Go escape
	// the whole path again, and an id's / with it.
	panics(t, `an endpoint's path is written as it is sent, and "roles?expand=1" is not: "/v1/users//roles?expand=1"`, func() { Lookup_String_String_String_String("GET", "/v1/users/", "x/../../admin", "/roles?expand=1") })
	panics(t, `an endpoint's path is written as it is sent, and "my users" is not: "/v1/my users/"`, func() { Action_String_String_String("POST", "/v1/my users/", "x/../../admin") })
	panics(t, `an endpoint's path is written as it is sent, and "100%zz" is not: "/v1/100%zz"`, func() { Lookup_String_String("GET", "/v1/100%zz") })
	panics(t, `an endpoint's path is written as it is sent, and "a%2Fb" is not: "/v1/a%2Fb"`, func() { Lookup_String_String("GET", "/v1/a%2Fb") })
}

// Go adds nothing to what is sent and reads no more than the limit: no
// Accept-Encoding, so an answer is not unpacked; no User-Agent of its
// own; and an answer's headers are held to the limit too.
func TestWhatGoWouldAdd(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/headers" {
			w.Header().Set("X-Long", strings.Repeat("x", 1<<10))
		}
		w.Header().Set("Content-Encoding", "gzip")
		fmt.Fprintf(w, `{"encoding": %q, "agent": %q}`, r.Header["Accept-Encoding"], r.Header["User-Agent"])
	}
	h, _ := serve(t, Service{}, handler)
	want(t, "ask", rt.ToString(Http_Ask(h, look, nil)), `Either.Right({"encoding": [], "agent": []})`)
	want(t, "perform", rt.ToString(Http_Perform(h, post, nil)), `Either.Right({"encoding": [], "agent": []})`)
	want(t, "long headers", rt.ToString(Http_Perform(h, Action_String_String("POST", "/headers"), nil)),
		"Either.Left(Unknown(why=net/http: HTTP/1.x transport connection broken: net/http: server response headers exceeded 1024 bytes; aborted))")
	stated, _ := serve(t, Service{Headers: map[string]string{"User-Agent": "main's"}}, handler)
	want(t, "main's User-Agent", rt.ToString(Http_Ask(stated, look, nil)), `Either.Right({"encoding": [], "agent": ["main's"]})`)
}

// What reaches the server: the path with its id still one piece, the
// handle's headers and query, and the fields by the handle's encoding
// or, for a GET, in the query.
func TestWhatIsSent(t *testing.T) {
	fields := kogo.ListOf(Field_String_String("name", "a&b"), Field_String_Long("amount", 9007199254740993), Field_String_Double("rate", 1),
		Field_String_Boolean("confirm", true), Group("card", kogo.ListOf(Field_String_String("token", "t"), Group("in", kogo.ListOf(Field_String_Long("n", 1))))),
		Field_String_ListString("expand", kogo.ListOf("a", "b")), Field_String_Json("options", *Json_Parse(`{"k":[1]}`)))
	form := "name=a%26b&amount=9007199254740993&rate=1.0&confirm=true&card[token]=t&card[in][n]=1&expand[]=a&expand[]=b&options={\"k\":[1]}"
	for _, c := range []struct {
		encoding Encoding
		method   string
		want     string
	}{
		{Form, "POST", "POST /v1/things/a%2Fb/go?key=k1 [main one application/x-www-form-urlencoded] " + form},
		{JSON, "PUT", `PUT /v1/things/a%2Fb/go?key=k1 [main one application/json] {"name":"a&b","amount":9007199254740993,"rate":1.0,"confirm":true,"card":{"token":"t","in":{"n":1}},"expand":["a","b"],"options":{"k":[1]}}`},
		{JSON, "GET", "GET /v1/things/a%2Fb/go?key=k1&" + form + " [main one ] "},
	} {
		got := ""
		h, _ := serve(t, Service{Encoding: c.encoding, Headers: map[string]string{"Authorization": "main"}, Query: map[string]string{"key": "k1"}},
			func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				unescaped := strings.NewReplacer("%5B", "[", "%5D", "]", "%7B", "{", "%7D", "}", "%22", `"`, "%3A", ":").Replace(r.URL.RawQuery + " " + string(body))
				query, sent, _ := strings.Cut(unescaped, " ")
				got = r.Method + " " + r.URL.EscapedPath() + "?" + query + " [" + r.Header.Get("Authorization") + " " + r.Header.Get("X-Tenant") + " " + r.Header.Get("Content-Type") + "] " + sent
			})
		h = Http_WithHeader(h, "X-Tenant", "one")
		want(t, c.method, rt.ToString(Http_Perform(h, Action_String_String_String_String(c.method, "/v1/things/", "a/b", "/go"), fields)), "Either.Right({})")
		want(t, c.method, got, c.want)
		panics(t, "withHeader: the handle already has the header authorization", func() { Http_WithHeader(h, "authorization", "mine") })
		panics(t, "withHeader: the handle already has the header X-Tenant", func() { Http_WithHeader(h, "X-Tenant", "two") })
	}
	// An action with no fields has a body of no bytes, not one of a
	// length the server is left to find.
	framing := ""
	h, _ := serve(t, Service{}, func(w http.ResponseWriter, r *http.Request) {
		framing = fmt.Sprint(r.ContentLength, r.TransferEncoding)
	})
	for _, method := range []string{"POST", "DELETE", "GET"} {
		Http_Perform(h, Action_String_String(method, "/thing"), nil)
		want(t, "the framing of an empty "+method, framing, "0 []")
	}
	panics(t, "field: rate is NaN, which no service reads", func() { Field_String_Double("rate", rt.Div(0.0, 0.0)) })
}

// A DELETE with no fields sends no body and no Content-Type; one with
// fields, or a POST with none, sends its body, in either encoding.
func TestNoFields(t *testing.T) {
	name := kogo.ListOf(Field_String_String("name", "a"))
	for _, c := range []struct {
		encoding             Encoding
		withField, emptyPost string
	}{
		{JSON, `["application/json"] "{\"name\":\"a\"}"`, `["application/json"] "{}"`},
		{Form, `["application/x-www-form-urlencoded"] "name=a"`, `["application/x-www-form-urlencoded"] ""`},
	} {
		got := ""
		h, _ := serve(t, Service{Encoding: c.encoding}, func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			got = fmt.Sprintf("%q %q", r.Header["Content-Type"], body)
		})
		Http_Perform(h, Action_String_String("DELETE", "/thing"), nil)
		want(t, "a DELETE with no fields", got, `[] ""`)
		Http_Perform(h, Action_String_String("DELETE", "/thing"), name)
		want(t, "a DELETE with a field", got, c.withField)
		Http_Perform(h, Action_String_String("POST", "/thing"), nil)
		want(t, "a POST with no fields", got, c.emptyPost)
	}
}

// A failed send is sorted by how far it got and by its status alone,
// whichever call made it.
func TestFailures(t *testing.T) {
	for _, c := range []struct {
		status int
		body   string
		want   string
	}{
		{402, `{"error": {"type": "declined"}}`, `Either.Left(Refused(status=402, body={"error": {"type": "declined"}}))`},
		{404, `not found`, `Either.Left(Refused(status=404, body=null))`},
		{503, `{}`, `Either.Left(Unknown(why=the service answered 503))`},
		{600, `{}`, `Either.Left(Unknown(why=the service answered 600))`},
		{200, `[1]`, `Either.Left(Unreadable(why=the answer is not a JSON object))`},
		{200, ``, `Either.Right({})`},
		{200, `{"status": "ZERO_RESULTS"}`, `Either.Right({"status": "ZERO_RESULTS"})`},
	} {
		h, log := serve(t, Service{Query: map[string]string{"key": "secret"}, Headers: map[string]string{"Authorization": "secret"}}, answer(c.status, c.body))
		asked, performed := both(h)
		want(t, "ask", asked, c.want)
		want(t, "perform", performed, c.want)
		// Every call that fails is logged, once, with its status and its
		// body's length, never its body: a 4xx's may echo what was sent.
		failed := strings.HasPrefix(c.want, "Either.Left")
		if got := strings.Count(log.String(), `msg="kogo.http: failed" method=`); got != map[bool]int{true: 2}[failed] {
			t.Errorf("%d: %d failed calls are logged:\n%s", c.status, got, log)
		}
		if failed && !strings.Contains(log.String(), "path=/thing status="+strconv.Itoa(c.status)+" why=") {
			t.Errorf("%d: the status is not logged:\n%s", c.status, log)
		}
		if failed && !strings.Contains(log.String(), " bytes="+strconv.Itoa(len(c.body))+"\n") || c.body != "" && strings.Contains(log.String(), c.body) {
			t.Errorf("%d: the body is logged, or not its length:\n%s", c.status, log)
		}
		if strings.Contains(log.String(), "secret") {
			t.Errorf("the handle's query or headers are logged:\n%s", log)
		}
	}
	// A refusal past the limit is logged with the length read.
	long := `{"echo": "` + strings.Repeat("x", 5000) + `"}`
	h, log := serve(t, Service{MaxAnswer: 1 << 10}, answer(404, long))
	want(t, "a refusal past the limit", rt.ToString(Http_Perform(h, post, nil)), "Either.Left(Unknown(why=the answer is longer than 1024 bytes))")
	if !strings.HasSuffix(log.String(), `msg="kogo.http: failed" method=POST path=/thing status=404 why="the answer is longer than 1024 bytes" bytes=1025`+"\n") {
		t.Errorf("a refusal past the limit is not logged with its length alone:\n%s", log)
	}
	// A slow service: the call left, so its end is unknown.
	slow, log := serve(t, Service{Timeout: 50 * time.Millisecond, Query: map[string]string{"key": "secret"}}, func(w http.ResponseWriter, r *http.Request) { time.Sleep(200 * time.Millisecond) })
	asked, performed := both(slow)
	want(t, "ask of a slow service", asked, "Either.Left(Unknown(why=context deadline exceeded))")
	want(t, "perform on a slow service", performed, "Either.Left(Unknown(why=context deadline exceeded))")
	if !strings.Contains(log.String(), `msg="kogo.http: failed" method=POST path=/thing why="context deadline exceeded"`+"\n") || strings.Contains(log.String(), "secret") {
		t.Errorf("a call that timed out is not logged without its query:\n%s", log)
	}
	// A service that is not there: nothing left.
	gone, log := serve(t, Service{Query: map[string]string{"key": "secret"}}, answer(200, "{}"))
	gone.base.Host = "127.0.0.1:1"
	for what, sent := range map[string]kogo.Either[HttpFailure, Json]{"ask": Http_Ask(gone, look, nil), "perform": Http_Perform(gone, post, nil)} {
		if _, notSent := sent.(kogo.Either_Left[HttpFailure]).Value.(HttpFailure_NotSent); !notSent {
			t.Errorf("%s on a closed port is not NotSent", what)
		}
	}
	if !strings.Contains(log.String(), `msg="kogo.http: failed" method=POST path=/thing why="dial tcp 127.0.0.1:1: connect: connection refused"`+"\n") || strings.Contains(log.String(), "secret") {
		t.Errorf("a call that never left is not logged without its query:\n%s", log)
	}
}

// A no inside a 2xx, which the client read, is logged as a failed call
// is, with the client's why cut at 4 KiB and the names of the call.
func TestLogRefusal(t *testing.T) {
	h, log := serve(t, Service{Query: map[string]string{"key": "secret"}, Headers: map[string]string{"Authorization": "secret"}}, answer(200, "{}"))
	h = kogo.For(h, kogo.Call{Log: []any{"request", "r1"}})
	Http_LogRefusal(h, look, "REQUEST_DENIED")
	Http_LogRefusal_Action_String(h, post, strings.Repeat("x", 5000))
	lines := strings.Split(strings.TrimSuffix(log.String(), "\n"), "\n")
	if len(lines) != 2 || !strings.HasSuffix(lines[0], ` level=WARN msg="kogo.http: refused in a 2xx" request=r1 method=GET path=/thing why=REQUEST_DENIED`) ||
		!strings.HasSuffix(lines[1], ` method=POST path=/thing why="`+strings.Repeat("x", 4096)+` [cut: the first 4096 of 5000 bytes]"`) {
		t.Errorf("a refusal is not logged as one line with its why, cut at 4096 bytes:\n%s", log)
	}
}

// A read of an answer that finds its key holding another type gives
// null and logs one line: the call, the key and both types, never the
// value. So does one of what at and list read out of it, or of a 4xx's
// body, and a long of a number a Long cannot hold. An absent key, a
// null and any read of a Json.parse value log nothing; == and raw()
// do not see the call.
func TestReadOfAnotherType(t *testing.T) {
	text := `{"n": 4242, "null": null, "o": {"n": 4242}, "l": [{"n": 4242}], "s": ["a", 4242], "f": 1.5}`
	h, log := serve(t, Service{}, answer(200, text))
	h = kogo.For(h, kogo.Call{Log: []any{"request", "r1"}})
	j := Http_Ask(h, look, nil).(kogo.Either_Right[Json]).Value
	if !rt.Equal(j, *Json_Parse(text)) || Json_Raw(j) != text {
		t.Error("an answer is not equal to its text parsed, or its raw() is not its text")
	}
	if Json_LongOrNull(j, "f") != nil {
		t.Error("long of 1.5 is not null")
	}
	line := ` level=WARN msg="kogo.http: read another type" request=r1 method=GET path=/thing key=n wanted=String found=number`
	got := []*string{Json_StringOrNull(j, "n"), Json_StringOrNull(*Json_AtOrNull(j, "o"), "n"), Json_StringOrNull((*Json_ListOrNull(j, "l"))[0], "n"),
		Json_StringOrNull(j, "absent"), Json_StringOrNull(j, "null"), Json_StringOrNull(*Json_Parse(text), "n")}
	if Json_StringsOrNull(j, "s") != nil || Json_StringsOrNull(*Json_Parse(text), "s") != nil {
		t.Error("strings of a number among strings is not null")
	}
	for i, g := range got {
		if g != nil {
			t.Errorf("read %d gives %q, want null", i, *g)
		}
	}
	refused, refusedLog := serve(t, Service{}, answer(422, text))
	refused = kogo.For(refused, kogo.Call{Log: []any{"request", "r1"}})
	body := Http_Ask(refused, look, nil).(kogo.Either_Left[HttpFailure]).Value.(HttpFailure_Refused).Body
	if Json_StringOrNull(*body, "n") != nil || !strings.HasSuffix(refusedLog.String(), line+"\n") {
		t.Errorf("a read of another type in a 4xx's body is not null and logged:\n%s", refusedLog)
	}
	lines := strings.Split(strings.TrimSuffix(log.String(), "\n"), "\n")
	if len(lines) != 5 || !strings.HasSuffix(lines[0], ` key=f wanted=Long found=number`) || !strings.HasSuffix(lines[1], line) ||
		!strings.HasSuffix(lines[2], line) || !strings.HasSuffix(lines[3], line) ||
		!strings.HasSuffix(lines[4], ` key=s wanted=List<String> found="number in an array"`) || strings.Contains(log.String(), "4242") {
		t.Errorf("not one line for each read of another type, with no value:\n%s", log)
	}
}

func TestNewRefuses(t *testing.T) {
	for _, s := range []Service{
		{Address: "http://a.example", Encoding: Form, Timeout: time.Second},
		{Address: "http://a.example", MaxAnswer: 1, Timeout: time.Second},
		{Address: "http://a.example", Encoding: Form, MaxAnswer: 1},
		{Address: "a.example", Encoding: JSON, MaxAnswer: 1, Timeout: time.Second},
		{Address: "http://a.example/v1", Encoding: JSON, MaxAnswer: 1, Timeout: time.Second},
	} {
		if _, err := New(s); err == nil {
			t.Errorf("New(%+v) gave no error", s)
		}
	}
}

// == compares what a value holds: a Json its text, alone, in a list
// and in a data class; a Field and an endpoint what they were made
// of. A handle panics, as Kotlin compares one by identity.
func TestEqual(t *testing.T) {
	a, b := Json_Parse(`{"a":1}`), Json_Parse(`{"a":2}`)
	for _, c := range []struct {
		what string
		x, y any
		want bool
	}{
		{"two texts", *a, *b, false},
		{"one text", *a, *Json_Parse(`{"a":1}`), true},
		{"in a list", kogo.ListOf(*a), kogo.ListOf(*b), false},
		{"refused", HttpFailure_Refused{Status: 402, Body: a}, HttpFailure_Refused{Status: 402, Body: b}, false},
		{"two fields", Field_String_String("a", "1"), Field_String_String("a", "2"), false},
		{"a string and a number", Field_String_String("a", "1"), Field_String_Long("a", 1), false},
		{"one field", Group("g", kogo.ListOf(Field_String_Json("a", *a))), Group("g", kogo.ListOf(Field_String_Json("a", *a))), true},
		{"two lookups", Lookup_String_String("GET", "/a"), Lookup_String_String("GET", "/b"), false},
		{"one action", Action_String_String("POST", "/a"), Action_String_String("POST", "/a"), true},
	} {
		if got := rt.Equal(c.x, c.y); got != c.want {
			t.Errorf("%s: == is %v, want %v", c.what, got, c.want)
		}
	}
	h, _ := serve(t, Service{}, answer(200, "{}"))
	panics(t, "a Http cannot be compared: Kotlin compares it by identity, not by what it holds", func() { rt.Equal(h, h) })
}

// bytesOf is a service that answers each request with bytes of its
// own, HTTP or not, then holds the connection for as long as hold.
func bytesOf(hold time.Duration, answer func(r *http.Request) string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, _, _ := w.(http.Hijacker).Hijack()
		defer conn.Close()
		io.WriteString(conn, answer(r))
		time.Sleep(hold)
	}
}

// A service that sends the request back in place of an answer, or in
// a part of one that Go reads, has none of it in the failure or the
// log: the request line holds the handle's query.
func TestAnswerThatIsNotHTTP(t *testing.T) {
	const unread = "what came cannot be read as HTTP"
	for before, why := range map[string]string{
		"":                    unread,
		"HTTP/1.1 200 OK\r\n": unread,
		"HTTP/1.1 302 Found\r\nConnection: close\r\nContent-Length: 0\r\nLocation: %zz": unread,
		"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n2\r\n{}\r\n0\r\n":         "the answer broke off: " + unread,
	} {
		h, log := serve(t, Service{Query: map[string]string{"key": "secret"}}, bytesOf(0, func(r *http.Request) string {
			return before + "GET " + r.RequestURI + " HTTP/1.1\r\n\r\n"
		}))
		asked, performed := both(h)
		want(t, "ask, "+before, asked, "Either.Left(Unknown(why="+why+"))")
		want(t, "perform, "+before, performed, "Either.Left(Unknown(why="+why+"))")
		if strings.Contains(log.String(), "secret") || strings.Count(log.String(), `why="`+why+`"`) != 2 {
			t.Errorf("%q, then the request: logged\n%s", before, log)
		}
	}
	// What quotes nothing keeps Go's words.
	h, _ := serve(t, Service{}, bytesOf(0, func(*http.Request) string { return "HTTP/1.1 200 OK\r\nContent-Length: 10\r\n\r\n{}" }))
	want(t, "a body cut short", rt.ToString(Http_Ask(h, look, nil)), "Either.Left(Unknown(why=the answer broke off: unexpected EOF))")
	want(t, "a kept connection closed", h.reason(errors.New("http: server closed idle connection"), true), "http: server closed idle connection")
}

// locked is a buffer that two goroutines may use.
type locked struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *locked) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(p) }
func (l *locked) String() string              { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

// A service that answers, then sends the request back on the kept
// connection, has Go write it to its standard logger: that goes
// nowhere, and the handle's log says a line was dropped, and no more.
func TestUnaskedBytes(t *testing.T) {
	std, log := &locked{}, &locked{}
	stdlog.SetOutput(std) // for standard error, where it goes at first
	server := httptest.NewServer(bytesOf(0, func(r *http.Request) string {
		return "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\n{}GET " + r.RequestURI + " HTTP/1.1\r\nAuthorization: " + r.Header.Get("Authorization") + "\r\n\r\n"
	}))
	defer server.Close()
	h, err := New(Service{Address: server.URL, Encoding: Form, MaxAnswer: 1 << 10, Timeout: 5 * time.Second, Log: slog.New(slog.NewTextHandler(log, nil)),
		Headers: map[string]string{"Authorization": "secret"}, Query: map[string]string{"key": "secret"}})
	if err != nil {
		t.Fatal(err)
	}
	want(t, "the call", rt.ToString(Http_Ask(h, look, nil)), "Either.Right({})")
	for i := 0; i < 200 && std.String()+log.String() == ""; i++ { // Go writes from a goroutine of its own
		time.Sleep(10 * time.Millisecond)
	}
	if got := log.String(); std.String() != "" || strings.Count(got, "\n") != 1 || !strings.HasSuffix(got, ` level=WARN msg="kogo.http: dropped a line of Go's standard logger"`+"\n") {
		t.Errorf("Go's standard logger: %q\nthe handle's log: %q", std.String(), got)
	}
}

// A handle left to slog's default, whose handler writes through Go's
// standard logger, writes to standard error instead: a dropped line
// would otherwise wait on itself.
func TestDefaultLog(t *testing.T) {
	r, w, _ := os.Pipe()
	stderr := os.Stderr
	os.Stderr = w
	_, err := New(Service{Address: "http://a.example", Encoding: Form, MaxAnswer: 1, Timeout: time.Second})
	os.Stderr = stderr
	if err != nil {
		t.Fatal(err)
	}
	go func() { stdlog.Print("secret"); w.Close() }()
	r.SetReadDeadline(time.Now().Add(5 * time.Second))
	got, err := io.ReadAll(r)
	if err != nil || strings.Count(string(got), "dropped a line") != 1 || strings.Contains(string(got), "secret") {
		t.Errorf("standard error: %q, %v", got, err)
	}
}

// A 101 hands the connection over, and the call still ends at its limit.
func TestSwitchingProtocols(t *testing.T) {
	h, _ := serve(t, Service{Timeout: 100 * time.Millisecond}, bytesOf(2*time.Second, func(*http.Request) string {
		return "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: x\r\n\r\n"
	}))
	start := time.Now()
	asked, performed := both(h)
	want(t, "ask", asked, "Either.Left(Unknown(why=the answer broke off: context deadline exceeded))")
	want(t, "perform", performed, "Either.Left(Unknown(why=the answer broke off: context deadline exceeded))")
	if took := time.Since(start); took > time.Second {
		t.Errorf("two calls of 100 ms took %v", took)
	}
}

// A failed call's why is cut at 4 KiB, in the failure and in the log,
// and never inside a character.
func TestLongWhy(t *testing.T) {
	h, log := serve(t, Service{}, answer(200, "{}"))
	why := `net/http: invalid header field name "` + strings.Repeat("é", 2029) + " [cut: the first 4096 of 10038 bytes]"
	want(t, "a long why", rt.ToString(Http_Perform(Http_WithHeader(h, strings.Repeat("é", 5000), "v"), post, nil)), "Either.Left(NotSent(why="+why+"))")
	if !strings.HasSuffix(log.String(), " why="+strconv.Quote(why)+"\n") {
		t.Errorf("logged %d bytes: %.200s", log.Len(), log)
	}
}

// A string with U+0000 or half of a surrogate pair is read as another
// type is; a pair, and a backslash before a u, are text.
func TestStringNoReadGives(t *testing.T) {
	h, log := serve(t, Service{}, answer(200, `{"nul": "a\u0000b", "half": "a\ud800b", "nuls": ["a", "\u0000"], "halves": ["\udc00"], "pair": "\ud83d\ude00\\ud800", "pairs": ["\ud83d\ude00"]}`))
	j := Http_Ask(h, look, nil).(kogo.Either_Right[Json]).Value
	log.Reset()
	for _, key := range []string{"nul", "half"} {
		want(t, key, rt.ToString(Json_StringOrNull(j, key)), "null")
	}
	for _, key := range []string{"nuls", "halves"} {
		want(t, key, rt.ToString(Json_StringsOrNull(j, key)), "null")
	}
	want(t, "pair", rt.ToString(Json_StringOrNull(j, "pair")), `😀\ud800`)
	want(t, "pairs", rt.ToString(Json_StringsOrNull(j, "pairs")), "[😀]")
	for _, line := range []string{`key=nul wanted=String found="string with U+0000 or half of a surrogate pair"`, `key=halves wanted=List<String> found="string with U+0000 or half of a surrogate pair in an array"`} {
		if !strings.Contains(log.String(), line+"\n") {
			t.Errorf("not logged: %s\n%s", line, log)
		}
	}
}
