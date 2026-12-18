package downloader

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"pull/internal/aria2"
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
	m := &Manager{
		session:      nil,
		pollInterval: time.Second,
		cancel:       func() {},
		wg:           sync.WaitGroup{},
		mu:           sync.Mutex{},
		nextSeq:      0,
		entries:      make(map[aria2.GID]Entry),
		onChange: func(entries []Entry) {
			mu.Lock()
			snapshots = append(snapshots, entries)
			mu.Unlock()
		},
		closeOnce: sync.Once{},
		closeErr:  nil,
	}

	// Upsert two downloads in reverse GID order to verify insertion order is preserved.
	m.upsert(200, aria2.DownloadInfo{Status: aria2.StatusActive, DownloadSpeed: 1024})
	m.upsert(100, aria2.DownloadInfo{Status: aria2.StatusWaiting})
	// Identical update should not emit a duplicate notification.
	m.upsert(200, aria2.DownloadInfo{Status: aria2.StatusActive, DownloadSpeed: 1024})
	// Changed speed should emit an update preserving Seq=1.
	m.upsert(200, aria2.DownloadInfo{Status: aria2.StatusActive, DownloadSpeed: 4096})

	got := m.Snapshot()
	if len(got) != 2 {
		t.Fatalf("snapshot length = %d, want 2", len(got))
	}
	if got[0].GID != 200 || got[0].Seq != 1 || got[0].DownloadSpeed != 4096 {
		t.Fatalf("first entry = %+v, want GID 200 Seq 1 Speed 4096", got[0])
	}
	if got[1].GID != 100 || got[1].Seq != 2 {
		t.Fatalf("second entry = %+v, want GID 100 Seq 2", got[1])
	}

	mu.Lock()
	count := len(snapshots)
	mu.Unlock()
	if count != 3 {
		t.Fatalf("notifications = %d, want 3 (duplicate upsert suppressed)", count)
	}

	m.remove(200)
	if after := m.Snapshot(); len(after) != 1 || after[0].GID != 100 {
		t.Fatalf("after remove: %+v", after)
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

	var (
		mu          sync.Mutex
		sawSpeed    unit.DataSpeed
		sawComplete bool
		doneCh      = make(chan struct{}, 1)
	)

	dir := t.TempDir()
	mgr, err := New(context.Background(), Config{
		Aria2Options: map[string]string{
			"dir":        dir,
			"no-conf":    "true",
			"no-proxy":   "127.0.0.1",
			"enable-dht": "false",
		},
		PollInterval: 100 * time.Millisecond,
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
	defer func() {
		if closeErr := mgr.Close(); closeErr != nil {
			t.Errorf("Close: %v", closeErr)
		}
	}()

	if _, addErr := mgr.AddURI([]string{"   "}, nil); !errors.Is(addErr, ErrEmptyURI) {
		t.Fatalf("empty URI error = %v, want ErrEmptyURI", addErr)
	}

	gid, err := mgr.AddURI([]string{srv.URL + "/payload.bin"}, aria2.Options{{"out", "payload.bin"}})
	if err != nil {
		t.Fatalf("AddURI: %v", err)
	}
	if gid.IsNull() {
		t.Fatal("expected non-null GID")
	}

	select {
	case <-doneCh:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for download completion")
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
}
