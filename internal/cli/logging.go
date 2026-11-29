// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package cli

import (
	"io"
	"log"
	"os"
	"strings"
)

// logLevels are ordered; a logger at level N emits N and anything more severe.
var logLevels = map[string]int{
	"debug": 0,
	"info":  1,
	"warn":  2,
	"error": 3,
}

// NewLogger returns a logger that honours config.log_level. Output goes to
// stderr so `--json` on stdout stays parseable. Lines are tagged with their
// level so the writer can filter them.
func NewLogger(level string) *log.Logger {
	min, ok := logLevels[strings.ToLower(strings.TrimSpace(level))]
	if !ok {
		min = logLevels["info"]
	}
	// The level tag lives in the message ("[info] …"), so the writer can filter
	// on it and a default (untagged) logger still prints everything.
	return log.New(&levelWriter{w: os.Stderr, min: min}, "", log.LstdFlags)
}

type levelWriter struct {
	w   io.Writer
	min int
}

func (l *levelWriter) Write(p []byte) (int, error) {
	if l.levelOf(p) < l.min {
		return len(p), nil
	}
	return l.w.Write(p)
}

// levelOf reads the "[level] " tag from the line prefix.
func (l *levelWriter) levelOf(p []byte) int {
	s := string(p)
	i := strings.Index(s, "[")
	j := strings.Index(s, "]")
	if i < 0 || j < i {
		return logLevels["info"]
	}
	if n, ok := logLevels[strings.ToLower(s[i+1:j])]; ok {
		return n
	}
	return logLevels["info"]
}
