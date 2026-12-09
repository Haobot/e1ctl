// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import "testing"

// The host parses the CAPS notify as: [3]=codec mask, [4]=interaction,
// [5:7]=frame bytes big-endian (only when [3] is non-zero). Assert the layout
// the host will actually see.
func TestCapsNotifyLayout(t *testing.T) {
	b := capsNotify(120)
	if len(b) != 7 {
		t.Fatalf("caps notify length = %d, want 7", len(b))
	}
	if b[0] != controlCaps {
		t.Fatalf("opcode = 0x%02X, want 0x%02X", b[0], controlCaps)
	}
	if ver := int(b[1])<<8 | int(b[2]); ver != 0x0100 {
		t.Fatalf("version = 0x%04X, want 0x0100", ver)
	}
	if b[3] != codec16kHz {
		t.Fatalf("codec mask = 0x%02X, want 0x%02X (16 kHz)", b[3], codec16kHz)
	}
	if b[3] == 0 {
		t.Fatal("codec mask 0 would trip the host's legacy-layout branch")
	}
	if frame := int(b[5])<<8 | int(b[6]); frame != 120 {
		t.Fatalf("frame bytes = %d, want 120", frame)
	}
}

func TestStreamStartNotifyIsTwoProShape(t *testing.T) {
	b := streamStartNotify(7)
	if len(b) != 4 {
		t.Fatalf("stream start length = %d, want 4", len(b))
	}
	if b[0] != controlStreamStart {
		t.Fatalf("opcode = 0x%02X, want 0x%02X", b[0], controlStreamStart)
	}
	// The host rejects a 0x04 whose byte2 is present and not the 16 kHz mask.
	if b[2] != codec16kHz {
		t.Fatalf("codec byte = 0x%02X, want 0x%02X", b[2], codec16kHz)
	}
	if b[3] != 7 {
		t.Fatalf("session byte = %d, want 7", b[3])
	}
}

func TestStopNotify(t *testing.T) {
	if b := stopNotify(); len(b) != 1 || b[0] != controlStop {
		t.Fatalf("stop notify = %v, want [0x00]", b)
	}
}

func TestAudioSyncNotifyLayout(t *testing.T) {
	// Host reads predictor from data[4:6] (BE16) and step from data[6].
	b := audioSyncNotify(-2, 5)
	if len(b) != 7 || b[0] != controlAudioSync {
		t.Fatalf("audio sync = %v, want 7 bytes starting with 0x0A", b)
	}
	pred := int16(uint16(b[4])<<8 | uint16(b[5]))
	if pred != -2 || b[6] != 5 {
		t.Fatalf("predictor=%d step=%d, want -2/5", pred, b[6])
	}
}

func TestKeyEventNotifyLayout(t *testing.T) {
	// 0E <key> <pressed>: Mark pressed=1, Stop pressed=0.
	if b := keyEventNotify(remoteKeyMark, true); len(b) != 3 || b[0] != controlKey || b[1] != remoteKeyMark || b[2] != 1 {
		t.Fatalf("mark press = %v, want [0E 01 01]", b)
	}
	if b := keyEventNotify(remoteKeyStop, false); len(b) != 3 || b[1] != remoteKeyStop || b[2] != 0 {
		t.Fatalf("stop release = %v, want [0E 02 00]", b)
	}
}
