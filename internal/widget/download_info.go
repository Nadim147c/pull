package widget

import (
	"pull/internal/downloader"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	downloadRowStyle       = s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center))
	downloadNameStyle      = s.Of(s.Grow(1), s.MinWidth(0), s.MaxLines(1))
	downloadStatusStyle    = s.Of(s.TextColor(s.Palette.TextMuted))
	downloadCompletedStyle = s.Of(s.TextColor(s.Hex("#00dd00")))
	downloadTotalStyle     = s.Of(s.TextColor(s.Hex("#7777ff")))
	downloadSpeedStyle     = s.Of(s.TextColor(s.Hex("#dddd00")))
)

// DownloadRow renders a reactive download row backed by a ForStore item store.
func DownloadRow(entry *ui.Store[downloader.Entry]) {
	name := entry.Select(func(e *downloader.Entry) string {
		if e.DisplayName != "" {
			return e.DisplayName
		}
		return e.GID.String()
	})
	status := entry.Select(func(e *downloader.Entry) string { return e.Status.String() })
	completed := entry.Select(func(e *downloader.Entry) string { return e.CompletedLength.String() })
	total := entry.Select(func(e *downloader.Entry) string { return e.TotalLength.String() })
	speed := entry.Select(func(e *downloader.Entry) string { return e.DownloadSpeed.String() })

	renderDownloadRow(name, status, completed, total, speed)
}

func renderDownloadRow[S ui.StringValue](name, status, completed, total, speed S) {
	ui.Row().Style(downloadRowStyle).Children(func() {
		ui.Text(name).Style(downloadNameStyle)
		ui.Text(status).Style(downloadStatusStyle)
		ui.Text(completed).Style(downloadCompletedStyle)
		ui.Text(total).Style(downloadTotalStyle)
		ui.Text(speed).Style(downloadSpeedStyle)
	})
}
