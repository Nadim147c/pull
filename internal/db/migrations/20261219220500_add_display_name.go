package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddMigrationContext(upAddDisplayName, downAddDisplayName)
}

func upAddDisplayName(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `
		ALTER TABLE downloads ADD COLUMN display_name TEXT NOT NULL DEFAULT '';
	`)
	return err
}

func downAddDisplayName(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `
		ALTER TABLE downloads DROP COLUMN display_name;
	`)
	return err
}
