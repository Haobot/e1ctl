// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package pendisco

import (
	"context"
	"errors"
	"io"
	"log"
	"sync"
	"testing"
	"time"

	"e1ctl/internal/config"
	"e1ctl/internal/e1"
	"e1ctl/internal/store"
)

func newTestDiscoverer(mut func(*Discoverer)) *Discoverer {
	d := NewDiscoverer(config.Default(), nil, log.New(io.Discard, "", 0))
	d.connectFn = func(context.Context, string) error { return nil }
	d.disconnectFn = func(context.Context, string) error { return nil }
	d.devicesFn = func(context.Context) ([]string, error) { return nil, nil }
	d.waitFn = func(context.Context, string, time.Duration) error { return nil }
	d.listFn = func(context.Context) ([]e1.Device, error) { return nil, nil }
	if mut != nil {
		mut(d)
	}
	return d
}

func networkEntry(sn, addr string) Entry {
	return Entry{
		Instance: "pen-" + sn,
		Addrs:    []string{addr},
		Port:     5555,
		TXT:      map[string]string{"serial": sn, "name": "pen-" + sn, "adb": "5555"},
	}
}

func TestRegistryIdentityAndDedupe(t *testing.T) {
	d := newTestDiscoverer(nil)
	ctx := context.Background()

	d.handleEntry(networkEntry("SN1", "192.0.2.10"))
	d.handleEntry(networkEntry("SN1", "192.0.2.10"))
	if pens := d.Pens(ctx); len(pens) != 1 {
		t.Fatalf("duplicate advertisement made %d pens", len(pens))
	}

	// A DHCP change keeps the same SN but moves the adb serial.
	d.handleEntry(networkEntry("SN1", "192.0.2.20"))
	pens := d.Pens(ctx)
	if len(pens) != 1 {
		t.Fatalf("SN identity failed: %d pens", len(pens))
	}
	if pens[0].Serial != "192.0.2.20:5555" || pens[0].Addr != "192.0.2.20:5555" {
		t.Errorf("pen = %+v", pens[0])
	}
	if _, ok := d.Pen(ctx, "192.0.2.10:5555"); ok {
		t.Error("the old address should no longer resolve")
	}
	if _, ok := d.Pen(ctx, "192.0.2.20:5555"); !ok {
		t.Error("the new address should resolve")
	}
	if _, ok := d.Pen(ctx, "SN1"); !ok {
		t.Error("the SN should resolve")
	}
}

func TestAdvertisementKeepsReachability(t *testing.T) {
	d := newTestDiscoverer(nil)
	ctx := context.Background()
	d.handleEntry(networkEntry("SN1", "192.0.2.10"))
	d.devicesFn = func(context.Context) ([]string, error) { return []string{"192.0.2.10:5555"}, nil }
	d.refreshReachability(ctx)
	p, _ := d.Pen(ctx, "SN1")
	if !p.Reachable {
		t.Fatal("the pen should be reachable after adb reports it")
	}

	// A repeat advertisement carries no reachability information.
	d.handleEntry(networkEntry("SN1", "192.0.2.10"))
	p, _ = d.Pen(ctx, "SN1")
	if !p.Reachable {
		t.Error("a repeat advertisement cleared reachability")
	}

	// A DHCP move invalidates it until the next refresh.
	d.handleEntry(networkEntry("SN1", "192.0.2.20"))
	p, _ = d.Pen(ctx, "SN1")
	if p.Reachable {
		t.Error("an address change should invalidate reachability")
	}
}

func TestAllowlist(t *testing.T) {
	cfg := config.Default()
	cfg.Pen.Allow = []string{"SN1"}
	d := newTestDiscoverer(func(x *Discoverer) { x.cfg = cfg })
	ctx := context.Background()

	d.handleEntry(networkEntry("SN1", "192.0.2.10"))
	d.handleEntry(networkEntry("SN2", "192.0.2.11"))
	pens := d.Pens(ctx)
	if len(pens) != 1 || pens[0].SN != "SN1" {
		t.Errorf("allowlist pens = %+v", pens)
	}
}

