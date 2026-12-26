package kogo

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DEV-2220, a sketch that fails today, F-A: a pool in the driver's
// simple protocol binds nothing. The driver writes each value into
// the statement's text, and Postgres types it again as a constant, so
// the statement run is not the one kogo check typed (spec.md 10.1,
// "The value is sent to Postgres separately from the statement").
// The mode comes with the connection string, as here.
func TestStress3CheckPoolRefusesSimpleProtocol(t *testing.T) {
	cfg := must(pgxpool.ParseConfig("postgres://kogo:kogo@127.0.0.1/kogo_test?timezone=UTC&default_query_exec_mode=simple_protocol"))
	if cfg.ConnConfig.DefaultQueryExecMode != pgx.QueryExecModeSimpleProtocol {
		t.Fatal("the connection string did not set the mode")
	}
	pool := must(pgxpool.NewWithConfig(context.Background(), cfg))
	defer pool.Close()
	defer func() {
		if p := fmt.Sprint(recover()); !strings.Contains(p, "simple") {
			t.Errorf("CheckPool says %s of a pool in the simple protocol, want a panic that names it", p)
		}
	}()
	CheckPool(pool)
}
