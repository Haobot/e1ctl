// Package pendisco browses _e1pen._tcp and keeps an SN-keyed registry of pens.
// It merges the network advertisements with the pens adb already reports over
// USB, so a host sees one list of every pen it can reach (note 09 §3.4).
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package pendisco

import (
	"context"
	"fmt"
	"log"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/grandcat/zeroconf"

	"e1ctl/internal/adb"
	"e1ctl/internal/config"
	"e1ctl/internal/e1"
	"e1ctl/internal/store"
)

// Transport values.
const (
	TransportUSB     = "usb"
	TransportNetwork = "network"
)

// Event kinds emitted by the registry.
const (
	EventAdded       = "pen-added"
	EventRemoved     = "pen-removed"
	EventReachable   = "pen-reachable"
	EventUnreachable = "pen-unreachable"
)

// Pen is one known pen. Serial is the adb serial (for a network pen, the last
// ip:port); SN is the stable product serial the registry keys on.
type Pen struct {
	Serial    string    `json:"serial"`
	SN        string    `json:"sn"`
	Name      string    `json:"name"`
	Model     string    `json:"model"`
	Transport string    `json:"transport"`
	Addr      string    `json:"addr"`
	Reachable bool      `json:"reachable"`
	LastSeen  time.Time `json:"lastSeen"`
}

// Event is one registry change.
type Event struct {
	Kind string `json:"kind"`
	Pen  Pen    `json:"pen"`
}

// Entry is one mDNS service entry, mirroring the pen's browser.
type Entry struct {
	Instance string
	Host     string
	Addrs    []string
	Port     int
	TXT      map[string]string
}

// browseFunc is a long-lived mDNS browse. The channel closes when ctx is done.
type browseFunc func(ctx context.Context, service, domain, iface string) (<-chan Entry, error)

// connectFunc connects to a network pen.
type connectFunc func(ctx context.Context, addr string) error

// listFunc lists the pens adb currently reports.
type listFunc func(ctx context.Context) ([]e1.Device, error)

// Discoverer owns the registry. It is safe for concurrent use.
type Discoverer struct {
	cfg config.Config
	adb *adb.Client
	log *log.Logger

	browseFn     browseFunc
	connectFn    connectFunc
	disconnectFn func(ctx context.Context, addr string) error
	listFn       listFunc
	devicesFn    func(ctx context.Context) ([]string, error)
	waitFn       func(ctx context.Context, serial string, timeout time.Duration) error
	nowFn        func() time.Time

	store    *store.Store
	notify   func(Pen)
	notified map[string]bool

	mu       sync.Mutex
	pens     map[string]Pen
	bySerial map[string]string
	events   chan Event

	startOnce sync.Once
}

// NewDiscoverer builds a discoverer. logger may be nil.
func NewDiscoverer(cfg config.Config, c *adb.Client, logger *log.Logger) *Discoverer {
	if logger == nil {
		logger = log.Default()
	}
	d := &Discoverer{
		cfg:      cfg,
		adb:      c,
		log:      logger,
		pens:     map[string]Pen{},
		bySerial: map[string]string{},
		events:   make(chan Event, 64),
		notified: map[string]bool{},
		nowFn:    time.Now,
	}
	d.browseFn = browse
	d.connectFn = func(ctx context.Context, addr string) error {
		_, err := d.adb.Connect(ctx, addr)
		return err
	}
	d.disconnectFn = func(ctx context.Context, addr string) error {
		_, err := d.adb.Disconnect(ctx, addr)
		return err
	}
	d.listFn = func(ctx context.Context) ([]e1.Device, error) {
		return e1.List(ctx, d.adb)
	}
	d.devicesFn = func(ctx context.Context) ([]string, error) {
		return d.adb.Devices(ctx)
	}
	d.waitFn = func(ctx context.Context, serial string, timeout time.Duration) error {
		return d.adb.WaitDevice(ctx, serial, timeout)
	}
	return d
}

// Events returns the registry event channel. It never closes.
func (d *Discoverer) Events() <-chan Event { return d.events }

// Enabled reports whether discovery is configured.
func (d *Discoverer) Enabled() bool { return d.cfg.Pen.Enabled }

// SetStore attaches a store for last-known pen addresses. It is optional.
func (d *Discoverer) SetStore(st *store.Store) { d.store = st }

// SetNotifier sets a hook called the first time a pen is auto-connected.
func (d *Discoverer) SetNotifier(f func(Pen)) { d.notify = f }

// Start begins browsing and refreshing. It is a no-op when disabled.
func (d *Discoverer) Start(ctx context.Context) error {
	if !d.cfg.Pen.Enabled {
		return nil
	}
	d.startOnce.Do(func() {
		d.seedFromStore(ctx)
		go d.run(ctx)
	})
	return nil
}

