// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package server

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"e1ctl/internal/adb"
	"e1ctl/internal/config"
	"e1ctl/internal/e1"
	"e1ctl/internal/pendisco"
	"e1ctl/internal/store"
	"e1ctl/internal/sync"
)

func testServer(t *testing.T, cfg config.Config) (*Server, *store.Store) {
	t.Helper()
	root := t.TempDir()
	dev := filepath.Join(root, "device")
	if err := os.MkdirAll(filepath.Join(dev, "userdata", "databases"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Real audio files so a sync has something to pull.
	for _, p := range []string{
		"/mnt/sdcard/Recorder/20261110/170405.wav",
		"/mnt/sdcard/Recorder/20261113/110000.wav",
		"/mnt/sdcard/Recorder/20261001/042111_memo_denoise.mp3",
	} {
		full := filepath.Join(dev, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("RIFF....WAVEfake audio content"), 0o644); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-10 * time.Minute)
		if err := os.Chtimes(full, old, old); err != nil {
			t.Fatal(err)
		}
	}
	fix := filepath.Join("..", "..", "testdata", "golden")
	if _, err := os.Stat(filepath.Join(fix, "E1-DATA.db")); err != nil {
		t.Fatalf("fixture missing: %v", err)
	}
	t.Setenv("FAKEADB_ROOT", root)
	t.Setenv("FAKEADB_FIXTURE", fix)
	t.Setenv("FAKEADB_SERIAL", "fake-e1-0001")
	script := filepath.Join("..", "..", "testdata", "fakeadb", "fakeadb")
	c := adb.New(script, 20*time.Second)
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "e1.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	w := sync.NewWorker(c, st, nil)
	return New(cfg, c, st, w, nil), st
}

// flushRecorder adds http.Flusher to httptest.ResponseRecorder.
type flushRecorder struct {
	*httptest.ResponseRecorder
	flushed bool
}

func (f *flushRecorder) Flush() { f.flushed = true }

// loopbackReq builds a request that appears to come from this machine.
func loopbackReq(t *testing.T, method, path string, body ...*strings.Reader) *http.Request {
	t.Helper()
	var r *http.Request
	if len(body) > 0 {
		r = httptest.NewRequest(method, path, body[0])
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	r.RemoteAddr = "127.0.0.1:4000"
	return r
}

// remoteReq builds a request from another machine, with an optional bearer.
func remoteReq(method, path, addr, auth string) *http.Request {
	r := httptest.NewRequest(method, path, nil)
	r.RemoteAddr = addr
	if auth != "" {
		r.Header.Set("Authorization", auth)
	}
	return r
}

func TestHealthAndDevices(t *testing.T) {
	cfg := config.Default()
	s, _ := testServer(t, cfg)
	h := s.Handler()

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/healthz"))
	if rr.Code != http.StatusOK {
		t.Fatalf("health = %d", rr.Code)
	}
	var health map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &health); err != nil {
		t.Fatal(err)
	}
	if health["ok"] != true {
		t.Errorf("health = %v", health)
	}

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/devices"))
	if rr.Code != http.StatusOK {
		t.Fatalf("devices = %d: %s", rr.Code, rr.Body.String())
	}
	var devices []e1.Device
	if err := json.Unmarshal(rr.Body.Bytes(), &devices); err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].SN != "SG1234567890" {
		t.Errorf("devices = %v", devices)
	}
}

func TestStatusAndRecordings(t *testing.T) {
	cfg := config.Default()
	s, _ := testServer(t, cfg)
	h := s.Handler()

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/status"))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rr.Code, rr.Body.String())
	}
	var st e1.Status
	if err := json.Unmarshal(rr.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Device == nil || st.Device.SN != "SG1234567890" {
		t.Errorf("status = %+v", st)
	}
	if st.Programs == nil || st.Programs.Clock != e1.StateCurrent {
		t.Errorf("programs = %+v", st.Programs)
	}

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/recordings"))
	if rr.Code != http.StatusOK {
		t.Fatalf("recordings = %d: %s", rr.Code, rr.Body.String())
	}
	var recs []map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &recs); err != nil {
		t.Fatal(err)
	}
	if len(recs) != 7 {
		t.Errorf("recordings = %d, want 7", len(recs))
	}
	if recs[0]["state"] != "on-pen" {
		t.Errorf("state = %v", recs[0]["state"])
	}
}

