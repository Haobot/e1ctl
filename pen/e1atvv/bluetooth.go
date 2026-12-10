// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

// BlueZ D-Bus interface names.
const (
	bluezService = "org.bluez"

	gattManagerIface   = "org.bluez.GattManager1"
	advManagerIface    = "org.bluez.LEAdvertisingManager1"
	objectManagerIface = "org.freedesktop.DBus.ObjectManager"
	propertiesIface    = "org.freedesktop.DBus.Properties"

	gattServiceIface = "org.bluez.GattService1"
	gattCharIface    = "org.bluez.GattCharacteristic1"
	gattDescIface    = "org.bluez.GattDescriptor1"
	advertIface      = "org.bluez.LEAdvertisement1"

	// cccdUUID is the standard Client Characteristic Configuration descriptor.
	cccdUUID = "00002902-0000-1000-8000-00805f9b34fb"
)

// Object paths the GATT application and the advertisement are exported at.
const (
	appBase = "/com/e1ctl/atvv"

	servicePath     = dbus.ObjectPath(appBase + "/service0")
	txPath          = dbus.ObjectPath(appBase + "/service0/tx")
	audioPath       = dbus.ObjectPath(appBase + "/service0/audio")
	controlPath     = dbus.ObjectPath(appBase + "/service0/control")
	audioDescPath   = dbus.ObjectPath(appBase + "/service0/audio/cccd")
	controlDescPath = dbus.ObjectPath(appBase + "/service0/control/cccd")

	advPath = dbus.ObjectPath("/com/e1ctl/adv")
)

// charRole identifies the three ATVV characteristics from the pen's side.
type charRole int

const (
	roleTx charRole = iota
	roleAudio
	roleControl
)

// atvvPeripheral owns the D-Bus GATT server and LE advertisement. BlueZ drives
// it: it reads the object tree via GetManagedObjects, calls WriteValue when the
// host writes the TX characteristic and StartNotify/StopNotify on subscribe.
type atvvPeripheral struct {
	conn *dbus.Conn

	adapter dbus.ObjectPath
	appPath dbus.ObjectPath
	advPath dbus.ObjectPath
	name    string

	// onTxWrite is called with each host write to the TX characteristic.
	onTxWrite func([]byte)

	mu                sync.Mutex
	audioSubscribed   bool
	controlSubscribed bool
	stopping          bool
	lastValue         map[dbus.ObjectPath][]byte

	objects map[dbus.ObjectPath]map[string]map[string]dbus.Variant

	// reAdv coalesces re-advertise requests: BlueZ calls Advertisement.Release
	// when it frees the advertising instance (e.g. after the host disconnects),
	// and a peripheral that wants to stay reachable must register again. A
	// buffered channel of one keeps repeated releases from piling up goroutines.
	reAdv chan struct{}
}

// startAtvv connects to the system bus, exports the ATVV GATT application and
// starts advertising on the given BlueZ adapter path. onTx receives the raw
// bytes the host writes to the TX characteristic. localName is the advertised
// name (the host derives the RC-XXXX device id from it).
func startAtvv(adapter dbus.ObjectPath, localName string, onTx func([]byte)) (*atvvPeripheral, error) {
	conn, err := dbus.SystemBus()
	if err != nil {
		return nil, fmt.Errorf("connect to system bus: %w", err)
	}

	p := &atvvPeripheral{
		conn:      conn,
		adapter:   adapter,
		appPath:   dbus.ObjectPath(appBase),
		advPath:   advPath,
		name:      localName,
		onTxWrite: onTx,
		lastValue: map[dbus.ObjectPath][]byte{},
		reAdv:     make(chan struct{}, 1),
	}

	if err := p.exportObjects(localName); err != nil {
		return nil, err
	}

	if err := p.registerApplication(); err != nil {
		return nil, err
	}
	log.Printf("e1atvv: GATT application registered at %s", p.appPath)

	// bluetoothd can restart under us; it then forgets every registration while
	// our exported objects and D-Bus connection survive. Re-register both so the
	// pen never advertises a device with no GATT services.
	go p.watchBluezRestarts()

	// The advertisement is best-effort. BlueZ refuses to register one while a
	// host is already connected, and the pen need not be discoverable then
	// anyway, but a registration failure must not kill the daemon: keep it up
	// and let the supervisor register the advertisement as soon as BlueZ allows
	// it (e.g. right after the host disconnects).
	go p.advertisingSupervisor()
	if err := p.registerAdvertisement(); err != nil {
		log.Printf("e1atvv: advertisement not registered yet: %v (retrying)", err)
		p.scheduleReAdvertise()
	} else {
		log.Printf("e1atvv: advertising as %q on %s", localName, adapter)
	}

	// Baseline: a fresh daemon has no subscriber, so clear any stale pairing
	// state left by a previous run before the pen's UI reads it.
	writePairState(false)

	return p, nil
}

