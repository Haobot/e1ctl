// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	"strings"
	"testing"
	"time"

	"e1ctl/internal/e1"
)

func TestHeroCardWithPen(t *testing.T) {
	a := newTestApp()
	a.Device = &e1.Device{SN: "搜狗E1", Battery: intPtr(87), FreeBytes: int64Ptr(12_300_000_000), Clock: "synced"}
	a.LastSync = time.Date(2026, 12, 2, 10, 0, 0, 0, time.Local)
	l := renderRoot(t, a)
	for _, id := range []string{"sync-button", "prefs-button", "advanced-button"} {
		if !hasID(l, id) {
			t.Errorf("hero missing %q", id)
		}
	}
	if !hasText(l, "已连接") || !hasText(l, "🔋 87%") {
		t.Error("hero missing connection or battery badge")
	}
}

func TestHeroWithoutBattery(t *testing.T) {
	a := newTestApp()
	a.Device = &e1.Device{SN: "搜狗E1"}
	l := renderRoot(t, a)
	if hasText(l, "%!d(<nil>)") || strings.Contains(texts(l), "%!d") {
		t.Errorf("hero printed a nil battery: %q", texts(l))
	}
	if hasPrefix(l, "🔋") {
		t.Error("hero showed a battery badge with no reading")
	}
}
