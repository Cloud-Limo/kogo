package password

// DEV-2225's attacks on the hash: what Verify spends on a stored hash
// of each odd form, and how long it takes by what it is given.

import (
	"encoding/base64"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"
)

// made is a hash of password at any cost, as Hash would write it.
func made(password string, salt []byte, m, t uint32, p uint8, keyLen uint32) string {
	key := argon2.IDKey([]byte(password), salt, t, m, p, keyLen)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", m, t, p, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

func spent(f func()) (time.Duration, uint64) {
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	f()
	took := time.Since(start)
	runtime.ReadMemStats(&after)
	return took, (after.TotalAlloc - before.TotalAlloc) >> 10
}

// Item 5: hashes of odd form. None panics; each is refused, or costs
// no more than the most Verify allows.
func TestAttackOddHashes(t *testing.T) {
	salt := []byte("0123456789abcdef")
	for _, c := range []struct {
		what   string
		hash   string
		verify bool
	}{
		{"three threads", made("pw", salt, 19456, 2, 3, 32), true},
		{"seven threads, memory no multiple of them", made("pw", salt, 19457, 2, 7, 32), true},
		{"255 threads", made("pw", salt, 19456, 2, 255, 32), true},
		{"255 threads and no memory", made("pw", salt, 0, 1, 255, 32), true},
		{"no memory, one pass", made("pw", salt, 0, 1, 1, 32), true},
		{"the most allowed: 64 MiB, ten passes", made("pw", salt, 65536, 10, 1, 32), true},
		{"the most allowed, 255 threads", made("pw", salt, 65536, 10, 255, 32), true},
		{"a key of one byte", made("pw", salt, 64, 1, 1, 1), true},
		{"a key of 4 MiB", made("pw", salt, 64, 1, 1, 4<<20), true},
		{"no salt", made("pw", nil, 64, 1, 1, 32), true},
		{"a salt of 4 MiB", made("pw", make([]byte, 4<<20), 64, 1, 1, 32), true},
		{"256 threads", strings.Replace(made("pw", salt, 64, 1, 1, 32), "p=1", "p=256", 1), false},
		{"eleven passes", strings.Replace(made("pw", salt, 64, 1, 1, 32), "t=1", "t=11", 1), false},
		{"memory past 64 MiB", strings.Replace(made("pw", salt, 64, 1, 1, 32), "m=64", "m=65537", 1), false},
		{"memory past a uint32", strings.Replace(made("pw", salt, 64, 1, 1, 32), "m=64", "m=4294967360", 1), false},
		{"a sign", strings.Replace(made("pw", salt, 64, 1, 1, 32), "m=64", "m=+64", 1), false},
		{"a leading zero", strings.Replace(made("pw", salt, 64, 1, 1, 32), "m=64", "m=064", 1), false},
		{"a space", strings.Replace(made("pw", salt, 64, 1, 1, 32), "m=64", "m= 64", 1), false},
		{"hex", strings.Replace(made("pw", salt, 64, 1, 1, 32), "m=64", "m=0x40", 1), false},
		{"no key", "$argon2id$v=19$m=64,t=1,p=1$MDEyMzQ1Njc4OWFiY2RlZg$", false},
		{"a key of padding", "$argon2id$v=19$m=64,t=1,p=1$MDEyMzQ1Njc4OWFiY2RlZg$====", false},
		{"argon2i", strings.Replace(made("pw", salt, 64, 1, 1, 32), "argon2id", "argon2i", 1), false},
		{"a NUL at the end", made("pw", salt, 64, 1, 1, 32) + "\x00", false},
	} {
		var got bool
		took, kib := spent(func() { got = Verify("pw", c.hash) })
		if got != c.verify || kib > 70<<10 { // the most allowed is 64 MiB; the time is the machine's
			t.Errorf("FAULT: %s: verifies %v, %d KiB allocated", c.what, got, kib)
		}
		if c.verify && Verify("pW", c.hash) && c.what != "a key of one byte" {
			t.Errorf("FAULT: %s: another password verifies", c.what)
		}
		t.Logf("%s: verifies %v; %v, %d KiB allocated", c.what, got, took.Round(10*time.Microsecond), kib)
	}
	// A very long password, to Hash and to Verify.
	h := Hash("pw")
	for _, n := range []int{64 << 10, 1 << 20, 64 << 20} {
		long := strings.Repeat("a", n)
		took, kib := spent(func() { Verify(long, h) })
		t.Logf("a password of %d KiB: Verify %v, %d KiB allocated", n>>10, took.Round(time.Millisecond), kib)
	}
}

// Item 5: time. A wrong password against a hash takes as long as the
// right one. A text that is no hash, "" for a person who has none or
// who is not there, answers at once: the difference is the whole
// cost of a hash.
func TestAttackVerifyTime(t *testing.T) {
	h := Hash("correct horse")
	median := func(f func()) time.Duration {
		var all []time.Duration
		for range 21 {
			start := time.Now()
			f()
			all = append(all, time.Since(start))
		}
		slices.Sort(all)
		return all[10]
	}
	right := median(func() { Verify("correct horse", h) })
	wrong := median(func() { Verify("wrong", h) })
	wrongFirst := median(func() { Verify("correct horsf", h) })
	none := median(func() { Verify("correct horse", "") })
	other := median(func() { Verify("correct horse", "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy") })
	t.Logf("right %v, wrong %v, wrong by its last letter %v, no hash %v, a bcrypt hash %v", right, wrong, wrongFirst, none, other)
	if none*100 > right {
		t.Errorf("mended? no hash takes %v and a hash %v", none, right)
	}
	t.Logf("FAULT: a sign-in that verifies against no hash answers %v sooner than one that has a hash to check: who has a password can be told by the clock", (right - none).Round(time.Millisecond))
}

// Item 5: memory. Each Verify under way holds its hash's memory, so
// what a server holds is that times the sign-ins it runs at once.
func TestAttackVerifyAtOnce(t *testing.T) {
	h := Hash("pw")
	var before runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	done, top := make(chan struct{}), make(chan uint64)
	go func() {
		var most uint64
		for {
			select {
			case <-done:
				top <- most
				return
			case <-time.After(2 * time.Millisecond):
				var m runtime.MemStats
				runtime.ReadMemStats(&m)
				most = max(most, m.HeapAlloc)
			}
		}
	}()
	start := time.Now()
	var wg sync.WaitGroup
	for range 64 {
		wg.Go(func() { Verify("wrong", h) })
	}
	wg.Wait()
	took := time.Since(start)
	close(done)
	most := <-top
	t.Logf("64 at once at 19 MiB: %v, heap at most +%d MiB, on %d CPUs", took.Round(time.Millisecond), (most-min(most, before.HeapAlloc))>>20, runtime.NumCPU())
}
