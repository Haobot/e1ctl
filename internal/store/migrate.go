// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package store

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
)

// currentSchemaVersion is the schema version this binary writes. The base
// schema in store.go is version 1; the migrations below bring an older
// database up to this version.
const currentSchemaVersion = 4

// schemaVersionKey is the meta key holding the applied schema version.
const schemaVersionKey = "schema_version"

// columnAdd is one column a migration adds to an existing table.
type columnAdd struct {
	table string
	name  string
	typ   string
}

// migrations are applied in order and each is recorded in the meta table, so
// an upgrade is idempotent and a database that is already current is a no-op.
// A migration must only add columns or tables; a change that rewrites existing
// rows needs its own versioned entry.
var migrations = []struct {
	version    int
	add        []columnAdd
	statements []string
}{
	{
		version: 2,
		add: []columnAdd{
			{"jobs", "device", "TEXT"},
			{"devices", "transport", "TEXT"},
			{"devices", "addr", "TEXT"},
			{"devices", "model", "TEXT"},
			{"devices", "connected", "INTEGER"},
		},
	},
	{
		version: 3,
		statements: []string{
			`CREATE TABLE IF NOT EXISTS pens(
			   sn TEXT PRIMARY KEY,
			   serial TEXT,
			   name TEXT,
			   model TEXT,
			   transport TEXT,
			   addr TEXT,
			   last_seen TEXT
			 )`,
		},
	},
	{
		version: 4,
		statements: []string{
			`CREATE TABLE IF NOT EXISTS ai_notes(
			   id TEXT PRIMARY KEY,
			   transcript TEXT,
			   transcript_lang TEXT,
			   transcript_at TEXT,
			   summary TEXT,
			   summary_model TEXT,
			   summary_at TEXT
			 )`,
		},
	},
}

// migrate creates the base schema and applies every pending migration. It is
// safe to call on every Open.
func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("creating store schema: %w", err)
	}
	v, err := s.schemaVersion(ctx)
	if err != nil {
		return err
	}
	for _, m := range migrations {
		if v >= m.version {
			continue
		}
		for _, stmt := range m.statements {
			if _, err := s.db.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("migrating schema to v%d: %w", m.version, err)
			}
		}
		for _, c := range m.add {
			has, err := s.hasColumn(ctx, c.table, c.name)
			if err != nil {
				return err
			}
			if has {
				continue // a partially applied migration is finished, not repeated
			}
			if _, err := s.db.ExecContext(ctx,
				fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", c.table, c.name, c.typ)); err != nil {
				return fmt.Errorf("migrating schema to v%d: %w", m.version, err)
			}
		}
		if err := s.setSchemaVersion(ctx, m.version); err != nil {
			return err
		}
		v = m.version
	}
	return nil
}

// schemaVersion reads the applied version; a database written before the
// migration framework has no row and is version 0.
func (s *Store) schemaVersion(ctx context.Context) (int, error) {
	v, ok, err := s.GetMeta(ctx, schemaVersionKey)
	if err != nil || !ok {
		return 0, err
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("bad %s %q: %w", schemaVersionKey, v, err)
	}
	return n, nil
}

func (s *Store) setSchemaVersion(ctx context.Context, v int) error {
	return s.SetMeta(ctx, schemaVersionKey, strconv.Itoa(v))
}

// hasColumn reports whether table already has a column, so a migration can be
// resumed after a partial failure.
func (s *Store) hasColumn(ctx context.Context, table, name string) (bool, error) {
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, pk int
		var colName, colType string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &colName, &colType, &notNull, &dflt, &pk); err != nil {
			return false, err
		}
		if colName == name {
			return true, nil
		}
	}
	return false, rows.Err()
}
