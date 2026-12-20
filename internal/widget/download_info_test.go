package widget

import (
	"testing"

	"pull/internal/aria2"
	"pull/internal/downloader"
	"pull/internal/unit"

	"github.com/egoist/mygo/ui"
)

func TestDownloadRowDisplayName(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)

	gid := aria2.GID(0x1234abcd)
	entry := ui.NewStore(downloader.Entry{
		GID:             gid,
		Seq:             1,
		DisplayName:     "",
		Status:          aria2.StatusActive,
		TotalLength:     2 * unit.MiB,
		CompletedLength: 512 * unit.KiB,
		DownloadSpeed:   512 * unit.DataSpeed(unit.KiB),
	})

	tester := ui.NewTester(func() {
		DownloadRow(nil, entry)
	}, 640, 120)
	defer tester.Close()

	if !tester.HasText(gid.String()) {
		t.Fatalf("expected GID fallback %q, got texts: %v", gid.String(), tester.Texts())
	}

	entry.Update(func(e *downloader.Entry) {
		e.DisplayName = "ubuntu.iso"
	})
	tester.Frame()

	if !tester.HasText("ubuntu.iso") {
		t.Fatalf("expected display name ubuntu.iso, got texts: %v", tester.Texts())
	}
	if !tester.HasText(gid.String()) {
		t.Fatalf("expected GID subtitle %q once display name is set, got texts: %v", gid.String(), tester.Texts())
	}

	entry.Update(func(e *downloader.Entry) {
		e.DisplayName = "renamed.iso"
	})
	tester.Frame()

	if !tester.HasText("renamed.iso") {
		t.Fatalf("expected updated display name renamed.iso, got texts: %v", tester.Texts())
	}
}
