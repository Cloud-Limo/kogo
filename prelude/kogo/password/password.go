// Package password is the Go behind Kogo's package kogo.password, in
// prelude/password.kg.
package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Memory, in KiB, and Passes are what Hash spends: argon2id at
// OWASP's least, 19 MiB and two passes. A test main may lower them
// before test.Run, as it names test.Template, to 64 and 1; Verify
// reads them from the hash, so a hash made at either verifies.
// Verify refuses a hash above maxMemory or maxPasses, so that a row
// cannot make a sign-in run for minutes or exhaust memory: raising
// the cost past them raises them too.
var Memory, Passes uint32 = 19 * 1024, 2

// The most a hash Verify reads may cost: 64 MiB, RFC 9106's second
// choice, and ten passes, about half a second.
const maxMemory, maxPasses = 1 << 16, 10

// Strict, so that a salt or key with a padding bit set is refused:
// Hash writes none, and each hash then has one text. Decoding skips
// CR and LF even so, and Verify refuses a hash holding either.
var b64 = base64.RawStdEncoding.Strict()

// Hash gives the password's argon2id hash in the PHC string format,
// $argon2id$v=19$m=19456,t=2,p=1$<salt>$<key>, with a new random salt.
func Hash(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt) // never fails (crypto/rand)
	key := argon2.IDKey([]byte(password), salt, Passes, Memory, 1, 32)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=1$%s$%s", argon2.Version, Memory, Passes, b64.EncodeToString(salt), b64.EncodeToString(key))
}

// Verify says whether hash is one Hash gave for password. A hash in
// any other form verifies no password, and takes as long to say so.
func Verify(password, hash string) bool {
	parts := strings.Split(hash, "$")
	var memory, passes uint32
	var threads uint8
	if len(parts) != 6 || strings.ContainsAny(hash, "\r\n") || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return none(password)
	}
	if n, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &passes, &threads); n != 3 || err != nil || passes == 0 || passes > maxPasses || threads == 0 || memory > maxMemory || parts[3] != fmt.Sprintf("m=%d,t=%d,p=%d", memory, passes, threads) {
		return none(password)
	}
	salt, err1 := b64.DecodeString(parts[4])
	key, err2 := b64.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(key) == 0 {
		return none(password)
	}
	got := argon2.IDKey([]byte(password), salt, passes, memory, threads, uint32(len(key)))
	return subtle.ConstantTimeCompare(got, key) == 1
}

// none spends what Hash would and verifies nothing, so that the clock
// does not tell a person with no hash from one with a hash.
func none(password string) bool {
	argon2.IDKey([]byte(password), make([]byte, 16), Passes, Memory, 1, 32)
	return false
}
