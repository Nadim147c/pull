package migrations

import "testing"

func init() {
	migrationTests.Add(func(t *testing.T, m *Env) {
		// A row written under the previous schema must survive the migration.
		m.Exec(
			`INSERT INTO downloads (gid, status, created_at, updated_at) VALUES ('old', 'complete', 1, 2)`,
		)
		if m.HasColumn("downloads", "display_name") {
			t.Fatal("display_name should not exist before Up")
		}

		m.Up()

		if !m.HasColumn("downloads", "display_name") {
			t.Fatal("expected display_name after Up")
		}
		if got := Value[string](
			m,
			`SELECT display_name FROM downloads WHERE gid = 'old'`,
		); got != "" {
			t.Errorf("existing row display_name = %q, want empty default", got)
		}
		m.Exec(`UPDATE downloads SET display_name = 'My file' WHERE gid = 'old'`)

		m.Down()

		if m.HasColumn("downloads", "display_name") {
			t.Fatal("display_name should be gone after Down")
		}
		if got := Value[int](m, `SELECT COUNT(*) FROM downloads WHERE gid = 'old'`); got != 1 {
			t.Errorf("row count after Down = %d, want 1 (data must survive rollback)", got)
		}
	})
}
