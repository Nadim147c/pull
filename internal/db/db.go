// Package db manages the SQLite database connection and goose schema migrations.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing/fstest"

	_ "pull/internal/db/migrations"

	"github.com/adrg/xdg"
	_ "github.com/glebarez/go-sqlite"
	"github.com/pressly/goose/v3"
)

const driverName = "sqlite"

var migrateMu sync.Mutex

// Database wraps an open SQLite database connection.
type Database struct{ *sql.DB }

// DefaultPath returns the default SQLite database path under XDG data home.
func DefaultPath() string {
	return filepath.Join(xdg.DataHome, "pull", "pull.db")
}

// DB lazily opens and migrates the default application database.
var DB = sync.OnceValue(func() *Database {
	d, err := Open(context.Background(), DefaultPath())
	if err != nil {
		log.Fatal(err)
	}
	return d
})

// Open opens a SQLite database at path, configures pragmas, and runs goose migrations.
// Use ":memory:" for an in-memory database (e.g., in tests).
func Open(ctx context.Context, path string) (*Database, error) {
	if !isMemoryPath(path) {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return nil, fmt.Errorf("db: create directory: %w", err)
		}
	}

	dsn := buildDSN(path)
	conn, err := sql.Open(driverName, dsn)
	if err != nil {
		return nil, fmt.Errorf("db: open sqlite: %w", err)
	}
	conn.SetMaxOpenConns(1)

	if err := conn.PingContext(ctx); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("db: ping sqlite: %w", err)
	}

	d := &Database{DB: conn}
	if err := d.Migrate(ctx); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return d, nil
}

// Migrate applies all pending goose migrations.
func (d *Database) Migrate(ctx context.Context) error {
	migrateMu.Lock()
	defer migrateMu.Unlock()

	if err := goose.SetDialect("sqlite3"); err != nil {
		return fmt.Errorf("db: set goose dialect: %w", err)
	}
	goose.SetBaseFS(fstest.MapFS{})
	if err := goose.UpContext(ctx, d.DB, "."); err != nil {
		return fmt.Errorf("db: run migrations: %w", err)
	}
	return nil
}

// Rollback rolls back the most recently applied goose migration.
func (d *Database) Rollback(ctx context.Context) error {
	migrateMu.Lock()
	defer migrateMu.Unlock()

	if err := goose.SetDialect("sqlite3"); err != nil {
		return fmt.Errorf("db: set goose dialect: %w", err)
	}
	goose.SetBaseFS(fstest.MapFS{})
	if err := goose.DownContext(ctx, d.DB, "."); err != nil {
		return fmt.Errorf("db: rollback migration: %w", err)
	}
	return nil
}

func isMemoryPath(path string) bool {
	return path == ":memory:" || strings.HasPrefix(path, "file::memory:")
}

func buildDSN(path string) string {
	pragmas := "_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	if !isMemoryPath(path) {
		pragmas = "_pragma=journal_mode(WAL)&" + pragmas
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + pragmas
}
