package test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
)

// The database of a committing test (DEV-1141, run 4 of 1 Dec 2026;
// research): a copy of the template the test main names, made for the
// test and dropped after it, so that the test commits as the program
// does and sees no other test's rows.

// copies makes and drops the copies of one run. Its statements run on
// the test main's pool, whose database is not the template: Postgres
// copies a database that no session is connected to.
type copies struct {
	pool     *pgxpool.Pool
	template string
	started  bool
	settings []string // the template's own settings, each a statement with %s for the copy
	made     int
	next     chan made      // KOGO_TEST_COPIES=ahead: the next test's copy, being made
	drops    sync.WaitGroup // and the drops in flight
}

// A copyTimes is what one copy took: the copy with its settings, the
// first connection to it, and its drop.
type copyTimes struct{ copy, connect, drop time.Duration }

// open makes the next copy and gives a Db on a pool of its own, as the
// test main's pool is configured, with its first connection made; and
// drop, which closes the pool and drops the copy, and gives what went
// wrong.
func (c *copies) open(ctx context.Context, spent *copyTimes) (kogo.Db, func() error) {
	if c.template == "" {
		panic("a committing test runs on a copy of a database template, and the test main names none: pass test.Run the name of a database that has the schema and that no session is connected to")
	}
	if !c.started {
		c.start(ctx)
	}
	if os.Getenv("KOGO_TEST_COPIES") == "ahead" {
		return c.ahead(ctx, spent)
	}
	name, p, copied, connected := c.make(ctx)
	spent.copy, spent.connect = copied, connected
	return kogo.NewDb(ctx, p), func() error {
		start := time.Now()
		p.Close()
		err := c.dropCopy(ctx, name)
		spent.drop = time.Since(start)
		return err
	}
}

// make makes the next copy, with the template's settings, and a pool on
// it with its first connection made.
func (c *copies) make(ctx context.Context) (name string, p *pgxpool.Pool, copied, connected time.Duration) {
	c.made++
	name = fmt.Sprintf("%s_%d_%d", c.template, os.Getpid(), c.made)
	if len(name) > 63 { // Postgres would cut it short, and the sweep would not know it
		panic(fmt.Sprintf("the copies of template %s are named %s, longer than Postgres's 63 bytes: give the template a shorter name", c.template, name))
	}
	start := time.Now()
	if _, err := c.pool.Exec(ctx, "create database "+quote(name)+" template "+quote(c.template)); err != nil {
		panic(copyRefused(c.template, err))
	}
	for _, s := range c.settings {
		if _, err := c.pool.Exec(ctx, fmt.Sprintf(s, quote(name))); err != nil {
			c.dropCopy(ctx, name)
			panic(fmt.Sprintf("the copy of template %s did not take the template's setting: %v", c.template, err))
		}
	}
	copied = time.Since(start)
	start = time.Now()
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
	return name, p, copied, time.Since(start)
}

// For a run that measures (DEV-1141, run 4): KOGO_TEST_COPIES=ahead
// makes the next test's copy while a test runs, and drops a test's
// copy while the next one runs, so that the copy and the drop are
// Postgres's work beside the test and not before and after it. The
// time a test waits for its copy is its copy; its drop is none.
type made struct {
	name string
	p    *pgxpool.Pool
	err  any
}

func (c *copies) ahead(ctx context.Context, spent *copyTimes) (kogo.Db, func() error) {
	makeNext := func() {
		ch := make(chan made, 1)
		c.next = ch
		go func() {
			defer func() {
				if p := recover(); p != nil {
					ch <- made{err: p}
				}
			}()
			name, p, _, _ := c.make(ctx)
			ch <- made{name: name, p: p}
		}()
	}
	if c.next == nil {
		makeNext()
	}
	start := time.Now()
	m := <-c.next
	if m.err != nil {
		c.next = nil
		panic(m.err)
	}
	makeNext()
	spent.copy = time.Since(start)
	return kogo.NewDb(ctx, m.p), func() error {
		c.drops.Add(1)
		go func() {
			defer c.drops.Done()
			m.p.Close()
			c.dropCopy(ctx, m.name)
		}()
		return nil
	}
}

// end waits for the drops in flight and drops the copy made ahead.
func (c *copies) end(ctx context.Context) {
	if c.next != nil {
		if m := <-c.next; m.err == nil {
			m.p.Close()
			c.dropCopy(ctx, m.name)
		}
	}
	c.drops.Wait()
}

// dropCopy drops a copy, ending any session still on it: one a test
// left, such as a stand-in's block still running.
func (c *copies) dropCopy(ctx context.Context, name string) error {
	_, err := c.pool.Exec(ctx, "drop database if exists "+quote(name)+" with (force)")
	return err
}

// start checks the template, drops the copies that a run killed
// before its drops left, and reads the template's own settings, which
// a copy does not carry: they are the database's, not its data.
func (c *copies) start(ctx context.Context) {
	c.started = true
	var one int
	err := c.pool.QueryRow(ctx, "select 1 from pg_database where datname = $1", c.template).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		panic(fmt.Sprintf("the test main names template %s, which the database server has not: make it with the schema, as the server's database has it", c.template))
	} else if err != nil {
		panic(err)
	}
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
		var role *string
		var setting string
		if err := rows.Scan(&role, &setting); err != nil {
			panic(err)
		}
		key, value, _ := strings.Cut(setting, "=")
		// A list, as search_path, is kept as its elements joined by ", ":
		// each is set as one.
		var values []string
		for _, v := range strings.Split(value, ", ") {
			values = append(values, "'"+strings.ReplaceAll(strings.ReplaceAll(v, "%", "%%"), "'", "''")+"'")
		}
		target := "database %s"
		if role != nil {
			target = "role " + strings.ReplaceAll(quote(*role), "%", "%%") + " in database %s"
		}
		c.settings = append(c.settings, "alter "+target+" set "+key+" = "+strings.Join(values, ", "))
	}
	if err := rows.Err(); err != nil {
		panic(err)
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
