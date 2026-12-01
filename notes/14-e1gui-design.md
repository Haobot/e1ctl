# 14 — e1gui design: a go-gui front end in one binary

**Status: design.** Outline agreed with the repo owner on 2026-12-02. It builds
on [13-cross-platform-go-gui.md](13-cross-platform-go-gui.md) for the build and
[01-e1ctl-surface.md](01-e1ctl-surface.md) for the API. No product code yet.

## 1. Intent

`e1ctl` works, but it is a CLI plus a loopback HTTP server, and on Windows it
needs `adb` and a USB driver before anything happens. `e1gui` is a desktop app
that makes the same engine usable by double-clicking one file:

- **one binary** to download and run on Linux or Windows;
- **clear instructions** in the app for what it cannot bundle (`adb`, and on
  Windows the USB driver);
- a **native-feeling** window — real window, native dialogs, notifications and
  tray, platform theme and keyboard conventions — not a shell panel;
- the **engine linked in**, not a second process.

The app is sync-first: open it, see the pen, sync, get your recordings.

## 2. Goals, non-goals, anti-goals

**Goals**

- G1: download one file, run it, and either sync or be told exactly what to
  install and how.
- G2: sync and browse recordings without a terminal.
- G3: one codebase, `CGO_ENABLED=0`, Linux and Windows.
- G4: `e1ctl` CLI and `e1ctl serve` keep working unchanged.

**Non-goals**

- pen-side apps and cloud speech (notes 10–12), mobile, auto-update, accounts;
- replacing the CLI for power features.

**Anti-goals** — failure even if it technically works:

- a Windows user still has to hunt for `adb`/drivers with no in-app guidance;
- two processes, or a second sync owner on one store;
- a UI that looks like the Quickshell panel, or a custom-drawn toy.

## 3. Approaches

**Integration**

| Option | Verdict |
|---|---|
| A. GUI is an HTTP client of a separately running `e1ctl serve` | rejected: two processes, not one file |
| **B. GUI links the engine packages and runs the server in-process** | **chosen**: one binary, one store owner, still exposes the API |
| C. `go:embed` a built `e1ctl` and spawn it | rejected: ships two binaries, adds extraction/lifecycle, buys nothing |

**UI framework**

| Option | Verdict |
|---|---|
| Fyne / Gio / Wails / native-widget toolkits | rejected: CGO on Linux, web stack, or not native-feeling |
| **go-gui** | **chosen**: CGO-free, native window/dialogs/notifications/tray, fits the `go 1.26.0` module directive |

**Scope**

| Option | Verdict |
|---|---|
| **Essentials**: sync, library, settings; programs/service/API in Advanced | **chosen** |
| Full front end (every CLI capability first-class) | rejected: duplicates the CLI, busy window |
| Minimal sync tool (hero + library only) | rejected: Windows users still need the CLI for helpers |

**Layout** (mocked up in the brainstorm session)

| Decision | Choice | Why |
|---|---|---|
| First screen | **sync-first hero** | shortest path from “I plugged it in” to “it worked” |
| First-run setup | **full-window setup state** | the instructions are long and platform-specific; clear “check and continue” loop |
| Recordings | **compact rows** | calm, dense, matches “easy use”; not the panel’s rich cards |

## 4. Decisions

