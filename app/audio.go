// The in-app audio route: Wails falls back to this handler for any GET the
// embedded frontend bundle does not contain.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// audioRoute is the asset-server path the player asks for: /audio?id=<id>.
// The recording id is a query parameter because it embeds the pen's file path
// ("e1:<sn>:/mnt/sdcard/Recorder/…"), which does not survive being used as a
// path segment.
const audioRoute = "/audio"

// AudioHandler serves a recording's local file to the in-app player. It is
// mounted as the Wails asset server's fallback handler.
func (a *App) AudioHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		if strings.TrimRight(r.URL.Path, "/") != audioRoute {
			http.NotFound(w, r)
			return
		}
		id := r.URL.Query().Get("id")
		if id == "" {
			http.Error(w, "缺少 id 参数", http.StatusBadRequest)
			return
		}
		e, err := a.engine()
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		path, err := a.audioFile(e, id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		// The store can change under a running player (a re-pull); a stale
		// cache would make it serve the old bytes.
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, path)
	})
}

// audioFile resolves a recording id to playable bytes on disk: the denoised
// mp3 that sits next to the wav when the pen produced one, else the wav.
func (a *App) audioFile(e *Engine, id string) (string, error) {
	rec, ok, err := e.a.Store.Recording(a.ctx, id)
	if err != nil {
		return "", err
	}
	if !ok || rec.LocalPath == "" {
		return "", errors.New("这条录音还没有下载到本机")
	}
	path := rec.LocalPath
	if !filepath.IsAbs(path) {
		return "", errors.New("录音路径无效")
	}
	// The store is the source of truth, but a served path must still be
	// inside the audio directory.
	if !withinDir(e.cfg.AudioDir, path) {
		return "", errors.New("录音文件不在录音目录中")
	}
	if mp3 := strings.TrimSuffix(path, filepath.Ext(path)) + ".mp3"; isFile(mp3) {
		path = mp3
	}
	if !isFile(path) {
		return "", fmt.Errorf("录音文件不存在：%s", path)
	}
	return path, nil
}

// withinDir reports whether p is inside dir (or is dir itself).
func withinDir(dir, p string) bool {
	if dir == "" {
		return false
	}
	rel, err := filepath.Rel(dir, p)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}
