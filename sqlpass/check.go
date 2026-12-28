package sqlpass

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// A Type is a Kogo type of spec.md section 10.4.
type Type struct {
	Name   string // Boolean, Uuid, ...; for an enum, its Postgres name in PascalCase; for a composite type, Postgres's name
	Enum   bool
	Labels []string // an enum's, in Postgres's order
	Fields []Column // a composite type's, in Postgres's order; nil for any other type
	List   bool
	Array  string // for a list whose array type Postgres does not ship, as one of a domain: Postgres's name for it
}

func (t Type) String() string {
	if t.List {
		return "List<" + t.Name + ">"
	}
	if t.Fields != nil {
		var fields []string
		for _, f := range t.Fields {
			s := f.Name + ": " + f.Type.String()
			if f.Nullable {
				s += "?"
			}
			fields = append(fields, s)
		}
		return t.Name + "(" + strings.Join(fields, ", ") + ")"
	}
	return t.Name
}

// A Column is one result column. Joined is whether it is null only
// through an outer join: it would be non-null by spec.md 10.5 were the
// join inner, as a NOT NULL column of the joined table is, and one
// that may be null even where the join finds a row is not; nor is one
// the author names "name?". Joins keys the outer joins that can null
// it as a reference, through casts, Joined or not: two columns that
// outer joins null alike have the same Joins.
type Column struct {
	Name     string
	Type     Type
	Postgres string // Postgres's name for its type, as "character varying", and a domain's own for a column read as it is; empty for a composite type's field
	Nullable bool
	Joined   bool
	Joins    []string
}

// A Table is a table or a view that Postgres's tree lists for a
// statement, and what the statement needs of it beyond select.
type Table struct {
	Name   string   // as Postgres writes it on the connection's search path
	Needs  []string // of insert, update, delete and lock, in that order; none where the statement only reads it
	Reads  bool     // the statement reads its rows, as Postgres asks select of it: a where, a returning, a select
	Unique []string // its columns that a unique index holds each alone, over every row, by name
	// Whether its row security is on, and then its policies, by name:
	// each with the command it is for, as pg_policy has it (r, a, w, d
	// or * for all), and the roles it is to, none for public.
	RowSecurity bool
	Policies    []Policy
}

// A Policy is a row-security policy as Postgres's catalogue has it.
type Policy struct {
	Name, For string
	To        []string
}

// Guards gives what guards the rows a need of the table writes: nil
// where its row security is off, and else the policies for that
// command, each by name, with its roles where it is not to public.
// One of them admits a row, so an empty list admits none.
func (t Table) Guards(need string) []string {
	if !t.RowSecurity {
		return nil
	}
	out := []string{}
	for _, p := range t.Policies {
		if p.For == "*" || p.For == map[string]string{"insert": "a", "update": "w", "delete": "d"}[need] {
			name := p.Name
			if len(p.To) > 0 {
				name += " to " + strings.Join(p.To, "+")
			}
			out = append(out, name)
		}
	}
	return out
}

// A Statement is a checked literal: the SQL to send, its signature
// and the tables it touches, by name.
type Statement struct {
	SQL     string
	Params  []Param
	Columns []Column
	Tables  []Table
	Nulls   []*Error // what makes Postgres refuse a row whatever is bound: a null written to a NOT NULL column, or one an insert leaves out
	Utility string   // Postgres's tag for a utility statement, as TRUNCATESTMT; empty for the rest
}

// A Checker checks literals against one database. It only prepares
// statements and reads the catalog; it never executes a literal.
type Checker struct {
	conn    *pgx.Conn
	tree    string // the parse tree of the statement last prepared
	types   map[uint32]Type
	names   map[uint32]string  // Postgres's, of the types typeOf was asked
	columns map[columnKey]bool // whether a column is NOT NULL
	writes  map[writeKey][]required
	casts   map[int]bool // the functions of the casts Postgres ships
}

type columnKey struct {
	table, column int
	inherited     bool
}

