# 01 — The e1ctl surface

What a client (a shell plugin, a sync daemon, a web UI) can drive, with the
exact commands, routes and data shapes. Behaviour details live in the README;
this note is the interface reference and the integration map.

## 1. Device model

| | |
|---|---|
| Model | Sogou E1 AI Recorder (`搜狗 E1 录音笔`), Rockchip **RK3308** |
| Link | USB 2.0, **adb** (Android debug bridge), vendor `0x2207` |
| USB ids | `2207:0001` adb off (MTP only), `2207:0011` adb on (MTP + ADB) |
| Database | `/userdata/databases/E1-DATA.db` (journal mode `delete`) |
| Audio | `/mnt/sdcard/...` 16 kHz mono 16-bit WAV; `_denoise.mp3` beside it |
| Host package | Arch/Omarchy: `sudo pacman -S android-tools` |

Detection is `adb devices -l`, then one probe shell per serial; a serial is
accepted only if the probe contains `RK3308` and `HAS_DB`
(`internal/e1/detect.go:19-26`, `internal/e1/detect.go:97-105`). Everything is
done as a normal adb shell user; no rooting is assumed.

## 2. Host layout and configuration

| Path | Purpose |
|---|---|
| `~/.config/e1ctl/config.yaml` | config (optional; defaults work) |
| `~/.local/share/e1ctl/e1.db` | SQLite state (devices, recordings, jobs, sets) |
| `~/Music/E1录音/搜狗E1/yyyy-MM/` | copied audio (`0755`) |
| `/usr/bin/e1ctl` | installed by `make install` (`Makefile:50-54`) |
| `/usr/lib/systemd/user/e1ctl.service` | user unit (`systemd/e1ctl.service`) |
| `/usr/lib/udev/rules.d/99-e1-adb.rules` | USB rule, group `adbusers` |

Defaults (`internal/config/config.go:66-82`): `adb_path=adb`, `device_name=搜狗E1`,
`min_duration_sec=10`, `sync_on_start=true`, `timezone=Asia/Shanghai`,
`db_mode=pull`, `server.addr=127.0.0.1:8787`, `server.request_timeout=30s`,
`mdns.enabled=false`, `mdns.service=_e1ctl._tcp`, `mdns.domain=local.`,
`pull_timeout=1800s`, `adb_timeout=120s`. Every key has an `E1CTL_*` override
(`config.go:138-169`). Secrets (OSS credentials) come from the environment or a
`0600` file, never from YAML or logs.

## 3. CLI

Tree built in `internal/cli/root.go:37-44`. Global flags: `--json`,
`--config PATH`. Exit codes: `0` ok, `1` operational, `2` usage
(`root.go:49-74`).

```
e1ctl detect                     # internal/cli/detect.go:12
e1ctl status                     # internal/cli/detect.go:51  (printStatus helpers.go:34)
e1ctl list [--json] [--since …] [--limit N] [--device S]   # internal/cli/list.go:25
e1ctl sync [--min-duration N] [--dry-run] [--quiet] [--device S]  # internal/cli/sync.go:16
e1ctl pull <id> [--output DIR] [--as-device NAME] [--device S]    # internal/cli/pull.go:17
e1ctl programs list|install|uninstall|start <clock|uploader|hook> # internal/cli/programs.go
e1ctl serve [--addr 127.0.0.1:8787]                            # internal/cli/serve.go:13
e1ctl discover [--service …] [--domain …] [--interface IF] [--timeout 5s]
                                 # internal/cli/discover.go
e1ctl version                    # 0.2.0 (internal/version/version.go)
```

`e1ctl list --json` rows are the pen's `e1.Recording` plus `state`, `localPath`
and a display `duration` (`list.go:16-23`). `state` is one of `copied`,
`failed`, `recording`, `too-short`, `on-pen` (`list.go:98-112`).

`e1ctl sync` prints progress lines (`sync.go:73-93`) and a summary
(`sync.go:95-120`); with `--json` it prints only the `Summary`.

`e1ctl pull <id>` resolves an id, a wav path, or a base file name, copies one
recording, and records it as handled so a later sync does not re-copy it
(`pull.go:90-110`, `pull.go:62-73`).

`e1ctl discover` browses DNS-SD for an e1ctl service (default `_e1ctl._tcp`)
and prints a table or `--json`; it loads only the config file, so it needs no
store and no adb (`discover.go`). With `mdns.enabled: true`, a token and a
non-loopback bind, `e1ctl serve` advertises the same service.

## 4. HTTP API

Routes (`internal/server/server.go:53-70`), Go 1.22 pattern routing:

```
GET  /healthz
GET  /v1/devices
GET  /v1/status[?device=SERIAL]
GET  /v1/recordings?since=<RFC3339>&limit=N[&device=SERIAL]
GET  /v1/recordings/{id}
GET  /v1/recordings/{id}/audio        # streamed, Content-Disposition
POST /v1/sync                          # {"min_duration_sec":10,"dry_run":false,"device":""}
GET  /v1/jobs[/<id>]
GET  /v1/programs[?device=SERIAL]
POST /v1/programs/{kind}/install       # kind: clock | uploader | hook
POST /v1/programs/{kind}/start         # kind: clock | uploader
DELETE /v1/programs/{kind}             # kind: clock | uploader | hook
GET  /v1/events                        # SSE: sync progress
```

