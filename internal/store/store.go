// Package store persists e1ctl's state: devices, recordings, jobs, and the
// per-device handled/before/clock_off sets. It uses a pure-Go SQLite driver so
// the binary stays static.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Recording statuses.
const (
	StatusPending = "pending"
	StatusCopied  = "copied"
	StatusFailed  = "failed"
)

// Set kinds.
const (
	SetHandled  = "handled"
	SetBefore   = "before"
	SetClockOff = "clock_off"
)

// Job states.
const (
	JobRunning  = "running"
	JobDone     = "done"
	JobFailed   = "failed"
	JobCanceled = "canceled"
)

// Recording is one row of the recordings table.
type Recording struct {
	ID            string
	Serial        string
	WavPath       string
	Title         string
	Type          string
	Created       time.Time
	DurationSec   int
	Size          int64
	LocalPath     string
	TimeUncertain bool
	Status        string
	FirstSeen     time.Time
	Updated       time.Time
}

// Job is one sync job. Device is the adb serial of the pen it belongs to; it is
// empty for jobs created before the multi-pen work.
type Job struct {
	ID       string
	Device   string `json:"device,omitempty"`
	State    string
	Error    string
	Created  time.Time
	Updated  time.Time
	Finished *time.Time
}

// Device is a known pen. Transport is usb or network; Addr is the ip:port a
// network pen last advertised, and Connected reports whether adb currently
// sees it.
type Device struct {
	Serial    string
	SN        string
	Name      string
	Model     string
	Transport string
	Addr      string
	Connected bool
	FirstSeen time.Time
	LastSeen  time.Time
}

// Pen is a last-known network pen address, keyed by product SN. It is separate
// from Device because a network pen's adb serial changes with DHCP, while
// Device.Name is the audio-folder name and must not be overwritten.
type Pen struct {
	SN        string
	Serial    string
	Name      string
	Model     string
	Transport string
	Addr      string
	LastSeen  time.Time
}

// Store is the SQLite state.
type Store struct {
	db *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS devices(
  serial TEXT PRIMARY KEY,
  sn TEXT,
  name TEXT,
  first_seen TEXT,
  last_seen TEXT
);
CREATE TABLE IF NOT EXISTS recordings(
  id TEXT PRIMARY KEY,
  serial TEXT,
  wav_path TEXT,
  title TEXT,
  type TEXT,
  created TEXT,
  duration_sec INTEGER,
  size INTEGER,
  local_path TEXT,
  time_uncertain INTEGER,
  status TEXT,
  first_seen TEXT,
  updated TEXT
);
CREATE INDEX IF NOT EXISTS idx_recordings_serial ON recordings(serial);
CREATE INDEX IF NOT EXISTS idx_recordings_wav ON recordings(wav_path);
CREATE TABLE IF NOT EXISTS jobs(
  id TEXT PRIMARY KEY,
  state TEXT,
  error TEXT,
  created TEXT,
  updated TEXT,
  finished TEXT
);
CREATE TABLE IF NOT EXISTS sets(
  serial TEXT,
  kind TEXT,
  key TEXT,
  PRIMARY KEY(serial, kind, key)
);
CREATE TABLE IF NOT EXISTS meta(
  key TEXT PRIMARY KEY,
  value TEXT
);
`

// Open opens (and migrates) the store at path. An empty path means a private
// in-memory store, which is what the tests use.
func Open(ctx context.Context, path string) (*Store, error) {
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	if path == "" {
		dsn = "file:e1ctl?mode=memory&cache=shared&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	} else {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("opening store: %w", err)
	}
	db.SetMaxOpenConns(1) // SQLite writes serialise; one connection keeps it simple
	st := &Store{db: db}
	if err := st.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return st, nil
}

// Close releases the database.
func (s *Store) Close() error { return s.db.Close() }

// DB exposes the handle for tests that need to seed data.
func (s *Store) DB() *sql.DB { return s.db }

func fmtTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// UpsertDevice records that a pen was seen.
func (s *Store) UpsertDevice(ctx context.Context, d Device) error {
	now := time.Now().UTC()
	if d.FirstSeen.IsZero() {
		d.FirstSeen = now
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO devices(serial, sn, name, model, transport, addr, connected, first_seen, last_seen)
VALUES(?,?,?,?,?,?,?,?,?)
ON CONFLICT(serial) DO UPDATE SET sn=excluded.sn, name=excluded.name, model=excluded.model,
  transport=excluded.transport, addr=excluded.addr, connected=excluded.connected, last_seen=excluded.last_seen`,
		d.Serial, d.SN, d.Name, d.Model, d.Transport, d.Addr, boolInt(d.Connected), fmtTime(d.FirstSeen), fmtTime(now))
	return err
}

