-- doc/way.md, What holds what: no view or default reads Postgres's
-- clock, and no column has a default at all, since every time in a row
-- is written by the program. Each row this gives is a failure.
select format('%s.%s has a default, %s: write the value from the program', c.relname, a.attname, pg_get_expr(d.adbin, d.adrelid))
from pg_attrdef d
join pg_class c on c.oid = d.adrelid
join pg_namespace n on n.oid = c.relnamespace
join pg_attribute a on a.attrelid = d.adrelid and a.attnum = d.adnum
where n.nspname = 'public'
union all
select format('the view %s reads the clock: take the time as a column the program wrote, or as a parameter', viewname)
from pg_views
where schemaname = 'public'
  and definition ~* '(now|clock_timestamp|statement_timestamp|transaction_timestamp|timeofday)\s*\(|current_(date|time|timestamp)|localtime';
