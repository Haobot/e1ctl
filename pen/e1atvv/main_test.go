// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"testing"
	"time"
)

// foldEdges feeds a sequence of (microsecond offset, value) EV_KEY edges through
// a debouncer and returns how many presses and releases came out.
func foldEdges(d *keyDebouncer, base time.Time, edges [][2]int64) (presses, releases int) {
	for _, e := range edges {
		p, r := d.fold(int32(e[1]), base.Add(time.Duration(e[0])*time.Microsecond))
		if p {
			presses++
		}
		if r {
			releases++
		}
	}
	return presses, releases
}

// TestKeyDebouncerCollapsesBounce reproduces the real capture: the ADC record
// key chatters (three press/release pairs within ~2.4ms) before settling, then
// the key is held and finally released. The host must see exactly one press and
// one release, not the chatter.
func TestKeyDebouncerCollapsesBounce(t *testing.T) {
	d := &keyDebouncer{window: keyDebounce}
	base := time.Unix(0, 0)
	bounce := [][2]int64{
		{0, 1}, {965, 0}, {1448, 1}, {1968, 0}, {2407, 1},
	}
	presses, releases := foldEdges(d, base, bounce)
	if presses != 1 || releases != 0 {
		t.Fatalf("bounce phase: presses=%d releases=%d, want 1/0", presses, releases)
	}
	// Release after a 2s hold.
	p, r := d.fold(0, base.Add(2*time.Second))
	if !r || p {
		t.Fatalf("hold release: press=%v release=%v, want false/true", p, r)
	}
	if r {
		releases++
	}
	if presses != 1 || releases != 1 {
		t.Fatalf("total: presses=%d releases=%d, want 1/1", presses, releases)
	}
}

// TestKeyDebouncerKeepsRealTap ensures a deliberate short press (well over the
// debounce window) is still reported as a tap: one press, one release.
func TestKeyDebouncerKeepsRealTap(t *testing.T) {
	d := &keyDebouncer{window: keyDebounce}
	base := time.Unix(0, 0)
	presses, releases := foldEdges(d, base, [][2]int64{
		{0, 1}, {120000, 0}, // 120ms tap
	})
	if presses != 1 || releases != 1 {
		t.Fatalf("tap: presses=%d releases=%d, want 1/1", presses, releases)
	}
}

// TestKeyDebouncerIgnoresAutorepeat ensures a repeated press with no release in
// between (auto-repeat) does not produce a second press.
func TestKeyDebouncerIgnoresAutorepeat(t *testing.T) {
	d := &keyDebouncer{window: keyDebounce}
	base := time.Unix(0, 0)
	presses, releases := foldEdges(d, base, [][2]int64{
		{0, 1}, {400000, 1}, {800000, 1},
	})
	if presses != 1 || releases != 0 {
		t.Fatalf("autorepeat: presses=%d releases=%d, want 1/0", presses, releases)
	}
}
