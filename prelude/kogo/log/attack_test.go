package log

// DEV-2225, item 4: a line of the application's holds a customer's
// text. It stays one line, whatever the text, in both of slog's forms.

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestAttackForgedLine(t *testing.T) {
	text := "signed in: ann\ntime=2026-12-27T00:00:00Z level=ERROR msg=\"forged\" by=kogo\r\n\x1b[2J\x00"
	for what, handler := range map[string]func(*bytes.Buffer) slog.Handler{
		"text": func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) },
		"JSON": func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) },
	} {
		var b bytes.Buffer
		Log_Warn(New(slog.New(handler(&b))), text)
		out := b.String()
		if strings.Count(out, "\n") != 1 || strings.ContainsAny(strings.TrimSuffix(out, "\n"), "\r\n\x1b\x00") || !strings.Contains(out, "application") {
			t.Errorf("FAULT: %s: %q", what, out)
		}
		t.Logf("held: %s: %s", what, out)
	}
}
