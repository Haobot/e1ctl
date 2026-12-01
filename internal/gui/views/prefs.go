// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	egui "e1ctl/internal/gui"

	gui "github.com/go-gui-org/go-gui/gui"
)

// Prefs opens the preferences dialog.
func Prefs(w *gui.Window) {
	a := gui.State[egui.App](w)
	w.Dialog(gui.DialogCfg{
		DialogType: gui.DialogCustom,
		Title:      egui.T(a.Lang, "prefs.title"),
		CustomView: func(w *gui.Window) gui.View {
			return gui.Column(gui.ContainerCfg{Content: []gui.View{
				gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "prefs.lang")}),
				gui.Select(gui.SelectCfg{
					ID:       "prefs-lang",
					Items:    []string{"zh-CN", "en"},
					Selected: []string{a.Lang},
					OnSelect: func(sel []string, _ gui.EventCtx) {
						if len(sel) > 0 {
							a.SetLang(sel[0])
						}
					},
				}),
				gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "prefs.theme")}),
				gui.Select(gui.SelectCfg{
					ID:       "prefs-theme",
					Items:    []string{"system", "light", "dark"},
					Selected: []string{a.Theme},
					OnSelect: func(sel []string, _ gui.EventCtx) {
						if len(sel) > 0 {
							a.SetTheme(sel[0])
						}
					},
				}),
				gui.Button(gui.ButtonCfg{
					ID:      "prefs-close",
					Label:   egui.T(a.Lang, "prefs.close"),
					OnClick: func(gui.EventCtx) { w.DialogDismiss() },
				}),
			}})
		},
	})
}