func TestSyncEndpointIsAsync(t *testing.T) {
	cfg := config.Default()
	s, st := testServer(t, cfg)
	h := s.Handler()

	rr := httptest.NewRecorder()
	req := loopbackReq(t, http.MethodPost, "/v1/sync", strings.NewReader(`{"dry_run":true}`))
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusAccepted {
		t.Fatalf("sync = %d: %s", rr.Code, rr.Body.String())
	}
	var body map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	jobID := body["job"]
	if jobID == "" {
		t.Fatal("no job id")
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		j, ok, _ := st.Job(context.Background(), jobID)
		if ok && j.State != store.JobRunning {
			if j.State != store.JobDone && j.State != store.JobFailed {
				t.Errorf("job state = %q", j.State)
			}
			if j.Device != "fake-e1-0001" {
				t.Errorf("job device = %q, want fake-e1-0001", j.Device)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("job did not finish")
}

func TestSyncEndpointCopies(t *testing.T) {
	cfg := config.Default()
	cfg.AudioDir = t.TempDir()
	s, st := testServer(t, cfg)
	ctx := context.Background()
	_ = st.SetMeta(ctx, "listed:fake-e1-0001", time.Now().UTC().Format(time.RFC3339Nano))
	// Make the older recordings handled so the fresh one is copied.
	for _, name := range []string{"170405.wav", "090000.wav", "100000.wav", "080000.wav"} {
		_ = st.AddSet(ctx, "fake-e1-0001", store.SetHandled, name)
	}
	h := s.Handler()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodPost, "/v1/sync", strings.NewReader(`{"min_duration_sec":5}`)))
	if rr.Code != http.StatusAccepted {
		t.Fatalf("sync = %d", rr.Code)
	}
	var body map[string]string
	_ = json.Unmarshal(rr.Body.Bytes(), &body)
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		j, ok, _ := st.Job(ctx, body["job"])
		if ok && j.State != store.JobRunning {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	recs, _ := st.ListRecordings(ctx, store.Filter{Serial: "fake-e1-0001"})
	if len(recs) == 0 {
		t.Fatal("no recordings recorded")
	}
}

func TestSyncSameDeviceConflict(t *testing.T) {
	s, _ := testServer(t, config.Default())
	h := s.Handler()
	s.mu.Lock()
	s.syncing = map[string]bool{"fake-e1-0001": true}
	s.mu.Unlock()

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodPost, "/v1/sync", strings.NewReader(`{}`)))
	if rr.Code != http.StatusConflict {
		t.Fatalf("sync = %d: %s", rr.Code, rr.Body.String())
	}
}

func TestPensRoutes(t *testing.T) {
	cfg := config.Default()
	s, _ := testServer(t, cfg)
	f := &fakePenDiscoverer{pens: []pendisco.Pen{{
		Serial: "192.0.2.10:5555", SN: "SN1", Name: "pen-1",
		Transport: pendisco.TransportNetwork, Addr: "192.0.2.10:5555", Reachable: true,
	}}}
	s.SetPenDiscoverer(f)
	h := s.Handler()

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/pens"))
	if rr.Code != http.StatusOK {
		t.Fatalf("pens = %d: %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "SN1") {
		t.Errorf("pens body = %s", rr.Body.String())
	}

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/pens/SN1"))
	if rr.Code != http.StatusOK {
		t.Fatalf("pen = %d", rr.Code)
	}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/pens/nope"))
	if rr.Code != http.StatusNotFound {
		t.Errorf("unknown pen = %d", rr.Code)
	}

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodPost, "/v1/pens/SN1/connect"))
	if rr.Code != http.StatusOK {
		t.Fatalf("connect = %d: %s", rr.Code, rr.Body.String())
	}
	if len(f.connected) != 1 || f.connected[0] != "SN1" {
		t.Errorf("connected = %v", f.connected)
	}

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodDelete, "/v1/pens/SN1"))
	if rr.Code != http.StatusOK {
		t.Fatalf("forget = %d", rr.Code)
	}
	if len(f.forgotten) != 1 || f.forgotten[0] != "SN1" {
		t.Errorf("forgotten = %v", f.forgotten)
	}
}

