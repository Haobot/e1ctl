# e1gui UI polish Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpower-subagent-driven-development (recommended) or superpower-executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make `e1gui` look like a finished native app — surface cards, status badges, one clear primary action, working light/dark themes, and library empty/loading states — using only go-gui's own widgets.

**Architecture:** Presentation only. A new `internal/gui/views/style.go` holds the shared card/badge/type vocabulary and reads `gui.CurrentTheme()`, so all five screens use the same tokens. A new `internal/gui/theme.go` resolves and installs the theme preference, which today is stored but never applied. The view files are rewritten against those helpers. No engine, HTTP, store or data change.

**Tech Stack:** Go 1.26, go-gui `v0.101.0` (`CGO_ENABLED=0`), `testing`, go-gui's headless `gui.NewTestWindow` / `Window.TestRender`.

**Spec:** `docs/superpowers/specs/2026-12-02-e1gui-ui-polish-design.md`

## Global Constraints

- Module `e1ctl`, `go 1.26.0`; do not raise the Go directive.
- Pin `github.com/go-gui-org/go-gui v0.101.0`; every build is `CGO_ENABLED=0`.
- Window title **E1 Recorder**; app id `e1gui`; binary **`e1gui`**.
- Chinese default, English available; **every new string in both**
  `internal/gui/i18n/en.json` and `internal/gui/i18n/zh-CN.json`.
- No engine / HTTP / store / sync / filtering behaviour change. No new
  dependencies.
- All color, radius, padding, border and text style values come from
  `gui.CurrentTheme()`; no literal font sizes, no custom-drawn widgets.
- Verify each go-gui constructor against `v0.101.0` before using it.
- Commit messages: `polish:` for visual-only changes, `feat:` for new
  behaviour, `fix:` for corrections.

## Review Focus

Inputs and states the spec implies but no happy-path render exercises:

1. **`Device.Battery == nil`** — the hero must omit the battery badge, never
   print `%!d(<nil>)`. Pinned in Task 3.
2. **Unknown `Row.State`** (a state string the UI has never heard of) — the
   badge must fall back to a neutral variant and the raw label, without
   panicking. Pinned in Task 2.
3. **`App.Loaded == false` with zero rows** — the library must show the
   reading state, not the empty state; and `Loaded` must become true after a
   failed first fetch so the reading state cannot spin forever. Pinned in
   Task 4.
4. **A very long recording title** — the row must truncate, not stretch the
   card or the window. Pinned in Task 4.
5. **Theme changed at runtime** — the window must re-render in the new theme
   without a restart, and a light/dark switch must survive a re-render.
   Pinned in Task 1 and re-checked in Task 6.

---

### Task 1: Wire the theme preference

The preference is stored today and never installed, so the app is always
go-gui's default dark theme. This task makes it real.

**Files:**
- Create: `internal/gui/theme.go`
- Test: `internal/gui/theme_test.go`
- Modify: `internal/gui/app.go` (`App.SetTheme`), `cmd/e1gui/main.go`
  (`OnInit`)

**Interfaces:**
- Produces: `NormalizeTheme(pref string) string`, `ThemeFor(pref string, systemDark bool) gui.Theme`, `ApplyTheme(w *gui.Window, pref string)`. Later tasks and the view layer read `gui.CurrentTheme()`; nothing else consumes these.

- [ ] **Step 1: Write the failing test**

```go
func TestNormalizeTheme(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"", "system"}, {"bogus", "system"}, {"system", "system"},
		{"light", "light"}, {"dark", "dark"},
	} {
		if got := NormalizeTheme(c.in); got != c.want {
			t.Errorf("NormalizeTheme(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestThemeFor(t *testing.T) {
	for _, c := range []struct {
		pref      string
		systemDark bool
		want      string
	}{
		{"system", true, gui.ThemeDark.Name},
		{"system", false, gui.ThemeLight.Name},
		{"light", true, gui.ThemeLight.Name},
		{"dark", false, gui.ThemeDark.Name},
		{"bogus", false, gui.ThemeLight.Name},
	} {
		if got := ThemeFor(c.pref, c.systemDark); got.Name != c.want {
			t.Errorf("ThemeFor(%q, %v).Name = %q, want %q", c.pref, c.systemDark, got.Name, c.want)
		}
	}
}

func TestApplyThemePins(t *testing.T) {
	w := gui.NewTestWindow(t, gui.WindowCfg{AppInfo: appinfo.Info{ID: "e1gui-test"}})
	ApplyTheme(w, "light")
	if got := w.Theme().Name; got != gui.ThemeLight.Name {
		t.Errorf("after ApplyTheme(light), theme = %q", got)
	}
	ApplyTheme(w, "dark")
	if got := w.Theme().Name; got != gui.ThemeDark.Name {
		t.Errorf("after ApplyTheme(dark), theme = %q", got)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/gui/ -run 'TestNormalizeTheme|TestThemeFor|TestApplyThemePins' -v`
