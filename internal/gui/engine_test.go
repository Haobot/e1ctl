// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"e1ctl/internal/config"
)

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	return addr
}

func TestStartAttachesToHealthyServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.Write([]byte(`{"ok":true}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	cfg := config.Default()
	cfg.Server.Addr = strings.TrimPrefix(srv.URL, "http://")
	e, err := Start(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if e.Embedded() {
		t.Fatal("want attach mode")
	}
	if err := e.Client.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestStartEmbeddedWhenNoServer(t *testing.T) {
	cfg := config.Default()
	cfg.StorePath = filepath.Join(t.TempDir(), "e1.db")
	cfg.Server.Addr = freeAddr(t)
	e, err := Start(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if !e.Embedded() {
		t.Fatal("want embedded mode")
	}
	if err := e.Client.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestStartFallsBackWhenPortTaken(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	cfg := config.Default()
	cfg.StorePath = filepath.Join(t.TempDir(), "e1.db")
	cfg.Server.Addr = ln.Addr().String()

	e, err := Start(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if e.BaseURL() == "http://"+cfg.Server.Addr {
		t.Fatalf("expected a fallback port, got %s", e.BaseURL())
	}
	if err := e.Client.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
}
