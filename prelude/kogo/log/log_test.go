package log

import (
	"log/slog"
	"strings"
	"testing"
)

// Each call writes one line at its level, with the text and by=application.
func TestLog(t *testing.T) {
	var out strings.Builder
	l := New(slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		return map[bool]slog.Attr{true: {}, false: a}[a.Key == slog.TimeKey]
	}})))
	Log_Info(l, "renamed back")
	Log_Warn(l, "no rate")
	Log_Error(l, "job failed")
	want := "level=INFO msg=\"renamed back\" by=application\nlevel=WARN msg=\"no rate\" by=application\nlevel=ERROR msg=\"job failed\" by=application\n"
	if out.String() != want {
		t.Errorf("wrote\n%s\nwant\n%s", out.String(), want)
	}
}
