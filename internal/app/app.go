// Package app implements the main application state, actions, and UI views.
package app

import (
	"log/slog"
	"strings"
	"sync"

	"pull/internal/aria2"
	"pull/internal/downloader"
	"pull/internal/icons"
	"pull/internal/theme"
	"pull/internal/widget"
	"pull/internal/widget/download_row"
	"pull/internal/widget/settings_page"

	"github.com/Nadim147c/material/v3"
	"github.com/Nadim147c/material/v3/color"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// App coordinates UI state and user actions with the download service.
type App struct {
	win       *mygo.Window
	service   downloader.Manager
	url       *ui.Signal[string]
	errorMsg  *ui.Signal[string]
	downloads *ui.Store[[]downloader.Entry]

	settingsPageToggle *ui.Signal[bool]
	settingsPage       widget.StatefulWidget

	mu     sync.Mutex
	post   func(func())
	closed bool
	wg     sync.WaitGroup
}

// New creates an App bound to service.
func New(service downloader.Manager) *App {
	a := &App{
		win:      nil,
		service:  service,
		url:      ui.NewSignal(""),
		errorMsg: ui.NewSignal(""),

		settingsPageToggle: ui.NewSignal(false),
		settingsPage:       nil,

		downloads: ui.NewStore(service.Snapshot()),
		mu:        sync.Mutex{},
		post:      nil,
		closed:    false,
		wg:        sync.WaitGroup{},
	}
	service.SetOnChange(a.onDownloadsChanged)
	return a
}

// BindWindow configures asynchronous UI updates through win.
func (a *App) BindWindow(win *mygo.Window) {
	if win == nil {
		return
	}
	a.mu.Lock()
	a.win = win
	if !a.closed {
		a.post = win.Update
	}
	a.mu.Unlock()
	a.postUpdate(func() {
		a.reconcile(a.service.Snapshot())
	})
}

// Close stops posting new UI updates and waits for in-flight UI tasks.
func (a *App) Close() {
	a.mu.Lock()
	a.closed = true
	a.post = nil
	a.mu.Unlock()
	a.wg.Wait()
}

// View renders the main window content.
func (a *App) View() {
	theme.Use()
	c := ui.Current()
	a.setPostIfUnset(c.Post)

	ui.Column().Style(pageStyle).Children(func() {
		a.headerView()
		a.inputBarView()
		ui.Show(func() bool { return a.errorMsg.Get() != "" }, func() {
			ui.Text(a.errorMsg).Style(errorStyle)
		})
		a.downloadsView()
		a.settingsModal()
	})
}

func (a *App) headerView() {
	ui.Row().Children(func() {
		ui.Text("Pull Download Manager").Style(titleStyle)
		ui.Spacer()
		ui.Dynamic(func() {
			ui.Button("").Style(rawButton).Children(func() {
				ui.Icon(icons.SVG("settings-fill"))
			}).OnClick(func() {
				a.settingsPageToggle.Set(true)
			})
		})
	})
}

func (a *App) settingsModal() {
	ui.Show(a.settingsPageToggle, func() {
		ui.Overlay(func() {
			ui.Box().Style(modalStyle).Draw(func(p *ui.Painter, r ui.Rect) {
				frost.Draw(p, r, shader.Options{ //nolint
					BackdropBlur: 12,
					Uniforms: map[string]any{
						"Tint": theme.Role(func(c *material.Colors) color.ARGB {
							return (0xbb << 24) | (c.Background & 0xffffff)
						})(),
					},
					Radius: 16,
				})
			}).Modal().Children(func() {
				if a.settingsPage == nil {
					a.settingsPage = settings_page.NewSettingsPage(a.win, a.settingsPageToggle)
				}
				a.settingsPage.View()
			})
		})
	})
}

func (a *App) inputBarView() {
	ui.Row().Style(inputRowStyle).Children(func() {
		ui.TextInput(a.url).
			OnSubmit(a.submitURL).
			Placeholder("https://example.com/file.zip").
			Label("Download URL").
			Style(urlInputStyle)
		ui.PrimaryButton("+").
			Label("Add download").
			Style(addButtonStyle).
			OnClick(a.submitURL)
	})
}

func (a *App) downloadsView() {
	hasDownloads := a.downloads.Select(func(entries *[]downloader.Entry) bool {
		return len(*entries) > 0
	})

	ui.ScrollView().Style(listStyle).Children(func() {
		ui.Show(func() bool { return !hasDownloads.Get() }, func() {
			ui.Text("No downloads yet.").Style(emptyStyle)
		})
		ui.ForStore(a.downloads, entryGID, func(item *ui.Store[downloader.Entry]) {
			download_row.DownloadRow(a.service, item)
		})
	})
}

func (a *App) submitURL() {
	raw := strings.TrimSpace(a.url.Get())
	if raw == "" {
		a.errorMsg.Set("Please enter a download URL.")
		return
	}

	a.errorMsg.Set("")
	a.url.Set("")

	a.wg.Go(func() {
		_, err := a.service.AddURI([]string{raw}, nil)
		if err != nil {
			slog.Error("failed to add download URI", "uri", raw, "error", err)
			a.postUpdate(func() {
				a.errorMsg.Set(err.Error())
			})
		}
	})
}

func (a *App) setPostIfUnset(post func(func())) {
	a.mu.Lock()
	if !a.closed && a.post == nil {
		a.post = post
	}
	a.mu.Unlock()
}

func (a *App) onDownloadsChanged(entries []downloader.Entry) {
	a.postUpdate(func() {
		a.reconcile(entries)
	})
}

func (a *App) postUpdate(fn func()) {
	a.mu.Lock()
	if a.closed || a.post == nil {
		a.mu.Unlock()
		return
	}
	post := a.post
	a.mu.Unlock()

	post(fn)
}

func (a *App) reconcile(entries []downloader.Entry) {
	a.downloads.Update(func(dst *[]downloader.Entry) {
		ui.Reconcile(dst, entries, entryGID)
	})
}

func entryGID(e downloader.Entry) aria2.GID {
	return e.GID
}
