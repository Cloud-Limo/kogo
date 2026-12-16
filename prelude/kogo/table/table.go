// Package table is the Go behind Kogo's package kogo.table, in
// prelude/table.kg: three handles of state that changes. Each holds a
// pointer, so two copies of one are one handle, and none takes a lock:
// the checker keeps each to the request that made it (spec.md 7.2).
package table

import (
	"reflect"
	"unsafe"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// A Table keeps its entries in the order their keys were first put.
// K is any in Go, since a Kogo type parameter is any, so a Go map
// cannot be keyed by K itself. A key is read through a pointer as the
// Go type of its layout, so none is boxed. A data class key is
// emitted to the Keyed_ funs, with K written as its Go type, which
// Go's own map keys. table-key lets in only a String, an Int, a Long,
// a Uuid, an enum or such a data class, but it does not see a Table a
// generic fun makes for itself keyed by its type parameter: a key of
// another kind reaches table() unchecked, and panics there.
type Table[K, V any] struct{ *entries[K, V] }

type entries[K, V any] struct {
	at     index
	keys   []K
	values []V
}

// An index holds each key's place in one map, as kind says.
type index struct {
	kind    reflect.Kind // Int32, Int64, String or Array (a Uuid)
	longs   map[int64]int
	strings map[string]int
	uuids   map[kogo.Uuid]int
	typed   any // a data class's map[K]int, nil while small, which only Keyed_ funs read
}

func Table_fun[K, V any]() Table[K, V] {
	t := reflect.TypeFor[K]()
	x := index{kind: t.Kind()}
	switch {
	case x.kind == reflect.Int32 || x.kind == reflect.Int64:
		x.longs = map[int64]int{}
	case x.kind == reflect.String:
		x.strings = map[string]int{}
	case t == reflect.TypeFor[kogo.Uuid]():
		x.uuids = map[kogo.Uuid]int{}
	default:
		panic("a Table's key is a String, an Int, a Long, a Uuid, an enum, or a data class where the Table's type names it, and " + t.String() + " is none (table-key)")
	}
	return Table[K, V]{&entries[K, V]{at: x}}
}

// find is the place of the key at p, or -1 if it has not been put:
// each map holds a place plus one, so that a key not there reads as 0.
func (x *index) find(p unsafe.Pointer) int {
	switch x.kind {
	case reflect.Int32:
		return x.longs[int64(*(*int32)(p))] - 1
	case reflect.Int64:
		return x.longs[*(*int64)(p)] - 1
	case reflect.String:
		return x.strings[*(*string)(p)] - 1
	}
	return x.uuids[*(*kogo.Uuid)(p)] - 1
}

// add puts the key at p at place i.
func (x *index) add(p unsafe.Pointer, i int) {
	switch x.kind {
	case reflect.Int32:
		x.longs[int64(*(*int32)(p))] = i + 1
	case reflect.Int64:
		x.longs[*(*int64)(p)] = i + 1
	case reflect.String:
		x.strings[*(*string)(p)] = i + 1
	default:
		x.uuids[*(*kogo.Uuid)(p)] = i + 1
	}
}

// Table_Get is inlined, so the pointer it answers can stay on its
// caller's stack: keep it under Go's budget (go build -gcflags=-m).
func Table_Get[K, V any](this Table[K, V], key K) *V {
	if i := this.at.find(unsafe.Pointer(&key)); i >= 0 {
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
	if i := this.at.find(unsafe.Pointer(&key)); i >= 0 {
		this.values[i] = value
	} else {
		this.at.add(unsafe.Pointer(&key), len(this.keys))
		this.keys = append(this.keys, key)
		this.values = append(this.values, value)
	}
	return rt.Unit{}
}

// Table_GetOrPut answers key's value, or, where it has none or null,
// puts what made gives and answers that, as Kotlin's getOrPut does:
// made runs once a key is found absent, so a put of its own to the key
// is overwritten.
func Table_GetOrPut[K, V any](this Table[K, V], key K, made func() V) V {
	if i := this.at.find(unsafe.Pointer(&key)); i >= 0 && !null(this.values[i]) {
		return this.values[i]
	}
	v := made()
	Table_Put(this, key, v)
	return v
}

// null tells whether v is a null of a nullable V, which Go writes as a
// pointer; a V of any other kind is never null.
func null[V any](v V) bool {
	return reflect.TypeFor[V]().Kind() == reflect.Pointer && *(*unsafe.Pointer)(unsafe.Pointer(&v)) == nil
}

// Keyed_fun is table() where the emitter knows the key is a data
// class, as are Keyed_Get, Keyed_Put and Keyed_GetOrPut get, put and
// getOrPut; toMap reads no map. Most such tables keep a few keys, so
// one holds a nil map and finds a key by == among the small keys or
// fewer it holds; the put of one more key makes the map.
func Keyed_fun[K comparable, V any]() Table[K, V] {
	return Table[K, V]{&entries[K, V]{at: index{kind: reflect.Struct, typed: map[K]int(nil)}}}
}

// small is how many keys a table under a data class key holds before
// it makes its map.
const small = 8

// Keyed_Get is inlined, as Table_Get is, so its scan is written out
// here and not called: any call stops Go inlining it, and its rt.Ptr
// then goes to the heap. A nil map's m[key] - 1 is -1 for every key,
// and the keys differ, so the scan replaces at most that miss. *&key
// is key, but written so Go keeps it whole in memory and the map
// hashes it in place: with a plain key Go splits it into its fields
// and stores it again first, and a lookup in a large table took 39 ns
// against 21 (Go 1.27.5). Check both with go build -gcflags=-m and a
// benchmark.
func Keyed_Get[K comparable, V any](this Table[K, V], key K) *V {
	m := this.at.typed.(map[K]int)
	i := m[key] - 1
	if m == nil {
		for j := range this.keys {
			if this.keys[j] == *&key {
				i = j
			}
		}
	}
	if i >= 0 {
		return rt.Ptr(this.values[i])
	}
	return nil
}

// keyed is the place of key in a table under a data class key, or -1.
func keyed[K comparable, V any](this Table[K, V], key K) int {
	m := this.at.typed.(map[K]int)
	if m != nil {
		return m[key] - 1
	}
	for i, k := range this.keys {
		if k == key {
			return i
		}
	}
	return -1
}

func Keyed_Put[K comparable, V any](this Table[K, V], key K, value V) rt.Unit {
	if i := keyed(this, key); i >= 0 {
		this.values[i] = value
		return rt.Unit{}
	}
	m := this.at.typed.(map[K]int)
	if m == nil && len(this.keys) == small {
		m = map[K]int{}
		for i, k := range this.keys {
			m[k] = i + 1
		}
		this.at.typed = m
	}
	if m != nil {
		m[key] = len(this.keys) + 1
	}
	this.keys = append(this.keys, key)
	this.values = append(this.values, value)
	return rt.Unit{}
}

func Keyed_GetOrPut[K comparable, V any](this Table[K, V], key K, made func() V) V {
	if i := keyed(this, key); i >= 0 && !null(this.values[i]) {
		return this.values[i]
	}
	v := made()
	Keyed_Put(this, key, v)
	return v
}

// A Pile keeps its elements in the order added.
type Pile[T any] struct{ elements *[]T }

func Pile_fun[T any]() Pile[T] { return Pile[T]{new([]T)} }

func Pile_ToList[T any](this Pile[T]) kogo.List[T] {
	return append(kogo.List[T]{}, *this.elements...)
}

func Pile_Size[T any](this Pile[T]) int32 { return int32(len(*this.elements)) }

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
