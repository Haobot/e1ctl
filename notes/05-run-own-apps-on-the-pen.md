# 05 — Running our own apps on the pen

Research toward running user-built programs on the **Sogou E1** itself, not just
controlling it from the host. It combines an extended live probe of this unit on
2026-11-30, two public projects that already do this (`yinloo`, the upstream source
of the bundled `e1wifi`, and the `AutoAction/sougou_e1` mod repository), and a
survey of late-2026 community firmware work. It is research, not a decision or a
design.

“Verified” below means read on the attached pen over adb, or in the quoted
repository. “External” means documented by one of those projects but not
reproduced here. This unit is `androidboot.serialno=5304061010010361`, adb
serial `f56cd1a494a94f47`. Its `/usr/bin/SogouE1` SHA-256 is
`d21daad748015a655560fa13779e8d70442ba80c0b5b37f8c0d6b824ce332800`, exactly the
firmware version the mod project targets.

## 1. What the pen actually is

The E1 is **not Android**. It is a Rockchip Buildroot system that happens to run
`adbd`; `getprop` does not exist, and adb reports cosmetic Android identity
strings (`product:occam model:Nexus_4 device:mako`). Detection must rely on the
device tree and the database, as `internal/e1/detect.go` does.

| Fact | Value (verified) |
|---|---|
| Board | `/proc/device-tree/model` = `Rockchip RK3308 evb digital-pdm mic v13 board` |
| SoC | RK3308, 4 × Cortex-A35 (`CPU part 0xd04`), ARMv8-A, aarch64 |
| Kernel | `4.4.143 #6 SMP PREEMPT`, built 2020-06-15 with Linaro GCC 6.3.1 |
| Userland | Buildroot `2018.02-rc3-gcb9ebd9-dirty`, `ZhiyinOS 1.2.3` (`/etc/sogou/system_version.info`) |
| libc | glibc **2.26** (`/lib/ld-2.26.so`) |
| Init | BusyBox init; `/etc/inittab` runs `/etc/init.d/rcS` and respawns `/usr/bin/SogouLunchProbe.sh` |
| Memory | 502,956 kB total, no swap, `interactive` governor |
| adbd | runs as **root** (`uid=0`, `CapPrm`/`CapEff` = `0x3fffffffff`, i.e. all capabilities) |
| Screen | 320×320, 32 bpp, `/dev/fb0`; Qt 5.9.4 QML UI (`/usr/bin/SogouE1`) on `linuxfb` |
| Input | evdev: touch `event0`, physical keys `event1`/`event3`; Qt env set by `/usr/bin/SogouLunch.sh` |
| Audio | ALSA + `eq_drc_process` (PulseAudio unconfirmed); capture devices exposed (mod article: `hw:2,0`, 48 kHz/16-bit/8ch) |
| Network | Realtek Wi-Fi (`wlan0`, plus `p2p0`) via `wpa_supplicant`/`dhcpcd`; Bluetooth UART (`hci_uart.ko`) with BlueZ tools |

Storage and writability (verified):

| Path | Type | Size / free | Notes |
|---|---|---|---|
| `/` | squashfs, **ro** | 85 MB, 100 % used | cannot add files; 100 % full already |
| `/oem` (`mmcblk0p8`) | ext2, rw | 63.7 MB / 43.6 MB | writable; factory/launcher override area |
| `/userdata` (`mmcblk0p9`, also `/data`) | ext2, rw | 1008 MB / 955 MB | recordings DB, logs, e1ctl/e1wifi helpers |
| `/mnt/sdcard` (`mmcblk0p10`, also `/sdcard`) | ext2, rw | 26.6 GB / 25.2 GB | recordings, large user data |
| `/tmp`, `/run`, `/dev/shm` | tmpfs, rw | ~245 MB each | cleared on reboot |

Tooling available on the pen (verified): `busybox`/ash, `sqlite3`, `wget`,
`telnet`, `strace`, `tar`/`gzip`/`xz`/`unzip`, `sha256sum`, `chroot`, `mount`,
`start-stop-daemon`, `dbus-send`/`gdbus`, `amixer`/`aplay`/`arecord`,
`hciconfig`/`bluetoothctl`, `fbset`, `qmlscene`, Qt QML modules under
`/usr/qml`.

