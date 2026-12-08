// Package config loads e1ctl's YAML configuration and the environment
// overrides, and expands the paths everything else uses.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// mdnsServiceRE matches a DNS-SD service type such as _e1ctl._tcp.
var mdnsServiceRE = regexp.MustCompile(`^_[^_]+\._(tcp|udp)$`)

// userConfigDir and goos are variables so tests can exercise the Windows path
// branch on any host.
var (
	userConfigDir = os.UserConfigDir
	goos          = runtime.GOOS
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
	MDNS           MDNS     `yaml:"mdns"`
	Pen            Pen      `yaml:"pen"`
	AI             AI       `yaml:"ai"`
	StorePath      string   `yaml:"store_path"`
	LogLevel       string   `yaml:"log_level"`
	PullTimeout    Duration `yaml:"pull_timeout"`
	ADBTimeout     Duration `yaml:"adb_timeout"`
}

// AI is the speech-to-text and summarisation section. Speech-to-text is
// always local (sherpa-onnx + SenseVoiceSmall, CPU only); only the summary
// needs a model, and SummaryBackend picks where it runs.
type AI struct {
	// Language is the SenseVoice language: auto, zh, en, ja, ko or yue.
	Language string `yaml:"language"`
	// ModelDir overrides where the speech models are cached. Empty means the
	// per-user data directory (see DefaultModelDir).
	ModelDir string `yaml:"model_dir"`
	// ModelMirror overrides where the speech models are downloaded from. Empty
	// prefers the built-in GitHub release mirrors that work from mainland
	// China and falls back to github.com; a URL prefix (or host) uses that
	// proxy first, and "direct" always uses github.com.
	ModelMirror string `yaml:"model_mirror"`
	// SummaryBackend is auto, ollama, deepseek or off. auto prefers a
	// reachable local Ollama and falls back to DeepSeek when a key is set.
	SummaryBackend string `yaml:"summary_backend"`
	OllamaURL      string `yaml:"ollama_url"`
	OllamaModel    string `yaml:"ollama_model"`
	DeepSeekURL    string `yaml:"deepseek_url"`
	DeepSeekModel  string `yaml:"deepseek_model"`
	// DeepSeekKey is sent as the bearer token. Prefer the
	// E1CTL_DEEPSEEK_API_KEY environment variable so the key stays out of the
	// config file; this field is the fallback for a locked-down machine.
	DeepSeekKey string `yaml:"deepseek_api_key"`
	// Timeout caps one summarisation request; speech-to-text has no timeout
	// because a long recording legitimately takes minutes.
	Timeout Duration `yaml:"timeout"`
}

// Server is the HTTP API section.
type Server struct {
	Addr           string   `yaml:"addr"`
	AuthToken      string   `yaml:"auth_token"`
	RequestTimeout Duration `yaml:"request_timeout"`
}

// MDNS is the mDNS/DNS-SD advertisement section. It is opt-in: Enabled
// defaults to false and the advertiser additionally requires a non-loopback
// bind and an auth token.
type MDNS struct {
	Enabled   bool              `yaml:"enabled"`
	Service   string            `yaml:"service"`
	Instance  string            `yaml:"instance"`
	Domain    string            `yaml:"domain"`
	Interface string            `yaml:"interface"`
	IPv6      bool              `yaml:"ipv6"`
	TXT       map[string]string `yaml:"txt"`
}

// Pen is the network-pen discovery section. It is opt-in: Enabled defaults to
// false, like mdns.enabled. AutoConnect is a separate switch because `adb
// connect` is unencrypted root on the LAN.
type Pen struct {
	Enabled        bool     `yaml:"enabled"`
	Service        string   `yaml:"service"`
	Domain         string   `yaml:"domain"`
	Interface      string   `yaml:"interface"`
	AutoConnect    bool     `yaml:"auto_connect"`
	ConnectTimeout Duration `yaml:"connect_timeout"`
	Allow          []string `yaml:"allow"`
	TTL            Duration `yaml:"ttl"`
}

// InstanceOrDefault returns the configured mDNS instance, or a sanitized
// os.Hostname() when it is empty. The result is a single DNS-SD label,
// truncated to 63 bytes.
func (m MDNS) InstanceOrDefault() (string, error) {
	inst := m.Instance
	if inst == "" {
		host, err := os.Hostname()
		if err != nil {
			return "", fmt.Errorf("determining the mDNS instance: %w", err)
		}
		inst = sanitizeInstance(host)
	}
	return truncateLabel(inst), nil
}

