package test

// A SKETCH, never merged (DEV-1622): the runner says what a write
// left in a committing test's copy. Two forms of saying it, wrote
// (form 1) and written with arranged (form 2), over three ways of
// finding it, each a finder below: a snapshot kept in the copy
// (snapshot), a record of each write kept as it happens (record), and
// what Postgres keeps of a row's writer (versions). KOGO_FIND names
// the one a run uses, or "all", which runs the three round each use,
// times each and says where they differ. KOGO_FIND_LOG names a file
// the times go to. wrote_test.go holds what each finder sees and
// does not.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// Unlisted names what no list holds, a table as "session" or a column
// as "session.seen_at": the test main sets it before test.Run, as it does
// Template. A generated column is in no list without being named: the
// row's other columns decide it.
var Unlisted []string

// A listed is a table whose rows a list may hold: its name as a line
// writes it, its primary key's columns, none where it has no key, and
// the columns no list holds.
type listed struct {
	id     int
	schema string
	name   string
	label  string
	key    []string
	omit   []string
}

// A change is a row that came, went or changed: its table, and the
// row before and after as Postgres writes it in JSON, nil where it
// was not there.
type change struct {
	label    string
	was, now []byte
}

// A finder finds what was written between its mark and its find.
type finder interface {
	name() string
	connects() bool         // whether it reads on a connection of its own
	mark(w *watch)          // from here
	find(w *watch) []change // what changed since the mark, which moves to here
}

// The watch of the committing test at hand: its copy's pool, the
// runner's own connection to the copy, as the role the pool logs in
// as, and the finders in use.
type watch struct {
	ctx      context.Context
	c        *copies
	pool     *pgxpool.Pool
	own      map[string]*pgx.Conn // a finder's own connection, by its name
	finders  []finder
	fresh    bool // the copy is as it was made: no statement of the test's has run
	sentence string
	file     string // where the test is declared (called.go)
	line     int
}

var watching *watch

// The mode of form 2, from KOGO_WRITTEN: "" for off, "held" to fail a
// committing test that ends with a write it has not read, "count" to
// write such a test to KOGO_FIND_LOG and let it pass.
var heldMode = os.Getenv("KOGO_WRITTEN")

func findMode() string {
	if m := os.Getenv("KOGO_FIND"); m != "" {
		return m
	}
	return "record"
}

// recording says whether the run's copies carry the record's triggers.
func recording() bool { return findMode() == "record" || findMode() == "all" }

func newWatch(ctx context.Context, c *copies, pool *pgxpool.Pool, sentence string) *watch {
	w := &watch{ctx: ctx, c: c, pool: pool, sentence: sentence, own: map[string]*pgx.Conn{}}
	switch findMode() {
	case "snapshot":
		w.finders = []finder{&snapshot{}}
	case "versions":
		w.finders = []finder{&versions{}}
	case "all":
		w.finders = []finder{&record{}, &versions{}, &snapshot{}}
	case "none": // a run with no triggers, for a figure to set the others beside
	default:
		w.finders = []finder{&record{}}
	}
	// Form 2 reads from the test's start: the record's mark is the
	// empty log, and the others take theirs now.
	if heldMode != "" {
		w.fresh = true
		w.markAll("start")
		w.fresh = false
	}
	return w
}

func (w *watch) close() {
	for _, conn := range w.own {
		conn.Close(w.ctx)
	}
}

// conn is a finder's own connection to the copy, made at its first
// use: as the role the pool logs in as, where a test's Db may act as
// another that the pool's connections take (set role), so that a
// policy on the acting role hides no row from it.
func (w *watch) conn(finder string) *pgx.Conn {
	if w.own[finder] == nil {
		start := time.Now()
		conn, err := pgx.ConnectConfig(w.ctx, w.pool.Config().ConnConfig)
		if err != nil {
			panic(fmt.Sprintf("the runner could not connect to the test's copy to read what was written: %v", err))
		}
		w.own[finder] = conn
		spent(finder, "connect", time.Since(start), w.sentence)
	}
	return w.own[finder]
}

