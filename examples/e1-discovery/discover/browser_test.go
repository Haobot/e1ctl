// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"net"
	"reflect"
	"testing"
)

func mustIPNet(t *testing.T, s string) *net.IPNet {
	t.Helper()
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestChooseAddr(t *testing.T) {
	local := []*net.IPNet{mustIPNet(t, "192.0.2.0/24"), mustIPNet(t, "10.0.0.0/8")}
	for _, tc := range []struct {
		name       string
		advertised []string
		want       string
	}{
		{"same subnet first", []string{"192.0.2.10", "10.1.2.3"}, "192.0.2.10"},
		{"second matches", []string{"8.8.8.8", "10.1.2.3"}, "10.1.2.3"},
		{"no match falls back", []string{"8.8.8.8"}, "8.8.8.8"},
		{"empty", nil, ""},
	} {
		if got := chooseAddr(tc.advertised, local); got != tc.want {
			t.Errorf("%s: chooseAddr = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestTxtMap(t *testing.T) {
	got := txtMap([]string{"a=1", "b", "c=with=equals"})
	want := map[string]string{"a": "1", "b": "", "c": "with=equals"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("txtMap = %v, want %v", got, want)
	}
}

func TestLocalNetworksLoopback(t *testing.T) {
	nets, up := localNetworks("lo")
	if !up {
		t.Skip("loopback is down on this host")
	}
	if len(nets) == 0 {
		t.Error("no loopback networks")
	}
}
