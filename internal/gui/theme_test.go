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

func TestApplyThemeUsesUIFont(t *testing.T) {
	w := gui.NewTestWindow(t, gui.WindowCfg{AppInfo: appinfo.Info{ID: "e1gui-test"}})
	ApplyTheme(w, "light")
	th := w.Theme()
	if got := th.TextStyleBody.Family; got != uiFontFamily() {
		t.Errorf("body family = %q, want %q", got, uiFontFamily())
	}
	if got := th.TextStyleDisplay.Family; got != uiFontFamily() {
		t.Errorf("display family = %q, want %q", got, uiFontFamily())
	}
	// The icon roles must stay on the bundled icon font, not the UI face.
	if got := th.TextStyleIconMedium.Family; got != gui.IconFontName {
		t.Errorf("icon family = %q, want %q", got, gui.IconFontName)
	}
}
