// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import "testing"

func TestSessionAnswersGetCaps(t *testing.T) {
	s := newRemoteSession(defaultFrameBytes)
	out := s.handleTx(getCapsCommand)
	if len(out) != 1 || out[0][0] != controlCaps {
		t.Fatalf("GET_CAPS must answer with a CAPS notify, got %v", out)
	}
	if out := s.handleTx([]byte{0x99}); out != nil {
		t.Fatalf("an unknown TX write must produce no notify, got %v", out)
	}
}

func TestSessionPressRelease(t *testing.T) {
	s := newRemoteSession(defaultFrameBytes)
	pr := s.press()
	if len(pr) != 1 || pr[0][0] != controlStreamStart || !s.streaming {
		t.Fatalf("press must send STREAM_START and stream, got %v streaming=%v", pr, s.streaming)
	}
	rel := s.release()
	if len(rel) != 1 || rel[0][0] != controlStop || s.streaming {
		t.Fatalf("release must send STOP and stop, got %v streaming=%v", rel, s.streaming)
	}
	if again := s.release(); again != nil {
		t.Fatalf("a second release must be a no-op, got %v", again)
	}
}

func TestSessionFramesOnlyWhileStreaming(t *testing.T) {
	s := newRemoteSession(defaultFrameBytes) // 240 samples per frame
	if out := s.feedPCM(make([]int16, 240)); out != nil {
		t.Fatalf("PCM before press must be dropped, got %d frames", len(out))
	}
	s.press()
	// 240 samples make exactly one frame; 100 short of a frame yields none.
	if out := s.feedPCM(make([]int16, 100)); len(out) != 0 {
		t.Fatalf("a partial frame must not be emitted, got %d", len(out))
	}
	out := s.feedPCM(make([]int16, 140))
	if len(out) != 1 || len(out[0]) != defaultFrameBytes {
		t.Fatalf("240 samples must yield one %d-byte frame, got %v", defaultFrameBytes, len(out))
	}
}

func TestSessionEncoderRestartsPerPress(t *testing.T) {
	s := newRemoteSession(defaultFrameBytes)
	s.press()
	// Drive the encoder far from its reset state.
	s.feedPCM(repeatSample(16000, 240))
	s.release()

	s.press()
	out := s.feedPCM(make([]int16, 240)) // silence
	if len(out) != 1 {
		t.Fatalf("want one frame, got %d", len(out))
	}
	for i, b := range out[0] {
		if b != 0 {
			t.Fatalf("first frame after a fresh press must re-start from reset (silence -> 0x00), byte %d = 0x%02X", i, b)
		}
	}
}

func TestSessionSessionIDIncrements(t *testing.T) {
	s := newRemoteSession(defaultFrameBytes)
	a := s.press()[0]
	s.release()
	b := s.press()[0]
	if a[3] == b[3] {
		t.Fatalf("session byte should advance between presses, both %d", a[3])
	}
}

func repeatSample(v int16, n int) []int16 {
	out := make([]int16, n)
	for i := range out {
		out[i] = v
	}
	return out
}
