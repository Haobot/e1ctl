// Command e1ctl controls a Sogou E1 recorder over USB (adb) on Linux.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"os"

	"e1ctl/internal/cli"
)

func main() {
	os.Exit(cli.Execute())
}
