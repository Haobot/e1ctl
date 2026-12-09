// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package e1

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"e1ctl/internal/adb"
	"e1ctl/internal/assets"
)

// Program kinds installed on the pen.
const (
	KindClock    = "clock"
	KindHook     = "hook"
	KindUploader = "uploader"
	KindAtvv     = "atvv"
)

// Device destinations, mirroring the Mac app (Pipeline+WiFi.swift).
const (
	DestClockScript = "/userdata/e1sync/e1sync.sh"
	DestHook        = "/userdata/cfg/rockchip_test/auto_reboot.sh"
	DestUploaderDir = "/userdata/e1wifi"
	DestUploader    = "/userdata/e1wifi/e1wifi"
	DestUploaderNew = "/userdata/e1wifi/e1wifi.new"
	DestConfig      = "/userdata/e1wifi/config.json"
	DestUploaded    = "/userdata/e1wifi/state/uploaded"

	// DestAtvv is the BLE ATVV daemon: it makes the pen advertise itself as a
	// Xiaomi-style remote so VoiceStickPlus pairs it and its record key drives
	// voice input. DestAtvvLog is where the daemon's output is kept for debug.
	DestAtvvDir = "/userdata/e1atvv"
	DestAtvv    = "/userdata/e1atvv/e1atvv"
	DestAtvvNew = "/userdata/e1atvv/e1atvv.new"
	DestAtvvLog = "/userdata/e1atvv/e1atvv.log"
)

// PenRecState is the live recording state the optional pen-side hook (PoC-C)
// writes, under the e1sync state directory the clock helper already uses.
const PenRecState = "/userdata/e1sync/state/recording"

// componentsCommand is the one-shot health probe (Pen.swift:111-117).
const componentsCommand = "echo SYNC=$(md5sum /userdata/e1sync/e1sync.sh 2>/dev/null | cut -c1-32); " +
	"echo HOOK=$(md5sum /userdata/cfg/rockchip_test/auto_reboot.sh 2>/dev/null | cut -c1-32); " +
	"echo WIFI=$(md5sum /userdata/e1wifi/e1wifi 2>/dev/null | cut -c1-32); " +
	"echo ATVV=$(md5sum /userdata/e1atvv/e1atvv 2>/dev/null | cut -c1-32); " +
	"echo WIFIVER=$(grep -o 'e1wifi [0-9.]* started' /userdata/e1wifi/log 2>/dev/null | tail -1 | cut -d' ' -f2); " +
	"kill -0 $(cat /tmp/e1sync.pid 2>/dev/null) 2>/dev/null && echo SYNC_RUNNING; pidof e1wifi >/dev/null && echo WIFI_RUNNING; " +
	"pidof e1atvv >/dev/null && echo ATVV_RUNNING"

// ProgramsOf reads what is installed on the pen and whether it matches the
// copies this binary carries.
func ProgramsOf(ctx context.Context, c *adb.Client, d Device) (Programs, error) {
	res, err := c.ShellTimeout(ctx, d.Serial, componentsCommand, 30*time.Second)
	if err != nil {
		return Programs{}, err
	}
	lines := splitLines(res.Out)
	value := func(key string) string {
		prefix := key + "="
		for _, ln := range lines {
			if strings.HasPrefix(ln, prefix) {
				v := strings.TrimPrefix(ln, prefix)
				if v != "" {
					return v
				}
			}
		}
		return ""
	}
	var p Programs
	haveClock, err := assets.MD5(assets.ClockScript)
	if err != nil {
		return p, err
	}
	haveHook, err := assets.MD5(assets.Hook)
	if err != nil {
		return p, err
	}
	haveUploader, err := assets.UploaderMD5()
	if err != nil {
		return p, err
	}
	haveAtvv, err := assets.MD5(assets.Atvv)
	if err != nil {
		return p, err
	}
	p.Clock = componentState(value("SYNC"), haveClock)
	p.Hook = componentState(value("HOOK"), haveHook)
	p.Atvv = componentState(value("ATVV"), haveAtvv)
	p.UploaderVer = value("WIFIVER")
	switch {
	case value("WIFI") == "":
		p.Uploader = StateMissing
	case p.UploaderVer != "" && assets.UploaderVersion != "":
		// The uploader is judged by version; the file changes with every build.
		if versionLess(p.UploaderVer, assets.UploaderVersion) {
			p.Uploader = StateOutdated
		} else {
			p.Uploader = StateCurrent
		}
	default:
		p.Uploader = componentState(value("WIFI"), haveUploader)
	}
	for _, ln := range lines {
		switch ln {
		case "SYNC_RUNNING":
			p.ClockRunning = true
		case "WIFI_RUNNING":
			p.UploaderRun = true
		case "ATVV_RUNNING":
			p.AtvvRun = true
		}
	}
	return p, nil
}