func (w *watch) markAll(use string) {
	for _, f := range w.finders {
		if f.connects() {
			w.conn(f.name()) // timed apart
		}
		start := time.Now()
		f.mark(w)
		spent(f.name(), use+" mark", time.Since(start), w.sentence)
	}
}

// findAll gives what the first finder found, and says where another
// found otherwise.
func (w *watch) findAll(use string) kogo.List[string] {
	var first kogo.List[string]
	for i, f := range w.finders {
		if f.connects() {
			w.conn(f.name())
		}
		start := time.Now()
		lines := lines(f.find(w))
		spent(f.name(), use+" find", time.Since(start), w.sentence)
		if i == 0 {
			first = lines
		} else if !slices.Equal(first, lines) {
			spent(f.name(), "DIFFERS from "+w.finders[0].name()+": "+strings.Join(lines, " | ")+" <> "+strings.Join(first, " | "), 0, w.sentence)
		}
	}
	return first
}

func current(what string) *watch {
	if watching == nil {
		panic(what + " reads what a committing test left in its copy: call it in a committing test")
	}
	return watching
}

// Wrote is wrote(db) { act } (form 1): what act left in the test's
// copy, a line each.
func Wrote(db kogo.Db, act func() rt.Unit) kogo.List[string] {
	w := current("wrote")
	w.markAll("wrote")
	act()
	return w.findAll("wrote")
}

// Arranged is arranged() (form 2): the test's set-up ends here, and
// what it wrote is in no list.
func Arranged() rt.Unit {
	current("arranged").markAll("arranged")
	return rt.Unit{}
}

// Written is written() (form 2): what the test left since its start,
// its arranged() or the written() before, a line each.
func Written() kogo.List[string] {
	return current("written").findAll("written")
}

// unsaid is the end of a committing test in form 2: what it left and
// did not read.
func (w *watch) unsaid() kogo.List[string] {
	return w.findAll("end")
}

// spent writes a time to KOGO_FIND_LOG.
func spent(finder, what string, d time.Duration, sentence string) {
	name := os.Getenv("KOGO_FIND_LOG")
	if name == "" {
		return
	}
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s\t%s\t%d\t%s\n", finder, what, d.Microseconds(), sentence)
}

// Nanos and Spent are the sketch's stopwatch, for a helper written in
// Kogo to be timed beside the runner's: nanos() is a clock's reading
// and spent(what, nanos) writes a time to KOGO_FIND_LOG.
func Nanos() int64 { return time.Now().UnixNano() }
func Spent(what string, nanos int64) rt.Unit {
	sentence := ""
	if watching != nil {
		sentence = watching.sentence
	}
	spent(what, "use", time.Duration(nanos), sentence)
	return rt.Unit{}
}

// lines writes changes as a test reads them: "parcel.status =
// withdrawn" for a column of a row that was there and changed, with
// its new value, cut at 40 characters; "+ parcel_dispatch" for a row
// that came and "- pallet" for one that went. Changed columns first, by
// table, column and value, then the rows that came, then those that
// went, each by table.
func lines(changes []change) kogo.List[string] {
	var changed, came, went []string
	for _, c := range changes {
		switch {
		case c.was == nil && c.now == nil:
		case c.was == nil:
			came = append(came, "+ "+c.label)
		case c.now == nil:
			went = append(went, "- "+c.label)
		default:
			was, now := cells(c.was), cells(c.now)
			for column, value := range now {
				if old, ok := was[column]; !ok || old != value {
					changed = append(changed, c.label+"."+column+" = "+shown(value))
				}
			}
		}
	}
	sort.Strings(changed)
	sort.Strings(came)
	sort.Strings(went)
	out := kogo.List[string]{}
	out = append(out, changed...)
	out = append(out, came...)
	return append(out, went...)
}

