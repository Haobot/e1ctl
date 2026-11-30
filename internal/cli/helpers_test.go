// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"e1ctl/internal/config"
)

func TestServerURL(t *testing.T) {
	cases := map[string]string{
		"127.0.0.1:8787":  "http://127.0.0.1:8787",
		"127.0.0.1:8787/": "http://127.0.0.1:8787",
		"http://x:1":      "http://x:1",
		"https://x:1/":    "https://x:1",
	}
	for in, want := range cases {
		cfg := config.Default()
		cfg.Server.Addr = in
		if got := serverURL(cfg); got != want {
			t.Errorf("serverURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGetJSON(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"serial":"192.0.2.10:5555","sn":"SN1"}]`))
	}))
	defer srv.Close()

	cfg := config.Default()
	cfg.Server.Addr = srv.URL
	cfg.Server.AuthToken = "secret"
	var pens []struct {
		Serial string `json:"serial"`
		SN     string `json:"sn"`
	}
	if err := getJSON(context.Background(), cfg, "/v1/pens", &pens); err != nil {
		t.Fatal(err)
	}
	if len(pens) != 1 || pens[0].SN != "SN1" {
		t.Errorf("pens = %+v", pens)
	}
	if gotAuth != "Bearer secret" {
		t.Errorf("Authorization = %q", gotAuth)
	}
}

func TestGetJSONStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	cfg := config.Default()
	cfg.Server.Addr = srv.URL
	var dst any
	if err := getJSON(context.Background(), cfg, "/v1/pens", &dst); err == nil {
		t.Fatal("want an error for a non-200 response")
	}
}
