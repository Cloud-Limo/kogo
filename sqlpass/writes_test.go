package sqlpass

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// What a statement writes to NOT NULL columns, read from Postgres's
// tree and catalogue: each parameter so written, and each fault that
// refuses every row, as the SQL pass gives them.
func TestNullsWritten(t *testing.T) {
	c := stressed(t, `
		create domain score as integer default 0;
		create table w (id integer generated always as identity, name text not null, tier text not null default 'a', s score not null, twice integer not null generated always as (s * 2) stored, note text);
		alter table w add column late text;
		alter table w add constraint late_not_null not null late not valid;
		create table filled (id integer not null, name text not null);
		create function fill() returns trigger language plpgsql as $$ begin new.name := 'x'; return new; end $$;
		create trigger fill before insert on filled for each row execute function fill();
		create table parent (id integer not null, name text, constraint own not null name no inherit);
		create table split (id integer not null, name text not null) partition by list (id);
		create table split_1 partition of split for values in (1);
		create trigger fill before insert on split_1 for each row execute function fill();
		create table ruled (id integer not null);
		create rule away as on insert to ruled do instead nothing;
		create foreign table far (id integer not null) server kogo_none;
		create view seen as select id, name from filled;`)
	for _, tc := range []struct{ literal, want string }{
		{`insert into w (name, late, note) values ($a, $b, $c)`, "a w.name, b w.late"},
		{`insert into w (note) values ('x')`, "sql-column-left-out 0 w.name, w.late"},
		{`insert into w default values`, "sql-column-left-out 0 w.name, w.late"},
		{`insert into w (name, late) values ('x', default)`, "sql-column-left-out 0 w.late"},
		{`insert into w (name, late) values ('x', $a), ($b::varchar, default)`, "a w.late, b w.name, sql-column-left-out 0 w.late"},
		{`insert into w (name, late, s) select n, $b, $s::bigint::integer from (values ($a)) v(n)`, "a w.name, b w.late, s w.s"},
		{`insert into w (name, late) select note, note from w`, ""},
		{`insert into w (name, late) values ('x', 'y') on conflict do nothing`, ""},
		{`update w set name = $a, note = $b where note = $c`, "a w.name"},
		{`update w set name = coalesce($a, name)`, ""},
		{`update w set note = $a, name = null`, "sql-null-written 31 w.name"},
		{`insert into invoice (id, number) values ($a, 'x') on conflict (id) do update set number = $b`, "a invoice.id, b invoice.number"},
		{`with x as (insert into w (name) values ($a) returning id) select id from x`, "a w.name, sql-column-left-out 0 w.late"},
		{`merge into w using filled f on w.id = f.id when matched then update set name = $a when not matched then insert (name) values ($b)`, "a w.name, b w.name, sql-column-left-out 0 w.late"},
		// Something else may decide: a before trigger, on a partition
		// too, a rule, a foreign server, or a child that need not keep the constraint.
		{`insert into filled (id) values ($a)`, ""},
		{`update filled set name = $a`, "a filled.name"},
		{`insert into split (id) values ($a)`, ""},
		{`insert into ruled values ($a)`, ""},
		{`insert into far values ($a)`, ""},
		{`insert into parent (id) values ($a)`, "a parent.id, sql-column-left-out 0 parent.name"},
		{`update parent set name = $a, id = $b`, "b parent.id"},
		{`insert into seen (id) values ($a)`, ""},
	} {
		st, err := c.CheckDiscarding(context.Background(), tc.literal, spans(tc.literal))
		if err != nil {
			t.Errorf("%s: %v", tc.literal, err)
			continue
		}
		var got []string
		for _, p := range st.Params {
			if p.NotNull != "" {
				got = append(got, p.Source+" "+p.NotNull)
			}
		}
		slices.Sort(got)
		for _, f := range st.Nulls {
			_, names, _ := strings.Cut(f.Message, map[string]string{"sql-null-written": "written to ", "sql-column-left-out": "no value for "}[f.Code])
			names, _, _ = strings.Cut(names, ", which")
			names, _, _ = strings.Cut(names, ", NOT NULL")
			got = append(got, strings.Join([]string{f.Code, strconv.Itoa(f.Offset), names}, " "))
		}
		if strings.Join(got, ", ") != tc.want {
			t.Errorf("%s\n got %s\nwant %s", tc.literal, strings.Join(got, ", "), tc.want)
		}
	}
}
