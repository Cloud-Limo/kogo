package password

import (
	"strings"
	"testing"
	"time"
)

// A password verifies against its own hash and no other password
// does; each hash has its own salt; a text not from Hash verifies none.
func TestHashVerify(t *testing.T) {
	a, b := Hash("correct horse"), Hash("correct horse")
	if !strings.HasPrefix(a, "$argon2id$v=19$m=19456,t=2,p=1$") || len(a) != 97 || a == b {
		t.Fatalf("hash %q and %q", a, b)
	}
	if !Verify("correct horse", a) || !Verify("correct horse", b) {
		t.Error("the password does not verify")
	}
	for _, p := range []string{"correct hors", "Correct horse", "correct horse ", ""} {
		if Verify(p, a) {
			t.Errorf("%q verifies", p)
		}
	}
	// The key's first character, six whole bits of it, made another.
	k := strings.LastIndex(a, "$") + 1
	wrong := a[:k] + map[bool]string{true: "B", false: "A"}[a[k] == 'A'] + a[k+1:]
	for _, h := range []string{"", "x", wrong, strings.Replace(a, "argon2id", "argon2i", 1), strings.Replace(a, "v=19", "v=16", 1), strings.Replace(a, "t=2", "t=0", 1), strings.Replace(a, "p=1", "p=0", 1), strings.Replace(a, "m=19456", "m=99999999", 1), strings.Replace(a, "m=19456", "m=65537", 1), strings.Replace(a, "t=2", "t=4294967295", 1), strings.Replace(a, "p=1", "p=1junk", 1), a + "$"} {
		if Verify("correct horse", h) {
			t.Errorf("%q verifies", h)
		}
	}
	// The same bytes in another text: a padding bit set in the key's
	// or the salt's last character, or a line break in the key.
	const enc = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	pad := func(i int) string { return a[:i] + string(enc[strings.IndexByte(enc, a[i])|1]) + a[i+1:] }
	for _, h := range []string{pad(len(a) - 1), pad(strings.LastIndex(a, "$") - 1), a[:len(a)-1] + "\n" + a[len(a)-1:]} {
		if Verify("correct horse", h) {
			t.Errorf("%q verifies", h)
		}
	}
}

// The test main's lower cost is faster, and a hash made at either
// cost verifies at the other.
func TestLowerCost(t *testing.T) {
	start := time.Now()
	full := Hash("pw")
	fullTook := time.Since(start)
	Memory, Passes = 64, 1
	defer func() { Memory, Passes = 19*1024, 2 }()
	start = time.Now()
	low := Hash("pw")
	lowTook := time.Since(start)
	t.Logf("cost 19456/2 took %v, 64/1 took %v", fullTook, lowTook)
	if lowTook*10 > fullTook {
		t.Errorf("the lower cost took %v, the full %v", lowTook, fullTook)
	}
	if !strings.Contains(low, "$m=64,t=1,p=1$") || !Verify("pw", full) || !Verify("pw", low) || Verify("pX", low) {
		t.Errorf("%q and %q", full, low)
	}
}