| # | Decision | Note |
|---|---|---|
| D1 | Engine is **linked** into `e1gui`, not embedded as an asset | `cmd/e1gui` imports `internal/app`, `internal/server`, … |
| D2 | GUI talks to the engine over **loopback HTTP**; on startup it **attaches** to an already-running server when `/healthz` is healthy, otherwise it starts the embedded engine. `--connect URL` forces a remote server | one code path; reuses `internal/server` and its SSE stream; one store owner |
| D3 | Sync-first **hero** layout | status card + big Sync + compact list below |
| D4 | **Full-window setup state** on first run; inline warning/dialog later | see §6.2 |
| D5 | **Compact recording rows**; filter pills; search | see §6.3 |
| D6 | Scope is **Essentials**; Advanced holds programs/service/API | CLI remains for power use |
| D7 | `adb` is **required, not bundled**; the app detects it and shows instructions | keeps the download small; see §7.2 |
| D8 | Normal window first; **minimize to tray only when a tray exists** | call |
| D9 | Pen selector in the hero when more than one pen is known | call (note 09) |
| D10 | Chinese default, English in settings; window title **E1 Recorder**, binary **`e1gui`** | call |
| D11 | UI prefs in go-gui settings; engine config stays in `config.yaml`; secrets in the OS keyring | call |
| D12 | Library is **local-first**: it lists the store’s recordings with local paths even when no pen is attached; sync and copy-from-pen need the pen | needs a store-listing route (`GET /v1/library`) |
| D13 | Linux USB permissions (udev rule / `adbusers`) are **shown as instructions, not handled by the app** | the app never installs system files |
| D14 | Windows build blocker: split `internal/adb` process helpers by GOOS | prerequisite for M0; see §9 |

## 5. Architecture

### 5.1 Process and threading

go-gui’s backend runs the event loop on the **main goroutine**; view functions
and event callbacks run on the calling goroutine, and `gui.Window.QueueCommand`
is the documented way to touch UI state from another goroutine (verified against
go-gui v0.101.0). The engine is all background work.

```
main goroutine                      background goroutines
-------------                      ---------------------
backend.Run(w)                      srv.Run(ctx, "127.0.0.1:8787")
  └─ event loop                     sync worker (sync_on_start, manual sync)
      └─ view fn (reads App)        /v1/events SSE reader
                                    adb refresh ticker
                                    mDNS advertiser / pen discoverer
```

Rules:

- **Never call engine methods on the main goroutine.** Wrap every HTTP call in
  `go func()` and marshal results back with
  `w.QueueCommand(func(*gui.Window){ ... })`.
- The engine context is cancelled on window close; `w.Ctx()` aborts in-flight
  requests.
- SSE is the live channel; a 1–2 s poll of `/v1/jobs` is the fallback.
- `Window.Close` is safe from any goroutine; tray **Quit** cancels the engine
  context, removes the tray and closes the window.

### 5.2 Packages

```
cmd/e1ctl/main.go        # unchanged CLI
cmd/e1gui/main.go        # NEW: flags, config, engine start, window, backend.Run

internal/app/            # NEW: shared runtime, moved from internal/cli/app.go
  app.go                 # Config + ADB + Store + Worker + Close + Ctx

internal/gui/            # NEW: all go-gui code
  app.go                 # App state, settings, lifecycle, engine client
  api.go                 # typed HTTP client for /v1/*
  events.go              # SSE reader -> state
  views/
    root.go              # layout: hero + library + advanced
    hero.go              # device status, battery, sync button, pen selector
    setup.go             # full-window prerequisites state
    library.go           # filter pills, search, compact rows
    row.go               # one recording row
    advanced.go          # programs, service, log
    prefs.go             # preferences dialog
  icons.go               # go:embed icon PNGs
  i18n.go                # embedded en/zh-CN strings
```

Step 0 is to extract `internal/cli/app.go` into `internal/app` so the GUI does
not import `cobra` and the command tree. `internal/cli` keeps its commands and
calls `app.New` (`internal/cli/app.go:59-70` is the constructor;
`internal/cli/serve.go:25-50` is the wiring to copy). The GUI imports
`internal/app`, `internal/config`, `internal/server`, `internal/mdns`,
`internal/pendisco`, `internal/sync` — all module-internal. It does **not**
import `internal/cli`.

### 5.3 Engine boundary

The GUI uses the same routes as the plugin (note 01 §4). A typed client keeps
the views free of `map[string]any`:

| GUI action | Route |
|---|---|
| startup snapshot | `GET /healthz`, `/v1/devices`, `/v1/library`, `/v1/jobs`, `/v1/programs`, `/v1/pens` |
| library | `GET /v1/library` *(new)* — store rows with `localPath` and state; works without a pen |
| refresh after sync | `GET /v1/recordings` — the pen-joined list |
| sync | `POST /v1/sync` → job; progress from `GET /v1/events` |
| cancel | `POST /v1/jobs/<id>/cancel` *(missing, note 01 §10.2)* |
| copy one | `POST /v1/recordings/{id}/pull` *(missing, note 01 §10.1)* |
| programs | `GET /v1/programs`, `POST /v1/programs/{kind}/install|start`, `DELETE /v1/programs/{kind}` |
| multi-pen | `GET /v1/pens`, `POST /v1/pens/{key}/connect`, `DELETE /v1/pens/{key}` |
| audio | `GET /v1/recordings/{id}/audio` (play in an external player) |

**Attach vs embedded.** On startup the GUI probes `GET /healthz` on the
configured `server.addr`. If a server answers, the GUI uses it as its engine and
does not start the embedded one — this is the case where `e1ctl serve` is
already running as a user service. If not, it starts the embedded server.
Either way there is one engine and one store owner; whichever process owns the
engine takes the store lock (§7.2). `--connect URL` skips the probe and uses the
given URL.

State sketch:

```go
type App struct {
    Eng      Engine                // local or remote HTTP client
    Devices  []e1.Device
    Pens     []pendisco.Pen
    Selected string                // serial or pen key
    Recordings []Recording         // joined list, sorted by created desc
    Jobs     []Job
    Syncing  bool
    Progress SyncProgress
    Filter   string                // all | copied | on-pen | failed | too-short
    Query    string
    Lang     string
    // ... window refs, cancel funcs
}
```

Events (`internal/sync/sync.go:33-48`) map to state:

- `detecting`, `listing` → status line;
- `copying` → progress bar (`fields.file`, `fields.done`, `fields.total`);
- `done` → summary notification + refresh recordings/jobs;
- `failed` → error notification + refresh;
- `clock` → device clock state;
- pen events (`pen-added`, `pen-removed`, `pen-reachable`, `pen-unreachable`,
  forwarded by `internal/server/server.go:280-295`) → refresh the pen selector.

The two missing routes (per-recording copy, cancel) are note 01 §10; the GUI
ships without them and adds them when the server grows them, rather than
shelling out to `e1ctl pull` (which briefly makes the CLI a second sync owner).

## 6. UI design

### 6.1 Window and hero

One window, ~1100×720, title **E1 Recorder**. The hero is the first thing you
see: a status card with the pen name, connection state, battery, free storage,
clock state and last-sync summary, plus a large **同步** button and a pen
selector when more than one pen is known.

```
┌──────────────────────────────────────────────────────────────┐
│ E1 Recorder            [搜狗E1 ▾]  🔋 87%  🕑 已同步  [同步]  ⚙  │
├──────────────────────────────────────────────────────────────┤
│ [全部] [已复制] [在笔上] [失败]                 [搜索…]        │
├──────────────────────────────────────────────────────────────┤
│ ▨ 会议记录            11-30 · 12:34 · 12分34秒   ●  打开 复制  │
│ ▨ 采访 · 张           11-30 · 09:12 · 1小时02分  ●  打开 复制  │
│ ▨ 灵感速记            11-29 · 18:40 · 03分12秒   ●  复制        │
└──────────────────────────────────────────────────────────────┘
```

- The hero shows the selected pen’s `e1.Device` fields (battery, charging,
  freeBytes, clock) and the last sync summary.
- While a sync runs, the hero shows a progress bar and `i/N`; the Sync button
  becomes 取消 once note 01 §10.2 lands.
- A settings gear opens the preferences dialog.

### 6.2 First-run setup state

On first run, or whenever a prerequisite is missing, the window becomes a
full-window setup state (mocked as option C in the brainstorm):

