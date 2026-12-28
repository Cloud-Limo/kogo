// Package table prints the table a reviewer reads (doc/gates.md, "The
// table is printed"; spec/15-operations.md 15.8): each api list with
// its check, and each operation with its gate, how it runs and what
// its gate and its work read, write, lock, ask and act on; then each
// queue, with its kind, table, attempts and soonest, the funs it names
// and its work list's alert, how it runs, and what those reach
// (doc/work.md, "The list of work"); then each commands list, each
// command with what it reads, writes, locks, asks and acts on
// (doc/gates.md, "Commands"). Every fun is printed with its whole
// package (check.Func.Full). It reads what the checker records, and
// asks nothing of its own.
package table

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/Cloud-Limo/kogo/check"
	"github.com/Cloud-Limo/kogo/syntax"
)

// Print gives the table of a program that passed the checker: its
// api lists by name, each its head and then its rows in the list's
// order, then its queues by name, and then its commands lists by
// name, each its head and its commands in the list's order; each a
// line, and one under it for each thing it does. A program with none
// gives nothing.
func Print(info *check.Info) []byte {
	var b strings.Builder
	by := writers{}
	var lists []*syntax.API
	for d := range info.APIs {
		lists = append(lists, d)
	}
	slices.SortFunc(lists, func(a, b *syntax.API) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(info.APIs[a].Pkg, info.APIs[b].Pkg))
	})
	for _, d := range lists {
		l := info.APIs[d]
		switch {
		case l.Check == nil:
			fmt.Fprintf(&b, "api %s   unchecked: not served to a browser\n", d.Name)
		case len(l.CheckReads) > 0:
			fmt.Fprintf(&b, "api %s   checked by %s   check reads %s\n", d.Name, l.Check.Full(), strings.Join(l.CheckReads, ", "))
		default:
			fmt.Fprintf(&b, "api %s   checked by %s\n", d.Name, l.Check.Full())
		}
		// A list's rows make a column of their own, as the queues do,
		// so that a long name elsewhere moves no line of theirs.
		w := tabwriter.NewWriter(&b, 0, 0, 3, ' ', 0)
		for _, op := range l.Ops {
			gate := "ungated"
			if op.Gate != nil {
				gate = op.Gate.Full()
			}
			if op.Func.Action {
				gate += "   action"
			}
			fmt.Fprintf(w, "%s\t%s\n", op.Func.Full(), gate)
			var runs []string
			if op.Gate != nil || op.Tx {
				runs = []string{kind(op.Serializable)}
			}
			g, r := op.GateReached, op.Reached
			by.note(op.Func.Full()+" ("+strings.TrimSuffix(gate, "   action")+")", r.Inserts, r.Updates, r.Deletes)
			lines(w, 13, line{"runs", runs}, line{"gate reads", g.Reads}, line{"gate asks", asks(g.Asks)},
				line{"reads", r.Reads}, line{"inserts", r.Inserts}, line{"updates", r.Updates}, line{"deletes", r.Deletes}, line{"locks", r.Locks}, line{"per row", r.PerRow},
				line{"asks", asks(r.Asks)}, line{"acts", r.Acts})
		}
		w.Flush()
	}
	var queues []*syntax.Queue
	for d, q := range info.Queues {
		if q != nil {
			queues = append(queues, d)
		}
	}
	slices.SortFunc(queues, func(a, b *syntax.Queue) int { return strings.Compare(a.Name, b.Name) })
	alerts := map[*syntax.Queue]*check.Func{}
	for _, l := range info.Works {
		for _, d := range l.Queues {
			alerts[d] = l.Alert
		}
	}
	// Only the names make a column: the words below are padded to
	// nine, which a job's first line, holding no tab after its kind,
	// would otherwise narrow block by block.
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
		var soonest []string
		if q.Soonest != "" {
			soonest = []string{q.Soonest}
		}
		lines(w, 9, line{"soonest", soonest})
		for _, p := range d.Parts {
			if f := q.Funcs[p.Word]; f != nil {
				lines(w, 9, line{p.Word, []string{f.Full()}})
			}
		}
		if f := alerts[d]; f != nil {
			lines(w, 9, line{"alert", []string{f.Full()}})
		}
		by.note("queue "+d.Name, q.Inserts, q.Updates, q.Deletes)
		lines(w, 9, line{"runs", []string{kind(q.Serializable)}}, line{"reads", q.Reads}, line{"inserts", q.Inserts}, line{"updates", q.Updates}, line{"deletes", q.Deletes},
			line{"locks", q.Locks}, line{"asks", asks(q.Asks)}, line{"acts", q.Acts})
	}
	w.Flush()
	var cmds []*syntax.Commands
	for d := range info.Commands {
		cmds = append(cmds, d)
	}
	slices.SortFunc(cmds, func(a, b *syntax.Commands) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(info.Commands[a].Pkg, info.Commands[b].Pkg))
	})
	// A command has no gate: whoever runs the binary on the server is
	// trusted (spec/17-commands.md). It takes a Db, so no line says
	// how it runs.
	for _, d := range cmds {
		fmt.Fprintf(&b, "commands %s   ungated: run on the server\n", d.Name)
		w := tabwriter.NewWriter(&b, 0, 0, 3, ' ', 0)
		for _, cmd := range info.Commands[d].Commands {
			role := "command"
			if cmd.Func.Action {
				role += "   action"
			}
			fmt.Fprintf(w, "%s\t%s\n", cmd.Func.Full(), role)
			r := cmd.Reached
			by.note(cmd.Func.Full()+" (command)", r.Inserts, r.Updates, r.Deletes)
			lines(w, 13, line{"reads", r.Reads}, line{"inserts", r.Inserts}, line{"updates", r.Updates}, line{"deletes", r.Deletes}, line{"locks", r.Locks}, line{"asks", asks(r.Asks)}, line{"acts", r.Acts})
		}
		w.Flush()
	}
	by.print(&b, info.Guards)
	return []byte(b.String())
}

