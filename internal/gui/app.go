// Package gui implements the e1gui desktop front end.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"context"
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

	Setup     []SetupStep
	ShowSetup bool
	Detecting bool
}

// NewApp builds the window state.
func NewApp(c *Client, eng *Engine, cfg config.Config) *App {
	return &App{C: c, Engine: eng, cfg: cfg}
}

// Queue runs fn on the UI goroutine.
func (a *App) Queue(fn func(*gui.Window)) {
	if a.Window == nil {
		return
	}
	a.Window.QueueCommand(fn)
}

// Refresh fetches the hero data in the background and applies it on the UI
// goroutine. Call it with a goroutine, not from the event loop.
func (a *App) Refresh(ctx context.Context) {
	snap, err := FetchSnapshot(ctx, a.C)
	a.Queue(func(*gui.Window) {
		if err != nil {
			a.Err = err.Error()
			return
		}
		a.Err = ""
		a.Device = snap.Device
		a.Pens = snap.Pens
		a.Jobs = snap.Jobs
		a.LastSync = snap.LastSync
	})
}

// Sync starts a sync in the background.
func (a *App) Sync(ctx context.Context) {
	if a.Syncing {
		return
	}
	a.Queue(func(*gui.Window) { a.Syncing = true })
	go func() {
		_, _ = a.C.Post(ctx, "/v1/sync", map[string]any{"dry_run": false})
		a.Queue(func(*gui.Window) { a.Syncing = false })
		a.Refresh(ctx)
	}()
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
