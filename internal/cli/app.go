// Package cli implements the e1ctl command tree.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package cli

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

// ExitError carries a specific process exit code.
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("exit %d", e.Code)
	}
	return e.Err.Error()
}

func (e *ExitError) Unwrap() error { return e.Err }

// UsageError is a command-line mistake (exit 2).
func UsageError(format string, args ...any) error {
	return &ExitError{Code: 2, Err: fmt.Errorf(format, args...)}
}

// OpError is an operational failure (exit 1).
func OpError(err error) error {
	if err == nil {
		return nil
	}
	return &ExitError{Code: 1, Err: err}
}

// App is the shared runtime behind every command.
type App struct {
	Config config.Config
	ADB    *adb.Client
	Store  *store.Store
	Worker *sync.Worker
	// Sink receives sync progress. The sync command replaces it with a
	// printing one; other commands leave the no-op default.
	Sink sync.Sink
	// SyncOnStart mirrors config.sync_on_start.
	SyncOnStart bool
}

// NewApp loads configuration, opens the store, and builds the adb client.
func NewApp(cfg config.Config) (*App, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	c := adb.New(cfg.ADBPath, cfg.ADBTimeout.Duration())
	st, err := store.Open(context.Background(), cfg.StorePath)
	if err != nil {
		return nil, fmt.Errorf("opening the store at %s: %w", cfg.StorePath, err)
	}
	sink := sync.Func(func(sync.Event) {})
	w := sync.NewWorker(c, st, sink)
	return &App{Config: cfg, ADB: c, Store: st, Worker: w, Sink: sink, SyncOnStart: cfg.SyncOnStart}, nil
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
