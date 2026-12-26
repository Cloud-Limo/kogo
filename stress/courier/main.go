// Command courier is the stress run's stand-in for the depot's two
// outside services (DEV-1566): the courier, which misbehaves by its
// seed, and the desk, which takes the alerts and never fails. It keeps
// its own log, a JSON line for every request it took and what it
// answered, which the harness loads beside the depot's tables.
//
// The courier books a booking whenever asked (POST /v1/bookings): it
// knows no key. It makes a shipment whenever asked (POST
// /v1/shipments), and books one shipment at most once (POST
// /v1/shipments/<id>/book; again is a 409), and says what it holds of
// one (GET /v1/shipments/<id>).
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// A line of the log.
type line struct {
	Seq      int64   `json:"seq"`
	At       float64 `json:"at"`    // real seconds since 1970, at arrival
	Until    float64 `json:"until"` // when the request was let go
	Clock    float64 `json:"clock"` // the depot's clock at arrival
	Pid      int     `json:"pid"`   // the daemon that asked
	Kind     string  `json:"kind"`  // booking, shipment, book, ask, alert, refusing
	Parcel   string  `json:"parcel,omitempty"`
	Shipment string  `json:"shipment,omitempty"`
	Mode     string  `json:"mode"`
	Worked   bool    `json:"worked"` // the write was made
	Status   int     `json:"status"` // what was answered; 0 for nothing
	Tracking string  `json:"tracking,omitempty"`
	Killed   bool    `json:"killed"` // the daemon was killed by this request
	Queue    string  `json:"queue,omitempty"`
	Row      string  `json:"row,omitempty"`
	RowID    string  `json:"row_id,omitempty"`
	Cause    string  `json:"cause,omitempty"`
}

type shipment struct {
	parcel, address string
	tracking        string // "" until booked
}

type courier struct {
	mu        sync.Mutex
	seq       int64
	shipments map[string]*shipment
	out       *bufio.Writer
	rng       *rand.Rand
	faults    atomic.Bool
	pFault    float64 // the share of requests that meet a fault
	pKill     float64 // the share that kill the daemon that asked
	limit     time.Duration
	clockFile string
}

func (c *courier) clock(at time.Time) float64 {
	text, _ := os.ReadFile(c.clockFile)
	offset, _ := strconv.ParseFloat(strings.TrimSpace(string(text)), 64)
	return float64(at.UnixMicro())/1e6 + offset
}

func (c *courier) write(l *line) {
	l.Until = float64(time.Now().UnixMicro()) / 1e6
	text, _ := json.Marshal(l)
	c.mu.Lock()
	c.out.Write(text)
	c.out.WriteByte('\n')
	c.out.Flush()
	c.mu.Unlock()
}

func (c *courier) begin(r *http.Request, kind string) *line {
	now := time.Now()
	pid, _ := strconv.Atoi(r.Header.Get("X-Daemon-Pid"))
	c.mu.Lock()
	c.seq++
	l := &line{Seq: c.seq, At: float64(now.UnixMicro()) / 1e6, Pid: pid, Kind: kind, Mode: "ok"}
	c.mu.Unlock()
	l.Clock = c.clock(now)
	return l
}

// The modes a request may meet. work is the write itself.
var faults = []string{"500", "500-worked", "hang", "hang-worked", "late-work", "drop", "drop-worked"}
var kills = []string{"kill-before", "kill-worked", "kill-answered"}

func (c *courier) pick() (mode string, jitter time.Duration) {
	if !c.faults.Load() {
		return "ok", 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	jitter = time.Duration(c.rng.IntN(3000)) * time.Microsecond
	switch p := c.rng.Float64(); {
	case p < c.pKill:
		return kills[c.rng.IntN(len(kills))], jitter
	case p < c.pKill+c.pFault:
		return faults[c.rng.IntN(len(faults))], jitter
	}
	return "ok", jitter
}

func kill(l *line) {
	if l.Pid > 1 {
		l.Killed = syscall.Kill(l.Pid, syscall.SIGKILL) == nil
	}
}

func hangUp(w http.ResponseWriter) {
	if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
		conn.Close()
	}
}

