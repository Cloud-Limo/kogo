package command

import (
	"fmt"
	"testing"
)

// A probe of DEV-2226: what Run makes of odd flags. It prints, and
// asserts nothing.
func TestDev2226Probe(t *testing.T) {
	base := []string{"every", "--on", "true", "--count", "1", "--big", "2", "--ratio", "0.5", "--name", "n",
		"--id", "00000000-0000-0000-0000-000000000001", "--day", "2026-11-30", "--at", "10:30", "--kind", "small"}
	with := func(kv ...string) []string {
		out := append([]string{}, base...)
		for i := 0; i < len(kv); i += 2 {
			found := false
			for j := 1; j < len(out); j += 2 {
				if out[j] == kv[i] {
					out[j+1], found = kv[i+1], true
				}
			}
			if !found {
				out = append(out, kv[i], kv[i+1])
			}
		}
		return out
	}
	for _, c := range [][]string{
		with("--count", " 1"), with("--count", "1 "), with("--count", "\n1\n"), with("--count", "1e0"), with("--count", "1.0"), with("--count", "-0"),
		with("--count", "+1"), with("--count", "01"), with("--count", "0x10"), with("--count", "2147483648"), with("--count", "１"),
		with("--count", "1 2"), with("--count", "[1]"), with("--count", "\"1\""), with("--count", "null"), with("--count", ""),
		with("--big", "9007199254740993"), with("--big", "9007199254740991"), with("--big", "-9007199254740992"), with("--big", "1_000"),
		with("--ratio", "1e999"), with("--ratio", "NaN"), with("--ratio", "-0"), with("--ratio", "1e-999"), with("--ratio", "0.1e1"), with("--ratio", ".5"),
		with("--ratio", "1."), with("--ratio", "Infinity"), with("--ratio", "0.30000000000000004"),
		with("--on", "TRUE"), with("--on", "1"), with("--on", " true "), with("--on", "\"true\""), with("--on", "yes"), with("--on", ""),
		with("--name", ""), with("--name", "--count"), with("--name", "a\x00b"), with("--name", "a\xffb"), with("--name", "true"), with("--name", "null"),
		with("--note", "null"), with("--note", ""), with("--limit", "null"), with("--limit", ""), with("--limit", "3"),
		with("--id", "00000000-0000-0000-0000-00000000000G"), with("--id", "{00000000-0000-0000-0000-000000000001}"), with("--id", "00000000000000000000000000000001"),
		with("--id", "00000000-0000-0000-0000-00000000000A"), with("--id", "urn:uuid:00000000-0000-0000-0000-000000000001"),
		with("--day", "2026-02-30"), with("--day", "2026-2-3"), with("--day", "+2026-11-30"), with("--day", "2026-11-30T00:00"), with("--day", "10000-01-01"), with("--day", "0000-01-01"),
		with("--at", "24:00"), with("--at", "10:30:60"), with("--at", "1:30"), with("--at", "10:30:00.123456789"),
		with("--kind", "Small"), with("--kind", "small "), with("--kind", ""),
		append(with(), "--count", "2"), append(with(), "--Count", "2"), append(with(), "--count"), append(with(), "extra"), append(with(), "--", "x"),
		append(with(), "--Every", "x"), append(with(), "--_", "x"), append(with(), "--count=2", "x"), append(with(), "-count", "2"), append(with(), "---count", "2"),
		append([]string{"every", "none"}, base[1:]...), {"none", "--x", "1"}, {"none", ""}, {"none", "none"}, {"", "x"}, {"--name", "none"}, {"None"}, {"none "},
		{"every"}, {"none", "--", ""},
	} {
		code, out, errs := run(c...)
		if len(errs) > 80 {
			errs = errs[:80]
		}
		fmt.Printf("%q\n   => %d %q %q\n", c[minInt(len(c)-1, 1):], code, out, errs)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