func componentState(have, want string) ComponentState {
	if have == "" {
		return StateMissing
	}
	if have == want {
		return StateCurrent
	}
	return StateOutdated
}

// versionLess reports whether a < b numerically (dotted versions).
func versionLess(a, b string) bool {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var na, nb int
		if i < len(pa) {
			na, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			nb, _ = strconv.Atoi(pb[i])
		}
		if na != nb {
			return na < nb
		}
	}
	return false
}

// Credentials are the Aliyun OSS credentials for the pen's uploader. In
// USB-only mode they are optional: the binary is still installed but exits for
// lack of config. They come from env or a 0600 file, never from logs.
type Credentials struct {
	Endpoint  string `json:"endpoint"`
	Bucket    string `json:"bucket"`
	KeyID     string `json:"keyId"`
	KeySecret string `json:"keySecret"`
}

// LoadCredentials reads the optional uploader credentials from
// E1CTL_OSS_ENDPOINT / E1CTL_OSS_BUCKET / E1CTL_OSS_KEY_ID /
// E1CTL_OSS_KEY_SECRET, or from the 0600 file at path when set.
func LoadCredentials(path string) (Credentials, error) {
	c := Credentials{
		Endpoint:  os.Getenv("E1CTL_OSS_ENDPOINT"),
		Bucket:    os.Getenv("E1CTL_OSS_BUCKET"),
		KeyID:     os.Getenv("E1CTL_OSS_KEY_ID"),
		KeySecret: os.Getenv("E1CTL_OSS_KEY_SECRET"),
	}
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return c, fmt.Errorf("reading credentials %s: %w", path, err)
		}
		var file struct {
			Endpoint  string `json:"endpoint"`
			Bucket    string `json:"bucket"`
			KeyID     string `json:"keyId"`
			KeySecret string `json:"keySecret"`
		}
		if err := json.Unmarshal(data, &file); err != nil {
			return c, fmt.Errorf("parsing credentials %s: %w", path, err)
		}
		if c.Endpoint == "" {
			c.Endpoint = file.Endpoint
		}
		if c.Bucket == "" {
			c.Bucket = file.Bucket
		}
		if c.KeyID == "" {
			c.KeyID = file.KeyID
		}
		if c.KeySecret == "" {
			c.KeySecret = file.KeySecret
		}
	}
	return c, nil
}

// LogFunc receives a human-readable line for every command and result.
type LogFunc func(format string, args ...any)

// InstallOptions carries what Install needs.
type InstallOptions struct {
	Kind        string
	Credentials Credentials
	Log         LogFunc
}

// Install installs or updates one of the pen programs, writing only under
// /userdata (plus the vendor hook path). It returns a short status line.
func Install(ctx context.Context, c *adb.Client, d Device, o InstallOptions) (string, error) {
	logf := o.Log
	if logf == nil {
		logf = func(string, ...any) {}
	}
	switch o.Kind {
	case KindClock:
		return installClock(ctx, c, d, logf)
	case KindHook:
		return installHook(ctx, c, d, logf)
	case KindUploader:
		return installUploader(ctx, c, d, o.Credentials, logf)
	case KindAtvv:
		return installAtvv(ctx, c, d, logf)
	default:
		return "", fmt.Errorf("unknown program %q (want clock, hook, uploader or atvv)", o.Kind)
	}
}

