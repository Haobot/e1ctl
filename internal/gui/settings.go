// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"time"

	gui "github.com/go-gui-org/go-gui/gui"
)

// Settings is the persisted UI preferences.
type Settings struct {
	Lang   string `json:"lang"`
	Theme  string `json:"theme"`
	Tray   bool   `json:"tray"`
	Filter string `json:"filter"`
}

func defaultSettings() Settings {
	return Settings{Lang: "zh-CN", Theme: "system", Tray: true, Filter: "all"}
}

// LoadSettings reads the UI preferences, applying defaults for missing keys.
func LoadSettings(w *gui.Window) (Settings, error) {
	s := defaultSettings()
	if err := gui.LoadSettings(w, &s); err != nil {
		return s, err
	}
	return s, nil
}

// SaveSettings writes the UI preferences.
func SaveSettings(w *gui.Window, s Settings) error {
	return gui.SaveSettings(w, s)
}

// MetaLine formats a recording's date and duration for the row view.
func MetaLine(lang string, created time.Time, dur int) string {
	when := T(lang, "unknownTime")
	if !created.IsZero() {
		when = created.Local().Format("2006-01-02 15:04")
	}
	return when + " · " + DurationLine(lang, dur)
}
