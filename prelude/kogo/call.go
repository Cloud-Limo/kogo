package kogo

import (
	"cmp"
	"fmt"
	"reflect"
	"strings"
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
	// NoAnswer, where not nil, is told of each call of a kogo.http
	// handle that got no answer, refused or timed out before any status
	// came: its service's host, and why. One Go refuses to send, as
	// for a header it cannot carry, is not told.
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

// A Handle is a type of an environment's property that knows its
// call: For gives a copy of it, of its own type, bound to that call.
type Handle interface{ For(Call) any }

// For is env as c sees it: a copy, each handle that is a property of
// it, or of a data class it holds, bound to c. What main made is not
// changed.
func For[Env any](env Env, c Call) Env {
	properties(reflect.ValueOf(&env).Elem(), "", func(v reflect.Value, _ string) {
		h, ok := v.Interface().(Handle)
		switch {
		case !ok:
		case v.Kind() != reflect.Pointer:
			v.Set(reflect.ValueOf(h.For(c)))
		case !v.IsNil(): // a nullable property's
			bound := reflect.New(v.Type().Elem())
			bound.Elem().Set(reflect.ValueOf(h.For(c)))
			v.Set(bound)
		}
	})
	return env
}

// CheckHandles panics where env holds a handle that For does not
// reach, as in a list: its calls out would know no deadline and its
// lines no request. What serves an environment asks at its start.
func CheckHandles(env any) {
	properties(reflect.ValueOf(env), "", func(v reflect.Value, name string) {
		if _, ok := v.Interface().(Handle); ok {
			return
		}
		Each(v, func(x any) bool {
			if _, ok := x.(Handle); ok {
				panic(fmt.Sprintf("the environment %T holds a handle, %T, inside its property %s, where it cannot be told which call it serves: make each handle a property of the environment, or of a data class that is one", env, x, name))
			}
			return false
		})
	})
}

// properties calls see with each property of v, and of each data class
// that is one, that is a handle or no data class, and with its name.
func properties(v reflect.Value, name string, see func(v reflect.Value, name string)) {
	if v.Kind() != reflect.Struct || v.Type().Implements(reflect.TypeFor[Handle]()) {
		see(v, name)
		return
	}
	for i := range v.NumField() {
		if f := v.Type().Field(i); f.IsExported() {
			properties(v.Field(i), strings.TrimPrefix(name+"."+cmp.Or(f.Tag.Get("kogo"), f.Name), "."), see)
		}
	}
}

// Each calls see with v and each value it holds, in a list, a set, a
// map, a nullable or a data class, but for what a value holds of which
// see gives true. A null is not seen.
func Each(v reflect.Value, see func(any) bool) { each(v, see, map[uintptr]bool{}) }

// each is Each, past the pointers in seen, which a cycle of pointers
// would otherwise follow for ever.
func each(v reflect.Value, see func(any) bool, seen map[uintptr]bool) {
	if !v.IsValid() || (v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface) && v.IsNil() || see(v.Interface()) {
		return
	}
	if h, ok := v.Interface().(interface{ Keys() reflect.Value }); ok { // a Set's elements, a Map's entries
		each(h.Keys(), see, seen)
		return
	}
	switch v.Kind() {
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			each(v.Index(i), see, seen)
		}
	case reflect.Pointer:
		if !seen[v.Pointer()] {
			seen[v.Pointer()] = true
			each(v.Elem(), see, seen)
		}
	case reflect.Interface:
		each(v.Elem(), see, seen)
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				each(v.Field(i), see, seen)
			}
		}
	}
}
