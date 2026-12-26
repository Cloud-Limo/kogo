package sqlpass

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// A required is a NOT NULL column that Postgres holds a write to.
type required struct {
	Num      int
	Name     string // table.column, the table as Postgres writes it on the search path
	Default  bool   // Postgres fills it where an insert leaves it out
	Identity bool   // and in place of what is written, under overriding user value
}

type writeKey struct{ table, cmd int }

// nulls finds what the statement writes to NOT NULL columns: a
// parameter gets the column's name, as Param.NotNull, for the caller
// to judge by the parameter's own type, and a null written out, or a
// column with no default that an insert leaves out, is a fault in
// st.Nulls. It reads each insert, update and merge of the tree, one in
// a with too, which Postgres takes only at the top.
func (c *Checker) nulls(ctx context.Context, st *Statement, query *node, edits []edit) error {
	queries := []*node{query}
	for _, cte := range query.field("cteList").items() {
		queries = append(queries, cte.field("ctequery"))
	}
	for _, q := range queries {
		rtable, no := q.field("rtable").items(), q.num("resultRelation")
		if no < 1 || no > len(rtable) {
			continue
		}
		table := rtable[no-1].num("relid")
		writes := append([]*node{q}, q.field("mergeActionList").items()...)
		for _, w := range writes {
			if err := c.write(ctx, st, q, w.field("targetList"), table, w.num("commandType"), w.num("override") == 1, edits); err != nil {
				return err
			}
		}
		if set := q.field("onConflict").field("onConflictSet"); set != nil {
			if err := c.write(ctx, st, q, set, table, cmdUpdate, false, edits); err != nil {
				return err
			}
		}
	}
	return nil
}

// write is nulls for one list of columns written, in query q. override
// is whether an insert says overriding user value, by which Postgres
// ignores what is written to an identity column.
func (c *Checker) write(ctx context.Context, st *Statement, q, targets *node, table, cmd int, override bool, edits []edit) error {
	if cmd != cmdInsert && cmd != cmdUpdate {
		return nil
	}
	columns, err := c.required(ctx, table, cmd)
	if err != nil {
		return err
	}
	var left []string
	for _, col := range columns {
		if override && col.Identity {
			continue
		}
		i := slices.IndexFunc(targets.items(), func(t *node) bool { return t.num("resno") == col.Num })
		if i < 0 {
			if cmd == cmdInsert && !col.Default {
				left = append(left, col.Name)
			}
			continue
		}
		for _, v := range c.values(q, targets.items()[i].field("expr")) {
			switch n := v.num("paramid"); {
			case v == nil:
			case v.tag == "PARAM" && v.num("paramkind") == 0 && n >= 1 && n <= len(st.Params):
				st.Params[n-1].NotNull = col.Name
			case v.tag == "CONST" && v.field("constisnull").text() == "true":
				fix := "write a value"
				if cmd == cmdUpdate || col.Default {
					fix += ", or leave the column out"
				}
				st.Nulls = append(st.Nulls, &Error{origin(edits, max(v.num("location"), 0)), "sql-null-written",
					fmt.Sprintf("null is written to %s, which is NOT NULL: %s", col.Name, fix)})
			case v.tag == "SETTODEFAULT" && !col.Default && cmd == cmdUpdate:
				st.Nulls = append(st.Nulls, &Error{origin(edits, max(v.num("location"), 0)), "sql-null-written",
					fmt.Sprintf("default is written to %s, which is NOT NULL and has no default: write a value, or leave the column out", col.Name)})
			case v.tag == "SETTODEFAULT" && !col.Default && !slices.Contains(left, col.Name):
				left = append(left, col.Name)
			}
		}
	}
	if left != nil {
		st.Nulls = append(st.Nulls, &Error{0, "sql-column-left-out", fmt.Sprintf(
			"this insert gives no value for %s, NOT NULL with no default, so Postgres refuses every row: name each such column and give it a value",
			strings.Join(left, ", "))})
	}
	return nil
}

// values gives what expr, a value written by query q, comes from: the
// expression source finds under casts and subqueries, and under a
// domain's check or an array's cast, which give null for null, or for
// a column of a values list each row's.
func (c *Checker) values(q, expr *node) (out []*node) {
	q, expr, rte, _, _, _ := c.source(q, expr)
	if expr != nil && (expr.tag == "COERCETODOMAIN" || expr.tag == "ARRAYCOERCEEXPR") {
		return c.values(q, expr.field("arg"))
	}
	if rtable, no := q.field("rtable").items(), expr.num("varno"); rte == nil && expr != nil && expr.tag == "VAR" &&
		expr.num("varlevelsup") == 0 && no >= 1 && no <= len(rtable) && rtable[no-1].num("rtekind") == rteValues {
		for _, row := range rtable[no-1].field("values_lists").items() {
			if att := expr.num("varattno"); att >= 1 && att <= len(row.items()) {
				out = append(out, c.values(q, row.items()[att-1])...)
			}
		}
		return out
	}
	return []*node{expr}
}

// required gives a table's columns that Postgres refuses a null in
// when cmd, an insert or an update, writes them, in the table's order.
// Unlike what a read may count on (validNotNull), one NOT VALID is
// held to. None is given where something else may decide: a before
// trigger for each row, which may fill the column, or a rule done
// instead, or a foreign table, which Postgres does not hold to it, on
// the table or a child or partition of it, where an update of a
// partitioned table may move a row and so insert it; nor for an update
// a column whose NOT NULL a child need not keep. A view's columns are
// never NOT NULL. A default may be the column's, a domain's or an
// identity's.
func (c *Checker) required(ctx context.Context, table, cmd int) ([]required, error) {
	key := writeKey{table, cmd}
	if cols, ok := c.writes[key]; ok {
		return cols, nil
	}
	// tgtype's bits: 1 for each row, 2 before, 4 insert, 16 update.
	rows, _ := c.conn.Query(ctx, `with recursive tree(oid) as (select $1::oid
			union select i.inhrelid from pg_inherits i join tree on i.inhparent = tree.oid)
		select a.attnum::int, a.attrelid::regclass || '.' || quote_ident(a.attname),
			a.atthasdef or a.attidentity <> '' or t.typdefault is not null, a.attidentity <> ''
		from pg_attribute a join pg_type t on t.oid = a.atttypid
		where a.attrelid = $1 and a.attnum > 0 and not a.attisdropped and a.attnotnull
			and not exists (select from tree join pg_trigger g on g.tgrelid = tree.oid
				where g.tgtype & 3 = 3 and g.tgtype & case when $2::int = 3 then 4
					when (select relkind from pg_class where oid = $1) = 'p' then 4 | 16 else 16 end <> 0)
			and not exists (select from tree join pg_class r using (oid) where r.relkind = 'f')
			and not exists (select from pg_rewrite where ev_class = $1 and ev_type = $2::int::text::"char" and is_instead)
			and not ($2 = 2 and exists (select from pg_constraint k
				where k.conrelid = $1 and k.contype = 'n' and k.conkey = array[a.attnum] and k.connoinherit))
		order by a.attnum`, uint32(table), cmd)
	cols, err := pgx.CollectRows(rows, pgx.RowToStructByPos[required])
	if err != nil {
		return nil, err
	}
	c.writes[key] = cols
	return cols, nil
}
