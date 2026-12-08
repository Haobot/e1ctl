// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"context"
	"errors"
	"os/exec"
	"sync"
	"time"

	"e1ctl/internal/e1"
	"e1ctl/internal/store"
	e1sync "e1ctl/internal/sync"
	"e1ctl/internal/version"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App is the backend bound into the web UI. Every exported method is callable
// from JavaScript and runs in-process against the embedded e1ctl engine.
type App struct {
	ctx context.Context
	eng *Engine
	mu  sync.Mutex
	// aiJob serialises the long AI jobs (model download, transcription,
	// summary) so the speech model is never loaded twice at once.
	aiJob sync.Mutex
}

// NewApp creates the backend. The engine starts in startup.
func NewApp() *App {
	return &App{}
}

// startup is called by Wails once the window is about to show.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.mu.Lock()
	defer a.mu.Unlock()
	eng, err := startEngine(e1sync.Func(func(ev e1sync.Event) {
		runtime.EventsEmit(ctx, "sync", ev)
	}))
	if err != nil {
		runtime.LogError(ctx, "starting engine: "+err.Error())
		return
	}
	a.eng = eng
}

// shutdown runs when the last window closes.
func (a *App) shutdown(ctx context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.eng != nil {
		_ = a.eng.close()
		a.eng = nil
	}
}

func (a *App) engine() (*Engine, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.eng == nil {
		return nil, errors.New("引擎尚未就绪，请重启应用")
	}
	return a.eng, nil
}

// AppInfo describes the running app for the frontend.
type AppInfo struct {
	Version   string `json:"version"`
	AudioDir  string `json:"audioDir"`
	StorePath string `json:"storePath"`
	ADBPath   string `json:"adbPath"`
	Timezone  string `json:"timezone"`
	Device    string `json:"device"`
}

// AppInfo returns version and the paths the engine is using.
func (a *App) AppInfo() (AppInfo, error) {
	e, err := a.engine()
	if err != nil {
		return AppInfo{}, err
	}
	return AppInfo{
		Version:   version.Version,
		AudioDir:  e.cfg.AudioDir,
		StorePath: e.cfg.StorePath,
		ADBPath:   e.cfg.ADBPath,
		Timezone:  e.cfg.Timezone,
		Device:    e.cfg.Device,
	}, nil
}

// Devices lists every E1 recorder currently attached over adb.
func (a *App) Devices() ([]e1.Device, error) {
	e, err := a.engine()
	if err != nil {
		return nil, err
	}
	return e1.List(a.ctx, e.a.ADB)
}

// Status picks the configured device (or the first E1 found) and reports its
// full status: battery, storage, clock, pen programs and sync state.
func (a *App) Status() (e1.Status, error) {
	e, err := a.engine()
	if err != nil {
		return e1.Status{}, err
	}
	d, err := e1.Pick(a.ctx, e.a.ADB, e.cfg.Device)
	if err != nil {
		return e1.Status{}, err
	}
	return e1.GetStatus(a.ctx, e.a.ADB, d, e.a.Store), nil
}

// Recordings lists the recordings still stored on the pen, newest first.
func (a *App) Recordings() ([]e1.Recording, error) {
	e, err := a.engine()
	if err != nil {
		return nil, err
	}
	d, err := e1.Pick(a.ctx, e.a.ADB, e.cfg.Device)
	if err != nil {
		return nil, err
	}
	return e1.ListReadings(a.ctx, e.a.ADB, d, e.cfg.DBMode, e.cfg.Timezone)
}

// Sync pulls every new recording from the pen to the audio directory and
// emits "sync" events as it goes. dryRun previews what would be copied.
func (a *App) Sync(dryRun bool) (e1sync.Summary, error) {
	e, err := a.engine()
	if err != nil {
		return e1sync.Summary{}, err
	}
	opts := e1sync.ConfigOptions(e.cfg)
	opts.DryRun = dryRun
	return e.a.Worker.Run(a.ctx, opts)
}

// SyncRunning reports whether a sync is in flight.
func (a *App) SyncRunning() (bool, error) {
	e, err := a.engine()
	if err != nil {
		return false, err
	}
	return e.a.Worker.Running(), nil
}

