// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	e1app "e1ctl/internal/app"
	"e1ctl/internal/config"
)

var (
	jsonOutput bool
	cfgFile    string
)

// NewRootCmd builds the e1ctl command tree.
func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "e1ctl",
		Short:         "Control a Sogou E1 recorder over USB (adb)",
		Long:          "e1ctl detects a Sogou E1 recorder over adb, lists its recordings, copies new ones to this machine, manages the pen's helper programs, and serves the same operations over a local HTTP API.",
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       Version,
	}
	root.PersistentFlags().BoolVar(&jsonOutput, "json", false, "machine-readable output")
	root.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default ~/.config/e1ctl/config.yaml)")
	root.SetVersionTemplate("e1ctl " + Version + "\n")

	root.AddCommand(newDetectCmd())
	root.AddCommand(newStatusCmd())
	root.AddCommand(newListCmd())
	root.AddCommand(newSyncCmd())
	root.AddCommand(newPullCmd())
	root.AddCommand(newProgramsCmd())
	root.AddCommand(newServeCmd())
	root.AddCommand(newDiscoverCmd())
	root.AddCommand(newPensCmd())
	root.AddCommand(newConnectCmd())
	root.AddCommand(newVersionCmd())
	return root
}

// Execute runs the command tree and returns the process exit code.
func Execute() int {
	ctx, cancel := e1app.Ctx()
	defer cancel()
	root := NewRootCmd()
	root.SetContext(ctx)
	root.SetOut(os.Stdout)
	root.SetErr(os.Stderr)
	err := root.ExecuteContext(ctx)
	if err == nil {
		return 0
	}
	fmt.Fprintln(os.Stderr, "e1ctl:", err)
	var ee *ExitError
	if AsExitError(err, &ee) {
		return ee.Code
	}
	// Flag parsing and argument validation are usage errors (exit 2); an
	// operational failure is reported by the command itself as an ExitError.
	if errors.Is(err, flag.ErrHelp) || strings.Contains(err.Error(), "unknown flag") ||
		strings.Contains(err.Error(), "unknown command") ||
		strings.Contains(err.Error(), "accepts") ||
		strings.Contains(err.Error(), "requires") {
		return 2
	}
	return 1
}

// AsExitError reports whether err is or wraps an ExitError.
func AsExitError(err error, target **ExitError) bool {
	for err != nil {
		if ee, ok := err.(*ExitError); ok {
			*target = ee
			return true
		}
		unwrapper, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = unwrapper.Unwrap()
	}
	return false
}

// loadConfig honours --config and the environment.
func loadConfig() (config.Config, error) {
	if cfgFile != "" {
		return config.LoadFrom(cfgFile)
	}
	return config.Load()
}

// app builds the runtime for a command that needs the store.
func app() (*e1app.App, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, err
	}
	return e1app.New(cfg)
}
