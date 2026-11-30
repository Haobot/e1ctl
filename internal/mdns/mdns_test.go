// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package mdns

import (
	"io"
	"log"
	"net"
	"reflect"
	"strings"
	"testing"

	"github.com/grandcat/zeroconf"

	"e1ctl/internal/config"
)

func tcpAddr(ip string, port int) *net.TCPAddr {
	return &net.TCPAddr{IP: net.ParseIP(ip), Port: port}
}

func TestShouldAdvertise(t *testing.T) {
	enabled := config.Default()
	enabled.MDNS.Enabled = true
	enabled.Server.AuthToken = "tok"
	noToken := config.Default()
	noToken.MDNS.Enabled = true
	disabled := config.Default()
	disabled.Server.AuthToken = "tok"

	for _, tc := range []struct {
		name string
		cfg  config.Config
		addr net.Addr
		want bool
	}{
		{"lan", enabled, tcpAddr("192.168.1.10", 8787), true},
		{"unspecified v4", enabled, tcpAddr("0.0.0.0", 8787), true},
		{"unspecified v6", enabled, tcpAddr("::", 0), true},
		{"loopback", enabled, tcpAddr("127.0.0.1", 8787), false},
		{"no token", noToken, tcpAddr("192.168.1.10", 8787), false},
		{"disabled", disabled, tcpAddr("192.168.1.10", 8787), false},
	} {
		if got := ShouldAdvertise(tc.cfg, tc.addr); got != tc.want {
			t.Errorf("%s: ShouldAdvertise = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func ifi(name string, flags net.Flags, ips ...string) ifaceAddr {
	var addrs []net.IP
	for _, s := range ips {
		addrs = append(addrs, net.ParseIP(s))
	}
	return ifaceAddr{Name: name, Index: 1, Flags: flags, Addrs: addrs}
}

func TestChooseAddrs(t *testing.T) {
	up := net.FlagUp | net.FlagMulticast
	for _, tc := range []struct {
		name         string
		cfg          config.MDNS
		bind         net.IP
		ifaces       []ifaceAddr
		defaultIface string
		wantIPs      []string
		wantIfaces   []string
		wantErr      bool
	}{
		{
			name:       "specific bind",
			bind:       net.ParseIP("192.168.1.10"),
			ifaces:     []ifaceAddr{ifi("eth0", up, "192.168.1.10")},
			wantIPs:    []string{"192.168.1.10"},
			wantIfaces: []string{"eth0"},
		},
		{
			name: "unspecified prefers default route and filters",
			ifaces: []ifaceAddr{
				ifi("lo", net.FlagUp|net.FlagLoopback|net.FlagMulticast, "127.0.0.1"),
				ifi("eth0", up, "192.168.1.10", "169.254.1.1"),
				ifi("tun0", up|net.FlagPointToPoint, "198.18.0.1"),
				ifi("wg0", up, "10.0.0.5"),
				ifi("eth1", up, "10.0.1.5"),
			},
			defaultIface: "eth0",
			wantIPs:      []string{"192.168.1.10", "10.0.0.5", "10.0.1.5"},
			wantIfaces:   []string{"eth0", "wg0", "eth1"},
		},
		{
			name:       "interface override",
			cfg:        config.MDNS{Interface: "eth1"},
			ifaces:     []ifaceAddr{ifi("eth0", up, "192.168.1.10"), ifi("eth1", up, "10.0.1.5")},
			wantIPs:    []string{"10.0.1.5"},
			wantIfaces: []string{"eth1"},
		},
		{
			name:    "unknown interface",
			cfg:     config.MDNS{Interface: "nope"},
			ifaces:  []ifaceAddr{ifi("eth0", up, "192.168.1.10")},
			wantErr: true,
		},
		{
			name:    "no routable address",
			ifaces:  []ifaceAddr{ifi("eth0", up, "169.254.1.1")},
			wantErr: true,
		},
		{
			name: "ipv6 ula allowed, documentation denied",
			cfg:  config.MDNS{IPv6: true},
			ifaces: []ifaceAddr{
				ifi("eth0", up, "192.168.1.10", "fd00::1"),
				ifi("eth1", up, "2001:db8::1"),
			},
			wantIPs:    []string{"192.168.1.10", "fd00::1"},
			wantIfaces: []string{"eth0"},
		},
		{
			name:    "ipv6 disabled",
			ifaces:  []ifaceAddr{ifi("eth0", up, "fd00::1")},
			wantErr: true,
		},
	} {
		ips, joined, err := chooseAddrs(tc.cfg, tc.bind, tc.ifaces, tc.defaultIface)
		if tc.wantErr {
			if err == nil {
				t.Errorf("%s: want an error", tc.name)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if !reflect.DeepEqual(ips, tc.wantIPs) {
			t.Errorf("%s: ips = %v, want %v", tc.name, ips, tc.wantIPs)
		}
		var names []string
		for _, j := range joined {
			names = append(names, j.Name)
		}
		if !reflect.DeepEqual(names, tc.wantIfaces) {
			t.Errorf("%s: ifaces = %v, want %v", tc.name, names, tc.wantIfaces)
		}
	}
}

func TestIsAdvertisableIP(t *testing.T) {
	for _, tc := range []struct {
		ip   string
		v6   bool
		want bool
	}{
		{"192.168.1.10", false, true},
		{"10.0.0.5", false, true},
		{"172.16.0.1", false, true},
		{"169.254.1.1", false, false},
		{"100.64.0.1", false, false},
		{"198.18.0.1", false, false},
		{"192.0.2.10", false, false},
		{"198.51.100.7", false, false},
		{"203.0.113.9", false, false},
		{"240.0.0.1", false, false},
		{"127.0.0.1", false, false},
		{"0.0.0.0", false, false},
		{"fd00::1", true, true},
		{"2001:db8::1", true, false},
		{"fd00::1", false, false},
	} {
		if got := isAdvertisableIP(net.ParseIP(tc.ip), tc.v6); got != tc.want {
			t.Errorf("isAdvertisableIP(%q, %v) = %v, want %v", tc.ip, tc.v6, got, tc.want)
		}
	}
}

func TestBuildTXT(t *testing.T) {
	got, err := buildTXT(config.MDNS{}, "0.2.0")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"path=/v1", "version=0.2.0", "auth=required"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("txt = %v, want %v", got, want)
	}

	cfg := config.MDNS{TXT: map[string]string{
		"z": "last", "a": "first", "auth": "ignored", "version": "ignored", "path": "ignored",
	}}
	got, err = buildTXT(cfg, "0.2.0")
	if err != nil {
		t.Fatal(err)
	}
	want = []string{"path=/v1", "version=0.2.0", "auth=required", "a=first", "z=last"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("txt = %v, want %v", got, want)
	}

	cfg = config.MDNS{TXT: map[string]string{"big": strings.Repeat("x", 300)}}
	if _, err := buildTXT(cfg, "0.2.0"); err != nil {
		t.Errorf("oversize extra should be dropped, not fatal: %v", err)
	}

	if _, err := buildTXT(config.MDNS{}, strings.Repeat("v", 260)); err == nil {
		t.Error("oversize built-in version should fail")
	}
}

func TestStartRegisters(t *testing.T) {
	oldCollect := collectInterfaces
	oldReg := registerProxy
	defer func() {
		collectInterfaces = oldCollect
		registerProxy = oldReg
	}()

	type call struct {
		instance, service, domain, host string
		port                            int
		ips, text                       []string
		ifaces                          []net.Interface
	}
	var calls []call
	collectInterfaces = func() ([]ifaceAddr, string, error) {
		return []ifaceAddr{ifi("eth0", net.FlagUp|net.FlagMulticast, "192.168.1.10")}, "eth0", nil
	}
	registerProxy = func(instance, service, domain string, port int, host string, ips, text []string, ifaces []net.Interface) (*zeroconf.Server, error) {
		calls = append(calls, call{instance, service, domain, host, port, ips, text, ifaces})
		return nil, nil
	}

	cfg := config.Default()
	cfg.MDNS.Enabled = true
	cfg.Server.AuthToken = "tok"
	cfg.MDNS.Instance = "living-room"
	a := NewAdvertiser(cfg, "0.2.0", log.New(io.Discard, "", 0))
	if err := a.Start(tcpAddr("0.0.0.0", 8787)); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("registrations = %d, want 1", len(calls))
	}
	got := calls[0]
	if got.instance != "living-room" || got.service != "_e1ctl._tcp" || got.domain != "local." {
		t.Errorf("registration = %+v", got)
	}
	if got.port != 8787 {
		t.Errorf("port = %d", got.port)
	}
	if !reflect.DeepEqual(got.ips, []string{"192.168.1.10"}) {
		t.Errorf("ips = %v", got.ips)
	}
	if len(got.ifaces) != 1 || got.ifaces[0].Name != "eth0" {
		t.Errorf("ifaces = %v", got.ifaces)
	}
	if strings.Contains(got.host, ".local") {
		t.Errorf("host must be bare, got %q", got.host)
	}
	a.Shutdown()
	a.Shutdown()
}

func TestStartGateDoesNotRegister(t *testing.T) {
	oldCollect := collectInterfaces
	oldReg := registerProxy
	defer func() {
		collectInterfaces = oldCollect
		registerProxy = oldReg
	}()
	registerProxy = func(instance, service, domain string, port int, host string, ips, text []string, ifaces []net.Interface) (*zeroconf.Server, error) {
		t.Fatal("registerProxy should not be called")
		return nil, nil
	}
	collectInterfaces = func() ([]ifaceAddr, string, error) { return nil, "", nil }

	for _, cfg := range []config.Config{
		func() config.Config {
			c := config.Default()
			c.MDNS.Enabled = true
			c.Server.AuthToken = "tok"
			return c
		}(),
		func() config.Config { c := config.Default(); c.MDNS.Enabled = true; return c }(),
	} {
		a := NewAdvertiser(cfg, "0.2.0", log.New(io.Discard, "", 0))
		if err := a.Start(tcpAddr("127.0.0.1", 8787)); err != nil {
			t.Fatal(err)
		}
	}
}
