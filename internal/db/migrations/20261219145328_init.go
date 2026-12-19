package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddMigrationContext(upInit, downInit)
}

func upInit(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS downloads (
			id               INTEGER PRIMARY KEY AUTOINCREMENT,
			gid              TEXT    NOT NULL UNIQUE,
			uris             TEXT    NOT NULL DEFAULT '[]',
			options          TEXT    NOT NULL DEFAULT '[]',
			status           TEXT    NOT NULL,
			total_length     INTEGER NOT NULL DEFAULT 0,
			completed_length INTEGER NOT NULL DEFAULT 0,
			error_code       INTEGER NOT NULL DEFAULT 0,
			dir              TEXT    NOT NULL DEFAULT '',
			num_files        INTEGER NOT NULL DEFAULT 0,
			created_at       INTEGER NOT NULL,
			updated_at       INTEGER NOT NULL,
			completed_at     INTEGER
		);
		CREATE INDEX IF NOT EXISTS idx_downloads_status ON downloads(status);
	`)
	return err
}

func downInit(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `DROP TABLE IF EXISTS downloads;`)
	return err
}
