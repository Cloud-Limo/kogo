package text

// DEV-2225, item 6: a token's and a code's characters are drawn
// evenly.

import (
	"testing"
)

// chi is the chi-squared statistic of counts against an even draw.
func chi(counts []int, total int) float64 {
	expected := float64(total) / float64(len(counts))
	sum := 0.0
	for _, c := range counts {
		d := float64(c) - expected
		sum += d * d / expected
	}
	return sum
}

func TestAttackEvenDraw(t *testing.T) {
	const n = 6_200_000
	letters, pairs := make([]int, 128), make([]int, 62*62)
	index := map[byte]int{}
	s := RandomString(n)
	for i := 0; i < n; i++ {
		letters[s[i]]++
		if _, ok := index[s[i]]; !ok {
			index[s[i]] = len(index)
		}
	}
	for i := 0; i+1 < n; i += 2 {
		pairs[index[s[i]]*62+index[s[i+1]]]++
	}
	var counts []int
	for _, c := range letters {
		if c > 0 {
			counts = append(counts, c)
		}
	}
	// 61 degrees of freedom: 99.9% of even draws are under 100.9; 3,843: under 4,118.
	x, x2 := chi(counts, n), chi(pairs, n/2)
	t.Logf("randomString: %d letters and digits seen, chi-squared %.1f over them (under 100.9 for an even draw, 999 in 1,000), %.1f over pairs (under 4,118)", len(counts), x, x2)
	if len(counts) != 62 || x > 100.9 || x2 > 4118 {
		t.Errorf("FAULT: randomString is not even")
	}
	d := RandomDigits(n)
	digits, dpairs := make([]int, 10), make([]int, 100)
	for i := 0; i < n; i++ {
		digits[d[i]-'0']++
	}
	for i := 0; i+1 < n; i += 2 {
		dpairs[int(d[i]-'0')*10+int(d[i+1]-'0')]++
	}
	// 9 degrees: under 27.9; 99: under 148.2.
	y, y2 := chi(digits, n), chi(dpairs, n/2)
	t.Logf("randomDigits: chi-squared %.1f over the ten digits (under 27.9), %.1f over pairs (under 148.2)", y, y2)
	if y > 27.9 || y2 > 148.2 {
		t.Errorf("FAULT: randomDigits is not even")
	}
}