// GetDevice returns a known pen.
func (s *Store) GetDevice(ctx context.Context, serial string) (Device, bool, error) {
	row := s.db.QueryRowContext(ctx, `SELECT serial, ifnull(sn,''), ifnull(name,''), ifnull(model,''), ifnull(transport,''), ifnull(addr,''), ifnull(connected,0), ifnull(first_seen,''), ifnull(last_seen,'') FROM devices WHERE serial=?`, serial)
	var d Device
	var firstSeen, lastSeen string
	var connected int
	err := row.Scan(&d.Serial, &d.SN, &d.Name, &d.Model, &d.Transport, &d.Addr, &connected, &firstSeen, &lastSeen)
	if err == sql.ErrNoRows {
		return Device{}, false, nil
	}
	if err != nil {
		return Device{}, false, err
	}
	d.Connected = connected != 0
	d.FirstSeen = parseTime(firstSeen)
	d.LastSeen = parseTime(lastSeen)
	return d, true, nil
}

// UpsertRecording inserts or updates a recording row.
func (s *Store) UpsertRecording(ctx context.Context, r Recording) error {
	now := time.Now().UTC()
	if r.FirstSeen.IsZero() {
		r.FirstSeen = now
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO recordings(id, serial, wav_path, title, type, created, duration_sec, size, local_path, time_uncertain, status, first_seen, updated)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET serial=excluded.serial, wav_path=excluded.wav_path, title=excluded.title,
  type=excluded.type, created=excluded.created, duration_sec=excluded.duration_sec, size=excluded.size,
  local_path=excluded.local_path, time_uncertain=excluded.time_uncertain, status=excluded.status, updated=excluded.updated`,
		r.ID, r.Serial, r.WavPath, r.Title, r.Type, fmtTime(r.Created), r.DurationSec, r.Size,
		r.LocalPath, boolInt(r.TimeUncertain), r.Status, fmtTime(r.FirstSeen), fmtTime(now))
	return err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// SetRecordingStatus updates just the status (and local path) of a recording.
func (s *Store) SetRecordingStatus(ctx context.Context, id, status, localPath string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE recordings SET status=?, local_path=?, updated=? WHERE id=?`,
		status, localPath, fmtTime(time.Now().UTC()), id)
	return err
}

// Recording looks one up by id.
func (s *Store) Recording(ctx context.Context, id string) (Recording, bool, error) {
	return s.queryRecording(ctx, `SELECT id, serial, wav_path, title, type, created, duration_sec, size, local_path, time_uncertain, status, first_seen, updated FROM recordings WHERE id=?`, id)
}

// Filter narrows a recording listing.
type Filter struct {
	Serial string
	Since  time.Time
	Limit  int
	Status string
	ID     string
}