Expected: FAIL to compile — `NormalizeTheme`, `ThemeFor`, `ApplyTheme` undefined.

- [ ] **Step 3: Implement the three functions in `internal/gui/theme.go`**

`NormalizeTheme` returns `"system"` for anything but `"light"` / `"dark"`.
`ThemeFor` returns `gui.ThemeLight` / `gui.ThemeDark` per the table above.
`ApplyTheme` switches on `NormalizeTheme(pref)`: `"light"` → `w.SetTheme(gui.ThemeLight)`,
`"dark"` → `w.SetTheme(gui.ThemeDark)`, default →
`w.FollowSystemAppearance(gui.ThemeLight, gui.ThemeDark)`.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/gui/ -run 'TestNormalizeTheme|TestThemeFor|TestApplyThemePins' -v`
Expected: PASS.

- [ ] **Step 5: Apply the preference on startup and on change**

In `cmd/e1gui/main.go` `OnInit`, immediately after `LoadSettings` sets
`a.Lang, a.Theme, ...`, call `egui.ApplyTheme(w, a.Theme)`.
In `internal/gui/app.go`, `App.SetTheme` keeps setting `a.Theme` and calling
`a.saveSettings()`, and additionally applies the theme on the UI goroutine:
`a.Queue(func(*gui.Window) { ApplyTheme(a.Window, theme) })`.

- [ ] **Step 6: Run the package tests**

Run: `go test ./internal/gui/...`
Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add internal/gui/theme.go internal/gui/theme_test.go internal/gui/app.go cmd/e1gui/main.go
git commit -m "fix: apply the theme preference instead of only storing it"
```

---

### Task 2: Shared style helpers and i18n parity

Every screen needs the same card, badge and caption vocabulary. This task
creates it once, plus a test that keeps the two locales from drifting.

**Files:**
- Create: `internal/gui/views/style.go`
- Test: `internal/gui/views/style_test.go`, `internal/gui/views/views_test.go`
- Modify: `internal/gui/i18n/en.json`, `internal/gui/i18n/zh-CN.json`,
  `internal/gui/i18n_test.go`

**Interfaces:**
- Produces: `cardCfg() gui.ContainerCfg`, `badgeVariant(state string) gui.BadgeVariant`, `coverColor(state string) gui.Color`, `stateBadge(lang, state string) gui.View`, `caption(text string) gui.View`. Tasks 3–6 consume these. `stateLabel(lang, state)` already exists in `row.go` and is reused by `stateBadge`.

- [ ] **Step 1: Write the failing tests**

In `internal/gui/views/style_test.go`:

```go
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
```

In `internal/gui/i18n_test.go`, add:

```go
func TestCatalogsHaveSameKeys(t *testing.T) {
	for key := range catalogs["en"] {
		if _, ok := catalogs["zh-CN"][key]; !ok {
			t.Errorf("zh-CN missing key %q", key)
		}
	}
	for key := range catalogs["zh-CN"] {
		if _, ok := catalogs["en"][key]; !ok {
			t.Errorf("en missing key %q", key)
		}
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/gui/... -run 'TestBadgeVariant|TestCoverColorDistinctAndSafe' -v`
Expected: FAIL to compile — `badgeVariant`, `coverColor` undefined.
Run: `go test ./internal/gui/ -run TestCatalogsHaveSameKeys -v`
Expected: PASS already (the catalogs match today); it is a guard for later steps.

- [ ] **Step 3: Implement `internal/gui/views/style.go`**

