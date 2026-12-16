//go:build !countops

package table

func count[K any](op string) {}

func OpCounts() map[string]int { return nil }
