//go:build !smalltable

package table

import (
	"reflect"

	"github.com/Cloud-Limo/kogo/rt"
)

// Keyed_fun is table() where the emitter knows the key is a data
// class, as are Keyed_Get, Keyed_Put and Keyed_GetOrPut get, put and
// getOrPut; toMap reads no map.
func Keyed_fun[K comparable, V any]() Table[K, V] {
	return Table[K, V]{&entries[K, V]{at: index{kind: reflect.Struct, typed: map[K]int{}}}}
}

func Keyed_Get[K comparable, V any](this Table[K, V], key K) *V {
	if i := this.at.typed.(map[K]int)[key] - 1; i >= 0 {
		return rt.Ptr(this.values[i])
	}
	return nil
}

func Keyed_Put[K comparable, V any](this Table[K, V], key K, value V) rt.Unit {
	m := this.at.typed.(map[K]int)
	if i := m[key] - 1; i >= 0 {
		this.values[i] = value
	} else {
		m[key] = len(this.keys) + 1
		this.keys = append(this.keys, key)
		this.values = append(this.values, value)
	}
	return rt.Unit{}
}

func Keyed_GetOrPut[K comparable, V any](this Table[K, V], key K, made func() V) V {
	if i := this.at.typed.(map[K]int)[key] - 1; i >= 0 && !null(this.values[i]) {
		return this.values[i]
	}
	v := made()
	Keyed_Put(this, key, v)
	return v
}

