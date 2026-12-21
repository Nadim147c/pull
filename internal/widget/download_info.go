package widget

import (
	_ "embed"
	"image/color"
	"log/slog"
	"strings"

	"pull/internal/aria2"
	"pull/internal/downloader"
	"pull/internal/icons"
	"pull/internal/mathops"
	"pull/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// DownloadRow renders a reactive download row backed by a ForStore item store.
func DownloadRow(mgr downloader.Manager, entry *ui.Store[downloader.Entry]) {
	t := theme.Load()
	var (
		downloadRowStyle = s.Of(
			s.Width(s.Fill),
			s.Padding(8, 10),
			s.Radius(6),
			s.Background(t.SurfaceContainer.Color),
			s.BorderWidth(1),
			s.BorderColor(t.Outline.Color),
			s.Gap(10),
			s.Align(s.Center),
		)
		downloadActionButtonStyle = s.Of(
			s.Width(32),
			s.Height(32),
			s.Padding(0),
			s.NoShrink(true),
		)
		downloadHeroColumnStyle = s.Of(
			s.Grow(1),
			s.MinWidth(0),
			s.Gap(2),
		)
		downloadNameStyle = s.Of(
			s.FontWeight(s.Medium),
			s.MaxLines(1),
		)
		downloadIDStyle = s.Of(
			s.TextColor(t.SurfaceVariant.Color),
			s.FontSize(12),
			s.MaxLines(1),
		)
		outPathStyle = s.Of(
			s.TextColor(t.SurfaceVariant.Color),
			s.FontSize(12),
			s.MaxLines(1),
		)
		downloadStatusStyle = s.Of(
			s.TextColor(t.SurfaceVariant.Color),
			s.NoShrink(true),
			s.NoWrap(true),
			s.MaxLines(1),
			s.Dynamic(func() s.Attr {
				status := entry.Select(func(v *downloader.Entry) aria2.Status { return v.Status })
				switch status.Get() {
				case aria2.StatusActive:
					return s.TextColor(t.Primary.Color)
				case aria2.StatusComplete:
					return s.TextColor(t.Secondary.Color)
				case aria2.StatusError, aria2.StatusRemoved:
					return s.TextColor(t.Error.Color)
				case aria2.StatusWaiting, aria2.StatusPaused:
					return s.TextColor(theme.Mix(t.Error, t.Tertiary, 0.5).Color)
				}
				panic("unreachable")
			}),
		)
		downloadProgressColumnStyle = s.Of(
			s.Width(200),
			s.Gap(5),
		)
		downloadProgressRowStyle = s.Of(
			s.NoShrink(true),
			s.Gap(2),
			s.Align(s.Center),
		)
		downloadSizeTextStyle = s.Of(
			s.NoWrap(true),
			s.MaxLines(1),
		)
		downloadCompletedStyle = s.Of(
			downloadSizeTextStyle,
			s.TextColor(t.Primary.Color),
			s.FontSize(12),
		)
		downloadTotalStyle = s.Of(
			downloadSizeTextStyle,
			s.TextColor(t.Secondary.Color),
			s.FontSize(12),
		)
		downloadSpeedStyle = s.Of(
			s.NoShrink(true),
			s.NoWrap(true),
			s.MaxLines(1),
			s.FontSize(12),
			s.TextColor(t.Tertiary.Color),
		)
	)
	id := entry.Select(func(e *downloader.Entry) string { return e.GID.String() })
	showID := entry.Select(
		func(e *downloader.Entry) bool { return e.DisplayName != "" || strings.Join(e.Files, "") != "" },
	)
	name := entry.Select(func(e *downloader.Entry) string {
		if e.DisplayName != "" {
			return e.DisplayName
		}
		return e.GID.String()
	})
	iconName := entry.Select(func(e *downloader.Entry) string {
		var icon string
		switch e.Status {
		case aria2.StatusActive:
			icon = "pause-fill"
		case aria2.StatusComplete:
			icon = "check_circle-fill"
		case aria2.StatusError, aria2.StatusRemoved:
			icon = "restart_alt-fill"
		case aria2.StatusWaiting, aria2.StatusPaused:
			icon = "resume-fill"
		default:
			panic("unreachable")
		}
		return icon
	})
	status := entry.Select(func(e *downloader.Entry) string { return e.Status.String() })
	completed := entry.Select(
		func(e *downloader.Entry) string { return e.CompletedLength.String() },
	)
	total := entry.Select(func(e *downloader.Entry) string { return e.TotalLength.String() })
	perc := entry.Select(func(e *downloader.Entry) float64 {
		return mathops.RatToFloat64(e.CompletedLength, e.TotalLength)
	})
	speed := entry.Select(func(e *downloader.Entry) string {
		if e.Status == aria2.StatusActive {
			return e.DownloadSpeed.String()
		}
		return "0 B/s"
	})

	outPath := entry.Select(func(e *downloader.Entry) string {
		var fileName string
		for _, f := range e.Files {
			if fileName == "" || len(f) < len(fileName) {
				fileName = f
			}
		}
		return fileName
	})

	ui.Row().Style(downloadRowStyle).ContextMenu(func(m *ui.Menu) {
		m.Item("Restart").Icon(icons.MenuIcon("restart_alt-fill", color.White)).OnClick(func() {
			restartDownload(ui.Current(), mgr, entry.Peek().GID)
		})
	}).Children(func() {
		ui.Button("").
			Disabled(entry.Select(func(v *downloader.Entry) bool {
				return v.Status == aria2.StatusComplete
			})).
			Children(func() {
				ui.Dynamic(func() {
					ui.Icon(icons.SVG(iconName.Get()))
				})
			}).
			Style(downloadActionButtonStyle).
			OnClick(func() {
				toggleDownload(ui.Current(), mgr, entry.Peek())
			})
		ui.Column().Style(downloadHeroColumnStyle).Children(func() {
			ui.Text(name).Style(downloadNameStyle)
			ui.Show(showID, func() {
				ui.Text(outPath).Style(outPathStyle)
			}, func() {
				ui.Text(id).Style(downloadIDStyle)
			})
		})
		ui.Text(status).Style(downloadStatusStyle)
		ui.Column().Style(downloadProgressColumnStyle).Children(func() {
			ui.ProgressBar(perc)
			ui.Row().Style(downloadProgressRowStyle).Children(func() {
				ui.Text(completed).Style(downloadCompletedStyle)
				ui.Spacer()
				ui.Text(total).Style(downloadTotalStyle)
			})
		})
		ui.Text(speed).Style(downloadSpeedStyle)
	})
}

func toggleDownload(c *ui.Context, mgr downloader.Manager, e downloader.Entry) {
	if e.Status == aria2.StatusActive {
		err := mgr.Pause(e.GID, false)
		if err != nil {
			c.Toast("failed to pause " + e.GID.String())
			slog.Error("failed to pause download", "gid", e.GID, "error", err)
			return
		}
		slog.Info("paused download", "gid", e.GID)
		return
	}

	err := mgr.Unpause(e.GID)
	if err != nil {
		c.Toast("failed to unpause " + e.GID.String())
		slog.Error("failed to unpause download", "gid", e.GID, "error", err)
		return
	}
	slog.Info("unpaused download", "gid", e.GID)
}

func restartDownload(c *ui.Context, mgr downloader.Manager, gid aria2.GID) {
	err := mgr.Restart(gid)
	if err != nil {
		c.Toast("failed to restart " + gid.String())
		slog.Error("failed to restart download", "gid", gid, "error", err)
		return
	}
	slog.Info("restarted download", "gid", gid)
}
