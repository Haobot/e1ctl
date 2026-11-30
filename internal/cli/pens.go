// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"e1ctl/internal/pendisco"
)

func newPensCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pens",
		Short: "list the pens the running server knows about",
		Long: "Reads the registry from `e1ctl serve` (GET /v1/pens). Network pens " +
			"appear when pen.enabled is true and the pen advertises _e1pen._tcp; " +
			"USB pens appear while adb reports them.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return OpError(err)
			}
			var pens []pendisco.Pen
			if err := getJSON(cmd.Context(), cfg, "/v1/pens", &pens); err != nil {
				return OpError(err)
			}
			if jsonOutput {
				return writeJSON(cmd, pens)
			}
			w := cmd.OutOrStdout()
			if len(pens) == 0 {
				fmt.Fprintln(w, "no pens known; is `e1ctl serve` running with pen.enabled?")
				return nil
			}
			for _, p := range pens {
				fmt.Fprintf(w, "%-16s %-10s %-22s reachable=%-5v %s\n",
					p.Name, p.Transport, p.Serial, p.Reachable, p.LastSeen.Local().Format("15:04:05"))
			}
			return nil
		},
	}
	return cmd
}
