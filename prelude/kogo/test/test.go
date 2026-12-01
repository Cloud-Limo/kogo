// Package test is the Go behind Kogo's package kogo.test, in
// prelude/test.kg, and the runner of kogo test (spec.md section 16).
package test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	khttp "github.com/Cloud-Limo/kogo/prelude/kogo/http"
	"github.com/Cloud-Limo/kogo/rt"
)

// A Test is a sentence saying what it shows, and the block that
// shows it.
type Test[E any] struct {
	sentence string
	body     func(kogo.Tx, E) rt.Unit // a test's, in one transaction rolled back
	commits  func(kogo.Db, E) rt.Unit // a committing test's, on a database of its own
}

func Test_String_SerializableTxEToUnit[E any](sentence string, body func(kogo.Tx, E) rt.Unit) Test[E] {
	return Test[E]{sentence: sentence, body: body}
}

// Committing is committing(sentence) { db, env -> } (DEV-1141, run 4
// of 1 Dec 2026; research).
func Committing[E any](sentence string, body func(kogo.Db, E) rt.Unit) Test[E] {
	return Test[E]{sentence: sentence, commits: body}
}

// A Refusal is what Postgres said of a statement that tx.refusal ran.
type Refusal = kogo.Refusal

func Refusal_SqlState(this Refusal) string    { return this.SqlState }
func Refusal_Constraint(this Refusal) *string { return this.Constraint }
func Refusal_Message(this Refusal) string     { return this.Message }

// A Placed is a test and where its val is declared.
type Placed[E any] struct {
	Test         Test[E]
	File         string
	Line, Column int
}

// At places a test: the emitter's call, for each name of a list.
func At[E any](t Test[E], file string, line, column int) Placed[E] {
	return Placed[E]{t, file, line, column}
}

// A List is a tests list: its Kogo name, as package.name, and where
// it is declared.
type List[E any] struct {
	Name         string
	File         string
	Line, Column int
	Tests        []Placed[E]
}

// A list registered, with how to run it given the environments.
type registered struct {
	list    List[struct{}] // the list without its tests: name and place
	matches func(env any) bool
	run     func(ctx context.Context, pool *pgxpool.Pool, c *copies, env any, enc *json.Encoder) (failed int)
}

var lists []registered

// Register makes a list one that Run runs: the emitter's
// initializer of each list's var, so that every list linked into the
// test main runs without the main naming it.
func Register[E any](l List[E]) List[E] {
	lists = append(lists, registered{
		List[struct{}]{Name: l.Name, File: l.File, Line: l.Line, Column: l.Column},
		func(env any) bool { _, ok := env.(E); return ok },
		func(ctx context.Context, pool *pgxpool.Pool, c *copies, env any, enc *json.Encoder) (failed int) {
			for _, t := range l.Tests {
				if f := run(ctx, kogo.NewDb(ctx, pool), c, env.(E), t); f != nil {
					failed++
					enc.Encode(f)
				}
			}
			return failed
		},
	})
	return l
}

// A Failure is a test that failed, as kogo test prints it: where the
// test is declared, its sentence, the panic that ended it and the
// Kogo line the panic came from.
type Failure struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Code    string `json:"code"`
	Test    string `json:"test"`
	Message string `json:"message"`
	At      string `json:"at"`
}

