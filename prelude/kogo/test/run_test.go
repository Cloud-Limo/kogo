package test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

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
