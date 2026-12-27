package test

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/prelude/kogo/work"
)

// What a call, or a pass of a queue, wrote (spec/16-tests.md 16.7),
// read from the record (record.go). Each call in a committing test
// marks its window: the log's newest row at its start, and at its end
// the numbers of the rows past it. Nothing more is read unless the
// test asks: called.wrote() folds those rows, called.refused() fails
// the test where the window holds a write it does not name, and with
// Unread set the run's end names each operation or queue that wrote
// and whose list no test read.

// Unread, set by the test main before test.Run, has the run fail,
// unread-writes, for each operation whose calls that answered wrote in
// some test, and each queue whose passes of serve or serveEach did,
// and of which no test read what was written (spec/16-tests.md 16.7).
var Unread bool

// The committing test at hand: its copy's pool, and where it is.
type watch struct {
	ctx          context.Context
	pool         *pgxpool.Pool
	sentence     string
	file         string
	line, column int
}

// A window is one call's or one pass's place in the record: the log's
// newest row before it, and the rows past that seen when it ended, less
// those a stand-in's first block committed while it was out. A row an
// outer call commits later, though numbered among them, is not its own.
// It is nil outside a committing test.
type window struct {
	w    *watch
	held held // the operation or the queue whose writes these are
	from int64
	out  []int64 // never nil, which Postgres would read as null
	rows []int64 // set by shut
}

// The state of the run's record: the test at hand, the windows open
// now, the innermost last, since a first block runs while a call is
// out and may make one; and the ledger of each operation called and
// each queue served.
var writes = struct {
	sync.Mutex
	watching *watch
	opened   []*window
	ledger   map[held]*opLedger
}{ledger: map[held]*opLedger{}}

// What a line of the ledger is of: an operation, list.row, or a queue
// by its name, whose passes of serve and serveEach are held as an
// operation's calls.
type held struct {
	name  string
	queue bool
}

// A line of the ledger: the tests it wrote in, the first of them, and
// whether a test read a list that wrote, of a call of it that answered
// or of a pass of it.
type opLedger struct {
	tests       int
	first, last *watch
	read        bool
}

// at is the record's newest row.
func (w *watch) at() int64 {
	var n int64
	if err := w.pool.QueryRow(w.ctx, "select coalesce(max(n), 0) from kogo_test.log").Scan(&n); err != nil {
		panic(fmt.Sprintf("the runner could not read its record of the test's writes: %v", err))
	}
	return n
}

// past is the numbers of the record's rows past from, but for those
// left out.
func (w *watch) past(from int64, out []int64) []int64 {
	var rows []int64
	if err := w.pool.QueryRow(w.ctx, "select array_agg(n) from kogo_test.log where n > $1 and n <> all($2)", from, out).Scan(&rows); err != nil {
		panic(fmt.Sprintf("the runner could not read its record of the test's writes: %v", err))
	}
	return rows
}

// open starts a window, in a committing test.
func open(op held) *window {
	writes.Lock()
	w := writes.watching
	writes.Unlock()
	if w == nil {
		return nil
	}
	c := &window{w: w, held: op, from: w.at(), out: []int64{}}
	writes.Lock()
	writes.opened = append(writes.opened, c)
	writes.Unlock()
	return c
}

// shut ends it, and puts the write of an operation's call that
// answered, or of a pass of a queue's, in the ledger: a refusal's
// write is refused()'s to hold.
func (c *window) shut(answered bool) {
	if c == nil {
		return
	}
	writes.Lock()
	defer writes.Unlock()
	c.rows = c.w.past(c.from, c.out) // under the lock: a block still running may add to out
	writes.opened = slices.DeleteFunc(writes.opened, func(o *window) bool { return o == c })
	if !answered || len(c.rows) == 0 {
		return
	}
	l := writes.ledger[c.held]
	if l == nil {
		l = &opLedger{first: c.w}
		writes.ledger[c.held] = l
	}
	if l.last != c.w {
		l.tests++
		l.last = c.w
	}
}

// aside runs a stand-in's first block, whose writes are the test's and
// in no open window's list. The rows left out are those seen after it
// and not before it, each by its number: a row is numbered when it is
// written and seen when it commits, so one the call wrote before it
// asked, in a transaction still open, may be numbered among them and
// is the call's.
func aside(block func()) {
	writes.Lock()
	open := slices.Clone(writes.opened)
	writes.Unlock()
	if len(open) == 0 {
		block()
		return
	}
	w := open[0].w
	from := w.at()
	block()
	its := w.past(from, []int64{})
	writes.Lock()
	for _, c := range open {
		c.out = append(c.out, its...)
	}
	writes.Unlock()
}

