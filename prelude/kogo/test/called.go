package test

// A SKETCH, never merged (DEV-1622, form 3): the call carries what it
// wrote. Each call in a committing test is a window of the record's
// log (wrote.go): its mark is the log's newest row at the call's start
// and at its end, two reads of an index's last entry. Nothing more is
// read unless the test asks: called.wrote() folds the window as
// wrote(db) { } folds a block; called.refused() fails the test where
// the window holds a write; and at the run's end the runner names each
// operation that wrote in some test and whose list no test read.
//
// KOGO_REFUSED=count logs a refusal that wrote to KOGO_FIND_LOG and
// lets it pass; KOGO_UNREAD=held fails the run where an operation's
// list was never read, and otherwise the end's check is logged alone.

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/prelude/kogo/work"
)

// A window is one call's place in the record: the log's newest row
// before it and after it. It is nil where no record is kept: in a
// plain test, or a run with the record off.
type window struct {
	w        *watch
	op       string // list.row, or "serve queue"
	tag      int64  // where the call's transactions are tagged (KOGO_MARK=tag)
	wrote    bool   // so tagged: whether the record holds a row of the tag's, found at the test's end
	from, to int64
	refusal  bool       // the call was refused
	said     bool       // and refused() read it
	out      [][2]int64 // spans of the log a stand-in's first block wrote, which are the test's
}

// The windows open now, the innermost last: a stand-in's first block
// runs while a call is out, and a call may be made in it.
var opened []*window

// aside runs a stand-in's first block, whose writes are the test's
// and in no open call's list.
func aside(block func()) {
	if len(opened) == 0 {
		block()
		return
	}
	w := opened[0].w
	from := w.at()
	block()
	to := w.at()
	if to > from {
		for _, c := range opened {
			c.out = append(c.out, [2]int64{from, to})
		}
	}
}

// tagging says whether a call is marked by a tag on its transactions,
// which costs no statement at the call, and not by two reads of the
// log's newest row.
var tagging = os.Getenv("KOGO_MARK") == "tag"

// The test's calls, by tag.
var tags []*window

// The test's calls, marked or tagged, for the end's count of refusals
// that wrote and that no refused() read.
var made []*window

// tagged ends a committing test where calls are tagged: one read of
// which tags wrote, for the ledger. Then, either way, it counts each
// refused call that wrote and that no refused() read.
func tagged(w *watch) {
	defer func() {
		for _, c := range made {
			if c.refusal && !c.said && (c.wrote || c.tag == 0 && c.grew()) {
				spent("refused-unread", c.op+" ## "+strings.Join(c.lines("unread"), " | "), 0, w.sentence)
			}
		}
	}()
	if !tagging || len(tags) == 0 {
		return
	}
	start := time.Now()
	rows, err := w.pool.Query(w.ctx, "select distinct call from kogo_test.log where call is not null")
	if err != nil {
		panic(fmt.Sprintf("the runner could not read its record of the test's writes: %v", err))
	}
	for rows.Next() {
		var tag int64
		rows.Scan(&tag)
		c := tags[tag-1]
		c.wrote = true
		c.ledger()
	}
	rows.Close()
	spent("call", "tags", time.Since(start), w.sentence)
}

// grew says whether the call's own writes grew the log. A tagged call
// is read to know.
func (c *window) grew() bool {
	if c.tag > 0 {
		return true
	}
	n := c.to - c.from
	for _, s := range c.out {
		n -= s[1] - s[0]
	}
	return n > 0
}

// The run's ledger of each operation: in how many tests it wrote,
// where it first did, and whether a test read a list of a call of it
// that wrote.
type opLedger struct {
	calls, wrote int
	tests        map[string]bool
	first        string // the first test it wrote in, its sentence
	file         string // and where it is declared
	line         int
	read         bool
}

var ledger = map[string]*opLedger{}

func ledgered(op string) *opLedger {
	if ledger[op] == nil {
		ledger[op] = &opLedger{tests: map[string]bool{}}
	}
	return ledger[op]
}

// at is the record's newest row: its mark.
func (w *watch) at() int64 {
	start := time.Now()
	var n int64
	if err := w.pool.QueryRow(w.ctx, "select coalesce(max(n), 0) from kogo_test.log").Scan(&n); err != nil {
		panic(fmt.Sprintf("the runner could not read its record of the test's writes: %v", err))
	}
	spent("call", "mark", time.Since(start), w.sentence)
	return n
}

// open starts a call's window, where the test keeps a record.
func open(op string) *window {
	if watching == nil || !recording() || os.Getenv("KOGO_MARK") == "off" {
		return nil
	}
	ledgered(op).calls++
	if tagging {
		tags = append(tags, &window{w: watching, op: op, tag: int64(len(tags) + 1)})
		made = append(made, tags[len(tags)-1])
		return tags[len(tags)-1]
	}
	c := &window{w: watching, op: op, from: watching.at()}
	opened = append(opened, c)
	made = append(made, c)
	return c
}

