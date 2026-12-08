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
	"bytes"
	"compress/bzip2"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

// The speech models are sherpa-onnx's own exports from its asr-models release.
// SenseVoiceSmall recognises zh/en/ja/ko/yue and emits punctuation itself;
// Silero VAD cuts a long recording into utterances so one recognizer pass per
// utterance keeps memory bounded.
const (
	senseVoiceDir  = "sherpa-onnx-sense-voice-zh-en-ja-ko-yue-2024-07-17"
	releaseBase    = "https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/"
	senseVoiceName = senseVoiceDir + ".tar.bz2"
	sileroVadName  = "silero_vad.onnx"
	senseVoiceURL  = releaseBase + senseVoiceName
	sileroVadURL   = releaseBase + sileroVadName
	modelUserAgent = "e1ctl-app"
)

// MirrorDirect is the ai.model_mirror value that skips the mirrors and always
// uses github.com.
const MirrorDirect = "direct"

// defaultMirrors are GitHub release proxies that answer from mainland China,
// where a direct release download routinely stalls. Both were checked to
// return the real bytes with Range support; a proxy that answers 200 with a
// "Loading…" page instead is caught by the per-file validation below. Set
// ai.model_mirror to pick one explicitly, or to MirrorDirect to skip them.
var defaultMirrors = []string{
	"https://gh-proxy.com/",
	"https://ghproxy.net/",
}

const (
	// stallTimeout aborts one attempt when the connection stops delivering
	// bytes: a proxy that accepts the request and then goes quiet is the
	// common failure here, and it must not hang the download forever.
	stallTimeout = 60 * time.Second
	// maxAttempts is how often one source is tried before moving on. A retry
	// resumes from the bytes already on disk, so it is cheap.
	maxAttempts = 2
)

// modelClient fetches the model files. It has no overall timeout — the archives
// are hundreds of megabytes — but it fails fast on a host that cannot be
// reached, and copyWithProgress aborts an attempt that stops making progress.
// The default proxy resolution keeps HTTPS_PROXY working on a restricted
// network.
var modelClient = &http.Client{
	Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		IdleConnTimeout:       60 * time.Second,
		ForceAttemptHTTP2:     true,
	},
}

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

// EnsureModels downloads whichever speech models are missing under dir. mirror
// is ai.model_mirror: empty picks the built-in China-friendly proxy list,
// MirrorDirect goes straight to github.com, and anything else is a proxy
// prefix to try first. progress may be nil.
func EnsureModels(ctx context.Context, dir, mirror string, progress ProgressFunc) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建模型目录失败：%w", err)
	}
	m := ModelPaths(dir)
	if !fileExists(m.Model) || !fileExists(m.Tokens) {
		if err := downloadArchive(ctx, senseVoiceURL, dir, mirror, progress); err != nil {
			return fmt.Errorf("下载 SenseVoiceSmall 失败：%w", err)
		}
	}
	if !fileExists(m.Vad) {
		if err := fetch(ctx, sileroVadURL, m.Vad, mirror, "Silero VAD", progress); err != nil {
			return fmt.Errorf("下载 Silero VAD 失败：%w", err)
		}
	}
	if left := m.Missing(); len(left) > 0 {
		return fmt.Errorf("语音模型不完整，缺少 %s", strings.Join(left, "、"))
	}
	return nil
}

// sources lists the URLs to try for one GitHub asset, in order: the configured
// proxy (or the built-in list), then github.com itself as the last resort.
func sources(ghURL, mirror string) []string {
	mirror = strings.TrimSpace(mirror)
	switch {
	case mirror == MirrorDirect:
		return []string{ghURL}
	case mirror == "":
		out := make([]string, 0, len(defaultMirrors)+1)
		for _, m := range defaultMirrors {
			out = append(out, joinMirror(m, ghURL))
		}
		return append(out, ghURL)
	default:
		return []string{joinMirror(mirror, ghURL), ghURL}
	}
}

// joinMirror builds a proxied URL. Proxy services take the whole GitHub URL as
// a path suffix, so "https://gh-proxy.com/" plus the release URL is what they
// expect; a scheme is assumed when the value omits one.
func joinMirror(mirror, ghURL string) string {
	mirror = strings.TrimSpace(mirror)
	if !strings.Contains(mirror, "://") {
		mirror = "https://" + mirror
	}
	if !strings.HasSuffix(mirror, "/") {
		mirror += "/"
	}
	return mirror + ghURL
}

// fetch downloads ghURL into dst, walking the sources until one delivers the
// whole file. A download lands in dst+".part" and is renamed on completion, so
// an interrupted run never leaves a half-written file in place — and a later
// attempt resumes from whatever the .part already holds.
func fetch(ctx context.Context, ghURL, dst, mirror, stage string, progress ProgressFunc) error {
	srcs := sources(ghURL, mirror)
	var lastErr error
	for _, src := range srcs {
		for attempt := 1; attempt <= maxAttempts; attempt++ {
			err := fetchOne(ctx, src, dst, stage, progress)
			if err == nil {
				return nil
			}
			if ctx.Err() != nil {
				return err // the caller cancelled; do not keep trying
			}
			lastErr = fmt.Errorf("%s：%w", src, err)
			if attempt < maxAttempts {
				sleep(ctx, backoff(attempt))
			}
		}
	}
	return lastErr
}

