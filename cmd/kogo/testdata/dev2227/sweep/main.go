// The test main of DEV-2227's probe of the runner's sweep (that issue's
// report, item 6): one committing test that does nothing, so that the
// runner sweeps for the template KOGO_TEST_TEMPLATE names, on the server
// of DATABASE_URL. It is run by hand, built from a directory under
// cmd/kogo, and no test of the repository runs it. Beside a template
// atk6_tpl, a database atk6_tpl_2026_12 that the tests' role owns and
// no session is on is dropped by the run, which made neither.
package main

import (
	"context"
	"os"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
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
	test.Template = os.Getenv("KOGO_TEST_TEMPLATE")
	test.Register(test.List[rt.Unit]{Name: "probe_test.kg", Line: 1, Column: 1, Tests: []test.Placed[rt.Unit]{
		test.Committing("a committing test that does nothing", "probe_test.kg", 3, 1, func(db kogo.Db, _ rt.Unit) rt.Unit { return rt.Unit{} }),
	}})
	if test.Run(ctx, pool, os.Stdout, rt.Unit{}) > 0 {
		os.Exit(1)
	}
}