// ListRecordings returns recordings matching f, newest first.
func (s *Store) ListRecordings(ctx context.Context, f Filter) ([]Recording, error) {
	q := `SELECT id, serial, wav_path, title, type, created, duration_sec, size, local_path, time_uncertain, status, first_seen, updated FROM recordings WHERE 1=1`
	var args []any
	if f.Serial != "" {
		q += ` AND serial=?`
		args = append(args, f.Serial)
	}
	if f.ID != "" {
		q += ` AND id=?`
		args = append(args, f.ID)
	}
	if f.Status != "" {
		q += ` AND status=?`
		args = append(args, f.Status)
	}
	if !f.Since.IsZero() {
		q += ` AND created>=?`
		args = append(args, fmtTime(f.Since))
	}
	q += ` ORDER BY created DESC, id`
	if f.Limit > 0 {
		q += fmt.Sprintf(` LIMIT %d`, f.Limit)
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Recording
	for rows.Next() {
		r, err := scanRecording(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RecordingCount counts recordings created after since (zero = all).
func (s *Store) RecordingCount(since time.Time) int {
	q := `SELECT COUNT(*) FROM recordings`
	var args []any
	if !since.IsZero() {
		q += ` WHERE created>=?`
		args = append(args, fmtTime(since))
	}
	var n int
	_ = s.db.QueryRow(q, args...).Scan(&n)
	return n
}

// HasJob reports whether a job already exists for this recording, matching the
// full id or the base file name (Pipeline+USB.swift:86-89). The handled set is
// keyed by base file name, which is how a recording the user removed is
// remembered.
func (s *Store) HasJob(ctx context.Context, serial, wavPath, base string) (bool, error) {
	id := "e1:" + serial + ":" + wavPath
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM recordings WHERE serial=? AND (id=? OR wav_path=?)`,
		serial, id, wavPath).Scan(&n)
	if err != nil {
		return false, err
	}
	if n > 0 {
		return true, nil
	}
	err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM recordings WHERE serial=? AND wav_path LIKE ?`,
		serial, "%/"+base).Scan(&n)
	if err != nil {
		return false, err
	}
	if n > 0 {
		return true, nil
	}
	err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sets WHERE serial=? AND kind=? AND key=?`,
		serial, SetHandled, base).Scan(&n)
	return n > 0, err
}

// BaseName is the last path component.
func BaseName(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			return p[i+1:]
		}
	}
	return p
}

// AddSet records a key in a per-device set (handled / before / clock_off).
func (s *Store) AddSet(ctx context.Context, serial, kind, key string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO sets(serial, kind, key) VALUES(?,?,?)`, serial, kind, key)
	return err
}

// InSet reports set membership.
func (s *Store) InSet(ctx context.Context, serial, kind, key string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sets WHERE serial=? AND kind=? AND key=?`, serial, kind, key).Scan(&n)
	return n > 0, err
}

// SetKeys returns every key in a set.
func (s *Store) SetKeys(ctx context.Context, serial, kind string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key FROM sets WHERE serial=? AND kind=?`, serial, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// RemoveSetKey drops one key from a set.
func (s *Store) RemoveSetKey(ctx context.Context, serial, kind, key string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sets WHERE serial=? AND kind=? AND key=?`, serial, kind, key)
	return err
}

// CountSet returns the size of a set.
func (s *Store) CountSet(ctx context.Context, serial, kind string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sets WHERE serial=? AND kind=?`, serial, kind).Scan(&n)
	return n, err
}

// CreateJob inserts a new job in the running state for a pen.
func (s *Store) CreateJob(ctx context.Context, id, device string) error {
	now := time.Now().UTC()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO jobs(id, device, state, error, created, updated) VALUES(?,?,?,?,?,?)`,
		id, device, JobRunning, "", fmtTime(now), fmtTime(now))
	return err
}

// FinishJob marks a job done or failed.
func (s *Store) FinishJob(ctx context.Context, id, state, jobErr string) error {
	now := time.Now().UTC()
	_, err := s.db.ExecContext(ctx,
		`UPDATE jobs SET state=?, error=?, updated=?, finished=? WHERE id=?`,
		state, jobErr, fmtTime(now), fmtTime(now), id)
	return err
}

// Job looks one up.
func (s *Store) Job(ctx context.Context, id string) (Job, bool, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, ifnull(device,''), ifnull(state,''), ifnull(error,''), ifnull(created,''), ifnull(updated,''), ifnull(finished,'') FROM jobs WHERE id=?`, id)
	var j Job
	var created, updated, finished string
	err := row.Scan(&j.ID, &j.Device, &j.State, &j.Error, &created, &updated, &finished)
	if err == sql.ErrNoRows {
		return Job{}, false, nil
	}
	if err != nil {
		return Job{}, false, err
	}
	j.Created = parseTime(created)
	j.Updated = parseTime(updated)
	if finished != "" {
		t := parseTime(finished)
		j.Finished = &t
	}
	return j, true, nil
}

// ListJobs returns jobs newest first.
func (s *Store) ListJobs(ctx context.Context, limit int) ([]Job, error) {
	q := `SELECT id, ifnull(device,''), ifnull(state,''), ifnull(error,''), ifnull(created,''), ifnull(updated,''), ifnull(finished,'') FROM jobs ORDER BY created DESC`
	if limit > 0 {
		q += fmt.Sprintf(` LIMIT %d`, limit)
	}
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Job
	for rows.Next() {
		var j Job
		var created, updated, finished string
		if err := rows.Scan(&j.ID, &j.Device, &j.State, &j.Error, &created, &updated, &finished); err != nil {
			return nil, err
		}
		j.Created = parseTime(created)
		j.Updated = parseTime(updated)
		if finished != "" {
			t := parseTime(finished)
			j.Finished = &t
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// UpsertPen records the last-known address of a network pen, keyed by SN.
func (s *Store) UpsertPen(ctx context.Context, p Pen) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO pens(sn, serial, name, model, transport, addr, last_seen) VALUES(?,?,?,?,?,?,?)
ON CONFLICT(sn) DO UPDATE SET serial=excluded.serial, name=excluded.name, model=excluded.model,
  transport=excluded.transport, addr=excluded.addr, last_seen=excluded.last_seen`,
		p.SN, p.Serial, p.Name, p.Model, p.Transport, p.Addr, fmtTime(p.LastSeen))
	return err
}

// ListPens returns every known pen, newest first.
func (s *Store) ListPens(ctx context.Context) ([]Pen, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT sn, ifnull(serial,''), ifnull(name,''), ifnull(model,''), ifnull(transport,''), ifnull(addr,''), ifnull(last_seen,'') FROM pens ORDER BY last_seen DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Pen
	for rows.Next() {
		var p Pen
		var lastSeen string
		if err := rows.Scan(&p.SN, &p.Serial, &p.Name, &p.Model, &p.Transport, &p.Addr, &lastSeen); err != nil {
			return nil, err
		}
		p.LastSeen = parseTime(lastSeen)
		out = append(out, p)
	}
	return out, rows.Err()
}

// DeletePen forgets a network pen.
func (s *Store) DeletePen(ctx context.Context, sn string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM pens WHERE sn=?`, sn)
	return err
}

// SetMeta writes a meta key.
func (s *Store) SetMeta(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO meta(key, value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// GetMeta reads a meta key.
func (s *Store) GetMeta(ctx context.Context, key string) (string, bool, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key=?`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

// LastSync returns the stored last-sync time (meta key last_sync).
func (s *Store) LastSync() (time.Time, bool) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM meta WHERE key='last_sync'`).Scan(&v)
	if err != nil || v == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// SetLastSync stores the last-sync time.
func (s *Store) SetLastSync(t time.Time) error {
	_, err := s.db.Exec(`INSERT INTO meta(key, value) VALUES('last_sync',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, fmtTime(t))
	return err
}

// MaxCreated returns the newest recording creation time seen for a serial.
func (s *Store) MaxCreated(ctx context.Context, serial string) (time.Time, bool, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT MAX(created) FROM recordings WHERE serial=?`, serial).Scan(&v)
	if err != nil {
		return time.Time{}, false, err
	}
	if v == "" {
		return time.Time{}, false, nil
	}
	return parseTime(v), true, nil
}

func scanRecording(rows *sql.Rows) (Recording, error) {
	var r Recording
	var created, firstSeen, updated string
	var uncertain int
	err := rows.Scan(&r.ID, &r.Serial, &r.WavPath, &r.Title, &r.Type, &created, &r.DurationSec,
		&r.Size, &r.LocalPath, &uncertain, &r.Status, &firstSeen, &updated)
	if err != nil {
		return r, err
	}
	r.Created = parseTime(created)
	r.FirstSeen = parseTime(firstSeen)
	r.Updated = parseTime(updated)
	r.TimeUncertain = uncertain != 0
	return r, nil
}

func (s *Store) queryRecording(ctx context.Context, q string, args ...any) (Recording, bool, error) {
	row := s.db.QueryRowContext(ctx, q, args...)
	var r Recording
	var created, firstSeen, updated string
	var uncertain int
	err := row.Scan(&r.ID, &r.Serial, &r.WavPath, &r.Title, &r.Type, &created, &r.DurationSec,
		&r.Size, &r.LocalPath, &uncertain, &r.Status, &firstSeen, &updated)
	if err == sql.ErrNoRows {
		return Recording{}, false, nil
	}
	if err != nil {
		return Recording{}, false, err
	}
	r.Created = parseTime(created)
	r.FirstSeen = parseTime(firstSeen)
	r.Updated = parseTime(updated)
	r.TimeUncertain = uncertain != 0
	return r, true, nil
}
