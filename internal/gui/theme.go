// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"runtime"

	gui "github.com/go-gui-org/go-gui/gui"
)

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

// uiFontFamily names the face the UI reads. The app is Chinese-first, so the
// family is a Simplified Chinese face rather than a Latin one: it carries both
// scripts, and naming the SC face keeps Han-unified ideographs in Chinese
// shapes. The CJK fallback tier otherwise leads with the first CJK face the
// text stack discovers — here the calligraphic AR PL KaitiM/SungtiL fonts —
// which is neither a modern UI face nor the Simplified Chinese variant.
//
// Each platform names its modern UI face. A system without that face falls
// back to its default sans-serif, so an unusual install degrades rather than
// rendering tofu.
func uiFontFamily() string {
	switch runtime.GOOS {
	case "windows":
		return "Microsoft YaHei"
	case "darwin":
		return "PingFang SC"
	default:
		return "Noto Sans CJK SC"
	}
}

// withUIFont rebuilds a preset theme with the UI font family. The preset's Cfg
// is the full token set, so ThemeMaker reproduces every role and only the face
// changes.
func withUIFont(base gui.Theme) gui.Theme {
	cfg := base.Cfg
	cfg.TextStyleDef.Family = uiFontFamily()
	return gui.ThemeMaker(cfg)
}

// ApplyTheme installs the preference on a window: "system" follows the OS
// appearance and re-pins on every change, "light" and "dark" pin a theme and
// stop following. Call it on the UI goroutine.
func ApplyTheme(w *gui.Window, pref string) {
	switch NormalizeTheme(pref) {
	case "light":
		w.SetTheme(withUIFont(gui.ThemeLight))
	case "dark":
		w.SetTheme(withUIFont(gui.ThemeDark))
	default:
		w.FollowSystemAppearance(withUIFont(gui.ThemeLight), withUIFont(gui.ThemeDark))
	}
}