func TestMissingSerialIgnored(t *testing.T) {
	d := newTestDiscoverer(nil)
	d.handleEntry(Entry{Addrs: []string{"192.0.2.10"}, Port: 5555, TXT: map[string]string{"name": "x"}})
	if pens := d.Pens(context.Background()); len(pens) != 0 {
		t.Errorf("an advertisement without a serial must be ignored: %+v", pens)
	}
}

func TestExpire(t *testing.T) {
	now := time.Unix(1000, 0)
	d := newTestDiscoverer(func(x *Discoverer) { x.nowFn = func() time.Time { return now } })
	ctx := context.Background()

	d.handleEntry(networkEntry("SN1", "192.0.2.10"))
	now = now.Add(2 * time.Hour) // the default TTL is 1h
	d.expire()
	if pens := d.Pens(ctx); len(pens) != 0 {
		t.Errorf("expired pen kept: %+v", pens)
	}
}

func TestReachability(t *testing.T) {
	d := newTestDiscoverer(nil)
	ctx := context.Background()
	d.handleEntry(networkEntry("SN1", "192.0.2.10"))

	d.devicesFn = func(context.Context) ([]string, error) { return []string{"192.0.2.10:5555"}, nil }
	d.refreshReachability(ctx)
	p, _ := d.Pen(ctx, "SN1")
	if !p.Reachable {
		t.Error("pen should be reachable when adb reports it")
	}

	d.devicesFn = func(context.Context) ([]string, error) { return nil, nil }
	d.refreshReachability(ctx)
	p, _ = d.Pen(ctx, "SN1")
	if p.Reachable {
		t.Error("pen should be unreachable when adb drops it")
	}
}

func TestRefreshUSB(t *testing.T) {
	d := newTestDiscoverer(nil)
	ctx := context.Background()
	d.listFn = func(context.Context) ([]e1.Device, error) {
		return []e1.Device{{Serial: "usb-1", SN: "SN1", Model: "RK3308"}}, nil
	}
	d.refreshUSB(ctx)
	pens := d.Pens(ctx)
	if len(pens) != 1 || pens[0].Transport != TransportUSB || !pens[0].Reachable {
		t.Fatalf("usb pens = %+v", pens)
	}
	if pens[0].Serial != "usb-1" {
		t.Errorf("usb serial = %q", pens[0].Serial)
	}

	// The pen is gone: the USB entry is removed.
	d.listFn = func(context.Context) ([]e1.Device, error) { return nil, nil }
	d.refreshUSB(ctx)
	if pens := d.Pens(ctx); len(pens) != 0 {
		t.Errorf("stale usb pen kept: %+v", pens)
	}
}

func TestUSBWinsOverNetwork(t *testing.T) {
	d := newTestDiscoverer(nil)
	ctx := context.Background()
	d.handleEntry(networkEntry("SN1", "192.0.2.10"))
	d.listFn = func(context.Context) ([]e1.Device, error) {
		return []e1.Device{{Serial: "usb-1", SN: "SN1", Model: "RK3308"}}, nil
	}
	d.refreshUSB(ctx)
	pens := d.Pens(ctx)
	if len(pens) != 1 {
		t.Fatalf("pens = %+v", pens)
	}
	if pens[0].Transport != TransportUSB || pens[0].Serial != "usb-1" {
		t.Errorf("USB should win for the same SN: %+v", pens[0])
	}
}

func TestConnect(t *testing.T) {
	var connected []string
	d := newTestDiscoverer(func(x *Discoverer) {
		x.connectFn = func(_ context.Context, addr string) error {
			connected = append(connected, addr)
			return nil
		}
	})
	ctx := context.Background()
	d.handleEntry(networkEntry("SN1", "192.0.2.10"))

	if err := d.Connect(ctx, "SN1"); err != nil {
		t.Fatalf("Connect = %v", err)
	}
	if len(connected) != 1 || connected[0] != "192.0.2.10:5555" {
		t.Errorf("connected = %v", connected)
	}
	p, _ := d.Pen(ctx, "SN1")
	if !p.Reachable {
		t.Error("a connected pen should be reachable")
	}
}

