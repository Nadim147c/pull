package main

import (
	"context"
	"log/slog"
	"maps"
	"os"
	"path/filepath"

	"pull/internal/app"
	"pull/internal/aria2"
	"pull/internal/config"
	"pull/internal/db"
	"pull/internal/downloader"
	"pull/internal/model"
	"pull/internal/theme"

	"github.com/adrg/xdg"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func run() error {
	slog.SetLogLoggerLevel(slog.LevelDebug)

	err := config.Config.Load()
	if err != nil {
		return err
	}
	database, err := db.Open(context.Background(), db.DefaultPath())
	if err != nil {
		return err
	}
	defer func() {
		closeErr := database.Close()
		if closeErr != nil {
			slog.Error("failed to close database", "error", closeErr)
		}
	}()

	aria2Cfg := config.Config.Aria2()
	maps.Copy(aria2Cfg, map[string]string{
		config.Aria2SaveSession:         filepath.Join(xdg.StateHome, "pull", "aria2.session"),
		config.Aria2SaveSessionInterval: "10", // Seconds
	})
	mgr, err := downloader.New(context.Background(), downloader.Config{
		Aria2Options: aria2Cfg,
		PollInterval: config.ProgressInterval,
		Store:        model.NewDownloadStore(database.DB),
		OnChange:     nil,
	})
	if err != nil {
		return err
	}
	defer func() {
		closeErr := mgr.Close()
		if closeErr != nil {
			slog.Error("failed to close download manager", "error", closeErr)
		}
		deinitErr := aria2.Deinit()
		if deinitErr != nil {
			slog.Error("failed to deinit aria2", "error", deinitErr)
		}
	}()

	application := app.New(mgr)
	stopThemeUpdate := mygo.Theme.OnUpdated(func() {
		p := mygo.Theme.Preferences()
		theme.Generate(p.Accent, mygo.Theme.IsDark())
	})

	mygo.App.WhenReady(func() {
		p := mygo.Theme.Preferences()
		theme.Generate(p.Accent, mygo.Theme.IsDark())
		win := mygo.NewWindow(
			mygo.WindowOptions{ //nolint:exhaustruct_v5 // WindowOptions has many optional platform fields.
				Title:     "Pull Download Manager",
				Width:     560,
				Height:    400,
				MinWidth:  320,
				MinHeight: 280,
				// Opens where the user left it last time.
				StateKey: "main",
				// The window shows the interface MyGo draws, not a web page.
				Content: ui.View(application.View),
			},
		)
		application.BindWindow(win)
	})

	mygo.App.OnQuit(func() {
		stopThemeUpdate()
		closeErr := mgr.Close()
		if closeErr != nil {
			slog.Error("failed to close download manager", "error", closeErr)
		}
		application.Close()
	})

	return mygo.App.Run()
}

func main() {
	err := run()
	if err != nil {
		slog.Error("application exited with error", "error", err)
		os.Exit(1)
	}
}
