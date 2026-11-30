// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const marker = "/tmp/e1-discovery.enabled"

type jobEntry struct {
	addr    string
	expires time.Time
}

type server struct {
	cfg       config
	mu        sync.Mutex
	lastHosts []hostJSON
	jobs      map[string]jobEntry
}

func newServer(cfg config) *server {
	return &server{cfg: cfg, jobs: map[string]jobEntry{}}
}

func (s *server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleTrigger is the menu entry: record the marker and free the framebuffer.
func (s *server) handleTrigger(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	if err := os.WriteFile(marker, []byte("1"), 0o644); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_ = exec.Command("killall", "SogouE1").Run()
	for i := 0; i < 50; i++ {
		out, err := exec.Command("pidof", "SogouE1").Output()
		if err != nil || len(strings.TrimSpace(string(out))) == 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	fmt.Fprint(w, "ok")
}

func (s *server) handleHosts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	resp := collectHosts(r.Context(), s.cfg)
	s.mu.Lock()
	s.lastHosts = resp.Hosts
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, resp)
}

func (s *server) handleSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Index          int    `json:"index"`
		Addr           string `json:"addr"`
		MinDurationSec int    `json:"min_duration_sec"`
		DryRun         bool   `json:"dry_run"`
		Device         string `json:"device"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.mu.Lock()
	hosts := append([]hostJSON(nil), s.lastHosts...)
	s.mu.Unlock()

	var target string
	switch {
	case req.Addr != "":
		target = req.Addr
	case req.Index >= 0 && req.Index < len(hosts):
		h := hosts[req.Index]
		if h.Addr == "" {
			writeError(w, http.StatusBadRequest, "host has no address")
			return
		}
		target = net.JoinHostPort(h.Addr, strconv.Itoa(h.Port))
	default:
		writeError(w, http.StatusBadRequest, "no such host index; call /hosts first")
		return
	}

	body, err := forwardBody(req.MinDurationSec, req.DryRun, req.Device)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	c := newClient(target, s.cfg.TokenFile, 5*time.Second)
	data, err := c.Sync(r.Context(), body)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	var resp struct {
		Job string `json:"job"`
	}
	if json.Unmarshal(data, &resp) == nil && resp.Job != "" {
		s.mu.Lock()
		s.jobs[resp.Job] = jobEntry{addr: target, expires: time.Now().Add(time.Hour)}
		s.mu.Unlock()
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func forwardBody(minDur int, dry bool, device string) ([]byte, error) {
	m := map[string]any{}
	if minDur != 0 {
		m["min_duration_sec"] = minDur
	}
	if dry {
		m["dry_run"] = true
	}
	if device != "" {
		m["device"] = device
	}
	if len(m) == 0 {
		return []byte("{}"), nil
	}
	return json.Marshal(m)
}

func (s *server) handleJob(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/jobs/")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing job id")
		return
	}
	s.mu.Lock()
	entry, ok := s.jobs[id]
	if ok && time.Now().After(entry.expires) {
		delete(s.jobs, id)
		ok = false
	}
	s.mu.Unlock()
	if !ok {
		writeError(w, http.StatusNotFound, "no such job on this backend")
		return
	}
	c := newClient(entry.addr, s.cfg.TokenFile, 5*time.Second)
	data, err := c.Job(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func serveCmd(args []string) int {
	cfg := loadConfig()
	s := newServer(cfg)
	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/9", s.handleTrigger)
	mux.HandleFunc("/hosts", s.handleHosts)
	mux.HandleFunc("/sync", s.handleSync)
	mux.HandleFunc("/jobs/", s.handleJob)
	log.Printf("e1discovery: listening on %s", cfg.Addr)
	if err := http.ListenAndServe(cfg.Addr, mux); err != nil {
		log.Printf("e1discovery: %v", err)
		return 1
	}
	return 0
}
