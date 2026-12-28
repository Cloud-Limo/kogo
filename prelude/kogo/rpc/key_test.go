package rpc

import (
	"fmt"
	"testing"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
)

type Halt struct {
	_      struct{} `kogo:"Halt"`
	Mobile string   `kogo:"mobile"`
}

type Leg struct {
	_     struct{} `kogo:"Leg"`
	Hours string   `kogo:"hours"`
	Stops []Halt   `kogo:"stops"`
}

// A Trip's refusal names its own key, so that a test picks it.
type Trip struct {
	_     struct{}       `kogo:"Trip"`
	Key   *string        `kogo:"key"`
	Leg   *Leg           `kogo:"leg"`
	Stops []Halt         `kogo:"stops"`
	Photo kogo.ByteArray `kogo:"photo"`
}

func keyed(_ kogo.Db, _ env, _ Request, t Trip) kogo.Either[Refused, string] {
	return kogo.Either_Left[Refused]{Value: Refused{Words: "no", Field: t.Key}}
}

// A test's call of an operation that refuses naming a key passes
// where the key is a path of the input, or there is none, and fails
// otherwise, saying which key, which input and, where one property
// has the key's last name, its path.
func TestCallChecksKey(t *testing.T) {
	row := UnservedRow[Trip, string](NewUnserved([]Operation[env]{Db("keyed", keyed)}, nil), "desk", "keyed")
	two := []Halt{{Mobile: "1"}, {Mobile: "2"}}
	key := func(k string) *string { return &k }
	fault := func(k string) string {
		return "keyed refused naming " + k + ", a key Trip has not: name the box by its path in the input"
	}
	for _, c := range []struct {
		trip Trip
		want string
	}{
		{Trip{Key: key("leg.hours"), Leg: &Leg{}}, "refused"},
		{Trip{Key: key("leg.stops[3].mobile")}, "refused"}, // no leg, so no list to be within
		{Trip{Key: key("stops[1].mobile"), Stops: two}, "refused"},
		{Trip{}, "refused"},
		{Trip{Key: key("hours"), Leg: &Leg{}}, fault("hours") + ", as leg.hours"},
		{Trip{Key: key("key[0]")}, fault("key[0]") + ", as key"},
		{Trip{Key: key("photo[0]"), Photo: kogo.ByteArray{1}}, fault("photo[0]") + ", as photo"}, // bytes are no list
		{Trip{Key: key("stops[2].mobile"), Stops: two}, fault("stops[2].mobile")},
		{Trip{Key: key("leg.stops[x]"), Leg: &Leg{}}, fault("leg.stops[x]")}, // two lists are named stops, so no path is offered.
		{Trip{Key: key("stops[-1]"), Stops: two}, fault("stops[-1]")},
		{Trip{Key: key("stops[01]"), Stops: two}, fault("stops[01]")},
		{Trip{Key: key("stops[1"), Stops: two}, fault("stops[1")},
		{Trip{Key: key("stops[1]xmobile"), Stops: two}, fault("stops[1]xmobile")},
		{Trip{Key: key("leg.")}, fault("leg.")},
	} {
		got := func() (got any) {
			defer func() {
				if p := recover(); p != nil {
					got = p
				}
			}()
			if CallRow(kogo.Db{}, env{}, NewRequest("192.0.2.1:1"), row, c.trip).Refused {
				return "refused"
			}
			return "answered"
		}()
		if fmt.Sprint(got) != c.want {
			t.Errorf("a refusal naming %q gives %q, want %q", ptr(c.trip.Key), got, c.want)
		}
	}
}

func ptr(s *string) string {
	if s == nil {
		return "null"
	}
	return *s
}