func TestPensRoutesWithoutDiscoverer(t *testing.T) {
	s, _ := testServer(t, config.Default())
	h := s.Handler()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/pens"))
	if rr.Code != http.StatusOK {
		t.Fatalf("pens = %d", rr.Code)
	}
	if rr.Body.String() == "" || !strings.Contains(rr.Body.String(), "[]") {
		t.Errorf("pens body = %s", rr.Body.String())
	}
}

func TestForwardPenEvents(t *testing.T) {
	s, _ := testServer(t, config.Default())
	ch := make(chan pendisco.Event, 1)
	s.SetPenDiscoverer(&fakePenDiscoverer{events: ch})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.forwardPenEvents(ctx)
	sub := s.hub.subscribe()
	defer s.hub.unsubscribe(sub)

	ch <- pendisco.Event{Kind: pendisco.EventAdded, Pen: pendisco.Pen{SN: "SN1"}}
	select {
	case line := <-sub:
		if !strings.Contains(string(line), "pen-added") || !strings.Contains(string(line), "SN1") {
			t.Errorf("forwarded line = %q", line)
		}
	case <-time.After(time.Second):
		t.Fatal("pen event was not folded into the event stream")
	}
}

type fakePenDiscoverer struct {
	pens       []pendisco.Pen
	events     chan pendisco.Event
	connectErr error
	forgetErr  error
	connected  []string
	forgotten  []string
}

func (f *fakePenDiscoverer) Start(context.Context) error { return nil }
func (f *fakePenDiscoverer) Stop()                       {}
func (f *fakePenDiscoverer) Pens(context.Context) []pendisco.Pen {
	return f.pens
}
func (f *fakePenDiscoverer) Pen(_ context.Context, key string) (pendisco.Pen, bool) {
	for _, p := range f.pens {
		if p.SN == key || p.Serial == key {
			return p, true
		}
	}
	return pendisco.Pen{}, false
}
func (f *fakePenDiscoverer) Events() <-chan pendisco.Event { return f.events }
func (f *fakePenDiscoverer) Connect(_ context.Context, key string) error {
	f.connected = append(f.connected, key)
	return f.connectErr
}
func (f *fakePenDiscoverer) Forget(_ context.Context, key string) error {
	f.forgotten = append(f.forgotten, key)
	return f.forgetErr
}

func TestSyncUnknownDeviceIs404(t *testing.T) {
	cfg := config.Default()
	s, _ := testServer(t, cfg)
	h := s.Handler()

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodPost, "/v1/sync", strings.NewReader(`{"device":"nope"}`)))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("sync unknown device = %d: %s", rr.Code, rr.Body.String())
	}
}

