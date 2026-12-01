// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	egui "e1ctl/internal/gui"

	gui "github.com/go-gui-org/go-gui/gui"
)

// setupView is the full-window first-run prerequisite state.
func setupView(w *gui.Window) gui.View {
	a := gui.State[egui.App](w)
	allOK := len(a.Setup) > 0
	for _, s := range a.Setup {
		if !s.OK {
			allOK = false
		}
	}

	children := []gui.View{
		gui.Text(gui.TextCfg{Text: "使用前准备", TextStyle: gui.CurrentTheme().TextStyleDisplay}),
		gui.Text(gui.TextCfg{Text: "三步，约 2 分钟。完成后就能同步录音笔。"}),
	}
	for _, s := range a.Setup {
		mark := "✗"
		if s.OK {
			mark = "✓"
		}
		children = append(children,
			gui.Text(gui.TextCfg{Text: mark + " " + s.Title}),
			gui.Text(gui.TextCfg{Text: s.Body}),
		)
		if s.Hint != "" {
			children = append(children, gui.Text(gui.TextCfg{Text: s.Hint}))
		}
	}
	children = append(children,
		gui.Button(gui.ButtonCfg{
			ID:       "detect-again",
			Label:    "重新检测",
			Disabled: a.Detecting,
			OnClick:  func(gui.EventCtx) { a.RunDetect(w.Ctx()) },
		}),
		gui.Button(gui.ButtonCfg{
			ID:       "setup-done",
			Label:    "检测并继续",
			Disabled: !allOK || a.Detecting,
			OnClick:  func(gui.EventCtx) { a.FinishSetup() },
		}),
	)
	return gui.Column(gui.ContainerCfg{Content: children})
}
