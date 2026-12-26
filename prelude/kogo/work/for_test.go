package work

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// A courier is a handle that keeps the call it was made for.
type courier struct{ kogo.Call }

func (courier) For(c kogo.Call) any { return courier{c} }

// act's handles name its queue and row, and end with its claim's
// lease, less what record needs; prepare's and record's name them too
// and have no end but their own.
func TestHandlesServeTheirRow(t *testing.T) {
	e := bookCourier(3)
	seen := map[string]kogo.Call{}
	act, prepare, record := e.Act, e.Prepare, e.Record
	e.Act = func(v env, l label) Act[string] { seen["act"] = v.Courier.Call; return act(v, l) }
	e.Prepare = func(tx kogo.Tx, v env, row dispatch) kogo.Either[string, label] {
		seen["prepare"] = v.Courier.Call
		return prepare(tx, v, row)
	}
	e.Record = func(tx kogo.Tx, v env, row dispatch, r string) kogo.Either[string, rt.Unit] {
		seen["record"] = v.Courier.Call
		return record(tx, v, row, r)
	}
	s := open(t, 3, e.Queue())
	s.parcel(1, "1 High St", true)
	start := time.Now()
	s.want("outcome", s.at(0, "bookCourier"), Outcome_Done)
	for step, c := range seen {
		s.want(step+" names", fmt.Sprint(c.Log), fmt.Sprint([]any{"queue", "bookCourier", "id", id(1)}))
	}
	if by := seen["act"].By.Sub(start); len(seen) != 3 || by < Lease-10*time.Second || by > Lease-5*time.Second {
		t.Errorf("act's calls end %v after its claim, want 10 seconds before its lease, %v", by, Lease)
	}
	s.want("prepare and record have no end", seen["prepare"].By.IsZero() && seen["record"].By.IsZero(), true)
	s.want("main's handle is as it was", s.r.Env.Courier.Log == nil, true)
	defer func() {
		s.want("a list of handles is refused", strings.Contains(fmt.Sprint(recover()), "holds a handle, work.courier,"), true)
	}()
	(&Runner[kogo.List[courier]]{Env: kogo.List[courier]{{}}, Wait: Sleep}).Run(ctx)
}
