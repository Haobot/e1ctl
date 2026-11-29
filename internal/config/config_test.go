// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadFromAndEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	body := `
adb_path: /usr/bin/adb
device: ABC123
audio_dir: ~/Music/E1录音
min_duration_sec: 25
timezone: Asia/Shanghai
db_mode: live
server:
  addr: 127.0.0.1:9999
  auth_token: secret
  request_timeout: 5s
store_path: ~/.local/share/e1ctl/e1.db
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ADBPath != "/usr/bin/adb" || cfg.Device != "ABC123" || cfg.MinDurationSec != 25 {
		t.Errorf("cfg = %+v", cfg)
	}
	if cfg.Server.Addr != "127.0.0.1:9999" || cfg.Server.AuthToken != "secret" {
		t.Errorf("server = %+v", cfg.Server)
	}
	if cfg.Server.RequestTimeout.Duration() != 5*time.Second {
		t.Errorf("timeout = %v", cfg.Server.RequestTimeout.Duration())
	}
	if cfg.DBMode != "live" {
		t.Errorf("db_mode = %q", cfg.DBMode)
	}
	if cfg.DeviceName != "搜狗E1" {
		t.Errorf("device_name default = %q", cfg.DeviceName)
	}
	home, _ := os.UserHomeDir()
	if want := filepath.Join(home, "Music", "E1录音"); cfg.AudioDir != want {
		t.Errorf("audio_dir = %q, want %q", cfg.AudioDir, want)
	}

	// Environment overrides win.
	t.Setenv("E1CTL_MIN_DURATION_SEC", "7")
	t.Setenv("E1CTL_DEVICE", "")
	cfg, err = LoadFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MinDurationSec != 7 || cfg.Device != "" {
		t.Errorf("env override failed: %+v", cfg)
	}
}

func TestLoadMissingFileUsesDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent.yaml")
	t.Setenv("E1CTL_CONFIG", path)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MinDurationSec != 10 || cfg.DeviceName != "搜狗E1" {
		t.Errorf("defaults = %+v", cfg)
	}
	if cfg.Server.Addr != "127.0.0.1:8787" {
		t.Errorf("addr = %q", cfg.Server.Addr)
	}
}

func TestValidate(t *testing.T) {
	cfg := Default()
	if err := cfg.Validate(); err != nil {
		t.Errorf("default config invalid: %v", err)
	}
	cfg.DBMode = "bogus"
	if err := cfg.Validate(); err == nil {
		t.Error("want an error for a bad db_mode")
	}
}

func TestExpandHome(t *testing.T) {
	home, _ := os.UserHomeDir()
	if got := ExpandHome("~/x"); got != filepath.Join(home, "x") {
		t.Errorf("ExpandHome = %q", got)
	}
	if got := ExpandHome("/abs/x"); got != "/abs/x" {
		t.Errorf("ExpandHome = %q", got)
	}
}
