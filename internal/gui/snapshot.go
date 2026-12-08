// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"context"
	"encoding/json"
	"time"

	"e1ctl/internal/e1"
	"e1ctl/internal/pendisco"
	"e1ctl/internal/store"
)

// Snapshot is the hero's data: the selected device, the known pens, the jobs
// and the last sync time.
type Snapshot struct {
	Device   *e1.Device
	Pens     []pendisco.Pen
	Jobs     []store.Job
	LastSync time.Time
}

// FetchSnapshot loads the hero data. The last-sync time is the newest job's
// Created time; the server exposes no dedicated route for it.
func FetchSnapshot(ctx context.Context, c *Client) (Snapshot, error) {
	var s Snapshot

	devs, err := c.Get(ctx, "/v1/devices")
	if err != nil {
		return s, err
	}
	var devices []e1.Device
	if err := json.Unmarshal(devs, &devices); err != nil {
		return s, err
	}
	if len(devices) > 0 {
		s.Device = &devices[0]
	}

	pens, err := c.Get(ctx, "/v1/pens")
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(pens, &s.Pens); err != nil {
		return s, err
	}

	jobs, err := c.Get(ctx, "/v1/jobs")
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(jobs, &s.Jobs); err != nil {
		return s, err
	}
	for _, j := range s.Jobs {
		if j.Created.After(s.LastSync) {
			s.LastSync = j.Created
		}
	}
	return s, nil
}

// FetchRecorder loads the pen's live recording state from /v1/status. A nil
// state with a nil error means the pen is idle or has no hook installed. It is
// kept apart from FetchSnapshot because /v1/status needs a pen and would
// otherwise fail the whole snapshot when none is connected.
func FetchRecorder(ctx context.Context, c *Client) (*e1.RecorderState, error) {
	b, err := c.Get(ctx, "/v1/status")
	if err != nil {
		return nil, err
	}
	var st e1.Status
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, err
	}
	return st.Recorder, nil
}