Not present (verified): any C/C++ compiler or make, any package manager
(`opkg`/`dpkg`/`apt`/`apk`), Python (2 or 3), Perl, Lua, Node, `curl`, an SSH
server, `ldd`/`file`/`readelf`, and `vbetool` (although
`/etc/input-event-daemon.conf` references it). Consequence: **cross-compile on
the host, or bring your own userland.**

Qt platform plugins installed: `linuxfb`, `minimal`, `offscreen`, `vnc` — no
`eglfs`, so graphics are software-rendered (`QMLSCENE_DEVICE=softwarecontext`
in `SogouLunch.sh`). A standalone QML app is therefore possible without
touching the stock UI, but it must cooperate with `SogouE1` for the framebuffer
(or replace it, §5).

### 1.1 Compute, display and graphics (verified)

| Item | Value |
|---|---|
| CPU | 4 × Cortex-A35; `cpuinfo` range 408 MHz–1.296 GHz, current `scaling_max_freq` 816 MHz, `interactive` governor |
| RAM / swap | 502,956 kB total, no swap, ~340 MB available in normal use |
| Thermal | three zones: soc 36 °C, logic 39 °C, battery 19 °C while idle on USB |
| Display path | `/dev/fb0` 320×320×32 bpp (`fbset`: `rgba 8/16,8/8,8/0,0/0`); Rockchip DRM `card0` + `renderD128` also exist |
| 3D GPU | none usable: RK3308 has no 3D GPU, and the userspace has no Mesa/EGL/GBM. `libdrm`/`libdrm_rockchip` exist for KMS/2D, not acceleration |
| Video capture | none (`/dev/video*` absent) |

### 1.2 Audio, input and sensors (verified)

| Item | Value |
|---|---|
| Microphone capture | `hw:2,0` PDM mic array: **2–8 channels**, 8–192 kHz, `S16_LE`/`S24_LE`/`S32_LE`; `hw:0,0` codec capture has the same range; loopback card 7 |
| Playback | `hw:0,0` acodec; `eq_drc_process`; ALSA loopback available (PulseAudio unconfirmed) |
| Input | touch `st16xx` (`event0`), RK8xx power key (`event1`), headphone-jack detect (`event2`), `adc-keys` MARK/STOP/REC/volume (`event3`) |
| ADC | SARADC IIO device exposes `in_voltage0_raw` … `in_voltage5_raw` under `/sys/bus/iio/devices/iio:device0/` |
| Actuators | kernel has vibrator/LED GPIO machinery, but no userspace nodes were found (`/sys/class/leds` and `timed_output` empty) |
| Camera | none |

### 1.3 Connectivity and USB (verified unless marked)

| Item | Value |
|---|---|
| Wi-Fi | two mac80211 phys: `phy0`/`wlan0` supports IBSS, managed, **AP**; `phy1`/`p2p0` adds **P2P-client/P2P-GO**. `hostapd` and `dnsmasq` are installed. AP/P2P are advertised capabilities, not exercised here |
| Bluetooth | BlueZ 5.50 with `bluetoothd`/`obexd`, `bluealsa`, `btattach`, `rtk_hciattach`; the adapter is soft-blocked until unblocked and attached over `ttyS4` (H5) |
| USB gadget | configfs UDC `ff400000.usb`; stock `/oem/.usb_config` binds **MTP + ADB** only. The init script parses UMS/NTB/ACM/UAC1/UAC2/UVC/RNDIS but creates/binds only adb and mtp (`rndis.gs4` is created, never linked). USB Ethernet/audio/video would need a custom script and matching kernel support — untested |
| Wired network | none; USB RNDIS is theoretical |

### 1.4 Stock runtime and suspend model (verified)

Running daemons: `syslogd`/`klogd`, `udevd`, hardware `watchdog`, `dbus-daemon`,
`ntpd`, `eq_drc_process`, `input-event-daemon`, `wpa_supplicant` + `dhcpcd`,
`mtp-server`, `adbd`, and the Qt UI `SogouE1`. Only `hci_uart.ko` is a module;
everything else is built into the kernel.

