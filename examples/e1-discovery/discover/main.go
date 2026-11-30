// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"
)

func main() {
	log.SetFlags(log.LstdFlags)
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "browse":
		os.Exit(browseCmd(os.Args[2:]))
	case "serve":
		os.Exit(serveCmd(os.Args[2:]))
	case "advertise":
		os.Exit(advertiseCmd(os.Args[2:]))
	default:
		fmt.Fprintf(os.Stderr, "e1discovery: unknown command %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: discover-arm64 browse|serve|advertise [flags]")
}

func browseCmd(args []string) int {
	cfg := loadConfig()
	fs := flag.NewFlagSet("browse", flag.ContinueOnError)
	service := fs.String("service", cfg.Service, "service type")
	domain := fs.String("domain", cfg.Domain, "domain")
	iface := fs.String("iface", cfg.Interface, "interface")
	timeout := fs.Duration("timeout", 5*time.Second, "browse timeout")
	jsonOut := fs.Bool("json", false, "JSON output")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	hosts, err := browseFn(context.Background(), *service, *domain, *iface, *timeout)
	if err != nil {
		fmt.Fprintln(os.Stderr, "browse:", err)
		return 1
	}
	if *jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(hosts); err != nil {
			return 1
		}
		return 0
	}
	if len(hosts) == 0 {
		fmt.Println("no e1ctl found")
		return 0
	}
	for _, h := range hosts {
		fmt.Printf("%s  %s  %s  port %d\n", h.Instance, h.Host, strings.Join(h.Addrs, ", "), h.Port)
	}
	return 0
}