func sanitizeInstance(s string) string {
	return strings.NewReplacer(" ", "-", "/", "-", "\\", "-", ".", "-").Replace(s)
}

func truncateLabel(s string) string {
	if len(s) <= 63 {
		return s
	}
	return s[:63]
}

// Default returns the configuration used when the file is absent.
func Default() Config {
	cfg := Config{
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
		MDNS: MDNS{
			Service: "_e1ctl._tcp",
			Domain:  "local.",
		},
		Pen: Pen{
			Service:        "_e1pen._tcp",
			Domain:         "local.",
			ConnectTimeout: Duration(5 * time.Second),
			TTL:            Duration(time.Hour),
		},
		AI: AI{
			Language:       "auto",
			SummaryBackend: "auto",
			OllamaURL:      "http://127.0.0.1:11434",
			OllamaModel:    "qwen2.5:7b",
			DeepSeekURL:    "https://api.deepseek.com",
			DeepSeekModel:  "deepseek-chat",
			Timeout:        Duration(300 * time.Second),
		},
		LogLevel:    "info",
		PullTimeout: Duration(1800 * time.Second),
		ADBTimeout:  Duration(120 * time.Second),
	}
	applyDefaults(&cfg)
	return cfg
}

// Path is the config file location: $E1CTL_CONFIG, else the per-user config
// directory (os.UserConfigDir: $XDG_CONFIG_HOME or ~/.config on Linux,
// %AppData% on Windows), else ~/.config/e1ctl/config.yaml.
func Path() string {
	if p := os.Getenv("E1CTL_CONFIG"); p != "" {
		return p
	}
	if dir, err := userConfigDir(); err == nil {
		return filepath.Join(dir, "e1ctl", "config.yaml")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "e1ctl", "config.yaml")
}

