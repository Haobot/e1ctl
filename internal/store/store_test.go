// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(context.Background(), filepath.Join(t.TempDir(), "e1.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestRecordingAndHasJob(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	serial := "fake-e1-0001"
	wav := "/mnt/sdcard/Recorder/20261110/170405.wav"
	rec := Recording{
		ID: "e1:SG1234567890:" + wav, Serial: serial, WavPath: wav,
		Title: "会议", Type: "会议", Created: time.Date(2026, 11, 10, 17, 4, 5, 0, time.FixedZone("CST", 8*3600)),
		DurationSec: 612, LocalPath: "/tmp/e1/Music/E1录音/搜狗E1/2026-11/170405.wav",
		Status: StatusCopied,
	}
	if err := st.UpsertRecording(ctx, rec); err != nil {
		t.Fatal(err)
	}
	has, err := st.HasJob(ctx, serial, wav, BaseName(wav))
	if err != nil || !has {
		t.Fatalf("HasJob = %v (%v), want true", has, err)
	}
	// A different path with the same file name on the same pen is still the
	// same recording (the pen can rewrite a file after a clock reset).
	has, err = st.HasJob(ctx, serial, "/userdata/x/170405.wav", "170405.wav")
	if err != nil || !has {
		t.Fatalf("HasJob by base name = %v (%v), want true", has, err)
	}
	// Another pen's recording with the same file name is a different recording.
	has, err = st.HasJob(ctx, "other-serial", "/userdata/x/170405.wav", "170405.wav")
	if err != nil || has {
		t.Fatalf("HasJob across devices = %v (%v), want false", has, err)
	}
	got, ok, err := st.Recording(ctx, rec.ID)
	if err != nil || !ok {
		t.Fatalf("Recording = %v (%v)", ok, err)
	}
	if got.Title != rec.Title || got.DurationSec != 612 || got.Status != StatusCopied {
		t.Errorf("round trip = %+v", got)
	}
	if got.Created.IsZero() {
		t.Error("created lost in round trip")
	}
	list, err := st.ListRecordings(ctx, Filter{Serial: serial})
	if err != nil || len(list) != 1 {
		t.Fatalf("ListRecordings = %d (%v)", len(list), err)
	}
	if n := st.RecordingCount(time.Time{}); n != 1 {
		t.Errorf("RecordingCount = %d", n)
	}
}

func TestSets(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	serial := "fake-e1-0001"
	if err := st.AddSet(ctx, serial, SetHandled, "a.wav"); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSet(ctx, serial, SetHandled, "a.wav"); err != nil {
		t.Fatal(err)
	}
	n, err := st.CountSet(ctx, serial, SetHandled)
	if err != nil || n != 1 {
		t.Fatalf("handled count = %d (%v), want 1", n, err)
	}
	in, err := st.InSet(ctx, serial, SetHandled, "a.wav")
	if err != nil || !in {
		t.Fatalf("InSet = %v (%v)", in, err)
	}
	in, err = st.InSet(ctx, serial, SetBefore, "a.wav")
	if err != nil || in {
		t.Fatalf("InSet(before) = %v (%v), want false", in, err)
	}
	keys, err := st.SetKeys(ctx, serial, SetHandled)
	if err != nil || len(keys) != 1 || keys[0] != "a.wav" {
		t.Fatalf("SetKeys = %v (%v)", keys, err)
	}
	if err := st.RemoveSetKey(ctx, serial, SetHandled, "a.wav"); err != nil {
		t.Fatal(err)
	}
	n, _ = st.CountSet(ctx, serial, SetHandled)
	if n != 0 {
		t.Errorf("after remove count = %d", n)
	}
}

func TestJobs(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	id := "e1:sn:/mnt/sdcard/a.wav"
	if err := st.CreateJob(ctx, id, "sn"); err != nil {
		t.Fatal(err)
	}
	if err := st.FinishJob(ctx, id, JobDone, ""); err != nil {
		t.Fatal(err)
	}
	j, ok, err := st.Job(ctx, id)
	if err != nil || !ok {
		t.Fatalf("Job = %v (%v)", ok, err)
	}
	if j.State != JobDone || j.Finished == nil {
		t.Errorf("job = %+v", j)
	}
	if j.Device != "sn" {
		t.Errorf("job device = %q, want sn", j.Device)
	}
	jobs, err := st.ListJobs(ctx, 10)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("ListJobs = %d (%v)", len(jobs), err)
	}
	if jobs[0].Device != "sn" {
		t.Errorf("ListJobs device = %q, want sn", jobs[0].Device)
	}
}

