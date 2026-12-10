// The test main of TestCall: an application's, whose environment holds
// the courier, a closed port of this machine, so that a test that
// forgets its stand-in sees a call that was not sent, and a clock that
// says one instant. Its committing tests each run on a copy of the
// template; and an operation that wrote and whose list no test read
// fails the run only where TestCall sets test.Unread, and an operation no
// test called only where it sets test.Unreached. ROOT stands for the import path of the directory the Go is
// written to.
package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	_ "ROOT/example/front"
	"ROOT/example/parcels"
	"github.com/Cloud-Limo/kogo/internal/testdb"
	khttp "github.com/Cloud-Limo/kogo/prelude/kogo/http"
	"github.com/Cloud-Limo/kogo/prelude/kogo/test"
	ktime "github.com/Cloud-Limo/kogo/prelude/kogo/time"
)

func main() {
	ctx := context.Background()
	pool, drop := testdb.Open(ctx, "../../../testdata/schema.sql")
	test.Template = testdb.Template()
	test.Unread = false    // TestCall sets it for one run
	test.Unreached = false // and this for two
	courier, err := khttp.New(khttp.Service{Address: "http://127.0.0.1:1", Encoding: khttp.JSON, MaxAnswer: 1 << 10,
		Timeout: 300 * time.Millisecond, Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		panic(err)
	}
	nine := ktime.Instant{Seconds: 1795424400} // 2026-11-23T09:00:00Z
	failed := test.Run(ctx, pool, os.Stdout, parcels.DepotEnv{Courier: courier, Clock: ktime.FixedClock(nine)})
	drop()
	if failed > 0 {
		os.Exit(1)
	}
}
