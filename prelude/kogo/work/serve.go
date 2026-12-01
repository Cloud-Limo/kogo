package work

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
)

// A test's entry (DEV-1141, run 1 of 1 Dec 2026): research, not for
// merging. A test serves a queue through the code Run serves it by,
// with two things handed in the test's place: the runner's Db is the
// test's (kogo.Within), so each of its transactions is a savepoint of
// the test's own, and the alert is handed back and not sent. The clock is the environment's, as it is
// for a Runner whose driver hands none.

// ServeEach is Kogo's serveEach(tx, env, queue): one pass of the
// queue, a row for each value of its over, or one row where it names
// none. act is really called, with what env holds. It panics where
// the pass broke, with what the runner logged of it: a test has no
// log to read.
func ServeEach[Env any](t kogo.Tx, env Env, q Queue[Env]) kogo.List[Served] {
	return serveWith(kogo.Within(t), env, q)
}

// ServeEachOn is serveEach(db, env, queue), a committing test's: the
// runner's own transactions on db, each committed as in the program
// (run 4 of 1 Dec 2026).
func ServeEachOn[Env any](db kogo.Db, env Env, q Queue[Env]) kogo.List[Served] {
	return serveWith(db, env, q)
}

// ServeOn is serve(db, env, queue).
func ServeOn[Env any](db kogo.Db, env Env, q Queue[Env]) Served { return one(q, serveWith(db, env, q)) }

func serveWith[Env any](db kogo.Db, env Env, q Queue[Env]) kogo.List[Served] {
	var log bytes.Buffer
	r := &Runner[Env]{Db: db, Env: env, Log: slog.New(slog.NewTextHandler(&log, nil)), mute: true}
	served := q.pass(r, context.Background())
	for _, s := range served {
		if s.Outcome == Broken {
			panic(fmt.Sprintf("queue %s could not be served: %s", q.Name, strings.TrimSpace(log.String())))
		}
	}
	return served
}

// Serve is Kogo's serve(tx, env, queue): ServeEach for a queue whose
// pass serves one row.
func Serve[Env any](t kogo.Tx, env Env, q Queue[Env]) Served { return one(q, ServeEach(t, env, q)) }

// one gives the outcome of a pass that served one row.
func one[Env any](q Queue[Env], served kogo.List[Served]) Served {
	if len(served) != 1 {
		panic(fmt.Sprintf("queue %s is served over %d values in a pass, and serve gives one row's outcome: call serveEach", q.Name, len(served)))
	}
	return served[0]
}
