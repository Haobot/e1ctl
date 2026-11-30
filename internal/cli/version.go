// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package cli

import (
	"github.com/spf13/cobra"

	"e1ctl/internal/version"
)

// Version is the e1ctl release.
const Version = version.Version

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "print the version",
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.Println("e1ctl " + Version)
			return nil
		},
	}
}
