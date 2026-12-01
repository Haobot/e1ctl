// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"e1ctl/internal/store"
)

func TestFetchSnapshot(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/devices":
			w.Write([]byte(`[{"serial":"fake-e1-0001","sn":"SG1234567890","model":"RK3308","clock":"synced","battery":87,"charging":true,"freeBytes":1234567890}]`))
		case "/v1/pens":
			w.Write([]byte(`[{"serial":"fake-e1-0001","sn":"SG1234567890","name":"搜狗E1","transport":"usb","reachable":true}]`))
		case "/v1/jobs":
			// store.Job has no JSON tags, so its keys are capitalised.
			w.Write([]byte(`[{"ID":"sync-1","State":"done","Created":"2026-12-02T00:00:00Z","Updated":"2026-12-02T00:01:00Z"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	snap, err := FetchSnapshot(context.Background(), NewClient(srv.URL, ""))
	if err != nil {
		t.Fatal(err)
	}
	if snap.Device == nil || snap.Device.SN != "SG1234567890" {
		t.Fatalf("device = %+v", snap.Device)
	}
	if len(snap.Pens) != 1 {
		t.Fatalf("pens = %d, want 1", len(snap.Pens))
	}
	if len(snap.Jobs) != 1 || snap.Jobs[0].State != store.JobDone {
		t.Fatalf("jobs = %+v", snap.Jobs)
	}
	if snap.LastSync.IsZero() {
		t.Fatal("LastSync was not taken from the newest job")
	}
}

func TestFetchSnapshotServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no pen", http.StatusBadGateway)
	}))
	defer srv.Close()
	if _, err := FetchSnapshot(context.Background(), NewClient(srv.URL, "")); err == nil {
		t.Fatal("want an error when the server is unhealthy")
	}
}
