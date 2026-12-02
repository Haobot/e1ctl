// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	gui "github.com/go-gui-org/go-gui/gui"
)

// cardCfg is the surface every panel and row is built on: the theme's panel
// color, corner radius, inset and border, so a card looks the same on every
// screen and in both themes.
func cardCfg() gui.ContainerCfg {
	t := gui.CurrentTheme()
	return gui.ContainerCfg{
		Color:      t.ColorPanel,
		Radius:     gui.RadiusMedium,
		Padding:    t.PaddingMedium,
		SizeBorder: gui.BorderPx(t.SizeBorder),
		Sizing:     gui.FillFill,
	}
}

// badgeVariant maps a recording or setup state onto the theme's badge
// presets. An unknown state is neutral, never a false success or error.
func badgeVariant(state string) gui.BadgeVariant {
	switch state {
	case "copied":
		return gui.BadgeSuccess
	case "failed":
		return gui.BadgeError
	case "on-pen":
		return gui.BadgeInfo
	case "too-short":
		return gui.BadgeWarning
	default:
		return gui.BadgeDefault
	}
}

// coverColor is the recording row's cover swatch. It is intentionally
// theme-independent — a hue is a fact about the recording, not about the
// theme — and always opaque so a row never renders as a hole.
func coverColor(state string) gui.Color {
	switch state {
	case "copied":
		return gui.Color{R: 22, G: 163, B: 74, A: 255}
	case "failed":
		return gui.Color{R: 220, G: 38, B: 38, A: 255}
	case "on-pen":
		return gui.Color{R: 37, G: 99, B: 235, A: 255}
	case "too-short":
		return gui.Color{R: 217, G: 119, B: 6, A: 255}
	default:
		return gui.Color{R: 100, G: 116, B: 139, A: 255}
	}
}

// stateBadge renders a recording state as a badge.
func stateBadge(lang, state string) gui.View {
	return gui.Badge(gui.BadgeCfg{
		Label:   stateLabel(lang, state),
		Variant: badgeVariant(state),
	})
}

// caption renders a de-emphasized line in the theme's caption role.
func caption(text string) gui.View {
	return gui.Text(gui.TextCfg{Text: text, TextStyle: gui.CurrentTheme().TextStyleCaption})
}
