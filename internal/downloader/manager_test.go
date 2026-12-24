package downloader

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"pull/internal/aria2"
	"pull/internal/db"
	"pull/internal/model"
	"pull/internal/unit"
)

func TestEntryNeedsPoll(t *testing.T) {
	t.Parallel()

	cases := []struct {
		status aria2.Status
		want   bool
	}{
		{status: aria2.StatusActive, want: true},
		{status: aria2.StatusWaiting, want: true},
		{status: aria2.StatusPaused, want: false},
		{status: aria2.StatusComplete, want: false},
		{status: aria2.StatusError, want: false},
		{status: aria2.StatusRemoved, want: false},
	}

	for _, tc := range cases {
		entry := Entry{Status: tc.status}
		if got := entry.NeedsPoll(); got != tc.want {
			t.Errorf("status %v: NeedsPoll() = %v, want %v", tc.status, got, tc.want)
		}
	}
}

func TestManagerUpsertOrderAndDiff(t *testing.T) {
	t.Parallel()

	var (
		mu        sync.Mutex
		snapshots [][]Entry
	)
	m := &manager{
		session:      nil,
		pollInterval: time.Second,
		cancel:       func() {},
		wg:           sync.WaitGroup{},
		mu:           sync.Mutex{},
		nextSeq:      0,
		entries:      make(map[int64]Entry),
		gidToID:      make(map[aria2.GID]int64),
		onChange: func(entries []Entry) {
			mu.Lock()
			snapshots = append(snapshots, entries)
			mu.Unlock()
		},
		closeOnce: sync.Once{},
		closeErr:  nil,
	}

	// Upsert two downloads in reverse ID order to verify insertion order is preserved.
	m.upsert(2, 200, aria2.DownloadInfo{Status: aria2.StatusActive, DownloadSpeed: 1024})
	m.upsert(1, 100, aria2.DownloadInfo{Status: aria2.StatusWaiting})
	// Identical update should not emit a duplicate notification.
	m.upsert(2, 200, aria2.DownloadInfo{Status: aria2.StatusActive, DownloadSpeed: 1024})
	// Changed speed should emit an update preserving Seq=1.
	m.upsert(2, 200, aria2.DownloadInfo{Status: aria2.StatusActive, DownloadSpeed: 4096})

	got := m.Snapshot()
	if len(got) != 2 {
		t.Fatalf("snapshot length = %d, want 2", len(got))
	}
	if got[0].ID != 2 || got[0].GID != 200 || got[0].Seq != 1 || got[0].DownloadSpeed != 4096 {
		t.Fatalf("first entry = %+v, want ID 2 GID 200 Seq 1 Speed 4096", got[0])
	}
	if got[1].ID != 1 || got[1].GID != 100 || got[1].Seq != 2 {
		t.Fatalf("second entry = %+v, want ID 1 GID 100 Seq 2", got[1])
	}

	mu.Lock()
	count := len(snapshots)
	mu.Unlock()
	if count != 4 {
		t.Fatalf("notifications = %d, want 4 (duplicate upsert suppressed)", count)
	}

	m.remove(2)
	if after := m.Snapshot(); len(after) != 1 || after[0].ID != 1 || after[0].GID != 100 {
		t.Fatalf("after remove: %+v", after)
	}
}

func TestEnsureContinueOption(t *testing.T) {
	t.Parallel()

	added := ensureContinueOption(aria2.Options{{"out", "file.bin"}})
	want := aria2.Options{{"out", "file.bin"}, {"continue", "true"}}
	if !slices.Equal(added, want) {
		t.Fatalf("added = %v, want %v", added, want)
	}

	explicit := aria2.Options{{"out", "file.bin"}, {"continue", "false"}}
	kept := ensureContinueOption(explicit)
	if !slices.Equal(kept, explicit) {
		t.Fatalf("kept = %v, want %v", kept, explicit)
	}
}