func installClock(ctx context.Context, c *adb.Client, d Device, logf LogFunc) (string, error) {
	if _, err := c.Shell(ctx, d.Serial, "mkdir -p /userdata/e1sync /userdata/cfg/rockchip_test"); err != nil {
		return "", err
	}
	if err := pushAsset(ctx, c, d, assets.ClockScript, DestClockScript, logf); err != nil {
		return "", err
	}
	if err := pushAsset(ctx, c, d, assets.Hook, DestHook, logf); err != nil {
		return "", err
	}
	cmd := "chmod 755 " + DestClockScript + "; sync; " +
		"kill $(cat /tmp/e1sync.pid 2>/dev/null) 2>/dev/null; rm -f /tmp/e1sync.pid; " +
		"(setsid /bin/sh " + DestClockScript + " </dev/null >/dev/null 2>&1 &); sleep 1; true"
	res, err := c.Shell(ctx, d.Serial, cmd)
	if err != nil {
		return "", err
	}
	logf("clock script installed (shell rc=%d)", res.Code)
	return "clock script installed and started", nil
}

func installHook(ctx context.Context, c *adb.Client, d Device, logf LogFunc) (string, error) {
	if _, err := c.Shell(ctx, d.Serial, "mkdir -p /userdata/cfg/rockchip_test"); err != nil {
		return "", err
	}
	if err := pushAsset(ctx, c, d, assets.Hook, DestHook, logf); err != nil {
		return "", err
	}
	if _, err := c.Shell(ctx, d.Serial, "sync"); err != nil {
		return "", err
	}
	return "boot hook installed; it takes effect on the next boot", nil
}

func installUploader(ctx context.Context, c *adb.Client, d Device, creds Credentials, logf LogFunc) (string, error) {
	if creds.Bucket == "" || creds.KeyID == "" {
		return "", fmt.Errorf("uploader credentials are missing: set E1CTL_OSS_BUCKET and E1CTL_OSS_KEY_ID (and E1CTL_OSS_ENDPOINT, E1CTL_OSS_KEY_SECRET) or pass a credentials file")
	}
	if _, err := c.Shell(ctx, d.Serial, "mkdir -p /userdata/e1wifi/state; kill $(cat /tmp/e1wifi.pid 2>/dev/null) 2>/dev/null; true"); err != nil {
		return "", err
	}
	if err := pushAsset(ctx, c, d, assets.Uploader, DestUploaderNew, logf); err != nil {
		return "", err
	}
	// config.json is written locally with 0600 and pushed; the secret never
	// appears in a command line or a log.
	cfg := struct {
		Endpoint       string `json:"endpoint"`
		Bucket         string `json:"bucket"`
		KeyID          string `json:"keyId"`
		KeySecret      string `json:"keySecret"`
		MinDurationSec int    `json:"minDurationSec"`
		IntervalSec    int    `json:"intervalSec"`
		HeartbeatSec   int    `json:"heartbeatSec"`
	}{creds.Endpoint, creds.Bucket, creds.KeyID, creds.KeySecret, 10, 60, 120}
	data, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp("", "e1ctl-e1wifi-config-*.json")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		tmp.Close()
		return "", err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return "", err
	}
	tmp.Close()
	res, err := c.Push(ctx, d.Serial, tmp.Name(), DestConfig, 60*time.Second)
	if err != nil || !res.OK() {
		return "", fmt.Errorf("pushing uploader config: %v %s", err, res.Err)
	}
	if err := pushAsset(ctx, c, d, assets.Hook, DestHook, logf); err != nil {
		return "", err
	}
	cmd := "mv " + DestUploaderNew + " " + DestUploader + " && chmod 755 " + DestUploader + " && " +
		"chmod 600 " + DestConfig + " && sync && " +
		"(setsid " + DestUploader + " </dev/null >/dev/null 2>&1 &) ; sleep 2; pidof e1wifi"
	res, err = c.ShellTimeout(ctx, d.Serial, cmd, 60*time.Second)
	if err != nil {
		return "", err
	}
	running := strings.TrimSpace(res.Out) != ""
	logf("uploader installed version %s (running=%v)", assets.UploaderVersion, running)
	if !running {
		return "uploader installed but not running; reboot the pen and it starts automatically", nil
	}
	return "uploader installed and running", nil
}