// registerApplication registers the exported GATT object tree with BlueZ. It is
// safe to call again after a bluetoothd restart (the previous registration is
// gone by then); calling it while already registered returns an error the
// caller may log and ignore.
func (p *atvvPeripheral) registerApplication() error {
	adapterObj := p.conn.Object(bluezService, p.adapter)
	if err := adapterObj.Call(gattManagerIface+".RegisterApplication", 0,
		p.appPath, map[string]dbus.Variant{}).Err; err != nil {
		return fmt.Errorf("register GATT application: %w", err)
	}
	return nil
}

// watchBluezRestarts re-registers the GATT application and the advertisement
// whenever bluetoothd comes back up. A restart wipes every registration BlueZ
// held for us, but our exported objects and the D-Bus connection survive, so
// without re-registering the pen keeps advertising a device whose service
// discovery comes back empty — the host then sees "service missing" and drops
// the link. NameOwnerChanged on org.bluez is the reliable signal for this.
func (p *atvvPeripheral) watchBluezRestarts() {
	ch := make(chan *dbus.Signal, 8)
	p.conn.Signal(ch)
	defer p.conn.RemoveSignal(ch)

	if err := p.conn.AddMatchSignal(
		dbus.WithMatchObjectPath("/org/freedesktop/DBus"),
		dbus.WithMatchInterface("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg(0, bluezService),
	); err != nil {
		log.Printf("e1atvv: watch bluetoothd restarts: %v", err)
		return
	}

	for sig := range ch {
		if p.isStopping() {
			return
		}
		// NameOwnerChanged carries (name, oldOwner, newOwner); an empty new
		// owner means bluetoothd went away and we wait for the next signal.
		if len(sig.Body) < 3 {
			continue
		}
		newOwner, _ := sig.Body[2].(string)
		if newOwner == "" {
			continue
		}
		log.Printf("e1atvv: bluetoothd restarted; re-registering GATT application and advertisement")
		if err := p.registerApplication(); err != nil {
			log.Printf("e1atvv: re-register GATT application: %v", err)
		}
		p.scheduleReAdvertise()
	}
}

// registerAdvertisement (re)registers the LE advertisement at advPath. It is
// safe to call again after BlueZ has released the previous instance.
func (p *atvvPeripheral) registerAdvertisement() error {
	adapterObj := p.conn.Object(bluezService, p.adapter)
	return adapterObj.Call(advManagerIface+".RegisterAdvertisement", 0,
		p.advPath, map[string]dbus.Variant{}).Err
}

// scheduleReAdvertise asks the supervisor to (re)register the advertisement,
// coalescing repeats so only one attempt is ever pending.
func (p *atvvPeripheral) scheduleReAdvertise() {
	select {
	case p.reAdv <- struct{}{}:
	default:
	}
}

// advertisingSupervisor re-registers the advertisement whenever it is missing.
// BlueZ releases the instance when the host disconnects (a peripheral that
// wants to stay reachable must register again), and it refuses registration
// while a host is connected — so an attempt can fail and is retried until it
// succeeds. Without this the pen goes dark the moment BlueZ frees the instance
// and the host can never find it again.
func (p *atvvPeripheral) advertisingSupervisor() {
	for range p.reAdv {
		// Retry until the advertisement registers or we shut down. BlueZ may
		// reject it while a host is still connected; the next attempt after the
		// connection drops will succeed.
		for !p.isStopping() {
			time.Sleep(2 * time.Second)
			if p.isStopping() {
				return
			}
			if err := p.registerAdvertisement(); err != nil {
				log.Printf("e1atvv: advertisement not registered yet: %v", err)
				continue
			}
			log.Printf("e1atvv: advertising as %q on %s", p.name, p.adapter)
			// Drop a token queued while we were registering, so a stale request
			// does not make us register again while already advertising.
			select {
			case <-p.reAdv:
			default:
			}
			break
		}
	}
}

func (p *atvvPeripheral) isStopping() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stopping
}