```
使用前准备
三步，约 2 分钟。完成后就能同步录音笔。

 1  安装 adb
    下载 platform-tools，解压并把目录加入 PATH。    [下载 →]
 2  配置 USB 权限（仅 Linux）
    安装 udev 规则并把自己加入 adbusers 组。      [查看步骤 →]
    （Windows 此步替换为：用 zadig 安装录音笔的 USB 驱动）
 3  连接录音笔
    USB 连接后等待识别。

                          [重新检测]  [检测并继续]
```

- Each step shows a live status (ok / missing) from a detector; the detector
  runs `adb version` / `adb devices`. On Windows the driver step reports what
  `adb devices` sees — it cannot distinguish a missing driver from a bad cable
  or a powered-off pen — and always shows the instructions.
- **The app does not install system files.** The Linux udev rule and
  `adbusers` membership are instructions for the user (D13); the app links the
  exact commands but never runs `sudo` or writes outside its own directories.
- **检测并继续** re-runs the detector; when all steps are ok, the app switches
  to the hero.
- The instructions are platform-specific and localized; links open the
  browser. The app never silently installs anything.
- If a prerequisite disappears later, the app uses the inline warning in the
  hero or a dialog — not the full setup state again.

### 6.3 Library

Compact rows (mocked as option A). The list is **local-first**:

- It lists the store’s recordings (`GET /v1/library`) with their local paths,
  even when no pen is attached; a pen is only needed for sync and copy-from-pen.
- Columns: cover swatch, title, date · duration, state dot, actions.
- Row actions: **打开** (play in the default player), **复制** (copy to the
  audio folder; only when not already local), **显示在文件夹**.
- Filter pills: 全部 / 已复制 / 在笔上 / 失败 / 太短; plus a search box.
- Virtualized list with stable keys (recording id) so large libraries scroll
  smoothly.
- Day grouping is a light section header, not a separate card.
- With no pen attached, the hero shows the inline warning and the pen-dependent
  actions are disabled; the list still works.

### 6.4 Advanced, tray, notifications

- **Advanced** is a fold-out (or second tab) holding: pen programs
  (uploader / clock / hook install/start/stop), device details (serial, SN,
  model, firmware, SSID, free space), engine status (mode: embedded or attached,
  the API URL/token, open the API in a browser) and a log tail. The embedded
  server is not user-startable/stoppable — it runs while the app runs. Power
  users who want everything can still use the CLI.
- **Tray**: a tray icon with Show/Hide, Sync now, Open audio folder, Quit.
  Closing the window hides to tray when a tray exists; otherwise it quits.
  On Linux the tray is StatusNotifierItem; on Windows `Shell_NotifyIconW`.
- **Notifications**: pen connected, sync finished (with counts), sync failed
  (`gui.Window.NativeNotification`).
- **Look**: follow the system light/dark setting with a manual override;
  Chinese default, English available; port the plugin’s keyboard shortcuts
  (`j`/`k` move, `Enter` open, `/` search, `s` sync, `r` refresh, `d` dry run,
  `a` Advanced, `Esc` close).

### 6.5 go-gui widget mapping

| UI element | go-gui (v0.101.0) |
|---|---|
| library list | `gui.VirtualList` + `VirtualListCfg{ItemView, ItemHeight, ItemKey}` |
| rows | `gui.Container`, `gui.Text`, `gui.Button`, `gui.DrawCanvas` for the cover |
| filter pills | `gui.Toggle` group |
| search | `gui.Input` |
| pen selector | `gui.Select` |
| tabs / fold-out | `gui.Tabs` or a `gui.Container` |
| progress | `gui.ProgressBar` |
| dialogs | `gui.Window.Dialog(gui.DialogCfg{…})`, `NativeConfirmDialog`, `NativeOpenDialog`, `NativeFolderDialog` |
| tray | `gui.App.SetSystemTray(gui.SystemTrayCfg{IconPNG, Tooltip, Menu, OnAction})` |
| notifications | `gui.Window.NativeNotification` |
| theme | `gui.SetTheme(...)`, `Window.FollowSystemAppearance` |

