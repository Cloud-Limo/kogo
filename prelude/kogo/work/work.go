// Package work is the Go behind Kogo's package kogo.work, in
// prelude/work.kg, and the runner of doc/work.md, "Workers". A queue
// is a job or an effect, a work list names the queues a worker serves
// and the function that alerts, and each queue is served on its own,
// a row at a time, in a loop of its own. The emitter writes a queue's
// entry from its job or effect form, and this Go calls the
// application's functions in order.
//
// It reads the time only from the environment's one Clock, and waits
// only through the Wait it is handed; its SQL takes the time as a
// parameter and never says now().
package work

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	ktime "github.com/Cloud-Limo/kogo/prelude/kogo/time"
	"github.com/Cloud-Limo/kogo/rt"
	"github.com/jackc/pgx/v5/pgconn"
)

// Act, Failure, Alert, Outcome, Served and Queue are
// prelude/work.kg's, written here as the emitter would write them.

type Act[R any] interface{}

type Act_Success[R any] struct {
	_      struct{} `kogo:"Success"`
	Result R        `kogo:"result"`
}

type Act_More[R any] struct {
	_      struct{} `kogo:"More"`
	Result R        `kogo:"result"`
}

type Act_Declined struct {
	_      struct{} `kogo:"Declined"`
	Why    string   `kogo:"why"`
	Detail string   `kogo:"detail"`
}

type Act_NotMade struct {
	_   struct{} `kogo:"NotMade"`
	Why string   `kogo:"why"`
}

type Act_NotYet struct {
	_   struct{} `kogo:"NotYet"`
	Why string   `kogo:"why"`
}

type Act_Unknown struct {
	_   struct{} `kogo:"Unknown"`
	Why string   `kogo:"why"`
}

type Failure interface{}

type Failure_Declined struct {
	_      struct{} `kogo:"Declined"`
	Why    string   `kogo:"why"`
	Detail *string  `kogo:"detail"` // act's; nil where prepare refused
}

type Failure_NotMade struct {
	_   struct{} `kogo:"NotMade"`
	Why string   `kogo:"why"`
}

type Failure_Exhausted struct {
	_   struct{} `kogo:"Exhausted"`
	Why string   `kogo:"why"`
}

type Failure_Unrecorded struct {
	_   struct{} `kogo:"Unrecorded"`
	Why string   `kogo:"why"`
}

// An Alert is what the runner knows of a row that failed for good.
type Alert struct {
	_        struct{} `kogo:"Alert"`
	Queue    string   `kogo:"queue"`
	Table    *string  `kogo:"table"` // null for a job
	Id       *string  `kogo:"id"`    // null for a job
	Row      string   `kogo:"row"`   // the row as text, or what prelude/work.kg says stands for it
	Cause    string   `kogo:"cause"`
	Recovery *string  `kogo:"recovery"`
	Reset    *string  `kogo:"reset"` // null for a job
}

// An Outcome is what serving one row came to.
type Outcome string

const (
	Outcome_Idle       Outcome = "Idle"       // no row was owed
	Outcome_Done       Outcome = "Done"       // an effect recorded, or a job ran
	Outcome_More       Outcome = "More"       // Act.More recorded: offered again at once
	Outcome_Retry      Outcome = "Retry"      // Act.NotYet or Act.Unknown: backed off, to be offered again
	Outcome_Declined   Outcome = "Declined"   // failed, and nobody alerted
	Outcome_NotMade    Outcome = "NotMade"    // failed and alerted
	Outcome_Exhausted  Outcome = "Exhausted"  // failed and alerted
	Outcome_Unrecorded Outcome = "Unrecorded" // failed and alerted
	Outcome_Failed     Outcome = "Failed"     // a job's row, failed and alerted
	Outcome_Broken     Outcome = "Broken"     // nothing could be recorded of a row, or there was none to fail: logged
)

var Outcome_entries = []Outcome{Outcome_Idle, Outcome_Done, Outcome_More, Outcome_Retry, Outcome_Declined, Outcome_NotMade,
	Outcome_Exhausted, Outcome_Unrecorded, Outcome_Failed, Outcome_Broken}

// A Served is what serving one row came to, and the alert that the
// work list's alert is handed for it: nil where nobody is told.
// The field of its name's tag, which the emitter leaves blank, holds
// what the test runner marks a test's pass with (Marked): neither ==
// nor a value's text reads it.
type Served struct {
	mark    any     `kogo:"Served"`
	Outcome Outcome `kogo:"outcome"`
	Alert   *Alert  `kogo:"alert"`
}

// Marked is s carrying m, and Mark what s carries: prelude/kogo/test's,
// for where a test's pass of serve, or a row of serveEach's, wrote.
func Marked(s Served, m any) Served { s.mark = m; return s }
func Mark(s Served) any             { return s.mark }

// A Queue is one job or effect as the runner serves it.
type Queue[Env any] struct {
	Name string
	pass func(r *Runner[Env]) []Served
}

// Lease is how long after its claim a row is taken for abandoned
// (spec/18-workers.md 18.4), one constant for every queue.
const Lease = 2 * time.Minute

// toRecord is what of the lease is left when act's calls out end, for
// record's transaction.
const toRecord = 10 * time.Second

// backOff gives how long a row waits after its nth attempt gave
// Act.NotYet or Act.Unknown: 1, 2, 4 and 8 minutes, then every 10.
func backOff(attempts int) time.Duration {
	if attempts >= 1 && attempts <= 4 {
		return time.Duration(1<<(attempts-1)) * time.Minute
	}
	return 10 * time.Minute
}