// PullResult is the outcome of a single-recording download.
type PullResult struct {
	WavPath string `json:"wavPath"`
	Mp3Path string `json:"mp3Path"`
}

// Pull downloads one recording (and its denoised mp3, when present) into the
// audio directory. Copying is idempotent: a file already present with the
// same size is left alone.
func (a *App) Pull(rec e1.Recording) (PullResult, error) {
	e, err := a.engine()
	if err != nil {
		return PullResult{}, err
	}
	d, err := e1.Pick(a.ctx, e.a.ADB, e.cfg.Device)
	if err != nil {
		return PullResult{}, err
	}
	wav, mp3, err := e1.PullRecording(a.ctx, e.a.ADB, d, rec, e1.CopyOptions{
		AudioDir:    e.cfg.AudioDir,
		DeviceName:  e.cfg.DeviceName,
		Clock:       d.Clock,
		Timezone:    e.cfg.Timezone,
		PullTimeout: e.cfg.PullTimeout.Duration(),
	})
	if err != nil {
		return PullResult{WavPath: wav, Mp3Path: mp3}, err
	}
	// A manual pull must be remembered, exactly as a sync copy is, so a later
	// sync does not treat the recording as new (mirrors `e1ctl pull`).
	uncertain := rec.Created.IsZero() || rec.Created.Year() < 2024 || d.Clock == e1.ClockEstimated
	_ = e.a.Store.UpsertRecording(a.ctx, store.Recording{
		ID: rec.ID, Serial: d.Serial, WavPath: rec.WavPath, Title: rec.Title,
		Type: rec.Type, Created: rec.Created, DurationSec: rec.Duration,
		LocalPath: wav, TimeUncertain: uncertain, Status: store.StatusCopied,
		Updated: time.Now().UTC(),
	})
	_ = e.a.Store.AddSet(a.ctx, d.Serial, store.SetHandled, e1.BaseName(rec.WavPath))
	return PullResult{WavPath: wav, Mp3Path: mp3}, nil
}

// LocalRecording is a store recording shaped for the web UI: camelCase keys,
// so the frontend does not have to know Go field names.
type LocalRecording struct {
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	Type          string    `json:"type"`
	Created       time.Time `json:"created"`
	DurationSec   int       `json:"durationSec"`
	Size          int64     `json:"size"`
	LocalPath     string    `json:"localPath"`
	Status        string    `json:"status"`
	TimeUncertain bool      `json:"timeUncertain"`
	// HasTranscript and HasSummary only say whether there is text to show; the
	// text itself comes from RecordingNote, so listing the library does not
	// carry every transcript.
	HasTranscript bool `json:"hasTranscript"`
	HasSummary    bool `json:"hasSummary"`
}

// LocalRecordings is the store's view of everything this host has seen,
// including the copied status and the on-disk paths.
func (a *App) LocalRecordings() ([]LocalRecording, error) {
	e, err := a.engine()
	if err != nil {
		return nil, err
	}
	rows, err := e.a.Store.ListRecordings(a.ctx, store.Filter{})
	if err != nil {
		return nil, err
	}
	notes, err := e.a.Store.AINotes(a.ctx)
	if err != nil {
		return nil, err
	}
	out := make([]LocalRecording, 0, len(rows))
	for _, r := range rows {
		note := notes[r.ID]
		out = append(out, LocalRecording{
			ID:            r.ID,
			Title:         r.Title,
			Type:          r.Type,
			Created:       r.Created,
			DurationSec:   r.DurationSec,
			Size:          r.Size,
			LocalPath:     r.LocalPath,
			Status:        r.Status,
			TimeUncertain: r.TimeUncertain,
			HasTranscript: note.HasTranscript(),
			HasSummary:    note.HasSummary(),
		})
	}
	return out, nil
}

// OpenFile opens a local file with the system default application (the wav
// and mp3 under the audio directory, e.g. QuickTime).
func (a *App) OpenFile(path string) error {
	return exec.Command("open", "--", path).Run()
}

// Reveal shows a local file in the system file manager.
func (a *App) Reveal(path string) error {
	return exec.Command("open", "-R", "--", path).Run()
}
