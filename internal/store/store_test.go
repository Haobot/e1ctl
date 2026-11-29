// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package store

import (
	"context"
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
		DurationSec: 612, LocalPath: "/home/david/Music/E1录音/搜狗E1/2026-11/170405.wav",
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
	if err := st.CreateJob(ctx, id); err != nil {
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
	jobs, err := st.ListJobs(ctx, 10)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("ListJobs = %d (%v)", len(jobs), err)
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
