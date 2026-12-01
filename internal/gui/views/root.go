// Package views renders the e1gui windows.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	egui "e1ctl/internal/gui"

	gui "github.com/go-gui-org/go-gui/gui"
)

// Root is the main window: the setup state when a prerequisite is missing,
// otherwise the hero, the library and (optionally) Advanced.
func Root(w *gui.Window) gui.View {
	a := gui.State[egui.App](w)
	if a != nil && a.ShowSetup {
		return setupView(w)
	}
	content := []gui.View{heroView(w), libraryView(w)}
	if a != nil && a.ShowAdvanced {
		content = append(content, advancedView(w))
	}
	return gui.Column(gui.ContainerCfg{Content: content})
}
