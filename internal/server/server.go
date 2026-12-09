// Package server exposes e1ctl's operations over a local HTTP API.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"e1ctl/internal/adb"
	"e1ctl/internal/config"
	"e1ctl/internal/e1"
	"e1ctl/internal/pendisco"
	"e1ctl/internal/store"
	e1sync "e1ctl/internal/sync"
	"e1ctl/internal/version"
)

// Advertiser registers the HTTP API over mDNS. It is an interface so tests can
// fake it and the server package does not import the mDNS implementation.
type Advertiser interface {
	Start(net.Addr) error
	Shutdown()
}

// PenDiscoverer owns the multi-pen registry. It is an interface so tests can
// fake it and the server package does not import the discovery implementation.
type PenDiscoverer interface {
	Start(ctx context.Context) error
	Stop()
	Pens(ctx context.Context) []pendisco.Pen
	Pen(ctx context.Context, key string) (pendisco.Pen, bool)
	Events() <-chan pendisco.Event
	Connect(ctx context.Context, key string) error
	Forget(ctx context.Context, key string) error
}

// listenFunc is a variable so tests can wrap the listener and force Serve to
// return an error.
var listenFunc = net.Listen

// Server is the HTTP API.
type Server struct {
	cfg    config.Config
	adb    *adb.Client
	store  *store.Store
	worker *e1sync.Worker
	hub    *hub
	srv    *http.Server
	log    *log.Logger
	adv    Advertiser
	pens   PenDiscoverer

	mu      sync.Mutex
	syncing map[string]bool
}

// SetAdvertiser attaches an mDNS advertiser to the server.
func (s *Server) SetAdvertiser(a Advertiser) { s.adv = a }

// SetPenDiscoverer attaches a multi-pen registry to the server.
func (s *Server) SetPenDiscoverer(d PenDiscoverer) { s.pens = d }

// New builds a server. The worker is shared with the CLI so both front ends
// see the same state.
func New(cfg config.Config, c *adb.Client, st *store.Store, w *e1sync.Worker, logger *log.Logger) *Server {
	if logger == nil {
		logger = log.Default()
	}
	s := &Server{cfg: cfg, adb: c, store: st, worker: w, hub: newHub(), log: logger}
	if w != nil {
		// The hub is a passive observer: it only sees events if a caller
		// attaches the forwarding sink.
	}
	return s
}

// Handler returns the routed HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /v1/devices", s.handleDevices)
	mux.HandleFunc("GET /v1/status", s.handleStatus)
	mux.HandleFunc("GET /v1/recordings", s.handleRecordings)
	mux.HandleFunc("GET /v1/library", s.handleLibrary)
	mux.HandleFunc("GET /v1/recordings/{id}", s.handleRecording)
	mux.HandleFunc("GET /v1/recordings/{id}/audio", s.handleAudio)
	mux.HandleFunc("POST /v1/sync", s.handleSync)
	mux.HandleFunc("GET /v1/jobs", s.handleJobs)
	mux.HandleFunc("GET /v1/jobs/{id}", s.handleJob)
	mux.HandleFunc("GET /v1/programs", s.handlePrograms)
	mux.HandleFunc("POST /v1/programs/{kind}/install", s.handleProgramInstall)
	mux.HandleFunc("POST /v1/programs/{kind}/start", s.handleProgramStart)
	mux.HandleFunc("DELETE /v1/programs/{kind}", s.handleProgramUninstall)
	mux.HandleFunc("GET /v1/events", s.handleEvents)
	mux.HandleFunc("GET /v1/pens", s.handlePens)
	mux.HandleFunc("GET /v1/pens/{key}", s.handlePen)
	mux.HandleFunc("POST /v1/pens/{key}/connect", s.handlePenConnect)
	mux.HandleFunc("DELETE /v1/pens/{key}", s.handlePenForget)
	return s.middleware(mux)
}

// middleware applies, outermost first: access log, request timeout, auth.
func (s *Server) middleware(next http.Handler) http.Handler {
	var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &recorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rw, r)
		s.log.Printf("[info] %s %s %d %s %s", r.RemoteAddr, r.Method, rw.status, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
	h = s.withTimeout(h)
	h = s.withAuth(h)
	return h
}

