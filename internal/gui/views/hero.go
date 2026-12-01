// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	"fmt"

	egui "e1ctl/internal/gui"

	gui "github.com/go-gui-org/go-gui/gui"
)

// heroView renders the pen status and the Sync button.
func heroView(w *gui.Window) gui.View {
	a := gui.State[egui.App](w)

	name := "搜狗E1"
	if a.Device != nil && a.Device.SN != "" {
		name = a.Device.SN
	}
	status := egui.T(a.Lang, "disconnected")
	if a.Device != nil {
		status = egui.T(a.Lang, "connected")
		if a.Device.Battery != nil {
			status = fmt.Sprintf("%s · 🔋 %d%%", egui.T(a.Lang, "connected"), *a.Device.Battery)
		}
	}
	if a.Err != "" {
		status = a.Err
	}

	lastSync := egui.T(a.Lang, "never")
	if !a.LastSync.IsZero() {
		lastSync = a.LastSync.Local().Format("2006-01-02 15:04")
	}

	pens := make([]string, 0, len(a.Pens))
	for _, p := range a.Pens {
		pens = append(pens, p.Name)
	}

	children := []gui.View{
		gui.Text(gui.TextCfg{Text: name, TextStyle: gui.CurrentTheme().TextStyleDisplay}),
		gui.Text(gui.TextCfg{Text: status}),
		gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "lastSync") + " " + lastSync}),
	}
	if a.Syncing {
		progress := egui.T(a.Lang, "syncing")
		if a.ProgressTotal > 0 {
			progress = fmt.Sprintf("%s %s · %d/%d", egui.T(a.Lang, "syncing"), a.ProgressFile, a.ProgressDone, a.ProgressTotal)
		}
		children = append(children, gui.Text(gui.TextCfg{Text: progress}))
	}
	if len(pens) > 1 {
		children = append(children, gui.Select(gui.SelectCfg{
			ID:       "pen-select",
			Label:    "录音笔",
			Items:    pens,
			Selected: []string{name},
		}))
	}
	children = append(children,
		gui.Button(gui.ButtonCfg{
			ID:       "sync-button",
			Label:    egui.T(a.Lang, "sync"),
			Disabled: a.Syncing,
			OnClick:  func(gui.EventCtx) { a.Sync(w.Ctx()) },
		}),
		gui.Button(gui.ButtonCfg{
			ID:      "prefs-button",
			Label:   "⚙",
			OnClick: func(gui.EventCtx) { Prefs(w) },
		}),
		gui.Button(gui.ButtonCfg{
			ID:      "advanced-button",
			Label:   egui.T(a.Lang, "advanced.title"),
			OnClick: func(gui.EventCtx) { Advanced(w) },
		}),
	)
	return gui.Column(gui.ContainerCfg{Content: children})
}
