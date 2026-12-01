// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"e1ctl/internal/config"
	"e1ctl/internal/store"
)

func TestLibraryEndpoint(t *testing.T) {
	cfg := config.Default()
	s, st := testServer(t, cfg)
	ctx := context.Background()
	now := time.Now().UTC().Add(-time.Minute)
	if err := st.UpsertRecording(ctx, store.Recording{
		ID: "e1:fake-e1-0001:/mnt/sdcard/1.wav", Serial: "fake-e1-0001",
		Title: "Copied", WavPath: "/mnt/sdcard/1.wav", Created: now,
		DurationSec: 12, Size: 100, Status: store.StatusCopied,
		LocalPath: "/home/x/Music/1.wav",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertRecording(ctx, store.Recording{
		ID: "e1:fake-e1-0001:/mnt/sdcard/2.wav", Serial: "fake-e1-0001",
		Title: "On pen", WavPath: "/mnt/sdcard/2.wav", Created: now,
		Status: store.StatusPending,
	}); err != nil {
		t.Fatal(err)
	}

	h := s.Handler()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/library"))
	if rr.Code != http.StatusOK {
		t.Fatalf("library = %d: %s", rr.Code, rr.Body.String())
	}
	var got []libraryEntry
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].Title != "Copied" || got[0].State != "copied" || got[0].LocalPath == "" {
		t.Errorf("first = %+v", got[0])
	}
	if got[1].Title != "On pen" || got[1].State != "on-pen" {
		t.Errorf("second = %+v", got[1])
	}
}

func TestLibraryFilters(t *testing.T) {
	cfg := config.Default()
	s, st := testServer(t, cfg)
	ctx := context.Background()
	for i, title := range []string{"a", "b", "c"} {
		if err := st.UpsertRecording(ctx, store.Recording{
			ID: "e1:fake-e1-0001:/mnt/sdcard/" + title + ".wav", Serial: "fake-e1-0001",
			Title: title, WavPath: "/mnt/sdcard/" + title + ".wav",
			Created: time.Now().UTC().Add(time.Duration(i) * time.Minute),
		}); err != nil {
			t.Fatal(err)
		}
	}
	h := s.Handler()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/library?limit=2"))
	if rr.Code != http.StatusOK {
		t.Fatalf("library = %d: %s", rr.Code, rr.Body.String())
	}
	var got []libraryEntry
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
}

func TestLibraryBadSince(t *testing.T) {
	cfg := config.Default()
	s, _ := testServer(t, cfg)
	h := s.Handler()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/library?since=not-a-time"))
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("since = %d, want 400", rr.Code)
	}
}

func TestLibraryLimit(t *testing.T) {
	cfg := config.Default()
	s, st := testServer(t, cfg)
	ctx := context.Background()
	for i, title := range []string{"a", "b", "c"} {
		if err := st.UpsertRecording(ctx, store.Recording{
			ID: "e1:fake-e1-0001:/mnt/sdcard/" + title + ".wav", Serial: "fake-e1-0001",
			Title: title, WavPath: "/mnt/sdcard/" + title + ".wav",
			Created: time.Now().UTC().Add(time.Duration(i) * time.Minute),
		}); err != nil {
			t.Fatal(err)
		}
	}
	h := s.Handler()
	for _, q := range []string{"limit=0", "limit=-1"} {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/library?"+q))
		if rr.Code != http.StatusOK {
			t.Fatalf("%s = %d: %s", q, rr.Code, rr.Body.String())
		}
		var got []libraryEntry
		if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if len(got) != 3 {
			t.Errorf("%s len = %d, want 3", q, len(got))
		}
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/library?limit=abc"))
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("limit=abc = %d, want 400", rr.Code)
	}
}
