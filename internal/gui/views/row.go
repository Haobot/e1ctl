// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	"time"

	egui "e1ctl/internal/gui"

	gui "github.com/go-gui-org/go-gui/gui"
)

func stateColor(state string) gui.Color {
	switch state {
	case "copied":
		return gui.Color{R: 20, G: 163, B: 74, A: 255}
	case "failed":
		return gui.Color{R: 220, G: 38, B: 38, A: 255}
	case "on-pen":
		return gui.Color{R: 37, G: 99, B: 235, A: 255}
	default:
		return gui.Color{R: 150, G: 150, B: 150, A: 255}
	}
}

func stateLabel(lang, state string) string {
	switch state {
	case "copied":
		return egui.T(lang, "filters.copied")
	case "failed":
		return egui.T(lang, "filters.failed")
	case "on-pen":
		return egui.T(lang, "filters.onpen")
	case "too-short":
		return egui.T(lang, "filters.tooshort")
	case "recording":
		return egui.T(lang, "recording")
	default:
		return state
	}
}

func dayHeader(lang, day string) string {
	if day == "" {
		return egui.T(lang, "unknownTime")
	}
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return day
	}
	if lang == "en" {
		return t.Format("Monday, January 2, 2006")
	}
	return t.Format("2006年1月2日")
}

// rowView renders one recording row.
func rowView(w *gui.Window, r egui.Row) gui.View {
	a := gui.State[egui.App](w)
	actions := []gui.View{
		gui.Button(gui.ButtonCfg{
			Label:    egui.T(a.Lang, "open"),
			Disabled: r.LocalPath == "",
			OnClick:  func(gui.EventCtx) { a.Open(r.ID) },
		}),
	}
	if r.LocalPath == "" {
		actions = append(actions, gui.Button(gui.ButtonCfg{
			Label:    egui.T(a.Lang, "copy"),
			Disabled: !a.HasPen(),
			OnClick:  func(gui.EventCtx) { a.Copy(r.ID) },
		}))
	}
	actions = append(actions, gui.Button(gui.ButtonCfg{
		Label:    egui.T(a.Lang, "reveal"),
		Disabled: r.LocalPath == "",
		OnClick:  func(gui.EventCtx) { a.Reveal(r.ID) },
	}))

	return gui.Row(gui.ContainerCfg{Content: []gui.View{
		gui.Rectangle(gui.RectangleCfg{
			ID: "cover-" + r.ID, Width: 36, Height: 36, Radius: 5,
			Color: gui.Color{R: 96, G: 165, B: 250, A: 255}, Sizing: gui.FixedFixed,
		}),
		gui.Column(gui.ContainerCfg{Content: []gui.View{
			gui.Text(gui.TextCfg{Text: r.Title}),
			gui.Text(gui.TextCfg{Text: egui.MetaLine(a.Lang, r.Created, r.DurationSec) + " · " + stateLabel(a.Lang, r.State)}),
			gui.Row(gui.ContainerCfg{Content: actions}),
		}}),
		gui.Rectangle(gui.RectangleCfg{
			ID: "state-" + r.ID, Width: 8, Height: 8,
			Color: stateColor(r.State), Sizing: gui.FixedFixed,
		}),
	}})
}
