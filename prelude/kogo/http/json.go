package http

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
)

// A Json is one JSON object, kept as the text it came as. A read
// gives nil where the key is absent, is JSON's null or holds another
// type. == compares the text, which is exported for rt to reach, and
// not from, which rt does not see.
type Json struct {
	Text string
	from *origin
}

// origin is the call a Json came from, by ask or perform or read out
// of what they gave: where a read that finds another type is logged.
// A Json from Json.parse has none, and logs nothing.
type origin struct {
	log          *slog.Logger
	method, path string
}

// another logs a read that finds its key holding another type than
// the one wanted: the call, the key and both types, never the value.
func (j Json) another(key, wanted, found string) {
	if j.from != nil {
		j.from.log.Warn("kogo.http: read another type", "method", j.from.method, "path", j.from.path, "key", key, "wanted", wanted, "found", found)
	}
}

// kind is a JSON value's type, by its first byte.
func kind(raw json.RawMessage) string {
	switch raw[0] {
	case '"':
		return "string"
	case '{':
		return "object"
	case '[':
		return "array"
	case 't', 'f':
		return "boolean"
	case 'n':
		return "null"
	}
	return "number"
}

func (j Json) String() string { return j.Text }

// Json_Raw is the object as JSON text, untouched.
func Json_Raw(this Json) string { return this.Text }

// Json_Parse is text as a Json, or nil when it is not one JSON
// object.
func Json_Parse(text string) *Json {
	var members map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &members) != nil || members == nil {
		return nil
	}
	return &Json{Text: text}
}

// encode writes a string or a list of them as JSON, with no escaping
// for HTML: what is sent is not a page.
func encode(v any) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		panic(err) // a string always has JSON
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}

// member is a key's value, nil where it is absent or JSON's null.
func member(j Json, key string) json.RawMessage {
	var members map[string]json.RawMessage
	if json.Unmarshal([]byte(j.Text), &members) != nil || string(members[key]) == "null" {
		return nil
	}
	return members[key]
}

// read gives a key's value as T, by JSON's own types: a string is not
// read as a number, nor a number as a string.
func read[T any](j Json, key, wanted string) *T {
	raw := member(j, key)
	if raw == nil {
		return nil
	}
	var v T
	if json.Unmarshal(raw, &v) != nil {
		j.another(key, wanted, kind(raw))
		return nil
	}
	return &v
}

// unheld is what a log calls a JSON string that no read gives.
const unheld = "string with U+0000 or half of a surrogate pair"

// held is raw, a JSON string, as a String, and false where it holds
// U+0000, which Postgres stores in no text, or half of a surrogate
// pair, which Go would read as U+FFFD.
func held(raw json.RawMessage) (s string, ok bool) {
	json.Unmarshal(raw, &s) // a JSON string always reads as one
	return s, kogo.Paired(raw) && !strings.Contains(s, "\x00")
}

func Json_StringOrNull(this Json, key string) *string {
	raw := member(this, key)
	if raw == nil {
		return nil
	}
	if kind(raw) != "string" {
		this.another(key, "String", kind(raw))
		return nil
	}
	s, ok := held(raw)
	if !ok {
		this.another(key, "String", unheld)
		return nil
	}
	return &s
}
func Json_BooleanOrNull(this Json, key string) *bool { return read[bool](this, key, "Boolean") }

// number is a key's value as its digits, when it is a JSON number.
func number(j Json, key, wanted string) (string, bool) {
	raw := member(j, key)
	if raw == nil {
		return "", false
	}
	if kind(raw) != "number" {
		j.another(key, wanted, kind(raw))
		return "", false
	}
	return string(raw), true
}

// Json_LongOrNull is exact: Go reads every JSON number as a float64,
// which holds no whole number past 2^53 exactly, so the digits are read
// as they are written. A number with a fraction or an exponent, or past
// a Long, is nil, and logged as a number that is not a Long.
func Json_LongOrNull(this Json, key string) *int64 {
	if n, ok := number(this, key, "Long"); ok {
		if v, err := strconv.ParseInt(n, 10, 64); err == nil {
			return &v
		}
		this.another(key, "Long", "number")
	}
	return nil
}

// Json_DoubleOrNull is the nearest Double, and nil for a number past
// one.
func Json_DoubleOrNull(this Json, key string) *float64 {
	if n, ok := number(this, key, "Double"); ok {
		if v, err := strconv.ParseFloat(n, 64); err == nil {
			return &v
		}
		this.another(key, "Double", "number")
	}
	return nil
}

// Json_AtOrNull is a nested object, from the same call as this one.
func Json_AtOrNull(this Json, key string) *Json {
	raw := member(this, key)
	if raw == nil {
		return nil
	}
	if kind(raw) != "object" {
		this.another(key, "Json", kind(raw))
		return nil
	}
	return &Json{string(raw), this.from}
}

// elements is a key's array when each element is of the kind wanted,
// and otherwise nil, with the first that is not logged.
func elements(j Json, key, wanted, of string) *[]json.RawMessage {
	raws := read[[]json.RawMessage](j, key, wanted)
	if raws == nil {
		return nil
	}
	for _, raw := range *raws {
		if kind(raw) != of {
			j.another(key, wanted, kind(raw)+" in an array")
			return nil
		}
	}
	return raws
}

// Json_ListOrNull is an array of objects, and nil when any of its elements
// is not one.
func Json_ListOrNull(this Json, key string) *kogo.List[Json] {
	raws := elements(this, key, "List<Json>", "object")
	if raws == nil {
		return nil
	}
	list := kogo.List[Json]{}
	for _, raw := range *raws {
		list = append(list, Json{string(raw), this.from})
	}
	return &list
}

// Json_StringsOrNull is an array of strings, and nil when any of its
// elements is not one, or is one that no read gives (held).
func Json_StringsOrNull(this Json, key string) *kogo.List[string] {
	raws := elements(this, key, "List<String>", "string")
	if raws == nil {
		return nil
	}
	list := kogo.List[string]{}
	for _, raw := range *raws {
		s, ok := held(raw)
		if !ok {
			this.another(key, "List<String>", unheld+" in an array")
			return nil
		}
		list = append(list, s)
	}
	return &list
}

// readable is what a plain reader answers, Kotlin's pair of the OrNull
// one: the value that one found, or Unreadable naming the key.
func readable[T any](got *T, key string) kogo.Either[HttpFailure, T] {
	if got == nil {
		return kogo.Either_Left[HttpFailure]{Value: HttpFailure_Unreadable{Why: "the answer has no readable " + key}}
	}
	return kogo.Either_Right[T]{Value: *got}
}

func Json_String(this Json, key string) kogo.Either[HttpFailure, string] {
	return readable(Json_StringOrNull(this, key), key)
}
func Json_Long(this Json, key string) kogo.Either[HttpFailure, int64] {
	return readable(Json_LongOrNull(this, key), key)
}
func Json_Double(this Json, key string) kogo.Either[HttpFailure, float64] {
	return readable(Json_DoubleOrNull(this, key), key)
}
func Json_Boolean(this Json, key string) kogo.Either[HttpFailure, bool] {
	return readable(Json_BooleanOrNull(this, key), key)
}
func Json_At(this Json, key string) kogo.Either[HttpFailure, Json] {
	return readable(Json_AtOrNull(this, key), key)
}
func Json_List(this Json, key string) kogo.Either[HttpFailure, kogo.List[Json]] {
	return readable(Json_ListOrNull(this, key), key)
}
func Json_Strings(this Json, key string) kogo.Either[HttpFailure, kogo.List[string]] {
	return readable(Json_StringsOrNull(this, key), key)
}
