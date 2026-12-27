package command

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	ktime "github.com/Cloud-Limo/kogo/prelude/kogo/time"
	"github.com/Cloud-Limo/kogo/rt"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Kind and Every are written as the emitter writes an enum and a data
// class.
type Kind string

const (
	Kind_small Kind = "small"
	Kind_large Kind = "large"
)

var Kind_entries = []Kind{Kind_small, Kind_large}

type Every struct {
	_     struct{}        `kogo:"Every"`
	On    bool            `kogo:"on"`
	Count int32           `kogo:"count"`
	Big   int64           `kogo:"big"`
	Ratio float64         `kogo:"ratio"`
	Name  string          `kogo:"name"`
	Id    kogo.Uuid       `kogo:"id"`
	Day   ktime.LocalDate `kogo:"day"`
	At    ktime.LocalTime `kogo:"at"`
	Kind  Kind            `kogo:"kind"`
	Note  *string         `kogo:"note"`
	Limit *int32          `kogo:"limit"`
}

var list = List[rt.Unit]{Commands: []Command[rt.Unit]{
	Of("every", func(_ kogo.Db, _ rt.Unit, e Every) kogo.Either[string, string] {
		return kogo.Either_Right[string]{Value: rt.ToString(e)}
	}),
	Of("none", func(kogo.Db, rt.Unit, rt.Unit) kogo.Either[string, string] {
		return kogo.Either_Right[string]{Value: "done"}
	}),
	Of("refuse", func(kogo.Db, rt.Unit, rt.Unit) kogo.Either[string, string] {
		return kogo.Either_Left[string]{Value: "No."}
	}),
}, Enums: []any{Kind_entries}}