// cells reads a row Postgres wrote as JSON: each column's value as
// text, a string bare and any other value as Postgres wrote it.
func cells(row []byte) map[string]string {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(row, &raw); err != nil {
		panic(fmt.Sprintf("a row the runner read is not JSON: %v", err))
	}
	out := make(map[string]string, len(raw))
	for column, value := range raw {
		if len(value) > 0 && value[0] == '"' {
			var s string
			json.Unmarshal(value, &s)
			out[column] = s
		} else {
			out[column] = string(value)
		}
	}
	return out
}

func shown(value string) string {
	if utf8.RuneCountInString(value) <= 40 {
		return value
	}
	return string([]rune(value)[:40]) + "…"
}

// tables reads the copy's ordinary tables, once a run: every table of
// a schema that is not Postgres's own or the record's, but those
// Unlisted names. A table's label is its name, or schema.name where
// two schemas have a table of the name.
func (c *copies) tables(ctx context.Context, conn *pgx.Conn) []listed {
	if c.listed != nil {
		return c.listed
	}
	rows, err := conn.Query(ctx, `
		select n.nspname::text, c.relname::text,
			coalesce((select array_agg(a.attname::text order by k.ord)
				from pg_index i, unnest(i.indkey) with ordinality k(attnum, ord), pg_attribute a
				where i.indrelid = c.oid and i.indisprimary and a.attrelid = c.oid and a.attnum = k.attnum), '{}'),
			array(select a.attname::text from pg_attribute a
				where a.attrelid = c.oid and a.attgenerated <> '' and not a.attisdropped)
		from pg_class c join pg_namespace n on n.oid = c.relnamespace
		where c.relkind = 'r' and c.relpersistence <> 't'
			and n.nspname not in ('pg_catalog', 'information_schema', 'kogo_test') and n.nspname !~ '^pg_'
		order by 1, 2`)
	if err != nil {
		panic(err)
	}
	defer rows.Close()
	names := map[string]int{}
	c.listed = []listed{}
	for rows.Next() {
		var t listed
		if err := rows.Scan(&t.schema, &t.name, &t.key, &t.omit); err != nil {
			panic(err)
		}
		if slices.Contains(Unlisted, t.name) {
			continue
		}
		for _, u := range Unlisted {
			if table, column, ok := strings.Cut(u, "."); ok && table == t.name {
				t.omit = append(t.omit, column)
			}
		}
		names[t.name]++
		t.id = len(c.listed) + 1
		c.listed = append(c.listed, t)
	}
	if err := rows.Err(); err != nil {
		panic(err)
	}
	for i, t := range c.listed {
		c.listed[i].label = t.name
		if names[t.name] > 1 {
			c.listed[i].label = t.schema + "." + t.name
		}
	}
	return c.listed
}

// every is a statement that gives, of every listed table, each row
// that where keeps: its table's label, its key and the row less the
// columns no list holds, with extra after them. A row with no primary
// key is its own key.
func every(tables []listed, where, extra string) string {
	var b strings.Builder
	for i, t := range tables {
		if i > 0 {
			b.WriteString("\nunion all ")
		}
		row := "to_jsonb(r)"
		if len(t.omit) > 0 {
			row += " - " + literal("{"+strings.Join(t.omit, ",")+"}") + "::text[]"
		}
		key := row
		if len(t.key) > 0 {
			columns := make([]string, len(t.key))
			for j, k := range t.key {
				columns[j] = "r." + quote(k)
			}
			key = "jsonb_build_array(" + strings.Join(columns, ", ") + ")"
		}
		fmt.Fprintf(&b, "select %s::text, %s, %s%s from %s.%s r%s", literal(t.label), key, row, extra, quote(t.schema), quote(t.name), where)
	}
	return b.String()
}

