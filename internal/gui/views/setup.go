// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	egui "e1ctl/internal/gui"

	gui "github.com/go-gui-org/go-gui/gui"
)

func stepTitle(lang, id, fallback string) string {
	switch id {
	case "adb":
		return egui.T(lang, "setup.adb")
	case "usb":
		return egui.T(lang, "setup.usb")
	case "pen":
		return egui.T(lang, "setup.pen")
	default:
		return fallback
	}
}

func setupBody(lang, id string) string {
	switch id {
	case "adb":
		return egui.T(lang, "setup.adb.body")
	case "usb":
		return egui.T(lang, "setup.usb.body")
	case "pen":
		return egui.T(lang, "setup.pen.body")
	default:
		return ""
	}
}

func setupHint(lang, id string) string {
	switch id {
	case "adb":
		return egui.T(lang, "setup.adb.hint")
	case "usb":
		return egui.T(lang, "setup.usb.hint")
	case "pen":
		return egui.T(lang, "setup.pen.hint")
	default:
		return ""
	}
}

// setupView is the full-window first-run prerequisite state.
func setupView(w *gui.Window) gui.View {
	a := gui.State[egui.App](w)
	var adbOK, usbOK bool
	for _, s := range a.Setup {
		switch s.ID {
		case "adb":
			adbOK = s.OK
		case "usb":
			usbOK = s.OK
		}
	}
	continuable := adbOK && usbOK

	children := []gui.View{
		gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "setup.title"), TextStyle: gui.CurrentTheme().TextStyleDisplay}),
		gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "setup.subtitle")}),
	}
	for _, s := range a.Setup {
		mark := "✗"
		if s.OK {
			mark = "✓"
		}
		children = append(children,
			gui.Text(gui.TextCfg{Text: mark + " " + stepTitle(a.Lang, s.ID, s.Title)}),
			gui.Text(gui.TextCfg{Text: setupBody(a.Lang, s.ID)}),
		)
		if h := setupHint(a.Lang, s.ID); h != "" {
			if s.ID == "adb" {
				children = append(children, gui.Button(gui.ButtonCfg{
					Label:   h,
					OnClick: func(gui.EventCtx) { _ = egui.OpenPath(h) },
				}))
			} else {
				children = append(children, gui.Text(gui.TextCfg{Text: h}))
			}
		}
	}
	children = append(children,
		gui.Button(gui.ButtonCfg{
			ID:       "detect-again",
			Label:    egui.T(a.Lang, "setup.detect"),
			Disabled: a.Detecting,
			OnClick:  func(gui.EventCtx) { a.RunDetect(w.Ctx()) },
		}),
		gui.Button(gui.ButtonCfg{
			ID:       "setup-done",
			Label:    egui.T(a.Lang, "setup.continue"),
			Disabled: !continuable || a.Detecting,
			OnClick:  func(gui.EventCtx) { a.FinishSetup() },
		}),
	)
	return gui.Column(gui.ContainerCfg{Content: children})
}
