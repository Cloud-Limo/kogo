// The shortest way to see again each fault the stress run found
// (DEV-1566). Each test says what should hold and fails while the
// fault stands. Run them on a database of your own that holds
// stress/schema.sql:
//
//	DATABASE_URL=postgres://kogo:kogo@127.0.0.1/<db> go test -count=1 ./stress/repro
package repro

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Cloud-Limo/kogo/internal/testdb"
	"github.com/Cloud-Limo/kogo/prelude/kogo"
	ktime "github.com/Cloud-Limo/kogo/prelude/kogo/time"
	"github.com/Cloud-Limo/kogo/prelude/kogo/work"
	"github.com/Cloud-Limo/kogo/rt"
	"github.com/jackc/pgx/v5/pgxpool"
)

type env struct {
	Clock ktime.Clock
	mu    *sync.Mutex
	now   *int // how many runs are in flight
	most  *int // the most there were at once
	sent  *[]work.Alert
	run   func(t kogo.Tx)
}

func id(scan kogo.Scan) *string { var s string; scan(&s); return &s }

// A job that queues a new parcel, as stress/kg/depot.kg's does.
var queue = work.Job[env, struct{}, string]{Name: "queueParcel",
	Next: func(t kogo.Tx, e env) *string {
		return kogo.Tx_QueryOne(t, "select id::text from parcel where status = 'new' order by id limit 1 for update skip locked", id)
	},
	Run: func(t kogo.Tx, e env, parcel string) rt.Unit {
		kogo.Tx_Execute(t, "update parcel set status = 'queued' where id = $1::uuid", parcel)
		e.run(t)
		return rt.Unit{}
	},
	Failed: func(t kogo.Tx, e env, parcel string, why string) rt.Unit {
		kogo.Tx_Execute(t, "update parcel set status = 'failed' where id = $1::uuid", parcel)
		return rt.Unit{}
	},
}.Queue()

// direct is the pool the last runner was made on.
var direct *pgxpool.Pool

