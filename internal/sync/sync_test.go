// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package sync

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"e1ctl/internal/adb"
	"e1ctl/internal/e1"
	"e1ctl/internal/store"
)

// harness is a fake pen plus a real store and sync worker.
type harness struct {
	client   *adb.Client
	device   e1.Device
	audioDir string
	fixture  string
	root     string
	store    *store.Store
	worker   *Worker
	events   []Event
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	root := t.TempDir()
	dev := filepath.Join(root, "device")
	if err := os.MkdirAll(filepath.Join(dev, "userdata", "databases"), 0o755); err != nil {
		t.Fatal(err)
	}
	fix := filepath.Join(t.TempDir(), "fixture")
	if err := os.MkdirAll(fix, 0o755); err != nil {
		t.Fatal(err)
	}
	// Real audio files to pull.
	for _, p := range []string{
		"/mnt/sdcard/Recorder/20261110/170405.wav",
		"/mnt/sdcard/Recorder/20261109/090000.wav",
	} {
		full := filepath.Join(dev, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("RIFF....WAVEfake audio content"), 0o644); err != nil {
			t.Fatal(err)
		}
		// Recordings must look finished: last written more than a minute ago.
		old := time.Now().Add(-10 * time.Minute)
		if err := os.Chtimes(full, old, old); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("FAKEADB_ROOT", root)
	t.Setenv("FAKEADB_FIXTURE", fix)
	t.Setenv("FAKEADB_SERIAL", "fake-e1-0001")
	script := filepath.Join("..", "..", "testdata", "fakeadb", "fakeadb")

	h := &harness{
		client:   adb.New(script, 20*time.Second),
		audioDir: t.TempDir(),
		fixture:  fix,
		root:     root,
		device:   e1.Device{Serial: "fake-e1-0001", SN: "SG1234567890", Clock: e1.ClockSynced},
	}
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "e1.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	h.store = st
	h.worker = NewWorker(h.client, st, Func(func(e Event) { h.events = append(h.events, e) }))
	return h
}

// writeDB writes probe fixtures and a database with the given rows.
func (h *harness) writeDB(t *testing.T, rows []recRow) {
	t.Helper()
	probe := "RK3308-sogou-e1\nHAS_DB\nandroidboot.serialno=SG1234567890\nsynced\n" +
		"BAT=86\nCHG=Discharging\nFREE=29045000\nFW=1.2.3\n"
	if err := os.WriteFile(filepath.Join(h.fixture, "probe.txt"), []byte(probe), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.fixture, "components.txt"), []byte("SYNC=\nHOOK=\nWIFI=\nWIFIVER=\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(h.fixture, "E1-DATA.db")
	_ = os.Remove(dbPath)
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE record_table(
		id INTEGER PRIMARY KEY, recordType INTEGER, recordTypeName TEXT, titleName TEXT,
		createTime TEXT, aiTagData TEXT, waveFormDuration INTEGER, waveFormPath TEXT,
		playbackPath TEXT, locationWifiList TEXT)`); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if _, err := db.Exec(`INSERT INTO record_table(id, recordType, recordTypeName, titleName, createTime, aiTagData, waveFormDuration, waveFormPath, playbackPath, locationWifiList)
			VALUES(?,?,?,?,?,?,?,?,?,?)`,
			r.id, r.recordType, r.typeName, r.title, r.created, "[]", r.duration, r.wav, r.playback, "[]"); err != nil {
			t.Fatal(err)
		}
	}
}

type recRow struct {
	id         int
	recordType int
	typeName   string
	title      string
	created    string
	duration   int
	wav        string
	playback   string
}

func (h *harness) markListed(t *testing.T) {
	t.Helper()
	if err := h.store.SetMeta(context.Background(), "listed:"+h.device.Serial, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
}

func TestSyncCopiesOnceAndSkipsBefore(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.writeDB(t, []recRow{
		{2, 1, "会议", "旧录音", "2026:11:09 09:00:00", 300, "/sdcard/Recorder/20261109/090000.wav", ""},
		{3, 1, "会议", "新录音", "2026:11:10 17:04:05", 612, "/sdcard/Recorder/20261110/170405.wav", ""},
	})
	h.markListed(t)
	// The older recording is already known (handled); the newer one is fresh.
	base := store.BaseName("/mnt/sdcard/Recorder/20261109/090000.wav")
	if err := h.store.AddSet(ctx, h.device.Serial, store.SetHandled, base); err != nil {
		t.Fatal(err)
	}

	opts := Options{
		Serial: h.device.Serial, MinDuration: 10, DeviceName: "搜狗E1",
		Timezone: "Asia/Shanghai", DBMode: "pull", AudioDir: h.audioDir,
		PullTimeout: 30 * time.Second,
	}
	sum, err := h.worker.Run(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Added != 1 {
		t.Fatalf("added = %d, want 1 (%+v)", sum.Added, sum)
	}
	if _, err := os.Stat(filepath.Join(h.audioDir, "搜狗E1", "2026-11", "170405.wav")); err != nil {
		t.Errorf("copied file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(h.audioDir, "搜狗E1", "2026-11", "170405.wav.part")); err == nil {
		t.Error(".part left behind")
	}

	// Second run: nothing new.
	sum, err = h.worker.Run(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Added != 0 {
		t.Errorf("second run added = %d, want 0 (%+v)", sum.Added, sum)
	}
	if sum.Failed != nil {
		t.Errorf("second run failures: %v", sum.Failed)
	}
}

func TestSyncCopiesMemo(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	// A 备忘 (recordType 7) keeps only its denoised mp3; the pen stores no wav.
	remote := "/sdcard/Recorder/20261001/042111_memo_denoise.mp3"
	full := filepath.Join(h.root, "device", "mnt", "sdcard", "Recorder", "20261001", "042111_memo_denoise.mp3")
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("ID3 fake mp3"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-10 * time.Minute)
	if err := os.Chtimes(full, old, old); err != nil {
		t.Fatal(err)
	}
	h.writeDB(t, []recRow{
		{7, 7, "备忘", "10月1日4点的备忘", "2026:10:01 04:21:11", 12, "", remote},
	})
	h.markListed(t)
	opts := Options{
		Serial: h.device.Serial, MinDuration: 10, DeviceName: "搜狗E1",
		Timezone: "Asia/Shanghai", DBMode: "pull", AudioDir: h.audioDir,
		PullTimeout: 30 * time.Second,
	}
	sum, err := h.worker.Run(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Added != 1 || sum.Failed != nil {
		t.Fatalf("added = %d failed = %v, want 1 and none", sum.Added, sum.Failed)
	}
	local := filepath.Join(h.audioDir, "搜狗E1", "2026-10", "042111_memo_denoise.mp3")
	if _, err := os.Stat(local); err != nil {
		t.Errorf("memo file missing: %v", err)
	}
}

func TestSyncDryRun(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.writeDB(t, []recRow{
		{3, 1, "会议", "新录音", "2026:11:10 17:04:05", 612, "/sdcard/Recorder/20261110/170405.wav", ""},
	})
	h.markListed(t)
	opts := Options{
		Serial: h.device.Serial, MinDuration: 10, DeviceName: "搜狗E1",
		Timezone: "Asia/Shanghai", DBMode: "pull", AudioDir: h.audioDir,
		PullTimeout: 30 * time.Second, DryRun: true,
	}
	sum, err := h.worker.Run(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.Plan) != 1 || sum.Added != 0 {
		t.Errorf("dry run plan = %v added = %d", sum.Plan, sum.Added)
	}
	if _, err := os.Stat(filepath.Join(h.audioDir, "搜狗E1", "2026-11", "170405.wav")); !os.IsNotExist(err) {
		t.Error("dry run must not copy")
	}
}

func TestSyncFirstSightMarksBefore(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.writeDB(t, []recRow{
		{3, 1, "会议", "第一条", "2026:11:10 17:04:05", 612, "/sdcard/Recorder/20261110/170405.wav", ""},
	})
	opts := Options{
		Serial: h.device.Serial, MinDuration: 10, DeviceName: "搜狗E1",
		Timezone: "Asia/Shanghai", DBMode: "pull", AudioDir: h.audioDir,
		PullTimeout: 30 * time.Second,
	}
	sum, err := h.worker.Run(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Added != 0 {
		t.Errorf("first sight added = %d, want 0", sum.Added)
	}
	if sum.Before != 1 {
		t.Errorf("before = %d, want 1", sum.Before)
	}
	n, err := h.store.CountSet(ctx, h.device.Serial, store.SetBefore)
	if err != nil || n != 1 {
		t.Errorf("before set = %d (%v), want 1", n, err)
	}
}

func TestSyncSkipsStillRecordingAndTooShort(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.writeDB(t, []recRow{
		{3, 1, "会议", "正在录", "2026:11:10 17:04:05", 0, "/sdcard/Recorder/20261110/170405.wav", ""},
		{4, 1, "访谈", "太短", "2026:11:10 17:10:00", 4, "/sdcard/Recorder/20261110/171000.wav", ""},
	})
	h.markListed(t)
	opts := Options{
		Serial: h.device.Serial, MinDuration: 10, DeviceName: "搜狗E1",
		Timezone: "Asia/Shanghai", DBMode: "pull", AudioDir: h.audioDir,
		PullTimeout: 30 * time.Second,
	}
	sum, err := h.worker.Run(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Added != 0 || sum.StillRecording != 1 || sum.TooShort != 1 {
		t.Errorf("summary = %+v", sum)
	}
}

func TestSyncEmitsEvents(t *testing.T) {
	h := newHarness(t)
	h.writeDB(t, []recRow{
		{3, 1, "会议", "新录音", "2026:11:10 17:04:05", 612, "/sdcard/Recorder/20261110/170405.wav", ""},
	})
	h.markListed(t)
	opts := Options{
		Serial: h.device.Serial, MinDuration: 10, DeviceName: "搜狗E1",
		Timezone: "Asia/Shanghai", DBMode: "pull", AudioDir: h.audioDir,
		PullTimeout: 30 * time.Second,
	}
	if _, err := h.worker.Run(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, e := range h.events {
		kinds[e.Kind] = true
	}
	for _, want := range []string{EventDetecting, EventListing, EventCopying, EventDone} {
		if !kinds[want] {
			t.Errorf("missing event %q (got %v)", want, kinds)
		}
	}
	b, _ := json.Marshal(h.events)
	t.Logf("events: %s", b)
}

func TestSyncCorrectsPenClock(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	t.Setenv("FAKEADB_PEN_EPOCH", "1569881402")
	h.writeDB(t, []recRow{
		{3, 1, "会议", "新录音", "2026:11:10 17:04:05", 612, "/sdcard/Recorder/20261110/170405.wav", ""},
	})
	h.markListed(t)
	opts := Options{
		Serial: h.device.Serial, MinDuration: 10, DeviceName: "搜狗E1",
		Timezone: "Asia/Shanghai", DBMode: "pull", AudioDir: h.audioDir,
		PullTimeout: 30 * time.Second, SyncClock: true,
	}
	if _, err := h.worker.Run(ctx, opts); err != nil {
		t.Fatal(err)
	}
	changed := false
	for _, e := range h.events {
		if e.Kind != EventClock {
			continue
		}
		if c, _ := e.Fields["changed"].(bool); c {
			changed = true
		}
		if msg, bad := e.Fields["error"]; bad {
			t.Errorf("clock event reported an error: %v", msg)
		}
	}
	if !changed {
		t.Error("no clock event with changed=true")
	}
	data, err := os.ReadFile(filepath.Join(h.root, "device", "userdata", "e1sync", "state", "clock_epoch"))
	if err != nil {
		t.Fatalf("pen clock not written: %v", err)
	}
	if n, _ := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64); n == 1569881402 {
		t.Error("pen clock is still at the reset value")
	}
}
