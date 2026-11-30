// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"context"
	"net"
	"strconv"
	"sync"
	"time"
)

type wifiInfo struct {
	Up    bool     `json:"up"`
	Addrs []string `json:"addrs"`
}

type healthJSON struct {
	OK      bool   `json:"ok"`
	Version string `json:"version,omitempty"`
	Error   string `json:"error,omitempty"`
}

type hostJSON struct {
	Instance string            `json:"instance"`
	Host     string            `json:"host"`
	Addr     string            `json:"addr"`
	Addrs    []string          `json:"addrs"`
	Port     int               `json:"port"`
	TXT      map[string]string `json:"txt"`
	Health   *healthJSON       `json:"health,omitempty"`
}

type hostsResponse struct {
	WiFi    wifiInfo   `json:"wifi"`
	Service string     `json:"service"`
	Hosts   []hostJSON `json:"hosts"`
	Error   string     `json:"error,omitempty"`
}

// collectHosts browses once and probes each host's /healthz in parallel.
func collectHosts(ctx context.Context, cfg config) hostsResponse {
	resp := hostsResponse{Service: cfg.Service, Hosts: []hostJSON{}}
	nets, up := localNetworksFn(cfg.Interface)
	resp.WiFi.Up = up
	for _, n := range nets {
		resp.WiFi.Addrs = append(resp.WiFi.Addrs, n.IP.String())
	}
	if !up {
		return resp
	}
	hosts, err := browseFn(ctx, cfg.Service, cfg.Domain, cfg.Interface, cfg.BrowseTimeout)
	if err != nil {
		resp.Error = err.Error()
		return resp
	}
	if len(hosts) == 0 {
		return resp
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, h := range hosts {
		addr := chooseAddr(h.Addrs, nets)
		resp.Hosts = append(resp.Hosts, hostJSON{
			Instance: h.Instance,
			Host:     h.Host,
			Addr:     addr,
			Addrs:    h.Addrs,
			Port:     h.Port,
			TXT:      h.TXT,
		})
		i := len(resp.Hosts) - 1
		target := addr
		if target == "" {
			if len(h.Addrs) == 0 {
				continue
			}
			target = h.Addrs[0]
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := newClient(net.JoinHostPort(target, strconv.Itoa(h.Port)), cfg.TokenFile, 2*time.Second)
			pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			var hj *healthJSON
			health, err := c.Health(pctx)
			switch {
			case err != nil:
				hj = &healthJSON{Error: err.Error()}
			default:
				hj = &healthJSON{OK: health["ok"] == true}
				if v, ok := health["version"].(string); ok {
					hj.Version = v
				}
			}
			mu.Lock()
			resp.Hosts[i].Health = hj
			mu.Unlock()
		}()
	}
	wg.Wait()
	return resp
}
