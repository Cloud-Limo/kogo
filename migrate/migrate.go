// Package migrate applies an application's migrations, a directory of
// SQL files, to a database (doc/way.md, Migrations). Each numbered
// file, 001_tables.sql, is applied once, in the order of its number,
// in a transaction with its record in the table kogo_migration, on a
// connection of its own, so that what it sets for its session does not
// reach the next. A file may not end that transaction itself. Then
// views.sql, the views kept whole with the functions they call, is
// applied whole when it is new or its checksum changed.
//
// It refuses, before applying anything, an applied file that was
// edited, a file numbered below one applied, and a database ahead of
// the release: an applied file the directory lacks. It refuses too a
// table that a role other than the one it runs as may write, since that
// role could have a file skipped, and looks again once the files are
// applied, since one may have granted it. It holds an advisory lock
// while it works, so two deploys do not migrate at once.
// It makes no database: it makes its table where the connection's
// search_path puts it, when the table is not there.
//
// The table is three plain columns: the file's name, its checksum,
// the SHA-256 of its bytes as sha256sum prints it, and when it was
// applied, which the program writes. So a database migrated by another
// tool adopts this one by a SQL file of its own that makes the table
// and inserts a row for each file it has applied.
package migrate

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Views is the name of the file applied whole after the numbered ones.
const Views = "views.sql"

// Table is the table in which Migrate keeps its record, where the
// connection's search_path puts it. Package schema leaves it out.
const Table = "kogo_migration"

// lockKey is the advisory lock's key: "kogo" in ASCII.
const lockKey = 0x6b6f676f

// fileKey is the key each file's own transaction holds. When a run is
// killed its lock goes at once, but Postgres may still be at work on
// its file: the next run waits for that by this key.
const fileKey = lockKey + 1

// writers gives each role but the one connected that may write Table, or
// put a trigger on it, and the statement that ends it.
const writers = `with record as (
		select relacl, pg_get_userbyid(relowner) as owner, format('%s.%I', relnamespace::regnamespace, relname) as name
		from pg_class where oid = '` + Table + `'::regclass)
	select quote_ident(owner), format('alter table %s owner to %I', name, current_user)
	from record where owner <> current_user
	union all
	select role, format('revoke %s on %s from %s', string_agg(distinct privilege_type, ', '), name, role)
	from record, aclexplode(relacl),
		lateral (select case grantee when 0 then 'public' else quote_ident(pg_get_userbyid(grantee)) end as role)
	where privilege_type in ('INSERT', 'UPDATE', 'DELETE', 'TRUNCATE', 'TRIGGER')
		and role not in (quote_ident(owner), quote_ident(current_user))
	group by name, role order by 1`

var numbered = regexp.MustCompile(`^([0-9]+)_[^/]*\.sql$`)

// Error is a refusal, or a file Postgres refused, in Kogo's form.
type Error struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s:%d:%d: %s: %s", e.File, e.Line, e.Column, e.Code, e.Message)
}

type file struct {
	name, sum string
	number    string // without its leading zeros
	text      []byte
}

// writer is a row of writers.
type writer struct{ Role, Mend string }

// before orders two numbers written without leading zeros.
func before(a, b string) bool { return len(a) < len(b) || len(a) == len(b) && a < b }

