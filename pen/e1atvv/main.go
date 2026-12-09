// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"encoding/binary"
	"flag"
	"io"
	"log"
	"math"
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
	device := flag.String("device", "hw:2,0", "ALSA capture device (the PDM mic array on card 2)")
	rate := flag.Int("rate", 16000, "capture sample rate (Hz)")
	channels := flag.Int("channels", 8, "capture channel count (the PDM array only opens with 2-8)")
	settleMs := flag.Int("settle-ms", 120, "discard this many ms of capture at each stream start (PDM power-on transient)")
	evdevPath := flag.String("evdev", "/dev/input/event3", "input device with the record key")
	recordKey := flag.Int("record-key", 4, "evdev key code of the record key")
	frameBytes := flag.Int("frame", defaultFrameBytes, "ADPCM frame size advertised in CAPS")
	flag.Parse()

	log.SetFlags(log.LstdFlags | log.Lmicroseconds)

	session := newRemoteSession(*frameBytes)

	var mu sync.Mutex // guards session
	var periph *atvvPeripheral

	// holdMu guards held/holdTimer and serialises opening the microphone against
	// releasing the key, so a press/release landing on the hold threshold cannot
	// leave a capture running after the key is up.
	var holdMu sync.Mutex
	var held bool
	var holdTimer *time.Timer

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

	capture := &captureManager{device: *device, rate: *rate, channels: *channels, settleMs: *settleMs}

	// openCapture starts capturing once the key has been held past holdToCapture:
	// only then is the press a voice-input hold rather than the pen's own
	// recorder toggle. Runs from the hold timer; holdMu makes it a no-op if the
	// key was released first.
	openCapture := func() {
		holdMu.Lock()
		defer holdMu.Unlock()
		if !held {
			return
		}
		// Only open the microphone when a host is actually listening; otherwise
		// there is nobody to stream to.
		if periph.hasAudioSubscriber() {
			capture.start(periph, session, &mu)
		} else {
			log.Printf("e1atvv: no audio subscriber, skipping capture")
		}
	}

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
		// Delay opening the microphone: a quick tap is the pen's own recorder's
		// start/pause toggle, and the PDM array is the very microphone that
		// recorder uses, so grabbing it on a tap makes the pen's recording fail
		// to start. The host takes the same holdToCapture window to tell a tap
		// from a hold, so the stream begins right as it confirms voice input.
		holdMu.Lock()
		held = true
		if holdTimer != nil {
			holdTimer.Stop()
		}
		holdTimer = time.AfterFunc(holdToCapture, openCapture)
		holdMu.Unlock()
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
		holdMu.Lock()
		held = false
		if holdTimer != nil {
			holdTimer.Stop()
			holdTimer = nil
		}
		capture.stop()
		holdMu.Unlock()
	}

	go func() {
		if err := watchKeys(*evdevPath, uint16(*recordKey), press, release); err != nil {
			log.Fatalf("e1atvv: watching %s: %v", *evdevPath, err)
		}
	}()

	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, syscall.SIGINT, syscall.SIGTERM)
	<-sigc
	log.Printf("e1atvv: shutting down")
	capture.stop()
	p.stop()
}

// keyDebounce filters the contact bounce of the ADC record key. The raw device
// emits several press/release edges within a couple of milliseconds on a single
// physical press; the host reads hold duration to tell a tap from a long press,
// so uncorrected chatter looks like several taps and never starts a stream.
// Edges closer together than this are dropped, so one press yields exactly one
// press/release pair while a genuine hold (hundreds of ms) passes through.
const keyDebounce = 50 * time.Millisecond

// holdToCapture is how long the record key must be held before the daemon opens
// the microphone. The PDM array is the same microphone the pen's own recorder
// uses, and a quick tap is that recorder's start/pause toggle: opening the mic
// on a tap steals the device and the pen's recording then fails (its timer runs
// but no audio is captured). The host takes the same 300 ms to tell a tap from
// a hold, so the stream begins right as it confirms voice input.
const holdToCapture = 300 * time.Millisecond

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

// captureManager runs arecord only while a voice stream is active. The ALSA
// capture device is exclusive on the pen: holding it open continuously (as an
// always-on capture would) makes the pen's own recorder fail to open the
// microphone — its timer runs but no audio is captured. So the device is opened
// once the key is held past holdToCapture and released when the key comes up.
type captureManager struct {
	device   string
	rate     int
	channels int
	settleMs int

	mu   sync.Mutex
	cmd  *exec.Cmd
	done chan struct{}
}

