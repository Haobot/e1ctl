# 10 — Pen-side app APIs: mic, recording, button

Reference summary of the interfaces available to an app running **on the E1**,
especially microphone capture, recording and the physical buttons. It condenses
the live probe in [05-run-own-apps-on-the-pen.md](05-run-own-apps-on-the-pen.md),
the stock-binary analysis described above, and community projects. It is a
reference, not a design.

**Verification levels**

- **Verified** — read on the attached pen over adb (note 05), in this
  repository, or in a local `SogouE1` binary with `strings`/`nm`/
  `llvm-objdump`/zlib-resource extraction.
- **External** — reported by a community project or a different firmware build;
  not reproduced on the attached unit.
- **Unverified** — a claim that could not be corroborated; flagged inline.

**Local binary caveat.** `examples/e1-discovery/backup-20261130-200421/SogouE1`
(SHA-256 `66b7aa50caf56f30643cd310754437dbc68fedb16fe7cae1660610f6471d505a`)
is a **patched e1-hello build**, not the pristine stock hash
`d21daad748015a655560fa13779e8d70442ba80c0b5b37f8c0d6b824ce332800` from note 05.
The menu patcher only rewrites an embedded QML resource, so the native code,
strings and the rest of the QML resources are the stock ones. A second stock
build published by Hermes-Language/E1_Research (SHA-256
`802e70e60bb8ca4e509a3a850095caa91b607bfcfca21463513caf53d448c435`) has the
same 2103/8468-byte menu slot at offset **4931148** instead of 4912517, which
confirms that the patch geometry is build-specific.

## 1. No vendor API

- The E1 is Buildroot Linux, not Android. `/usr/bin/SogouE1` is a closed Qt
  5.9.4 QML app. It links `libasound.so.2`, `libsqlite3.so.0`, `libmp3lame.so.0`,
  the Qt5 QML/Quick/Widgets/WebKit/Multimedia/Network/SQL/Concurrent libraries,
  and the proprietary `libssb1.so`, `libsttsdk.so`, `libDeviceIo.so`.
- **No D-Bus service, no QLocalServer/QLocalSocket, no HTTP server and no QML
  plugin API** were found in the binary. `readelf -d` has no `libQt5DBus` /
  `libdbus`; there are no `QTcpServer`/`QLocalServer`/`QHttpServer` symbols and
  no `bind`/`listen`/`accept` imports. The five QML types are registered
  in-process (`qmlRegisterType`), and HTTP is client-only
  (`QNetworkAccessManager`). The only IPC-related string is
  `org.qt-project.Qt.QQmlParserStatus`. The system `dbus-daemon` runs, but
  `SogouE1` does not use it.
- The stock recorder uses the proprietary speech SDK (`sogou_speech_asr_record_*`,
  `sogou_speech_music_record_*`, `sogou_speech_agc_record_*` from `libssb1.so`),
  not a public interface. The binary also contains an `sg_rec_e1::AlsaRecorder`
  implementation (§2), but it is not the main recording path.
- A debug-server flag exists (`/sdcard/sogou/enable_debug_server`,
  `/sdcard/enable_debug_server_YWNWA`, `devparam.debugserver`). It is a
  **test-URL switch** (`http://whatever.rec.sogou.com/...` versus
  `https://rec.sogou.com/...`), not a remote API; the binary contains no port or
  endpoint for a stock server. Treat any “stock debug endpoint” claim as
  unverified.
- The stock UI has a hidden developer mode: in 本机设置 → 关于本机, tap the SN
  value 3× and the MAC value 10× to open 开发者模式 → 基本设置 (adb toggle,
  test-server switch, gray-upgrade) and 网络测试. It is a UI path, not an API.
- `e1ctl`’s host HTTP API is sync-only: it lists, pulls and syncs recordings and
  manages the pen-side helpers. It has no mic, recording or button endpoints
  ([README.md](../README.md) §7, [01-e1ctl-surface.md](01-e1ctl-surface.md) §10).
