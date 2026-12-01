// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	e1app "e1ctl/internal/app"
	"e1ctl/internal/e1"
	"e1ctl/internal/store"
)

// listEntry is one row of `e1ctl list`: the pen's recording plus its sync
// state on this machine.
type listEntry struct {
	e1.Recording
	State    string `json:"state"`
	Local    string `json:"localPath,omitempty"`
	Duration string `json:"duration"`
}

func newListCmd() *cobra.Command {
	var (
		serial string
		since  string
		limit  int
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "list recordings on the pen, with their sync state",
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := app()
			if err != nil {
				return OpError(err)
			}
			defer a.Close()
			device, err := pickDevice(cmd.Context(), a, serial)
			if err != nil {
				return OpError(err)
			}
			recs, err := e1.ListReadings(cmd.Context(), a.ADB, device, a.Config.DBMode, a.Config.Timezone)
			if err != nil {
				return OpError(err)
			}
			var sinceTime time.Time
			if since != "" {
				sinceTime, err = time.Parse(time.RFC3339, since)
				if err != nil {
					return UsageError("bad --since %q: %v", since, err)
				}
			}
			local, err := a.Store.ListRecordings(cmd.Context(), store.Filter{Serial: device.Serial})
			if err != nil {
				return OpError(err)
			}
			byWav := make(map[string]store.Recording, len(local))
			for _, r := range local {
				byWav[r.WavPath] = r
			}
			entries := make([]listEntry, 0, len(recs))
			for _, r := range recs {
				if !sinceTime.IsZero() && r.Created.Before(sinceTime) {
					continue
				}
				e := listEntry{Recording: r, State: stateOf(r, byWav[r.WavPath], device, a)}
				if byWav[r.WavPath].LocalPath != "" {
					e.Local = byWav[r.WavPath].LocalPath
				}
				e.Duration = formatDuration(r.Duration)
				entries = append(entries, e)
				if limit > 0 && len(entries) >= limit {
					break
				}
			}
			if jsonOutput {
				return writeJSON(cmd, entries)
			}
			if len(entries) == 0 {
				cmd.Println("no recordings on the pen")
				return nil
			}
			for _, e := range entries {
				cmd.Printf("%-12s %-10s %6s  %s\n", e.State, e.Created.Local().Format("01-02 15:04"), e.Duration, e.Title)
				cmd.Printf("             %s\n", e.WavPath)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&serial, "device", "", "adb serial (default: first E1 found)")
	cmd.Flags().StringVar(&since, "since", "", "only recordings created after this RFC3339 time")
	cmd.Flags().IntVar(&limit, "limit", 0, "maximum number of rows")
	return cmd
}

func stateOf(r e1.Recording, local store.Recording, d e1.Device, a *e1app.App) string {
	if local.Status == store.StatusCopied && local.LocalPath != "" {
		return "copied"
	}
	if local.Status == store.StatusFailed {
		return "failed"
	}
	if r.Duration <= 0 {
		return "recording"
	}
	if r.Duration < a.Config.MinDurationSec {
		return "too-short"
	}
	return "on-pen"
}

func formatDuration(sec int) string {
	if sec <= 0 {
		return "—"
	}
	m := sec / 60
	s := sec % 60
	if m == 0 {
		return fmt.Sprintf("%ds", s)
	}
	return fmt.Sprintf("%dm%02ds", m, s)
}
