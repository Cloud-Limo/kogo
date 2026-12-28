package rpc

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"net/http"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	ktime "github.com/Cloud-Limo/kogo/prelude/kogo/time"
	"github.com/Cloud-Limo/kogo/rt"
)

// Wire types as the emitter writes them: every row of spec/15-operations.md 15.4.

type State string

const (
	State_Offered   State = "Offered"
	State_Confirmed State = "Confirmed"
)

var State_entries = []State{State_Offered, State_Confirmed}

type Stop struct {
	_    struct{} `kogo:"Stop"`
	Name string   `kogo:"name"`
	Back *Stop    `kogo:"back"`
}

type Job struct {
	_       struct{}         `kogo:"Job"`
	Done    bool             `kogo:"done"`
	Number  int32            `kogo:"number"`
	Cents   int64            `kogo:"cents"`
	Rate    float64          `kogo:"rate"`
	Notes   string           `kogo:"notes"`
	Id      kogo.Uuid        `kogo:"id"`
	Day     ktime.LocalDate  `kogo:"day"`
	At      ktime.LocalTime  `kogo:"at"`
	State   State            `kogo:"state"`
	Stops   []Stop           `kogo:"stops"`
	Tip     *int32           `kogo:"tip"`
	Photo   *kogo.ByteArray  `kogo:"photo"`
	Pages   []kogo.ByteArray `kogo:"pages"`
	Nothing rt.Unit          `kogo:"nothing"`
}

var wire = newReader([]any{State_entries})

const job = `{"done":true,"number":-2147483648,"cents":-9007199254740991,"rate":0.1,"notes":"a \"b\"",` +
	`"id":"0195a3c4-5b6d-7e8f-9a0b-1c2d3e4f5a6b","day":"2028-02-29","at":"10:30:45.100","state":"Confirmed",` +
	`"stops":[{"name":"x","back":null},{"name":"y","back":{"name":"z","back":null}}],"tip":7,"photo":"+/8A","pages":["","/w==","//8="],"nothing":{}}`

var jobValue = Job{Done: true, Number: math.MinInt32, Cents: -maxLong, Rate: 0.1, Notes: `a "b"`,
	Id:  kogo.Uuid{0x01, 0x95, 0xa3, 0xc4, 0x5b, 0x6d, 0x7e, 0x8f, 0x9a, 0x0b, 0x1c, 0x2d, 0x3e, 0x4f, 0x5a, 0x6b},
	Day: ktime.LocalDate{Year: 2028, Month: 2, Day: 29}, At: ktime.LocalTime{NanoOfDay: (37845*1000 + 100) * 1e6},
	State: State_Confirmed, Stops: []Stop{{Name: "x"}, {Name: "y", Back: &Stop{Name: "z"}}},
	Tip: rt.Ptr[int32](7), Photo: &kogo.ByteArray{0xfb, 0xff, 0}, Pages: []kogo.ByteArray{{}, {0xff}, {0xff, 0xff}}}

func read(text string) (Job, error) {
	v, err := wire.readBody(reflect.TypeFor[Job](), []byte(text), nil)
	if err != nil {
		return Job{}, err
	}
	return v.Interface().(Job), nil
}

// Each row of the table reads and writes, Unit as {} among them, and
// the largest Int and Long too, and an empty List, which is not Go's
// nil: Postgres would take that as null.
func TestWire(t *testing.T) {
	for text, want := range map[string]Job{
		job: jobValue,
		strings.NewReplacer(`-2147483648`, `2147483647`, `-9007199254740991`, `9007199254740991`, `"done":true`, `"done":false`, `["","/w==","//8="]`, `[]`).Replace(job): func() Job {
			j := jobValue
			j.Number, j.Cents, j.Done, j.Pages = math.MaxInt32, maxLong, false, []kogo.ByteArray{}
			return j
		}(),
	} {
		got, err := read(text)
		if err != nil || !reflect.DeepEqual(got, want) { // rt.Equal has no two ByteArrays equal
			t.Errorf("%s reads as %v (%v)", text, got, err)
		}
		if back := answer("op", want); string(back.body) != `{"type":"ok","value":`+text+`}` {
			t.Errorf("%v writes as %s", want, back.body)
		}
	}
	if back := answer("op", rt.Unit{}); string(back.body) != `{"type":"ok","value":{}}` {
		t.Errorf("Unit writes as %s", back.body)
	}
}

