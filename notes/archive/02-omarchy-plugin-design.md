# 02 — Design: an Omarchy shell plugin for e1ctl

> **Archived 2026-11-30.** This design was implemented as the
> [`omarchy/taweili.e1ctl`](../../omarchy/taweili.e1ctl) plugin. Kept for
> history; the plugin’s code and README are authoritative now.

A bar widget and panel that show the Sogou E1’s state and drive `e1ctl` without
a terminal. This is a design document, not code. API facts are in
[01](../01-e1ctl-surface.md); Omarchy plugin mechanics are from the installed shell
(`/usr/share/omarchy/shell/`, `~/.config/omarchy/plugins/`).

## 1. Goal

One bar icon that answers “is the pen connected, charged and healthy, and are my
recordings copied?”, and one panel that can sync, browse recordings and manage
the pen-side programs. It must never block the shell, never run as root, and
never corrupt a copy.

### Non-goals

- No transcription, note writing or audio playback engine. Playback is handed
  to an external player.
- No editing of e1ctl itself in the first version beyond the small HTTP additions
  in §15.
- No WiFi mailbox/OSS management UI (out of e1ctl’s scope).
- No replacement for `e1ctl serve`; the plugin is a front end.

## 2. Identity

| | |
|---|---|
| id | `taweili.e1ctl` |
| name | E1 Recorder |
| kinds | `bar-widget` |
| entry point | `BarWidget.qml` |
| category | Hardware |
| default section | `right` |
| install | `~/.config/omarchy/plugins/taweili.e1ctl/` (hot-reloads on save) |

The id follows the `<author>.<name>` convention of the installed third-party
plugins (`sunny0826.quick-fcitx`, `karen.show`), matches `^[A-Za-z0-9][A-Za-z0-9._-]*$`,
and is not in the reserved `omarchy.*` namespace
(`/usr/share/omarchy/bin/omarchy-plugin-validate`).

## 3. Back end: the HTTP API, driven by curl

The plugin talks to `e1ctl serve` at `http://127.0.0.1:8787` using
`Quickshell.Io.Process` running `curl`. Reasons:

- **One sync owner.** `sync.Worker` is safe against a second sync only within
  one process (`sync.go:119-130`). Routing every sync through the server avoids
  two processes writing the same `.part` file (01 §10.6).
- **Asynchronous sync.** `POST /v1/sync` returns a job id immediately;
  `/v1/events` gives live per-file progress.
- **No adb on the shell’s critical path.** A long pull runs in the server, not
  in a process the shell waits on.

Quickshell has no `HttpClient` type (the `Io` module ships `Process`, `Socket`,
`FileView`, `StdioCollector`, `SplitParser`), so `curl` is the pragmatic client.
`curl` is at `/usr/bin/curl` on Omarchy.

Consequences and handling:

- The service is a **prerequisite**. The bar shows an “off” state when
  `/healthz` fails, and the panel offers **Start service**
  (`systemctl --user start e1ctl`) and **Retry**.
- Every request is loopback, fixed-URL, with `--noproxy '*'` so a proxy
  environment variable cannot redirect it.
- Every request carries `--max-time`; reads 6 s, sync start 10 s, SSE 3600 s.
- A `502` from `/v1/status` or `/v1/recordings` means “no pen attached”, not a
  service failure. A connection error means “service down”.

A CLI fallback (`e1ctl status --json`, `e1ctl list --json`, `e1ctl programs
list --json`) is possible for read-only data and is noted as phase 5 in §14; it
is deliberately not the default because of the concurrency rule above.

## 4. Files

```
~/.config/omarchy/plugins/taweili.e1ctl/
  manifest.json
  BarWidget.qml          # bar icon, state machine, refresh timer, IPC
  Panel.qml              # the popup: status, sync, recordings, programs
  Api.js                 # curl command builders + safe JSON/HTTP parsing
  Model.js               # pure helpers: state→colour/label, formatting, filters
  i18n/en.json
  i18n/zh-CN.json
  README.md
  tests/
    fixture-server.py    # canned /v1/* responses
    model.test.mjs       # node --test for Model.js / Api.js parsing
```

