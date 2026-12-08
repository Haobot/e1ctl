// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package ai

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestSourcesOrder(t *testing.T) {
	const gh = "https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/x.onnx"

	t.Run("default tries the mirrors then github", func(t *testing.T) {
		got := sources(gh, "")
		if len(got) != len(defaultMirrors)+1 {
			t.Fatalf("got %d sources, want %d", len(got), len(defaultMirrors)+1)
		}
		if last := got[len(got)-1]; last != gh {
			t.Fatalf("last source = %q, want the github URL", last)
		}
		for i, m := range defaultMirrors {
			if !strings.HasSuffix(got[i], gh) || !strings.HasPrefix(got[i], strings.TrimSuffix(m, "/")) {
				t.Fatalf("source %d = %q, want %q in front of the github URL", i, got[i], m)
			}
		}
	})

	t.Run("direct means github only", func(t *testing.T) {
		if got := sources(gh, MirrorDirect); len(got) != 1 || got[0] != gh {
			t.Fatalf("sources(direct) = %v, want just the github URL", got)
		}
	})

	t.Run("a configured mirror goes first and github stays as the fallback", func(t *testing.T) {
		got := sources(gh, "https://example.com/")
		want := "https://example.com/" + gh
		if len(got) != 2 || got[0] != want || got[1] != gh {
			t.Fatalf("sources(custom) = %v, want [%s %s]", got, want, gh)
		}
	})
}

func TestJoinMirror(t *testing.T) {
	const gh = "https://github.com/x"
	for in, want := range map[string]string{
		"https://gh-proxy.com/": "https://gh-proxy.com/" + gh,
		"https://gh-proxy.com":  "https://gh-proxy.com/" + gh,
		"gh-proxy.com":          "https://gh-proxy.com/" + gh,
		"  gh-proxy.com  ":      "https://gh-proxy.com/" + gh,
	} {
		if got := joinMirror(in, gh); got != want {
			t.Errorf("joinMirror(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestFetchOneResumes checks the property the whole mirror story rests on: an
// interrupted download continues from the bytes already on disk.
func TestFetchOneResumes(t *testing.T) {
	body := bytes.Repeat([]byte("e1ctl"), 4096)
	part := int64(8192)

	var rangeHdr string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rangeHdr = r.Header.Get("Range")
		if rangeHdr == "" {
			w.WriteHeader(http.StatusOK)
			w.Write(body)
			return
		}
		w.Header().Set("Content-Range", "bytes 8192-"+strconv.Itoa(len(body)-1)+"/"+strconv.Itoa(len(body)))
		w.WriteHeader(http.StatusPartialContent)
		w.Write(body[part:])
	}))
	defer srv.Close()

	dst := filepath.Join(t.TempDir(), "model.onnx")
	if err := os.WriteFile(dst+".part", body[:part], 0o644); err != nil {
		t.Fatal(err)
	}

	if err := fetchOne(context.Background(), srv.URL, dst, "test", nil); err != nil {
		t.Fatalf("fetchOne: %v", err)
	}
	if rangeHdr != "bytes=8192-" {
		t.Errorf("Range header = %q, want bytes=8192-", rangeHdr)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("assembled %d bytes, want %d and the same content", len(got), len(body))
	}
	if fileExists(dst + ".part") {
		t.Error("the .part file should be renamed away on success")
	}
}

// TestFetchOneRestartsWhenRangeIsIgnored covers a mirror that answers 200 to a
// ranged request: the stale bytes must be replaced, not appended to.
func TestFetchOneRestartsWhenRangeIsIgnored(t *testing.T) {
	body := bytes.Repeat([]byte("ok"), 2048)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write(body)
	}))
	defer srv.Close()

	dst := filepath.Join(t.TempDir(), "model.onnx")
	if err := os.WriteFile(dst+".part", []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := fetchOne(context.Background(), srv.URL, dst, "test", nil); err != nil {
		t.Fatalf("fetchOne: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("got %d bytes, want %d starting from scratch", len(got), len(body))
	}
}

// TestFetchRejectsAnHTMLChallengePage covers the failure gh-proxy.net showed:
// a 200 carrying a "Loading…" page must not be renamed into place as a model.
func TestFetchRejectsAnHTMLChallengePage(t *testing.T) {
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "<!DOCTYPE html>\n<html><body>Loading…</body></html>")
	}))
	defer trap.Close()

	dst := filepath.Join(t.TempDir(), "silero_vad.onnx")
	err := fetchOne(context.Background(), trap.URL, dst, "Silero VAD", nil)
	if err == nil {
		t.Fatal("a 200 with an HTML body must be rejected")
	}
	if !strings.Contains(err.Error(), "网页") {
		t.Errorf("error = %v, want it to name the web page", err)
	}
	if fileExists(dst) {
		t.Error("the challenge page must not be renamed into place")
	}
}

// TestFetchFallsBackToTheNextSource covers a dead mirror in front of a
// working one.
func TestFetchFallsBackToTheNextSource(t *testing.T) {
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer dead.Close()

	body := []byte("hello model")
	live := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write(body)
	}))
	defer live.Close()

	dst := filepath.Join(t.TempDir(), "model.onnx")
	// The dead source stands in for the configured mirror; fetchOne is called
	// through fetch with that mirror, and the live server is the github URL.
	if err := fetch(context.Background(), live.URL, dst, dead.URL, "test", nil); err != nil {
		t.Fatalf("fetch: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("got %q, want %q", got, body)
	}
}
