// Package text is the Go behind Kogo's package kogo.text, in
// prelude/text.kg.
package text

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"strconv"

	"github.com/Cloud-Limo/kogo/rt"
)

// Plain is plain(value), the text of Java's
// BigDecimal.valueOf(value).stripTrailingZeros().toPlainString().
// Negative zero is "0", as Java's is. NaN and an infinity have no
// digits: they panic, where Java throws. Eight Doubles, 1, 2, 10, 12,
// 14, 16, 18 and 20 times the smallest, end in other digits than
// Java's: Java writes at least two significant digits, the closest
// two, so where the shortest digits are one it can write two others.
// The smallest is 5 here and 49 in Java; twice it is 1 here and 99.
func Plain(value float64) string {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		panic("plain: " + rt.ToString(value) + " has no digits")
	}
	if value == 0 {
		return "0"
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// Sha256 is sha256(text): the SHA-256 of the text's UTF-8, as 64
// lowercase hex digits, Postgres's
// encode(sha256(convert_to(text, 'UTF8')), 'hex').
func Sha256(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// RandomString gives length letters and digits from the operating
// system's cryptographic source, each as likely as any other: a byte
// of 248 or more, past four times the 62, is drawn again, not folded.
func RandomString(length int32) string {
	if length < 0 {
		panic("randomString's length " + strconv.Itoa(int(length)) + " is negative")
	}
	if length > rt.MaxLength {
		panic("randomString's length " + strconv.Itoa(int(length)) + " is past " + strconv.Itoa(rt.MaxLength))
	}
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	out, b := make([]byte, 0, length), make([]byte, 1)
	for len(out) < int(length) {
		if rand.Read(b); b[0] < 248 {
			out = append(out, alphabet[b[0]%62])
		}
	}
	return string(out)
}

// RandomDigits gives length decimal digits from the same source, each
// as likely as any other: a byte of 250 or more, past 25 times the 10,
// is drawn again, not folded.
func RandomDigits(length int32) string {
	if length < 0 {
		panic("randomDigits's length " + strconv.Itoa(int(length)) + " is negative")
	}
	if length > rt.MaxLength {
		panic("randomDigits's length " + strconv.Itoa(int(length)) + " is past " + strconv.Itoa(rt.MaxLength))
	}
	out, b := make([]byte, 0, length), make([]byte, 1)
	for len(out) < int(length) {
		if rand.Read(b); b[0] < 250 {
			out = append(out, '0'+b[0]%10)
		}
	}
	return string(out)
}
