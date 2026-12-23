package widget

import (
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

var (
	rowStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(8, 10),
		s.Radius(6),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Gap(10),
		s.Align(s.Center),
	)
	actionButtonStyle = s.Of(s.Width(32), s.Height(32), s.Padding(0), s.NoShrink(true))
	heroColumnStyle   = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))
	nameStyle         = s.Of(s.FontWeight(s.Medium), s.MaxLines(1))
	detailStyle       = s.Of(s.TextColor(s.Palette.TextMuted), s.FontSize(12), s.MaxLines(1))
	statusStyle       = s.Of(s.NoShrink(true), s.NoWrap(true), s.MaxLines(1))

	progressColumnStyle = s.Of(s.Width(200), s.Gap(5))
	progressRowStyle    = s.Of(s.NoShrink(true), s.Gap(2), s.Align(s.Center))

	sizeStyle      = s.Of(s.NoWrap(true), s.MaxLines(1), s.FontSize(12))
	completedStyle = s.Of(sizeStyle, s.TextColor(s.Palette.Accent))
	totalStyle     = s.Of(sizeStyle, s.TextColor(theme.Secondary))
	speedStyle     = s.Of(sizeStyle, s.NoShrink(true), s.TextColor(theme.Tertiary))
)

func DownloadRow(mgr downloader.Manager, entry *ui.Store[downloader.Entry]) {
	id := entry.Select(func(e *downloader.Entry) string { return e.GID.String() })
	name := entry.Select(func(e *downloader.Entry) string {
		if e.DisplayName != "" {
			return e.DisplayName
		}
		return e.GID.String()
	})
	showPath := entry.Select(func(e *downloader.Entry) bool {
		return e.DisplayName != "" || strings.Join(e.Files, "") != ""
	})
	outPath := entry.Select(func(e *downloader.Entry) string { return shortest(e.Files) })

	state := entry.Select(func(e *downloader.Entry) aria2.Status { return e.Status })
	status := entry.Select(func(e *downloader.Entry) string { return e.Status.String() })
	iconName := entry.Select(func(e *downloader.Entry) string { return actionIcon(e.Status) })
	done := entry.Select(func(e *downloader.Entry) bool { return e.Status == aria2.StatusComplete })

	completed := entry.Select(
		func(e *downloader.Entry) string { return e.CompletedLength.String() },
	)
	total := entry.Select(func(e *downloader.Entry) string { return e.TotalLength.String() })
	progress := entry.Select(func(e *downloader.Entry) float64 {
		return mathops.RatToFloat64(e.CompletedLength, e.TotalLength)
	})
	speed := entry.Select(func(e *downloader.Entry) string {
		if e.Status == aria2.StatusActive {
			return e.DownloadSpeed.String()
		}
		return "0 B/s"
	})

	ui.Row().Style(rowStyle).ContextMenu(func(m *ui.Menu) {
		m.Item("Restart").Icon(icons.MenuIcon("restart_alt-fill", color.White)).OnClick(func() {
			restartDownload(ui.Current(), mgr, entry.Peek().GID)
		})
	}).Children(func() {
		ui.Button("").
			Disabled(done).
			Style(actionButtonStyle).
			OnClick(func() {
				toggleDownload(ui.Current(), mgr, entry.Peek())
			}).
			Children(func() {
				ui.Dynamic(func() {
					ui.Icon(icons.SVG(iconName.Get()))
				})
			})

		ui.Column().Style(heroColumnStyle).Children(func() {
			ui.Text(name).Style(nameStyle)
			ui.Show(showPath, func() {
				ui.Text(outPath).Style(detailStyle)
			}, func() {
				ui.Text(id).Style(detailStyle)
			})
		})

		ui.Text(status).Style(statusStyle, s.TextColor(func() s.Color {
			return statusColor(state.Get())
		}))

		ui.Column().Style(progressColumnStyle).Children(func() {
			ui.ProgressBar(progress)
			ui.Row().Style(progressRowStyle).Children(func() {
				ui.Text(completed).Style(completedStyle)
				ui.Spacer()
				ui.Text(total).Style(totalStyle)
			})
		})

		ui.Text(speed).Style(speedStyle)
	})
}

func statusColor(status aria2.Status) s.Color {
	switch status {
	case aria2.StatusActive:
		return s.Palette.Accent
	case aria2.StatusComplete:
		return s.Palette.Success
	case aria2.StatusError, aria2.StatusRemoved:
		return s.Palette.Danger
	case aria2.StatusWaiting, aria2.StatusPaused:
		return s.Palette.Warning
	}
	panic("unreachable")
}

func actionIcon(status aria2.Status) string {
	switch status {
	case aria2.StatusActive:
		return "pause-fill"
	case aria2.StatusComplete:
		return "check_circle-fill"
	case aria2.StatusError, aria2.StatusRemoved:
		return "restart_alt-fill"
	case aria2.StatusWaiting, aria2.StatusPaused:
		return "resume-fill"
	}
	panic("unreachable")
}

func shortest(paths []string) string {
	var best string
	for _, p := range paths {
		if best == "" || len(p) < len(best) {
			best = p
		}
	}
	return best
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
