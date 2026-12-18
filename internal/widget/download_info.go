package widget

import (
	"pull/internal/downloader"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	downloadRowStyle       = s.Of(s.Gap(10), s.Align(s.Center))
	downloadStatusStyle    = s.Of(s.TextColor(s.Palette.TextMuted))
	downloadCompletedStyle = s.Of(s.TextColor(s.Hex("#00dd00")))
	downloadTotalStyle     = s.Of(s.TextColor(s.Hex("#7777ff")))
	downloadSpeedStyle     = s.Of(s.TextColor(s.Hex("#dddd00")))
)

// DownloadRow renders a reactive download row backed by a ForStore item store.
func DownloadRow(entry *ui.Store[downloader.Entry]) {
	gid := entry.Peek().GID.String()
	status := entry.Select(func(e *downloader.Entry) string { return e.Status.String() })
	completed := entry.Select(func(e *downloader.Entry) string { return e.CompletedLength.String() })
	total := entry.Select(func(e *downloader.Entry) string { return e.TotalLength.String() })
	speed := entry.Select(func(e *downloader.Entry) string { return e.DownloadSpeed.String() })

	renderDownloadRow(gid, status, completed, total, speed)
}

func renderDownloadRow[S ui.StringValue](gid string, status, completed, total, speed S) {
	ui.Row().Style(downloadRowStyle).Children(func() {
		ui.Text(gid)
		ui.Text(status).Style(downloadStatusStyle)
		ui.Text(completed).Style(downloadCompletedStyle)
		ui.Text(total).Style(downloadTotalStyle)
		ui.Text(speed).Style(downloadSpeedStyle)
	})
}
