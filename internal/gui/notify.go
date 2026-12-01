// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	gui "github.com/go-gui-org/go-gui/gui"
)

// notify posts an OS notification on the UI goroutine.
func (a *App) notify(title, body string) {
	a.Queue(func(w *gui.Window) {
		w.NativeNotification(gui.NativeNotificationCfg{Title: title, Body: body})
	})
}
