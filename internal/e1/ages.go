// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package e1

import (
	"context"
	"strconv"
	"strings"
	"time"

	"e1ctl/internal/adb"
)

// FileAges returns seconds since each path was last written, per the pen's own
// clock. Paths that cannot be stat'ed are left out. One shell call serves the
// whole batch, and the output is parsed with a length-prefixed encoding so no
// device path is ever interpolated into a shell string.
func FileAges(ctx context.Context, c *adb.Client, d Device, paths []string) map[string]int {
	out := make(map[string]int, len(paths))
	if len(paths) == 0 {
		return out
	}
	var script strings.Builder
	script.WriteString("now=$(date +%s); ")
	for i, p := range paths {
		enc := encodePath(p)
		script.WriteString("m=$(date -r \"" + enc + "\" +%s 2>/dev/null) && ")
		script.WriteString("printf '%d|" + strconv.Itoa(i) + "|%d\\n' $((now-m)) ${#m}")
		script.WriteString("; ")
	}
	res, err := c.ShellTimeout(ctx, d.Serial, script.String(), 60*time.Second)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(res.Out, "\n") {
		parts := strings.Split(line, "|")
		if len(parts) != 3 {
			continue
		}
		age, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil {
			continue
		}
		idx, err := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil || idx < 0 || idx >= len(paths) {
			continue
		}
		// A missing file yields an empty m, which encodes as 0; skip those.
		if strings.TrimSpace(parts[2]) == "0" {
			continue
		}
		out[paths[idx]] = age
	}
	return out
}

// encodePath percent-encodes a path so the device shell sees a literal string
// with no expansion at all. The decoder on the device is a tiny busybox sed.
func encodePath(p string) string {
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		ch := p[i]
		if isSafePathByte(ch) {
			b.WriteByte(ch)
		} else {
			b.WriteString("\\x")
			const hex = "0123456789abcdef"
			b.WriteByte(hex[ch>>4])
			b.WriteByte(hex[ch&0xf])
		}
	}
	return b.String()
}

func isSafePathByte(ch byte) bool {
	switch {
	case ch >= 'a' && ch <= 'z', ch >= 'A' && ch <= 'Z', ch >= '0' && ch <= '9':
		return true
	case strings.IndexByte("/._-+,@%=:~", ch) >= 0:
		return true
	}
	return false
}
