// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	"fmt"

	egui "e1ctl/internal/gui"

	gui "github.com/go-gui-org/go-gui/gui"
)

// heroView renders the pen status and the Sync button.
func heroView(w *gui.Window) gui.View {
	a := gui.State[egui.App](w)

	name := "搜狗E1"
	status := "未连接"
	if a.Device != nil {
		if a.Device.SN != "" {
			name = a.Device.SN
		}
		status = "已连接"
		if a.Device.Battery != nil {
			status = fmt.Sprintf("已连接 · 🔋 %d%%", *a.Device.Battery)
		}
	}
	if a.Err != "" {
		status = a.Err
	}

	lastSync := "从未同步"
	if !a.LastSync.IsZero() {
		lastSync = a.LastSync.Local().Format("2006-01-02 15:04")
	}

	pens := make([]string, 0, len(a.Pens))
	for _, p := range a.Pens {
		pens = append(pens, p.Name)
	}

	children := []gui.View{
		gui.Text(gui.TextCfg{Text: name, TextStyle: gui.CurrentTheme().TextStyleDisplay}),
		gui.Text(gui.TextCfg{Text: status}),
		gui.Text(gui.TextCfg{Text: "上次同步 " + lastSync}),
	}
	if a.Syncing {
		progress := "同步中…"
		if a.ProgressTotal > 0 {
			progress = fmt.Sprintf("同步中 %s · %d/%d", a.ProgressFile, a.ProgressDone, a.ProgressTotal)
		}
		children = append(children, gui.Text(gui.TextCfg{Text: progress}))
	}
	if len(pens) > 1 {
		children = append(children, gui.Select(gui.SelectCfg{
			ID:       "pen-select",
			Label:    "录音笔",
			Items:    pens,
			Selected: []string{name},
		}))
	}
	children = append(children, gui.Button(gui.ButtonCfg{
		ID:       "sync-button",
		Label:    "同步",
		Disabled: a.Syncing,
		OnClick:  func(gui.EventCtx) { a.Sync(w.Ctx()) },
	}))
	return gui.Column(gui.ContainerCfg{Content: children})
}
