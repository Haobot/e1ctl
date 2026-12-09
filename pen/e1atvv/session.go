// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

// remoteSession is the pen side of the ATVV conversation. It is pure logic with
// no Bluetooth or audio I/O: the caller feeds it the host's TX writes, key
// press/release edges and captured PCM, and sends back the returned Control
// notifies and Audio notify payloads. This keeps the byte-level behaviour
// unit-testable without the device.
//
// Hold/double-click semantics live on the host (it buffers the first 300 ms and
// decides); the pen only mirrors the Xiaomi 2 Pro: 0x04 on press, 0x00 on
// release, PCM ADPCM frames while the key is held.
type remoteSession struct {
	frameBytes int
	sessionID  byte
	encoder    adpcmEncoder
	streaming  bool
	pending    []int16 // samples not yet a whole ADPCM frame
}

func newRemoteSession(frameBytes int) *remoteSession {
	if frameBytes <= 0 {
		frameBytes = defaultFrameBytes
	}
	return &remoteSession{frameBytes: frameBytes}
}

// frameSamples is how many 16-bit samples make one framed ADPCM notify.
func (s *remoteSession) frameSamples() int { return s.frameBytes * 2 }

// handleTx consumes a host write to the TX characteristic and returns the
// Control notifies to send in response. Only GET_CAPS is meaningful here.
func (s *remoteSession) handleTx(b []byte) [][]byte {
	if len(b) == 0 || b[0] != getCapsCommand[0] {
		return nil
	}
	return [][]byte{capsNotify(s.frameBytes)}
}

// press starts a recording session: reset the encoder to the host decoder's
// start state and emit the press+stream frame.
func (s *remoteSession) press() [][]byte {
	s.sessionID++
	if s.sessionID == 0 {
		s.sessionID = 1
	}
	s.encoder.reset()
	s.pending = s.pending[:0]
	s.streaming = true
	return [][]byte{streamStartNotify(s.sessionID)}
}

// release ends the session and emits the stop frame.
func (s *remoteSession) release() [][]byte {
	if !s.streaming {
		return nil
	}
	s.streaming = false
	s.pending = s.pending[:0]
	return [][]byte{stopNotify()}
}

// feedPCM accepts captured mono samples and returns the ADPCM notify payloads
// they complete (zero or more whole frames). Callers must drop the PCM when the
// session is not streaming.
func (s *remoteSession) feedPCM(pcm []int16) [][]byte {
	if !s.streaming {
		return nil
	}
	s.pending = append(s.pending, pcm...)
	n := s.frameSamples()
	var out [][]byte
	for len(s.pending) >= n {
		out = append(out, s.encoder.encode(s.pending[:n]))
		s.pending = s.pending[n:]
	}
	// Keep the slice's backing array from growing without bound.
	if len(s.pending) == 0 {
		s.pending = s.pending[:0]
	}
	return out
}
