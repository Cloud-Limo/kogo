package kogo

import (
	"fmt"
	"os"
	"testing"

	"github.com/Cloud-Limo/kogo/rt"
)

// TestReviewHeldOpen is DEV-1427's check, research: what a committing
// test does when it holds one transaction open while another commits
// (doc/research/dev-1427-call-review.md, test 15). Each writes a row
// if it reads none, at SERIALIZABLE, on a connection of its own: one
// set of rows is left, and db.tx ran the one Postgres failed again.
func TestReviewHeldOpen(t *testing.T) {
	ctx, pool := testPool(t)
	db := NewDb(ctx, pool)
	yes := true
	name := fmt.Sprintf("review-%d", os.Getpid())
	defer pool.Exec(ctx, "delete from badge_try where name = $1", name)
	once := func(tx Tx) rt.Unit {
		Tx_Execute(tx, "insert into badge_try (address, name) select 'here', $1 where not exists (select 1 from badge_try where name = $1)", name)
		return rt.Unit{}
	}
	first, other := 0, 0
	Db_Tx_Boolean_TxToA(db, &yes, func(tx Tx) rt.Unit {
		first++
		once(tx)
		// The other request, committed while this one is open.
		return Db_Tx_Boolean_TxToA(db, &yes, func(tx Tx) rt.Unit { other++; return once(tx) })
	})
	var rows int
	must(0, pool.QueryRow(ctx, "select count(*) from badge_try where name = $1", name).Scan(&rows))
	if rows != 1 || first != 2 {
		t.Errorf("%d rows after the first ran %d times and the other %d, want 1 row and the first run twice", rows, first, other)
	}
	t.Logf("the first ran %d times, the other %d", first, other)
}
