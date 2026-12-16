//go:build countops

package table

import "reflect"

// Scratch for DEV-1837: counts each table operation by its key's type.
var opCounts = map[string]int{}

func count[K any](op string) { opCounts[op+" "+reflect.TypeFor[K]().Name()]++ }

func OpCounts() map[string]int { return opCounts }
