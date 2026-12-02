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
		Sizing:     gui.FillFit,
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

// coverColor is the recording row's cover swatch, taken from the theme: the
// semantic hue for a known state, the theme's interior surface for an
// unknown one. The subtle fills are translucent by design, so they are made
// opaque — a swatch is a solid block, not a wash.
func coverColor(state string) gui.Color {
	theme := gui.CurrentTheme()
	switch state {
	case "copied":
		return opaque(theme.ColorSuccessSubtle)
	case "failed":
		return opaque(theme.ColorErrorSubtle)
	case "on-pen":
		return theme.ColorSelect
	case "too-short":
		return opaque(theme.ColorWarningSubtle)
	default:
		return theme.ColorInterior
	}
}

func opaque(c gui.Color) gui.Color {
	c.A = 255
	return c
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