// seedFromStore loads last-known network addresses so a pen can be reconnected
// before its next mDNS advertisement.
func (d *Discoverer) seedFromStore(ctx context.Context) {
	if d.store == nil {
		return
	}
	pens, err := d.store.ListPens(ctx)
	if err != nil {
		return
	}
	now := d.nowFn()
	for _, p := range pens {
		if p.SN == "" || p.Addr == "" {
			continue
		}
		if !d.allowed(p.SN) {
			continue
		}
		key := penKey(p.SN, "")
		d.mu.Lock()
		if _, ok := d.pens[key]; ok {
			d.mu.Unlock()
			continue
		}
		pen := Pen{
			Serial: p.Serial, SN: p.SN, Name: p.Name, Model: p.Model,
			Transport: TransportNetwork, Addr: p.Addr, LastSeen: now,
		}
		if pen.Serial == "" {
			pen.Serial = p.Addr
		}
		d.pens[key] = pen
		d.bySerial[pen.Serial] = key
		d.mu.Unlock()
		if d.cfg.Pen.AutoConnect {
			go d.autoConnect(pen.Addr, false)
		}
	}
}

// persist records a pen's last-known address. A store failure is not fatal:
// the registry still works for this process.
func (d *Discoverer) persist(p Pen) {
	if d.store == nil || p.SN == "" {
		return
	}
	_ = d.store.UpsertPen(context.Background(), store.Pen{
		SN: p.SN, Serial: p.Serial, Name: p.Name, Model: p.Model,
		Transport: p.Transport, Addr: p.Addr, LastSeen: p.LastSeen,
	})
}

// Stop ends browsing. It is safe to call more than once.
func (d *Discoverer) Stop() {}

func (d *Discoverer) run(ctx context.Context) {
	entries, err := d.browseFn(ctx, d.cfg.Pen.Service, d.cfg.Pen.Domain, d.cfg.Pen.Interface)
	if err != nil {
		d.log.Printf("[warn] pen discovery unavailable: %v", err)
	}
	ticker := time.NewTicker(d.tickInterval())
	defer ticker.Stop()
	for {
		select {
		case e, ok := <-entries:
			if !ok {
				entries = nil
				continue
			}
			d.handleEntry(e)
		case <-ticker.C:
			d.refreshUSB(ctx)
			d.refreshReachability(ctx)
			d.expire()
		case <-ctx.Done():
			return
		}
	}
}

func (d *Discoverer) tickInterval() time.Duration {
	t := d.cfg.Pen.TTL.Duration() / 3
	if t < 5*time.Second {
		t = 5 * time.Second
	}
	if t > 30*time.Second {
		t = 30 * time.Second
	}
	return t
}

// handleEntry merges one mDNS advertisement into the registry.
func (d *Discoverer) handleEntry(e Entry) {
	sn := e.TXT["serial"]
	if sn == "" {
		return // no stable identity: nothing to key on
	}
	if !d.allowed(sn) {
		return
	}
	port := e.Port
	if p := e.TXT["adb"]; p != "" {
		if n, err := strconv.Atoi(p); err == nil && n > 0 {
			port = n
		}
	}
	if port == 0 {
		port = 5555
	}
	addr := net.JoinHostPort(chooseAddr(e.Addrs), strconv.Itoa(port))
	now := d.nowFn()
	p := Pen{
		Serial:    addr,
		SN:        sn,
		Name:      firstNonEmpty(e.TXT["name"], e.Instance, addr),
		Model:     e.TXT["model"],
		Transport: TransportNetwork,
		Addr:      addr,
		LastSeen:  now,
	}
	d.mu.Lock()
	existing, ok := d.pens[penKey(sn, "")]
	if ok && existing.Transport == TransportUSB {
		// The same physical pen is already reported over USB; USB wins.
		d.mu.Unlock()
		return
	}
	if ok && existing.Addr != addr {
		delete(d.bySerial, existing.Serial)
	}
	wasReachable := ok && existing.Reachable
	if ok {
		// An advertisement does not say whether adb is connected. Keep the
		// known state, but an address change invalidates it until the next
		// reachability refresh.
		p.Reachable = existing.Reachable && existing.Addr == addr
	}
	d.pens[penKey(sn, "")] = p
	d.bySerial[addr] = penKey(sn, "")
	d.mu.Unlock()
	d.persist(p)

	if !ok {
		d.emit(EventAdded, p)
		if d.cfg.Pen.AutoConnect {
			go d.autoConnect(addr, true)
		}
		return
	}
	if !wasReachable && p.Reachable {
		d.emit(EventReachable, p)
	} else if wasReachable && !p.Reachable {
		d.emit(EventUnreachable, p)
	}
}

