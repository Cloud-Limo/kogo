package scan_test

import (
	"testing"

	"github.com/Cloud-Limo/kogo/x/internal/kgtest"
)

// A lexer reads a name by kogox.scan's unicodeLetter, Go's table,
// and Kotlin's isDigit, and turns an escape's code point into text
// with fromCodePoint.
func TestTextByChar(t *testing.T) {
	t.Parallel()
	kgtest.Expect(t, [][2]string{
		{`t.NameEnd("ab1 c", 0)`, "3"},
		{`t.NameEnd("1ab", 0)`, "0"},
		{`t.NameEnd("x é٣_😀", 0)`, "1"},
		{`t.NameEnd("x é٣_😀", 2)`, "5"},
		{`t.NameEnd("ꟋA", 0)`, "2"},
		{`t.Escape(0x1F600)`, "😀 2"},
		{`t.Escape(0xD83D)`, "null"},
		{`t.Escape(0x41)`, "A 1"},
		{`t.Escape(0x110000)`, "null"},
		{`t.Escape(-1)`, "null"},
	}, `package t

import kogox.scan.fromCodePoint
import kogox.scan.unicodeLetter

fun nameEnd(text: String, start: Int): Int {
    var off = start
    while (off < text.length && (unicodeLetter(text[off].code) || text[off] == '_' || off > start && text[off].isDigit())) {
        off += 1
    }
    return off
}

fun escape(code: Int): String? = fromCodePoint(code)?.let { "$it ${it.length}" }
`)
}

// A Utf8 is read by byte offset (scan.kg): a byte as an Int,
// a code point and its size, a search, a prefix and a slice, each at
// an offset in bytes; == and text are its String's.
func TestUtf8(t *testing.T) {
	t.Parallel()
	kgtest.Expect(t, [][2]string{
		{`t.Bytes("aé/")`, "4 [97, 195, 169, 47] 1"},
		{`t.Chars("aé😀z")`, "[97/1, 233/2, 128512/4, 122/1]"},
		{`t.CommentEnd("a // é\nc", 2)`, "7"},
		{`t.CommentEnd("a // b", 2)`, "6"},
		{`t.CommentEnd("a /* é */ c", 2)`, "10"},
		{`t.CommentEnd("a b", 2)`, "2"},
		{`t.Same("aé", "aé")`, "true aé aé"},
		{`t.Same("aé", "ae")`, "false aé ae"},
		{`t.Slice("aéz", 1, 3)`, "é"},
		{`t.Slice("aéz", 4, 4)`, ""},
		{`t.Slice("aéz", 2, 3)`, "panics: slice: offset 2 is inside a character"},
		{`t.Slice("aéz", 0, 5)`, "panics: Range [0, 5) out of bounds for length 4"},
		{`t.Byte("aé", 3)`, "panics: Index 3 out of bounds for length 3"},
		{`t.Byte("aé", -1)`, "panics: Index -1 out of bounds for length 3"},
		{`t.CodePoint("aé", 2)`, "panics: codePointAt: offset 2 is inside a character"},
		{`t.Slice("aéz", 0, 2)`, "panics: slice: offset 2 is inside a character"},
		{`t.Step("aé", 2)`, "panics: codePointSize: offset 2 is inside a character"},
		{`t.CodePoint("aé", 3)`, "panics: Index 3 out of bounds for length 3"},
		{`t.From("ab", 3)`, "panics: Index 3 out of bounds for length 2"},
		{`t.From("ab", 2)`, "true -1"},
		{`t.Count("aé😀z", 0, 8)`, "4"},
		{`t.Count("aé😀z", 3, 7)`, "1"},
		{`t.Count("aé😀z", 8, 8)`, "0"},
		{`t.Count("aé😀z", 0, 5)`, "panics: codePointCount: offset 5 is inside a character"},
		{`t.Count("aé😀z", 2, 3)`, "panics: codePointCount: offset 2 is inside a character"},
		{`t.Count("aé", 0, 4)`, "panics: Range [0, 4) out of bounds for length 3"},
	}, `package t

import kogox.scan.Utf8
import kogox.scan.utf8

fun bytes(text: String): String {
    val src = utf8(text)
    var all = listOf<Int>()
    for (off in 0 until src.size) {
        all = all + src[off]
    }
    return "${src.size} $all ${all.count { it == '/'.code }}"
}

fun chars(text: String): List<String> {
    val src = utf8(text)
    var off = 0
    var out = listOf<String>()
    while (off < src.size) {
        out = out + "${src.codePointAt(off)}/${src.codePointSize(off)}"
        off += src.codePointSize(off)
    }
    return out
}

// The offset after a comment at start, or start where there is none.
fun commentEnd(text: String, start: Int): Int {
    val src = utf8(text)
    return if (src.startsWith("//", start)) {
        val i = src.indexOf("\n", start)
        if (i >= 0) i else src.size
    } else if (src.startsWith("/*", start)) {
        src.indexOf("*/", start) + 2
    } else {
        start
    }
}

fun same(a: String, b: String): String {
    val x: Utf8 = utf8(a)
    return "${x == utf8(b)} $x ${utf8(b).toString()}"
}

fun slice(text: String, start: Int, end: Int): String = utf8(text).slice(start, end)

fun byte(text: String, off: Int): Int = utf8(text)[off]

fun codePoint(text: String, off: Int): Int = utf8(text).codePointAt(off)

fun step(text: String, off: Int): Int = utf8(text).codePointSize(off)

fun count(text: String, start: Int, end: Int): Int = utf8(text).codePointCount(start, end)

fun from(text: String, off: Int): String = "${utf8(text).startsWith("", off)} ${utf8(text).indexOf("b", off)}"
`)
}
