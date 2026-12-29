package check

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Cloud-Limo/kogo/sqlpass"
	"github.com/Cloud-Limo/kogo/syntax"
)

// Signatures gives a sql literal's signature: the SQL pass's, or in a
// test, one of the test's own. A *sqlpass.Error is a fault in the
// literal; any other error, a failure to ask.
type Signatures func(*syntax.SQL) (*sqlpass.Statement, error)

// Signer gives the SQL pass's signatures, from the database db
// connects to: a literal's parameters lie where the parser found them,
// and the columns of exists and execute are not typed.
func Signer(ctx context.Context, db *sqlpass.Checker) Signatures {
	return func(lit *syntax.SQL) (*sqlpass.Statement, error) {
		var spans []sqlpass.Span
		for _, p := range lit.Params {
			spans = append(spans, sqlpass.Span{Start: p.Offset - lit.TextPos.Offset, End: p.End.Offset - lit.TextPos.Offset})
		}
		if !lit.Typed() {
			return db.CheckDiscarding(ctx, lit.Text, spans)
		}
		return db.Check(ctx, lit.Text, spans)
	}
}

// A Query is a sql literal as the checker matched it with the Kogo
// around it (spec.md section 10).
type Query struct {
	Stmt *sqlpass.Statement // what to send and its signature; nil when it was refused
	Row  Type               // R of query, queryOne and querySingle; nil for exists and execute
	// Args holds what each parameter of Stmt binds: $1 binds Args[0].
	Args []syntax.Expr
	// Paths holds, for each column of Stmt, the property it fills:
	// the indexes of the properties from R down, as [2 0] for the
	// first property of R's third. A scalar R is filled by its one
	// column, whose path is empty. A column of a composite type fills
	// a data class, whose properties take the fields of their names.
	Paths [][]int
}

// homes gives the package of each type of section 10.4 that is
// imported; the others are kogo's, the builtins among them.
var homes = map[string]string{"Decimal": "kogo.sql", "Instant": "kogo.time", "LocalDate": "kogo.time", "LocalTime": "kogo.time", "Duration": "kogo.time"}

// UtilityText is sql-utility's message, kogo-sql's too, a format for
// Statement.Utility.
const UtilityText = "this is a utility statement (Postgres's %s), and a Tx runs select, insert, update, delete and merge alone: db.tx begins and ends the transaction, and a setting is bound with select set_config('name', $value, true) (spec.md 10.7)"

