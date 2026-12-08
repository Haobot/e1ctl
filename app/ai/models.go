// Package ai adds the desktop app's AI features: offline speech-to-text with
// sherpa-onnx (SenseVoiceSmall + Silero VAD, CPU only) and recording summaries
// from a local Ollama server or the DeepSeek API.
//
// It lives in the app module because sherpa-onnx links prebuilt C libraries,
// and the app is the only binary built with cgo; the main e1ctl module stays
// CGO_ENABLED=0.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package ai

import (
	"archive/tar"
	"compress/bzip2"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// The speech models are sherpa-onnx's own exports from its asr-models release.
// SenseVoiceSmall recognises zh/en/ja/ko/yue and emits punctuation itself;
// Silero VAD cuts a long recording into utterances so one recognizer pass per
// utterance keeps memory bounded.
const (
	senseVoiceDir  = "sherpa-onnx-sense-voice-zh-en-ja-ko-yue-2024-07-17"
	senseVoiceURL  = "https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/" + senseVoiceDir + ".tar.bz2"
	sileroVadName  = "silero_vad.onnx"
	sileroVadURL   = "https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/" + sileroVadName
	modelUserAgent = "e1ctl-app"
)

// ProgressFunc reports download progress. total is 0 when the server sends no
// content length.
type ProgressFunc func(stage string, done, total int64)

// Models is the on-disk layout of the speech models under one directory.
type Models struct {
	// Dir is the model cache directory.
	Dir string
	// Model and Tokens belong to SenseVoiceSmall.
	Model  string
	Tokens string
	// Vad is the Silero VAD model; without it a recording is decoded in one
	// pass instead of utterance by utterance.
	Vad string
}

// ModelPaths returns the expected layout under dir. The files may not exist
// yet; use Ready or Missing to find out.
func ModelPaths(dir string) Models {
	sense := filepath.Join(dir, senseVoiceDir)
	return Models{
		Dir:    dir,
		Model:  filepath.Join(sense, "model.int8.onnx"),
		Tokens: filepath.Join(sense, "tokens.txt"),
		Vad:    filepath.Join(dir, sileroVadName),
	}
}

// Ready reports whether every model file is present and non-empty.
func (m Models) Ready() bool { return len(m.Missing()) == 0 }

// Missing lists the model files that still have to be downloaded.
func (m Models) Missing() []string {
	var out []string
	for _, p := range []string{m.Model, m.Tokens, m.Vad} {
		if !fileExists(p) {
			out = append(out, p)
		}
	}
	return out
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Size() > 0
}

// EnsureModels downloads whichever speech models are missing under dir. A
// download is written to a temporary file and renamed, so an interrupted run
// never leaves a half-written model behind. progress may be nil.
func EnsureModels(ctx context.Context, dir string, progress ProgressFunc) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建模型目录失败：%w", err)
	}
	m := ModelPaths(dir)
	if !fileExists(m.Model) || !fileExists(m.Tokens) {
		if err := downloadArchive(ctx, senseVoiceURL, dir, progress); err != nil {
			return fmt.Errorf("下载 SenseVoiceSmall 失败：%w", err)
		}
	}
	if !fileExists(m.Vad) {
		if err := downloadFile(ctx, sileroVadURL, m.Vad, "Silero VAD", progress); err != nil {
			return fmt.Errorf("下载 Silero VAD 失败：%w", err)
		}
	}
	if left := m.Missing(); len(left) > 0 {
		return fmt.Errorf("语音模型不完整，缺少 %s", strings.Join(left, "、"))
	}
	return nil
}

// modelClient is used for the model downloads: no overall timeout, because the
// archives are hundreds of megabytes, but the request still honours ctx. The
// default transport keeps HTTPS_PROXY working on a restricted network.
var modelClient = &http.Client{}

// downloadFile streams url into dst via a temporary file in the same
// directory, so the rename is atomic.
func downloadFile(ctx context.Context, url, dst, stage string, progress ProgressFunc) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", modelUserAgent)
	resp, err := modelClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}
	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := copyWithProgress(ctx, f, resp.Body, resp.ContentLength, stage, progress); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// downloadArchive downloads a .tar.bz2 and extracts the two SenseVoice files
// it needs, skipping the large fp32 model and the sample wavs that ship in the
// same archive.
func downloadArchive(ctx context.Context, url, dir string, progress ProgressFunc) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", modelUserAgent)
	resp, err := modelClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}

	body := &countingReader{r: resp.Body}
	tr := tar.NewReader(bzip2.NewReader(body))
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg || !wanted(hdr.Name) {
			continue
		}
		name := filepath.Base(hdr.Name)
		dst := filepath.Join(dir, senseVoiceDir, name)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		tmp := dst + ".part"
		f, err := os.Create(tmp)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, io.LimitReader(tr, hdr.Size))
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			os.Remove(tmp)
			if err != nil {
				return err
			}
			return closeErr
		}
		if err := os.Rename(tmp, dst); err != nil {
			return err
		}
	}
	if progress != nil {
		progress("SenseVoiceSmall", body.n, resp.ContentLength)
	}
	return nil
}

// wanted keeps the int8 model and its tokens; the archive also holds the fp32
// model and test wavs, which the app never reads.
func wanted(name string) bool {
	base := filepath.Base(name)
	return base == "model.int8.onnx" || base == "tokens.txt"
}

// countingReader counts the bytes read, so the archive download can report
// progress even though the decompressor consumes the stream.
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// copyWithProgress copies src to dst, reporting roughly every megabyte.
func copyWithProgress(ctx context.Context, dst io.Writer, src io.Reader, total int64, stage string, progress ProgressFunc) error {
	const tick = 1 << 20
	if progress != nil {
		progress(stage, 0, total)
	}
	buf := make([]byte, 256<<10)
	var done int64
	last := int64(0)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := src.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return werr
			}
			done += int64(n)
			if progress != nil && (done-last >= tick || (total > 0 && done >= total)) {
				last = done
				progress(stage, done, total)
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