Suspend is **app-driven**, not kernel idle: `/usr/bin/SogouE1` contains
`AutoSleepManage` and writes `/sys/power/state`, and there is no `wake_lock`
interface. Background daemons freeze with the system; RTC
`/sys/class/rtc/rtc0/wakealarm` is writable and can schedule wakes. Replacing or
killing `SogouE1` should remove the automatic sleeper (nothing else writes
`/sys/power/state`), which is useful for always-on daemons but changes the
recorder’s behaviour.

## 2. Execution routes

1. **Shell scripts.** `/bin/sh` is BusyBox ash. Push a `.sh`, `chmod 755`, run.
   This is what `internal/assets/e1sync.sh` does today.
2. **ELF binaries, statically linked.** Must be `linux/arm64`. Static works
   immediately because there is no on-device toolchain and glibc is old;
   a dynamically linked binary must have been built against a glibc **≤ 2.26**
   sysroot, which is impractical to maintain. The bundled uploader is exactly
   this shape: `internal/assets/e1wifi-arm64` is a stripped static Go binary.
3. **Full userland via chroot.** Extract an arm64 distro rootfs under
   `/mnt/sdcard` and chroot with bound `/dev`, `/proc`, `/sys`. See §4.

Verified on this unit:

```sh
# static Go binary built on the x86_64 host
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w" -o hello-arm64 .
adb push hello-arm64 /tmp/hello-arm64
adb shell 'chmod 755 /tmp/hello-arm64; /tmp/hello-arm64'
# → hello from userland

# static HTTP daemon + host-side forward, no Wi-Fi needed
adb shell 'setsid /tmp/srv-arm64 </dev/null >/tmp/srv.log 2>&1 &'
adb forward tcp:18080 tcp:18080
curl -s http://127.0.0.1:18080/      # → hello from /tmp/srv-arm64
```

The same `setsid … </dev/null >log 2>&1 &` pattern is what `e1wifi` and
`e1sync.sh` use, so background daemons are a solved problem here.

## 3. Installing and starting code

One-off:

```sh
adb shell 'mkdir -p /userdata/app'
adb push app-arm64 /userdata/app/app        # or /mnt/sdcard, /oem
adb shell 'chmod 755 /userdata/app/app
           setsid /userdata/app/app </dev/null >/userdata/app/app.log 2>&1 &'
adb shell 'pidof app'                        # remember to kill it later
```

Persistence is the interesting part. The verified boot chain is:

```
/etc/inittab → /etc/init.d/rcS → S?? scripts → S98_lunch_init
S98_lunch_init:
  source /etc/profile.d/RkEnv.sh
  source /usr/bin/RkLunch.sh
  [ -e /oem/rockchip_test/auto_reboot.sh ] && cp it to /userdata/cfg/rockchip_test/
  source /userdata/cfg/rockchip_test/auto_reboot.sh &
```

and:

```
/etc/inittab → respawn /usr/bin/SogouLunchProbe.sh
SogouLunchProbe.sh: exec /oem/SogouLunch.sh  if present, else /usr/bin/SogouLunch.sh
/usr/bin/SogouLunch.sh:  exec /userdata/system/SogouE1  if present, else /usr/bin/SogouE1
```

So there are two independent override points on writable storage:

- **`/userdata/cfg/rockchip_test/auto_reboot.sh`** — sourced in the background
  on every boot. This is the file `e1ctl programs install hook|clock|uploader`
  writes (`internal/e1/programs.go:28-36`). It is the natural place to start
  custom daemons at boot, and `auto_reboot.sh` already contains exactly that
  kind of code.
- **`/oem/SogouLunch.sh` and `/userdata/system/SogouE1`** — override the
  launcher and the UI binary itself. This is how the mod project installs its
  patched menu (§5).

Gotchas:

- `/etc` and `/` are read-only squashfs; you cannot add `/etc/init.d/S99-myapp`.
  Root plus `CAP_SYS_ADMIN` would allow bind-mounting over paths, but prefer the
  writable partitions and the hook above.
- `e1ctl programs install hook` **overwrites** `auto_reboot.sh`. If you add
  custom lines to that file, they will be lost on the next e1ctl program
  install/uninstall. Either keep custom startup in a separate script under
  `/userdata` and append one `source` line after each e1ctl operation, or teach
  e1ctl about the extra file.
