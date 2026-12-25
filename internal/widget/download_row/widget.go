package download_row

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
		s.Padding(14, 16),
		s.Radius(10),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Gap(16),
		s.Align(s.Center),
	)

	metaColumnStyle  = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))
	titleRowStyle    = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.MinWidth(0))
	nameStyle        = s.Of(s.FontWeight(s.Semibold), s.FontSize(14), s.MaxLines(1), s.MinWidth(0))
	detailStyle      = s.Of(s.TextColor(s.Palette.TextMuted), s.FontSize(12), s.MaxLines(1))
	statusBadgeStyle = s.Of(
		s.NoShrink(true),
		s.NoWrap(true),
		s.MaxLines(1),
		s.FontSize(11),
		s.FontWeight(s.Medium),
		s.Padding(2, 8),
		s.Radius(999),
		s.Background(theme.SurfaceVariant),
	)

	activeMetricsStyle = s.Of(s.Width(220), s.NoShrink(true), s.Gap(6))
	metricsTextRow     = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(6))
	percentStyle       = s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))

	telemetryStyle = s.Of(s.Width(96), s.NoShrink(true), s.Gap(3), s.Align(s.End))
	summaryStyle   = s.Of(s.Width(130), s.NoShrink(true), s.Gap(3), s.Align(s.End))

	sizeStyle      = s.Of(s.NoWrap(true), s.MaxLines(1), s.FontSize(12))
	completedStyle = s.Of(sizeStyle, s.TextColor(s.Palette.Accent))
	totalStyle     = s.Of(sizeStyle, s.TextColor(theme.Secondary))
	speedStyle     = s.Of(sizeStyle, s.NoShrink(true), s.TextColor(theme.Tertiary))
	etaStyle       = s.Of(sizeStyle, s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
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
	done := entry.Select(func(e *downloader.Entry) bool { return e.Status == aria2.StatusComplete })
	showProgress := entry.Select(func(e *downloader.Entry) bool {
		return e.Status == aria2.StatusActive || e.Status == aria2.StatusWaiting ||
			e.Status == aria2.StatusPaused
	})

	completed := entry.Select(
		func(e *downloader.Entry) string { return e.CompletedLength.String() },
	)
	total := entry.Select(func(e *downloader.Entry) string { return e.TotalLength.String() })
	progress := entry.Select(func(e *downloader.Entry) float64 {
		return mathops.RatToFloat64(e.CompletedLength, e.TotalLength)
	})
	percentLabel := entry.Select(func(e *downloader.Entry) string {
		pct := mathops.RatToFloat64(e.CompletedLength, e.TotalLength) * 100
		if pct < 0 {
			pct = 0
		}
		if pct > 100 {
			pct = 100
		}
		return fmt.Sprintf("%.0f%%", pct)
	})
	speed := entry.Select(func(e *downloader.Entry) string {
		if e.Status == aria2.StatusActive {
			return e.DownloadSpeed.String()
		}
		return "Paused"
	})
	eta := entry.Select(func(e *downloader.Entry) string {
		if e.Status != aria2.StatusActive || e.DownloadSpeed == 0 {
			return "—"
		}
		left := e.TotalLength - e.CompletedLength
		bps := e.DownloadSpeed.BytesPerSecond()
		sec := mathops.RatToFloat64(left.Value(), int64(bps)) //nolint
		return formatDuration(time.Duration(sec * float64(time.Second)))
	})

	ui.Row().Style(rowStyle).ContextMenu(func(m *ui.Menu) {
		e := entry.Peek()

		m.Item("Resume").
			Icon(icons.MenuIcon("resume-fill")).
			Disabled(e.Status != aria2.StatusPaused).
			OnClick(runAsync(e, "resume", func(e downloader.Entry) error {
				return mgr.Unpause(e.ID)
			}))
		m.Item("Pause").
			Icon(icons.MenuIcon("pause-fill")).
			Disabled(e.Status != aria2.StatusActive && e.Status != aria2.StatusWaiting).
			OnClick(runAsync(e, "pause", func(e downloader.Entry) error {
				return mgr.Pause(e.ID, false)
			}))
		m.Item("Restart").
			Icon(icons.MenuIcon("restart_alt-fill")).
			OnClick(runAsync(e, "restart", func(e downloader.Entry) error {
				return mgr.Restart(e.ID)
			}))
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
		m.Item("Remove").
			Icon(icons.MenuIcon("delete-fill")).
			OnClick(runAsync(e, "remove", func(e downloader.Entry) error {
				return mgr.Remove(e.ID, false)
			}))
	}).Children(func() {
		ui.Column().Style(metaColumnStyle).Children(func() {
			ui.Row().Style(titleRowStyle).Children(func() {
				ui.Text(name).Style(nameStyle)
				ui.Text(status).Style(statusBadgeStyle, s.TextColor(func() s.Color {
					return statusColor(state.Get())
				}))
			})
			ui.Show(showPath, func() {
				ui.Text(outPath).Style(detailStyle)
			}, func() {
				ui.Text(id).Style(detailStyle)
			})
		})

		ui.Show(showProgress, func() {
			ui.Column().Style(activeMetricsStyle).Children(func() {
				ui.Row().Style(metricsTextRow).Children(func() {
					ui.Text(completed).Style(completedStyle)
					ui.Text("/").Style(detailStyle)
					ui.Text(total).Style(totalStyle)
					ui.Spacer()
					ui.Text(percentLabel).Style(percentStyle)
				})
				ui.ProgressBar(progress)
			})

			ui.Column().Style(telemetryStyle).Children(func() {
				ui.Text(speed).Style(speedStyle)
				ui.Text(eta).Style(etaStyle)
			})
		}, func() {
			ui.Column().Style(summaryStyle).Children(func() {
				ui.Text(total).Style(totalStyle)
				ui.Show(done, func() {
					ui.Text("Saved").Style(detailStyle)
				}, func() {
					ui.Text(status).Style(detailStyle)
				})
			})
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

func runAsync(
	e downloader.Entry,
	toast string,
	fn func(e downloader.Entry) error,
) func() {
	return func() {
		label := entryLabel(e)
		c := ui.Current()
		go func() {
			err := fn(e)
			if err != nil {
				slog.Error("Failed to "+toast, "id", e.ID, "gid", e.GID, "error", err)
				c.After(0, func() {
					c.Toast(fmt.Sprintf("Failed to %s %q: %v", toast, label, err))
				})
				return
			}
		}()
	}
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
