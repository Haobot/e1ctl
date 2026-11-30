// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package adb

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// fakeBinary writes a shell script that answers `devices`.
func fakeBinary(t *testing.T, script string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "adb")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCheckBinaryMissing(t *testing.T) {
	c := New(filepath.Join(t.TempDir(), "nope"), time.Second)
	if err := c.CheckBinary(); err == nil {
		t.Fatal("want an error for a missing adb")
	}
}

func TestCheckBinaryActionableMessage(t *testing.T) {
	c := New("definitely-not-adb-on-this-host", time.Second)
	err := c.CheckBinary()
	if err == nil {
		t.Skip("an adb with that name exists on this host")
	}
	msg := err.Error()
	for _, want := range []string{"android-tools-adb", "android-tools"} {
		if !contains(msg, want) {
			t.Errorf("error %q does not name %q", msg, want)
		}
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

func TestDevicesParsing(t *testing.T) {
	script := `if [ "$1" = "version" ]; then echo "Android Debug Bridge version 1.0.41"; exit 0; fi
if [ "$1" = "start-server" ]; then exit 0; fi
if [ "$1" = "devices" ]; then
  echo "List of devices attached"
  printf 'serial-A\tdevice\n'
  printf 'serial-B\tunauthorized\n'
  printf 'serial-C\tdevice\n'
  exit 0
fi
exit 1
`
	c := New(fakeBinary(t, script), 5*time.Second)
	serials, err := c.Devices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(serials) != 2 || serials[0] != "serial-A" || serials[1] != "serial-C" {
		t.Errorf("serials = %v", serials)
	}
}

func TestRunTimeout(t *testing.T) {
	script := `if [ "$1" = "version" ]; then exit 0; fi
sleep 5
`
	c := New(fakeBinary(t, script), 200*time.Millisecond)
	res, err := c.Run(context.Background(), "sleep")
	if err == nil {
		t.Fatal("want a timeout error")
	}
	if res.Code != -1 {
		t.Errorf("code = %d", res.Code)
	}
}

func TestRunStripsCR(t *testing.T) {
	script := `if [ "$1" = "version" ]; then exit 0; fi
printf 'a\r\nb\r\n'
`
	c := New(fakeBinary(t, script), 2*time.Second)
	res, err := c.Run(context.Background(), "x")
	if err != nil {
		t.Fatal(err)
	}
	if res.Out != "a\nb\n" {
		t.Errorf("out = %q", res.Out)
	}
}

func TestConnectAlreadyConnected(t *testing.T) {
	script := `if [ "$1" = "version" ]; then exit 0; fi
if [ "$1" = "connect" ]; then echo "already connected to $2"; exit 0; fi
exit 1
`
	c := New(fakeBinary(t, script), 2*time.Second)
	if _, err := c.Connect(context.Background(), "192.168.1.5:5555"); err != nil {
		t.Fatalf("Connect = %v", err)
	}
}

func TestConnectFailure(t *testing.T) {
	script := `if [ "$1" = "version" ]; then exit 0; fi
if [ "$1" = "connect" ]; then echo "failed to connect to $2"; exit 1; fi
exit 1
`
	c := New(fakeBinary(t, script), 2*time.Second)
	if _, err := c.Connect(context.Background(), "192.168.1.5:5555"); err == nil {
		t.Fatal("want an error for a failed connect")
	}
}

func TestDisconnect(t *testing.T) {
	script := `if [ "$1" = "version" ]; then exit 0; fi
if [ "$1" = "disconnect" ]; then echo "disconnected $2"; exit 0; fi
exit 1
`
	c := New(fakeBinary(t, script), 2*time.Second)
	if _, err := c.Disconnect(context.Background(), "192.168.1.5:5555"); err != nil {
		t.Fatalf("Disconnect = %v", err)
	}
}

func TestWaitDevice(t *testing.T) {
	script := `if [ "$1" = "version" ]; then exit 0; fi
if [ "$1" = "devices" ]; then
  echo "List of devices attached"
  printf '192.168.1.5:5555\tdevice\n'
  exit 0
fi
exit 1
`
	c := New(fakeBinary(t, script), 2*time.Second)
	if err := c.WaitDevice(context.Background(), "192.168.1.5:5555", 2*time.Second); err != nil {
		t.Fatalf("WaitDevice = %v", err)
	}
	if err := c.WaitDevice(context.Background(), "10.0.0.9:5555", 400*time.Millisecond); err == nil {
		t.Fatal("want a timeout for a device that never appears")
	}
}
