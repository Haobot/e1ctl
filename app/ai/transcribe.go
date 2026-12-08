// Offline speech-to-text: SenseVoiceSmall through sherpa-onnx, CPU only.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package ai

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-macos"
)

// senseVoiceRate is the only sample rate SenseVoice accepts.
const senseVoiceRate = 16000

// vadWindow is the Silero VAD window: 512 samples at 16 kHz, the size the
// model was exported with.
const vadWindow = 512

// Result is one transcription.
type Result struct {
	// Text is the recognised text, utterance by utterance.
	Text string
	// Language is the language SenseVoice detected, when it reports one.
	Language string
	// Utterances is how many speech segments were recognised.
	Utterances int
}

// Transcriber decodes a wav file with SenseVoiceSmall. It is safe to reuse for
// several files but not to use from two goroutines at once.
type Transcriber struct {
	models Models
	lang   string
}

// NewTranscriber builds a transcriber over models. language is the SenseVoice
// language option: auto, zh, en, ja, ko or yue.
func NewTranscriber(models Models, language string) *Transcriber {
	return &Transcriber{models: models, lang: language}
}

// Transcribe decodes wavPath. progress, when not nil, is called with the audio
// position after every recognised utterance.
func (t *Transcriber) Transcribe(ctx context.Context, wavPath string, progress func(at time.Duration)) (Result, error) {
	if !t.models.Ready() {
		return Result{}, errors.New("语音模型尚未就绪")
	}
	wave := sherpa.ReadWave(wavPath)
	if wave == nil || len(wave.Samples) == 0 {
		return Result{}, fmt.Errorf("读取音频失败：%s", wavPath)
	}
	samples := wave.Samples
	if wave.SampleRate != senseVoiceRate {
		samples = resample(samples, wave.SampleRate, senseVoiceRate)
	}

	rec := sherpa.NewOfflineRecognizer(&sherpa.OfflineRecognizerConfig{
		FeatConfig: sherpa.FeatureConfig{SampleRate: senseVoiceRate, FeatureDim: 80},
		ModelConfig: sherpa.OfflineModelConfig{
			SenseVoice: sherpa.OfflineSenseVoiceModelConfig{
				Model:    t.models.Model,
				Language: t.lang,
				// SenseVoice writes digits, dates and units in their spoken
				// form unless this is on; the inverse text normalisation
				// model restores them, which is what a transcript wants.
				UseInverseTextNormalization: 1,
			},
			Tokens:     t.models.Tokens,
			NumThreads: threads(),
			Provider:   "cpu",
		},
	})
	if rec == nil {
		return Result{}, errors.New("加载 SenseVoiceSmall 模型失败")
	}
	defer sherpa.DeleteOfflineRecognizer(rec)

	segments, total := t.segments(ctx, samples)
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if len(segments) == 0 {
		return Result{Language: t.lang}, nil
	}

	var parts []string
	langs := map[string]int{}
	for _, seg := range segments {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		stream := sherpa.NewOfflineStream(rec)
		stream.AcceptWaveform(senseVoiceRate, seg.samples)
		rec.Decode(stream)
		res := stream.GetResult()
		sherpa.DeleteOfflineStream(stream)
		if res == nil {
			continue
		}
		if text := strings.TrimSpace(res.Text); text != "" {
			parts = append(parts, text)
		}
		if res.Lang != "" {
			langs[res.Lang]++
		}
		if progress != nil && total > 0 {
			progress(seg.end)
		}
	}
	return Result{
		Text:       strings.Join(parts, "\n"),
		Language:   dominant(langs, t.lang),
		Utterances: len(parts),
	}, nil
}

// segment is one stretch of speech handed to the recognizer.
type segment struct {
	samples []float32
	end     time.Duration
}

// segments cuts samples into utterances with Silero VAD. Without a VAD model,
// or when the VAD finds no speech at all, the whole file is decoded in one
// pass, which is how sherpa-onnx's own SenseVoice example runs.
func (t *Transcriber) segments(ctx context.Context, samples []float32) ([]segment, time.Duration) {
	whole := []segment{{samples: samples, end: duration(samples)}}
	if !fileExists(t.models.Vad) {
		return whole, duration(samples)
	}
	vad := sherpa.NewVoiceActivityDetector(&sherpa.VadModelConfig{
		SileroVad: sherpa.SileroVadModelConfig{
			Model:              t.models.Vad,
			Threshold:          0.5,
			MinSilenceDuration: 0.5,
			MinSpeechDuration:  0.25,
			WindowSize:         vadWindow,
			MaxSpeechDuration:  20,
		},
		SampleRate: senseVoiceRate,
		NumThreads: threads(),
		Provider:   "cpu",
	}, 60)
	if vad == nil {
		return whole, duration(samples)
	}
	defer sherpa.DeleteVoiceActivityDetector(vad)

	var out []segment
	drain := func() {
		for !vad.IsEmpty() {
			seg := vad.Front()
			vad.Pop()
			if seg == nil || len(seg.Samples) == 0 {
				continue
			}
			out = append(out, segment{
				samples: seg.Samples,
				end:     time.Duration(seg.Start+len(seg.Samples)) * time.Second / senseVoiceRate,
			})
		}
	}
	for i := 0; i < len(samples); i += vadWindow {
		if ctx.Err() != nil {
			return whole, duration(samples)
		}
		end := i + vadWindow
		if end > len(samples) {
			end = len(samples)
		}
		if end-i < vadWindow {
			// The VAD consumes fixed 512-sample windows; pad the tail with
			// silence rather than feed it a short window.
			buf := make([]float32, vadWindow)
			copy(buf, samples[i:end])
			vad.AcceptWaveform(buf)
		} else {
			vad.AcceptWaveform(samples[i:end])
		}
		drain()
	}
	vad.Flush()
	drain()
	if len(out) == 0 {
		return whole, duration(samples)
	}
	return out, duration(samples)
}

// duration is the length of a 16 kHz sample slice.
func duration(samples []float32) time.Duration {
	return time.Duration(len(samples)) * time.Second / senseVoiceRate
}

// resample converts samples from one rate to another with linear
// interpolation. The E1 records at 16 kHz, so this is a safety net for a
// differently sampled file rather than the normal path.
func resample(samples []float32, from, to int) []float32 {
	if from <= 0 || to <= 0 || from == to {
		return samples
	}
	ratio := float64(from) / float64(to)
	n := int(float64(len(samples)) / ratio)
	out := make([]float32, n)
	for i := range out {
		pos := float64(i) * ratio
		idx := int(pos)
		frac := float32(pos - float64(idx))
		if idx+1 < len(samples) {
			out[i] = samples[idx]*(1-frac) + samples[idx+1]*frac
		} else if idx < len(samples) {
			out[i] = samples[idx]
		}
	}
	return out
}

// threads caps the onnx runtime thread count: more than a few threads buys
// little for a single utterance and competes with the rest of the app.
func threads() int {
	n := runtime.NumCPU()
	if n > 4 {
		return 4
	}
	if n < 1 {
		return 1
	}
	return n
}

// dominant returns the most frequent language tag, or fallback when the model
// reported none.
func dominant(counts map[string]int, fallback string) string {
	best, bestN := fallback, 0
	for lang, n := range counts {
		if n > bestN {
			best, bestN = lang, n
		}
	}
	return best
}
