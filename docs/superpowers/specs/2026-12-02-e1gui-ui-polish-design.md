# e1gui UI polish — design

**Status: design.** Agreed with the repo owner on 2026-12-02. Builds on
[14-e1gui-design.md](../../notes/14-e1gui-design.md); changes no behaviour, no
engine code and no API.

## 1. Intent

`e1gui` works, but it looks unfinished: every screen is bare stacked text and
default go-gui buttons on the toolkit's default dark theme. The owner opened it
and judged it rough. The job is a **native-looking, designed feel**, using only
go-gui's own widgets and theme tokens — no custom-drawn controls.

## 2. Goals, non-goals, anti-goals

**Goals**

- G1 hero reads as a status card: pen name, connection badge, battery badge, a
  storage / clock / last-sync meta line, one clear primary **同步** button, and
  secondary **高级** + a gear.
- G2 library rows are cards: cover swatch, title, meta line, state badge, and
  text-button actions; filters are a segmented control; search is an input.
- G3 the theme preference actually works: **跟随系统 / 浅色 / 深色**.
- G4 empty and loading states exist for the library.
- G5 setup, Advanced and Preferences get the same card + label treatment.
- G6 both locales are complete; no English-only strings.

**Non-goals**

- new features, new routes, new dependencies, layout restructuring beyond
  polish, custom-drawn widgets, any change to sync / library filtering / engine
  behaviour.

**Anti-goals** — failure even if it technically works:

- a Quickshell-panel look, or a custom-drawn toy;
- a second sync owner;
- a pretty UI that lies about state (badges that do not match the data).

## 3. Constraints

- go-gui `v0.101.0`, `CGO_ENABLED=0`; every constructor is verified against the
  pinned version before use.
- Chinese default, English available.
- Keep the sync-first hero + library layout chosen in the 2026-12-02 brainstorm.
- No behaviour change: this is presentation only.

## 4. Approaches

Three directions were mocked up in the browser on 2026-12-02.

| Option | Look | Verdict |
|---|---|---|
| **A · 原生克制** | status card, badges, primary/secondary buttons, card rows | **chosen**: the most native, closest to "the system's own app" |
| B · 仪表盘状态卡 | battery ring + three-column stats | rejected: the ring is a custom draw (against the anti-goal) and moves weight off the recordings |
| C · 紧凑工具条 | one-row header, list fills the window | rejected: actions hidden, reads as a bare list |

## 5. Decisions

- **D1 Card** — `gui.Container` with the theme's panel color, `Radius` and
  `Padding` (from `gui.CurrentTheme()`), and the theme's border. Flat: no
  shadow, no gradient.
- **D2 Status** — `gui.Badge`. `BadgeSuccess` for 已连接, neutral for battery,
  `BadgeWarning` / `BadgeError` for 失败 / errors. A badge replaces the row's
  colored dot.
- **D3 Filters** — `gui.SegmentedControl` with `Items` + `Value`, not buttons
  and not `Toggle` (a checkbox).
- **D4 Type** — `gui.CurrentTheme().TextStyleDisplay / Title / Body / BodySmall
  / Caption` for every text role. No hand-written sizes.
- **D5 Buttons** — 同步 is `gui.ButtonPrimary`; 高级 and row actions are
  `gui.ButtonGhost`; the gear is a small ghost button. One filled button per
  screen.
- **D6 Hero layout** — `gui.Row` of a main column (name + badges, then the meta
  line) and an actions column. With more than one pen, the name becomes a
  `gui.Select`.
- **D7 Library** — `gui.Row` of the segmented control and the `gui.Input`, then
  the `gui.VirtualList`; each row is a card `Container` with a cover
  `gui.Rectangle`, title, meta, state badge and actions.
- **D8 Empty / loading** — a centered message plus a hint when there are no
  recordings, and a quiet "正在读取…" line while the first fetch is in flight.
  The exact treatment is the builder's call.
- **D9 Theme wiring** — apply `gui.ThemeLight` / `gui.ThemeDark` (or a
  `gui.ThemeMaker` derivative) on startup and when the preference changes.
  **跟随系统** uses `Window.FollowSystemAppearance(light, dark)`; the other two
  pin the window with `Window.SetTheme`. The preference is read in
  `cmd/e1gui`'s `OnInit` and re-applied on change. This fixes today's dead
  preference: `App.SetTheme` stores the value but nothing installs it, so the
  app is always the default dark theme.
- **D10 Setup** — keep the full-window three steps; render each as a numbered
  card with a status badge, same buttons.
- **D11 Advanced / Preferences** — card + label/control rows; no behaviour
  change.
- **D12 i18n** — every new string in both `internal/gui/i18n/en.json` and
  `zh-CN.json`.

## 6. What is left to the builder

- exact token choices (which radius and padding rung, which badge variant per
  state), as long as they come from the theme;
- one neutral cover swatch vs. a per-state color;
- the empty/loading treatment;
- one meta line vs. two in the hero;
- the order of the work and which pure helpers get tests.

## 7. Verification

- `go build ./...`, `go vet ./...`, `go test ./...`.
- Run `./e1gui` with a pen attached and with no pen; check light and dark, and
  Chinese and English.
- Look at the main window, the setup state, Advanced and Preferences.