// sql checks one of the five calls of spec.md 10.2, or a test's
// tx.refusal or tx.attempt (10.8), and its literal:
// the receiver is a Tx, each parameter's type maps to the type
// Postgres infers for it, and the columns fill R.
func (c *checker) sql(e *syntax.Call, lit *syntax.SQL) Type {
	sel := e.Fun.(*syntax.Select)
	tx := &Named{Decl: c.prelude("Tx")}
	if rt := c.expr(sel.X, nil); !fits(rt, tx) {
		c.mismatch(sel.X, rt, tx)
	}
	q := &Query{}
	c.info.SQL[lit] = q
	c.stmts[c.owner] = append(c.stmts[c.owner], reached{lit, c.file})
	var result Type
	switch sel.Name {
	case "exists":
		result = tBoolean
	case "execute":
		result = tInt
	case "refusal", "attempt":
		if p := c.pkgs["kogo.test"]; p != nil && p.types["Refusal"] != nil {
			refusal := &Named{Decl: p.types["Refusal"]}
			result = map[string]Type{"refusal": nullable(refusal), "attempt": &Named{c.prelude("Either"), []Type{refusal, tInt}}}[sel.Name]
		}
		if !c.file.IsTest() || result == nil {
			result = c.errorf(sel, "test-only", "tx.%s is a test file's, one named _test.kg: here a statement Postgres refuses is a bug, so say an expected conflict in the statement, as on conflict do nothing (spec.md 10.6)", sel.Name)
		}
	default:
		q.Row = c.typ(e.TypeArgs[0])
		result = map[string]Type{"query": &Named{c.prelude("List"), []Type{q.Row}}, "queryOne": nullable(q.Row), "querySingle": q.Row}[sel.Name]
	}
	types := make([]Type, len(lit.Params))
	for i, p := range lit.Params {
		types[i] = c.expr(p.Expr, nil)
	}
	// $cart.id: no parameter is a data class (10.3), so its property
	// was meant, whatever Postgres would make of the dot
	for i, p := range lit.Params {
		start, end := p.Offset-lit.TextPos.Offset, p.End.Offset-lit.TextPos.Offset
		rest, dot := strings.CutPrefix(lit.Text[end:], ".")
		field := rest[:strings.IndexFunc(rest+" ", func(r rune) bool { return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) })]
		if dataClass(types[i]) != nil && dot && strings.IndexFunc(field, unicode.IsDigit) != 0 && field != "" {
			x := strings.Trim(lit.Text[start+1:end], "{}")
			c.errorf(p, "sql-parameter-type", "%s is a %s, which no parameter can be: write ${%s.%s} for its property %s", lit.Text[start:end], types[i], x, field, field)
			return result
		}
	}
	if c.signer == nil {
		c.errorf(lit, "sql-check", "there is no database to check this literal against")
		return result
	}
	st, err := c.signer(lit)
	var fault *sqlpass.Error
	if errors.As(err, &fault) {
		c.errorf(position(lit, fault.Offset), fault.Code, "%s", fault.Message)
		return result
	} else if err != nil {
		c.errorf(lit, "sql-check", "this literal could not be checked: %v", err)
		return result
	}
	if st.Utility != "" {
		c.errorf(lit, "sql-utility", UtilityText, st.Utility)
		return result
	}
	q.Stmt, q.Args = st, make([]syntax.Expr, len(st.Params))
	c.params(lit, q, types)
	if sel.Name != "refusal" && sel.Name != "attempt" { // a test's, which wait for Postgres's own refusal
		c.nulls(lit, q, types)
	}
	if q.Row != nil && q.Row != unknown && (sel.Name != "queryOne" || !c.oneScalar(e.TypeArgs[0], q)) {
		c.row(lit, q)
	}
	return result
}

// oneScalar refuses a scalar under queryOne whose null would mean
// either no row or a null column (spec.md 10.3), reporting at the
// type argument arg, and says whether it did. A column whose type
// does not map is left to row, which says so.
func (c *checker) oneScalar(arg syntax.Type, q *Query) bool {
	cols := q.Stmt.Columns
	if dataClass(q.Row) != nil || len(cols) != 1 || cols[0].Type.Fields != nil || unnamed(cols[0].Type) != nil || !c.maps(nonNull(q.Row), cols[0].Type) {
		return false
	}
	col, t := cols[0], nonNull(q.Row)
	_, null := q.Row.(*Nullable)
	fix := fmt.Sprintf("read the column into a data class of one property, as data class Row(val %s: %s?), whose queryOne<Row> is null only where no row is found, or call querySingle<%s?>, which panics where no row is found", camel(col.Name), t, t)
	switch {
	case null && col.Nullable:
		c.errorf(arg, "sql-columns", "queryOne<%s?> gives the same null where no row is found and where column %s is null: %s", t, col.Name, fix)
	case null:
		c.errorf(arg, "sql-columns", "column %s is never null, so queryOne<%s> is null only where no row is found: write queryOne<%s>", col.Name, t, t)
	case col.Nullable:
		c.errorf(arg, "sql-nullable", "column %s may be null, and queryOne<%s?> would give the same null where no row is found and where it is null: %s, or if the column is never null, name it as \"%s!\"", col.Name, t, fix, col.Name)
	default:
		return false
	}
	return true
}

// position gives where a byte offset of a literal's text lies.
func position(lit *syntax.SQL, offset int) syntax.Pos {
	before, at := lit.Text[:offset], lit.TextPos
	if i := strings.LastIndexByte(before, '\n'); i >= 0 {
		return syntax.Pos{Offset: at.Offset + offset, Line: at.Line + strings.Count(before, "\n"), Column: utf8.RuneCountInString(before[i+1:]) + 1}
	}
	return syntax.Pos{Offset: at.Offset + offset, Line: at.Line, Column: at.Column + utf8.RuneCountInString(before)}
}

