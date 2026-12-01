// Package gui implements the e1gui desktop front end.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"context"
	"net/url"
	"time"

	"e1ctl/internal/config"
	"e1ctl/internal/e1"
	"e1ctl/internal/pendisco"
	"e1ctl/internal/store"

	gui "github.com/go-gui-org/go-gui/gui"
)

// App is the per-window state.
type App struct {
	C      *Client
	Engine *Engine
	cfg    config.Config
	Window *gui.Window

	Device   *e1.Device
	Pens     []pendisco.Pen
	Jobs     []store.Job
	LastSync time.Time
	Selected string
	Syncing  bool
	Err      string

	Entries []Entry
	Filter  string
	Query   string

	Lang  string
	Theme string
	Tray  bool

	GUIApp       *gui.App
	TrayHandle   *gui.SystemTrayHandle
	ShowAdvanced bool

	ProgressDone  int
	ProgressTotal int
	ProgressFile  string

	Setup     []SetupStep
	ShowSetup bool
	Detecting bool
}

// NewApp builds the window state.
func NewApp(c *Client, eng *Engine, cfg config.Config) *App {
	return &App{C: c, Engine: eng, cfg: cfg, Filter: "all", Lang: "zh-CN", Theme: "system", Tray: true}
}

// SetLang switches the UI language and persists it.
func (a *App) SetLang(lang string) {
	a.Lang = lang
	a.saveSettings()
}

// SetTheme switches the theme preference and persists it.
func (a *App) SetTheme(theme string) {
	a.Theme = theme
	a.saveSettings()
}

func (a *App) saveSettings() {
	if a.Window == nil {
		return
	}
	_ = SaveSettings(a.Window, Settings{Lang: a.Lang, Theme: a.Theme, Tray: a.Tray, Filter: a.Filter})
}

// APIURL is the embedded server's address.
func (a *App) APIURL() string { return "http://" + a.cfg.Server.Addr }

// Queue runs fn on the UI goroutine.
func (a *App) Queue(fn func(*gui.Window)) {
	if a.Window == nil {
		return
	}
	a.Window.QueueCommand(fn)
}

// Refresh fetches the hero and library data in the background and applies it
// on the UI goroutine. Call it with a goroutine, not from the event loop.
func (a *App) Refresh(ctx context.Context) {
	snap, snapErr := FetchSnapshot(ctx, a.C)
	entries, libErr := FetchLibrary(ctx, a.C)
	a.Queue(func(*gui.Window) {
		if snapErr != nil {
			a.Err = snapErr.Error()
		} else {
			a.Err = ""
			a.Device = snap.Device
			a.Pens = snap.Pens
			a.Jobs = snap.Jobs
			a.LastSync = snap.LastSync
		}
		if libErr != nil {
			a.Err = libErr.Error()
		} else {
			a.Entries = entries
		}
	})
}

// Sync starts a sync in the background and streams its progress.
func (a *App) Sync(ctx context.Context) {
	if a.Syncing {
		return
	}
	a.Queue(func(*gui.Window) { a.Syncing = true })
	go func() {
		_, _ = a.C.Post(ctx, "/v1/sync", map[string]any{"dry_run": false})
		_ = ReadEvents(ctx, a.C, a.onEvent)
		a.Queue(func(*gui.Window) { a.Syncing = false })
		a.Refresh(ctx)
	}()
}

// onEvent applies one SSE event on the UI goroutine and fires notifications.
func (a *App) onEvent(e Event) {
	a.Queue(func(*gui.Window) {
		switch e.Kind {
		case "copying":
			a.ProgressFile, _ = e.Fields["file"].(string)
			a.ProgressDone = intField(e.Fields["done"])
			a.ProgressTotal = intField(e.Fields["total"])
		case "done", "failed":
			a.ProgressDone, a.ProgressTotal, a.ProgressFile = 0, 0, ""
		}
	})
	switch e.Kind {
	case "done":
		a.notify(T(a.Lang, "sync.done"), "录音已更新")
	case "failed":
		a.notify(T(a.Lang, "sync.failed"), "请查看日志")
	}
}

func intField(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	default:
		return 0
	}
}

// RunDetect re-runs the prerequisite detectors in the background.
func (a *App) RunDetect(ctx context.Context) {
	a.Queue(func(*gui.Window) { a.Detecting = true })
	go func() {
		steps := DetectSetup(ctx, a.cfg.ADBPath)
		a.Queue(func(*gui.Window) {
			a.Setup = steps
			a.Detecting = false
		})
	}()
}

// FinishSetup leaves the setup state for the hero.
func (a *App) FinishSetup() {
	if a.Window == nil {
		return
	}
	a.ShowSetup = false
	a.Refresh(a.Window.Ctx())
}

// SetFilter sets the library filter pill.
func (a *App) SetFilter(f string) {
	a.Queue(func(*gui.Window) { a.Filter = f })
}

// SetQuery sets the library search text.
func (a *App) SetQuery(q string) {
	a.Queue(func(*gui.Window) { a.Query = q })
}

func (a *App) entry(id string) (Entry, bool) {
	for _, e := range a.Entries {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

// Open plays a local recording in the system player.
func (a *App) Open(id string) {
	e, ok := a.entry(id)
	if !ok || e.LocalPath == "" {
		return
	}
	go func() { _ = OpenPath(e.LocalPath) }()
}

// Reveal opens the folder containing a local recording.
func (a *App) Reveal(id string) {
	e, ok := a.entry(id)
	if !ok || e.LocalPath == "" {
		return
	}
	go func() { _ = RevealPath(e.LocalPath) }()
}

// Copy asks the server to copy one recording from the pen. The route is added
// in the server's M4; until then this is a no-op that reports nothing.
func (a *App) Copy(id string) {
	if a.Window == nil {
		return
	}
	go func() {
		_, _ = a.C.Post(a.Window.Ctx(), "/v1/recordings/"+url.PathEscape(id)+"/pull", nil)
	}()
}
