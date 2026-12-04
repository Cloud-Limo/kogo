// Command ledgerd is the stress run's server (DEV-1566): the api list
// of stress/kg/ledger.kg, mounted as an application's main would.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"

	"github.com/Cloud-Limo/kogo/prelude/kogo/rpc"
	"github.com/Cloud-Limo/kogo/stress/gen/stress/ledger"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil)).With("pid", os.Getpid())
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		panic(err)
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	cfg.MaxConns = 16
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		panic(err)
	}
	h := rpc.NewHandler(ledger.Ledger, pool, ledger.LedgerEnv{FloorCents: 0}, log)
	log.Info("ledgerd: serving")
	panic(http.ListenAndServe(os.Getenv("LISTEN"), http.StripPrefix("/rpc", h)))
}