// params checks each parameter's Kogo type against the type Postgres
// inferred for it: they map, a T? standing for a T (spec.md 10.4 and
// 10.5). A name written twice is one parameter, checked once.
func (c *checker) params(lit *syntax.SQL, q *Query, types []Type) {
	names := map[string]int{}
	n := 0
	for i, p := range lit.Params {
		j, seen := names[p.Name]
		if !seen || p.Name == "" {
			j, n = n, n+1
			names[p.Name] = j
		}
		if j >= len(q.Stmt.Params) || q.Args[j] != nil {
			continue
		}
		q.Args[j] = p.Expr
		pt := q.Stmt.Params[j].Type
		if t := nonNull(types[i]); !is(t, tNothing) && !c.maps(t, pt) {
			spelt := lit.Text[p.Offset-lit.TextPos.Offset : p.End.Offset-lit.TextPos.Offset]
			// A cast on a parameter is its type to Postgres, not a
			// conversion: one casts first to the Kogo type's own.
			why, to, hint := "", "type", ", as "+spelt+"::type"
			if cast := castAfter.FindStringSubmatch(lit.Text[p.End.Offset-lit.TextPos.Offset:]); cast != nil {
				why, to = ", since a cast written on a parameter gives its type", cast[1]
			} else if name, ok := postgresName[pt.Name]; ok && !pt.List {
				to = name
			}
			if n, ok := t.(*Named); ok && postgresName[n.Decl.Name] != "" && c.maps(t, sqlpass.Type{Name: n.Decl.Name}) {
				from := postgresName[n.Decl.Name]
				hint = fmt.Sprintf(" from %s, as %s::%s::%s", from, spelt, from, to)
			}
			c.errorf(p, "sql-parameter-type", "%s is a %s, and Postgres takes a %s there%s: pass a %s, or cast it in the statement%s",
				spelt, types[i], kogoName(pt), why, kogoName(pt), hint)
		}
	}
}

// nulls refuses what puts a null in a NOT NULL column (spec.md 10.5):
// the pass's own finds, and a parameter whose Kogo type may be null.
func (c *checker) nulls(lit *syntax.SQL, q *Query, types []Type) {
	for _, fault := range q.Stmt.Nulls {
		c.errorf(position(lit, fault.Offset), fault.Code, "%s", fault.Message)
	}
	for i, p := range lit.Params {
		_, null := types[i].(*Nullable)
		if j := slices.Index(q.Args, p.Expr); null && j >= 0 && q.Stmt.Params[j].NotNull != "" {
			c.errorf(p, "sql-null-written", "%s is a %s, and %s, which it is written to, is NOT NULL: settle the null in Kogo first, as with ?: or an if",
				lit.Text[p.Offset-lit.TextPos.Offset:p.End.Offset-lit.TextPos.Offset], types[i], q.Stmt.Params[j].NotNull)
		}
	}
}

// castAfter finds the cast written right after a parameter, and the
// type it names.
var castAfter = regexp.MustCompile(`(?i)^::\s*((?:[a-z_][a-z0-9_.]*(?: precision| varying| with time zone| without time zone)?|"[^"]+")(?:\[\])*)`)

// postgresName gives the Postgres type of each Kogo type of spec.md
// 10.4 that maps to a type of its own.
var postgresName = map[string]string{
	"Boolean": "boolean", "Int": "integer", "Long": "bigint", "Double": "double precision", "Decimal": "numeric",
	"String": "text", "Uuid": "uuid", "Instant": "timestamptz", "LocalDate": "date", "LocalTime": "time",
	"Duration": "interval", "ByteArray": "bytea",
}

// row matches the columns to R (spec.md 10.3): a data class's
// properties by name, or a scalar's one column. Each data class filled
// is built as its constructor would build it, and needs what a call of
// the constructor needs.
func (c *checker) row(lit *syntax.SQL, q *Query) {
	cols := q.Stmt.Columns
	q.Paths = make([][]int, len(cols))
	d := dataClass(q.Row)
	_, null := q.Row.(*Nullable)
	switch {
	case len(cols) == 0:
		c.errorf(lit, "sql-columns", "this statement gives no columns: call execute, or add returning")
	case d != nil && null:
		c.errorf(lit, "sql-columns", "a row is never null: write %s, not %s", d, q.Row)
	case d != nil:
		// Where a data class had no column at all, a column left over
		// of the name of one of its properties is likely its own, as b.*
		// gives a business's: its error says what to select instead.
		missed := c.fill(lit, d, "", nil, present, cols, q.Paths, nil)
		for i, path := range q.Paths {
			owned := slices.ContainsFunc(missed, func(m *Named) bool {
				return slices.ContainsFunc(m.Decl.Props, func(p *Var) bool { return Snake(p.Name) == cols[i].Name })
			})
			if path == nil && !owned {
				c.errorf(lit, "sql-column-unused", "column %s fills no property of %s: %s, or leave the column out",
					cols[i].Name, d, unused(cols[i].Name, d.Decl, "select it as "))
			}
		}
	case len(cols) > 1:
		c.errorf(lit, "sql-columns", "this statement gives %d columns, and a %s is one: read them into a data class with a property for each, or select one column", len(cols), q.Row)
	default:
		q.Paths[0] = []int{}
		c.column(lit, cols[0], q.Row, present, "the result", "")
	}
}

