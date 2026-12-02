// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	egui "e1ctl/internal/gui"

	gui "github.com/go-gui-org/go-gui/gui"
)

var filterPills = []struct {
	id  string
	key string
}{
	{"all", "filters.all"},
	{"copied", "filters.copied"},
	{"on-pen", "filters.onpen"},
	{"failed", "filters.failed"},
	{"too-short", "filters.tooshort"},
}

type libraryItem struct {
	header string
	row    *egui.Row
}

// libraryView renders the filter pills, the search box and the day-grouped,
// virtualised recording list.
func libraryView(w *gui.Window) gui.View {
	a := gui.State[egui.App](w)
	rows := egui.FilterRows(a.Entries, a.Filter, a.Query)

	items := make([]libraryItem, 0, len(rows))
	lastDay := ""
	for i := range rows {
		day := ""
		if !rows[i].Created.IsZero() {
			day = rows[i].Created.Local().Format("2006-01-02")
		}
		if day != lastDay {
			items = append(items, libraryItem{header: dayHeader(a.Lang, day)})
			lastDay = day
		}
		r := rows[i]
		items = append(items, libraryItem{row: &r})
	}

	pills := make([]gui.View, 0, len(filterPills))
	for _, f := range filterPills {
		f := f
		variant := gui.ButtonSecondary
		if a.Filter == f.id {
			variant = gui.ButtonPrimary
		}
		pills = append(pills, gui.Button(gui.ButtonCfg{
			ID:      "filter-" + f.id,
			Label:   egui.T(a.Lang, f.key),
			Variant: variant,
			OnClick: func(gui.EventCtx) { a.SetFilter(f.id) },
		}))
	}

	return gui.Column(gui.ContainerCfg{Content: []gui.View{
		gui.Row(gui.ContainerCfg{Content: pills}),
		gui.Input(gui.InputCfg{
			ID:            "search",
			Placeholder:   egui.T(a.Lang, "search"),
			OnTextChanged: func(s string, _ gui.EventCtx) { a.SetQuery(s) },
		}),
		gui.VirtualList(gui.VirtualListCfg{
			ID:        "library-list",
			ItemCount: len(items),
			ItemKey: func(i int) string {
				if items[i].row != nil {
					return "r:" + items[i].row.ID
				}
				return "h:" + items[i].header
			},
			ItemView: func(i int, _ float32) gui.View {
				if items[i].row != nil {
					return rowView(w, *items[i].row)
				}
				return gui.Text(gui.TextCfg{Text: items[i].header})
			},
		}),
	}})
}
