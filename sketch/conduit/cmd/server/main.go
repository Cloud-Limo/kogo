// Conduit's server: the list under /api, over the database
// DATABASE_URL names. The pages are served by Vite, which sends /api
// here (web/vite.config.ts).
package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Cloud-Limo/kogo/prelude/kogo/rpc"
	ktime "github.com/Cloud-Limo/kogo/prelude/kogo/time"

	"conduit/out/conduit"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8641", "where to listen")
	origin := flag.String("origin", "http://localhost:5641", "the pages' origin, which every call must come from")
	flag.Parse()
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Error("DATABASE_URL", "error", err)
		os.Exit(2)
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		log.Error("pool", "error", err)
		os.Exit(2)
	}
	env := conduit.Env{Clock: ktime.SystemClock(), Origin: *origin, Secure: false}
	http.Handle("/api/", http.StripPrefix("/api", rpc.NewHandler(conduit.Conduit, pool, env, log)))
	log.Info("listening", "addr", *addr)
	if err := http.ListenAndServe(*addr, nil); err != nil {
		log.Error("listen", "error", err)
		os.Exit(1)
	}
}
