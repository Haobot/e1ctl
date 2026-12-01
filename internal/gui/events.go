// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"bufio"
	"context"
	"encoding/json"
	"strings"
	"time"
)

// Event is one sync progress line from GET /v1/events.
type Event struct {
	Time   time.Time      `json:"time"`
	Kind   string         `json:"kind"`
	Device string         `json:"device,omitempty"`
	Fields map[string]any `json:"fields,omitempty"`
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