// Run applies what dir holds and the database lacks, and gives the
// files it applied in order. It holds its lock and reads its record on
// conn, which is in no transaction, and applies each file on another
// connection made with conn's configuration: what was set on conn since
// it was made does not reach a file. now
// gives the time each is recorded as applied. A refusal or a file that
// Postgres refused is a fault; err is a failure to run at all.
func Run(ctx context.Context, conn *pgx.Conn, dir string, now func() time.Time) (applied []string, faults []Error, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	var files []file
	var views *file
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.EqualFold(filepath.Ext(name), ".sql") {
			continue
		}
		m := numbered.FindStringSubmatch(name)
		if m == nil && name != Views {
			faults = append(faults, Error{File: filepath.Join(dir, name), Code: "migrate-name", Message: fmt.Sprintf("%s is neither a numbered migration nor %s, and would never be applied: name it NNN_what.sql, numbered above the highest", name, Views)})
			continue
		}
		text, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, nil, err
		}
		sum := sha256.Sum256(text)
		f := file{name: name, sum: hex.EncodeToString(sum[:]), text: text}
		if m == nil {
			views = &f
			continue
		}
		f.number = cmp.Or(strings.TrimLeft(m[1], "0"), "0")
		files = append(files, f)
	}
	slices.SortStableFunc(files, func(a, b file) int {
		if a.number != b.number {
			if before(a.number, b.number) {
				return -1
			}
			return 1
		}
		return strings.Compare(a.name, b.name)
	})

	if _, err := conn.Exec(ctx, "select pg_advisory_lock($1)", lockKey); err != nil {
		return nil, nil, err
	}
	defer conn.Exec(context.WithoutCancel(ctx), "select pg_advisory_unlock($1)", lockKey)
	if _, err := conn.Exec(ctx, "select pg_advisory_xact_lock($1)", fileKey); err != nil {
		return nil, nil, err
	}
	var fresh bool
	if err := conn.QueryRow(ctx, "select to_regclass(quote_ident(current_schema()) || '."+Table+"') is null").Scan(&fresh); err != nil {
		return nil, nil, err
	}
	_, err = conn.Exec(ctx, `create table if not exists `+Table+` (
		file text primary key,
		checksum text not null,
		applied timestamptz not null
	)`)
	if err != nil {
		return nil, nil, err
	}
	others := func() ([]writer, error) {
		rows, _ := conn.Query(ctx, writers)
		return pgx.CollectRows(rows, pgx.RowToStructByPos[writer])
	}
	exposed := func() (faults []Error, err error) {
		found, err := others()
		for _, other := range found {
			faults = append(faults, Error{File: dir, Code: "migrate-record", Message: fmt.Sprintf("%s may write %s, the record of what is applied, and so have a file skipped or applied twice: see that its rows are true, then run %s", other.Role, Table, other.Mend)})
		}
		return faults, err
	}
	if fresh { // the schema's default grants may have reached it
		found, err := others()
		if err != nil {
			return nil, nil, err
		}
		for _, other := range found {
			if _, err := conn.Exec(ctx, other.Mend); err != nil {
				return nil, nil, err
			}
		}
	} else if found, err := exposed(); found != nil || err != nil { // what it holds is not to be read
		return nil, found, err
	}
	rows, _ := conn.Query(ctx, "select file, checksum from "+Table)
	done := map[string]string{}
	var name, sum string
	if _, err := pgx.ForEachRow(rows, []any{&name, &sum}, func() error { done[name] = sum; return nil }); err != nil {
		return nil, nil, err
	}

	// The highest number applied, and the refusals.
	highest, highestName := "", ""
	for n := range done {
		if m := numbered.FindStringSubmatch(n); m != nil {
			num := cmp.Or(strings.TrimLeft(m[1], "0"), "0")
			if highestName == "" || before(highest, num) || highest == num && highestName < n {
				highest, highestName = num, n
			}
		}
	}
	present := map[string]bool{Views: true}
	for _, f := range files {
		present[f.name] = true
		path := filepath.Join(dir, f.name)
		if was, ok := done[f.name]; ok && was != f.sum {
			faults = append(faults, Error{File: path, Code: "migrate-edited", Message: fmt.Sprintf("%s was applied with checksum %s and now has %s: an applied migration is never edited, so put it back as it was applied and make the change in a new numbered file", f.name, was, f.sum)})
		} else if !ok && highestName != "" && (before(f.number, highest) || f.number == highest && f.name < highestName) {
			faults = append(faults, Error{File: path, Code: "migrate-order", Message: fmt.Sprintf("%s comes before %s, which is applied, so the database would have the two in another order than the files: renumber it above %s", f.name, highestName, highest)})
		}
	}
	var ahead []string
	for n := range done {
		if !present[n] {
			ahead = append(ahead, n)
		}
	}
	slices.Sort(ahead)
	for _, n := range ahead {
		faults = append(faults, Error{File: filepath.Join(dir, n), Code: "migrate-ahead", Message: fmt.Sprintf("the database has applied %s, which %s lacks, so it is ahead of this release: migrate it with the release that has the file, or give the directory that holds it", n, dir)})
	}
	if len(faults) > 0 {
		return nil, faults, nil
	}

	apply := func(f file, record string) ([]Error, error) {
		own, err := pgx.ConnectConfig(ctx, conn.Config())
		if err != nil {
			return nil, err
		}
		defer own.Close(context.WithoutCancel(ctx))
		tx, err := own.Begin(ctx)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback(context.WithoutCancel(ctx))
		if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock($1)", fileKey); err != nil {
			return nil, err
		}
		// The file is one statement to Postgres, so a limit on a statement
		// would count it whole, and the file could not lift it.
		if _, err := tx.Exec(ctx, "set local statement_timeout = 0"); err != nil {
			return nil, err
		}
		// PL/pgSQL's execute runs every statement of the file, and refuses
		// one that would end the transaction before it does. It refuses too
		// a text whose last statement is a select into, so that is never
		// the last.
		text := string(f.text) + "\n;select 1"
		_, err = tx.Exec(ctx, "select set_config('kogo.file', $1, true)", text)
		if err == nil {
			_, err = tx.Exec(ctx, "do $$ begin execute current_setting('kogo.file'); end $$")
		}
		if err != nil {
			var pg *pgconn.PgError
			if !errors.As(err, &pg) {
				return nil, err
			}
			// Postgres's words for it may be in another language, but COPY
			// and SELECT ... INTO, which the same routine refuses, are
			// themselves in each.
			if pg.Routine == "exec_stmt_dynexecute" && pg.Code == "0A000" && !strings.Contains(pg.Message, "COPY") && !strings.Contains(pg.Message, "INTO") {
				return []Error{{File: filepath.Join(dir, f.name), Code: "migrate-transaction", Message: fmt.Sprintf("%s begins or ends a transaction, and it is applied whole in one with its record, so neither it nor any file after it is applied, and those before it are: take out its begin, commit, rollback or savepoint and migrate again", f.name)}}, nil
			}
			fault := Error{File: filepath.Join(dir, f.name), Code: "migrate-sql", Message: fmt.Sprintf("Postgres refused %s, so neither it nor any file after it is applied, and those before it are: mend it and migrate again: %s", f.name, pg.Message)}
			// The position is in the file or in a body it holds, in
			// characters, from 1. A body it holds twice could be either.
			if pg.InternalPosition > 0 && strings.Count(text, pg.InternalQuery) == 1 {
				above, _, _ := strings.Cut(text, pg.InternalQuery)
				runes := []rune(string(f.text))
				head := string(runes[:min(len([]rune(above))+int(pg.InternalPosition)-1, len(runes))])
				fault.Line = strings.Count(head, "\n") + 1
				fault.Column = len([]rune(head[strings.LastIndex(head, "\n")+1:])) + 1
			}
			return []Error{fault}, nil
		}
		// The record goes in last, so that a file that removes the table is
		// not kept without it, and as the connection's own role and
		// search_path: the file may have ended with others set.
		if _, err := tx.Exec(ctx, "reset session authorization; reset role; reset search_path"); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, record, f.name, f.sum, now()); err != nil {
			return nil, err
		}
		return nil, tx.Commit(ctx)
	}
	for _, f := range files {
		if _, ok := done[f.name]; ok {
			continue
		}
		faults, err := apply(f, "insert into "+Table+" (file, checksum, applied) values ($1, $2, $3)")
		if faults != nil || err != nil {
			return applied, faults, err
		}
		applied = append(applied, f.name)
	}
	if views != nil && done[Views] != views.sum {
		faults, err := apply(*views, `insert into `+Table+` (file, checksum, applied) values ($1, $2, $3)
			on conflict (file) do update set checksum = excluded.checksum, applied = excluded.applied`)
		if faults != nil || err != nil {
			return applied, faults, err
		}
		applied = append(applied, Views)
	}
	faults, err = exposed() // a file may have granted it
	return applied, faults, err
}
