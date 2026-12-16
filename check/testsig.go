package check

import (
	"regexp"
	"strings"

	"github.com/Cloud-Limo/kogo/sqlpass"
	"github.com/Cloud-Limo/kogo/syntax"
)

// TestSignature answers for the SQL pass in check's tests, and in
// selfhost/out/checkcmp, which checks their cases with the checker
// written in Kogo too: a literal's text is
// its own signature, as "$a: Int, ${b.c}: Kind{x y} -> id: Uuid, n:
// List<Long>?", the parameters in the pass's order, a name once,
// Kind{x y} an enum of the constants x and y, and t(a: Int, b: Uuid?)
// the composite type t of fields a and b; a column of a type T?? is
// null only through an outer join. A literal holding « is
// refused there. A word @person:update says the statement needs
// update of the table person, and @person that it reads it;
// @utility:LOCKSTMT that it is the utility statement Postgres tags so.
func TestSignature(lit *syntax.SQL) (*sqlpass.Statement, error) {
	if st, err, ok := tableSelect(lit); ok {
		return st, err
	}
	if i := strings.Index(lit.Text, "«"); i >= 0 {
		return nil, &sqlpass.Error{Offset: i, Code: "sql-rejected", Message: "Postgres refused this"}
	}
	// split cuts a list at the commas outside parentheses.
	split := func(s string) (parts []string) {
		depth, start := 0, 0
		for i, r := range s {
			switch {
			case r == '(':
				depth++
			case r == ')':
				depth--
			case r == ',' && depth == 0:
				parts, start = append(parts, s[start:i]), i+1
			}
		}
		return append(parts, s[start:])
	}
	var typ func(string) sqlpass.Type
	var columns func(string) []sqlpass.Column
	typ = func(s string) sqlpass.Type {
		if name, fields, ok := strings.Cut(s, "("); ok {
			return sqlpass.Type{Name: name, Fields: columns(strings.TrimSuffix(fields, ")"))}
		}
		if elem, ok := strings.CutPrefix(s, "List<"); ok {
			t := typ(strings.TrimSuffix(elem, ">"))
			t.List = true
			return t
		}
		if name, labels, ok := strings.Cut(s, "{"); ok {
			return sqlpass.Type{Name: name, Enum: true, Labels: strings.Fields(strings.TrimSuffix(labels, "}"))}
		}
		return sqlpass.Type{Name: s}
	}
	columns = func(s string) []sqlpass.Column {
		cols := []sqlpass.Column{}
		for _, col := range split(s) {
			if name, t, ok := strings.Cut(strings.TrimSpace(col), ": "); ok {
				t, joined := strings.CutSuffix(t, "??")
				base, null := strings.CutSuffix(t, "?")
				col := sqlpass.Column{Name: name, Type: typ(base), Nullable: null || joined, Joined: joined}
				if joined {
					col.Joins = []string{"t"}
				}
				cols = append(cols, col)
			}
		}
		return cols
	}
	text, tables, utility := lit.Text, []sqlpass.Table(nil), ""
	for _, w := range strings.Fields(text) {
		if name, need, _ := strings.Cut(w, ":"); name == "@utility" {
			utility, text = need, strings.Replace(text, w, "", 1)
		} else if w[0] == '@' {
			tables, text = append(tables, sqlpass.Table{Name: name[1:], Needs: strings.Fields(need), Reads: need == ""}), strings.Replace(text, w, "", 1)
		}
	}
	params, cols, _ := strings.Cut(text, "->")
	st := &sqlpass.Statement{SQL: lit.Text, Columns: columns(cols), Tables: tables, Utility: utility}
	for _, p := range strings.Split(params, ",") {
		if source, t, ok := strings.Cut(strings.TrimSpace(p), ": "); ok {
			st.Params = append(st.Params, sqlpass.Param{Source: source, Type: typ(t)})
		}
	}
	return st, nil
}

// The tables of these tests, by name: what the SQL pass would answer
// for the statements the checker builds over an effect's table.
var tables = map[string]string{
	"q": "id: Uuid, attempts: Int, next_attempt_at: Instant, claimed_at: Instant?, last_error: String?, failed: Boolean, " +
		"done_at: Instant?, not_after: Instant?, parcel_id: Uuid, express_since: Instant?, tracking: String?",
	"plain": "id: Uuid, parcel_id: Uuid",
	"odd": "id: Uuid, attempts: String, next_attempt_at: Instant, claimed_at: Instant?, last_error: String?, failed: Boolean, " +
		"done_at: Instant?, not_after: Instant?, parcel_id: Uuid",
	"loose": "id: Uuid, attempts: Int, next_attempt_at: Instant?, claimed_at: Instant?, last_error: String?, failed: Boolean, " +
		"done_at: Instant?, not_after: Instant?, parcel_id: Uuid",
}

var selectFrom = regexp.MustCompile(`^select (.*) from (\w+)$`)

// tableSelect answers for a statement of the checker's own, select
// columns from table, over one of tables: a column the table lacks is
// refused as Postgres refuses it.
func tableSelect(lit *syntax.SQL) (*sqlpass.Statement, error, bool) {
	m := selectFrom.FindStringSubmatch(lit.Text)
	if m == nil || tables[m[2]] == "" {
		return nil, nil, false
	}
	st := &sqlpass.Statement{SQL: lit.Text}
	for _, name := range strings.Split(m[1], ", ") {
		_, rest, found := strings.Cut(", "+tables[m[2]]+",", ", "+name+": ")
		if !found {
			return nil, &sqlpass.Error{Code: "sql-rejected", Message: `column "` + name + `" does not exist`}, true
		}
		t, _, _ := strings.Cut(rest, ",")
		base, null := strings.CutSuffix(t, "?")
		st.Columns = append(st.Columns, sqlpass.Column{Name: name, Type: sqlpass.Type{Name: base}, Nullable: null})
	}
	return st, nil, true
}

