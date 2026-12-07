package test

import (
	"fmt"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/prelude/kogo/work"
)

// A test of a queue through the runner's own code (spec/16-tests.md
// 16.6).

// Serve is serve(db, env, queue): one pass of a queue whose pass
// serves one row.
func Serve[E any](db kogo.Db, env E, queue work.Queue[E]) work.Served {
	served := served(queue.Name, db, func(db kogo.Db) []work.Served { return work.Serve(db, env, queue) })
	if len(served) != 1 {
		panic(fmt.Sprintf("queue %s is served over %d values in a pass, and serve gives one row's outcome: call serveEach", queue.Name, len(served)))
	}
	return served[0]
}

// ServeEach is serveEach(db, env, queue): one pass, a row for each
// value of the queue's over.
func ServeEach[E any](db kogo.Db, env E, queue work.Queue[E]) kogo.List[work.Served] {
	return served(queue.Name, db, func(db kogo.Db) []work.Served { return work.Serve(db, env, queue) })
}