// start opens the capture device and pumps mono samples into the session. It is
// a no-op if a capture is already running.
func (cm *captureManager) start(p *atvvPeripheral, session *remoteSession, mu *sync.Mutex) {
	cm.mu.Lock()
	defer cm.mu.Unlock()
	if cm.cmd != nil {
		return
	}
	channels := cm.channels
	if channels < 1 {
		channels = 1
	}
	cmd := exec.Command("arecord",
		"-D", cm.device, "-f", "S16_LE", "-r", strconv.Itoa(cm.rate),
		"-c", strconv.Itoa(channels), "-t", "raw", "-q", "-")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		log.Printf("e1atvv: arecord pipe: %v", err)
		return
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		log.Printf("e1atvv: start arecord on %s: %v", cm.device, err)
		return
	}
	cm.cmd = cmd
	cm.done = make(chan struct{})
	done := cm.done
	settleFrames := cm.rate * cm.settleMs / 1000
	if settleFrames < 0 {
		settleFrames = 0
	}
	log.Printf("e1atvv: capturing from %s at %d Hz, %d ch (settle %d ms)", cm.device, cm.rate, channels, cm.settleMs)
	go func() {
		readPCM(stdout, p, session, mu, channels, settleFrames)
		_ = cmd.Wait()
		close(done)
		log.Printf("e1atvv: arecord exited")
	}()
}

// stop terminates the running capture, if any, and waits for it to exit so the
// device is free before the pen's recorder or the next press can open it.
func (cm *captureManager) stop() {
	cm.mu.Lock()
	cmd := cm.cmd
	done := cm.done
	cm.cmd = nil
	cm.done = nil
	cm.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
	if done != nil {
		<-done
	}
}

// channelWeightFloor keeps a dead channel (zero AC energy) at a small nonzero
// share of the downmix instead of a 0/0 divide on an all-silent block.
const channelWeightFloor = 1e-6

// readPCM downmixes the interleaved S16_LE stream (channels samples per frame)
// to mono and feeds the session in ~20 ms chunks, emitting one ADPCM frame per
// whole frame's worth.
//
// The pen's live microphone is the PDM array: it only opens with several
// channels, but of the 8 it reports ~6 are real mics arranged as three
// coherent pairs (0,1)(2,3)(4,5) pointing slightly apart, and 2 are dead
// (steady digital silence). A flat average over all 8 is wrong twice over: it
// dilutes the real mics by 6/8 and it phase-cancels the three pairs against
// each other (their signals add with unrelated phase, so the sum loses energy
// instead of gaining it) — measured ~7 dB of SNR lost. Instead each channel is
// weighted by its AC energy over the block, so a dead channel contributes
// nothing and the coherent mics dominate; the weights vary every 20 ms so the
// array follows whichever mic the speaker is nearest.
//
// settleFrames samples are discarded at the start: the PDM array saturates for
// a few ms the instant it powers up (every time arecord opens the device) and
// rings down over ~160 ms — the audible "thump" at the head of every clip.
func readPCM(r io.Reader, p *atvvPeripheral, session *remoteSession, mu *sync.Mutex, channels, settleFrames int) {
	const chunkFrames = 320 // 20 ms at 16 kHz
	if channels < 1 {
		channels = 1
	}
	if settleFrames < 0 {
		settleFrames = 0
	}
	frameBytes := channels * 2
	buf := make([]byte, chunkFrames*frameBytes)
	mono := make([]int16, chunkFrames)
	// Drop the array's power-on transient before streaming anything.
	for remaining := settleFrames; remaining > 0; {
		n := chunkFrames
		if n > remaining {
			n = remaining
		}
		if _, err := io.ReadFull(r, buf[:n*frameBytes]); err != nil {
			return
		}
		remaining -= n
	}
	sum := make([]float64, channels)
	energy := make([]float64, channels)
	for {
		if _, err := io.ReadFull(r, buf); err != nil {
			return
		}
		for c := 0; c < channels; c++ {
			sum[c] = 0
			energy[c] = 0
		}
		for i := 0; i < chunkFrames; i++ {
			base := i * frameBytes
			for c := 0; c < channels; c++ {
				v := float64(int16(binary.LittleEndian.Uint16(buf[base+c*2:])))
				sum[c] += v
				energy[c] += v * v
			}
		}
		total := 0.0
		for c := 0; c < channels; c++ {
			mean := sum[c] / chunkFrames
			e := energy[c] - mean*sum[c] // AC energy = Σx² - μΣx
			if e < 0 {
				e = 0
			}
			energy[c] = e + channelWeightFloor
			total += energy[c]
		}
		for i := 0; i < chunkFrames; i++ {
			base := i * frameBytes
			acc := 0.0
			for c := 0; c < channels; c++ {
				acc += energy[c] / total * float64(int16(binary.LittleEndian.Uint16(buf[base+c*2:])))
			}
			mono[i] = int16(math.Round(acc))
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
