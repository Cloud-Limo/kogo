// Command harness stresses the two programs of stress/kg (DEV-1566)
// while it kills what they run on, and after every round runs each
// promise of promises_queue.sql or promises_ledger.sql: a query that
// returns no row while the promise holds.
//
//	harness -mode queue|ledger -seed N -rounds N -workers N -bin DIR -out DIR
//
// Each worker has a Postgres of its own, made with initdb under -out,
// which it stops and starts at will. A round's seed is -seed plus its
// number, and is printed with what the round did and which promises
// broke: -seed S -rounds 1 runs that round again. The moments are the
// seed's; what the daemons were doing at each is not.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math/rand/v2"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	mode     = flag.String("mode", "queue", "queue or ledger")
	seed0    = flag.Uint64("seed", 1, "the first round's seed")
	rounds   = flag.Int("rounds", 1, "how many rounds")
	workers  = flag.Int("workers", 1, "how many rounds run at once")
	binDir   = flag.String("bin", "/tmp/stress-bin", "where courier, depotd and ledgerd were built")
	outDir   = flag.String("out", "/tmp/stress-1566", "where clusters and each round's files go")
	srcDir   = flag.String("src", "stress", "where schema.sql and the promises are")
	pgBin    = flag.String("pgbin", "/usr/lib/postgresql/18/bin", "Postgres's programs")
	parcels  = flag.Int("parcels", 160, "parcels a round")
	chaosFor = flag.Duration("chaos", 8*time.Second, "how long a round's faults last")
	profile  = flag.Int("profile", -1, "the faults of every round: -1 for the seed's choice")
	keep     = flag.Bool("keep", false, "keep every round's files, not only a broken one's")
	portBase = flag.Int("ports", 15400, "the first port: a worker takes ten")
	attempts = flag.Int("attempts", 3, "the attempts the depot's effects were built with, for the promise that counts them")
	known    = flag.String("known", "", "promises known to break, as Q01,Q09: reported, and no reason to exit 1")
	limit    = flag.Duration("limit", 250*time.Millisecond, "the daemon's limit for a call of the courier")
)

// A promise is one block of a promises file.
type promise struct{ ID, Where, Text, SQL string }

