package main

import (
	"cmp"
	"context"
	"errors"
	"log"
	"log/slog"
	"slices"
	"sync"
	"time"

	"pull/internal/aria2"
	"pull/internal/config"
	"pull/internal/mathops"
	"pull/internal/widget"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type downloadEntry struct {
	gid  aria2.GID
	info aria2.DownloadInfo
}

type app struct {
	mu        sync.Mutex
	wg        sync.WaitGroup
	url       *ui.Signal[string]
	entries   *ui.Signal[[]downloadEntry]
	downloads map[aria2.GID]aria2.DownloadInfo
	session   *aria2.Session
}

func newApp(ctx context.Context) (*app, error) {
	err := aria2.Init()
	if err != nil {
		return nil, err
	}

	err = config.Config.Load()
	if err != nil {
		return nil, err
	}

	a := &app{
		url: ui.NewSignal(""),
		entries: ui.NewSignalFunc(
			[]downloadEntry{},
			func(_, _ []downloadEntry) bool { return false },
		),
		downloads: make(map[aria2.GID]aria2.DownloadInfo),
		session:   nil,
	}

	session, err := aria2.NewSession(config.Config.Aria2(), aria2.Config{
		KeepRunning: true,
		OnEvent: func(s *aria2.Session, event aria2.Event, gid aria2.GID) {
			select {
			case <-ctx.Done():
				return
			default:
				d, err := s.Info(gid)
				slog.Info("Download update", "gid", gid, "event", event, "progress", mathops.RatToFloat64(d.CompletedLength, d.TotalLength)*100)
				if err == nil {
					a.upsertDownload(gid, d)
				}
			}
		},
	})
	if err != nil {
		return nil, err
	}

	a.wg.Go(func() {
		ticker := time.NewTicker(time.Second / 4)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				a.mu.Lock()
				gids := make([]aria2.GID, 0, len(a.downloads))
				for gid := range a.downloads {
					gids = append(gids, gid)
				}
				a.mu.Unlock()

				updates := make([]downloadEntry, 0, len(gids))
				for _, gid := range gids {
					d, err := session.Info(gid)
					if err == nil {
						updates = append(updates, downloadEntry{gid: gid, info: d})
					}
				}

				if len(updates) > 0 {
					a.mu.Lock()
					for _, update := range updates {
						// Don't bring back a download removed while Info was running.
						if _, exists := a.downloads[update.gid]; exists {
							a.downloads[update.gid] = update.info
						}
					}
					a.mu.Unlock()

					a.publishDownloads()
				}
			}
		}
	})

	a.session = session

	a.wg.Go(func() {
		err := session.Run(ctx)
		if err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("failed to run session", "error", err)
		} else {
			slog.Info("stopped aria2 session")
		}
	})

	return a, nil
}

func (a *app) snapshotLocked() []downloadEntry {
	out := make([]downloadEntry, 0, len(a.downloads))
	for gid, info := range a.downloads {
		out = append(out, downloadEntry{gid: gid, info: info})
	}
	slices.SortFunc(out, func(x, y downloadEntry) int {
		return cmp.Compare(x.gid.String(), y.gid.String())
	})
	return out
}

func (a *app) publishDownloads() {
	mygo.RunOnMain(func() {
		a.mu.Lock()
		snapshot := a.snapshotLocked()
		a.mu.Unlock()

		a.entries.Set(snapshot)
	})
}

func (a *app) upsertDownload(gid aria2.GID, info aria2.DownloadInfo) {
	a.mu.Lock()
	a.downloads[gid] = info
	a.mu.Unlock()

	a.publishDownloads()
}

var (
	page  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(16), s.Padding(24))
	title = s.Of(s.FontSize(26), s.FontWeight(s.Bold))
)

func (a *app) view() {
	ui.Column().Style(page).Children(func() {
		ui.Text("test").Style(title)
		ui.TextInput(a.url).Placeholder("Your name").Label("Name").Style(s.Width(240))
		ui.PrimaryButton("+").Style(s.Width(44)).OnClick(func() {
			u := a.url.Get()
			if _, err := a.session.AddURI([]string{u}, aria2.Options{}); err != nil {
				log.Println("add uri:", err)
			}
		})
		ui.For(a.entries, func(e downloadEntry) aria2.GID {
			return e.gid
		}, func(e downloadEntry) {
			ui.Row().Children(func() {
				widget.DownloadInfo(e.gid, e.info).View()
			})
		})
	})
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	app, err := newApp(ctx)
	if err != nil {
		log.Fatal(err)
	}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{ //nolint
			Title:     "Pull Download Manager",
			Width:     480,
			Height:    360,
			MinWidth:  320,
			MinHeight: 280,
			// Opens where the user left it last time.
			StateKey: "main",
			// The window shows the interface MyGo draws, not a web page.
			Content: ui.View(app.view),
		})
	})
	mygo.App.OnQuit(func() {
		cancel()
		app.wg.Wait()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