// Columns are the runner's columns of an effect's table, in the order
// the checker asks Postgres for them, each with its Kogo type, "" for
// any, and ? where it may be null. The checker holds an effect's table
// to them; this file's SQL is what reads and writes them.
var Columns = [][2]string{{"id", ""}, {"attempts", "Int"}, {"next_attempt_at", "Instant"}, {"claimed_at", "Instant?"},
	{"last_error", "String?"}, {"failed", "Boolean"}, {"done_at", "Instant?"}, {"not_after", "Instant?"}}

// A List is a work list: its queues and the application's alert, which
// is called in the transaction that fails the row where inTx says so,
// and else after its commit, with a nil Tx.
type List[Env any] struct {
	Name   string
	alert  func(*kogo.Tx, Env, Alert) (failure any, failed bool)
	inTx   bool
	Queues []Queue[Env]
}

// NewList is a work list, work name alertedBy alert { queues }.
func NewList[Env, E any](name string, alert func(Env, Alert) kogo.Either[E, rt.Unit], queues ...Queue[Env]) List[Env] {
	return List[Env]{name, func(_ *kogo.Tx, env Env, a Alert) (any, bool) {
		left, failed := alert(env, a).(kogo.Either_Left[E])
		return left.Value, failed
	}, false, queues}
}

// NewListInTx is NewList for an alert that takes a Tx: it writes the
// alert as a row in the transaction that fails the row.
func NewListInTx[Env, E any](name string, alert func(kogo.Tx, Env, Alert) kogo.Either[E, rt.Unit], queues ...Queue[Env]) List[Env] {
	return List[Env]{name, func(t *kogo.Tx, env Env, a Alert) (any, bool) {
		left, failed := alert(*t, env, a).(kogo.Either_Left[E])
		return left.Value, failed
	}, true, queues}
}

// Alert runs the list's alert as the runner does for a row that failed
// for good, and gives its Left when it failed: what an application's
// Go test of an alert calls, since an alert that is an action fun is
// no Kogo test's to call, and the fun is behind the wall
// (spec/13-bindings.md 13.2). An alert that takes a Tx is a Kogo
// test's to call, and this panics.
func (l List[Env]) Alert(env Env, a Alert) (failure any, failed bool) {
	if l.inTx {
		panic("work list " + l.Name + "'s alert takes a Tx: call it from a Kogo test, which has one")
	}
	return l.alert(nil, env, a)
}

// A Runner serves a list's queues. It is handed what it reaches the
// world through: Db opens its transactions, Env holds the one Clock it
// reads the time from, Wait is how its loops wait, and Log is main's.
type Runner[Env any] struct {
	Db   kogo.Db
	Env  Env
	List List[Env]
	Log  *slog.Logger
	// Wait waits for d or until ctx ends: Sleep, or a test's own. Only
	// Run calls it.
	Wait func(ctx context.Context, d time.Duration)
	// crash stands in, for this package's tests, for a process that
	// dies between act and record: the row stays claimed.
	crash bool
	// silent is set for the transaction that fails a row again after its
	// alert outlasted the session's time limit: it calls no alert.
	silent bool
	// unmarked is the same for an effect's failed and recovery, where one
	// of them outlasted the limit or the transaction that holds them
	// failed: it calls neither.
	unmarked bool
	// each runs each value's pass of a queue: nil but in a test's
	// serveEach, which marks each row with what its pass wrote.
	each func(serve func() Served) Served
}

// one is the pass for one value of a queue's over, through each.
func (r *Runner[Env]) one(serve func() Served) Served {
	if r.each == nil {
		return serve()
	}
	return r.each(serve)
}

// serving is r with its environment bound to a call that log names
// and that is up at by, zero for no such time.
func (r *Runner[Env]) serving(by time.Time, log ...any) *Runner[Env] {
	bound := *r
	bound.Env = kogo.For(r.Env, kogo.Call{By: by, Log: log})
	return &bound
}

// Sleep is the Wait that main hands: the time passes.
func Sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

// now reads the environment's clock, the runner's only one.
func (r *Runner[Env]) now() time.Time {
	i := ktime.Clock_Now(ClockOf(r.Env))
	return time.Unix(i.Seconds, int64(i.Nanos)).UTC()
}

// ClockOf gives the one Clock that env holds. It panics where env
// holds none, or two: the runner would not know which tells a row's
// time.
func ClockOf(env any) ktime.Clock {
	var found []ktime.Clock
	if v := reflect.ValueOf(env); v.Kind() == reflect.Struct {
		for i := range v.NumField() {
			if f := v.Type().Field(i); f.IsExported() && f.Type == reflect.TypeFor[ktime.Clock]() {
				found = append(found, v.Field(i).Interface().(ktime.Clock))
			}
		}
	}
	if len(found) != 1 {
		panic(fmt.Sprintf("the environment %T holds %d clocks, and the runner reads the time from its one: give it one property of type Clock", env, len(found)))
	}
	return found[0]
}

// Pass serves the named queue once, a row for each value of its over
// or one row where it names none, and gives what each came to with
// its alert, unsent. It takes no lock: it is the entry for one row's
// serving, a test's, and Run's loop holds the queue's lock round it.
func (r *Runner[Env]) Pass(queue string) []Served {
	for _, q := range r.List.Queues {
		if q.Name == queue {
			return q.pass(r.serving(time.Time{}, "queue", q.Name))
		}
	}
	panic("work list " + r.List.Name + " has no queue " + queue)
}

