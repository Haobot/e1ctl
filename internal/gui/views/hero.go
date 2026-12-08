// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	"fmt"
	"strings"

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

// heroView renders the pen status as a card: the pen, its state and one clear
// primary action, with the secondary actions beside it.
func heroView(w *gui.Window) gui.View {
	a := gui.State[egui.App](w)
	theme := gui.CurrentTheme()

	name := egui.T(a.Lang, "device.fallback")
	if a.Device != nil && a.Device.SN != "" {
		name = a.Device.SN
	}

	statusLabel := egui.T(a.Lang, "disconnected")
	statusVariant := gui.BadgeDefault
	if a.Device != nil {
		statusLabel = egui.T(a.Lang, "connected")
		statusVariant = gui.BadgeSuccess
	}
	if a.Err != "" {
		statusLabel = a.Err
		statusVariant = gui.BadgeError
	}

	lastSync := egui.T(a.Lang, "never")
	if !a.LastSync.IsZero() {
		lastSync = a.LastSync.Local().Format("2006-01-02 15:04")
	}

	meta := make([]string, 0, 3)
	if a.Device != nil {
		meta = append(meta, storageLabel(a.Lang, a.Device.FreeBytes), clockLabel(a.Lang, a.Device.Clock))
	} else if len(a.Pens) == 0 {
		meta = append(meta, egui.T(a.Lang, "noPen"))
	}
	meta = append(meta, egui.T(a.Lang, "lastSync")+" "+lastSync)

	var nameView gui.View
	if len(a.Pens) > 1 {
		sel := a.Selected
		nameView = gui.Select(gui.SelectCfg{
			ID:       "pen-select",
			Label:    egui.T(a.Lang, "pen"),
			Items:    penNames(a.Pens),
			Selected: []string{sel},
			OnSelect: func(s []string, _ gui.EventCtx) {
				if len(s) > 0 {
					a.SetSelected(s[0])
				}
			},
		})
	} else {
		nameView = gui.Text(gui.TextCfg{Text: name, TextStyle: theme.TextStyleTitle})
	}

	badges := []gui.View{
		gui.Badge(gui.BadgeCfg{Label: statusLabel, Variant: statusVariant}),
	}
	if a.Device != nil && a.Device.Battery != nil {
		label := fmt.Sprintf("🔋 %d%%", *a.Device.Battery)
		if a.Device.Charging {
			label += " ⚡"
		}
		badges = append(badges, gui.Badge(gui.BadgeCfg{Label: label}))
	}
	if rec := a.RecorderLabel(); rec != "" {
		badges = append(badges, gui.Badge(gui.BadgeCfg{Label: "🎙 " + rec, Variant: gui.BadgeWarning}))
	}

	mainContent := []gui.View{
		gui.Row(gui.ContainerCfg{Content: append([]gui.View{nameView}, badges...)}),
		caption(strings.Join(meta, " · ")),
	}
	if a.Syncing {
		percent := float32(0)
		if a.ProgressTotal > 0 {
			percent = float32(a.ProgressDone) / float32(a.ProgressTotal)
		}
		mainContent = append(mainContent,
			gui.ProgressBar(gui.ProgressBarCfg{ID: "sync-progress", Percent: percent, TextShow: true, Sizing: gui.FillFixed}),
			caption(egui.T(a.Lang, "syncing")),
		)
	}
	main := gui.Column(gui.ContainerCfg{
		Sizing:  gui.FillFill,
		Spacing: gui.SpacingSmall,
		Content: mainContent,
	})

	actions := gui.Column(gui.ContainerCfg{
		Sizing:  gui.FitFit,
		Spacing: gui.SpacingSmall,
		Content: []gui.View{
			gui.Button(gui.ButtonCfg{
				ID:       "sync-button",
				Label:    egui.T(a.Lang, "sync"),
				Variant:  gui.ButtonPrimary,
				Disabled: a.Syncing || !a.HasPen(),
				OnClick:  func(gui.EventCtx) { a.Sync(w.Ctx()) },
			}),
			gui.Row(gui.ContainerCfg{
				Spacing: gui.SpacingSmall,
				Content: []gui.View{
					gui.Button(gui.ButtonCfg{
						ID:      "advanced-button",
						Label:   egui.T(a.Lang, "advanced.title"),
						Variant: gui.ButtonGhost,
						OnClick: func(gui.EventCtx) { Advanced(w) },
					}),
					gui.Button(gui.ButtonCfg{
						ID:      "prefs-button",
						Label:   "⚙",
						Variant: gui.ButtonGhost,
						OnClick: func(gui.EventCtx) { Prefs(w) },
					}),
				},
			}),
		},
	})

	card := cardCfg()
	card.Content = []gui.View{
		gui.Row(gui.ContainerCfg{
			Sizing:  gui.FillFit,
			Spacing: gui.SpacingMedium,
			Content: []gui.View{main, actions},
		}),
	}
	return gui.Column(card)
}

func penNames(pens []pendisco.Pen) []string {
	out := make([]string, 0, len(pens))
	for _, p := range pens {
		out = append(out, p.Name)
	}
	return out
}