// hasAudioSubscriber reports whether a host has subscribed to the Audio
// characteristic. Without one there is nobody to stream to, and opening the
// microphone would needlessly contend with the pen's own recorder.
func (p *atvvPeripheral) hasAudioSubscriber() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.audioSubscribed
}

// stop unregisters the advertisement and the GATT application.
func (p *atvvPeripheral) stop() {
	p.mu.Lock()
	p.stopping = true
	p.mu.Unlock()
	adapterObj := p.conn.Object(bluezService, p.adapter)
	if call := adapterObj.Call(advManagerIface+".UnregisterAdvertisement", 0, p.advPath); call.Err != nil {
		log.Printf("e1atvv: unregister advertisement: %v", call.Err)
	}
	if call := adapterObj.Call(gattManagerIface+".UnregisterApplication", 0, p.appPath); call.Err != nil {
		log.Printf("e1atvv: unregister application: %v", call.Err)
	}
}

// exportObjects publishes the service, its three characteristics, the two CCCD
// descriptors, the ObjectManager the tree is read from and the advertisement.
func (p *atvvPeripheral) exportObjects(localName string) error {
	p.objects = map[dbus.ObjectPath]map[string]map[string]dbus.Variant{
		servicePath: {
			gattServiceIface: {
				"UUID":    dbus.MakeVariant(serviceUUID),
				"Primary": dbus.MakeVariant(true),
			},
		},
		txPath: {
			gattCharIface: {
				"UUID":    dbus.MakeVariant(txUUID),
				"Service": dbus.MakeVariant(servicePath),
				"Flags":   dbus.MakeVariant([]string{"write-without-response", "write"}),
			},
		},
		audioPath: {
			gattCharIface: {
				"UUID":    dbus.MakeVariant(audioUUID),
				"Service": dbus.MakeVariant(servicePath),
				"Flags":   dbus.MakeVariant([]string{"notify"}),
			},
		},
		controlPath: {
			gattCharIface: {
				"UUID":    dbus.MakeVariant(controlUUID),
				"Service": dbus.MakeVariant(servicePath),
				"Flags":   dbus.MakeVariant([]string{"notify"}),
			},
		},
		audioDescPath: {
			gattDescIface: {
				"UUID":           dbus.MakeVariant(cccdUUID),
				"Characteristic": dbus.MakeVariant(audioPath),
				"Flags":          dbus.MakeVariant([]string{"read", "write"}),
			},
		},
		controlDescPath: {
			gattDescIface: {
				"UUID":           dbus.MakeVariant(cccdUUID),
				"Characteristic": dbus.MakeVariant(controlPath),
				"Flags":          dbus.MakeVariant([]string{"read", "write"}),
			},
		},
	}

	// The application root: BlueZ calls GetManagedObjects here to learn the tree.
	if err := p.conn.Export(&objectManager{p.objects}, p.appPath, objectManagerIface); err != nil {
		return fmt.Errorf("export ObjectManager: %w", err)
	}

	if _, err := prop.Export(p.conn, servicePath, prop.Map{
		gattServiceIface: {
			"UUID":    {Value: serviceUUID, Emit: prop.EmitConst},
			"Primary": {Value: true, Emit: prop.EmitConst},
		},
	}); err != nil {
		return fmt.Errorf("export service: %w", err)
	}

	chars := []struct {
		path  dbus.ObjectPath
		role  charRole
		uuid  string
		flags []string
	}{
		{txPath, roleTx, txUUID, []string{"write-without-response", "write"}},
		{audioPath, roleAudio, audioUUID, []string{"notify"}},
		{controlPath, roleControl, controlUUID, []string{"notify"}},
	}
	for _, c := range chars {
		if err := p.conn.Export(&gattChar{p: p, path: c.path, role: c.role}, c.path, gattCharIface); err != nil {
			return fmt.Errorf("export characteristic %s: %w", c.path, err)
		}
		if _, err := prop.Export(p.conn, c.path, prop.Map{
			gattCharIface: {
				"UUID":    {Value: c.uuid, Emit: prop.EmitConst},
				"Service": {Value: servicePath, Emit: prop.EmitConst},
				"Flags":   {Value: c.flags, Emit: prop.EmitConst},
				"Value":   {Value: []byte{}, Emit: prop.EmitFalse},
			},
		}); err != nil {
			return fmt.Errorf("export characteristic properties %s: %w", c.path, err)
		}
	}

	descs := []struct {
		path      dbus.ObjectPath
		character dbus.ObjectPath
	}{
		{audioDescPath, audioPath},
		{controlDescPath, controlPath},
	}
	for _, d := range descs {
		if err := p.conn.Export(&gattDesc{p: p, path: d.path}, d.path, gattDescIface); err != nil {
			return fmt.Errorf("export descriptor %s: %w", d.path, err)
		}
		if _, err := prop.Export(p.conn, d.path, prop.Map{
			gattDescIface: {
				"UUID":           {Value: cccdUUID, Emit: prop.EmitConst},
				"Characteristic": {Value: d.character, Emit: prop.EmitConst},
				"Flags":          {Value: []string{"read", "write"}, Emit: prop.EmitConst},
				"Value":          {Value: []byte{0x00, 0x00}, Emit: prop.EmitFalse},
			},
		}); err != nil {
			return fmt.Errorf("export descriptor properties %s: %w", d.path, err)
		}
	}

	if err := p.conn.Export(&advertisement{p: p}, p.advPath, advertIface); err != nil {
		return fmt.Errorf("export advertisement: %w", err)
	}
	if _, err := prop.Export(p.conn, p.advPath, prop.Map{
		advertIface: {
			"Type":           {Value: "peripheral", Emit: prop.EmitConst},
			"ServiceUUIDs":   {Value: []string{serviceUUID}, Emit: prop.EmitConst},
			"LocalName":      {Value: localName, Emit: prop.EmitConst},
			"IncludeTxPower": {Value: false, Emit: prop.EmitConst},
		},
	}); err != nil {
		return fmt.Errorf("export advertisement properties: %w", err)
	}
	return nil
}

