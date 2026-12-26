// Command depotd is the stress run's worker (DEV-1566): the work list
// of stress/kg/depot.kg, served by the runner as an application's main
// would hand it over. Its clock is the machine's plus the seconds the
// harness writes into a file, so that the harness sets it forward; its
// Wait shortens the runner's 10-second pauses, which a round cannot
// sit through.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	khttp "github.com/Cloud-Limo/kogo/prelude/kogo/http"
	ktime "github.com/Cloud-Limo/kogo/prelude/kogo/time"
	"github.com/Cloud-Limo/kogo/prelude/kogo/work"
	"github.com/Cloud-Limo/kogo/stress/gen/stress/depot"
	"github.com/jackc/pgx/v5/pgxpool"
)

// offsetClock is the system's clock plus the file's seconds. The
// prelude makes a Clock only as SystemClock or FixedClock, so this
// sets the one field it has: nothing of the runtime is changed.
func offsetClock(file string) ktime.Clock {
	var last atomic.Int64 // every queue's loop reads the clock
	now := func() ktime.Instant {
		if text, err := os.ReadFile(file); err == nil {
			if s, err := strconv.ParseFloat(strings.TrimSpace(string(text)), 64); err == nil {
				for was := last.Load(); int64(s*1e9) > was && !last.CompareAndSwap(was, int64(s*1e9)); was = last.Load() {
				}
			}
		}
		t := time.Now().Add(time.Duration(last.Load()))
		return ktime.Instant{Seconds: t.Unix(), Nanos: int32(t.Nanosecond())}
	}
	c := ktime.SystemClock()
	f := reflect.ValueOf(&c).Elem().Field(0)
	reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem().Set(reflect.ValueOf(now))
	return c
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil)).With("pid", os.Getpid())
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		panic(err)
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	cfg.MaxConns = 6
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		panic(err)
	}
	kogo.CheckPool(pool)
	limit, err := time.ParseDuration(os.Getenv("COURIER_LIMIT"))
	if err != nil {
		panic(err)
	}
	service := func(address string) khttp.Http {
		h, err := khttp.New(khttp.Service{Address: address, Encoding: khttp.JSON, MaxAnswer: 1 << 12, Timeout: limit,
			Headers: map[string]string{"X-Daemon-Pid": strconv.Itoa(os.Getpid())}, Log: log})
		if err != nil {
			panic(err)
		}
		return h
	}
	env := depot.DepotEnv{Courier: service(os.Getenv("COURIER")), Desk: service(os.Getenv("DESK")), Clock: offsetClock(os.Getenv("CLOCK_FILE"))}
	runner := &work.Runner[depot.DepotEnv]{Db: kogo.NewDb(context.Background(), pool), Env: env, List: depot.Depot, Log: log,
		Wait: func(ctx context.Context, d time.Duration) {
			if d >= time.Second {
				d /= 20
			}
			work.Sleep(ctx, d)
		}}
	log.Info("depotd: serving")
	runner.Run(ctx)
	log.Info("depotd: stopped")
}
