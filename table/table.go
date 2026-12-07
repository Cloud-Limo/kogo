// Package table prints the table a reviewer reads (doc/gates.md, "The
// table is printed"; spec/15-operations.md 15.8): each api list with
// its check, and each operation with its gate, how it runs and what
// its gate and its work read, write, lock, ask and act on; then each
// queue, with its kind, table, attempts and soonest, how it runs, and
// what its funs reach (doc/work.md, "The list of work"); then each
// commands list, each command with what it reads, writes, locks, asks
// and acts on (doc/gates.md, "Commands"). It reads what the checker
// records, and asks nothing of its own.
package table

import (
	"cmp"
	"fmt"
	"io"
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
			fmt.Fprintf(&b, "api %s   checked by %s   check reads %s\n", d.Name, l.Check.Name, strings.Join(l.CheckReads, ", "))
		default:
			fmt.Fprintf(&b, "api %s   checked by %s\n", d.Name, l.Check.Name)
		}
		// A list's rows make a column of their own, as the queues do,
		// so that a long name elsewhere moves no line of theirs.
		w := tabwriter.NewWriter(&b, 0, 0, 3, ' ', 0)
		for _, op := range l.Ops {
			gate := "ungated"
			if op.Gate != nil {
				gate = op.Gate.Name
			}
			if op.Func.Action {
				gate += "   action"
			}
			fmt.Fprintf(w, "%s\t%s\n", op.Func.Name, gate)
			var runs []string
			if op.Gate != nil || op.Tx {
				runs = []string{kind(op.Serializable)}
			}
			g, r := op.GateReached, op.Reached
			lines(w, 13, line{"runs", runs}, line{"gate reads", g.Reads}, line{"gate asks", asks(g.Asks)},
				line{"reads", r.Reads}, line{"writes", r.Writes}, line{"locks", r.Locks}, line{"asks", asks(r.Asks)}, line{"acts", r.Acts})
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
		lines(w, 9, line{"soonest", soonest}, line{"runs", []string{kind(q.Serializable)}}, line{"reads", q.Reads}, line{"writes", q.Writes},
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
			fmt.Fprintf(w, "%s\t%s\n", cmd.Func.Name, role)
			r := cmd.Reached
			lines(w, 13, line{"reads", r.Reads}, line{"writes", r.Writes}, line{"locks", r.Locks}, line{"asks", asks(r.Asks)}, line{"acts", r.Acts})
		}
		w.Flush()
	}
	return []byte(b.String())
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

// Order gives, for each fun that calls an action, its transactions
// and its actions in the order written, a line each, the funs by
// package and name (DEV-1389's sketch). It prints no line number, so
// that an edit elsewhere in a file is no difference here.
func Order(info *check.Info) []byte {
	lines := map[*check.Func][]string{}
	var funs []*check.Func
	for _, o := range info.Outside {
		if !o.In.Action {
			continue
		}
		if lines[o.In] == nil {
			funs = append(funs, o.In)
		}
		line := "    tx"
		if o.Kind == "acts" && o.Func.Receiver != nil { // as it is written: Http.perform
			line = fmt.Sprintf("    acts  %s.%s", o.Func.Receiver, o.Func.Name)
		} else if o.Kind == "acts" {
			line = "    acts  " + strings.TrimPrefix(o.Func.Pkg+"."+o.Func.Name, o.In.Pkg+".")
		}
		lines[o.In] = append(lines[o.In], line)
	}
	slices.SortFunc(funs, func(a, b *check.Func) int {
		return cmp.Or(strings.Compare(a.Pkg, b.Pkg), strings.Compare(a.Name, b.Name))
	})
	var b strings.Builder
	for _, f := range funs {
		fmt.Fprintf(&b, "%s.%s\n%s\n", f.Pkg, f.Name, strings.Join(lines[f], "\n"))
	}
	return []byte(b.String())
}