// notifyControl sends a Control notify payload to the host.
func (p *atvvPeripheral) notifyControl(b []byte) error {
	p.mu.Lock()
	subscribed := p.controlSubscribed
	p.mu.Unlock()
	if !subscribed {
		log.Printf("e1atvv: dropping control frame (not subscribed): % x", b)
		return nil
	}
	return p.emitValue(controlPath, b)
}

// notifyAudio sends an Audio notify payload, but only while the host has
// subscribed (it subscribes after Control).
func (p *atvvPeripheral) notifyAudio(b []byte) error {
	p.mu.Lock()
	subscribed := p.audioSubscribed
	p.mu.Unlock()
	if !subscribed {
		return nil
	}
	return p.emitValue(audioPath, b)
}

// emitValue updates the characteristic's cached value and emits the
// PropertiesChanged signal BlueZ turns into a notification.
func (p *atvvPeripheral) emitValue(path dbus.ObjectPath, value []byte) error {
	p.mu.Lock()
	p.lastValue[path] = append([]byte(nil), value...)
	p.mu.Unlock()
	return p.conn.Emit(path, propertiesIface+".PropertiesChanged", gattCharIface,
		map[string]dbus.Variant{"Value": dbus.MakeVariant(value)}, []string{})
}

// objectManager answers org.freedesktop.DBus.ObjectManager on the app root.
type objectManager struct {
	objects map[dbus.ObjectPath]map[string]map[string]dbus.Variant
}

