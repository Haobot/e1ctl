// Package gui implements the e1gui desktop front end.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"e1ctl/internal/config"

	gui "github.com/go-gui-org/go-gui/gui"
)

// App is the per-window state.
type App struct {
	C      *Client
	Engine *Engine
	cfg    config.Config
	Window *gui.Window
}

// NewApp builds the window state.
func NewApp(c *Client, eng *Engine, cfg config.Config) *App {
	return &App{C: c, Engine: eng, cfg: cfg}
}
