package test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
)

// The record of what a committing test's calls wrote (spec/16-tests.md
// 16.7; DEV-1622's sketches, doc/research/dev-1622.md on that branch).
// Once a run the runner copies the template and puts a trigger on
// each listed table of the copy, which writes each row's before and
// after, as JSON, to a log in it; every committing test's copy is made
// from that one. A call's window is the log's newest row before and
// after it (wrote.go), and its list is the log's rows in the window,
// folded to each row's first before and last after.

// Unlisted names what no list holds, a table as "session" or a column
// as "session.seen_at": the test main sets it before test.Run, as it
// does Template. A generated column is in no list without being named:
// the row's other columns decide it.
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

// record makes the run's own template, a copy of Template with the
// record in it, which every committing test's copy is then made from.
// It is named as a copy with the count 0, so that the next run's sweep
// drops one a killed run left.
func (c *copies) record(ctx context.Context, own string) {
	if _, err := c.pool.Exec(ctx, "create database "+quote(own)+" template "+quote(c.template)); err != nil {
		panic(copyRefused(c.template, err))
	}
	var acting string
	if err := c.pool.QueryRow(ctx, "select current_user").Scan(&acting); err != nil {
		panic(err)
	}
	cc := c.pool.Config().ConnConfig.Copy()
	cc.Database = own
	conn, err := pgx.ConnectConfig(ctx, cc)
	if err != nil {
		c.dropCopy(ctx, own)
		panic(fmt.Sprintf("the runner could not connect to its own copy %s of template %s: %v", own, c.template, err))
	}
	defer conn.Close(ctx)
	// The schema is made as the role the pool acts as, which owns the
	// copy, and the rest as the role it logs in as, which must hold
	// TRIGGER on each listed table.
	var b strings.Builder
	b.WriteString("set role " + quote(acting) + "; create schema kogo_test; grant all on schema kogo_test to public; reset role;\n")
	b.WriteString(`
		create unlogged table kogo_test.log (n bigint generated always as identity primary key, tbl int not null, was jsonb, now jsonb);
		create table kogo_test.tables (id int primary key, label text not null, key text[] not null, omit text[] not null);
		grant select on kogo_test.log, kogo_test.tables to public;
		create function kogo_test.record() returns trigger language plpgsql security definer set search_path = pg_catalog as $$
		begin
			if tg_op = 'INSERT' then
				insert into kogo_test.log (tbl, now) values (tg_argv[0]::int, to_jsonb(new));
			elsif tg_op = 'UPDATE' then
				-- An update that changes no listed column is in no list,
				-- and leaves no row: a call's window is the log's growth.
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
		conn.Close(ctx)
		c.dropCopy(ctx, own)
		panic(fmt.Sprintf("the runner could not keep its record of writes in its copy of template %s: the role the test main's pool logs in as needs TRIGGER on each table (%v)", c.template, err))
	}
}

// tables reads the template's ordinary tables: every table of a schema
// that is not Postgres's own, but those Unlisted names. A table's
// label is its name, or schema.name where two schemas have a table of
// the name.
func (c *copies) tables(ctx context.Context, conn *pgx.Conn) []listed {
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
	out := []listed{}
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
		t.id = len(out) + 1
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		panic(err)
	}
	for i, t := range out {
		out[i].label = t.name
		if names[t.name] > 1 {
			out[i].label = t.schema + "." + t.name
		}
	}
	return out
}

func literal(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// folded gives each row written in the log past $1 and up to $2, but
// in the spans from $3 to $4 left out: by its table and key, the row
// before its first write and after its last. An update that moves the
// key is a row gone and a row come.
const folded = `
	with e as (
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
			and l.n > $1 and l.n <= $2
			and not exists (select from unnest($3::int8[], $4::int8[]) x (lo, hi) where l.n > x.lo and l.n <= x.hi)),
	net as (
		select label, omit, k, (array_agg(was order by n))[1] as was, (array_agg(now order by n desc))[1] as now
		from e group by label, omit, k)
	select label, (was - omit)::text, (now - omit)::text from net`

// between gives each row written in the log past from and up to to,
// but in the spans left out.
func between(ctx context.Context, pool *pgxpool.Pool, from, to int64, aside [][2]int64) []change {
	lo, hi := []int64{}, []int64{}
	for _, s := range aside {
		lo, hi = append(lo, s[0]), append(hi, s[1])
	}
	rows, err := pool.Query(ctx, folded, from, to, lo, hi)
	if err != nil {
		panic(fmt.Sprintf("the runner could not read its record of the test's writes: %v", err))
	}
	defer rows.Close()
	var out []change
	for rows.Next() {
		var c change
		if err := rows.Scan(&c.label, &c.was, &c.now); err != nil {
			panic(err)
		}
		if string(c.was) != string(c.now) {
			out = append(out, c)
		}
	}
	if err := rows.Err(); err != nil {
		panic(fmt.Sprintf("the runner could not read its record of the test's writes: %v", err))
	}
	return out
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
