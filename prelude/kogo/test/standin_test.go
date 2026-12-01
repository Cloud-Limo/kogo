package test

import (
	"reflect"
	"strings"
	"testing"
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
	}
	for _, c := range []struct {
		env  any
		want string
	}{
		{env{Held: held{&mailer{"localhost"}}, Any: mailer{"localhost"}}, ""},
		{env{Held: held{&mailer{"smtp.example"}}}, "a handle to smtp.example"},
		{env{Any: mailer{"smtp.example"}}, "a handle to smtp.example"},
		{env{}, ""}, // a nullable handle that is null

	} {
		if got := outside(reflect.ValueOf(c.env), "a.tests"); c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%+v: got %q, want %q", c.env, got, c.want)
		}
	}
}