// An absence says whether a data class being filled may be absent:
// it is, or lies in, a nullable data class, whose columns an outer
// join can null or none of them.
type absence int

const (
	present absence = iota
	outer
	alone
)

// dataClass gives t, or what t? holds, when it is a data class.
func dataClass(t Type) *Named {
	if n, ok := nonNull(t).(*Named); ok && n.Decl.Kind == "data class" {
		return n
	}
	return nil
}

// fill matches the columns to the properties of the data class d:
// property legalName takes column legal_name, and a property that is
// a data class takes the column of its name, of a composite type, or
// else the columns that begin with its name and an underscore. prefix
// is what the columns of d begin with and path the properties that
// lead to d from R. Inside a nullable data class, absent, a column
// null only through an outer join fills a property that may not be
// null, since the class is null where those columns are; one that may
// be null even where the join finds a row does not. tells gathers
// those columns for the nullable data class that d is or lies in, as
// tell sees; a nullable data class needs one, in itself or in a data
// class it holds that is not nullable.
// missed holds the data classes that had no column at all.
// A nullable data class none of whose columns an outer join can null
// is refused all the same, with messages that name no join.
// A column that a property of d takes by name, as business_id, does
// not count as one with the prefix of a sibling, business.
func (c *checker) fill(lit *syntax.SQL, d *Named, prefix string, path []int, absent absence, cols []sqlpass.Column, paths [][]int, tells *[]teller) (missed []*Named) {
	c.builds(lit, d.Decl)
	b := bind(d.Decl.Params, d.Args)
	prefixed := func(name string) bool {
		return slices.ContainsFunc(cols, func(col sqlpass.Column) bool {
			return strings.HasPrefix(col.Name, name) &&
				!slices.ContainsFunc(d.Decl.Props, func(p *Var) bool { return prefix+Snake(p.Name) == col.Name })
		})
	}
	for i, p := range d.Decl.Props {
		t, name, here := subst(p.Type, b), prefix+Snake(p.Name), append(slices.Clip(path), i)
		what := d.Decl.Name + "." + p.Name
		n := dataClass(t)
		_, null := t.(*Nullable)
		j := slices.IndexFunc(cols, func(col sqlpass.Column) bool { return col.Name == name })
		switch {
		case j < 0 && len(name) > 63:
			c.errorf(lit, "sql-column-missing", "no column fills %s: its column would be named %s, which passes the 63 bytes Postgres keeps of a name: shorten the name of a property on its path", what, name)
			if k := slices.IndexFunc(cols, func(col sqlpass.Column) bool { return col.Name == name[:63] }); k >= 0 && paths[k] == nil {
				paths[k] = here // the name cut, not a column of its own
			}
		case j < 0 && n != nil && !prefixed(name+"_"):
			c.errorf(lit, "sql-column-missing", "no column fills %s, a %s: select a table's whole row as %s, as in select b as %s, or columns with the prefix %s_",
				what, t, name, name, name)
			missed = append(missed, n)
		case j < 0 && n != nil && len(path) > 8:
			c.errorf(lit, "sql-columns", "%s holds data classes nested too deep to fill from columns", d)
			return missed
		case j < 0 && n != nil:
			inner, own := absent, tells
			if null {
				inner, own = alone, new([]teller)
				if slices.ContainsFunc(cols, func(col sqlpass.Column) bool {
					return (col.Joined || col.Joins != nil) && strings.HasPrefix(col.Name, name+"_")
				}) {
					inner = outer
				}
			}
			more := c.fill(lit, n, name+"_", here, inner, cols, paths, own)
			missed = append(missed, more...)
			if null {
				c.tell(lit, *own)
			}
			if null && len(*own) == 0 && more == nil && inner == alone {
				c.errorf(lit, "sql-absent", "%s, a %s, is filled by columns that may each be null on their own: "+
					"read each as a T? property of %s in its place, and build the %s from them in Kogo",
					what, t, d, n)
			} else if null && len(*own) == 0 && more == nil {
				c.errorf(lit, "sql-absent", "%s, a %s, has no property that is not nullable filled by a column null only through an outer join, "+
					"so a row of nulls would read as no %s: select a NOT NULL column of the joined table for one, as in t.id as %s_id, or the table's whole row, as in select t as %s",
					what, t, n, name, name)
			}
		case j < 0:
			c.errorf(lit, "sql-column-missing", "no column fills %s: select one named %s, with as %s if need be", what, name, name)
		case paths[j] != nil:
			c.errorf(lit, "sql-column-missing", "column %s would fill two properties, %s among them: rename one of them", name, what)
		default:
			paths[j] = here
			c.column(lit, cols[j], t, absent, what, "")
			if absent == outer && cols[j].Joined && !null {
				*tells = append(*tells, teller{cols[j], what, t})
			}
		}
	}
	return missed
}

