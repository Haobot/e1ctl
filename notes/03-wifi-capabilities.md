# 03 — What the pen can do over Wi-Fi

Research toward a possible Wi-Fi path in `e1ctl`. `e1ctl` today is USB/adb
only and treats the WiFi mailbox as out of scope (`README.md:8-10`); the
archived plugin design (`archive/02-omarchy-plugin-design.md`) lists a mailbox
UI as a non-goal. This note records what the pen’s Wi-Fi
actually offers, what the bundled pen-side uploader already does, and what a
Linux host could add. It is research, not a decision or a design.

“Verified” below means read in this repository or in the quoted upstream
source. “Unverified” means plausible from the platform but not tested on an
E1.

## 1. The Wi-Fi link itself

| Fact | Source |
|---|---|
| The E1 has Wi-Fi (and Bluetooth); it joins an existing network as a station | launch specs ([天极网](https://wap.yesky.com/dh/356/720549356.shtml), [IT之家](https://m.ithome.com/html/474964.htm)) |
| The network is configured on the pen; there is no host API to add or change a network | repo + yinloo |
| Verified 2026-11-30: associated to `HUAWEI-10P8UN` at `192.168.3.228` (2.4 GHz); adb over TCP 5555 works with the functionfs workaround in §5 | live probe |
| `e1ctl` observes it with `wpa_cli status`, parsing `ssid=`/`bssid=` | `internal/e1/detect.go:25-26`, `internal/e1/detect.go:171-172` |
| The pen suspends to RAM a few minutes after the screen goes dark; background helpers freeze | `README.md:56-57`; yinloo known limits |
| The uploader notices wake-up by comparing wall clock and monotonic clock | upstream `pen/e1wifi/main.go` (main loop, “woke up”) |
| `e1sync.sh` syncs the clock with `ntpd` when `wpa_state=COMPLETED`, at most every 6 h | `internal/assets/e1sync.sh:68-101` |

Nothing in the repo, yinloo or the launch specs uses Wi-Fi Direct or AP mode;
everything assumes the pen is a client on a router.

## 2. The stock cloud is dead

At launch the E1’s Wi-Fi was sold for cloud storage, multi-device sync and
cloud transcription/translation. Sogou ended all hardware services on
2024-05-30 23:59; the companion app can no longer upload or transcribe, and
Sogou said user data would be deleted
([中国消费者报 via 163.com](https://m.163.com/dy/article/JPQVF9470512AKQV.html),
[百度百科](https://baike.baidu.com/item/%E6%90%9C%E7%8B%97AI%E5%BD%95%E9%9F%B3%E7%AC%94E1/50883179)).
So there is no first-party cloud mailbox to reuse. What remains on stock
firmware is local recording, the on-pen Wi-Fi settings, NTP, and whatever the
user installs from `/userdata`.

This is the reason the yinloo project — and `e1ctl`’s bundled uploader —
exists.

## 3. The bundled uploader: e1wifi 1.2.2

For a function-level walkthrough of this program (main loop, recording
selection, signing, heartbeat), see note 06.

`internal/assets/e1wifi-arm64` is built from upstream `pen/e1wifi/main.go`;
`internal/assets/assets.go:18` pins `UploaderVersion = "1.2.2"`.

Installation (`e1ctl programs install uploader`):

- pushes the binary to `/userdata/e1wifi/e1wifi`, writes `config.json` (0600),
  installs the boot hook, and starts the program
  (`internal/e1/programs.go:247-306`);
- refuses without `E1CTL_OSS_BUCKET`/`E1CTL_OSS_KEY_ID`
  (`internal/e1/programs.go:248-250`);
- writes `minDurationSec=10`, `intervalSec=60`, `heartbeatSec=120` regardless
  of e1ctl’s own `min_duration_sec` (`internal/e1/programs.go:259-267`);
- the uploader itself defaults interval/heartbeat to 60/120 when they are
  `<= 0`.

Runtime behaviour (verified in upstream source):

- single instance via `/tmp/e1wifi.pid`; exits when `config.json` is missing
  or unusable;
- uploads only while `wpa_cli status` contains `wpa_state=COMPLETED`;
- skips when the battery is under 15% and not charging; skips while any `.wav`
  in a recording directory was modified less than 60 s ago (recording in
  progress); skips duration 0 or below `minDurationSec`; skips files modified
  less than 60 s ago; skips paths already in `state/uploaded`;
- PUTs `audio.wav`, optional `listen.mp3`, then `meta.json` last (which marks
  the recording complete); appends the wav path to `state/uploaded`;
- 3 attempts with 10 s/20 s backoff; a 403 is not retried unless it is
  `RequestTimeTooSkewed`; a stall watchdog cancels after 90 s without progress;
- signs OSS V1 with HMAC-SHA1 and learns the pen’s clock offset from the OSS
  response `Date` header;
- writes `status.json` every `heartbeatSec`, and immediately on wake,
  screen-on, online/offline change and after uploads.

`config.json` keys: `endpoint`, `bucket`, `keyId`, `keySecret`,
`minDurationSec`, `intervalSec`, `heartbeatSec`.

## 4. Mailbox protocol (Aliyun OSS)

Object layout (upstream `pen/e1wifi/main.go`):

```
pen/<SN>/status.json
pen/<SN>/rec/<wav-basename>/audio.wav
pen/<SN>/rec/<wav-basename>/listen.mp3     # optional
pen/<SN>/rec/<wav-basename>/meta.json      # written last
pen/_selftest/ping.txt                     # connection test; ignored by clients
```

`meta.json` fields: `recordId`, `type`, `title`, `created`, `durationSec`,
`marks`, `wavPath`, `mp3Path`, `bssids`, `uploadedAt`.

`status.json` fields: `sn`, `version`, `time`, `battery`, `charging`,
`freeBytes`, `ssid`, `bssid`, `clockStatus`, `firmware`, `recordings` (latest
100: `wavPath`, `title`, `created`, `durationSec`, `uploaded`), `heartbeatSec`.

The Mac client (upstream `Pipeline+WiFi.swift`, `OSS.swift`):

- lists `pen/` (1000 keys per page); chooses a `status.json` by SN, ignoring
  `_selftest`; treats the pen as offline after two missed beats plus 60 s;
- for every `rec/*/meta.json`, downloads `audio.wav` and `listen.mp3`, creates
  a job from the metadata, then deletes every object under that recording
  directory — the mailbox is a hand-over point, not storage;
- derives the local name from `wavPath`; `id = e1:<sn>:<wavPath>`; marks time
  uncertain when `created.year < 2024` or `clockStatus == estimated`;
- uses two keys: the pen key can only upload; the Mac key lists, reads and
  deletes.

e1ctl’s hand-off: after a USB sync, copied wav paths are appended to the pen’s
`state/uploaded` so the uploader will not re-upload them
(`internal/sync/sync.go:319-328`, `internal/e1/programs.go:411-430`). There is
no equivalent notice in the other direction: a mailbox client must use the
local store to avoid downloading what USB already copied.

## 5. What a Linux host can do over Wi-Fi

1. **Read status without USB.** A minimal OSS V1 client (list/get, HMAC-SHA1)
   can fetch `pen/<SN>/status.json`; the Mac client also uses
   `If-None-Match`/ETag to avoid re-downloading it. This answers online,
   battery, SSID, clock, free space and the latest 100 recordings with
   per-item `uploaded` flags.
2. **Download new recordings.** List `rec/*/meta.json`, download the audio and
   optional mp3 into the existing `~/Music/E1录音/搜狗E1/yyyy-MM/` layout,
   mark the recording handled in the store, then delete the mailbox objects.
   `meta.json` maps almost 1:1 onto `e1.Recording`; the local mp3 name can be
   derived with the same rule as `internal/e1/pull.go:48-58`. The existing sync
   rules (first sight, min duration, `.part`, time uncertainty) apply.
3. **Use adb over Wi-Fi.** Verified 2026-11-30 with the pen associated at
   `192.168.3.228`:

   - The stock adbd is Android Tools 4.2.2 from Buildroot 2018.02. Its
     `tcpip:` service prints `restarting in TCP mode port: 5555` but the
     binary contains no `service.adb.tcp.port`/property code, so
     `adb tcpip 5555` does not open a listener and `adb connect` is refused.
   - Workaround: unmount the adb functionfs mount and restart adbd. With
     `/dev/usb-ffs/adb/ep0` absent, adbd falls back to its default TCP port
     5555. The pen carries `/userdata/adb-tcp.sh` (`start`/`stop`/`status`):
     ```sh
     adb connect 192.168.3.228:5555
     e1ctl detect --json          # serial 192.168.3.228:5555
     ```
     `stop` remounts functionfs and runs `S50usbdevice start` to restore USB.
   - The channel is unencrypted and adbd runs as root with no RSA
     authorization; enable it only on a trusted LAN and turn it off
     afterwards. It is not persistent across reboot.

   See note 05 §3.
4. **No push channel.** The pen cannot notify the host directly; the host polls
   OSS (or adds OSS event notifications/Function Compute, which is a larger
   design).
5. **Clock and battery are already handled.** `e1sync.sh` does NTP over Wi-Fi;
   the uploader self-corrects OSS signing. A host client need not reimplement
   them.

Not possible or not useful:

- Configuring the pen’s Wi-Fi from the host — no API; it must be done on the
  pen.
- A direct pen-to-host transfer without a router/mailbox or adb-over-LAN.
- Any first-party Sogou cloud feature — the service is dead.

## 6. Gotchas

- “Over Wi-Fi” is not real-time: the pen suspends, the uploader skips while
  recording and below 15% battery, and the screen must be awake. Long
  recordings may wait for the next wake; USB is still the reliable path.
- `status.json` is capped at the latest 100 recordings, not a full inventory.
- The uploader validates TLS for `https://<bucket>.<endpoint>`; a self-hosted
  mailbox needs valid DNS and a certificate the pen trusts. The pen’s CA store
  is not managed by e1ctl.
- Clock skew is corrected for OSS signing, but TLS validity still uses the
  pen’s clock; a badly wrong clock can break TLS until `e1sync` fixes it.
- e1ctl writes a fixed `minDurationSec=10` into `config.json`, so the
  uploader’s threshold does not follow e1ctl’s `min_duration_sec`.
- `state/uploaded` only stops the pen from re-uploading; it does not stop a
  mailbox client from downloading again. The host store’s `handled` set is the
  dedupe authority.
- Object identity is `<SN>/<wavPath>`; filenames are timestamp-based, so
  collisions are unlikely, but the object key carries no explicit recording id.
- If both transports are used, the HTTP server should stay the single sync
  owner (01 §10.6).

## 7. Options for e1ctl (not committed)

| Option | What it adds | Cost |
|---|---|---|
| `e1ctl wifi status` / `GET /v1/wifi/status` | read-only heartbeat view without USB | small OSS client |
| `e1ctl wifi sync` / `POST /v1/wifi/sync` | download-and-delete mailbox sync as a job | OSS client + reuse sync/store |
| `e1ctl wifi adb` | enable/test adb-over-Wi-Fi for existing commands | small, experimental |
| Bar widget shows Wi-Fi state | the archived plugin design’s non-goal would need revisiting | depends on the above |

Any Wi-Fi work should keep secrets out of YAML and logs (`README.md:269-270`),
reuse the existing store’s `handled`/`before` sets, and route through one sync
owner.

## 8. Sources

- This repository: `README.md`, `internal/e1/detect.go`,
  `internal/e1/programs.go`, `internal/e1/pull.go`, `internal/sync/sync.go`,
  `internal/assets/*`.
- yinloo upstream (MIT): [README](https://github.com/seabird000/yinloo),
  [pen/e1wifi/main.go](https://github.com/seabird000/yinloo/blob/main/pen/e1wifi/main.go),
  [Pipeline+WiFi.swift](https://github.com/seabird000/yinloo/blob/main/app/Sources/E1Recorder/Pipeline+WiFi.swift),
  [OSS.swift](https://github.com/seabird000/yinloo/blob/main/app/Sources/E1Recorder/OSS.swift),
  [CHANGELOG](https://github.com/seabird000/yinloo/blob/main/CHANGELOG.md).
- Sogou service shutdown: [中国消费者报 via 163.com](https://m.163.com/dy/article/JPQVF9470512AKQV.html),
  [百度百科 E1](https://baike.baidu.com/item/%E6%90%9C%E7%8B%97AI%E5%BD%95%E9%9F%B3%E7%AC%94E1/50883179).
- E1 launch specs: [天极网](https://wap.yesky.com/dh/356/720549356.shtml),
  [IT之家](https://m.ithome.com/html/474964.htm).
- Community mod context (out of scope): [EET-China 改造（上）](https://www.eet-china.com/mp/a542732.html),
  [改造（下）](https://www.eet-china.com/mp/a542733.html).
