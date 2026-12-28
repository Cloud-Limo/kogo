package rpc

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// A test's call checks the key a refusal names against the input
// (spec/16-tests.md 16.5), as the wire reader names a key in a 400:
// each name is a property of the type reached so far, and each [n]
// follows a list and, where the list is there, is within it.

// keyFault is what a test is told when op, called with input, refused
// naming key and key is no path of input; it is "" where key is one.
func keyFault(op string, input reflect.Value, key string) string {
	if isPath(input, key) {
		return ""
	}
	t := input.Type()
	class := t.Name()
	if t.Kind() == reflect.Struct {
		class = name(t)
	}
	said := fmt.Sprintf("%s refused naming %s, a key %s has not: name the box by its path in the input", op, key, class)
	last := key[strings.LastIndex(key, ".")+1:]
	last, _, _ = strings.Cut(last, "[")
	if paths := pathsTo(t, last, "", map[reflect.Type]bool{}); len(paths) == 1 {
		said += ", as " + paths[0]
	}
	return said
}

// isPath says whether key is a path of v.
func isPath(v reflect.Value, key string) bool {
	t := v.Type()
	for rest := key; ; {
		end := strings.IndexAny(rest, ".[")
		if end < 0 {
			end = len(rest)
		}
		t, v = deref(t, v)
		f, ok := field(t, rest[:end])
		if !ok {
			return false
		}
		t, rest = f.Type, rest[end:]
		if v.IsValid() {
			v = v.FieldByIndex(f.Index)
		}
		for strings.HasPrefix(rest, "[") {
			digits, after, closed := strings.Cut(rest[1:], "]")
			n, err := strconv.Atoi(digits)
			if t, v = deref(t, v); !closed || err != nil || n < 0 || digits != strconv.Itoa(n) || t.Kind() != reflect.Slice || t == bytesType {
				return false
			} else if v.IsValid() && n >= v.Len() {
				return false
			} else if v.IsValid() {
				v = v.Index(n)
			}
			t, rest = t.Elem(), after
		}
		if rest == "" {
			return true
		} else if rest[0] != '.' {
			return false
		}
		rest = rest[1:]
	}
}

// deref follows T? to T; v is left invalid where it is null, a value
// that is not there, whose type is still walked.
func deref(t reflect.Type, v reflect.Value) (reflect.Type, reflect.Value) {
	for t.Kind() == reflect.Pointer {
		if v.IsValid() && !v.IsNil() {
			v = v.Elem()
		} else {
			v = reflect.Value{}
		}
		t = t.Elem()
	}
	return t, v
}

// field is the property of the data class t whose Kogo name is key.
func field(t reflect.Type, key string) (reflect.StructField, bool) {
	if t.Kind() != reflect.Struct || key == "" {
		return reflect.StructField{}, false
	}
	for i := range t.NumField() {
		if f := t.Field(i); f.Name != "_" && f.Tag.Get("kogo") == key {
			return f, true
		}
	}
	return reflect.StructField{}, false
}

// pathsTo gives each path from t, at at, to a property named key, with
// [n] for a list's index; a data class within itself is walked once.
func pathsTo(t reflect.Type, key, at string, seen map[reflect.Type]bool) []string {
	t, _ = deref(t, reflect.Value{})
	for ; t.Kind() == reflect.Slice; t, _ = deref(t.Elem(), reflect.Value{}) {
		at += "[n]"
	}
	if t.Kind() != reflect.Struct || textual(t) || seen[t] || key == "" {
		return nil
	}
	seen[t] = true
	defer delete(seen, t)
	var paths []string
	for i := range t.NumField() {
		if f := t.Field(i); f.Name != "_" {
			path := strings.TrimPrefix(at+"."+f.Tag.Get("kogo"), ".")
			if f.Tag.Get("kogo") == key {
				paths = append(paths, path)
			}
			paths = append(paths, pathsTo(f.Type, key, path, seen)...)
		}
	}
	return paths
}