func readPromises(file string) []promise {
	text, err := os.ReadFile(file)
	must(err)
	var ps []promise
	head := regexp.MustCompile(`(?m)^-- @(\S+) ([^|]+)\| (.*)$`)
	at := head.FindAllSubmatchIndex(text, -1)
	for i, m := range at {
		end := len(text)
		if i+1 < len(at) {
			end = at[i+1][0]
		}
		ps = append(ps, promise{string(text[m[2]:m[3]]), strings.TrimSpace(string(text[m[4]:m[5]])), string(text[m[6]:m[7]]),
			strings.TrimSpace(string(text[m[1]:end]))})
	}
	return ps
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

// A worker runs one round at a time on its own Postgres.
type worker struct {
	n     int
	pgDir string
	port  int
}

func (w *worker) pg(args ...string) error {
	cmd := exec.Command(filepath.Join(*pgBin, "pg_ctl"), append([]string{"-D", w.pgDir, "-s"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("pg_ctl %v: %v: %s", args, err, out)
	}
	return nil
}

func (w *worker) pgStart() error {
	return w.pg("-w", "-t", "60", "-l", filepath.Join(w.pgDir, "log"), "start")
}

func (w *worker) dsn(db string) string {
	return fmt.Sprintf("postgres://kogo@127.0.0.1:%d/%s", w.port, db)
}

// initCluster makes the worker's Postgres, once. It does not sync: a
// round kills processes and never the machine, and a write the kernel
// holds outlives every process. A deadlock is looked for after
// 20 ms, not Postgres's second, so that a round sees many.
func (w *worker) initCluster() {
	if _, err := os.Stat(filepath.Join(w.pgDir, "PG_VERSION")); err == nil {
		w.pg("-m", "immediate", "stop")
	} else {
		out, err := exec.Command(filepath.Join(*pgBin, "initdb"), "-D", w.pgDir, "-A", "trust", "-U", "kogo", "--no-sync").CombinedOutput()
		if err != nil {
			panic(fmt.Sprintf("initdb: %v: %s", err, out))
		}
		conf := fmt.Sprintf("\nport = %d\nlisten_addresses = '127.0.0.1'\nunix_socket_directories = ''\nfsync = off\nfull_page_writes = off\nmax_connections = 120\nshared_buffers = 64MB\nautovacuum = off\ndeadlock_timeout = 20ms\n", w.port)
		f, err := os.OpenFile(filepath.Join(w.pgDir, "postgresql.conf"), os.O_APPEND|os.O_WRONLY, 0)
		must(err)
		f.WriteString(conf)
		f.Close()
	}
	must(w.pgStart())
	schema, err := os.ReadFile(filepath.Join(*srcDir, "schema.sql"))
	must(err)
	w.admin("postgres", "drop database if exists stress_template with (force)")
	w.admin("postgres", "create database stress_template")
	w.admin("stress_template", string(schema)+harnessTables)
}

const harnessTables = `
create table courier_log (seq bigint, at double precision, until double precision, clock double precision, pid integer,
    kind text, parcel text, shipment text, mode text, worked boolean, status integer, tracking text, killed boolean,
    queue text, row text, row_id text, cause text);
create table act_log (pid integer, queue text, id text, result text, started double precision, ended double precision);
create table lost_log (pid integer, queue text, at double precision);
create table round (profile text, daemons integer, attempts integer);
create table client_call (n bigint, id uuid, op text, from_id integer, to_id integer, cents bigint, outcome text, message text);
`

// admin runs one statement on a connection of its own, and waits out
// a Postgres that is down.
func (w *worker) admin(db, sql string, args ...any) {
	for try := 0; ; try++ {
		err := func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			conn, err := pgx.Connect(ctx, w.dsn(db))
			if err != nil {
				return err
			}
			defer conn.Close(ctx)
			if len(args) == 0 {
				_, err = conn.Exec(ctx, sql, pgx.QueryExecModeSimpleProtocol)
			} else {
				_, err = conn.Exec(ctx, sql, args...)
			}
			return err
		}()
		if err == nil {
			return
		}
		if try > 400 {
			panic(fmt.Sprintf("worker %d: %s: %v", w.n, sql, err))
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// try runs a statement once, and says whether it ran.
func (w *worker) try(sql string, args ...any) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, w.dsn("stress"))
	if err != nil {
		return false
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, sql, args...)
	return err == nil
}

func (w *worker) count(sql string) (n int) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, w.dsn("stress"))
	if err != nil {
		return -1
	}
	defer conn.Close(ctx)
	if conn.QueryRow(ctx, sql).Scan(&n) != nil {
		return -1
	}
	return n
}

func (w *worker) cancelWaiting() (cancelled int) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, w.dsn("stress"))
	if err != nil {
		return 0
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, "begin; select from parcel where status = 'queued' for update"); err != nil {
		return 0
	}
	time.Sleep(80 * time.Millisecond)
	conn.QueryRow(ctx, `select count(*) filter (where pg_cancel_backend(pid)) from pg_stat_activity
		where datname = 'stress' and wait_event_type = 'Lock'`).Scan(&cancelled)
	conn.Exec(ctx, "rollback")
	return cancelled
}

// holdLocks locks the queued parcels for longer than the round's
// transaction_timeout, and cancels nothing: a step that waits on one,
// prepare's read, record's or failed's write, outlasts the session's
// limit, and Postgres ends its connection (25P04). DEV-2226.
func (w *worker) holdLocks() int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	held, err := pgx.Connect(ctx, w.dsn("stress"))
	if err != nil {
		return 0
	}
	defer held.Close(ctx)
	// Its own session has no limit.
	if _, err := held.Exec(ctx, "set transaction_timeout = 0; begin; select from parcel where status = 'queued' for update"); err != nil {
		return 0
	}
	time.Sleep(2 * timeLimit)
	held.Exec(ctx, "rollback")
	return 1
}

// timeLimit is the transaction_timeout of a round of time limits.
const timeLimit = 400 * time.Millisecond

// deadlock locks the queued parcels and then their dispatches, where
// the runner locks a dispatch and then its parcel: Postgres ends one
// of the two that wait on each other with a deadlock, most often the
// runner's, which began to wait first. It says whether it locked.
func (w *worker) deadlock() int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, w.dsn("stress"))
	if err != nil {
		return 0
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, "begin; select from parcel where status = 'queued' for update"); err != nil {
		return 0
	}
	time.Sleep(30 * time.Millisecond)
	conn.Exec(ctx, "select from single_dispatch where done_at is null and not failed for update")
	conn.Exec(ctx, "select from pair_dispatch where done_at is null and not failed for update")
	conn.Exec(ctx, "rollback")
	return 1
}

