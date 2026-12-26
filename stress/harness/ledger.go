package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// A call is one request a client made and what it was told.
type call struct {
	N       int64  `json:"n"`
	ID      string `json:"id"`
	Op      string `json:"op"`
	From    int    `json:"from_id"`
	To      int    `json:"to_id"`
	Cents   int64  `json:"cents"`
	Outcome string `json:"outcome"` // ok, refused, unknown, or the status
	Message string `json:"message"`
}

var ops = []string{"transfer", "transferLocked", "transferNoted"}

// ledgerRound has many clients move money between few accounts while
// the server, its backends and its Postgres are killed.
func (w *worker) ledgerRound(seed uint64, ps []promise) result {
	began := time.Now()
	rng := rand.New(rand.NewPCG(seed, 1))
	names := []string{"all", "conflicts alone", "server killed", "postgres", "clients leave"}
	prof := rng.IntN(len(names))
	if *profile >= 0 {
		prof = *profile
	}
	// weights: kill -9 the server, a backend killed, postgres fast, postgres immediate
	weights := [][]int{{5, 9, 1, 1}, {0, 0, 0, 0}, {1, 0, 0, 0}, {0, 10, 1, 1}, {0, 0, 0, 0}}[prof]
	leave := []int{12, 0, 0, 0, 40}[prof] // of a hundred calls, how many the client leaves
	res := result{Seed: seed, Mode: "ledger", Profile: names[prof], Daemons: 1, Did: map[string]int{}, Broken: map[string]int{}, Examples: map[string]any{}}
	dir := filepath.Join(*outDir, fmt.Sprintf("round-%d", seed))
	os.RemoveAll(dir)
	must(os.MkdirAll(dir, 0o755))
	w.pgStart()
	w.freshDB()
	accounts := 3 + rng.IntN(4)
	w.admin("stress", fmt.Sprintf("insert into account select n, 500, 500 from generate_series(1, %d) n", accounts))

	addr := fmt.Sprintf("127.0.0.1:%d", w.port+3)
	f := &fleet{procs: make([]*exec.Cmd, 1), bin: filepath.Join(*binDir, "ledgerd"), logs: filepath.Join(dir, "ledgerd"), died: map[string]int{},
		rng: rand.New(rand.NewPCG(seed, 2)), env: []string{"DATABASE_URL=" + w.dsn("stress"), "LISTEN=" + addr, "GORACE=halt_on_error=1"}}
	f.up()

	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 64}}
	var mu sync.Mutex
	var calls []call
	var n atomic.Int64
	end := time.Now().Add(*chaosFor)
	var clients sync.WaitGroup
	for c := range 32 {
		clients.Go(func() {
			rng := rand.New(rand.NewPCG(seed, uint64(100+c)))
			var doubt []call // sent, and not known to be made: some are sent again
			for time.Now().Before(end) {
				in := call{ID: uuid(rng), Op: "transfer", From: 1 + rng.IntN(accounts), To: 1 + rng.IntN(accounts), Cents: int64(1 + rng.IntN(200))}
				in.Op = ops[rng.IntN(len(ops))]
				switch k := rng.IntN(100); {
				case k < 2:
					in.To = 99
				case k < 3:
					in.Cents = 0
				case k < 18 && len(doubt) > 0: // the same transfer again, as sent
					at := rng.IntN(len(doubt))
					in = doubt[at]
					doubt = append(doubt[:at], doubt[at+1:]...)
					if rng.IntN(2) == 0 {
						in.Op = ops[rng.IntN(len(ops))]
					}
				}
				in.N = n.Add(1)
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				leaves := rng.IntN(100) < leave
				if leaves {
					ctx, cancel = context.WithTimeout(context.Background(), time.Duration(rng.IntN(6000))*time.Microsecond)
				}
				body, _ := json.Marshal(map[string]any{"id": in.ID, "from": in.From, "to": in.To, "cents": in.Cents})
				req, _ := http.NewRequestWithContext(ctx, "POST", "http://"+addr+"/rpc/"+in.Op, bytes.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				in.Outcome = "unknown"
				if resp, err := client.Do(req); err != nil {
					in.Message = "no answer"
					if leaves && ctx.Err() != nil {
						in.Message = "the client left"
					} else if ctx.Err() != nil {
						in.Message = "no answer in 10 seconds"
					} else {
						time.Sleep(time.Duration(5+rng.IntN(20)) * time.Millisecond) // the server is down
					}
				} else {
					text, err := io.ReadAll(resp.Body)
					resp.Body.Close()
					var answer struct{ Type, Message string }
					switch {
					case err != nil:
						in.Message = "the answer broke off"
					case resp.StatusCode != 200:
						in.Message = fmt.Sprint(resp.StatusCode)
						time.Sleep(time.Duration(5+rng.IntN(20)) * time.Millisecond) // the database is down
						if resp.StatusCode != 503 && resp.StatusCode != 499 {
							in.Outcome = fmt.Sprint(resp.StatusCode)
							in.Message = string(text)
						}
					case json.Unmarshal(text, &answer) != nil:
						in.Outcome, in.Message = "unreadable", string(text)
					default:
						in.Outcome, in.Message = answer.Type, answer.Message
					}
				}
				cancel()
				if in.Outcome == "unknown" || rng.IntN(20) == 0 {
					doubt = append(doubt, in)
				}
				mu.Lock()
				calls = append(calls, in)
				mu.Unlock()
			}
		})
	}

	total := 0
	for _, x := range weights {
		total += x
	}
	events := []string{"kill -9 of the server", "backend killed", "postgres stopped fast", "postgres stopped immediate"}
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
			ok = f.signal(0, syscall.SIGKILL)
		case 1:
			ok = w.try(`select pg_terminate_backend(pid) from pg_stat_activity
				where datname = 'stress' and pid <> pg_backend_pid() order by $2 and state = 'idle', md5(pid::text || $1) limit 1`,
				fmt.Sprint(rng.Uint32()), rng.IntN(2) == 0)
		case 2, 3:
			w.pg("-m", []string{"fast", "immediate"}[event-2], "-w", "stop")
			time.Sleep(time.Duration(50+rng.IntN(700)) * time.Millisecond)
			if err := w.pgStart(); err != nil {
				fmt.Fprintln(os.Stderr, "harness:", err)
			}
		}
		if ok {
			res.Did[events[event]]++
		}
	}
	clients.Wait()
	w.pgStart()
	time.Sleep(300 * time.Millisecond) // a request a client left is rolled back
	f.down(syscall.SIGKILL)

	text, _ := json.Marshal(calls)
	w.admin("stress", `insert into client_call select * from jsonb_populate_recordset(null::client_call, $1::jsonb)`, string(text))
	if log, err := os.ReadFile(f.logs + "-0.log"); err == nil {
		res.Did["data races"] = strings.Count(string(log), "DATA RACE")
		res.Did["server panics"] = strings.Count(string(log), "\npanic:") + strings.Count(string(log), "\nfatal error:")
		res.Did["reruns logged"] = strings.Count(string(log), `"reruns":`) - strings.Count(string(log), `"reruns":0`)
	}
	for name, sql := range map[string]string{
		"calls":                              "select count(*) from client_call",
		"calls answered ok":                  "select count(*) from client_call where outcome = 'ok'",
		"calls refused":                      "select count(*) from client_call where outcome = 'refused'",
		"calls refused: too little":          "select count(*) from client_call where outcome = 'refused' and message = 'too little'",
		"calls refused: already made":        "select count(*) from client_call where outcome = 'refused' and message = 'already made'",
		"calls in doubt":                     "select count(*) from client_call where outcome = 'unknown'",
		"calls the client left":              "select count(*) from client_call where message = 'the client left'",
		"calls answered 503":                 "select count(*) from client_call where message = '503'",
		"calls with no answer in 10 seconds": "select count(*) from client_call where message = 'no answer in 10 seconds'",
		"calls sent again":                   "select count(*) - count(distinct id) from client_call",
		"transfers made":                     "select count(*) from transfer",
		"transfers made in doubt":            "select count(*) from transfer t where not exists (select from client_call c where c.id = t.id and c.outcome = 'ok')",
	} {
		res.Did[name] = w.count(sql)
	}
	w.check(ps, &res)
	res.Seconds = time.Since(began).Seconds()
	w.finish(dir, &res)
	return res
}
