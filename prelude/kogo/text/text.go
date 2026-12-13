// Package text is the Go behind Kogo's package kogo.text, in
// prelude/text.kg.
package text

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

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

// A Utf8 is the String's own bytes, so == and text are the String's.
type Utf8 string

func Utf8_fun(text string) Utf8      { return Utf8(text) }
func Utf8_ToString(this Utf8) string { return string(this) }
func Utf8_Size(this Utf8) int32      { return int32(len(this)) }

// Utf8_Get is src[off]. It is small enough for Go to inline, so the
// read costs Go's own index and a compare. The panic sits in the
// branch itself, so Go knows the branch never returns and keeps it
// off the loop's straight path.
func Utf8_Get(this Utf8, off int32) int32 {
	if uint32(off) >= uint32(len(this)) {
		panic(outside(off, len(this)))
	}
	return int32(this[off])
}

// Utf8_CodePointAt decodes the character that starts at off.
func Utf8_CodePointAt(this Utf8, off int32) int32 {
	if uint32(off) < uint32(len(this)) && this[off] < utf8.RuneSelf {
		return int32(this[off]) // ASCII, which starts a character
	}
	c, _ := utf8.DecodeRuneInString(string(start(this, off, "codePointAt")))
	return c
}

// Utf8_CodePointSize is the count of the bytes of the character that
// starts at off, which a String's UTF-8 decodes without error.
func Utf8_CodePointSize(this Utf8, off int32) int32 {
	if uint32(off) < uint32(len(this)) && this[off] < utf8.RuneSelf {
		return 1 // ASCII, which starts a character
	}
	_, size := utf8.DecodeRuneInString(string(start(this, off, "codePointSize")))
	return int32(size)
}

func Utf8_CodePointCount(this Utf8, start, end int32) int32 {
	if start < 0 || end < start || int(end) > len(this) {
		panic(fmt.Sprintf("Range [%d, %d) out of bounds for length %d", start, end, len(this)))
	}
	inside(this, start, "codePointCount")
	inside(this, end, "codePointCount")
	return int32(utf8.RuneCountInString(string(this[start:end])))
}

func Utf8_StartsWith(this Utf8, prefix string, off int32) bool {
	between(this, off)
	return len(this)-int(off) >= len(prefix) && string(this[off:int(off)+len(prefix)]) == prefix
}

func Utf8_IndexOf(this Utf8, text string, off int32) int32 {
	if i := strings.Index(string(this[between(this, off):]), text); i >= 0 {
		return off + int32(i)
	}
	return -1
}

func Utf8_Slice(this Utf8, start, end int32) string {
	if start < 0 || end < start || int(end) > len(this) {
		panic(fmt.Sprintf("Range [%d, %d) out of bounds for length %d", start, end, len(this)))
	}
	inside(this, start, "slice")
	inside(this, end, "slice")
	return string(this[start:end])
}

// start gives the bytes from off, which begins a character.
func start(this Utf8, off int32, fun string) Utf8 {
	if uint32(off) >= uint32(len(this)) {
		panic(outside(off, len(this)))
	}
	inside(this, off, fun)
	return this[off:]
}

// between gives off, a place between bytes, or panics.
func between(this Utf8, off int32) int32 {
	if uint32(off) > uint32(len(this)) {
		panic(outside(off, len(this)))
	}
	return off
}

// inside panics where off, at most the size, is inside a character.
func inside(this Utf8, off int32, fun string) {
	if int(off) < len(this) && !utf8.RuneStart(this[off]) {
		insidePanic(off, fun)
	}
}

// insidePanic is apart, so that inside is small enough for Go to
// inline.
//
//go:noinline
func insidePanic(off int32, fun string) {
	panic(fmt.Sprintf("%s: offset %d is inside a character", fun, off))
}

// outside is the message of a panic at an offset past the text.
func outside(off int32, size int) string {
	return "Index " + strconv.Itoa(int(off)) + " out of bounds for length " + strconv.Itoa(size)
}
