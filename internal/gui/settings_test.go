// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import "testing"

func TestSettingsDefaults(t *testing.T) {
	s := mergeSettings(defaultSettings(), []byte(`{"lang":"en"}`))
	if s.Lang != "en" || s.Theme != "system" || !s.Tray || s.Filter != "all" {
		t.Errorf("settings = %+v", s)
	}
}
