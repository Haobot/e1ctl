// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	"fmt"

	egui "e1ctl/internal/gui"
	"e1ctl/internal/pendisco"

	gui "github.com/go-gui-org/go-gui/gui"
)

func clockLabel(lang, clock string) string {
	switch clock {
	case "synced":
		return egui.T(lang, "clock.synced")
	case "rtc_ok":
		return egui.T(lang, "clock.rtc_ok")
	case "estimated":
		return egui.T(lang, "clock.estimated")
	default:
		return egui.T(lang, "clock.unknown")
	}
}

func storageLabel(lang string, free *int64) string {
	if free == nil {
		return fmt.Sprintf(egui.T(lang, "storage"), "?")
	}
	return fmt.Sprintf(egui.T(lang, "storage"), fmt.Sprintf("%.1f GB", float64(*free)/1e9))
}

// heroView renders the pen status and the Sync button.
func heroView(w *gui.Window) gui.View {
	a := gui.State[egui.App](w)

	name := egui.T(a.Lang, "device.fallback")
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

	children := []gui.View{
		gui.Text(gui.TextCfg{Text: name, TextStyle: gui.CurrentTheme().TextStyleDisplay}),
		gui.Text(gui.TextCfg{Text: status}),
		gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "lastSync") + " " + lastSync}),
	}
	if a.Device != nil {
		children = append(children, gui.Text(gui.TextCfg{Text: clockLabel(a.Lang, a.Device.Clock) + " · " + storageLabel(a.Lang, a.Device.FreeBytes)}))
	} else if len(a.Pens) == 0 {
		children = append(children, gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "noPen")}))
	}
	if a.Syncing {
		percent := float32(0)
		if a.ProgressTotal > 0 {
			percent = float32(a.ProgressDone) / float32(a.ProgressTotal)
		}
		children = append(children,
			gui.ProgressBar(gui.ProgressBarCfg{ID: "sync-progress", Percent: percent, TextShow: true, Sizing: gui.FillFixed}),
			gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "syncing")}),
		)
	}
	if len(a.Pens) > 1 {
		sel := a.Selected
		children = append(children, gui.Select(gui.SelectCfg{
			ID:       "pen-select",
			Label:    egui.T(a.Lang, "pen"),
			Items:    penNames(a.Pens),
			Selected: []string{sel},
			OnSelect: func(s []string, _ gui.EventCtx) {
				if len(s) > 0 {
					a.SetSelected(s[0])
				}
			},
		}))
	}
	children = append(children,
		gui.Button(gui.ButtonCfg{
			ID:       "sync-button",
			Label:    egui.T(a.Lang, "sync"),
			Disabled: a.Syncing || !a.HasPen(),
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

func penNames(pens []pendisco.Pen) []string {
	out := make([]string, 0, len(pens))
	for _, p := range pens {
		out = append(out, p.Name)
	}
	return out
}
