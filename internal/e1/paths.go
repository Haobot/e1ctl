// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package e1

import (
	"fmt"
	"path/filepath"
	"strings"
)

// AllowedRoots are the only device paths we will ever pull from. Everything
// else the database might contain is rejected and logged.
var AllowedRoots = []string{"/mnt/sdcard", "/userdata"}

// BadPathChars are rejected outright: they have no place in a recording path
// and would matter if a value ever reached a device shell.
const BadPathChars = ";|$`\n\r\x00\"'\\"

// ValidatePath reports whether a device-supplied path is safe to pull:
// absolute, inside an allowed root, no traversal, no shell metacharacters.
func ValidatePath(p string) error {
	if p == "" {
		return fmt.Errorf("empty path")
	}
	if !strings.HasPrefix(p, "/") {
		return fmt.Errorf("path %q is not absolute", p)
	}
	if strings.Contains(p, "..") {
		return fmt.Errorf("path %q contains '..'", p)
	}
	if strings.ContainsAny(p, BadPathChars) {
		return fmt.Errorf("path %q contains a forbidden character", p)
	}
	for _, root := range AllowedRoots {
		if p == root || strings.HasPrefix(p, root+"/") {
			return nil
		}
	}
	return fmt.Errorf("path %q is outside the allowed roots %v", p, AllowedRoots)
}

// BaseName is the file name we store locally.
func BaseName(p string) string { return filepath.Base(p) }

// SafeDeviceName turns a device display name into a single path component.
// Non-ASCII letters (搜狗E1) are kept; separators and control characters are
// not.
func SafeDeviceName(name string) string {
	if name == "" {
		name = "搜狗E1"
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r == '/' || r == '\\' || r == 0:
			b.WriteRune('_')
		case r < 0x20 || r == 0x7f:
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Trim(b.String(), " .")
	if out == "" {
		return "e1"
	}
	return out
}
