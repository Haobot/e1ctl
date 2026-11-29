// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package e1

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"e1ctl/internal/adb"
)

// DefaultClockMaxDrift is how far the pen's clock may sit from this host's
// clock before e1ctl rewrites it. A network-synced pen agrees within a second;
// a stopped or reset clock is off by far more.
const DefaultClockMaxDrift = time.Minute

// ClockPolicy controls whether e1ctl corrects the pen's clock from this host.
type ClockPolicy struct {
	// Enabled turns host-side clock correction on or off.
	Enabled bool
	// MaxDrift is the tolerance; zero means DefaultClockMaxDrift.
	MaxDrift time.Duration
}

// DefaultClockPolicy corrects a clearly wrong pen clock with the default
// tolerance.
func DefaultClockPolicy() ClockPolicy {
	return ClockPolicy{Enabled: true, MaxDrift: DefaultClockMaxDrift}
}

// ClockSync is the outcome of SyncClock.
type ClockSync struct {
	Changed bool          `json:"changed"`
	Was     string        `json:"was"`   // pen clock status before
	Now     string        `json:"now"`   // pen clock status after
	Drift   time.Duration `json:"drift"` // host minus pen, before the fix
}

// SyncClock reads the pen's clock and, when it is clearly wrong, sets it from
// hostTime and writes it back to the hardware clock. A pen already within
// maxDrift of the host is left alone, so a network-synced pen is never
// disturbed; a pen reporting "estimated" (its RTC was reset) is always
// corrected. The helper's state is updated too, so it stops reporting
// "estimated" and has a last-good time to fall back to on the next boot.
//
// The RTC is set in UTC, matching what e1sync.sh assumes. date -s @<epoch> sets
// the instant rather than a local-time string, so the pen's timezone does not
// matter.
func SyncClock(ctx context.Context, c *adb.Client, d Device, hostTime time.Time, maxDrift time.Duration) (ClockSync, error) {
	if maxDrift <= 0 {
		maxDrift = DefaultClockMaxDrift
	}
	res, err := c.ShellTimeout(ctx, d.Serial, "date +%s", 20*time.Second)
	if err != nil {
		return ClockSync{}, err
	}
	penTime, err := parseEpoch(res.Out)
	if err != nil {
		return ClockSync{}, fmt.Errorf("reading the pen's clock: %w", err)
	}
	drift := hostTime.Sub(penTime)
	out := ClockSync{Was: d.Clock, Now: d.Clock, Drift: drift}
	if d.Clock != ClockEstimated && absDuration(drift) <= maxDrift {
		return out, nil
	}

	epoch := strconv.FormatInt(hostTime.Unix(), 10)
	set := "date -s @" + epoch + "; hwclock -w -u; sync"
	if _, err := c.ShellTimeout(ctx, d.Serial, set, 30*time.Second); err != nil {
		return out, fmt.Errorf("setting the pen's clock: %w", err)
	}
	// Only the helper reads these files; without it there is nothing to update.
	// The trailing `true` keeps a missing script from failing the command.
	state := "test -f " + DestClockScript + " && " +
		"{ mkdir -p /userdata/e1sync/state; echo " + ClockRTC + " > /userdata/e1sync/state/clock_status; " +
		"date +%s > /userdata/e1sync/state/last_good; }; true"
	if _, err := c.ShellTimeout(ctx, d.Serial, state, 20*time.Second); err != nil {
		return out, fmt.Errorf("updating the clock helper state: %w", err)
	}
	out.Changed = true
	out.Now = ClockRTC
	return out, nil
}

// parseEpoch reads the first integer in an adb shell result as a Unix time.
func parseEpoch(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("unexpected %q", s)
	}
	return time.Unix(n, 0), nil
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
