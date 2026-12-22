package kogo

import (
	"reflect"
	"time"
)

// A Call is what a handle that main made once is told of the one call
// it serves: a request, a queue's row or a command. The server, the
// runner and the command each make one, and For hands it to every
// handle of the environment they pass on.
type Call struct {
	// By is when the call's time is up, and no call out runs past it.
	// Zero is no such time: each call out then has its handle's own.
	By time.Time
	// Log names the call on each line a handle writes for it, as
	// slog.Logger.With takes them.
	Log []any
	// NoAnswer, where not nil, is told of each call out that got no
	// answer, refused or timed out before any status came: its
	// service's host, and why.
	NoAnswer func(service, why string)
}

// Within is when a call out that may take d ends: d from now, or c's
// own time where that is sooner. A client that leaves ends neither:
// an action that has left is waited for.
func (c Call) Within(d time.Duration) time.Time {
	by := time.Now().Add(d)
	if !c.By.IsZero() && c.By.Before(by) {
		return c.By
	}
	return by
}

// A Handle is a type of an environment's property that knows its call.
type Handle interface{ For(Call) any }

// For is env as c sees it: a copy, each handle in it, and in a data
// class it holds, bound to c. What main made is not changed.
func For[Env any](env Env, c Call) Env {
	bind(reflect.ValueOf(&env).Elem(), c)
	return env
}

func bind(v reflect.Value, c Call) {
	if h, ok := v.Interface().(Handle); ok {
		v.Set(reflect.ValueOf(h.For(c)))
	} else if v.Kind() == reflect.Struct {
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				bind(v.Field(i), c)
			}
		}
	}
}
