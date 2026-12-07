package test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
)

// Template names the database a committing test's copy is made from
// (spec/16-tests.md 16.2): one with the schema, that no session is connected
// to and that the test main's role may copy. The test main sets it
// before test.Run; a main with no committing test leaves it empty.
var Template string

// The database of a committing test (DEV-1141, run 4 of 1 Dec 2026;
// doc/research/dev-1141-run4.md on that branch): a copy of the
// template, made for the test and dropped after it, so that the test
// commits as the program does and sees no other test's rows.

// copies makes and drops the copies of one run. Its statements run on
// the test main's pool, whose database is not the template: Postgres
// copies a database that no session is connected to.
type copies struct {
	pool     *pgxpool.Pool
	template string
	started  bool
	settings []setting // the template's own settings
	made     int
	// The sketch's (wrote.go): the database a copy is made from, the
	// template or the run's own copy of it with the record's triggers;
	// the listed tables, read once; and the pool of the newest copy.
	source string
	listed []listed
	last   *pgxpool.Pool
}

// setting is one of the template's own settings, its value as
// pg_db_role_setting keeps it, for all roles where role is nil.
type setting struct {
	role       *string
	key, value string
}

// open makes the next copy and gives a Db on a pool of its own, as the
// test main's pool is configured, with its first connection made; and
// drop, which closes the pool and drops the copy, and gives what went
// wrong.
func (c *copies) open(ctx context.Context) (kogo.Db, func() error) {
	if c.template == "" {
		panic("a committing test runs on a copy of a database template, and the test main names none: set test.Template, before test.Run, to the name of a database that has the schema and that no session is connected to")
	}
	if !c.started {
		c.start(ctx)
	}
	c.made++
	name := fmt.Sprintf("%s_%d_%d", c.template, os.Getpid(), c.made)
	if len(name) > 63 { // Postgres would cut it short, and the sweep would not know it
		panic(fmt.Sprintf("the copies of template %s are named %s, longer than Postgres's 63 bytes: give the template a shorter name", c.template, name))
	}
	if _, err := c.pool.Exec(ctx, "create database "+quote(name)+" template "+quote(c.source)); err != nil {
		panic(copyRefused(c.template, err))
	}
	if err := c.copySettings(ctx, name); err != nil {
		c.dropCopy(ctx, name)
		panic(fmt.Sprintf("the copy of template %s did not take the template's setting: %v", c.template, err))
	}
	cfg := c.pool.Config().Copy()
	cfg.ConnConfig.Database = name
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err == nil {
		err = p.Ping(ctx)
	}
	if err != nil {
		if p != nil {
			p.Close()
		}
		c.dropCopy(ctx, name)
		panic(fmt.Sprintf("the copy %s of template %s could not be connected to: %v", name, c.template, err))
	}
	c.last = p
	return kogo.NewDb(ctx, p), func() error {
		p.Close()
		return c.dropCopy(ctx, name)
	}
}

// copySettings gives the copy the template's own settings. Each value
// is set as Postgres keeps it and then stored from the session, so
// that Postgres reads it as it read the template's: a list, as
// search_path, keeps its quoting.
func (c *copies) copySettings(ctx context.Context, name string) error {
	if len(c.settings) == 0 {
		return nil
	}
	return pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		for _, st := range c.settings {
			if _, err := tx.Exec(ctx, "select set_config($1, $2, true)", st.key, st.value); err != nil {
				return err
			}
			target := "database " + quote(name)
			if st.role != nil {
				target = "role " + quote(*st.role) + " in " + target
			}
			if _, err := tx.Exec(ctx, "alter "+target+" set "+st.key+" from current"); err != nil {
				return err
			}
		}
		return nil
	})
}

// dropCopy drops a copy, ending any session still on it: one the test
// left open. Where one is a backend the role may not end, an
// autovacuum worker most often, it ends the role's own sessions and
// drops the copy without force: Postgres then cancels a worker
// itself, and waits 5 s for the rest.
func (c *copies) dropCopy(ctx context.Context, name string) error {
	_, err := c.pool.Exec(ctx, "drop database if exists "+quote(name)+" with (force)")
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "42501" {
		c.pool.Exec(ctx, "select pg_terminate_backend(pid) from pg_stat_activity where datname = $1 and pg_has_role(usesysid, 'usage')", name)
		_, err = c.pool.Exec(ctx, "drop database if exists "+quote(name))
	}
	if errors.As(err, &pg) && pg.Code == "55006" {
		var on string
		c.pool.QueryRow(ctx, "select coalesce(string_agg(format('pid %s, %s', pid, coalesce('a session of role ' || usename, 'a backend of no role, as an autovacuum worker')), '; '), 'none now') from pg_stat_activity where datname = $1", name).Scan(&on)
		return fmt.Errorf("copy %s still has a session after 5 s that the tests' role may not end (%s): end it, or grant the tests' role pg_signal_backend", name, on)
	}
	return err
}

