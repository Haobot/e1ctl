// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	e1app "e1ctl/internal/app"
	"e1ctl/internal/config"
	"e1ctl/internal/e1"
)

func writeJSON(cmd interface{ OutOrStdout() io.Writer }, v any) error {
	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// serverURL returns the API base URL from the configuration.
func serverURL(cfg config.Config) string {
	addr := strings.TrimRight(cfg.Server.Addr, "/")
	if strings.HasPrefix(addr, "http://") || strings.HasPrefix(addr, "https://") {
		return addr
	}
	return "http://" + addr
}

// getJSON fetches path from the running API and decodes the JSON body.
func getJSON(ctx context.Context, cfg config.Config, path string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, serverURL(cfg)+path, nil)
	if err != nil {
		return err
	}
	if cfg.Server.AuthToken != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.Server.AuthToken)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("server returned %s", res.Status)
	}
	return json.NewDecoder(res.Body).Decode(dst)
}

func listDevices(ctx context.Context, a *e1app.App) ([]e1.Device, error) {
	return e1.List(ctx, a.ADB)
}

func pickDevice(ctx context.Context, a *e1app.App, serial string) (e1.Device, error) {
	return e1.PickWith(ctx, a.ADB, serial, e1.ClockPolicy{
		Enabled:  a.Config.SyncClock,
		MaxDrift: a.Config.ClockMaxDrift.Duration(),
	})
}

func deviceStatus(ctx context.Context, a *e1app.App, d e1.Device) e1.Status {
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
		fmt.Fprintf(w, "programs  clock=%s%s uploader=%s%s%s hook=%s atvv=%s%s\n",
			p.Clock, running(p.ClockRunning), p.Uploader, running(p.UploaderRun),
			versionSuffix(p.UploaderVer), p.Hook, p.Atvv, running(p.AtvvRun))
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
