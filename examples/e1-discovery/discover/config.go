// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

// Command discover-arm64 is the pen-side mDNS browser and loopback backend for
// the e1-discovery example.
package main

import (
	"os"
	"time"
)

// config is the environment-driven configuration shared by both subcommands.
type config struct {
	Addr          string
	TokenFile     string
	Service       string
	Domain        string
	Interface     string
	BrowseTimeout time.Duration
}

func loadConfig() config {
	return config{
		Addr:          env("E1DISCOVERY_ADDR", "127.0.0.1:8768"),
		TokenFile:     env("E1DISCOVERY_TOKEN_FILE", "/userdata/e1discovery/token"),
		Service:       env("E1DISCOVERY_SERVICE", "_e1ctl._tcp"),
		Domain:        env("E1DISCOVERY_DOMAIN", "local."),
		Interface:     env("E1DISCOVERY_IFACE", "wlan0"),
		BrowseTimeout: envDuration("E1DISCOVERY_BROWSE_TIMEOUT", 1500*time.Millisecond),
	}
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}
