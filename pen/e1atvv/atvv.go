// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

// e1atvv runs on the Sogou E1 recorder and makes it act as a Bluetooth LE
// peripheral that speaks Google's Audio TV Voice (ATVV) profile — the same
// protocol the Xiaomi Bluetooth Remote 2 Pro uses. The point is that the
// VoiceStickPlus macOS host already drives ATVV remotes end to end (session
// state machine, ADPCM decode, Opus re-encode, ASR, text injection), so an E1
// that looks like a remote is accepted with no change on the host.
//
// The pen's own Bluetooth is standard BlueZ; this program registers a GATT
// server and an LE advertisement over the BlueZ D-Bus API and never touches
// the vendor application or its firmware. It answers the host's GET_CAPS,
// turns the record key into MIC_OPEN/STOP control frames and streams the
// microphone as IMA/DVI ADPCM.
package main

// ATVV service and characteristic UUIDs (must match XiaomiAtvvProtocol.swift).
const (
	serviceUUID = "AB5E0001-5A21-4F05-BC7D-AF01F617B664"
	txUUID      = "AB5E0002-5A21-4F05-BC7D-AF01F617B664"
	audioUUID   = "AB5E0003-5A21-4F05-BC7D-AF01F617B664"
	controlUUID = "AB5E0004-5A21-4F05-BC7D-AF01F617B664"
)

// Control characteristic opcodes (remote -> host notify first byte).
const (
	controlStop        = 0x00 // voice key released
	controlStreamStart = 0x04 // key pressed, audio stream begins
	controlMicOpen     = 0x08 // legacy "open mic, wait for ACK" (not used here)
	controlAudioSync   = 0x0A // ADPCM decoder reset to explicit predictor/step
	controlCaps        = 0x0B // GET_CAPS answer
	controlKey         = 0x0E // Mark/Stop key press or release (see keyEventNotify)
)

// Remote key ids carried in a controlKey frame. The host maps these to its
// Xiaomi remote buttons: Mark is its OK button (natural: Enter) and Stop its
// Back button (natural: Backspace); holding Stop then repeats the Backspace at
// the host's configurable long-press cadence.
const (
	remoteKeyMark = 0x01
	remoteKeyStop = 0x02
)

// codec16kHz is the only codec the host accepts (bit for the 16 kHz mask).
const codec16kHz = 0x02

// defaultFrameBytes is the ADPCM frame size advertised in CAPS: 120 bytes =
// 240 samples = 15 ms at 16 kHz, the remote's own default.
const defaultFrameBytes = 120

// getCapsCommand is what the host writes to the TX characteristic right after
// it subscribes (GET_CAPS v1.0). Recognising this byte is enough to answer.
var getCapsCommand = []byte{0x0A, 0x01, 0x00, 0x00, 0x03, 0x03}

// capsNotify builds the GET_CAPS answer (Control notify), v1.0 layout the host
// parses: 0B <verHi> <verLo> <codecMask> <interaction> <frameBytesBE16>.
func capsNotify(frameBytes int) []byte {
	return []byte{
		controlCaps, 0x01, 0x00, codec16kHz, 0x03,
		byte(frameBytes >> 8), byte(frameBytes),
	}
}

// streamStartNotify is the 2 Pro "press + start stream" frame: the host takes
// 04 as an all-in-one open (no 0x08, no 0x0C ACK). byte2 must be the 16 kHz
// codec mask, byte3 carries the remote session counter (optional).
func streamStartNotify(session byte) []byte {
	return []byte{controlStreamStart, 0x00, codec16kHz, session}
}

// stopNotify is the voice-key release frame.
func stopNotify() []byte {
	return []byte{controlStop}
}

// audioSyncNotify resets the host ADPCM decoder to an explicit predictor and
// step index. 0A 00 00 00 <pred BE16> <step>. Not needed when both sides start
// from the reset state, but kept for debugging and drift recovery.
func audioSyncNotify(predictor int16, stepIndex byte) []byte {
	return []byte{
		controlAudioSync, 0x00, 0x00, 0x00,
		byte(uint16(predictor) >> 8), byte(uint16(predictor)), stepIndex,
	}
}

// keyEventNotify builds a Mark/Stop key press or release frame: 0E <key>
// <pressed>. It does not take part in the voice (stream/press) state machine;
// the host turns it into its OK/Back button semantics.
func keyEventNotify(key byte, pressed bool) []byte {
	var p byte
	if pressed {
		p = 0x01
	}
	return []byte{controlKey, key, p}
}