API names are as of v0.101.0; re-check against the pinned version before
writing code (the toolkit is `v0.x`).

## 7. Platform behaviour

### 7.1 Linux

- Backend: native Wayland when `GOGUI_WAYLAND` is not `0`, else X11; both
  CGO-free. On Hyprland this is a native Wayland window.
- Tray: StatusNotifierItem over D-Bus. If tray creation fails, the app stays in
  the window and close quits.
- Install: `.tar.gz` from `go-gui/cmd/buildapp` (binary + `.desktop` + icon +
  install script), or an Arch package modelled on `Makefile:72-76`.
- **USB permissions**: the setup state shows the udev rule / `adbusers` steps as
  instructions; the app does not install them (D13).
- No root and no systemd unit required for the GUI; the user unit stays for
  headless `e1ctl serve`.

### 7.2 Windows

- Backend: Win32 + WGL, CGO-free. Build with `-H=windowsgui`; embed an `.ico`.
- **adb is a runtime prerequisite.** `e1ctl` shells out to `adb`
  (`internal/config/config.go:129`). The app requires it on `PATH`, detects it
  in the setup state, and links the install instructions. It does not bundle
  it (D7).
- **USB driver.** Windows has no udev rule; the RK3308 adb interface needs a
  WinUSB/Google USB driver (for example via `zadig`). The setup state shows the
  instructions and reports what `adb devices` sees; it does not install the
  driver and cannot distinguish a missing driver from a bad cable. This is the
  biggest Windows usability risk.
- **Build blocker (D14).** `internal/adb/adb.go:77,140` uses Unix-only
  `syscall.SysProcAttr{Setpgid:true}` and `syscall.Kill`, so the Windows build
  fails until the process helpers are split by GOOS (see §9).
- **Paths.** `config.Path()` (`internal/config/config.go:159-171`) currently
  uses `~/.config/e1ctl/config.yaml`; switch to `os.UserConfigDir()` so Windows
  gets `%AppData%\e1ctl` while Linux keeps `$XDG_CONFIG_HOME`/`~/.config`. The
  store default (`config.go:343-356`) should use `%LocalAppData%\e1ctl\e1.db`
  on Windows. Keep the Linux paths unchanged.
- **Single instance / store lock.** Two engines on one SQLite file will fight.
  Use go-gui’s `gui/instance` helper plus a store lock (lock file or SQLite
  exclusive transaction) before `store.Open`.
- **Firewall.** Loopback bind needs no rule; a non-loopback bind with a token
  will prompt — document it.
- **Wi-Fi pens.** `adb connect` works the same; the pen discoverer already
  handles it (note 09).

## 8. Settings, single instance, security

- **Engine config** stays in `config.yaml`; the GUI writes it only through the
  preferences dialog.
- **UI preferences** (window size, filter, language, theme, tray behaviour) use
  go-gui’s `gui.LoadSettings`/`gui.SaveSettings`, keyed by the app ID from an
  embedded `appinfo.toml` (the same file `cmd/buildapp` uses).
- **Secrets**: the server auth token belongs in `config.yaml` or the OS
  keyring; go-gui has `gui.LoadSecret`/`gui.SaveSecret` for the remote-mode
  token. Never put it in UI settings JSON or the window title.
- **Single instance**: `gui/instance` plus the store lock; a second launch hands
  its file/URL arguments to the first and exits.
- **Close**: hide to tray if available; **Quit** removes the tray, cancels the
  engine context, closes the store and exits.

## 9. Build and packaging

**Prerequisite (D14).** `internal/adb/adb.go:77` sets
`syscall.SysProcAttr{Setpgid: true}` and `adb.go:140` calls `syscall.Kill`;
both are Unix-only, so `CGO_ENABLED=0 GOOS=windows go build ./...` fails today.
Split the process helpers into `adb_unix.go` / `adb_windows.go` before the
Windows build exists. On Windows, cancel by killing the `adb` process (use a
Job Object if a whole tree is needed); the exact semantics are the builder’s
call.

