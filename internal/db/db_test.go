package db

import (
	"context"
	"path/filepath"
	"testing"
)

func TestOpenMemoryAndMigrateIdempotent(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	d, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open(:memory:): %v", err)
	}
	defer d.Close()

	if !tableExists(t, ctx, d, "downloads") {
		t.Fatal("expected downloads table to exist after Open")
	}
	if !columnExists(t, ctx, d, "downloads", "display_name") {
		t.Fatal("expected display_name column to exist after Open")
	}
	if !tableExists(t, ctx, d, "goose_db_version") {
		t.Fatal("expected goose_db_version table to exist after Open")
	}

	// Running Migrate again should be a no-op.
	if err := d.Migrate(ctx); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}

	// Rollback should remove display_name column, and Migrate should restore it.
	if err := d.Rollback(ctx); err != nil {
		t.Fatalf("Rollback display_name: %v", err)
	}
	if columnExists(t, ctx, d, "downloads", "display_name") {
		t.Fatal("expected display_name column to be dropped after Rollback")
	}
	if err := d.Rollback(ctx); err != nil {
		t.Fatalf("Rollback init: %v", err)
	}
	if tableExists(t, ctx, d, "downloads") {
		t.Fatal("expected downloads table to be dropped after rolling back init")
	}
	if err := d.Migrate(ctx); err != nil {
		t.Fatalf("re-Migrate: %v", err)
	}
	if !tableExists(t, ctx, d, "downloads") {
		t.Fatal("expected downloads table to exist after re-Migrate")
	}
	if !columnExists(t, ctx, d, "downloads", "display_name") {
		t.Fatal("expected display_name column to exist after re-Migrate")
	}
}

func TestOpenFileCreatesDirectoryAndEnablesWAL(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "nested", "pull.db")
	d, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open(%s): %v", path, err)
	}
	defer d.Close()

	var mode string
	if err := d.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatalf("PRAGMA journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", mode)
	}
	if !tableExists(t, ctx, d, "downloads") {
		t.Fatal("expected downloads table to exist")
	}
}

func tableExists(t *testing.T, ctx context.Context, d *Database, name string) bool {
	t.Helper()
	var count int
	err := d.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`,
		name,
	).Scan(&count)
	if err != nil {
		t.Fatalf("check table %q: %v", name, err)
	}
	return count > 0
}

func columnExists(t *testing.T, ctx context.Context, d *Database, table, column string) bool {
	t.Helper()
	rows, err := d.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		t.Fatalf("PRAGMA table_info(%s): %v", table, err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			cid     int
			name    string
			colType string
			notNull int
			dflt    any
			pk      int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			t.Fatalf("scan table_info(%s): %v", table, err)
		}
		if name == column {
			return true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate table_info(%s): %v", table, err)
	}
	return false
}
