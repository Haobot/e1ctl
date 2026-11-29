// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package e1

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"e1ctl/internal/adb"

	_ "modernc.org/sqlite" // pure-Go SQLite driver
)

// CreateTimeFormat is the pen's own timestamp format.
const CreateTimeFormat = "2006:01:02 15:04:05"

// RecordingQuery lists the pen's user recordings. It is the Mac app's query
// (Pen.swift:225-226) plus 备忘 (recordType 7): a memo keeps only its denoised
// mp3 in playbackPath and has an empty waveFormPath, so it needs the second
// branch to be listed at all.
const RecordingQuery = "SELECT id, recordTypeName, titleName, createTime, aiTagData, " +
	"waveFormDuration, waveFormPath, playbackPath, ifnull(locationWifiList,'') " +
	"FROM record_table WHERE recordType != 8 AND " +
	"(waveFormPath LIKE '%.wav' OR (ifnull(waveFormPath,'') = '' AND playbackPath LIKE '%.mp3')) " +
	"ORDER BY id"

// ListReadings returns every user recording on the pen. mode is "pull" (copy
// the database and read the copy, matching the Mac app) or "live" (query the
// pen's own sqlite3). An unknown mode falls back to pull.
func ListReadings(ctx context.Context, c *adb.Client, d Device, mode, timezone string) ([]Recording, error) {
	if mode == "live" {
		recs, err := listLive(ctx, c, d, timezone)
		if err == nil {
			return recs, nil
		}
		// Fall back to pulling the database: the pen's sqlite3 may be absent or
		// the vendor app may hold a write lock.
	}
	return listPull(ctx, c, d, timezone)
}

