// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"e1ctl/internal/e1"
)

func writeJSON(cmd interface{ OutOrStdout() io.Writer }, v any) error {
	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func listDevices(ctx context.Context, a *App) ([]e1.Device, error) {
	return e1.List(ctx, a.ADB)
}

func pickDevice(ctx context.Context, a *App, serial string) (e1.Device, error) {
	return e1.PickWith(ctx, a.ADB, serial, e1.ClockPolicy{
		Enabled:  a.Config.SyncClock,
		MaxDrift: a.Config.ClockMaxDrift.Duration(),
	})
}

func deviceStatus(ctx context.Context, a *App, d e1.Device) e1.Status {
	return e1.GetStatus(ctx, a.ADB, d, a.Store)
}

func printStatus(cmd interface{ OutOrStdout() io.Writer }, st e1.Status) {
	w := cmd.OutOrStdout()
	d := st.Device
	if d == nil {
		fmt.Fprintln(w, "no device")
		return
	}
	fmt.Fprintf(w, "device    %s (SN %s)\n", d.Serial, d.SN)
	fmt.Fprintf(w, "model     %s\n", d.Model)
	fmt.Fprintf(w, "clock     %s\n", clockLabel(d.Clock))
	if d.Battery != nil {
		fmt.Fprintf(w, "battery   %d%%", *d.Battery)
		if d.Charging {
			fmt.Fprint(w, " (charging)")
		}
		fmt.Fprintln(w)
	}
	if d.FreeBytes != nil {
		fmt.Fprintf(w, "free      %.1f GB\n", float64(*d.FreeBytes)/(1024*1024*1024))
	}
	if d.Firmware != "" {
		fmt.Fprintf(w, "firmware  %s\n", d.Firmware)
	}
	if d.SSID != "" || d.BSSID != "" {
		fmt.Fprintf(w, "wifi      %s (%s)\n", d.SSID, d.BSSID)
	}
	if st.Programs != nil {
		p := st.Programs
		fmt.Fprintf(w, "programs  clock=%s%s uploader=%s%s%s hook=%s\n",
			p.Clock, running(p.ClockRunning), p.Uploader, running(p.UploaderRun),
			versionSuffix(p.UploaderVer), p.Hook)
	}
	fmt.Fprintf(w, "recordings %d\n", st.RecordingCount)
	if st.LastSync != nil {
		fmt.Fprintf(w, "last sync %s\n", st.LastSync.Local().Format(time.RFC3339))
	}
}

func clockLabel(c string) string {
	switch c {
	case e1.ClockSynced:
		return "synced (network-calibrated)"
	case e1.ClockRTC:
		return "rtc_ok"
	case e1.ClockEstimated:
		return "estimated (not on the network)"
	default:
		return c
	}
}

func running(b bool) string {
	if b {
		return " (running)"
	}
	return ""
}

func versionSuffix(v string) string {
	if v == "" {
		return ""
	}
	return " v" + v
}