// A teller is a column null only through an outer join that fills a
// property that may not be null, what, of the type t, in a nullable
// data class: the class is null where it is.
type teller struct {
	col  sqlpass.Column
	what string
	t    Type
}

// tell refuses each column of one nullable data class's tellers that
// other outer joins can null than the class is null by, "name!" too:
// those of the one with the fewest joins, then the earliest in the
// statement, whose key is lowest compared element by element as
// numbers, then property order; or the first where none has joins
// kogo check can follow.
func (c *checker) tell(lit *syntax.SQL, tells []teller) {
	key := func(a, b string) int { // "2.3" before "4", "5l" before "5r"
		return slices.CompareFunc(strings.Split(a, "."), strings.Split(b, "."), func(x, y string) int {
			nx, ny := strings.TrimRight(x, "lr"), strings.TrimRight(y, "lr")
			return cmp.Or(cmp.Compare(len(nx), len(ny)), strings.Compare(x, y))
		})
	}
	by := 0
	for i, x := range tells {
		joins := tells[by].col.Joins
		if x.col.Joins != nil && (joins == nil || cmp.Or(cmp.Compare(len(x.col.Joins), len(joins)), slices.CompareFunc(x.col.Joins, joins, key)) < 0) {
			by = i
		}
	}
	for i, x := range tells {
		switch {
		case i == by:
		case x.col.Joins == nil:
			c.errorf(lit, "sql-nullable", "column %s may be null through an outer join kogo check cannot follow, where the class is there by %s: make %s a %s?",
				x.col.Name, tells[by].col.Name, x.what, x.t)
		case !slices.Equal(x.col.Joins, tells[by].col.Joins):
			c.errorf(lit, "sql-nullable", "column %s may be null through another outer join than %s's, where the class is there: make %s a %s?",
				x.col.Name, tells[by].col.Name, x.what, x.t)
		}
	}
}

