// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"encoding/json"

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

// mergeSettings decodes data over dst; missing keys keep their defaults.
func mergeSettings(dst Settings, data []byte) Settings {
	tmp := dst
	if err := json.Unmarshal(data, &tmp); err != nil {
		return dst
	}
	return tmp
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
