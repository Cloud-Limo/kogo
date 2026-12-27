// Package test is the Go behind Kogo's package kogo.test, in
// prelude/test.kg, and the runner of kogo test (spec/16-tests.md).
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

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// A Test is a sentence saying what it shows, and the block that
// shows it.
type Test[E any] struct {
	sentence string
	body     func(kogo.Tx, E) rt.Unit // a test's, in one transaction rolled back
	commits  func(kogo.Db, E) rt.Unit // a committing test's, on a database of its own
}

// A Refusal is what Postgres said of a statement that tx.refusal ran.
type Refusal = kogo.Refusal

func Refusal_SqlState(this Refusal) string    { return this.SqlState }
func Refusal_Constraint(this Refusal) *string { return this.Constraint }
func Refusal_Message(this Refusal) string     { return this.Message }

// A Placed is a test and where it is declared.
type Placed[E any] struct {
	Test         Test[E]
	File         string
	Line, Column int
}

// Rolled is test "sentence" { tx, env -> } (spec/16-tests.md 16.1),
// declared at file:line:column: the emitter's, for each test of a file.
func Rolled[E any](sentence, file string, line, column int, body func(kogo.Tx, E) rt.Unit) Placed[E] {
	return Placed[E]{Test[E]{sentence: sentence, body: body}, file, line, column}
}

// Committing is committing "sentence" { db, env -> } (spec/16-tests.md 16.1).
func Committing[E any](sentence, file string, line, column int, body func(kogo.Db, E) rt.Unit) Placed[E] {
	return Placed[E]{Test[E]{sentence: sentence, commits: body}, file, line, column}
}

// A List is the tests of one test file: its name as kogo was given
// it, where its environment is stated, and its tests in its order.
type List[E any] struct {
	Name         string
	Line, Column int
	Tests        []Placed[E]
}

// A test file registered, with how to run it given the environments.
type registered struct {
	list    List[struct{}] // the list without its tests: file and place
	matches func(env any) bool
	run     func(ctx context.Context, pool *pgxpool.Pool, c *copies, env any, enc *json.Encoder) (ran, failed int)
}

var lists []registered

