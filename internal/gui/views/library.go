// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	egui "e1ctl/internal/gui"

	gui "github.com/go-gui-org/go-gui/gui"
)

var filterPills = []struct {
	id    string
	label string
}{
	{"all", "全部"},
	{"copied", "已复制"},
	{"on-pen", "在笔上"},
	{"failed", "失败"},
	{"too-short", "太短"},
}

// libraryView renders the filter pills, the search box and the recording list.
func libraryView(w *gui.Window) gui.View {
	a := gui.State[egui.App](w)
	rows := egui.FilterRows(a.Entries, a.Filter, a.Query)

	pills := make([]gui.View, 0, len(filterPills))
	for _, f := range filterPills {
		f := f
		variant := gui.ButtonSecondary
		if a.Filter == f.id {
			variant = gui.ButtonPrimary
		}
		pills = append(pills, gui.Button(gui.ButtonCfg{
			ID:      "filter-" + f.id,
			Label:   f.label,
			Variant: variant,
			OnClick: func(gui.EventCtx) { a.SetFilter(f.id) },
		}))
	}

	return gui.Column(gui.ContainerCfg{Content: []gui.View{
		gui.Row(gui.ContainerCfg{Content: pills}),
		gui.Input(gui.InputCfg{
			ID:            "search",
			Placeholder:   "搜索…",
			OnTextChanged: func(s string, _ gui.EventCtx) { a.SetQuery(s) },
		}),
		gui.VirtualList(gui.VirtualListCfg{
			ID:        "library-list",
			ItemCount: len(rows),
			ItemKey:   func(i int) string { return rows[i].ID },
			ItemView:  func(i int, _ float32) gui.View { return rowView(w, rows[i]) },
		}),
	}})
}
