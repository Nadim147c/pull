// Package model provides SQLite persistence models and repositories.
package model

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"pull/internal/aria2"
	"pull/internal/unit"
)

// Download represents a persisted download history record.
type Download struct {
	ID              int64
	GID             aria2.GID
	DisplayName     string
	URIs            []string
	Options         aria2.Options
	Status          aria2.Status
	TotalLength     unit.DataSize
	CompletedLength unit.DataSize
	ErrorCode       int
	Dir             string
	NumFiles        int
	CreatedAt       time.Time
	UpdatedAt       time.Time
	CompletedAt     *time.Time
}

// DownloadState holds the mutable progress and status fields of a download.
type DownloadState struct {
	DisplayName     string
	Status          aria2.Status
	TotalLength     unit.DataSize
	CompletedLength unit.DataSize
	ErrorCode       int
	Dir             string
	NumFiles        int
}

// DownloadStore persists download history records in SQLite.
type downloadStore struct {
	db *sql.DB
}

type DownloadStore interface {
	Create(ctx context.Context, d *Download) error
	Delete(ctx context.Context, id int64) error
	GetByGID(ctx context.Context, gid aria2.GID) (Download, error)
	GetByID(ctx context.Context, id int64) (Download, error)
	List(ctx context.Context) ([]Download, error)
	ListUnfinished(ctx context.Context) ([]Download, error)
	Update(ctx context.Context, d *Download) error
	UpdateStateByGID(ctx context.Context, gid aria2.GID, state DownloadState) error
	UpdateStatusByGID(ctx context.Context, gid aria2.GID, status aria2.Status) error
}

// NewDownloadStore creates a DownloadStore backed by conn.
func NewDownloadStore(conn *sql.DB) DownloadStore {
	return &downloadStore{db: conn}
}

