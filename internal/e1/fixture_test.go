// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package e1

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"e1ctl/internal/assets"

	_ "modernc.org/sqlite"
)

// TestBuildFixture regenerates testdata/golden from the embedded assets. Run
// it deliberately: `go test ./internal/e1 -run TestBuildFixture`.
func TestBuildFixture(t *testing.T) {
	if os.Getenv("BUILD_FIXTURE") == "" {
		t.Skip("set BUILD_FIXTURE=1 to regenerate testdata/golden")
	}
	dir := filepath.Join("..", "..", "testdata", "golden")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeProbe(dir); err != nil {
		t.Fatal(err)
	}
	if err := writeComponents(dir); err != nil {
		t.Fatal(err)
	}
	if err := writeDatabase(dir); err != nil {
		t.Fatal(err)
	}
	t.Log("fixtures written to", dir)
}

func writeProbe(dir string) error {
	probe := "RK3308-sogou-e1\n" +
		"HAS_DB\n" +
		"androidboot.serialno=SG1234567890\n" +
		"synced\n" +
		"BAT=86\n" +
		"CHG=Discharging\n" +
		"FREE=29045000\n" +
		"FW=1.2.3\n" +
		"WIFI_INSTALLED\n" +
		"WIFI_RUNNING\n" +
		"bssid=AA:BB:CC:DD:EE:FF\n" +
		"ssid=Office-WiFi\n"
	return os.WriteFile(filepath.Join(dir, "probe.txt"), []byte(probe), 0o644)
}

func writeComponents(dir string) error {
	clockSum, err := assets.MD5(assets.ClockScript)
	if err != nil {
		return err
	}
	hookSum, err := assets.MD5(assets.Hook)
	if err != nil {
		return err
	}
	uploaderSum, err := assets.UploaderMD5()
	if err != nil {
		return err
	}
	atvvSum, err := assets.MD5(assets.Atvv)
	if err != nil {
		return err
	}
	body := "SYNC=" + clockSum + "\n" +
		"HOOK=" + hookSum + "\n" +
		"WIFI=" + uploaderSum + "\n" +
		"ATVV=" + atvvSum + "\n" +
		"WIFIVER=" + assets.UploaderVersion + "\n" +
		"SYNC_RUNNING\n" +
		"WIFI_RUNNING\n" +
		"ATVV_RUNNING\n"
	return os.WriteFile(filepath.Join(dir, "components.txt"), []byte(body), 0o644)
}

func writeDatabase(dir string) error {
	path := filepath.Join(dir, "E1-DATA.db")
	_ = os.Remove(path)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	schema := `
CREATE TABLE record_table(
  id INTEGER PRIMARY KEY,
  recordType INTEGER,
  recordTypeName TEXT,
  titleName TEXT,
  createTime TEXT,
  aiTagData TEXT,
  waveFormDuration INTEGER,
  waveFormPath TEXT,
  playbackPath TEXT,
  locationWifiList TEXT
);`
	if _, err := db.Exec(schema); err != nil {
		return err
	}
	type row struct {
		id                              int
		recordType                      int
		typeName, title, created, aiTag string
		duration                        int
		wav, playback, wifi             string
	}
	rows := []row{
		{1, 8, "欢迎", "欢迎使用", "2026:11:01 10:00:00", "[]", 30,
			"/sdcard/welcome.wav", "", "[]"},
		{2, 1, "会议", "11月10日17点的会议", "2026:11:10 17:04:05", `["12s","340s"]`, 612,
			"/sdcard/Recorder/20261110/170405.wav", "/sdcard/Recorder/20261110/170405.mp3",
			`["aa:bb:cc:dd:ee:ff/-42","11:22:33:44:55:66/-70"]`},
		{3, 1, "访谈", "短录音", "2026:11:11 09:00:00", "[]", 4,
			"/sdcard/Recorder/20261111/090000.wav", "", "[]"},
		{4, 1, "会议", "正在录", "2026:11:12 10:00:00", "[]", 0,
			"/sdcard/Recorder/20261112/100000.wav", "", "[]"},
		{5, 2, "访谈", "旧录音（时间不准）", "2023:05:01 08:00:00", "[]", 900,
			"/sdcard/Recorder/20230501/080000.wav", "", "[]"},
		{6, 1, "会议", "新出现的录音", "2026:11:13 11:00:00", "[]", 120,
			"/sdcard/Recorder/20261113/110000.wav", "", "[]"},
		{7, 7, "备忘", "10月1日4点的备忘", "2026:10:01 04:21:11", "[]", 12,
			"", "/sdcard/Recorder/20261001/042111_memo_denoise.mp3", "[]"},
		{8, 7, "备忘", "10月1日6点的备忘", "2026:10:01 06:45:22", "[]", 4,
			"", "/sdcard/Recorder/20261001/064522_memo_denoise.mp3", "[]"},
	}
	for _, r := range rows {
		if _, err := db.Exec(`INSERT INTO record_table(id, recordType, recordTypeName, titleName, createTime, aiTagData, waveFormDuration, waveFormPath, playbackPath, locationWifiList)
			VALUES(?,?,?,?,?,?,?,?,?,?)`,
			r.id, r.recordType, r.typeName, r.title, r.created, r.aiTag, r.duration, r.wav, r.playback, r.wifi); err != nil {
			return err
		}
	}
	return nil
}

