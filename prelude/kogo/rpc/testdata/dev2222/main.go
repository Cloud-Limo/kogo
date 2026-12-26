// DEV-2222: a main that serves examples/27_origin.kg and 28_session.kg
// on localhost, as an application's Go outside <out> would, to send
// its check what a browser and what no browser would. Its /forge is
// item 5: the application's Go running a checked list's row with a
// Request of its own making.
//
// To run it, from the root of Kogo's clone, with DATABASE_URL naming
// the test database:
//
//	mkdir /tmp/src27 && cp examples/27_origin.kg examples/28_session.kg /tmp/src27/
//	kogo emit /tmp/src27 x27/out
//	mkdir x27/cmd && cp prelude/kogo/rpc/testdata/dev2222/main.go x27/cmd/
//	go build -o /tmp/serve27 ./x27/cmd && /tmp/serve27 testdata/schema.sql &
//	bash prelude/kogo/rpc/testdata/dev2222/send27.sh; curl http://127.0.0.1:18727/forge
//
// SIGTERM stops it and drops its schema. send27.out is what came back
// on 27 Dec 2026.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/Cloud-Limo/kogo/internal/testdb"
	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/prelude/kogo/rpc"
	ktime "github.com/Cloud-Limo/kogo/prelude/kogo/time"
	"github.com/Cloud-Limo/kogo/rt"
	app "github.com/Cloud-Limo/kogo/x27/out"
)

const seed = `insert into session (id, csrf_token, expires_at) values
    ('00000000-0000-0000-0000-00000000000a', 'live token', '2027-06-01 00:00:00+00'),
    ('00000000-0000-0000-0000-00000000000b', 'old token', '2026-01-01 00:00:00+00')`

func main() {
	ctx := context.Background()
	pool, drop := testdb.Open(ctx, os.Args[1])
	defer drop()
	if _, err := pool.Exec(ctx, seed); err != nil {
		panic(err)
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	env := app.CounterEnv_().Settings(app.Settings_().ExtraAllowedOrigins(kogo.List[string]{"https://extra.example"})).Clock(ktime.SystemClock())
	mux := http.NewServeMux()
	mux.Handle("/rpc/", http.StripPrefix("/rpc", rpc.NewHandler(app.Counter, pool, env, log)))
	// Item 5. No browser sent this cookie, token or address.
	mux.HandleFunc("/forge", func(w http.ResponseWriter, r *http.Request) {
		forged := rpc.Remade(rpc.NewRequest("203.0.113.9:1"), "", "X-CSRF-Token", "live token", "SID", "00000000-0000-0000-0000-00000000000a")
		forged = rpc.Remade(forged, "", "Origin", "https://evil.example", "", "")
		forged = rpc.Remade(forged, "", "Host", "evil.example", "", "")
		forged = rpc.Remade(forged, "", "X-Forwarded-Proto", "https", "", "")
		called := rpc.CallRow(kogo.NewDb(r.Context(), pool), env, forged, rpc.TableRow[rt.Unit, string](app.Counter, "counter", "whoAmI"), rt.Unit{})
		fmt.Fprintf(w, "status %d, answer %q\n", called.Status, called.Value)
	})
	srv := &http.Server{Addr: "127.0.0.1:18727", Handler: mux}
	go func() { // stops on SIGTERM, so that the schema is dropped
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, syscall.SIGTERM, os.Interrupt)
		<-stop
		srv.Close()
	}()
	fmt.Fprintln(os.Stderr, srv.ListenAndServe())
}
