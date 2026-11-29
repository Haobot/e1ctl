// Package config loads e1ctl's YAML configuration and the environment
// overrides, and expands the paths everything else uses.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Duration is a time.Duration that reads as "30s" / "1m30s" in YAML.
type Duration time.Duration

func (d *Duration) UnmarshalYAML(v *yaml.Node) error {
	var s string
	if err := v.Decode(&s); err != nil {
		return err
	}
	if s == "" {
		*d = 0
		return nil
	}
	parsed, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("bad duration %q: %w", s, err)
	}
	*d = Duration(parsed)
	return nil
}

func (d Duration) Duration() time.Duration { return time.Duration(d) }

// Config is the on-disk configuration. Zero values are filled in by Load.
type Config struct {
	ADBPath        string   `yaml:"adb_path"`
	Device         string   `yaml:"device"`
	AudioDir       string   `yaml:"audio_dir"`
	DeviceName     string   `yaml:"device_name"`
	MinDurationSec int      `yaml:"min_duration_sec"`
	SyncOnStart    bool     `yaml:"sync_on_start"`
	SyncClock      bool     `yaml:"sync_clock"`
	ClockMaxDrift  Duration `yaml:"clock_max_drift"`
	Timezone       string   `yaml:"timezone"`
	DBMode         string   `yaml:"db_mode"` // pull | live
	Server         Server   `yaml:"server"`
	StorePath      string   `yaml:"store_path"`
	LogLevel       string   `yaml:"log_level"`
	PullTimeout    Duration `yaml:"pull_timeout"`
	ADBTimeout     Duration `yaml:"adb_timeout"`
}

// Server is the HTTP API section.
type Server struct {
	Addr           string   `yaml:"addr"`
	AuthToken      string   `yaml:"auth_token"`
	RequestTimeout Duration `yaml:"request_timeout"`
}

// Default returns the configuration used when the file is absent.
func Default() Config {
	return Config{
		ADBPath:        "adb",
		DeviceName:     "搜狗E1",
		MinDurationSec: 10,
		SyncOnStart:    true,
		SyncClock:      true,
		ClockMaxDrift:  Duration(time.Minute),
		Timezone:       "Asia/Shanghai",
		DBMode:         "pull",
		Server: Server{
			Addr:           "127.0.0.1:8787",
			RequestTimeout: Duration(30 * time.Second),
		},
		LogLevel:    "info",
		PullTimeout: Duration(1800 * time.Second),
		ADBTimeout:  Duration(120 * time.Second),
	}
}

// Path is the config file location: $E1CTL_CONFIG, else
// $XDG_CONFIG_HOME/e1ctl/config.yaml, else ~/.config/e1ctl/config.yaml.
func Path() string {
	if p := os.Getenv("E1CTL_CONFIG"); p != "" {
		return p
	}
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "e1ctl", "config.yaml")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "e1ctl", "config.yaml")
}

// LoadFrom reads a specific config file and applies environment overrides.
func LoadFrom(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("reading %s: %w", path, err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parsing %s: %w", path, err)
	}
	applyEnv(&cfg)
	applyDefaults(&cfg)
	return cfg, nil
}

// Load reads the config file (if present) and applies environment overrides.
// Missing file is not an error: defaults are used.
func Load() (Config, error) {
	cfg := Default()
	path := Path()
	if path != "" {
		data, err := os.ReadFile(path)
		switch {
		case err == nil:
			if err := yaml.Unmarshal(data, &cfg); err != nil {
				return cfg, fmt.Errorf("parsing %s: %w", path, err)
			}
		case os.IsNotExist(err):
			// first run
		default:
			return cfg, fmt.Errorf("reading %s: %w", path, err)
		}
	}
	applyEnv(&cfg)
	applyDefaults(&cfg)
	return cfg, nil
}