// A fleet is the daemons of a round: it starts each again when it
// dies, unless it holds them all down.
type fleet struct {
	mu     sync.Mutex
	procs  []*exec.Cmd
	hold   bool
	bin    string
	env    []string
	logs   string
	starts int
	died   map[string]int // how each exit came
	rng    *rand.Rand
}

func (f *fleet) start(slot int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.hold || f.procs[slot] != nil {
		return
	}
	log, err := os.OpenFile(fmt.Sprintf("%s-%d.log", f.logs, slot), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	must(err)
	cmd := exec.Command(f.bin)
	cmd.Env = append(os.Environ(), f.env...)
	cmd.Stderr, cmd.Stdout = log, log
	must(cmd.Start())
	log.Close()
	f.procs[slot] = cmd
	f.starts++
	go func() {
		err := cmd.Wait()
		how := "exit 0"
		if err != nil {
			how = err.Error()
		}
		f.mu.Lock()
		f.died[how]++
		f.procs[slot] = nil
		pause := time.Duration(f.rng.IntN(200)) * time.Millisecond
		f.mu.Unlock()
		time.Sleep(pause)
		f.start(slot)
	}()
}

func (f *fleet) signal(slot int, sig syscall.Signal) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p := f.procs[slot]; p != nil {
		return p.Process.Signal(sig) == nil
	}
	return false
}

