// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"github.com/go-gui-org/go-gui/gui/instance"
)

// instanceID is a variable so tests can use a unique lock name.
var instanceID = "e1gui"

// Acquire takes the single-instance lock. second is true when another instance
// already owns the app; release is nil in that case.
func Acquire() (release func(), second bool, err error) {
	lock, primary, err := instance.Acquire(instanceID)
	if err != nil {
		return nil, false, err
	}
	if !primary {
		return nil, true, nil
	}
	return func() { _ = lock.Close() }, false, nil
}
