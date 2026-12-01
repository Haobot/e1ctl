// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	_ "embed"
	"encoding/json"
)

//go:embed i18n/en.json
var enJSON []byte

//go:embed i18n/zh-CN.json
var zhJSON []byte

var catalogs = map[string]map[string]string{}

func init() {
	var en, zh map[string]string
	_ = json.Unmarshal(enJSON, &en)
	_ = json.Unmarshal(zhJSON, &zh)
	catalogs["en"] = en
	catalogs["zh-CN"] = zh
}

// T returns the string for key in lang, falling back to English then the key.
func T(lang, key string) string {
	if c, ok := catalogs[lang]; ok {
		if s, ok := c[key]; ok {
			return s
		}
	}
	if c, ok := catalogs["en"]; ok {
		if s, ok := c[key]; ok {
			return s
		}
	}
	return key
}