// Connect opens the development database named by a connection string;
// an empty one reads the PG* environment variables.
func Connect(ctx context.Context, connString string) (*Checker, error) {
	cfg, err := pgx.ParseConfig(connString)
	if err != nil {
		return nil, err
	}
	c := &Checker{types: map[uint32]Type{}, names: map[uint32]string{}, columns: map[columnKey]bool{}, writes: map[writeKey][]required{}}
	cfg.OnNotice = func(_ *pgconn.PgConn, n *pgconn.Notice) {
		if n.Message == "parse tree:" {
			c.tree = n.Detail
		}
	}
	// Nullability is read from the parse tree, which Postgres sends as
	// a log message. Before 18 the tree does not mark grouping sets.
	cfg.RuntimeParams["debug_print_parse"] = "on"
	cfg.RuntimeParams["debug_pretty_print"] = "off"
	cfg.RuntimeParams["client_min_messages"] = "log"
	cfg.RuntimeParams["client_encoding"] = "UTF8" // in another, Postgres may count an accented letter as two
	if c.conn, err = pgx.ConnectConfig(ctx, cfg); err != nil {
		return nil, err
	}
	var version int
	var encoding, nulls string
	err = c.conn.QueryRow(ctx, "select current_setting('server_version_num')::int, current_setting('server_encoding'), current_setting('transform_null_equals')").Scan(&version, &encoding, &nulls)
	if err == nil && version < 180000 {
		err = fmt.Errorf("Postgres 18 or later is needed, this is %d", version)
	} else if err == nil && encoding != "UTF8" { // Postgres would count a parse tree's places in bytes of another text
		err = fmt.Errorf("a database whose encoding is UTF8 is needed, this one's is %s: create one with create database <name> encoding 'UTF8' template template0", encoding)
	}
	// What the program's pool must have too (kogo.CheckDb).
	for _, s := range [][3]string{{"standard_conforming_strings", c.conn.PgConn().ParameterStatus("standard_conforming_strings"), "on"}, {"transform_null_equals", nulls, "off"}} {
		if err == nil && s[1] != s[2] {
			err = fmt.Errorf("the session has %s %s, not %s, so Postgres would read a statement's text otherwise than the program's sessions do: take the setting out of DATABASE_URL, the role and the database, or add %[1]s=%[3]s to DATABASE_URL", s[0], s[1], s[2])
		}
	}
	if err == nil { // initdb's casts, below FirstNormalObjectId
		var funcs []int32
		err = c.conn.QueryRow(ctx, "select coalesce(array_agg(distinct castfunc::int), '{}') from pg_cast where oid < 16384 and castfunc <> 0").Scan(&funcs)
		c.casts = map[int]bool{}
		for _, f := range funcs {
			c.casts[int(f)] = true
		}
	}
	if err != nil {
		c.Close(ctx)
		return nil, err
	}
	return c, nil
}

func (c *Checker) Close(ctx context.Context) { c.conn.Close(ctx) }

// Check infers the signature of one literal, whose parameters lie
// where spans says, in order. A fault in the literal is an *Error; any
// other error is a failure to ask the database.
func (c *Checker) Check(ctx context.Context, literal string, spans []Span) (*Statement, error) {
	return c.check(ctx, literal, spans, false)
}

// CheckDiscarding is Check for a call that throws the result's columns
// away, as exists and execute do: they are not typed, so they need no
// Kogo type, and the statement has none.
func (c *Checker) CheckDiscarding(ctx context.Context, literal string, spans []Span) (*Statement, error) {
	return c.check(ctx, literal, spans, true)
}

