// Package adb is a thin wrapper around the adb binary. It never builds shell
// strings by interpolation: device-supplied values travel as separate argv
// elements and are validated by the caller (internal/e1).
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package adb

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// ErrNotFound is returned when the adb binary cannot be located.
var ErrNotFound = errors.New("adb binary not found")

// Result is one adb invocation. Out has \r stripped, like the Mac app does.
type Result struct {
	Code int
	Out  string
	Err  string
}

// OK reports whether adb exited zero.
func (r Result) OK() bool { return r.Code == 0 }

// Client runs a specific adb binary with a default timeout.
type Client struct {
	Path    string
	Timeout time.Duration
}

// New returns a client for path (or "adb" on PATH).
func New(path string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	return &Client{Path: path, Timeout: timeout}
}

// CheckBinary verifies the adb binary exists and is runnable, returning an
// actionable error that names the distro package to install.
func (c *Client) CheckBinary() error {
	if c.Path == "" {
		return ErrNotFound
	}
	err := exec.Command(c.Path, "version").Run()
	if err == nil {
		return nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return nil // it ran; that is what matters
	}
	return fmt.Errorf("%w: %q (%v). Install it with your package manager: Debian/Ubuntu `apt install android-tools-adb`, Fedora `dnf install android-tools`, Arch `pacman -S android-tools`", ErrNotFound, c.Path, err)
}

// Run executes adb with args and the client's default timeout.
func (c *Client) Run(ctx context.Context, args ...string) (Result, error) {
	return c.RunTimeout(ctx, c.Timeout, args...)
}

// RunTimeout executes adb with an explicit timeout. ctx cancellation is
// honoured. On timeout the whole process group is killed, so an `adb shell`
// that left a command running on the pen cannot keep us waiting.
func (c *Client) RunTimeout(ctx context.Context, timeout time.Duration, args ...string) (Result, error) {
	if err := c.CheckBinary(); err != nil {
		return Result{Code: -1, Err: err.Error()}, err
	}
	cmd := exec.Command(c.Path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Start(); err != nil {
		return Result{Code: -1, Err: err.Error()}, fmt.Errorf("running adb %s: %w", strings.Join(args, " "), err)
	}
	kill := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		select {
		case <-ctx.Done():
			killProcessGroup(cmd)
		case <-kill:
		}
	}()
	go func() { done <- cmd.Wait() }()

	var timer <-chan time.Time
	if timeout > 0 {
		t := time.NewTimer(timeout)
		defer t.Stop()
		timer = t.C
	}
	var waitErr error
	timedOut := false
	select {
	case <-timer:
		timedOut = true
		killProcessGroup(cmd)
		waitErr = <-done
	case waitErr = <-done:
	}
	close(kill)

	res := Result{
		Out:  strings.ReplaceAll(out.String(), "\r", ""),
		Err:  strings.ReplaceAll(errBuf.String(), "\r", ""),
		Code: -1,
	}
	if timedOut {
		return res, fmt.Errorf("adb %s timed out after %s", strings.Join(args, " "), timeout)
	}
	if waitErr == nil {
		res.Code = 0
		return res, nil
	}
	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) {
		res.Code = exitErr.ExitCode()
		return res, nil
	}
	// Cancelled from the outside (SIGINT): report the context.
	if ctx.Err() != nil {
		return res, ctx.Err()
	}
	return res, waitErr
}

func killProcessGroup(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	_ = cmd.Process.Kill()
}

// StartServer runs `adb start-server`, which is idempotent.
func (c *Client) StartServer(ctx context.Context) error {
	_, err := c.RunTimeout(ctx, 30*time.Second, "start-server")
	return err
}

// Devices parses `adb devices` and returns serials in state "device".
func (c *Client) Devices(ctx context.Context) ([]string, error) {
	res, err := c.RunTimeout(ctx, 20*time.Second, "devices")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, line := range strings.Split(res.Out, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "*") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) >= 2 && parts[1] == "device" {
			out = append(out, parts[0])
		}
	}
	return out, nil
}

// Connect runs `adb connect addr` and returns nil on success or when the
// device was already connected. `adb connect` is asynchronous: it returns
// before the device is usable, so callers that need a ready device should
// follow with WaitDevice.
func (c *Client) Connect(ctx context.Context, addr string) (Result, error) {
	res, err := c.RunTimeout(ctx, 30*time.Second, "connect", addr)
	if err != nil {
		return res, fmt.Errorf("adb connect %s: %w", addr, err)
	}
	msg := strings.ToLower(strings.TrimSpace(res.Out))
	switch {
	case strings.Contains(msg, "already connected"):
		return res, nil
	case res.Code != 0 || strings.Contains(msg, "failed") || strings.Contains(msg, "unable") || strings.Contains(msg, "cannot connect"):
		return res, fmt.Errorf("adb connect %s: %s", addr, strings.TrimSpace(res.Out))
	}
	return res, nil
}

// Disconnect runs `adb disconnect`, for one addr or for all when addr is empty.
func (c *Client) Disconnect(ctx context.Context, addr string) (Result, error) {
	args := []string{"disconnect"}
	if addr != "" {
		args = append(args, addr)
	}
	return c.RunTimeout(ctx, 15*time.Second, args...)
}

// WaitDevice polls `adb devices` until serial is in state "device" or the
// timeout expires. It exists because `adb connect` returns before the device
// is ready.
func (c *Client) WaitDevice(ctx context.Context, serial string, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for {
		serials, err := c.Devices(ctx)
		if err == nil {
			for _, s := range serials {
				if s == serial {
					return nil
				}
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("device %s did not come online within %s", serial, timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// Shell runs one shell command on the device. The command is a single argv
// element (adb joins its own argv with spaces), so no host-side quoting is
// involved.
func (c *Client) Shell(ctx context.Context, serial, command string) (Result, error) {
	return c.Run(ctx, "-s", serial, "shell", command)
}

// ShellTimeout is Shell with an explicit timeout.
func (c *Client) ShellTimeout(ctx context.Context, serial, command string, timeout time.Duration) (Result, error) {
	return c.RunTimeout(ctx, timeout, "-s", serial, "shell", command)
}

// Pull copies a remote path to a local file.
func (c *Client) Pull(ctx context.Context, serial, remote, local string, timeout time.Duration) (Result, error) {
	return c.RunTimeout(ctx, timeout, "-s", serial, "pull", remote, local)
}

// Push copies a local file to the device.
func (c *Client) Push(ctx context.Context, serial, local, remote string, timeout time.Duration) (Result, error) {
	return c.RunTimeout(ctx, timeout, "-s", serial, "push", local, remote)
}
