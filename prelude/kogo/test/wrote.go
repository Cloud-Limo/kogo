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
// marks its window, the log's newest row at its start and at its end:
// two reads of an index's last entry. Nothing more is read unless the
// test asks: called.wrote() folds the window, called.refused() fails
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
// newest row before it and after it, less the spans a stand-in's first
// block wrote while it was out. It is nil outside a committing test.
type window struct {
	w        *watch
	held     held // the operation or the queue whose writes these are
	from, to int64
	out      [][2]int64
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
// or of a pass of it. One of no tests is an operation that wrote in
// none and whose refused call's list a test read, the first of them.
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

// open starts a window, in a committing test.
func open(op held) *window {
	writes.Lock()
	w := writes.watching
	writes.Unlock()
	if w == nil {
		return nil
	}
	c := &window{w: w, held: op, from: w.at()}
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
	c.to = c.w.at()
	writes.Lock()
	defer writes.Unlock()
	writes.opened = slices.DeleteFunc(writes.opened, func(o *window) bool { return o == c })
	if !answered || !c.grew() {
		return
	}
	l := writes.ledger[c.held]
	if l == nil || l.tests == 0 {
		l = &opLedger{first: c.w}
		writes.ledger[c.held] = l
	}
	if l.last != c.w {
		l.tests++
		l.last = c.w
	}
}

// aside runs a stand-in's first block, whose writes are the test's and
// in no open window's list.
func aside(block func()) {
	writes.Lock()
	open := slices.Clone(writes.opened)
	writes.Unlock()
	if len(open) == 0 {
		block()
		return
	}
	from := open[0].w.at()
	block()
	to := open[0].w.at()
	if to > from {
		writes.Lock()
		for _, c := range open {
			c.out = append(c.out, [2]int64{from, to})
		}
		writes.Unlock()
	}
}

// grew says whether the window's own writes grew the log.
func (c *window) grew() bool {
	n := c.to - c.from
	for _, s := range c.out {
		n -= s[1] - s[0]
	}
	return n > 0
}

// lines is what the window left, a line each. A window the log did
// not grow in costs no read.
func (c *window) lines() kogo.List[string] {
	if !c.grew() {
		return kogo.List[string]{}
	}
	return lines(between(c.w.ctx, c.w.pool, c.from, c.to, c.out))
}

// plain is what .wrote() says outside a committing test.
const plain = "wrote reads what a call left in a committing test's copy, and no call in a committing test gave this answer: make the call in one"

// Called_Wrote is called.wrote(): what the call left in the test's
// copy, a line each. A list with a line, of a call that answered, is
// the operation's list read; a list of a refused call is not, and asks
// for one that is.
func Called_Wrote[A any](this Called[A]) kogo.List[string] {
	var c *window
	switch v := this.(type) {
	case Called_Ok[A]:
		c = v.w
	case Called_Refused:
		c = v.w
	case Called_Forbidden: // the list's check reads alone
		v.w.unshown()
		return kogo.List[string]{}
	}
	if c == nil {
		panic(plain)
	}
	out := c.lines()
	if _, ok := this.(Called_Ok[A]); !ok {
		c.unshown()
	} else if len(out) > 0 {
		c.read()
	}
	return out
}

// unshown puts the operation of a refused call whose list a test read
// in the ledger, where no call of it that answered has yet.
func (c *window) unshown() {
	if c == nil {
		return
	}
	writes.Lock()
	if writes.ledger[c.held] == nil {
		writes.ledger[c.held] = &opLedger{first: c.w}
	}
	writes.Unlock()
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
// whose list no test read, at the first test it wrote in; and each
// operation that wrote in none and of which a test read a refused
// call's list, at that test.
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
		if l.tests == 0 {
			message = fmt.Sprintf("%s was refused where this test reads what .wrote() gives, and no call of it that answered wrote in any test: read .wrote() of a call that answers, or take this one out, since .refused() holds what a refusal wrote and a call the list's check forbade wrote nothing", op.name)
		}
		if op.queue {
			message = fmt.Sprintf("queue %s wrote in %s, and no test reads what a pass of it wrote: give it a test that asserts on what served.wrote() of a pass of serve or serveEach gives", op.name, tests)
		}
		out = append(out, Failure{File: l.first.file, Line: l.first.line, Column: l.first.column, Code: "unread-writes", Test: l.first.sentence, Message: message})
	}
	return out
}