// serve answers one request of the courier's under the mode it meets.
// work makes the write, or refuses, and gives the answer.
func (c *courier) serve(w http.ResponseWriter, r *http.Request, l *line, work func() (int, map[string]any)) {
	mode, jitter := c.pick()
	l.Mode = mode
	past := c.limit + 50*time.Millisecond + 10*jitter
	answer := func(status int, body map[string]any) {
		l.Status = status
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(body)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}
	do := func() (int, map[string]any) {
		status, body := work()
		l.Worked = status == 200 && r.Method != http.MethodGet
		return status, body
	}
	switch mode {
	case "ok":
		answer(do())
	case "500":
		answer(500, map[string]any{"reason": "the courier is unwell"})
	case "500-worked":
		do()
		answer(500, map[string]any{"reason": "the courier is unwell"})
	case "hang":
		time.Sleep(past)
		hangUp(w)
	case "hang-worked":
		do()
		time.Sleep(past)
		hangUp(w)
	case "late-work":
		time.Sleep(past)
		do()
		hangUp(w)
	case "drop":
		hangUp(w)
	case "drop-worked":
		do()
		hangUp(w)
	case "kill-before":
		kill(l)
		hangUp(w)
	case "kill-worked":
		do()
		kill(l)
		hangUp(w)
	case "kill-answered":
		// The answer is on its way: the daemon dies between act and
		// record, or just after record, by the jitter.
		answer(do())
		time.Sleep(jitter)
		kill(l)
	}
	c.write(l)
}

// parcelOf is the parcel a shipment was made for, for the log: a
// request that meets a fault before its work is still some parcel's.
func (c *courier) parcelOf(shipment string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s := c.shipments[shipment]; s != nil {
		return s.parcel
	}
	return ""
}

func read(r *http.Request) map[string]any {
	var body map[string]any
	json.NewDecoder(r.Body).Decode(&body)
	return body
}

func text(v any) string { s, _ := v.(string); return s }

func (c *courier) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/bookings", func(w http.ResponseWriter, r *http.Request) {
		l, body := c.begin(r, "booking"), read(r)
		l.Parcel = text(body["parcel"])
		c.serve(w, r, l, func() (int, map[string]any) {
			if text(body["address"]) == "refused" {
				return 422, map[string]any{"reason": "no courier goes there"}
			}
			l.Tracking = fmt.Sprintf("T-%d", l.Seq)
			return 200, map[string]any{"tracking": l.Tracking}
		})
	})
	mux.HandleFunc("POST /v1/shipments", func(w http.ResponseWriter, r *http.Request) {
		l, body := c.begin(r, "shipment"), read(r)
		l.Parcel = text(body["parcel"])
		c.serve(w, r, l, func() (int, map[string]any) {
			l.Shipment = fmt.Sprintf("S-%d", l.Seq)
			c.mu.Lock()
			c.shipments[l.Shipment] = &shipment{parcel: l.Parcel, address: text(body["address"])}
			c.mu.Unlock()
			return 200, map[string]any{"id": l.Shipment}
		})
	})
	mux.HandleFunc("POST /v1/shipments/{id}/book", func(w http.ResponseWriter, r *http.Request) {
		l := c.begin(r, "book")
		l.Shipment = r.PathValue("id")
		l.Parcel = c.parcelOf(l.Shipment)
		c.serve(w, r, l, func() (int, map[string]any) {
			c.mu.Lock()
			defer c.mu.Unlock()
			s := c.shipments[l.Shipment]
			switch {
			case s == nil:
				return 404, map[string]any{"reason": "no such shipment"}
			case s.tracking != "":
				l.Parcel = s.parcel
				return 409, map[string]any{"reason": "already booked"}
			case s.address == "refused":
				l.Parcel = s.parcel
				return 422, map[string]any{"reason": "no courier goes there"}
			}
			l.Parcel, s.tracking = s.parcel, fmt.Sprintf("T-%d", l.Seq)
			l.Tracking = s.tracking
			return 200, map[string]any{"tracking": s.tracking}
		})
	})
	mux.HandleFunc("GET /v1/shipments/{id}", func(w http.ResponseWriter, r *http.Request) {
		l := c.begin(r, "ask")
		l.Shipment = r.PathValue("id")
		l.Parcel = c.parcelOf(l.Shipment)
		c.serve(w, r, l, func() (int, map[string]any) {
			c.mu.Lock()
			defer c.mu.Unlock()
			s := c.shipments[l.Shipment]
			if s == nil {
				return 404, map[string]any{"reason": "no such shipment"}
			}
			l.Parcel, l.Tracking = s.parcel, s.tracking
			if s.tracking == "" {
				return 200, map[string]any{"id": l.Shipment}
			}
			return 200, map[string]any{"id": l.Shipment, "tracking": s.tracking}
		})
	})
	return mux
}

