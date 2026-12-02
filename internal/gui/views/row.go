// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	"time"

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

// rowView renders one recording as a card: cover, title, meta, state badge and
// the row's actions.
func rowView(w *gui.Window, r egui.Row) gui.View {
	a := gui.State[egui.App](w)
	theme := gui.CurrentTheme()

	actions := []gui.View{
		gui.Button(gui.ButtonCfg{
			Label:    egui.T(a.Lang, "open"),
			Variant:  gui.ButtonGhost,
			Disabled: r.LocalPath == "",
			OnClick:  func(gui.EventCtx) { a.Open(r.ID) },
		}),
	}
	if r.LocalPath == "" {
		actions = append(actions, gui.Button(gui.ButtonCfg{
			Label:    egui.T(a.Lang, "copy"),
			Variant:  gui.ButtonGhost,
			Disabled: !a.HasPen(),
			OnClick:  func(gui.EventCtx) { a.Copy(r.ID) },
		}))
	}
	actions = append(actions, gui.Button(gui.ButtonCfg{
		Label:    egui.T(a.Lang, "reveal"),
		Variant:  gui.ButtonGhost,
		Disabled: r.LocalPath == "",
		OnClick:  func(gui.EventCtx) { a.Reveal(r.ID) },
	}))

	card := cardCfg()
	card.Content = []gui.View{
		gui.Row(gui.ContainerCfg{
			Sizing:  gui.FillFit,
			Spacing: gui.SpacingSmall,
			Content: []gui.View{
				gui.Rectangle(gui.RectangleCfg{
					ID:     "cover-" + r.ID,
					Width:  36,
					Height: 36,
					Radius: theme.RadiusSmall,
					Color:  coverColor(r.State),
					Sizing: gui.FixedFixed,
				}),
				gui.Column(gui.ContainerCfg{
					Sizing:  gui.FillFill,
					Spacing: gui.SpacingSmall,
					Clip:    true,
					Content: []gui.View{
						gui.Text(gui.TextCfg{
							Text:      r.Title,
							TextStyle: theme.TextStyleBody,
							Sizing:    gui.FillFit,
							Mode:      gui.TextModeSingleLine,
						}),
						caption(egui.MetaLine(a.Lang, r.Created, r.DurationSec)),
					},
				}),
				stateBadge(a.Lang, r.State),
				gui.Row(gui.ContainerCfg{Spacing: gui.SpacingSmall, Content: actions}),
			},
		}),
	}
	return gui.Column(card)
}