// Create inserts a new download record and populates d.ID and default timestamps.
func (s *downloadStore) Create(ctx context.Context, d *Download) error {
	now := time.Now().UTC()
	if d.CreatedAt.IsZero() {
		d.CreatedAt = now
	}
	if d.UpdatedAt.IsZero() {
		d.UpdatedAt = d.CreatedAt
	}
	if d.Status == aria2.StatusComplete && d.CompletedAt == nil {
		completed := d.UpdatedAt
		d.CompletedAt = &completed
	}

	urisJSON, err := marshalURIs(d.URIs)
	if err != nil {
		return err
	}
	optsJSON, err := marshalOptions(d.Options)
	if err != nil {
		return err
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO downloads (
			gid, display_name, uris, options, status, total_length, completed_length,
			error_code, dir, num_files, created_at, updated_at, completed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		d.GID.String(),
		d.DisplayName,
		urisJSON,
		optsJSON,
		d.Status.String(),
		int64(d.TotalLength),
		int64(d.CompletedLength),
		d.ErrorCode,
		d.Dir,
		d.NumFiles,
		d.CreatedAt.UTC().UnixNano(),
		d.UpdatedAt.UTC().UnixNano(),
		nullableUnixNano(d.CompletedAt),
	)
	if err != nil {
		return fmt.Errorf("model: insert download: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("model: read inserted download id: %w", err)
	}
	d.ID = id
	return nil
}

// GetByID returns the download record with the given ID, or sql.ErrNoRows if absent.
func (s *downloadStore) GetByID(ctx context.Context, id int64) (Download, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT
			id, gid, display_name, uris, options, status, total_length, completed_length,
			error_code, dir, num_files, created_at, updated_at, completed_at
		FROM downloads
		WHERE id = ?
	`, id)
	return scanDownload(row)
}

// GetByGID returns the download record with the given GID, or sql.ErrNoRows if absent.
func (s *downloadStore) GetByGID(ctx context.Context, gid aria2.GID) (Download, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT
			id, gid, display_name, uris, options, status, total_length, completed_length,
			error_code, dir, num_files, created_at, updated_at, completed_at
		FROM downloads
		WHERE gid = ?
	`, gid.String())
	return scanDownload(row)
}

// List returns all download records ordered by insertion ID.
func (s *downloadStore) List(ctx context.Context) ([]Download, error) {
	return s.queryDownloads(ctx, `
		SELECT
			id, gid, display_name, uris, options, status, total_length, completed_length,
			error_code, dir, num_files, created_at, updated_at, completed_at
		FROM downloads
		ORDER BY id ASC
	`)
}

// ListUnfinished returns active and waiting downloads ordered by insertion ID.
func (s *downloadStore) ListUnfinished(ctx context.Context) ([]Download, error) {
	return s.queryDownloads(ctx, `
		SELECT
			id, gid, display_name, uris, options, status, total_length, completed_length,
			error_code, dir, num_files, created_at, updated_at, completed_at
		FROM downloads
		WHERE status IN (?, ?)
		ORDER BY id ASC
	`, aria2.StatusActive.String(), aria2.StatusWaiting.String())
}

// Update updates all mutable fields of the download identified by d.ID.
func (s *downloadStore) Update(ctx context.Context, d *Download) error {
	now := time.Now().UTC()
	if d.UpdatedAt.IsZero() {
		d.UpdatedAt = now
	}
	if d.Status == aria2.StatusComplete && d.CompletedAt == nil {
		completed := d.UpdatedAt
		d.CompletedAt = &completed
	}

	urisJSON, err := marshalURIs(d.URIs)
	if err != nil {
		return err
	}
	optsJSON, err := marshalOptions(d.Options)
	if err != nil {
		return err
	}

	res, err := s.db.ExecContext(ctx, `
		UPDATE downloads
		SET
			gid = ?,
			display_name = ?,
			uris = ?,
			options = ?,
			status = ?,
			total_length = ?,
			completed_length = ?,
			error_code = ?,
			dir = ?,
			num_files = ?,
			updated_at = ?,
			completed_at = ?
		WHERE id = ?
	`,
		d.GID.String(),
		d.DisplayName,
		urisJSON,
		optsJSON,
		d.Status.String(),
		int64(d.TotalLength),
		int64(d.CompletedLength),
		d.ErrorCode,
		d.Dir,
		d.NumFiles,
		d.UpdatedAt.UTC().UnixNano(),
		nullableUnixNano(d.CompletedAt),
		d.ID,
	)
	if err != nil {
		return fmt.Errorf("model: update download: %w", err)
	}
	return requireAffected(res)
}

// UpdateStateByGID updates mutable progress and status fields for the download with gid.
func (s *downloadStore) UpdateStateByGID(ctx context.Context, gid aria2.GID, state DownloadState) error {
	now := time.Now().UTC().UnixNano()
	var completedAt sql.NullInt64
	if state.Status == aria2.StatusComplete {
		completedAt = sql.NullInt64{Int64: now, Valid: true}
	}

	res, err := s.db.ExecContext(ctx, `
		UPDATE downloads
		SET
			display_name = ?,
			status = ?,
			total_length = ?,
			completed_length = ?,
			error_code = ?,
			dir = ?,
			num_files = ?,
			updated_at = ?,
			completed_at = COALESCE(completed_at, ?)
		WHERE gid = ?
	`,
		state.DisplayName,
		state.Status.String(),
		int64(state.TotalLength),
		int64(state.CompletedLength),
		state.ErrorCode,
		state.Dir,
		state.NumFiles,
		now,
		completedAt,
		gid.String(),
	)
	if err != nil {
		return fmt.Errorf("model: update download state: %w", err)
	}
	return requireAffected(res)
}

// UpdateStatusByGID sets only the status (and updated_at/completed_at) of the download with gid.
func (s *downloadStore) UpdateStatusByGID(ctx context.Context, gid aria2.GID, status aria2.Status) error {
	now := time.Now().UTC().UnixNano()
	var completedAt sql.NullInt64
	if status == aria2.StatusComplete {
		completedAt = sql.NullInt64{Int64: now, Valid: true}
	}

	res, err := s.db.ExecContext(ctx, `
		UPDATE downloads
		SET
			status = ?,
			updated_at = ?,
			completed_at = COALESCE(completed_at, ?)
		WHERE gid = ?
	`,
		status.String(),
		now,
		completedAt,
		gid.String(),
	)
	if err != nil {
		return fmt.Errorf("model: update download status: %w", err)
	}
	return requireAffected(res)
}

// Delete removes the download record with the given ID, or returns sql.ErrNoRows if absent.
func (s *downloadStore) Delete(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM downloads WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("model: delete download: %w", err)
	}
	return requireAffected(res)
}