func (s *Server) withTimeout(next http.Handler) http.Handler {
	d := s.cfg.Server.RequestTimeout.Duration()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), d)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) withAuth(next http.Handler) http.Handler {
	token := s.cfg.Server.AuthToken
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			// Without a token the API is loopback-only; a non-loopback client
			// is refused rather than silently trusted.
			if !isLoopback(r.RemoteAddr) {
				writeError(w, http.StatusForbidden, "refusing a non-loopback request: set server.auth_token to expose the API beyond this machine")
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		if !isLoopback(r.RemoteAddr) {
			if !bearerOK(r.Header.Get("Authorization"), token) {
				w.Header().Set("WWW-Authenticate", `Bearer realm="e1ctl"`)
				writeError(w, http.StatusUnauthorized, "a valid bearer token is required")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func bearerOK(header, token string) bool {
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	got := strings.TrimSpace(strings.TrimPrefix(header, prefix))
	return subtleEqual(got, token)
}

func subtleEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := 0; i < len(a); i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

func isLoopback(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback()
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Flush keeps SSE working through the access-log wrapper.
func (r *recorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Run binds and serves until ctx is cancelled.
func (s *Server) Run(ctx context.Context, addr string) error {
	if addr == "" {
		addr = s.cfg.Server.Addr
	}
	if s.cfg.Server.RequestTimeout.Duration() <= 0 {
		return errors.New("server.request_timeout must be positive")
	}
	// Security: a non-loopback bind requires an auth token.
	if host, _, err := net.SplitHostPort(addr); err == nil {
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
			if s.cfg.Server.AuthToken == "" {
				return fmt.Errorf("refusing to bind %s without server.auth_token: the API is plaintext HTTP", addr)
			}
			s.log.Printf("[warn] binding %s without TLS. Put e1ctl behind a reverse proxy.", addr)
		}
	}
	s.srv = &http.Server{
		Addr:              addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      10 * time.Minute, // a long audio download must not be cut off
		IdleTimeout:       60 * time.Second,
	}
	ln, err := listenFunc("tcp", addr)
	if err != nil {
		return err
	}
	if s.adv != nil {
		if err := s.adv.Start(ln.Addr()); err != nil {
			s.log.Printf("[warn] not advertising: %v", err)
		}
	}
	if s.pens != nil {
		if err := s.pens.Start(ctx); err != nil {
			s.log.Printf("[warn] pen discovery not started: %v", err)
		} else {
			go s.forwardPenEvents(ctx)
		}
	}
	go s.watchRecorder(ctx)
	errc := make(chan error, 1)
	go func() {
		s.log.Printf("[info] e1ctl listening on http://%s", ln.Addr().String())
		if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errc <- err
			return
		}
		errc <- nil
	}()
	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := s.srv.Shutdown(shutCtx)
		if s.adv != nil {
			s.adv.Shutdown()
		}
		if s.pens != nil {
			s.pens.Stop()
		}
		return err
	case err := <-errc:
		if s.adv != nil {
			s.adv.Shutdown()
		}
		if s.pens != nil {
			s.pens.Stop()
		}
		return err
	}
}

// forwardPenEvents folds registry changes into the SSE stream so a subscriber
// sees one feed (note 09 §11: no second /v1/pens/events stream).
func (s *Server) forwardPenEvents(ctx context.Context) {
	for {
		select {
		case e := <-s.pens.Events():
			s.hub.broadcast(e1sync.Event{
				Kind:   e.Kind,
				Device: e.Pen.SN,
				Fields: map[string]any{"pen": e.Pen},
			})
		case <-ctx.Done():
			return
		}
	}
}

// watchRecorder polls the pen's live recording state and broadcasts a
// "recording" event to SSE subscribers whenever it changes. It is how the
// optional pen-side hook (PoC-C) reaches Home Assistant in near real time,
// complementing the polled /v1/status field. A pen without the hook publishes
// nothing, and a pen that disconnects is re-picked on the next tick.
func (s *Server) watchRecorder(ctx context.Context) {
	const interval = 2 * time.Second
	t := time.NewTicker(interval)
	defer t.Stop()
	var (
		dev  *e1.Device
		last *e1.RecorderState
	)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if dev == nil {
			d, err := e1.Pick(ctx, s.adb, s.cfg.Device)
			if err != nil {
				continue
			}
			dev = &d
			last = nil // state is unknown after a (re)connect
		}
		rec, err := e1.ReadRecorderState(ctx, s.adb, *dev)
		if err != nil {
			dev = nil // device vanished; re-pick on the next tick
			continue
		}
		if rec == nil {
			continue // hook not installed: nothing to publish
		}
		if last != nil && last.Recording == rec.Recording && last.Path == rec.Path {
			continue
		}
		last = rec
		s.hub.broadcast(e1sync.Event{
			Time:   time.Now(),
			Kind:   e1sync.EventRecording,
			Device: dev.SN,
			Fields: map[string]any{
				"recording": rec.Recording,
				"path":      rec.Path,
				"since":     rec.Since,
			},
		})
	}
}

// AttachSink forwards sync events to SSE subscribers.
func (s *Server) AttachSink(sink e1sync.Sink) {
	s.hub.start()
	// Wrap: events flow to both the caller's sink and the hub.
	inner := sink
	s.worker.SetSink(e1sync.Func(func(e e1sync.Event) {
		inner.Send(e)
		s.hub.broadcast(e)
	}))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"version": version.Version,
		"time":    time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := e1.List(r.Context(), s.adb)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, devices)
}

// pick resolves the device a request operates on, bringing its clock in line
// with this host first when config.sync_clock allows it.
func (s *Server) pick(r *http.Request) (e1.Device, error) {
	return e1.PickWith(r.Context(), s.adb, r.URL.Query().Get("device"), e1.ClockPolicy{
		Enabled:  s.cfg.SyncClock,
		MaxDrift: s.cfg.ClockMaxDrift.Duration(),
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	d, err := s.pick(r)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, e1.GetStatus(r.Context(), s.adb, d, s.store))
}

func (s *Server) handleRecordings(w http.ResponseWriter, r *http.Request) {
	d, err := s.pick(r)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	recs, err := e1.ListReadings(r.Context(), s.adb, d, s.cfg.DBMode, s.cfg.Timezone)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	local, err := s.store.ListRecordings(r.Context(), store.Filter{Serial: d.Serial})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	byWav := make(map[string]store.Recording, len(local))
	for _, lr := range local {
		byWav[lr.WavPath] = lr
	}
	type entry struct {
		e1.Recording
		State string `json:"state"`
		Local string `json:"localPath,omitempty"`
	}
	out := make([]entry, 0, len(recs))
	for _, rec := range recs {
		lr := byWav[rec.WavPath]
		state := "on-pen"
		switch {
		case lr.Status == store.StatusCopied && lr.LocalPath != "":
			state = "copied"
		case lr.Status == store.StatusFailed:
			state = "failed"
		case rec.Duration <= 0:
			state = "recording"
		case rec.Duration < s.cfg.MinDurationSec:
			state = "too-short"
		}
		e := entry{Recording: rec, State: state, Local: lr.LocalPath}
		out = append(out, e)
	}
	writeJSON(w, http.StatusOK, out)
}

// libraryEntry is one local-first recording row for the GUI.
type libraryEntry struct {
	ID          string    `json:"id"`
	Serial      string    `json:"serial"`
	Title       string    `json:"title"`
	Type        string    `json:"type"`
	Created     time.Time `json:"created"`
	DurationSec int       `json:"durationSec"`
	Size        int64     `json:"size"`
	WavPath     string    `json:"wavPath"`
	LocalPath   string    `json:"localPath,omitempty"`
	Status      string    `json:"status"`
	State       string    `json:"state"` // copied | failed | on-pen
}

// handleLibrary lists the store's recordings, newest first. Unlike
// /v1/recordings it needs no pen attached.
func (s *Server) handleLibrary(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.Filter{Serial: q.Get("serial")}
	if since := q.Get("since"); since != "" {
		t, err := time.Parse(time.RFC3339, since)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad since")
			return
		}
		f.Since = t
	}
	if limit := q.Get("limit"); limit != "" {
		n, err := strconv.Atoi(limit)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad limit")
			return
		}
		f.Limit = n
	}
	rows, err := s.store.ListRecordings(r.Context(), f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]libraryEntry, 0, len(rows))
	for _, rec := range rows {
		state := "on-pen"
		switch {
		case rec.Status == store.StatusCopied && rec.LocalPath != "":
			state = "copied"
		case rec.Status == store.StatusFailed:
			state = "failed"
		}
		out = append(out, libraryEntry{
			ID: rec.ID, Serial: rec.Serial, Title: rec.Title, Type: rec.Type,
			Created: rec.Created, DurationSec: rec.DurationSec, Size: rec.Size,
			WavPath: rec.WavPath, LocalPath: rec.LocalPath, Status: rec.Status,
			State: state,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleRecording(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if rec, ok, err := s.store.Recording(r.Context(), id); err == nil && ok {
		writeJSON(w, http.StatusOK, rec)
		return
	}
	d, err := s.pick(r)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	recs, err := e1.ListReadings(r.Context(), s.adb, d, s.cfg.DBMode, s.cfg.Timezone)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	for _, rec := range recs {
		if rec.ID == id || rec.WavPath == id {
			writeJSON(w, http.StatusOK, rec)
			return
		}
	}
	writeError(w, http.StatusNotFound, fmt.Sprintf("no recording %q", id))
}

func (s *Server) handleAudio(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rec, ok, err := s.store.Recording(r.Context(), id)
	if err != nil || !ok || rec.LocalPath == "" {
		writeError(w, http.StatusNotFound, "no local audio for this recording")
		return
	}
	f, err := os.Open(rec.LocalPath)
	if err != nil {
		writeError(w, http.StatusNotFound, "the audio file is not on this machine")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Disposition", `attachment; filename="`+store.BaseName(rec.LocalPath)+`"`)
	http.ServeContent(w, r, store.BaseName(rec.LocalPath), time.Now(), f)
}

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MinDurationSec int    `json:"min_duration_sec"`
		DryRun         bool   `json:"dry_run"`
		Device         string `json:"device"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	// Resolve the pen before creating the job so the job records which pen it
	// belongs to. A device that is named but absent is a client error (404);
	// no device at all is an environment problem (502).
	d, err := e1.PickWith(r.Context(), s.adb, body.Device, e1.ClockPolicy{
		Enabled:  s.cfg.SyncClock,
		MaxDrift: s.cfg.ClockMaxDrift.Duration(),
	})
	if err != nil {
		if body.Device != "" {
			writeError(w, http.StatusNotFound, err.Error())
		} else {
			writeError(w, http.StatusBadGateway, err.Error())
		}
		return
	}
	opts := e1sync.Options{
		Serial:        d.Serial,
		MinDuration:   body.MinDurationSec,
		DryRun:        body.DryRun,
		DeviceName:    s.cfg.DeviceName,
		Timezone:      s.cfg.Timezone,
		DBMode:        s.cfg.DBMode,
		AudioDir:      s.cfg.AudioDir,
		PullTimeout:   s.cfg.PullTimeout.Duration(),
		SyncClock:     s.cfg.SyncClock,
		ClockMaxDrift: s.cfg.ClockMaxDrift.Duration(),
	}
	jobID := fmt.Sprintf("sync-%d", time.Now().UnixNano())
	s.mu.Lock()
	if s.syncing == nil {
		s.syncing = map[string]bool{}
	}
	if s.syncing[d.Serial] {
		s.mu.Unlock()
		writeError(w, http.StatusConflict, "a sync is already running for this pen")
		return
	}
	s.syncing[d.Serial] = true
	s.mu.Unlock()
	if err := s.store.CreateJob(r.Context(), jobID, d.Serial); err != nil {
		s.mu.Lock()
		delete(s.syncing, d.Serial)
		s.mu.Unlock()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job": jobID, "state": "running"})
	go func() {
		defer func() {
			s.mu.Lock()
			delete(s.syncing, d.Serial)
			s.mu.Unlock()
		}()
		ctx := context.Background()
		sum, err := s.worker.Run(ctx, opts)
		if err != nil {
			_ = s.store.FinishJob(ctx, jobID, store.JobFailed, err.Error())
			return
		}
		if len(sum.Failed) > 0 {
			_ = s.store.FinishJob(ctx, jobID, store.JobFailed, strings.Join(sum.Failed, "; "))
			return
		}
		_ = s.store.FinishJob(ctx, jobID, store.JobDone, "")
	}()
}

func (s *Server) handleJobs(w http.ResponseWriter, r *http.Request) {
	jobs, err := s.store.ListJobs(r.Context(), 100)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, jobs)
}

func (s *Server) handleJob(w http.ResponseWriter, r *http.Request) {
	job, ok, err := s.store.Job(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "no such job")
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) handlePrograms(w http.ResponseWriter, r *http.Request) {
	d, err := s.pick(r)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	p, err := e1.ProgramsOf(r.Context(), s.adb, d)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleProgramInstall(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	if !validKind(kind) {
		writeError(w, http.StatusBadRequest, "unknown program "+kind)
		return
	}
	d, err := s.pick(r)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	creds, err := e1.LoadCredentials(os.Getenv("E1CTL_OSS_FILE"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	msg, err := e1.Install(r.Context(), s.adb, d, e1.InstallOptions{Kind: kind, Credentials: creds, Log: nil})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": msg})
}

func (s *Server) handleProgramStart(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	if kind != e1.KindClock && kind != e1.KindUploader && kind != e1.KindAtvv {
		writeError(w, http.StatusBadRequest, "cannot start "+kind)
		return
	}
	d, err := s.pick(r)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	msg, err := e1.Start(r.Context(), s.adb, d, kind, nil)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": msg})
}

func (s *Server) handleProgramUninstall(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	if !validKind(kind) {
		writeError(w, http.StatusBadRequest, "unknown program "+kind)
		return
	}
	d, err := s.pick(r)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	msg, err := e1.Uninstall(r.Context(), s.adb, d, kind, nil)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": msg})
}

func validKind(kind string) bool {
	return kind == e1.KindClock || kind == e1.KindUploader || kind == e1.KindHook || kind == e1.KindAtvv
}

// hub fans sync events out to SSE subscribers.
type hub struct {
	mu      sync.Mutex
	subs    map[chan []byte]struct{}
	started bool
}

func newHub() *hub { return &hub{subs: map[chan []byte]struct{}{}} }

func (h *hub) start() {
	h.mu.Lock()
	h.started = true
	h.mu.Unlock()
}

func (h *hub) subscribe() chan []byte {
	ch := make(chan []byte, 64)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

func (h *hub) unsubscribe(ch chan []byte) {
	h.mu.Lock()
	delete(h.subs, ch)
	h.mu.Unlock()
}

func (h *hub) broadcast(e e1sync.Event) {
	data, err := json.Marshal(e)
	if err != nil {
		return
	}
	line := append([]byte("data: "), data...)
	line = append(line, '\n', '\n')
	h.mu.Lock()
	for ch := range h.subs {
		select {
		case ch <- line:
		default: // a slow subscriber must not stall the sync
		}
	}
	h.mu.Unlock()
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming is not supported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	ch := s.hub.subscribe()
	defer s.hub.unsubscribe(ch)
	keepalive := time.NewTicker(25 * time.Second)
	defer keepalive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case line := <-ch:
			if _, err := w.Write(line); err != nil {
				return
			}
			flusher.Flush()
		case <-keepalive.C:
			if _, err := w.Write([]byte(": keepalive\n\n")); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *Server) handlePens(w http.ResponseWriter, r *http.Request) {
	if s.pens == nil {
		writeJSON(w, http.StatusOK, []pendisco.Pen{})
		return
	}
	writeJSON(w, http.StatusOK, s.pens.Pens(r.Context()))
}

func (s *Server) handlePen(w http.ResponseWriter, r *http.Request) {
	if s.pens == nil {
		writeError(w, http.StatusNotFound, "no such pen")
		return
	}
	p, ok := s.pens.Pen(r.Context(), r.PathValue("key"))
	if !ok {
		writeError(w, http.StatusNotFound, "no such pen")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handlePenConnect(w http.ResponseWriter, r *http.Request) {
	if s.pens == nil {
		writeError(w, http.StatusNotFound, "no such pen")
		return
	}
	key := r.PathValue("key")
	if _, ok := s.pens.Pen(r.Context(), key); !ok {
		writeError(w, http.StatusNotFound, "no such pen")
		return
	}
	if err := s.pens.Connect(r.Context(), key); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": "connected"})
}

func (s *Server) handlePenForget(w http.ResponseWriter, r *http.Request) {
	if s.pens == nil {
		writeError(w, http.StatusNotFound, "no such pen")
		return
	}
	key := r.PathValue("key")
	if _, ok := s.pens.Pen(r.Context(), key); !ok {
		writeError(w, http.StatusNotFound, "no such pen")
		return
	}
	if err := s.pens.Forget(r.Context(), key); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": "forgotten"})
}