- `/oem` is writable but is also the factory-test area (`/oem/rockchip_test`,
  `/oem/AudioTest`, `.usb_config`). Back up anything you replace there.
- The screen blanks and the SoC suspends to RAM (`/sys/power/state` =
  `freeze mem`) when `SogouE1`’s `AutoSleepManage` decides to; background
  helpers freeze with it. `e1wifi` notices wake-up by comparing wall and
  monotonic clocks; RTC `/sys/class/rtc/rtc0/wakealarm` is writable by root.
  Design long-running work around suspend, use the wakealarm, or replace the UI
  (§1.4) if the machine must stay awake.
- Wi-Fi is configured on the pen; there is no host API. During this probe
  `wlan0` was `NO-CARRIER` and `wpa_state=INACTIVE`. Both phys advertise AP and
  P2P modes (§1.3) and `hostapd`/`dnsmasq` are installed, but a hotspot was not
  started here. `softapServer` is a station-side helper (it drives `wpa_cli`
  connect), not an access point.
- `adb tcpip 5555` is **not functional** on this adbd: it prints the message
  but never listens on 5555 (the binary has no `service.adb.tcp.port` code).
  The working method, verified 2026-11-30 with the pen at `192.168.3.228`, is
  to unmount `/dev/usb-ffs/adb` and restart adbd, which then listens on TCP
  5555; `/userdata/adb-tcp.sh` on the pen does start/stop/status. Treat
  adb-over-LAN as unencrypted, root, and trusted-LAN-only; it is not persistent
  across reboot. See note 03 §5.
- Root is powerful: a bad `killall`/mount can wedge the UI or the recording
  pipeline. Prefer starting/stopping only your own pids, and keep a backup of
  any vendor file you replace.

## 4. Bringing a fuller userland: Debian chroot (external)

The strongest “run our own apps” answer found is the `AutoAction/sougou_e1`
project (Gitee, retrieved 2026-11-30). It does **not** flash the pen: the stock
Buildroot kernel, screen, touch, keys, audio and Wi-Fi drivers keep working,
while a Debian 12 arm64 rootfs lives at `/mnt/sdcard/e1-linux/debian` and is
entered with `chroot`. Because this unit’s `SogouE1` hash matches their pinned
stock hash, their method applies directly to the pen on this desk.

Their install flow (`e1-debian/install.ps1`, `configure.sh`, `debian.sh`):

```sh
adb shell mkdir -p /mnt/sdcard/e1-linux/debian /mnt/sdcard/e1-linux/shared
adb push rootfs.tar.xz /mnt/sdcard/e1-linux/rootfs.tar.xz
adb shell 'sha256sum /mnt/sdcard/e1-linux/rootfs.tar.xz'     # verify before extract
adb shell 'xz -dc /mnt/sdcard/e1-linux/rootfs.tar.xz | tar -xf - -C /mnt/sdcard/e1-linux/debian'
adb shell 'sh /mnt/sdcard/e1-linux/configure.sh'             # apt policy-rc.d, no recommends
```

`debian.sh` then performs the chroot setup each time:

```sh
ROOT=/mnt/sdcard/e1-linux/debian
mount --rbind /dev  "$ROOT/dev"; mount --make-rslave "$ROOT/dev"
mount -t proc proc  "$ROOT/proc"
mount --bind /sys   "$ROOT/sys"
mount -t tmpfs -o mode=755,size=16m tmpfs "$ROOT/run"
mount --bind /mnt/sdcard/e1-linux/shared "$ROOT/shared"
cp /etc/resolv.conf "$ROOT/etc/resolv.conf"
exec chroot "$ROOT" /usr/bin/env -i HOME=/root USER=root TERM=xterm-256color \
  PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin LANG=C.UTF-8 \
  /bin/bash --login
```

A useful shortcut used by their apps: you do **not** need to be inside the
chroot to run Debian binaries. Their `launch.sh`/`entry-service.sh` invoke the
Debian interpreter directly against the stock root:

