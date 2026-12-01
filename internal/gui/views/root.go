// Package views renders the e1gui windows.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	gui "github.com/go-gui-org/go-gui/gui"
)

// Root is the main window: the hero on top, the library below.
func Root(w *gui.Window) gui.View {
	return gui.Column(gui.ContainerCfg{
		Content: []gui.View{
			heroView(w),
			gui.Text(gui.TextCfg{Text: "录音列表（即将推出）"}),
		},
	})
}
