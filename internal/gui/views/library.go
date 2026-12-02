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

// libraryView renders the filter segments, the search box and the day-grouped,
// virtualised recording list, with a reading state and an empty state.
func libraryView(w *gui.Window) gui.View {
	a := gui.State[egui.App](w)
	rows := egui.FilterRows(a.Entries, a.Filter, a.Query)

	options := make([]gui.SegmentOption, 0, len(filterPills))
	for _, f := range filterPills {
		options = append(options, gui.NewSegmentOption(egui.T(a.Lang, f.key), f.id))
	}

	content := []gui.View{
		gui.Row(gui.ContainerCfg{
			Sizing:  gui.FillFit,
			Spacing: gui.SpacingSmall,
			Content: []gui.View{
				gui.SegmentedControl(gui.SegmentedControlCfg{
					ID:       "filter",
					Options:  options,
					Value:    a.Filter,
					OnSelect: func(v string, _ gui.EventCtx) { a.SetFilter(v) },
				}),
				gui.Column(gui.ContainerCfg{Sizing: gui.FillFill}),
				gui.Input(gui.InputCfg{
					ID:            "search",
					Text:          a.Query,
					Placeholder:   egui.T(a.Lang, "search"),
					MinWidth:      160,
					OnTextChanged: func(s string, _ gui.EventCtx) { a.SetQuery(s) },
				}),
			},
		}),
	}

	switch {
	case !a.Loaded:
		content = append(content, caption(egui.T(a.Lang, "loading")))
	case len(a.Entries) == 0:
		content = append(content, emptyView(a.Lang))
	case len(rows) == 0:
		content = append(content, noMatchView(a.Lang))
	default:
		content = append(content, listView(w, a.Lang, rows))
	}

	return gui.Column(gui.ContainerCfg{
		Sizing:  gui.FillFill,
		Spacing: gui.SpacingSmall,
		Content: content,
	})
}

// emptyView is the library's no-recordings state.
func emptyView(lang string) gui.View {
	return gui.Column(gui.ContainerCfg{
		Sizing:  gui.FillFill,
		Spacing: gui.SpacingSmall,
		HAlign:  gui.HAlignCenter,
		VAlign:  gui.VAlignMiddle,
		Content: []gui.View{
			gui.Text(gui.TextCfg{Text: egui.T(lang, "empty.title"), TextStyle: gui.CurrentTheme().TextStyleTitleSmall}),
			caption(egui.T(lang, "empty.body")),
		},
	})
}

// noMatchView is the library's no-results state: the library has recordings,
// but the current filter or search matches none of them.
func noMatchView(lang string) gui.View {
	return gui.Column(gui.ContainerCfg{
		Sizing:  gui.FillFill,
		Spacing: gui.SpacingSmall,
		HAlign:  gui.HAlignCenter,
		VAlign:  gui.VAlignMiddle,
		Content: []gui.View{
			gui.Text(gui.TextCfg{Text: egui.T(lang, "empty.noMatch"), TextStyle: gui.CurrentTheme().TextStyleTitleSmall}),
			caption(egui.T(lang, "empty.noMatch.body")),
		},
	})
}

// listView renders the day-grouped, virtualised recording list.
func listView(w *gui.Window, lang string, rows []egui.Row) gui.View {
	items := make([]libraryItem, 0, len(rows))
	lastDay := ""
	for i := range rows {
		day := ""
		if !rows[i].Created.IsZero() {
			day = rows[i].Created.Local().Format("2006-01-02")
		}
		if day != lastDay {
			items = append(items, libraryItem{header: dayHeader(lang, day)})
			lastDay = day
		}
		r := rows[i]
		items = append(items, libraryItem{row: &r})
	}

	return gui.VirtualList(gui.VirtualListCfg{
		ID:        "library-list",
		Sizing:    gui.FillFill,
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
			return caption(items[i].header)
		},
	})
}
