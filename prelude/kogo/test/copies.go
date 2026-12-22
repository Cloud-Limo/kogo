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
	"sync/atomic"
	"syscall"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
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
	made     atomic.Int64
	ahead    chan ready     // the next copies, made while a test runs
	stop     chan struct{}  // closed at the run's end: no more are made
	making   sync.WaitGroup // who makes them
	dropping sync.WaitGroup // the drops behind the tests
	mu       sync.Mutex
	own      string    // the run's own copy of the template, with the record (record.go)
	stuck    []Failure // the tests whose copy could not be dropped
}

// ready is a copy made, or why it could not be.
type ready struct {
	name string
	pool *pgxpool.Pool
	why  any
}

// setting is one of the template's own settings, its value as
// pg_db_role_setting keeps it, for all roles where role is nil.
type setting struct {
	role       *string
	key, value string
}

// open gives the next copy, made ahead while the tests before it ran,
// and drop, which closes its pool and drops the copy behind the tests
// after it: one that cannot be dropped fails its test at the run's end.
func (c *copies) open(ctx context.Context, late Failure) (*pgxpool.Pool, func()) {
	if c.template == "" {
		panic("a committing test runs on a copy of a database template, and the test main names none: set test.Template, before test.Run, to the name of a database that has the schema and that no session is connected to")
	}
	if !c.started {
		c.start(ctx)
	}
	if c.own == "" {
		panic(fmt.Sprintf("the runner could not make its own copy of template %s, which the run's committing tests are copied from: the run's first committing test says why", c.template))
	}
	if c.ahead == nil {
		c.ahead, c.stop = make(chan ready), make(chan struct{})
		for range 2 {
			c.making.Go(func() {
				for {
					r := c.next(ctx)
					select {
					case c.ahead <- r:
					case <-c.stop:
						if r.pool != nil {
							r.pool.Close()
							c.dropCopy(ctx, r.name)
						}
						return
					}
				}
			})
		}
	}
	r := <-c.ahead
	if r.why != nil {
		panic(r.why)
	}
	return r.pool, func() {
		r.pool.Close()
		c.dropping.Go(func() {
			if err := c.dropCopy(ctx, r.name); err != nil {
				late.Message = "the test's copy of the template could not be dropped: " + err.Error()
				c.mu.Lock()
				c.stuck = append(c.stuck, late)
				c.mu.Unlock()
			}
		})
	}
}

// next makes a copy, from the run's own copy of the template, on a
// pool as the test main's is configured, its first connection made.
func (c *copies) next(ctx context.Context) (r ready) {
	defer func() {
		if p := recover(); p != nil {
			r = ready{why: p}
		}
	}()
	name := fmt.Sprintf("%s_%d_%d", c.template, os.Getpid(), c.made.Add(1))
	if len(name) > 63 { // Postgres would cut it short, and the sweep would not know it
		panic(fmt.Sprintf("the copies of template %s are named %s, longer than Postgres's 63 bytes: give the template a shorter name", c.template, name))
	}
	if _, err := c.pool.Exec(ctx, "create database "+quote(name)+" template "+quote(c.own)); err != nil {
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
	return ready{name: name, pool: p}
}

// settle stops the making and waits for the drops.
func (c *copies) settle() {
	if c.ahead != nil {
		close(c.stop)
		c.making.Wait()
		c.ahead = nil
	}
	c.dropping.Wait()
}

// end drops the run's own copy of the template.
func (c *copies) end(ctx context.Context) {
	c.settle()
	if c.own != "" {
		c.dropCopy(ctx, c.own)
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
	own := fmt.Sprintf("%s_%d_0", c.template, os.Getpid())
	c.record(ctx, own)
	c.own = own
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
