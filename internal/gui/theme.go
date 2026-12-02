// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import gui "github.com/go-gui-org/go-gui/gui"

// NormalizeTheme validates a stored theme preference, falling back to the
// system setting for anything unrecognised.
func NormalizeTheme(pref string) string {
	switch pref {
	case "light", "dark":
		return pref
	default:
		return "system"
	}
}

// ThemeFor returns the concrete theme a preference resolves to, given the
// system appearance. "system" follows the OS; the other two pin a theme.
func ThemeFor(pref string, systemDark bool) gui.Theme {
	switch NormalizeTheme(pref) {
	case "light":
		return gui.ThemeLight
	case "dark":
		return gui.ThemeDark
	default:
		if systemDark {
			return gui.ThemeDark
		}
		return gui.ThemeLight
	}
}

// ApplyTheme installs the preference on a window: "system" follows the OS
// appearance and re-pins on every change, "light" and "dark" pin a theme and
// stop following. Call it on the UI goroutine.
func ApplyTheme(w *gui.Window, pref string) {
	switch NormalizeTheme(pref) {
	case "light":
		w.SetTheme(gui.ThemeLight)
	case "dark":
		w.SetTheme(gui.ThemeDark)
	default:
		w.FollowSystemAppearance(gui.ThemeLight, gui.ThemeDark)
	}
}
