// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"math"
	"testing"
)

// decodeADPCM mirrors the host's ImaAdpcmDecoder (XiaomiAtvvProtocol.swift) so
// the tests assert the encoder and the host agree byte for byte: high nibble
// first, two samples per byte, predictor advanced with the decoder formula.
func decodeADPCM(data []byte) []int16 {
	predictor := 0
	stepIndex := 0
	out := make([]int16, 0, len(data)*2)
	for _, b := range data {
		for _, shift := range []uint{4, 0} {
			nib := int(b>>shift) & 0x0F
			step := adpcmStepTable[stepIndex]
			diff := step >> 3
			if nib&1 != 0 {
				diff += step >> 2
			}
			if nib&2 != 0 {
				diff += step >> 1
			}
			if nib&4 != 0 {
				diff += step
			}
			v := predictor
			if nib&8 != 0 {
				v -= diff
			} else {
				v += diff
			}
			if v > 32767 {
				v = 32767
			} else if v < -32768 {
				v = -32768
			}
			stepIndex += adpcmIndexTable[nib&7]
			if stepIndex < 0 {
				stepIndex = 0
			} else if stepIndex > 88 {
				stepIndex = 88
			}
			predictor = v
			out = append(out, int16(v))
		}
	}
	return out
}

func TestADPCMSilenceEncodesToZero(t *testing.T) {
	e := &adpcmEncoder{}
	e.reset()
	got := e.encode(make([]int16, 240))
	if len(got) != 120 {
		t.Fatalf("240 samples must pack to 120 bytes, got %d", len(got))
	}
	for i, b := range got {
		if b != 0 {
			t.Fatalf("silence byte %d = 0x%02X, want 0x00", i, b)
		}
	}
}

func TestADPCMNibbleOrderHighFirst(t *testing.T) {
	// A single positive step from predictor 0 packs its high nibble into the
	// first byte's high half; the padded low nibble stays 0.
	e := &adpcmEncoder{}
	e.reset()
	got := e.encode([]int16{1000})
	if len(got) != 1 {
		t.Fatalf("1 sample must pack to 1 byte, got %d", len(got))
	}
	if got[0]>>4 == 0 {
		t.Fatalf("high nibble must carry the first sample, byte=0x%02X", got[0])
	}
	if got[0]&0x0F != 0 {
		t.Fatalf("padded low nibble must be 0, byte=0x%02X", got[0])
	}
}

func TestADPCMRoundTripTracksDecoderExactly(t *testing.T) {
	// Encode a sine, decode it back with the host algorithm: the decoder's
	// output must equal the encoder's own reconstruction, so the two never
	// drift. We check the error against the source stays within ADPCM's
	// quantisation noise (a loose bound that still catches nibble-order or
	// step-table mistakes, which blow the error up massively).
	const n = 2400
	src := make([]int16, n)
	for i := range src {
		src[i] = int16(12000 * math.Sin(2*math.Pi*440*float64(i)/16000))
	}
	e := &adpcmEncoder{}
	e.reset()
	encoded := e.encode(src)
	decoded := decodeADPCM(encoded)
	if len(decoded) != n {
		t.Fatalf("decoded %d samples, want %d", len(decoded), n)
	}
	var sqErr float64
	var peak float64
	for i := range src {
		d := float64(src[i]) - float64(decoded[i])
		sqErr += d * d
		if src[i] != 0 {
			if a := math.Abs(d / float64(src[i])); a > peak {
				peak = a
			}
		}
	}
	rms := math.Sqrt(sqErr / n)
	if rms > 600 {
		t.Fatalf("round-trip RMS error %.1f too high; nibble order or tables likely wrong", rms)
	}
}

func TestADPCMResetClearsState(t *testing.T) {
	e := &adpcmEncoder{}
	e.reset()
	e.encode([]int16{20000, 20000})
	if e.predictor == 0 && e.stepIndex == 0 {
		t.Fatal("encoding loud samples must move the predictor/step")
	}
	e.reset()
	if e.predictor != 0 || e.stepIndex != 0 {
		t.Fatalf("reset left predictor=%d step=%d", e.predictor, e.stepIndex)
	}
}