func TestJobsEndpoint(t *testing.T) {
	cfg := config.Default()
	s, st := testServer(t, cfg)
	ctx := context.Background()
	_ = st.CreateJob(ctx, "job-1", "fake-e1-0001")
	_ = st.FinishJob(ctx, "job-1", store.JobDone, "")
	h := s.Handler()

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/jobs"))
	if rr.Code != http.StatusOK {
		t.Fatalf("jobs = %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "job-1") {
		t.Errorf("jobs body = %s", rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), `"device"`) ||
		!strings.Contains(rr.Body.String(), "fake-e1-0001") {
		t.Errorf("jobs body lacks device: %s", rr.Body.String())
	}

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/jobs/job-1"))
	if rr.Code != http.StatusOK {
		t.Fatalf("job = %d", rr.Code)
	}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/jobs/nope"))
	if rr.Code != http.StatusNotFound {
		t.Errorf("missing job = %d", rr.Code)
	}
}

func TestAuthRules(t *testing.T) {
	// No token: loopback works, non-loopback is refused.
	cfg := config.Default()
	s, _ := testServer(t, cfg)
	h := s.Handler()

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/devices"))
	if rr.Code != http.StatusOK {
		t.Fatalf("loopback without token = %d", rr.Code)
	}

	rr = httptest.NewRecorder()
	req := loopbackReq(t, http.MethodGet, "/v1/devices")
	req.RemoteAddr = "203.0.113.9:4000"
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Errorf("non-loopback without token = %d, want 403", rr.Code)
	}

	// With a token: loopback still works, non-loopback needs the bearer.
	cfg.Server.AuthToken = "secret"
	s, _ = testServer(t, cfg)
	h = s.Handler()
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/devices"))
	if rr.Code != http.StatusOK {
		t.Errorf("loopback with token = %d", rr.Code)
	}
	rr = httptest.NewRecorder()
	req = loopbackReq(t, http.MethodGet, "/v1/devices")
	req.RemoteAddr = "203.0.113.9:4000"
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("non-loopback without bearer = %d, want 401", rr.Code)
	}
	rr = httptest.NewRecorder()
	req = loopbackReq(t, http.MethodGet, "/v1/devices")
	req.RemoteAddr = "203.0.113.9:4000"
	req.Header.Set("Authorization", "Bearer wrong")
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("non-loopback with wrong bearer = %d, want 401", rr.Code)
	}
	rr = httptest.NewRecorder()
	req = loopbackReq(t, http.MethodGet, "/v1/devices")
	req.RemoteAddr = "203.0.113.9:4000"
	req.Header.Set("Authorization", "Bearer secret")
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("non-loopback with bearer = %d, want 200", rr.Code)
	}
}

func TestLoopbackCheck(t *testing.T) {
	for _, tc := range []struct {
		addr string
		want bool
	}{
		{"127.0.0.1:8787", true},
		{"[::1]:8787", true},
		{"localhost:8787", false},
		{"203.0.113.9:4000", false},
	} {
		if got := isLoopback(tc.addr); got != tc.want {
			t.Errorf("isLoopback(%q) = %v, want %v", tc.addr, got, tc.want)
		}
	}
	_ = net.IP{}
}

func TestEventsStream(t *testing.T) {
	cfg := config.Default()
	s, _ := testServer(t, cfg)
	h := s.Handler()
	s.hub.start()

	rr := &flushRecorder{ResponseRecorder: httptest.NewRecorder()}
	_ = http.Flusher(rr)
	req := loopbackReq(t, http.MethodGet, "/v1/events")
	ctx, cancel := context.WithCancel(req.Context())
	req = req.WithContext(ctx)
	done := make(chan struct{})
	go func() {
		h.ServeHTTP(rr, req)
		close(done)
	}()
	// Give the handler a moment to subscribe, then broadcast.
	time.Sleep(50 * time.Millisecond)
	s.hub.broadcast(sync.Event{Kind: sync.EventDetecting, Device: "x"})
	time.Sleep(50 * time.Millisecond)
	cancel()
	<-done
	if !strings.Contains(rr.Body.String(), "detecting") {
		t.Errorf("event stream body = %q", rr.Body.String())
	}
}

func TestProgramsEndpoints(t *testing.T) {
	cfg := config.Default()
	s, _ := testServer(t, cfg)
	h := s.Handler()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/programs"))
	if rr.Code != http.StatusOK {
		t.Fatalf("programs = %d: %s", rr.Code, rr.Body.String())
	}
	var p e1.Programs
	if err := json.Unmarshal(rr.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.Clock != e1.StateCurrent {
		t.Errorf("clock = %q", p.Clock)
	}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodPost, "/v1/programs/bogus/install"))
	if rr.Code != http.StatusBadRequest {
		t.Errorf("bogus program = %d", rr.Code)
	}
}

