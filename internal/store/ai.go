// AI-derived recording text: the offline transcript and the LLM summary.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package store

import (
	"context"
	"database/sql"
	"time"
)

// Note is the AI-derived text for one recording. Transcript and Summary are
// independent: a recording can have either, both, or neither. They live in
// their own table so a re-transcribe never touches the sync bookkeeping in
// recordings.
type Note struct {
	ID             string
	Transcript     string
	TranscriptLang string
	TranscriptAt   time.Time
	Summary        string
	SummaryModel   string
	SummaryAt      time.Time
}

// HasTranscript reports whether there is text to show.
func (n Note) HasTranscript() bool { return n.Transcript != "" }

// HasSummary reports whether there is a summary to show.
func (n Note) HasSummary() bool { return n.Summary != "" }

// AINote returns the note for a recording; the bool is false when there is
// none yet.
func (s *Store) AINote(ctx context.Context, id string) (Note, bool, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, ifnull(transcript,''), ifnull(transcript_lang,''), ifnull(transcript_at,''),
       ifnull(summary,''), ifnull(summary_model,''), ifnull(summary_at,'')
FROM ai_notes WHERE id=?`, id)
	var n Note
	var transcriptAt, summaryAt string
	err := row.Scan(&n.ID, &n.Transcript, &n.TranscriptLang, &transcriptAt,
		&n.Summary, &n.SummaryModel, &summaryAt)
	if err == sql.ErrNoRows {
		return Note{}, false, nil
	}
	if err != nil {
		return Note{}, false, err
	}
	n.TranscriptAt = parseTime(transcriptAt)
	n.SummaryAt = parseTime(summaryAt)
	return n, true, nil
}

// AINotes returns every note, keyed by recording id. The frontend lists the
// whole library at once, so one query beats a lookup per row.
func (s *Store) AINotes(ctx context.Context) (map[string]Note, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, ifnull(transcript,''), ifnull(transcript_lang,''), ifnull(transcript_at,''),
       ifnull(summary,''), ifnull(summary_model,''), ifnull(summary_at,'')
FROM ai_notes`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Note{}
	for rows.Next() {
		var n Note
		var transcriptAt, summaryAt string
		if err := rows.Scan(&n.ID, &n.Transcript, &n.TranscriptLang, &transcriptAt,
			&n.Summary, &n.SummaryModel, &summaryAt); err != nil {
			return nil, err
		}
		n.TranscriptAt = parseTime(transcriptAt)
		n.SummaryAt = parseTime(summaryAt)
		out[n.ID] = n
	}
	return out, rows.Err()
}

// SetTranscript stores a transcript, leaving any summary in place.
func (s *Store) SetTranscript(ctx context.Context, id, text, lang string) error {
	now := fmtTime(time.Now().UTC())
	_, err := s.db.ExecContext(ctx, `
INSERT INTO ai_notes(id, transcript, transcript_lang, transcript_at) VALUES(?,?,?,?)
ON CONFLICT(id) DO UPDATE SET transcript=excluded.transcript,
  transcript_lang=excluded.transcript_lang, transcript_at=excluded.transcript_at`,
		id, text, lang, now)
	return err
}

// SetSummary stores a summary, leaving any transcript in place.
func (s *Store) SetSummary(ctx context.Context, id, text, model string) error {
	now := fmtTime(time.Now().UTC())
	_, err := s.db.ExecContext(ctx, `
INSERT INTO ai_notes(id, summary, summary_model, summary_at) VALUES(?,?,?,?)
ON CONFLICT(id) DO UPDATE SET summary=excluded.summary,
  summary_model=excluded.summary_model, summary_at=excluded.summary_at`,
		id, text, model, now)
	return err
}

// RenameRecording sets the title of a known recording. It reports false when
// no such recording is in the library (a pen recording that was never pulled),
// so the caller can say so instead of silently doing nothing.
func (s *Store) RenameRecording(ctx context.Context, id, title string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE recordings SET title=?, updated=? WHERE id=?`,
		title, fmtTime(time.Now().UTC()), id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}