func (c *Checker) check(ctx context.Context, literal string, spans []Span, discard bool) (*Statement, error) {
	sql, params, edits, err := rewrite(literal, spans)
	if err != nil {
		return nil, err
	}
	sd, untyped, err := c.prepare(ctx, sql, len(params))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		fault := rejected(pgErr, sql, params, edits)
		// a syntax error at a parameter, or at the $ just after it: a
		// dollar quote's tag reads as one
		if pgErr.Code == "42601" && slices.ContainsFunc(spans, func(s Span) bool {
			return s.Start == fault.Offset || s.End == fault.Offset && strings.HasPrefix(literal[s.End:], "$")
		}) {
			fault.Message += "; " + dollarText
		} else if quoted.MatchString(pgErr.Message) { // as relation "my$1": a $ inside quotes
			fault.Message += "; Kogo reads a $name inside quotes as a parameter: " + dollarText
		}
		return nil, fault
	} else if err != nil {
		return nil, err
	}
	query := parseTree(c.tree) // before a catalog query replaces it
	if query.tag != "QUERY" {
		// A literal of no statement has no tree either: told from a
		// lost tree by one statement that has one.
		c.tree = ""
		if _, err := c.conn.PgConn().Prepare(ctx, "", "select", nil); err == nil && c.tree != "" {
			return nil, &Error{0, "sql-empty", "this literal holds no statement: write the one to run, or remove the call"}
		}
		return nil, errors.New("Postgres sent no parse tree for the statement, so what can be null is unknown: " +
			"connect to it directly, since a pooler can drop the session's debug_print_parse and client_min_messages")
	}
	// A parameter is one only where Postgres reads one: a $name inside
	// a quoted string, a name or a comment is rewritten too, and one
	// beside a real parameter of its number would hide behind it. The
	// tree gives each parameter's place, but for one under a cast in
	// the function form, which takes the cast's, and one in an
	// expression that group by, order by, distinct on or a window
	// repeats, which Postgres drops; each of those is asked (read).
	at := map[int]int{}
	query.params(at)
	for i, e := range edits {
		if at[e.at] == e.n {
			continue
		}
		if read, err := c.read(ctx, sql, e); err != nil {
			return nil, err
		} else if !read {
			return nil, &Error{spans[i].Start, "sql-parameter-syntax", fmt.Sprintf(
				"Postgres does not see %s as a parameter: it is inside a quoted string, a name or a comment; %s",
				literal[spans[i].Start:spans[i].End], dollarText)}
		}
	}
	if untyped != nil {
		return nil, rejected(untyped, sql, params, edits)
	}
	for i := range params {
		params[i].Type, err = c.typeOf(ctx, sd.ParamOIDs[i])
		row, field := params[i].Type.Name, noField{}
		switch {
		case errors.As(err, &field):
			row = field.name
		case err == noKogoType("record"):
			row = "record"
		case err != nil:
			return nil, unmapped(err, params[i].Offset, "parameter "+spelling(params[i]))
		case params[i].Type.Fields == nil:
			continue
		}
		return nil, &Error{params[i].Offset, "sql-unmapped-type", fmt.Sprintf(
			"parameter %s has the composite type %s, which a parameter cannot have: pass each field as a parameter of its own",
			spelling(params[i]), row)}
	}
	st := &Statement{SQL: sql, Params: params}
	if query.num("commandType") == 6 { // CMD_UTILITY: its tree lists no table
		st.Utility = query.field("utilityStmt").tag
	}
	if st.Tables, err = c.tables(ctx, query); err != nil {
		return nil, err
	}
	if err = c.nulls(ctx, st, query, edits); err != nil {
		return nil, err
	}
	if discard {
		return st, nil
	}
	exprs := outputs(query)
	if ruled, err := c.ruled(ctx, query); err != nil {
		return nil, err
	} else if ruled {
		exprs = nil // the rule's own returning replaces the statement's
	}
	for i, f := range sd.Fields {
		col := Column{Name: f.Name, Nullable: true}
		if col.Type, err = c.typeOf(ctx, f.DataTypeOID); err != nil {
			return nil, unmapped(err, 0, fmt.Sprintf("column %q", f.Name))
		}
		oid := f.DataTypeOID // a domain's is its base type's, where the tree names the domain
		if len(exprs) == len(sd.Fields) && exprs[i].tag == "VAR" {
			oid = uint32(exprs[i].num("vartype"))
			if _, err = c.typeOf(ctx, oid); err != nil {
				return nil, err
			}
		}
		col.Postgres = c.names[oid]
		whole := false // a table's whole row, whose fields are NOT NULL as its columns are
		if len(exprs) == len(sd.Fields) {
			var notNull, inner bool
			if notNull, whole, err = c.notNull(ctx, query, exprs[i], false, false); err == nil && !notNull {
				inner, _, err = c.notNull(ctx, query, exprs[i], false, true)
			}
			if err != nil {
				return nil, err
			}
			col.Nullable, col.Joined = !notNull, inner
			_, _, _, col.Joins, _, _ = c.source(query, exprs[i])
		}
		if !whole {
			col.Type = loose(col.Type)
		}
		// "?column?" is Postgres's name for an unnamed column, not an override.
		if n := len(col.Name) - 1; n > 0 && (col.Name[n] == '!' || col.Name[n] == '?') && col.Name != "?column?" {
			// A rule that finds more columns never null refuses more of these: count them in the port (decisions.md, DEV-2153).
			if name := col.Name[:n]; col.Name[n] == '!' && !col.Nullable {
				at := origin(edits, max(exprs[i].num("location"), 0)) // the name follows its expression
				return nil, &Error{at + max(strings.Index(literal[at:], `"`+col.Name+`"`), 0), "sql-needless-assertion", fmt.Sprintf(
					"column %s is never null, so %q asserts nothing, and would hide a null that a later edit lets in: write as %s", name, col.Name, name)}
			}
			col.Name, col.Nullable = col.Name[:n], col.Name[n] == '?'
			col.Joined = col.Joined && !col.Nullable // "name?": the author's "may be null", not the join's
		}
		st.Columns = append(st.Columns, col)
	}
	return st, c.wrap(ctx, st, query, sd)
}

