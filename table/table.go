// Package table prints the table a reviewer reads (doc/gates.md, "The
// table is printed"): for now each queue, with its kind, table and
// attempts, how it runs, and what its funs read, write, lock, ask and
// act on (doc/work.md, "The list of work"). It reads what the checker
// records, and asks nothing of its own.
package table

import (
	"fmt"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/Cloud-Limo/kogo/check"
	"github.com/Cloud-Limo/kogo/syntax"
)

// Print gives the table of a program that passed the checker: its
// queues by name, each a line and one under it for each thing it
// does. A program with none gives nothing.
func Print(info *check.Info) []byte {
	var queues []*syntax.Queue
	for d, q := range info.Queues {
		if q != nil {
			queues = append(queues, d)
		}
	}
	slices.SortFunc(queues, func(a, b *syntax.Queue) int { return strings.Compare(a.Name, b.Name) })
	// Only the names make a column: the words below are padded to
	// nine, which a job's first line, holding no tab after its kind,
	// would otherwise narrow block by block.
	var b strings.Builder
	w := tabwriter.NewWriter(&b, 0, 0, 3, ' ', 0)
	for _, d := range queues {
		q := info.Queues[d]
		if d.Effect {
			attempts := "unlimited"
			if q.Attempts > 0 {
				attempts = fmt.Sprint(q.Attempts)
			}
			fmt.Fprintf(w, "%s\t%-9s%s   attempts %s\n", d.Name, "effect", d.Table.Name, attempts)
		} else {
			fmt.Fprintf(w, "%s\tjob\n", d.Name)
		}
		runs := "plain"
		if q.Serializable {
			runs = "serializable"
		}
		var asks []string
		for name, inTx := range q.Asks {
			if inTx {
				name += " (in transaction)"
			}
			asks = append(asks, name)
		}
		slices.Sort(asks)
		for _, line := range []struct {
			word  string
			names []string
		}{{"runs", []string{runs}}, {"reads", q.Reads}, {"writes", q.Writes}, {"locks", q.Locks}, {"asks", asks}, {"acts", q.Acts}} {
			if len(line.names) > 0 {
				fmt.Fprintf(w, "\t%-9s%s\n", line.word, strings.Join(line.names, ", "))
			}
		}
	}
	w.Flush()
	return []byte(b.String())
}
