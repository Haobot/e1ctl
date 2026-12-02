// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	"strings"
	"testing"
	"time"

	egui "e1ctl/internal/gui"

	gui "github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/appinfo"
)

func TestLibraryLoadingThenEmpty(t *testing.T) {
	a := newTestApp()
	a.Entries = nil
	a.Loaded = false
	if !hasText(renderRoot(t, a), "正在读取…") {
		t.Error("expected the reading state before the first load")
	}
	a.Loaded = true
	if !hasText(renderRoot(t, a), "还没有录音") {
		t.Error("expected the empty state after a load with no rows")
	}
}

func TestLibraryRowCard(t *testing.T) {
	a := newTestApp()
	a.Loaded = true
	a.Entries = []egui.Entry{{
		ID: "e1:sn:a.wav", Title: "会议记录", State: "copied",
		Created: time.Date(2026, 11, 30, 12, 34, 0, 0, time.Local), DurationSec: 754,
	}}
	l := renderRoot(t, a)
	if !hasText(l, "会议记录") || !hasText(l, "已复制") {
		t.Error("row card missing title or state badge")
	}
	if !hasID(l, "library-list") {
		t.Error("library list missing")
	}
}

func TestLibraryEmptyVersusNoMatch(t *testing.T) {
	a := newTestApp()
	a.Loaded = true
	a.Entries = []egui.Entry{{
		ID: "e1:sn:a.wav", Title: "会议记录", State: "copied",
		Created: time.Now(), DurationSec: 10,
	}}
	a.Filter = "on-pen"
	l := renderRoot(t, a)
	if !hasText(l, "没有匹配的录音") {
		t.Error("expected the no-match state when a filter matches nothing")
	}
	if hasText(l, "还没有录音") {
		t.Error("showed the no-recordings state although recordings exist")
	}

	a.Filter = "all"
	a.Entries = nil
	l = renderRoot(t, a)
	if !hasText(l, "还没有录音") {
		t.Error("expected the no-recordings state when the library is truly empty")
	}
}

func TestLibraryLongTitleTruncates(t *testing.T) {
	a := newTestApp()
	a.Loaded = true
	a.Entries = []egui.Entry{{
		ID: "e1:sn:b.wav", Title: strings.Repeat("很长的标题", 60), State: "on-pen",
		Created: time.Now(), DurationSec: 12,
	}}
	l := renderRoot(t, a)
	got := clipAncestorWidth(l, "很长的标题")
	if got == 0 {
		t.Fatal("the long title has no clipping ancestor")
	}
	if got > 800 {
		t.Errorf("the title's clip box is %.0f wide, wider than the window", got)
	}
	listW, kids := childWidths(l, "library-list")
	if listW == 0 {
		t.Fatal("the library list did not render")
	}
	for i, w := range kids {
		if w > listW {
			t.Errorf("row %d is %.0f wide, wider than the %.0f-wide list", i, w, listW)
		}
	}
}

// TestFilterAndSearchWiring drives the real controls and asserts the state
// they are wired to, so a broken callback cannot leave filtering dead.
func TestFilterAndSearchWiring(t *testing.T) {
	a := newTestApp()
	a.Loaded = true
	a.Entries = []egui.Entry{{
		ID: "e1:sn:a.wav", Title: "会议记录", State: "copied",
		Created: time.Now(), DurationSec: 10,
	}}
	w := gui.NewTestWindow(t, gui.WindowCfg{State: a, AppInfo: appinfo.Info{ID: "e1gui-test"}})
	a.Window = w
	w.TestRender(Root)

	if err := w.TestClick("filter:opt:1"); err != nil {
		t.Fatalf("click the 已复制 segment: %v", err)
	}
	w.TestStep(0)
	if a.Filter != "copied" {
		t.Errorf("Filter = %q after clicking 已复制", a.Filter)
	}

	if err := w.TestClick("search"); err != nil {
		t.Fatalf("click the search field: %v", err)
	}
	w.TestType("search", "会议")
	w.TestStep(0)
	if a.Query != "会议" {
		t.Errorf("Query = %q after typing 会议", a.Query)
	}
}

// clipAncestorWidth returns the width of the nearest ancestor of the shape
// painting text that clips its content, or 0 when there is none.
func clipAncestorWidth(l *gui.Layout, text string) float32 {
	var found float32
	var rec func(x *gui.Layout, clip float32)
	rec = func(x *gui.Layout, clip float32) {
		if x == nil || found > 0 {
			return
		}
		c := clip
		if x.Shape != nil && x.Shape.Clip {
			c = x.Shape.Width
		}
		if x.Shape != nil && x.Shape.TC != nil && strings.HasPrefix(x.Shape.TC.Text, text) {
			found = clip
			return
		}
		for i := range x.Children {
			rec(&x.Children[i], c)
		}
	}
	rec(l, 0)
	return found
}
