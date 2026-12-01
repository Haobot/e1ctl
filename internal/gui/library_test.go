// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func seedEntries() []Entry {
	return []Entry{
		{ID: "1", Title: "会议记录", State: "copied", LocalPath: "/home/x/1.wav", Created: time.Now(), DurationSec: 754},
		{ID: "2", Title: "采访", State: "on-pen", Created: time.Now(), DurationSec: 60},
		{ID: "3", Title: "失败录音", State: "failed", Created: time.Now()},
		{ID: "4", Title: "灵感", State: "recording", Created: time.Now()},
	}
}

func TestFilterRows(t *testing.T) {
	entries := seedEntries()
	if got := FilterRows(entries, "copied", ""); len(got) != 1 || got[0].ID != "1" {
		t.Errorf("copied = %+v", got)
	}
	if got := FilterRows(entries, "failed", ""); len(got) != 1 || got[0].ID != "3" {
		t.Errorf("failed = %+v", got)
	}
	if got := FilterRows(entries, "on-pen", ""); len(got) != 1 || got[0].ID != "2" {
		t.Errorf("on-pen = %+v", got)
	}
	if got := FilterRows(entries, "all", "会议"); len(got) != 1 || got[0].ID != "1" {
		t.Errorf("query = %+v", got)
	}
	if got := FilterRows(entries, "all", ""); len(got) != 4 {
		t.Errorf("all = %d, want 4", len(got))
	}
}

func TestFetchLibrary(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/library" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`[{"id":"1","title":"会议记录","state":"copied","localPath":"/home/x/1.wav","created":"2026-12-02T00:00:00Z","durationSec":754,"status":"copied"}]`))
	}))
	defer srv.Close()
	entries, err := FetchLibrary(context.Background(), NewClient(srv.URL, ""))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].ID != "1" || entries[0].State != "copied" {
		t.Fatalf("entries = %+v", entries)
	}
}
