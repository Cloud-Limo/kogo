// The test main of TestFlips's application, a module of its own:
// a pool on $DATABASE_URL, and no environment but Unit.
package main

import (
	"context"
	"os"

	_ "flipapp/out" // links every test file
	"github.com/Cloud-Limo/kogo/prelude/kogo/test"
	"github.com/Cloud-Limo/kogo/rt"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		panic(err)
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		panic(err)
	}
	failed := test.Run(ctx, pool, os.Stdout, rt.Unit{})
	pool.Close()
	if failed > 0 {
		os.Exit(1)
	}
}