func TestMigrationFromV1(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schema); err != nil {
		t.Fatalf("old schema: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO devices(serial, sn, name, first_seen, last_seen) VALUES('s1','sn1','n','x','y')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO jobs(id, state, error, created, updated) VALUES('j1','done','','x','y')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ table, name string }{
		{"jobs", "device"},
		{"devices", "transport"},
		{"devices", "addr"},
		{"devices", "model"},
		{"devices", "connected"},
	} {
		has, err := st.hasColumn(ctx, c.table, c.name)
		if err != nil || !has {
			t.Errorf("column %s.%s present = %v (%v)", c.table, c.name, has, err)
		}
	}
	if v, err := st.schemaVersion(ctx); err != nil || v != currentSchemaVersion {
		t.Errorf("schema version = %d (%v), want %d", v, err, currentSchemaVersion)
	}
	if _, err := st.DB().Exec(`INSERT INTO pens(sn, serial) VALUES('x','y')`); err != nil {
		t.Errorf("pens table missing after migration: %v", err)
	}
	j, ok, err := st.Job(ctx, "j1")
	if err != nil || !ok {
		t.Fatalf("old job = %v (%v)", ok, err)
	}
	if j.Device != "" {
		t.Errorf("old job device = %q, want empty", j.Device)
	}
	d, ok, err := st.GetDevice(ctx, "s1")
	if err != nil || !ok || d.SN != "sn1" || d.Transport != "" || d.Connected {
		t.Errorf("old device = %+v (%v, %v)", d, ok, err)
	}

	// Reopening is a no-op, not a second migration.
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st, err = Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer st.Close()
	if v, _ := st.schemaVersion(ctx); v != currentSchemaVersion {
		t.Errorf("schema version after reopen = %d", v)
	}
}

func TestPens(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	if err := st.UpsertPen(ctx, Pen{
		SN: "SN1", Serial: "192.0.2.10:5555", Name: "pen", Model: "E1",
		Transport: "network", Addr: "192.0.2.10:5555", LastSeen: time.Unix(1000, 0).UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertPen(ctx, Pen{
		SN: "SN1", Serial: "192.0.2.20:5555", Addr: "192.0.2.20:5555",
		Transport: "network", LastSeen: time.Unix(2000, 0).UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	pens, err := st.ListPens(ctx)
	if err != nil || len(pens) != 1 {
		t.Fatalf("ListPens = %d (%v)", len(pens), err)
	}
	if pens[0].Serial != "192.0.2.20:5555" {
		t.Errorf("pen = %+v", pens[0])
	}
	if err := st.DeletePen(ctx, "SN1"); err != nil {
		t.Fatal(err)
	}
	if pens, _ := st.ListPens(ctx); len(pens) != 0 {
		t.Errorf("after delete = %+v", pens)
	}
}

func TestFreshStoreIsCurrent(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	if v, err := st.schemaVersion(ctx); err != nil || v != currentSchemaVersion {
		t.Errorf("fresh schema version = %d (%v), want %d", v, err, currentSchemaVersion)
	}
	// The new columns round-trip.
	if err := st.UpsertDevice(ctx, Device{
		Serial: "n1", SN: "sn1", Name: "pen", Model: "E1",
		Transport: "network", Addr: "192.168.1.5:5555", Connected: true,
	}); err != nil {
		t.Fatal(err)
	}
	d, ok, err := st.GetDevice(ctx, "n1")
	if err != nil || !ok {
		t.Fatalf("GetDevice = %v (%v)", ok, err)
	}
	if d.Transport != "network" || d.Addr != "192.168.1.5:5555" || !d.Connected || d.Model != "E1" {
		t.Errorf("device = %+v", d)
	}
}

func TestMetaAndLastSync(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	if _, ok := st.LastSync(); ok {
		t.Error("LastSync should be empty")
	}
	when := time.Now().UTC().Truncate(time.Second)
	if err := st.SetLastSync(when); err != nil {
		t.Fatal(err)
	}
	got, ok := st.LastSync()
	if !ok || !got.Equal(when) {
		t.Errorf("LastSync = %v (%v), want %v", got, ok, when)
	}
	if err := st.SetMeta(ctx, "listed:fake", "x"); err != nil {
		t.Fatal(err)
	}
	v, ok, err := st.GetMeta(ctx, "listed:fake")
	if err != nil || !ok || v != "x" {
		t.Errorf("GetMeta = %q (%v, %v)", v, ok, err)
	}
}

func TestMaxCreated(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	serial := "fake-e1-0001"
	t1 := time.Date(2026, 11, 9, 9, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 11, 10, 17, 4, 5, 0, time.UTC)
	for i, ts := range []time.Time{t1, t2} {
		wav := "/mnt/sdcard/" + ts.Format("20060102") + "/a.wav"
		if err := st.UpsertRecording(ctx, Recording{
			ID: "e1:sn:" + wav, Serial: serial, WavPath: wav, Created: ts, Status: StatusCopied,
		}); err != nil {
			t.Fatal(err)
		}
		_ = i
	}
	max, ok, err := st.MaxCreated(ctx, serial)
	if err != nil || !ok || !max.Equal(t2) {
		t.Errorf("MaxCreated = %v (%v, %v), want %v", max, ok, err, t2)
	}
}

func TestInMemoryStore(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertDevice(ctx, Device{Serial: "s", SN: "sn", Name: "搜狗E1"}); err != nil {
		t.Fatal(err)
	}
	d, ok, err := st.GetDevice(ctx, "s")
	if err != nil || !ok || d.SN != "sn" {
		t.Errorf("device = %+v (%v, %v)", d, ok, err)
	}
}