// Run serves every queue, each in a loop of its own, until ctx ends: a
// row in flight then runs to its record, since Run opens its
// transactions on r.Db without ctx's cancel, whatever context main
// made it on. A loop holds its queue's lock, which a second runner's
// loop waits on, so that a queue has one worker. Before each pass it
// asks whether the lock's session still lives, and where it does not,
// as after the database's restart, or gives no answer in 5 seconds,
// takes the lock again and serves nothing of its queue until it holds
// it. It sends each alert that takes no Tx once the row's serving is
// over. It panics before it serves a row on a pool kogo.CheckDb
// refuses.
func (r *Runner[Env]) Run(ctx context.Context) {
	if r.Wait == nil {
		panic("the runner has no Wait: hand it work.Sleep")
	}
	kogo.CheckHandles(r.Env)
	kogo.CheckDb(r.Db)
	detached := *r
	detached.Db = r.Db.With(context.WithoutCancel(ctx))
	r = &detached
	var loops sync.WaitGroup
	for _, q := range r.List.Queues {
		r := r.serving(time.Time{}, "queue", q.Name)
		loops.Go(func() {
			var lock *kogo.Lock
			defer func() { lock.Release() }()
			idle := 10 * time.Millisecond
			for ctx.Err() == nil {
				if err := lock.Held(ctx); err != nil {
					if lock != nil && ctx.Err() == nil {
						why := "ended with its session"
						if errors.Is(err, context.DeadlineExceeded) {
							why = "is in doubt, its session giving no answer in 5 seconds"
						}
						r.Log.Error("work: the queue's lock "+why+", and is taken again before a row is served", "queue", q.Name, "error", err.Error())
					}
					lock.Release()
					if lock = r.hold(ctx, q.Name); lock == nil {
						return
					}
				}
				var busy, failed, broken bool
				for _, s := range q.pass(r) {
					r.tell(nil, s.Alert)
					busy = busy || s.Outcome != Outcome_Idle && s.Outcome != Outcome_Broken
					failed = failed || s.Outcome == Outcome_Failed
					broken = broken || s.Outcome == Outcome_Broken
				}
				switch {
				case busy && !failed: // a job's failed that does not stop its next waits as when idle (gap 7)
					idle = 10 * time.Millisecond
				case broken && !busy: // a broken value does not pace the values that work
					r.Wait(ctx, 10*time.Second)
				default:
					r.Wait(ctx, idle)
					idle = min(2*idle, 200*time.Millisecond)
				}
			}
		})
	}
	loops.Wait()
}

// hold waits for the queue's lock, trying again every 10 seconds where
// the database cannot be reached, and gives it, or nil where ctx ends
// first.
func (r *Runner[Env]) hold(ctx context.Context, queue string) *kogo.Lock {
	for ctx.Err() == nil {
		lock, err := kogo.Hold(ctx, r.Db, "kogo.work "+queue)
		if err == nil {
			return lock
		}
		if ctx.Err() == nil {
			r.Log.Error("work: the queue's lock could not be taken", "queue", queue, "error", err.Error())
			r.Wait(ctx, 10*time.Second)
		}
	}
	return nil
}

// tx runs block in a transaction of the runner's, and again for as
// long as Postgres ends it with a deadlock or a serialization failure.
func tx[Env, A any](r *Runner[Env], serializable bool, block func(kogo.Tx) A) (a A) {
	return kogo.InTx(r.Db, serializable, func(conflict *pgconn.PgError) bool {
		r.Log.Info("work: a transaction is run again", "code", conflict.Code)
		return true
	}, block)
}

// tried is tx at READ COMMITTED, giving what the transaction panicked
// with in the end, or nil.
func tried[Env, A any](r *Runner[Env], block func(kogo.Tx) A) (panicked any) {
	return caught(func() { tx(r, false, block) })
}

// guarded runs block in a savepoint and gives what it panicked with,
// rolled back, or nil. A conflict is not caught: its transaction is
// run again.
func guarded[A any](t kogo.Tx, block func() A) (a A, panicked any) {
	defer func() {
		if p := recover(); p != nil {
			var conflict *pgconn.PgError
			if err, ok := p.(error); ok && errors.As(err, &conflict) && (conflict.Code == "40001" || conflict.Code == "40P01") {
				panic(p)
			}
			panicked = p
		}
	}()
	return kogo.Tx_Atomically(t, block), nil
}

// A left is a step's Left on its way out of its savepoint.
type left struct{ why string }

// step runs a step that gives an Either in a savepoint, which a Left
// rolls back as a panic does: what a step wrote before it gave up is
// not kept.
func step[A any](t kogo.Tx, block func() kogo.Either[string, A]) (a A, refused *string, panicked any) {
	a, panicked = guarded(t, func() A {
		switch e := block().(type) {
		case kogo.Either_Right[A]:
			return e.Value
		case kogo.Either_Left[string]:
			panic(left{e.Value})
		default:
			panic(fmt.Sprintf("a step gave a %T, which is no Either", e))
		}
	})
	if l, ok := panicked.(left); ok {
		return a, &l.why, nil
	}
	return a, nil, panicked
}

