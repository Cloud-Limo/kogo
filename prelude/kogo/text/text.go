// Package text is the Go behind Kogo's package kogo.text, in
// prelude/text.kg.
package text

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"strconv"
	"unicode"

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

// FromCodePoint is fromCodePoint(code): the text of one code point,
// or nil where code is a half of a surrogate pair, below zero or past
// 0x10FFFF, which no String holds.
func FromCodePoint(code int32) *string {
	if code < 0 || code > unicode.MaxRune || code >= 0xD800 && code <= 0xDFFF {
		return nil
	}
	s := string(rune(code))
	return &s
}

// UnicodeLetter is unicodeLetter(code): Go's unicode.IsLetter, which
// is false for a half of a pair and for no code point at all.
func UnicodeLetter(code int32) bool { return unicode.IsLetter(rune(code)) }
