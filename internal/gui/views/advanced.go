// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	"strings"

	egui "e1ctl/internal/gui"

	gui "github.com/go-gui-org/go-gui/gui"
)

// Advanced toggles the Advanced panel.
func Advanced(w *gui.Window) {
	a := gui.State[egui.App](w)
	a.Queue(func(*gui.Window) { a.ShowAdvanced = !a.ShowAdvanced })
}

// advancedView shows device details, programs, engine status and the log.
func advancedView(w *gui.Window) gui.View {
	a := gui.State[egui.App](w)
	children := []gui.View{
		gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "advanced.title"), TextStyle: gui.CurrentTheme().TextStyleDisplay}),
	}
	if a.Device != nil {
		children = append(children,
			gui.Text(gui.TextCfg{Text: a.Device.SN + " · " + a.Device.Model}),
			gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "device.firmware") + " " + a.Device.Firmware + " · " + egui.T(a.Lang, "device.ssid") + " " + a.Device.SSID}),
		)
	}
	if a.Programs != nil {
		children = append(children, gui.Text(gui.TextCfg{
			Text: egui.T(a.Lang, "advanced.programs") + ": clock=" + string(a.Programs.Clock) +
				" uploader=" + string(a.Programs.Uploader) + " hook=" + string(a.Programs.Hook),
		}))
	}
	mode := egui.T(a.Lang, "advanced.attached")
	if a.Engine != nil && a.Engine.Embedded() {
		mode = egui.T(a.Lang, "advanced.embedded")
	}
	token := a.APIToken()
	if token == "" {
		token = "(none)"
	}
	children = append(children,
		gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "advanced.mode") + ": " + mode}),
		gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "advanced.api") + ": " + a.APIURL()}),
		gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "advanced.token") + ": " + token}),
		gui.Button(gui.ButtonCfg{
			ID:      "open-api",
			Label:   egui.T(a.Lang, "advanced.openApi"),
			OnClick: func(gui.EventCtx) { _ = egui.OpenPath(a.APIURL()) },
		}),
	)
	if logs := a.Logs(); len(logs) > 0 {
		children = append(children, gui.Text(gui.TextCfg{Text: strings.Join(logs, "\n")}))
	}
	return gui.Column(gui.ContainerCfg{Content: children})
}
