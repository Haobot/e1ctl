// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"e1ctl/internal/e1"
	"e1ctl/internal/sync"
)

func newSyncCmd() *cobra.Command {
	var (
		serial      string
		minDuration int
		dryRun      bool
		quiet       bool
	)
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "copy new recordings from the pen to this machine",
		Long:  "Copies recordings that are finished, at least --min-duration seconds long, not already on this machine, and not seen at the pen's first connection. Files land in <audio_dir>/<device>/yyyy-MM/.",
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := app()
			if err != nil {
				return OpError(err)
			}
			defer a.Close()
			opts := sync.Options{
				Serial:        serial,
				MinDuration:   minDuration,
				DryRun:        dryRun,
				DeviceName:    a.Config.DeviceName,
				Timezone:      a.Config.Timezone,
				DBMode:        a.Config.DBMode,
				AudioDir:      a.Config.AudioDir,
				PullTimeout:   a.Config.PullTimeout.Duration(),
				SyncClock:     a.Config.SyncClock,
				ClockMaxDrift: a.Config.ClockMaxDrift.Duration(),
			}
			var out interface{ Write([]byte) (int, error) }
			out = cmd.OutOrStdout()
			if !quiet && !jsonOutput {
				a.Worker.SetSink(sync.Func(func(e sync.Event) { printEvent(out, e) }))
			}
			if a.SyncOnStart {
				go func() {
					_, _ = a.Worker.Run(context.Background(), opts)
				}()
			}
			sum, err := a.Worker.Run(cmd.Context(), opts)
			if err != nil {
				return OpError(err)
			}
			if jsonOutput {
				return writeJSON(cmd, sum)
			}
			if !quiet {
				printSummary(cmd, sum, dryRun)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&serial, "device", "", "adb serial (default: first E1 found)")
	cmd.Flags().IntVar(&minDuration, "min-duration", 0, "minimum recording length in seconds (default: config min_duration_sec)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show what would be copied without copying")
	cmd.Flags().BoolVar(&quiet, "quiet", false, "only print the summary")
	return cmd
}

func printEvent(w interface{ Write([]byte) (int, error) }, e sync.Event) {
	switch e.Kind {
	case sync.EventDetecting:
		fmt.Fprintln(w, "detecting the pen…")
	case sync.EventListing:
		fmt.Fprintln(w, "reading the recording list…")
	case sync.EventCopying:
		file, _ := e.Fields["file"].(string)
		done, _ := e.Fields["done"].(int)
		total, _ := e.Fields["total"].(int)
		fmt.Fprintf(w, "copying %s (%d/%d)\n", file, done+1, total)
	case sync.EventDone:
		fmt.Fprintln(w, "done")
	case sync.EventFailed:
		msg, _ := e.Fields["error"].(string)
		if msg == "" {
			msg = "failed"
		}
		fmt.Fprintf(w, "failed: %s\n", msg)
	case sync.EventClock:
		if msg, _ := e.Fields["error"].(string); msg != "" {
			fmt.Fprintf(w, "clock: %s\n", msg)
		} else if changed, _ := e.Fields["changed"].(bool); changed {
			fmt.Fprintf(w, "clock: set from this machine (was off by %s)\n", e.Fields["drift"])
		}
	}
}

func printSummary(cmd *cobra.Command, sum sync.Summary, dryRun bool) {
	if dryRun {
		cmd.Printf("dry run: %d recording(s) would be copied\n", len(sum.Plan))
		for _, p := range sum.Plan {
			cmd.Printf("  %s\n", p)
		}
		for _, s := range sum.Skipped {
			cmd.Printf("  skip %s\n", s)
		}
		return
	}
	cmd.Printf("copied %d recording(s)", sum.Added)
	if sum.Before > 0 {
		cmd.Printf(", %d were already on the pen at first sight", sum.Before)
	}
	if sum.StillRecording > 0 {
		cmd.Printf(", %d still recording", sum.StillRecording)
	}
	if sum.TooShort > 0 {
		cmd.Printf(", %d too short", sum.TooShort)
	}
	cmd.Println()
	for _, f := range sum.Failed {
		cmd.Printf("  failed %s\n", f)
	}
}

var _ = e1.Recording{}