func TestAudioEndpoint(t *testing.T) {
	s, st := testServer(t, config.Default())
	// Seed a recording whose local file exists.
	dir := t.TempDir()
	local := filepath.Join(dir, "a.wav")
	if err := os.WriteFile(local, []byte("RIFF....WAVEfake"), 0o644); err != nil {
		t.Fatal(err)
	}
	id := "e1:SG1234567890:/mnt/sdcard/Recorder/20261110/170405.wav"
	if err := st.UpsertRecording(context.Background(), store.Recording{
		ID: id, Serial: "fake-e1-0001", WavPath: "/mnt/sdcard/Recorder/20261110/170405.wav",
		LocalPath: local, Status: store.StatusCopied,
	}); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	rr := httptest.NewRecorder()
	req := loopbackReq(t, http.MethodGet, "/v1/recordings/"+urlPathEscape(id)+"/audio")
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("audio = %d: %s", rr.Code, rr.Body.String())
	}
	if rr.Body.String() != "RIFF....WAVEfake" {
		t.Errorf("body = %q", rr.Body.String())
	}
	if cd := rr.Header().Get("Content-Disposition"); !strings.Contains(cd, "a.wav") {
		t.Errorf("Content-Disposition = %q", cd)
	}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/recordings/nope/audio"))
	if rr.Code != http.StatusNotFound {
		t.Errorf("missing audio = %d", rr.Code)
	}
}

func urlPathEscape(s string) string { return url.PathEscape(s) }

type fakeAdvertiser struct {
	started  chan net.Addr
	shutdown int32
}

func (f *fakeAdvertiser) Start(addr net.Addr) error {
	f.started <- addr
	return nil
}

func (f *fakeAdvertiser) Shutdown() { atomic.AddInt32(&f.shutdown, 1) }

func TestRunAdvertiserHook(t *testing.T) {
	cfg := config.Default()
	cfg.Server.AuthToken = "tok"
	s := New(cfg, nil, nil, nil, log.New(io.Discard, "", 0))
	fa := &fakeAdvertiser{started: make(chan net.Addr, 1)}
	s.SetAdvertiser(fa)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx, "0.0.0.0:0") }()

	select {
	case addr := <-fa.started:
		ta, ok := addr.(*net.TCPAddr)
		if !ok || ta.Port == 0 {
			t.Fatalf("advertiser addr = %v", addr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("advertiser was not started")
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
	if got := atomic.LoadInt32(&fa.shutdown); got != 1 {
		t.Errorf("Shutdown calls = %d, want 1", got)
	}
}

func TestRunShutdownsAdvertiserOnServeError(t *testing.T) {
	cfg := config.Default()
	cfg.Server.AuthToken = "tok"
	s := New(cfg, nil, nil, nil, log.New(io.Discard, "", 0))
	fa := &fakeAdvertiser{started: make(chan net.Addr, 1)}
	s.SetAdvertiser(fa)

	old := listenFunc
	listenerHolder := make(chan net.Listener, 1)
	listenFunc = func(network, address string) (net.Listener, error) {
		ln, err := net.Listen(network, address)
		if err != nil {
			return nil, err
		}
		listenerHolder <- ln
		return ln, nil
	}
	defer func() { listenFunc = old }()

	done := make(chan error, 1)
	go func() { done <- s.Run(context.Background(), "0.0.0.0:0") }()
	select {
	case <-fa.started:
	case <-time.After(5 * time.Second):
		t.Fatal("advertiser was not started")
	}
	if err := (<-listenerHolder).Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Run returned nil after the listener closed")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
	if got := atomic.LoadInt32(&fa.shutdown); got != 1 {
		t.Errorf("Shutdown calls = %d, want 1", got)
	}
}
