# 10 — Pen-side app APIs: mic, recording, button

Reference summary of the interfaces available to an app running **on the E1**,
especially microphone capture, recording and the physical buttons. It condenses
the live probe in [05-run-own-apps-on-the-pen.md](05-run-own-apps-on-the-pen.md)
and the app sources of the community project. It is a reference, not a design.

“Verified” means read on the attached pen over adb or in this repository.
“External” means documented by the community project but not reproduced here.
The unit is the one in note 05 (`/usr/bin/SogouE1` SHA-256
`d21daad7…ce332800`).

## 1. No vendor API

- The E1 is Buildroot Linux, not Android. `/usr/bin/SogouE1` is a closed Qt
  5.9.4 QML app with no plugin or IPC API.
- `e1ctl`’s host HTTP API is sync-only: it lists, pulls and syncs recordings and
  manages the pen-side helpers. It has no mic, recording or button endpoints
  ([README.md](../README.md) §7, [01-e1ctl-surface.md](01-e1ctl-surface.md) §10).
- An app uses Linux interfaces directly: ALSA, evdev, sysfs, SQLite and files.
- The only supported way to add an entry to the stock menu is the version-pinned
  QML patch plus a loopback POST (note 05 §5;
  [`examples/e1-hello`](../examples/e1-hello/README.md) and
  [`examples/e1-discovery`](../examples/e1-discovery/README.md)).

## 2. Microphone and audio

Verified ([notes/05 §1.2](05-run-own-apps-on-the-pen.md)):

| Item | Value |
|---|---|
| Capture | `hw:2,0` PDM mic array: 2–8 channels, 8–192 kHz, `S16_LE`/`S24_LE`/`S32_LE` |
| Capture alias | `plughw:2,0` (plug-in rate/format conversion) |
| Codec capture | `hw:0,0`, same range; loopback card 7 |
| Playback | `hw:0,0` acodec; PulseAudio plus `eq_drc_process`; ALSA loopback |
| Tools present | `arecord`, `aplay`, `amixer`, `sqlite3`, `strace`, `dbus-send`/`gdbus` |

There is **no mic on/off or gain API**. Opening the PCM starts capture;
`amixer` and PulseAudio handle controls and routing. `ALSA_CONFIG_PATH` can
point at a custom config (the community’s `audio.conf` defines `plughw`,
`bluealsa` and `e1_tws_speaker`).

External capture patterns used by the community app:

```sh
# 16 kHz mono from the 8-channel array (agent, translator, headset)
arecord -q -D plughw:2,0 -t raw -f S16_LE -c 8 -r 16000

# 48 kHz, 16-bit, 8-channel raw capture (spectrum)
arecord -q -D hw:2,0 -t raw -f S16_LE -c 8 -r 48000 -d <seconds>
```

The first pattern is from
[`agent/voice.py`](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/agent/voice.py),
the second from
[`spectrum/server.py`](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/spectrum/server.py).

## 3. Recording

Verified:

- **No API starts or stops the stock recorder.** It owns the pipeline.
- Read its state from `/userdata/databases/E1-DATA.db`, table `record_table`,
  read-only through `/usr/bin/sqlite3 -readonly`
  ([notes/06 §5](06-e1wifi-uploader.md)).
- Columns: `id`, `recordType`, `recordTypeName`, `titleName`, `createTime`,
  `aiTagData` (marks such as `"12s"`), `waveFormDuration`, `waveFormPath`,
  `playbackPath`, `locationWifiList`.
- `waveFormDuration = 0` means the row was created when recording started and is
  still in progress; `recordType 7` is 备忘 (memo, mp3 only); the usual filter is
  `recordType != 8`.
- Recordings live under `/mnt/sdcard` (alias `/sdcard`); the denoised copy is
  `playbackPath` / `_denoise.mp3`.

To record, capture with ALSA yourself. Writing rows into the stock database or
files into its recording folders is not supported by `e1ctl`/`e1wifi` and is
risky. The host-side APIs around recordings are read/sync only.

## 4. Buttons

Verified ([notes/05 §1.2](05-run-own-apps-on-the-pen.md)):

| Device | Input |
|---|---|
| `/dev/input/event0` | `st16xx` touchscreen |
| `/dev/input/event1` | RK8xx power key |
| `/dev/input/event2` | headphone-jack detect |
| `/dev/input/event3` | `adc-keys`: MARK / STOP / REC / volume |

Qt apps receive keys through the environment mirrored in
[`examples/e1-hello/launch.sh`](../examples/e1-hello/launch.sh):