// Run runs each test of every registered list, with the first of
// envs that is the list's environment: a test in a transaction of its
// own on pool, which is rolled back however the test ends, and a
// committing test on a copy of the database template, made for it and
// dropped after it (copies). It writes each failure
// to out, one JSON object a line. A list no env is the environment of
// fails, as does a list that kogo test named in KOGO_TEST_LISTS and
// the test main does not link. It gives how many tests and lists
// failed, which the application's test main makes its exit status: 1
// for any. It panics on a pool the handler would refuse
// (kogo.CheckPool), so that tests run as the program does.
func Run(ctx context.Context, pool *pgxpool.Pool, template string, out io.Writer, envs ...any) (failed int) {
	kogo.CheckPool(pool)
	c := &copies{pool: pool, template: template}
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	linked := map[string]bool{}
	for _, l := range lists {
		linked[l.list.Name] = true
		i := slices.IndexFunc(envs, l.matches)
		if i < 0 {
			failed++
			enc.Encode(Failure{File: l.list.File, Line: l.list.Line, Column: l.list.Column, Code: "no-env", Test: l.list.Name,
				Message: fmt.Sprintf("the test main gives test.Run no environment of the type that tests list %s takes: pass one", l.list.Name)})
			continue
		}
		// An action runs during a test that serves a queue, so a
		// test's handles reach this machine and nothing beyond it.
		if where := outside(reflect.ValueOf(envs[i]), l.list.Name); where != "" {
			failed++
			enc.Encode(Failure{File: l.list.File, Line: l.list.Line, Column: l.list.Column, Code: "outside", Test: l.list.Name, Message: where})
			continue
		}
		failed += l.run(ctx, pool, c, envs[i], enc)
	}
	c.end(ctx)
	for list := range strings.Lines(os.Getenv("KOGO_TEST_LISTS")) {
		f := strings.Split(strings.TrimSuffix(list, "\n"), "\t") // name, file, line, column
		if !linked[f[0]] && len(f) == 4 {
			name := f[0]
			line, _ := strconv.Atoi(f[2])
			column, _ := strconv.Atoi(f[3])
			failed++
			enc.Encode(Failure{File: f[1], Line: line, Column: column, Code: "not-linked", Test: name,
				Message: fmt.Sprintf("the test main does not import the package of tests list %s, so its tests did not run: import it, as _ if need be", name)})
		}
	}
	return failed
}

// run runs one test. A panic fails it, and only here is one caught:
// the test is over by then.
func run[E any](ctx context.Context, db kogo.Db, c *copies, env E, t Placed[E]) (failure *Failure) {
	// For a run that measures (DEV-1141): each test's time, a line a
	// test, appended to the file KOGO_TEST_TIMES_FILE names: the whole,
	// then for a committing test the copy, the first connection and the
	// drop, in microseconds.
	var spent copyTimes
	if path := os.Getenv("KOGO_TEST_TIMES_FILE"); path != "" {
		defer func(start time.Time) {
			if f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
				fmt.Fprintf(f, "%s\t%d\t%d\t%d\t%d\t%s\n", t.File, time.Since(start).Microseconds(),
					spent.copy.Microseconds(), spent.connect.Microseconds(), spent.drop.Microseconds(), t.Test.sentence)
				f.Close()
			}
		}(time.Now())
	}
	var dropped error // a committing test's copy that could not be dropped
	defer func() {
		if p := recover(); p != nil {
			failure = &Failure{t.File, t.Line, t.Column, "test-failed", t.Test.sentence, fmt.Sprint(p), kogoLine()}
		}
		if dropped != nil && failure == nil {
			failure = &Failure{t.File, t.Line, t.Column, "test-failed", t.Test.sentence, "the test's copy of the template could not be dropped: " + dropped.Error(), ""}
		}
		// A stand-in the test made ends with it, and what was wrong
		// with one fails a test that would otherwise pass.
		if wrong := endStandIns(); len(wrong) > 0 && failure == nil {
			failure = &Failure{t.File, t.Line, t.Column, "test-failed", t.Test.sentence, strings.Join(wrong, "; "), ""}
		}
	}()
	if t.Test.commits != nil {
		own, drop := c.open(ctx, &spent)
		defer func() { dropped = drop() }()
		t.Test.commits(own, env)
		return nil
	}
	pool = db
	kogo.RolledBack(db, func(tx kogo.Tx) { t.Test.body(tx, env) })
	return nil
}

// kogoLine gives the innermost Kogo line of the panic at hand, as
// file:line, from the emitted Go's line directives; "" if none.
func kogoLine() string {
	pcs := make([]uintptr, 64)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
	for {
		f, more := frames.Next()
		if strings.HasSuffix(f.File, ".kg") {
			return fmt.Sprintf("%s:%d", f.File, f.Line)
		}
		if !more {
			return ""
		}
	}
}

// outside names the first handle of env, or of a data class it holds,
// whose service is not on this machine; "" where there is none.
func outside(env reflect.Value, list string) string {
	if h, ok := env.Interface().(khttp.Http); ok {
		if address, local := h.Local(); !local {
			return fmt.Sprintf("the environment of tests list %s holds a handle to %s: a test's handles reach this machine alone, since a test that serves a queue really calls its act; give the test main's environment an address on localhost, and a test a stand-in", list, address)
		}
		return ""
	}
	if env.Kind() == reflect.Struct {
		for i := range env.NumField() {
			if f := env.Field(i); f.CanInterface() {
				if where := outside(f, list); where != "" {
					return where
				}
			}
		}
	}
	return ""
}
