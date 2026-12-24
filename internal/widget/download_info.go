package widget

import (
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"time"

	"pull/internal/aria2"
	"pull/internal/downloader"
	"pull/internal/icons"
	"pull/internal/mathops"
	"pull/internal/theme"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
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
	timeColumnStyle     = s.Of(s.Gap(5))
	progressRowStyle    = s.Of(s.NoShrink(true), s.Gap(2), s.Align(s.Center))

	sizeStyle      = s.Of(s.NoWrap(true), s.MaxLines(1), s.FontSize(12))
	completedStyle = s.Of(sizeStyle, s.TextColor(s.Palette.Accent))
	totalStyle     = s.Of(sizeStyle, s.TextColor(theme.Secondary))
	speedStyle     = s.Of(sizeStyle, s.NoShrink(true), s.TextColor(theme.Tertiary))
	etaStyle       = s.Of(sizeStyle, s.NoShrink(true), s.TextColor(theme.Secondary))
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
	eta := entry.Select(func(e *downloader.Entry) string {
		if e.DownloadSpeed == 0 {
			return "∞"
		}
		left := e.TotalLength - e.CompletedLength
		speed := e.DownloadSpeed.BytesPerSecond()
		sec := mathops.RatToFloat64(left.Value(), int64(speed)) //nolint
		eta := time.Duration(sec * float64(time.Second))
		return formatDuration(eta)
	})

	ui.Row().Style(rowStyle).ContextMenu(func(m *ui.Menu) {
		e := entry.Peek()

		m.Item("Restart").Icon(icons.MenuIcon("restart_alt-fill")).OnClick(func() {
			restartDownload(mgr, e)
		})
		m.Item("Open " + directoryAlias(cases.Title(language.AmericanEnglish))).
			Icon(icons.MenuIcon("folder-fill")).
			OnClick(func() {
				p := shortest(e.Files)
				if p != "" {
					mygo.Shell.ShowItemInFolder(p)
				} else {
					err := mygo.Shell.OpenPath(e.Dir)
					if err != nil {
						slog.Error("failed to open path", "error", err)
					}
				}
			})
	}).Children(func() {
		ui.Button("").
			Disabled(done).
			Style(actionButtonStyle).
			OnClick(func() {
				toggleDownload(mgr, entry.Peek())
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

		ui.Column().Style(timeColumnStyle).Children(func() {
			ui.Text(speed).Style(speedStyle)
			ui.Text(eta).Style(etaStyle)
		})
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

func entryLabel(e downloader.Entry) string {
	if e.DisplayName != "" {
		return e.DisplayName
	}
	return e.GID.String()
}

func toggleDownload(mgr downloader.Manager, e downloader.Entry) {
	c := ui.Current()
	label := entryLabel(e)

	go func() {
		if e.Status == aria2.StatusActive {
			err := mgr.Pause(e.ID, false)
			if err != nil {
				slog.Error("failed to pause download", "id", e.ID, "gid", e.GID, "error", err)
				c.After(0, func() {
					c.Toast(fmt.Sprintf("Failed to pause %q: %v", label, err))
				})
				return
			}
			slog.Info("paused download", "id", e.ID, "gid", e.GID)
			return
		}
		err := mgr.Unpause(e.ID)
		if err != nil {
			slog.Error("failed to unpause download", "id", e.ID, "gid", e.GID, "error", err)
			c.After(0, func() {
				c.Toast(fmt.Sprintf("Failed to resume %q: %v", label, err))
			})
			return
		}
		slog.Info("unpaused download", "id", e.ID, "gid", e.GID)
	}()
}

func restartDownload(mgr downloader.Manager, e downloader.Entry) {
	c := ui.Current()
	label := entryLabel(e)

	go func() {
		err := mgr.Restart(e.ID)
		if err != nil {
			slog.Error("failed to restart download", "id", e.ID, "gid", e.GID, "error", err)
			c.After(0, func() {
				c.Toast(fmt.Sprintf("Failed to restart %q: %v", label, err))
			})
			return
		}
		slog.Info("restarted download", "id", e.ID, "gid", e.GID)
	}()
}

type unitSpec struct {
	unit   time.Duration
	suffix string
}

var compactUnits = []unitSpec{
	{365 * 24 * time.Hour, "y"},
	{7 * 24 * time.Hour, "w"},
	{24 * time.Hour, "d"},
	{time.Hour, "h"},
	{time.Minute, "m"},
	{time.Second, "s"},
}

// FormatDuration formats a time.Duration into a compact string like "5d 3min 3s".
func formatDuration(d time.Duration) string {
	if d == 0 {
		return "0s"
	}

	var sign string
	if d < 0 {
		sign = "-"
		d = -d
	}

	var count int
	var parts []string
	for _, u := range compactUnits {
		if count == 3 {
			break
		}
		if d >= u.unit {
			n := d / u.unit
			if n != 0 {
				count++
				d -= n * u.unit
				parts = append(parts, fmt.Sprintf("%d%s", n, u.suffix))
			}
		}
	}
	if len(parts) != 0 {
		return sign + strings.Join(parts, " ")
	}
	return "0s"
}

func directoryAlias(c cases.Caser) string {
	switch runtime.GOOS {
	case "windows":
		return c.String("folder")
	default:
		return c.String("directory")
	}
}
