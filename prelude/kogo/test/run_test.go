package test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/Cloud-Limo/kogo/prelude/kogo/rpc"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Run refuses a pool not in UTC before any test runs, so tests run on
// a pool the server would take (spec/15-operations.md 15.5, the database handle).
func TestRunChecksPool(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), "postgres://kogo:kogo@127.0.0.1/kogo_test") // it connects when first asked
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	defer func() {
		if p := fmt.Sprint(recover()); !strings.Contains(p, "timezone") {
			t.Errorf("Run takes a pool not in UTC, or refuses it with %s", p)
		}
	}()
	Run(context.Background(), pool, io.Discard)
}

// A served program starts only where every table's row security applies
// to the role it acts as and the one it logged in as, and a test run
// where it does to the first (spec/15-operations.md 15.5). kogo_other owns
// two tables that do not force their policies, and may act as kogo.
func TestRowSecurityApplies(t *testing.T) {
	ctx := context.Background()
	kogo, _ := recordPool(t)
	as := func(options string) *pgxpool.Pool {
		cfg := kogo.Config()
		cfg.ConnConfig.User, cfg.ConnConfig.Password = "kogo_other", "kogo_other"
		cfg.ConnConfig.RuntimeParams["options"] = options
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		return pool
	}
	owner, stepped := as(""), as("-c role=kogo")
	says := func(who string, pool *pgxpool.Pool, served, run string) {
		for want, start := range map[*string]func(){
			&served: func() { rpc.NewCalls(rpc.Unserved[struct{}]{}, pool, struct{}{}, slog.New(slog.DiscardHandler)) },
			&run:    func() { Run(ctx, pool, io.Discard) },
		} {
			func() {
				defer func() {
					if p := fmt.Sprint(recover()); !strings.HasPrefix(p, *want) {
						t.Errorf("%s: %s, want %s", who, p, *want)
					}
				}()
				start()
			}()
		}
	}
	says("no table unbound", owner, "<nil>", "<nil>")
	defer kogo.Exec(ctx, "drop schema if exists unforced cascade")
	if _, err := kogo.Exec(ctx, "drop schema if exists unforced cascade; create schema unforced; grant all on schema unforced to kogo_other"); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, "create table unforced.t (); alter table unforced.t enable row level security; create table unforced.p (n int) partition by list (n); alter table unforced.p enable row level security"); err != nil {
		t.Fatal(err)
	}
	refused := " kogo_other, and the row security of 2 of the database's tables"
	says("the owner", owner, "the pool's sessions act as"+refused, "the pool's sessions act as"+refused)
	says("the owner stepped down", stepped, "the pool's sessions log in as"+refused, "<nil>")
	says("another role", kogo, "<nil>", "<nil>")
}

// A run that asks for Unreached and was handed no rows, as one not
// started by kogo test, fails once and says so; handed rows, it fails
// for each no call reached (spec/16-tests.md 16.5).
func TestUnreachedWithoutRows(t *testing.T) {
	pool, template := recordPool(t)
	defer func() { Template = ""; Unreached = false }()
	Template = template
	Unreached = true
	os.Unsetenv("KOGO_TEST_ROWS")
	var out bytes.Buffer
	if n := Run(context.Background(), pool, &out, struct{}{}); n != 1 || !strings.Contains(out.String(), `"code":"uncalled"`) || !strings.Contains(out.String(), "kogo test") {
		t.Errorf("%d failed, want 1 uncalled that names kogo test:\n%s", n, &out)
	}
	t.Setenv("KOGO_TEST_ROWS", "desk.kg\t3\t5\tshop.desk.me")
	out.Reset()
	if n := Run(context.Background(), pool, &out, struct{}{}); n != 1 || !strings.Contains(out.String(), `"file":"desk.kg","line":3,"column":5,"code":"uncalled"`) {
		t.Errorf("%d failed, want 1 uncalled at desk.kg:3:5:\n%s", n, &out)
	}
}

// A passing run's last line counts its tests, a lone one in the
// singular (spec/16-tests.md 16.2).
func TestRanLine(t *testing.T) {
	for ran, want := range []string{"0 tests ran: none was found", "1 test ran, and passed", "2 tests ran, and all passed"} {
		if got := ranLine(ran); got != want {
			t.Errorf("ranLine(%d) = %q, want %q", ran, got, want)
		}
	}
}
