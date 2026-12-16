package check

import (
	"unsafe"

	"github.com/Cloud-Limo/kogo/prelude/kogo/table"
)

// Scratch for DEV-1837: Node's tables keyed as a Long would key them.
// A kind is a string literal, so its data pointer names it.
func packNode(n Node) table.Packed {
	return table.Packed{A: uint64(uint32(n.File))<<32 | uint64(uint32(n.Offset)), B: uint64(uintptr(unsafe.Pointer(unsafe.StringData(n.Kind))))}
}
func nodefun[V any]() table.Table[Node, V] { return table.Packed_fun[Node, V]() }
func nodeGet[V any](t table.Table[Node, V], k Node) *V { return table.Packed_Get(t, packNode(k)) }
func nodePut[V any](t table.Table[Node, V], k Node, v V) struct{} {
	table.Packed_Put(t, k, packNode(k), v)
	return struct{}{}
}
func nodeGetOrPut[V any](t table.Table[Node, V], k Node, made func() V) V {
	return table.Packed_GetOrPut(t, k, packNode(k), made)
}
