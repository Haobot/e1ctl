// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/grandcat/zeroconf"
)

// This file publishes _e1pen._tcp so a host can discover the pen and
// `adb connect` to it (note 09 §3.2). The pen is the advertiser; the host is the
// browser.
//
// adbd must listen on TCP for the host to connect. The stock adbd has no
// `service.adb.tcp.port` code, so `adb tcpip 5555` does nothing; the working
// workaround is to unmount the USB functionfs mount and restart adbd, which
// then falls back to TCP 5555 (note 03 §5). That unmounts the USB adb
// function, so it is refused while a cable is in use.

// adbState is the part of the pen's adbd transport state the advertiser needs.
type adbState struct {
	usbFunction bool // /dev/usb-ffs/adb/ep0 exists: the USB adb function is mounted
	usbAttached bool // a USB host is connected (the UDC is not "not attached")
	tcpListen   bool // adbd is listening on the TCP port
}

// errUSBADBActive refuses to switch adbd to TCP while a USB host is using it.
var errUSBADBActive = errors.New("USB adb is active: refusing to unmount the USB function (unplug the cable or run /userdata/adb-tcp.sh stop)")

// allowTCPGuard reports whether the advertiser may switch adbd to TCP. A
// mounted USB function with no host attached is idle and can be unmounted (the
// boot hook runs after the gadget is set up but before a cable is plugged in);
// an attached host is in use and is left alone.
func allowTCPGuard(st adbState) error {
	if st.usbFunction && st.usbAttached {
		return errUSBADBActive
	}
	return nil
}

// buildTXT returns the DNS-SD TXT strings. `adb` is the port the host should
// connect to; `serial` is the stable product identity across DHCP changes.
func buildTXT(serial, model string, adbPort int, name, version string) []string {
	return []string{
		"serial=" + serial,
		"model=" + model,
		"adb=" + strconv.Itoa(adbPort),
		"name=" + name,
		"version=" + version,
	}
}

// registerProxyFn is a variable so tests can stub registration.
var registerProxyFn = zeroconf.RegisterProxy

// readADBStateFn is a variable so tests can stub the pen probe.
var readADBStateFn = readADBState

// runCommandFn is a variable so tests can stub the shell.
var runCommandFn = runCommand

// Pen paths, overridable in tests.
var (
	usbFunctionPath     = "/dev/usb-ffs/adb/ep0"
	procNetTCPPath      = "/proc/net/tcp"
	procCmdlinePath     = "/proc/cmdline"
	udcStateGlob        = "/sys/class/udc/*/state"
	batteryCapacityPath = "/sys/class/power_supply/battery/capacity"
	batteryStatusPath   = "/sys/class/power_supply/battery/status"
)

// udcAttachedFn is a variable so tests can stub the USB host probe.
var udcAttachedFn = udcAttached

