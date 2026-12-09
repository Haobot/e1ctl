// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"encoding/binary"
	"flag"
	"io"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
)

// evdev event types we care about.
const (
	evKey = 0x01
)

// inputEvent mirrors struct input_event on a 64-bit kernel: two 64-bit timeval
// fields, then the 16/16/32-bit type/code/value triple (24 bytes total).
type inputEvent struct {
	Sec   int64
	Usec  int64
	Type  uint16
	Code  uint16
	Value int32
}

func main() {
	adapter := flag.String("adapter", "/org/bluez/hci0", "BlueZ adapter object path")
	name := flag.String("name", "RC-E101", "advertised name (host reads RC-XXXX from it)")
	device := flag.String("device", "hw:0,0", "ALSA capture device")
	rate := flag.Int("rate", 16000, "capture sample rate (Hz)")
	evdevPath := flag.String("evdev", "/dev/input/event3", "input device with the record key")
	recordKey := flag.Int("record-key", 4, "evdev key code of the record key")
	frameBytes := flag.Int("frame", defaultFrameBytes, "ADPCM frame size advertised in CAPS")
	flag.Parse()

	log.SetFlags(log.LstdFlags | log.Lmicroseconds)

	session := newRemoteSession(*frameBytes)

	var mu sync.Mutex // guards session
	var periph *atvvPeripheral

	onTx := func(b []byte) {
		mu.Lock()
		frames := session.handleTx(b)
		mu.Unlock()
		for _, f := range frames {
			if err := periph.notifyControl(f); err != nil {
				log.Printf("e1atvv: control notify: %v", err)
			}
		}
	}

	p, err := startAtvv(dbus.ObjectPath(*adapter), *name, onTx)
	if err != nil {
		log.Fatalf("e1atvv: %v", err)
	}
	periph = p

	press := func() {
		mu.Lock()
		frames := session.press()
		mu.Unlock()
		log.Printf("e1atvv: record key pressed")
		for _, f := range frames {
			if err := periph.notifyControl(f); err != nil {
				log.Printf("e1atvv: control notify: %v", err)
			}
		}
	}
	release := func() {
		mu.Lock()
		frames := session.release()
		mu.Unlock()
		log.Printf("e1atvv: record key released")
		for _, f := range frames {
			if err := periph.notifyControl(f); err != nil {
				log.Printf("e1atvv: control notify: %v", err)
			}
		}
	}

	go func() {
		if err := watchKeys(*evdevPath, uint16(*recordKey), press, release); err != nil {
			log.Fatalf("e1atvv: watching %s: %v", *evdevPath, err)
		}
	}()

	go captureLoop(periph, session, &mu, *device, *rate)

	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, syscall.SIGINT, syscall.SIGTERM)
	<-sigc
	log.Printf("e1atvv: shutting down")
	p.stop()
}

// keyDebounce filters the contact bounce of the ADC record key. The raw device
// emits several press/release edges within a couple of milliseconds on a single
// physical press; the host reads hold duration to tell a tap from a long press,
// so uncorrected chatter looks like several taps and never starts a stream.
// Edges closer together than this are dropped, so one press yields exactly one
// press/release pair while a genuine hold (hundreds of ms) passes through.
const keyDebounce = 50 * time.Millisecond

// keyDebouncer folds the raw EV_KEY edges of one key into clean press/release
// edges. An edge is forwarded only when the key has been in the opposite state
// for at least window, so a burst of bounce collapses to a single transition
// and a real hold (well over window) is preserved.
type keyDebouncer struct {
	pressed       bool
	debounceUntil time.Time
	window        time.Duration
}

// fold consumes one EV_KEY value (1 press, 0 release) observed at now and
// reports whether it should be forwarded as a press or a release. Auto-repeat
// (a press while already pressed) and bounce inside the window are dropped.
func (d *keyDebouncer) fold(value int32, now time.Time) (press, release bool) {
	switch value {
	case 1:
		if !d.pressed && now.After(d.debounceUntil) {
			d.pressed = true
			d.debounceUntil = now.Add(d.window)
			return true, false
		}
	case 0:
		if d.pressed && now.After(d.debounceUntil) {
			d.pressed = false
			d.debounceUntil = now.Add(d.window)
			return false, true
		}
	}
	return false, false
}

// watchKeys blocks reading evdev key events and calls onPress/onRelease on the
// press and release edges of key (autorepeat is ignored, contact bounce is
// debounced).
func watchKeys(path string, key uint16, onPress, onRelease func()) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	d := keyDebouncer{window: keyDebounce}
	var ev inputEvent
	for {
		if err := binary.Read(f, binary.LittleEndian, &ev); err != nil {
			return err
		}
		if ev.Type != evKey || ev.Code != key {
			continue
		}
		if press, release := d.fold(ev.Value, time.Now()); press {
			onPress()
		} else if release {
			onRelease()
		}
	}
}

// captureLoop runs arecord continuously and pushes mono samples into the
// session. It restarts arecord if it dies.
func captureLoop(p *atvvPeripheral, session *remoteSession, mu *sync.Mutex, device string, rate int) {
	for {
		cmd := exec.Command("arecord",
			"-D", device, "-f", "S16_LE", "-r", strconv.Itoa(rate),
			"-c", "2", "-t", "raw", "-q", "-")
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			log.Printf("e1atvv: arecord pipe: %v", err)
			time.Sleep(time.Second)
			continue
		}
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			log.Printf("e1atvv: start arecord on %s: %v", device, err)
			time.Sleep(time.Second)
			continue
		}
		log.Printf("e1atvv: capturing from %s at %d Hz", device, rate)
		readPCM(stdout, p, session, mu)
		_ = cmd.Wait()
		log.Printf("e1atvv: arecord exited, restarting")
		time.Sleep(500 * time.Millisecond)
	}
}

// readPCM downmixes the interleaved stereo S16_LE stream to mono and feeds the
// session in ~20 ms chunks, emitting one ADPCM frame per whole frame's worth.
func readPCM(r io.Reader, p *atvvPeripheral, session *remoteSession, mu *sync.Mutex) {
	const chunkFrames = 320 // 20 ms at 16 kHz
	buf := make([]byte, chunkFrames*4)
	mono := make([]int16, chunkFrames)
	for {
		if _, err := io.ReadFull(r, buf); err != nil {
			return
		}
		for i := 0; i < chunkFrames; i++ {
			l := int16(binary.LittleEndian.Uint16(buf[i*4:]))
			rr := int16(binary.LittleEndian.Uint16(buf[i*4+2:]))
			mono[i] = int16((int(l) + int(rr)) / 2)
		}
		mu.Lock()
		frames := session.feedPCM(mono)
		mu.Unlock()
		for _, f := range frames {
			if err := p.notifyAudio(f); err != nil {
				log.Printf("e1atvv: audio notify: %v", err)
			}
		}
	}
}
