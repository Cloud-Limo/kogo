package check

import (
	"strings"
	"testing"

	"github.com/Cloud-Limo/kogo/prelude"
	"github.com/Cloud-Limo/kogo/syntax"
)

// Section 12, an outside service, against the prelude itself: an
// endpoint says its kind once, where it is declared, so ask takes
// only a Lookup, perform only an Action and performOnce only a
// KeyedAction, and a fun that performs is an action fun. An
// EffectKey's text is not to be read, so no act sends it by hand.
func TestHttpKinds(t *testing.T) {
	pre, err := prelude.Files()
	if err != nil {
		t.Fatal(err)
	}
	head := "package t\nimport kogo.http.Action\nimport kogo.http.Http\nimport kogo.http.HttpFailure\nimport kogo.http.Json\nimport kogo.http.Lookup\n" +
		"import kogo.http.action\nimport kogo.http.field\nimport kogo.http.lookup\n" +
		"import kogo.http.KeyedAction\nimport kogo.http.keyedAction\nimport kogo.work.EffectKey\n" +
		"val RENAME: Action = action(\"POST\", \"/v1/names\")\nval RATE: Lookup = lookup(\"GET\", \"/v1/rates\")\n" +
		"val CHARGE: KeyedAction = keyedAction(\"POST\", \"/v1/charges\")\n"
	for _, c := range [][2]string{
		{"fun rate(service: Http): Either<HttpFailure, Json> = service.ask(RATE, listOf(field(\"of\", \"AUD\")))\n" +
			"action fun rename(service: Http): Either<HttpFailure, Json> = service.perform(RENAME, listOf(field(\"name\", \"a\")))", ""},
		{"fun rename(service: Http): Either<HttpFailure, Json> = service.ask(RENAME, listOf(field(\"name\", \"a\")))", "16:68: type-mismatch: this is an Action where a Lookup is wanted"},
		{"action fun rate(service: Http): Either<HttpFailure, Json> = service.perform(RATE, emptyList())", "16:77: type-mismatch: this is a Lookup where an Action is wanted"},
		{"fun rename(service: Http): Either<HttpFailure, Json> = service.perform(RENAME, emptyList())", "16:64: unmarked-action: "},
		{"action fun charge(service: Http, key: EffectKey): Either<HttpFailure, Json> = service.performOnce(key, CHARGE, emptyList())", ""},
		{"fun charge(service: Http): Either<HttpFailure, Json> = service.ask(CHARGE, emptyList())", "16:68: type-mismatch: this is a KeyedAction where a Lookup is wanted"},
		{"action fun charge(service: Http): Either<HttpFailure, Json> = service.perform(CHARGE, emptyList())", "16:79: type-mismatch: this is a KeyedAction where an Action is wanted"},
		{"action fun rename(service: Http, key: EffectKey): Either<HttpFailure, Json> = service.performOnce(key, RENAME, emptyList())", "16:104: type-mismatch: this is an Action where a KeyedAction is wanted"},
		{"fun charge(service: Http, key: EffectKey): Either<HttpFailure, Json> = service.performOnce(key, CHARGE, emptyList())", "16:80: unmarked-action: "},
		{"val RATES: Lookup = action(\"GET\", \"/v1/rates\")", "16:21: type-mismatch: "},
		{"action fun book(service: Http, key: EffectKey): Either<HttpFailure, Json> = service.withHeader(\"Idempotency-Key\", key.text).perform(RENAME, emptyList())", "16:119: unknown-name: an EffectKey has no property text"},
	} {
		f, err := syntax.Parse("t.kg", []byte(head+c[0]))
		if err != nil {
			t.Fatal(err)
		}
		_, errs := Check(pre, []*syntax.File{f}, nil)
		if c[1] == "" && errs != nil || c[1] != "" && (len(errs) != 1 || !strings.HasPrefix(errs[0].Error(), "t.kg:"+c[1])) {
			t.Errorf("%s\n got %v\nwant %q", c[0], errs, c[1])
		}
	}
}
