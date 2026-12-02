// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package views

import (
	"testing"

	gui "github.com/go-gui-org/go-gui/gui"
)

func TestBadgeVariant(t *testing.T) {
	for _, c := range []struct {
		state string
		want  gui.BadgeVariant
	}{
		{"copied", gui.BadgeSuccess},
		{"failed", gui.BadgeError},
		{"on-pen", gui.BadgeInfo},
		{"too-short", gui.BadgeWarning},
		{"recording", gui.BadgeDefault},
		{"something-new", gui.BadgeDefault},
	} {
		if got := badgeVariant(c.state); got != c.want {
			t.Errorf("badgeVariant(%q) = %v, want %v", c.state, got, c.want)
		}
	}
}

func TestCoverColorFollowsTheme(t *testing.T) {
	theme := gui.CurrentTheme()
	for state, want := range map[string]gui.Color{
		"copied":    theme.ColorSuccessSubtle,
		"failed":    theme.ColorErrorSubtle,
		"too-short": theme.ColorWarningSubtle,
	} {
		want.A = 255 // the swatch is opaque; the hue is the theme's
		if got := coverColor(state); got != want {
			t.Errorf("coverColor(%q) = %v, want the theme colour %v", state, got, want)
		}
	}
	if got := coverColor("on-pen"); got != theme.ColorSelect {
		t.Errorf("coverColor(on-pen) = %v, want the theme select colour %v", got, theme.ColorSelect)
	}
	if got := coverColor("something-new"); got != theme.ColorInterior {
		t.Errorf("coverColor(unknown) = %v, want the theme interior colour %v", got, theme.ColorInterior)
	}
}

func TestCoverColorDistinctAndSafe(t *testing.T) {
	seen := map[gui.Color]bool{}
	for _, s := range []string{"copied", "failed", "on-pen", "too-short", "recording", "novel"} {
		c := coverColor(s)
		if c.A == 0 {
			t.Errorf("coverColor(%q) is fully transparent", s)
		}
		seen[c] = true
	}
	if len(seen) < 4 {
		t.Errorf("cover colors collapse to %d distinct values", len(seen))
	}
}