// dataDir is the per-user data directory: %LocalAppData% on Windows, else
// $XDG_DATA_HOME or ~/.local/share.
func dataDir() string {
	if goos == "windows" {
		if d := os.Getenv("LocalAppData"); d != "" {
			return d
		}
	}
	if x := os.Getenv("XDG_DATA_HOME"); x != "" {
		return x
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return filepath.Join(home, ".local", "share")
}

// DefaultModelDir is where the speech-to-text models are cached. It is a
// per-user data directory, so the models survive a rebuild and never end up
// inside the repository.
func DefaultModelDir() string {
	return filepath.Join(dataDir(), "e1ctl", "models")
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
	set("E1CTL_MDNS_SERVICE", &cfg.MDNS.Service)
	set("E1CTL_MDNS_INSTANCE", &cfg.MDNS.Instance)
	set("E1CTL_MDNS_DOMAIN", &cfg.MDNS.Domain)
	set("E1CTL_MDNS_INTERFACE", &cfg.MDNS.Interface)
	set("E1CTL_PEN_SERVICE", &cfg.Pen.Service)
	set("E1CTL_PEN_DOMAIN", &cfg.Pen.Domain)
	set("E1CTL_PEN_INTERFACE", &cfg.Pen.Interface)
	set("E1CTL_AI_LANGUAGE", &cfg.AI.Language)
	set("E1CTL_AI_MODEL_DIR", &cfg.AI.ModelDir)
	set("E1CTL_AI_MODEL_MIRROR", &cfg.AI.ModelMirror)
	set("E1CTL_AI_SUMMARY_BACKEND", &cfg.AI.SummaryBackend)
	set("E1CTL_OLLAMA_URL", &cfg.AI.OllamaURL)
	set("E1CTL_OLLAMA_MODEL", &cfg.AI.OllamaModel)
	set("E1CTL_DEEPSEEK_URL", &cfg.AI.DeepSeekURL)
	set("E1CTL_DEEPSEEK_MODEL", &cfg.AI.DeepSeekModel)
	set("E1CTL_DEEPSEEK_API_KEY", &cfg.AI.DeepSeekKey)
	if v, ok := os.LookupEnv("E1CTL_AI_TIMEOUT"); ok {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.AI.Timeout = Duration(d)
		}
	}
	if v, ok := os.LookupEnv("E1CTL_PEN_ENABLED"); ok {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.Pen.Enabled = b
		}
	}
	if v, ok := os.LookupEnv("E1CTL_PEN_AUTO_CONNECT"); ok {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.Pen.AutoConnect = b
		}
	}
	if v, ok := os.LookupEnv("E1CTL_PEN_TTL"); ok {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Pen.TTL = Duration(d)
		}
	}
	if v, ok := os.LookupEnv("E1CTL_PEN_CONNECT_TIMEOUT"); ok {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Pen.ConnectTimeout = Duration(d)
		}
	}
	if v, ok := os.LookupEnv("E1CTL_MDNS_ENABLED"); ok {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.MDNS.Enabled = b
		}
	}
	if v, ok := os.LookupEnv("E1CTL_MDNS_IPV6"); ok {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.MDNS.IPv6 = b
		}
	}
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
	if cfg.MDNS.Service == "" {
		cfg.MDNS.Service = "_e1ctl._tcp"
	}
	if cfg.MDNS.Domain == "" {
		cfg.MDNS.Domain = "local."
	}
	if cfg.Pen.Service == "" {
		cfg.Pen.Service = "_e1pen._tcp"
	}
	if cfg.Pen.Domain == "" {
		cfg.Pen.Domain = "local."
	}
	if cfg.Pen.ConnectTimeout <= 0 {
		cfg.Pen.ConnectTimeout = Duration(5 * time.Second)
	}
	if cfg.Pen.TTL <= 0 {
		cfg.Pen.TTL = Duration(time.Hour)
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
	if cfg.AI.Language == "" {
		cfg.AI.Language = "auto"
	}
	if cfg.AI.SummaryBackend == "" {
		cfg.AI.SummaryBackend = "auto"
	}
	if cfg.AI.OllamaURL == "" {
		cfg.AI.OllamaURL = "http://127.0.0.1:11434"
	}
	if cfg.AI.OllamaModel == "" {
		cfg.AI.OllamaModel = "qwen2.5:7b"
	}
	if cfg.AI.DeepSeekURL == "" {
		cfg.AI.DeepSeekURL = "https://api.deepseek.com"
	}
	if cfg.AI.DeepSeekModel == "" {
		cfg.AI.DeepSeekModel = "deepseek-chat"
	}
	if cfg.AI.Timeout <= 0 {
		cfg.AI.Timeout = Duration(300 * time.Second)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	if cfg.AI.ModelDir == "" {
		cfg.AI.ModelDir = DefaultModelDir()
	}
	cfg.AI.ModelDir = expandHome(cfg.AI.ModelDir, home)
	if cfg.AudioDir == "" {
		cfg.AudioDir = filepath.Join(home, "Music", "E1录音")
	}
	if cfg.StorePath == "" {
		cfg.StorePath = filepath.Join(dataDir(), "e1ctl", "e1.db")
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
	if c.MDNS.Service != "" && !mdnsServiceRE.MatchString(c.MDNS.Service) {
		return fmt.Errorf("mdns.service %q must look like _name._tcp or _name._udp", c.MDNS.Service)
	}
	if c.MDNS.Domain != "" && c.MDNS.Domain != "local." && c.MDNS.Domain != "local" {
		return fmt.Errorf("mdns.domain %q must be local.", c.MDNS.Domain)
	}
	if c.Pen.Service != "" && !mdnsServiceRE.MatchString(c.Pen.Service) {
		return fmt.Errorf("pen.service %q must look like _name._tcp or _name._udp", c.Pen.Service)
	}
	if c.Pen.Domain != "" && c.Pen.Domain != "local." && c.Pen.Domain != "local" {
		return fmt.Errorf("pen.domain %q must be local.", c.Pen.Domain)
	}
	if c.Pen.Enabled {
		if c.Pen.ConnectTimeout <= 0 {
			return fmt.Errorf("pen.connect_timeout must be positive")
		}
		if c.Pen.TTL <= 0 {
			return fmt.Errorf("pen.ttl must be positive")
		}
	}
	if _, err := c.MDNS.InstanceOrDefault(); err != nil {
		return err
	}
	switch c.AI.Language {
	case "auto", "zh", "en", "ja", "ko", "yue":
	default:
		return fmt.Errorf("ai.language %q must be auto, zh, en, ja, ko or yue", c.AI.Language)
	}
	switch c.AI.SummaryBackend {
	case "auto", "ollama", "deepseek", "off":
	default:
		return fmt.Errorf("ai.summary_backend %q must be auto, ollama, deepseek or off", c.AI.SummaryBackend)
	}
	if c.AI.Timeout <= 0 {
		return fmt.Errorf("ai.timeout must be positive")
	}
	for k, v := range c.MDNS.TXT {
		if k == "" || strings.Contains(k, "=") {
			return fmt.Errorf("mdns.txt key %q must be non-empty and must not contain '='", k)
		}
		if len(v) > 255 {
			return fmt.Errorf("mdns.txt[%q] value must be at most 255 bytes", k)
		}
	}
	return nil
}