// readADBState probes the pen's adbd transports.
func readADBState(adbPort int) adbState {
	return adbState{
		usbFunction: fileExists(usbFunctionPath),
		usbAttached: udcAttachedFn(),
		tcpListen:   tcpListening(adbPort),
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// udcAttached reports whether a USB host is connected. The UDC state is "not
// attached" when no cable is plugged in and "configured" once the gadget is
// enumerated, so anything other than "not attached" means the USB adb function
// is in use.
func udcAttached() bool {
	matches, err := filepath.Glob(udcStateGlob)
	if err != nil {
		return false
	}
	for _, m := range matches {
		data, err := os.ReadFile(m)
		if err != nil {
			continue
		}
		if state := strings.TrimSpace(string(data)); state != "" && state != "not attached" {
			return true
		}
	}
	return false
}

// tcpListening reports whether adbd is listening on the TCP port. /proc/net/tcp
// lists the local address in hex and 0A is LISTEN, so 0.0.0.0:5555 is
// 00000000:15B3 (the check the pen's adb-tcp.sh uses).
func tcpListening(port int) bool {
	data, err := os.ReadFile(procNetTCPPath)
	if err != nil {
		return false
	}
	want := fmt.Sprintf(":%04X", port)
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		if strings.HasSuffix(fields[1], want) && fields[3] == "0A" {
			return true
		}
	}
	return false
}

// runner runs one shell command and returns its combined output.
type runner func(ctx context.Context, name string, args ...string) (string, error)

func runCommand(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return string(out), err
}

// ensureADBTCP makes adbd listen on the TCP port. It is a no-op when it already
// does. Otherwise it applies the functionfs workaround: stop adbd, unmount the
// USB function, and start adbd again.
func ensureADBTCP(ctx context.Context, adbPort int, run runner) error {
	st := readADBStateFn(adbPort)
	if st.tcpListen {
		return nil
	}
	if err := allowTCPGuard(st); err != nil {
		return err
	}
	script := "kill $(pidof adbd) 2>/dev/null; sleep 1; " +
		"umount /dev/usb-ffs/adb 2>/dev/null; " +
		"start-stop-daemon --start --quiet --background --exec /usr/bin/adbd"
	if _, err := run(ctx, "sh", "-c", script); err != nil {
		return fmt.Errorf("switching adbd to TCP: %w", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if readADBStateFn(adbPort).tcpListen {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	return fmt.Errorf("adbd did not listen on TCP %d within 10s", adbPort)
}

// readSerial returns the product serial from /proc/cmdline. It is the stable
// identity the host keys the registry on.
func readSerial() string {
	data, err := os.ReadFile(procCmdlinePath)
	if err != nil {
		return ""
	}
	for _, field := range strings.Fields(string(data)) {
		if strings.HasPrefix(field, "androidboot.serialno=") {
			return strings.TrimPrefix(field, "androidboot.serialno=")
		}
	}
	return ""
}

// readModel returns the device-tree model, falling back to E1.
func readModel() string {
	data, err := os.ReadFile("/proc/device-tree/model")
	if err == nil {
		if m := strings.TrimRight(string(data), "\x00 "); m != "" {
			return m
		}
	}
	return "E1"
}

// penHostname returns the hostname without a domain suffix.
func penHostname() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "e1pen"
	}
	if i := strings.Index(h, "."); i >= 0 {
		h = h[:i]
	}
	return h
}

// advertisableIP returns the IPv4 address to publish and its interface. An
// empty iface means the first up, non-loopback interface with an address.
func advertisableIP(iface string) (net.IP, net.Interface, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, net.Interface{}, err
	}
	for _, ifi := range ifaces {
		if iface != "" && ifi.Name != iface {
			continue
		}
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.To4() == nil {
				continue
			}
			return ip, ifi, nil
		}
	}
	if iface != "" {
		return nil, net.Interface{}, fmt.Errorf("no advertisable IPv4 address on %s", iface)
	}
	return nil, net.Interface{}, errors.New("no advertisable IPv4 address")
}

// advertiseConfig is the resolved advertise invocation.
type advertiseConfig struct {
	iface    string
	adbPort  int
	service  string
	domain   string
	instance string
	serial   string
	model    string
	name     string
	version  string
}

// register publishes the service once and returns the server. The caller owns
// shutting it down.
func (c advertiseConfig) register(ctx context.Context) (*zeroconf.Server, net.IP, error) {
	if err := ensureADBTCP(ctx, c.adbPort, runCommandFn); err != nil {
		return nil, nil, err
	}
	ip, ifi, err := advertisableIP(c.iface)
	if err != nil {
		return nil, nil, err
	}
	instance := c.instance
	if instance == "" {
		instance = sanitizeInstance(c.name)
	}
	text := buildTXT(c.serial, c.model, c.adbPort, c.name, c.version)
	svc, err := registerProxyFn(instance, c.service, c.domain, c.adbPort, c.name, []string{ip.String()}, text, []net.Interface{ifi})
	if err != nil {
		return nil, nil, err
	}
	return svc, ip, nil
}

func sanitizeInstance(s string) string {
	return strings.NewReplacer(" ", "-", "/", "-", "\\", "-", ".", "-").Replace(s)
}

