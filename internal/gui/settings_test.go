// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"testing"

	gui "github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/appinfo"
)

func testAppInfo() appinfo.Info { return appinfo.Info{ID: "e1gui-test"} }

func TestSettingsDefaults(t *testing.T) {
	w := gui.NewTestWindow(t, gui.WindowCfg{AppInfo: testAppInfo()})
	s, err := LoadSettings(w)
	if err != nil {
		t.Fatal(err)
	}
	if s.Lang != "zh-CN" || s.Theme != "system" || !s.Tray || s.Filter != "all" {
		t.Errorf("defaults = %+v", s)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	w := gui.NewTestWindow(t, gui.WindowCfg{AppInfo: testAppInfo()})
	if err := SaveSettings(w, Settings{Lang: "en", Theme: "dark", Tray: false, Filter: "copied"}); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSettings(w)
	if err != nil {
		t.Fatal(err)
	}
	if s.Lang != "en" || s.Theme != "dark" || s.Tray || s.Filter != "copied" {
		t.Errorf("round trip = %+v", s)
	}
}
