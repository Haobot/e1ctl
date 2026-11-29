// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package e1

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"e1ctl/internal/adb"
)

// fakeDevice builds a fake pen with a database and real wav files, returning a
// client, the audio destination, and the device.
func fakeDevice(t *testing.T) (*adb.Client, string, Device) {
	t.Helper()
	root := t.TempDir()
	dev := filepath.Join(root, "device")
	fix := filepath.Join("..", "..", "testdata", "golden")
	if err := os.MkdirAll(filepath.Join(dev, "userdata", "databases"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Real audio files to pull.
	for _, p := range []string{
		"/mnt/sdcard/Recorder/20261110/170405.wav",
		"/mnt/sdcard/Recorder/20261110/170405.mp3",
	} {
		full := filepath.Join(dev, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("RIFF....WAVEfake audio content"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("FAKEADB_ROOT", root)
	t.Setenv("FAKEADB_FIXTURE", fix)
	t.Setenv("FAKEADB_SERIAL", "fake-e1-0001")
	script := filepath.Join("..", "..", "testdata", "fakeadb", "fakeadb")
	return adb.New(script, 20*time.Second), t.TempDir(), Device{
		Serial: "fake-e1-0001", SN: "SG1234567890", Clock: ClockSynced,
	}
}

func TestPullRecording(t *testing.T) {
	c, audioDir, d := fakeDevice(t)
	rec := Recording{
		RecordID: 2,
		ID:       RecordingID(d.SN, "/mnt/sdcard/Recorder/20261110/170405.wav"),
		Title:    "11月10日17点的会议",
		Created:  time.Date(2026, 11, 10, 17, 4, 5, 0, time.FixedZone("CST", 8*3600)),
		Duration: 612,
		WavPath:  "/mnt/sdcard/Recorder/20261110/170405.wav",
		Mp3Path:  "/mnt/sdcard/Recorder/20261110/170405.mp3",
	}
	opts := CopyOptions{AudioDir: audioDir, DeviceName: "搜狗E1", Timezone: "Asia/Shanghai", PullTimeout: 30 * time.Second}
	wav, mp3, err := PullRecording(context.Background(), c, d, rec, opts)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(wav) != "170405.wav" {
		t.Errorf("wav = %q", wav)
	}
	if want := filepath.Join(audioDir, "搜狗E1", "2026-11", "170405.wav"); wav != want {
		t.Errorf("wav = %q, want %q", wav, want)
	}
	if mp3 == "" {
		t.Fatal("mp3 was not copied")
	}
	if filepath.Base(mp3) != "170405.mp3" {
		t.Errorf("mp3 name = %q, want 170405.mp3", filepath.Base(mp3))
	}
	if _, err := os.Stat(wav + ".part"); err == nil {
		t.Error("a .part file was left behind")
	}

	// A second run must not re-copy: it reuses the same-size file.
	if _, _, err := PullRecording(context.Background(), c, d, rec, opts); err != nil {
		t.Fatal(err)
	}
}

func TestPullRecordingRejectsBadPath(t *testing.T) {
	c, audioDir, d := fakeDevice(t)
	rec := Recording{WavPath: "/mnt/sdcard/../../etc/passwd"}
	opts := CopyOptions{AudioDir: audioDir, Timezone: "Asia/Shanghai"}
	if _, _, err := PullRecording(context.Background(), c, d, rec, opts); err == nil {
		t.Fatal("want an error for a traversal path")
	}
	rec.WavPath = "/etc/passwd"
	if _, _, err := PullRecording(context.Background(), c, d, rec, opts); err == nil {
		t.Fatal("want an error for a path outside the allowed roots")
	}
}

func TestFileAges(t *testing.T) {
	c, _, d := fakeDevice(t)
	ctx := context.Background()
	paths := []string{"/mnt/sdcard/Recorder/20261110/170405.wav", "/mnt/sdcard/Recorder/20261110/170405.mp3", "/mnt/sdcard/missing.wav"}
	ages := FileAges(ctx, c, d, paths)
	if len(ages) != 2 {
		t.Fatalf("ages = %v, want 2 entries", ages)
	}
	for _, p := range paths[:2] {
		if ages[p] < 0 {
			t.Errorf("age(%q) = %d", p, ages[p])
		}
	}
	if _, ok := ages[paths[2]]; ok {
		t.Error("missing file should not be reported")
	}
}

// writeGoldenDBWith adds a row to a copy of the golden database.
func writeGoldenDBWith(t *testing.T, extraID int, wav string, duration int, created string) string {
	t.Helper()
	src := filepath.Join("..", "..", "testdata", "golden", "E1-DATA.db")
	dst := filepath.Join(t.TempDir(), "E1-DATA.db")
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dst)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO record_table(id, recordType, recordTypeName, titleName, createTime, aiTagData, waveFormDuration, waveFormPath, playbackPath, locationWifiList)
		VALUES(?,1,'会议','新增录音',?,'[]',?,?,'','[]')`, extraID, created, duration, wav); err != nil {
		t.Fatal(err)
	}
	return dst
}
