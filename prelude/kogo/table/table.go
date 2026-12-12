// Package table is the Go behind Kogo's package kogo.table, in
// prelude/table.kg: three handles of state that changes. Each holds a
// pointer, so two copies of one are one handle, and none takes a lock:
// the checker keeps each to the request that made it (spec.md 7.2).
package table

import (
	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// A Table keeps its entries in the order their keys were first put.
// Its keys are kept as any, since a Kogo type parameter is any in Go;
// the checker lets in only keys Go hashes (prelude/table.kg).
type Table[K, V any] struct{ *entries[K, V] }

type entries[K, V any] struct {
	at     map[any]int
	keys   []K
	values []V
}

func Table_fun[K, V any]() Table[K, V] { return Table[K, V]{&entries[K, V]{at: map[any]int{}}} }

func Table_Get[K, V any](this Table[K, V], key K) *V {
	if i, ok := this.at[key]; ok {
		return rt.Ptr(this.values[i])
	}
	return nil
}

func Table_ToMap[K, V any](this Table[K, V]) kogo.Map[K, V] {
	pairs := make([]kogo.Pair[K, V], len(this.keys))
	for i, k := range this.keys {
		pairs[i] = kogo.Pair[K, V]{First: k, Second: this.values[i]}
	}
	return kogo.MapOf(pairs...)
}

func Table_Put[K, V any](this Table[K, V], key K, value V) rt.Unit {
	if i, ok := this.at[key]; ok {
		this.values[i] = value
	} else {
		this.at[key] = len(this.keys)
		this.keys = append(this.keys, key)
		this.values = append(this.values, value)
	}
	return rt.Unit{}
}

// A Pile keeps its elements in the order added.
type Pile[T any] struct{ elements *[]T }

func Pile_fun[T any]() Pile[T] { return Pile[T]{new([]T)} }

func Pile_ToList[T any](this Pile[T]) kogo.List[T] {
	return append(kogo.List[T]{}, *this.elements...)
}

func Pile_Add[T any](this Pile[T], element T) rt.Unit {
	*this.elements = append(*this.elements, element)
	return rt.Unit{}
}

// A Cell holds one value.
type Cell[T any] struct{ value *T }

func Cell_fun[T any](value T) Cell[T] { return Cell[T]{&value} }

func Cell_Get[T any](this Cell[T]) T { return *this.value }

func Cell_Set[T any](this Cell[T], value T) rt.Unit {
	*this.value = value
	return rt.Unit{}
}