// backoff is the pause before retrying the same source.
func backoff(attempt int) time.Duration {
	return time.Duration(1<<uint(attempt-1)) * time.Second
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

// fetchOne makes one attempt against src, continuing an earlier partial
// download when dst+".part" already has bytes. The .part file is deliberately
// kept on failure so the next attempt resumes instead of starting over.
func fetchOne(ctx context.Context, src, dst, stage string, progress ProgressFunc) error {
	tmp := dst + ".part"
	var offset int64
	if st, err := os.Stat(tmp); err == nil {
		offset = st.Size()
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// The watchdog turns a silent connection into a cancelled request; the
	// retry then resumes where it stopped.
	var stalled atomic.Bool
	watchdog := time.AfterFunc(stallTimeout, func() {
		stalled.Store(true)
		cancel()
	})
	defer watchdog.Stop()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", modelUserAgent)
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	resp, err := modelClient.Do(req)
	if err != nil {
		return failed(err, &stalled)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		// The server ignored the range: whatever is on disk is stale, so the
		// attempt starts from the beginning.
		offset = 0
	case http.StatusPartialContent:
		// Resuming; the offset on disk is still valid.
	case http.StatusRequestedRangeNotSatisfiable:
		os.Remove(tmp)
		return fmt.Errorf("HTTP %d from %s", resp.StatusCode, src)
	default:
		return fmt.Errorf("HTTP %d from %s", resp.StatusCode, src)
	}

	total := resp.ContentLength
	if total > 0 {
		total += offset
	}
	flags := os.O_CREATE | os.O_WRONLY
	if offset == 0 {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(tmp, flags, 0o644)
	if err != nil {
		return err
	}
	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			f.Close()
			return err
		}
	}
	err = copyWithProgress(ctx, f, &stallReader{r: resp.Body, watchdog: watchdog}, total, offset, stage, progress)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		// The .part file stays: the next attempt resumes it.
		if err != nil {
			return failed(err, &stalled)
		}
		return closeErr
	}
	if err := verifyDownloaded(tmp, stage); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// verifyDownloaded rejects a response that is not the file we asked for. Some
// proxies answer 200 with an HTML "please wait" page instead of the bytes —
// gh-proxy.net did exactly that, and without this check it is renamed into
// place and only surfaces much later as an unreadable model, so the source is
// never skipped.
func verifyDownloaded(path, stage string) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if st.Size() == 0 {
		return fmt.Errorf("%s：下载到的文件为空", stage)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	head := make([]byte, 512)
	n, err := f.Read(head)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	head = head[:n]
	if looksLikeHTML(head) {
		return fmt.Errorf("%s：下载源返回的是网页而不是文件", stage)
	}
	if strings.HasSuffix(path, ".bz2") && !bytes.HasPrefix(head, []byte("BZh")) {
		return fmt.Errorf("%s：下载到的不是 bzip2 归档", stage)
	}
	return nil
}

// looksLikeHTML reports whether the start of a file is a web page rather than
// the asset that was requested.
func looksLikeHTML(head []byte) bool {
	s := strings.ToLower(strings.TrimSpace(string(head)))
	if !strings.HasPrefix(s, "<") {
		return false
	}
	return strings.Contains(s, "<!doctype") || strings.Contains(s, "<html")
}

// failed explains an interrupted attempt, so the UI can say the connection
// went quiet rather than showing a bare "context canceled".
func failed(err error, stalled *atomic.Bool) error {
	if stalled.Load() {
		return fmt.Errorf("连接超过 %s 没有数据，已放弃该下载源", stallTimeout)
	}
	return err
}

// stallReader feeds the progress reporter and re-arms the watchdog on every
// read, so only a connection that goes quiet for stallTimeout is aborted.
type stallReader struct {
	r        io.Reader
	watchdog *time.Timer
}

func (s *stallReader) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if n > 0 {
		s.watchdog.Reset(stallTimeout)
	}
	return n, err
}

// downloadArchive fetches the SenseVoice .tar.bz2 next to the models and
// extracts the two files the app reads. The archive is downloaded to a
// resumable file first — at this size a restart is the difference between
// working and not on a flaky link — and removed once extraction succeeds.
func downloadArchive(ctx context.Context, ghURL, dir, mirror string, progress ProgressFunc) error {
	archive := filepath.Join(dir, senseVoiceName)
	if !fileExists(archive) {
		if err := fetch(ctx, ghURL, archive, mirror, "SenseVoiceSmall", progress); err != nil {
			return err
		}
	}
	if err := extractArchive(archive, filepath.Join(dir, senseVoiceDir)); err != nil {
		return err
	}
	os.Remove(archive)
	return nil
}

// extractArchive pulls the int8 model and its tokens out of the archive,
// skipping the fp32 model and the sample wavs that ship in the same archive.
func extractArchive(archive, dir string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tr := tar.NewReader(bzip2.NewReader(f))
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg || !wanted(hdr.Name) {
			continue
		}
		dst := filepath.Join(dir, filepath.Base(hdr.Name))
		tmp := dst + ".part"
		out, err := os.Create(tmp)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, io.LimitReader(tr, hdr.Size))
		closeErr := out.Close()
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
}

// wanted keeps the int8 model and its tokens; the archive also holds the fp32
// model and test wavs, which the app never reads.
func wanted(name string) bool {
	base := filepath.Base(name)
	return base == "model.int8.onnx" || base == "tokens.txt"
}

// copyWithProgress copies src to dst, reporting roughly every megabyte. start
// is how many bytes dst already holds, so a resumed download keeps counting
// from there instead of restarting at zero.
func copyWithProgress(ctx context.Context, dst io.Writer, src io.Reader, total, start int64, stage string, progress ProgressFunc) error {
	const tick = 1 << 20
	if progress != nil {
		progress(stage, start, total)
	}
	buf := make([]byte, 256<<10)
	done, last := start, start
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