func (o *objectManager) GetManagedObjects() (map[dbus.ObjectPath]map[string]map[string]dbus.Variant, *dbus.Error) {
	return o.objects, nil
}

// gattChar implements org.bluez.GattCharacteristic1.
type gattChar struct {
	p    *atvvPeripheral
	path dbus.ObjectPath
	role charRole
}

func (c *gattChar) ReadValue(options map[string]dbus.Variant) ([]byte, *dbus.Error) {
	c.p.mu.Lock()
	defer c.p.mu.Unlock()
	return c.p.lastValue[c.path], nil
}

func (c *gattChar) WriteValue(value []byte, options map[string]dbus.Variant) *dbus.Error {
	if c.role == roleTx && c.p.onTxWrite != nil {
		c.p.onTxWrite(append([]byte(nil), value...))
	}
	return nil
}

func (c *gattChar) StartNotify() *dbus.Error {
	c.p.mu.Lock()
	switch c.role {
	case roleAudio:
		c.p.audioSubscribed = true
	case roleControl:
		c.p.controlSubscribed = true
	}
	connected := c.p.audioSubscribed || c.p.controlSubscribed
	c.p.mu.Unlock()
	log.Printf("e1atvv: host subscribed %s", c.path)
	writePairState(connected)
	return nil
}

func (c *gattChar) StopNotify() *dbus.Error {
	c.p.mu.Lock()
	switch c.role {
	case roleAudio:
		c.p.audioSubscribed = false
	case roleControl:
		c.p.controlSubscribed = false
	}
	connected := c.p.audioSubscribed || c.p.controlSubscribed
	c.p.mu.Unlock()
	log.Printf("e1atvv: host unsubscribed %s", c.path)
	writePairState(connected)
	return nil
}

// gattDesc implements org.bluez.GattDescriptor1 (the CCCD).
type gattDesc struct {
	p    *atvvPeripheral
	path dbus.ObjectPath
}

func (d *gattDesc) ReadValue(options map[string]dbus.Variant) ([]byte, *dbus.Error) {
	d.p.mu.Lock()
	defer d.p.mu.Unlock()
	if v, ok := d.p.lastValue[d.path]; ok {
		return v, nil
	}
	return []byte{0x00, 0x00}, nil
}

func (d *gattDesc) WriteValue(value []byte, options map[string]dbus.Variant) *dbus.Error {
	d.p.mu.Lock()
	d.p.lastValue[d.path] = append([]byte(nil), value...)
	d.p.mu.Unlock()
	return nil
}

// advertisement implements org.bluez.LEAdvertisement1.
type advertisement struct {
	p *atvvPeripheral
}

// Release is called by BlueZ when it drops the advertising instance (typically
// after the host disconnects). Schedule a re-register so the pen stays
// discoverable, unless we are shutting down.
func (a *advertisement) Release() *dbus.Error {
	if a.p.isStopping() {
		log.Printf("e1atvv: advertisement released (shutting down)")
		return nil
	}
	log.Printf("e1atvv: advertisement released by BlueZ, scheduling re-register")
	a.p.scheduleReAdvertise()
	return nil
}
