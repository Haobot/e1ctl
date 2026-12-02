// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	"testing"

	gui "github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/appinfo"
)

// TestThemeSwitchRerenders pins the runtime path: the preference dialog calls
// App.SetTheme, which must install the theme and leave the view rendering.
func TestThemeSwitchRerenders(t *testing.T) {
	a := newTestApp()
	w := gui.NewTestWindow(t, gui.WindowCfg{State: a, AppInfo: appinfo.Info{ID: "e1gui-test"}})
	a.Window = w

	w.TestRender(Root)

	a.SetTheme("light")
	w.TestStep(0)
	if got := w.Theme().Name; got != gui.ThemeLight.Name {
		t.Errorf("theme after SetTheme(light) = %q, want %q", got, gui.ThemeLight.Name)
	}

	a.SetTheme("dark")
	w.TestStep(0)
	if got := w.Theme().Name; got != gui.ThemeDark.Name {
		t.Errorf("theme after SetTheme(dark) = %q, want %q", got, gui.ThemeDark.Name)
	}
	if !hasText(w.TestRender(nil), "同步") {
		t.Error("the hero stopped rendering after the theme switch")
	}
}
