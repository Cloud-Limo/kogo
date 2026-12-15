package table

import (
	"testing"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
)

type state string // an enum, as the emitter writes one

// Each kind of key table-key lets in is found again, and a key put
// anew allocates nothing of its own: only the map and slices grow.
func TestTableKeys(t *testing.T) {
	check(t, []int32{-1, 1 << 20, -1 << 31}, 1)
	check(t, []int64{-1, 1 << 40, 1 << 20}, 1<<40+1)
	check(t, []string{"", "a", "ab"}, "b")
	check(t, []state{"open", "shut"}, "")
	check(t, []kogo.Uuid{{1}, {2}, {}}, kogo.Uuid{3})
	allocs := testing.AllocsPerRun(5, func() {
		longs := Table_fun[int64, int]()
		for i := range 1000 {
			Table_Put(longs, int64(i)+1000, i)
		}
	})
	if allocs > 100 {
		t.Errorf("putting 1000 Long keys made %v allocations, want under 100", allocs)
	}
}

func check[K comparable](t *testing.T, keys []K, absent K) {
	tb := Table_fun[K, int]()
	for i, k := range keys {
		Table_Put(tb, k, i)
	}
	for i, k := range keys {
		if v := Table_Get(tb, k); v == nil || *v != i {
			t.Errorf("%T: key %v got %v, want %d", k, k, v, i)
		}
	}
	if v := Table_Get(tb, absent); v != nil {
		t.Errorf("%T: key %v, never put, got %v", absent, absent, *v)
	}
}