func TestSamePersistentState(t *testing.T) {
	t.Parallel()

	base := Entry{
		ID:              1,
		GID:             1,
		Status:          aria2.StatusActive,
		TotalLength:     100,
		CompletedLength: 50,
		DownloadSpeed:   10,
		UploadSpeed:     0,
		Connections:     2,
		Dir:             "/tmp",
		NumFiles:        1,
	}
	speedOnly := base
	speedOnly.DownloadSpeed = 99
	speedOnly.Connections = 4
	if !samePersistentState(base, speedOnly) {
		t.Fatal("expected speed/connection changes to not trigger persistence")
	}

	progressed := base
	progressed.CompletedLength = 60
	if samePersistentState(base, progressed) {
		t.Fatal("expected CompletedLength change to trigger persistence")
	}

	renamed := base
	renamed.DisplayName = "archive.zip"
	if samePersistentState(base, renamed) {
		t.Fatal("expected DisplayName change to trigger persistence")
	}
}

func TestMergeEntryDisplayName(t *testing.T) {
	t.Parallel()

	// Empty next name preserves existing name.
	existing := Entry{ID: 1, GID: 1, Seq: 1, DisplayName: "file.zip", Status: aria2.StatusActive}
	got := mergeEntry(
		1,
		existing,
		true,
		1,
		1,
		aria2.DownloadInfo{Status: aria2.StatusActive, DisplayName: ""},
	)
	if got.DisplayName != "file.zip" {
		t.Fatalf("empty next name: got %q, want %q", got.DisplayName, "file.zip")
	}

	// HTTP download updates display name when Content-Disposition arrives.
	got = mergeEntry(
		1,
		existing,
		true,
		1,
		1,
		aria2.DownloadInfo{Status: aria2.StatusActive, DisplayName: "from-header.zip"},
	)
	if got.DisplayName != "from-header.zip" {
		t.Fatalf("updated HTTP name: got %q, want %q", got.DisplayName, "from-header.zip")
	}

	// Stopped torrent preserves previously known torrent name instead of falling back to first file.
	btExisting := Entry{
		ID:          2,
		GID:         2,
		Seq:         2,
		DisplayName: "my-torrent",
		Status:      aria2.StatusActive,
	}
	btInfo := aria2.DownloadInfo{
		Status:      aria2.StatusComplete,
		InfoHash:    make([]byte, 20),
		DisplayName: "first-file.txt",
	}
	got = mergeEntry(2, btExisting, true, 2, 2, btInfo)
	if got.DisplayName != "my-torrent" {
		t.Fatalf("stopped torrent name: got %q, want %q", got.DisplayName, "my-torrent")
	}
}

