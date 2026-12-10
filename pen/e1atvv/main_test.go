// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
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

// TestPenRecordingAtMissingIsIdle: a pen without the recorder hook (no state
// file) reads as not recording, so the Mark/Stop relays still fire.
func TestPenRecordingAtMissingIsIdle(t *testing.T) {
	if penRecordingAt(filepath.Join(t.TempDir(), "absent")) {
		t.Fatal("missing state file must read as not recording")
	}
}

// TestPenRecordingAtParsesFlag: the recording flag is honoured; malformed bytes
// fall back to not recording.
func TestPenRecordingAtParsesFlag(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		body string
		want bool
	}{
		{"recording", `{"recording":true,"path":"/x","since":1}`, true},
		{"idle", `{"recording":false}`, false},
		{"malformed", "not json", false},
	}
	for _, tc := range cases {
		path := filepath.Join(dir, tc.name)
		if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
			t.Fatalf("write %s: %v", tc.name, err)
		}
		if got := penRecordingAt(path); got != tc.want {
			t.Fatalf("%s: penRecordingAt=%v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestWritePairStateRoundTrip: the writer emits single-line JSON with the
// hostConnected flag and a since stamp only while connected.
func TestWritePairStateRoundTrip(t *testing.T) {
	dir := t.TempDir()

	path := filepath.Join(dir, "sub", "pairing")
	writePairStateAt(path, false)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	if string(b) != `{"hostConnected":false,"since":0}` {
		t.Fatalf("disconnected state = %s", b)
	}

	writePairStateAt(path, true)
	b, err = os.ReadFile(path)
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	var st struct {
		HostConnected bool  `json:"hostConnected"`
		Since         int64 `json:"since"`
	}
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatalf("unmarshal %s: %v", b, err)
	}
	if !st.HostConnected || st.Since <= 0 {
		t.Fatalf("connected state = %s, want hostConnected=true since>0", b)
	}
}

// TestKeyRelayGatesOnRecording: while the pen is recording the relay stays
// silent; once idle it forwards press/release edges.
func TestKeyRelayGatesOnRecording(t *testing.T) {
	recording := true
	r := &keyRelay{key: remoteKeyStop, recording: func() bool { return recording }}
	var frames [][]byte
	notify := func(f [][]byte) { frames = append(frames, f...) }

	r.press(notify)
	r.release(notify)
	if len(frames) != 0 {
		t.Fatalf("recording mode must stay silent, got %v", frames)
	}

	recording = false
	r.press(notify)
	r.release(notify)
	if len(frames) != 2 || frames[0][1] != remoteKeyStop || frames[0][2] != 1 || frames[1][2] != 0 {
		t.Fatalf("idle mode must forward press+release, got %v", frames)
	}
}

// TestKeyRelayPairsReleaseAcrossRecordingStart: a press forwarded while idle is
// still paired with its release even if recording starts mid-press, so the host
// never sees a stuck key-down.
func TestKeyRelayPairsReleaseAcrossRecordingStart(t *testing.T) {
	recording := false
	r := &keyRelay{key: remoteKeyMark, recording: func() bool { return recording }}
	var frames [][]byte
	notify := func(f [][]byte) { frames = append(frames, f...) }

	r.press(notify) // idle: forwarded
	recording = true
	r.release(notify) // recording now, but the press was forwarded → still release
	if len(frames) != 2 || frames[0][2] != 1 || frames[1][2] != 0 {
		t.Fatalf("release must pair with the forwarded press, got %v", frames)
	}

	// A press that was suppressed during recording produces no stray release.
	frames = nil
	r.press(notify)
	r.release(notify)
	if len(frames) != 0 {
		t.Fatalf("suppressed press must not emit a release, got %v", frames)
	}
}
