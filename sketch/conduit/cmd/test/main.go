// The test main: runs every Kogo test of the server on the sketch's
// database, each committing test on a copy of its template, at a
// fixed clock.
package main

import (
	"context"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Cloud-Limo/kogo/prelude/kogo/test"
	ktime "github.com/Cloud-Limo/kogo/prelude/kogo/time"

	"conduit/out/conduit"
)

func main() {
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		panic(err)
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	cfg.ConnConfig.RuntimeParams["synchronous_commit"] = "off"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		panic(err)
	}
	test.Template = "conduit_sketch_1641_template"
	test.Unread = true
	clock := test.FixedClock(ktime.Moment("2026-12-10T09:00:00Z"))
	failed := test.Run(ctx, pool, os.Stdout, conduit.Env{Clock: clock, Origin: "http://localhost:5641", Secure: false})
	pool.Close()
	if failed > 0 {
		os.Exit(1)
	}
}
