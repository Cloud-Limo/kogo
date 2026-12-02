package table

import (
	"testing"

	"github.com/Cloud-Limo/kogo/check"
	"github.com/Cloud-Limo/kogo/syntax"
)

// Each queue by name, the words in one column from queue to queue,
// an empty line left out, an effect's attempts unlimited, a job's
// transactions serializable, and a call to ask marked where a
// transaction is open; nothing for a program with no queue.
func TestPrint(t *testing.T) {
	if got := Print(&check.Info{}); len(got) != 0 {
		t.Errorf("a program with no queue printed %q", got)
	}
	info := &check.Info{Queues: map[*syntax.Queue]*check.Queue{
		{Name: "sendMail", Effect: true, Table: &syntax.Ident{Name: "mail_job"}}: {Reads: []string{"mail_job"},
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
