// Package log is the Go behind Kogo's package kogo.log, in prelude/log.kg.
package log

import (
	"context"
	"log/slog"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// A Log writes an application's own lines to the logger main makes,
// each with the names of the call it serves.
type Log struct{ main, to *slog.Logger }

// New makes the Log of main's logger, the one main hands everything
// else.
func New(to *slog.Logger) Log { return Log{to, to} }

// For is l for one call (kogo.For).
func (l Log) For(c kogo.Call) any {
	if l.main != nil { // nil in Go's zero Log, which has no logger
		l.to = l.main.With(c.Log...)
	}
	return l
}

// Each line is written at once, at its level, with the text as its
// message and by=application, which no line of Kogo's own carries.
func Log_Info(this Log, text string) rt.Unit  { return this.write(slog.LevelInfo, text) }
func Log_Warn(this Log, text string) rt.Unit  { return this.write(slog.LevelWarn, text) }
func Log_Error(this Log, text string) rt.Unit { return this.write(slog.LevelError, text) }

func (l Log) write(level slog.Level, text string) rt.Unit {
	l.to.Log(context.Background(), level, text, "by", "application")
	return rt.Unit{}
}
