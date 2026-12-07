package test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
)

// The sketch's (DEV-1622, form 3): what a tag on a call's transaction
// costs, beside a transaction with none and beside the two reads of
// the log a call is otherwise marked by. Each transaction writes one
// row of a table with the record's trigger, as a call that writes does.
func BenchmarkCallMark(b *testing.B) {
	ctx := context.Background()
	url := os.Getenv("KOGO_TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://kogo:kogo@127.0.0.1/kogo_test"
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		b.Fatal(err)
	}
	cfg.MaxConns = 1 // the temporary log is the one connection's
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		b.Fatal(err)
	}
	defer pool.Close()
	pool.Exec(ctx, `create temp table if not exists bench_log (n bigint generated always as identity primary key,
		call int default nullif(current_setting('kogo_test.call', true), '')::int)`)
	write := func(db kogo.Db) {
		kogo.Db_Tx_Boolean_TxToA(db, nil, func(tx kogo.Tx) int32 { return kogo.Tx_Execute(tx, "insert into bench_log default values") })
	}
	at := func() {
		var n int64
		pool.QueryRow(ctx, "select coalesce(max(n), 0) from bench_log").Scan(&n)
	}
	b.Run("plain", func(b *testing.B) {
		db := kogo.NewDb(ctx, pool)
		for b.Loop() {
			write(db)
		}
	})
	b.Run("tagged", func(b *testing.B) {
		db := kogo.NewDb(kogo.Tagged(ctx, "17"), pool)
		for b.Loop() {
			write(db)
		}
	})
	b.Run("two marks", func(b *testing.B) {
		db := kogo.NewDb(ctx, pool)
		for b.Loop() {
			at()
			write(db)
			at()
		}
	})
}