// The desk takes each alert, and the harness's word on the faults.
func (c *courier) desk() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/alerts", func(w http.ResponseWriter, r *http.Request) {
		l, body := c.begin(r, "alert"), read(r)
		l.Queue, l.RowID, l.Row, l.Cause = text(body["queue"]), text(body["id"]), text(body["row"]), text(body["cause"])
		l.Status, l.Worked = 200, true
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte("{}"))
		c.write(l)
	})
	mux.HandleFunc("POST /control/faults/{on}", func(w http.ResponseWriter, r *http.Request) {
		c.faults.Store(r.PathValue("on") == "on")
	})
	return mux
}

func main() {
	addr := flag.String("addr", "127.0.0.1:15401", "the courier's address")
	deskAddr := flag.String("desk", "127.0.0.1:15402", "the desk's address")
	logFile := flag.String("log", "courier.jsonl", "the log")
	seed := flag.Uint64("seed", 1, "the seed of its faults")
	pFault := flag.Float64("fault", 0.3, "the share of requests that meet a fault")
	pKill := flag.Float64("kill", 0.05, "the share of requests that kill the daemon that asked")
	limit := flag.Duration("limit", 250*time.Millisecond, "the daemon's limit for a call, which a hang passes")
	clockFile := flag.String("clock", "clock", "the file that holds the clock's offset in seconds")
	refuse := flag.Bool("refuse", true, "close the courier's door now and then")
	flag.Parse()

	f, err := os.Create(*logFile)
	if err != nil {
		panic(err)
	}
	c := &courier{shipments: map[string]*shipment{}, out: bufio.NewWriter(f), rng: rand.New(rand.NewPCG(*seed, 1566)),
		pFault: *pFault, pKill: *pKill, limit: *limit, clockFile: *clockFile}
	c.faults.Store(true)

	deskLn, err := net.Listen("tcp", *deskAddr)
	if err != nil {
		panic(err)
	}
	go http.Serve(deskLn, c.desk())

	// The courier keeps no connection, so that a closed door refuses
	// the next request and not only the next connection.
	srv := &http.Server{Handler: c.handler()}
	srv.SetKeepAlivesEnabled(false)
	doorRng := rand.New(rand.NewPCG(*seed, 77))
	go func() {
		for {
			ln, err := net.Listen("tcp", *addr)
			if err != nil {
				time.Sleep(5 * time.Millisecond)
				continue
			}
			open := time.Duration(400+doorRng.IntN(1600)) * time.Millisecond
			shut := time.Duration(30+doorRng.IntN(220)) * time.Millisecond
			go srv.Serve(ln)
			for waited := time.Duration(0); waited < open || !*refuse || !c.faults.Load(); waited += 20 * time.Millisecond {
				time.Sleep(20 * time.Millisecond)
			}
			ln.Close()
			l := &line{At: float64(time.Now().UnixMicro()) / 1e6, Kind: "refusing", Mode: "refusing"}
			time.Sleep(shut)
			c.write(l)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	<-stop
	c.mu.Lock()
	c.out.Flush()
	f.Close()
	os.Exit(0)
}