// stored gives words as Postgres will store them: its text holds no
// U+0000 and no bytes that are no UTF-8, and each is U+FFFD here.
func stored(words string) string {
	return strings.ToValidUTF8(strings.ReplaceAll(words, "\x00", "\uFFFD"), "\uFFFD")
}

// kept gives what a step's transaction panicked with, p, but where
// the step panicked first, with what did not end the connection, and
// p is the connection's end that followed: a session's time limit
// (25P03, 25P04) ends the connection, and is the step's, as a
// cancelled statement is (spec 18.4).
func kept(p, first any) any {
	if first != nil && kogo.Ended(p) && !kogo.Ended(first) {
		return first
	}
	return p
}

// answered names what act gave: the Act's name, or its Go type where
// it is no Act.
func answered(result any) string {
	if t := reflect.TypeOf(result); t != nil && t.Kind() == reflect.Struct && t.NumField() > 0 && t.Field(0).Tag.Get("kogo") != "" {
		return t.Field(0).Tag.Get("kogo")
	}
	return fmt.Sprintf("%T", result)
}

// caught runs block and gives what it panicked with, or nil.
func caught(block func()) (panicked any) {
	defer func() { panicked = recover() }()
	block()
	return nil
}

// values gives what a queue serves in turn: over's values, or the one
// value of a queue that names none.
func values[Env, V any](r *Runner[Env], name string, over func(kogo.Tx, Env) kogo.List[V]) (vs []V, broken bool) {
	if over == nil {
		return make([]V, 1), false
	}
	if p := caught(func() { vs = tx(r, false, func(t kogo.Tx) []V { return over(t, r.Env) }) }); p != nil {
		r.Log.Error("work: over panicked", "queue", name, "panic", fmt.Sprint(p))
		return nil, true
	}
	return vs, false
}

// tell calls the application's alert for a row that failed, where t is
// what the alert takes: the transaction that fails the row, or nil
// after its commit. A failure or a panic of the alert's own is logged,
// and in t rolled back to a savepoint, so that the row stays failed.
// Where the alert outlasts its session's time limit it panics with an
// untold.
func (r *Runner[Env]) tell(t *kogo.Tx, a *Alert) {
	if a == nil || r.silent || r.List.inTx != (t != nil) {
		return
	}
	var failure string
	var failed bool
	var p any
	call := func() {
		if left, is := r.List.alert(t, r.Env, *a); is {
			failure, failed = rt.ToString(left), true // a panic where it holds a handle
		}
	}
	if t == nil {
		p = caught(call)
	} else {
		_, p = guarded(*t, func() rt.Unit {
			if call(); failed {
				panic(left{})
			}
			// A deferred constraint that the alert's row breaks would else
			// fail the commit, and the row's failing with it. Nothing of
			// the application's runs in t after this.
			kogo.Tx_Execute(*t, "set constraints all immediate")
			return rt.Unit{}
		})
	}
	if t != nil && kogo.Outlasted(p) {
		r.Log.Error("work: the alert outlasted its session's time limit, and its row is failed again with no alert", "queue", a.Queue, "row", a.Row, "panic", fmt.Sprint(p))
		panic(untold{"alert", a.Cause, p})
	} else if failed {
		r.Log.Error("work: the alert failed", "queue", a.Queue, "row", a.Row, "failure", failure)
	} else if p != nil {
		r.Log.Error("work: the alert panicked", "queue", a.Queue, "row", a.Row, "panic", fmt.Sprint(p))
	}
}

// An untold is the time limit that a function of the application's,
// what, outlasted, on its way out of the transaction that fails the
// row, which it ended. Its text keeps the cause that the function was
// handed, for an effect's last_error.
type untold struct {
	what  string // "alert", or an effect's marking
	cause string
	limit any
}

// marking is an effect's failed and recovery, which share a savepoint.
const marking = "queue's failed or recovery"

func (u untold) String() string {
	return fmt.Sprintf("%v, which ended the %s of: %s", u.limit, u.what, u.cause)
}

// after is r for the transaction that follows one that ended with p:
// where p is an untold it does not call again what outlasted the limit,
// so a row is failed in at most two transactions more.
func (r *Runner[Env]) after(p any) *Runner[Env] {
	next := *r
	if u, is := p.(untold); is {
		next.silent = r.silent || u.what == "alert"
		next.unmarked = r.unmarked || u.what == marking
	}
	return &next
}

// A Job is a job's form: next claims one owed row or none, run does it
// in that transaction, and failed marks a row whose run panicked, in a
// transaction of its own, so that next no longer finds it. Where the
// transaction ends with its connection, no failed runs: the row is
// left to next, which finds it again unless the commit was made.
type Job[Env, V, Row any] struct {
	Name         string
	Serializable bool                                    // as next's first parameter says
	Over         func(kogo.Tx, Env) kogo.List[V]         // nil where the form names none
	Enter        func(kogo.Tx, Env, V) rt.Unit           // nil where the form names none
	Next         func(kogo.Tx, Env) *Row                 // required
	Run          func(kogo.Tx, Env, Row) rt.Unit         // required
	Failed       func(kogo.Tx, Env, Row, string) rt.Unit // required
	Recovery     func(kogo.Tx, Env, Row, string) *string // nil where the form names none
}

func (j Job[Env, V, Row]) Queue() Queue[Env] {
	return Queue[Env]{Name: j.Name, pass: func(r *Runner[Env]) []Served {
		vs, broken := values(r, j.Name, j.Over)
		if broken {
			return []Served{{Outcome: Outcome_Broken}}
		}
		outs := make([]Served, len(vs))
		for i, v := range vs {
			outs[i] = r.one(func() Served { return j.serve(r, v) })
		}
		return outs
	}}
}