// lines is what the window left, a line each. A window the log did
// not grow in costs no read.
func (c *window) lines() kogo.List[string] {
	if len(c.rows) == 0 {
		return kogo.List[string]{}
	}
	return lines(between(c.w.ctx, c.w.pool, c.rows))
}

// plain is what .wrote() says outside a committing test.
const plain = "wrote reads what a call left in a committing test's copy, and no call in a committing test gave this answer: make the call in one"

// Called_Wrote is called.wrote(): what the call left in the test's
// copy, a line each. A list with a line, of a call that answered, is
// the operation's list read.
func Called_Wrote[A any](this Called[A]) kogo.List[string] {
	var c *window
	switch v := this.(type) {
	case Called_Ok[A]:
		c = v.w
	case Called_Refused:
		c = v.w
	case Called_Forbidden: // the list's check reads alone
		return kogo.List[string]{}
	}
	if c == nil {
		panic(plain)
	}
	out := c.lines()
	if _, ok := this.(Called_Ok[A]); ok && len(out) > 0 {
		c.read()
	}
	return out
}

// read marks the window's line of the ledger read.
func (c *window) read() {
	writes.Lock()
	if l := writes.ledger[c.held]; l != nil {
		l.read = true
	}
	writes.Unlock()
}

// Served_Wrote is served.wrote(): what a pass of serve, or the pass
// for a row's value of serveEach, left in the test's copy, a line
// each. A list with a line is the queue's list read.
func Served_Wrote(this work.Served) kogo.List[string] {
	c, _ := work.Mark(this).(*window)
	if c == nil {
		panic("wrote reads what a pass of serve or serveEach left in a committing test's copy, and neither gave this Served in a committing test: serve the queue in one")
	}
	out := c.lines()
	if len(out) > 0 {
		c.read()
	}
	return out
}

// refused holds a refusal to what it says it wrote: nothing, where the
// test said nothing.
func (c *window) refused(said *kogo.List[string]) {
	want := kogo.List[string]{}
	if said != nil {
		want = *said
	}
	if c == nil {
		if len(want) > 0 {
			panic(plain)
		}
		return
	}
	got := c.lines()
	if slices.Equal(got, want) {
		return
	}
	if said == nil {
		panic(fmt.Sprintf("the call was refused and wrote %s: a refusal writes nothing, and where this one must, say what it writes: .refused(wrote = listOf(%s))",
			strings.Join(got, ", "), quoted(got)))
	}
	panic(fmt.Sprintf("the call was refused and wrote [%s], not [%s]", strings.Join(got, ", "), strings.Join(want, ", ")))
}

func quoted(lines []string) string {
	q := make([]string, len(lines))
	for i, l := range lines {
		q[i] = fmt.Sprintf("%q", l)
	}
	return strings.Join(q, ", ")
}

// unread is the run's end, where the test main set Unread: each
// operation, then each queue, that wrote in some test of the run and
// whose list no test read, at the first test it wrote in.
func unread() []Failure {
	writes.Lock()
	defer writes.Unlock()
	var ops []held
	for op, l := range writes.ledger {
		if !l.read {
			ops = append(ops, op)
		}
	}
	sort.Slice(ops, func(i, j int) bool { return ops[i].name < ops[j].name })
	var out []Failure
	for _, op := range ops {
		l := writes.ledger[op]
		tests := fmt.Sprintf("%d tests, this the first", l.tests)
		if l.tests == 1 {
			tests = "1 test, this one"
		}
		message := fmt.Sprintf("%s wrote in %s, and no test reads what a call of it wrote: give it a test that asserts on what .wrote() gives", op.name, tests)
		if op.queue {
			message = fmt.Sprintf("queue %s wrote in %s, and no test reads what a pass of it wrote: give it a test that asserts on what served.wrote() of a pass of serve or serveEach gives", op.name, tests)
		}
		out = append(out, Failure{File: l.first.file, Line: l.first.line, Column: l.first.column, Code: "unread-writes", Test: l.first.sentence, Message: message})
	}
	return out
}
