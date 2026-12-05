package storage_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/iamNanak/cutline/pkg/storage"
)

func openTemp(t *testing.T) *sql.DB {
	t.Helper()
	db, err := storage.Open(context.Background(), filepath.Join(t.TempDir(), "sub", "cutline.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestMigrateAppliesInOrderOnceAndPerModule(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	files := fstest.MapFS{
		"m/0002_add_col.sql": {Data: []byte(`ALTER TABLE jobs_items ADD COLUMN note TEXT;`)},
		"m/0001_init.sql":    {Data: []byte(`CREATE TABLE jobs_items (id TEXT PRIMARY KEY);`)},
	}
	for range 2 { // second run must be a no-op
		if err := storage.Migrate(ctx, db, "jobs", files, "m"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO jobs_items (id, note) VALUES ('a', 'b')`); err != nil {
		t.Fatalf("both migrations should be applied: %v", err)
	}

	// Another module with its own version 0001 does not clash.
	other := fstest.MapFS{"x/0001_init.sql": {Data: []byte(`CREATE TABLE media_items (id TEXT);`)}}
	if err := storage.Migrate(ctx, db, "media", other, "x"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("schema_migrations has %d rows, want 3", n)
	}
}

func TestMigrateRollsBackAFailedFile(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	files := fstest.MapFS{
		"m/0001_init.sql": {Data: []byte(`CREATE TABLE jobs_a (id TEXT); CREATE TABLE broken (`)},
	}
	if err := storage.Migrate(ctx, db, "jobs", files, "m"); err == nil {
		t.Fatal("want an error for broken SQL")
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE module='jobs'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("a failed migration must not be recorded")
	}
}

func TestMigrateRejectsBadNames(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	cases := map[string]fstest.MapFS{
		"bad file name": {"m/init.sql": {Data: []byte(`SELECT 1;`)}},
		"duplicate":     {"m/0001_a.sql": {Data: []byte(`SELECT 1;`)}, "m/0001_b.sql": {Data: []byte(`SELECT 1;`)}},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			if err := storage.Migrate(ctx, db, "jobs", files, "m"); err == nil {
				t.Fatal("want an error")
			}
		})
	}
	if err := storage.Migrate(ctx, db, "Bad-Name", fstest.MapFS{}, "."); err == nil || !strings.Contains(err.Error(), "invalid module name") {
		t.Fatalf("want invalid module name error, got %v", err)
	}
}
