package migrations

// Test harness for migrations.
//
// Every migration NNNNN_name.go gets a sibling NNNNN_name_test.go that registers
// one test function from init(), the same way the migration registers itself:
//
//	func init() {
//		migrationTests.Add(func(t *testing.T, m *Env) {
//			// schema is at the version *before* this migration; seed data here
//			m.Up()   // apply this migration
//			// assert the new schema / data
//			m.Down() // roll it back
//			// assert the old schema / data is restored
//		})
//	}
//
// Like goose.AddMigrationContext, Add finds out which migration it belongs to
// from the caller's file name, so it must be called directly from init().
//
// Run one stage:  go test ./migrations -run 'TestMigrations/00002'

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite" // must be the same driver db.Open uses
)

// sqliteDriver is the driver name registered by the import above
// ("sqlite" for modernc.org/sqlite, "sqlite3" for mattn/go-sqlite3).
const sqliteDriver = "sqlite"

type migrationTest struct {
	name string // e.g. "00002_add_display_name"
	fn   func(t *testing.T, m *Env)
}

type registry struct {
	tests map[int64]migrationTest
}

// migrationTests holds one test per migration version.
var migrationTests registry

// Add registers the test for the migration whose file name matches the calling
// file (00002_add_display_name_test.go -> version 2).
func (r *registry) Add(fn func(t *testing.T, m *Env)) {
	_, file, _, ok := runtime.Caller(1)
	if !ok {
		panic("migrationTests.Add: cannot determine caller file")
	}
	name := strings.TrimSuffix(filepath.Base(file), "_test.go")
	prefix, _, _ := strings.Cut(name, "_")
	version, err := strconv.ParseInt(prefix, 10, 64)
	if err != nil {
		panic(
			fmt.Sprintf(
				"migrationTests.Add: %q must be named NNNNN_name_test.go",
				filepath.Base(file),
			),
		)
	}
	if r.tests == nil {
		r.tests = make(map[int64]migrationTest)
	}
	if prev, dup := r.tests[version]; dup {
		panic(
			fmt.Sprintf(
				"migrationTests.Add: version %d registered twice (%s, %s)",
				version,
				prev.name,
				name,
			),
		)
	}
	r.tests[version] = migrationTest{name: name, fn: fn}
}

func (r *registry) versions() []int64 {
	vs := make([]int64, 0, len(r.tests))
	for v := range r.tests {
		vs = append(vs, v)
	}
	slices.Sort(vs)
	return vs
}

// Env is a throwaway database sitting at the version just before the migration
// under test. The test drives it forwards and backwards with Up and Down.
//
// It exposes a *sql.DB rather than a *sql.Tx on purpose: goose runs each
// migration in its own transaction, and SQLite allows a single writer, so a
// transaction held open by the test would block the migration.
type Env struct {
	DB *sql.DB // raw handle for anything the helpers don't cover

	t        *testing.T
	ctx      context.Context
	p        *goose.Provider
	version  int64 // migration under test
	prev     int64 // version before it (0 = empty database)
	upCalled bool
}

// Up applies the migration under test (and nothing else).
func (e *Env) Up() {
	e.t.Helper()
	_, err := e.p.UpTo(e.ctx, e.version)
	if err != nil {
		e.t.Fatalf("apply migration %d: %v", e.version, err)
	}
	e.requireVersion(e.version)
	e.upCalled = true
}

// Down rolls the migration under test back (and nothing else).
func (e *Env) Down() {
	e.t.Helper()
	_, err := e.p.DownTo(e.ctx, e.prev)
	if err != nil {
		e.t.Fatalf("roll back migration %d: %v", e.version, err)
	}
	e.requireVersion(e.prev)
}

// Exec runs a statement and fails the test on error.
func (e *Env) Exec(query string, args ...any) {
	e.t.Helper()
	_, err := e.DB.ExecContext(e.ctx, query, args...)
	if err != nil {
		e.t.Fatalf("exec %q: %v", query, err)
	}
}

// HasTable reports whether a table exists.
func (e *Env) HasTable(name string) bool {
	e.t.Helper()
	return Value[int](
		e,
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`,
		name,
	) > 0
}

// HasIndex reports whether an index exists.
func (e *Env) HasIndex(name string) bool {
	e.t.Helper()
	return Value[int](
		e,
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`,
		name,
	) > 0
}

// HasColumn reports whether a table has a column.
func (e *Env) HasColumn(table, column string) bool {
	e.t.Helper()
	return Value[int](
		e,
		`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`,
		table,
		column,
	) > 0
}

// Value runs a single-row, single-column query and returns the result, e.g.
//
//	name := Value[string](m, `SELECT display_name FROM downloads WHERE gid = ?`, "a")
func Value[T any](e *Env, query string, args ...any) T {
	e.t.Helper()
	var v T
	err := e.DB.QueryRowContext(e.ctx, query, args...).Scan(&v)
	if err != nil {
		e.t.Fatalf("query %q: %v", query, err)
	}
	return v
}

