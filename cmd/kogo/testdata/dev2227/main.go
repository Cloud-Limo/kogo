// The test main of DEV-2227's probe of the test runner (that issue's
// report, items 5 and 6): the pool as DATABASE_URL's role, and the
// template KOGO_TEST_TEMPLATE names. ROOT stands for the import path of
// the directory the Go is written to, inside this module. It is run by
// hand, and no test of the repository runs it:
//
//   - two databases, each with schema.sql loaded by the role that is to
//     own the tables, the second the template, marked is_template and
//     shut to connections, with TRIGGER on its tables granted to the
//     tests' role, which has createdb;
//   - wall.kg and wall_test.kg in a directory src beside this file, in
//     a directory under cmd/kogo;
//   - kogo test src out . with DATABASE_URL naming the first database
//     as the tests' role.
//
// As a role that owns no table, T1 fails to print the role, T3 fails as
// it should (the policy refuses), T5 and T7b fail as they should
// (refused() names what was written), T6 fails where it should pass,
// and T4 and T7 pass where the call they hold refused had written.
package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	app "ROOT"
	khttp "github.com/Cloud-Limo/kogo/prelude/kogo/http"
	"github.com/Cloud-Limo/kogo/prelude/kogo/test"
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
	courier, err := khttp.New(khttp.Service{Address: "http://127.0.0.1:1", Encoding: khttp.JSON, MaxAnswer: 1 << 10,
		Timeout: 300 * time.Millisecond, Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		panic(err)
	}
	if test.Run(ctx, pool, os.Stdout, app.WallEnv_().Courier(courier)) > 0 {
		os.Exit(1)
	}
}
