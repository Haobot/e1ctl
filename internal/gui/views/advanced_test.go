// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	"testing"

	"e1ctl/internal/e1"
)

func TestAdvancedShowsDeviceAndEngine(t *testing.T) {
	a := newTestApp()
	a.Device = &e1.Device{SN: "SN1", Model: "E1", Firmware: "1.0", SSID: "pen"}
	a.ShowAdvanced = true
	l := renderRoot(t, a)
	for _, want := range []string{"SN1", "1.0", "pen"} {
		if !hasText(l, want) {
			t.Errorf("advanced missing %q", want)
		}
	}
	if !hasID(l, "open-api") {
		t.Error("advanced missing the open-API button")
	}
	if !hasText(l, "未设置") {
		t.Error("an empty token should read as the localized placeholder, not \"(none)\"")
	}
}
