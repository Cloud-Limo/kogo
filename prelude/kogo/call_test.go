package kogo

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Cloud-Limo/kogo/rt"
)

// A line is a handle that keeps the names of its call.
type line struct{ names string }

func (l line) For(c Call) any { return line{fmt.Sprint(c.Log...)} }

type lines struct {
	_     struct{} `kogo:"Lines"`
	Own   line     `kogo:"own"`
	Maybe *line    `kogo:"maybe"`
	None  *line    `kogo:"none"`
	In    struct {
		Own line `kogo:"own"`
	} `kogo:"in"`
	Other any `kogo:"other"`
}

// A handle that is a property of the environment, nullable or not, or
// of a data class that is one, is bound in a copy, and main's is as it
// was. One held anywhere else is refused, with the property's name.
func TestFor(t *testing.T) {
	env := lines{Maybe: &line{}}
	CheckHandles(env)
	got := For(env, Call{Log: []any{"r1"}})
	if got.Own.names != "r1" || got.Maybe.names != "r1" || got.None != nil || got.In.Own.names != "r1" || env.Maybe.names != "" {
		t.Errorf("bound: %+v, %+v; main's is %+v", got, got.Maybe, env.Maybe)
	}
	for _, other := range []any{List[line]{{}}, MapOf(Pair[string, line]{First: "a"}), List[any]{Either_Right[line]{}}, &env.In} {
		func() {
			defer func() {
				if p := fmt.Sprint(recover()); !strings.Contains(p, "kogo.line, inside its property in.other,") {
					t.Errorf("%s: %s", rt.ToString(other), p)
				}
			}()
			CheckHandles(struct {
				In lines `kogo:"in"`
			}{lines{Other: other}})
		}()
	}
}