func installAtvv(ctx context.Context, c *adb.Client, d Device, logf LogFunc) (string, error) {
	// rm -f clears a stale file at the directory path (e.g. an earlier manual
	// drop of the binary), which would otherwise make mkdir a no-op and the
	// push fail with "Not a directory".
	stop := "kill $(pidof e1atvv 2>/dev/null) 2>/dev/null; rm -f " + DestAtvvDir + "; " +
		"mkdir -p " + DestAtvvDir + " /userdata/cfg/rockchip_test; true"
	if _, err := c.Shell(ctx, d.Serial, stop); err != nil {
		return "", err
	}
	if err := pushAsset(ctx, c, d, assets.Atvv, DestAtvvNew, logf); err != nil {
		return "", err
	}
	// The boot hook starts the daemon on every boot, so installing atvv also
	// makes it survive a restart.
	if err := pushAsset(ctx, c, d, assets.Hook, DestHook, logf); err != nil {
		return "", err
	}
	cmd := "mv " + DestAtvvNew + " " + DestAtvv + " && chmod 755 " + DestAtvv + " && sync && " +
		"(setsid " + DestAtvv + " </dev/null >>" + DestAtvvLog + " 2>&1 &); sleep 2; pidof e1atvv"
	res, err := c.ShellTimeout(ctx, d.Serial, cmd, 60*time.Second)
	if err != nil {
		return "", err
	}
	running := strings.TrimSpace(res.Out) != ""
	logf("atvv daemon installed (running=%v)", running)
	if !running {
		return "atvv daemon installed but not running; see " + DestAtvvLog + " on the pen", nil
	}
	return "atvv daemon installed and advertising (starts on boot)", nil
}

// Uninstall removes a program from the pen.
func Uninstall(ctx context.Context, c *adb.Client, d Device, kind string, logf LogFunc) (string, error) {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	switch kind {
	case KindUploader:
		cmd := "kill $(cat /tmp/e1wifi.pid 2>/dev/null) 2>/dev/null; rm -rf /userdata/e1wifi; sync; echo OK"
		res, err := c.Shell(ctx, d.Serial, cmd)
		if err != nil {
			return "", err
		}
		if !strings.Contains(res.Out, "OK") {
			return "", fmt.Errorf("uninstall failed: %s", strings.TrimSpace(res.Err))
		}
		logf("uploader uninstalled")
		return "uploader uninstalled", nil
	case KindClock:
		cmd := "kill $(cat /tmp/e1sync.pid 2>/dev/null) 2>/dev/null; rm -f /userdata/e1sync/e1sync.sh; sync; echo OK"
		res, err := c.Shell(ctx, d.Serial, cmd)
		if err != nil {
			return "", err
		}
		if !strings.Contains(res.Out, "OK") {
			return "", fmt.Errorf("uninstall failed: %s", strings.TrimSpace(res.Err))
		}
		logf("clock script uninstalled (the boot hook is left in place)")
		return "clock script uninstalled", nil
	case KindHook:
		cmd := "rm -f /userdata/cfg/rockchip_test/auto_reboot.sh; sync; echo OK"
		res, err := c.Shell(ctx, d.Serial, cmd)
		if err != nil {
			return "", err
		}
		if !strings.Contains(res.Out, "OK") {
			return "", fmt.Errorf("uninstall failed: %s", strings.TrimSpace(res.Err))
		}
		return "boot hook removed", nil
	case KindAtvv:
		cmd := "kill $(pidof e1atvv 2>/dev/null) 2>/dev/null; rm -rf " + DestAtvvDir + "; sync; echo OK"
		res, err := c.Shell(ctx, d.Serial, cmd)
		if err != nil {
			return "", err
		}
		if !strings.Contains(res.Out, "OK") {
			return "", fmt.Errorf("uninstall failed: %s", strings.TrimSpace(res.Err))
		}
		logf("atvv daemon uninstalled")
		return "atvv daemon uninstalled", nil
	default:
		return "", fmt.Errorf("unknown program %q (want clock, hook, uploader or atvv)", kind)
	}
}