// column checks that a column, or a field of column of, can fill a
// property, or the result, of type t: its type maps to t's, and it
// is not null unless t is a T? or the column lies in a nullable data
// class, absent, and is null only through an outer join (spec.md 10.3
// to 10.5). A composite type fills a data class field by field.
func (c *checker) column(lit *syntax.SQL, col sqlpass.Column, t Type, absent absence, what, of string) {
	_, null := t.(*Nullable)
	n := dataClass(t)
	subject, cast, assert := "column "+col.Name, ", or cast the column in the statement", fmt.Sprintf(", or if the column is never null, name it as \"%s!\"", col.Name)
	if of != "" { // Postgres takes neither a cast nor a name of a field
		subject, cast, assert = "field "+col.Name+" of column "+of, "", ""
	}
	switch {
	case t == unknown:
	case col.Type.Fields != nil && n == nil:
		c.errorf(lit, "sql-column-type", "%s is a row of %s, and fills %s, a %s: make that a data class with a property for each of its fields, or select them as columns",
			subject, col.Type.Name, what, t)
	case unnamed(col.Type) != nil:
		labels := unnamed(col.Type)
		fix := "rename " + them(labels) + " in Postgres"
		if of == "" && col.Type.List {
			fix += ", or cast the column to text[] and read it as a List<String>"
		} else if of == "" {
			fix += ", or cast the column to text and read it as a String"
		}
		c.errorf(lit, "sql-column-type", "%s is an enum with %s, which cannot name a constant (spec.md 10.4), and so has no Kogo type: %s",
			subject, some("label", labels), fix)
	case col.Type.Enum && !col.Type.List && enumClass(t) != nil && !c.maps(nonNull(t), col.Type):
		c.errorf(lit, "sql-column-type", "%s is an enum, and fills %s, a %s: %s", subject, what, t, enumDiff(col.Type, enumClass(t)))
	case col.Type.Fields == nil && !c.maps(nonNull(t), col.Type):
		c.errorf(lit, "sql-column-type", "%s is a %s, and fills %s, a %s: make that a %s%s",
			subject, kogoName(col.Type), what, t, kogoName(col.Type), cast)
	case col.Nullable && !null && absent == alone:
		// the class is refused whole, by sql-absent, which says what to write
	case col.Nullable && !null && absent == outer && !col.Joined:
		c.errorf(lit, "sql-nullable", "%s may be null even where its outer join finds a row, and fills %s, a %s, in a nullable data class that is null where that join finds none: make that a %s?%s",
			subject, what, t, t, assert)
	case col.Nullable && !null && absent == present:
		c.errorf(lit, "sql-nullable", "%s may be null, and fills %s, a %s: make that a %s?%s", subject, what, t, t, assert)
	}
	if col.Type.Fields != nil && n != nil {
		if of != "" {
			col.Name = of + "." + col.Name
		}
		c.fields(lit, col, n)
	}
}

// fields matches the fields of col, of a composite type, to the
// properties of the data class d by name, as fill matches columns. The
// row is null as a whole, never field by field, so where it is there a
// field that may be null fills only a property that may be.
func (c *checker) fields(lit *syntax.SQL, col sqlpass.Column, d *Named) {
	c.builds(lit, d.Decl)
	b := bind(d.Decl.Params, d.Args)
	used := make([]bool, len(col.Type.Fields))
	for _, p := range d.Decl.Props {
		name := Snake(p.Name)
		j := slices.IndexFunc(col.Type.Fields, func(f sqlpass.Column) bool { return f.Name == name })
		if j < 0 {
			fix := "name the property after one of its fields"
			if k := slices.IndexFunc(col.Type.Fields, func(f sqlpass.Column) bool { return camel(Snake(camel(f.Name))) == p.Name }); k >= 0 {
				fix = unused(col.Type.Fields[k].Name, d.Decl, "rename the field "+col.Type.Fields[k].Name+" to ")
			}
			c.errorf(lit, "sql-field-missing", "no field of column %s fills %s.%s: %s has no field %s; %s, or select columns",
				col.Name, d.Decl.Name, p.Name, col.Type.Name, name, fix)
			continue
		}
		if used[j] {
			c.errorf(lit, "sql-field-missing", "field %s of column %s would fill two properties, %s.%s among them: rename one of them",
				name, col.Name, d.Decl.Name, p.Name)
			continue
		}
		used[j] = true
		c.column(lit, col.Type.Fields[j], subst(p.Type, b), present, d.Decl.Name+"."+p.Name, col.Name)
	}
	for j, f := range col.Type.Fields {
		if !used[j] {
			c.errorf(lit, "sql-field-unused", "field %s of column %s fills no property of %s: %s, or select the columns you want",
				f.Name, col.Name, d, unused(f.Name, d.Decl, "rename it to "))
		}
	}
}