// wrap makes the SQL that a read sends: the author's statement, never
// edited, under a select of its columns by the names Postgres gave
// them, so that a row is read by name even where the database served
// orders its columns otherwise than the one checked (a column dropped
// and added again) or has one more. A select is wrapped as a subquery,
// which Postgres plans as the statement alone; any other statement, as
// a with, the one place Postgres takes insert, update, delete and
// merge. The wrap is prepared too, so that what is checked is what is
// sent. Postgres takes a with that writes only at the top level, so a
// read whose own with writes is refused, and so is a write to a table
// whose rule Postgres takes in no with. A column of a composite type
// is sent as its fields (add).
func (c *Checker) wrap(ctx context.Context, st *Statement, query *node, sd *pgconn.StatementDescription) error {
	if query.field("hasModifyingCTE").text() == "true" {
		return &Error{0, "sql-writing-with", "a statement that reads rows into R cannot have a with that writes, " +
			"since Kogo wraps it to read its columns by name and Postgres takes such a with only at the top level: " +
			"move the writing with into a statement of its own, run before this one"}
	}
	if st.Utility != "" || len(sd.Fields) == 0 {
		return nil
	}
	var w wrapped
	seen := map[string]bool{}
	for i, f := range sd.Fields {
		if seen[f.Name] {
			return &Error{0, "sql-duplicate-column", fmt.Sprintf(
				"two columns are named %s, and Kogo reads a column by its name: name each once with as, as in b.id as business_id", f.Name)}
		}
		seen[f.Name] = true
		w.add(pgx.Identifier{f.Name}.Sanitize(), f.Name, f.DataTypeOID, st.Columns[i].Type)
	}
	cols, body := strings.Join(w.names, ", "), st.SQL
	// Postgres's own end of the statement drops a trailing ; (0 is the
	// end), and the newline ends a -- comment the statement ends with.
	if n := query.num("stmt_len"); n > 0 {
		body = body[:query.num("stmt_location")+n]
	}
	sql := "select " + cols + " from (" + body + "\n) _"
	if query.num("commandType") != cmdSelect {
		sql = "with _ as (" + body + "\n) select " + cols + " from _"
	}
	wd, err := c.conn.PgConn().Prepare(ctx, "", sql, sd.ParamOIDs)
	// The statement prepared as written, so a feature Postgres refuses
	// in the wrap is one a with lacks: a rule of the table written.
	if pgErr := (*pgconn.PgError)(nil); errors.As(err, &pgErr) && pgErr.Code == "0A000" && query.num("commandType") != cmdSelect {
		return &Error{0, "sql-rule-with", fmt.Sprintf("Postgres refused the statement as Kogo sends it, under a with to read its columns by name: %s. "+
			"Run the write under tx.execute, and read the rows it wrote with a select of their own after it, "+
			"or make the table's do also rule an after trigger, which a with takes", pgErr.Message)}
	}
	if err != nil {
		return &Error{0, "sql-wrap", fmt.Sprintf("Postgres refused the statement as Kogo sends it, %s: %v", sql, err)}
	}
	if len(wd.Fields) != len(w.want) {
		return &Error{0, "sql-wrap", fmt.Sprintf("the statement as Kogo sends it, %s, describes %d columns, and Kogo reads %d", sql, len(wd.Fields), len(w.want))}
	}
	for i, f := range wd.Fields {
		if f.Name != w.want[i] || w.oids[i] != 0 && f.DataTypeOID != w.oids[i] {
			return &Error{0, "sql-wrap", fmt.Sprintf("the statement as Kogo sends it, %s, does not describe column %d as the statement does, %s", sql, i+1, w.want[i])}
		}
	}
	st.SQL = sql
	return nil
}

