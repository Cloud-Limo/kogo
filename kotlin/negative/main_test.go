package main

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestSkip(t *testing.T) {
	for _, c := range []struct{ text, ignored, obeyed string }{
		{"// RUN_PIPELINE_TILL: FRONTEND\nval x = <!E!>1<!>", "", ""},
		{"// LANGUAGE: +X\n// RUN_PIPELINE_TILL: FRONTEND\n<!E!>x<!>", "", "language version or feature"},
		{"// !OPT_IN: X\n// RUN_PIPELINE_TILL: FRONTEND\n<!E!>x<!>", "", "compiler option"},
		{"// MODULE: m\n// RUN_PIPELINE_TILL: FRONTEND\n<!E!>x<!>", "several modules", "several modules"},
		{"// RUN_PIPELINE_TILL: FRONTEND\nval x = 1", "no marker", "no marker"},
		{"// RUN_PIPELINE_TILL: BACKEND\n<!W!>x<!>", "no error expected (pipeline runs past the frontend)", "no error expected (pipeline runs past the frontend)"},
		{"/* SPEC TEST (NEGATIVE) */\n<!E!>x<!>", "", ""},
	} {
		if got := skip(c.text, false); got != c.ignored {
			t.Errorf("skip(%q) ignored = %q, want %q", c.text, got, c.ignored)
		}
		if got := skip(c.text, true); got != c.obeyed {
			t.Errorf("skip(%q) obeyed = %q, want %q", c.text, got, c.obeyed)
		}
	}
}

func TestStrip(t *testing.T) {
	got := strip(`val x = <!TYPE_MISMATCH("Int", "String")!>""<!> + <!A, B!>y<!>`)
	if want := `val x = "" + y`; got != want {
		t.Errorf("strip = %q, want %q", got, want)
	}
}

func TestParts(t *testing.T) {
	ps := parts("// RUN_PIPELINE_TILL: FRONTEND\n// FILE: a/A.kt\nclass A\n// FILE: b.kt\nfun b() {}\n")
	if len(ps) != 2 || ps[0] != (part{"A.kt", "\nclass A\n"}) || ps[1] != (part{"b.kt", "\nfun b() {}\n"}) {
		t.Errorf("parts = %q", ps)
	}
	for _, text := range []string{
		"// FILE: A.java\nclass A {}\n// FILE: b.kt\n",
		"val x = 1\n// FILE: b.kt\n",
		"// FILE: a/b.kt\n// FILE: c/b.kt\n",
	} {
		if ps := parts(text); ps != nil {
			t.Errorf("parts(%q) = %q, want nil", text, ps)
		}
	}
}

func TestUnit(t *testing.T) {
	src := "fun f() {\n    val x = g(\n        1\n    )\n        .h()\n    val y = 2\n}\n"
	var ls []line
	for i, l := range strings.Split(src, "\n") {
		ls = append(ls, line{i, l})
	}
	for _, c := range []struct {
		at   int
		want []int
	}{
		{1, []int{1, 2, 3, 4}}, // a statement, its argument, its ) and .h()
		{3, []int{1, 2, 3, 4}}, // a closing line belongs to what it closes
		{4, []int{1, 2, 3, 4}}, // a .call continues the statement
		{5, []int{5}},
		{0, []int{0, 1, 2, 3, 4, 5, 6, 7}}, // and blank lines after it
	} {
		got := slices.Sorted(maps.Keys(unit(ls, c.at)))
		if !slices.Equal(got, c.want) {
			t.Errorf("unit at %d = %v, want %v", c.at, got, c.want)
		}
	}
}
