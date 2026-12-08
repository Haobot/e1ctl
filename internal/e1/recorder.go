// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package e1

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"e1ctl/internal/adb"
)

// ReadRecorderState reads the pen's live recording state, which the optional
// pen-side hook (PoC-C) publishes to /userdata/e1sync/state/recording. It
// returns (nil, nil) when the file is absent, i.e. the hook is not installed,
// so callers can treat a missing hook as "unknown" rather than an error.
func ReadRecorderState(ctx context.Context, c *adb.Client, d Device) (*RecorderState, error) {
	res, err := c.ShellTimeout(ctx, d.Serial, "cat "+PenRecState+" 2>/dev/null", 10*time.Second)
	if err != nil {
		return nil, fmt.Errorf("reading the pen's recorder state: %w", err)
	}
	line := res.Out
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return nil, nil
	}
	var st RecorderState
	if err := json.Unmarshal([]byte(line), &st); err != nil {
		return nil, fmt.Errorf("parsing the pen's recorder state %q: %w", line, err)
	}
	return &st, nil
}
