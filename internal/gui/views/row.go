// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	egui "e1ctl/internal/gui"

	gui "github.com/go-gui-org/go-gui/gui"
)

func stateLabel(state string) string {
	switch state {
	case "copied":
		return "已复制"
	case "failed":
		return "失败"
	case "on-pen":
		return "在笔上"
	case "too-short":
		return "太短"
	case "recording":
		return "录音中"
	default:
		return state
	}
}

// rowView renders one recording row.
func rowView(w *gui.Window, r egui.Row) gui.View {
	a := gui.State[egui.App](w)
	actions := []gui.View{
		gui.Button(gui.ButtonCfg{Label: "打开", OnClick: func(gui.EventCtx) { a.Open(r.ID) }}),
	}
	if r.LocalPath == "" {
		actions = append(actions, gui.Button(gui.ButtonCfg{Label: "复制", OnClick: func(gui.EventCtx) { a.Copy(r.ID) }}))
	}
	actions = append(actions, gui.Button(gui.ButtonCfg{Label: "显示", OnClick: func(gui.EventCtx) { a.Reveal(r.ID) }}))

	return gui.Column(gui.ContainerCfg{Content: []gui.View{
		gui.Text(gui.TextCfg{Text: r.Title}),
		gui.Text(gui.TextCfg{Text: r.Meta + " · " + stateLabel(r.State)}),
		gui.Row(gui.ContainerCfg{Content: actions}),
	}})
}
