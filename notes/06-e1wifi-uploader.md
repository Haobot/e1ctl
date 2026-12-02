# 06 — The e1wifi uploader

A deep dive on the pen-side Wi-Fi uploader that e1ctl bundles. Note 03 covers
the Wi-Fi link and the mailbox protocol from the host’s point of view; this
note is the uploader itself: what it does on the pen, in what order, and why.
Facts come from reading upstream `yinloo/pen/e1wifi/main.go` (version 1.2.2) on
2026-11-30, from running its tests, from the binary embedded in this repository,
and from a live check of the attached pen.

**Status on this unit (2026-11-30): not installed.** `./e1ctl programs list`
reports `clock missing`, `uploader missing`, `hook missing`;
`/userdata/e1wifi` does not exist and no `e1wifi` process is running. Installing
it needs OSS credentials (§9). Everything below is therefore source-verified
rather than observed end-to-end on this device.

## 1. High-level overview: local vs remote

e1wifi is a resident daemon with two separate planes: everything it learns
comes from the pen itself, and everything it sends goes out as HTTPS PUTs to
one Aliyun OSS bucket. It never listens for inbound connections, and it never
downloads, lists or deletes remote objects.

**Local operations (no network).**

| Area | What happens | Detail |
|---|---|---|
| Identity/config | reads `config.json`; serial from `/proc/cmdline` | §3 |
| Sensing | `wpa_cli status`, battery sysfs, backlight, free space, clock/firmware files | §4, §5, §8 |
| Discovery | read-only `sqlite3` query of `E1-DATA.db` | §5 |
| Filtering | uploaded list, duration, mtime, low battery, active recording | §5 |
| Media access | opens `.wav`/`.mp3` under `/mnt/sdcard` | §5, §6 |
| Bookkeeping | appends `state/uploaded` and `log` | §6, §9 |
| Scheduling | wake/screen/online heuristics decide when to scan or beat | §4 |
| Lifecycle | pid file, signals, no config reload | §3 |

**Remote interactions (HTTPS PUT only).**

| Interaction | Object / purpose |
|---|---|
| Heartbeat | `pen/<SN>/status.json`, every `heartbeatSec` and on state changes |
| Recording | `audio.wav`, optional `listen.mp3`, then `meta.json` last as the completion marker |
| Signing | OSS V1 HMAC-SHA1 per request, with clock skew learned from response `Date` |
| Failure handling | 3 attempts with backoff, 90 s stall watchdog, system CA store |

```
 PEN (local)                                      REMOTE (Aliyun OSS)
 ┌───────────────────────────────────────────┐     ┌──────────────────────────────┐
 │ E1-DATA.db ──sqlite3──┐                    │     │ pen/<SN>/status.json         │
 │ /mnt/sdcard wav/mp3   │                    │     │ pen/<SN>/rec/<name>/audio.wav│
 │ battery / backlight   ├── select + filter  ├────►│ pen/<SN>/rec/<name>/listen.mp3
 │ wpa_cli status        │   (local rules)    │ HTTPS│ pen/<SN>/rec/<name>/meta.json│
 │ screen / wake timers  │                    │ PUT  └──────────────────────────────┘
 │ state/uploaded, log ◄─┘                    │
 └───────────────────────────────────────────┘
```

Boundary: credentials live only in local `config.json` (0600) and the key is
upload-only; all traffic is outbound HTTPS; the host polls `status.json`,
consumes complete recordings and deletes the mailbox objects (note 03 §4).

## 2. Shape and layout

`internal/assets/e1wifi-arm64` is a stripped, statically linked Go binary for
`linux/arm64`, built with `CGO_ENABLED=0` by go1.27.4 (build info read back out
of the file). It embeds no credentials and has no runtime dependency beyond the
pen’s kernel, libc and filesystem. `internal/assets/assets.go:18` pins
`UploaderVersion = "1.2.2"`.

On the pen, everything lives under `/userdata/e1wifi`:

| Path | Purpose |
|---|---|
| `e1wifi` | the program |
| `config.json` | endpoint, bucket, upload-only AccessKey; written 0600 by e1ctl |
| `state/uploaded` | one wav path per line: already uploaded, never retry |
| `log` | plain-text log, truncated to 0 when it exceeds 256 KB |

