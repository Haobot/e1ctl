// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"os"
	"os/exec"
	"path/filepath"

	"e1ctl/internal/app"
	"e1ctl/internal/config"
	e1sync "e1ctl/internal/sync"
)

// Engine owns the embedded e1ctl runtime: the adb client, the store and the
// sync worker. Every GUI action goes through it as a Go binding; no HTTP
// server or loopback port is involved.
type Engine struct {
	cfg config.Config
	a   *app.App
}

// resolveADB returns the adb binary the app should use: the configured path
// when it is set explicitly, otherwise the first one found on PATH or in the
// usual macOS install locations (Homebrew, the SDK, the Android Studio SDK).
func resolveADB(cfg config.Config) string {
	if cfg.ADBPath != "" && cfg.ADBPath != "adb" {
		return cfg.ADBPath
	}
	candidates := []string{"adb"}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates,
			"/opt/homebrew/bin/adb",
			"/usr/local/bin/adb",
			filepath.Join(home, "Library", "Android", "sdk", "platform-tools", "adb"),
		)
	}
	if sd := os.Getenv("ANDROID_HOME"); sd != "" {
		candidates = append(candidates, filepath.Join(sd, "platform-tools", "adb"))
	}
	for _, c := range candidates {
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
		if c != "adb" {
			if _, err := os.Stat(c); err == nil {
				return c
			}
		}
	}
	return "adb"
}

// startEngine loads the shared configuration (the CLI's config file, or the
// macOS defaults), locates adb, and opens the store and sync worker. sink, when
// non-nil, receives every sync progress event.
func startEngine(sink e1sync.Sink) (*Engine, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	cfg.ADBPath = resolveADB(cfg)
	// The GUI talks to the engine in-process; it does not open a listener.
	cfg.Server.Addr = ""
	a, err := app.New(cfg)
	if err != nil {
		return nil, err
	}
	if sink != nil {
		a.Worker.SetSink(sink)
	}
	return &Engine{cfg: cfg, a: a}, nil
}

// close releases the embedded store.
func (e *Engine) close() error {
	if e.a == nil {
		return nil
	}
	return e.a.Close()
}
