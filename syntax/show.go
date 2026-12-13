package syntax

import (
	"reflect"
	"strconv"
	"strings"
)

// Show prints a tree compactly: (Type field ...), leaving out
// positions and empty fields, and a true bool as its field's name.
func Show(v any) string {
	var b strings.Builder
	write(&b, reflect.ValueOf(v))
	return b.String()
}

func write(b *strings.Builder, v reflect.Value) {
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() {
			b.WriteString("nil")
		} else {
			write(b, v.Elem())
		}
	case reflect.Struct:
		b.WriteString("(" + v.Type().Name())
		for i := range v.NumField() {
			f, name := v.Field(i), v.Type().Field(i).Name
			if f.Type() == reflect.TypeFor[Pos]() || f.IsZero() {
				continue
			}
			b.WriteByte(' ')
			if f.Kind() == reflect.Bool {
				b.WriteString(name)
			} else {
				write(b, f)
			}
		}
		b.WriteString(")")
	case reflect.Slice:
		b.WriteString("[")
		for i := range v.Len() {
			if i > 0 {
				b.WriteByte(' ')
			}
			write(b, v.Index(i))
		}
		b.WriteString("]")
	case reflect.Int:
		b.WriteString(strconv.Itoa(int(v.Int())))
	case reflect.String:
		if s := v.String(); s == "" || strings.ContainsAny(s, " ()[]\"\n\t\\") {
			b.WriteString(strconv.Quote(s))
		} else {
			b.WriteString(s)
		}
	}
}

// Tree prints a file as syntax/testdata/examples.tree holds it: a line
// of its name, its @file:OptIn, its package and its imports, then one
// a declaration, then one an api list, the environment, a test, a
// commands list, a queue or a work list. selfhost/syntax prints the
// same from the parser written in Kogo.
func Tree(f *File) string {
	var b strings.Builder
	b.WriteString("== " + f.Name + " " + Show(f.OptIn) + " " + f.Package.Name + " " + Show(f.Imports) + "\n")
	for _, d := range f.Decls {
		b.WriteString(Show(d) + "\n")
	}
	for _, a := range f.APIs {
		b.WriteString(Show(a) + "\n")
	}
	if f.Env != nil {
		b.WriteString(Show(f.Env) + "\n")
	}
	for _, l := range f.Tests {
		b.WriteString(Show(l) + "\n")
	}
	for _, l := range f.Cmds {
		b.WriteString(Show(l) + "\n")
	}
	for _, q := range f.Queues {
		b.WriteString(Show(q) + "\n")
	}
	for _, w := range f.Works {
		b.WriteString(Show(w) + "\n")
	}
	return b.String()
}