- An app uses Linux interfaces directly: ALSA, evdev, sysfs, SQLite and files.
- The only supported way to add an entry to the stock menu is the version-pinned
  QML patch plus a loopback POST (§5).

## 2. Microphone and audio

### 2.1 Cards and devices

Verified in note 05 §1.2 unless marked external.

| Card | Name | Role |
|---|---|---|
| 0 | `rockchip,rk3308-acodec` | codec playback/capture; headphone/speaker; analog mic group |
| 1 | `rockchip,rk3308-pcm` | I²S/PCM external, unconnected (external) |
| 2 | `rockchip,pdm-mic-array` | PDM 8-channel microphone array (capture) |
| 7 | Loopback (`snd_aloop`) | virtual playback/capture; stock `default` playback target |

| Device | Formats | Channels | Rates |
|---|---|---|---|
| `hw:2,0` (PDM array) | `S16_LE` / `S24_LE` / `S32_LE` | 2–8 | 8–192 kHz |
| `hw:0,0` (codec) | `S16_LE` / `S24_LE` / `S32_LE` | 2–8 | 8–192 kHz |
| `hw:0,0` playback | `S16_LE` / `S24_LE` / `S32_LE` | up to 8 (physical output 2) | 8–192 kHz |

External details worth knowing:

- `S24_LE` uses a **4-byte container**: the 24-bit sample is left-aligned in a
  32-bit word (`sample24 << 8`), low 8 bits zero.
- 44.1 kHz is defective on the PDM array: ch6/ch7 return exact zeros. Use 48 kHz.
  12 kHz and 24 kHz snap to 11025/22050.
- `hw:0,0` is **not** a microphone array: in an 8-channel grab only ch0 carries
  signal; it is loopback/AEC reference. The factory QA script exercises it at
  16/32/48 kHz × 2/4/6/8 channels.
- `hw:2,0` has **no ALSA mixer controls**. Card 0 has preamp/ALC controls, but
  community measurements say they do not affect the PDM array; gain/AGC for the
  array must be done in software.
- The headphone jack has no microphone input.

### 2.2 Stock `AlsaRecorder` (verified from the local binary)

`sg_rec_e1::AlsaRecorder` (symbols `0x4f1e78`–`0x4f2874`) opens a capture PCM,
sets interleaved access, format, channels, rate, period and buffer time, then
reads with `snd_pcm_readi`.

- Constructor defaults: **16000 Hz, 1 channel, 16-bit**, period 100000 µs,
  buffer 1000000 µs.
- Format selection: `S32_LE` when sample-frame bits are 32, otherwise `S16_LE`.
  There is no `S24_LE` branch in this code path.
- The device name is a **runtime argument**, not a literal: `recorderOpen(name,
  …)` stores it at struct `+0x48`; `openRecorder` calls `snd_pcm_open(..., name,
  SND_PCM_STREAM_CAPTURE, 0)`. The only device-like literal in the binary is
  `default`; there is no `hw:2,0`, `hw:0,0`, `plughw`, `pulse` or `audio.conf`
  string.
- The main stock recording path is `libssb1.so`, not this class. Stock playback
  volume uses `amixer cset name='Master Playback Volume'`.

### 2.3 ALSA routing (external, stock `/etc/asound.conf`)

