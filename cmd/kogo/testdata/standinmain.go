// The test main of TestStandIn: an application's, whose environment
// holds a handle to a courier on this machine, and one to a courier
// past it, which the runner refuses. ROOT stands for the import path
// of the directory the Go is written to.
package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"ROOT/example/courier"
	"github.com/Cloud-Limo/kogo/internal/testdb"
	khttp "github.com/Cloud-Limo/kogo/prelude/kogo/http"
	"github.com/Cloud-Limo/kogo/prelude/kogo/test"
	ktime "github.com/Cloud-Limo/kogo/prelude/kogo/time"
)

func handle(address string) khttp.Http {
	h, err := khttp.New(khttp.Service{Address: address, Encoding: khttp.JSON, MaxAnswer: 1 << 10, Timeout: 300 * time.Millisecond,
		Headers: map[string]string{"Authorization": "Bearer of main"}, Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		panic(err)
	}
	return h
}

func main() {
	ctx := context.Background()
	pool, drop := testdb.Open(ctx, "../../../testdata/schema.sql")
	failed := test.Run(ctx, pool, os.Stdout,
		courier.CourierEnv{Courier: handle("http://127.0.0.1:1"), Clock: ktime.SystemClock()},
		courier.FarEnv{Courier: &courier.Far{Http: handle("https://courier.example")}})
	drop()
	if failed > 0 {
		os.Exit(1)
	}
}
