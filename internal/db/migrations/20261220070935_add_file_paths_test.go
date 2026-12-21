package migrations

import "testing"

func init() {
	migrationTests.Add(func(t *testing.T, m *Env) {
		m.Exec(
			`INSERT INTO downloads (gid, status, created_at, updated_at, display_name) VALUES ('old', 'complete', 1, 2, 'keep me')`,
		)
		if m.HasColumn("downloads", "files") {
			t.Fatal("files should not exist before Up")
		}

		m.Up()

		if !m.HasColumn("downloads", "files") {
			t.Fatal("expected files after Up")
		}
		if got := Value[string](m, `SELECT files FROM downloads WHERE gid = 'old'`); got != "[]" {
			t.Errorf("existing row files = %q, want [] default", got)
		}
		if !m.HasColumn("downloads", "display_name") {
			t.Error("display_name from the previous migration must still exist")
		}

		m.Down()

		if m.HasColumn("downloads", "files") {
			t.Fatal("files should be gone after Down")
		}
		if got := Value[string](
			m,
			`SELECT display_name FROM downloads WHERE gid = 'old'`,
		); got != "keep me" {
			t.Errorf("display_name after Down = %q, want %q", got, "keep me")
		}
	})
}
