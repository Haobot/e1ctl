// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package e1

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"e1ctl/internal/adb"
)

// fakeEnv points a client at the fake adb and a fake device tree.
func fakeEnv(t *testing.T) (*adb.Client, string) {
	t.Helper()
	root := t.TempDir()
	dev := filepath.Join(root, "device")
	if err := os.MkdirAll(filepath.Join(dev, "userdata", "databases"), 0o755); err != nil {
		t.Fatal(err)
	}
	fix := filepath.Join("..", "..", "testdata", "golden")
	if _, err := os.Stat(filepath.Join(fix, "E1-DATA.db")); err != nil {
		t.Fatalf("fixture missing: %v (run BUILD_FIXTURE=1 go test ./internal/e1)", err)
	}
	t.Setenv("FAKEADB_ROOT", root)
	t.Setenv("FAKEADB_FIXTURE", fix)
	t.Setenv("FAKEADB_SERIAL", "fake-e1-0001")
	script := filepath.Join("..", "..", "testdata", "fakeadb", "fakeadb")
	return adb.New(script, 20*time.Second), dev
}

func TestDetect(t *testing.T) {
	c, _ := fakeEnv(t)
	devices, err := List(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 {
		t.Fatalf("got %d devices, want 1", len(devices))
	}
	d := devices[0]
	if d.Serial != "fake-e1-0001" {
		t.Errorf("serial = %q", d.Serial)
	}
	if d.SN != "SG1234567890" {
		t.Errorf("sn = %q", d.SN)
	}
	if d.Clock != ClockSynced {
		t.Errorf("clock = %q", d.Clock)
	}
	if d.Battery == nil || *d.Battery != 86 {
		t.Errorf("battery = %v", d.Battery)
	}
	if d.Charging {
		t.Error("charging = true, want false")
	}
	if d.FreeBytes == nil || *d.FreeBytes != 29045000*1024 {
		t.Errorf("freeBytes = %v", d.FreeBytes)
	}
	if d.Firmware != "1.2.3" {
		t.Errorf("firmware = %q", d.Firmware)
	}
	if d.SSID != "Office-WiFi" || d.BSSID != "aa:bb:cc:dd:ee:ff" {
		t.Errorf("wifi = %q/%q", d.SSID, d.BSSID)
	}
	if !d.Uploader || !d.UploaderRun {
		t.Errorf("uploader installed=%v running=%v", d.Uploader, d.UploaderRun)
	}
}

func TestPickSelectsConfiguredSerial(t *testing.T) {
	c, _ := fakeEnv(t)
	if _, err := Pick(context.Background(), c, "nope"); err == nil {
		t.Fatal("want an error for an unknown serial")
	}
	d, err := Pick(context.Background(), c, "fake-e1-0001")
	if err != nil {
		t.Fatal(err)
	}
	if d.Serial != "fake-e1-0001" {
		t.Errorf("serial = %q", d.Serial)
	}
}

func TestPrograms(t *testing.T) {
	c, _ := fakeEnv(t)
	d := Device{Serial: "fake-e1-0001"}
	p, err := ProgramsOf(context.Background(), c, d)
	if err != nil {
		t.Fatal(err)
	}
	if p.Clock != StateCurrent || p.Hook != StateCurrent || p.Uploader != StateCurrent || p.Atvv != StateCurrent {
		t.Errorf("states = %+v, want all current", p)
	}
	if !p.ClockRunning || !p.UploaderRun || !p.AtvvRun {
		t.Errorf("running = %v/%v/%v", p.ClockRunning, p.UploaderRun, p.AtvvRun)
	}
	if p.UploaderVer == "" {
		t.Error("uploader version is empty")
	}
}

func TestListReadingsGolden(t *testing.T) {
	c, _ := fakeEnv(t)
	d := Device{Serial: "fake-e1-0001", SN: "SG1234567890"}
	recs, err := ListReadings(context.Background(), c, d, "pull", "Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.MarshalIndent(recs, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	var want, have []Recording
	if err := json.Unmarshal([]byte(goldenJSON), &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(got, &have); err != nil {
		t.Fatal(err)
	}
	if len(have) != len(want) {
		t.Fatalf("got %d recordings, want %d\n%s", len(have), len(want), got)
	}
	for i := range want {
		if have[i].ID != want[i].ID {
			t.Errorf("[%d] id = %q, want %q", i, have[i].ID, want[i].ID)
		}
		if !have[i].Created.Equal(want[i].Created) {
			t.Errorf("[%d] created = %v, want %v", i, have[i].Created, want[i].Created)
		}
		if have[i].Duration != want[i].Duration {
			t.Errorf("[%d] duration = %d, want %d", i, have[i].Duration, want[i].Duration)
		}
		if len(have[i].Marks) != len(want[i].Marks) {
			t.Errorf("[%d] marks = %v, want %v", i, have[i].Marks, want[i].Marks)
		}
		if len(have[i].BSSIDs) != len(want[i].BSSIDs) {
			t.Errorf("[%d] bssids = %v, want %v", i, have[i].BSSIDs, want[i].BSSIDs)
		}
		if have[i].Mp3Path != want[i].Mp3Path {
			t.Errorf("[%d] mp3 = %q, want %q", i, have[i].Mp3Path, want[i].Mp3Path)
		}
	}
}

func TestParseMarksAndWifi(t *testing.T) {
	if got := ParseMarks(`["12s","340s"]`); len(got) != 2 || got[0] != 12 || got[1] != 340 {
		t.Errorf("marks = %v", got)
	}
	if got := ParseMarks(`[]`); len(got) != 0 {
		t.Errorf("marks = %v", got)
	}
	if got := ParseMarks("not json"); got != nil {
		t.Errorf("marks = %v", got)
	}
	got := ParseWifiList(`["aa:bb:cc:dd:ee:ff/-42","11:22:33:44:55:66/-70"]`)
	if len(got) != 2 || got[0] != "aa:bb:cc:dd:ee:ff" || got[1] != "11:22:33:44:55:66" {
		t.Errorf("wifi = %v", got)
	}
}

func TestOnPen(t *testing.T) {
	if got := OnPen("/sdcard/a.wav"); got != "/mnt/sdcard/a.wav" {
		t.Errorf("OnPen = %q", got)
	}
	if got := OnPen("/userdata/a.wav"); got != "/userdata/a.wav" {
		t.Errorf("OnPen = %q", got)
	}
}

func TestParseLiveRowMemo(t *testing.T) {
	loc, err := LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	row := liveRow{
		ID: 7, RecordTypeName: "备忘", TitleName: "10月1日4点的备忘",
		CreateTime: "2026:10:01 04:21:11", WaveFormDuration: 12,
		PlaybackPath: "/sdcard/Recorder/20261001/042111_memo_denoise.mp3",
	}
	rec, ok := parseLiveRow(row, "SG1234567890", loc)
	if !ok {
		t.Fatal("memo row was dropped")
	}
	if want := "/mnt/sdcard/Recorder/20261001/042111_memo_denoise.mp3"; rec.WavPath != want {
		t.Errorf("wavPath = %q, want %q", rec.WavPath, want)
	}
	if rec.Mp3Path != "" {
		t.Errorf("mp3Path = %q, want empty", rec.Mp3Path)
	}
}