- `cardCfg()` returns `gui.ContainerCfg{Color: t.ColorPanel, Radius: gui.RadiusMedium, Padding: t.PaddingMedium, SizeBorder: gui.BorderPx(t.SizeBorder), Sizing: gui.FillFill}` where `t := gui.CurrentTheme()`.
- `badgeVariant(state)` maps `copied → BadgeSuccess`, `failed → BadgeError`, `on-pen → BadgeInfo`, `too-short → BadgeWarning`, default `BadgeDefault`.
- `coverColor(state)` returns an opaque, theme-independent swatch per state, with a neutral default for unknown states. Pick four visually distinct hues; do not use `gui.Color{}`.
- `stateBadge(lang, state)` returns `gui.Badge(gui.BadgeCfg{Label: stateLabel(lang, state), Variant: badgeVariant(state)})`.
- `caption(text)` returns `gui.Text(gui.TextCfg{Text: text, TextStyle: gui.CurrentTheme().TextStyleCaption})`.

- [ ] **Step 4: Add the strings the polished screens need**

Add to **both** catalogs:

| key | zh-CN | en |
|---|---|---|
| `loading` | 正在读取… | Reading… |
| `empty.title` | 还没有录音 | No recordings yet |
| `empty.body` | 连接录音笔并同步后，录音会出现在这里。 | Connect the recorder and sync; recordings appear here. |

- [ ] **Step 5: Run the tests to verify they pass**

Run: `go test ./internal/gui/... -v -run 'TestBadgeVariant|TestCoverColorDistinctAndSafe|TestCatalogsHaveSameKeys'`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/gui/views/style.go internal/gui/views/style_test.go internal/gui/i18n/en.json internal/gui/i18n/zh-CN.json internal/gui/i18n_test.go
git commit -m "polish: add shared card, badge and caption helpers"
```

---

### Task 3: Hero as a status card

**Files:**
- Modify: `internal/gui/views/hero.go`
- Test: `internal/gui/views/hero_test.go`

**Interfaces:**
- Consumes: `cardCfg`, `stateBadge`, `caption` from Task 2.
- Produces: the hero renders a card whose shapes carry the IDs `sync-button`,
  `prefs-button`, `advanced-button`, `pen-select` (only when more than one pen).

- [ ] **Step 1: Write the failing test**

In `internal/gui/views/views_test.go`, add the shared render helpers used by
Tasks 3–6:

```go
func newTestApp() *egui.App { return egui.NewApp(nil, nil, config.Config{}) }

func renderRoot(t *testing.T, a *egui.App) *gui.Layout {
	t.Helper()
	w := gui.NewTestWindow(t, gui.WindowCfg{State: a, AppInfo: appinfo.Info{ID: "e1gui-test"}})
	return w.TestRender(Root)
}

func walk(l *gui.Layout, fn func(*gui.Shape)) {
	if l == nil {
		return
	}
	if l.Shape != nil {
		fn(l.Shape)
	}
	for i := range l.Children {
		walk(&l.Children[i], fn)
	}
}

func hasText(l *gui.Layout, s string) bool {
	var found bool
	walk(l, func(sh *gui.Shape) {
		if sh.TC != nil && sh.TC.Text == s {
			found = true
		}
	})
	return found
}

func hasID(l *gui.Layout, id string) bool {
	var found bool
	walk(l, func(sh *gui.Shape) {
		if sh.ID == id {
			found = true
		}
	})
	return found
}
```

In `internal/gui/views/hero_test.go`:

```go
func TestHeroCardWithPen(t *testing.T) {
	a := newTestApp()
	a.Device = &e1.Device{SN: "搜狗E1", Battery: intPtr(87), FreeBytes: int64Ptr(12_300_000_000), Clock: "synced"}
	a.LastSync = time.Date(2026, 12, 2, 10, 0, 0, 0, time.Local)
	l := renderRoot(t, a)
	for _, id := range []string{"sync-button", "prefs-button", "advanced-button"} {
		if !hasID(l, id) {
			t.Errorf("hero missing %q", id)
		}
	}
	if !hasText(l, "已连接") || !hasText(l, "🔋 87%") {
		t.Error("hero missing connection or battery badge")
	}
}