// batteryCritical reports whether the pen should stop advertising to save
// power: at most 10% and not charging.
func batteryCritical() bool {
	capacity, err := readBatteryCapacity()
	if err != nil || capacity > 10 {
		return false
	}
	status, _ := os.ReadFile(batteryStatusPath)
	return strings.TrimSpace(string(status)) != "Charging"
}

func readBatteryCapacity() (int, error) {
	data, err := os.ReadFile(batteryCapacityPath)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(data)))
}

// advertiseOnce registers and blocks until ctx is done or registration fails.
// A failure is returned so the caller can retry (Wi-Fi may not be up yet at
// boot).
func advertiseOnce(ctx context.Context, c advertiseConfig, log *log.Logger) error {
	svc, ip, err := c.register(ctx)
	if err != nil {
		return err
	}
	defer svc.Shutdown()
	log.Printf("advertising %s as %s on %s:%d", c.service, c.serial, ip, c.adbPort)
	<-ctx.Done()
	return nil
}

// advertiseLoop keeps the registration alive, re-resolving the address so a
// DHCP change is picked up. It exits when ctx is done.
func advertiseLoop(ctx context.Context, c advertiseConfig, log *log.Logger) {
	// A service that cannot advertise yet (Wi-Fi not associated) retries; the
	// boot hook runs before the network is necessarily up. A low battery stops
	// advertising to save power.
	for {
		if batteryCritical() {
			log.Printf("advertise: battery is low; not advertising")
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Minute):
			}
			continue
		}
		err := advertiseOnce(ctx, c, log)
		if ctx.Err() != nil {
			return
		}
		if err != nil && !errors.Is(err, errUSBADBActive) {
			log.Printf("advertise: %v; retrying in 10s", err)
		} else if err != nil {
			log.Printf("advertise: %v", err)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Second):
		}
	}
}

// advertiseCmd implements `discover-arm64 advertise`.
func advertiseCmd(args []string) int {
	fs := flag.NewFlagSet("advertise", flag.ContinueOnError)
	iface := fs.String("iface", env("E1DISCOVERY_ADVERTISE_IFACE", "wlan0"), "interface to advertise on")
	adbPort := fs.Int("adb-port", envInt("E1DISCOVERY_ADVERTISE_ADB_PORT", 5555), "adbd TCP port")
	service := fs.String("service", env("E1DISCOVERY_ADVERTISE_SERVICE", "_e1pen._tcp"), "service type")
	domain := fs.String("domain", env("E1DISCOVERY_ADVERTISE_DOMAIN", "local."), "domain")
	instance := fs.String("instance", env("E1DISCOVERY_ADVERTISE_INSTANCE", ""), "instance label (default: pen hostname)")
	probeOnly := fs.Bool("probe-only", false, "only switch adbd to TCP and report; do not advertise")
	timeout := fs.Duration("timeout", 0, "exit after this long (0 = run until interrupted)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	log.SetPrefix("e1discovery: ")
	cfg := advertiseConfig{
		iface:    *iface,
		adbPort:  *adbPort,
		service:  *service,
		domain:   *domain,
		instance: *instance,
		serial:   readSerial(),
		model:    readModel(),
		name:     penHostname(),
		version:  "0.2.0",
	}
	if cfg.serial == "" {
		fmt.Fprintln(os.Stderr, "advertise: no androidboot.serialno in /proc/cmdline")
		return 1
	}
	ctx := context.Background()
	if *timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, *timeout)
		defer cancel()
	}
	if *probeOnly {
		if err := ensureADBTCP(ctx, cfg.adbPort, runCommandFn); err != nil {
			fmt.Fprintln(os.Stderr, "advertise:", err)
			return 1
		}
		fmt.Printf("adbd listening on TCP %d\n", cfg.adbPort)
		return 0
	}
	advertiseLoop(ctx, cfg, log.Default())
	return 0
}

func envInt(key string, def int) int {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
