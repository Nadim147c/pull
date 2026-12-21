package db

import (
	"context"
	"path/filepath"
	"testing"
)

// Per-migration schema checks (tables, columns, defaults, data surviving a
// rollback) live next to each migration in migrations/NNNNN_*_test.go. These
// tests only cover Open, Migrate and Rollback themselves, and deliberately
// don't mention any particular migration, so adding one never breaks them.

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
	latest := schemaVersion(t, ctx, d)
	if latest == 0 {
		t.Fatal("expected migrations to be applied after Open")
	}

	// Running Migrate again should be a no-op.
	if err := d.Migrate(ctx); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	if got := schemaVersion(t, ctx, d); got != latest {
		t.Fatalf("version after second Migrate = %d, want %d", got, latest)
	}

	// Rollback steps back one version, and Migrate brings it forward again.
	if err := d.Rollback(ctx); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if got := schemaVersion(t, ctx, d); got >= latest {
		t.Fatalf("version after Rollback = %d, want < %d", got, latest)
	}
	if err := d.Migrate(ctx); err != nil {
		t.Fatalf("re-Migrate: %v", err)
	}
	if got := schemaVersion(t, ctx, d); got != latest {
		t.Fatalf("version after re-Migrate = %d, want %d", got, latest)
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

// schemaVersion returns the highest applied goose version (0 = nothing applied).
// goose deletes a version's row when it is rolled back, so MAX is the current one.
func schemaVersion(t *testing.T, ctx context.Context, d *Database) int64 {
	t.Helper()
	var v int64
	if err := d.QueryRowContext(ctx, `SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version`).
		Scan(&v); err != nil {
		t.Fatalf("read goose_db_version: %v", err)
	}
	return v
}
