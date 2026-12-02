// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	"testing"

	egui "e1ctl/internal/gui"
)

func TestSetupMarksFailingStep(t *testing.T) {
	a := newTestApp()
	a.ShowSetup = true
	a.Setup = []egui.SetupStep{
		{ID: "adb", Title: "安装 adb", Body: "…", OK: true},
		{ID: "usb", Title: "配置 USB 权限", Body: "…", OK: false},
	}
	l := renderRoot(t, a)
	if !hasText(l, "安装 adb") || !hasText(l, "配置 USB 权限") {
		t.Error("setup steps missing")
	}
	if !hasID(l, "setup-done") || !hasID(l, "detect-again") {
		t.Error("setup actions missing")
	}
	if !hasText(l, "待处理") {
		t.Error("the failing step has no warning badge")
	}
	if !hasText(l, "已就绪") {
		t.Error("the passing step has no success badge")
	}
}