func TestManagerIntegration(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chunk := make([]byte, 32<<10)
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(chunk)*8))
		for range 8 {
			if _, err := w.Write(chunk); err != nil {
				return
			}
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
			time.Sleep(100 * time.Millisecond)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	dir := t.TempDir()
	database, err := db.Open(ctx, filepath.Join(dir, "pull.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() {
		if closeErr := database.Close(); closeErr != nil {
			t.Errorf("database.Close: %v", closeErr)
		}
	}()
	store := model.NewDownloadStore(database.DB)

	var (
		mu          sync.Mutex
		sawSpeed    unit.DataSpeed
		sawComplete bool
		doneCh      = make(chan struct{}, 1)
	)

	aria2Opts := map[string]string{
		"dir":        dir,
		"no-conf":    "true",
		"no-proxy":   "127.0.0.1",
		"enable-dht": "false",
	}

	mgr, err := New(ctx, Config{
		Aria2Options: aria2Opts,
		PollInterval: 100 * time.Millisecond,
		Store:        store,
		OnChange: func(entries []Entry) {
			mu.Lock()
			defer mu.Unlock()
			for _, e := range entries {
				if e.DownloadSpeed > sawSpeed {
					sawSpeed = e.DownloadSpeed
				}
				if e.Status == aria2.StatusComplete {
					sawComplete = true
					select {
					case doneCh <- struct{}{}:
					default:
					}
				}
			}
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if _, addErr := mgr.AddURI([]string{"   "}, nil); !errors.Is(addErr, ErrEmptyURI) {
		t.Fatalf("empty URI error = %v, want ErrEmptyURI", addErr)
	}

	payloadURL := srv.URL + "/payload.bin"
	id, err := mgr.AddURI([]string{payloadURL}, aria2.Options{{"out", "payload.bin"}})
	if err != nil {
		t.Fatalf("AddURI: %v", err)
	}
	if id == 0 {
		t.Fatal("expected non-zero ID")
	}

	select {
	case <-doneCh:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for download completion")
	}

	if closeErr := mgr.Close(); closeErr != nil {
		t.Fatalf("Close first manager: %v", closeErr)
	}

	mu.Lock()
	gotSpeed := sawSpeed
	gotComplete := sawComplete
	mu.Unlock()

	if !gotComplete {
		t.Fatal("expected download to reach complete status")
	}
	if gotSpeed == 0 {
		t.Fatal("expected non-zero DownloadSpeed during active download")
	}

	persisted, err := store.GetByID(ctx, id)
	if err != nil {
		t.Fatalf("GetByID persisted download: %v", err)
	}
	if persisted.GID.IsNull() {
		t.Fatal("expected non-null persisted GID")
	}
	gid := persisted.GID
	if persisted.Status != aria2.StatusComplete {
		t.Fatalf("persisted status = %v, want complete", persisted.Status)
	}
	if persisted.DisplayName != "payload.bin" {
		t.Fatalf("persisted display name = %q, want %q", persisted.DisplayName, "payload.bin")
	}
	if !slices.Equal(persisted.URIs, []string{payloadURL}) {
		t.Fatalf("persisted URIs = %v, want [%s]", persisted.URIs, payloadURL)
	}

	// Seed an unfinished download, a paused download, and a removed download.
	unfinishedRec := model.Download{
		GID:     0xdeadbeef00000001,
		URIs:    []string{srv.URL + "/restarted.bin"},
		Options: model.Options{{"out", "restarted.bin"}},
		Status:  aria2.StatusActive,
	}
	pausedRec := model.Download{
		GID:    0xdeadbeef00000002,
		URIs:   []string{srv.URL + "/paused.bin"},
		Status: aria2.StatusPaused,
	}
	removedRec := model.Download{
		GID:    0xdeadbeef00000003,
		URIs:   []string{srv.URL + "/removed.bin"},
		Status: aria2.StatusRemoved,
	}
	for _, rec := range []*model.Download{&unfinishedRec, &pausedRec, &removedRec} {
		if err := store.Create(ctx, rec); err != nil {
			t.Fatalf("store.Create(%s): %v", rec.Status, err)
		}
	}

	restartedDone := make(chan struct{}, 1)
	unpausedDone := make(chan struct{}, 1)
	mgr2, err := New(ctx, Config{
		Aria2Options: aria2Opts,
		PollInterval: 100 * time.Millisecond,
		Store:        store,
		OnChange: func(entries []Entry) {
			for _, e := range entries {
				if e.Status != aria2.StatusComplete {
					continue
				}
				if e.DisplayName == "paused.bin" {
					select {
					case unpausedDone <- struct{}{}:
					default:
					}
					continue
				}
				if e.ID != id && e.ID != pausedRec.ID {
					select {
					case restartedDone <- struct{}{}:
					default:
					}
				}
			}
		},
	})
	if err != nil {
		t.Fatalf("New second manager: %v", err)
	}
	defer func() {
		if closeErr := mgr2.Close(); closeErr != nil {
			t.Errorf("Close second manager: %v", closeErr)
		}
	}()

	select {
	case <-restartedDone:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for restarted download completion")
	}

	restarted, err := store.GetByID(ctx, unfinishedRec.ID)
	if err != nil {
		t.Fatalf("GetByID restarted download: %v", err)
	}
	if restarted.Status != aria2.StatusComplete {
		t.Fatalf("restarted status = %v, want complete", restarted.Status)
	}

	snap := mgr2.Snapshot()
	if len(snap) != 3 {
		t.Fatalf(
			"second manager Snapshot len = %d, want 3 (completed + restarted + paused): %+v",
			len(snap),
			snap,
		)
	}
	if snap[0].ID != id || snap[0].GID != gid || snap[0].Status != aria2.StatusComplete ||
		snap[0].DisplayName != "payload.bin" {
		t.Fatalf(
			"snap[0] = %+v, want completed original ID %d GID %v with display name payload.bin",
			snap[0],
			id,
			gid,
		)
	}
	if snap[1].ID != unfinishedRec.ID || snap[1].GID != restarted.GID ||
		snap[1].Status != aria2.StatusComplete || snap[1].DisplayName != "restarted.bin" {
		t.Fatalf(
			"snap[1] = %+v, want completed restarted ID %d GID %v with display name restarted.bin",
			snap[1],
			unfinishedRec.ID,
			restarted.GID,
		)
	}
	if snap[2].ID != pausedRec.ID || snap[2].GID != pausedRec.GID ||
		snap[2].Status != aria2.StatusPaused {
		t.Fatalf("snap[2] = %+v, want paused ID %d GID %v", snap[2], pausedRec.ID, pausedRec.GID)
	}

	// Unpause on a download not present in the aria2 session should restart it.
	if unpauseErr := mgr2.Unpause(pausedRec.ID); unpauseErr != nil {
		t.Fatalf("Unpause missing download: %v", unpauseErr)
	}
	select {
	case <-unpausedDone:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for unpaused missing download completion")
	}
	unpaused, err := store.GetByID(ctx, pausedRec.ID)
	if err != nil {
		t.Fatalf("GetByID unpaused download: %v", err)
	}
	if unpaused.GID == pausedRec.GID || unpaused.Status != aria2.StatusComplete {
		t.Fatalf("unpaused record = %+v, want new GID and complete status", unpaused)
	}

	// Restart should return an error when record does not exist or has no URIs.
	if restartErr := mgr2.Restart(999999); !errors.Is(restartErr, sql.ErrNoRows) {
		t.Fatalf("Restart unknown ID error = %v, want sql.ErrNoRows", restartErr)
	}
	emptyURIRec := model.Download{
		GID:    0xdeadbeef00000004,
		Status: aria2.StatusPaused,
	}
	if createErr := store.Create(ctx, &emptyURIRec); createErr != nil {
		t.Fatalf("store.Create(emptyURI): %v", createErr)
	}
	if restartErr := mgr2.Restart(emptyURIRec.ID); !errors.Is(restartErr, ErrEmptyURI) {
		t.Fatalf("Restart empty URI error = %v, want ErrEmptyURI", restartErr)
	}
	failedRec, err := store.GetByID(ctx, emptyURIRec.ID)
	if err != nil {
		t.Fatalf("GetByID failed restart download: %v", err)
	}
	if failedRec.Status != aria2.StatusError {
		t.Fatalf("failed restart status = %v, want error", failedRec.Status)
	}

	// Restart on an existing download replaces its GID while preserving list order.
	if restartErr := mgr2.Restart(unfinishedRec.ID); restartErr != nil {
		t.Fatalf("Restart existing download: %v", restartErr)
	}
	restartedAgain, err := store.GetByID(ctx, unfinishedRec.ID)
	if err != nil {
		t.Fatalf("GetByID restartedAgain: %v", err)
	}
	if restartedAgain.GID == restarted.GID {
		t.Fatalf("expected Restart to assign a new GID, still %v", restartedAgain.GID)
	}
	snapAfterRestart := mgr2.Snapshot()
	if len(snapAfterRestart) < 2 || snapAfterRestart[1].ID != unfinishedRec.ID ||
		snapAfterRestart[1].GID != restartedAgain.GID {
		t.Fatalf(
			"expected restarted entry at index 1 with ID %d GID %v, got %+v",
			unfinishedRec.ID,
			restartedAgain.GID,
			snapAfterRestart,
		)
	}
}
