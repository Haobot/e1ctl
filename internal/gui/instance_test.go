// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import "testing"

func TestAcquire(t *testing.T) {
	orig := instanceID
	instanceID = "e1gui-test-" + t.Name()
	t.Cleanup(func() { instanceID = orig })

	inst, second, err := Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if second {
		t.Fatal("first acquire should be primary")
	}
	if inst == nil || inst.release == nil {
		t.Fatal("first acquire should return an instance with a release func")
	}
	defer inst.Release()

	_, second, err = Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if !second {
		t.Fatal("second acquire should report second")
	}
}