func (e *Env) requireVersion(want int64) {
	e.t.Helper()
	got, err := e.p.GetDBVersion(e.ctx)
	if err != nil {
		e.t.Fatalf("read goose version: %v", err)
	}
	if got != want {
		e.t.Fatalf("goose version = %d, want %d", got, want)
	}
}

func newEnv(t *testing.T, version int64) *Env {
	t.Helper()
	ctx := context.Background()
	db := openSQLite(t)
	p := newProvider(t, db)

	// Bring the schema to the state just before the migration under test.
	var prev int64
	for _, s := range p.ListSources() {
		if s.Version < version && s.Version > prev {
			prev = s.Version
		}
	}
	if prev > 0 {
		_, err := p.UpTo(ctx, prev)
		if err != nil {
			t.Fatalf("migrate to %d: %v", prev, err)
		}
	}
	return &Env{DB: db, t: t, ctx: ctx, p: p, version: version, prev: prev} //nolint
}

// openSQLite opens a fresh file-backed database. A file (rather than :memory:)
// is used because every pooled connection to :memory: would see its own empty
// database.
func openSQLite(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open(sqliteDriver, filepath.Join(t.TempDir(), "migrations.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { db.Close() }) //nolint
	return db
}

// newProvider returns a goose provider over every migration registered through
// goose.AddMigrationContext. Providers hold no global state, so subtests can
// run in parallel.
func newProvider(t *testing.T, db *sql.DB) *goose.Provider {
	t.Helper()
	p, err := goose.NewProvider(goose.DialectSQLite3, db, nil)
	if err != nil {
		t.Fatalf("goose.NewProvider: %v", err)
	}
	return p
}

// TestMigrations runs every registered per-migration test as its own subtest,
// each on its own fresh database.
func TestMigrations(t *testing.T) {
	t.Parallel()
	for _, v := range migrationTests.versions() {
		v, mt := v, migrationTests.tests[v]
		t.Run(mt.name, func(t *testing.T) {
			t.Parallel()
			m := newEnv(t, v)
			mt.fn(t, m)
			if !m.upCalled {
				t.Fatal("test never called m.Up(), so it did not exercise the migration")
			}
		})
	}
}

// TestEveryMigrationHasATest makes forgetting the test file a failure, and
// catches test files whose number doesn't match any migration.
func TestEveryMigrationHasATest(t *testing.T) {
	t.Parallel()
	p := newProvider(t, openSQLite(t))

	known := map[int64]bool{}
	for _, s := range p.ListSources() {
		known[s.Version] = true
		if _, ok := migrationTests.tests[s.Version]; !ok {
			t.Errorf("migration %s has no test: add %s_test.go calling migrationTests.Add",
				filepath.Base(s.Path), strings.TrimSuffix(filepath.Base(s.Path), ".go"))
		}
	}
	for v, mt := range migrationTests.tests {
		if !known[v] {
			t.Errorf("%s_test.go matches no registered migration (version %d)", mt.name, v)
		}
	}
}

// TestRoundTripAllMigrations goes all the way up, all the way down, and up again,
// checking that a full rollback leaves nothing behind. It replaces hard-coded
// "roll back N times" checks, so it keeps working as migrations are added.
func TestRoundTripAllMigrations(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openSQLite(t)
	p := newProvider(t, db)

	var latest int64
	for _, s := range p.ListSources() {
		if s.Version > latest {
			latest = s.Version
		}
	}

	up := func() {
		t.Helper()
		_, err := p.Up(ctx)
		if err != nil {
			t.Fatalf("Up: %v", err)
		}
		if got, _ := p.GetDBVersion(ctx); got != latest {
			t.Fatalf("version after Up = %d, want %d", got, latest)
		}
	}
	down := func() {
		t.Helper()
		_, err := p.DownTo(ctx, 0)
		if err != nil {
			t.Fatalf("DownTo(0): %v", err)
		}
		if got, _ := p.GetDBVersion(ctx); got != 0 {
			t.Fatalf("version after DownTo(0) = %d, want 0", got)
		}
		rows, err := db.QueryContext(ctx, `
			SELECT type || ' ' || name FROM sqlite_master
			WHERE name NOT LIKE 'sqlite_%' AND name != 'goose_db_version'`)
		if err != nil {
			t.Fatalf("list leftovers: %v", err)
		}
		defer rows.Close()
		for rows.Next() {
			var s string
			_ = rows.Scan(&s)
			t.Errorf("full rollback left behind: %s", s)
		}

		if rows.Err() != nil {
			t.Fatalf("list leftovers: %v", rows.Err())
		}
	}

	up()
	down()
	up()
}