func (j Job[Env, V, Row]) serve(r *Runner[Env], v V) Served {
	var row *Row
	panicked := caught(func() {
		tx(r, j.Serializable, func(t kogo.Tx) rt.Unit {
			if row = nil; j.Enter != nil {
				j.Enter(t, r.Env, v)
			}
			if row = j.Next(t, r.Env); row != nil {
				j.Run(t, r.Env, *row)
			}
			return rt.Unit{}
		})
	})
	switch {
	case panicked == nil && row == nil:
		return Served{Outcome: Outcome_Idle}
	case panicked == nil:
		return Served{Outcome: Outcome_Done}
	case kogo.Ended(panicked):
		r.Log.Error("work: a job's connection ended, and its row is left as it was", "queue", j.Name, "panic", fmt.Sprint(panicked))
		return Served{Outcome: Outcome_Broken}
	case row == nil: // enter or next panicked: there is no row to fail
		r.Log.Error("work: a job panicked before it had a row", "queue", j.Name, "panic", fmt.Sprint(panicked))
		return Served{Outcome: Outcome_Broken}
	}
	why, shown := fmt.Sprint(panicked), ""
	// A row may have no text, as one with half of an emoji in a Char, and
	// a panic here would end the daemon (spec 18.4).
	if p := caught(func() { shown = rt.ToString(*row) }); p != nil {
		shown = fmt.Sprintf("the row has no text: %v", p)
	}
	r.Log.Error("work: a job's run panicked", "queue", j.Name, "row", shown, "panic", why)
	var alert *Alert
	fail := func() {
		tx(r, j.Serializable, func(t kogo.Tx) rt.Unit {
			alert = &Alert{Queue: j.Name, Row: shown, Cause: why}
			if j.Enter != nil {
				j.Enter(t, r.Env, v)
			}
			if j.Failed(t, r.Env, *row, why); j.Recovery != nil {
				alert.Recovery = j.Recovery(t, r.Env, *row, why)
			}
			r.tell(&t, alert)
			return rt.Unit{}
		})
	}
	p := caught(fail)
	if _, is := p.(untold); is {
		r = r.after(p)
		p = caught(fail)
	}
	if p != nil {
		r.Log.Error("work: a job's failed panicked, and its row is still owed", "queue", j.Name, "row", shown, "panic", fmt.Sprint(p))
		return Served{Outcome: Outcome_Broken}
	}
	return Served{Outcome: Outcome_Failed, Alert: alert}
}

// An Effect is an effect's form: one outside write for one row of
// Table, in three steps. Select is the statement that reads the row's
// data class from the table, which the compiler builds from the
// class's properties and Postgres checks, and Read reads its row.
type Effect[Env, V, Row, P, R any] struct {
	Name     string
	Table    string
	Soonest  string // a column, or "" for the oldest next_attempt_at first
	Attempts int    // the most offers of a row; 0 for unlimited
	Select   string
	Read     func(kogo.Scan) Row
	Over     func(kogo.Tx, Env) kogo.List[V]                         // nil where the form names none
	Enter    func(kogo.Tx, Env, V) rt.Unit                           // nil where the form names none
	Prepare  func(kogo.Tx, Env, Row) kogo.Either[string, P]          // required
	Act      func(Env, P) Act[R]                                     // required
	Record   func(kogo.Tx, Env, Row, R) kogo.Either[string, rt.Unit] // required
	Failed   func(kogo.Tx, Env, Row, Failure) rt.Unit                // nil where the form names none
	Recovery func(kogo.Tx, Env, Row, Failure) *string                // nil where the form names none
}

func (e Effect[Env, V, Row, P, R]) Queue() Queue[Env] {
	return Queue[Env]{Name: e.Name, pass: func(r *Runner[Env]) []Served {
		vs, broken := values(r, e.Name, e.Over)
		if broken {
			return []Served{{Outcome: Outcome_Broken}}
		}
		outs := make([]Served, len(vs))
		for i, v := range vs {
			if p := caught(func() { outs[i] = r.one(func() Served { return e.serve(r, v) }) }); p != nil {
				r.Log.Error("work: an effect's row could not be served", "queue", e.Name, "panic", fmt.Sprint(p))
				outs[i] = Served{Outcome: Outcome_Broken}
			}
		}
		return outs
	}}
}

// A claimed row: its id as the driver reads it, by which the runner's
// statements find the row through the table's own index, and as
// Postgres writes it as text, for the alert; and the claimed_at its
// claim wrote, by which record's transaction knows the row is still
// the claim's.
type claimed struct {
	id       any
	text     string
	attempts int32
	at       time.Time
}

// held is a row between its transactions.
type held[Row, P any] struct {
	*claimed
	tries    int // the row's attempts, counting this one
	prepared P
}

// claim finds the row the queue owes soonest, locked: not done, not
// failed, not past its not_after, due, and either unclaimed or
// abandoned.
func (e Effect[Env, V, Row, P, R]) claim(t kogo.Tx, now time.Time) (c *claimed) {
	order := "next_attempt_at, id" // id, so that rows due at one instant have one order
	if e.Soonest != "" {
		order = e.Soonest + " nulls last, " + order
	}
	return kogo.Tx_QueryOne(t, `select id, id::text as id_text, attempts from `+e.Table+`
		where done_at is null and not failed and (not_after is null or not_after > $1) and next_attempt_at <= $1
		  and (claimed_at is null or claimed_at <= $2)
		order by `+order+` limit 1 for update skip locked`,
		func(scan kogo.Scan) *claimed {
			c := &claimed{}
			scan(&c.id, &c.text, &c.attempts)
			return c
		}, now, now.Add(-Lease))
}

