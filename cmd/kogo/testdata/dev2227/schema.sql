-- The schema of DEV-2227's probe of the test runner: loaded by the role
-- that owns the tables; atk_web is the role the program is served as.
create table note (id int primary key, who text not null, body text not null);
alter table note enable row level security;
create policy note_who on note using (who = current_setting('wall.who', true));
grant select, insert, update, delete on note to atk_web;
insert into note values (1, 'ann', 'hers'), (2, 'bob', 'his');
create table audit (id bigint generated always as identity primary key, what text not null);
grant select, insert on audit to atk_web;
create sequence ticket;
grant usage on sequence ticket to atk_web;
create table tally (name text primary key, n int not null);
grant select, insert, update, delete on tally to atk_web;
insert into tally values ('a', 0), ('b', 0);
create function wipe_tally() returns int language plpgsql security definer set search_path = public as $$ begin truncate tally; return 1; end $$;
create function tally_audit() returns trigger language plpgsql security definer set search_path = public as $$ begin insert into audit (what) values ('tally'); return null; end $$;
create trigger tally_audit after update on tally for each row execute function tally_audit();
