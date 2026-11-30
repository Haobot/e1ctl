// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

// Command hello-entry is a tiny loopback HTTP trigger for the e1-hello demo.
//
// The patched stock menu POSTs http://127.0.0.1:8767/<funcId> when the user
// taps the Hello entry. On POST this program records the request in a tmpfs
// marker and stops the stock Qt UI so qmlscene can take the framebuffer. The
// boot router (/oem/SogouLunch.sh) sees the marker and launches Hello.qml;
// when Hello exits, the router falls back to the stock recorder UI.
package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

const marker = "/tmp/e1-hello.enabled"

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			fmt.Fprint(w, "ok")
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		// Marker first: the router reads it when init respawns the launcher.
		if err := os.WriteFile(marker, []byte("hello"), 0o644); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// Free the framebuffer. The request has already been sent by the UI.
		_ = exec.Command("killall", "SogouE1").Run()
		// Wait for the old UI to actually disappear so qmlscene can mmap fb0.
		for i := 0; i < 50; i++ {
			out, err := exec.Command("pidof", "SogouE1").Output()
			if err != nil || len(strings.TrimSpace(string(out))) == 0 {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		fmt.Fprint(w, "ok")
	})
	if err := http.ListenAndServe("127.0.0.1:8767", nil); err != nil {
		fmt.Fprintln(os.Stderr, "hello-entry:", err)
		os.Exit(1)
	}
}
