// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package cli

import (
	"net"
	"reflect"
	"testing"

	"github.com/grandcat/zeroconf"
)

func discoverEntry(instance, host string, port int, ips ...string) *zeroconf.ServiceEntry {
	e := &zeroconf.ServiceEntry{
		ServiceRecord: *zeroconf.NewServiceRecord(instance, "_e1ctl._tcp", "local."),
		HostName:      host,
		Port:          port,
		Text:          []string{"path=/v1", "version=0.2.0", "auth=required"},
	}
	for _, s := range ips {
		e.AddrIPv4 = append(e.AddrIPv4, net.ParseIP(s))
	}
	return e
}

func TestDedupeDiscover(t *testing.T) {
	entries := make(chan *zeroconf.ServiceEntry, 3)
	entries <- discoverEntry("living-room", "myhost.local.", 8787, "192.0.2.10")
	entries <- discoverEntry("living-room", "myhost.local.", 8787, "192.0.2.10")
	entries <- discoverEntry("office", "other.local.", 8788, "192.0.2.11")
	close(entries)

	got := dedupeDiscover(entries)
	if len(got) != 2 {
		t.Fatalf("hosts = %d, want 2", len(got))
	}
	if got[0].Instance != "living-room" || got[0].Host != "myhost.local." || got[0].Port != 8787 {
		t.Errorf("first host = %+v", got[0])
	}
	if !reflect.DeepEqual(got[0].Addrs, []string{"192.0.2.10"}) {
		t.Errorf("addrs = %v", got[0].Addrs)
	}
	if got[0].TXT["version"] != "0.2.0" || got[0].TXT["path"] != "/v1" || got[0].TXT["auth"] != "required" {
		t.Errorf("txt = %v", got[0].TXT)
	}
	if got[1].Instance != "office" {
		t.Errorf("second host = %+v", got[1])
	}
}

func TestDedupeDiscoverEmpty(t *testing.T) {
	entries := make(chan *zeroconf.ServiceEntry)
	close(entries)
	if got := dedupeDiscover(entries); got != nil {
		t.Errorf("hosts = %v, want nil", got)
	}
}

func TestTXTMap(t *testing.T) {
	got := txtMap([]string{"a=1", "b", "c=with=equals"})
	want := map[string]string{"a": "1", "b": "", "c": "with=equals"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("txtMap = %v, want %v", got, want)
	}
}
