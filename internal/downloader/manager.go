// Package downloader manages an aria2 download session and tracks active downloads.
package downloader

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"pull/internal/aria2"
	"pull/internal/config"
	"pull/internal/mathops"
	"pull/internal/unit"
)

// ErrEmptyURI is returned when AddURI is called without a non-empty URI.
var ErrEmptyURI = errors.New("downloader: empty URI")

// Entry holds the tracked state and scalar metadata of a download.
type Entry struct {
	GID             aria2.GID
	Seq             uint64
	Status          aria2.Status
	TotalLength     unit.DataSize
	CompletedLength unit.DataSize
	DownloadSpeed   unit.DataSpeed
	UploadSpeed     unit.DataSpeed
	Connections     int
	ErrorCode       int
	Dir             string
	NumFiles        int
}

// EntryFromInfo builds an Entry from an aria2 download snapshot.
func EntryFromInfo(gid aria2.GID, seq uint64, info aria2.DownloadInfo) Entry {
	return Entry{
		GID:             gid,
		Seq:             seq,
		Status:          info.Status,
		TotalLength:     info.TotalLength,
		CompletedLength: info.CompletedLength,
		DownloadSpeed:   info.DownloadSpeed,
		UploadSpeed:     info.UploadSpeed,
		Connections:     info.Connections,
		ErrorCode:       info.ErrorCode,
		Dir:             info.Dir,
		NumFiles:        info.NumFiles,
	}
}

// NeedsPoll reports whether the download can still change without a new event.
func (e Entry) NeedsPoll() bool {
	return e.Status == aria2.StatusActive || e.Status == aria2.StatusWaiting
}

// Config configures a Manager.
type Config struct {
	Aria2Options map[string]string
	PollInterval time.Duration
	OnChange     func([]Entry)
}

// Manager coordinates an aria2 session, download state tracking, and polling.
type Manager struct {
	session      *aria2.Session
	pollInterval time.Duration
	cancel       context.CancelFunc
	wg           sync.WaitGroup

	mu        sync.Mutex
	nextSeq   uint64
	entries   map[aria2.GID]Entry
	onChange  func([]Entry)
	closeOnce sync.Once
	closeErr  error
}

// New initializes aria2, opens a session, and starts background processing.
func New(parent context.Context, cfg Config) (*Manager, error) {
	if err := aria2.Init(); err != nil {
		return nil, err
	}

	interval := cfg.PollInterval
	if interval <= 0 {
		interval = config.ProgressInterval
	}

	ctx, cancel := context.WithCancel(parent)
	m := &Manager{
		session:      nil,
		pollInterval: interval,
		cancel:       cancel,
		wg:           sync.WaitGroup{},
		mu:           sync.Mutex{},
		nextSeq:      0,
		entries:      make(map[aria2.GID]Entry),
		onChange:     cfg.OnChange,
		closeOnce:    sync.Once{},
		closeErr:     nil,
	}

	session, err := aria2.NewSession(cfg.Aria2Options, aria2.Config{
		KeepRunning: true,
		OnEvent: func(s *aria2.Session, event aria2.Event, gid aria2.GID) {
			if ctx.Err() != nil {
				return
			}
			m.handleEvent(s, event, gid)
		},
	})
	if err != nil {
		cancel()
		return nil, err
	}
	m.session = session

	m.wg.Go(func() {
		if err := session.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("failed to run aria2 session", "error", err)
		} else {
			slog.Info("stopped aria2 session")
		}
	})

	m.wg.Go(func() {
		m.pollLoop(ctx)
	})

	return m, nil
}

// SetOnChange registers a callback invoked with the ordered snapshot whenever entries change.
func (m *Manager) SetOnChange(fn func([]Entry)) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

// AddURI validates and queues a download, returning its GID.
func (m *Manager) AddURI(uris []string, opts aria2.Options) (aria2.GID, error) {
	cleaned := make([]string, 0, len(uris))
	for _, u := range uris {
		if trimmed := strings.TrimSpace(u); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) == 0 {
		return 0, ErrEmptyURI
	}

	gid, err := m.session.AddURI(cleaned, opts)
	if err != nil {
		return 0, err
	}

	if info, err := m.session.Info(gid); err == nil {
		m.upsert(gid, info)
	}
	return gid, nil
}

// Pause pauses a download and updates its tracked state.
func (m *Manager) Pause(gid aria2.GID, force bool) error {
	if err := m.session.Pause(gid, force); err != nil {
		return err
	}
	if info, err := m.session.Info(gid); err == nil {
		m.upsert(gid, info)
	}
	return nil
}