Mirrored in [Sogou-E1-Open/configs/asound_stock.conf](https://github.com/dkworld123/Sogou-E1-Open/blob/main/configs/asound_stock.conf):

- `default` playback: `plug → softvol ("Master Playback Volume", card 0) →
  dmix → hw:7,0,0` (the loopback card).
- `default` capture: `plug → hw:0,0`.
- `ladspa`: `eq_drc_stereo → real_playback` (`hw:0,0`, 48 kHz, S16_LE); the
  `eq_drc_process` daemon is Rockchip’s EQ/DRC effect.
- `8c48kmic`: `dsnoop → hw:2,0`, 8 ch, 48 kHz, `S32_LE`.
- `multi_10c32k` / `multi_10c48k`: PDM 8 ch + codec 2 ch combined.
- `fake_record` → `hw:7,1,0`; `fake_play` → `ladspa`; `fake_jack` →
  `real_playback`.

**PulseAudio is unconfirmed.** Note 05 §1.2/§1.4 mentions PulseAudio, but its
verified daemon list contains `eq_drc_process` and no `pulseaudio`; the stock
binary has no `pulse` strings and no community source references it. Prefer
“ALSA + `eq_drc_process`” until a live `ps` confirms otherwise.

### 2.4 Working capture commands

External patterns used by community apps:

```sh
# 16 kHz mono from ch0, plug conversion (AutoAction agent/translator/headset)
arecord -q -D plughw:2,0 -t raw -f S16_LE -c 8 -r 16000

# 48 kHz, 8-channel raw capture (AutoAction spectrum, freE1, chopinshown)
arecord -q -D hw:2,0 -t raw -f S32_LE -c 8 -r 48000 -d <seconds>

# capability probe
arecord -D hw:2,0 --dump-hw-params -f S32_LE -c 8 -r 32000 -d 1 /dev/null
```

- Discard the first ~100–400 ms after opening the PCM (PDM power-on transient).
- Take **ch0** for speech (what the community does) or average ch0–ch5; use
  **ch6/ch7** as the main stereo pair. External channel-map work: ch0–ch5 are
  six omnidirectional mics; ch6/ch7 are the directional/main pair, but their
  exact physical source is unverified.
- There is **no mic on/off or gain API**. Opening the PCM starts capture;
  `amixer` (and PulseAudio if present) handle codec playback and routing.
  `ALSA_CONFIG_PATH` can point at a custom config.

## 3. Recording

### 3.1 Database files

Verified from the stock binary’s strings:

| Path | Contents |
|---|---|
| `/userdata/databases/E1-DATA.db` | `record_table` (recordings), `result_table` (transcripts) |
| `/userdata/databases/E1-Cf.db` | `devparam`, `recordparam`, `userInfo`, `assets` (external for the exact table placement) |
| `/fts.sqlite3` | FTS4 index `ftstable` |

Sources differ on the exact table placement: the binary references both DB
paths; community docs put `recordparam` in `E1-Cf.db`, while the debug-server
flag is described as `devparam.debugserver` in `E1-DATA.db`. Treat the placement
as external/unsettled.

`testdata/golden/E1-DATA.db` is a **10-column test fixture**, not a pen dump
and not the stock schema. The real stock `record_table` has 52 columns.

### 3.2 Stock `record_table` schema (verified from the binary)

```sql
create table record_table(
  id INTEGER PRIMARY KEY autoincrement,
  userId TEXT,
  recordType INT,
  recordTypeName TEXT,
  titleName TEXT,
  summary TEXT,
  location TEXT,
  locationWifiList TEXT,
  createTime TEXT,
  filekey TEXT,
  recordId TEXT,
  aiTagData TEXT,
  splData TEXT,
  realTimeTransResult TEXT,
  tongchuanResult TEXT,
  memoResult TEXT,
  waveFormPath TEXT,
  waveFormDuration INT,
  playbackPath TEXT,
  playPosition INT,
  downloadUrl TEXT,
  downloadOffset INT,
  downloadState INT,
  downloadPercent INT,
  uploadState INT,
  transState INT,
  transSmoothFlag INT,
  transSpeakerCount INT,
  ignoreSilenceFlag INT,
  dataFrom INT,
  lastModifyTime TEXT,
  maxSpeakers INT,
  autoApplauseFlag INT,
  lastVersionSpeaker1 TEXT,
  lastVersionSpeaker2 TEXT,
  lastVersionSpeaker3 TEXT,
  lastVersionSpeaker4 TEXT,
  storageType INT,
  recommendSpeakerCount INT,
  transErrorInfo TEXT,
  supportedSpeaker TEXT,
  newState INT,
  extraIntParam1 INT,
  extraIntParam2 INT,
  extraIntParam3 INT,
  extraIntParam4 INT,
  extraIntParam5 INT,
  extraStrParam1 TEXT,
  extraStrParam2 TEXT,
  extraStrParam3 TEXT,
  extraStrParam4 TEXT,
  extraStrParam5 TEXT
)
```

The columns e1ctl uses (`id`, `recordType`, `recordTypeName`, `titleName`,
`createTime`, `aiTagData`, `waveFormDuration`, `waveFormPath`, `playbackPath`,
`locationWifiList`) are a subset. The stock queries also filter by **`userId`**;
e1ctl’s query does not.

### 3.3 Settings tables (verified from the binary)

```sql
CREATE TABLE recordparam (
  CurRecordMode INTEGER,
  NoiseReduceMethod INTEGER,
  CurRecordFormat INTEGER,
  IsRecordVibrate INTEGER
);
INSERT INTO recordparam VALUES(1,1,0,0);

CREATE TABLE devparam (
  Brightness INTEGER, BrightTime INTEGER, IsActived INTEGER,
  PassWdEnable INTEGER, PassWd TEXT, IsAutoSetTime INTEGER, Volume INTEGER,
  WifiOnOffState INTEGER, BtOnOffState INTEGER, LastCheckinTime TEXT,
  AutoPowerOffTime INTEGER, UserName TEXT, VipLevel INTEGER,
  CheckinInterval INTEGER, adbstatus INTEGER, debugserver INTEGER,
  upgradeInfoConfig INTEGER, extra1..extra10 INTEGER, extra100 INTEGER,
  isTouchToWakeup INTEGER, isShowBatPercent INTEGER, isPlayKeyTone INTEGER,
  currentPlayId INTEGER, currentPlayPos INTEGER, newUserGuide INTEGER
);
```

The binary’s `recordparam` CREATE lists four columns, while its queries also
reference `IsAutoGain`, `IsCovertRecord` and `MicroSensity`; treat the real table
as a superset. Defaults: record mode 1, noise reduction 1, format 0, no
vibrate; brightness 75, volume 70, Wi-Fi on, Bluetooth off, auto-power-off 12,
check-in 24 h.

### 3.4 Stock enums (verified from the binary’s Qt meta-data)

Parsed from `qt_meta_data_DeclarativeConstant` / `qt_meta_stringdata_DeclarativeConstant`.

| Enum | Values |
|---|---|
| `RecordType` | 0 Unknown, 1 Meeting(会议), 2 Training(听课), 3 Interview(采访/访谈), 4 Phone, 5 Music(音乐), 6 TongChuan(同声传译), **7 Memo(备忘)**, **8 BuiltIn(内置/欢迎)**, 9 ModeMax |
| `RecordFileFormat` | 0 MP3_192, 1 MP3_256, 2 PCM_48K_16BIT, 3 PCM_48K_24BIT, 4 PCM_96K_24BIT |
| `RecordGainMode` | 0 AGC, 1 MGC |
| `RecordNoiseReductionLevel` | 1, 2, 3 |
| `MicEvent` | 101 `SPEECH_JIEFU`, 102 `STRONG_NOISE`, 103 `STRONG_BK_NOISE`, 201 `STRONG_VOICE`, 301 `WEAK_VOICE` |
| `DataFromType` | 0 Remote, 1 Local |
| `RecordIdType` | 0 Undefined, 1 TempStorage, 3 MemberStorage |

The golden fixture’s `recordType 2` row is labelled 访谈, but the stock enum puts
Training at 2 and Interview at 3. `recordTypeName` is a user-visible scene name
and is not a reliable enum indicator. The fixture’s `/sdcard/welcome.wav` is
also an invention; the binary references `/etc/sogou/welcome.mp3`.

### 3.5 In-progress detection and writers

- There is **no state column**. The row is inserted when recording starts with
  `waveFormDuration = 0`; the duration and path are updated on save.
- `recordType != 8 AND waveFormDuration = 0 AND waveFormPath LIKE '%.wav'`
  means recording or paused; the DB alone cannot distinguish them.
- The robust complement is a file-mtime check: any `.wav` in a recording
  directory modified in the last 60 s means busy (`pen/e1wifi/main.go:505-522`).
- Memos (`recordType 7`) have an empty `waveFormPath`; the only file is
  `playbackPath`, named `..._<hhmmss>_memo_denoise.mp3`. e1ctl’s query has a
  second branch for this; e1wifi excludes memos from upload.
- The golden fixture uses `/sdcard/Recorder/yyyyMMdd/HHMMSS.wav`; the binary has
  `yyyyMMdd` and `yyyyMMddhhmmss` strings, consistent with that layout.
- **Only the stock app writes** `record_table`. e1ctl, e1wifi and yinloo open it
  read-only. Do not write rows or files into the stock library from another app.
- External: normal stock recordings are 16 kHz/16-bit mono WAV plus a 16 kHz
  mono 160 kbps `_denoise.mp3`. Music mode offers LPCM 96/48/44.1 kHz 24/16-bit
  and MP3 320/192/128/48 kbps. Level-3 noise reduction crashes on this firmware
  because `/etc/sogou/front-config/nnse/` assets are missing.

## 4. Buttons

### 4.1 Verified key mapping

The stock binary contains a `config.js` QML resource:

```js
var Key_AI = Qt.Key_1
var Key_Stop = Qt.Key_2
var Key_Record = Qt.Key_3
var Key_Up = Qt.Key_4
var Key_Down = Qt.Key_5
var Key_Power = Qt.Key_6
```

The device tree (external, Hermes-Language/Armbian_E1
`userpatches/extracted.dts`; E1_Research `Key.md`) defines the `adc-keys` node
on `/dev/input/event3`, ADC channel 1, 60 ms poll, plus a `gpio-keys` power
node:

| Physical key | Device-tree label | `linux,code` | Qt key | Stock `Config` |
|---|---|---|---|---|
| MARK (left) | `micmute` | `KEY_1` (2) | `Qt.Key_1` | `Key_AI` |
| STOP (middle) | `play` | `KEY_2` (3) | `Qt.Key_2` | `Key_Stop` |
| REC (right) | `mode` | `KEY_3` (4) | `Qt.Key_3` | `Key_Record` |
| Volume up | `volume up` | `KEY_4` (5) | `Qt.Key_4` | `Key_Up` |
| Volume down | `volume down` | `KEY_5` (6) | `Qt.Key_5` | `Key_Down` |
| Power | `gpio-keys` power | `KEY_6` (7) | `Qt.Key_6` | `Key_Power` |

The device-tree labels are generic; the stock app’s own names are AI/MARK,
Stop and Record. Community apps use the same physical `Qt.Key_1`/`2`/`3` codes,
assigned to app-specific functions.
The power key is confirmed too: the device tree has a `gpio-keys` node with
`linux,code = <0x07>` (`KEY_6`), and `DevManage::getKeyName` in the stock binary
maps `Qt.Key_6` to the internal name `KEY_POWER`. `KEY_MARK`, `KEY_REC`,
`KEY_VOL_DOWN` and friends are Sogou’s internal button names, not Linux
`input-event-codes.h` names.

### 4.2 Reading keys

- evdev: `/dev/input/event0` touch (`st16xx`), `event1` power
  (`gpio-keys`/RK8xx PMIC), `event2` headphone-jack detect, `event3` `adc-keys`.
- Qt environment used by the examples:
  `QT_QPA_EVDEV_TOUCHSCREEN_PARAMETERS=/dev/input/event0:rotate=0` and
  `QT_QPA_EVDEV_KEYBOARD_PARAMETERS=/dev/input/event3:/dev/input/event1`.
- An app can read `/dev/input/eventX` directly as root. The stock system runs
  `input-event-daemon`; its `--monitor`/`--list` modes can confirm raw codes.
  Its config is `/etc/input-event-daemon.conf` on the read-only root, so custom
  mappings need a bind mount or replacement. The full Sogou file is not public.
  The Buildroot package installs the upstream sample by default, which contains
  `[Global] listen = /dev/input/event0` and `event1`, `[Keys] MUTE = amixer -q
  set Master mute`, `[Switches] RADIO:0 = ifconfig wlan0 down`, and `[Idle]
  1h 30m = vbetool dpms off` / `reset = vbetool dpms on`; note 05 observed the
  `vbetool` reference. A published partial Sogou config instead shows
  `FN+VOLUMEUP = factory_reset_cfg`; `/usr/sbin/factory_reset_cfg` exists and
  Rockchip SDK behaviour is RECOVERY + VOLUMEUP → wipe userdata + reboot.
- Short-press actions fire on key release. The stock assistant page uses MARK
  as hold-to-record with a **500 ms** threshold. External community code
  (`Player.qml`) lets volume keys auto-repeat while the three bottom keys
  respond only to the first press; community apps implement their own
  long-press/double-click timing.
- `evtest`/`sendevent` are not in the verified tool list; uinput injection is
  unverified, though the Rockchip 4.4 kernel config has `CONFIG_INPUT_UINPUT=y`
  and `/dev/uinput` is plausible if present.

## 5. Stock-menu integration

### 5.1 Patch geometry (verified)

- The stock home menu has exactly funcIds 1–7 (录音文件, 语音备忘, 同声传译,
  对话翻译, 个人中心, 录音场景, 本机设置); the patch adds 8–14
  ([note 05 §5.1](05-run-own-apps-on-the-pen.md)).
- Stock hash `d21daad7…ce332800`: menu resource at file offset **4912517**,
  compressed size **2103**, uncompressed **8468**.
- Second stock build (Hermes-Language/E1_Research, SHA `802e70e6…`): same
  2103/8468 slot at offset **4931148**. The offset is build-specific; never
  patch a different build.
- The patcher decompresses the zlib slot, strips comments and leading
  whitespace, inserts a `ListElement` with a fresh `funcId` (8–14) and a `case`
  that POSTs `http://127.0.0.1:8767/<funcId>` with `X-E1-App: 1`, recompresses
  and zero-pads to the fixed slot.
- Install the patched binary as `/userdata/system/SogouE1` and a router as
  `/oem/SogouLunch.sh`. [`examples/e1-hello`](../examples/e1-hello/README.md)
  is the minimal tested implementation (funcId 8); `examples/e1-discovery` uses
  funcId 9/port 8768.

### 5.2 Other integration routes (external)

- Full replacement in the same writable slot: `rossihwang/freE1` (LVGL) and
  `chopinshown/sogouE1` (Qt Quick recorderd, versioned releases, SHA-256
  verified bundles, factory fallback).
- Standalone `qmlscene` with no menu integration (note 05 §2–§3).

## 6. Community pen-side HTTP APIs (external)

These are third-party projects, not installed by default and not part of e1ctl.

### 6.1 AutoAction/sougou_e1

Entry service on `127.0.0.1:8767`, POST only, header `X-E1-App: 1` mandatory:

```
/8 … /14, /launch, /music, /agent, /files, /translate, /spectrum, /tuner
```

There is **no `/exit` route**. The service spawns
`/mnt/sdcard/e1-linux/mic/start.sh <app>`, which writes `/tmp/e1-mic.enabled`
and kills `SogouE1`.

Per-app backends on `127.0.0.1:8766`:

| Backend | GET | POST |
|---|---|---|
| `agent/voice.py` | `/status`; `/audio?id=` (`X-E1-Token`) | `/result`, `/inserted` (`X-E1-Token`); `/start`, `/finish`, `/insert`, `/cancel`, `/exit`, `/enter` |
| `headset.py` | `/status` | `/start`, `/stop`, `/pair`, `/mode/mic`, `/mode/headset`, `/disconnect`, `/exit` |
| `spectrum/server.py` | 8766 `/status`; 8768 `/`, `/api/status`, `/api/latest` (`X-E1-Code`) | 8766 `/capture`, `/seconds`, `/cancel`, `/exit`; 8768 `/api/capture` |
| `tuner/server.py` | `/status` | `/mode`, `/prev`, `/next`, `/ref-up`, `/ref-down`, `/hold`, `/exit` |
| `mp3/player.py` | `/tracks`, `/status` | `/exit`, `/toggle`, `/stop`, `/mark`, `/prev`, `/next`, `/mode`, `/volume/up`, `/volume/down`, `/seek/<n>`, `/play/<n>` |
| `files/share.py` | `/status`, `/list` | `/browse`, `/start`, `/stop`, `/exit` |
| `translate/translator.py` | `/status` | `/start`, `/finish`, `/language`, `/mode`, `/cancel`, `/exit` |

### 6.2 Other projects

| Project | API |
|---|---|
| [`rossihwang/freE1`](https://github.com/rossihwang/freE1) | HTTP `0.0.0.0:8080`: `GET /` (list), `GET /<name>` (Range audio), `POST /delete` (CSRF); marks in a `.marks` sidecar; does not touch `E1-DATA.db` |
| [`chopinshown/sogouE1`](https://github.com/chopinshown/sogouE1) | Loopback `18770`: `/api/status`, `/api/files`, `/api/record`, `/api/mark`, `/api/stop`, `/api/play`, `/api/seek`, `/api/poweroff`, `/api/noise/*`, `/api/monitor/*`, `/api/wifi/*`, `/api/network/*`; RTP audio on 18772/18774/18775 |
| [`dororo42/e1-dev`](https://github.com/dororo42/e1-dev) | HTTP `0.0.0.0:18080` with token + CSRF: `GET /`, `GET /api/status`, `POST /api/control` (`start`/`stop`/`restart`) |
| [`dkworld123/Sogou-E1-Open`](https://github.com/dkworld123/Sogou-E1-Open) | Shell/Python toolkit; read-only recording export, slot switching, stock `asound.conf` |
| [`seabird000/yinloo`](https://github.com/seabird000/yinloo) | macOS host app; reads the same DB read-only from a pulled copy |

## 7. Caveats

- **Suspend** is app-driven: stock `SogouE1` writes `/sys/power/state`; a
  standalone replacement can stay awake, but the stock UI will sleep (note 05
  §1.4). RTC `/sys/class/rtc/rtc0/wakealarm` is writable.
- **Exclusive ALSA access**: `hw:2,0` is exclusive. The stock recorder and any
  app compete; e1wifi skips sync while a `.wav` is being written.
- **Root is available** (adbd runs as root), which is what makes raw
  evdev/ALSA access practical.
- **No on-device compiler**: cross-compile a static `linux/arm64` binary, or run
  Python/NumPy from the Debian chroot (note 05 §2, §4).
- The UI is software-rendered Qt; keep QML simple.
- The menu patch is version-pinned; a different `SogouE1` build must not be
  patched.
- **PulseAudio is unconfirmed**; use ALSA devices directly.
- **44.1 kHz is defective** on the PDM array; use 48 kHz.
- **No USB audio class**: the gadget exposes only MTP + ADB.

## 8. Sources

This repository: [05-run-own-apps-on-the-pen.md](05-run-own-apps-on-the-pen.md),
[06-e1wifi-uploader.md](06-e1wifi-uploader.md) §5,
[README.md](../README.md) §7,
[01-e1ctl-surface.md](01-e1ctl-surface.md) §10,
[internal/e1/recordings.go](../internal/e1/recordings.go),
[`examples/e1-hello/launch.sh`](../examples/e1-hello/launch.sh),
`examples/e1-discovery/backup-20261130-200421/SogouE1` (local binary analysis),
`testdata/golden/E1-DATA.db` (fixture).

External:

- [Hermes-Language/E1_Research](https://github.com/Hermes-Language/E1_Research)
  — stock binary, `extracted.dts`, `Key.md`, `Audio.md`, `Connect.md`,
  `File_Info.md`, `Denoise.md`.
- [Hermes-Language/Armbian_E1](https://github.com/Hermes-Language/Armbian_E1)
  — `userpatches/extracted.dts` (adc-keys and gpio-keys codes).
- [Qt 5.9 evdev keymap](https://github.com/qt/qtbase/blob/5.9/src/platformsupport/input/evdevkeyboard/qevdevkeyboard_defaultmap_p.h)
  and
  [evdev keyboard handler](https://github.com/qt/qtbase/blob/5.9/src/platformsupport/input/evdevkeyboard/qevdevkeyboardhandler.cpp).
- [gandro/input-event-daemon sample.conf](https://github.com/gandro/input-event-daemon/blob/master/docs/sample.conf)
  and
  [Buildroot package .mk](https://android-kvm.googlesource.com/buildroot/+/c9e0aa3c647996552cbf72553a57746acad7e0ba/package/input-event-daemon/input-event-daemon.mk).
- [AutoAction/sougou_e1](https://gitee.com/Auto_Action/sougou_e1) —
  [entry-service.py](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/entry-service.py),
  [agent/voice.py](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/agent/voice.py),
  [headset.py](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/headset.py),
  [spectrum/server.py](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/spectrum/server.py),
  [tuner/server.py](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/tuner/server.py),
  [mp3/player.py](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/mp3/player.py),
  [files/share.py](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/files/share.py),
  [translate/translator.py](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/translate/translator.py),
  [docs/KEYS.md](https://gitee.com/Auto_Action/sougou_e1/blob/master/docs/KEYS.md).
- [dkworld123/Sogou-E1-Open](https://github.com/dkworld123/Sogou-E1-Open) —
  [stock asound.conf](https://github.com/dkworld123/Sogou-E1-Open/blob/main/configs/asound_stock.conf),
  [E1_SLOT_SWITCH.md](https://github.com/dkworld123/Sogou-E1-Open/blob/main/docs/E1_SLOT_SWITCH.md)
  (partial `input-event-daemon.conf`),
  [SESSION_NOTES.md](https://github.com/dkworld123/Sogou-E1-Open/blob/main/docs/SESSION_NOTES.md)
  (stock Qt environment).
- [rossihwang/freE1](https://github.com/rossihwang/freE1) —
  [record formats](https://github.com/rossihwang/freE1/blob/master/hwtest/docs/record-formats.md),
  [mic geometry](https://github.com/rossihwang/freE1/blob/master/docs/MIC_ARRAY_GEOMETRY.md),
  [audio comparison](https://github.com/rossihwang/freE1/blob/master/docs/AUDIO_COMPARISON.md).
- [chopinshown/sogouE1](https://github.com/chopinshown/sogouE1) — recorderd and
  Wi-Fi audio bridge.
- [dororo42/e1-dev](https://github.com/dororo42/e1-dev),
  [seabird000/yinloo](https://github.com/seabird000/yinloo).
- Articles: [eet-china 改造（上）](https://www.eet-china.com/mp/a542732.html),
  [改造（下）](https://www.eet-china.com/mp/a542733.html),
  [什么值得买](https://post.smzdm.com/p/am9on46v/).