func (e Effect[Env, V, Row, P, R]) row(t kogo.Tx, id any) Row {
	return kogo.Tx_QuerySingle(t, e.Select+" where id = $1 for update", e.Read, id)
}

// Reset is the statement that offers a failed row of table again. It
// says no time: the row was due when it failed, so it is due still. An
// id with a backslash is an E'...', which every session reads alike,
// whatever its standard_conforming_strings. Pasted again once the row
// is offered, it changes nothing: the row may be a worker's by then.
func Reset(table, id string) string {
	quoted := "'" + strings.ReplaceAll(id, "'", "''") + "'"
	if strings.Contains(id, `\`) {
		quoted = "E" + strings.ReplaceAll(quoted, `\`, `\\`)
	}
	return fmt.Sprintf("update %s set failed = false, attempts = 0, claimed_at = null, last_error = null where id = %s and failed", table, quoted)
}

// fail marks the row failed at the count attempts, in one update: a
// second in its transaction would have Postgres check the row's foreign
// keys again, and wait on whoever holds a row they name (spec 18.4). It
// calls the queue's failed and recovery in a savepoint, and gives the
// alert, told in t where the list's takes a Tx and else to be sent once
// the transaction has committed: none for a decline whose failed and
// recovery kept. Where failed or recovery outlasts the session's time
// limit it panics with an untold, and apart fails the row without them.
// A nil row, apart's, is read here once it is marked, but where neither
// is called: the application's reader may be what failed, so that alert
// holds the same columns as Postgres writes them, and no other, which
// the application may keep from an alert.
func (e Effect[Env, V, Row, P, R]) fail(r *Runner[Env], t kogo.Tx, c *claimed, attempts int, row *Row, why Failure, cause string, out Outcome) (Outcome, *Alert) {
	cause = stored(cause)
	kogo.Tx_Execute(t, "update "+e.Table+" set failed = true, attempts = $3, claimed_at = null, last_error = $2 where id = $1", c.id, cause, attempts)
	var words *string
	var panicked any
	if !r.unmarked {
		if row == nil {
			read := e.row(t, c.id)
			row = &read
		}
		words, panicked = guarded(t, func() (words *string) {
			if e.Failed != nil {
				e.Failed(t, r.Env, *row, why)
			}
			if e.Recovery != nil {
				words = e.Recovery(t, r.Env, *row, why)
			}
			return words
		})
	}
	if kogo.Outlasted(panicked) {
		r.Log.Error("work: an effect's failed or recovery outlasted its session's time limit, and its row is failed again without them", "queue", e.Name, "id", c.text, "panic", fmt.Sprint(panicked))
		panic(untold{marking, cause, panicked})
	} else if panicked != nil {
		cause += fmt.Sprintf("; and the queue's failed or recovery panicked, and wrote nothing: %v", panicked)
	} else if out == Outcome_Declined {
		return out, nil
	}
	reset := Reset(e.Table, c.text)
	var shown string
	if row != nil {
		shown = rt.ToString(*row)
	} else { // (t.*), since t alone is a column where the row has one so named
		shown = kogo.Tx_Query(t, "select (t.*)::text from ("+e.Select+" where id = $1) t", func(scan kogo.Scan) (s string) { scan(&s); return s }, c.id)[0]
	}
	alert := &Alert{Queue: e.Name, Table: &e.Table, Id: &c.text, Row: shown, Cause: cause, Recovery: words, Reset: &reset}
	r.tell(&t, alert)
	return out, alert
}

// again backs a row off to be offered again, after Act.NotYet or
// Act.Unknown, or fails it as exhausted where it has had its attempts:
// one count bounds both words.
func (e Effect[Env, V, Row, P, R]) again(r *Runner[Env], t kogo.Tx, h *held[Row, P], row Row, now time.Time, why string) (Outcome, *Alert) {
	if e.Attempts > 0 && h.tries >= e.Attempts {
		return e.fail(r, t, h.claimed, h.tries, &row, Failure_Exhausted{Why: why}, why, Outcome_Exhausted)
	}
	kogo.Tx_Execute(t, "update "+e.Table+" set claimed_at = null, next_attempt_at = $2, last_error = $3 where id = $1",
		h.id, now.Add(backOff(h.tries)), stored(why))
	return Outcome_Retry, nil
}

func (e Effect[Env, V, Row, P, R]) enter(t kogo.Tx, env Env, v V) {
	if e.Enter != nil {
		e.Enter(t, env, v)
	}
}

// apart fails the row c whose transaction round a step panicked with
// p outside the step's savepoint, in a transaction of its own, with
// the outcome the step's panic has, out. It writes only a row that is
// still as the failed transaction found it, which still says with args,
// its $2 and on. Where the connection ended it panics with p again: the
// row is left as it was (spec 18.4). Where failed or the alert outlasts
// the session's time limit there, it fails the row again without the
// one that did, and where that transaction fails otherwise, as at its
// commit, without failed and recovery. Each turn drops one more of
// them, so there are at most two.
func (e Effect[Env, V, Row, P, R]) apart(r *Runner[Env], v V, p any, c *claimed, cause string, out Outcome, still string, args ...any) Served {
	if kogo.Ended(p) {
		panic(p)
	}
	r = r.after(p).serving(time.Time{}, "queue", e.Name, "id", c.text)
	cause = fmt.Sprintf("%s: %v", cause, p)
	attempts := int(c.attempts) + 1 // the claim's own, rolled back or not
	var why Failure = Failure_Unrecorded{Why: cause}
	if out == Outcome_NotMade {
		why = Failure_NotMade{Why: cause}
	} else if out == Outcome_Exhausted {
		why = Failure_Exhausted{Why: cause}
		attempts-- // a claim abandoned at its last attempt, which was counted
	}
	var served Served
	fail := func(t kogo.Tx) Served {
		e.enter(t, r.Env, v)
		if !kogo.Tx_Exists(t, "select from "+e.Table+" where id = $1 and done_at is null and not failed and "+still+" for update", append([]any{c.id}, args...)...) {
			return Served{Outcome: Outcome_Broken}
		}
		failed, alert := e.fail(r, t, c, attempts, nil, why, cause, out)
		return Served{Outcome: failed, Alert: alert}
	}
	for {
		over := caught(func() { served = tx(r, false, fail) })
		if over == nil {
			break
		}
		if u, is := over.(untold); is {
			cause, r = u.String(), r.after(u)
		} else if r.unmarked || kogo.Ended(over) {
			panic(over)
		} else {
			r.Log.Error("work: the transaction that fails an effect's row failed too, and its row is failed again without the queue's failed and recovery", "queue", e.Name, "id", c.text, "panic", fmt.Sprint(over))
			cause += fmt.Sprintf("; and the transaction that fails the row failed, so the queue's failed and recovery wrote nothing: %v", over)
			r = r.after(untold{what: marking})
		}
	}
	if served.Outcome == Outcome_Broken {
		r.Log.Error("work: an effect's transaction failed outside its step, and its row is left as it is: another worker has served it since", "queue", e.Name, "id", c.text, "panic", fmt.Sprint(p))
	} else {
		r.Log.Error("work: an effect's transaction failed outside its step, and its row is failed in one of its own", "queue", e.Name, "id", c.text, "panic", fmt.Sprint(p))
	}
	return served
}

// stopped is the cause of a row whose last attempt's claim was
// abandoned.
const stopped = "the worker stopped between the claim and the record: act may have been called"

func (e Effect[Env, V, Row, P, R]) serve(r *Runner[Env], v V) Served {
	began, now := time.Now(), r.now()
	// The first transaction: claim, mark the row claimed, and prepare.
	var c *claimed
	var h *held[Row, P]
	var out Outcome
	var alert *Alert
	var first any      // the step's panic, kept past the connection's end that may follow it
	var abandoned bool // the claim is its last attempt's, abandoned
	if p := tried(r, func(t kogo.Tx) rt.Unit {
		c, h, out, alert, first, abandoned = nil, nil, Outcome_Idle, nil, nil, false
		e.enter(t, r.Env, v)
		if c = e.claim(t, now); c == nil {
			return rt.Unit{}
		}
		r := r.serving(time.Time{}, "queue", e.Name, "id", c.text)
		if abandoned = e.Attempts > 0 && int(c.attempts) >= e.Attempts; abandoned {
			// Its last attempt's claim, abandoned: an attempt whose
			// answer is unknown, and the last.
			row := e.row(t, c.id)
			out, alert = e.fail(r, t, c, int(c.attempts), &row, Failure_Exhausted{Why: stopped}, stopped, Outcome_Exhausted)
			return rt.Unit{}
		}
		// An attempt is counted and the row marked claimed before prepare,
		// in its savepoint, so that a row it refuses is updated once, by
		// fail. The claimed_at Postgres stored, which a column of less than
		// microseconds rounds, is what record's guard compares.
		attempts := int(c.attempts) + 1
		var row Row
		read := false
		prepared, refused, panicked := step(t, func() kogo.Either[string, P] {
			c.at = kogo.Tx_QuerySingle(t, "update "+e.Table+" set attempts = $2, claimed_at = $3 where id = $1 returning claimed_at",
				func(scan kogo.Scan) (at time.Time) { scan(&at); return at }, c.id, attempts, now)
			row, read = e.row(t, c.id), true
			return e.Prepare(t, r.Env, row)
		})
		if panicked != nil && !read { // the runner's own statement, not prepare
			panic(panicked)
		}
		first = panicked
		if panicked != nil {
			cause := fmt.Sprintf("prepare panicked: %v", panicked)
			out, alert = e.fail(r, t, c, attempts, &row, Failure_NotMade{Why: cause}, cause, Outcome_NotMade)
		} else if refused != nil {
			out, alert = e.fail(r, t, c, attempts, &row, Failure_Declined{Why: *refused}, *refused, Outcome_Declined)
		} else {
			h = &held[Row, P]{c, attempts, prepared}
		}
		return rt.Unit{}
	}); p != nil {
		if c == nil { // no row was claimed, so there is none to fail
			panic(p)
		}
		// The row is still as next found it where its claim's count
		// is: any other claim's outcome changes it, but More's.
		still, args := "(claimed_at is null or claimed_at <= $2) and attempts = $3", []any{now.Add(-Lease), c.attempts}
		if abandoned {
			return e.apart(r, v, p, c, stopped+", and the transaction that fails it failed", Outcome_Exhausted, still, args...)
		}
		return e.apart(r, v, kept(p, first), c, "prepare's transaction failed", Outcome_NotMade, still, args...)
	}
	if h == nil {
		return Served{Outcome: out, Alert: alert}
	}
	// act, with no transaction open. A panic there is taken for
	// Act.Unknown: the write may have been made. Its calls out, however
	// many, end before the lease does, counted from before the claim.
	r = r.serving(time.Time{}, "queue", e.Name, "id", h.text)
	acting := r.serving(began.Add(Lease-toRecord), "queue", e.Name, "id", h.text)
	var result Act[R]
	start := time.Now()
	if p := caught(func() { result = e.Act(acting.Env, h.prepared) }); p != nil {
		result = Act_Unknown{Why: fmt.Sprintf("act panicked: %v", p)}
	}
	r.Log.Info("work: act", "queue", e.Name, "id", h.text, "result", fmt.Sprintf("%T", result), "duration", time.Since(start))
	if r.crash {
		return Served{}
	}
	answer := result // result stays what act gave, for the log
	made, more := result.(Act_More[R])
	if more { // recorded as Success is, but for what ends the row
		answer = Act_Success[R]{Result: made.Result}
	}
	// The second transaction: record, back off or fail, for a row still
	// held by this claim. One that another claim took when the lease
	// ended, or that was done, failed or deleted while act was out, is
	// left as it is (gap 6).
	now = r.now()
	if p := tried(r, func(t kogo.Tx) rt.Unit {
		out, alert, first = "", nil, nil
		e.enter(t, r.Env, v)
		if !kogo.Tx_Exists(t, "select from "+e.Table+" where id = $1 and done_at is null and not failed and claimed_at = $2 for update", h.id, h.at) {
			return rt.Unit{}
		}
		row := e.row(t, h.id)
		switch a := answer.(type) {
		case Act_Success[R]:
			_, refused, panicked := step(t, func() kogo.Either[string, rt.Unit] { return e.Record(t, r.Env, row, a.Result) })
			first = panicked
			if panicked != nil {
				cause := fmt.Sprintf("the act was made, and record panicked: %v", panicked)
				out, alert = e.fail(r, t, h.claimed, h.tries, &row, Failure_Unrecorded{Why: cause}, cause, Outcome_Unrecorded)
			} else if refused != nil {
				out, alert = e.fail(r, t, h.claimed, h.tries, &row, Failure_Unrecorded{Why: *refused}, *refused, Outcome_Unrecorded)
			} else if more {
				kogo.Tx_Execute(t, "update "+e.Table+" set attempts = 0, claimed_at = null, last_error = null where id = $1", h.id)
				out = Outcome_More
			} else {
				kogo.Tx_Execute(t, "update "+e.Table+" set done_at = $2, attempts = 0, claimed_at = null, last_error = null where id = $1", h.id, now)
				out = Outcome_Done
			}
		case Act_Declined:
			// The detail, not the customer's words, is the row's last_error
			// and the alert's cause: it is what ops read.
			out, alert = e.fail(r, t, h.claimed, h.tries, &row, Failure_Declined{Why: a.Why, Detail: &a.Detail}, a.Detail, Outcome_Declined)
		case Act_NotMade:
			out, alert = e.fail(r, t, h.claimed, h.tries, &row, Failure_NotMade{Why: a.Why}, a.Why, Outcome_NotMade)
		case Act_NotYet:
			out, alert = e.again(r, t, h, row, now, a.Why)
		case Act_Unknown:
			out, alert = e.again(r, t, h, row, now, a.Why)
		default:
			panic(fmt.Sprintf("act gave a %T, which is no Act", result))
		}
		return rt.Unit{}
	}); p != nil {
		cause := fmt.Sprintf("act answered %s, and the transaction that records it failed", answered(result))
		return e.apart(r, v, kept(p, first), h.claimed, cause, Outcome_Unrecorded, "claimed_at = $2", h.at)
	}
	if out == "" {
		r.Log.Error("work: the row is no longer this claim's, so what act came to is not recorded: another worker claimed it, or it was done, failed or deleted while act was out",
			"queue", e.Name, "id", h.text, "result", fmt.Sprintf("%T", result))
		return Served{Outcome: Outcome_Broken}
	}
	return Served{Outcome: out, Alert: alert}
}

// Serve is one pass of q on db, as Run's loop serves it, and what
// each row served came to with its alert, unsent: a committing test's
// entry, serve and serveEach of kogo.test. each, where not nil, runs
// each value's pass, as serveEach's marks its row. It panics where the
// pass broke, with what the runner logged of it, since a test has no
// log to read.
func Serve[Env any](db kogo.Db, env Env, q Queue[Env], each func(serve func() Served) Served) []Served {
	var log strings.Builder
	// Its errors alone, with no time, so that a failure reads the same
	// at each run.
	r := &Runner[Env]{Db: db, Env: env, Log: slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelError,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey && groups == nil {
				return slog.Attr{}
			}
			return a
		}})), each: each}
	served := q.pass(r.serving(time.Time{}, "queue", q.Name))
	for _, s := range served {
		if s.Outcome == Outcome_Broken {
			panic(fmt.Sprintf("queue %s could not be served: %s", q.Name, strings.TrimSpace(log.String())))
		}
	}
	return served
}
