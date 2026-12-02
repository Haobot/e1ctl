// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import "testing"

func TestT(t *testing.T) {
	if got := T("zh-CN", "sync"); got != "同步" {
		t.Errorf("zh-CN sync = %q", got)
	}
	if got := T("en", "sync"); got != "Sync" {
		t.Errorf("en sync = %q", got)
	}
	if got := T("en", "missing.key"); got != "missing.key" {
		t.Errorf("missing key = %q", got)
	}
	if got := T("fr", "sync"); got != "Sync" {
		t.Errorf("unknown lang fallback = %q", got)
	}
}

func TestCatalogsHaveSameKeys(t *testing.T) {
	for key := range catalogs["en"] {
		if _, ok := catalogs["zh-CN"][key]; !ok {
			t.Errorf("zh-CN missing key %q", key)
		}
	}
	for key := range catalogs["zh-CN"] {
		if _, ok := catalogs["en"][key]; !ok {
			t.Errorf("en missing key %q", key)
		}
	}
}