The program is started two ways: by the boot hook
(`/userdata/cfg/rockchip_test/auto_reboot.sh`, see `internal/assets/auto_reboot.sh`)
and by `e1ctl programs install uploader` / `start uploader`. Both use
`setsid … </dev/null >… 2>&1 &`, so it survives the adb shell exiting.

## 3. Configuration and startup

`config.json` keys:

| Key | Required | Default if `<= 0` | Meaning |
|---|---|---|---|
| `endpoint` | no | — | OSS endpoint host, e.g. `oss-cn-hangzhou.aliyuncs.com` |
| `bucket` | **yes** | — | target bucket |
| `keyId` | **yes** | — | upload-only AccessKey id |
| `keySecret` | no | — | AccessKey secret used for signing |
| `minDurationSec` | no | none in code (e1ctl writes `10`) | shorter recordings are skipped |
| `intervalSec` | no | `60` | scan interval |
| `heartbeatSec` | no | `120` | heartbeat period |

The program itself only rejects a missing `bucket` or `keyId`; an empty
`endpoint` or `keySecret` passes startup but makes requests fail.

Startup sequence: create `state/`, open `log` append, enforce one instance,
read `config.json`, exit if it is missing, unparseable, or lacks bucket/key ID.
The serial comes from `androidboot.serialno=` in `/proc/cmdline`. It logs
`e1wifi <version> started, sn=<sn> bucket=<bucket>` — the exact line e1ctl’s
`ProgramsOf` greps for the version (`internal/e1/programs.go:39-43`).

Single instance uses `/tmp/e1wifi.pid` (tmpfs, cleared every boot) plus a check
that the pid’s `/proc/<pid>/cmdline` contains `e1wifi`. SIGTERM/SIGINT are
caught and logged as `stopped`.

Test-only environment overrides: `E1WIFI_HOME`, `E1WIFI_DB`, `E1WIFI_ROOT`,
`E1WIFI_SN`, `E1WIFI_SQLITE`, `E1WIFI_PIDFILE`, `E1WIFI_FORCE_ONLINE`,
`E1WIFI_ONCE`. They are how the upstream tests exercise the code; a production
install should leave them unset.

## 4. Main loop

A 5-second tick does cheap checks; uploads happen on their own cadence.

- **Online**: run `wpa_cli status` and look for `wpa_state=COMPLETED`. If
  `wpa_cli` cannot be executed at all, assume online and let the request fail.
- **Wake detection**: compare the wall clock with Go’s monotonic clock. A gap
  larger than 20 s (either direction) means the pen suspended to RAM and just
  woke; the loop closes idle HTTP connections, sets an urgent flag, and scans
  right away. This is why a background helper appears to “notice wake-up”.
- **Screen state**: read backlight `bl_power`/`brightness` (fallback
  `/sys/class/graphics/fb0/blank`). Screen-on is urgent.
- **Urgent events** (wake, screen-on, offline→ready, a completed upload) poke
  the heartbeat goroutine first, before any upload work.
- **Scan**: when ready, every `intervalSec` (or immediately when urgent),
  call `uploadNew()`. One successful recording pokes the heartbeat again.

The heartbeat runs in a separate goroutine so a long upload cannot silence it;
it retries a failed beat after 30 s instead of every 5 s.

## 5. Choosing recordings

The database is read through the pen’s own sqlite3, read-only:

```sql
SELECT id, recordTypeName, titleName, createTime,
       replace(replace(ifnull(aiTagData,''), char(10), ''), char(13), ''),
       waveFormDuration, waveFormPath, ifnull(playbackPath,''),
       replace(replace(ifnull(locationWifiList,''), char(10), ''), char(13), '')
FROM record_table
WHERE recordType != 8 AND waveFormPath LIKE '%.wav'
ORDER BY id
```

Invocation: `sqlite3 -readonly -cmd ".timeout 5000" -separator "\x1f"
/userdata/databases/E1-DATA.db <query>`. Field mapping:

| DB column | Uploader field |
|---|---|
| `id` | `recordId` |
| `recordTypeName` | `type` |
| `titleName` | `title` |
| `createTime` (`yyyy:MM:dd HH:mm:ss`, parsed as UTC+8) | `created` (RFC3339) |
| `aiTagData` (JSON strings such as `"12s"`) | `marks` (seconds) |
| `waveFormDuration` | `durationSec` |
| `waveFormPath` (`/sdcard/...`) | `wavPath` (mapped to `/mnt/sdcard/...`) |
| `playbackPath` | `mp3Path` if non-empty |
| `locationWifiList` (`["aa:bb:…/-42", …]`) | `bssids`, strongest first |

