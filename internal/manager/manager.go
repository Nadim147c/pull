package manager

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"uuid"

	"pull/internal/config"
	"pull/internal/sources"
	"pull/internal/unit"

	"github.com/spf13/pathologize"

	"github.com/adrg/xdg"
)

var (
	// ErrNotFound is returned when a download ID is unknown.
	ErrNotFound = errors.New("download not found")
	// ErrExists is returned when the destination exists and Overwrite is unset.
	ErrExists = errors.New("destination already exists")
)

// Progress is a snapshot of one running download.
type Progress struct {
	ID          uuid.UUID
	URL         string // credentials removed
	Dest        string
	Total       unit.DataSize // bytes, -1 if unknown
	Done        unit.DataSize // bytes safely stored so far
	ChunksTotal int
	ChunksDone  int
	Assembling  bool  // all chunks are in; the final file is being written
	Finished    bool  // last report for this download
	Err         error // set on the final report if the download failed
}

// Request describes one download.
type Request struct {
	// URL of the file. Ignored when ID is set.
	URL string
	// Dest is the output file. It may also be an existing directory or end
	// with a slash, in which case the file name is taken from the server/URL.
	// Empty means "current directory".
	Dest string
	// ID resumes the download with this ID (see Manager.Pending). If the
	// remote file changed in the meantime the download restarts under the
	// same ID.
	ID uuid.UUID
	// Overwrite allows replacing an existing destination file.
	Overwrite bool
}

// Result describes a finished download.
type Result struct {
	ID           uuid.UUID
	Dest         string
	Size         int64
	Chunks       int
	ReusedChunks int // chunks that were already on disk from an earlier run
	Elapsed      time.Duration
}

// Status describes an unfinished download found on disk.
type Status struct {
	Manifest   *Manifest
	BytesDone  unit.DataSize
	ChunksDone int
}

// Manager runs downloads. It is safe for concurrent use; connection limits
// are shared by all downloads started through the same Manager.
type Manager struct {
	store      *store
	sources    map[string]sources.Source
	limiter    *serverLimiter
	OnProgress func(Progress)
}

// NewManager creates a Manager and the state directory if needed.
func NewManager() *Manager {
	root := filepath.Join(xdg.DataHome, "pull", "downloads")
	st := newStore(root)
	return &Manager{
		store:   st,
		sources: sources.DefaultSources(),
		limiter: newServerLimiter(config.Config.Int(config.KeyMaxConnsPerServer)),
	}
}

// StateDir returns the directory where in-progress downloads live.
func (m *Manager) StateDir() string { return m.store.root }

// Pending lists unfinished downloads (e.g. left over after a crash).
func (m *Manager) Pending() ([]Status, error) {
	list, err := m.store.list()
	if err != nil {
		return nil, err
	}
	out := make([]Status, 0, len(list))
	for _, mf := range list {
		var done unit.DataSize
		var doneChunks int
		for _, c := range mf.Chunks {
			done += c.Done
			if c.Done == c.End-c.Start {
				doneChunks++
			}
		}
		out = append(out, Status{
			Manifest:   mf,
			BytesDone:  done,
			ChunksDone: doneChunks,
		})
	}
	return out, nil
}

// Discard deletes an unfinished download and everything stored for it.
func (m *Manager) Discard(id uuid.UUID) error {
	if _, err := m.store.load(id); err != nil {
		return err
	}
	return m.store.remove(id)
}

// Download runs a download to completion. It blocks; run it in a goroutine
// (several at once is fine) to download multiple files. If ctx is cancelled,
// or the process dies, everything downloaded so far stays on disk and the
// download can be continued with Request{ID: id}, or by repeating the same
// URL and destination.
func (m *Manager) Download(ctx context.Context, req Request) (*Result, error) {
	started := time.Now()

	d, err := m.prepare(ctx, req)
	if err != nil {
		return nil, err
	}
	d.onProgress = m.OnProgress

	doneChunksLen := 0
	var pending []int
	for i, chunk := range d.mf.Chunks {
		d.doneBytes.Add(int64(chunk.Done))
		if chunk.Done == chunk.End-chunk.Start {
			d.doneChunks.Add(1)
			doneChunksLen++
		} else {
			pending = append(pending, i)
		}
	}
	reused := doneChunksLen - len(pending)

	slog.Debug("fetching all pending chunks", "count", len(pending))
	finish := d.startReporter()
	var total int64
	if len(pending) > 0 {
		err = d.fetchAll(ctx, pending)
	}

	finish(err)
	if err != nil {
		return nil, err
	}

	err = os.Rename(d.mf.Dest+".part", d.mf.Dest)
	if err != nil {
		return nil, err
	}

	return &Result{
		ID:           d.mf.ID,
		Dest:         d.mf.Dest,
		Size:         total,
		Chunks:       len(d.mf.Chunks),
		ReusedChunks: reused,
		Elapsed:      time.Since(started),
	}, nil
}

