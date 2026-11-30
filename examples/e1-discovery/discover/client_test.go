// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testTokenFile(t *testing.T, token string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(p, []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestClientHealthSyncJob(t *testing.T) {
	tokenFile := testTokenFile(t, "secret")
	var auth string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/healthz":
			fmt.Fprint(w, `{"ok":true,"version":"0.2.0"}`)
		case "/v1/sync":
			if r.Method != http.MethodPost {
				t.Errorf("sync method = %s", r.Method)
			}
			w.WriteHeader(http.StatusAccepted)
			fmt.Fprint(w, `{"job":"sync-1","state":"running"}`)
		case "/v1/jobs/sync-1":
			fmt.Fprint(w, `{"id":"sync-1","state":"done"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer up.Close()

	c := newClient(strings.TrimPrefix(up.URL, "http://"), tokenFile, 2*time.Second)
	ctx := context.Background()
	health, err := c.Health(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if health["ok"] != true || health["version"] != "0.2.0" {
		t.Errorf("health = %v", health)
	}
	if auth != "Bearer secret" {
		t.Errorf("Authorization = %q", auth)
	}
	data, err := c.Sync(ctx, []byte(`{"min_duration_sec":10}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"sync-1"`) {
		t.Errorf("sync = %s", data)
	}
	data, err = c.Job(ctx, "sync-1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"done"`) {
		t.Errorf("job = %s", data)
	}
}

func TestClientTokenMissing(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{}`)
	}))
	defer up.Close()
	c := newClient(strings.TrimPrefix(up.URL, "http://"), filepath.Join(t.TempDir(), "absent"), time.Second)
	if _, err := c.Health(context.Background()); err == nil {
		t.Fatal("want an error when the token file is missing")
	}
}

func TestClientSyncErrorStatus(t *testing.T) {
	tokenFile := testTokenFile(t, "secret")
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":"a valid bearer token is required"}`)
	}))
	defer up.Close()
	c := newClient(strings.TrimPrefix(up.URL, "http://"), tokenFile, time.Second)
	_, err := c.Sync(context.Background(), nil)
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err = %v", err)
	}
}
