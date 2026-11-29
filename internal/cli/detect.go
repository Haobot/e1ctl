// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package cli

import (
	"github.com/spf13/cobra"

	"e1ctl/internal/e1"
)

func newDetectCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "detect",
		Short: "list E1 recorders found over adb",
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := app()
			if err != nil {
				return OpError(err)
			}
			defer a.Close()
			devices, err := listDevices(cmd.Context(), a)
			if err != nil {
				return OpError(err)
			}
			if jsonOutput {
				return writeJSON(cmd, devices)
			}
			if len(devices) == 0 {
				cmd.Printf("no E1 recorder found (%s)\n", e1.NotConnectedAdvice(cmd.Context(), a.ADB))
				return nil
			}
			for _, d := range devices {
				cmd.Printf("%s  SN %s  %s  clock=%s", d.Serial, d.SN, d.Model, d.Clock)
				if d.Battery != nil {
					cmd.Printf("  battery=%d%%", *d.Battery)
				}
				if d.Charging {
					cmd.Print("  charging")
				}
				if d.SSID != "" {
					cmd.Printf("  wifi=%s", d.SSID)
				}
				cmd.Println()
			}
			return nil
		},
	}
}

func newStatusCmd() *cobra.Command {
	var serial string
	cmd := &cobra.Command{
		Use:   "status",
		Short: "show the pen's battery, clock, WiFi, uploader and free space",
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
			st := deviceStatus(cmd.Context(), a, device)
			if jsonOutput {
				return writeJSON(cmd, st)
			}
			printStatus(cmd, st)
			return nil
		},
	}
	cmd.Flags().StringVar(&serial, "device", "", "adb serial (default: first E1 found)")
	return cmd
}
