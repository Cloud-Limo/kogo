package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/prelude/kogo/io"
	"github.com/Cloud-Limo/kogo/probes/out/a2kept/probe/a2kept"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		panic(err)
	}
	var out strings.Builder
	defer func() {
		fmt.Print(out.String())
		fmt.Println("recovered:", recover())
	}()
	a2kept.Charge(kogo.NewDb(ctx, pool), io.NewConsole(os.Stdin, &out), "PROBE-1382")
}
