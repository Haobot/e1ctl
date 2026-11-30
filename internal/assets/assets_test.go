// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package assets

import (
	"os"
	"regexp"
	"testing"
)

// The pinned UploaderVersion must stay equal to the const version in the
// vendored uploader source, so a rebuilt asset cannot silently ship a
// different program than e1ctl expects.
func TestUploaderVersionMatchesVendoredSource(t *testing.T) {
	b, err := os.ReadFile("../../pen/e1wifi/main.go")
	if err != nil {
		t.Skipf("vendored uploader source not present: %v", err)
	}
	m := regexp.MustCompile(`(?m)^const version = "([^"]+)"`).FindSubmatch(b)
	if m == nil {
		t.Fatal("no `const version` found in pen/e1wifi/main.go")
	}
	if got, want := string(m[1]), UploaderVersion; got != want {
		t.Fatalf("vendored e1wifi version is %s but assets.UploaderVersion pins %s", got, want)
	}
}
