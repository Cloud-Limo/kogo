// The test main of TestServe: what an application writes in Go to run
// the tests of its queues. It makes the pool and the environment. The
// courier of that environment is nobody, a closed port of this
// machine: a test that serves a queue hands over a stand-in of it,
// and one that forgets sees a call that was not sent, never a real
// one. Its limit for a call is short, since a stand-in that says
// nothing costs a test that long. A queue whose writes no test read
// fails the run only where TestServe sets test.Unread. ROOT stands for the import path of
// the directory the Go is written to.
package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"ROOT/example/parcels"
	"github.com/Cloud-Limo/kogo/internal/testdb"
	khttp "github.com/Cloud-Limo/kogo/prelude/kogo/http"
	"github.com/Cloud-Limo/kogo/prelude/kogo/io"
	"github.com/Cloud-Limo/kogo/prelude/kogo/test"
	ktime "github.com/Cloud-Limo/kogo/prelude/kogo/time"
)

func main() {
	ctx := context.Background()
	pool, drop := testdb.Open(ctx, "../../../testdata/schema.sql")
	test.Template = testdb.Template()
	test.Unread = false // TestServe sets it for one run
	courier, err := khttp.New(khttp.Service{Address: "http://127.0.0.1:1", Encoding: khttp.JSON, MaxAnswer: 1 << 10,
		Timeout: 300 * time.Millisecond, Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		panic(err)
	}
	nine := ktime.Instant{Seconds: 1795424400} // 2026-11-23T09:00:00Z
	failed := test.Run(ctx, pool, os.Stdout, parcels.DepotEnv{Courier: courier, Clock: ktime.FixedClock(nine), Console: io.NewConsole(os.Stdin, os.Stdout)})
	drop()
	if failed > 0 {
		os.Exit(1)
	}
}