// goldenJSON is the recording list the golden database must produce. The
// welcome audio (recordType 8) is excluded; a 备忘 (recordType 7) keeps only
// its mp3, which becomes the primary path; /sdcard/ is rewritten to
// /mnt/sdcard/; createTime is parsed in Asia/Shanghai.
const goldenJSON = `[
  {
    "recordId": 2,
    "id": "e1:SG1234567890:/mnt/sdcard/Recorder/20261110/170405.wav",
    "type": "会议",
    "title": "11月10日17点的会议",
    "created": "2026-11-10T17:04:05+08:00",
    "durationSec": 612,
    "marks": [12, 340],
    "wavPath": "/mnt/sdcard/Recorder/20261110/170405.wav",
    "mp3Path": "/mnt/sdcard/Recorder/20261110/170405.mp3",
    "bssids": ["aa:bb:cc:dd:ee:ff", "11:22:33:44:55:66"],
    "timeUncertain": false
  },
  {
    "recordId": 3,
    "id": "e1:SG1234567890:/mnt/sdcard/Recorder/20261111/090000.wav",
    "type": "访谈",
    "title": "短录音",
    "created": "2026-11-11T09:00:00+08:00",
    "durationSec": 4,
    "marks": null,
    "wavPath": "/mnt/sdcard/Recorder/20261111/090000.wav",
    "mp3Path": "",
    "bssids": null,
    "timeUncertain": false
  },
  {
    "recordId": 4,
    "id": "e1:SG1234567890:/mnt/sdcard/Recorder/20261112/100000.wav",
    "type": "会议",
    "title": "正在录",
    "created": "2026-11-12T10:00:00+08:00",
    "durationSec": 0,
    "marks": null,
    "wavPath": "/mnt/sdcard/Recorder/20261112/100000.wav",
    "mp3Path": "",
    "bssids": null,
    "timeUncertain": false
  },
  {
    "recordId": 5,
    "id": "e1:SG1234567890:/mnt/sdcard/Recorder/20230501/080000.wav",
    "type": "访谈",
    "title": "旧录音（时间不准）",
    "created": "2023-05-01T08:00:00+08:00",
    "durationSec": 900,
    "marks": null,
    "wavPath": "/mnt/sdcard/Recorder/20230501/080000.wav",
    "mp3Path": "",
    "bssids": null,
    "timeUncertain": false
  },
  {
    "recordId": 6,
    "id": "e1:SG1234567890:/mnt/sdcard/Recorder/20261113/110000.wav",
    "type": "会议",
    "title": "新出现的录音",
    "created": "2026-11-13T11:00:00+08:00",
    "durationSec": 120,
    "marks": null,
    "wavPath": "/mnt/sdcard/Recorder/20261113/110000.wav",
    "mp3Path": "",
    "bssids": null,
    "timeUncertain": false
  },
  {
    "recordId": 7,
    "id": "e1:SG1234567890:/mnt/sdcard/Recorder/20261001/042111_memo_denoise.mp3",
    "type": "备忘",
    "title": "10月1日4点的备忘",
    "created": "2026-10-01T04:21:11+08:00",
    "durationSec": 12,
    "marks": null,
    "wavPath": "/mnt/sdcard/Recorder/20261001/042111_memo_denoise.mp3",
    "mp3Path": "",
    "bssids": null,
    "timeUncertain": false
  },
  {
    "recordId": 8,
    "id": "e1:SG1234567890:/mnt/sdcard/Recorder/20261001/064522_memo_denoise.mp3",
    "type": "备忘",
    "title": "10月1日6点的备忘",
    "created": "2026-10-01T06:45:22+08:00",
    "durationSec": 4,
    "marks": null,
    "wavPath": "/mnt/sdcard/Recorder/20261001/064522_memo_denoise.mp3",
    "mp3Path": "",
    "bssids": null,
    "timeUncertain": false
  }
]`
