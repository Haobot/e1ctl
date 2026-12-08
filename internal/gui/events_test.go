// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReadEvents(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/events" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"time\":\"2026-12-02T00:00:00Z\",\"kind\":\"copying\",\"fields\":{\"file\":\"a.wav\",\"done\":1,\"total\":3}}\n\n")
		if fl != nil {
			fl.Flush()
		}
		fmt.Fprint(w, "this is not a data line\n\n")
		fmt.Fprint(w, "data: {\"time\":\"2026-12-02T00:00:01Z\",\"kind\":\"done\",\"fields\":{\"summary\":{\"copied\":1}}}\n\n")
		if fl != nil {
			fl.Flush()
		}
	}))
	defer srv.Close()

	var got []Event
	if err := ReadEvents(context.Background(), NewClient(srv.URL, ""), func(e Event) {
		got = append(got, e)
	}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d events, want 2: %+v", len(got), got)
	}
	if got[0].Kind != "copying" || got[1].Kind != "done" {
		t.Fatalf("kinds = %q, %q", got[0].Kind, got[1].Kind)
	}
	if got[0].Fields["file"] != "a.wav" {
		t.Fatalf("fields = %+v", got[0].Fields)
	}
}

func TestRecorderFromEvent(t *testing.T) {
	e := Event{Kind: "recording", Fields: map[string]any{
		"recording": true,
		"path":      "/sdcard/tempUser/2026.12/20261209004812_meeting.wav",
		"since":     float64(1796748492),
	}}
	rec := RecorderFromEvent(e)
	if !rec.Recording {
		t.Error("recording = false, want true")
	}
	if rec.Path != "/sdcard/tempUser/2026.12/20261209004812_meeting.wav" {
		t.Errorf("path = %q", rec.Path)
	}
	if rec.Since != 1796748492 {
		t.Errorf("since = %d", rec.Since)
	}

	stop := RecorderFromEvent(Event{Kind: "recording", Fields: map[string]any{"recording": false}})
	if stop.Recording || stop.Path != "" || stop.Since != 0 {
		t.Errorf("stop event = %+v", stop)
	}
}