// A wrapped is what the wrap selects, names, the name Postgres gives
// each, want, and its type where the statement says it, oids.
type wrapped struct {
	names, want []string
	oids        []uint32
}

// add adds ref, a column or a field of the type t, of Postgres's type
// oid where it is a column: itself, or for a composite type whether it
// is null, as a whole and never field by field, and then each of its
// fields by name. So no value of a composite type is sent, whose
// fields come in the type's order as the database served has it, and
// the driver need not know the type.
func (w *wrapped) add(ref, name string, oid uint32, t Type) {
	if t.Fields == nil {
		w.names, w.want, w.oids = append(w.names, ref), append(w.want, name), append(w.oids, oid)
		return
	}
	w.names, w.want, w.oids = append(w.names, "("+ref+") is not distinct from null"), append(w.want, "?column?"), append(w.oids, 0)
	for _, f := range t.Fields {
		w.add("("+ref+")."+pgx.Identifier{f.Name}.Sanitize(), f.Name, 0, f.Type)
	}
}

// ruled reports whether an insert, update or delete is done instead by
// a rule of its table, whose returning, if any, replaces the
// statement's: the tree Postgres logs is the statement before its
// rules are applied. Postgres numbers commands and rules alike.
func (c *Checker) ruled(ctx context.Context, query *node) (bool, error) {
	cmd, rtable, no := query.num("commandType"), query.field("rtable").items(), query.num("resultRelation")
	if cmd <= cmdSelect || cmd > cmdDelete || no < 1 || no > len(rtable) {
		return false, nil
	}
	var ruled bool
	err := c.conn.QueryRow(ctx, `select exists (select from pg_rewrite
		where ev_class = $1 and ev_type = $2::"char" and is_instead)`, uint32(rtable[no-1].num("relid")), strconv.Itoa(cmd)).Scan(&ruled)
	return ruled, err
}

// tables gives the tables and views the tree lists, with what the
// statement needs of each: Postgres's own answer, read and not worked
// out. A function the statement calls is not in the tree, so what it
// writes is not here, nor is nextval's sequence.
func (c *Checker) tables(ctx context.Context, query *node) ([]Table, error) {
	seen, out := map[int]int{}, []Table(nil)
	query.perms(seen)
	for oid, perms := range seen {
		t := Table{Reads: perms&2 != 0}
		if err := c.conn.QueryRow(ctx, `select $1::oid::regclass::text, array(select distinct a.attname::text from pg_index i
			join pg_attribute a on a.attrelid = i.indrelid and a.attnum = i.indkey[0]
			where i.indrelid = $1 and i.indisunique and i.indisvalid and i.indpred is null and i.indnkeyatts = 1 order by 1)`, uint32(oid)).Scan(&t.Name, &t.Unique); err != nil {
			return nil, err
		}
		for _, n := range needs {
			if perms&n.bit != 0 {
				t.Needs = append(t.Needs, n.name)
			}
		}
		if len(t.Needs) > 0 {
			if err := c.policies(ctx, uint32(oid), &t); err != nil {
				return nil, err
			}
		}
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b Table) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// policies reads a table's row security and its policies, by name.
func (c *Checker) policies(ctx context.Context, oid uint32, t *Table) error {
	if err := c.conn.QueryRow(ctx, `select relrowsecurity from pg_class where oid = $1`, oid).Scan(&t.RowSecurity); err != nil {
		return err
	}
	rows, err := c.conn.Query(ctx, `select p.polname::text, p.polcmd::text,
		array(select r.rolname::text from pg_roles r where r.oid = any(p.polroles) order by 1)
		from pg_policy p where p.polrelid = $1 order by 1`, oid)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var p Policy
		if err := rows.Scan(&p.Name, &p.For, &p.To); err != nil {
			return err
		}
		t.Policies = append(t.Policies, p)
	}
	return rows.Err()
}