// refreshReachability marks network pens reachable when adb reports them.
func (d *Discoverer) refreshReachability(ctx context.Context) {
	serials, err := d.devicesFn(ctx)
	if err != nil {
		return
	}
	set := make(map[string]bool, len(serials))
	for _, s := range serials {
		set[s] = true
	}
	now := d.nowFn()
	d.mu.Lock()
	defer d.mu.Unlock()
	for key, p := range d.pens {
		if p.Transport != TransportNetwork {
			continue
		}
		reachable := set[p.Serial]
		if reachable == p.Reachable {
			continue
		}
		p.Reachable = reachable
		p.LastSeen = now
		d.pens[key] = p
		if reachable {
			d.emit(EventReachable, p)
		} else {
			d.emit(EventUnreachable, p)
		}
	}
}

// refreshUSB merges the pens adb reports (USB or a connected network pen).
func (d *Discoverer) refreshUSB(ctx context.Context) {
	devs, err := d.listFn(ctx)
	if err != nil {
		return
	}
	now := d.nowFn()
	seen := map[string]bool{}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, dev := range devs {
		key := penKey(dev.SN, dev.Serial)
		seen[key] = true
		p := Pen{
			Serial:    dev.Serial,
			SN:        dev.SN,
			Name:      firstNonEmpty(dev.Model, dev.Serial),
			Model:     dev.Model,
			Transport: transportOf(dev.Serial),
			Addr:      dev.Serial,
			Reachable: true,
			LastSeen:  now,
		}
		d.upsertLocked(p)
	}
	for key, p := range d.pens {
		if p.Transport != TransportUSB {
			continue
		}
		if seen[key] {
			continue
		}
		delete(d.pens, key)
		delete(d.bySerial, p.Serial)
		d.emit(EventRemoved, p)
	}
}

// expire drops network pens that have not advertised for the TTL.
func (d *Discoverer) expire() {
	ttl := d.cfg.Pen.TTL.Duration()
	now := d.nowFn()
	d.mu.Lock()
	defer d.mu.Unlock()
	for key, p := range d.pens {
		if p.Transport != TransportNetwork {
			continue
		}
		if now.Sub(p.LastSeen) <= ttl {
			continue
		}
		delete(d.pens, key)
		delete(d.bySerial, p.Serial)
		d.emit(EventRemoved, p)
	}
}

// upsertLocked merges p into the registry, emitting a reachability event when
// that changes. The caller holds d.mu.
func (d *Discoverer) upsertLocked(p Pen) {
	key := penKey(p.SN, p.Serial)
	existing, ok := d.pens[key]
	if ok {
		// USB is the more direct transport; do not demote it to network.
		if existing.Transport == TransportUSB && p.Transport == TransportNetwork {
			return
		}
		wasReachable := existing.Reachable
		if existing.Serial != p.Serial {
			delete(d.bySerial, existing.Serial)
		}
		d.pens[key] = p
		d.bySerial[p.Serial] = key
		switch {
		case !wasReachable && p.Reachable:
			d.emit(EventReachable, p)
		case wasReachable && !p.Reachable:
			d.emit(EventUnreachable, p)
		}
		return
	}
	d.pens[key] = p
	d.bySerial[p.Serial] = key
	d.emit(EventAdded, p)
}

func (d *Discoverer) autoConnect(addr string, notify bool) {
	ctx, cancel := context.WithTimeout(context.Background(), d.cfg.Pen.ConnectTimeout.Duration())
	defer cancel()
	if err := d.connectFn(ctx, addr); err != nil {
		d.log.Printf("[warn] pen connect %s: %v", addr, err)
		return
	}
	if err := d.waitFn(ctx, addr, d.cfg.Pen.ConnectTimeout.Duration()); err != nil {
		d.log.Printf("[warn] pen connect %s: %v", addr, err)
		return
	}
	d.markReachable(addr)
	if !notify || d.notify == nil {
		return
	}
	p, ok := d.Pen(ctx, addr)
	if !ok {
		return
	}
	d.mu.Lock()
	first := !d.notified[p.SN]
	if first {
		d.notified[p.SN] = true
	}
	d.mu.Unlock()
	if first {
		d.notify(p)
	}
}

// markReachable records that adb can reach a pen and persists the address.
func (d *Discoverer) markReachable(addr string) {
	now := d.nowFn()
	d.mu.Lock()
	key, ok := d.bySerial[addr]
	if !ok {
		d.mu.Unlock()
		return
	}
	p := d.pens[key]
	p.Reachable = true
	p.LastSeen = now
	d.pens[key] = p
	d.mu.Unlock()
	d.persist(p)
	d.emit(EventReachable, p)
}

