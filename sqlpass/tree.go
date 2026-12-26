package sqlpass

import (
	"context"
	"strconv"
	"strings"
)

// A node is one value of the text Postgres prints for a parse tree:
// {TAG :field value ...}, a (list ...), or a bare atom. Every accessor
// accepts nil, so a tree that is not as expected reads as "nullable".
type node struct {
	tag    string
	fields map[string]*node
	list   []*node
	atom   string
}

type reader struct {
	toks []string
	i    int
}

func parseTree(s string) *node {
	r := &reader{}
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c == ' ' || c == '\n' || c == '\t':
			i++
		case strings.IndexByte("(){}", c) >= 0:
			r.toks = append(r.toks, s[i:i+1])
			i++
		default:
			j := i
			for j < len(s) && strings.IndexByte(" \n\t(){}", s[j]) < 0 {
				if s[j] == '\\' {
					j++
				}
				j++
			}
			j = min(j, len(s))
			r.toks = append(r.toks, s[i:j])
			i = j
		}
	}
	return r.value()
}

func (r *reader) peek() string {
	if r.i < len(r.toks) {
		return r.toks[r.i]
	}
	return ""
}

func (r *reader) value() *node {
	t := r.peek()
	r.i++
	switch t {
	case "{":
		n := &node{tag: r.peek(), fields: map[string]*node{}}
		r.i++
		for p := r.peek(); p != "}" && p != ""; p = r.peek() {
			r.i++ // p is ":name"; its value is what follows, up to the next name
			var first *node
			for q := r.peek(); q != "}" && q != "" && q[0] != ':'; q = r.peek() {
				if v := r.value(); first == nil {
					first = v
				}
			}
			n.fields[p[1:]] = first
		}
		r.i++
		return n
	case "(":
		n := &node{}
		for p := r.peek(); p != ")" && p != ""; p = r.peek() {
			n.list = append(n.list, r.value())
		}
		r.i++
		return n
	}
	return &node{atom: t}
}

// params records the number of each parameter the tree refers to by
// where it lies, a byte offset in the statement's text: its own, or a
// cast's that Postgres moved it to. Kind 0 is a parameter of the
// statement; Postgres numbers its own, as for a row compared with a
// subquery, from 1 as well.
func (n *node) params(at map[int]int) {
	if n == nil {
		return
	}
	if n.tag == "PARAM" && n.num("paramkind") == 0 {
		at[n.num("location")] = n.num("paramid")
	}
	for _, f := range n.fields {
		f.params(at)
	}
	for _, v := range n.list {
		v.params(at)
	}
}

// Postgres's bits for what a statement needs of a table
// (requiredPerms), and one of this package's for a row lock.
var needs = []struct {
	bit  int
	name string
}{{1, "insert"}, {4, "update"}, {8, "delete"}, {1 << 30, "lock"}}

// perms records what the tree says the statement needs of each table
// or view it lists, by oid, in a subquery or a with too: the bits of
// each RTEPERMISSIONINFO. Postgres asks update's of a table whose rows
// the statement locks and names no column updated, which is told
// apart here as a lock.
func (n *node) perms(seen map[int]int) {
	if n == nil {
		return
	}
	if n.tag == "RTEPERMISSIONINFO" {
		p := n.num("requiredPerms")
		if p&4 != 0 && len(n.field("updatedCols").items()) <= 1 { // (b) is no column
			p = p&^4 | 1<<30
		}
		seen[n.num("relid")] |= p
	}
	for _, f := range n.fields {
		f.perms(seen)
	}
	for _, v := range n.list {
		v.perms(seen)
	}
}

func (n *node) field(name string) *node {
	if n == nil {
		return nil
	}
	return n.fields[name]
}

func (n *node) num(name string) int {
	i, err := strconv.Atoi(n.field(name).text())
	if err != nil {
		return -1
	}
	return i
}

func (n *node) text() string {
	if n == nil {
		return ""
	}
	return n.atom
}

func (n *node) items() []*node {
	if n == nil {
		return nil
	}
	return n.list
}

// Postgres's numbering of statement and range table kinds.
const (
	cmdSelect   = 1
	cmdUpdate   = 2
	cmdInsert   = 3
	cmdDelete   = 4 // merge is 5
	rteRelation = 0
	rteSubquery = 1
	rteJoin     = 2
	rteValues   = 5
	rteGroup    = 9
)

// outputs gives the expressions of a query's result columns, or nil
// when they are not plain: a set operation takes each column from
// several queries, and MERGE can null either side.
func outputs(q *node) []*node {
	var entries, exprs []*node
	switch c := q.num("commandType"); {
	case c == cmdSelect && q.field("setOperations").text() == "<>":
		entries = q.field("targetList").items()
	case c > cmdSelect && c <= cmdDelete:
		entries = q.field("returningList").items()
	}
	for _, e := range entries {
		if e.field("resjunk").text() == "false" {
			exprs = append(exprs, e.field("expr"))
		}
	}
	return exprs
}

// jsonbCasts are pg_catalog's casts from jsonb, by oid: each gives
// null for JSON's null.
var jsonbCasts = map[int]bool{3556: true, 3449: true, 3450: true, 3451: true, 3452: true, 3453: true, 2580: true}

