// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCollectHosts(t *testing.T) {
	var gotAuth string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		fmt.Fprint(w, `{"ok":true,"version":"0.2.0"}`)
	}))
	defer up.Close()
	upAddr := strings.TrimPrefix(up.URL, "http://")
	host, portStr, _ := net.SplitHostPort(upAddr)
	port, _ := strconv.Atoi(portStr)
	tokenFile := testTokenFile(t, "secret")

	oldBrowse := browseFn
	oldLocal := localNetworksFn
	defer func() {
		browseFn = oldBrowse
		localNetworksFn = oldLocal
	}()
	browseCalled := false
	browseFn = func(ctx context.Context, service, domain, iface string, timeout time.Duration) ([]Host, error) {
		browseCalled = true
		return []Host{{
			Instance: "living-room",
			Host:     "myhost.local.",
			Addrs:    []string{host, "10.9.9.9"},
			Port:     port,
			TXT:      map[string]string{"version": "0.2.0"},
		}}, nil
	}
	localNetworksFn = func(iface string) ([]*net.IPNet, bool) {
		_, n, err := net.ParseCIDR(host + "/32")
		if err != nil {
			t.Fatal(err)
		}
		return []*net.IPNet{n}, true
	}

	cfg := config{Service: "_e1ctl._tcp", Domain: "local.", Interface: "wlan0", TokenFile: tokenFile, BrowseTimeout: time.Second}
	resp := collectHosts(context.Background(), cfg)
	if !browseCalled {
		t.Fatal("browse was not called")
	}
	if !resp.WiFi.Up || len(resp.WiFi.Addrs) == 0 {
		t.Errorf("wifi = %+v", resp.WiFi)
	}
	if len(resp.Hosts) != 1 {
		t.Fatalf("hosts = %d", len(resp.Hosts))
	}
	h := resp.Hosts[0]
	if h.Addr != host {
		t.Errorf("addr = %q, want %q", h.Addr, host)
	}
	if h.Health == nil || !h.Health.OK || h.Health.Version != "0.2.0" {
		t.Errorf("health = %+v", h.Health)
	}
	if gotAuth != "Bearer secret" {
		t.Errorf("auth = %q", gotAuth)
	}
}

func TestCollectHostsWiFiDown(t *testing.T) {
	oldBrowse := browseFn
	oldLocal := localNetworksFn
	defer func() {
		browseFn = oldBrowse
		localNetworksFn = oldLocal
	}()
	browseCalled := false
	browseFn = func(ctx context.Context, service, domain, iface string, timeout time.Duration) ([]Host, error) {
		browseCalled = true
		return nil, nil
	}
	localNetworksFn = func(iface string) ([]*net.IPNet, bool) { return nil, false }

	cfg := config{Service: "_e1ctl._tcp", Domain: "local.", Interface: "wlan0", BrowseTimeout: time.Second}
	resp := collectHosts(context.Background(), cfg)
	if browseCalled {
		t.Error("browse should not be called when wifi is down")
	}
	if resp.WiFi.Up {
		t.Error("wifi.up = true")
	}
	if len(resp.Hosts) != 0 {
		t.Errorf("hosts = %v", resp.Hosts)
	}
}

func TestCollectHostsHealthError(t *testing.T) {
	oldBrowse := browseFn
	oldLocal := localNetworksFn
	defer func() {
		browseFn = oldBrowse
		localNetworksFn = oldLocal
	}()
	browseFn = func(ctx context.Context, service, domain, iface string, timeout time.Duration) ([]Host, error) {
		return []Host{{Instance: "x", Host: "x.local.", Addrs: []string{"192.0.2.99"}, Port: 8787}}, nil
	}
	localNetworksFn = func(iface string) ([]*net.IPNet, bool) {
		_, n, _ := net.ParseCIDR("192.0.2.0/24")
		return []*net.IPNet{n}, true
	}
	cfg := config{Service: "_e1ctl._tcp", Domain: "local.", Interface: "wlan0", TokenFile: "/nonexistent/token", BrowseTimeout: time.Second}
	resp := collectHosts(context.Background(), cfg)
	if len(resp.Hosts) != 1 {
		t.Fatalf("hosts = %d", len(resp.Hosts))
	}
	if resp.Hosts[0].Health == nil || resp.Hosts[0].Health.OK || resp.Hosts[0].Health.Error == "" {
		t.Errorf("health = %+v", resp.Hosts[0].Health)
	}
}
