// Package assets carries the programs we install on the pen, embedded in the
// e1ctl binary so a headless box needs nothing else.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package assets

import (
	"crypto/md5"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
)

// UploaderVersion must match `const version` in pen/e1wifi/main.go. It is how
// the pen's uploader is judged current or outdated (its file changes every build).
const UploaderVersion = "1.2.2"

//go:embed e1sync.sh auto_reboot.sh e1wifi-arm64 e1atvv-arm64
var files embed.FS

// Asset names as installed on the pen.
const (
	ClockScript = "e1sync.sh"
	Hook        = "auto_reboot.sh"
	Uploader    = "e1wifi-arm64"
	Atvv        = "e1atvv-arm64"
)

// Bytes returns the embedded copy of a bundled asset.
func Bytes(name string) ([]byte, error) {
	return fs.ReadFile(files, name)
}

// MD5 returns the hex MD5 of a bundled asset, the same value the Mac app
// compares against the copy on the pen.
func MD5(name string) (string, error) {
	b, err := Bytes(name)
	if err != nil {
		return "", err
	}
	sum := md5.Sum(b)
	return hex.EncodeToString(sum[:]), nil
}

// UploaderMD5 is the MD5 of the bundled uploader binary.
func UploaderMD5() (string, error) { return MD5(Uploader) }

func init() {
	for _, n := range []string{ClockScript, Hook, Uploader, Atvv} {
		if _, err := files.ReadFile(n); err != nil {
			panic(fmt.Sprintf("e1ctl: bundled asset %s missing: %v", n, err))
		}
	}
}