// notNull reports whether expr, an expression of query q, cannot be
// null by spec 10.5, and whether it is a table's whole row at all,
// nulled or not. Nothing nulls a reference to a NOT NULL column or a
// table's whole row; count, over a window too; exists; a coalesce
// with an argument that is not null, a constant included; or a cast
// of any of these, but one from jsonb or by a cast of the schema's.
// constant is whether a constant that is not null counts, as it does
// among coalesce's arguments and nowhere else. joins is whether to
// answer as if no outer join nulled anything: a column not null then,
// and nullable otherwise, is null only through an outer join.
func (c *Checker) notNull(ctx context.Context, q, expr *node, constant, joins bool) (notNull, whole bool, err error) {
	q, expr, rte, by, nulled, cast := c.source(q, expr)
	joined := len(by) > 0
	row := rte != nil && expr.num("varattno") == 0
	// a cast's composite value is no table's whole row, and its fields
	// may be null, though the cast of a row is not null
	whole = row && !cast
	switch {
	case nulled || joined && !joins || expr == nil:
	case row:
		notNull = true
	case rte != nil:
		notNull, err = c.columnNotNull(ctx, rte.num("relid"), expr.num("varattno"), rte.field("inh").text() != "false")
	case expr.tag == "AGGREF": // count() and count("any"), pg_catalog's by oid
		notNull = expr.num("aggfnoid") == 2803 || expr.num("aggfnoid") == 2147
	case expr.tag == "WINDOWFUNC": // the same count, over a window
		notNull = expr.num("winfnoid") == 2803 || expr.num("winfnoid") == 2147
	case expr.tag == "SUBLINK":
		notNull = expr.num("subLinkType") == 0 // EXISTS_SUBLINK
	case expr.tag == "CONST":
		notNull = constant && expr.field("constisnull").text() == "false"
	case expr.tag == "COALESCEEXPR":
		for _, arg := range expr.field("args").items() {
			if notNull, _, err = c.notNull(ctx, q, arg, true, joins); notNull || err != nil {
				break
			}
		}
	}
	return notNull, whole, err
}

// source follows expr, an expression of query q, through references
// to a subquery's column or a grouped column, to what they name: an
// expression of the query it ends in, and when that is a reference to
// a table, the table's range table entry, and through the casts
// uncast steps through, and cast is whether it stepped through any.
// joins keys the outer joins that can null a
// reference on the way, and nulled is whether a grouping set or
// returning's old or new can: Postgres marks a reference with the
// outer joins and grouping sets that null it (varnullingrels), by
// their range table entries. A join's key is the indexes of the
// subqueries it lies in and its own, "2.4", and for a full join the
// side the reference lies on, "4l" or "4r", since each side is nulled
// where the other has no row.
func (c *Checker) source(q, expr *node) (endQ, endExpr, rte *node, joins []string, nulled, cast bool) {
	within := ""
	expr, cast = c.uncast(expr)
	for expr != nil && expr.tag == "VAR" && expr.num("varlevelsup") == 0 {
		rtable, att, no := q.field("rtable").items(), expr.num("varattno"), expr.num("varno")
		rels := expr.field("varnullingrels").items() // (b 3 5), or (b) for none
		nulled = nulled || expr.num("varreturningtype") != 0 || len(rels) == 0
		for _, by := range rels[min(1, len(rels)):] {
			if i, err := strconv.Atoi(by.text()); err != nil || i < 1 || i > len(rtable) || rtable[i-1].num("rtekind") != rteJoin {
				nulled = true
			} else {
				key := within + strconv.Itoa(i)
				if j := q.field("jointree").find(i); j.num("jointype") == 2 { // JOIN_FULL
					key += map[bool]string{true: "l", false: "r"}[j.field("larg").find(no) != nil]
				}
				joins = append(joins, key)
			}
		}
		if no < 1 || no > len(rtable) || att < 0 {
			break
		}
		in, exprs := q, []*node(nil)
		switch rte := rtable[no-1]; rte.num("rtekind") {
		case rteRelation:
			return q, expr, rte, joins, nulled, cast
		case rteSubquery:
			in = rte.field("subquery")
			exprs = outputs(in)
			within += strconv.Itoa(no) + "."
		case rteGroup:
			exprs = rte.field("groupexprs").items()
		}
		if att < 1 || att > len(exprs) {
			break
		}
		var stepped bool
		q = in
		expr, stepped = c.uncast(exprs[att-1])
		cast = cast || stepped
	}
	return q, expr, nil, joins, nulled, cast
}

// find gives the part of n, a query's jointree or a part of it, that
// is range table entry i, or nil where n holds none.
func (n *node) find(i int) *node {
	switch {
	case n == nil:
	case (n.tag == "JOINEXPR" || n.tag == "RANGETBLREF") && n.num("rtindex") == i:
		return n
	case n.tag == "JOINEXPR":
		if f := n.field("larg").find(i); f != nil {
			return f
		}
		return n.field("rarg").find(i)
	case n.tag == "FROMEXPR":
		for _, v := range n.field("fromlist").items() {
			if f := v.find(i); f != nil {
				return f
			}
		}
	}
	return nil
}

// uncast gives what expr casts, through the casts notNull steps
// through, and expr itself where it is no such cast, and whether it
// stepped through any.
func (c *Checker) uncast(expr *node) (*node, bool) {
	for in := expr; in != nil; {
		switch {
		case in.tag == "RELABELTYPE" || in.tag == "COERCEVIAIO":
			in = in.field("arg")
		case in.tag == "FUNCEXPR" && (in.num("funcformat") == 1 || in.num("funcformat") == 2) &&
			c.casts[in.num("funcid")] && !jsonbCasts[in.num("funcid")] && len(in.field("args").items()) > 0:
			// the function of a cast Postgres ships, explicit or
			// implicit: its first argument is the value, any others a
			// type modifier. A cast the schema makes may name one of
			// Postgres's functions that gives null.
			in = in.field("args").items()[0]
		default:
			return in, in != expr
		}
	}
	return nil, expr != nil
}
