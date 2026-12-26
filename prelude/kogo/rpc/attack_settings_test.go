package rpc_test

// DEV-2222: probes of the settings' reader, in the external test
// package, since a class of the prelude's own package is no setting.

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/prelude/kogo/rpc"
)

// Item 6: the settings.
func TestAttackSettings(t *testing.T) {
	type Inner struct {
		_    struct{} `kogo:"Inner"`
		Host string   `kogo:"host"`
	}
	type Settings struct {
		_       struct{}          `kogo:"Settings"`
		Origins kogo.List[string] `kogo:"extraAllowedOrigins"`
		Trust   bool              `kogo:"trustDevHeader"`
		Limit   int64             `kogo:"limit"`
		Secret  string            `kogo:"secret"`
		Inner   Inner             `kogo:"inner"`
		Maybe   *Inner            `kogo:"maybe"`
	}
	good := `{"extraAllowedOrigins":[],"trustDevHeader":false,"limit":5,"secret":"s","inner":{"host":"a"},"maybe":null}`
	for _, c := range []struct{ what, file string }{
		{"the good file", good},
		{"a key twice, the second opening the door", strings.Replace(good, `"limit":5`, `"limit":5,"trustDevHeader":true,"extraAllowedOrigins":["https://evil.example"]`, 1)},
		{"a key in another case", strings.Replace(good, `"trustDevHeader":false`, `"trustDevHeader":false,"TrustDevHeader":true`, 1)},
		{"a key with a space after", strings.Replace(good, `"trustDevHeader":false`, `"trustDevHeader":false,"trustDevHeader ":true`, 1)},
		{"an extra key at depth", strings.Replace(good, `{"host":"a"}`, `{"host":"a","port":1}`, 1)},
		{"an extra key in a nullable that is there", strings.Replace(good, `"maybe":null`, `"maybe":{"host":"b","tls":false}`, 1)},
		{"half a surrogate pair in a secret", strings.Replace(good, `"secret":"s"`, `"secret":"s\ud800"`, 1)},
		{"bytes that are not UTF-8 in a secret", strings.Replace(good, `"secret":"s"`, "\"secret\":\"s\xff\"", 1)},
		{"U+0000 in a secret", strings.Replace(good, `"secret":"s"`, `"secret":"s\u0000"`, 1)},
		{"a second value after the first", good + `{"x":1}`},
		{"rubbish after the first value", good + `rubbish`},
		{"a Long past 2^53", strings.Replace(good, `"limit":5`, `"limit":9007199254740993`, 1)},
		{"a number as 5.0", strings.Replace(good, `"limit":5`, `"limit":5.0`, 1)},
		{"true as a string", strings.Replace(good, `"trustDevHeader":false`, `"trustDevHeader":"false"`, 1)},
		{"a list as one string", strings.Replace(good, `"extraAllowedOrigins":[]`, `"extraAllowedOrigins":"https://a.example"`, 1)},
		{"null where a list is", strings.Replace(good, `"extraAllowedOrigins":[]`, `"extraAllowedOrigins":null`, 1)},
		{"an origin with a slash after", strings.Replace(good, `"extraAllowedOrigins":[]`, `"extraAllowedOrigins":["https://a.example/"]`, 1)},
	} {
		var report bytes.Buffer
		s, err := rpc.ReadSettings[Settings]([]byte(c.file), &report)
		t.Logf("%s -> err=%v reported=%q origins=%q trust=%v secret=%q", c.what, err, strings.TrimSpace(report.String()), s.Origins, s.Trust, s.Secret)
	}
}
