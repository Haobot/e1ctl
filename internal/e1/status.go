// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package e1

import (
	"context"
	"time"

	"e1ctl/internal/adb"
)

// GetStatus gathers the device probe, the programs, and store counters into
// one response for `e1ctl status` and GET /v1/status.
func GetStatus(ctx context.Context, c *adb.Client, d Device, counts StoreCounts) Status {
	st := Status{Device: &d}
	progs, err := ProgramsOf(ctx, c, d)
	if err == nil {
		st.Programs = &progs
	}
	if counts != nil {
		st.RecordingCount = counts.RecordingCount(time.Time{})
		if t, ok := counts.LastSync(); ok {
			st.LastSync = &t
		}
	}
	return st
}
