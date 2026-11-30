// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestBuildTXT(t *testing.T) {
	got := buildTXT("SG123", "E1", 5555, "e1pen", "0.2.0")
	want := []string{"serial=SG123", "model=E1", "adb=5555", "name=e1pen", "version=0.2.0"}
	if len(got) != len(want) {
		t.Fatalf("TXT = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("TXT[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestAllowTCPGuard(t *testing.T) {
	if err := allowTCPGuard(adbState{}); err != nil {
		t.Errorf("idle state refused: %v", err)
	}
	if err := allowTCPGuard(adbState{tcpListen: true}); err != nil {
		t.Errorf("already listening refused: %v", err)
	}
	// A mounted but idle USB function can be unmounted (the boot hook runs
	// before a cable is plugged in).
	if err := allowTCPGuard(adbState{usbFunction: true}); err != nil {
		t.Errorf("idle USB function refused: %v", err)
	}
	if err := allowTCPGuard(adbState{usbFunction: true, usbAttached: true}); !errors.Is(err, errUSBADBActive) {
		t.Errorf("attached USB guard = %v, want errUSBADBActive", err)
	}
}

func TestUDCAttached(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "state")
	old := udcStateGlob
	udcStateGlob = filepath.Join(dir, "*")
	defer func() { udcStateGlob = old }()

	if err := os.WriteFile(state, []byte("not attached\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if udcAttached() {
		t.Error("not attached should not count as attached")
	}
	if err := os.WriteFile(state, []byte("configured\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !udcAttached() {
		t.Error("configured should count as attached")
	}
}

func TestTCPListening(t *testing.T) {
	path := filepath.Join(t.TempDir(), "net-tcp")
	body := `  sl  local_address rem_address   st
   0: 00000000:15B3 00000000:0000 0A
   1: 0100007F:1FB2 00000000:0000 0A
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	old := procNetTCPPath
	procNetTCPPath = path
	defer func() { procNetTCPPath = old }()

	if !tcpListening(5555) {
		t.Error("5555 should be listening")
	}
	if tcpListening(5556) {
		t.Error("5556 should not be listening")
	}
}

func TestReadSerial(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cmdline")
	if err := os.WriteFile(path, []byte("console=ttyS0 androidboot.serialno=SG9999 root=/dev/mmcblk0p5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := procCmdlinePath
	procCmdlinePath = path
	defer func() { procCmdlinePath = old }()

	if got := readSerial(); got != "SG9999" {
		t.Errorf("readSerial = %q, want SG9999", got)
	}
}

func TestReadModel(t *testing.T) {
	if got := readModel(); got == "" {
		t.Error("readModel should never be empty")
	}
}

func TestBatteryCritical(t *testing.T) {
	dir := t.TempDir()
	capPath := filepath.Join(dir, "capacity")
	statusPath := filepath.Join(dir, "status")
	oldCap, oldStatus := batteryCapacityPath, batteryStatusPath
	batteryCapacityPath, batteryStatusPath = capPath, statusPath
	defer func() { batteryCapacityPath, batteryStatusPath = oldCap, oldStatus }()

	write := func(capacity, status string) {
		if err := os.WriteFile(capPath, []byte(capacity), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(statusPath, []byte(status), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("5\n", "Discharging\n")
	if !batteryCritical() {
		t.Error("low and discharging should be critical")
	}
	write("5\n", "Charging\n")
	if batteryCritical() {
		t.Error("charging should not be critical")
	}
	write("50\n", "Discharging\n")
	if batteryCritical() {
		t.Error("50% should not be critical")
	}
	write("bad", "Discharging\n")
	if batteryCritical() {
		t.Error("an unreadable battery should not be critical")
	}
}

func TestEnsureADBTCPAlreadyListening(t *testing.T) {
	oldState, oldRun := readADBStateFn, runCommandFn
	defer func() { readADBStateFn, runCommandFn = oldState, oldRun }()

	readADBStateFn = func(int) adbState { return adbState{tcpListen: true} }
	called := false
	runCommandFn = func(context.Context, string, ...string) (string, error) {
		called = true
		return "", nil
	}
	if err := ensureADBTCP(context.Background(), 5555, runCommandFn); err != nil {
		t.Fatalf("ensureADBTCP = %v", err)
	}
	if called {
		t.Error("the shell must not run when adbd already listens")
	}
}

func TestEnsureADBTCPRefusesUSB(t *testing.T) {
	oldState, oldRun := readADBStateFn, runCommandFn
	defer func() { readADBStateFn, runCommandFn = oldState, oldRun }()

	readADBStateFn = func(int) adbState { return adbState{usbFunction: true, usbAttached: true} }
	called := false
	runCommandFn = func(context.Context, string, ...string) (string, error) {
		called = true
		return "", nil
	}
	err := ensureADBTCP(context.Background(), 5555, runCommandFn)
	if !errors.Is(err, errUSBADBActive) {
		t.Fatalf("ensureADBTCP = %v, want errUSBADBActive", err)
	}
	if called {
		t.Error("the shell must not run while USB adb is active")
	}
}

func TestEnsureADBTCPStarts(t *testing.T) {
	oldState, oldRun := readADBStateFn, runCommandFn
	defer func() { readADBStateFn, runCommandFn = oldState, oldRun }()

	var calls int32
	readADBStateFn = func(int) adbState {
		return adbState{tcpListen: atomic.AddInt32(&calls, 1) > 1}
	}
	var script string
	runCommandFn = func(_ context.Context, name string, args ...string) (string, error) {
		script = strings.Join(append([]string{name}, args...), " ")
		return "", nil
	}
	if err := ensureADBTCP(context.Background(), 5555, runCommandFn); err != nil {
		t.Fatalf("ensureADBTCP = %v", err)
	}
	for _, want := range []string{"umount /dev/usb-ffs/adb", "start-stop-daemon", "/usr/bin/adbd"} {
		if !strings.Contains(script, want) {
			t.Errorf("script %q lacks %q", script, want)
		}
	}
}

func TestSanitizeInstance(t *testing.T) {
	if got := sanitizeInstance("my pen.local"); got != "my-pen-local" {
		t.Errorf("sanitizeInstance = %q", got)
	}
}

func TestAdvertiseCmdProbeOnlyRefusesUSB(t *testing.T) {
	oldState, oldRun := readADBStateFn, runCommandFn
	defer func() { readADBStateFn, runCommandFn = oldState, oldRun }()

	// A serial is required; point the probe at a temp cmdline.
	cmdline := filepath.Join(t.TempDir(), "cmdline")
	if err := os.WriteFile(cmdline, []byte("androidboot.serialno=SG1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldCmdline := procCmdlinePath
	procCmdlinePath = cmdline
	defer func() { procCmdlinePath = oldCmdline }()

	readADBStateFn = func(int) adbState { return adbState{usbFunction: true, usbAttached: true} }
	runCommandFn = func(context.Context, string, ...string) (string, error) { return "", nil }
	if code := advertiseCmd([]string{"-probe-only"}); code == 0 {
		t.Error("probe-only should fail while USB adb is active")
	}
}
