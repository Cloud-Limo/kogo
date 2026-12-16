//go:build smalltable

package table

import (
	"reflect"

	"github.com/Cloud-Limo/kogo/rt"
)

// Scratch for DEV-1837, not for main: a table under a data class key
// holds no map till its ninth key, and finds a key among eight by ==.
func Keyed_fun[K comparable, V any]() Table[K, V] {
	return Table[K, V]{&entries[K, V]{at: index{kind: reflect.Struct}}}
}

func keyedFind[K comparable, V any](this Table[K, V], key K) int {
	if this.at.typed == nil {
		for i, k := range this.keys {
			if k == key {
				return i
			}
		}
		return -1
	}
	return this.at.typed.(map[K]int)[key] - 1
}

func Keyed_Get[K comparable, V any](this Table[K, V], key K) *V {
	if i := keyedFind(this, key); i >= 0 {
		if getRef {
			return &this.values[i]
		}
		return rt.Ptr(this.values[i])
	}
	return nil
}

func Keyed_Put[K comparable, V any](this Table[K, V], key K, value V) rt.Unit {
	if i := keyedFind(this, key); i >= 0 {
		this.values[i] = value
		return rt.Unit{}
	}
	if this.at.typed != nil {
		this.at.typed.(map[K]int)[key] = len(this.keys) + 1
	} else if len(this.keys) == 8 {
		m := make(map[K]int, 16)
		for i, k := range this.keys {
			m[k] = i + 1
		}
		m[key] = len(this.keys) + 1
		this.at.typed = m
	}
	this.keys = append(this.keys, key)
	this.values = append(this.values, value)
	return rt.Unit{}
}

func Keyed_GetOrPut[K comparable, V any](this Table[K, V], key K, made func() V) V {
	if i := keyedFind(this, key); i >= 0 && !null(this.values[i]) {
		return this.values[i]
	}
	v := made()
	Keyed_Put(this, key, v)
	return v
}