// Reading is strict: each refusal names the key and not the value.
func TestStrict(t *testing.T) {
	for _, c := range [][3]string{
		{`"done":true,`, ``, "input.done is missing"},
		{`"tip":7`, `"tip":7,"secret":1`, "input.secret is not a key of Job"},
		{`"tip":7`, `"tip":7,"Job":{}`, "input.Job is not a key of Job"}, // its class's name, which its tag holds
		{`"done":true`, `"done":1`, "input.done is not true or false"},
		{`-2147483648`, `"-1"`, "input.number is not a number"},
		{`-2147483648`, `1.0`, "input.number is not a whole number"},
		{`-2147483648`, `1e3`, "input.number is not a whole number"},
		{`-2147483648`, `-2147483649`, "input.number does not fit an Int"},
		{`-9007199254740991`, `-9007199254740992`, "input.cents does not fit a Long, which crosses from -9007199254740991 to 9007199254740991"},
		{`-9007199254740991`, `99999999999999999999`, "input.cents does not fit a Long"},
		{`0.1`, `1e400`, "input.rate does not fit a Double"},
		{`"a \"b\""`, `5`, "input.notes is not a string"},
		{`0195a3c4-5b6d`, `0195a3c45-b6d`, "input.id is not a Uuid"},
		{`3e4f5a6b`, `3e4f5a--`, "input.id is not a Uuid"},
		{`"Confirmed"`, `"Secret"`, "input.state is not one of Offered, Confirmed"},
		{`"2028-02-29"`, `"2026-02-29"`, "input.day is not a LocalDate, a day written YYYY-MM-DD"},
		{`"2028-02-29"`, `20260203`, "input.day is not a string"},
		{`"10:30:45.100"`, `"24:00"`, "input.at is not a LocalTime, written HH:mm, HH:mm:ss or HH:mm:ss.SSS"},
		// Not base64: another alphabet's text, a padding left off or too
		// long, white space, and bits left over, which would be a second
		// text of the same bytes.
		{`"+/8A"`, `"Secret!!"`, "input.photo is not base64, padded and on one line"},
		{`"+/8A"`, `"-_8A"`, "input.photo is not base64"},
		{`"/w=="`, `"/w"`, "input.pages[1] is not base64"},
		{`"/w=="`, `"/w="`, "input.pages[1] is not base64"},
		{`"/w=="`, `"/w==="`, "input.pages[1] is not base64"},
		{`"+/8A"`, `"+/8 A"`, "input.photo is not base64"},
		{`"+/8A"`, `"+/8A\n"`, "input.photo is not base64"},
		{`"+/8A"`, `"+/\r8A"`, "input.photo is not base64"},
		{`"/w=="`, `"/x=="`, "input.pages[1] is not base64"},
		{`"+/8A"`, `[251,255,0]`, "input.photo is not a string"},
		{`"/w=="`, `null`, "input.pages[1] is null"},
		{`"name":"z"`, `"name":"z","secret":1`, "input.stops[1].back.secret is not a key of Stop"},
		{`"name":"y"`, `"name":null`, "input.stops[1].name is null"},
		{`"tip":7`, `"tip":[7]`, "input.tip is not a number"},
		{`"stops":[`, `"stops":{},"s":[`, "input.stops is not an array"},
		{`"nothing":{}`, `"nothing":{"secret":1}`, "input.nothing.secret is not a key of Unit"},
		{`"nothing":{}`, `"nothing":[]`, "input.nothing is not an object"},
		// Of two things wrong, the first in the body is named, and a key
		// that is missing last; but text that is not JSON comes first.
		{`"done":true,`, `"secret":1,"done":1,`, "input.secret is not a key of Job"},
		{`"done":true,`, `"rate":"x",`, "input.rate is not a number"},
		{`"done":true,`, `"done":1,x`, "the input is not JSON"},
		{`{"done"`, `[{"done"`, "the input is not JSON"},
		{job, ``, "the input is not JSON"},
		{`"nothing":{}}`, `"nothing":{}} {}`, "the input holds more than one JSON value"},
		{`"nothing":{}}`, `"nothing":{}} x`, "the input is not JSON"},
		// Go's decoder reads each as U+FFFD, which would store another text.
		{`"a \"b\""`, "\"caf\xe9\"", "the input is not UTF-8"},
		{`"a \"b\""`, `"a\ud800b"`, "the input holds half of a surrogate pair"},
		{`"a \"b\""`, `"\udc00\ud800"`, "the input holds half of a surrogate pair"},
		{`"a \"b\""`, `"\ud83d\u0041"`, "the input holds half of a surrogate pair"},
		{`"a \"b\""`, `"\ud83d"`, "the input holds half of a surrogate pair"},
	} {
		text := strings.Replace(job, c[0], c[1], 1)
		if _, err := read(text); err == nil || !strings.HasPrefix(err.Error(), c[2]) || strings.Contains(err.Error(), "Secret") {
			t.Errorf("%s is refused with %v, want %s", text, err, c[2])
		}
	}
	// A pair, an escaped backslash before a u, and U+FFFD itself read
	// as they were sent.
	text := strings.Replace(job, `"a \"b\""`, `"\\ud800 \ud83d\ude00 \ufffd \\\ud83d\ude00"`, 1)
	if j, err := read(text); err != nil || j.Notes != "\\ud800 😀 \ufffd \\😀" {
		t.Errorf("%s reads as %q (%v)", text, j.Notes, err)
	}
	// Of data classes one in another 64 read, and one more does not:
	// job is the first of them.
	for levels, want := range map[int]string{63: "", 64: "is nested past 64 data classes: send fewer, one in another"} {
		stops := strings.Repeat(`{"name":"z","back":`, levels) + "null" + strings.Repeat("}", levels)
		_, err := read(strings.Replace(job, `{"name":"x","back":null}`, stops, 1))
		if got := fmt.Sprint(err); want == "" && err != nil || !strings.HasSuffix(got, want) {
			t.Errorf("%d stops in one another give %v, want %q", levels, err, want)
		}
	}
	// A key given twice is read, the last counting (15.5).
	text = strings.Replace(job, `"tip":7`, `"tip":7,"tip":9`, 1)
	if j, err := read(text); err != nil || j.Tip == nil || *j.Tip != 9 {
		t.Errorf("%s does not read tip as 9 (%v)", text, err)
	}
}