// maps reports whether a Postgres type maps to the Kogo type t, which
// is not a T? (spec.md 10.4). An enum maps by its constants; a list's
// elements may be null.
func (c *checker) maps(t Type, pt sqlpass.Type) bool {
	n, ok := t.(*Named)
	switch {
	case t == unknown:
		return true
	case !ok:
		return false
	case pt.List:
		pt.List = false
		return n.Decl == c.prelude("List") && c.maps(nonNull(n.Args[0]), pt)
	case pt.Enum:
		names := []string{}
		for _, e := range n.Decl.Entries {
			names = append(names, e.Name)
		}
		slices.Sort(names)
		return n.Decl.Kind == "enum class" && slices.Equal(names, slices.Sorted(slices.Values(pt.Labels)))
	}
	home := cmp.Or(homes[pt.Name], "kogo")
	return n.Decl.Name == pt.Name && n.Decl.Pkg == home && (n.Decl.Kind == "builtin" || n.Decl.Kind == "external class")
}

// enumClass gives the enum class that t, or t?, names, or nil.
func enumClass(t Type) *TypeDecl {
	if n, ok := nonNull(t).(*Named); ok && n.Decl.Kind == "enum class" {
		return n.Decl
	}
	return nil
}

var kotlinName = regexp.MustCompile(`\A[\p{L}_][\p{L}\p{Nd}_]*\z`)

// unnamed gives the labels of an enum, quoted, that no constant can
// have: a name is not a hard keyword, and not underscores alone, which
// Kotlin keeps.
func unnamed(pt sqlpass.Type) []string {
	var out []string
	for _, l := range pt.Labels {
		if pt.Enum && (!kotlinName.MatchString(l) || syntax.Keyword(l) || strings.Trim(l, "_") == "") {
			out = append(out, strconv.Quote(l))
		}
	}
	return out
}

// some writes xs after one, made plural when there are several.
func some(one string, xs []string) string {
	if len(xs) > 1 {
		one += "s"
	}
	return one + " " + strings.Join(xs, ", ")
}

// them is it or them, as xs holds one or several.
func them(xs []string) string {
	if len(xs) > 1 {
		return "them"
	}
	return "it"
}

// enumDiff says how an enum's labels and an enum class's constants
// differ, each label being a name.
func enumDiff(pt sqlpass.Type, d *TypeDecl) string {
	var consts, lacks, extra []string
	for _, e := range d.Entries {
		consts = append(consts, e.Name)
	}
	for _, l := range pt.Labels {
		if !slices.Contains(consts, l) {
			lacks = append(lacks, strconv.Quote(l))
		}
	}
	for _, k := range consts {
		if !slices.Contains(pt.Labels, k) {
			extra = append(extra, k)
		}
	}
	var says []string
	if lacks != nil {
		are := " is"
		if len(lacks) > 1 {
			are = " are"
		}
		says = append(says, fmt.Sprintf("its %s%s not in %s", some("label", lacks), are, d.Name))
	}
	if extra != nil {
		says = append(says, fmt.Sprintf("%s has %s that it lacks", d.Name, some("constant", extra)))
	}
	return strings.Join(says, ", and ") + ": make the constants of " + d.Name + " its labels"
}

// kogoName names a Postgres type as Kogo writes it, an enum with its
// constants.
func kogoName(pt sqlpass.Type) string {
	if !pt.Enum {
		return pt.String()
	}
	s := fmt.Sprintf("enum class %s { %s }", pt.Name, strings.Join(pt.Labels, ", "))
	if pt.List {
		return "List<" + s + ">"
	}
	return s
}

// unused says what to do with a column, or a field of a composite
// type, that fills no property of d. Where a property reads the name,
// it is that property to add; where none can, as for address_line_1,
// whose _ stands before a digit, it is the name the way gives, which
// the column takes by rename, "select it as " or "rename it to ", and
// the property that reads it, added where d has none.
func unused(name string, d *TypeDecl, rename string) string {
	prop := camel(Snake(camel(name)))
	alias := Snake(prop)
	switch {
	case alias == name:
		return "add a property " + prop
	case slices.ContainsFunc(d.Props, func(p *Var) bool { return p.Name == prop }):
		return rename + alias + ", which " + d.Name + "." + prop + " reads"
	}
	return rename + alias + " and add a property " + prop
}

// Snake gives the name of the column, or of the field of a composite
// type, that fills a property: legalName is legal_name.
func Snake(name string) string {
	var b strings.Builder
	for i, r := range name {
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// camel gives the property that a column fills: legal_name fills
// legalName.
func camel(column string) string {
	parts := strings.Split(column, "_")
	for i, p := range parts[1:] {
		if p != "" {
			parts[i+1] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, "")
}
