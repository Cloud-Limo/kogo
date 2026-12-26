package kogo

// DEV-2225, item 6: what of a newId can be foretold.

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestAttackNewId(t *testing.T) {
	const n = 200000
	ids := make([]Uuid, n)
	start := time.Now().UnixMilli()
	for i := range ids {
		ids[i] = ownId()
	}
	end := time.Now().UnixMilli()
	ones := make([]int, 64)
	sameMs, nextByOne := 0, 0
	seen := map[[8]byte]bool{}
	for i, u := range ids {
		ms := int64(binary.BigEndian.Uint64(u[:8]) >> 16)
		if u[6]>>4 != 7 || u[8]>>6 != 2 || ms < start || ms > end+n/2048 { // a full millisecond borrows the next
			t.Fatalf("%s is no version 7 id of now", u)
		}
		tail := binary.BigEndian.Uint64(u[8:])
		for b := range 64 {
			ones[b] += int(tail >> b & 1)
		}
		if seen[[8]byte(u[8:])] {
			t.Fatalf("a random half seen twice: %s", u)
		}
		seen[[8]byte(u[8:])] = true
		if i > 0 {
			a, b := binary.BigEndian.Uint64(ids[i-1][:8]), binary.BigEndian.Uint64(u[:8])
			if b <= a {
				t.Fatalf("%s does not sort after %s", u, ids[i-1])
			}
			if a>>16 == b>>16 {
				sameMs++
				if b-a == 1 {
					nextByOne++
				}
			}
		}
	}
	// Each of the 62 random bits is set in about half the ids.
	random := 0
	for b, c := range ones {
		if b >= 62 {
			continue // the variant's two bits
		}
		if c > n/2-2000 && c < n/2+2000 {
			random++
		}
	}
	t.Logf("%d ids: each version 7, sorted; %d of 62 bits of the last half are even; of %d pairs made in one millisecond, %d differ in their first half by one", n, random, sameMs, nextByOne)
	if random != 62 {
		t.Errorf("FAULT: the random half is not even")
	}
	t.Logf("what can be foretold: the first 60 bits (the millisecond, and a count that goes up by one within it). What cannot: 62 bits from the system's source, a new draw for each id")
}
