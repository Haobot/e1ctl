// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package app

import (
	"os"
	"path/filepath"
	"testing"

	"e1ctl/internal/config"
)

func TestNewOpensAndClosesStore(t *testing.T) {
	cfg := config.Default()
	cfg.StorePath = filepath.Join(t.TempDir(), "e1.db")
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if a.Store == nil {
		t.Fatal("Store is nil")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestNewRejectsInvalidConfig(t *testing.T) {
	cfg := config.Default()
	cfg.DBMode = "bogus"
	if _, err := New(cfg); err == nil {
		t.Fatal("want an error for an invalid db_mode")
	}
}

func TestNewStoreDirError(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.StorePath = filepath.Join(blocker, "e1.db")
	if _, err := New(cfg); err == nil {
		t.Fatal("want an error when the store directory cannot be created")
	}
}
