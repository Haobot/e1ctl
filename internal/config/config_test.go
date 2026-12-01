// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package config

import (
	"os"
	"path/filepath"
	"strings"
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

func TestMDNSDefaultsAndEnv(t *testing.T) {
	cfg := Default()
	if cfg.MDNS.Service != "_e1ctl._tcp" || cfg.MDNS.Domain != "local." {
		t.Errorf("mdns defaults = %+v", cfg.MDNS)
	}
	if cfg.MDNS.Enabled || cfg.MDNS.IPv6 {
		t.Errorf("mdns must default off = %+v", cfg.MDNS)
	}

	t.Setenv("E1CTL_CONFIG", filepath.Join(t.TempDir(), "absent.yaml"))
	t.Setenv("E1CTL_MDNS_ENABLED", "true")
	t.Setenv("E1CTL_MDNS_SERVICE", "_e1pen._tcp")
	t.Setenv("E1CTL_MDNS_INSTANCE", "pen-1")
	t.Setenv("E1CTL_MDNS_INTERFACE", "wlan0")
	t.Setenv("E1CTL_MDNS_IPV6", "true")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.MDNS.Enabled || cfg.MDNS.Service != "_e1pen._tcp" ||
		cfg.MDNS.Instance != "pen-1" || cfg.MDNS.Interface != "wlan0" || !cfg.MDNS.IPv6 {
		t.Errorf("mdns env = %+v", cfg.MDNS)
	}
}

func TestMDNSYAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	body := `
mdns:
  enabled: true
  service: _e1ctl._tcp
  instance: living-room
  domain: local.
  txt:
    b: "2"
    a: "1"
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.MDNS.Enabled || cfg.MDNS.Instance != "living-room" {
		t.Errorf("mdns = %+v", cfg.MDNS)
	}
	if cfg.MDNS.TXT["a"] != "1" || cfg.MDNS.TXT["b"] != "2" {
		t.Errorf("txt = %+v", cfg.MDNS.TXT)
	}
}

func TestMDNSValidate(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
	}{
		{"bad service", mdnsConfig(func(c *Config) { c.MDNS.Service = "e1ctl._tcp" })},
		{"bad service proto", mdnsConfig(func(c *Config) { c.MDNS.Service = "_e1ctl._http" })},
		{"bad domain", mdnsConfig(func(c *Config) { c.MDNS.Domain = "example.com" })},
		{"txt key with equals", mdnsConfig(func(c *Config) { c.MDNS.TXT = map[string]string{"a=b": "x"} })},
		{"txt value too long", mdnsConfig(func(c *Config) {
			c.MDNS.TXT = map[string]string{"a": strings.Repeat("x", 256)}
		})},
	}
	for _, tc := range cases {
		if err := tc.cfg.Validate(); err == nil {
			t.Errorf("%s: want an error", tc.name)
		}
	}
	if err := (Default()).Validate(); err != nil {
		t.Errorf("default config invalid: %v", err)
	}
}

func mdnsConfig(mut func(*Config)) Config {
	c := Default()
	mut(&c)
	return c
}

func TestPenDefaultsAndEnv(t *testing.T) {
	cfg := Default()
	if cfg.Pen.Service != "_e1pen._tcp" || cfg.Pen.Domain != "local." {
		t.Errorf("pen defaults = %+v", cfg.Pen)
	}
	if cfg.Pen.Enabled || cfg.Pen.AutoConnect {
		t.Errorf("pen must default off = %+v", cfg.Pen)
	}
	if cfg.Pen.ConnectTimeout.Duration() != 5*time.Second || cfg.Pen.TTL.Duration() != time.Hour {
		t.Errorf("pen timings = %v / %v", cfg.Pen.ConnectTimeout.Duration(), cfg.Pen.TTL.Duration())
	}

	t.Setenv("E1CTL_CONFIG", filepath.Join(t.TempDir(), "absent.yaml"))
	t.Setenv("E1CTL_PEN_ENABLED", "true")
	t.Setenv("E1CTL_PEN_SERVICE", "_e1pen._tcp")
	t.Setenv("E1CTL_PEN_DOMAIN", "local.")
	t.Setenv("E1CTL_PEN_INTERFACE", "wlan0")
	t.Setenv("E1CTL_PEN_AUTO_CONNECT", "true")
	t.Setenv("E1CTL_PEN_TTL", "10m")
	t.Setenv("E1CTL_PEN_CONNECT_TIMEOUT", "2s")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Pen.Enabled || cfg.Pen.Interface != "wlan0" || !cfg.Pen.AutoConnect {
		t.Errorf("pen env = %+v", cfg.Pen)
	}
	if cfg.Pen.TTL.Duration() != 10*time.Minute || cfg.Pen.ConnectTimeout.Duration() != 2*time.Second {
		t.Errorf("pen timings from env = %v / %v", cfg.Pen.TTL.Duration(), cfg.Pen.ConnectTimeout.Duration())
	}
}

func TestPenYAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	body := `
pen:
  enabled: true
  service: _e1pen._tcp
  domain: local.
  interface: wlan0
  auto_connect: true
  connect_timeout: 3s
  ttl: 30m
  allow:
    - SG123
    - SG456
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Pen.Enabled || cfg.Pen.Interface != "wlan0" || !cfg.Pen.AutoConnect {
		t.Errorf("pen = %+v", cfg.Pen)
	}
	if cfg.Pen.ConnectTimeout.Duration() != 3*time.Second || cfg.Pen.TTL.Duration() != 30*time.Minute {
		t.Errorf("pen timings = %v / %v", cfg.Pen.ConnectTimeout.Duration(), cfg.Pen.TTL.Duration())
	}
	if len(cfg.Pen.Allow) != 2 || cfg.Pen.Allow[0] != "SG123" {
		t.Errorf("allow = %+v", cfg.Pen.Allow)
	}
}

