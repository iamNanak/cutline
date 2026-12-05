// Package storage opens the local SQLite database and applies each module's
// own migrations.
//
// Every module owns its tables: it ships its own migrations folder and its
// tables start with its own prefix (e.g. "jobs_"). The schema_migrations table
// records versions per module, so modules never share a migration sequence and
// any module can later move to its own database.
package storage

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"time"

	_ "modernc.org/sqlite" // pure-Go SQLite driver, keeps the binary cgo-free
)

// Open opens (or creates) the database file with settings suited to a local
// app: WAL so readers do not block the writer, a busy timeout instead of
// instant "database is locked" errors, and foreign keys on.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("storage: create folder: %w", err)
		}
	}
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("storage: open: %w", err)
	}
	// SQLite allows one writer at a time; one connection avoids lock fights
	// inside this process. Reads are fast enough for a local app.
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("storage: ping: %w", err)
	}
	return db, nil
}

var (
	moduleName    = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	migrationFile = regexp.MustCompile(`^(\d{4})_[a-z0-9_]+\.sql$`)
)

type migration struct {
	version int
	name    string
	sql     string
}

// Migrate applies, in order, every migration in dir that the module has not
// applied yet. Files are named NNNN_description.sql. Each file runs in its
// own transaction together with its bookkeeping row, so a failure leaves no
// half-applied migration behind.
func Migrate(ctx context.Context, db *sql.DB, module string, files fs.FS, dir string) error {
	if !moduleName.MatchString(module) {
		return fmt.Errorf("storage: invalid module name %q", module)
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		module     TEXT    NOT NULL,
		version    INTEGER NOT NULL,
		name       TEXT    NOT NULL,
		applied_at TEXT    NOT NULL,
		PRIMARY KEY (module, version)
	)`); err != nil {
		return fmt.Errorf("storage: create schema_migrations: %w", err)
	}
	list, err := readMigrations(files, dir)
	if err != nil {
		return fmt.Errorf("storage: %s: %w", module, err)
	}
	applied, err := appliedVersions(ctx, db, module)
	if err != nil {
		return err
	}
	for _, m := range list {
		if applied[m.version] {
			continue
		}
		if err := apply(ctx, db, module, m); err != nil {
			return err
		}
	}
	return nil
}

func readMigrations(files fs.FS, dir string) ([]migration, error) {
	entries, err := fs.ReadDir(files, dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}
	seen := map[int]string{}
	var list []migration
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := migrationFile.FindStringSubmatch(e.Name())
		if m == nil {
			return nil, fmt.Errorf("migration %q must be named NNNN_description.sql", e.Name())
		}
		v, _ := strconv.Atoi(m[1])
		if prev, dup := seen[v]; dup {
			return nil, fmt.Errorf("migrations %q and %q share version %d", prev, e.Name(), v)
		}
		seen[v] = e.Name()
		body, err := fs.ReadFile(files, dir+"/"+e.Name())
		if err != nil {
			return nil, err
		}
		list = append(list, migration{version: v, name: e.Name(), sql: string(body)})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].version < list[j].version })
	return list, nil
}

func appliedVersions(ctx context.Context, db *sql.DB, module string) (map[int]bool, error) {
	rows, err := db.QueryContext(ctx, `SELECT version FROM schema_migrations WHERE module = ?`, module)
	if err != nil {
		return nil, fmt.Errorf("storage: read applied migrations: %w", err)
	}
	defer func() { _ = rows.Close() }() // read errors surface through rows.Err below
	applied := map[int]bool{}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		applied[v] = true
	}
	return applied, rows.Err()
}

func apply(ctx context.Context, db *sql.DB, module string, m migration) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		return fmt.Errorf("storage: %s migration %s: %w", module, m.name, err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO schema_migrations (module, version, name, applied_at) VALUES (?, ?, ?, ?)`,
		module, m.version, m.name, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return fmt.Errorf("storage: record %s migration %s: %w", module, m.name, err)
	}
	return tx.Commit()
}