func run(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := Run(kogo.Db{}, rt.Unit{}, list, args[0], args[1:], &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// every is a flag for each property of Every, each given, and Every's
// flags as a refusal lists them.
var every = []string{"every", "--on", "true", "--count", "-7", "--big", "9007199254740991", "--ratio", "2.5",
	"--name", "Zoë, \"quoted\"", "--id", "00000000-0000-0000-0000-00000000000a", "--day", "2028-02-29",
	"--at", "10:30:45.5", "--kind", "large", "--note", "", "--limit", "3"}

const listed = `every's flags:
  --on
  --count
  --big
  --ratio
  --name
  --id
  --day
  --at
  --kind
  --note, or left out
  --limit, or left out
`

// with is every with the value of flag replaced.
func with(flag, value string) []string {
	args := append([]string{}, every...)
	for i := range args {
		if args[i] == flag {
			args[i+1] = value
		}
	}
	return args
}

// Each type a flag takes is read as an operation's JSON value is
// (spec/15-operations.md 15.4), and a nullable flag left out is null.
func TestRead(t *testing.T) {
	code, out, errs := run(every...)
	want := `Every(on=true, count=-7, big=9007199254740991, ratio=2.5, name=Zoë, "quoted", id=00000000-0000-0000-0000-00000000000a, day=2028-02-29, at=10:30:45.500, kind=large, note=, limit=3)` + "\n"
	if code != 0 || out != want || errs != "" {
		t.Errorf("exit %d\n got %s%s\nwant %s", code, out, errs, want)
	}
	code, out, _ = run(every[:len(every)-4]...)
	if want := "kind=large, note=null, limit=null)\n"; code != 0 || !strings.HasSuffix(out, want) {
		t.Errorf("nullable flags left out: exit %d, %s, want ...%s", code, out, want)
	}
	// A String flag is its text, whatever it looks like.
	code, out, _ = run(with("--name", "true")...)
	if code != 0 || !strings.Contains(out, "name=true,") {
		t.Errorf("a String that reads as true: exit %d, %s", code, out)
	}
}

// A flag that is not the command's, one that is missing, and one
// whose value does not read are refused before the command runs, with
// its flags listed; so are a flag given twice or with no value.
func TestRefused(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{append(every, "--colour", "red"), "--colour is not a flag of the command"},
		{append(every, "red"), "red is not a flag of the command"},
		{append([]string{"every", "-on", "true"}, every[3:]...), "-on is not a flag of the command"},
		{append([]string{"every"}, every[3:]...), "--on is missing"},
		{every[:len(every)-1], "--limit has no value"},
		{append(every, "--on", "false"), "--on is given twice"},
		{with("--on", "yes"), "--on is not true or false"},
		{with("--on", "1"), "--on is not true or false"},
		{with("--count", "1.0"), "--count is not a whole number"},
		{with("--count", "2147483648"), "--count does not fit an Int"},
		{with("--count", "seven"), "--count is not a number"},
		{with("--big", "9007199254740992"), "--big does not fit a Long"},
		{with("--ratio", "NaN"), "--ratio is not a number"},
		{with("--ratio", "1e400"), "--ratio does not fit a Double"},
		{with("--id", "a"), "--id is not a Uuid"},
		{with("--day", "2026-02-30"), "--day is not a LocalDate"},
		{with("--at", "24:00"), "--at is not a LocalTime"},
		{with("--kind", "Large"), "--kind is not one of small, large"},
		{with("--limit", "null"), "--limit is not a number"},
		{with("--name", "\xff"), "--name is not UTF-8"},
	} {
		code, out, errs := run(c.args...)
		if want := "every: " + c.want; code != 1 || out != "" || !strings.HasPrefix(errs, want) || !strings.HasSuffix(errs, "\n"+listed) {
			t.Errorf("%q: exit %d, %s%s\nwant exit 1 and %s ...\n%s", c.args, code, out, errs, want, listed)
		}
	}
	if code, _, errs := run("none", "--x", "1"); code != 1 || errs != "none: --x is not a flag of the command\nnone takes no flag\n" {
		t.Errorf("a flag of a command that takes none: exit %d, %s", code, errs)
	}
}

// told is a handle that keeps the call it was made for.
type told struct{ kogo.Call }

func (told) For(c kogo.Call) any { return told{c} }

// A command's handles name it and have no end but their own, and one
// they cannot be told through is refused before the command runs.
func TestHandlesServeTheirCommand(t *testing.T) {
	type env struct{ Log told }
	var got told
	Run(kogo.Db{}, env{}, List[env]{Commands: []Command[env]{Of("none", func(_ kogo.Db, e env, _ rt.Unit) kogo.Either[string, string] {
		got = e.Log
		return kogo.Either_Right[string]{}
	})}}, "none", nil, io.Discard, io.Discard)
	if fmt.Sprint(got.Log) != "[command none]" || !got.By.IsZero() {
		t.Errorf("a command's handle is told %+v", got)
	}
	defer func() {
		if p := fmt.Sprint(recover()); !strings.Contains(p, "holds a handle") {
			t.Errorf("a list of handles: %s", p)
		}
	}()
	Run(kogo.Db{}, kogo.List[told]{{}}, List[kogo.List[told]]{Commands: []Command[kogo.List[told]]{
		Of("none", func(kogo.Db, kogo.List[told], rt.Unit) kogo.Either[string, string] { panic("it ran") })}}, "none", nil, io.Discard, io.Discard)
}

// A command is not run on a pool that reads a statement otherwise than
// kogo check did (spec/15-operations.md 15.5).
func TestRunChecksDb(t *testing.T) {
	url := os.Getenv("KOGO_TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://kogo:kogo@127.0.0.1/kogo_test"
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	cfg.ConnConfig.RuntimeParams["standard_conforming_strings"] = "off"
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	defer func() {
		if p := fmt.Sprint(recover()); !strings.HasPrefix(p, "the pool's sessions have standard_conforming_strings off") {
			t.Errorf("the command ran, or was refused with %s", p)
		}
	}()
	Run(kogo.NewDb(context.Background(), pool), rt.Unit{}, list, "none", nil, io.Discard, io.Discard)
}

// The outcome is the exit code: a Right printed with 0, a Left on
// stderr with 1; a name no command has lists the commands. A panic's
// exit 2 is Go's own, tested from a built program (cmd/kogo).
func TestOutcome(t *testing.T) {
	for _, c := range []struct {
		args      []string
		code      int
		out, errs string
	}{
		{[]string{"none"}, 0, "done\n", ""},
		{[]string{"refuse"}, 1, "", "No.\n"},
		{[]string{"nothing"}, 1, "", `"nothing" is no command: name one of every, none, refuse` + "\n"},
		{[]string{""}, 1, "", `"" is no command: name one of every, none, refuse` + "\n"},
	} {
		code, out, errs := run(c.args...)
		if code != c.code || out != c.out || errs != c.errs {
			t.Errorf("%q: exit %d, %q, %q; want %d, %q, %q", c.args, code, out, errs, c.code, c.out, c.errs)
		}
	}
}
