// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	egui "e1ctl/internal/gui"

	gui "github.com/go-gui-org/go-gui/gui"
)

// Advanced toggles the Advanced panel.
func Advanced(w *gui.Window) {
	a := gui.State[egui.App](w)
	a.ShowAdvanced = !a.ShowAdvanced
}

// advancedView shows device details and engine status.
func advancedView(w *gui.Window) gui.View {
	a := gui.State[egui.App](w)
	children := []gui.View{
		gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "advanced.title"), TextStyle: gui.CurrentTheme().TextStyleDisplay}),
	}
	if a.Device != nil {
		children = append(children, gui.Text(gui.TextCfg{Text: a.Device.SN + " · " + a.Device.Model}))
	}
	mode := egui.T(a.Lang, "advanced.attached")
	if a.Engine != nil && a.Engine.Embedded() {
		mode = egui.T(a.Lang, "advanced.embedded")
	}
	children = append(children,
		gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "advanced.mode") + ": " + mode}),
		gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "advanced.api") + ": " + a.APIURL()}),
		gui.Button(gui.ButtonCfg{
			ID:      "open-api",
			Label:   egui.T(a.Lang, "advanced.openApi"),
			OnClick: func(gui.EventCtx) { _ = egui.OpenPath(a.APIURL()) },
		}),
	)
	return gui.Column(gui.ContainerCfg{Content: children})
}