// writers holds who writes each table, by table and then by verb: the
// operations, each with its gate, the queues and the commands above,
// in the order printed.
type writers map[string]map[string][]string

var verbs = []string{"insert", "update", "delete"}

func (by writers) note(who string, lists ...[]string) {
	for i, tables := range lists {
		for _, t := range tables {
			if by[t] == nil {
				by[t] = map[string][]string{}
			}
			if !slices.Contains(by[t][verbs[i]], who) { // a fun may stand in two lists
				by[t][verbs[i]] = append(by[t][verbs[i]], who)
			}
		}
	}
}

// print writes the tables written, by name: under each verb, the
// policies that guard it, any one of which admits a row, and then a
// line for each thing above that writes the table so, so that a new
// writer is one line of a diff and a new policy one, with its table's
// writers around it. A table whose row security is off says so.
func (by writers) print(b *strings.Builder, guards map[string]map[string][]string) {
	for _, t := range slices.Sorted(maps.Keys(by)) {
		fmt.Fprintf(b, "table %s\n", t)
		w := tabwriter.NewWriter(b, 0, 0, 3, ' ', 0)
		for _, verb := range verbs {
			who := by[t][verb]
			if len(who) == 0 {
				continue
			}
			under := "no row security"
			if g := guards[t][verb]; g != nil {
				under = "under " + cmp.Or(strings.Join(g, "; "), "no policy: the owner alone")
			}
			fmt.Fprintf(w, "\t%ss\t%s\n", verb, under)
			for _, name := range who {
				fmt.Fprintf(w, "\t\tby %s\n", name)
			}
		}
		w.Flush()
	}
}

// A line is a word and the names after it.
type line struct {
	word  string
	names []string
}

// lines writes each line under a first line, its word padded to pad,
// and leaves out a line with no names.
func lines(w io.Writer, pad int, ls ...line) {
	for _, l := range ls {
		if len(l.names) > 0 {
			fmt.Fprintf(w, "\t%-*s%s\n", pad, l.word, strings.Join(l.names, ", "))
		}
	}
}

// kind names how a transaction is opened.
func kind(serializable bool) string {
	if serializable {
		return "serializable"
	}
	return "plain"
}

// asks gives each fun that calls ask by name, marked where a
// transaction is open.
func asks(funs map[string]bool) []string {
	var names []string
	for name, inTx := range funs {
		if inTx {
			name += " (in transaction)"
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