// Register makes a test file's list one that Run runs: the emitter's
// initializer of each test file's var, so that every test file linked
// into the test main runs without the main naming it.
func Register[E any](l List[E]) List[E] {
	lists = append(lists, registered{
		List[struct{}]{Name: l.Name, Line: l.Line, Column: l.Column},
		func(env any) bool { _, ok := env.(E); return ok },
		func(ctx context.Context, pool *pgxpool.Pool, c *copies, env any, enc *json.Encoder) (ran, failed int) {
			for _, t := range l.Tests {
				ran++
				if f := run(ctx, kogo.NewDb(ctx, pool), c, env.(E), t); f != nil {
					failed++
					enc.Encode(f)
				}
			}
			return ran, failed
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

// Run runs each test of every registered test file, in the file's
// order, with the first of envs that is the file's environment: a
// test in a transaction of its own on pool, which is rolled back
// however the test ends, and a committing test on a copy of Template,
// made for it and dropped after it (copies.go). It writes each failure
// to out, one JSON object a line, and when none failed one plain line
// of how many tests ran (ranLine). A file no env is the environment of
// fails, as does a file whose environment holds a handle to anywhere
// but this machine (outside), and a file that kogo test named in
// KOGO_TEST_FILES and the test main does not link. It gives how many
// tests and files failed, which the application's test main makes its exit status: 1
// for any. When kogo test names files in KOGO_TEST_ONLY, those alone
// run, Unreached and Unread, which read the whole run, are not asked,
// and the last line, whatever failed, says the run was partial. It panics on a pool the handler would refuse
// (kogo.CheckPool), so that tests run as the program does, but for the
// role it logs in as, which is not asked about.
func Run(ctx context.Context, pool *pgxpool.Pool, out io.Writer, envs ...any) (failed int) {
	kogo.CheckPool(pool, false)
	c := &copies{pool: pool, template: Template}
	defer c.end(ctx)
	writes.Lock()
	writes.ledger = map[held]*opLedger{}
	writes.Unlock()
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	linked := map[string]bool{}
	ran, chosen := 0, 0
	only := os.Getenv("KOGO_TEST_ONLY")
	for _, l := range lists {
		linked[l.list.Name] = true
		if only != "" && !slices.Contains(strings.Split(only, "\n"), l.list.Name) {
			continue
		}
		chosen++
		i := slices.IndexFunc(envs, l.matches)
		if i < 0 {
			failed++
			enc.Encode(Failure{File: l.list.Name, Line: l.list.Line, Column: l.list.Column, Code: "no-env",
				Message: fmt.Sprintf("the test main gives test.Run no environment of the type that the tests of %s take: pass one", l.list.Name)})
			continue
		}
		// A test's handles reach this machine and nothing beyond it, so
		// that no test reaches a real service (16.4).
		if where := outside(reflect.ValueOf(envs[i]), l.list.Name); where != "" {
			failed++
			enc.Encode(Failure{File: l.list.Name, Line: l.list.Line, Column: l.list.Column, Code: "outside", Message: where})
			continue
		}
		r, f := l.run(ctx, pool, c, envs[i], enc)
		ran, failed = ran+r, failed+f
	}
	for list := range strings.Lines(os.Getenv("KOGO_TEST_FILES")) {
		f := strings.Split(strings.TrimSuffix(list, "\n"), "\t") // file, package, line, column
		if !linked[f[0]] && len(f) == 4 {
			line, _ := strconv.Atoi(f[2])
			column, _ := strconv.Atoi(f[3])
			failed++
			enc.Encode(Failure{File: f[0], Line: line, Column: column, Code: "not-linked",
				Message: fmt.Sprintf("the test main does not link package %s, so the tests of %s did not run: import the package kogo test writes at its <out>, which links every test file", f[1], f[0])})
		}
	}
	if Unreached && only == "" {
		for _, f := range unreached() {
			failed++
			enc.Encode(f)
		}
	}
	if Unread && only == "" {
		for _, f := range unread() {
			failed++
			enc.Encode(f)
		}
	}
	if only != "" {
		fmt.Fprintf(out, "partial run, %d of %d test files: tests ran %d, failed %d\n", chosen, len(lists), ran, failed)
	} else if failed == 0 {
		fmt.Fprintln(out, ranLine(ran))
	}
	return failed
}

// ranLine is the last line of a run in which no test failed, plain
// text after the JSON of none: how many tests ran.
func ranLine(ran int) string {
	switch ran {
	case 0:
		return "0 tests ran: none was found"
	case 1:
		return "1 test ran, and passed"
	}
	return strconv.Itoa(ran) + " tests ran, and all passed"
}

// run runs one test. A panic fails it, and only here is one caught:
// the test is over by then.
func run[E any](ctx context.Context, db kogo.Db, c *copies, env E, t Placed[E]) (failure *Failure) {
	var dropped error // a committing test's copy that could not be dropped
	newCalls()        // uncalled reads the calls of its own test
	defer func() {
		if p := recover(); p != nil {
			failure = &Failure{t.File, t.Line, t.Column, "test-failed", t.Test.sentence, fmt.Sprint(p), kogoLine()}
		}
		// A stand-in the test made ends with it, and what was wrong
		// with one fails a test that would otherwise pass, at the line
		// of the first fault. A test that failed itself keeps its own
		// message and line, and the faults follow the message: they
		// are often its cause.
		if wrong := endStandIns(); len(wrong) > 0 {
			words := make([]string, len(wrong))
			for i, w := range wrong {
				words[i] = w.message
			}
			if failure == nil {
				failure = &Failure{t.File, t.Line, t.Column, "test-failed", t.Test.sentence, strings.Join(words, "; "), wrong[0].at}
			} else {
				failure.Message += "; " + strings.Join(words, "; ")
			}
		}
		if dropped != nil && failure == nil {
			failure = &Failure{t.File, t.Line, t.Column, "test-failed", t.Test.sentence, "the test's copy of the template could not be dropped: " + dropped.Error(), ""}
		}
	}()
	if t.Test.commits != nil {
		pool, drop := c.open(ctx)
		defer func() { dropped = drop() }()
		writes.Lock()
		writes.watching = &watch{ctx, pool, t.Test.sentence, t.File, t.Line, t.Column}
		writes.opened = nil
		writes.Unlock()
		defer func() {
			writes.Lock()
			writes.watching = nil
			writes.opened = nil // a call that panicked left its window open
			writes.Unlock()
		}()
		t.Test.commits(kogo.NewDb(ctx, pool), env)
		return nil
	}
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
