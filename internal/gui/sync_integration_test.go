// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"e1ctl/internal/config"
)

// fakePenDevice creates a minimal fake device tree for the fake adb.
func fakePenDevice(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	p := "/mnt/sdcard/Recorder/20261110/170405.wav"
	full := filepath.Join(root, "device", p)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("RIFF....WAVEfake"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func embeddedTestEngine(t *testing.T) *Engine {
	t.Helper()
	root := fakePenDevice(t)
	t.Setenv("FAKEADB_ROOT", root)
	t.Setenv("FAKEADB_FIXTURE", filepath.Join("..", "..", "testdata", "golden"))
	t.Setenv("FAKEADB_SERIAL", "fake-e1-0001")
	cfg := config.Default()
	cfg.ADBPath = filepath.Join("..", "..", "testdata", "fakeadb", "fakeadb")
	cfg.StorePath = filepath.Join(t.TempDir(), "e1.db")
	cfg.AudioDir = t.TempDir()
	cfg.Server.Addr = freeAddr(t)
	e, err := Start(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Close() })
	return e
}

// TestEmbeddedEngineForwardsEvents pins review finding: the embedded engine
// must attach the worker sink so /v1/events carries sync progress.
func TestEmbeddedEngineForwardsEvents(t *testing.T) {
	e := embeddedTestEngine(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	rc, err := e.Client.Open(ctx, "/v1/events")
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()

	go func() { _, _ = e.Client.Post(ctx, "/v1/sync", map[string]any{"dry_run": true}) }()

	br := bufio.NewReader(rc)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("no event on /v1/events: %v", err)
		}
		if strings.HasPrefix(line, "data: ") {
			return
		}
	}
	t.Fatal("timed out waiting for an event")
}

func TestOnEventDoneIsTerminal(t *testing.T) {
	a := NewApp(nil, nil, config.Default())
	done := make(chan struct{}, 1)
	a.onEvent(Event{Kind: "done"}, done, "zh-CN")
	select {
	case <-done:
	default:
		t.Fatal("a done event should signal the sync loop")
	}
}

func TestOnEventPerFileFailedIsNotTerminal(t *testing.T) {
	a := NewApp(nil, nil, config.Default())
	done := make(chan struct{}, 1)
	a.onEvent(Event{Kind: "failed", Fields: map[string]any{"file": "a.wav"}}, done, "zh-CN")
	select {
	case <-done:
		t.Fatal("a per-file failure should not signal the sync loop")
	default:
	}
}