`BarWidget.qml` and `Panel.qml` are thin: all parsing, formatting and state
mapping live in `Api.js` and `Model.js` so they can be unit-tested under Node
without QML. This mirrors `sunny0826.quick-fcitx` (`Model.js` + a control
script) and `omarchy.monitor` (`Model.js`).

No symlinks anywhere in the folder (the validator rejects them).

## 5. manifest.json

```json
{
  "schemaVersion": 1,
  "id": "taweili.e1ctl",
  "name": "E1 Recorder",
  "version": "0.1.0",
  "author": "taweili",
  "license": "GPL-3.0-or-later",
  "description": "Sogou E1 recorder status and sync: battery, clock, programs and recordings, driven by e1ctl.",
  "kinds": ["bar-widget"],
  "entryPoints": { "barWidget": "BarWidget.qml" },
  "barWidget": {
    "displayName": "E1 Recorder",
    "description": "Pen battery, clock, program health and one-click sync; browse and copy recordings.",
    "category": "Hardware",
    "aliases": ["e1", "e1ctl", "sogou", "recorder"],
    "allowMultiple": false,
    "defaultSection": "right",
    "defaults": {
      "server": "http://127.0.0.1:8787",
      "device": "",
      "refreshIntervalSec": 60,
      "minDurationSec": 10,
      "notifyOnSync": true,
      "icon": "󰍉",
      "showBattery": true,
      "audioDir": "~/Music/E1录音"
    },
    "schema": [
      { "key": "server", "type": "string", "label": "e1ctl API", "defaultValue": "http://127.0.0.1:8787" },
      { "key": "device", "type": "string", "label": "Device serial", "defaultValue": "", "description": "Empty = the first E1 found." },
      { "key": "refreshIntervalSec", "type": "integer", "label": "Refresh interval (seconds)", "min": 15, "max": 3600, "step": 15, "defaultValue": 60 },
      { "key": "minDurationSec", "type": "integer", "label": "Minimum recording (seconds)", "min": 0, "max": 3600, "step": 5, "defaultValue": 10 },
      { "key": "notifyOnSync", "type": "boolean", "label": "Notify when a sync finishes", "defaultValue": true },
      { "key": "icon", "type": "string", "label": "Bar glyph", "defaultValue": "󰍉" },
      { "key": "showBattery", "type": "boolean", "label": "Show battery in the bar", "defaultValue": true },
      { "key": "audioDir", "type": "path", "label": "Audio folder", "defaultValue": "~/Music/E1录音" }
    ]
  }
}
```

Per-widget overrides are read from the widget’s `shell.json` entry through
`BarWidget.setting(name, fallback)` (`qs.Ui/BarWidget.qml`), which is what
`omarchy bar set taweili.e1ctl <key> <value>` writes.

## 6. Components

### 6.1 BarWidget.qml

Owns the state machine, the refresh timer and the IPC target. It is a
`BarWidget` with a `Loader` for `Panel.qml`, exactly like
`sunny0826.quick-fcitx/BarWidget.qml` and `omarchy.weather/BarWidget.qml`.

State:

```
starting → offline → no-device → ready → syncing
                 ↘ attention (ready + clock estimated | program outdated |
                             free < 1 GB | last job failed)
```

- `Process statusProc`: `curl -sS --max-time 6 --noproxy '*' -w '\n%{http_code}' <server>/v1/status[?device=]`.
  - connection error / non-2xx before the body → `offline`.
  - `502` → `no-device` (the API is up; no pen).
  - `200` → parse `e1.Status`; `syncing` if a job is running, else `attention`
    or `ready`.
- A 1 s `Timer` while `syncing` polls `/v1/jobs/<id>`.
- `refreshTimer`: every `refreshIntervalSec`, skipped while the panel is open
  (the panel refreshes itself) and while a refresh is already running; a
  pending flag coalesces overlapping requests.
- `WidgetButton` shows `icon` (or the battery percentage when `showBattery`),
  coloured `foreground` / `urgent` / a dimmed tone by state. Tooltip is a
  multi-line plain-text summary.
- Left click toggles the panel; middle click refreshes; right click sends a
  notification with the same summary (the weather widget’s pattern).
- `IpcHandler { target: "taweili.e1ctl" }` exposes `refresh`, `open`, `close`,
  `toggle`, `sync`, `status` so a keybind or `omarchy-shell shell summon` can
  drive it.

