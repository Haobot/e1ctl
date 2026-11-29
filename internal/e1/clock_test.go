// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package e1

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSyncClockCorrectsResetClock(t *testing.T) {
	c, dev := fakeEnv(t)
	t.Setenv("FAKEADB_PEN_EPOCH", "1569881402") // 2019-10-01, a drained RTC
	host := time.Unix(1795947701, 0)
	res, err := SyncClock(context.Background(), c, Device{Serial: "fake-e1-0001", Clock: ClockEstimated}, host, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Changed {
		t.Fatal("changed = false, want true")
	}
	if res.Now != ClockRTC {
		t.Errorf("now = %q, want %q", res.Now, ClockRTC)
	}
	if res.Drift <= 0 {
		t.Errorf("drift = %v, want positive", res.Drift)
	}
	if got := readFakeEpoch(t, dev); got != host.Unix() {
		t.Errorf("pen clock = %d, want %d", got, host.Unix())
	}
}

func TestSyncClockLeavesClockInTolerance(t *testing.T) {
	c, dev := fakeEnv(t)
	host := time.Unix(1795947701, 0)
	t.Setenv("FAKEADB_PEN_EPOCH", strconv.FormatInt(host.Add(-30*time.Second).Unix(), 10))
	res, err := SyncClock(context.Background(), c, Device{Serial: "fake-e1-0001", Clock: ClockSynced}, host, 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.Changed {
		t.Error("changed = true, want false")
	}
	if _, err := os.Stat(fakeEpochPath(dev)); !os.IsNotExist(err) {
		t.Errorf("pen clock was rewritten: %v", err)
	}
}

func TestSyncClockHonorsMaxDrift(t *testing.T) {
	c, dev := fakeEnv(t)
	host := time.Unix(1795947701, 0)
	t.Setenv("FAKEADB_PEN_EPOCH", strconv.FormatInt(host.Add(-90*time.Second).Unix(), 10))
	res, err := SyncClock(context.Background(), c, Device{Serial: "fake-e1-0001", Clock: ClockSynced}, host, 2*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if res.Changed {
		t.Error("changed = true with a 2m tolerance, want false")
	}
	if _, err := os.Stat(fakeEpochPath(dev)); !os.IsNotExist(err) {
		t.Errorf("pen clock was rewritten: %v", err)
	}
}

func TestSyncClockEstimatedAlwaysCorrected(t *testing.T) {
	c, _ := fakeEnv(t)
	host := time.Unix(1795947701, 0)
	t.Setenv("FAKEADB_PEN_EPOCH", strconv.FormatInt(host.Add(-5*time.Second).Unix(), 10))
	res, err := SyncClock(context.Background(), c, Device{Serial: "fake-e1-0001", Clock: ClockEstimated}, host, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Changed {
		t.Error("an estimated clock within tolerance was not corrected")
	}
}

func TestPickWithClockPolicy(t *testing.T) {
	c, dev := fakeEnv(t)
	t.Setenv("FAKEADB_PEN_EPOCH", "1569881402")

	d, err := PickWith(context.Background(), c, "", ClockPolicy{Enabled: true, MaxDrift: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if d.Clock != ClockRTC {
		t.Errorf("clock = %q, want %q", d.Clock, ClockRTC)
	}
	if got := readFakeEpoch(t, dev); got == 1569881402 {
		t.Error("pen clock was not set")
	}

	// A disabled policy leaves the pen's clock alone.
	t.Setenv("FAKEADB_PEN_EPOCH", "1569881402")
	d, err = PickWith(context.Background(), c, "", ClockPolicy{Enabled: false})
	if err != nil {
		t.Fatal(err)
	}
	if d.Clock != ClockSynced {
		t.Errorf("clock = %q, want the probed %q", d.Clock, ClockSynced)
	}
}

func fakeEpochPath(dev string) string {
	return filepath.Join(dev, "userdata", "e1sync", "state", "clock_epoch")
}

func readFakeEpoch(t *testing.T, dev string) int64 {
	t.Helper()
	data, err := os.ReadFile(fakeEpochPath(dev))
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return n
}