// down holds every daemon down, by sig, and says how many would not
// go within 15 seconds and were killed.
func (f *fleet) down(sig syscall.Signal) (stuck int) {
	f.mu.Lock()
	f.hold = true
	f.mu.Unlock()
	for waited := 0; ; waited++ {
		f.mu.Lock()
		up := 0
		for _, p := range f.procs {
			if p != nil {
				up++
				if waited == 0 {
					p.Process.Signal(sig)
				} else if waited == 1500 {
					stuck++
					p.Process.Signal(syscall.SIGKILL)
				}
			}
		}
		f.mu.Unlock()
		if up == 0 {
			return stuck
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (f *fleet) up() {
	f.mu.Lock()
	f.hold = false
	n := len(f.procs)
	f.mu.Unlock()
	for slot := range n {
		f.start(slot)
	}
}

// A result is what a round did and which promises broke.
type result struct {
	Seed     uint64         `json:"seed"`
	Mode     string         `json:"mode"`
	Profile  string         `json:"profile"`
	Daemons  int            `json:"daemons"`
	Seconds  float64        `json:"seconds"`
	Did      map[string]int `json:"did"`
	Broken   map[string]int `json:"broken"`
	Examples map[string]any `json:"examples,omitempty"`
	Dir      string         `json:"dir,omitempty"`
}

func setClock(file string, seconds float64) {
	must(os.WriteFile(file+".tmp", []byte(fmt.Sprintf("%.3f\n", seconds)), 0o644))
	must(os.Rename(file+".tmp", file))
}

// The faults of a round, alone and together.
type faults struct {
	name                                        string
	courierFault, courierKill                   float64
	refuse                                      bool
	kill9, term, leap, backend, pgFast, pgCrash int // weights of each event
	withdraw, cancel, deadlock, limits          int
	leapByKill                                  bool // a leap takes the daemons down with kill -9, not SIGTERM
	daemons                                     int  // 0 for the seed's 1 to 3
}

var profiles = []faults{
	{name: "all", courierFault: 0.3, courierKill: 0.06, refuse: true, kill9: 6, term: 2, leap: 6, backend: 4, pgFast: 1, pgCrash: 1, withdraw: 2, leapByKill: true},
	{name: "kills", courierKill: 0.12, kill9: 8, leap: 5, leapByKill: true},
	{name: "courier", courierFault: 0.45, refuse: true, leap: 5, withdraw: 1},
	{name: "postgres", backend: 6, pgFast: 2, pgCrash: 2, leap: 4},
	{name: "three daemons", courierFault: 0.1, courierKill: 0.04, kill9: 4, term: 4, leap: 4, backend: 3, leapByKill: true, daemons: 3},
	{name: "SIGTERM alone", term: 8, leap: 4, withdraw: 1},
	{name: "all", courierFault: 0.3, courierKill: 0.06, refuse: true, kill9: 6, term: 2, leap: 6, backend: 4, pgFast: 1, pgCrash: 1, withdraw: 2, leapByKill: true},
	// Not among the seed's choices: -profile 7 alone runs it.
	{name: "statements cancelled", cancel: 8, leap: 3},
	// Nor this: -profile 8.
	{name: "deadlocks", deadlock: 8, leap: 3},
	// -profile 9: one daemon, stopped and started and its clock set
	// forward, with nothing that makes a row wait: for the order.
	{name: "order", term: 6, leap: 5, daemons: 1},
	// -profile 10 (DEV-2226): the database ends each session whose
	// transaction outlasts 400 ms, and the queued parcels are locked
	// for 800 ms at a time, so steps, failed and recovery outlast it;
	// the courier is slow at times, so that a lock lands while an act is
	// out and record waits on it.
	// No daemon is killed, so no alert may be lost.
	{name: "time limits", courierFault: 0.2, limits: 8, leap: 3},
}

// seeded is how many of the profiles a seed chooses among.
const seeded = 7

func (w *worker) freshDB() {
	w.admin("postgres", "drop database if exists stress with (force)")
	w.admin("postgres", "create database stress template stress_template")
}

func uuid(rng *rand.Rand) string {
	return fmt.Sprintf("%08x-%04x-4%03x-8%03x-%012x", rng.Uint32(), rng.Uint32()&0xffff, rng.Uint32()&0xfff, rng.Uint32()&0xfff, rng.Uint64()&0xffffffffffff)
}

func (w *worker) queueRound(seed uint64, ps []promise) result {
	began := time.Now()
	rng := rand.New(rand.NewPCG(seed, 1))
	p := profiles[rng.IntN(seeded)]
	if *profile >= 0 {
		p = profiles[*profile]
	}
	daemons := 1 + rng.IntN(3)
	if p.daemons > 0 {
		daemons = p.daemons
	}
	res := result{Seed: seed, Mode: "queue", Profile: p.name, Daemons: daemons, Did: map[string]int{}, Broken: map[string]int{}, Examples: map[string]any{}}
	dir := filepath.Join(*outDir, fmt.Sprintf("round-%d", seed))
	os.RemoveAll(dir)
	must(os.MkdirAll(dir, 0o755))
	if err := w.pgStart(); err != nil && !strings.Contains(err.Error(), "running") {
		// already up is the usual answer
	}
	w.freshDB()
	w.admin("stress", "insert into round values ($1, $2, $3)", p.name, daemons, *attempts)
	if p.limits > 0 {
		w.admin("postgres", fmt.Sprintf("alter database stress set transaction_timeout = '%dms'", timeLimit.Milliseconds()))
	}
	clock, offset := filepath.Join(dir, "clock"), 0.0
	setClock(clock, 0)

	courierAddr, deskAddr := fmt.Sprintf("127.0.0.1:%d", w.port+1), fmt.Sprintf("127.0.0.1:%d", w.port+2)
	courier := exec.Command(filepath.Join(*binDir, "courier"), "-addr", courierAddr, "-desk", deskAddr, "-log", filepath.Join(dir, "courier.jsonl"),
		"-seed", fmt.Sprint(seed), "-fault", fmt.Sprint(p.courierFault), "-kill", fmt.Sprint(p.courierKill), "-limit", limit.String(),
		"-clock", clock, fmt.Sprintf("-refuse=%v", p.refuse))
	courier.Stderr = os.Stderr
	must(courier.Start())
	defer func() {
		if courier.ProcessState == nil {
			courier.Process.Kill()
			courier.Wait()
		}
	}()
	for try := 0; try < 200; try++ { // until the desk answers
		if r, err := http.Post("http://"+deskAddr+"/control/faults/on", "", nil); err == nil {
			r.Body.Close()
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	f := &fleet{procs: make([]*exec.Cmd, daemons), bin: filepath.Join(*binDir, "depotd"), logs: filepath.Join(dir, "depotd"), died: map[string]int{},
		rng: rand.New(rand.NewPCG(seed, 2)),
		env: []string{"DATABASE_URL=" + w.dsn("stress"), "COURIER=http://" + courierAddr, "DESK=http://" + deskAddr, "CLOCK_FILE=" + clock,
			"COURIER_LIMIT=" + limit.String(), "GORACE=halt_on_error=1"}}
	f.up()

	// The parcels, queued over the first part of the faults: most are
	// plain, and some are each kind the program fails.
	type parcel struct {
		id, form, address string
		grams, delay      int
	}
	var all []parcel
	for range *parcels {
		pc := parcel{id: uuid(rng), form: "single", address: "1 Main St", grams: 100 + rng.IntN(900)}
		if rng.IntN(2) == 0 {
			pc.form = "pair"
		}
		switch k := rng.IntN(100); {
		case k < 3:
			pc.address = "nowhere"
		case k < 6:
			pc.address = ""
		case k < 9:
			pc.address = "refused"
		case k < 11:
			pc.grams = 0
		}
		if rng.IntN(100) < 15 {
			pc.delay = 30 + rng.IntN(600)
		}
		all = append(all, pc)
	}
	end := time.Now().Add(*chaosFor)
	var inserting sync.WaitGroup
	inserting.Go(func() {
		gap := time.Duration(float64(*chaosFor) * 0.6 / float64(len(all)))
		for _, pc := range all {
			for !w.try("insert into parcel (id, form, address, grams, delay_seconds) values ($1, $2, $3, $4, $5) on conflict do nothing",
				pc.id, pc.form, pc.address, pc.grams, pc.delay) {
				time.Sleep(20 * time.Millisecond)
			}
			time.Sleep(gap)
		}
	})
	leap := func(sig syscall.Signal, by float64) {
		res.Did["stuck at SIGTERM"] += f.down(sig)
		offset += by
		setClock(clock, offset)
		f.up()
	}

	// The faults, at the seed's moments.
	weights := []int{p.kill9, p.term, p.leap, p.backend, p.pgFast, p.pgCrash, p.withdraw, p.cancel, p.deadlock, p.limits}
	names := []string{"kill -9 by the harness", "SIGTERM", "leap", "backend killed", "postgres stopped fast", "postgres stopped immediate", "withdrawn",
		"statements cancelled", "deadlocks made", "locks held past the time limit"}
	total := 0
	for _, x := range weights {
		total += x
	}
	for time.Now().Before(end) {
		time.Sleep(time.Duration(100+rng.IntN(500)) * time.Millisecond)
		if total == 0 {
			continue
		}
		pick, event := rng.IntN(total), 0
		for pick >= weights[event] {
			pick -= weights[event]
			event++
		}
		ok := true
		switch event {
		case 0:
			ok = f.signal(rng.IntN(daemons), syscall.SIGKILL)
		case 1:
			ok = f.signal(rng.IntN(daemons), syscall.SIGTERM)
		case 2:
			sig := syscall.SIGTERM
			if p.leapByKill && rng.IntN(10) < 7 {
				sig = syscall.SIGKILL
				res.Did["kill -9 by the harness"] += daemons
			}
			// Just past the lease, a back-off, or longer.
			leap(sig, []float64{121, 125, 61, 241, 600, 900, 3600}[rng.IntN(7)])
		case 3:
			// Half the time one that is at work, where there is one.
			ok = w.try(`select pg_terminate_backend(pid) from pg_stat_activity
				where datname = 'stress' and pid <> pg_backend_pid() order by $2 and state = 'idle', md5(pid::text || $1) limit 1`,
				fmt.Sprint(rng.Uint32()), rng.IntN(2) == 0)
		case 4, 5:
			how := "fast"
			if event == 5 {
				how = "immediate"
			}
			w.pg("-m", how, "-w", "stop")
			time.Sleep(time.Duration(50+rng.IntN(700)) * time.Millisecond)
			if err := w.pgStart(); err != nil {
				fmt.Fprintln(os.Stderr, "harness:", err)
			}
		case 6:
			// The status is asked again of the row the update locks:
			// record may have booked it while this waited.
			ok = w.try(`update parcel set status = 'withdrawn' where status = 'queued'
				and id = (select id from parcel where status = 'queued' order by md5(id::text || $1) limit 1)`, fmt.Sprint(rng.Uint32()))
		case 7:
			// As a statement_timeout or a lock_timeout does to a statement
			// that waits on a lock: the queued parcels are locked for a
			// moment, and each statement that waits on one is cancelled.
			res.Did[names[event]] += w.cancelWaiting()
			ok = false
		case 8:
			res.Did[names[event]] += w.deadlock()
			ok = false
		case 9:
			res.Did[names[event]] += w.holdLocks()
			ok = false
		}
		if ok {
			res.Did[names[event]]++
		}
	}
	inserting.Wait()

	// Quiet: the courier is well, and the clock is set past every
	// back-off and lease until nothing is owed.
	if r, err := http.Post("http://"+deskAddr+"/control/faults/off", "", nil); err == nil {
		r.Body.Close()
	}
	w.pgStart()
	if p.limits > 0 { // the quiet, the logs' insert and the promises run with no limit
		w.admin("postgres", "alter database stress reset transaction_timeout")
	}
	owed := `select (select count(*) from single_dispatch where done_at is null and not failed)
		+ (select count(*) from pair_dispatch where done_at is null and not failed)
		+ (select count(*) from parcel where status = 'new')`
	for pass := 0; pass < 14; pass++ {
		leap(syscall.SIGTERM, 660)
		res.Did["quiet passes"]++
		for waited := 0; waited < 100 && w.count(owed) != 0; waited++ {
			time.Sleep(30 * time.Millisecond)
		}
		if w.count(owed) == 0 {
			break
		}
	}
	res.Did["stuck at SIGTERM"] += f.down(syscall.SIGTERM)
	time.Sleep(*limit + 400*time.Millisecond) // a late answer of the courier's is logged
	courier.Process.Signal(syscall.SIGTERM)
	courier.Wait()

	// The logs, beside the tables.
	lines, err := os.ReadFile(filepath.Join(dir, "courier.jsonl"))
	must(err)
	w.admin("stress", `insert into courier_log select * from jsonb_populate_recordset(null::courier_log, $1::jsonb)`,
		"["+strings.Join(strings.Split(strings.TrimSpace(string(lines)), "\n"), ",")+"]")
	// The notes of an alert that takes a Tx, beside the desk's own log
	// of the alerts it was sent: the promises read both as alerts.
	w.admin("stress", `insert into courier_log (kind, queue, row, row_id, cause) select 'alert', queue, row, coalesce(row_id, ''), cause from desk_note`)
	var acts, lost []map[string]any
	for slot := range daemons {
		file, err := os.Open(fmt.Sprintf("%s-%d.log", f.logs, slot))
		if err != nil {
			continue
		}
		scan := bufio.NewScanner(file)
		scan.Buffer(make([]byte, 1<<20), 1<<20)
		for scan.Scan() {
			text := scan.Bytes()
			var l struct {
				Time                   time.Time
				Msg, Queue, Id, Result string
				Pid                    int
				Duration               int64
			}
			if !bytes.HasPrefix(text, []byte("{")) || json.Unmarshal(text, &l) != nil {
				if bytes.Contains(text, []byte("DATA RACE")) {
					res.Did["data races"]++
				} else if bytes.HasPrefix(text, []byte("panic:")) || bytes.HasPrefix(text, []byte("fatal error:")) {
					res.Did["daemon panics"]++
				}
				continue
			}
			switch {
			case l.Msg == "work: act":
				ended := float64(l.Time.UnixMicro()) / 1e6
				acts = append(acts, map[string]any{"pid": l.Pid, "queue": l.Queue, "id": l.Id, "result": l.Result, "started": ended - float64(l.Duration)/1e9, "ended": ended})
				res.Did["act "+strings.TrimPrefix(strings.SplitN(l.Result, "[", 2)[0], "work.Act_")]++
			case strings.HasPrefix(l.Msg, "work: the queue's lock ended with its session"):
				lost = append(lost, map[string]any{"pid": l.Pid, "queue": l.Queue, "at": float64(l.Time.UnixMicro()) / 1e6})
				res.Did["log: the queue's lock ended with its session"]++
			case strings.HasPrefix(l.Msg, "work: the row is no longer this claim's"):
				res.Did["log: the row is no longer this claim's"]++
			case strings.HasPrefix(l.Msg, "work: "):
				// Every other line of the runner's, by its words to the first
				// comma or colon: the runner of 26 Dec 2026 logs lines that
				// the one of 4 Dec did not.
				res.Did["log: "+strings.FieldsFunc(strings.TrimPrefix(l.Msg, "work: "), func(r rune) bool { return r == ',' || r == ':' })[0]]++
			}
		}
		file.Close()
	}
	actsJSON, _ := json.Marshal(acts)
	if len(acts) > 0 {
		w.admin("stress", `insert into act_log select * from jsonb_populate_recordset(null::act_log, $1::jsonb)`, string(actsJSON))
	}
	if lostJSON, _ := json.Marshal(lost); len(lost) > 0 {
		w.admin("stress", `insert into lost_log select * from jsonb_populate_recordset(null::lost_log, $1::jsonb)`, string(lostJSON))
	}
	f.mu.Lock()
	for how, n := range f.died {
		switch how {
		case "exit 0", "signal: killed":
		default:
			res.Did["daemon ended: "+how] += n
		}
	}
	res.Did["daemon starts"] = f.starts
	f.mu.Unlock()
	for name, sql := range map[string]string{
		"parcels":                "select count(*) from parcel",
		"parcels booked":         "select count(*) from parcel where status = 'booked'",
		"rows failed":            "select (select count(*) from single_dispatch where failed) + (select count(*) from pair_dispatch where failed)",
		"rows failed Exhausted":  "select (select count(*) from single_dispatch where failure = 'Exhausted') + (select count(*) from pair_dispatch where failure = 'Exhausted')",
		"rows failed Unrecorded": "select (select count(*) from single_dispatch where failure = 'Unrecorded') + (select count(*) from pair_dispatch where failure = 'Unrecorded')",
		"alerts":                 "select count(*) from courier_log where kind = 'alert'",
		"alerts written in the row's transaction":  "select count(*) from desk_note",
		"rows failed with their failed not called": "select (select count(*) from single_dispatch where failed and failed_calls = 0) + (select count(*) from pair_dispatch where failed and failed_calls = 0)",
		"courier requests":                         "select count(*) from courier_log where kind in ('booking', 'shipment', 'book', 'ask')",
		"courier writes made":                      "select count(*) from courier_log where worked and kind in ('booking', 'shipment', 'book')",
		"courier faults":                           "select count(*) from courier_log where kind in ('booking', 'shipment', 'book', 'ask') and mode <> 'ok'",
		"courier refusing":                         "select count(*) from courier_log where kind = 'refusing'",
		"kill -9 by the courier":                   "select count(*) from courier_log where killed",
		"kill -9 before the write":                 "select count(*) from courier_log where killed and mode = 'kill-before'",
		"kill -9 after the write":                  "select count(*) from courier_log where killed and mode = 'kill-worked'",
		"kill -9 after the answer":                 "select count(*) from courier_log where killed and mode = 'kill-answered'",
		"kill -9 at the second write":              "select count(*) from courier_log where killed and kind = 'book'",
		"shipments made and not booked":            "select count(*) from courier_log s where s.kind = 'shipment' and s.worked and not exists (select from courier_log b where b.kind = 'book' and b.worked and b.shipment = s.shipment)",
		"rows due later":                           "select count(*) from parcel where delay_seconds > 0",
		"rows Exhausted that the courier had booked": `select (select count(*) from single_dispatch d where failure = 'Exhausted' and exists (select from courier_log c where c.kind = 'booking' and c.worked and c.parcel = d.parcel_id::text))
			+ (select count(*) from pair_dispatch d where failure = 'Exhausted' and exists (select from courier_log c where c.kind = 'book' and c.worked and c.parcel = d.parcel_id::text))`,
		"rows failed NotMade":                       "select (select count(*) from single_dispatch where failure = 'NotMade') + (select count(*) from pair_dispatch where failure = 'NotMade')",
		"rows failed Declined":                      "select (select count(*) from single_dispatch where failure = 'Declined') + (select count(*) from pair_dispatch where failure = 'Declined')",
		"parcels the job failed":                    "select count(*) from parcel p where status = 'failed' and not exists (select from single_dispatch d where d.parcel_id = p.id) and not exists (select from pair_dispatch d where d.parcel_id = p.id)",
		"most bookings of one parcel, one write":    "select coalesce(max(n), 0) from (select count(*) n from courier_log where kind = 'booking' and worked group by parcel) d",
		"kill -9 after the first write's answer":    "select count(*) from courier_log where killed and kind = 'shipment' and mode = 'kill-answered'",
		"parcels of one write":                      "select count(*) from parcel where form = 'single'",
		"booked twice: parcels":                     "select count(*) from (select from courier_log where kind = 'booking' and worked group by parcel having count(*) > 1) d",
		"booked again after an answer lost":         again + "b.mode in ('500-worked', 'hang-worked', 'late-work', 'drop-worked')",
		"booked again after the courier's kill -9":  again + "b.killed",
		"booked again after an answer that arrived": again + "b.mode = 'ok'",
	} {
		res.Did[name] = w.count(sql)
	}
	w.check(ps, &res)
	res.Seconds = time.Since(began).Seconds()
	w.finish(dir, &res)
	return res
}

// again counts the bookings made for a parcel that had one made before, by what became of the one before.
const again = `select count(*) from courier_log b where b.kind = 'booking' and b.worked
	and exists (select from courier_log c where c.kind = 'booking' and c.worked and c.parcel = b.parcel and c.seq > b.seq)
	and b.seq = (select max(e.seq) from courier_log e where e.kind = 'booking' and e.worked and e.parcel = b.parcel
		and e.seq < (select min(c.seq) from courier_log c where c.kind = 'booking' and c.worked and c.parcel = b.parcel and c.seq > b.seq)) and `

// check runs each promise, and keeps how many rows broke it and the
// first few.
func (w *worker) check(ps []promise, res *result) {
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, w.dsn("stress"))
	must(err)
	defer conn.Close(ctx)
	for _, p := range ps {
		rows, err := conn.Query(ctx, p.SQL)
		must(err)
		var broke []string
		for rows.Next() {
			vals, err := rows.Values()
			must(err)
			broke = append(broke, fmt.Sprint(vals))
		}
		if err := rows.Err(); err != nil {
			panic(fmt.Sprintf("%s: %v", p.ID, err))
		}
		if len(broke) > 0 {
			res.Broken[p.ID] = len(broke)
			res.Examples[p.ID] = broke[:min(len(broke), 3)]
		}
	}
}

// finish keeps a broken round's files and its database's dump, and
// removes a round's that held.
func (w *worker) finish(dir string, res *result) {
	if len(res.Broken) == 0 && !*keep && res.Did["data races"] == 0 && res.Did["daemon panics"] == 0 {
		os.RemoveAll(dir)
		return
	}
	res.Dir = dir
	out, err := exec.Command(filepath.Join(*pgBin, "pg_dump"), "--inserts", "-f", filepath.Join(dir, "db.sql"), w.dsn("stress")).CombinedOutput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "harness: pg_dump: %v: %s\n", err, out)
	}
}

func main() {
	flag.Parse()
	must(os.MkdirAll(*outDir, 0o755))
	ps := readPromises(filepath.Join(*srcDir, "promises_"+*mode+".sql"))
	results, err := os.OpenFile(filepath.Join(*outDir, "results-"+*mode+".jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	must(err)
	var mu sync.Mutex
	total, broken, rounds_ := map[string]int{}, map[string]int{}, 0
	seeds := map[string][]uint64{}
	next := make(chan uint64)
	var wg sync.WaitGroup
	for n := range *workers {
		w := &worker{n: n, pgDir: filepath.Join(*outDir, fmt.Sprintf("pg-%d", n)), port: *portBase + 10*n}
		wg.Go(func() {
			w.initCluster()
			defer w.pg("-m", "immediate", "stop")
			for seed := range next {
				var res result
				if *mode == "queue" {
					res = w.queueRound(seed, ps)
				} else {
					res = w.ledgerRound(seed, ps)
				}
				text, _ := json.Marshal(res)
				mu.Lock()
				results.Write(append(text, '\n'))
				rounds_++
				for k, v := range res.Did {
					total[k] += v
				}
				for k, v := range res.Broken {
					broken[k] += v
					seeds[k] = append(seeds[k], seed)
				}
				fmt.Printf("seed %d %s/%s daemons %d %.1fs broken %v\n", seed, res.Mode, res.Profile, res.Daemons, res.Seconds, res.Broken)
				mu.Unlock()
			}
		})
	}
	for i := range *rounds {
		next <- *seed0 + uint64(i)
	}
	close(next)
	wg.Wait()
	fmt.Printf("\n%d rounds of %s, seeds %d to %d\n", rounds_, *mode, *seed0, *seed0+uint64(*rounds)-1)
	keys := make([]string, 0, len(total))
	for k := range total {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  %-40s %d\n", k, total[k])
	}
	for _, p := range ps {
		verdict := "held"
		if broken[p.ID] > 0 {
			s := seeds[p.ID]
			verdict = fmt.Sprintf("BROKEN: %d rows in %d rounds, first seeds %v", broken[p.ID], len(s), s[:min(len(s), 5)])
		}
		fmt.Printf("%s %s: %s\n", p.ID, p.Text, verdict)
		if broken[p.ID] > 0 && !strings.Contains(","+*known+",", ","+p.ID+",") {
			defer os.Exit(1)
		}
	}
}