### 6.2 Panel.qml

A `Panel` + `KeyboardPanel` anchored to the bar button. Content is built once
and grows toward late data (`contentHeight` + `heightLive`), using
`Style.duration`/`Style.easeOut` for any custom animation (Omarchy plugin rules:
≤300 ms, exits shorter, never scale from 0).

Sections, top to bottom:

1. **Hero** — device name + SN; large battery % with a charging marker; free
   space; clock chip (`synced` / `rtc_ok` / `estimated` / `unknown`); firmware;
   WiFi SSID. Program chips for `clock`, `uploader`, `hook` coloured
   `current` / `outdated` / `missing`, with a running dot. Last sync and
   recording count.
2. **Sync** — primary **Sync now**, a **Dry run** toggle, a min-duration
   stepper, and a progress area (bar, `copying <file> (i/N)`, elapsed). A
   **Cancel** button appears while a job runs (see §15.2). Below: the last
   result (`copied N, skipped M, failed K` + failed files) and the last five
   jobs with state and time.
3. **Recordings** — `FilterInput` plus state filter chips
   (all / copied / on-pen / recording / too-short / failed). Rows show title,
   created (relative, with absolute in the tooltip), duration, state chip and a
   truncated local path. Row actions: **Play** (local file → `xdg-open`;
   disabled otherwise), **Copy** (see §15.1), **Reveal** (open the containing
   folder). Capped at 50 rows with a “show more”.
4. **Programs** — for each kind: state, running, version; **Install/Update**,
   **Start**, **Uninstall**. The uploader row shows a hint that credentials
   come from `E1CTL_OSS_FILE` and that e1ctl refuses to write a half-configured
   uploader.
5. **Service** — when `offline`: **Start service** (`systemctl --user start
   e1ctl`) and **Retry**. When the service is up but no pen: the advice from
   `e1ctl`’s `NotConnectedAdvice` (cable, developer menu, udev rule), shown as
   plain text.

Every text element that can receive device- or API-supplied strings sets
`textFormat: Text.PlainText` (Omarchy plugin safety rule).

### 6.3 Api.js

Pure functions, no QML imports:

```js
export function curlBase(settings) {
  return ["curl", "-sS", "--noproxy", "*", "--max-time", "6",
          "-w", "\n%{http_code}", settings.server]
}
export function get(settings, path) { return [...curlBase(settings), settings.server + path] }
export function post(settings, path, body) {
  return [...curlBase(settings), "-X", "POST", "-H", "Content-Type: application/json",
          "-d", JSON.stringify(body), settings.server + path]
}
export function splitResponse(text) { /* → {code, body} from the trailing %{http_code} line */ }
export function parseJson(body) { /* null on failure, never throws */ }
```

All paths are built from a fixed base plus constants; the only variable is the
`device` serial, which is validated against `^[A-Za-z0-9._:-]+$` and ignored
if it does not match. No device string is ever interpolated into a shell
command — `Process.command` is an argv array, so adb/curl receive it as one
argument.

### 6.4 Model.js

Pure helpers, unit-tested:

- `stateOf(status, jobs)` → `starting|offline|no-device|ready|syncing|attention`.
- `attentionReasons(status, lastJob)` → array of reason keys (`clock`,
  `programs`, `freeSpace`, `lastJobFailed`).
- `formatDuration(sec)`, `formatBytes(n)`, `formatClock(iso)`,
  `relativeTime(iso)` (uses `Commons.I18n.formatLocale` in QML; a plain
  `Date` fallback in tests).
- `programLabel(state)`, `stateColor(state)` → theme colour names.
- `filterRecordings(rows, {query, state})`, `sortRecordings(rows)`.
- `validateSerial(s)`, `oneLine(s)` (collapse newlines for tooltips).

## 7. Data flow

```
BarWidget                         Panel
  refreshTimer ──► statusProc ──► status ──► bar state + panel hero
  panel open ─────────────────────► fetch recordings / programs / jobs
  Sync now ───────────────────────► POST /v1/sync → job id
                                       │
                                       ├─► SSE: curl -sN /v1/events (SplitParser)
                                       │     data: {kind:"copying",fields:{file,done,total}}
                                       └─► 1 s Timer: GET /v1/jobs/<id>
                                             state done|failed → stop, refresh, notify
```

