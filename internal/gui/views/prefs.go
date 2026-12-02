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
	langs := []string{egui.T(a.Lang, "lang.zh"), egui.T(a.Lang, "lang.en")}
	themes := []string{egui.T(a.Lang, "prefs.system"), egui.T(a.Lang, "prefs.light"), egui.T(a.Lang, "prefs.dark")}
	trays := []string{egui.T(a.Lang, "prefs.off"), egui.T(a.Lang, "prefs.on")}

	w.Dialog(gui.DialogCfg{
		DialogType: gui.DialogCustom,
		Title:      egui.T(a.Lang, "prefs.title"),
		CustomView: func(w *gui.Window) gui.View {
			return gui.Column(gui.ContainerCfg{Content: []gui.View{
				gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "prefs.lang")}),
				gui.Select(gui.SelectCfg{
					ID:       "prefs-lang",
					Items:    langs,
					Selected: []string{egui.T(a.Lang, langKey(a.Lang))},
					OnSelect: func(sel []string, _ gui.EventCtx) {
						if len(sel) > 0 {
							a.SetLang(langID(sel[0], langs, a.Lang))
						}
					},
				}),
				gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "prefs.theme")}),
				gui.Select(gui.SelectCfg{
					ID:       "prefs-theme",
					Items:    themes,
					Selected: []string{egui.T(a.Lang, themeKey(a.Theme))},
					OnSelect: func(sel []string, _ gui.EventCtx) {
						if len(sel) > 0 {
							a.SetTheme(themeID(sel[0], themes, a.Theme))
						}
					},
				}),
				gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "prefs.tray")}),
				gui.Select(gui.SelectCfg{
					ID:       "prefs-tray",
					Items:    trays,
					Selected: []string{egui.T(a.Lang, trayKey(a.Tray))},
					OnSelect: func(sel []string, _ gui.EventCtx) {
						if len(sel) > 0 {
							a.SetTray(trayID(sel[0], trays, a.Tray))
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

func langKey(id string) string {
	if id == "en" {
		return "lang.en"
	}
	return "lang.zh"
}

func langID(label string, items []string, fallback string) string {
	if len(items) == 2 && label == items[1] {
		return "en"
	}
	if len(items) == 2 && label == items[0] {
		return "zh-CN"
	}
	return fallback
}

func themeKey(id string) string {
	switch id {
	case "light":
		return "prefs.light"
	case "dark":
		return "prefs.dark"
	default:
		return "prefs.system"
	}
}

func themeID(label string, items []string, fallback string) string {
	if len(items) == 3 {
		switch label {
		case items[0]:
			return "system"
		case items[1]:
			return "light"
		case items[2]:
			return "dark"
		}
	}
	return fallback
}

func trayKey(on bool) string {
	if on {
		return "prefs.on"
	}
	return "prefs.off"
}

func trayID(label string, items []string, fallback bool) bool {
	if len(items) == 2 && label == items[1] {
		return true
	}
	if len(items) == 2 && label == items[0] {
		return false
	}
	return fallback
}