Skip rules before a file is considered:

- path already in `state/uploaded`;
- `durationSec <= 0` (row added when recording starts, length filled on save);
- `durationSec < minDurationSec`;
- file missing, or modified less than 60 s ago (still being written);
- **battery below 15 % and not charging** (checked once per scan; keeps power
  for recording);
- **recording busy**: if *any* `.wav` in *any* recording directory was modified
  within the last minute, skip the whole scan. This avoids competing with an
  active recording for CPU and the SD card.

A short-lived cache (`recordingsFresh`) reuses the last query for the
heartbeat’s 90-second window, so the beat does not re-query the database the
stock app is writing.

## 6. Mailbox objects

For each candidate, three PUTs in a fixed order:

```
pen/<SN>/rec/<wav-basename>/audio.wav     original recording
pen/<SN>/rec/<wav-basename>/listen.mp3    denoised copy, if the pen made one
pen/<SN>/rec/<wav-basename>/meta.json     metadata, written LAST
```

`meta.json` is the completion marker: clients must treat a recording as
complete only when this object exists. Its fields are `recordId`, `type`,
`title`, `created`, `durationSec`, `marks`, `wavPath`, `mp3Path`, `bssids`,
`uploadedAt`. After a successful recording the wav path is appended to
`state/uploaded`; there is no deletion from the pen and no reverse notice to a
mailbox client.

## 7. OSS request behaviour

- URL: `https://<bucket>.<endpoint>/<key>`.
- Signature: OSS V1, `Authorization: OSS <keyId>:<base64(HMAC-SHA1(keySecret,
  "PUT\n\n<ctype>\n<date>\n/<bucket>/<key>"))>`, with `Date` in HTTP format.
- Clock skew: every response’s `Date` header updates a learned offset (ignored
  inside ±2 minutes). This keeps the 15-minute OSS tolerance satisfied even
  when the pen’s RTC is wrong; `RequestTimeTooSkewed` is the one 403 worth
  retrying.
- Retries: up to 3 attempts, sleeping 10 s then 20 s. Other 403s are fatal.
- No overall request timeout; instead a progress reader tracks the last byte
  sent and a watchdog cancels the request after **90 s without progress**
  (WiFi dropped, pen slept mid-upload).
- Transport: 20 s dial/TLS handshake, 2 min response headers, 90 s idle
  connections; TLS roots come from the system CA store. On wake, idle
  connections are closed.

## 8. Heartbeat

Every `heartbeatSec` (default 120 s), and immediately on wake, screen-on,
offline→online transition, or an upload, it PUTs `pen/<SN>/status.json`:

| Field | Source |
|---|---|
| `sn` | `/proc/cmdline` serial |
| `version` | uploader version |
| `time` | clock with learned OSS skew applied |
| `battery`, `charging` | `/sys/class/power_supply/battery/{capacity,status}` |
| `freeBytes` | `statfs` on `/mnt/sdcard` |
| `ssid`, `bssid` | `wpa_cli status` |
| `clockStatus` | `/userdata/e1sync/state/clock_status` (`rtc_ok`/`synced`/`estimated`) |
| `firmware` | `system_version` from `/etc/sogou/system_version.info` |
| `recordings` | latest 100, each `{wavPath,title,created,durationSec,uploaded}` |
| `heartbeatSec` | configured value |

While offline, no heartbeat is written at all; the host concludes “offline” after
two missed beats plus 60 s (note 03 §4).

## 9. How e1ctl manages it

- `e1ctl programs install uploader` requires credentials from
  `E1CTL_OSS_*` or `--oss-file`; refuses without bucket/key id. It pushes the
  binary to `e1wifi.new`, writes `config.json` locally 0600 and pushes it,
  installs the boot hook, then `mv`s into place, chmods 755/600, and starts it
  (`internal/e1/programs.go:247-306`).
- e1ctl always writes `minDurationSec=10`, `intervalSec=60`,
  `heartbeatSec=120`, regardless of its own `min_duration_sec`
  (`internal/e1/programs.go:259-267`). Known mismatch, recorded in note 03 §6.
- `programs start uploader` relaunches an installed binary that is not running
  (`internal/e1/programs.go:353-379`).
- `programs uninstall uploader` kills the pid from `/tmp/e1wifi.pid` and
  `rm -rf /userdata/e1wifi`; the boot hook file is left in place.
