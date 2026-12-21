package migrations

import "testing"

func init() {
	migrationTests.Add(func(t *testing.T, m *Env) {
		if m.HasTable("downloads") {
			t.Fatal("downloads should not exist before the init migration")
		}

		m.Up()

		if !m.HasTable("downloads") {
			t.Fatal("expected downloads table after Up")
		}
		if !m.HasIndex("idx_downloads_status") {
			t.Fatal("expected idx_downloads_status after Up")
		}

		// Column defaults: only the NOT NULL columns without a default are required.
		m.Exec(
			`INSERT INTO downloads (gid, status, created_at, updated_at) VALUES ('g1', 'active', 1, 2)`,
		)
		if got := Value[string](m, `SELECT uris FROM downloads WHERE gid = 'g1'`); got != "[]" {
			t.Errorf("uris default = %q, want []", got)
		}
		if got := Value[string](m, `SELECT options FROM downloads WHERE gid = 'g1'`); got != "[]" {
			t.Errorf("options default = %q, want []", got)
		}
		if got := Value[int](
			m,
			`SELECT total_length + completed_length + error_code + num_files FROM downloads WHERE gid = 'g1'`,
		); got != 0 {
			t.Errorf("numeric defaults sum = %d, want 0", got)
		}

		// gid is UNIQUE.
		if _, err := m.DB.Exec(
			`INSERT INTO downloads (gid, status, created_at, updated_at) VALUES ('g1', 'active', 1, 2)`,
		); err == nil {
			t.Error("expected UNIQUE violation on duplicate gid")
		}

		m.Down()

		if m.HasTable("downloads") {
			t.Fatal("downloads should be gone after Down")
		}
		if m.HasIndex("idx_downloads_status") {
			t.Fatal("idx_downloads_status should be gone after Down")
		}
	})
}
