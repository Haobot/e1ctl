// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package e1

import "testing"

func TestValidatePath(t *testing.T) {
	ok := []string{
		"/mnt/sdcard/Recorder/a.wav",
		"/userdata/e1sync/e1sync.sh",
		"/mnt/sdcard",
		"/mnt/sdcard/a b/c+d.wav",
	}
	for _, p := range ok {
		if err := ValidatePath(p); err != nil {
			t.Errorf("ValidatePath(%q) = %v, want nil", p, err)
		}
	}
	bad := []string{
		"",
		"relative.wav",
		"/mnt/sdcard/../etc/passwd",
		"/etc/passwd",
		"/mnt/sdcardx/a.wav",
		"/mnt/sdcard/a;rm -rf .wav",
		"/mnt/sdcard/$(whoami).wav",
		"/mnt/sdcard/`id`.wav",
		"/mnt/sdcard/a\nb.wav",
		"/mnt/sdcard/a'b.wav",
	}
	for _, p := range bad {
		if err := ValidatePath(p); err == nil {
			t.Errorf("ValidatePath(%q) = nil, want an error", p)
		}
	}
}

func TestSafeDeviceName(t *testing.T) {
	cases := map[string]string{
		"搜狗E1":    "搜狗E1",
		"a/b":     "a_b",
		"../evil": "_evil",
		"":        "搜狗E1",
		"...":     "e1",
	}
	for in, want := range cases {
		if got := SafeDeviceName(in); got != want {
			t.Errorf("SafeDeviceName(%q) = %q, want %q", in, got, want)
		}
	}
}
