package app

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"pull/internal/aria2"
	"pull/internal/downloader"
	"pull/internal/unit"

	"github.com/egoist/mygo/ui"
)

type fakeService struct {
	mu       sync.Mutex
	onChange func([]downloader.Entry)
	added    [][]string
	addErr   error
	entries  []downloader.Entry
	addCh    chan struct{}
}

func (*fakeService) Close() error                           { return nil }
func (*fakeService) Pause(gid aria2.GID, force bool) error  { panic("Unimplemented") }
func (*fakeService) Remove(gid aria2.GID, force bool) error { panic("Unimplemented") }
func (*fakeService) Restart(gid aria2.GID) error            { panic("Unimplemented") }
func (*fakeService) Unpause(gid aria2.GID) error            { panic("Unimplemented") }

func (f *fakeService) AddURI(uris []string, _ aria2.Options) (aria2.GID, error) {
	f.mu.Lock()
	f.added = append(f.added, slices.Clone(uris))
	err := f.addErr
	f.mu.Unlock()
	if f.addCh != nil {
		select {
		case f.addCh <- struct{}{}:
		default:
		}
	}
	if err != nil {
		return 0, err
	}
	return aria2.GID(1), nil
}

func (f *fakeService) Snapshot() []downloader.Entry {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.entries)
}

func (f *fakeService) SetOnChange(fn func([]downloader.Entry)) {
	f.mu.Lock()
	f.onChange = fn
	f.mu.Unlock()
}

func (f *fakeService) emit(entries []downloader.Entry) {
	f.mu.Lock()
	f.entries = slices.Clone(entries)
	cb := f.onChange
	f.mu.Unlock()
	if cb != nil {
		cb(entries)
	}
}

func TestAppDisplaysDownloadSpeedAndValidatesInput(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)

	svc := &fakeService{
		mu:       sync.Mutex{},
		onChange: nil,
		added:    nil,
		addErr:   nil,
		entries:  nil,
		addCh:    make(chan struct{}, 4),
	}
	application := New(svc)
	defer application.Close()

	tester := ui.NewTester(application.View, 640, 480)
	defer tester.Close()

	if !tester.HasText("No downloads yet.") {
		t.Fatalf("expected empty placeholder, got texts: %v", tester.Texts())
	}

	// Empty submission should display a validation error without calling AddURI.
	if err := tester.Click("Add download"); err != nil {
		t.Fatalf("click Add download: %v", err)
	}
	if !tester.HasText("Please enter a download URL.") {
		t.Fatalf("expected validation error, got texts: %v", tester.Texts())
	}

	// Type a URL and submit.
	if err := tester.Focus("Download URL"); err != nil {
		t.Fatalf("focus input: %v", err)
	}
	tester.Type("https://example.com/archive.tar.gz")
	if err := tester.Click("Add download"); err != nil {
		t.Fatalf("click Add download: %v", err)
	}

	select {
	case <-svc.addCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for AddURI call")
	}

	svc.mu.Lock()
	gotAdded := slices.Clone(svc.added)
	svc.mu.Unlock()
	if len(gotAdded) != 1 || gotAdded[0][0] != "https://example.com/archive.tar.gz" {
		t.Fatalf("added URIs = %v", gotAdded)
	}

	// Simulate an active download with non-zero DownloadSpeed and zero UploadSpeed.
	gid := aria2.GID(0x1234abcd)
	svc.emit([]downloader.Entry{
		{
			GID:             gid,
			Seq:             1,
			Status:          aria2.StatusActive,
			TotalLength:     2 * unit.MiB,
			CompletedLength: 512 * unit.KiB,
			DownloadSpeed:   512 * unit.DataSpeed(unit.KiB),
			UploadSpeed:     0,
			Connections:     1,
			ErrorCode:       0,
			Dir:             "/tmp",
			NumFiles:        1,
		},
	})
	tester.Frame()

	if !tester.HasText("512.00 kiB/s") {
		t.Fatalf("expected rendered download speed 512.00 kiB/s, got texts: %v", tester.Texts())
	}
	if !tester.HasText("512.00 kiB") || !tester.HasText("2.00 MiB") {
		t.Fatalf("expected completed/total sizes, got texts: %v", tester.Texts())
	}

	// Update progress/speed in place and confirm ForStore updates without errors.
	svc.emit([]downloader.Entry{
		{
			GID:             gid,
			Seq:             1,
			Status:          aria2.StatusActive,
			TotalLength:     2 * unit.MiB,
			CompletedLength: 1 * unit.MiB,
			DownloadSpeed:   1 * unit.DataSpeed(unit.MiB),
			UploadSpeed:     0,
			Connections:     1,
			ErrorCode:       0,
			Dir:             "/tmp",
			NumFiles:        1,
		},
	})
	tester.Frame()

	if !tester.HasText("1.00 MiB/s") {
		t.Fatalf("expected updated download speed 1.00 MiB/s, got texts: %v", tester.Texts())
	}

	if got := tester.Untracked(); len(got) > 0 {
		t.Fatalf("unexpected untracked reads: %v", got)
	}
	if got := tester.OwnedWrites(); len(got) > 0 {
		t.Fatalf("unexpected owned writes: %v", got)
	}
	if got := tester.StaticEffects(); len(got) > 0 {
		t.Fatalf("unexpected static effects: %v", got)
	}
	if got := tester.StoreWrites(); len(got) > 0 {
		t.Fatalf("unexpected store writes: %v", got)
	}
}

func TestAppDisplaysAddURIError(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)

	svc := &fakeService{
		mu:       sync.Mutex{},
		onChange: nil,
		added:    nil,
		addErr:   errors.New("invalid URI"),
		entries:  nil,
		addCh:    make(chan struct{}, 1),
	}
	application := New(svc)
	defer application.Close()

	tester := ui.NewTester(application.View, 640, 480)
	defer tester.Close()

	if err := tester.Focus("Download URL"); err != nil {
		t.Fatalf("focus input: %v", err)
	}
	tester.Type("not-a-url")
	if err := tester.Click("Add download"); err != nil {
		t.Fatalf("click Add download: %v", err)
	}

	select {
	case <-svc.addCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for AddURI call")
	}

	// Wait briefly for the goroutine to post the error to the UI thread, then pump a frame.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if tester.HasText("invalid URI") {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected error message 'invalid URI', got texts: %v", tester.Texts())
}