// Start launches an installed program that is not running. Nothing is written
// to the pen.
func Start(ctx context.Context, c *adb.Client, d Device, kind string, logf LogFunc) (string, error) {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	var cmd, check string
	switch kind {
	case KindClock:
		cmd = "rm -f /tmp/e1sync.pid; (setsid /bin/sh " + DestClockScript + " </dev/null >/dev/null 2>&1 &); sleep 1; true"
		check = "kill -0 $(cat /tmp/e1sync.pid 2>/dev/null) 2>/dev/null && echo RUNNING"
	case KindUploader:
		cmd = "(setsid " + DestUploader + " </dev/null >/dev/null 2>&1 &); sleep 2; true"
		check = "pidof e1wifi >/dev/null && echo RUNNING"
	case KindAtvv:
		cmd = "(setsid " + DestAtvv + " </dev/null >>" + DestAtvvLog + " 2>&1 &); sleep 2; true"
		check = "pidof e1atvv >/dev/null && echo RUNNING"
	default:
		return "", fmt.Errorf("cannot start %q (want clock, uploader or atvv)", kind)
	}
	if _, err := c.Shell(ctx, d.Serial, cmd); err != nil {
		return "", err
	}
	res, err := c.Shell(ctx, d.Serial, check)
	if err != nil {
		return "", err
	}
	if strings.Contains(res.Out, "RUNNING") {
		return "started", nil
	}
	return "did not start; reboot the pen and try again", nil
}

func pushAsset(ctx context.Context, c *adb.Client, d Device, name, dest string, logf LogFunc) error {
	data, err := assets.Bytes(name)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp("", "e1ctl-push-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	tmp.Close()
	res, err := c.Push(ctx, d.Serial, tmp.Name(), dest, 300*time.Second)
	if err != nil {
		return fmt.Errorf("pushing %s to %s: %w", name, dest, err)
	}
	if !res.OK() {
		return fmt.Errorf("pushing %s to %s failed: %s", name, dest, strings.TrimSpace(res.Err))
	}
	logf("pushed %s -> %s", name, dest)
	return nil
}

// TellUploaderAlreadyHave appends the wav paths we already copied to the pen's
// uploaded list, so the pen does not upload what we have. Paths are written as
// a length-prefixed block and appended by the device shell without
// interpolation.
func TellUploaderAlreadyHave(ctx context.Context, c *adb.Client, d Device, paths []string, logf LogFunc) error {
	if len(paths) == 0 {
		return nil
	}
	if logf == nil {
		logf = func(string, ...any) {}
	}
	var script strings.Builder
	script.WriteString("touch " + DestUploaded + "; ")
	for _, p := range paths {
		enc := encodePath(p)
		script.WriteString("grep -qxF \"" + enc + "\" " + DestUploaded + " || echo \"" + enc + "\" >> " + DestUploaded + "; ")
	}
	res, err := c.Shell(ctx, d.Serial, script.String())
	if err != nil {
		return err
	}
	logf("told the uploader about %d already-copied recordings (rc=%d)", len(paths), res.Code)
	return nil
}

// CredentialPath returns the default credentials file path, if it exists.
func CredentialPath() string {
	if p := os.Getenv("E1CTL_OSS_FILE"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "e1ctl", "oss.json")
}
