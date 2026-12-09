// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

// IMA/DVI ADPCM encoder (the 1992 public standard), the inverse of the host's
// ImaAdpcmDecoder: 4 bit/sample, high nibble first, two samples per byte.
// The step/index tables and the predictor update are copied from the decoder
// so that an encoded nibble reconstructs to exactly the host's output.
var adpcmStepTable = [89]int{
	7, 8, 9, 10, 11, 12, 13, 14, 16, 17, 19, 21, 23, 25, 28, 31, 34, 37, 41, 45,
	50, 55, 60, 66, 73, 80, 88, 97, 107, 118, 130, 143, 157, 173, 190, 209, 230,
	253, 279, 307, 337, 371, 408, 449, 494, 544, 598, 658, 724, 796, 876, 963,
	1060, 1166, 1282, 1411, 1552, 1707, 1878, 2066, 2272, 2499, 2749, 3024, 3327,
	3660, 4026, 4428, 4871, 5358, 5894, 6484, 7132, 7845, 8630, 9493, 10442,
	11487, 12635, 13899, 15289, 16818, 18500, 20350, 22385, 24623, 27086, 29794,
	32767,
}

var adpcmIndexTable = [8]int{-1, -1, -1, -1, 2, 4, 6, 8}

// adpcmEncoder tracks the running predictor/step the host decoder reconstructs.
type adpcmEncoder struct {
	predictor int
	stepIndex int
}

// reset returns the encoder to the same state the host decoder is put in when
// a stream starts (predictor 0, step index 0), keeping both sides in lock-step.
func (e *adpcmEncoder) reset() {
	e.predictor = 0
	e.stepIndex = 0
}

// encode packs a run of int16 samples, two per byte, high nibble first. An odd
// tail is padded with the current predictor so the byte stream stays aligned
// with the decoder's two-samples-per-byte contract.
func (e *adpcmEncoder) encode(pcm []int16) []byte {
	out := make([]byte, 0, (len(pcm)+1)/2)
	for i := 0; i < len(pcm); i += 2 {
		hi := e.encodeSample(int(pcm[i]))
		lo := 0
		if i+1 < len(pcm) {
			lo = e.encodeSample(int(pcm[i+1]))
		}
		out = append(out, byte(hi<<4|lo))
	}
	return out
}

// encodeSample quantises one sample to a 4-bit nibble and advances the state
// exactly as the host decoder would when reconstructing that nibble.
func (e *adpcmEncoder) encodeSample(sample int) int {
	step := adpcmStepTable[e.stepIndex]
	diff := sample - e.predictor
	nibble := 0
	if diff < 0 {
		nibble = 8
		diff = -diff
	}
	if diff >= step {
		nibble |= 4
		diff -= step
	}
	if diff >= step>>1 {
		nibble |= 2
		diff -= step >> 1
	}
	if diff >= step>>2 {
		nibble |= 1
	}

	// Reconstruct (decoder formula) so the next sample sees the same state.
	d := step >> 3
	if nibble&1 != 0 {
		d += step >> 2
	}
	if nibble&2 != 0 {
		d += step >> 1
	}
	if nibble&4 != 0 {
		d += step
	}
	if nibble&8 != 0 {
		e.predictor -= d
	} else {
		e.predictor += d
	}
	if e.predictor > 32767 {
		e.predictor = 32767
	} else if e.predictor < -32768 {
		e.predictor = -32768
	}
	e.stepIndex += adpcmIndexTable[nibble&7]
	if e.stepIndex < 0 {
		e.stepIndex = 0
	} else if e.stepIndex > 88 {
		e.stepIndex = 88
	}
	return nibble
}
