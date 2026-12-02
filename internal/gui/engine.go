// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"context"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"e1ctl/internal/app"
	"e1ctl/internal/config"
	"e1ctl/internal/mdns"
	"e1ctl/internal/pendisco"
	"e1ctl/internal/server"
	e1sync "e1ctl/internal/sync"
	"e1ctl/internal/version"
)

// logStore collects server and sync log lines for the Advanced panel.
type logStore struct {
	mu    sync.Mutex
	lines []string
}

func (l *logStore) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, strings.TrimRight(string(p), "\n"))
	if len(l.lines) > 200 {
		l.lines = l.lines[len(l.lines)-200:]
	}
	return len(p), nil
}

func (l *logStore) snapshot() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.lines...)
}

// listenAddr returns cfg.Server.Addr when it is free, else a free loopback
// port. It closes the probe listener, so a race is possible but unlikely.
func listenAddr(cfg config.Config) string {
	ln, err := net.Listen("tcp", cfg.Server.Addr)
	if err == nil {
		addr := ln.Addr().String()
		_ = ln.Close()
		return addr
	}
	ln, err = net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return cfg.Server.Addr
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

// Engine is the GUI's connection to e1ctl: either an already-running server it
// attached to, or one embedded in this process.
type Engine struct {
	Client *Client
	base   string
	app    *app.App
	server *server.Server
	cancel context.CancelFunc
	logs   *logStore
}

// Start probes cfg.Server.Addr. If a server answers, the GUI attaches to it;
// otherwise it starts the embedded engine and attaches to that.
func Start(ctx context.Context, cfg config.Config) (*Engine, error) {
	base := "http://" + cfg.Server.Addr
	c := NewClient(base, cfg.Server.AuthToken)
	probeCtx, probeCancel := context.WithTimeout(ctx, 2*time.Second)
	healthy := c.Health(probeCtx) == nil
	probeCancel()
	if healthy {
		return &Engine{Client: c, base: base}, nil
	}

	a, err := app.New(cfg)
	if err != nil {
		return nil, err
	}
	addr := listenAddr(cfg)
	if addr != cfg.Server.Addr {
		base = "http://" + addr
		c = NewClient(base, cfg.Server.AuthToken)
	}
	ls := &logStore{}
	logger := log.New(ls, "", 0)
	srv := server.New(cfg, a.ADB, a.Store, a.Worker, logger)
	srv.AttachSink(e1sync.Func(func(e e1sync.Event) {
		ls.Write([]byte(e.Kind + " " + e.Device))
	}))
	if cfg.Pen.Enabled {
		d := pendisco.NewDiscoverer(cfg, a.ADB, logger)
		d.SetStore(a.Store)
		srv.SetPenDiscoverer(d)
	}
	if cfg.MDNS.Enabled {
		srv.SetAdvertiser(mdns.NewAdvertiser(cfg, version.Version, logger))
	}

	runCtx, cancel := context.WithCancel(ctx)
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Run(runCtx, addr) }()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		hctx, hcancel := context.WithTimeout(runCtx, time.Second)
		up := c.Health(hctx) == nil
		hcancel()
		if up {
			e := &Engine{Client: c, base: base, app: a, server: srv, cancel: cancel, logs: ls}
			if cfg.SyncOnStart {
				go func() { _, _ = a.Worker.Run(runCtx, e1sync.ConfigOptions(cfg)) }()
			}
			return e, nil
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
	return &Engine{Client: c, base: base}, nil
}

// Embedded reports whether this process owns the engine.
func (e *Engine) Embedded() bool { return e.app != nil }

// BaseURL is the server the GUI is talking to.
func (e *Engine) BaseURL() string { return e.base }

// Logs returns the recent server and sync log lines.
func (e *Engine) Logs() []string {
	if e.logs == nil {
		return nil
	}
	return e.logs.snapshot()
}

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
