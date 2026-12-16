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

// pos is a data class key, as the emitter writes one: its table is
// made by Keyed_fun.
type pos struct {
	_      struct{} `kogo:"Pos"`
	Line   int32    `kogo:"line"`
	Column string   `kogo:"column"`
}

// A table under a data class key answers every operation the same,
// order included, at each size from empty to past the ninth key, where
// it makes its map: each key is put, put again, made null and filled
// by getOrPut, against a plain list of what it should hold.
func TestKeyedSizes(t *testing.T) {
	key := func(i int) pos { return pos{Line: int32(i % 3), Column: string(rune('a' + i))} }
	val := func(v int) *int { return &v }
	tb := Keyed_fun[pos, *int]()
	var want []kogo.Pair[pos, *int]
	for n := 0; n <= 2*small+1; n++ {
		same := func(when string) {
			t.Helper()
			entries := kogo.Map_Entries(Table_ToMap(tb))
			if len(entries) != len(want) {
				t.Fatalf("%d keys, %s: toMap has %d entries, want %d", n, when, len(entries), len(want))
			}
			for i, w := range want {
				e := entries[i]
				if e.First != w.First || (e.Second == nil) != (w.Second == nil) || e.Second != nil && *e.Second != *w.Second {
					t.Fatalf("%d keys, %s: toMap's entry %d is %v, want %v", n, when, i, e, w)
				}
				v := Keyed_Get(tb, w.First)
				if v == nil || (*v == nil) != (w.Second == nil) || *v != nil && **v != *w.Second {
					t.Fatalf("%d keys, %s: get(%v) is %v, want %v", n, when, w.First, v, w.Second)
				}
			}
			if v := Keyed_Get(tb, key(n)); v != nil {
				t.Fatalf("%d keys, %s: get(%v), never put, is %v", n, when, key(n), v)
			}
		}
		same("as put")
		if n > 0 {
			k := n / 2 // a key in the middle is put again, then made null
			Keyed_Put(tb, want[k].First, val(100+n))
			want[k].Second = val(100 + n)
			same("put again")
			if got := Keyed_GetOrPut(tb, want[k].First, func() *int { t.Fatal("made ran for a key it holds"); return nil }); *got != 100+n {
				t.Fatalf("%d keys: getOrPut of a key held is %d, want %d", n, *got, 100+n)
			}
			Keyed_Put(tb, want[k].First, nil)
			want[k].Second = nil
			same("put null")
			if got := Keyed_GetOrPut(tb, want[k].First, func() *int { return val(200 + n) }); *got != 200+n {
				t.Fatalf("%d keys: getOrPut of a null is %d, want %d", n, *got, 200+n)
			}
			want[k].Second = val(200 + n)
			same("null filled")
		}
		if n%2 == 0 { // a new key, by put or by getOrPut in turn
			Keyed_Put(tb, key(n), val(n))
		} else if got := Keyed_GetOrPut(tb, key(n), func() *int { return val(n) }); *got != n {
			t.Fatalf("%d keys: getOrPut of a new key is %d, want %d", n, *got, n)
		}
		want = append(want, kogo.Pair[pos, *int]{First: key(n), Second: val(n)})
	}
	if tb.at.typed.(map[pos]int) == nil {
		t.Errorf("%d keys and no map", len(want))
	}
}
