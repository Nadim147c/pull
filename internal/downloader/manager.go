// Package downloader manages an aria2 download session and tracks active downloads.
package downloader

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"pull/internal/aria2"
	"pull/internal/config"
	"pull/internal/mathops"
	"pull/internal/model"
	"pull/internal/sliceutils"
	"pull/internal/unit"
)

// ErrEmptyURI is returned when AddURI is called without a non-empty URI.
var ErrEmptyURI = errors.New("downloader: empty URI")

// ErrStoreUnavailable is returned when an operation requires a configured store.
var ErrStoreUnavailable = errors.New("downloader: store unavailable")

// Entry holds the tracked state and scalar metadata of a download.
type Entry struct {
	ID              int64
	GID             aria2.GID
	Seq             uint64
	DisplayName     string
	Status          aria2.Status
	TotalLength     unit.DataSize
	CompletedLength unit.DataSize
	DownloadSpeed   unit.DataSpeed
	UploadSpeed     unit.DataSpeed
	Connections     int
	ErrorCode       int
	Dir             string
	NumFiles        int
	Files           []string
}

// EntryFromInfo builds an Entry from an aria2 download snapshot.
func EntryFromInfo(id int64, gid aria2.GID, seq uint64, info aria2.DownloadInfo) Entry {
	var fileName string
	for _, f := range info.Files {
		if fileName == "" || len(f.Path) < len(fileName) {
			fileName = f.Path
		}
	}
	return Entry{
		ID:              id,
		GID:             gid,
		Seq:             seq,
		DisplayName:     info.DisplayName,
		Status:          info.Status,
		TotalLength:     info.TotalLength,
		CompletedLength: info.CompletedLength,
		DownloadSpeed:   info.DownloadSpeed,
		UploadSpeed:     info.UploadSpeed,
		Connections:     info.Connections,
		ErrorCode:       info.ErrorCode,
		Dir:             info.Dir,
		NumFiles:        info.NumFiles,
		Files:           aria2.FilePaths(info.Files),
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
	Store        model.DownloadStore
	OnChange     func([]Entry)
}

// manager coordinates an aria2 session, download state tracking, and polling.
type manager struct {
	session      *aria2.Session
	store        model.DownloadStore
	pollInterval time.Duration
	ctx          context.Context
	cancel       context.CancelFunc
	wg           sync.WaitGroup

	persistMu sync.Mutex

	mu        sync.Mutex
	nextSeq   uint64
	nextID    int64
	entries   map[int64]Entry
	gidToID   map[aria2.GID]int64
	onChange  func([]Entry)
	closeOnce sync.Once
	closeErr  error
}

type Manager interface {
	AddURI(uris []string, opts aria2.Options) (int64, error)
	Close() error
	Pause(id int64, force bool) error
	Remove(id int64, force bool) error
	Restart(id int64) error
	SetOnChange(fn func([]Entry))
	Snapshot() []Entry
	Unpause(id int64) error
}

var _ Manager = (*manager)(nil)

// New initializes aria2, opens a session, restores history, and starts background processing.
func New(parent context.Context, cfg Config) (Manager, error) {
	err := aria2.Init()
	if err != nil {
		return nil, err
	}

	interval := cfg.PollInterval
	if interval <= 0 {
		interval = config.ProgressInterval
	}

	ctx, cancel := context.WithCancel(parent)
	m := &manager{
		session:      nil,
		store:        cfg.Store,
		pollInterval: interval,
		ctx:          ctx,
		cancel:       cancel,
		wg:           sync.WaitGroup{},
		persistMu:    sync.Mutex{},
		mu:           sync.Mutex{},
		nextSeq:      0,
		nextID:       0,
		entries:      make(map[int64]Entry),
		gidToID:      make(map[aria2.GID]int64),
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

	err = m.restoreHistory(ctx)
	if err != nil {
		cancel()
		_, closeErr := session.Close()
		if closeErr != nil && !errors.Is(closeErr, aria2.ErrClosed) {
			slog.Warn("failed to close aria2 session after restore error", "error", closeErr)
		}
		return nil, err
	}

	m.wg.Go(func() {
		runErr := session.Run(ctx)
		if runErr != nil && !errors.Is(runErr, context.Canceled) {
			slog.Error("failed to run aria2 session", "error", runErr)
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
func (m *manager) SetOnChange(fn func([]Entry)) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

// AddURI validates and queues a download, returning its ID.
func (m *manager) AddURI(uris []string, opts aria2.Options) (int64, error) {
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

	info, infoErr := m.session.Info(gid)
	id := m.persistNew(gid, cleaned, opts, info, infoErr == nil)
	if infoErr == nil {
		m.upsert(id, gid, info)
	}
	return id, nil
}

// Pause pauses a download and updates its tracked state.
func (m *manager) Pause(id int64, force bool) error {
	gid, err := m.lookupGID(id)
	if err != nil {
		return err
	}
	err = m.session.Pause(gid, force)
	if err != nil {
		return err
	}
	info, err := m.session.Info(gid)
	if err == nil {
		m.upsert(id, gid, info)
	}
	return nil
}

// Unpause resumes a paused download and updates its tracked state.
// If the download is not present in the aria2 session, it restarts from the store.
func (m *manager) Unpause(id int64) error {
	gid, err := m.lookupGID(id)
	if err != nil {
		return err
	}
	err = m.session.Unpause(gid)
	if err != nil {
		if errors.Is(err, aria2.ErrNotFound) {
			return m.Restart(id)
		}
		_, infoErr := m.session.Info(gid)
		if errors.Is(infoErr, aria2.ErrNotFound) {
			return m.Restart(id)
		}
		return err
	}
	info, err := m.session.Info(gid)
	if err == nil {
		m.upsert(id, gid, info)
	}
	return nil
}

// Restart restarts a download from its persisted record and updates its tracked state.
func (m *manager) Restart(id int64) error {
	if m.store == nil {
		return ErrStoreUnavailable
	}
	rec, err := m.store.GetByID(m.ctx, id)
	if err != nil {
		return err
	}

	if len(rec.URIs) > 0 {
		err = m.removeIfActive(rec.GID)
		if err != nil {
			return err
		}
	}

	var prevSeq uint64
	m.mu.Lock()
	if old, ok := m.entries[id]; ok {
		prevSeq = old.Seq
	}
	m.mu.Unlock()

	updated, restartErr := m.restartRecord(m.ctx, rec)
	m.replaceEntry(id, rec.GID, updated, prevSeq)
	return restartErr
}

// Remove stops and removes a download from the session and tracked list.
func (m *manager) Remove(id int64, force bool) error {
	gid, err := m.lookupGID(id)
	if err != nil {
		return err
	}
	err = m.session.Remove(gid, force)
	if err != nil && !errors.Is(err, aria2.ErrNotFound) {
		return err
	}
	m.remove(id)
	m.persistStatus(id, aria2.StatusRemoved)
	return nil
}

// Snapshot returns a copy of all tracked downloads in insertion order.
func (m *manager) Snapshot() []Entry {
	m.mu.Lock()
	snapshot := m.snapshotLocked()
	m.mu.Unlock()
	return snapshot
}

// Close stops background loops and closes the underlying aria2 session.
func (m *manager) Close() error {
	m.closeOnce.Do(func() {
		m.cancel()
		m.wg.Wait()
		if m.session != nil {
			_, err := m.session.Close()
			if err != nil && !errors.Is(err, aria2.ErrClosed) {
				m.closeErr = err
			}
		}
	})
	return m.closeErr
}

func (m *manager) lookupGID(id int64) (aria2.GID, error) {
	m.mu.Lock()
	entry, ok := m.entries[id]
	m.mu.Unlock()
	if ok && entry.GID != 0 {
		return entry.GID, nil
	}
	if m.store == nil {
		return 0, ErrStoreUnavailable
	}
	rec, err := m.store.GetByID(m.ctx, id)
	if err != nil {
		return 0, err
	}
	return rec.GID, nil
}

func (m *manager) handleEvent(s *aria2.Session, event aria2.Event, gid aria2.GID) {
	m.mu.Lock()
	id, known := m.gidToID[gid]
	m.mu.Unlock()

	info, err := s.Info(gid)
	if err != nil {
		if errors.Is(err, aria2.ErrNotFound) {
			if known {
				m.remove(id)
			}
			return
		}
		slog.Warn(
			"failed to read download info on event",
			"id",
			id,
			"gid",
			gid,
			"event",
			event,
			"error",
			err,
		)
		return
	}

	if !known {
		return
	}

	slog.Info(
		"download update",
		"id", id,
		"gid", gid,
		"event", event,
		"status", info.Status,
		"progress", mathops.RatToFloat64(info.CompletedLength, info.TotalLength)*100,
		"download_speed", info.DownloadSpeed,
	)
	m.upsert(id, gid, info)
}

func (m *manager) pollLoop(ctx context.Context) {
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

func (m *manager) pollOnce() {
	type target struct {
		id  int64
		gid aria2.GID
	}

	m.mu.Lock()
	targets := make([]target, 0, len(m.entries))
	for id, entry := range m.entries {
		if entry.NeedsPoll() && entry.GID != 0 {
			targets = append(targets, target{id: id, gid: entry.GID})
		}
	}
	m.mu.Unlock()

	if len(targets) == 0 {
		return
	}

	type update struct {
		id   int64
		gid  aria2.GID
		info aria2.DownloadInfo
	}
	updates := make([]update, 0, len(targets))
	for _, t := range targets {
		info, err := m.session.Info(t.gid)
		if err == nil {
			updates = append(updates, update{id: t.id, gid: t.gid, info: info})
		}
	}
	if len(updates) == 0 {
		return
	}

	var (
		snapshot  []Entry
		onChange  func([]Entry)
		changed   bool
		persisted []int64
	)

	m.mu.Lock()
	for _, u := range updates {
		existing, exists := m.entries[u.id]
		if !exists {
			continue
		}
		next := mergeEntry(u.id, existing, true, u.gid, existing.Seq, u.info)
		if !reflect.DeepEqual(next, existing) {
			m.entries[u.id] = next
			if u.gid != 0 {
				m.gidToID[u.gid] = u.id
			}
			changed = true
			if !samePersistentState(existing, next) {
				persisted = append(persisted, u.id)
			}
		}
	}
	if changed {
		snapshot = m.snapshotLocked()
		onChange = m.onChange
	}
	m.mu.Unlock()

	for _, id := range persisted {
		m.persistState(id)
	}
	if changed && onChange != nil {
		onChange(snapshot)
	}
}

func (m *manager) upsert(id int64, gid aria2.GID, info aria2.DownloadInfo) {
	m.mu.Lock()
	existing, exists := m.entries[id]
	seq := existing.Seq
	if !exists {
		m.nextSeq++
		seq = m.nextSeq
	}
	next := mergeEntry(id, existing, exists, gid, seq, info)
	persistentChanged := exists && !samePersistentState(existing, next)
	m.entries[id] = next
	if existing.GID != 0 && existing.GID != gid {
		delete(m.gidToID, existing.GID)
	}
	if gid != 0 {
		m.gidToID[gid] = id
	}
	snapshot := m.snapshotLocked()
	onChange := m.onChange
	m.mu.Unlock()

	if persistentChanged {
		m.persistState(id)
	}
	if onChange != nil {
		onChange(snapshot)
	}
}

func (m *manager) remove(id int64) {
	m.mu.Lock()
	entry, exists := m.entries[id]
	if !exists {
		m.mu.Unlock()
		return
	}
	delete(m.entries, id)
	if entry.GID != 0 {
		delete(m.gidToID, entry.GID)
	}
	snapshot := m.snapshotLocked()
	onChange := m.onChange
	m.mu.Unlock()

	if onChange != nil {
		onChange(snapshot)
	}
}

func (m *manager) restoreHistory(ctx context.Context) error {
	if m.store == nil {
		return nil
	}

	records, err := m.store.List(ctx)
	if err != nil {
		return err
	}

	for i := range records {
		rec := records[i]
		if rec.Status == aria2.StatusRemoved {
			continue
		}

		if rec.Status == aria2.StatusActive || rec.Status == aria2.StatusWaiting {
			var restartErr error
			rec, restartErr = m.restartRecord(ctx, rec)
			if restartErr != nil {
				slog.Warn(
					"failed to restore unfinished download",
					"id",
					rec.ID,
					"gid",
					rec.GID,
					"error",
					restartErr,
				)
			}
		}

		m.mu.Lock()
		m.nextSeq++
		if rec.ID > m.nextID {
			m.nextID = rec.ID
		}
		m.entries[rec.ID] = entryFromRecord(rec, m.nextSeq)
		if rec.GID != 0 {
			m.gidToID[rec.GID] = rec.ID
		}
		m.mu.Unlock()
	}
	return nil
}

func (m *manager) removeIfActive(gid aria2.GID) error {
	if gid == 0 {
		return nil
	}
	info, err := m.session.Info(gid)
	if errors.Is(err, aria2.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Status != aria2.StatusActive && info.Status != aria2.StatusWaiting &&
		info.Status != aria2.StatusPaused {
		return nil
	}
	err = m.session.Remove(gid, true)
	if err != nil && !errors.Is(err, aria2.ErrNotFound) {
		return err
	}
	return nil
}

func (m *manager) replaceEntry(id int64, oldGID aria2.GID, rec model.Download, prevSeq uint64) {
	m.mu.Lock()
	seq := prevSeq
	if seq == 0 {
		if old, exists := m.entries[id]; exists {
			seq = old.Seq
		} else {
			m.nextSeq++
			seq = m.nextSeq
		}
	}
	if oldGID != 0 && oldGID != rec.GID {
		delete(m.gidToID, oldGID)
	}
	if rec.GID != 0 {
		m.gidToID[rec.GID] = id
	}
	if existing, exists := m.entries[id]; exists && oldGID != rec.GID && rec.GID != 0 {
		// Preserve fresher live fields if an event already arrived for the new ID.
		existing.Seq = seq
		existing.GID = rec.GID
		m.entries[id] = existing
	} else {
		m.entries[id] = entryFromRecord(rec, seq)
	}
	snapshot := m.snapshotLocked()
	onChange := m.onChange
	m.mu.Unlock()

	if onChange != nil {
		onChange(snapshot)
	}
}

func (m *manager) restartRecord(ctx context.Context, rec model.Download) (model.Download, error) {
	if len(rec.URIs) == 0 {
		slog.Warn("unfinished download has no URIs; marking as error", "id", rec.ID, "gid", rec.GID)
		rec.Status = aria2.StatusError
		rec.UpdatedAt = time.Now().UTC()
		err := m.store.Update(ctx, &rec)
		if err != nil {
			slog.Warn("failed to mark empty-URI download as error", "id", rec.ID, "error", err)
		}
		return rec, ErrEmptyURI
	}

	slog.Debug("adding the url to the session", "id", rec.ID, "gid", rec.GID)
	newGID, err := m.session.AddURI(rec.URIs, ensureContinueOption(aria2.Options(rec.Options)))
	if err != nil {
		slog.Error(
			"failed to restart unfinished download",
			"id",
			rec.ID,
			"gid",
			rec.GID,
			"error",
			err,
		)
		rec.Status = aria2.StatusError
		rec.UpdatedAt = time.Now().UTC()
		updateErr := m.store.Update(ctx, &rec)
		if updateErr != nil {
			slog.Warn("failed to update failed restart record", "id", rec.ID, "error", updateErr)
		}
		return rec, err
	}

	oldGID := rec.GID
	rec.GID = newGID
	info, infoErr := m.session.Info(newGID)
	if infoErr == nil {
		if info.DisplayName != "" {
			rec.DisplayName = info.DisplayName
		}
		rec.Status = info.Status
		rec.TotalLength = info.TotalLength
		rec.CompletedLength = info.CompletedLength
		rec.ErrorCode = info.ErrorCode
		rec.Dir = info.Dir
		rec.NumFiles = info.NumFiles
		rec.Files = aria2.FilePaths(info.Files)
	} else {
		rec.Status = aria2.StatusWaiting
	}
	rec.UpdatedAt = time.Now().UTC()

	err = m.store.Update(ctx, &rec)
	if err != nil {
		slog.Warn(
			"failed to persist restarted download record",
			"id",
			rec.ID,
			"old_gid",
			oldGID,
			"new_gid",
			newGID,
			"error",
			err,
		)
		return rec, err
	}
	slog.Info(
		"restarted unfinished download",
		"id",
		rec.ID,
		"old_gid",
		oldGID,
		"new_gid",
		newGID,
		"status",
		rec.Status,
	)
	return rec, nil
}

func (m *manager) persistNew(
	gid aria2.GID,
	uris []string,
	opts aria2.Options,
	info aria2.DownloadInfo,
	hasInfo bool,
) int64 {
	m.persistMu.Lock()
	defer m.persistMu.Unlock()

	rec := model.Download{
		ID:              0,
		GID:             gid,
		DisplayName:     "",
		URIs:            slices.Clone(uris),
		Files:           aria2.FilePaths(info.Files),
		Options:         slices.Clone(model.SqliteSlice[[2]string](opts)),
		Status:          aria2.StatusWaiting,
		TotalLength:     0,
		CompletedLength: 0,
		ErrorCode:       0,
		Dir:             "",
		NumFiles:        0,
		CreatedAt:       time.Time{},
		UpdatedAt:       time.Time{},
		CompletedAt:     nil,
	}

	m.mu.Lock()
	id, exists := m.gidToID[gid]
	latest, hasLatest := m.entries[id]
	m.mu.Unlock()
	if exists && hasLatest {
		rec.DisplayName = latest.DisplayName
		rec.Status = latest.Status
		rec.TotalLength = latest.TotalLength
		rec.CompletedLength = latest.CompletedLength
		rec.ErrorCode = latest.ErrorCode
		rec.Dir = latest.Dir
		rec.NumFiles = latest.NumFiles
	} else if hasInfo {
		rec.DisplayName = info.DisplayName
		rec.Status = info.Status
		rec.TotalLength = info.TotalLength
		rec.CompletedLength = info.CompletedLength
		rec.ErrorCode = info.ErrorCode
		rec.Dir = info.Dir
		rec.NumFiles = info.NumFiles
	}

	if m.store == nil {
		m.mu.Lock()
		m.nextID++
		id = m.nextID
		m.mu.Unlock()
		return id
	}

	err := m.store.Create(m.persistContext(), &rec)
	if err != nil {
		slog.Warn("failed to persist new download", "gid", gid, "error", err)
		m.mu.Lock()
		m.nextID++
		id = m.nextID
		m.mu.Unlock()
		return id
	}

	m.mu.Lock()
	if rec.ID > m.nextID {
		m.nextID = rec.ID
	}
	m.mu.Unlock()
	return rec.ID
}

func (m *manager) persistState(id int64) {
	if m.store == nil {
		return
	}

	m.persistMu.Lock()
	defer m.persistMu.Unlock()

	m.mu.Lock()
	entry, exists := m.entries[id]
	m.mu.Unlock()
	if !exists {
		return
	}

	err := m.store.UpdateState(m.persistContext(), id, stateFromEntry(entry))
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.Warn("failed to persist download state", "id", id, "gid", entry.GID, "error", err)
	}
}

func (m *manager) persistStatus(id int64, status aria2.Status) {
	if m.store == nil {
		return
	}

	m.persistMu.Lock()
	defer m.persistMu.Unlock()

	err := m.store.UpdateStatus(m.persistContext(), id, status)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.Warn("failed to persist download status", "id", id, "status", status, "error", err)
	}
}

func (m *manager) persistContext() context.Context {
	if m.ctx != nil {
		return context.WithoutCancel(m.ctx)
	}
	return context.Background()
}

func mergeEntry(
	id int64,
	existing Entry,
	exists bool,
	gid aria2.GID,
	seq uint64,
	info aria2.DownloadInfo,
) Entry {
	next := EntryFromInfo(id, gid, seq, info)
	if exists && existing.DisplayName != "" {
		// Preserve the last known name if aria2 returns an empty name, or if a
		// torrent stops and BtMetaInfo().name is no longer available.
		stopped := info.Status == aria2.StatusComplete || info.Status == aria2.StatusError ||
			info.Status == aria2.StatusRemoved
		if next.DisplayName == "" || (len(info.InfoHash) > 0 && stopped) {
			next.DisplayName = existing.DisplayName
		}
	}
	return next
}

func stateFromEntry(e Entry) model.DownloadState {
	return model.DownloadState{
		DisplayName:     e.DisplayName,
		Status:          e.Status,
		TotalLength:     e.TotalLength,
		CompletedLength: e.CompletedLength,
		ErrorCode:       e.ErrorCode,
		Dir:             e.Dir,
		NumFiles:        e.NumFiles,
		Files:           e.Files,
	}
}

func entryFromRecord(rec model.Download, seq uint64) Entry {
	return Entry{
		ID:              rec.ID,
		GID:             rec.GID,
		Seq:             seq,
		DisplayName:     rec.DisplayName,
		Status:          rec.Status,
		TotalLength:     rec.TotalLength,
		CompletedLength: rec.CompletedLength,
		DownloadSpeed:   0,
		UploadSpeed:     0,
		Connections:     0,
		ErrorCode:       rec.ErrorCode,
		Dir:             rec.Dir,
		NumFiles:        rec.NumFiles,
		Files:           rec.Files,
	}
}

func samePersistentState(a, b Entry) bool {
	return a.DisplayName == b.DisplayName &&
		a.Status == b.Status &&
		a.TotalLength == b.TotalLength &&
		a.CompletedLength == b.CompletedLength &&
		a.ErrorCode == b.ErrorCode &&
		a.Dir == b.Dir &&
		a.NumFiles == b.NumFiles &&
		sliceutils.Equal(a.Files, b.Files)
}

func ensureContinueOption(opts aria2.Options) aria2.Options {
	for _, kv := range opts {
		if kv[0] == "continue" {
			return opts
		}
	}
	out := make(aria2.Options, len(opts), len(opts)+1)
	copy(out, opts)
	return append(out, [2]string{"continue", "true"})
}

func (m *manager) snapshotLocked() []Entry {
	out := make([]Entry, 0, len(m.entries))
	for _, entry := range m.entries {
		out = append(out, entry)
	}
	slices.SortFunc(out, func(a, b Entry) int {
		return cmp.Compare(a.Seq, b.Seq)
	})
	return out
}
