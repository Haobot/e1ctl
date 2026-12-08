// Package sync copies new recordings from the pen to the host, idempotently
// and one at a time, emitting structured progress events.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package sync

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"e1ctl/internal/adb"
	"e1ctl/internal/config"
	"e1ctl/internal/e1"
	"e1ctl/internal/store"
)

// Event kinds emitted during a sync.
const (
	EventDetecting = "detecting"
	EventListing   = "listing"
	EventCopying   = "copying"
	EventDone      = "done"
	EventFailed    = "failed"
	EventSkipped   = "skipped"
	EventClock     = "clock"
	// EventRecording marks the pen starting or stopping a recording, published
	// by the optional pen-side hook (PoC-C) and relayed by the server's
	// recorder watcher. Fields carry "recording", "path" and "since".
	EventRecording = "recording"
)

// Event is one progress line. Fields carries kind-specific values.
type Event struct {
	Time   time.Time      `json:"time"`
	Kind   string         `json:"kind"`
	Device string         `json:"device,omitempty"`
	Fields map[string]any `json:"fields,omitempty"`
}

// Sink receives events. Implementations must not block.
type Sink interface {
	Send(Event)
}

// Func adapts a function to Sink.
type Func func(Event)

func (f Func) Send(e Event) { f(e) }

// Options controls one sync run.
type Options struct {
	Serial      string
	MinDuration int
	DryRun      bool
	DeviceName  string
	Timezone    string
	DBMode      string
	AudioDir    string
	PullTimeout time.Duration
	// SyncClock brings the pen's clock in line with this host before listing.
	SyncClock     bool
	ClockMaxDrift time.Duration
	// UploaderNotice appends copied paths to the pen's uploaded list.
	UploaderNotice func(ctx context.Context, d e1.Device, paths []string)
}

// Summary is the outcome of a sync run.
type Summary struct {
	Added          int      `json:"added"`
	Copied         int      `json:"copied"`
	Skipped        []string `json:"skipped,omitempty"`
	Failed         []string `json:"failed,omitempty"`
	Before         int      `json:"before"`
	StillRecording int      `json:"stillRecording"`
	TooShort       int      `json:"tooShort"`
	Plan           []string `json:"plan,omitempty"`
}

// Worker runs syncs against one store.
type Worker struct {
	client *adb.Client
	store  *store.Store

	mu      sync.Mutex
	running bool

	sinkMu sync.RWMutex
	sink   Sink
}

// NewWorker builds a sync worker.
func NewWorker(c *adb.Client, st *store.Store, sink Sink) *Worker {
	if sink == nil {
		sink = Func(func(Event) {})
	}
	return &Worker{client: c, store: st, sink: sink}
}

// SetSink replaces the event sink. Safe to call while a sync runs.
func (w *Worker) SetSink(s Sink) {
	w.sinkMu.Lock()
	w.sink = s
	w.sinkMu.Unlock()
}

func (w *Worker) emit(kind, device string, fields map[string]any) {
	w.sinkMu.RLock()
	s := w.sink
	w.sinkMu.RUnlock()
	s.Send(Event{Time: time.Now().UTC(), Kind: kind, Device: device, Fields: fields})
}

// Running reports whether a sync is in flight.
func (w *Worker) Running() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.running
}