func TestPenValidate(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
	}{
		{"bad service", mdnsConfig(func(c *Config) { c.Pen.Enabled = true; c.Pen.Service = "e1pen._tcp" })},
		{"bad domain", mdnsConfig(func(c *Config) { c.Pen.Enabled = true; c.Pen.Domain = "example.com" })},
		{"bad ttl", mdnsConfig(func(c *Config) { c.Pen.Enabled = true; c.Pen.TTL = 0 })},
		{"bad connect timeout", mdnsConfig(func(c *Config) { c.Pen.Enabled = true; c.Pen.ConnectTimeout = 0 })},
	}
	for _, tc := range cases {
		if err := tc.cfg.Validate(); err == nil {
			t.Errorf("%s: want an error", tc.name)
		}
	}
	// Disabled discovery skips the timing checks.
	if err := (Default()).Validate(); err != nil {
		t.Errorf("default config invalid: %v", err)
	}
}

func TestMDNSInstanceOrDefault(t *testing.T) {
	got, err := (MDNS{Instance: "living-room"}).InstanceOrDefault()
	if err != nil {
		t.Fatal(err)
	}
	if got != "living-room" {
		t.Errorf("instance = %q", got)
	}
	got, err = (MDNS{Instance: strings.Repeat("a", 100)}).InstanceOrDefault()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 63 {
		t.Errorf("truncated instance length = %d", len(got))
	}
	got, err = (MDNS{}).InstanceOrDefault()
	if err != nil || got == "" {
		t.Fatalf("default instance = %q, err = %v", got, err)
	}
	if strings.ContainsAny(got, " ./") {
		t.Errorf("default instance not sanitized: %q", got)
	}
}

func TestPathUsesUserConfigDir(t *testing.T) {
	t.Setenv("E1CTL_CONFIG", "")
	dir := t.TempDir()
	orig := userConfigDir
	userConfigDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { userConfigDir = orig })
	if got, want := Path(), filepath.Join(dir, "e1ctl", "config.yaml"); got != want {
		t.Errorf("Path() = %q, want %q", got, want)
	}
}

func TestStoreDefaultUsesDataDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	orig := goos
	goos = "linux"
	t.Cleanup(func() { goos = orig })
	cfg := Default()
	applyDefaults(&cfg)
	if want := filepath.Join(dir, "e1ctl", "e1.db"); cfg.StorePath != want {
		t.Errorf("StorePath = %q, want %q", cfg.StorePath, want)
	}
}

func TestStoreDefaultUsesWindowsAppData(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LocalAppData", dir)
	orig := goos
	goos = "windows"
	t.Cleanup(func() { goos = orig })
	cfg := Default()
	applyDefaults(&cfg)
	if want := filepath.Join(dir, "e1ctl", "e1.db"); cfg.StorePath != want {
		t.Errorf("StorePath = %q, want %q", cfg.StorePath, want)
	}
}

func TestDefaultStorePathIsSet(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	cfg := Default()
	if want := filepath.Join(dir, "e1ctl", "e1.db"); cfg.StorePath != want {
		t.Errorf("Default().StorePath = %q, want %q", cfg.StorePath, want)
	}
}