// Pens returns the registry, sorted by name then SN.
func (d *Discoverer) Pens(ctx context.Context) []Pen {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]Pen, 0, len(d.pens))
	for _, p := range d.pens {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].SN < out[j].SN
	})
	return out
}

// Pen looks one up by SN/serial key or by adb serial.
func (d *Discoverer) Pen(ctx context.Context, key string) (Pen, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if p, ok := d.pens[key]; ok {
		return p, true
	}
	if p, ok := d.pens[penKey(key, "")]; ok {
		return p, true
	}
	if sn, ok := d.bySerial[key]; ok {
		return d.pens[sn], true
	}
	return Pen{}, false
}

// Connect performs a manual `adb connect` for a network pen.
func (d *Discoverer) Connect(ctx context.Context, key string) error {
	p, ok := d.Pen(ctx, key)
	if !ok {
		return fmt.Errorf("no such pen %q", key)
	}
	if p.Transport != TransportNetwork || p.Addr == "" {
		return fmt.Errorf("pen %q is not a network pen", key)
	}
	if err := d.connectFn(ctx, p.Addr); err != nil {
		return err
	}
	if err := d.waitFn(ctx, p.Addr, d.cfg.Pen.ConnectTimeout.Duration()); err != nil {
		return err
	}
	now := d.nowFn()
	d.mu.Lock()
	if cur, ok := d.pens[penKey(p.SN, "")]; ok {
		cur.Reachable = true
		cur.LastSeen = now
		d.pens[penKey(p.SN, "")] = cur
		p = cur
	}
	d.mu.Unlock()
	d.persist(p)
	return nil
}

// Forget drops a pen from the registry and disconnects it when it is a network
// pen.
func (d *Discoverer) Forget(ctx context.Context, key string) error {
	p, ok := d.Pen(ctx, key)
	if !ok {
		return fmt.Errorf("no such pen %q", key)
	}
	if p.Transport == TransportNetwork && p.Addr != "" {
		_ = d.disconnectFn(ctx, p.Addr)
	}
	d.mu.Lock()
	delete(d.pens, penKey(p.SN, ""))
	delete(d.bySerial, p.Serial)
	d.mu.Unlock()
	if d.store != nil && p.SN != "" {
		_ = d.store.DeletePen(ctx, p.SN)
	}
	d.emit(EventRemoved, p)
	return nil
}

func (d *Discoverer) emit(kind string, p Pen) {
	select {
	case d.events <- Event{Kind: kind, Pen: p}:
	default: // a slow consumer must not block discovery
	}
}

func (d *Discoverer) allowed(sn string) bool {
	if len(d.cfg.Pen.Allow) == 0 {
		return true
	}
	for _, a := range d.cfg.Pen.Allow {
		if a == sn {
			return true
		}
	}
	return false
}

func penKey(sn, serial string) string {
	if sn != "" {
		return "sn:" + sn
	}
	return "serial:" + serial
}

func transportOf(serial string) string {
	host, _, err := net.SplitHostPort(serial)
	if err == nil && net.ParseIP(host) != nil {
		return TransportNetwork
	}
	return TransportUSB
}

func chooseAddr(addrs []string) string {
	for _, a := range addrs {
		if ip := net.ParseIP(a); ip != nil && ip.To4() != nil {
			return a
		}
	}
	if len(addrs) > 0 {
		return addrs[0]
	}
	return ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// browse resolves service with one long-lived resolver. A resolver cannot be
// reused after its context is cancelled, so the discoverer browses once for its
// lifetime (note 08 §3.5).
func browse(ctx context.Context, service, domain, iface string) (<-chan Entry, error) {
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
	out := make(chan Entry, 32)
	go func() {
		defer close(out)
		raw := make(chan *zeroconf.ServiceEntry, 32)
		go func() { _ = resolver.Browse(ctx, service, domain, raw) }()
		for {
			select {
			case e, ok := <-raw:
				if !ok {
					return
				}
				select {
				case out <- entryFrom(e):
				case <-ctx.Done():
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	return out, nil
}

func entryFrom(e *zeroconf.ServiceEntry) Entry {
	addrs := make([]string, 0, len(e.AddrIPv4)+len(e.AddrIPv6))
	for _, ip := range e.AddrIPv4 {
		addrs = append(addrs, ip.String())
	}
	for _, ip := range e.AddrIPv6 {
		addrs = append(addrs, ip.String())
	}
	return Entry{Instance: e.Instance, Host: e.HostName, Addrs: addrs, Port: e.Port, TXT: txtMap(e.Text)}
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
