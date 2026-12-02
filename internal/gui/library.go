// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Entry is one local-first recording from GET /v1/library.
type Entry struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Type        string    `json:"type"`
	Serial      string    `json:"serial"`
	WavPath     string    `json:"wavPath"`
	LocalPath   string    `json:"localPath"`
	Status      string    `json:"status"`
	State       string    `json:"state"`
	Created     time.Time `json:"created"`
	DurationSec int       `json:"durationSec"`
	Size        int64     `json:"size"`
}

// Row is the presentation form of an Entry.
type Row struct {
	ID          string
	Title       string
	State       string
	LocalPath   string
	Created     time.Time
	DurationSec int
}

// FetchLibrary loads the local recordings. It needs no pen attached.
func FetchLibrary(ctx context.Context, c *Client) ([]Entry, error) {
	b, err := c.Get(ctx, "/v1/library")
	if err != nil {
		return nil, err
	}
	var entries []Entry
	if err := json.Unmarshal(b, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// FilterRows applies the filter pill and the search query.
func FilterRows(entries []Entry, filter, query string) []Row {
	var out []Row
	q := strings.ToLower(strings.TrimSpace(query))
	for _, e := range entries {
		if !matchFilter(e.State, filter) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(e.Title), q) {
			continue
		}
		out = append(out, Row{
			ID:          e.ID,
			Title:       e.Title,
			State:       e.State,
			LocalPath:   e.LocalPath,
			Created:     e.Created,
			DurationSec: e.DurationSec,
		})
	}
	return out
}

func matchFilter(state, filter string) bool {
	switch filter {
	case "copied":
		return state == "copied"
	case "on-pen":
		return state == "on-pen"
	case "failed":
		return state == "failed"
	case "too-short":
		return state == "too-short"
	default:
		return true
	}
}

// DurationLine formats a recording duration for the row view.
func DurationLine(lang string, sec int) string {
	if sec <= 0 {
		return T(lang, "duration.sec0")
	}
	m, s := sec/60, sec%60
	switch {
	case m >= 60:
		return fmt.Sprintf(T(lang, "duration.hour"), m/60, m%60)
	case m > 0:
		return fmt.Sprintf(T(lang, "duration.min"), m, s)
	default:
		return fmt.Sprintf(T(lang, "duration.sec"), sec)
	}
}
