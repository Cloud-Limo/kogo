// The test main of TestKogoTest: what an application writes in Go to
// run its Kogo tests. It makes the pool and the environment and hands
// it to the runner, which runs every test file linked in, each
// committing test on a copy of the template it names; a test's
// log lines go to stderr, apart from the failures on stdout. ROOT
// stands for the import path of the directory the Go is written to,
// whose facade alone it imports: the facade links every test file.
package main

import (
	"context"
	"log/slog"
	"os"

	app "ROOT"
	"github.com/Cloud-Limo/kogo/internal/testdb"
	"github.com/Cloud-Limo/kogo/prelude/kogo/log"
	"github.com/Cloud-Limo/kogo/prelude/kogo/test"
)

func main() {
	ctx := context.Background()
	pool, drop := testdb.Open(ctx, "../../../testdata/schema.sql") // with synchronous_commit off: see testdb.Open
	test.Template = testdb.Template()
	failed := test.Run(ctx, pool, os.Stdout, app.OpsEnv_().MaxLooks(2).Log(log.New(slog.New(slog.NewJSONHandler(os.Stderr, nil)))))
	drop()
	if failed > 0 {
		os.Exit(1)
	}
}
