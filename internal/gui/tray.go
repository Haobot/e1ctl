// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	_ "embed"
	"errors"

	gui "github.com/go-gui-org/go-gui/gui"
)

//go:embed trayicon.png
var trayIcon []byte

// SetupTray creates the tray icon and menu. It is a no-op (returning an error)
// when the desktop has no tray.
func SetupTray(a *App) error {
	if a.GUIApp == nil || a.Window == nil {
		return errors.New("gui: tray needs the app and window")
	}
	handle, err := a.GUIApp.SetSystemTray(gui.SystemTrayCfg{
		Tooltip: a.trayTooltip(),
		IconPNG: trayIcon,
		Menu: []gui.NativeMenuItemCfg{
			{ID: "show", Text: T(a.Lang, "tray.show")},
			{ID: "sync", Text: T(a.Lang, "tray.sync")},
			{ID: "folder", Text: T(a.Lang, "tray.folder")},
			{Separator: true},
			{ID: "quit", Text: T(a.Lang, "tray.quit")},
		},
		OnAction: func(id string) {
			switch id {
			case "show":
				a.Queue(func(w *gui.Window) { w.Show() })
			case "sync":
				if a.Window != nil {
					a.Sync(a.Window.Ctx())
				}
			case "folder":
				_ = RevealPath(a.cfg.AudioDir)
			case "quit":
				a.Quit()
			}
		},
	})
	if err != nil {
		return err
	}
	a.TrayHandle = handle
	return nil
}

// trayTooltip is the tray icon's hover text: the app name, plus the live
// recording label while the pen is recording.
func (a *App) trayTooltip() string {
	tip := "E1 Recorder"
	if rec := a.RecorderLabel(); rec != "" {
		tip += " · " + rec
	}
	return tip
}

// Quit removes the tray and closes every window.
func (a *App) Quit() {
	if a.GUIApp != nil {
		if a.TrayHandle != nil {
			a.GUIApp.RemoveSystemTray(a.TrayHandle)
			a.TrayHandle = nil
		}
		for _, w := range a.GUIApp.Windows() {
			w.Close()
		}
	}
	if a.Window != nil {
		a.Window.Close()
	}
}

// OnCloseRequest hides to the tray when one is available, else quits.
func (a *App) OnCloseRequest(w *gui.Window) {
	if a.Tray && a.TrayHandle != nil {
		w.Hide()
		if !w.IsVisible() {
			return
		}
	}
	a.Quit()
}
