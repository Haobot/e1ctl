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
	ID        string
	Title     string
	Meta      string
	State     string
	LocalPath string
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
			ID:        e.ID,
			Title:     e.Title,
			Meta:      rowMeta(e),
			State:     e.State,
			LocalPath: e.LocalPath,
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

func rowMeta(e Entry) string {
	when := "未知时间"
	if !e.Created.IsZero() {
		when = e.Created.Local().Format("2006-01-02 15:04")
	}
	return fmt.Sprintf("%s · %s", when, formatDuration(e.DurationSec))
}

func formatDuration(sec int) string {
	if sec <= 0 {
		return "0秒"
	}
	m, s := sec/60, sec%60
	if m >= 60 {
		return fmt.Sprintf("%d小时%02d分", m/60, m%60)
	}
	return fmt.Sprintf("%d分%02d秒", m, s)
}
