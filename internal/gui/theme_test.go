// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"testing"

	gui "github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/appinfo"
)

func TestNormalizeTheme(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"", "system"}, {"bogus", "system"}, {"system", "system"},
		{"light", "light"}, {"dark", "dark"},
	} {
		if got := NormalizeTheme(c.in); got != c.want {
			t.Errorf("NormalizeTheme(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestThemeFor(t *testing.T) {
	for _, c := range []struct {
		pref       string
		systemDark bool
		want       string
	}{
		{"system", true, gui.ThemeDark.Name},
		{"system", false, gui.ThemeLight.Name},
		{"light", true, gui.ThemeLight.Name},
		{"dark", false, gui.ThemeDark.Name},
		{"bogus", false, gui.ThemeLight.Name},
	} {
		if got := ThemeFor(c.pref, c.systemDark); got.Name != c.want {
			t.Errorf("ThemeFor(%q, %v).Name = %q, want %q", c.pref, c.systemDark, got.Name, c.want)
		}
	}
}

func TestApplyThemePins(t *testing.T) {
	w := gui.NewTestWindow(t, gui.WindowCfg{AppInfo: appinfo.Info{ID: "e1gui-test"}})
	ApplyTheme(w, "light")
	if got := w.Theme().Name; got != gui.ThemeLight.Name {
		t.Errorf("after ApplyTheme(light), theme = %q", got)
	}
	ApplyTheme(w, "dark")
	if got := w.Theme().Name; got != gui.ThemeDark.Name {
		t.Errorf("after ApplyTheme(dark), theme = %q", got)
	}
}