func runner(t *testing.T, run func(kogo.Tx)) (*work.Runner[env], func(sql string) string) {
	ctx := context.Background()
	url := os.Getenv("KOGO_TEST_DATABASE_URL") // as the runner's own tests name it
	if url == "" {
		url = "postgres://kogo:kogo@127.0.0.1/kogo_test"
	}
	t.Setenv("DATABASE_URL", url)
	pool, drop := testdb.Open(ctx, "../schema.sql")
	t.Cleanup(drop)
	direct = pool
	e := env{Clock: ktime.SystemClock(), mu: &sync.Mutex{}, now: new(int), most: new(int), sent: &[]work.Alert{}, run: run}
	alert := func(e env, a work.Alert) kogo.Either[string, rt.Unit] {
		*e.sent = append(*e.sent, a)
		return kogo.Either_Right[rt.Unit]{}
	}
	one := func(sql string) (s string) {
		if err := pool.QueryRow(ctx, sql).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	return &work.Runner[env]{Db: kogo.NewDb(ctx, pool), Env: e, List: work.NewList("depot", alert, queue),
		Log: slog.New(slog.DiscardHandler), Wait: work.Sleep}, one
}

// Fault 1. Postgres ends the connection while a job's run is on it, as
// a restart, a failover or an administrator does. The run did not
// fail: the row should stay owed, as an effect's does, and nobody
// should be told it failed for good.
func TestJobSurvivesItsConnection(t *testing.T) {
	r, one := runner(t, func(t kogo.Tx) { kogo.Tx_Execute(t, "select pg_terminate_backend(pg_backend_pid())") })
	one("insert into parcel (id, form, address, grams) values ('00000000-0000-0000-0000-000000000001', 'single', '1 Main St', 100) returning 'ok'")
	served := r.Pass("queueParcel")
	if status := one("select status from parcel"); status != "new" || served[0].Alert != nil {
		t.Errorf("the connection ended under the job's run: the parcel is %q, want new, still owed; outcome %s, alert %v, want none",
			status, served[0].Outcome, served[0].Alert)
	}
}

// Fault 1 again, at its worst: the connection ends as the job's
// transaction commits, so the commit is made and its answer is lost.
// The run did not fail and is in the database: failed should not then
// mark its row. A proxy between the pool and Postgres loses the answer.
func TestJobWhoseCommitIsInDoubt(t *testing.T) {
	r, one := runner(t, func(t kogo.Tx) {
		kogo.Tx_Execute(t, "insert into single_dispatch (id, next_attempt_at, due_at, parcel_id) select id, now(), now(), id from parcel")
	})
	one("insert into parcel (id, form, address, grams) values ('00000000-0000-0000-0000-000000000001', 'single', '1 Main St', 100) returning 'ok'")
	to := direct.Config().ConnConfig
	door, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer door.Close()
	var first atomic.Bool // the first commit's answer is the one lost
	first.Store(true)
	go func() {
		for {
			client, err := door.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", net.JoinHostPort(to.Host, fmt.Sprint(to.Port)))
			if err != nil {
				client.Close()
				continue
			}
			var lost atomic.Bool // the answers from here on never arrive
			go func() {
				defer client.Close()
				buf := make([]byte, 1<<16)
				for {
					n, err := server.Read(buf)
					if err != nil || lost.Load() {
						return
					}
					client.Write(buf[:n])
				}
			}()
			go func() {
				defer server.Close()
				buf := make([]byte, 1<<16)
				for {
					n, err := client.Read(buf)
					if err != nil {
						return
					}
					if bytes.Contains(buf[:n], []byte("Q\x00\x00\x00\x0bcommit\x00")) && first.CompareAndSwap(true, false) {
						lost.Store(true)
						server.Write(buf[:n])
						time.Sleep(100 * time.Millisecond) // Postgres commits
						return
					}
					server.Write(buf[:n])
				}
			}()
		}
	}()
	// In the clear, for the proxy to read.
	cfg, err := pgxpool.ParseConfig(fmt.Sprintf("postgres://%s:%s@%s/%s?sslmode=disable", to.User, to.Password, door.Addr(), to.Database))
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams = to.RuntimeParams
	cfg.MaxConns = 1
	lossy, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer lossy.Close()
	r.Db = kogo.NewDb(context.Background(), lossy)
	served := r.Pass("queueParcel")
	status, dispatches := one("select status from parcel"), one("select count(*)::text from single_dispatch")
	if status != "queued" || served[0].Alert != nil {
		t.Errorf("the job's commit was made and its answer lost: the parcel is %q with %s dispatch, want queued; outcome %s, alert %v, want none",
			status, dispatches, served[0].Outcome, served[0].Alert)
	}
}

// Fault 3, outside the brief's list. Postgres cancels a statement, as
// a statement_timeout or a lock_timeout does, while a step of an
// effect runs it. No step failed: the row should stay owed. Cancelled
// in prepare it fails for good as not made; cancelled in record, as
// unrecorded, though the write was made and its result is in hand.
//
// Left as it is, and now the rule: spec 18.7, "A time limit is the
// step's, however Postgres enforces it" (Greg, 5 Dec 2026). The test
// still fails where it is run, as on 27 Dec 2026 (DEV-2226), so it is
// skipped; the other three pass since DEV-1572.
func TestEffectSurvivesACancelledStatement(t *testing.T) {
	t.Skip("spec 18.7: a statement cancelled fails the row with its step's outcome and its alert")
	const cancel = "select pg_cancel_backend(pg_backend_pid()), pg_sleep(1)"
	for _, in := range []string{"prepare", "record"} {
		r, one := runner(t, nil)
		book := work.Effect[env, struct{}, string, string, string]{Name: "bookOnce", Table: "single_dispatch", Attempts: 3,
			Select: "select id::text from single_dispatch",
			Read:   func(scan kogo.Scan) string { return *id(scan) },
			Prepare: func(t kogo.Tx, e env, row string) kogo.Either[string, string] {
				if in == "prepare" {
					kogo.Tx_Execute(t, cancel)
				}
				return kogo.Either_Right[string]{Value: row}
			},
			Act: func(e env, row string) work.Act[string] {
				return work.Act_Success[string]{Result: "T-1"}
			},
			Record: func(t kogo.Tx, e env, row string, tracking string) kogo.Either[string, rt.Unit] {
				if in == "record" {
					kogo.Tx_Execute(t, cancel)
				}
				return kogo.Either_Right[rt.Unit]{}
			},
		}.Queue()
		r.List = work.NewList("depot", func(e env, a work.Alert) kogo.Either[string, rt.Unit] { return kogo.Either_Right[rt.Unit]{} }, book)
		one(`with p as (insert into parcel (id, form, address, grams) values ('00000000-0000-0000-0000-000000000001', 'single', '1 Main St', 100) returning id)
			insert into single_dispatch (id, next_attempt_at, due_at, parcel_id) select id, now(), now(), id from p returning 'ok'`)
		served := r.Pass("bookOnce")
		if failed := one("select failed::text || ' ' || coalesce(last_error, '') from single_dispatch"); failed[:5] != "false" {
			t.Errorf("a statement of %s was cancelled: the row is failed %s, outcome %s, want it still owed", in, failed, served[0].Outcome)
		}
	}
}

// Fault 2. Postgres ends the session that holds a queue's lock. Its
// runner should stop serving the queue, or take the lock again, before
// a second runner serves it too.
func TestOneWorkerAQueueAfterTheLockIsLost(t *testing.T) {
	r, one := runner(t, nil)
	r.Env.run = func(kogo.Tx) {
		e := r.Env
		e.mu.Lock()
		*e.now++
		*e.most = max(*e.most, *e.now)
		e.mu.Unlock()
		time.Sleep(100 * time.Millisecond)
		e.mu.Lock()
		*e.now--
		e.mu.Unlock()
	}
	second := *r
	ctx, cancel := context.WithCancel(context.Background())
	var loops sync.WaitGroup
	loops.Go(func() { r.Run(ctx) })
	time.Sleep(300 * time.Millisecond) // the first holds the lock
	loops.Go(func() { second.Run(ctx) })
	time.Sleep(300 * time.Millisecond) // the second waits on it
	one(`select count(pg_terminate_backend(pid))::text from pg_locks
		where locktype = 'advisory' and granted and database = (select oid from pg_database where datname = current_database())`)
	one("with p as (insert into parcel (id, form, address, grams) select gen_random_uuid(), 'single', '1 Main St', 100 from generate_series(1, 8) returning 1) select count(*)::text from p")
	for waited := 0; waited < 100 && one("select count(*)::text from parcel where status = 'new'") != "0"; waited++ {
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	loops.Wait()
	if *r.Env.most != 1 {
		t.Errorf("after the lock's session ended, %d runs of one queue were in flight at once, want 1", *r.Env.most)
	}
}
