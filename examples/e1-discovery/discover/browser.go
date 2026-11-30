// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/grandcat/zeroconf"
)

// Host is one discovered e1ctl instance.
type Host struct {
	Instance string            `json:"instance"`
	Host     string            `json:"host"`
	Addrs    []string          `json:"addrs"`
	Port     int               `json:"port"`
	TXT      map[string]string `json:"txt"`
}

// browseFn is a variable so tests can stub discovery.
var browseFn = browse

// localNetworksFn is a variable so tests can stub the local interface.
var localNetworksFn = localNetworks

// browse resolves service instances once with a fresh resolver. A resolver
// cannot be reused after its context is cancelled, so every call creates one.
func browse(ctx context.Context, service, domain, iface string, timeout time.Duration) ([]Host, error) {
	opts := []zeroconf.ClientOption{zeroconf.SelectIPTraffic(zeroconf.IPv4)}
	if iface != "" {
		ifaces, err := net.Interfaces()
		if err != nil {
			return nil, err
		}
		var match []net.Interface
		for _, ifi := range ifaces {
			if ifi.Name == iface {
				match = []net.Interface{ifi}
				break
			}
		}
		if len(match) == 0 {
			return nil, fmt.Errorf("interface %q not found", iface)
		}
		opts = append(opts, zeroconf.SelectIfaces(match))
	}
	resolver, err := zeroconf.NewResolver(opts...)
	if err != nil {
		return nil, err
	}
	entries := make(chan *zeroconf.ServiceEntry, 32)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := resolver.Browse(ctx, service, domain, entries); err != nil {
		return nil, err
	}
	var hosts []Host
	seen := map[string]bool{}
	for e := range entries {
		h := Host{Instance: e.Instance, Host: e.HostName, Port: e.Port, TXT: txtMap(e.Text)}
		for _, ip := range e.AddrIPv4 {
			h.Addrs = append(h.Addrs, ip.String())
		}
		for _, ip := range e.AddrIPv6 {
			h.Addrs = append(h.Addrs, ip.String())
		}
		key := h.Instance + "|" + h.Host + "|" + fmt.Sprint(h.Port) + "|" + strings.Join(h.Addrs, ",")
		if seen[key] {
			continue
		}
		seen[key] = true
		hosts = append(hosts, h)
	}
	return hosts, nil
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

// chooseAddr returns the advertised address on the same subnet as the local
// networks, or the first advertised address.
func chooseAddr(advertised []string, local []*net.IPNet) string {
	if len(advertised) == 0 {
		return ""
	}
	for _, a := range advertised {
		ip := net.ParseIP(a)
		if ip == nil {
			continue
		}
		for _, n := range local {
			if n.Contains(ip) {
				return a
			}
		}
	}
	return advertised[0]
}

// localNetworks returns the interface's networks and whether it is up.
func localNetworks(iface string) ([]*net.IPNet, bool) {
	ifi, err := net.InterfaceByName(iface)
	if err != nil {
		return nil, false
	}
	addrs, err := ifi.Addrs()
	if err != nil {
		return nil, false
	}
	var nets []*net.IPNet
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok {
			nets = append(nets, n)
		}
	}
	return nets, ifi.Flags&net.FlagUp != 0
}
