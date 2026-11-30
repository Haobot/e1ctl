// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package cli

import (
	"github.com/spf13/cobra"

	"e1ctl/internal/mdns"
	"e1ctl/internal/pendisco"
	"e1ctl/internal/server"
	"e1ctl/internal/sync"
)

func newServeCmd() *cobra.Command {
	var addr string
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "run the local HTTP API",
		Long:  "Serves the same operations as the CLI over a local HTTP API. It binds loopback by default; set server.auth_token to expose it beyond this machine, and put it behind TLS for remote use.",
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := app()
			if err != nil {
				return OpError(err)
			}
			defer a.Close()
			sink := sync.Func(func(e sync.Event) {
				cmd.Printf("sync: %s\n", e.Kind)
			})
			logger := NewLogger(a.Config.LogLevel)
			srv := server.New(a.Config, a.ADB, a.Store, a.Worker, logger)
			srv.SetAdvertiser(mdns.NewAdvertiser(a.Config, Version, logger))
			if a.Config.Pen.Enabled {
				srv.SetPenDiscoverer(pendisco.NewDiscoverer(a.Config, a.ADB, logger))
			}
			srv.AttachSink(sink)
			if a.Config.SyncOnStart {
				go func() {
					_, _ = a.Worker.Run(cmd.Context(), sync.ConfigOptions(a.Config))
				}()
			}
			return OpError(srv.Run(cmd.Context(), addr))
		},
	}
	cmd.Flags().StringVar(&addr, "addr", "", "listen address (default from config, 127.0.0.1:8787)")
	return cmd
}
