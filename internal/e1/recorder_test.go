// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package e1

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestReadRecorderState(t *testing.T) {
	c, dev := fakeEnv(t)
	d := Device{Serial: "fake-e1-0001", SN: "SG1234567890"}
	ctx := context.Background()

	// A pen without the hook publishes nothing: the reader reports "unknown"
	// rather than an error, so callers can omit the field.
	rec, err := ReadRecorderState(ctx, c, d)
	if err != nil {
		t.Fatalf("ReadRecorderState (absent): %v", err)
	}
	if rec != nil {
		t.Fatalf("absent state = %+v, want nil", rec)
	}

	stateDir := filepath.Join(dev, "userdata", "e1sync", "state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	const wav = "/sdcard/tempUser/2026.12/20261209002003_meeting.wav"
	body := `{"recording":true,"path":"` + wav + `","since":1796746971}`
	if err := os.WriteFile(filepath.Join(stateDir, "recording"), []byte(body+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	rec, err = ReadRecorderState(ctx, c, d)
	if err != nil {
		t.Fatalf("ReadRecorderState (recording): %v", err)
	}
	if rec == nil || !rec.Recording {
		t.Fatalf("recording state = %+v, want recording", rec)
	}
	if rec.Path != wav {
		t.Errorf("path = %q, want %q", rec.Path, wav)
	}
	if rec.Since != 1796746971 {
		t.Errorf("since = %d, want 1796746971", rec.Since)
	}
}