// A body whose read failed is refused though what came of it is JSON,
// and one past the limit is not JSON where what came of it is not.
func TestCutBody(t *testing.T) {
	for text, end := range map[string]error{`{}`: io.ErrUnexpectedEOF, `{x`: &http.MaxBytesError{}} {
		if err := checkText([]byte(text), end, "the input"); fmt.Sprint(err) != "the input is not JSON" {
			t.Errorf("%s, then %v: %v", text, end, err)
		}
	}
}

// A body of the wrong type is kept in no part, neither what is refused
// nor what follows it, so that reading it allocates about its own size
// at most, as one long string does; and an element of a list that reads
// makes no text of its path.
func TestReadMemory(t *testing.T) {
	const n = 1 << 18
	allocated := func(typ reflect.Type, body, want string) uint64 {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err := wire.readBody(typ, []byte(body), nil)
		runtime.ReadMemStats(&after)
		if fmt.Sprint(err) != want {
			t.Errorf("%.20s... gives %v, want %s", body, err, want)
		}
		return after.TotalAlloc - before.TotalAlloc - uint64(len(body)) // but the copy made here
	}
	many := "[" + strings.Repeat("{},", n) + "{}]"
	for body, want := range map[string]string{
		many:                              "input is not an object",
		`{"done":` + many + `}`:           "input.done is not true or false",
		`{"secret":` + many + `}`:         "input.secret is not a key of Job",
		`{"done":1,"stops":` + many + `}`: "input.done is not true or false",
		`{"done":"` + many + `"}`:         "input.done is not true or false",
	} {
		if got := allocated(reflect.TypeFor[Job](), body, want); got > uint64(len(body))*3/2 {
			t.Errorf("%.20s..., %d bytes, allocates %d", body, len(body), got)
		}
	}
	key := strings.Repeat("k", 500) // which each path's text would hold
	list := reflect.StructOf([]reflect.StructField{{Name: "List", Type: reflect.TypeFor[[]bool](), Tag: reflect.StructTag(`kogo:"` + key + `"`)}})
	if got := allocated(list, `{"`+key+`":[`+strings.Repeat("true,", n)+`true]}`, "<nil>"); got > 100*n {
		t.Errorf("a list of %d allocates %d bytes", n, got)
	}
}

