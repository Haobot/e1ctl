// Package gui implements the e1gui desktop front end.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"context"
	"encoding/json"
	"net/url"
	"path"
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
	Programs *e1.Programs
	Recorder *e1.RecorderState
	LastSync time.Time
	Selected string
	Syncing  bool
	Err      string

	Entries []Entry
	Filter  string
	Query   string
	Loaded  bool

	Lang  string
	Theme string
	Tray  bool

	ProgressDone  int
	ProgressTotal int
	ProgressFile  string

	GUIApp       *gui.App
	TrayHandle   *gui.SystemTrayHandle
	ShowAdvanced bool

	Setup     []SetupStep
	ShowSetup bool
	Detecting bool
}

// NewApp builds the window state.
func NewApp(c *Client, eng *Engine, cfg config.Config) *App {
	return &App{C: c, Engine: eng, cfg: cfg, Filter: "all", Lang: "zh-CN", Theme: "system", Tray: true}
}

// Queue runs fn on the UI goroutine.
func (a *App) Queue(fn func(*gui.Window)) {
	if a.Window == nil {
		return
	}
	a.Window.QueueCommand(fn)
}

// hasPen reports whether a pen is reachable.
func (a *App) HasPen() bool { return a.Device != nil || len(a.Pens) > 0 }

// Refresh fetches the hero and library data in the background and applies it
// on the UI goroutine. Call it with a goroutine, not from the event loop.
func (a *App) Refresh(ctx context.Context) {
	snap, snapErr := FetchSnapshot(ctx, a.C)
	entries, libErr := FetchLibrary(ctx, a.C)
	programs, _ := FetchPrograms(ctx, a.C)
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
		if programs != nil {
			a.Programs = programs
		}
		a.Loaded = true
	})
}

// WatchRecorder keeps the App's live recording state current for the lifetime
// of ctx. It seeds from /v1/status, then follows the /v1/events stream — which
// the server feeds from the optional pen-side hook — and reconnects if the
// stream drops. Call it with a goroutine.
func (a *App) WatchRecorder(ctx context.Context) {
	for {
		if rec, err := FetchRecorder(ctx, a.C); err == nil {
			a.applyRecorder(rec)
		}
		_ = ReadEvents(ctx, a.C, func(e Event) {
			if e.Kind != "recording" {
				return
			}
			a.applyRecorder(RecorderFromEvent(e))
		})
		if ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// applyRecorder publishes a recorder state on the UI goroutine and rebuilds the
// tray whenever the recording flag flips, so its tooltip follows.
func (a *App) applyRecorder(rec *e1.RecorderState) {
	a.Queue(func(*gui.Window) {
		before := a.Recorder != nil && a.Recorder.Recording
		after := rec != nil && rec.Recording
		a.Recorder = rec
		if before != after {
			a.rebuildTray()
		}
	})
}

// RecorderLabel is the human label for the current recording state, such as
// "Recording · 20261209004812_meeting.wav". It is empty when the pen is idle or
// has no hook installed.
func (a *App) RecorderLabel() string {
	if a.Recorder == nil || !a.Recorder.Recording {
		return ""
	}
	label := T(a.Lang, "recording")
	if name := path.Base(a.Recorder.Path); name != "" && name != "." {
		label += " · " + name
	}
	return label
}

// Sync starts a sync, streams its progress and finishes on a terminal event or
// when the jobs list says nothing is running.
func (a *App) Sync(ctx context.Context) {
	if a.Syncing {
		return
	}
	a.Queue(func(*gui.Window) { a.Syncing = true })
	lang := a.Lang
	done := make(chan struct{}, 1)
	go func() {
		_, _ = a.C.Post(ctx, "/v1/sync", map[string]any{"dry_run": false})
		go func() {
			_ = ReadEvents(ctx, a.C, func(e Event) { a.onEvent(e, done, lang) })
		}()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				a.finishSync()
				return
			case <-done:
				a.finishSync()
				return
			case <-ticker.C:
				if !a.jobsRunning(ctx) {
					a.finishSync()
					return
				}
			}
		}
	}()
}

