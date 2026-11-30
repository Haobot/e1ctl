// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package cli

import (
	"context"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/grandcat/zeroconf"
	"github.com/spf13/cobra"
)

// discoverHost is one row of `e1ctl discover`.
type discoverHost struct {
	Instance string            `json:"instance"`
	Service  string            `json:"service"`
	Host     string            `json:"host"`
	Addrs    []string          `json:"addrs"`
	Port     int               `json:"port"`
	TXT      map[string]string `json:"txt"`
}

func newDiscoverCmd() *cobra.Command {
	var (
		service string
		domain  string
		iface   string
		timeout time.Duration
	)
	cmd := &cobra.Command{
		Use:   "discover",
		Short: "find e1ctl instances on the LAN over mDNS",
		Long: "Browse DNS-SD for an e1ctl service and print the instances found. " +
			"It only needs the configuration file; it does not open the store or require adb.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return OpError(err)
			}
			if service == "" {
				service = cfg.MDNS.Service
			}
			if domain == "" {
				domain = cfg.MDNS.Domain
			}
			var traffic zeroconf.IPType = zeroconf.IPv4
			if cfg.MDNS.IPv6 {
				traffic = zeroconf.IPv4AndIPv6
			}
			opts := []zeroconf.ClientOption{zeroconf.SelectIPTraffic(traffic)}
			if iface != "" {
				ifaces, err := net.Interfaces()
				if err != nil {
					return OpError(err)
				}
				var match []net.Interface
				for _, ifi := range ifaces {
					if ifi.Name == iface {
						match = []net.Interface{ifi}
						break
					}
				}
				if len(match) == 0 {
					return OpError(fmt.Errorf("interface %q not found", iface))
				}
				opts = append(opts, zeroconf.SelectIfaces(match))
			}
			resolver, err := zeroconf.NewResolver(opts...)
			if err != nil {
				return OpError(err)
			}
			entries := make(chan *zeroconf.ServiceEntry, 32)
			ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
			defer cancel()
			if err := resolver.Browse(ctx, service, domain, entries); err != nil {
				return OpError(err)
			}
			hosts := dedupeDiscover(entries)
			if jsonOutput {
				if hosts == nil {
					hosts = []discoverHost{}
				}
				return writeJSON(cmd, hosts)
			}
			printDiscover(cmd, hosts)
			return nil
		},
	}
	cmd.Flags().StringVar(&service, "service", "", "service type (default from config, _e1ctl._tcp)")
	cmd.Flags().StringVar(&domain, "domain", "", "domain (default from config, local.)")
	cmd.Flags().StringVar(&iface, "interface", "", "interface to browse on")
	cmd.Flags().DurationVar(&timeout, "timeout", 5*time.Second, "how long to browse")
	return cmd
}

// dedupeDiscover drains the browse channel and collapses repeat entries by
// instance, host, service, port and address set.
func dedupeDiscover(entries <-chan *zeroconf.ServiceEntry) []discoverHost {
	seen := map[string]bool{}
	var out []discoverHost
	for e := range entries {
		addrs := append(ipStrings(e.AddrIPv4), ipStrings(e.AddrIPv6)...)
		if addrs == nil {
			addrs = []string{}
		}
		key := e.Instance + "|" + e.HostName + "|" + e.Service + "|" +
			fmt.Sprint(e.Port) + "|" + strings.Join(addrs, ",")
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, discoverHost{
			Instance: e.Instance,
			Service:  e.Service,
			Host:     e.HostName,
			Addrs:    addrs,
			Port:     e.Port,
			TXT:      txtMap(e.Text),
		})
	}
	return out
}

func ipStrings(ips []net.IP) []string {
	if len(ips) == 0 {
		return nil
	}
	out := make([]string, 0, len(ips))
	for _, ip := range ips {
		out = append(out, ip.String())
	}
	return out
}

func txtMap(text []string) map[string]string {
	m := make(map[string]string, len(text))
	for _, s := range text {
		if i := strings.Index(s, "="); i >= 0 {
			m[s[:i]] = s[i+1:]
		} else {
			m[s] = ""
		}
	}
	return m
}

func printDiscover(cmd interface{ OutOrStdout() io.Writer }, hosts []discoverHost) {
	w := cmd.OutOrStdout()
	if len(hosts) == 0 {
		fmt.Fprintln(w, "no e1ctl found")
		return
	}
	for _, h := range hosts {
		fmt.Fprintf(w, "%s  %s  %s  port %d", h.Instance, h.Host, strings.Join(h.Addrs, ", "), h.Port)
		if v := h.TXT["version"]; v != "" {
			fmt.Fprintf(w, "  version %s", v)
		}
		fmt.Fprintln(w)
	}
}