// listPull copies the database (plus -wal/-shm when present) and reads it
// locally with the pure-Go driver.
func listPull(ctx context.Context, c *adb.Client, d Device, timezone string) ([]Recording, error) {
	dir, err := os.MkdirTemp("", "e1ctl-db-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	local := filepath.Join(dir, "E1-DATA.db")
	res, err := c.Pull(ctx, d.Serial, "/userdata/databases/E1-DATA.db", local, 60*time.Second)
	if err != nil {
		return nil, fmt.Errorf("pulling the pen database: %w", err)
	}
	if !res.OK() {
		return nil, fmt.Errorf("pulling the pen database failed: %s", strings.TrimSpace(res.Err))
	}
	// The -wal/-shm side files carry the newest transactions when the pen uses
	// WAL. Pulling them is best-effort: a missing side file is normal.
	for _, suffix := range []string{"-wal", "-shm"} {
		_, _ = c.Pull(ctx, d.Serial, "/userdata/databases/E1-DATA.db"+suffix,
			local+suffix, 30*time.Second)
	}
	recs, err := readDatabase(ctx, local, d.SN, timezone)
	if err != nil {
		return nil, err
	}
	return recs, nil
}

// listLive asks the pen's own sqlite3 for JSON rows, avoiding a full database
// copy. The pen's sqlite3 is at /usr/bin/sqlite3 (notes/06 §6.2).
func listLive(ctx context.Context, c *adb.Client, d Device, timezone string) ([]Recording, error) {
	q := liveQuery()
	cmd := "/usr/bin/sqlite3 -readonly -json /userdata/databases/E1-DATA.db " + shellQuote(q)
	res, err := c.ShellTimeout(ctx, d.Serial, cmd, 60*time.Second)
	if err != nil {
		return nil, err
	}
	if !res.OK() {
		return nil, fmt.Errorf("live query failed: %s", strings.TrimSpace(res.Err))
	}
	rows := []liveRow{}
	if strings.TrimSpace(res.Out) != "" {
		if err := json.Unmarshal([]byte(res.Out), &rows); err != nil {
			return nil, fmt.Errorf("decoding live query output: %w", err)
		}
	}
	loc, err := LoadLocation(timezone)
	if err != nil {
		return nil, err
	}
	out := make([]Recording, 0, len(rows))
	for _, r := range rows {
		rec, ok := parseLiveRow(r, d.SN, loc)
		if !ok {
			continue
		}
		out = append(out, rec)
	}
	return out, nil
}

type liveRow struct {
	ID               int64  `json:"id"`
	RecordTypeName   string `json:"recordTypeName"`
	TitleName        string `json:"titleName"`
	CreateTime       string `json:"createTime"`
	AiTagData        string `json:"aiTagData"`
	WaveFormDuration int64  `json:"waveFormDuration"`
	WaveFormPath     string `json:"waveFormPath"`
	PlaybackPath     string `json:"playbackPath"`
	LocationWifiList string `json:"locationWifiList"`
}

func liveQuery() string {
	// Column aliases make the JSON keys predictable across sqlite3 builds.
	return "SELECT id, recordTypeName, titleName, createTime, aiTagData, " +
		"waveFormDuration, waveFormPath, ifnull(playbackPath,''), " +
		"ifnull(locationWifiList,'') AS locationWifiList " +
		"FROM record_table WHERE recordType != 8 AND " +
		"(waveFormPath LIKE '%.wav' OR (ifnull(waveFormPath,'') = '' AND playbackPath LIKE '%.mp3')) " +
		"ORDER BY id"
}

// LoadLocation resolves the timezone used to parse createTime, defaulting to
// Asia/Shanghai. When the zone name is unavailable it falls back to a fixed
// +08:00 offset so behaviour stays deterministic on a minimal host.
func LoadLocation(name string) (*time.Location, error) {
	if name == "" {
		name = "Asia/Shanghai"
	}
	loc, err := time.LoadLocation(name)
	if err == nil {
		return loc, nil
	}
	if name == "Asia/Shanghai" {
		return time.FixedZone("CST+08", 8*3600), nil
	}
	return nil, fmt.Errorf("unknown timezone %q: %w", name, err)
}

// readDatabase opens a copy of the pen's database read-only and runs the query.
func readDatabase(ctx context.Context, path, sn, timezone string) ([]Recording, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("opening the pen database: %w", err)
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, RecordingQuery)
	if err != nil {
		return nil, fmt.Errorf("querying the pen database: %w", err)
	}
	defer rows.Close()
	loc, err := LoadLocation(timezone)
	if err != nil {
		return nil, err
	}
	var out []Recording
	for rows.Next() {
		var (
			id, duration      int64
			typeName, title   string
			createTime, aiTag string
			wavPath, playback string
			wifi              string
		)
		if err := rows.Scan(&id, &typeName, &title, &createTime, &aiTag, &duration,
			&wavPath, &playback, &wifi); err != nil {
			return nil, fmt.Errorf("reading a recording row: %w", err)
		}
		wav, mp3 := primaryAudio(OnPen(wavPath), OnPen(playback))
		rec := Recording{
			RecordID: int(id),
			Type:     typeName,
			Title:    title,
			Created:  parseCreateTime(createTime, loc),
			Duration: int(duration),
			Marks:    ParseMarks(aiTag),
			WavPath:  wav,
			Mp3Path:  mp3,
			BSSIDs:   ParseWifiList(wifi),
		}
		rec.ID = RecordingID(sn, rec.WavPath)
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func parseLiveRow(r liveRow, sn string, loc *time.Location) (Recording, bool) {
	if r.WaveFormPath == "" && r.PlaybackPath == "" {
		return Recording{}, false
	}
	wav, mp3 := primaryAudio(OnPen(r.WaveFormPath), OnPen(r.PlaybackPath))
	rec := Recording{
		RecordID: int(r.ID),
		Type:     r.RecordTypeName,
		Title:    r.TitleName,
		Created:  parseCreateTime(r.CreateTime, loc),
		Duration: int(r.WaveFormDuration),
		Marks:    ParseMarks(r.AiTagData),
		WavPath:  wav,
		Mp3Path:  mp3,
		BSSIDs:   ParseWifiList(r.LocationWifiList),
	}
	rec.ID = RecordingID(sn, rec.WavPath)
	return rec, true
}

func parseCreateTime(s string, loc *time.Location) time.Time {
	t, err := time.ParseInLocation(CreateTimeFormat, strings.TrimSpace(s), loc)
	if err != nil {
		return time.Time{}
	}
	return t
}

// RecordingID is the stable identity of a recording, whichever channel found
// it first: e1:<sn>:<primaryPath>.
func RecordingID(sn, wavPath string) string {
	return "e1:" + sn + ":" + wavPath
}

// primaryAudio returns the file e1ctl treats as the recording itself, and the
// optional denoised copy beside it. Meetings and interviews keep a wav in
// waveFormPath and a denoised mp3 in playbackPath; a 备忘 (recordType 7) keeps
// only the denoised mp3, so that becomes the primary file and there is no
// second copy to fetch.
func primaryAudio(wav, playback string) (primary, mp3 string) {
	if wav == "" {
		return playback, ""
	}
	return wav, playback
}

// OnPen rewrites the pen's /sdcard/... paths to the mounted /mnt/sdcard/... so
// adb can read them.
func OnPen(p string) string {
	if strings.HasPrefix(p, "/sdcard/") {
		return "/mnt" + p
	}
	return p
}

// ParseMarks turns the aiTagData JSON array ("123s") into seconds.
func ParseMarks(s string) []int {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var items []string
	if err := json.Unmarshal([]byte(s), &items); err != nil {
		return nil
	}
	out := make([]int, 0, len(items))
	for _, it := range items {
		n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(it), "s"))
		if err == nil {
			out = append(out, n)
		}
	}
	return out
}

// ParseWifiList sorts ["aa:bb:cc:dd:ee:ff/-42", ...] by RSSI descending and
// returns lower-case BSSIDs.
func ParseWifiList(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var items []string
	if err := json.Unmarshal([]byte(s), &items); err != nil {
		return nil
	}
	type ap struct {
		bssid string
		rssi  int
	}
	aps := make([]ap, 0, len(items))
	for _, item := range items {
		parts := strings.Split(item, "/")
		if len(parts) != 2 {
			continue
		}
		rssi, err := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil {
			continue
		}
		aps = append(aps, ap{bssid: strings.ToLower(strings.TrimSpace(parts[0])), rssi: rssi})
	}
	// Insertion sort is plenty here: the list is a handful of APs.
	for i := 1; i < len(aps); i++ {
		for j := i; j > 0 && aps[j].rssi > aps[j-1].rssi; j-- {
			aps[j], aps[j-1] = aps[j-1], aps[j]
		}
	}
	out := make([]string, 0, len(aps))
	for _, a := range aps {
		out = append(out, a.bssid)
	}
	return out
}

// shellQuote single-quotes s for the device shell (no interpolation of
// database values: the query is a fixed string).
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
