// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package e1

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"e1ctl/internal/adb"
)

// CopyOptions controls one recording copy.
type CopyOptions struct {
	AudioDir    string
	DeviceName  string
	Clock       string // device clock status, for time-uncertainty
	Timezone    string
	PullTimeout time.Duration
	// Progress, when set, receives a line per finished file.
	Progress func(done, total int, name string)
}

// Destination is the local path a recording lands in:
// <audio_dir>/<device>/yyyy-MM/<basename>.
func Destination(opts CopyOptions, rec Recording) (wav string, mp3 string) {
	loc, err := LoadLocation(opts.Timezone)
	if err != nil {
		loc = time.UTC
	}
	created := rec.Created
	if created.IsZero() {
		created = time.Now().In(loc)
	}
	dir := filepath.Join(opts.AudioDir, SafeDeviceName(opts.DeviceName),
		created.In(loc).Format("2006-01"))
	wav = filepath.Join(dir, BaseName(rec.WavPath))
	if rec.Mp3Path != "" {
		mp3 = filepath.Join(dir, denoiseName(BaseName(rec.WavPath), BaseName(rec.Mp3Path)))
	}
	return wav, mp3
}

// denoiseName mirrors the Mac app: the denoised copy keeps the recording's own
// file name with an .mp3 extension (the WiFi path names it <stem>_denoise.mp3),
// rather than whatever the pen called the playback file.
func denoiseName(wavBase, mp3Base string) string {
	stem := strings.TrimSuffix(wavBase, filepath.Ext(wavBase))
	penStem := strings.TrimSuffix(mp3Base, filepath.Ext(mp3Base))
	if penStem == stem || penStem == stem+"_denoise" {
		return stem + ".mp3"
	}
	return mp3Base
}

// PullRecording copies the wav (and, when present, the denoised mp3) into
// place using the .part-then-rename rule. A file already present with the same
// size is left alone, so a re-run never re-copies.
func PullRecording(ctx context.Context, c *adb.Client, d Device, rec Recording, opts CopyOptions) (wavPath, mp3Path string, err error) {
	wav, mp3 := Destination(opts, rec)
	if err := ValidatePath(rec.WavPath); err != nil {
		return "", "", err
	}
	if err := copyOne(ctx, c, d, rec.WavPath, wav, opts); err != nil {
		return "", "", err
	}
	wavPath = wav
	if rec.Mp3Path != "" {
		if err := ValidatePath(rec.Mp3Path); err != nil {
			return wavPath, "", fmt.Errorf("denoised copy skipped: %w", err)
		}
		if err := copyOne(ctx, c, d, rec.Mp3Path, mp3, opts); err != nil {
			// A missing denoised copy is not fatal: the wav is what matters.
			return wavPath, "", nil
		}
		mp3Path = mp3
	}
	return wavPath, mp3Path, nil
}

func copyOne(ctx context.Context, c *adb.Client, d Device, remote, local string, opts CopyOptions) error {
	if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Dir(local), err)
	}
	// Same size already on disk: treat it as copied (idempotency across crashes).
	if have, err := os.Stat(local); err == nil && !have.IsDir() {
		size, err := remoteSize(ctx, c, d, remote)
		if err == nil && size >= 0 && have.Size() == size {
			return nil
		}
	}
	part := local + ".part"
	_ = os.Remove(part)
	timeout := opts.PullTimeout
	if timeout <= 0 {
		timeout = 1800 * time.Second
	}
	res, err := c.Pull(ctx, d.Serial, remote, part, timeout)
	if err != nil {
		_ = os.Remove(part)
		return fmt.Errorf("pulling %s: %w", remote, err)
	}
	if !res.OK() {
		_ = os.Remove(part)
		return fmt.Errorf("pulling %s failed: %s", remote, strings.TrimSpace(res.Err))
	}
	if ctx.Err() != nil {
		_ = os.Remove(part)
		return ctx.Err()
	}
	st, err := os.Stat(part)
	if err != nil {
		_ = os.Remove(part)
		return fmt.Errorf("pulled %s is missing: %w", remote, err)
	}
	if st.Size() == 0 {
		_ = os.Remove(part)
		return fmt.Errorf("pulled %s is empty", remote)
	}
	if err := os.Rename(part, local); err != nil {
		// A same-size file may have appeared meanwhile; do not clobber it.
		if have, statErr := os.Stat(local); statErr == nil && have.Size() == st.Size() {
			_ = os.Remove(part)
			return nil
		}
		_ = os.Remove(part)
		return fmt.Errorf("moving %s into place: %w", part, err)
	}
	return nil
}

// remoteSize returns the byte size of a device path, or -1 when it cannot be
// read. busybox has no stat, so wc -c is the portable answer.
func remoteSize(ctx context.Context, c *adb.Client, d Device, remote string) (int64, error) {
	res, err := c.ShellTimeout(ctx, d.Serial, "wc -c < "+remote+" 2>/dev/null", 15*time.Second)
	if err != nil {
		return -1, err
	}
	out := strings.TrimSpace(res.Out)
	if out == "" {
		return -1, nil
	}
	var n int64
	if _, err := fmt.Sscanf(out, "%d", &n); err != nil {
		return -1, err
	}
	return n, nil
}
