// Package mdns advertises e1ctl's HTTP API over mDNS/DNS-SD.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package mdns

import (
	"fmt"
	"log"
	"net"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/grandcat/zeroconf"

	"e1ctl/internal/config"
)

// registerProxy is a variable so tests can stub registration without
// touching multicast.
var registerProxy = zeroconf.RegisterProxy

// collectInterfaces is a variable so tests can supply synthetic interfaces.
var collectInterfaces = collectInterfacesImpl

// Advertiser registers e1ctl's HTTP API over mDNS/DNS-SD. It is safe for
// concurrent use; Start registers once and Shutdown is idempotent.
type Advertiser struct {
	cfg  config.Config
	ver  string
	log  *log.Logger
	mu   sync.Mutex
	svc  *zeroconf.Server
	once sync.Once
}

// NewAdvertiser builds an advertiser for cfg. version is published in the TXT
// record; logger may be nil.
func NewAdvertiser(cfg config.Config, version string, logger *log.Logger) *Advertiser {
	if logger == nil {
		logger = log.Default()
	}
	return &Advertiser{cfg: cfg, ver: version, log: logger}
}

// ShouldAdvertise reports whether the configuration and bind address call for
// advertisement: mDNS must be enabled, a token must be set, and the bind
// address must not be loopback.
func ShouldAdvertise(cfg config.Config, addr net.Addr) bool {
	if !cfg.MDNS.Enabled || cfg.Server.AuthToken == "" {
		return false
	}
	ip := addrIP(addr)
	return ip != nil && !ip.IsLoopback()
}

// Start registers the service. A gate failure is a no-op; a registration error
// is returned so the caller can log it and keep serving.
func (a *Advertiser) Start(addr net.Addr) error {
	if !ShouldAdvertise(a.cfg, addr) {
		return nil
	}
	port, err := addrPort(addr)
	if err != nil {
		return err
	}
	ifaces, defaultIface, err := collectInterfaces()
	if err != nil {
		return err
	}
	ips, joined, err := chooseAddrs(a.cfg.MDNS, addrIP(addr), ifaces, defaultIface)
	if err != nil {
		return err
	}
	if len(ips) == 0 {
		return fmt.Errorf("no advertisable address")
	}
	instance, err := a.cfg.MDNS.InstanceOrDefault()
	if err != nil {
		return err
	}
	text, err := buildTXT(a.cfg.MDNS, a.ver)
	if err != nil {
		return err
	}
	svc, err := registerProxy(instance, a.cfg.MDNS.Service, a.cfg.MDNS.Domain,
		port, bareHost(), ips, text, joined)
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.svc = svc
	a.mu.Unlock()
	a.log.Printf("[info] advertising %s %s on %s:%d", instance, a.cfg.MDNS.Service, strings.Join(ips, ", "), port)
	return nil
}

// Shutdown sends the mDNS goodbye. It is safe to call more than once.
func (a *Advertiser) Shutdown() {
	a.once.Do(func() {
		a.mu.Lock()
		svc := a.svc
		a.svc = nil
		a.mu.Unlock()
		if svc != nil {
			svc.Shutdown()
			a.log.Printf("[info] stopped advertising %s", a.cfg.MDNS.Service)
		}
	})
}

// ifaceAddr is the subset of net.Interface the chooser needs, so tests can
// supply synthetic values.
type ifaceAddr struct {
	Name  string
	Index int
	Flags net.Flags
	Addrs []net.IP
}

// chooseAddrs returns the IPs to advertise and the interfaces to join. A
// specific bind address is advertised on its owning interface; an unspecified
// bind address collects advertisable addresses from every up, non-loopback,
// multicast interface, preferring the default-route interface and deprioritising
// virtual/point-to-point ones.
func chooseAddrs(cfg config.MDNS, bind net.IP, ifaces []ifaceAddr, defaultIface string) ([]string, []net.Interface, error) {
	if cfg.Interface != "" {
		var match *ifaceAddr
		for i := range ifaces {
			if ifaces[i].Name == cfg.Interface {
				match = &ifaces[i]
				break
			}
		}
		if match == nil {
			return nil, nil, fmt.Errorf("mdns.interface %q not found", cfg.Interface)
		}
		ifaces = []ifaceAddr{*match}
	}

	if bind != nil && !bind.IsUnspecified() {
		for i := range ifaces {
			for _, ip := range ifaces[i].Addrs {
				if ip.Equal(bind) {
					return []string{ip.String()}, []net.Interface{ifaceToNet(ifaces[i])}, nil
				}
			}
		}
		return nil, nil, fmt.Errorf("bind address %s is not on any interface", bind)
	}

	var cands []ifaceAddr
	for _, ifi := range ifaces {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 || ifi.Flags&net.FlagMulticast == 0 {
			continue
		}
		var ips []net.IP
		for _, ip := range ifi.Addrs {
			if isAdvertisableIP(ip, cfg.IPv6) {
				ips = append(ips, ip)
			}
		}
		if len(ips) > 0 {
			cands = append(cands, ifaceAddr{Name: ifi.Name, Index: ifi.Index, Flags: ifi.Flags, Addrs: ips})
		}
	}
	if len(cands) == 0 {
		return nil, nil, fmt.Errorf("no advertisable address")
	}
	sort.Slice(cands, func(i, j int) bool {
		si, sj := ifaceScore(cands[i], defaultIface), ifaceScore(cands[j], defaultIface)
		if si != sj {
			return si < sj
		}
		return cands[i].Name < cands[j].Name
	})
	var outIPs []string
	var outIfaces []net.Interface
	for _, c := range cands {
		for _, ip := range c.Addrs {
			outIPs = append(outIPs, ip.String())
		}
		outIfaces = append(outIfaces, ifaceToNet(c))
	}
	return outIPs, outIfaces, nil
}

