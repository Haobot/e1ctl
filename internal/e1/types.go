// Package e1 talks to a Sogou E1 recorder over adb: detection, status, the
// recording list, pulling audio, and the pen-side helper programs.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package e1

import "time"

// Clock status values read from /userdata/e1sync/state/clock_status.
const (
	ClockSynced    = "synced"
	ClockRTC       = "rtc_ok"
	ClockEstimated = "estimated"
	ClockUnknown   = "unknown"
)

// Charging reports a battery status of Charging or Full.
func Charging(status string) bool {
	return status == "Charging" || status == "Full"
}

// Device is one E1 found over adb.
type Device struct {
	Serial      string    `json:"serial"`  // adb serial
	SN          string    `json:"sn"`      // product serial number
	Model       string    `json:"model"`   // /proc/device-tree/model
	Clock       string    `json:"clock"`   // synced | rtc_ok | estimated | unknown
	Battery     *int      `json:"battery"` // percent, nil if unreadable
	Charging    bool      `json:"charging"`
	FreeBytes   *int64    `json:"freeBytes"` // free space on the recording partition
	Firmware    string    `json:"firmware"`
	SSID        string    `json:"ssid"`
	BSSID       string    `json:"bssid"`
	Uploader    bool      `json:"uploaderInstalled"` // our WiFi uploader is on the pen
	UploaderRun bool      `json:"uploaderRunning"`
	LastSeen    time.Time `json:"lastSeen"`
}

// Recording is one row of the pen's record_table.
type Recording struct {
	RecordID      int       `json:"recordId"`
	ID            string    `json:"id"` // e1:<sn>:<primaryPath>
	Type          string    `json:"type"`
	Title         string    `json:"title"`
	Created       time.Time `json:"created"`
	Duration      int       `json:"durationSec"`
	Marks         []int     `json:"marks"`
	WavPath       string    `json:"wavPath"` // primary audio on the pen; the mp3 for 备忘
	Mp3Path       string    `json:"mp3Path"`
	BSSIDs        []string  `json:"bssids"`
	TimeUncertain bool      `json:"timeUncertain"`
}

// ComponentState is missing / current / outdated.
type ComponentState string

const (
	StateMissing  ComponentState = "missing"
	StateCurrent  ComponentState = "current"
	StateOutdated ComponentState = "outdated"
)

// Programs is the health of the programs we install on the pen, matching the
// Mac app's PenComponents.
type Programs struct {
	Clock        ComponentState `json:"clock"`
	ClockRunning bool           `json:"clockRunning"`
	Uploader     ComponentState `json:"uploader"`
	UploaderRun  bool           `json:"uploaderRunning"`
	UploaderVer  string         `json:"uploaderVersion"`
	Hook         ComponentState `json:"hook"`
	Atvv         ComponentState `json:"atvv"`
	AtvvRun      bool           `json:"atvvRunning"`
}

// AnyOutdated reports whether any component is outdated.
func (p Programs) AnyOutdated() bool {
	return p.Clock == StateOutdated || p.Uploader == StateOutdated ||
		p.Hook == StateOutdated || p.Atvv == StateOutdated
}

// StoreCounts is the store view the status command needs. internal/store
// implements it, so e1 does not have to import store.
type StoreCounts interface {
	RecordingCount(since time.Time) int
	LastSync() (time.Time, bool)
}

// RecorderState is the pen's live recording state, published by the optional
// pen-side hook to /userdata/e1sync/state/recording. It is nil when the hook is
// not installed.
type RecorderState struct {
	Recording bool   `json:"recording"`
	Path      string `json:"path"`  // the wav currently being written, when recording
	Since     int64  `json:"since"` // unix seconds of the last transition
}

// Status aggregates everything e1ctl reports about the pen.
type Status struct {
	Device         *Device        `json:"device"`
	Programs       *Programs      `json:"programs"`
	Recorder       *RecorderState `json:"recorder,omitempty"`
	RecordingCount int            `json:"recordingCount"`
	LastSync       *time.Time     `json:"lastSync"`
}