func TestConnectFailure(t *testing.T) {
	d := newTestDiscoverer(func(x *Discoverer) {
		x.connectFn = func(context.Context, string) error { return errors.New("refused") }
	})
	ctx := context.Background()
	d.handleEntry(networkEntry("SN1", "192.0.2.10"))
	if err := d.Connect(ctx, "SN1"); err == nil || err.Error() != "refused" {
		t.Errorf("Connect = %v, want refused", err)
	}
	if err := d.Connect(ctx, "nope"); err == nil {
		t.Error("connecting an unknown pen should fail")
	}
}

func TestForget(t *testing.T) {
	var disconnected []string
	d := newTestDiscoverer(func(x *Discoverer) {
		x.disconnectFn = func(_ context.Context, addr string) error {
			disconnected = append(disconnected, addr)
			return nil
		}
	})
	ctx := context.Background()
	d.handleEntry(networkEntry("SN1", "192.0.2.10"))

	if err := d.Forget(ctx, "SN1"); err != nil {
		t.Fatalf("Forget = %v", err)
	}
	if len(disconnected) != 1 || disconnected[0] != "192.0.2.10:5555" {
		t.Errorf("disconnected = %v", disconnected)
	}
	if _, ok := d.Pen(ctx, "SN1"); ok {
		t.Error("the pen should be forgotten")
	}
	if err := d.Forget(ctx, "SN1"); err == nil {
		t.Error("forgetting an unknown pen should fail")
	}
}

func TestTransportOf(t *testing.T) {
	if got := transportOf("192.0.2.10:5555"); got != TransportNetwork {
		t.Errorf("transportOf(ip:port) = %q", got)
	}
	if got := transportOf("ABCD1234"); got != TransportUSB {
		t.Errorf("transportOf(usb) = %q", got)
	}
}

func TestSeedFromStore(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertPen(ctx, store.Pen{
		SN: "SN1", Serial: "192.0.2.10:5555", Addr: "192.0.2.10:5555",
		Transport: TransportNetwork, Name: "pen",
	}); err != nil {
		t.Fatal(err)
	}
	d := newTestDiscoverer(nil)
	d.SetStore(st)
	d.seedFromStore(ctx)

	pens := d.Pens(ctx)
	if len(pens) != 1 || pens[0].SN != "SN1" {
		t.Fatalf("pens = %+v", pens)
	}
	if pens[0].Addr != "192.0.2.10:5555" || pens[0].Transport != TransportNetwork {
		t.Errorf("pen = %+v", pens[0])
	}
}

func TestFirstConnectNotifiesOnce(t *testing.T) {
	var mu sync.Mutex
	var notified []string
	d := newTestDiscoverer(func(x *Discoverer) {
		x.cfg.Pen.AutoConnect = true
		x.connectFn = func(context.Context, string) error { return nil }
	})
	d.SetNotifier(func(p Pen) {
		mu.Lock()
		notified = append(notified, p.SN)
		mu.Unlock()
	})

	d.handleEntry(networkEntry("SN1", "192.0.2.10"))
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(notified)
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	got := append([]string(nil), notified...)
	mu.Unlock()
	if len(got) != 1 || got[0] != "SN1" {
		t.Errorf("notified = %v", got)
	}
}

func TestForgetDeletesFromStore(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertPen(ctx, store.Pen{
		SN: "SN1", Serial: "192.0.2.10:5555", Addr: "192.0.2.10:5555",
		Transport: TransportNetwork,
	}); err != nil {
		t.Fatal(err)
	}
	d := newTestDiscoverer(nil)
	d.SetStore(st)
	d.handleEntry(networkEntry("SN1", "192.0.2.10"))
	if _, ok := d.Pen(ctx, "SN1"); !ok {
		t.Fatal("pen should be present")
	}
	if err := d.Forget(ctx, "SN1"); err != nil {
		t.Fatal(err)
	}
	pens, _ := st.ListPens(ctx)
	if len(pens) != 0 {
		t.Errorf("store still has %+v", pens)
	}
}

func TestEvents(t *testing.T) {
	d := newTestDiscoverer(nil)
	d.handleEntry(networkEntry("SN1", "192.0.2.10"))
	select {
	case e := <-d.Events():
		if e.Kind != EventAdded || e.Pen.SN != "SN1" {
			t.Errorf("event = %+v", e)
		}
	case <-time.After(time.Second):
		t.Fatal("no event for a new pen")
	}
}