```sh
QT_QPA_EVDEV_TOUCHSCREEN_PARAMETERS=/dev/input/event0:rotate=0
QT_QPA_EVDEV_KEYBOARD_PARAMETERS=/dev/input/event3:/dev/input/event1
```

The community QML maps `Qt.Key_1` = MARK, `Qt.Key_2` = STOP, `Qt.Key_3` = REC,
4/5 = volume; the adc-keys 1–5 ↔ physical-position mapping is marked as not
fully verified in its [KEYS.md](https://gitee.com/Auto_Action/sougou_e1/blob/master/docs/KEYS.md).

An app can read `/dev/input/eventX` directly as root. The stock system runs
`input-event-daemon`; its `--monitor`/`--list` modes can confirm raw codes. Its
config is `/etc/input-event-daemon.conf` on the read-only root, so custom
mappings need a bind mount or replacement. `evtest`/`sendevent` are not in the
verified tool list; uinput injection is unverified.

## 5. Community app HTTP APIs (external)

If “the app” is the community mic app (`AutoAction/sougou_e1`), its entry
service on `127.0.0.1:8767` accepts `POST /8`–`/14`, `/launch`, `/music`,
`/agent`, `/files`, `/translate`, `/spectrum`, `/tuner`, `/exit` with header
`X-E1-App: 1`. That header is the community’s own convention, not a stock API.
Per-app backends on `127.0.0.1:8766`:

| Backend | Endpoints |
|---|---|
| `agent/voice.py` | `GET /status`, `GET /audio?id=` (X-E1-Token), `POST /result`, `/inserted` (X-E1-Token); app `POST /start`, `/finish`, `/insert`, `/cancel`, `/exit`, `/enter` |
| `headset.py` | `GET /status`; `POST /start`, `/stop`, `/pair`, `/mode/mic`, `/mode/headset`, `/disconnect`, `/exit` |
| `spectrum/server.py` | local `GET /status`, `POST /capture`, `/seconds`, `/cancel`, `/exit`; phone server `0.0.0.0:8768`: `GET /`, `/api/status`, `/api/latest`, `POST /api/capture` (X-E1-Code) |
| `tuner/server.py` | `GET /status`; `POST /mode`, `/prev`, `/next`, `/ref-up`, `/ref-down`, `/hold`, `/exit` |
| `mp3/player.py` | `GET /tracks`, `/status`; `POST /exit`, `/toggle`, `/stop`, `/mark`, `/prev`, `/next`, `/mode`, `/volume/up`, `/volume/down`, `/seek/<n>`, `/play/<n>` |
| `files/share.py` | `GET /status`, `/list`; `POST /browse`, `/start`, `/stop`, `/exit` |
| `translate/translator.py` | `GET /status`; `POST /start`, `/finish`, `/language`, `/mode`, `/cancel`, `/exit` |

## 6. Caveats

- **Suspend** freezes every process. The stock `SogouE1` is the only thing that
  writes `/sys/power/state`; a standalone app can stay awake, but the stock UI
  will sleep (note 05 §1.4).
- **Root is available** (adbd runs as root), which is what makes raw
  evdev/ALSA access practical.
- **No on-device compiler**: cross-compile a static `linux/arm64` binary, or run
  Python/NumPy from the Debian chroot (note 05 §2, §4).
- The UI is software-rendered Qt; keep QML simple (note 05 §1.1).
- The menu patch is version-pinned; a different `SogouE1` build must not be
  patched.

## 7. Sources

This repository: [05-run-own-apps-on-the-pen.md](05-run-own-apps-on-the-pen.md)
(verified hardware/runtime probe),
[06-e1wifi-uploader.md](06-e1wifi-uploader.md) §5 (recording database),
[README.md](../README.md) §7 (host API),
[01-e1ctl-surface.md](01-e1ctl-surface.md) §10 (API gaps),
[internal/e1/recordings.go](../internal/e1/recordings.go) (recording query),
[`examples/e1-hello/launch.sh`](../examples/e1-hello/launch.sh) (Qt evdev
environment),
[`examples/e1-discovery/`](../examples/e1-discovery/README.md).

External: [AutoAction/sougou_e1](https://gitee.com/Auto_Action/sougou_e1)
(retrieved 2026-12-01) —
[entry-service.py](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/entry-service.py),
[agent/voice.py](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/agent/voice.py),
[headset.py](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/headset.py),
[spectrum/server.py](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/spectrum/server.py),
[tuner/server.py](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/tuner/server.py),
[mp3/player.py](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/mp3/player.py),
[files/share.py](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/files/share.py),
[translate/translator.py](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/translate/translator.py),
[docs/KEYS.md](https://gitee.com/Auto_Action/sougou_e1/blob/master/docs/KEYS.md).
