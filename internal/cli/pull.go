// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	e1app "e1ctl/internal/app"
	"e1ctl/internal/e1"
	"e1ctl/internal/store"
)

func newPullCmd() *cobra.Command {
	var (
		serial string
		output string
		device string
	)
	cmd := &cobra.Command{
		Use:   "pull <id>",
		Short: "copy one recording to this machine",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := app()
			if err != nil {
				return OpError(err)
			}
			defer a.Close()
			d, err := pickDevice(cmd.Context(), a, serial)
			if err != nil {
				return OpError(err)
			}
			rec, err := findRecording(cmd.Context(), a, d, args[0])
			if err != nil {
				return OpError(err)
			}
			opts := e1.CopyOptions{
				AudioDir:    a.Config.AudioDir,
				DeviceName:  a.Config.DeviceName,
				Clock:       d.Clock,
				Timezone:    a.Config.Timezone,
				PullTimeout: a.Config.PullTimeout.Duration(),
			}
			if output != "" || device != "" {
				// --output overrides the audio root; the device folder and the
				// yyyy-MM subfolder still apply.
				if output != "" {
					opts.AudioDir = output
				}
				if device != "" {
					opts.DeviceName = device
				}
			}
			wav, mp3, err := e1.PullRecording(cmd.Context(), a.ADB, d, rec, opts)
			if err != nil {
				return OpError(err)
			}
			// A manual pull must be remembered, exactly as a sync copy is, so a
			// later sync does not treat the recording as new.
			// The same rule sync uses: a reset clock or a pre-2024 recording
			// makes the timestamp untrustworthy.
			uncertain := rec.Created.IsZero() || rec.Created.Year() < 2024 || d.Clock == e1.ClockEstimated
			_ = a.Store.UpsertRecording(cmd.Context(), store.Recording{
				ID: rec.ID, Serial: d.Serial, WavPath: rec.WavPath, Title: rec.Title,
				Type: rec.Type, Created: rec.Created, DurationSec: rec.Duration,
				LocalPath: wav, TimeUncertain: uncertain, Status: store.StatusCopied,
				Updated: time.Now().UTC(),
			})
			_ = a.Store.AddSet(cmd.Context(), d.Serial, store.SetHandled, e1.BaseName(rec.WavPath))
			if jsonOutput {
				return writeJSON(cmd, map[string]string{"wav": wav, "mp3": mp3})
			}
			cmd.Println(wav)
			if mp3 != "" {
				cmd.Println(mp3)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&serial, "device", "", "adb serial (default: first E1 found)")
	cmd.Flags().StringVar(&output, "output", "", "destination directory (default: the audio dir layout)")
	cmd.Flags().StringVar(&device, "as-device", "", "device folder name under --output")
	return cmd
}

// findRecording resolves an id, a wav path, or a local file name to a pen
// recording.
func findRecording(ctx context.Context, a *e1app.App, d e1.Device, want string) (e1.Recording, error) {
	recs, err := e1.ListReadings(ctx, a.ADB, d, a.Config.DBMode, a.Config.Timezone)
	if err != nil {
		return e1.Recording{}, err
	}
	for _, r := range recs {
		if r.ID == want || r.WavPath == want || e1.BaseName(r.WavPath) == want {
			return r, nil
		}
	}
	// A recording we already copied may no longer be on the pen.
	if rec, ok, err := a.Store.Recording(ctx, want); err == nil && ok {
		return e1.Recording{
			ID: rec.ID, Title: rec.Title, Type: rec.Type, Created: rec.Created,
			Duration: rec.DurationSec, WavPath: rec.WavPath,
		}, nil
	}
	return e1.Recording{}, fmt.Errorf("no recording matches %q", want)
}
