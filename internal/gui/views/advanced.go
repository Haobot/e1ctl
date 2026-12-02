// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	"fmt"
	"strings"

	egui "e1ctl/internal/gui"

	gui "github.com/go-gui-org/go-gui/gui"
)

// Advanced toggles the Advanced panel.
func Advanced(w *gui.Window) {
	a := gui.State[egui.App](w)
	a.Queue(func(*gui.Window) { a.ShowAdvanced = !a.ShowAdvanced })
}

// advancedLabelWidth keeps every value in the Advanced card at one x, so the
// rows read as a table rather than as label/value pairs drifting apart.
const advancedLabelWidth = 96

// kv is one label/value line in the Advanced card.
func kv(lang, key, value string) gui.View {
	return gui.Row(gui.ContainerCfg{
		Spacing: gui.SpacingSmall,
		Content: []gui.View{
			gui.Row(gui.ContainerCfg{
				Sizing: gui.FixedFit,
				Width:  advancedLabelWidth,
				Clip:   true,
				Content: []gui.View{
					caption(egui.T(lang, key)),
				},
			}),
			gui.Text(gui.TextCfg{Text: value, TextStyle: gui.CurrentTheme().TextStyleBody}),
		},
	})
}

// advancedView shows device details, programs, engine status and the log.
func advancedView(w *gui.Window) gui.View {
	a := gui.State[egui.App](w)
	theme := gui.CurrentTheme()

	content := []gui.View{
		gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "advanced.title"), TextStyle: theme.TextStyleTitleSmall}),
	}
	if a.Device != nil {
		content = append(content,
			kv(a.Lang, "device.serial", a.Device.SN),
			kv(a.Lang, "device.model", a.Device.Model),
			kv(a.Lang, "device.firmware", a.Device.Firmware),
			kv(a.Lang, "device.ssid", a.Device.SSID),
		)
	}
	if a.Programs != nil {
		content = append(content, kv(a.Lang, "advanced.programs", fmt.Sprintf(
			"clock=%s uploader=%s hook=%s",
			a.Programs.Clock, a.Programs.Uploader, a.Programs.Hook)))
	}
	mode := egui.T(a.Lang, "advanced.attached")
	if a.Engine != nil && a.Engine.Embedded() {
		mode = egui.T(a.Lang, "advanced.embedded")
	}
	token := a.APIToken()
	if token == "" {
		token = egui.T(a.Lang, "advanced.token.none")
	}
	content = append(content,
		kv(a.Lang, "advanced.mode", mode),
		kv(a.Lang, "advanced.api", a.APIURL()),
		kv(a.Lang, "advanced.token", token),
		gui.Button(gui.ButtonCfg{
			ID:      "open-api",
			Label:   egui.T(a.Lang, "advanced.openApi"),
			Variant: gui.ButtonGhost,
			OnClick: func(gui.EventCtx) { _ = egui.OpenPath(a.APIURL()) },
		}),
	)
	if logs := a.Logs(); len(logs) > 0 {
		content = append(content,
			gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "advanced.log"), TextStyle: theme.TextStyleTitleSmall}),
			gui.Text(gui.TextCfg{Text: strings.Join(logs, "\n"), TextStyle: theme.TextStyleCode}),
		)
	}

	card := cardCfg()
	card.Content = content
	return gui.Column(card)
}