```sh
"$ROOT/lib/ld-linux-aarch64.so.1" \
  --library-path "$ROOT/lib/aarch64-linux-gnu:$ROOT/usr/lib/aarch64-linux-gnu" \
  "$ROOT/usr/bin/python3" -u /mnt/sdcard/e1-linux/mic/<backend>.py
```

This is attractive for e1ctl-style helpers: a Python/NumPy backend can run with
Debian libraries while the UI stays a normal QML page rendered by the stock
`qmlscene`.

Limits reported by the project: Debian 12 userland on a 4.4 kernel works for
their tested apps but is not a supported combination; Qt is software-rendered;
four Cortex-A35 cores are slow for ML (their offline CN↔EN sentence took ~18 s
end-to-end, with ~3.7 s model load, ~11 s Vosk decode, ~5.6 s translation); no
swap and ~340 MB available RAM. Large models are not a good fit.

## 5. Integrating into the stock menu (external, fragile)

### 5.1 Stock menu inventory (verified 2026-11-30)

Pull `/usr/bin/SogouE1` (hash `d21daad7…`), read the 4-byte big-endian size at
offset `4912517-8`, and decompress the zlib slot at `4912517` (`size-4` = 2103
bytes → 8468 bytes of QML). The stock menu is exactly seven `ListElement`s,
funcIds 1–7:

| funcId | App | Purpose |
|---|---|---|
| 1 | 录音文件 | Recordings library (upload/transcribe/delete) |
| 2 | 语音备忘 | Voice memos |
| 3 | 同声传译 | Simultaneous interpretation, split-screen mode |
| 4 | 对话翻译 | Conversation translation |
| 5 | 个人中心 | Account, cloud storage, membership/time cards |
| 6 | 录音场景 | Recording scene/mode settings |
| 7 | 本机设置 | Device settings (WLAN, Bluetooth, adb, OTA) |

The binary holds about 60 embedded QML resources in total. Scanning them for
zlib streams containing `qsTr()` shows the wider surface: recording modes
(会议/听课/采访/音乐/专访群访 360°), formats PCM 48 kHz 16-bit, PCM 48/96 kHz
24-bit and MP3 192/256 kbps, AGC/MGC/manual gain, noise-reduction modes,
Bluetooth headset and phone-app remote recording, speaker-separated cloud
transcription (needs login/network, time cards), translation hold-to-talk,
voice assistant, WLAN activation, factory reset, OTA (≥30 % battery or power),
network test and an adb toggle.

State of this unit at the check: no `/userdata/system/SogouE1`, no
`/oem/SogouLunch.sh`, no `/tmp/e1-mic.enabled`, no `/mnt/sdcard/e1-linux`; the
menu handler has cases 1–7 only and no `X-E1-App` marker. The framebuffer read
(`/dev/fb0`) returned black because the Qt UI renders through DRM, so the
inventory was taken from the binary rather than a screenshot.

### 5.2 How the mod project patches it

The mod project’s apps appear as native grid entries beside the recorder’s own
items. Mechanism (`e1-debian/mic/build-apps.py`, `patch-menu.py`):

1. `adb pull /usr/bin/SogouE1` and verify SHA-256 equals the pinned stock hash;
   the build aborts otherwise.
2. Decompress an embedded QML resource (zlib, fixed slot at offset 4912517),
   strip comments, insert `ListElement`s with `funcId` 8–14 (TWS耳机,
   音乐播放器, 语音输入, 文件管理, 中英翻译, 频谱分析, 调音器), and add a
   `case` handler that POSTs `http://127.0.0.1:8767/<funcId>`.
3. Write the patched binary to `/userdata/system/SogouE1`; `SogouLunch.sh`
   prefers it over `/usr/bin/SogouE1`.
4. Install a router at `/oem/SogouLunch.sh` (the probe script prefers it), which
   starts the app/entry service when `/tmp/e1-mic.enabled` says so, then falls
   back to the stock launcher.
5. A small Python entry service on `127.0.0.1:8767` maps funcIds to
   `/mnt/sdcard/e1-linux/mic/launch.sh`, which starts a Debian-Python backend
   and a `qmlscene` UI.

