package test

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	khttp "github.com/Cloud-Limo/kogo/prelude/kogo/http"
	kmail "github.com/Cloud-Limo/kogo/prelude/kogo/mail"
	"github.com/Cloud-Limo/kogo/rt"
)

// mailer is a handle of another type than Http that reaches a
// service, as the mail sender's will: outside asks it where, as it
// asks an Http.
type mailer struct{ host string }

func (m mailer) Local() (string, bool) { return m.host, m.host == "localhost" }

// outside finds a handle that reaches past this machine wherever the
// environment holds it, whatever its type, and passes one that does
// not.
func TestOutside(t *testing.T) {
	type held struct{ Mail *mailer }
	type env struct {
		N    int32
		Held held
		Any  any
		List kogo.List[mailer]
		Map  kogo.Map[string, mailer]
		Http khttp.Http
	}
	for _, c := range []struct {
		env  any
		want string
	}{
		{env{Held: held{&mailer{"localhost"}}, Any: mailer{"localhost"}}, ""},
		{env{Held: held{&mailer{"smtp.example"}}}, "a handle to smtp.example"},
		{env{Any: mailer{"smtp.example"}}, "a handle to smtp.example"},
		{env{}, ""}, // a nullable handle that is null, and Go's zero Http
		{env{List: kogo.List[mailer]{{"localhost"}, {"smtp.example"}}}, "a handle to smtp.example"},
		{env{Map: kogo.MapOf(kogo.Pair[string, mailer]{First: "m", Second: mailer{"smtp.example"}})}, "a handle to smtp.example"},
	} {
		if got := outside(reflect.ValueOf(c.env), "a_test.kg"); c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%+v: got %q, want %q", c.env, got, c.want)
		}
	}
}

// A first block that runs past the handle's limit is a fault, and the
// stand-in's end waits for it, so that a panic of the block after the
// code gave up is not lost.
func TestFirstPastTheLimit(t *testing.T) {
	like, err := khttp.New(khttp.Service{Address: "http://localhost", Encoding: khttp.JSON, MaxAnswer: 1 << 10, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	s := StandIn_Http_ListAnswer(like, kogo.List[Answer]{Answer_First(Answer_Int_String(200, "{}"), func() rt.Unit {
		time.Sleep(300 * time.Millisecond)
		panic("late")
	})})
	address, _ := StandIn_Http(s).Local()
	client := http.Client{Timeout: 100 * time.Millisecond}
	if _, err := client.Get(address + "/v1/quotes"); err == nil {
		t.Fatal("the call was answered within its limit")
	}
	var got []string
	for _, f := range endStandIns() {
		got = append(got, f.message)
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{"failed: late", "ran past the handle's limit"} {
		if !strings.Contains(all, want) {
			t.Errorf("faults %q, want one with %q", all, want)
		}
	}
}

// An SMTP stand-in fails its test for a send past its script and for
// an answer never asked for, and refuses an answer it cannot give.
func TestSmtpStandIn(t *testing.T) {
	user := "user"
	like, err := kmail.NewSmtp(kmail.Server{Host: "smtp.example", Port: 465, Security: kmail.SMTPS, Username: &user, Password: &user, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	eml := kogo.ByteArray("From: <a@a.example>\r\nTo: <b@a.example>\r\n\r\nhi\r\n")
	s := StandIn_Smtp_ListAnswer(like, kogo.List[Answer]{Answer_Int_String(250, "ok")})
	for _, want := range []string{"Either.Right(kotlin.Unit)", "Either.Left(NotSent(why=the server refused the session at the greeting: 554 no answer is scripted))"} {
		if got := rt.ToString(kmail.Smtp_Send(SmtpStandIn_Smtp(s), eml)); got != want {
			t.Errorf("send gave %s, not %s", got, want)
		}
	}
	StandIn_Smtp_ListAnswer(like, kogo.List[Answer]{Answer_Int_String(250, "ok")})
	var got []string
	for _, f := range endStandIns() {
		got = append(got, f.message)
	}
	if all := strings.Join(got, "\n"); !strings.Contains(all, "sent a message after its last scripted answer") || !strings.Contains(all, "asked for 0 of the 1 answers") || len(got) != 2 {
		t.Errorf("faults %q", all)
	}
	for _, c := range []struct {
		make func()
		want string
	}{
		{func() { StandIn_Smtp_ListAnswer(like, kogo.List[Answer]{Answer_At(HangUp(), "QUIT")}) }, `is at "QUIT", which is none of`},
		{func() { StandIn_Smtp_ListAnswer(like, kogo.List[Answer]{Answer_At(Silence(), "body")}) }, `is at "body", which is none of`},
		{func() {
			StandIn_Smtp_ListAnswer(like, kogo.List[Answer]{Answer_First(Silence(), func() rt.Unit { return rt.Unit{} })})
		}, "has a first block"},
		{func() { StandIn_Http_ListAnswer(khttp.Http{}, kogo.List[Answer]{Answer_At(Silence(), "end")}) }, "at is an SMTP stand-in's"},
	} {
		func() {
			defer func() {
				if p := recover(); !strings.Contains(fmt.Sprint(p), c.want) {
					t.Errorf("standIn panicked with %v, not %q", p, c.want)
				}
			}()
			c.make()
		}()
	}
	endStandIns()
}