// Unpause resumes a paused download and updates its tracked state.
func (m *Manager) Unpause(gid aria2.GID) error {
	if err := m.session.Unpause(gid); err != nil {
		return err
	}
	if info, err := m.session.Info(gid); err == nil {
		m.upsert(gid, info)
	}
	return nil
}

// Remove stops and removes a download from the session and tracked list.
func (m *Manager) Remove(gid aria2.GID, force bool) error {
	if err := m.session.Remove(gid, force); err != nil && !errors.Is(err, aria2.ErrNotFound) {
		return err
	}
	m.remove(gid)
	return nil
}

// Snapshot returns a copy of all tracked downloads in insertion order.
func (m *Manager) Snapshot() []Entry {
	m.mu.Lock()
	snapshot := m.snapshotLocked()
	m.mu.Unlock()
	return snapshot
}

// Close stops background loops and closes the underlying aria2 session.
func (m *Manager) Close() error {
	m.closeOnce.Do(func() {
		m.cancel()
		m.wg.Wait()
		if m.session != nil {
			if _, err := m.session.Close(); err != nil && !errors.Is(err, aria2.ErrClosed) {
				m.closeErr = err
			}
		}
	})
	return m.closeErr
}

func (m *Manager) handleEvent(s *aria2.Session, event aria2.Event, gid aria2.GID) {
	info, err := s.Info(gid)
	if err != nil {
		if errors.Is(err, aria2.ErrNotFound) {
			m.remove(gid)
			return
		}
		slog.Warn("failed to read download info on event", "gid", gid, "event", event, "error", err)
		return
	}

	slog.Info(
		"download update",
		"gid", gid,
		"event", event,
		"status", info.Status,
		"progress", mathops.RatToFloat64(info.CompletedLength, info.TotalLength)*100,
		"download_speed", info.DownloadSpeed,
	)
	m.upsert(gid, info)
}

func (m *Manager) pollLoop(ctx context.Context) {
	ticker := time.NewTicker(m.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.pollOnce()
		}
	}
}

func (m *Manager) pollOnce() {
	m.mu.Lock()
	gids := make([]aria2.GID, 0, len(m.entries))
	for gid, entry := range m.entries {
		if entry.NeedsPoll() {
			gids = append(gids, gid)
		}
	}
	m.mu.Unlock()

	if len(gids) == 0 {
		return
	}

	type update struct {
		gid  aria2.GID
		info aria2.DownloadInfo
	}
	updates := make([]update, 0, len(gids))
	for _, gid := range gids {
		info, err := m.session.Info(gid)
		if err == nil {
			updates = append(updates, update{gid: gid, info: info})
		}
	}
	if len(updates) == 0 {
		return
	}

	var (
		snapshot []Entry
		onChange func([]Entry)
		changed  bool
	)

	m.mu.Lock()
	for _, u := range updates {
		existing, exists := m.entries[u.gid]
		if !exists {
			continue
		}
		next := EntryFromInfo(u.gid, existing.Seq, u.info)
		if next != existing {
			m.entries[u.gid] = next
			changed = true
		}
	}
	if changed {
		snapshot = m.snapshotLocked()
		onChange = m.onChange
	}
	m.mu.Unlock()

	if changed && onChange != nil {
		onChange(snapshot)
	}
}

func (m *Manager) upsert(gid aria2.GID, info aria2.DownloadInfo) {
	m.mu.Lock()
	existing, exists := m.entries[gid]
	seq := existing.Seq
	if !exists {
		m.nextSeq++
		seq = m.nextSeq
	}
	next := EntryFromInfo(gid, seq, info)
	if exists && next == existing {
		m.mu.Unlock()
		return
	}
	m.entries[gid] = next
	snapshot := m.snapshotLocked()
	onChange := m.onChange
	m.mu.Unlock()

	if onChange != nil {
		onChange(snapshot)
	}
}

func (m *Manager) remove(gid aria2.GID) {
	m.mu.Lock()
	if _, exists := m.entries[gid]; !exists {
		m.mu.Unlock()
		return
	}
	delete(m.entries, gid)
	snapshot := m.snapshotLocked()
	onChange := m.onChange
	m.mu.Unlock()

	if onChange != nil {
		onChange(snapshot)
	}
}

func (m *Manager) snapshotLocked() []Entry {
	out := make([]Entry, 0, len(m.entries))
	for _, entry := range m.entries {
		out = append(out, entry)
	}
	slices.SortFunc(out, func(a, b Entry) int {
		return cmp.Compare(a.Seq, b.Seq)
	})
	return out
}
