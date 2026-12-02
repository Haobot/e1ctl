// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	"fmt"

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

// setupStepContent is one step's title, body and hint.
func setupStepContent(lang string, s egui.SetupStep) []gui.View {
	theme := gui.CurrentTheme()
	content := []gui.View{
		gui.Text(gui.TextCfg{Text: stepTitle(lang, s.ID, s.Title), TextStyle: theme.TextStyleBody}),
		caption(setupBody(lang, s.ID)),
	}
	if h := setupHint(lang, s.ID); h != "" {
		if s.ID == "adb" {
			content = append(content, gui.Button(gui.ButtonCfg{
				Label:   h,
				Variant: gui.ButtonGhost,
				OnClick: func(gui.EventCtx) { _ = egui.OpenPath(h) },
			}))
		} else {
			content = append(content, caption(h))
		}
	}
	return content
}

// setupView is the full-window first-run prerequisite state: one card per
// step, each with a live status badge.
func setupView(w *gui.Window) gui.View {
	a := gui.State[egui.App](w)
	theme := gui.CurrentTheme()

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
		gui.Text(gui.TextCfg{Text: egui.T(a.Lang, "setup.title"), TextStyle: theme.TextStyleDisplay}),
		caption(egui.T(a.Lang, "setup.subtitle")),
	}
	for i, s := range a.Setup {
		label := egui.T(a.Lang, "setup.ok")
		variant := gui.BadgeSuccess
		if !s.OK {
			label = egui.T(a.Lang, "setup.missing")
			variant = gui.BadgeWarning
		}
		card := cardCfg()
		card.Content = []gui.View{
			gui.Row(gui.ContainerCfg{
				Sizing:  gui.FillFit,
				Spacing: gui.SpacingSmall,
				Content: []gui.View{
					gui.Text(gui.TextCfg{Text: fmt.Sprintf("%d", i+1), TextStyle: theme.TextStyleTitleSmall}),
					gui.Column(gui.ContainerCfg{
						Sizing:  gui.FillFill,
						Spacing: gui.SpacingSmall,
						Content: setupStepContent(a.Lang, s),
					}),
					gui.Badge(gui.BadgeCfg{Label: label, Variant: variant}),
				},
			}),
		}
		children = append(children, gui.Column(card))
	}
	children = append(children,
		gui.Row(gui.ContainerCfg{
			Spacing: gui.SpacingSmall,
			Content: []gui.View{
				gui.Button(gui.ButtonCfg{
					ID:       "detect-again",
					Label:    egui.T(a.Lang, "setup.detect"),
					Variant:  gui.ButtonGhost,
					Disabled: a.Detecting,
					OnClick:  func(gui.EventCtx) { a.RunDetect(w.Ctx()) },
				}),
				gui.Button(gui.ButtonCfg{
					ID:       "setup-done",
					Label:    egui.T(a.Lang, "setup.continue"),
					Variant:  gui.ButtonPrimary,
					Disabled: !continuable || a.Detecting,
					OnClick:  func(gui.EventCtx) { a.FinishSetup() },
				}),
			},
		}),
	)
	return gui.Column(gui.ContainerCfg{Sizing: gui.FillFill, Spacing: gui.SpacingMedium, Content: children})
}
