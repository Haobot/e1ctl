// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"bufio"
	"context"
	"encoding/json"
	"strings"
	"time"

	"e1ctl/internal/e1"
)

// Event is one sync progress line from GET /v1/events.
type Event struct {
	Time   time.Time      `json:"time"`
	Kind   string         `json:"kind"`
	Device string         `json:"device,omitempty"`
	Fields map[string]any `json:"fields,omitempty"`
}

// RecorderFromEvent builds a recorder state from a "recording" event, whose
// fields carry "recording", "path" and "since".
func RecorderFromEvent(e Event) *e1.RecorderState {
	rec := &e1.RecorderState{}
	rec.Recording, _ = e.Fields["recording"].(bool)
	rec.Path, _ = e.Fields["path"].(string)
	rec.Since = int64(intField(e.Fields["since"]))
	return rec
}

// ReadEvents streams /v1/events and calls fn for each data line. Lines that are
// not `data: <json>` are ignored. It returns when the stream ends or the context
// is cancelled.
func ReadEvents(ctx context.Context, c *Client, fn func(Event)) error {
	rc, err := c.Open(ctx, "/v1/events")
	if err != nil {
		return err
	}
	defer rc.Close()

	sc := bufio.NewScanner(rc)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line := sc.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var e Event
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &e); err != nil {
			continue
		}
		fn(e)
	}
	return sc.Err()
}