This is strictly version-pinned: the offsets and compressed slot belong to
that one `SogouE1` build. A minimal, tested implementation of exactly this flow
ships in [`examples/e1-hello/`](../examples/e1-hello/README.md) (patcher, router,
launcher, trigger daemon, installer/uninstaller). For e1ctl purposes, treat the
menu patch as a demonstration that native integration is possible, not as the
default deployment path. The standalone route (§2–§3) is safer and reversible.

## 6. What you can realistically build

| Class | Examples | Feasibility / constraints |
|---|---|---|
| Shell/CLI daemons | sync agents, exporters, MQTT/HTTP servers, cron-like jobs started from the boot hook | High; BusyBox ash or any static binary |
| QML/Qt interfaces | standalone `qmlscene` pages, patched native menu, remote view through the VNC platform plugin | High for UI; software rendering caps animation and complexity |
| Audio/signal processing | 2–8-channel capture at up to 192 kHz, FFT, tuner, VAD, wake word, local STT | Medium; CPU-bound, use the Debian chroot for NumPy, keep models small |
| Voice assistant | community firmware runs 小智AI; SenseVoice-class recognition reported | Medium/low on stock userland; needs streaming or host/phone offload |
| Media playback / sharing | FLAC player, read-only FTP/HTTP sharing, A2DP speaker | Proven by the `sougou_e1` project |
| Network services | Wi-Fi hotspot (AP mode), P2P group, adb-over-Wi-Fi, HTTP APIs | Capable; AP/P2P not exercised here; `iptables` is installed if segmentation is needed |
| Bluetooth roles | A2DP sink/source, HFP/SCO calls, SPP serial link to a PC | Possible with the installed BlueZ tools; upstream verified media, call-quality issues remain |
| System utilities | backups, updater, SARADC sensor readout, logging, status dashboard | High; root is available |
| Desktop-class workloads | browser, office suite, model training, video | No: 512 MB RAM, no 3D GPU, no camera, modest CPU |
| Replacement OS images | Armbian port (early), LineageOS 15.1 demo, custom Buildroot firmware | Possible but carries flashing risk; see §8 |

Standing constraints behind those ratings:

- **Suspend** freezes every process; work must tolerate it, use RTC wakes, or
  replace the stock UI that triggers it (§1.4).
- **Power and heat**: battery gating matters for long jobs; three thermal zones
  run warm under load and there is no fan.
- **Memory and storage**: 502 MB with no swap; ~25 GB free on `/mnt/sdcard`;
  ext2 filesystems without journaling.
- **Old kernel/libc**: Linux 4.4 and glibc 2.26; prefer static binaries and
  avoid syscalls newer than the kernel.
- **No GPU, no camera, no wired NIC**; USB gadget functions beyond MTP+ADB are
  not wired up by the vendor script.
- **Root is both the enabler and the risk**: a bad mount/kill can wedge the
  recorder pipeline.

## 7. Development and debugging loop

- **Build:** Go with `GOOS=linux GOARCH=arm64 CGO_ENABLED=0` (no toolchain
  setup); Rust with the musl target; C/C++ with `-static`. Verify with `file`
  or `go version -m`, and check dynamic dependencies on the pen with
  `/lib/ld-linux-aarch64.so.1 --list <binary>`.
- **Deploy:** push to `/userdata/e1apps`, `chmod 755`, launch detached with
  `setsid`, log under the same directory; persist via the boot hook (§3).
- **Observe:** `strace` exists on the pen; `syslogd`/`klogd` collect kernel
  messages; there is no `logcat` (not Android) and no on-device debugger.
  Serve diagnostics over HTTP and reach them with `adb forward`, or expose the
  UI through the Qt VNC plugin (`libqvnc`). `/dev/fb0` is 32-bpp RGB and can be
  dumped for screenshots when needed.
- **Test:** upstream unit tests plus `E1WIFI_*` hooks cover uploads offline;
  e1ctl’s fake-adb fixtures cover sync; then run a small on-device smoke test
  before relying on persistence.
- **Back up first:** copy `/usr/bin/SogouE1` and anything you replace under
  `/oem`; the community method for a full backup is `dd` of each eMMC partition
  to `/mnt/sdcard` followed by `adb pull`.

## 8. Alternative firmware and community projects (external)

Beyond running apps inside the stock system, several late-2026 efforts replace
or heavily patch the firmware:

| Project | Status (retrieved 2026-11-30) |
|---|---|
| [Hermes-Language/Armbian_E1](https://github.com/Hermes-Language/Armbian_E1) | Armbian build repository; its README says ALSA setup export and device-tree extraction are done, so the port is still early |
| 大弦嘈嘈 custom Buildroot firmware ([demo](https://www.bilibili.com/video/BV1UHWJ6AEbz)) | Material You-style recorder UI, LVGL, 小智AI voice assistant, auto-shutdown/lock-screen covers; v1.1 adds wireless transfer and remote recording; distributed via videos/resource stations rather than a stable public repo |
| LineageOS 15.1 / Android 8.1 ([demo](https://www.bilibili.com/video/BV1Uc1szmEM7)) | Reported booting on RK3308 with music playback and FM radio despite no GPU; no repository identified |
| Local transcription efforts | SenseVoice integration reported; a separate RSA-1024 private protocol reverse is described but not open-sourced ([write-up](https://misaka10013.cn/p/2280609992.html)) |

Flashing notes:

- The host already has `rkdeveloptool` (Arch `rkdeveloptool-git`); it currently
  finds no RockUSB device because the pen is booted normally. Reaching
  loader/maskrom mode on the E1 is **unverified** here.
- Community reports warn that writing a custom partition table can leave the
  device stuck at the logo, and that the interesting vendor assets live in
  `/oem`, while `/userdata` holds little ([WhyCan thread](https://whycan.com/t_12087_5.html)).
- The overview article summarising these projects is
  [什么值得买](https://post.smzdm.com/p/am9on46v/).

## 9. Recipes

**Static Go CLI/daemon (verified).**

```sh
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w" -o app-arm64 ./cmd/app
adb shell 'mkdir -p /userdata/e1apps'
adb push app-arm64 /userdata/e1apps/app
adb shell 'chmod 755 /userdata/e1apps/app'
adb shell '/userdata/e1apps/app --help'
```

**Start once, detached (verified).**

```sh
adb shell '(setsid /userdata/e1apps/app </dev/null >>/userdata/e1apps/app.log 2>&1 &); sleep 1; pidof app'
```

**Serve HTTP to the host without Wi-Fi (verified).**

```sh
adb shell '(setsid /userdata/e1apps/app </dev/null >>/userdata/e1apps/app.log 2>&1 &)'
adb forward tcp:18080 tcp:18080
curl http://127.0.0.1:18080/
adb forward --remove tcp:18080
```

**Boot persistence, standalone (pattern from `internal/assets/auto_reboot.sh`).**

```sh
# keep this in its own file so e1ctl's hook overwrite does not lose it
adb push my-start.sh /userdata/e1apps/my-start.sh
adb shell 'chmod 755 /userdata/e1apps/my-start.sh;
           grep -q /userdata/e1apps/my-start.sh /userdata/cfg/rockchip_test/auto_reboot.sh ||
           echo "/userdata/e1apps/my-start.sh </dev/null >>/userdata/e1apps/my-start.log 2>&1 &" >>
           /userdata/cfg/rockchip_test/auto_reboot.sh'
```

Re-check that line after any `e1ctl programs install hook`.

**Debian chroot (external).** Follow `docs/SETUP.md` and the three scripts in
§4; the rootfs archive and any third-party packages are not in the mod repo and
must be fetched by the user.

## 10. Options for e1ctl (not committed)

| Option | What it adds | Cost |
|---|---|---|
| `e1ctl run <prog> [args…]` | generic adb-shell verb for an installed static binary/script | tiny; reuses `adb.Client` |
| `e1ctl push <src> <dst>` | generic `adb push` + `chmod 755`, reusing `pushAsset` (`internal/e1/programs.go:381-405`) | tiny |
| `e1ctl programs install custom:<path>` | install a user-supplied script/binary through the existing programs status/UI | small; needs a policy for the shared hook file |
| bundle a small static RPC daemon | richer host↔pen calls than `adb shell` string quoting; HTTP over `adb forward` is already proven | medium; more surface to secure |
| a documented hook contract | e1ctl preserves unknown trailing lines in `auto_reboot.sh` across installs | small; prevents custom boot entries being clobbered |

Any such feature should keep e1ctl’s current boundary: host side never root,
device writes confined to `/userdata` unless the user explicitly opts into
`/oem` or a chroot, and secrets stay out of command lines and logs
(`README.md:269-270`).

## 11. Sources

Live probe of this unit, 2026-11-30 (adb serial `f56cd1a494a94f47`):
`/etc/os-release`, `/proc/version`, `/proc/cpuinfo`, `/proc/mounts`, `df`,
`/proc/1/cmdline`, `/etc/inittab`, `/etc/init.d/rcS`, `/etc/init.d/S98_lunch_init`,
`/usr/bin/SogouLunch.sh`, `/usr/bin/SogouLunchProbe.sh`,
`/etc/input-event-daemon.conf`, `/proc/$(pidof adbd)/environ`, `ps w`,
`sha256sum /usr/bin/SogouE1`, a read-only copy of `/usr/bin/SogouE1` with its
embedded zlib QML resources decompressed (§5.1), `/proc/bus/input/devices`,
`/proc/asound/cards`,
`aplay -l`/`arecord -l`, `arecord --dump-hw-params`, `iw dev`/`iw phy`,
`hciconfig`, `/sys/class/rfkill`, `/sys/bus/iio`, `/sys/class/thermal`,
cpufreq sysfs, `/proc/partitions`, `/dev/dri`, `fbset`,
`/etc/init.d/S50usbdevice`, `/oem/.usb_config`, `lsmod`, and the
static-binary/HTTP-forward tests in §2. Everything in the tables above comes
from those commands unless marked external.

This repository: `README.md` (§1 device facts), `internal/e1/detect.go`
(probe), `internal/e1/programs.go:28-36,196-306,381-405` (destinations,
install/start, push), `internal/assets/{e1sync.sh,auto_reboot.sh}`,
`examples/e1-hello/` (native-menu demo), `notes/01-e1ctl-surface.md`,
`notes/03-wifi-capabilities.md`, `notes/10-pen-side-app-apis.md` (condensed
interface reference).

External projects:

- yinloo (MIT) — [GitHub](https://github.com/seabird000/yinloo),
  [README](https://raw.githubusercontent.com/seabird000/yinloo/main/README.md):
  pen-side programs live only under `/userdata`; sleep-after-screen-off limit.
- AutoAction/sougou_e1 — [Gitee](https://gitee.com/Auto_Action/sougou_e1)
  (retrieved 2026-11-30): [README](https://gitee.com/Auto_Action/sougou_e1/blob/master/README.md),
  [docs/SETUP.md](https://gitee.com/Auto_Action/sougou_e1/blob/master/docs/SETUP.md),
  [e1-debian/install.ps1](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/install.ps1),
  [e1-debian/debian.sh](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/debian.sh),
  [e1-debian/mic/build-apps.py](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/build-apps.py),
  [e1-debian/mic/patch-menu.py](https://gitee.com/Auto_Action/sougou_e1/blob/master/e1-debian/mic/patch-menu.py),
  [docs/articles/01](https://gitee.com/Auto_Action/sougou_e1/blob/master/docs/articles/01-%E4%BB%8E%E%BD%95%E9%9F%B3%E7%AC%94%E5%88%B0%E5%8F%AF%E6%89%A9%E5%B1%95%E5%B9%B3%E5%8F%B0.md).
- 许同, [改造（上）](https://www.eet-china.com/mp/a542732.html),
  [改造（下）](https://www.eet-china.com/mp/a542733.html) (2026-11-29): the
  Debian 12 arm64 chroot overview, native menu fusion, FTP, TWS and the exact
  stock `SogouE1` hash.
- Community firmware survey (2026-11-29/30, status in §8):
  [什么值得买 overview](https://post.smzdm.com/p/am9on46v/),
  [Hermes-Language/Armbian_E1](https://github.com/Hermes-Language/Armbian_E1),
  [WhyCan discussion](https://whycan.com/t_12087_5.html),
  [misaka write-up](https://misaka10013.cn/p/2280609992.html).
- Android adb docs for `adb connect`/`adb forward`:
  [developer.android.com/tools/adb](https://developer.android.com/tools/adb).
