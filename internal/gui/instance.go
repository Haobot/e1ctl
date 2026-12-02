// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/instance"
)

// instanceID is a variable so tests can use a unique lock name.
var instanceID = "e1gui"

// Instance is the single-instance lock. Attach routes a second launch to the
// running app; release drops the lock.
type Instance struct {
	release func()
	attach  func(*gui.App)
}

// Acquire takes the single-instance lock. second is true when another instance
// already owns the app.
func Acquire() (inst *Instance, second bool, err error) {
	lock, primary, err := instance.Acquire(instanceID)
	if err != nil {
		return nil, false, err
	}
	if !primary {
		return nil, true, nil
	}
	return &Instance{
		release: func() { _ = lock.Close() },
		attach:  func(app *gui.App) { lock.Attach(app) },
	}, false, nil
}

// Release drops the single-instance lock.
func (i *Instance) Release() {
	if i != nil && i.release != nil {
		i.release()
	}
}

// Attach routes a second launch to the running app.
func (i *Instance) Attach(app *gui.App) {
	if i != nil && i.attach != nil {
		i.attach(app)
	}
}