Behaviour:

- **Auth** (`server.go:94-116`): no token → loopback only, non-loopback refused
  with `403`; a token is required for a non-loopback bind (`server.go:175-183`)
  and sent as `Authorization: Bearer`. A loopback client needs no token.
- **Errors**: device problems are `502`, usage `400`, missing `404`,
  unauthorised `401`. Body is `{"error":"…"}`.
- **`POST /v1/sync` is asynchronous** (`server.go:350-388`): it returns
  `{"job":"sync-<ns>","state":"running"}` immediately and runs the worker in a
  goroutine. Progress is only available from `/v1/events` (SSE) or the job row.
- **`/v1/events`** (`server.go:538-569`) is a fan-out hub (`server.go:493-536`)
  fed by `AttachSink`; it emits `data: <Event JSON>\n\n` and a `: keepalive`
  comment every 25 s. A slow subscriber is dropped, not stalled.
- **`/v1/recordings`** (`server.go:261-305`) joins the pen's list with the local
  store and returns `e1.Recording` + `state` + `localPath`.
- **`/v1/recordings/{id}`** (`server.go:307-331`) prefers the **local store**
  row, so its shape is `store.Recording` (see §5).
- **`/v1/recordings/{id}/audio`** (`server.go:333-348`) streams a file that is
  already local; `404` if it was not copied.

## 5. JSON shapes

From the Go structs (`internal/e1/types.go`, `internal/sync/sync.go`,
`internal/store/store.go`).

`GET /v1/devices` → `e1.Device` (`types.go:24-38`):

```json
{
  "serial": "1-8", "sn": "…", "model": "…RK3308…",
  "clock": "synced",              // synced | rtc_ok | estimated | unknown
  "battery": 87, "charging": true,
  "freeBytes": 1234567890,        // null when unreadable
  "firmware": "…", "ssid": "…", "bssid": "aa:bb:cc:dd:ee:ff",
  "uploaderInstalled": true, "uploaderRunning": false,
  "lastSeen": "2026-11-29T10:00:00Z"
}
```

`GET /v1/recordings` → array of `e1.Recording` + `state` + `localPath`
(`types.go:41-53`, `server.go:282-304`):

```json
{
  "recordId": 12, "id": "e1:<sn>:/mnt/sdcard/….wav",
  "type": "会议", "title": "…", "created": "2026-11-29T10:00:00+08:00",
  "durationSec": 123, "marks": [10, 20],
  "wavPath": "/mnt/sdcard/….wav", "mp3Path": "/mnt/sdcard/…_denoise.mp3",
  "bssids": ["aa:bb:…"], "timeUncertain": false,
  "state": "on-pen", "localPath": "~/Music/E1录音/搜狗E1/2026-11/….wav"
}
```

`GET /v1/programs` → `e1.Programs` (`types.go:66-73`):

```json
{"clock":"current","clockRunning":true,"uploader":"missing",
 "uploaderRunning":false,"uploaderVersion":"","hook":"current"}
```

`GET /v1/status` → `e1.Status` (`types.go:88-93`): `{device, programs,
recordingCount, lastSync}`; `lastSync` is `null` before the first sync.

`POST /v1/sync` → `{"job":"sync-…","state":"running"}`. `GET /v1/jobs[/<id>]` →
`store.Job` (`store.go:60-67`):

```json
{"ID":"sync-…","State":"running","Error":"","Created":"…","Updated":"…","Finished":null}
```

**Note the capitalised keys.** `store.Job` and `store.Recording` carry no JSON
tags, so `/v1/jobs` and a store-hit `/v1/recordings/{id}` marshal with `ID`,
`State`, `WavPath`, … unlike every other route. `/v1/recordings/{id}` therefore
has two possible shapes depending on whether the recording is already local.
A client should prefer `/v1/recordings` and tolerate both.

`GET /v1/events` → `sync.Event` (`sync.go:32-37`):

```json
{"time":"…","kind":"copying","device":"1-8","fields":{"file":"a.wav","done":0,"total":3}}
```

Kinds: `detecting`, `listing`, `copying`, `done`, `failed`, `skipped`
(`sync.go:22-29`). `done` carries a full `Summary` in `fields.summary`.

`Summary` (`sync.go:64-73`): `{added, copied, skipped[], failed[], before,
stillRecording, tooShort, plan[]}`.

## 6. Sync semantics (what the API inherits)

From `internal/sync/sync.go:118-313`:

1. Pick the device, upsert it, list recordings. When `Options.SyncClock`, the
   pen's clock is compared with the host first (`sync.go` → `e1.SyncClock`).
2. **First sight** (`sync.go:168-181`): everything already on the pen the first
   time a serial is seen is added to the `before` set and never auto-copied.