func literal(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func collect(rows pgx.Rows, err error) []change {
	if err != nil {
		panic(fmt.Sprintf("the runner could not read what was written: %v", err))
	}
	defer rows.Close()
	var out []change
	for rows.Next() {
		var c change
		if err := rows.Scan(&c.label, &c.was, &c.now); err != nil {
			panic(err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		panic(fmt.Sprintf("the runner could not read what was written: %v", err))
	}
	return out
}

// ---- The snapshot: every row, kept in a temporary table of the
// runner's connection at the mark, and compared with every row at the
// find, in SQL, so that only the rows that differ come back. It reads
// every cell twice a use, as a helper written in Kogo would, but carries none
// of them to the test.

type snapshot struct{ made bool }

func (*snapshot) name() string   { return "snapshot" }
func (*snapshot) connects() bool { return true }

func (s *snapshot) mark(w *watch) {
	conn := w.conn("snapshot")
	all := every(w.c.tables(w.ctx, conn), "", "")
	var err error
	if !s.made {
		_, err = conn.Exec(w.ctx, "create temp table kogo_before (label, k, j) as "+all)
		s.made = true
	} else {
		_, err = conn.Exec(w.ctx, "truncate kogo_before; insert into kogo_before "+all)
	}
	if err != nil {
		panic(fmt.Sprintf("the runner could not keep the rows as they were: %v", err))
	}
}

func (s *snapshot) find(w *watch) []change {
	if !s.made {
		s.mark(w)
		return nil
	}
	conn := w.conn("snapshot")
	all := every(w.c.tables(w.ctx, conn), "", "")
	found := collect(conn.Query(w.ctx, `select coalesce(b.label, a.label), b.j::text, a.j::text
		from kogo_before b full join (`+all+`) a (label, k, j) on a.label = b.label and a.k = b.k
		where b.j is distinct from a.j`))
	if heldMode != "" { // form 2 reads on from here
		s.mark(w)
	}
	return found
}

// ---- The record: a trigger on every listed table writes each row's
// before and after to a log in the copy as the write is made
// (copies.record installs them once a run, in a template of its own).
// A use reads the log past its mark and folds each row's writes to
// the first before and the last after. It costs what was written, not
// what the database holds, and reads through the test's own pool.

type record struct{ n int64 }

func (*record) name() string   { return "record" }
func (*record) connects() bool { return false }

func (r *record) mark(w *watch) {
	if w.fresh { // a copy's log is empty
		return
	}
	if err := w.pool.QueryRow(w.ctx, "select coalesce(max(n), 0) from kogo_test.log").Scan(&r.n); err != nil {
		panic(fmt.Sprintf("the runner could not read its record of the test's writes: %v", err))
	}
}

// folded gives each row written past $1: by its table and key, the
// row before its first write and after its last. An update that moves
// the key is a row gone and a row come.
const folded = `
	with e as (` + folding + `
				and not exists (select from unnest($3::int8[], $4::int8[]) x (lo, hi) where l.n > x.lo and l.n <= x.hi)),` + netted

// foldedCall is folded over the rows one call's transactions wrote,
// by its tag (called.go).
const foldedCall = `
	with e as (` + folding + `
				and l.call = $3),` + netted

const folding = `
		select l.n, t.label, t.omit, v.k, v.was, v.now
		from kogo_test.log l join kogo_test.tables t on t.id = l.tbl,
			lateral (select
				case when l.was is null then null when cardinality(t.key) = 0 then l.was
					else (select jsonb_agg(l.was -> c order by o) from unnest(t.key) with ordinality u (c, o)) end as ko,
				case when l.now is null then null when cardinality(t.key) = 0 then l.now
					else (select jsonb_agg(l.now -> c order by o) from unnest(t.key) with ordinality u (c, o)) end as kn) k,
			lateral (values (1, k.ko, l.was, case when k.kn = k.ko then l.now end),
				(2, k.kn, case when k.kn = k.ko then l.was end, l.now)) v (i, k, was, now)
		where v.k is not null and (v.i = 1 or k.ko is distinct from k.kn)
				and l.n > $1 and l.n <= $2`

const netted = `
	net as (
		select label, omit, k, (array_agg(was order by n))[1] as was, (array_agg(now order by n desc))[1] as now, max(n) as n
		from e group by label, omit, k)
	select label, (was - omit)::text, (now - omit)::text, n from net`

func (r *record) find(w *watch) []change {
	return r.between(w, r.n, 1<<62, nil)
}

// between gives each row written past from and up to to, but in the
// spans left out: the record's fold over a window of its log.
func (r *record) between(w *watch, from, to int64, aside [][2]int64) []change {
	lo, hi := []int64{}, []int64{}
	for _, s := range aside {
		lo, hi = append(lo, s[0]), append(hi, s[1])
	}
	return r.fold(w, folded, from, to, lo, hi)
}

// ofCall gives each row the call tagged tag wrote (called.go).
func (r *record) ofCall(w *watch, tag int64) []change {
	return r.fold(w, foldedCall, 0, 1<<62, tag)
}

func (r *record) fold(w *watch, sql string, args ...any) []change {
	rows, err := w.pool.Query(w.ctx, sql, args...)
	if err != nil {
		panic(fmt.Sprintf("the runner could not read its record of the test's writes: %v", err))
	}
	defer rows.Close()
	var out []change
	for rows.Next() {
		var c change
		var n int64
		if err := rows.Scan(&c.label, &c.was, &c.now, &n); err != nil {
			panic(err)
		}
		r.n = max(r.n, n) // the next find reads on from here
		if string(c.was) != string(c.now) {
			out = append(out, c)
		}
	}
	if err := rows.Err(); err != nil {
		panic(fmt.Sprintf("the runner could not read its record of the test's writes: %v", err))
	}
	return out
}

// install makes the record in a database: the log, the listed tables
// and a trigger on each. The schema is made as the role the pool acts
// as, which owns the copy, and the rest as the role it logs in as,
// which must hold TRIGGER on each listed table.
func (c *copies) install(ctx context.Context, name string) {
	var acting string
	if err := c.pool.QueryRow(ctx, "select current_user").Scan(&acting); err != nil {
		panic(err)
	}
	cc := c.pool.Config().ConnConfig.Copy()
	cc.Database = name
	conn, err := pgx.ConnectConfig(ctx, cc)
	if err != nil {
		panic(fmt.Sprintf("the runner could not connect to its template %s: %v", name, err))
	}
	defer conn.Close(ctx)
	var b strings.Builder
	b.WriteString("set role " + quote(acting) + "; create schema kogo_test; grant all on schema kogo_test to public; reset role;\n")
	b.WriteString(`
		create unlogged table kogo_test.log (n bigint generated always as identity primary key, tbl int not null, was jsonb, now jsonb,
				call int default nullif(current_setting('kogo_test.call', true), '')::int);
			create index on kogo_test.log (call);
		create table kogo_test.tables (id int primary key, label text not null, key text[] not null, omit text[] not null);
		grant select on kogo_test.log, kogo_test.tables to public;
		create function kogo_test.record() returns trigger language plpgsql security definer set search_path = pg_catalog as $$
		begin
			if tg_op = 'INSERT' then
				insert into kogo_test.log (tbl, now) values (tg_argv[0]::int, to_jsonb(new));
			elsif tg_op = 'UPDATE' then
				-- An update that changes no listed column is in no list:
				-- a column written as it was, or one no list holds.
				if to_jsonb(old) - tg_argv[1:] = to_jsonb(new) - tg_argv[1:] then
					return null;
				end if;
				insert into kogo_test.log (tbl, was, now) values (tg_argv[0]::int, to_jsonb(old), to_jsonb(new));
			else
				insert into kogo_test.log (tbl, was) values (tg_argv[0]::int, to_jsonb(old));
			end if;
			return null;
		end $$;
	`)
	for _, t := range c.tables(ctx, conn) {
		fmt.Fprintf(&b, "insert into kogo_test.tables values (%d, %s, %s::text[], %s::text[]);\n", t.id, literal(t.label),
			literal("{"+strings.Join(t.key, ",")+"}"), literal("{"+strings.Join(t.omit, ",")+"}"))
		args := fmt.Sprint(t.id)
		for _, o := range t.omit {
			args += ", " + literal(o)
		}
		fmt.Fprintf(&b, "create trigger kogo_test_record after insert or update or delete on %s.%s for each row execute function kogo_test.record(%s);\n",
			quote(t.schema), quote(t.name), args)
	}
	if _, err := conn.Exec(ctx, b.String()); err != nil {
		panic(fmt.Sprintf("the runner could not install its record of writes in %s: the role the test main's pool logs in as needs TRIGGER on each table (%v)", name, err))
	}
}

// ---- The versions: Postgres keeps, on each version of a row, the
// transaction that made it (xmin) and the one that ended or locked it
// (xmax). The mark opens a transaction at REPEATABLE READ on the
// runner's connection, which goes on seeing the rows as they were.
// The find reads through it the rows a later transaction ended or
// locked, which are the rows as they were, then ends it and reads the
// rows as they are that the mark's snapshot does not see, and pairs
// the two by key. Each read passes over every row's header and takes
// the rows written alone.

type versions struct {
	open bool
	snap string
}

func (*versions) name() string   { return "versions" }
func (*versions) connects() bool { return true }

func (v *versions) mark(w *watch) {
	conn := w.conn("versions")
	sql := "begin isolation level repeatable read read only"
	if v.open {
		sql = "commit; " + sql
	}
	if _, err := conn.Exec(w.ctx, sql); err != nil {
		panic(fmt.Sprintf("the runner could not hold the rows as they were: %v", err))
	}
	if err := conn.QueryRow(w.ctx, "select pg_current_snapshot()::text").Scan(&v.snap); err != nil {
		panic(err)
	}
	v.open = true
}

type versioned struct {
	label, key string
	row        []byte
	fresh      bool
}

func (v *versions) find(w *watch) []change {
	if !v.open {
		v.mark(w)
		return nil
	}
	conn := w.conn("versions")
	tables := w.c.tables(w.ctx, conn)
	read := func(sql string, args ...any) []versioned {
		rows, err := conn.Query(w.ctx, sql, args...)
		if err != nil {
			panic(fmt.Sprintf("the runner could not read what was written: %v", err))
		}
		defer rows.Close()
		var out []versioned
		for rows.Next() {
			var r versioned
			if err := rows.Scan(&r.label, &r.key, &r.row, &r.fresh); err != nil {
				panic(err)
			}
			out = append(out, r)
		}
		if err := rows.Err(); err != nil {
			panic(fmt.Sprintf("the runner could not read what was written: %v", err))
		}
		return out
	}
	// As they were: the rows the mark's snapshot sees that a
	// transaction has since ended or locked.
	before := read(every(tables, " where r.xmax <> 0", ", false"))
	if _, err := conn.Exec(w.ctx, "commit"); err != nil {
		panic(err)
	}
	v.open = false
	// As they are: the rows the mark's snapshot does not see, and
	// those only locked, which the read above took for ended.
	fresh := "not pg_visible_in_snapshot(r.xmin::text::xid8, " + literal(v.snap) + "::pg_snapshot)"
	after := read(every(tables, " where r.xmax <> 0 or "+fresh, ", "+fresh))
	was := map[string][]byte{}
	for _, r := range before {
		was[r.label+" "+r.key] = r.row
	}
	var out []change
	for _, r := range after {
		id := r.label + " " + r.key
		old, had := was[id]
		delete(was, id)
		switch {
		case !r.fresh: // locked, or a write rolled back: the row as it was
		case had:
			if string(old) != string(r.row) {
				out = append(out, change{r.label, old, r.row})
			}
		default:
			out = append(out, change{r.label, nil, r.row})
		}
	}
	for _, r := range before {
		if old, gone := was[r.label+" "+r.key]; gone {
			out = append(out, change{r.label, old, nil})
		}
	}
	if heldMode != "" { // form 2 reads on from here
		v.mark(w)
	}
	return out
}
