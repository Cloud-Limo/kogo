package table

import (
	"testing"

	"github.com/Cloud-Limo/kogo/check"
	"github.com/Cloud-Limo/kogo/syntax"
)

// Each queue by name, the words in one column from queue to queue,
// an empty line left out, an effect's attempts unlimited and its
// soonest on a line of its own, a job's transactions serializable,
// and a call to ask marked where a transaction is open; nothing for
// a program with no queue.
func TestPrint(t *testing.T) {
	if got := Print(&check.Info{}); len(got) != 0 {
		t.Errorf("a program with no queue printed %q", got)
	}
	info := &check.Info{Queues: map[*syntax.Queue]*check.Queue{
		{Name: "sendMail", Effect: true, Table: &syntax.Ident{Name: "mail_job"}}: {Soonest: "urgent_since", Reads: []string{"mail_job"},
			Writes: []string{"mail_job"}, Asks: map[string]bool{"geo.find": false}, Acts: []string{"mail.send"}},
		{Name: "remind"}: {Serializable: true, Reads: []string{"booking", "session"}, Locks: []string{"booking"},
			Asks: map[string]bool{"geo.place": true, "geo.distance": true}},
		{Name: "refused"}: nil,
		{Name: "audit"}:   {Reads: []string{"booking"}},
	}}
	want := `audit      job
           runs     plain
           reads    booking
remind     job
           runs     serializable
           reads    booking, session
           locks    booking
           asks     geo.distance (in transaction), geo.place (in transaction)
sendMail   effect   mail_job   attempts unlimited
           soonest  urgent_since
           runs     plain
           reads    mail_job
           writes   mail_job
           asks     geo.find
           acts     mail.send
`
	if got := string(Print(info)); got != want {
		t.Errorf("printed\n%s\nwant\n%s", got, want)
	}
}

// Each list by name, its head saying its check and what that reads,
// or that it is unchecked; its rows in the list's order, each with its
// gate or ungated and action where its fun is one; runs where the
// server opens a transaction, so not for an ungated operation on a
// Db; the gate's lines apart from the work's; and the queues after,
// their column their own.
func TestPrintOperations(t *testing.T) {
	fun := func(pkg, name string, action bool) *check.Func {
		f := &check.Func{Name: name, Action: action}
		f.Pkg = pkg
		return f
	}
	op := func(name string, gate *check.Func, tx, serializable, action bool, gr, r check.Reached) *check.Op {
		return &check.Op{Func: fun("app.desk", name, action), Gate: gate, Tx: tx, Serializable: serializable, GateReached: gr, Reached: r}
	}
	viewer := fun("app.gates", "viewer", false)
	info := &check.Info{
		APIs: map[*syntax.API]*check.API{
			{Name: "hooks"}: {Ops: []*check.Op{op("recordBounce", nil, true, false, false, check.Reached{}, check.Reached{Reads: []string{"mail"}, Writes: []string{"mail"}})}},
			{Name: "booker"}: {Check: fun("app.gates", "fromOurPage", false), CheckReads: []string{"session", "tenant"}, Ops: []*check.Op{
				op("submitBooking", viewer, false, true, false,
					check.Reached{Reads: []string{"session"}, Locks: []string{"session"}, Asks: map[string]bool{"geo.place": true}},
					check.Reached{Reads: []string{"area", "booking"}, Writes: []string{"booking"}, Locks: []string{"booking"}, Asks: map[string]bool{"geo.distance": true, "geo.zone": false}}),
				op("printTicket", viewer, false, false, true, check.Reached{Reads: []string{"session"}}, check.Reached{Acts: []string{"printer.print"}}),
				op("completeLogin", nil, false, false, true, check.Reached{}, check.Reached{Reads: []string{"session"}, Writes: []string{"session"}, Acts: []string{"idp.redeem"}}),
			}},
			{Name: "desk"}: {Check: fun("app.gates", "atDesk", false)},
		},
		Queues: map[*syntax.Queue]*check.Queue{{Name: "remind"}: {Reads: []string{"booking"}}},
	}
	want := `api booker   checked by app.gates.fromOurPage   check reads session, tenant
app.desk.submitBooking   app.gates.viewer
                         runs         serializable
                         gate reads   session
                         gate asks    geo.place (in transaction)
                         reads        area, booking
                         writes       booking
                         locks        booking
                         asks         geo.distance (in transaction), geo.zone
app.desk.printTicket     app.gates.viewer   action
                         runs         plain
                         gate reads   session
                         acts         printer.print
app.desk.completeLogin   ungated   action
                         reads        session
                         writes       session
                         acts         idp.redeem
api desk   checked by app.gates.atDesk
api hooks   unchecked: not served to a browser
app.desk.recordBounce   ungated
                        runs         plain
                        reads        mail
                        writes       mail
remind   job
         runs     plain
         reads    booking
`
	if got := string(Print(info)); got != want {
		t.Errorf("printed\n%s\nwant\n%s", got, want)
	}
}
