// The test main of TestStandIn: an application's, whose environment
// holds a handle to a courier on this machine, and one to a courier
// past it, which the runner refuses; and examples/30_mail.kg's, whose
// SMTP server is a closed port of this machine, over TLS with a login,
// which a test's stand-in keeps but for the TLS. ROOT stands for the import path
// of the directory the Go is written to.
package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"ROOT/example/courier"
	"ROOT/example/letters"
	"github.com/Cloud-Limo/kogo/internal/testdb"
	khttp "github.com/Cloud-Limo/kogo/prelude/kogo/http"
	kmail "github.com/Cloud-Limo/kogo/prelude/kogo/mail"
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
	user, password := "shop", "secret"
	smtp, err := kmail.NewSmtp(kmail.Server{Host: "127.0.0.1", Port: 1, Security: kmail.SMTPTLS,
		Username: &user, Password: &password, Timeout: 300 * time.Millisecond})
	if err != nil {
		panic(err)
	}
	ctx := context.Background()
	pool, drop := testdb.Open(ctx, "../../../testdata/schema.sql")
	test.Template = testdb.Template() // for examples/35_mail_test.kg's committing tests
	failed := test.Run(ctx, pool, os.Stdout,
		courier.CourierEnv{Courier: handle("http://127.0.0.1:1"), Clock: ktime.SystemClock()},
		courier.FarEnv{Courier: &courier.Far{Http: handle("https://courier.example")}},
		letters.LettersEnv{Smtp: smtp})
	drop()
	if failed > 0 {
		os.Exit(1)
	}
}
