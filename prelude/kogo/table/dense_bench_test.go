package table

// Scratch for DEV-1837: what one lookup costs under each key, on
// tables the size of the checker's, against a slice under a dense Int.

import (
	"fmt"
	"testing"
)

type qual struct {
	_    struct{} `kogo:"Qual"`
	Pkg  string
	Name string
}
type node struct {
	_      struct{} `kogo:"Node"`
	File   int32
	Offset int32
	Kind   string
}

var kinds = []string{"Call", "Ident", "Select", "Lambda", "Binary", "Literal", "If", "When"}

const nq, nn = 4000, 150000

func BenchmarkLookup(b *testing.B) {
	qs := make([]qual, nq)
	tq := Keyed_fun[qual, int]()
	for i := range qs {
		qs[i] = qual{Pkg: fmt.Sprintf("app/pkg%d", i%40), Name: fmt.Sprintf("Type%d", i)}
		Keyed_Put(tq, qs[i], i)
	}
	ns := make([]node, nn)
	tn := Keyed_fun[node, int]()
	tl := Table_fun[int64, int]()
	ts := Table_fun[string, int]()
	dense := make([]int, nn)
	for i := range ns {
		ns[i] = node{File: int32(i % 300), Offset: int32(i * 7), Kind: kinds[i%len(kinds)]}
		Keyed_Put(tn, ns[i], i)
		Table_Put(tl, int64(ns[i].File)<<40|int64(ns[i].Offset)<<8|int64(i%len(kinds)), i)
		dense[i] = i
	}
	ss := make([]string, nq)
	for i := range ss {
		ss[i] = qs[i].Pkg + "." + qs[i].Name
		Table_Put(ts, ss[i], i)
	}
	sum := 0
	b.Run("Qual", func(b *testing.B) {
		for i := range b.N {
			sum += *Keyed_Get(tq, qs[(i*7919)%nq])
		}
	})
	b.Run("String", func(b *testing.B) {
		for i := range b.N {
			sum += *Table_Get(ts, ss[(i*7919)%nq])
		}
	})
	b.Run("Node", func(b *testing.B) {
		for i := range b.N {
			sum += *Keyed_Get(tn, ns[(i*7919)%nn])
		}
	})
	b.Run("Long", func(b *testing.B) {
		for i := range b.N {
			j := (i * 7919) % nn
			sum += *Table_Get(tl, int64(ns[j].File)<<40|int64(ns[j].Offset)<<8|int64(j%len(kinds)))
		}
	})
	b.Run("dense", func(b *testing.B) {
		for i := range b.N {
			sum += dense[(i*7919)%nn]
		}
	})
	b.Run("newQualTable+3puts", func(b *testing.B) {
		for i := range b.N {
			t := Keyed_fun[qual, bool]()
			for k := range 3 {
				Keyed_Put(t, qs[(i+k)%nq], true)
			}
		}
	})
	_ = sum
}