// start checks the template, drops the copies that a run killed
// before its drops left, and reads the template's own settings, which
// a copy does not carry: they are the database's, not its data.
func (c *copies) start(ctx context.Context) {
	var one int
	err := c.pool.QueryRow(ctx, "select 1 from pg_database where datname = $1", c.template).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		panic(fmt.Sprintf("the test main names template %s, which the database server has not: make it with the schema, as the server's database has it", c.template))
	} else if err != nil {
		panic(err)
	}
	c.started = true // each test of a run with no template says so
	// A copy's name is the template's, the pid of the run that made it
	// and a count. A run whose process is gone from this machine left
	// it, unless that run was on another machine with the same server:
	// so the sweep ends no session, and keeps a copy that has one.
	rows, err := c.pool.Query(ctx, "select datname from pg_database where starts_with(datname, $1)", c.template+"_")
	if err != nil {
		panic(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		panic(err)
	}
	copyName := regexp.MustCompile(`^` + regexp.QuoteMeta(c.template) + `_([0-9]+)_[0-9]+$`)
	for _, n := range names {
		if m := copyName.FindStringSubmatch(n); m != nil {
			if pid, _ := strconv.Atoi(m[1]); pid != os.Getpid() && syscall.Kill(pid, 0) == syscall.ESRCH {
				var pg *pgconn.PgError
				if _, err := c.pool.Exec(ctx, "drop database if exists "+quote(n)); err != nil && !(errors.As(err, &pg) && pg.Code == "55006") {
					panic(fmt.Sprintf("a copy of template %s that an earlier run left could not be dropped: %v", c.template, err))
				}
			}
		}
	}
	rows, err = c.pool.Query(ctx, `select r.rolname, unnest(s.setconfig) from pg_db_role_setting s
		join pg_database d on d.oid = s.setdatabase left join pg_roles r on r.oid = s.setrole
		where d.datname = $1 order by 1 nulls first, 2`, c.template)
	if err != nil {
		panic(err)
	}
	defer rows.Close()
	for rows.Next() {
		var st setting
		var kv string
		if err := rows.Scan(&st.role, &kv); err != nil {
			panic(err)
		}
		st.key, st.value, _ = strings.Cut(kv, "=")
		c.settings = append(c.settings, st)
	}
	if err := rows.Err(); err != nil {
		panic(err)
	}
	rows.Close()
	// The sketch's record of writes: a copy of the template with a
	// trigger on each table, made once, which every test's copy is
	// then made from. It is named as a copy with the count 0, so that
	// the next run's sweep drops one a killed run left.
	c.source = c.template
	if recording() {
		began := time.Now()
		own := fmt.Sprintf("%s_%d_0", c.template, os.Getpid())
		if _, err := c.pool.Exec(ctx, "create database "+quote(own)+" template "+quote(c.template)); err != nil {
			panic(copyRefused(c.template, err))
		}
		c.install(ctx, own)
		c.source = own
		spent("record", "install", time.Since(began), "")
	}
}

// end drops the run's own template.
func (c *copies) end(ctx context.Context) {
	if c.source != "" && c.source != c.template {
		c.dropCopy(ctx, c.source)
	}
}

// copyRefused says what to change where Postgres would not copy the
// template.
func copyRefused(template string, err error) string {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "55006":
			return fmt.Sprintf("template %s has a session connected to it, and Postgres copies a database no session is on: close it, and keep the template shut to connections (alter database %s allow_connections false)", template, template)
		case "42501":
			return fmt.Sprintf("the tests' role may not create a database, which kogo test does for each committing test: alter role ... createdb (%s)", pg.Message)
		}
	}
	return fmt.Sprintf("template %s could not be copied: %v", template, err)
}

func quote(name string) string { return pgx.Identifier{name}.Sanitize() }
