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
	if !tableExists(t, ctx, d, "goose_db_version") {
		t.Fatal("expected goose_db_version table to exist after Open")
	}

	// Running Migrate again should be a no-op.
	if err := d.Migrate(ctx); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}

	// Rollback should remove downloads table, and Migrate should recreate it.
	if err := d.Rollback(ctx); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if tableExists(t, ctx, d, "downloads") {
		t.Fatal("expected downloads table to be dropped after Rollback")
	}
	if err := d.Migrate(ctx); err != nil {
		t.Fatalf("re-Migrate: %v", err)
	}
	if !tableExists(t, ctx, d, "downloads") {
		t.Fatal("expected downloads table to exist after re-Migrate")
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
