// Package views renders the e1gui windows.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	egui "e1ctl/internal/gui"

	gui "github.com/go-gui-org/go-gui/gui"
)

// Root is the placeholder first view; later tasks replace it with the hero
// and library.
func Root(w *gui.Window) gui.View {
	a := gui.State[egui.App](w)
	status := "connected"
	if a == nil || a.C == nil {
		status = "connecting…"
	}
	return gui.Column(gui.ContainerCfg{
		Content: []gui.View{
			gui.Text(gui.TextCfg{Text: "E1 Recorder"}),
			gui.Text(gui.TextCfg{Text: status}),
		},
	})
}
