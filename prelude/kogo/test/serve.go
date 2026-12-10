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
// It carries the pass's window of the record, which served.wrote()
// reads (wrote.go), and its write is ledgered as the queue's.
func Serve[E any](db kogo.Db, env E, queue work.Queue[E]) work.Served {
	w := open(held{name: queue.Name, queue: true})
	served := work.Serve(db, env, queue, nil)
	w.shut(true)
	if len(served) != 1 {
		panic(fmt.Sprintf("queue %s is served over %d values in a pass, and serve gives one row's outcome: call serveEach", queue.Name, len(served)))
	}
	if w == nil {
		return served[0]
	}
	return work.Marked(served[0], w)
}

// ServeEach is serveEach(db, env, queue): one pass, a row for each
// value of the queue's over. Each row carries the window of its
// value's pass, ledgered as the queue's as a pass of serve is.
func ServeEach[E any](db kogo.Db, env E, queue work.Queue[E]) kogo.List[work.Served] {
	return work.Serve(db, env, queue, func(serve func() work.Served) work.Served {
		w := open(held{name: queue.Name, queue: true})
		served := serve()
		w.shut(true)
		if w == nil {
			return served
		}
		return work.Marked(served, w)
	})
}
