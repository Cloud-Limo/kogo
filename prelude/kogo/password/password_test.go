package password

import (
	"strings"
	"syscall"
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
	// The same bytes in another text: a padding bit set in the key's
	// or the salt's last character, or a line break in the key.
	const enc = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	pad := func(i int) string { return a[:i] + string(enc[strings.IndexByte(enc, a[i])|1]) + a[i+1:] }
	for _, h := range []string{"", "x", wrong, strings.Replace(a, "argon2id", "argon2i", 1), strings.Replace(a, "v=19", "v=16", 1), strings.Replace(a, "t=2", "t=0", 1), strings.Replace(a, "p=1", "p=0", 1), strings.Replace(a, "m=19456", "m=99999999", 1), strings.Replace(a, "m=19456", "m=65537", 1), strings.Replace(a, "t=2", "t=4294967295", 1), strings.Replace(a, "p=1", "p=1junk", 1), a + "$", pad(len(a) - 1), pad(k - 2), a[:len(a)-1] + "\n" + a[len(a)-1:]} {
		if Verify("correct horse", h) {
			t.Errorf("%q verifies", h)
		}
	}
}

// The test main's lower cost is the one its hash names, and a hash
// made at either cost verifies at the other.
func TestLowerCost(t *testing.T) {
	full := Hash("pw")
	Memory, Passes = 64, 1
	low, fullAtLow := Hash("pw"), Verify("pw", full)
	Memory, Passes = 19*1024, 2
	if !strings.Contains(low, "$m=64,t=1,p=1$") || !fullAtLow || !Verify("pw", low) || Verify("pX", low) {
		t.Errorf("%q and %q", full, low)
	}
}

// Each way a text is no hash takes as long as a wrong password does,
// by the least of five, taken in turn. It counts the processor's time,
// not the clock's, which other programs' work lengthens. Ten passes, so
// that one pass or less memory is far below the third it is allowed.
func TestNoHashTakesAsLong(t *testing.T) {
	Memory, Passes = 4096, 10
	defer func() { Memory, Passes = 19*1024, 2 }()
	h := Hash("pw")
	texts := []string{h, "", strings.Replace(h, "t=10", "t=0", 1), h + "="}
	best := []time.Duration{time.Hour, time.Hour, time.Hour, time.Hour}
	for range 5 {
		for i, text := range texts {
			start := spent(t)
			Verify("wrong", text)
			best[i] = min(best[i], spent(t)-start)
		}
	}
	for i, took := range best {
		if took < best[0]/3 {
			t.Errorf("%q takes %v, a hash %v", texts[i], took, best[0])
		}
	}
}

// spent is the processor time this process has used, on every thread,
// since argon2 works on a goroutine of its own.
func spent(t *testing.T) time.Duration {
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		t.Fatal(err)
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}
