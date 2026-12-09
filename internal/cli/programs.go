// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"e1ctl/internal/e1"
)

func newProgramsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "programs",
		Short: "manage the helper programs installed on the pen",
	}
	cmd.AddCommand(newProgramsListCmd())
	cmd.AddCommand(newProgramsInstallCmd())
	cmd.AddCommand(newProgramsUninstallCmd())
	cmd.AddCommand(newProgramsStartCmd())
	return cmd
}

func newProgramsListCmd() *cobra.Command {
	var serial string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "show which programs are installed and whether they match this binary",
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
			p, err := e1.ProgramsOf(cmd.Context(), a.ADB, d)
			if err != nil {
				return OpError(err)
			}
			if jsonOutput {
				return writeJSON(cmd, p)
			}
			cmd.Printf("clock    %-10s %s\n", p.Clock, running(p.ClockRunning))
			cmd.Printf("uploader %-10s %s", p.Uploader, running(p.UploaderRun))
			if p.UploaderVer != "" {
				cmd.Printf(" v%s", p.UploaderVer)
			}
			cmd.Println()
			cmd.Printf("hook     %s\n", p.Hook)
			cmd.Printf("atvv     %-10s %s\n", p.Atvv, running(p.AtvvRun))
			return nil
		},
	}
	cmd.Flags().StringVar(&serial, "device", "", "adb serial (default: first E1 found)")
	return cmd
}

func newProgramsInstallCmd() *cobra.Command {
	var (
		serial  string
		ossFile string
	)
	cmd := &cobra.Command{
		Use:   "install <clock|uploader|hook|atvv>",
		Short: "install or update a program on the pen",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			kind := args[0]
			if kind != e1.KindClock && kind != e1.KindUploader && kind != e1.KindHook && kind != e1.KindAtvv {
				return UsageError("unknown program %q (want clock, uploader, hook or atvv)", kind)
			}
			a, err := app()
			if err != nil {
				return OpError(err)
			}
			defer a.Close()
			d, err := pickDevice(cmd.Context(), a, serial)
			if err != nil {
				return OpError(err)
			}
			creds, err := e1.LoadCredentials(ossFile)
			if err != nil {
				return OpError(err)
			}
			msg, err := e1.Install(cmd.Context(), a.ADB, d, e1.InstallOptions{
				Kind: kind, Credentials: creds,
				Log: func(format string, args ...any) { cmd.Printf("  "+format+"\n", args...) },
			})
			if err != nil {
				return OpError(err)
			}
			cmd.Println(msg)
			return nil
		},
	}
	cmd.Flags().StringVar(&serial, "device", "", "adb serial (default: first E1 found)")
	cmd.Flags().StringVar(&ossFile, "oss-file", "", "credentials file for the uploader (default $E1CTL_OSS_FILE)")
	return cmd
}

func newProgramsUninstallCmd() *cobra.Command {
	var serial string
	cmd := &cobra.Command{
		Use:   "uninstall <clock|uploader|hook|atvv>",
		Short: "remove a program from the pen",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			kind := args[0]
			if kind != e1.KindClock && kind != e1.KindUploader && kind != e1.KindHook && kind != e1.KindAtvv {
				return UsageError("unknown program %q (want clock, uploader, hook or atvv)", kind)
			}
			a, err := app()
			if err != nil {
				return OpError(err)
			}
			defer a.Close()
			d, err := pickDevice(cmd.Context(), a, serial)
			if err != nil {
				return OpError(err)
			}
			msg, err := e1.Uninstall(cmd.Context(), a.ADB, d, kind,
				func(format string, args ...any) { cmd.Printf("  "+format+"\n", args...) })
			if err != nil {
				return OpError(err)
			}
			cmd.Println(msg)
			return nil
		},
	}
	cmd.Flags().StringVar(&serial, "device", "", "adb serial (default: first E1 found)")
	return cmd
}

func newProgramsStartCmd() *cobra.Command {
	var serial string
	cmd := &cobra.Command{
		Use:   "start <clock|uploader|atvv>",
		Short: "start an installed program that is not running",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			kind := args[0]
			if kind != e1.KindClock && kind != e1.KindUploader && kind != e1.KindAtvv {
				return UsageError("cannot start %q (want clock, uploader or atvv)", kind)
			}
			a, err := app()
			if err != nil {
				return OpError(err)
			}
			defer a.Close()
			d, err := pickDevice(cmd.Context(), a, serial)
			if err != nil {
				return OpError(err)
			}
			msg, err := e1.Start(cmd.Context(), a.ADB, d, kind,
				func(format string, args ...any) { cmd.Printf("  "+format+"\n", args...) })
			if err != nil {
				return OpError(err)
			}
			cmd.Println(msg)
			return nil
		},
	}
	cmd.Flags().StringVar(&serial, "device", "", "adb serial (default: first E1 found)")
	return cmd
}

var _ = fmt.Sprintf
