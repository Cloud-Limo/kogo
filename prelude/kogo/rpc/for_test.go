package rpc

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Cloud-Limo/kogo/internal/testdb"
	"github.com/Cloud-Limo/kogo/prelude/kogo"
	khttp "github.com/Cloud-Limo/kogo/prelude/kogo/http"
	klog "github.com/Cloud-Limo/kogo/prelude/kogo/log"
	"github.com/Cloud-Limo/kogo/rt"
)

// reach is an environment as the emitter writes one, a handle of it
// in a data class of its own.
type reach struct {
	_       struct{} `kogo:"Reach"`
	Outside services `kogo:"outside"`
	Log     klog.Log `kogo:"log"`
}

type services struct {
	_   struct{}   `kogo:"Services"`
	Idp khttp.Http `kogo:"idp"`
}

// asks and performs log a line and call out, and answer what came.
func asks(_ kogo.Db, e reach, _ Request, _ rt.Unit) kogo.Either[string, string] {
	klog.Log_Warn(e.Log, "asking")
	return kogo.Either_Right[string]{Value: rt.ToString(khttp.Http_Ask(e.Outside.Idp, khttp.Lookup_String_String("GET", "/me"), nil))}
}

func performs(_ kogo.Db, e reach, _ Request, _ rt.Unit) kogo.Either[string, string] {
	return kogo.Either_Right[string]{Value: rt.ToString(khttp.Http_Perform(e.Outside.Idp, khttp.Action_String_String("POST", "/me"), nil))}
}

// demands panics with the failure of its call out.
func demands(d kogo.Db, e reach, r Request, u rt.Unit) kogo.Either[string, string] {
	panic(asks(d, e, r, u).(kogo.Either_Right[string]).Value)
}

// checks is a list's check that logs a line.
func checks(_ kogo.Tx, e reach, _ Request) kogo.Either[string, rt.Unit] {
	klog.Log_Info(e.Log, "checking")
	return kogo.Either_Right[rt.Unit]{}
}

// A handle that main made once knows the request it is used in: a call
// out ends at the request's Limit where its own Timeout is longer, the
// line it logs and the application's own, the check's among them, name
// the request, and an action whose client has left is waited for.
func TestHandlesServeTheirRequest(t *testing.T) {
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wait := 2 * time.Second
		if r.Method == "POST" {
			wait = 200 * time.Millisecond
		}
		select {
		case <-r.Context().Done():
		case <-time.After(wait):
			w.Write([]byte("{}"))
		}
	}))
	defer idp.Close()
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&out, nil))
	handle, err := khttp.New(khttp.Service{Address: idp.URL, Encoding: khttp.JSON, MaxAnswer: 1 << 10, Timeout: 5 * time.Second, Log: log})
	if err != nil {
		t.Fatal(err)
	}
	env := reach{Outside: services{Idp: handle}, Log: klog.New(log)}
	t.Setenv("DATABASE_URL", cmp.Or(os.Getenv("KOGO_TEST_DATABASE_URL"), "postgres://kogo:kogo@127.0.0.1/kogo_test"))
	pool, drop := testdb.Open(context.Background(), "../../../testdata/schema.sql")
	defer drop()
	h := NewHandler(NewTable(checks, []Operation[reach]{Db("asks", asks), Db("performs", performs), Db("demands", demands)}, nil), pool, env, log)
	h.Limit = 500 * time.Millisecond
	post := func(ctx context.Context, name string) (body string, took time.Duration, lines []map[string]any) {
		out.Reset()
		start, w := time.Now(), httptest.NewRecorder()
		r := httptest.NewRequestWithContext(ctx, "POST", "/"+name, nil)
		r.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(w, r)
		took = time.Since(start)
		for l := range strings.Lines(out.String()) {
			var m map[string]any
			json.Unmarshal([]byte(l), &m)
			lines = append(lines, m)
		}
		return w.Body.String(), took, lines
	}
	ids := map[any]bool{}
	for range 2 {
		body, took, lines := post(context.Background(), "asks")
		if !strings.Contains(body, "Unknown(why=context deadline exceeded)") || took > time.Second {
			t.Errorf("a call out answers %s after %v, want its end at the limit, %v", body, took, h.Limit)
		}
		if len(lines) != 4 || lines[0]["msg"] != "checking" || lines[1]["msg"] != "asking" || lines[2]["msg"] != "kogo.http: failed" || lines[3]["msg"] != "served" {
			t.Fatalf("the log is %v", lines)
		}
		for _, l := range lines {
			if l["request"] == nil || l["request"] != lines[3]["request"] || l["operation"] != "asks" {
				t.Errorf("a line does not name its request: %v", l)
			}
		}
		ids[lines[3]["request"]] = true
	}
	if len(ids) != 2 {
		t.Errorf("two requests are named %v", ids)
	}
	if _, _, lines := post(context.Background(), "demands"); len(lines) != 5 || lines[3]["msg"] != "service" || lines[3]["error"] != "the request's limit ended the call: context deadline exceeded" {
		t.Errorf("a call out that the request's limit ended is logged as %v", lines)
	}
	left, leave := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, leave)
	if body, _, _ := post(left, "performs"); !strings.Contains(body, "Either.Right({})") {
		t.Errorf("an action whose client left answers %s, want the service's", body)
	}
	unanswered := ""
	late := kogo.For(handle, kogo.Call{By: time.Now(), NoAnswer: func(_, why string) { unanswered = why }})
	if got := rt.ToString(khttp.Http_Perform(late, khttp.Action_String_String("POST", "/me"), nil)); !strings.Contains(got, "NotSent") {
		t.Errorf("an action begun once its call's time is up gives %s", got)
	}
	if unanswered != "context deadline exceeded" {
		t.Errorf("a call out begun once its call's time is up is told as %q, want its limit", unanswered)
	}
	// An environment a Go test leaves blank is served too.
	kogo.For(reach{}, kogo.Call{Log: []any{"request", "x"}})
	defer func() {
		if p := fmt.Sprint(recover()); !strings.Contains(p, "holds a handle, http.Http,") {
			t.Errorf("a list of handles is served: %s", p)
		}
	}()
	NewCalls(Unserved[kogo.List[khttp.Http]]{}, nil, kogo.List[khttp.Http]{handle}, log)
}