// A table that has no check, or lacks an enum's entries that an input
// reaches, fails when the server starts, and one that has them, none though they
// are, does not.
func TestCheck(t *testing.T) {
	job := Db("job", func(kogo.Db, env, Request, Job) kogo.Either[string, rt.Unit] { return nil })
	for _, c := range []struct {
		t    Table[env]
		want string
	}{
		{Table[env]{ours, []Operation[env]{job}, nil}, "the table holds no constants of the enum rpc.State"},
		{Table[env]{ours, []Operation[env]{job}, []any{[]State{}}}, ""},
		{Table[env]{nil, nil, nil}, "the table has no check: a list that a browser calls names one, api name checkedBy check"},
	} {
		func() {
			defer func() {
				if p, _ := recover().(string); p != c.want {
					t.Errorf("panics with %q, want %q", p, c.want)
				}
			}()
			NewHandler(c.t, nil, env{}, nil)
		}()
	}
}

// An answer that holds a Long past JavaScript's exact range, NaN or an
// infinity is a bug: a panic that names where it is.
func TestUnwritable(t *testing.T) {
	for _, c := range []struct {
		change func(*Job)
		want   string
	}{
		{func(j *Job) { j.Cents = maxLong + 1 }, "the answer of op holds a Long past ±9007199254740991, which JavaScript cannot hold exactly; send it as a String at value.cents"},
		{func(j *Job) { j.Cents = -maxLong - 1 }, "at value.cents"},
		{func(j *Job) { j.Rate = math.NaN() }, "holds NaN or an infinity, which JSON has no number for at value.rate"},
		{func(j *Job) { j.Rate = math.Inf(-1) }, "at value.rate"},
	} {
		j := jobValue
		c.change(&j)
		func() {
			defer func() {
				if p, _ := recover().(string); !strings.Contains(p, c.want) {
					t.Errorf("panics with %q, want %q", p, c.want)
				}
			}()
			var b bytes.Buffer
			write(&b, reflect.ValueOf(j), "op", "value")
		}()
	}
}

// A string is written as kotlinx.serialization writes it: & < > and
// U+2028 as themselves, a control character as \u00XX but for the five
// with a short form. Each want is the bytes Kotlin wrote for it.
func TestQuote(t *testing.T) {
	j := jobValue
	j.Notes = "a&b<c>"
	if back := answer("op", j); !bytes.Contains(back.body, []byte(`"notes":"a&b<c>"`)) {
		t.Errorf("a&b<c> writes as %s", back.body)
	}
	for s, want := range map[string]string{
		"\x00\x07\x1f": `\u0000\u0007\u001f`, "\b\t\n\v\f\r": `\b\t\n\u000b\f\r`,
		`"\/`: `\"\\/`, "'=\x7f\u0080\ufeff": "'=\x7f\u0080\ufeff", "\u2028\u2029\U0001f600": "\u2028\u2029\U0001f600",
	} {
		if got := quote(s); got != `"`+want+`"` {
			t.Errorf("%q writes as %s, want %q", s, got, `"`+want+`"`)
		}
	}
}