// prepare resolves the remote file and finds or creates the manifest.
func (m *Manager) prepare(ctx context.Context, req Request) (*download, error) {
	var mf *Manifest
	if req.ID != uuid.Nil() {
		slog.Debug("resume requested", "reason", "id is not nil", "id", req.ID)
		var err error
		if mf, err = m.store.load(req.ID); err != nil {
			return nil, err
		}
		req.URL, req.Dest = mf.URL, mf.Dest
	}

	u, err := url.Parse(req.URL)
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}

	slog.Debug("parsed url", "url", u)

	src, ok := m.sources[strings.ToLower(u.Scheme)]
	if !ok {
		return nil, fmt.Errorf("unsupported protocol %q", u.Scheme)
	}

	slog.Debug("got source", "source", src)
	d := &download{m: m, u: u, src: src, key: sources.ServerKey(u)}

	d.remote, err = m.stat(ctx, d)
	if err != nil {
		return nil, err
	}

	slog.Debug("remote found", "url", d.u.Redacted(), "remote", d.remote)

	needPlan := false
	if mf == nil {
		dest, err := resolveDest(req.Dest, d.remote, u)
		if err != nil {
			return nil, err
		}

		if prev := m.store.findPending(req.URL, dest); prev != nil {
			slog.Info("prev manifest found", "id", prev.ID)
			mf = prev // same URL + destination: resume instead of starting over
		} else {
			if !req.Overwrite {
				if _, err := os.Stat(dest); err == nil {
					return nil, fmt.Errorf("%w: %s", ErrExists, dest)
				}
			}
			id := uuid.NewV7()
			mf = &Manifest{Version: 1, ID: id, URL: req.URL, Dest: dest, Created: time.Now().UTC()}
			needPlan = true
		}
	}

	slog.Debug("manifest determined", "manifest", mf)

	if !needPlan && !mf.matches(d.remote) {
		slog.Warn("remote file changed", "id", mf.ID, "url", mf.URL)
		// The file changed on the server: old chunks are worthless.
		if err := m.store.remove(mf.ID); err != nil {
			return nil, err
		}
		needPlan = true
	}

	if needPlan {
		low, high := config.Config.DataSize(config.KeyMinChunkSize), config.Config.DataSize(config.KeyMaxChunkSize)
		mf.Size = d.remote.Size
		mf.AcceptRanges = d.remote.AcceptRanges
		mf.Validator = d.remote.Validator
		mf.Chunks = planChunks(d.remote.Size, d.remote.AcceptRanges, low, high)
		slog.Info("planned download chunks", "chunks", len(mf.Chunks))
		mf.State = stateDownloading
		err := m.store.save(mf)
		if err != nil {
			return nil, err
		}
	}

	slog.Info("finalizing download", "manifest", mf)

	d.mf = mf
	return d, nil
}

// stat asks the source for metadata, counting as one connection to the server.
func (m *Manager) stat(ctx context.Context, d *download) (*sources.Remote, error) {
	ctx, cancel := context.WithTimeout(ctx, config.Config.Duration(config.KeyStatTimeout))
	defer cancel()

	release, err := m.limiter.acquire(ctx, d.key)
	if err != nil {
		return nil, err
	}
	defer release()

	slog.Debug("requseting source stat", "url", d.u.Redacted())
	r, err := d.src.Stat(ctx, d.u)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", d.u.Redacted(), err)
	}
	return r, nil
}

// resolveDest turns Request.Dest into an absolute output path.
func resolveDest(dest string, r *sources.Remote, u *url.URL) (string, error) {
	dir := ""
	if dest != "" {
		isDir := strings.HasSuffix(dest, "/") || strings.HasSuffix(dest, string(filepath.Separator))
		if fi, err := os.Stat(dest); err == nil && fi.IsDir() {
			isDir = true
		}
		if isDir {
			dir, dest = dest, ""
		}
	}
	if dest == "" {
		name := r.Filename
		if name == "" {
			name = pathologize.Clean(path.Base(u.Path))
		}
		if name == "" {
			name = "download"
		}
		dest = filepath.Join(dir, name)
	}
	return filepath.Abs(dest)
}