// prepare asks Postgres to prepare a statement of n parameters.
// Postgres cannot type a parameter it does not see, as one inside a
// quoted string, so each one it cannot type is declared text and the
// statement prepared again, for the parse tree to tell an unseen
// parameter from an untyped one. Postgres raises that refusal only
// once the rest of the statement is sound, so a later refusal is due
// to the declared type and the parameter was seen. untyped is the
// first such refusal, to report when the parameter was seen.
func (c *Checker) prepare(ctx context.Context, sql string, n int) (
	sd *pgconn.StatementDescription, untyped *pgconn.PgError, err error) {
	oids := make([]uint32, n) // 0: Postgres infers the type
	for {
		c.tree = ""
		sd, err = c.conn.PgConn().Prepare(ctx, "", sql, oids)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) {
			return sd, untyped, err
		}
		k := 0
		if pgErr.Code == "42P18" { // indeterminate datatype
			k, _ = strconv.Atoi(strings.TrimPrefix(numbered.FindString(pgErr.Message), "$"))
		}
		if k < 1 || k > n || oids[k-1] != 0 {
			if untyped != nil {
				pgErr = untyped
			}
			return nil, nil, pgErr
		}
		if untyped == nil {
			untyped = pgErr
		}
		oids[k-1] = 25 // text
	}
}

// read says whether Postgres reads a parameter at edit e, by preparing
// sql with a letter put after it. Where it is a parameter that is
// trailing junk, a syntax error at the parameter's own place; inside a
// string, a name or a comment it is one more letter of the text. The
// letter is a hex digit, which no U& string takes for its escape and
// which leaves an escape that began there one.
func (c *Checker) read(ctx context.Context, sql string, e edit) (bool, error) {
	end := e.at + len("$"+strconv.Itoa(e.n))
	_, err := c.conn.PgConn().Prepare(ctx, "", sql[:end]+"a"+sql[end:], nil)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "42601" && int(pgErr.Position) == utf8.RuneCountInString(sql[:e.at])+1, nil
	}
	return false, err
}

func spelling(p Param) string {
	if strings.IndexFunc(p.Source, func(r rune) bool { return r > 127 || !isNameByte(byte(r)) }) < 0 {
		return "$" + p.Source
	}
	return "${" + p.Source + "}"
}

var numbered = regexp.MustCompile(`\$\d+`)

// quoted is a numbered parameter inside a name Postgres quotes.
var quoted = regexp.MustCompile(`"[^"]*\$\d+[^"]*"`)

// rejected turns Postgres's refusal into an Error at the place it
// names, with the parameters spelt as the literal spells them.
func rejected(e *pgconn.PgError, sql string, params []Param, edits []edit) *Error {
	msg := e.Message
	for _, more := range []string{e.Detail, e.Hint} {
		if more != "" {
			msg = strings.TrimSuffix(msg, ".") + ". " + more
		}
	}
	code := "sql-rejected"
	// indeterminate or inconsistent datatype: Postgres says the second
	// of `$x is null or id = $x`, where it types $x before it is cast
	if e.Code == "42P18" || e.Code == "42P08" {
		code, msg = "sql-untyped-parameter", msg+": write a cast after it, as in $name::boolean"
	} else if e.Code == "42P01" && strings.HasPrefix(e.Message, "relation ") { // undefined_table, not a missing FROM entry
		msg += ": spell it as the schema does, or migrate the database DATABASE_URL names, which may not have it yet"
	}
	at, chars := 0, 0 // Position counts characters from 1; 0 means Postgres gave none
	for i := range sql {
		if chars++; chars == int(e.Position) {
			at = origin(edits, i)
		}
	}
	if int(e.Position) == chars+1 { // just past the end, as for "at end of input"
		at = origin(edits, len(sql))
	}
	msg = numbered.ReplaceAllStringFunc(msg, func(s string) string {
		n, _ := strconv.Atoi(s[1:])
		if n < 1 || n > len(params) {
			return s
		}
		if e.Position == 0 {
			at = params[n-1].Offset
		}
		return spelling(params[n-1])
	})
	return &Error{at, code, fmt.Sprintf("%s (Postgres %s)", msg, e.Code)}
}

