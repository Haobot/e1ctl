// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthGetPost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			w.Write([]byte(`{"ok":true}`))
		case "/v1/devices":
			if r.Method != http.MethodGet {
				t.Errorf("method = %s", r.Method)
			}
			w.Write([]byte(`[]`))
		case "/v1/sync":
			if r.Method != http.MethodPost {
				t.Errorf("method = %s", r.Method)
			}
			w.Write([]byte(`{"job":"sync-1","state":"running"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL, "")
	if err := c.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b, err := c.Get(context.Background(), "/v1/devices"); err != nil || string(b) != "[]" {
		t.Fatalf("get = %q, %v", b, err)
	}
	if _, err := c.Post(context.Background(), "/v1/sync", map[string]any{"dry_run": true}); err != nil {
		t.Fatal(err)
	}
}

func TestHealthFailsOnClosedServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close()
	c := NewClient(url, "")
	if err := c.Health(context.Background()); err == nil {
		t.Fatal("want an error")
	}
}

func TestOpenStreamsBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("data: one\n\ndata: two\n\n"))
	}))
	defer srv.Close()
	c := NewClient(srv.URL, "")
	rc, err := c.Open(context.Background(), "/v1/events")
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	body, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "data: one\n\ndata: two\n\n" {
		t.Fatalf("body = %q", body)
	}
}
