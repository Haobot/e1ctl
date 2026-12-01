// Package app is the shared runtime behind the CLI and the GUI.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"e1ctl/internal/adb"
	"e1ctl/internal/config"
	"e1ctl/internal/store"
	"e1ctl/internal/sync"
)

// App is the shared runtime behind every front end.
type App struct {
	Config config.Config
	ADB    *adb.Client
	Store  *store.Store
	Worker *sync.Worker
	// SyncOnStart mirrors config.sync_on_start.
	SyncOnStart bool
}

// New loads configuration, opens the store, and builds the adb client.
func New(cfg config.Config) (*App, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	c := adb.New(cfg.ADBPath, cfg.ADBTimeout.Duration())
	st, err := store.Open(context.Background(), cfg.StorePath)
	if err != nil {
		return nil, fmt.Errorf("opening the store at %s: %w", cfg.StorePath, err)
	}
	w := sync.NewWorker(c, st, nil)
	return &App{Config: cfg, ADB: c, Store: st, Worker: w, SyncOnStart: cfg.SyncOnStart}, nil
}

// Close releases the store.
func (a *App) Close() error {
	if a.Store == nil {
		return nil
	}
	return a.Store.Close()
}

// Ctx returns a context cancelled on SIGINT/SIGTERM, so a long pull can be
// interrupted cleanly.
func Ctx() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}