var scalars = map[string]string{
	"bool": "Boolean", "int4": "Int", "int8": "Long", "float8": "Double", "float4": "Double", "numeric": "Decimal",
	"text": "String", "citext": "String", "varchar": "String", "bpchar": "String", "uuid": "Uuid",
	"timestamptz": "Instant", "date": "LocalDate", "time": "LocalTime", "interval": "Duration",
	"bytea": "ByteArray",
}

// noKogoType is the name of a Postgres type outside section 10.4.
type noKogoType string

func (n noKogoType) Error() string { return string(n) }

// noField is a composite type with a field, at any depth, outside
// section 10.4: its name, and why, as "whose field f has the Postgres
// type jsonb".
type noField struct{ name, why string }

func (n noField) Error() string { return n.name + ", " + n.why }

func unmapped(err error, offset int, what string) error {
	var pgType noKogoType
	var field noField
	if errors.As(err, &field) {
		return &Error{offset, "sql-unmapped-type", fmt.Sprintf(
			"%s has the Postgres type %s, which has no Kogo type: select its fields as columns, casting that one to a type of spec.md section 10.4",
			what, field)}
	}
	if !errors.As(err, &pgType) {
		return err
	}
	if pgType == "record" {
		return &Error{offset, "sql-unmapped-type", fmt.Sprintf(
			"%s is a row of the anonymous type record, as the whole row of a subquery or a CTE is: select from a table, or name the columns",
			what)}
	}
	return &Error{offset, "sql-unmapped-type", fmt.Sprintf(
		"%s has the Postgres type %s, which has no Kogo type: cast it in the statement to a type of spec.md section 10.4",
		what, string(pgType))}
}

// typeOf maps a Postgres type, asking the catalog what the type is:
// a domain maps as its base type, an array as a list of its element
// and a composite type by its fields.
func (c *Checker) typeOf(ctx context.Context, oid uint32) (Type, error) {
	if t, ok := c.types[oid]; ok {
		return t, nil
	}
	var name, kind, category, display string
	var base, elem, relid uint32
	var shipped, citext bool
	err := c.conn.QueryRow(ctx, `select typname, typtype::text, typcategory::text, typbasetype, typelem, typrelid,
		format_type(oid, null), oid < 16384 and typnamespace = 'pg_catalog'::regnamespace,
		exists (select from pg_depend d join pg_extension e on e.oid = d.refobjid
			where d.classid = 'pg_type'::regclass and d.objid = $1 and d.deptype = 'e' and e.extname = 'citext')
		from pg_type where oid = $1`, oid).Scan(&name, &kind, &category, &base, &elem, &relid, &display, &shipped, &citext)
	if err != nil {
		return Type{}, err
	}
	var t Type
	switch {
	case kind == "d":
		t, err = c.typeOf(ctx, base)
	case category == "A":
		t, err = c.typeOf(ctx, elem)
		if t.List { // an array of a domain over an array: a list of lists
			err = noKogoType(display)
		}
		t.List = true
		// An array of rows, a list of data classes, is not yet mapped,
		// and is named as itself, not as its element.
		var field noField
		if err == nil && t.Fields != nil || errors.As(err, &field) {
			err = noKogoType(display)
		}
	case kind == "c":
		t, err = c.composite(ctx, relid, display)
	case kind == "e":
		t = Type{Name: pascal(name), Enum: true}
		err = c.conn.QueryRow(ctx, `select array_agg(enumlabel::text order by enumsortorder) from pg_enum
			where enumtypid = $1`, oid).Scan(&t.Labels)
	case scalars[name] != "" && (shipped || name == "citext" && citext):
		// a scalar by its name, where the name is Postgres's own or
		// the citext extension's, not a type of the schema's so named
		t = Type{Name: scalars[name]}
	default:
		err = noKogoType(display)
	}
	if err != nil {
		return Type{}, err
	}
	// The driver knows the arrays of pg_catalog that initdb makes,
	// whose oids are below 16384, its FirstNormalObjectId; it reads any
	// other, an array of a domain, a domain over an array, or one of
	// information_schema's domains, once told of it by name.
	if t.Array = ""; t.List && !shipped {
		t.Array = display
	}
	c.types[oid], c.names[oid] = t, display
	return t, nil
}