func (a *App) finishSync() {
	a.Queue(func(*gui.Window) { a.Syncing = false })
	if a.Window != nil {
		a.Refresh(a.Window.Ctx())
	}
}

func (a *App) jobsRunning(ctx context.Context) bool {
	b, err := a.C.Get(ctx, "/v1/jobs")
	if err != nil {
		return false
	}
	var jobs []store.Job
	if err := json.Unmarshal(b, &jobs); err != nil {
		return false
	}
	for _, j := range jobs {
		if j.State == store.JobRunning {
			return true
		}
	}
	return false
}

// onEvent applies one SSE event on the UI goroutine and fires notifications.
// A failed event that names a file is one failed recording, not the end.
func (a *App) onEvent(e Event, done chan<- struct{}, lang string) {
	a.Queue(func(*gui.Window) {
		switch e.Kind {
		case "copying":
			a.ProgressFile, _ = e.Fields["file"].(string)
			a.ProgressDone = intField(e.Fields["done"])
			a.ProgressTotal = intField(e.Fields["total"])
		case "done":
			a.ProgressDone, a.ProgressTotal, a.ProgressFile = 0, 0, ""
		case "failed":
			if _, perFile := e.Fields["file"]; !perFile {
				a.ProgressDone, a.ProgressTotal, a.ProgressFile = 0, 0, ""
			}
		}
	})
	switch e.Kind {
	case "done":
		a.notify(T(lang, "sync.done"), T(lang, "sync.done.body"))
		select {
		case done <- struct{}{}:
		default:
		}
	case "failed":
		if _, perFile := e.Fields["file"]; perFile {
			return
		}
		a.notify(T(lang, "sync.failed"), T(lang, "sync.failed.body"))
		select {
		case done <- struct{}{}:
		default:
		}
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

// FetchPrograms loads the pen program health; it needs a pen, so a failure is
// not an error for the GUI.
func FetchPrograms(ctx context.Context, c *Client) (*e1.Programs, error) {
	b, err := c.Get(ctx, "/v1/programs")
	if err != nil {
		return nil, err
	}
	var p e1.Programs
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, err
	}
	return &p, nil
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

// SetSelected sets the selected pen.
func (a *App) SetSelected(name string) {
	a.Queue(func(*gui.Window) { a.Selected = name })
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

// SetLang switches the UI language and persists it.
func (a *App) SetLang(lang string) {
	a.Lang = lang
	a.saveSettings()
	a.rebuildTray()
}

// SetTheme switches the theme preference, applies it and persists it.
func (a *App) SetTheme(theme string) {
	a.Theme = theme
	a.saveSettings()
	a.Queue(func(*gui.Window) { ApplyTheme(a.Window, theme) })
}

// SetTray enables or removes the tray icon and persists the preference.
func (a *App) SetTray(on bool) {
	a.Tray = on
	a.saveSettings()
	a.rebuildTray()
}

// rebuildTray removes and recreates the tray so a language change is reflected.
func (a *App) rebuildTray() {
	if a.GUIApp == nil || a.Window == nil {
		return
	}
	if a.TrayHandle != nil {
		a.GUIApp.RemoveSystemTray(a.TrayHandle)
		a.TrayHandle = nil
	}
	if a.Tray {
		_ = SetupTray(a)
	}
}

func (a *App) saveSettings() {
	if a.Window == nil {
		return
	}
	_ = SaveSettings(a.Window, Settings{Lang: a.Lang, Theme: a.Theme, Tray: a.Tray, Filter: a.Filter})
}

// APIURL is the server the GUI is talking to.
func (a *App) APIURL() string {
	if a.Engine != nil && a.Engine.BaseURL() != "" {
		return a.Engine.BaseURL()
	}
	return "http://" + a.cfg.Server.Addr
}

// APIToken is the configured server token (Advanced only).
func (a *App) APIToken() string { return a.cfg.Server.AuthToken }

// Logs returns the engine's recent log lines.
func (a *App) Logs() []string {
	if a.Engine == nil {
		return nil
	}
	return a.Engine.Logs()
}