func (s *downloadStore) queryDownloads(ctx context.Context, query string, args ...any) ([]Download, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("model: query downloads: %w", err)
	}
	defer rows.Close()

	var out []Download
	for rows.Next() {
		d, err := scanDownload(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("model: iterate downloads: %w", err)
	}
	return out, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanDownload(scanner rowScanner) (Download, error) {
	var (
		d           Download
		gidStr      string
		urisJSON    string
		optsJSON    string
		statusStr   string
		totalLen    int64
		completed   int64
		createdNano int64
		updatedNano int64
		doneNano    sql.NullInt64
	)

	err := scanner.Scan(
		&d.ID,
		&gidStr,
		&d.DisplayName,
		&urisJSON,
		&optsJSON,
		&statusStr,
		&totalLen,
		&completed,
		&d.ErrorCode,
		&d.Dir,
		&d.NumFiles,
		&createdNano,
		&updatedNano,
		&doneNano,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Download{}, sql.ErrNoRows
		}
		return Download{}, fmt.Errorf("model: scan download: %w", err)
	}

	gid, err := aria2.ParseGID(gidStr)
	if err != nil {
		return Download{}, err
	}
	status, err := parseStatus(statusStr)
	if err != nil {
		return Download{}, err
	}
	uris, err := unmarshalURIs(urisJSON)
	if err != nil {
		return Download{}, err
	}
	opts, err := unmarshalOptions(optsJSON)
	if err != nil {
		return Download{}, err
	}

	d.GID = gid
	d.URIs = uris
	d.Options = opts
	d.Status = status
	d.TotalLength = unit.DataSize(totalLen)
	d.CompletedLength = unit.DataSize(completed)
	d.CreatedAt = time.Unix(0, createdNano).UTC()
	d.UpdatedAt = time.Unix(0, updatedNano).UTC()
	if doneNano.Valid {
		t := time.Unix(0, doneNano.Int64).UTC()
		d.CompletedAt = &t
	}
	return d, nil
}

func marshalURIs(uris []string) (string, error) {
	if uris == nil {
		uris = []string{}
	}
	b, err := json.Marshal(uris)
	if err != nil {
		return "", fmt.Errorf("model: marshal uris: %w", err)
	}
	return string(b), nil
}

func unmarshalURIs(raw string) ([]string, error) {
	var uris []string
	if err := json.Unmarshal([]byte(raw), &uris); err != nil {
		return nil, fmt.Errorf("model: unmarshal uris: %w", err)
	}
	return uris, nil
}

func marshalOptions(opts aria2.Options) (string, error) {
	if opts == nil {
		opts = aria2.Options{}
	}
	b, err := json.Marshal(opts)
	if err != nil {
		return "", fmt.Errorf("model: marshal options: %w", err)
	}
	return string(b), nil
}

func unmarshalOptions(raw string) (aria2.Options, error) {
	var opts aria2.Options
	if err := json.Unmarshal([]byte(raw), &opts); err != nil {
		return nil, fmt.Errorf("model: unmarshal options: %w", err)
	}
	return opts, nil
}

func parseStatus(s string) (aria2.Status, error) {
	switch s {
	case "active":
		return aria2.StatusActive, nil
	case "waiting":
		return aria2.StatusWaiting, nil
	case "paused":
		return aria2.StatusPaused, nil
	case "complete":
		return aria2.StatusComplete, nil
	case "error":
		return aria2.StatusError, nil
	case "removed":
		return aria2.StatusRemoved, nil
	default:
		return 0, fmt.Errorf("model: unknown download status %q", s)
	}
}

func nullableUnixNano(t *time.Time) sql.NullInt64 {
	if t == nil || t.IsZero() {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: t.UTC().UnixNano(), Valid: true}
}

func requireAffected(res sql.Result) error {
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("model: rows affected: %w", err)
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}