```sh
# Linux
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o e1gui ./cmd/e1gui
# Windows
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H=windowsgui" -o e1gui.exe ./cmd/e1gui
```

- Add `appinfo.toml` (app id `e1gui`, name “E1 Recorder”, version) for settings
  keying and `cmd/buildapp`.
- Linux: `cmd/buildapp` tarball; optionally an Arch package and `.desktop`.
- Windows: embed icon/manifest; package with nfpm (`msi`) or NSIS; sign with
  `osslsigncode` (note 13 §5.2).
- Version stamping: `-X main.version=$(git describe --tags)`.
- Size: the engine binary today is ~22 MB (`./e1ctl`), the go-gui probe 25 MB
  (note 13 §3.1); expect ~35–45 MB per platform. The embedded pen uploader is
  already in the engine.

## 10. Milestones

| M | Deliverable | Depends on |
|---|---|---|
| M0 | `internal/app` extraction; `internal/adb` GOOS split; `cmd/e1gui` shell; attach-or-start engine; hero with device status | none |
| M1 | setup state + detectors (incl. Linux permission instructions); `GET /v1/library` + local-first library; sync + SSE progress; notifications | M0 |
| M2 | preferences, i18n, Advanced (programs/device/engine/log), tray | M1 |
| M3 | Windows packaging, single instance, driver/setup docs, signing | M2 |
| M4 | per-recording copy and cancel routes in `internal/server` | M1, note 01 §10 |

## 11. Risks and open questions

1. **Windows build** — `internal/adb` is Unix-only today; M0 must split it
   before any Windows binary exists (D14).
2. **Windows USB driver** — the difference between “works” and “works after 20
   minutes of driver hunting”. The setup state explains it; the app does not
   install it.
3. **Attach vs embedded** — when a server is already running the GUI attaches;
   the store lock and “one owner” rule must hold in both modes.
4. **adb distribution** — require (chosen) vs bundle. Requiring keeps the
   download small; bundling is more “one file”. Revisit if users struggle.
5. **HTTP loopback vs direct calls** — the design uses loopback HTTP. If
   profiling ever matters, the server can grow an exported `API` type.
6. **Store path migration** — change only the Windows branch; keep Linux paths.
7. **go-gui maturity** — `v0.x`, active, API churn (note 13 §3.4). Pin the
   version and budget an upgrade pass.
8. **Tray on Wayland** — SNI works on Omarchy/Hyprland but not everywhere;
   degrade to “close quits”.
9. **Single instance** — test the second-launch path on both platforms.
10. **i18n completeness** — Chinese default; new strings need both locales.
11. **Accessibility / HiDPI** — verify 125%/150% scaling and a screen reader.
12. **Auto-update** — out of scope; decide later.

## 12. Sources

- [13-cross-platform-go-gui.md](13-cross-platform-go-gui.md) — framework and
  build research; go-gui probe.
- [01-e1ctl-surface.md](01-e1ctl-surface.md) — API, JSON shapes, sync semantics,
  gaps a UI hits (§10).
- [09-multi-pen-discovery.md](09-multi-pen-discovery.md) — multi-pen registry UX.
- `omarchy/taweili.e1ctl/README.md` — the existing panel’s information
  architecture and keyboard shortcuts (not its look).
- `internal/cli/app.go:59-70`, `internal/cli/serve.go:25-50`,
  `internal/server/server.go:89-110`, `internal/server/server.go:280-306`,
  `internal/sync/sync.go:33-48`, `internal/config/config.go:126-171`,
  `internal/config/config.go:343-356`.
- Brainstorm mockups (gitignored) in
  `.superpowers/brainstorm/2026-12-02-e1gui/`: `layout.html`, `setup.html`,
  `library.html`.