// Run performs one sync. Only one runs at a time; a second call waits for the
// first rather than interleaving.
func (w *Worker) Run(ctx context.Context, o Options) (Summary, error) {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return Summary{}, fmt.Errorf("a sync is already running")
	}
	w.running = true
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		w.running = false
		w.mu.Unlock()
	}()

	sum := Summary{}
	if o.MinDuration <= 0 {
		o.MinDuration = 10
	}
	if o.Timezone == "" {
		o.Timezone = "Asia/Shanghai"
	}
	if o.DBMode == "" {
		o.DBMode = "pull"
	}
	if o.DeviceName == "" {
		o.DeviceName = "搜狗E1"
	}
	if o.PullTimeout <= 0 {
		o.PullTimeout = 1800 * time.Second
	}

	w.emit(EventDetecting, o.Serial, nil)
	device, err := e1.Pick(ctx, w.client, o.Serial)
	if err != nil {
		w.emit(EventFailed, o.Serial, map[string]any{"error": err.Error()})
		return sum, err
	}
	w.emit(EventListing, device.Serial, map[string]any{"sn": device.SN})
	if o.SyncClock {
		res, cerr := e1.SyncClock(ctx, w.client, device, time.Now(), o.ClockMaxDrift)
		switch {
		case cerr != nil:
			w.emit(EventClock, device.Serial, map[string]any{"error": cerr.Error()})
		case res.Changed:
			w.emit(EventClock, device.Serial, map[string]any{
				"changed": true, "was": res.Was, "now": res.Now,
				"drift": res.Drift.Round(time.Second).String(),
			})
		}
		if cerr == nil {
			device.Clock = res.Now
		}
	}
	if err := w.store.UpsertDevice(ctx, store.Device{
		Serial: device.Serial, SN: device.SN, Name: o.DeviceName,
	}); err != nil {
		return sum, err
	}

	recs, err := e1.ListReadings(ctx, w.client, device, o.DBMode, o.Timezone)
	if err != nil {
		w.emit(EventFailed, device.Serial, map[string]any{"error": err.Error()})
		return sum, fmt.Errorf("listing recordings: %w", err)
	}

	// First sight: everything already on the pen when we first see this device
	// is marked "before" and not auto-copied.
	listedKey := "listed:" + device.Serial
	if _, seen, _ := w.store.GetMeta(ctx, listedKey); !seen {
		for _, r := range recs {
			_ = w.store.AddSet(ctx, device.Serial, store.SetBefore, store.BaseName(r.WavPath))
		}
		_ = w.store.SetMeta(ctx, listedKey, time.Now().UTC().Format(time.RFC3339Nano))
	}
	before, _ := w.store.SetKeys(ctx, device.Serial, store.SetBefore)
	beforeSet := make(map[string]bool, len(before))
	for _, k := range before {
		beforeSet[k] = true
	}

	// Clock-behind detection: a newly seen recording older than the newest one
	// already recorded means the pen's clock stopped and resumed.
	maxCreated, hasMax, _ := w.store.MaxCreated(ctx, device.Serial)

	// Plan the copies, oldest first (the Mac app copies fresh.reversed()).
	var fresh []e1.Recording
	ages := map[string]int{}
	for _, r := range recs {
		base := store.BaseName(r.WavPath)
		has, err := w.store.HasJob(ctx, device.Serial, r.WavPath, base)
		if err != nil {
			return sum, err
		}
		switch {
		case has:
			sum.Skipped = append(sum.Skipped, base+":already-copied")
			continue
		case beforeSet[base]:
			sum.Before++
			sum.Skipped = append(sum.Skipped, base+":before-first-sync")
			continue
		case r.Duration <= 0:
			sum.StillRecording++
			sum.Skipped = append(sum.Skipped, base+":still-recording")
			continue
		case r.Duration < o.MinDuration:
			sum.TooShort++
			_ = w.store.AddSet(ctx, device.Serial, store.SetHandled, base)
			continue
		}
		fresh = append(fresh, r)
	}
	if len(fresh) > 0 {
		paths := make([]string, 0, len(fresh))
		for _, r := range fresh {
			paths = append(paths, r.WavPath)
		}
		ages = e1.FileAges(ctx, w.client, device, paths)
	}
	var ready []e1.Recording
	for _, r := range fresh {
		age := ages[r.WavPath]
		if age >= 0 && age < 60 {
			sum.StillRecording++
			sum.Skipped = append(sum.Skipped, store.BaseName(r.WavPath)+":modified-recently")
			continue
		}
		ready = append(ready, r)
	}
	sort.SliceStable(ready, func(i, j int) bool {
		ti, tj := ready[i].Created, ready[j].Created
		if ti.IsZero() || tj.IsZero() {
			return ready[i].RecordID < ready[j].RecordID
		}
		return ti.Before(tj)
	})
	for _, r := range ready {
		sum.Plan = append(sum.Plan, store.BaseName(r.WavPath))
	}
	if o.DryRun {
		w.emit(EventDone, device.Serial, map[string]any{
			"dryRun": true, "added": 0, "planned": len(ready), "summary": sum,
		})
		return sum, nil
	}

	inFlight := map[string]bool{}
	var uploaded []string
	for i, r := range ready {
		base := store.BaseName(r.WavPath)
		if inFlight[base] {
			continue
		}
		has, err := w.store.HasJob(ctx, device.Serial, r.WavPath, base)
		if err != nil {
			return sum, err
		}
		if has {
			continue
		}
		inFlight[base] = true
		w.emit(EventCopying, device.Serial, map[string]any{
			"file": base, "done": i, "total": len(ready),
		})
		created := r.Created
		uncertain := created.IsZero() || created.Year() < 2024 || device.Clock == e1.ClockEstimated
		if hasMax && !created.IsZero() && created.Before(maxCreated.Add(-time.Minute)) {
			// The pen's clock is behind its own previous listing.
			_ = w.store.AddSet(ctx, device.Serial, store.SetClockOff, base)
			uncertain = true
		}
		wavLocal, _, err := e1.PullRecording(ctx, w.client, device, r, e1.CopyOptions{
			AudioDir:    o.AudioDir,
			DeviceName:  o.DeviceName,
			Clock:       device.Clock,
			Timezone:    o.Timezone,
			PullTimeout: o.PullTimeout,
		})
		if err != nil {
			sum.Failed = append(sum.Failed, base+":"+err.Error())
			_ = w.store.UpsertRecording(ctx, store.Recording{
				ID: r.ID, Serial: device.Serial, WavPath: r.WavPath, Title: r.Title,
				Type: r.Type, Created: created, DurationSec: r.Duration,
				TimeUncertain: uncertain, Status: store.StatusFailed,
			})
			w.emit(EventFailed, device.Serial, map[string]any{"file": base, "error": err.Error()})
			continue
		}
		sum.Added++
		sum.Copied++
		localPath := wavLocal
		_ = w.store.UpsertRecording(ctx, store.Recording{
			ID: r.ID, Serial: device.Serial, WavPath: r.WavPath, Title: r.Title,
			Type: r.Type, Created: created, DurationSec: r.Duration,
			LocalPath: localPath, TimeUncertain: uncertain, Status: store.StatusCopied,
			Updated: time.Now().UTC(),
		})
		_ = w.store.AddSet(ctx, device.Serial, store.SetHandled, base)
		uploaded = append(uploaded, r.WavPath)
	}
	if device.Uploader && len(uploaded) > 0 {
		if o.UploaderNotice != nil {
			o.UploaderNotice(ctx, device, uploaded)
		} else {
			_ = e1.TellUploaderAlreadyHave(ctx, w.client, device, uploaded, nil)
		}
	}
	_ = w.store.SetLastSync(time.Now().UTC())
	w.emit(EventDone, device.Serial, map[string]any{"summary": sum})
	return sum, nil
}

// ConfigOptions builds sync options from configuration.
func ConfigOptions(cfg config.Config) Options {
	return Options{
		Serial:        cfg.Device,
		MinDuration:   cfg.MinDurationSec,
		DeviceName:    cfg.DeviceName,
		Timezone:      cfg.Timezone,
		DBMode:        cfg.DBMode,
		AudioDir:      cfg.AudioDir,
		PullTimeout:   cfg.PullTimeout.Duration(),
		SyncClock:     cfg.SyncClock,
		ClockMaxDrift: cfg.ClockMaxDrift.Duration(),
	}
}

// TrimSkipped keeps a summary's skip list bounded for display.
func TrimSkipped(s Summary) Summary {
	if len(s.Skipped) > 50 {
		s.Skipped = append(s.Skipped[:50], fmt.Sprintf("… %d more", len(s.Skipped)-50))
	}
	if len(s.Failed) > 50 {
		s.Failed = s.Failed[:50]
	}
	return s
}
