// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package e1

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"e1ctl/internal/adb"
)

// probeCommand is the single shell invocation the Mac app sends to identify a
// pen (Pen.swift:151-160). Kept byte-identical so behaviour matches on real
// hardware; each value is echoed with a KEY= prefix or a known token.
const probeCommand = "cat /proc/device-tree/model; echo; test -f /userdata/databases/E1-DATA.db && echo HAS_DB; " +
	"grep -o 'androidboot.serialno=[^ ]*' /proc/cmdline; cat /userdata/e1sync/state/clock_status 2>/dev/null; " +
	"echo BAT=$(cat /sys/class/power_supply/battery/capacity 2>/dev/null); " +
	"echo CHG=$(cat /sys/class/power_supply/battery/status 2>/dev/null); " +
	"echo FREE=$(df /mnt/sdcard | tail -1 | awk '{print $4}'); " +
	"echo FW=$(grep -o '\"system_version\": *\"[^\"]*' /etc/sogou/system_version.info | sed 's/.*\"//'); " +
	"test -x /userdata/e1wifi/e1wifi && echo WIFI_INSTALLED; pidof e1wifi >/dev/null && echo WIFI_RUNNING; " +
	"wpa_cli status 2>/dev/null | grep -E '^(bssid|ssid)='"

// List finds every E1 currently attached over adb, probing each serial in
// state "device". A serial that does not look like an E1 is skipped.
func List(ctx context.Context, c *adb.Client) ([]Device, error) {
	if err := c.CheckBinary(); err != nil {
		return nil, err
	}
	_ = c.StartServer(ctx)
	serials, err := c.Devices(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing adb devices: %w", err)
	}
	var out []Device
	for _, serial := range serials {
		d, err := probe(ctx, c, serial)
		if err != nil {
			continue // unauthorized/offline device: not ours to report
		}
		if d != nil {
			out = append(out, *d)
		}
	}
	return out, nil
}

// Pick returns the device to operate on: the configured serial if set, else the
// first E1 found. It returns an actionable error when nothing matches.
func Pick(ctx context.Context, c *adb.Client, serial string) (Device, error) {
	return pick(ctx, c, serial)
}

// PickWith is Pick with a clock policy. When the policy is enabled, a pen whose
// clock is clearly wrong is brought in line with this host before it is
// returned, so every command that operates on a device starts from a correct
// clock. A clock that cannot be corrected does not fail the pick; the pen is
// still usable for everything else.
func PickWith(ctx context.Context, c *adb.Client, serial string, p ClockPolicy) (Device, error) {
	d, err := pick(ctx, c, serial)
	if err != nil || !p.Enabled {
		return d, err
	}
	res, cerr := SyncClock(ctx, c, d, time.Now(), p.MaxDrift)
	if cerr != nil {
		return d, nil
	}
	d.Clock = res.Now
	return d, nil
}

func pick(ctx context.Context, c *adb.Client, serial string) (Device, error) {
	devices, err := List(ctx, c)
	if err != nil {
		return Device{}, err
	}
	if len(devices) == 0 {
		return Device{}, fmt.Errorf("no E1 recorder found over adb: %s", NotConnectedAdvice(ctx, c))
	}
	if serial != "" {
		for _, d := range devices {
			if d.Serial == serial {
				return d, nil
			}
		}
		return Device{}, fmt.Errorf("device %q is not connected; found %s", serial, describeDevices(devices))
	}
	return devices[0], nil
}

// NotConnectedAdvice distinguishes "adb sees no device at all" from "devices
// are attached but none is an E1", so the message names the likely cause.
func NotConnectedAdvice(ctx context.Context, c *adb.Client) string {
	serials, err := c.Devices(ctx)
	switch {
	case err != nil:
		return "could not list adb devices"
	case len(serials) == 0:
		return "adb lists no device — plug in the USB cable, enable adb in the pen's developer menu (通用设置 → 关于本机 → 连续点「MAC 地址」→ 开发者模式 → 基本设置 → adb), and check a udev rule so your user can reach the device"
	default:
		return fmt.Sprintf("%d adb device(s) attached but none is an RK3308 with E1-DATA.db (%s)", len(serials), strings.Join(serials, ", "))
	}
}

func describeDevices(ds []Device) string {
	parts := make([]string, 0, len(ds))
	for _, d := range ds {
		parts = append(parts, d.Serial)
	}
	return strings.Join(parts, ", ")
}

// probe runs the one-shot probe and parses it into a Device, or nil when the
// serial is not an E1.
func probe(ctx context.Context, c *adb.Client, serial string) (*Device, error) {
	res, err := c.ShellTimeout(ctx, serial, probeCommand, 20*time.Second)
	if err != nil {
		return nil, err
	}
	out := res.Out
	if !strings.Contains(out, "RK3308") || !strings.Contains(out, "HAS_DB") {
		return nil, nil
	}
	lines := splitLines(out)
	value := func(key string) string {
		prefix := key + "="
		for _, ln := range lines {
			if strings.HasPrefix(ln, prefix) {
				return strings.TrimPrefix(ln, prefix)
			}
		}
		return ""
	}
	model := ""
	if len(lines) > 0 {
		// The device tree may pad the model with NULs; keep the readable part.
		model = strings.TrimRight(lines[0], "\x00 ")
	}
	sn := serial
	if idx := strings.Index(out, "androidboot.serialno="); idx >= 0 {
		rest := out[idx+len("androidboot.serialno="):]
		if cut := strings.IndexAny(rest, "\n "); cut >= 0 {
			rest = rest[:cut]
		}
		if rest != "" {
			sn = rest
		}
	}
	clock := ClockUnknown
	for _, want := range []string{ClockSynced, ClockRTC, ClockEstimated} {
		for _, ln := range lines {
			if ln == want {
				clock = want
				break
			}
		}
		if clock != ClockUnknown {
			break
		}
	}
	d := &Device{
		Serial:   serial,
		SN:       sn,
		Model:    model,
		Clock:    clock,
		Firmware: value("FW"),
		SSID:     value("ssid"),
		BSSID:    strings.ToLower(value("bssid")),
		LastSeen: time.Now(),
	}
	if v := value("BAT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			d.Battery = &n
		}
	}
	d.Charging = Charging(value("CHG"))
	if v := value("FREE"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			free := n * 1024
			d.FreeBytes = &free
		}
	}
	for _, ln := range lines {
		switch ln {
		case "WIFI_INSTALLED":
			d.Uploader = true
		case "WIFI_RUNNING":
			d.UploaderRun = true
		}
	}
	return d, nil
}

func splitLines(s string) []string {
	raw := strings.Split(s, "\n")
	out := make([]string, 0, len(raw))
	for _, ln := range raw {
		out = append(out, strings.TrimRight(ln, "\r"))
	}
	return out
}
