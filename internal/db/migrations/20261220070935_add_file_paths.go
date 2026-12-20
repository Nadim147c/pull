package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddMigrationContext(upAddFilePaths, downAddFilePaths)
}

func upAddFilePaths(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `
		ALTER TABLE downloads ADD COLUMN files TEXT NOT NULL DEFAULT '[]';
	`)
	return err
}

func downAddFilePaths(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `
		ALTER TABLE downloads DROP COLUMN files;
	`)
	return err
}