func TestHeroWithoutBattery(t *testing.T) {
	a := newTestApp()
	a.Device = &e1.Device{SN: "搜狗E1"}
	l := renderRoot(t, a)
	if hasText(l, "%!d(<nil>)") || strings.Contains(texts(l), "%!d") {
		t.Errorf("hero printed a nil battery: %q", texts(l))
	}
	if hasText(l, "🔋") {
		t.Error("hero showed a battery badge with no reading")
	}
}
```

Also in `internal/gui/views/views_test.go`, add the two pointer helpers the
hero test uses:

```go
func intPtr(v int) *int          { return &v }
func int64Ptr(v int64) *int64    { return &v }

func texts(l *gui.Layout) string {
	var b strings.Builder
	walk(l, func(sh *gui.Shape) {
		if sh.TC != nil {
			b.WriteString(sh.TC.Text)
			b.WriteString("\n")
		}
	})
	return b.String()
}
```

`views_test.go` imports `strings`, `testing`, `time`, `e1ctl/internal/config`,
`e1ctl/internal/e1`, `egui "e1ctl/internal/gui"`, and
`gui "github.com/go-gui-org/go-gui/gui"`.

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/gui/views/ -run TestHero -v`
Expected: FAIL — `hasText` finds no `已连接` badge (today it is plain text in a
sentence) or the helpers are missing.

- [ ] **Step 3: Rewrite `heroView` as a card**

Structure (all leaves keep their current IDs and handlers):

```
cardCfg() Container
└ Row
  ├ Column (main, FlexFill)
  │  ├ Row  [ Text(name, TextStyleTitle) , stateBadge(connected) , battery badge ]
  │  │        (name becomes gui.Select when len(a.Pens) > 1)
  │  ├ caption("存储 … · 时钟 … · 上次同步 …")
  │  └ ProgressBar + "同步中…"   (only when a.Syncing)
  └ Column (actions)
     ├ Button{ID: sync-button, Variant: ButtonPrimary}
     └ Row [ Button{ID: advanced-button, Variant: ButtonGhost},
             Button{ID: prefs-button, Variant: ButtonGhost, Label: "⚙"} ]
```

- Battery badge: `gui.Badge(gui.BadgeCfg{Label: fmt.Sprintf("🔋 %d%%", *a.Device.Battery)})`, omitted entirely when `Battery == nil`. Show `a.Device.Charging` as `🔋 87% ⚡` when true.
- Connection badge: `stateBadge`-style `gui.Badge` with `Variant: BadgeSuccess` for 已连接, `BadgeDefault` for 未连接.
- Keep `a.Err` overriding the status text as today.
- The meta `caption` keeps the existing `clockLabel` / `storageLabel` /
  `lastSync` wording.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test ./internal/gui/views/ -run TestHero -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/gui/views/hero.go internal/gui/views/hero_test.go internal/gui/views/views_test.go
git commit -m "polish: render the hero as a status card"
```

---

### Task 4: Library toolbar, card rows, empty and loading states

**Files:**
- Modify: `internal/gui/views/library.go`, `internal/gui/views/row.go`
- Test: `internal/gui/views/library_test.go`
- Modify: `internal/gui/app.go` (`App.Loaded`)

**Interfaces:**
- Consumes: `cardCfg`, `badgeVariant`, `coverColor`, `stateBadge`, `caption` from Task 2.
- Produces: `App.Loaded bool` (true once the first `Refresh` has finished), read by `libraryView`.

- [ ] **Step 1: Write the failing tests**

In `internal/gui/views/library_test.go`:

```go
func TestLibraryLoadingThenEmpty(t *testing.T) {
	a := newTestApp()
	a.Entries = nil
	a.Loaded = false
	if !hasText(renderRoot(t, a), "正在读取…") {
		t.Error("expected the reading state before the first load")
	}
	a.Loaded = true
	if !hasText(renderRoot(t, a), "还没有录音") {
		t.Error("expected the empty state after a load with no rows")
	}
}

func TestLibraryRowCard(t *testing.T) {
	a := newTestApp()
	a.Loaded = true
	a.Entries = []egui.Entry{{
		ID: "e1:sn:a.wav", Title: "会议记录", State: "copied",
		Created: time.Date(2026, 11, 30, 12, 34, 0, 0, time.Local), DurationSec: 754,
	}}
	l := renderRoot(t, a)
	if !hasText(l, "会议记录") || !hasText(l, "已复制") {
		t.Error("row card missing title or state badge")
	}
	if !hasID(l, "library-list") {
		t.Error("library list missing")
	}
}

