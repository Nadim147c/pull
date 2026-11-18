package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"uuid"

	"pull/internal/config"
	"pull/internal/manager"
	"pull/internal/mathops"

	"github.com/adrg/xdg"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var env = "debug"

// app is the state the window shows. Its view builds the interface from
// it, on the main thread, whenever the window needs a frame: after input,
// after Window.Update, and while something animates.
type app struct {
	ctx     context.Context
	mu      sync.Mutex
	wg      sync.WaitGroup
	url     string
	manager *manager.Manager
	prog    map[uuid.UUID]manager.Progress
	errs    []error
}

func (a *app) view(c *ui.Context) {
	a.mu.Lock()
	errs := a.errs
	a.errs = nil
	a.mu.Unlock()

	for _, err := range errs {
		c.Toast(err.Error())
	}

	t := c.Theme()

	ui.Column(c).Fill().Center().Gap(16).Padding(24).MinWidth(200).Children(func() {
		ui.Text(c, "pull").FontSize(26).Bold()
		ui.TextInput(c, &a.url).Placeholder("https://example.com/myfile").Label("URL").Width(240)

		b := ui.Button(c, "Download")
		if b.Clicked() {
			slog.Debug("download requested", "url", a.url)
			c.Toast("Downlaoding " + a.url)

			a.wg.Go(func() {
				_, err := a.manager.Download(a.ctx, manager.Request{
					URL:  a.url,
					Dest: xdg.UserDirs.Download,
				})
				if err != nil {
					slog.Error("download failed", "error", err)
					a.mu.Lock()
					a.errs = append(a.errs, err)
					a.mu.Unlock()
				}
			})
		}

		c.AnimationFrame()

		for id, prog := range a.prog {
			ui.Text(c, filepath.Base(prog.Dest))
			ui.Text(c, "id "+id.String()).FontSize(12).TextColor(t.TextMuted)
			ui.Progress(c, mathops.RatToFloat64(prog.Done, prog.Total)).MinWidth(200)
		}
	})
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var logLevel slog.Level = slog.LevelDebug
	if env != "debug" {
		logLevel = slog.LevelInfo
	}

	// TODO: use structured logger
	slog.SetDefault(slog.New(
		slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel}),
	))

	a := &app{
		ctx:  ctx,
		prog: make(map[uuid.UUID]manager.Progress),
	}
	defer a.wg.Wait()

	mygo.App.WhenReady(func() {
		config.Config.Load()
		a.manager = manager.NewManager()
		a.manager.OnProgress = func(p manager.Progress) {
			if p.Finished {
				delete(a.prog, p.ID)
			} else {
				a.prog[p.ID] = p
			}
		}

		mygo.NewWindow(mygo.WindowOptions{
			Title:     "pull",
			Width:     480,
			Height:    360,
			MinWidth:  320,
			MinHeight: 280,
			StateKey:  "main",
			Content:   ui.View(a.view),
		})
	})

	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		cancel()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