func applyEnv(cfg *Config) {
	set := func(env string, dst *string) {
		if v, ok := os.LookupEnv(env); ok {
			*dst = v
		}
	}
	set("E1CTL_ADB_PATH", &cfg.ADBPath)
	set("E1CTL_DEVICE", &cfg.Device)
	set("E1CTL_AUDIO_DIR", &cfg.AudioDir)
	set("E1CTL_DEVICE_NAME", &cfg.DeviceName)
	set("E1CTL_TIMEZONE", &cfg.Timezone)
	set("E1CTL_DB_MODE", &cfg.DBMode)
	set("E1CTL_STORE_PATH", &cfg.StorePath)
	set("E1CTL_LOG_LEVEL", &cfg.LogLevel)
	set("E1CTL_SERVER_ADDR", &cfg.Server.Addr)
	set("E1CTL_AUTH_TOKEN", &cfg.Server.AuthToken)
	if v, ok := os.LookupEnv("E1CTL_MIN_DURATION_SEC"); ok {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.MinDurationSec = n
		}
	}
	if v, ok := os.LookupEnv("E1CTL_SYNC_ON_START"); ok {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.SyncOnStart = b
		}
	}
	if v, ok := os.LookupEnv("E1CTL_SYNC_CLOCK"); ok {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.SyncClock = b
		}
	}
	if v, ok := os.LookupEnv("E1CTL_CLOCK_MAX_DRIFT"); ok {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.ClockMaxDrift = Duration(d)
		}
	}
	if v, ok := os.LookupEnv("E1CTL_PULL_TIMEOUT"); ok {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.PullTimeout = Duration(d)
		}
	}
}

func applyDefaults(cfg *Config) {
	if cfg.ADBPath == "" {
		cfg.ADBPath = "adb"
	}
	if cfg.DeviceName == "" {
		cfg.DeviceName = "搜狗E1"
	}
	if cfg.MinDurationSec <= 0 {
		cfg.MinDurationSec = 10
	}
	if cfg.Timezone == "" {
		cfg.Timezone = "Asia/Shanghai"
	}
	if cfg.ClockMaxDrift <= 0 {
		cfg.ClockMaxDrift = Duration(time.Minute)
	}
	if cfg.DBMode == "" {
		cfg.DBMode = "pull"
	}
	if cfg.Server.Addr == "" {
		cfg.Server.Addr = "127.0.0.1:8787"
	}
	if cfg.Server.RequestTimeout <= 0 {
		cfg.Server.RequestTimeout = Duration(30 * time.Second)
	}
	if cfg.LogLevel == "" {
		cfg.LogLevel = "info"
	}
	if cfg.PullTimeout <= 0 {
		cfg.PullTimeout = Duration(1800 * time.Second)
	}
	if cfg.ADBTimeout <= 0 {
		cfg.ADBTimeout = Duration(120 * time.Second)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	if cfg.AudioDir == "" {
		cfg.AudioDir = filepath.Join(home, "Music", "E1录音")
	}
	if cfg.StorePath == "" {
		if x := os.Getenv("XDG_DATA_HOME"); x != "" {
			cfg.StorePath = filepath.Join(x, "e1ctl", "e1.db")
		} else {
			cfg.StorePath = filepath.Join(home, ".local", "share", "e1ctl", "e1.db")
		}
	}
	cfg.AudioDir = expandHome(cfg.AudioDir, home)
	cfg.StorePath = expandHome(cfg.StorePath, home)
}

func expandHome(p, home string) string {
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

// ExpandHome expands a leading ~ in p for callers building paths at runtime.
func ExpandHome(p string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	return expandHome(p, home)
}

// Validate rejects configurations that cannot work.
func (c Config) Validate() error {
	switch c.DBMode {
	case "", "pull", "live":
	default:
		return fmt.Errorf("db_mode %q must be pull or live", c.DBMode)
	}
	if c.Server.RequestTimeout <= 0 {
		return fmt.Errorf("server.request_timeout must be positive")
	}
	return nil
}