- One `Process` per request; `running` guards plus a `pending` flag prevent
  overlap (the fcitx widget’s `refreshPending` pattern).
- The SSE process is started on demand and stopped when the job ends or the
  panel closes. `SplitParser` handles `data: ` lines and ignores `: keepalive`.
- JSON parsing is total: a malformed body yields `null` and the panel shows a
  stale-data notice rather than throwing.
- After a job ends: refresh status/recordings, then `omarchy-notification-send`
  if `notifyOnSync` and the result was not “nothing to do”.

## 8. UI spec (concrete)

**Bar icon states**

| State | Glyph | Colour | Tooltip |
|---|---|---|---|
| starting | `󰍉` | dim | “Checking the E1…” |
| offline | `󰍉` | dim | “e1ctl service is off — click to start it” |
| no-device | `󰍉` | dim | “No pen connected — plug in the USB cable” |
| ready | battery % (or `󰍉`) | foreground | device, battery, clock, last sync |
| syncing | animated spinner + `i/N` | accent | “Copying a.wav (2/5)…” |
| attention | `󰍉` | urgent | ready tooltip + reason lines |

The glyph is a Nerd Font microphone; if `showBattery` is on, the bar shows the
percentage as text instead (like `omarchy.battery`). The spinner uses
`RotationAnimator` on a `Style.duration` interval, or a `BusyIndicator` from
`qs.Ui`; linear motion only.

**Panel** — width `Style.space(380–420)`, scrollable `PanelKeyCatcher` with
keyboard navigation (up/down rows, Enter activates, Esc closes). Sections as in
§6.2. Empty states: “No recordings on the pen.”, “No pen connected.”.

**Notifications** — `omarchy-notification-send "<title>" "<body>"` on sync
completion (title “E1 sync”, body `copied 3, skipped 2`), and on failure.

## 9. Settings

Read from the widget’s `shell.json` entry via `setting()`; the manifest
`schema` (§5) lets the Omarchy settings panel render them and
`omarchy bar set taweili.e1ctl <key> <value>` write them. Defaults are safe for a
first run: loopback API, 60 s refresh, 10 s minimum, notifications on.

`device` is the adb serial; empty means the first E1 found, matching e1ctl.
`audioDir` is used only for **Reveal** (`xdg-open`), never for writes.

## 10. IPC and keybinds

`IpcHandler` on target `taweili.e1ctl`:

```qml
function refresh() {}
function open() {}
function close() {}
function toggle() {}
function sync() {}
function status() { return JSON.stringify(root.state) }
```

A keybind can summon the panel with
`omarchy-shell shell summon taweili.e1ctl` (the shell routes `open`/`close`/
`toggle` through the panel controller; see `omarchy.weather/BarWidget.qml`’s
`openFromHotkey` shape). Suggested bind: `SUPER + CTRL + E` → toggle, plus
`SUPER + CTRL + SHIFT + E` → sync now. The bind is installed with
`omarchy hook install` or a `~/.config/hypr/bindings.lua` entry, not by the
plugin itself.

## 11. Safety

- **Untrusted text.** Everything from `/v1/*` is treated as untrusted: set
  `textFormat: Text.PlainText`, cap string lengths (title 120 chars, path 200,
  tooltip 500) and collection sizes (50 rows, 20 jobs) before display.
- **No shell interpolation.** `Process.command` is an argv array; device
  serials are validated; no `Quickshell.exec` with concatenated strings.
- **Loopback only.** `curl --noproxy '*'`, fixed `server` setting, `--max-time`
  on every call. If `server` is ever non-loopback, the plugin warns and
  requires the e1ctl token to be configured; it never sends a token to a
  non-loopback host without TLS.
- **Least privilege.** The plugin runs as the user inside `omarchy-shell`; it
  never invokes `sudo`/`pkexec`. Starting the service is a `systemctl --user`
  call, which needs no privilege.
- **Resource bounds.** One in-flight request per kind; timers stopped when the
  panel closes; SSE process killed on close; no polling faster than 15 s.
- **No writes.** The plugin never writes to the audio dir or the store; it only
  asks e1ctl to.

## 12. Setup (documented in the plugin README)

1. `sudo pacman -S android-tools` and install e1ctl (`make install`, or an AUR
   package once published).