// shut ends it.
func (c *window) shut() {
	if c == nil || c.tag > 0 {
		return
	}
	c.to = c.w.at()
	opened = opened[:len(opened)-1]
	if c.grew() && os.Getenv("KOGO_UNREAD") == "lines" { // what each call that wrote left, for the sketch's count
		spent("wrote-lines", c.op+" ## "+strings.Join(c.lines("ledger"), " | "), 0, c.w.sentence)
	}
	if c.grew() {
		c.ledger()
	}
}

// ledger counts a call that wrote.
func (c *window) ledger() {
	{
		l := ledgered(c.op)
		l.wrote++
		if !l.tests[c.w.sentence] {
			l.tests[c.w.sentence] = true
			if l.first == "" {
				l.first, l.file, l.line = c.w.sentence, c.w.file, c.w.line
			}
		}
	}
}

// lines is what the window left, a line each, as wrote gives a
// block's. A window the log did not grow in costs nothing to read.
func (c *window) lines(use string) kogo.List[string] {
	if !c.grew() {
		return kogo.List[string]{}
	}
	start := time.Now()
	var out kogo.List[string]
	if c.tag > 0 {
		out = lines((&record{}).ofCall(c.w, c.tag))
	} else {
		out = lines((&record{}).between(c.w, c.from, c.to, c.out))
	}
	spent("call", use+" find", time.Since(start), c.w.sentence)
	return out
}

// any says whether a tagged call wrote a row of the record: one read of
// an index's entry, cheaper than its fold.
func (c *window) any() bool {
	start := time.Now()
	var found bool
	if err := c.w.pool.QueryRow(c.w.ctx, "select exists (select from kogo_test.log where call = $1)", c.tag).Scan(&found); err != nil {
		panic(fmt.Sprintf("the runner could not read its record of the test's writes: %v", err))
	}
	spent("call", "refused any", time.Since(start), c.w.sentence)
	return found
}

// Called_Wrote is called.wrote(): what the call left in the
// test's copy, a line each.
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
		panic("wrote reads what a call left in a committing test's copy: call it in a committing test")
	}
	out := c.lines("wrote")
	if len(out) > 0 {
		ledgered(c.op).read = true
	}
	return out
}

// refused holds a refusal to what it says it wrote: nothing, where
// the test said nothing.
func (c *window) refused(message string, said *kogo.List[string]) {
	if c == nil {
		return
	}
	spent("refused-check", c.op, 0, c.w.sentence)
	c.said = true
	if c.tag > 0 && !c.any() {
		return
	}
	got := c.lines("refused")
	want := kogo.List[string]{}
	if said != nil {
		want = *said
	}
	if slices.Equal(got, want) {
		if len(got) > 0 {
			ledgered(c.op).read = true
		}
		return
	}
	spent("refused-wrote", strings.Join(got, " | ")+" ## "+message, 0, c.w.sentence)
	if os.Getenv("KOGO_REFUSED") == "count" {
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

// unread is the run's end: each operation that wrote in some test of
// the run and whose list no test read, as the runner's failures, and
// the ledger's sums to KOGO_FIND_LOG.
func unread() []Failure {
	var ops, called, wrote []string
	for op, l := range ledger {
		if strings.HasPrefix(op, "serve ") {
			spent("ledger", fmt.Sprintf("%s: %d passes, %d wrote, in %d tests", op, l.calls, l.wrote, len(l.tests)), 0, "")
			continue
		}
		called = append(called, op)
		if l.wrote > 0 {
			wrote = append(wrote, op)
			if !l.read {
				ops = append(ops, op)
			}
		}
		spent("ledger", fmt.Sprintf("%s: %d calls, %d wrote, in %d tests, read %v", op, l.calls, l.wrote, len(l.tests), l.read), 0, "")
	}
	spent("ledger", fmt.Sprintf("%d operations called, %d wrote, %d unread", len(called), len(wrote), len(ops)), 0, "")
	sort.Strings(ops)
	var out []Failure
	for _, op := range ops {
		l := ledger[op]
		out = append(out, Failure{File: l.file, Line: l.line, Column: 1, Code: "unread-writes", Test: l.first, Message: fmt.Sprintf(
			"%s wrote in %d tests, this the first, and no test reads what a call of it wrote: give it a test that asserts on what .wrote() gives",
			op, len(l.tests))})
	}
	return out
}

// Serve and ServeEach are measured alone: how many passes write.
func served(queue string, db kogo.Db, pass func(kogo.Db) []work.Served) []work.Served {
	c := open("serve " + queue)
	if c != nil && c.tag > 0 {
		db = db.With(kogo.Tagged(c.w.ctx, fmt.Sprint(c.tag)))
	}
	out := pass(db)
	c.shut()
	return out
}