- `programs list` judges the component by MD5 of the binary and by the version
  parsed from the `e1wifi <ver> started` log line, plus `pidof e1wifi` for
  “running” (`internal/e1/programs.go:39-103`).
- After a USB sync, e1ctl appends copied wav paths to the same
  `state/uploaded`, so the uploader will not send them again
  (`internal/e1/programs.go:411-430`, `internal/sync/sync.go`).
- Credentials are read from the environment or a 0600 file, never YAML and
  never logs (`README.md:269-270`); `config.json` on the pen is the only copy.

Rebuild with `make pen-uploader` (or the older name `refresh-uploader`): the
vendored source at `pen/e1wifi` is used by default, and the result is embedded
at `internal/assets/e1wifi-arm64`. `make check-uploader` verifies the binary
and the version constant. An upstream checkout can override the source with
`PEN_DIR=/path/to/yinloo/pen`; `./build.sh` does the same automatically unless
`SKIP_UPLOADER=1` is set. See `pen/e1wifi/README.md`.

## 10. Gotchas

- Not installed by default; needs credentials and a pen on Wi-Fi.
- e1ctl’s fixed `minDurationSec=10` does not follow e1ctl’s
  `min_duration_sec`.
- The log is truncated to empty at 256 KB, not rotated; old history is lost.
- `state/uploaded` only stops re-uploading. It does not tell a mailbox client
  what USB already copied, and it is not a deletion mechanism.
- The uploader does nothing while Wi-Fi is disconnected, including heartbeats,
  so the host sees the pen offline rather than “idle”.
- Sleep freezes the process; only the wake-gap heuristic and the RTC wakealarm
  bound how quickly work resumes. Long uploads can span several wakes.
- `wpa_cli` failure is treated as online, so a broken supplicant state can
  produce failed requests rather than quiet idling.
- The database query excludes `recordType = 8`; a memo whose only file is the
  denoised mp3 is therefore not a WiFi upload candidate (USB sync handles it).
- Timestamps are parsed as UTC+8 and exported RFC3339; a pen clock reset shows
  up as pre-2024/`estimated` uncertainty downstream.

## 11. Verification performed

- Upstream source read in full (`pen/e1wifi/main.go`, 721 lines) and
  `main_test.go`; `go test ./...` in that module passes (`ok e1wifi 15.5s`),
  covering full-body PUT, clock-skew learning, no-retry on 403, stall abort and
  recording-busy detection.
- The source is now vendored in this repository at `pen/e1wifi`. Rebuilding it
  with `make pen-uploader` reproduces the committed
  `internal/assets/e1wifi-arm64` **byte for byte** (same Go 1.27.4,
  `-trimpath -buildvcs=false -ldflags "-s -w"`, same MD5
  `d995b91f40597788e1eec31f11e5d227`), so the shipped binary is provably built
  from the vendored source. A unit test keeps `assets.UploaderVersion` equal to
  the source’s `const version`.
- Embedded binary inspected with `go version -m`: go1.27.4, `linux/arm64`,
  `CGO_ENABLED=0`, `-trimpath`, module `e1wifi`.
- Live check of the attached pen on 2026-11-30: `/userdata/e1wifi` absent,
  no process, `./e1ctl programs list` → all three components `missing`.

## 12. Sources

- Upstream `yinloo` (MIT): [repo](https://github.com/seabird000/yinloo),
  `pen/e1wifi/main.go`, `pen/e1wifi/main_test.go`, `pen/auto_reboot.sh`,
  [CHANGELOG](https://github.com/seabird000/yinloo/blob/main/CHANGELOG.md)
  (1.2.2: 2-minute heartbeat, immediate catch-up on wake, 90 s stall retry,
  automatic clock-skew correction, no upload while recording).
- This repository: `pen/e1wifi/` (vendored source), `internal/assets/assets.go`,
  `internal/assets/e1wifi-arm64`, `internal/assets/auto_reboot.sh`,
  `internal/e1/programs.go`, `internal/sync/sync.go`, `README.md` §1, §9, §12,
  §13.
- Related notes: [03-wifi-capabilities.md](03-wifi-capabilities.md) §3–§7
  (mailbox protocol, host-side client behaviour, risks),
  [05-run-own-apps-on-the-pen.md](05-run-own-apps-on-the-pen.md) §3 (how
  `/userdata/cfg/rockchip_test/auto_reboot.sh` is sourced at boot).