func TestLibraryLongTitleTruncates(t *testing.T) {
	a := newTestApp()
	a.Loaded = true
	a.Entries = []egui.Entry{{
		ID: "e1:sn:b.wav", Title: strings.Repeat("很长的标题", 60), State: "on-pen",
		Created: time.Now(), DurationSec: 12,
	}}
	l := renderRoot(t, a)
	var titleW float32
	walk(l, func(sh *gui.Shape) {
		if sh.TC != nil && strings.HasPrefix(sh.TC.Text, "很长的标题") {
			titleW = sh.Width
		}
	})
	if titleW > 900 {
		t.Errorf("title shape width %.0f exceeds the window", titleW)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/gui/views/ -run TestLibrary -v`
Expected: FAIL — `App.Loaded` undefined, no `正在读取…` / `还没有录音`.

- [ ] **Step 3: Add `Loaded` to `App`**

In `internal/gui/app.go`: add `Loaded bool` to `App`; in `Refresh`, set
`a.Loaded = true` inside the `a.Queue` block once the first refresh has
completed (success or failure).

- [ ] **Step 4: Rewrite `libraryView` and `rowView`**

`libraryView`:

```
Column
├ Row [ SegmentedControl{ID: "filter", Items: [全部 已复制 在笔上 失败 太短], Value: a.Filter, OnSelect: a.SetFilter},
│        Input{ID: "search", Placeholder: 搜索…} ]
├ if !a.Loaded        → caption(T(lang,"loading"))
├ else if len(rows)==0 → Column [ Text(empty.title, TitleSmall), caption(empty.body) ]
└ else VirtualList{ID: "library-list", ItemView: rowView}
```

- `SegmentedControl` `Value` must be the filter id (`all`, `copied`, …);
  `OnSelect` receives the value. Map the id to the localized label when
  building `Items`, or keep `Items` as the ids and label via a small
  `filterLabel(lang, id)` helper — the builder's call, but `Value` must stay
  the id so `a.Filter` is unchanged.
- Keep the day-group headers as they are.

`rowView` — a card per row:

```
cardCfg() Container (Sizing FillFixed)
└ Row
  ├ Rectangle cover (coverColor(r.State))
  ├ Column (FlexFill) [ Text(title, Body) , caption(meta · state) ]
  ├ stateBadge(lang, r.State)
  └ Row [ ghost 打开 , ghost 复制 (only when LocalPath == ""), ghost 显示在文件夹 ]
```

- The title `Text` is
  `gui.Text(gui.TextCfg{Text: r.Title, TextStyle: gui.CurrentTheme().TextStyleBody, Sizing: gui.FillFit, Mode: gui.TextModeSingleLine, Clip: true})`
  so a long title takes the remaining width and truncates instead of stretching
  the row.
- Keep the existing enable/disable rules for 打开 / 复制 / 显示在文件夹.

- [ ] **Step 5: Run the tests to verify they pass**

Run: `go test ./internal/gui/views/ -run TestLibrary -v`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/gui/views/library.go internal/gui/views/row.go internal/gui/views/library_test.go internal/gui/app.go
git commit -m "polish: card library rows, segmented filters, empty and loading states"
```

---

### Task 5: Setup as numbered cards

**Files:**
- Modify: `internal/gui/views/setup.go`
- Test: `internal/gui/views/setup_test.go`

**Interfaces:**
- Consumes: `cardCfg`, `stateBadge`, `caption` from Task 2.

- [ ] **Step 1: Write the failing test**

```go
func TestSetupMarksFailingStep(t *testing.T) {
	a := newTestApp()
	a.ShowSetup = true
	a.Setup = []egui.SetupStep{
		{ID: "adb", Title: "安装 adb", Body: "…", OK: true},
		{ID: "usb", Title: "配置 USB 权限", Body: "…", OK: false},
	}
	l := renderRoot(t, a)
	if !hasText(l, "安装 adb") || !hasText(l, "配置 USB 权限") {
		t.Error("setup steps missing")
	}
	if !hasID(l, "setup-done") || !hasID(l, "detect-again") {
		t.Error("setup actions missing")
	}
	if !hasText(l, "待处理") {
		t.Error("the failing step has no warning badge")
	}
	if !hasText(l, "已就绪") {
		t.Error("the passing step has no success badge")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/gui/views/ -run TestSetup -v`
Expected: FAIL — `待处理` is not rendered yet (the steps are plain `✗` text today),
and `setup.missing` / `setup.ok` do not exist.

- [ ] **Step 3: Add the two setup badge strings and rewrite `setupView`**

Add to both catalogs: `setup.ok` = 已就绪 / Ready, `setup.missing` = 待处理 / To do.

`setupView`:

```
Column
├ Text(setup.title, Display) , caption(setup.subtitle)
├ for each step: cardCfg() Container
│   └ Row [ Text(step number, TitleSmall),
│           Column (FlexFill) [ Text(stepTitle, Body), caption(setupBody), hint ],
│           Badge{Label: ok ? setup.ok : setup.missing, Variant: ok ? BadgeSuccess : BadgeWarning} ]
└ Row [ Button{detect-again, Ghost}, Button{setup-done, Primary, Disabled: !continuable || Detecting} ]
```

Keep `continuable` and the `检测并继续` / `重新检测` behaviour unchanged. The
adb hint keeps its `gui.Button` link.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/gui/views/ -run TestSetup -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/gui/views/setup.go internal/gui/views/setup_test.go internal/gui/i18n/en.json internal/gui/i18n/zh-CN.json
git commit -m "polish: render the setup steps as cards with status badges"
```

---

### Task 6: Advanced and Preferences as cards

**Files:**
- Modify: `internal/gui/views/advanced.go`, `internal/gui/views/prefs.go`
- Test: `internal/gui/views/advanced_test.go`

**Interfaces:**
- Consumes: `cardCfg`, `caption` from Task 2.

- [ ] **Step 1: Write the failing test**

```go
func TestAdvancedShowsDeviceAndEngine(t *testing.T) {
	a := newTestApp()
	a.Device = &e1.Device{SN: "SN1", Model: "E1", Firmware: "1.0", SSID: "pen"}
	a.ShowAdvanced = true
	l := renderRoot(t, a)
	for _, want := range []string{"SN1", "1.0", "pen"} {
		if !hasText(l, want) {
			t.Errorf("advanced missing %q", want)
		}
	}
	if !hasID(l, "open-api") {
		t.Error("advanced missing the open-API button")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/gui/views/ -run TestAdvanced -v`
Expected: FAIL — `advancedView` concatenates `SN + " · " + Model` into one
`Text`, so `hasText(l, "SN1")` finds nothing.

- [ ] **Step 3: Rewrite `advancedView` and the `Prefs` dialog**

`advancedView`: one `cardCfg()` Container with a `Text(advanced.title, TitleSmall)`
heading, then label/value rows built as
`caption(label + ": " + value)` — or a two-column `Row` of
`caption(label)` and `Text(value, Body)`, the builder's call. Keep every
current value and the `open-api` button. Add a `日志` heading before the log
tail (string `advanced.log` = 日志 / Log, both catalogs).

`Prefs`: wrap the dialog's `CustomView` in a `cardCfg()` Container, with each
label as `caption(...)` above its `gui.Select`, and `prefs-close` as a
`ButtonGhost`. Behaviour unchanged.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/gui/views/ -run TestAdvanced -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/gui/views/advanced.go internal/gui/views/prefs.go internal/gui/views/advanced_test.go internal/gui/i18n/en.json internal/gui/i18n/zh-CN.json
git commit -m "polish: render Advanced and Preferences as cards"
```

---

### Task 7: Whole-app verification

**Files:**
- Modify: none (unless a fix is needed).

- [ ] **Step 1: Build, vet and test**

Run: `go build ./... && go vet ./... && go test ./...`
Expected: all pass.

- [ ] **Step 2: Build the binaries**

Run: `make gui && make gui-windows`
Expected: both build; `make gui-windows` proves the Windows path still compiles.

- [ ] **Step 3: Run it and look**

Run: `./e1gui` with the pen attached, then unplugged; switch 主题 through
跟随系统 / 浅色 / 深色; switch 中文 / English; open 高级 and 设置.
Expected: the hero is a card with badges and one primary button; the library
rows are cards; the theme changes on the spot; both locales are complete; no
screen shows a raw key like `empty.title`.

- [ ] **Step 4: Commit any fix**

```bash
git add -A
git commit -m "polish: verify the e1gui look across themes and locales"
```
