// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func fakeAdb(t *testing.T, withDevice bool) string {
	t.Helper()
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = \"version\" ]; then echo 'Android Debug Bridge version 1.0.41'; exit 0; fi\n" +
		"if [ \"$1\" = \"devices\" ]; then\n  echo 'List of devices attached'\n"
	if withDevice {
		script += "  echo 'fake-e1-0001\tdevice'\n"
	}
	script += "fi\n"
	p := filepath.Join(t.TempDir(), "adb")
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func stepByID(steps []SetupStep, id string) *SetupStep {
	for i := range steps {
		if steps[i].ID == id {
			return &steps[i]
		}
	}
	return nil
}

func TestDetectSetup(t *testing.T) {
	t.Run("pen present", func(t *testing.T) {
		steps := DetectSetup(context.Background(), fakeAdb(t, true))
		if !stepByID(steps, "adb").OK {
			t.Error("adb should be OK")
		}
		if !stepByID(steps, "usb").OK {
			t.Error("usb should follow the pen")
		}
		if !stepByID(steps, "pen").OK {
			t.Error("pen should be OK")
		}
	})
	t.Run("no pen", func(t *testing.T) {
		steps := DetectSetup(context.Background(), fakeAdb(t, false))
		if !stepByID(steps, "adb").OK {
			t.Error("adb should be OK")
		}
		if stepByID(steps, "pen").OK {
			t.Error("pen should be missing")
		}
	})
	t.Run("adb missing", func(t *testing.T) {
		steps := DetectSetup(context.Background(), filepath.Join(t.TempDir(), "nope"))
		if stepByID(steps, "adb").OK {
			t.Error("adb should be missing")
		}
	})
}