func ifaceScore(ifi ifaceAddr, defaultIface string) int {
	if defaultIface != "" && ifi.Name == defaultIface {
		return 0
	}
	if ifi.Flags&net.FlagPointToPoint != 0 || virtualIface(ifi.Name) {
		return 1
	}
	return 2
}

func virtualIface(name string) bool {
	for _, p := range []string{"tun", "tap", "wg", "ppp"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

func ifaceToNet(ifi ifaceAddr) net.Interface {
	return net.Interface{Index: ifi.Index, Name: ifi.Name, Flags: ifi.Flags}
}

// isAdvertisableIP rejects addresses that must never be published on a LAN:
// unspecified, loopback, multicast, link-local, CGNAT, benchmark,
// documentation and reserved ranges. RFC1918, IPv6 ULA and ordinary global
// unicast are allowed.
func isAdvertisableIP(ip net.IP, ipv6 bool) bool {
	if ip == nil || ip.IsUnspecified() || ip.IsLoopback() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		for _, n := range deniedV4 {
			if n.Contains(ip4) {
				return false
			}
		}
		return true
	}
	if !ipv6 {
		return false
	}
	for _, n := range deniedV6 {
		if n.Contains(ip) {
			return false
		}
	}
	return true
}

var deniedV4 = mustCIDRs([]string{
	"0.0.0.0/8",
	"100.64.0.0/10",
	"192.0.0.0/24",
	"192.0.2.0/24",
	"198.18.0.0/15",
	"198.51.100.0/24",
	"203.0.113.0/24",
	"240.0.0.0/4",
})

var deniedV6 = mustCIDRs([]string{
	"2001:db8::/32",
	"2001:2::/48",
})

func mustCIDRs(specs []string) []*net.IPNet {
	out := make([]*net.IPNet, 0, len(specs))
	for _, s := range specs {
		_, n, err := net.ParseCIDR(s)
		if err != nil {
			panic(fmt.Sprintf("bad CIDR %q: %v", s, err))
		}
		out = append(out, n)
	}
	return out
}

// buildTXT returns the TXT strings: built-ins first, then sorted extra pairs.
// Each string is at most 255 bytes and the whole block is at most 255 bytes;
// extra pairs that do not fit are dropped.
func buildTXT(cfg config.MDNS, version string) ([]string, error) {
	built := []string{"path=/v1", "version=" + version, "auth=required"}
	total := 0
	for _, s := range built {
		if len(s) > 255 {
			return nil, fmt.Errorf("built-in TXT string %q is longer than 255 bytes", s)
		}
		total += len(s)
	}
	if total > 255 {
		return nil, fmt.Errorf("built-in TXT records exceed 255 bytes")
	}
	keys := make([]string, 0, len(cfg.TXT))
	for k := range cfg.TXT {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := append([]string{}, built...)
	for _, k := range keys {
		if k == "path" || k == "version" || k == "auth" {
			continue
		}
		s := k + "=" + cfg.TXT[k]
		if len(s) > 255 || total+len(s) > 255 {
			continue
		}
		out = append(out, s)
		total += len(s)
	}
	return out, nil
}

// bareHost returns the hostname without a domain suffix. RegisterProxy always
// appends the domain, so a name that already ends in .local would be doubled.
func bareHost() string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		return "e1ctl"
	}
	if i := strings.Index(host, "."); i >= 0 {
		host = host[:i]
	}
	return host
}

func addrIP(addr net.Addr) net.IP {
	if ta, ok := addr.(*net.TCPAddr); ok {
		return ta.IP
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return net.ParseIP(strings.TrimSpace(addr.String()))
	}
	return net.ParseIP(host)
}

func addrPort(addr net.Addr) (int, error) {
	if ta, ok := addr.(*net.TCPAddr); ok {
		return ta.Port, nil
	}
	_, portStr, err := net.SplitHostPort(addr.String())
	if err != nil {
		return 0, fmt.Errorf("parsing listener address %q: %w", addr.String(), err)
	}
	var port int
	if _, err := fmt.Sscanf(portStr, "%d", &port); err != nil {
		return 0, fmt.Errorf("parsing listener port %q: %w", portStr, err)
	}
	return port, nil
}

func collectInterfacesImpl() ([]ifaceAddr, string, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, "", err
	}
	out := make([]ifaceAddr, 0, len(ifaces))
	for _, ifi := range ifaces {
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		ia := ifaceAddr{Name: ifi.Name, Index: ifi.Index, Flags: ifi.Flags}
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip != nil {
				ia.Addrs = append(ia.Addrs, ip)
			}
		}
		out = append(out, ia)
	}
	return out, defaultRouteIface(out), nil
}

// defaultRouteIface finds the interface whose address the kernel would use as
// the IPv4 source for an off-link destination. The UDP dial sends nothing.
func defaultRouteIface(ifaces []ifaceAddr) string {
	conn, err := net.Dial("udp4", "192.0.2.1:53")
	if err != nil {
		return ""
	}
	defer conn.Close()
	ua, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		return ""
	}
	for _, ifi := range ifaces {
		for _, ip := range ifi.Addrs {
			if ip.Equal(ua.IP) {
				return ifi.Name
			}
		}
	}
	return ""
}
