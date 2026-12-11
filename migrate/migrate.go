// Package migrate applies an application's migrations, a directory of
// SQL files, to a database (doc/way.md, Migrations). Each numbered
// file, 001_tables.sql, is applied once, in the order of its number,
// in a transaction with its record in the table kogo_migration. Then
// views.sql, the views kept whole with the functions they call, is
// applied whole when it is new or its checksum changed.
//
// It refuses, before applying anything, an applied file that was
// edited, a file numbered below one applied, and a database ahead of
// the release: an applied file the directory lacks. It holds an
// advisory lock while it works, so two deploys do not migrate at once.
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

// before orders two numbers written without leading zeros.
func before(a, b string) bool { return len(a) < len(b) || len(a) == len(b) && a < b }

// Run applies what dir holds and the database lacks, on conn, which is
// in no transaction, and gives the files it applied in order. now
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
		if e.IsDir() || !strings.HasSuffix(name, ".sql") {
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
	_, err = conn.Exec(ctx, `create table if not exists `+Table+` (
		file text primary key,
		checksum text not null,
		applied timestamptz not null
	)`)
	if err != nil {
		return nil, nil, err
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
		tx, err := conn.Begin(ctx)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback(context.WithoutCancel(ctx))
		if _, err := tx.Exec(ctx, string(f.text)); err != nil { // no arguments: every statement of the file
			var pg *pgconn.PgError
			if !errors.As(err, &pg) {
				return nil, err
			}
			fault := Error{File: filepath.Join(dir, f.name), Code: "migrate-sql", Message: fmt.Sprintf("Postgres refused %s, so neither it nor any file after it is applied, and those before it are: mend it and migrate again: %s", f.name, pg.Message)}
			if pg.Position > 0 { // in characters, from 1
				runes := []rune(string(f.text))
				head := string(runes[:min(int(pg.Position)-1, len(runes))])
				fault.Line = strings.Count(head, "\n") + 1
				fault.Column = len([]rune(head[strings.LastIndex(head, "\n")+1:])) + 1
			}
			return []Error{fault}, nil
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
	return applied, nil, nil
}