3. Plan (`sync.go:187-247`): skip already-handled, `before`, `duration <= 0`
   (still recording), `< min_duration`; skip files modified < 60 s ago; copy
   oldest first.
4. Copy (`sync.go:249-309`): `.part` then rename; record `handled`; a failure
   marks the recording `failed` and continues. If the uploader is installed,
   copied paths are appended to the pen’s `uploaded` list (`sync.go:303-309`).
5. Time uncertainty: zero/pre-2024 `created`, `clock == estimated`, or a newly
   seen recording older than the previous newest (`sync.go:267-273`).
6. One sync at a time **per process** (`sync.go:119-130`); a second call in the
   same process returns an error.

## 7. State

SQLite at `~/.local/share/e1ctl/e1.db`, WAL, pure-Go driver. Schema
`store.go:80-110`: `devices`, `recordings`, `jobs`, `sets(serial, kind, key)`
with `kind ∈ {handled, before, clock_off}`, and `meta`. Re-running after a crash
does not duplicate or re-copy.

## 8. Pen-side programs

`internal/e1/programs.go`, reported by `e1ctl programs list` and `/v1/programs`.
`clock` (`e1sync.sh` + boot hook) and `hook` (`auto_reboot.sh`) are compared by
MD5; `uploader` (`e1wifi-arm64`) by the version in its log. Install writes only
under `/userdata` plus the vendor hook path. The uploader refuses to write a
`config.json` without credentials.

## 8a. Host clock sync

`internal/e1/clock.go`. `SyncClock` reads `date +%s` on the pen; if the drift
from the host is over `clock_max_drift` (default `1m`) or the pen reports
`estimated`, it runs `date -s @<epoch>; hwclock -w -u` (RTC is UTC) and, when
`e1sync.sh` is installed, writes `clock_status=rtc_ok` and `last_good` so the
helper stops reporting `estimated`. Called from `e1.PickWith` (CLI `pickDevice`,
server `pick`) and from the sync worker, which also emits a `clock` event.
`detect`/`/v1/devices` stay read-only.

## 9. Packaging

`make install` (`Makefile:50-54`) installs the binary, the user unit, the udev
rule and the example config. The unit (`systemd/e1ctl.service`) runs
`/usr/bin/e1ctl serve` as `%U` with `ProtectSystem=strict`,
`ProtectHome=read-only`, `ReadWritePaths=%h/Music`, `Restart=on-failure`.

**Verified problem:** the unit’s sandbox does not cover the default store path.
`StateDirectory=e1ctl` resolves to `~/.local/state/e1ctl` for a user unit, while
`e1ctl` defaults to `~/.local/share/e1ctl/e1.db`. A transient unit with the same
sandbox confirms `~/.local/share/e1ctl` is a read-only filesystem and
`~/.local/state/e1ctl` is writable. `e1ctl serve` under the shipped unit will
therefore fail to open its store. Fix by setting
`Environment=E1CTL_STORE_PATH=%h/.local/state/e1ctl/e1.db` (or adding
`ReadWritePaths=%h/.local/share/e1ctl`) in the unit. The default audio dir is
under `%h/Music`, so copies are unaffected.

## 10. Gaps a UI client hits

1. **No HTTP “copy one recording”.** `/v1/sync` copies everything new;
   `/v1/recordings/{id}/audio` only streams an already-local file. A per-item
   Copy button needs the CLI (`e1ctl pull <id>`) or a new route such as
   `POST /v1/recordings/{id}/pull` (as a job).
2. **No HTTP cancel.** A job runs until it finishes or the server stops. A UI
   Cancel button needs `POST /v1/jobs/<id>/cancel` (or `DELETE /v1/jobs/<id>`)
   and a cancel context in `sync.Worker.Run`.
3. **`/v1/jobs` carries no progress.** Only state/error/timestamps. Live
   per-file progress requires the `/v1/events` SSE stream. Adding a `progress`
   field to `store.Job` would let a UI poll instead.
4. **Inconsistent JSON key case** (§5): `/v1/jobs` and store-backed
   `/v1/recordings/{id}` use capitalised keys.
5. **HTTP requires the server.** `/v1/status` and `/v1/recordings` return `502`
   when no pen is attached, and every route fails to connect when `e1ctl serve`
   is not running (`/healthz` and `/v1/jobs` excepted). A client must
   distinguish “service down” from “pen not connected”.
6. **One sync per process, but not across processes.** The per-process mutex
   does not stop a CLI `e1ctl sync` and a server `POST /v1/sync` from pulling
   the same file into the same `.part` path at once. All syncs should go
   through one front end; the HTTP server is the natural single owner.
7. **`sync_on_start` is on by default**, so a running server may already be
   syncing when the UI asks. The UI should read `/v1/jobs` before starting
   another sync.
8. **No mic, recording or button control.** The API is sync-only; driving the
   pen's microphone, recorder or physical keys requires a pen-side daemon using
   ALSA and evdev. See
   [10-pen-side-app-apis.md](10-pen-side-app-apis.md).
