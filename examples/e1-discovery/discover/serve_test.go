// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestHandleSyncAndJob(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/sync":
			w.WriteHeader(http.StatusAccepted)
			fmt.Fprint(w, `{"job":"sync-1","state":"running"}`)
		case "/v1/jobs/sync-1":
			fmt.Fprint(w, `{"id":"sync-1","state":"done"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer up.Close()
	upAddr := strings.TrimPrefix(up.URL, "http://")
	host, portStr, _ := net.SplitHostPort(upAddr)
	port, _ := strconv.Atoi(portStr)

	s := newServer(config{TokenFile: testTokenFile(t, "secret")})
	s.lastHosts = []hostJSON{{Instance: "living-room", Addr: host, Port: port}}

	req := httptest.NewRequest(http.MethodPost, "/sync", strings.NewReader(`{"index":0,"min_duration_sec":10}`))
	rec := httptest.NewRecorder()
	s.handleSync(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("sync = %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"sync-1"`) {
		t.Errorf("sync body = %s", rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/jobs/sync-1", nil)
	rec = httptest.NewRecorder()
	s.handleJob(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("job = %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"done"`) {
		t.Errorf("job body = %s", rec.Body.String())
	}
}

func TestHandleSyncBadIndex(t *testing.T) {
	s := newServer(config{TokenFile: testTokenFile(t, "secret")})
	req := httptest.NewRequest(http.MethodPost, "/sync", strings.NewReader(`{"index":3}`))
	rec := httptest.NewRecorder()
	s.handleSync(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("sync = %d, want 400", rec.Code)
	}
}

func TestHandleSyncByAddr(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		fmt.Fprint(w, `{"job":"sync-2"}`)
	}))
	defer up.Close()
	s := newServer(config{TokenFile: testTokenFile(t, "secret")})
	req := httptest.NewRequest(http.MethodPost, "/sync", strings.NewReader(`{"addr":"`+strings.TrimPrefix(up.URL, "http://")+`"}`))
	rec := httptest.NewRecorder()
	s.handleSync(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("sync = %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandleJobUnknown(t *testing.T) {
	s := newServer(config{})
	req := httptest.NewRequest(http.MethodGet, "/jobs/nope", nil)
	rec := httptest.NewRecorder()
	s.handleJob(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("job = %d, want 404", rec.Code)
	}
}

func TestHandleHealth(t *testing.T) {
	s := newServer(config{})
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	s.handleHealth(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("health = %d", rec.Code)
	}
}

func TestForwardBody(t *testing.T) {
	for _, tc := range []struct {
		minDur int
		dry    bool
		device string
		want   string
	}{
		{0, false, "", `{}`},
		{10, false, "", `{"min_duration_sec":10}`},
		{0, true, "", `{"dry_run":true}`},
		{0, false, "serial", `{"device":"serial"}`},
	} {
		got, err := forwardBody(tc.minDur, tc.dry, tc.device)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != tc.want {
			t.Errorf("forwardBody(%d,%v,%q) = %s, want %s", tc.minDur, tc.dry, tc.device, got, tc.want)
		}
	}
}
