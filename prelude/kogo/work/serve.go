package work

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// A test's entry (DEV-1141, run 1 of 1 Dec 2026): research, not for
// merging. A test serves a queue through the code Run serves it by,
// with two things handed in the test's place: each of the runner's
// transactions is a savepoint of the test's own, and the alert is
// handed back and not sent. The clock is the environment's, as it is
// for a Runner whose driver hands none.

// ServeEach is Kogo's serveEach(tx, env, queue): one pass of the
// queue, a row for each value of its over, or one row where it names
// none. act is really called, with what env holds. It panics where
// the pass broke, with what the runner logged of it: a test has no
// log to read.
func ServeEach[Env any](t kogo.Tx, env Env, q Queue[Env]) kogo.List[Served] {
	return serveWithin(savepoints(t, true), env, q)
}

func serveWithin[Env any](within func(bool, func(kogo.Tx)), env Env, q Queue[Env]) kogo.List[Served] {
	var log bytes.Buffer
	r := &Runner[Env]{Env: env, Log: slog.New(slog.NewTextHandler(&log, nil)), mute: true, within: within}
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
func Serve[Env any](t kogo.Tx, env Env, q Queue[Env]) Served {
	served := ServeEach(t, env, q)
	if len(served) != 1 {
		panic(fmt.Sprintf("queue %s is served over %d values in a pass, and serve gives one row's outcome: call serveEach", q.Name, len(served)))
	}
	return served[0]
}

// savepoints gives the runner its transactions as savepoints of t.
// Three things a real transaction has are put back by hand, each
// because a run showed the savepoint alone telling a test otherwise:
// it begins with no setting an earlier one made, the test's own
// included, as a transaction on a connection of the pool does, and
// leaves none behind (reset all, before and after: a setting made
// local to the transaction outlasts the savepoint it was made in); its
// deferred constraints are checked where it would commit (set
// constraints all immediate); and those constraints are deferred
// again for the next.
//
// mended is false only in the tests that show each of the three: the
// savepoint alone.
func savepoints(t kogo.Tx, mended bool) func(bool, func(kogo.Tx)) {
	var deferred *string
	return func(_ bool, block func(kogo.Tx)) {
		if !mended {
			kogo.Tx_Atomically(t, func() rt.Unit { block(t); return rt.Unit{} })
			return
		}
		if deferred == nil {
			names := kogo.Tx_Query(t, `select distinct quote_ident(n.nspname) || '.' || quote_ident(c.conname)
				from pg_constraint c join pg_namespace n on n.oid = c.connamespace
				where c.condeferrable and c.condeferred order by 1`,
				func(scan kogo.Scan) (s string) { scan(&s); return s })
			deferred = rt.Ptr(strings.Join(names, ", "))
		}
		kogo.Tx_Atomically(t, func() rt.Unit {
			kogo.Tx_Execute(t, "reset all")
			block(t)
			kogo.Tx_Execute(t, "reset all")
			kogo.Tx_Execute(t, "set constraints all immediate")
			if *deferred != "" {
				kogo.Tx_Execute(t, "set constraints "+*deferred+" deferred")
			}
			return rt.Unit{}
		})
	}
}
