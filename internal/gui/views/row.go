// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	egui "e1ctl/internal/gui"

	gui "github.com/go-gui-org/go-gui/gui"
)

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

	return gui.Column(gui.ContainerCfg{Content: []gui.View{
		gui.Text(gui.TextCfg{Text: r.Title}),
		gui.Text(gui.TextCfg{Text: r.Meta + " · " + stateLabel(a.Lang, r.State)}),
		gui.Row(gui.ContainerCfg{Content: actions}),
	}})
}
