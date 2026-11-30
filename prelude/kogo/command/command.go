// Package command runs a commands list (spec.md 17): a fun the binary
// runs by name, its input read from flags, one to a property, by the
// reader of an operation's input, and its outcome the exit code.
package command

import (
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"runtime/debug"
	"strings"
	"unicode/utf8"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/prelude/kogo/rpc"
	ktime "github.com/Cloud-Limo/kogo/prelude/kogo/time"
)

// A Command is one entry of a list: its name, its fun's as written,
// and its fun, which Of takes with its Go type, so that Go checks it.
type Command[Env any] struct {
	Name  string
	input reflect.Type
	run   func(kogo.Db, Env, any) kogo.Either[string, string]
}

// Of is the entry of the fun f, called name.
func Of[Env, I any](name string, f func(kogo.Db, Env, I) kogo.Either[string, string]) Command[Env] {
	return Command[Env]{name, reflect.TypeFor[I](), func(db kogo.Db, env Env, input any) kogo.Either[string, string] {
		return f(db, env, input.(I))
	}}
}

// A List is what the emitter writes for a commands list: its
// commands, and the entries (Name_entries) of each enum their inputs
// reach, by which a flag's enum is read.
type List[Env any] struct {
	Commands []Command[Env]
	Enums    []any
}

// Run runs the command of l called name, its input read from args, and
// gives the exit code: 0 for a Right, printed on stdout; 1 for a Left,
// printed on stderr, and for a name l has not or a flag that does not
// read, refused on stderr before the command runs; 2 for a panic, on
// stderr with its trace.
func Run[Env any](db kogo.Db, env Env, l List[Env], name string, args []string, stdout, stderr io.Writer) (code int) {
	var c *Command[Env]
	var names []string
	for i := range l.Commands {
		if names = append(names, l.Commands[i].Name); l.Commands[i].Name == name {
			c = &l.Commands[i]
		}
	}
	if c == nil {
		fmt.Fprintf(stderr, "%q is no command: name one of %s\n", name, strings.Join(names, ", "))
		return 1
	}
	input, err := read(c.input, args, l.Enums)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n%s\n", name, err, flags(name, c.input, l.Enums))
		return 1
	}
	defer func() {
		if p := recover(); p != nil {
			fmt.Fprintf(stderr, "panic: %v\n\n%s", p, debug.Stack())
			code = 2
		}
	}()
	switch e := c.run(db, env, input).(type) {
	case kogo.Either_Right[string]:
		fmt.Fprintln(stdout, e.Value)
		return 0
	case kogo.Either_Left[string]:
		fmt.Fprintln(stderr, e.Value)
		return 1
	}
	panic("an Either that is neither Left nor Right")
}

// read reads args, --name value pairs, as a value of type t, a data
// class with a flag for each property or Unit with none. A flag that t
// has not, one given twice or with no value, a property's that is
// missing and not nullable, and a value the reader refuses, are each
// an error that names the flag.
func read(t reflect.Type, args []string, enums []any) (any, error) {
	given := map[string]string{}
	for i := 0; i < len(args); i += 2 {
		key, ok := strings.CutPrefix(args[i], "--")
		_, has := field(t, key)
		_, twice := given[key]
		switch {
		case !ok || !has:
			return nil, fmt.Errorf("%s is not a flag of the command", args[i])
		case twice:
			return nil, fmt.Errorf("--%s is given twice", key)
		case i+1 == len(args):
			return nil, fmt.Errorf("--%s has no value", key)
		case !utf8.ValidString(args[i+1]):
			return nil, fmt.Errorf("--%s is not UTF-8", key)
		}
		given[key] = args[i+1]
	}
	v := reflect.New(t).Elem()
	for i := range t.NumField() {
		f := t.Field(i)
		if f.Name == "_" {
			continue
		}
		key := f.Tag.Get("kogo")
		text, ok := given[key]
		if !ok && f.Type.Kind() == reflect.Pointer {
			continue // left out, it is null
		} else if !ok {
			return nil, fmt.Errorf("--%s is missing", key)
		}
		x, err := rpc.ReadValue(f.Type, value(f.Type, text), "--"+key, enums)
		if err != nil {
			return nil, err
		}
		v.Field(i).Set(x)
	}
	return v.Interface(), nil
}

// field finds the property of t whose flag is key.
func field(t reflect.Type, key string) (reflect.StructField, bool) {
	for i := range t.NumField() {
		if f := t.Field(i); f.Name != "_" && f.Tag.Get("kogo") == key {
			return f, true
		}
	}
	return reflect.StructField{}, false
}

// value gives text, a flag's value, as the JSON value it stands for:
// for a Boolean or a number, true, false or a number as JSON writes
// one; for any other type, and for text that is none of those, the
// text itself, a string, which the reader then reads or refuses.
func value(t reflect.Type, text string) any {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Bool, reflect.Int32, reflect.Int64, reflect.Float64:
		var j any
		d := json.NewDecoder(strings.NewReader(text))
		d.UseNumber()
		if json.Valid([]byte(text)) && d.Decode(&j) == nil {
			if _, ok := j.(bool); ok {
				return j
			} else if _, ok := j.(json.Number); ok {
				return j
			}
		}
	}
	return text
}

// flags lists the flags of the command name, whose input is t, one to
// a line.
func flags(name string, t reflect.Type, enums []any) string {
	var list string
	for i := range t.NumField() {
		if f := t.Field(i); f.Name != "_" {
			list += "\n  --" + f.Tag.Get("kogo") + " " + kind(f.Type, enums)
		}
	}
	if list == "" {
		return name + " takes no flag"
	}
	return name + "'s flags:" + list
}

// kind names the type of a flag as Kogo writes it, an enum by its
// constants.
func kind(t reflect.Type, enums []any) string {
	switch {
	case t.Kind() == reflect.Pointer:
		return kind(t.Elem(), enums) + ", or left out"
	case t == reflect.TypeFor[kogo.Uuid]():
		return "Uuid"
	case t == reflect.TypeFor[ktime.LocalDate]():
		return "LocalDate, YYYY-MM-DD"
	case t == reflect.TypeFor[ktime.LocalTime]():
		return "LocalTime, HH:mm, HH:mm:ss or HH:mm:ss.SSS"
	case t.Kind() == reflect.String && t != reflect.TypeFor[string]():
		for _, e := range enums {
			if v := reflect.ValueOf(e); v.Type().Elem() == t {
				var names []string
				for i := range v.Len() {
					names = append(names, v.Index(i).String())
				}
				return strings.Join(names, " | ")
			}
		}
	}
	return map[reflect.Kind]string{reflect.Bool: "Boolean", reflect.Int32: "Int", reflect.Int64: "Long", reflect.Float64: "Double", reflect.String: "String"}[t.Kind()]
}
