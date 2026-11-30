// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"e1ctl/internal/e1"
)

func newConnectCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "connect <ip:port>",
		Short: "connect to a pen over the network and show it",
		Long: "Runs `adb connect` for a pen that is advertising _e1pen._tcp but " +
			"was not auto-connected, waits for it to come online, and prints the " +
			"device. The channel is unencrypted and adbd runs as root: use it on a " +
			"trusted LAN.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := app()
			if err != nil {
				return OpError(err)
			}
			defer a.Close()
			addr := args[0]
			if _, err := a.ADB.Connect(cmd.Context(), addr); err != nil {
				return OpError(err)
			}
			if err := a.ADB.WaitDevice(cmd.Context(), addr, a.Config.Pen.ConnectTimeout.Duration()); err != nil {
				return OpError(err)
			}
			d, err := e1.Pick(cmd.Context(), a.ADB, addr)
			if err != nil {
				return OpError(err)
			}
			if jsonOutput {
				return writeJSON(cmd, d)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "connected %s (SN %s)\n", d.Serial, d.SN)
			return nil
		},
	}
	return cmd
}