2. Install the udev rule and reload it; put the user in `adbusers`
   (`sudo usermod -aG adbusers $USER`, re-login).
3. Enable the service: `systemctl --user enable --now e1ctl`. **Also fix the
   unit’s store path** (01 §9): either add
   `Environment=E1CTL_STORE_PATH=%h/.local/state/e1ctl/e1.db` or
   `ReadWritePaths=%h/.local/share/e1ctl`, or `e1ctl serve` will fail to open
   its store under `ProtectHome=read-only`.
4. Enable adb on the pen and unlock it once to accept the host key.
5. Install the plugin: copy the folder to `~/.config/omarchy/plugins/taweili.e1ctl/`
   (or `omarchy plugin add <git-url>`), then
   `omarchy bar put taweili.e1ctl --section right` (or add
   `{"id": "taweili.e1ctl"}` to `bar.layout.right` in `~/.config/omarchy/shell.json`).
   Saving a file under `~/.config/omarchy/plugins/` hot-reloads the plugin.
6. `omarchy plugin validate ~/.config/omarchy/plugins/taweili.e1ctl`.

## 13. Testing

- **JS units** (`node --test tests/`): `Model.js` state/attention/format/filter
  logic; `Api.js` command building, `splitResponse`, `parseJson`, serial
  validation. Include a markup-shaped title (`<img src=…>`) and assert it is
  passed through unchanged for the QML layer to render as plain text.
- **Fixture server** (`tests/fixture-server.py`): canned `/healthz`,
  `/v1/status`, `/v1/recordings`, `/v1/programs`, `/v1/jobs`, `/v1/sync`,
  `/v1/events`. Run the plugin’s `Api.js` against it; assert a `502` maps to
  `no-device`, a connection refusal to `offline`, and a `copying` event updates
  progress.
- **QML lint**: `qmllint BarWidget.qml Panel.qml` (Qt 6) and
  `omarchy plugin validate <folder>`.
- **Hot reload**: `omarchy-shell shell rescanPlugins` after edits; watch the
  shell log for warnings.
- **Manual matrix**: service stopped; service up, no pen; pen attached idle;
  sync running; sync failed; clock estimated; program outdated; free space low.
- **Golden**: a screenshot of the panel in each state.

## 14. Milestones

| # | Milestone | Acceptance |
|---|---|---|
| 1 | Manifest + bar icon + `offline`/`no-device`/`ready` | Icon and tooltip reflect the real state with the service stopped and the pen unplugged |
| 2 | Panel hero + programs + recordings list | Data matches `e1ctl status --json` / `e1ctl list --json` on the same pen |
| 3 | Sync now + dry run + progress + notification | A sync copies exactly what `e1ctl sync` would; progress reaches `i/N`; a completion notification arrives |
| 4 | Settings + i18n + keybind + keyboard | `omarchy bar set` works; en/zh-CN switch live; the keybind summons the panel |
| 5 | Optional CLI read-only fallback + publish | Reads work with the service stopped; `omarchy plugin validate` passes; AUR/omarchy plugin listing |

## 15. e1ctl changes this design would like

Small, additive, and each one unlocks a UI affordance:

1. **`POST /v1/recordings/{id}/pull`** (async job) — a per-recording Copy button.
   Without it the plugin must shell out to `e1ctl pull`, which reintroduces a
   second sync owner (01 §10.1).
2. **`POST /v1/jobs/<id>/cancel`** — a Cancel button. Needs a cancel context in
   `sync.Worker.Run`; the worker already cleans up `.part` on cancellation.
3. **Progress on `/v1/jobs`** — a `progress` field (`{file, done, total}`) so a
   UI can poll instead of holding an SSE connection (01 §10.3).
4. **JSON tags on `store.Job` / `store.Recording`** — makes `/v1/jobs` and
   `/v1/recordings/{id}` consistent with the rest of the API (01 §10.4).
5. **Unit sandbox fix** — `E1CTL_STORE_PATH` or `ReadWritePaths` for
   `~/.local/share/e1ctl` (01 §9). This one is a bug, not a feature.

Until 1–3 land, the plugin can still ship: Copy falls back to `e1ctl pull`,
Cancel is hidden with a tooltip explaining why, and progress uses SSE.
