// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"context"
	"io"
	"log"
	"time"

	"e1ctl/internal/app"
	"e1ctl/internal/config"
	"e1ctl/internal/server"
)

// Engine is the GUI's connection to e1ctl: either an already-running server it
// attached to, or one embedded in this process.
type Engine struct {
	Client *Client
	app    *app.App
	cancel context.CancelFunc
}

// Start probes cfg.Server.Addr. If a server answers, the GUI attaches to it;
// otherwise it starts the embedded engine and attaches to that.
func Start(ctx context.Context, cfg config.Config) (*Engine, error) {
	c := NewClient("http://"+cfg.Server.Addr, cfg.Server.AuthToken)
	if err := c.Health(ctx); err == nil {
		return &Engine{Client: c}, nil
	}

	a, err := app.New(cfg)
	if err != nil {
		return nil, err
	}
	srv := server.New(cfg, a.ADB, a.Store, a.Worker, log.New(io.Discard, "", 0))
	runCtx, cancel := context.WithCancel(ctx)
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Run(runCtx, cfg.Server.Addr) }()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if err := c.Health(runCtx); err == nil {
			return &Engine{Client: c, app: a, cancel: cancel}, nil
		}
		select {
		case err := <-errCh:
			cancel()
			return nil, err
		case <-time.After(50 * time.Millisecond):
		}
	}
	cancel()
	if err := <-errCh; err != nil {
		return nil, err
	}
	return nil, context.DeadlineExceeded
}

// StartRemote attaches to a specific server URL and does not start the
// embedded engine if it is unreachable.
func StartRemote(ctx context.Context, base, token string) (*Engine, error) {
	c := NewClient(base, token)
	if err := c.Health(ctx); err != nil {
		return nil, err
	}
	return &Engine{Client: c}, nil
}

// Embedded reports whether this process owns the engine.
func (e *Engine) Embedded() bool { return e.app != nil }

// Close stops the embedded engine if there is one.
func (e *Engine) Close() error {
	if e.cancel != nil {
		e.cancel()
	}
	if e.app != nil {
		return e.app.Close()
	}
	return nil
}