// composite reads the fields of a composite type, whose relation is
// relid: a table's row type, whose fields are NOT NULL where its
// columns are, or one made with create type, which Postgres cannot
// declare NOT NULL. A whole row may be a child table's, so a NOT NULL
// that is NO INHERIT does not hold for its field. A field's own fields may all be null, since no
// table's constraint covers a value stored in a field.
func (c *Checker) composite(ctx context.Context, relid uint32, display string) (Type, error) {
	rows, _ := c.conn.Query(ctx, `select a.attname::text, a.atttypid, `+validNotNull("true")+` from pg_attribute a
		where a.attrelid = $1 and a.attnum > 0 and not a.attisdropped order by a.attnum`, relid)
	type attribute struct {
		Name    string
		OID     uint32
		NotNull bool
	}
	attrs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[attribute])
	if err != nil {
		return Type{}, err
	}
	if len(attrs) == 0 { // no data class has no properties
		return Type{}, noKogoType(display)
	}
	t := Type{Name: display, Fields: []Column{}}
	for _, a := range attrs {
		ft, err := c.typeOf(ctx, a.OID)
		var pgType noKogoType
		var field noField
		if errors.As(err, &pgType) || errors.As(err, &field) {
			return Type{}, noField{display, fmt.Sprintf("whose field %s has the Postgres type %s", a.Name, err)}
		} else if err != nil {
			return Type{}, err
		}
		t.Fields = append(t.Fields, Column{Name: a.Name, Type: loose(ft), Nullable: !a.NotNull})
	}
	return t, nil
}

// loose gives t with every field of a composite type, at any depth,
// nullable: the fields of any value but a table's whole row.
func loose(t Type) Type {
	if t.Fields == nil {
		return t
	}
	fields := make([]Column, len(t.Fields))
	for i, f := range t.Fields {
		fields[i] = Column{Name: f.Name, Type: loose(f.Type), Nullable: true}
	}
	t.Fields = fields
	return t
}

// pascal turns snake_case into PascalCase.
func pascal(s string) string {
	var b strings.Builder
	for _, part := range strings.Split(s, "_") {
		if part != "" {
			b.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
	}
	return b.String()
}

// validNotNull is whether the column of pg_attribute a has a validated
// NOT NULL constraint that holds where inherited says, a SQL boolean
// that is whether the reference reads child tables too. Postgres 18
// also sets attnotnull for one NOT VALID, and for one NO INHERIT,
// which a child's rows need not keep, and for a foreign table's
// column, which it does not enforce: none holds where the table, or a
// child it reads, is foreign.
func validNotNull(inherited string) string {
	return `a.attnotnull and not exists (
	select from pg_constraint k
	where k.conrelid = a.attrelid and k.contype = 'n' and k.conkey = array[a.attnum]
		and (not k.convalidated or k.connoinherit and ` + inherited + `)) and not exists (
	with recursive t(oid) as (select a.attrelid
		union select i.inhrelid from pg_inherits i join t on i.inhparent = t.oid and ` + inherited + `)
	select from t join pg_class r using (oid) where r.relkind = 'f')`
}

// columnNotNull reports whether a table's column has a validated NOT
// NULL constraint, for a reference that reads its child tables too
// where inherited says, as all but `only` do.
func (c *Checker) columnNotNull(ctx context.Context, table, column int, inherited bool) (bool, error) {
	key := columnKey{table, column, inherited}
	if v, ok := c.columns[key]; ok {
		return v, nil
	}
	var v bool
	err := c.conn.QueryRow(ctx, `select `+validNotNull("$3")+` from pg_attribute a
		where a.attrelid = $1 and a.attnum = $2`, uint32(table), int16(column), inherited).Scan(&v)
	if err != nil {
		return false, err
	}
	c.columns[key] = v
	return v, nil
}
