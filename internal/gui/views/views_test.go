// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	"strings"
	"testing"

	"e1ctl/internal/config"
	egui "e1ctl/internal/gui"

	gui "github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/appinfo"
)

// newTestApp builds the minimum window state the views read.
func newTestApp() *egui.App { return egui.NewApp(nil, nil, config.Config{}) }

// renderRoot renders the real root view into a headless window and returns
// the composed layout tree.
func renderRoot(t *testing.T, a *egui.App) *gui.Layout {
	t.Helper()
	w := gui.NewTestWindow(t, gui.WindowCfg{State: a, AppInfo: appinfo.Info{ID: "e1gui-test"}})
	return w.TestRender(Root)
}

// walk visits every shape in the layout tree.
func walk(l *gui.Layout, fn func(*gui.Shape)) {
	if l == nil {
		return
	}
	if l.Shape != nil {
		fn(l.Shape)
	}
	for i := range l.Children {
		walk(&l.Children[i], fn)
	}
}

// hasText reports whether any shape paints exactly s.
func hasText(l *gui.Layout, s string) bool {
	var found bool
	walk(l, func(sh *gui.Shape) {
		if sh.TC != nil && sh.TC.Text == s {
			found = true
		}
	})
	return found
}

// hasID reports whether any shape carries the id.
func hasID(l *gui.Layout, id string) bool {
	var found bool
	walk(l, func(sh *gui.Shape) {
		if sh.ID == id {
			found = true
		}
	})
	return found
}

// hasPrefix reports whether any shape paints text starting with s.
func hasPrefix(l *gui.Layout, s string) bool {
	var found bool
	walk(l, func(sh *gui.Shape) {
		if sh.TC != nil && strings.HasPrefix(sh.TC.Text, s) {
			found = true
		}
	})
	return found
}

// childWidths returns the width of the shape carrying id and the widths of
// its direct children.
func childWidths(l *gui.Layout, id string) (float32, []float32) {
	var parent float32
	var kids []float32
	var rec func(x *gui.Layout)
	rec = func(x *gui.Layout) {
		if x == nil || parent != 0 {
			return
		}
		if x.Shape != nil && x.Shape.ID == id {
			parent = x.Shape.Width
			for i := range x.Children {
				if x.Children[i].Shape != nil {
					kids = append(kids, x.Children[i].Shape.Width)
				}
			}
			return
		}
		for i := range x.Children {
			rec(&x.Children[i])
		}
	}
	rec(l)
	return parent, kids
}

func intPtr(v int) *int       { return &v }
func int64Ptr(v int64) *int64 { return &v }

// texts joins every shape's text, for failure messages.
func texts(l *gui.Layout) string {
	var b strings.Builder
	walk(l, func(sh *gui.Shape) {
		if sh.TC != nil {
			b.WriteString(sh.TC.Text)
			b.WriteString("\n")
		}
	})
	return b.String()
}
