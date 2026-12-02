# e1ctl

> Other languages: [中文](README.zh-CN.md)

A single Go program that controls a **Sogou E1** recorder over **USB (adb)**.
It runs as a CLI for a human on a headless box, as a local HTTP server so Home
Assistant, a sync daemon or a web UI can drive the same operations, and as a
cross-platform desktop GUI (`e1gui`) on Linux and Windows — see
[8](#8-desktop-gui-e1gui).

Scope is USB/adb only. WiFi mailbox management (OSS credentials, heartbeat) is
deliberately out of scope; the pen-side WiFi *uploader* can still be installed
over USB.

---

## 1. Devices

### 1.1 Supported device

| | |
|---|---|
| Model | Sogou E1 AI Recorder (`搜狗 E1 录音笔`) |
| SoC | Rockchip **RK3308** (`/proc/device-tree/model` contains `RK3308`) |
| Link | USB 2.0, **adb** (Android debug bridge) |
| USB vendor | `0x2207` (Rockchip) |
| Database | `/userdata/databases/E1-DATA.db` |
| Recordings | `/mnt/sdcard/...` 16 kHz mono 16-bit WAV |

Not supported: Sogou C1 Max and generic USB recorders (they are USB mass
storage, not adb), and WiFi-only mailbox access.

### 1.2 USB identity (confirmed on real hardware)

The same physical pen enumerates with **two different product IDs** depending on
whether adb is enabled in its developer menu:

| State | USB identity | Interfaces |
|---|---|---|
| adb off (out of the box) | `2207:0001` — *Sogou E1 AI Recorder* | MTP only (`Sogou-E1-MTP`) |
| adb on | `2207:0011` — *E1 AI Recorder* | MTP + `ADB Interface` |

Only the second state is usable. Check what your pen exposes:

```sh
lsusb -d 2207:                      # or read /sys/bus/usb/devices/*/idVendor
adb devices -l
```

A device that shows up as `unauthorized` needs the pen's screen unlocked to
accept the host's RSA key.

### 1.3 Preparing the pen

1. Enable adb on the device:
   **通用设置 → 关于本机 → 连续点「MAC 地址」→ 开发者模式 → 基本设置 → adb**.
2. Keep the pen charged; a recording while the battery is low is not interrupted
   by `e1ctl`, but the pen's own WiFi uploader skips uploads below 15 %.
3. The pen suspends to RAM a few minutes after the screen goes dark. A sync that
   starts while it is asleep may see stale data; wake it with the power button.

### 1.4 Device-side layout used by e1ctl

| Path | Use |
|---|---|
| `/userdata/databases/E1-DATA.db` | recording database (journal mode `delete`, not WAL) |
| `/mnt/sdcard/<...>.wav` | original recordings |
| `/mnt/sdcard/<...>_denoise.mp3` | denoised copy, when the pen made one |
| `/userdata/e1sync/e1sync.sh` | clock helper (installed by `e1ctl programs install clock`) |
| `/userdata/e1sync/state/clock_status` | `rtc_ok` / `synced` / `estimated` |
| `/userdata/cfg/rockchip_test/auto_reboot.sh` | boot hook, sourced by the vendor's `S98_lunch_init` |
| `/userdata/e1wifi/e1wifi` | WiFi uploader (optional; needs OSS credentials) |

Writes are confined to `/userdata` (plus the vendor hook path above). `e1ctl`
never writes to a recording or to the database.

---

## 2. System configuration

### 2.1 Requirements

- Linux with `adb` on `PATH` (or set `adb_path`).
- A Go 1.26+ toolchain only for **building**; the resulting binary is static and
  has no runtime dependencies.
- A user account that may open the USB device (see 2.2). **Do not run as root.**

Install adb:

| Distro | Command |
|---|---|
| Debian / Ubuntu | `sudo apt install android-tools-adb` |
| Fedora | `sudo dnf install android-tools` |
| Arch / Omarchy | `sudo pacman -S android-tools` |

### 2.2 USB permissions (udev)

Without a rule, only root can open the pen. The rule that ships in this repo
matches the whole Rockchip vendor (`2207`), so it covers both USB modes in 1.2:

```sh
sudo install -Dm644 systemd/99-e1-adb.rules /etc/udev/rules.d/99-e1-adb.rules
sudo udevadm control --reload
sudo udevadm trigger --subsystem-match=usb --attr-match=idVendor=2207
```

Then unplug and replug the pen. The rule grants group `adbusers` (Arch/Omarchy)
access; on Debian/Ubuntu, change `GROUP="adbusers"` to `GROUP="adb"` and make
sure your user is in that group (`usermod -aG adb $USER`, then re-login).

Verify:

```sh
ls -l /dev/bus/usb/001/$(cat /sys/bus/usb/devices/1-8/devnum)   # should be group-writable
groups | tr ' ' '\n' | grep -E 'adbusers|^adb$'
adb devices -l                                                  # should list the pen
```

If `e1ctl` reports *"adb lists no device"*, the cause is one of: adb not
installed, the pen in MTP-only mode (1.3), a missing udev rule, or the adb
daemon needing a restart (`adb kill-server && adb start-server`).

### 2.3 Host layout

| Path | Purpose | Created by |
|---|---|---|
| `~/.config/e1ctl/config.yaml` | configuration (optional; defaults work) | you |
| `~/.local/share/e1ctl/e1.db` | SQLite state (devices, recordings, jobs, sets) | `e1ctl` |
| `~/Music/E1录音/搜狗E1/yyyy-MM/` | copied audio | `e1ctl` (`0755`) |

Override the state/audio roots with `E1CTL_STORE_PATH` / `E1CTL_AUDIO_DIR` (see
3.2), and the config file with `--config` or `E1CTL_CONFIG`.

### 2.4 Running as a service (systemd)

A user unit ships in `systemd/e1ctl.service`. It serves the HTTP API on
`127.0.0.1:8787`, runs as your user, and writes only to the audio dir and the
state dir:

```sh
mkdir -p ~/.config/systemd/user
install -m644 systemd/e1ctl.service ~/.config/systemd/user/e1ctl.service
systemctl --user daemon-reload
systemctl --user enable --now e1ctl
systemctl --user status e1ctl
curl -s http://127.0.0.1:8787/healthz
```

For a **system** unit (headless box with no logged-in user), install to
`/etc/systemd/system/`, set `User=` to the account that owns the USB device, and
add `Environment=E1CTL_AUDIO_DIR=/var/lib/e1ctl/audio` if you want a shared
folder.

To sync once at boot instead of serving, replace `ExecStart` with
`/usr/bin/e1ctl sync` and use a timer or `Type=oneshot`.

### 2.5 Network and exposure

- The API binds **loopback by default**. A non-loopback bind refuses to start
  unless `server.auth_token` is set; non-loopback clients must then send
  `Authorization: Bearer <token>`.
- The API is plaintext HTTP. For remote use, put it behind a TLS reverse proxy
  (nginx/Caddy) and keep the bind on loopback.
- No ports need to be opened for USB syncing; the pen's WiFi features are
  optional and only touch Aliyun OSS from the pen itself.
- **mDNS discovery is opt-in.** With `mdns.enabled: true`, a non-loopback bind
  and a token, `e1ctl serve` advertises `_e1ctl._tcp` on the LAN so the pen
  client can find the host. The token is never published. `e1ctl discover`
  browses the same service from the host. The pen must be able to reach the
  API port, so open it in the host firewall (for example
  `sudo ufw allow 8787/tcp`).
- **Network-pen discovery is opt-in.** With `pen.enabled: true`, `e1ctl serve`
  browses `_e1pen._tcp` and lists the pens it finds in `/v1/pens`.
  `pen.auto_connect` is a separate switch: `adb connect` is unencrypted root on
  the LAN, so it defaults off and `pen.allow` can restrict it to known serials.

### 2.6 Omarchy shell plugin

`omarchy/taweili.e1ctl` is an [Omarchy](https://github.com/basecamp/omarchy)
shell plugin: a bar widget plus a recordings-first panel for the pen. It talks
only to e1ctl's **loopback** HTTP API, so it needs no extra exposure and never
runs as root.

Requirements: e1ctl 0.2.0 or newer at `/usr/bin/e1ctl` (`make install`), the
user service from 2.4 running (`systemctl --user enable --now e1ctl`), and
`curl`. If the shipped unit is used, fix its sandbox first so it can write
`~/.local/share/e1ctl` — see 2.4.

```sh
omarchy/install-plugin.sh              # copy to ~/.config/omarchy/plugins + add to the right bar section
omarchy/install-plugin.sh --no-layout  # install only
make install-plugin                    # same as the first form
omarchy restart shell                   # Quickshell caches QML; reload so the new code is compiled
omarchy plugin validate ~/.config/omarchy/plugins/taweili.e1ctl
```

The bar shows a single cassette glyph (`󰧔`) that dims when the service is
down and spins with `i/N` during a sync; battery, clock and WiFi live in the
tooltip. The panel carries a battery ring, one-tap **Sync**, filter pills and
day-grouped recording cards with generated covers and mini waveforms, plus a
folded **Advanced** section (programs, device details, service controls).
Left click and right click toggle the panel, middle click refreshes; full
keyboard shortcuts are in the plugin's own README.

Plugin settings, read from its `shell.json` entry or
`omarchy bar set taweili.e1ctl <key> <value>`:

| Key | Default | Meaning |
|---|---|---|
| `server` | `http://127.0.0.1:8787` | e1ctl API base URL |
| `device` | `""` | adb serial; empty = the first E1 found |
| `refreshIntervalSec` | `60` | bar refresh, minimum 15 |
| `minDurationSec` | `10` | sync minimum recording length |
| `notifyOnSync` | `true` | notification when a sync finishes |
| `icon` | `󰧔` | bar glyph |
| `audioDir` | `~/Music/E1录音` | shown for **Reveal**; never written to |

The original design is archived in `notes/archive/02-omarchy-plugin-design.md`;
run the plugin tests with `node --test omarchy/taweili.e1ctl/tests/` (a fixture
server stands in for e1ctl, so no pen is needed).

---

## 3. e1ctl configuration

### 3.1 Config file

`~/.config/e1ctl/config.yaml` (or `$XDG_CONFIG_HOME/e1ctl/config.yaml`, or
`--config PATH`). A missing file is fine — defaults are used. Copy the example:

```sh
cp config.example.yaml ~/.config/e1ctl/config.yaml
```

| Key | Default | Meaning |
|---|---|---|
| `adb_path` | `adb` | adb binary or full path |
| `device` | `""` | adb serial; empty = first E1 found |
| `audio_dir` | `~/Music/E1录音` | root of the copied audio tree |
| `device_name` | `搜狗E1` | folder name under `audio_dir` |
| `min_duration_sec` | `10` | shorter recordings are recorded as handled |
| `sync_on_start` | `true` | sync when `e1ctl serve` starts |
| `sync_clock` | `true` | set the pen's clock from this machine when it is clearly wrong |
| `clock_max_drift` | `1m` | how far off the pen's clock may be before it is corrected |
| `timezone` | `Asia/Shanghai` | zone used to parse the pen's `createTime` |
| `db_mode` | `pull` | `pull` the database, or `live` query the pen's sqlite3 (falls back to pull) |
| `server.addr` | `127.0.0.1:8787` | HTTP bind |
| `server.auth_token` | `""` | required for a non-loopback bind |
| `server.request_timeout` | `30s` | per-request timeout |
| `mdns.enabled` | `false` | advertise `_e1ctl._tcp` from `e1ctl serve` |
| `mdns.service` | `_e1ctl._tcp` | DNS-SD service type |
| `mdns.instance` | `""` | instance label; empty = sanitized hostname |
| `mdns.domain` | `local.` | DNS-SD domain |
| `mdns.interface` | `""` | interface to advertise on; empty = default route |
| `mdns.ipv6` | `false` | also advertise/resolve IPv6 |
| `mdns.txt` | `{}` | extra TXT pairs; `path`, `version`, `auth` are built-in |
| `pen.enabled` | `false` | browse `_e1pen._tcp` from `e1ctl serve` |
| `pen.service` | `_e1pen._tcp` | DNS-SD service type |
| `pen.domain` | `local.` | DNS-SD domain |
| `pen.interface` | `""` | interface to browse on; empty = default route |
| `pen.auto_connect` | `false` | `adb connect` newly seen network pens |
| `pen.connect_timeout` | `5s` | wait for a network pen to come online |
| `pen.allow` | `[]` | optional SN allowlist; empty = every advertiser |
| `pen.ttl` | `1h` | forget a network pen after this silence |
| `store_path` | `~/.local/share/e1ctl/e1.db` | SQLite state |
| `log_level` | `info` | debug/info/warn/error |
| `pull_timeout` | `1800s` | one file pull |
| `adb_timeout` | `120s` | every other adb call |

Paths support a leading `~`.

### 3.2 Environment overrides

Every key has an `E1CTL_*` equivalent; the environment wins:

| Variable | Overrides |
|---|---|
| `E1CTL_ADB_PATH` | `adb_path` |
| `E1CTL_DEVICE` | `device` |
| `E1CTL_AUDIO_DIR` | `audio_dir` |
| `E1CTL_DEVICE_NAME` | `device_name` |
| `E1CTL_MIN_DURATION_SEC` | `min_duration_sec` |
| `E1CTL_SYNC_ON_START` | `sync_on_start` (`true`/`false`) |
| `E1CTL_SYNC_CLOCK` | `sync_clock` (`true`/`false`) |
| `E1CTL_CLOCK_MAX_DRIFT` | `clock_max_drift` (duration) |
| `E1CTL_TIMEZONE` | `timezone` |
| `E1CTL_DB_MODE` | `db_mode` |
| `E1CTL_STORE_PATH` | `store_path` |
| `E1CTL_LOG_LEVEL` | `log_level` |
| `E1CTL_PULL_TIMEOUT` | `pull_timeout` |
| `E1CTL_SERVER_ADDR` | `server.addr` |
| `E1CTL_AUTH_TOKEN` | `server.auth_token` |
| `E1CTL_MDNS_ENABLED` | `mdns.enabled` (`true`/`false`) |
| `E1CTL_MDNS_SERVICE` | `mdns.service` |
| `E1CTL_MDNS_INSTANCE` | `mdns.instance` |
| `E1CTL_MDNS_DOMAIN` | `mdns.domain` |
| `E1CTL_MDNS_INTERFACE` | `mdns.interface` |
| `E1CTL_MDNS_IPV6` | `mdns.ipv6` (`true`/`false`) |
| `E1CTL_PEN_ENABLED` | `pen.enabled` (`true`/`false`) |
| `E1CTL_PEN_SERVICE` | `pen.service` |
| `E1CTL_PEN_DOMAIN` | `pen.domain` |
| `E1CTL_PEN_INTERFACE` | `pen.interface` |
| `E1CTL_PEN_AUTO_CONNECT` | `pen.auto_connect` (`true`/`false`) |
| `E1CTL_PEN_CONNECT_TIMEOUT` | `pen.connect_timeout` (duration) |
| `E1CTL_PEN_TTL` | `pen.ttl` (duration) |
| `E1CTL_CONFIG` | config file path |
| `E1CTL_OSS_ENDPOINT`, `E1CTL_OSS_BUCKET`, `E1CTL_OSS_KEY_ID`, `E1CTL_OSS_KEY_SECRET` | uploader credentials |
| `E1CTL_OSS_FILE` | read those credentials from a `0600` JSON file instead |

Secrets are read from the environment or a `0600` file — never from the YAML and
never from logs.

---

## 4. Pen-side programs

`e1ctl programs list` reports whether each helper is present and matches the copy
embedded in the binary. Scripts are compared by **MD5**; the uploader by the
**version** in its log.

```sh
e1ctl programs list
e1ctl programs install clock      # e1sync.sh + boot hook, then start it
e1ctl programs install hook       # boot hook only (repair after a firmware change)
e1ctl programs install uploader   # needs OSS credentials in the environment
e1ctl programs start clock
e1ctl programs uninstall clock
```

- **clock** keeps the pen's clock right after a battery drain, and writes the
  `clock_status` that `e1ctl status` and the `timeUncertain` flag read. It runs
  `ntpd` when the pen is on WiFi and syncs at most every 6 h.

The pen's WiFi is configured on the pen itself, not by e1ctl. When it has no
network, e1ctl still keeps the clock right: on every connection it compares the
pen's clock with this host's and, if the pen is off by more than
`clock_max_drift` (or reports `estimated`, i.e. a drained RTC), it sets the pen
from the host and writes the RTC back in UTC. A pen already within tolerance is
left untouched, so a network-synced pen is never disturbed. Set `sync_clock:
false` to turn this off.
- **hook** makes the clock script (and the uploader, if installed) start on
  every boot.
- **uploader** is optional. Without credentials `e1ctl` refuses to write a
  `config.json` rather than push a broken one.

---

## 5. First sync walkthrough

1. Finish 1.3 and 2.2, then `e1ctl detect` and `e1ctl status`.
2. `e1ctl list` to see what is on the pen.
3. `e1ctl sync --dry-run` to see the plan without copying.
4. `e1ctl sync` for real.

Recordings already on the pen at its **first connection** are marked `before`
and are not auto-copied, so a newly adopted pen does not produce a surprise
backlog. Take one deliberately with `e1ctl pull <id>`; from then on every
`e1ctl sync` copies only what is new.

Files land in `<audio_dir>/<device_name>/yyyy-MM/<basename>.wav`, with the
denoised copy beside it as `<stem>.mp3` when the pen made one. A 备忘
(`recordType 7`) keeps only its denoised mp3 on the pen — there is no wav — so
e1ctl copies that mp3 as the recording itself. Every copy is
written to `.part` and renamed only when complete, so an unplugged cable never
leaves a truncated file under its real name. A file already present with the
same size is left alone, which makes re-runs idempotent.

---

## 6. CLI

```
e1ctl detect                     # list E1 devices found over adb
e1ctl status                     # battery, clock, WiFi, uploader, free space
e1ctl list [--json] [--since …]  # recordings on the pen, with sync state
e1ctl sync [--min-duration N] [--dry-run] [--device SERIAL]
e1ctl pull <id> [--output DIR]   # copy one recording
e1ctl programs list|install|uninstall|start <clock|uploader|hook>
e1ctl serve [--addr 127.0.0.1:8787]
e1ctl discover [--service _e1ctl._tcp] [--domain local.] [--interface IF] [--timeout 5s]
e1ctl pens [--json]                  # the server's pen registry
e1ctl connect <ip:port>              # manual `adb connect` to a network pen
e1ctl version
```

Exit codes: `0` ok, `1` operational error (no device, adb missing), `2` usage.
`--json` (global) emits machine-readable output.

---

## 7. HTTP API

Go 1.22 pattern routing, no framework.

```
GET  /healthz
GET  /v1/devices
GET  /v1/status[?device=SERIAL]
GET  /v1/recordings?since=<RFC3339>&limit=N[&device=SERIAL]
GET  /v1/recordings/{id}
GET  /v1/recordings/{id}/audio        # streamed, Content-Disposition
POST /v1/sync                          # {"min_duration_sec":10,"dry_run":false,"device":SERIAL}
GET  /v1/jobs[/<id>]                   # each job carries its pen's `device` serial
GET  /v1/pens                          # the registry (needs pen.enabled)
GET  /v1/pens/{serial|sn}
POST /v1/pens/{serial|sn}/connect      # manual `adb connect` for a network pen
DELETE /v1/pens/{serial|sn}            # forget, and disconnect a network pen
GET  /v1/programs[?device=SERIAL]
POST /v1/programs/{kind}/install       # kind: clock | uploader | hook
POST /v1/programs/{kind}/start         # kind: clock | uploader
DELETE /v1/programs/{kind}             # kind: clock | uploader | hook
GET  /v1/events                        # SSE: sync progress + pen-added/removed/reachable
```

`POST /v1/sync` is asynchronous: it returns a job id immediately; progress is
read from `/v1/jobs/<id>` or `/v1/events`.

```sh
curl -s http://127.0.0.1:8787/v1/status
curl -s -XPOST -d '{}' http://127.0.0.1:8787/v1/sync
curl -sN http://127.0.0.1:8787/v1/events
```

With `pen.enabled: true`, `/v1/pens` lists the registry: network pens discovered
over `_e1pen._tcp` and the pens adb reports over USB. `/v1/events` also carries
`pen-added`, `pen-removed`, `pen-reachable` and `pen-unreachable` events, with
the pen under `fields.pen`. `POST /v1/pens/<key>/connect` performs a manual
`adb connect`; `pen.auto_connect` does the same automatically for allowed serials,
reconnects a known SN from the store, and logs/notify-sends on the first
connection. A second `POST /v1/sync` for the same pen is refused with 409.

---

## 8. Desktop GUI (e1gui)

`e1gui` is a desktop front end for the same engine, built with
[go-gui](https://github.com/go-gui-org/go-gui). One CGO-free Go binary runs on
Linux and Windows. It attaches to an already-running `e1ctl serve` when there
is one, otherwise it starts the engine in-process on `server.addr`. Running it
needs no root/admin privileges and no systemd unit.

### 8.1 Build

A Go 1.26+ toolchain is needed only to build; both targets are
`CGO_ENABLED=0`, so they cross-compile from any machine:

```sh
make gui            # ./e1gui      (linux/amd64)
make gui-windows    # ./e1gui.exe  (windows/amd64, GUI subsystem)
make gui-package    # both
./e1gui --version
```

On Linux the binary opens X11/Wayland at run time instead of linking them:
`GOGUI_WAYLAND=0` forces X11 on a Wayland desktop and `GOGUI_RENDERER=soft`
uses the CPU renderer when no GPU context is available. The Windows build also
falls back to the software renderer automatically, or honours
`GOGUI_RENDERER=soft`.

### 8.2 Run on Linux

At startup it checks the prerequisites and shows the setup state for anything
missing:

1. **adb** — install Android platform-tools and put `adb` on `PATH`:
   `sudo pacman -S android-tools` (Arch/Omarchy), `sudo apt install
   android-tools-adb` (Debian/Ubuntu) or `sudo dnf install android-tools`.
2. **USB access** — install the udev rule from 2.2 (`adbusers`; Debian/Ubuntu
   uses group `adb`), reload udev and replug the pen.
3. **A graphical session** — X11 or Wayland, with `GOGUI_RENDERER=soft` as the
   fallback when GL is unavailable.

Then start it:

```sh
./e1gui                                 # attach to e1ctl serve, else start embedded
./e1gui --connect http://host:8787      # attach to a specific server
./e1gui --config ~/.config/e1ctl/config.yaml
```

If `server.addr` (default `127.0.0.1:8787`) is busy, the embedded engine picks
another loopback port and shows the actual URL in **Advanced**. A second launch
prints `e1gui is already running` and exits; the first instance owns the engine
and the store. Quit from the tray menu — closing the window hides to the tray
when minimize-to-tray is on.

### 8.3 Run on Windows

Copy `e1gui.exe` to the PC (build it there, or cross-build with
`make gui-windows`), then prepare the recorder:

1. Install Google's **platform-tools** and put `adb.exe` on `PATH`, or point
   `E1CTL_ADB_PATH` at it (for example
   `E1CTL_ADB_PATH=C:\platform-tools\adb.exe`).
2. Enable adb on the pen (1.3) and plug it in.
3. Give the recorder's **ADB Interface** (USB `VID_2207&PID_0011`) a WinUSB
   driver with [zadig](https://zadig.akeo.ie/): *Options → List All Devices*,
   select the E1's ADB Interface and replace its driver with **WinUSB**. This
   one-time step needs administrator rights and cannot be done by the app.
4. Start `e1gui.exe`.

Double-clicking is enough; `-H=windowsgui` means no console window is opened
(a build without that flag pops a terminal behind the window). The same
single-instance rule applies.

### 8.4 Paths and configuration

`e1gui` reads the same configuration as `e1ctl` (3.1); only the per-user
defaults differ:

| | Linux | Windows |
|---|---|---|
| Config | `~/.config/e1ctl/config.yaml` (`$XDG_CONFIG_HOME` respected) | `%AppData%\e1ctl\config.yaml` |
| Store | `~/.local/share/e1ctl/e1.db` (`$XDG_DATA_HOME` respected) | `%LocalAppData%\e1ctl\e1.db` |
| Audio | `~/Music/E1录音` | `%USERPROFILE%\Music\E1录音` |

Override them with `--config`, `E1CTL_CONFIG`, `E1CTL_STORE_PATH`,
`E1CTL_AUDIO_DIR` and the other `E1CTL_*` variables from 3.2. UI preferences
(language 中文 / English, theme, minimize-to-tray, filter) are stored separately
by go-gui under the app id `e1gui`. The UI font is chosen per platform (Noto
Sans CJK SC on Linux, Microsoft YaHei on Windows, PingFang SC on macOS); see
`docs/e1gui.md`.

### 8.5 Troubleshooting

| Symptom | Fix |
|---|---|
| Setup shows **安装 adb** | install platform-tools; check `PATH` or `E1CTL_ADB_PATH` |
| USB step stays red / `adb devices` is empty | Linux: udev rule and group (2.2); Windows: zadig WinUSB driver |
| black window or `ErrNoGPUContext` | `GOGUI_RENDERER=soft ./e1gui` |
| rendering problems on Wayland | `GOGUI_WAYLAND=0 ./e1gui` |
| `e1gui is already running` | an instance already owns the engine; use it or quit it from the tray |
| sync does not start | check **Advanced** for the actual API URL and the log tail |

The design and implementation notes live in `notes/14-e1gui-design.md` and
`docs/e1gui.md`.

---

## 9. Behaviour reproduced from the macOS app

| Behaviour | Detail |
|---|---|
| Detection | `adb devices`, then one probe per serial; accept only `RK3308` + a database |
| Recording list | pull `E1-DATA.db`, query `record_table` with `recordType != 8` and a wav path, plus 备忘 (recordType 7), whose only file is the denoised mp3 |
| Freshness | `durationSec > 0`, `>= min_duration_sec`, not already copied, last written ≥ 60 s ago |
| Idempotency | one job per `e1:<sn>:<primaryPath>`; the handled set is keyed by file name; `.part` + size check |
| First sight | recordings present on first connection are marked `before` |
| Time uncertainty | year < 2024 or `clock_status == estimated` |
| Pen clock | compared with this host on every connection; set from the host when off by more than `clock_max_drift` or `estimated` |
| Destination | `<audio_dir>/<device>/yyyy-MM/<basename>`, oldest first |
| Pen programs | clock script and hook by MD5; uploader by version from its log |
| Uploader notice | copied paths are appended to `/userdata/e1wifi/state/uploaded` |

## 10. Security notes

- **No shell interpolation of device-supplied strings.** Paths from the
  database are validated (absolute, under `/mnt/sdcard` or `/userdata`, no
  `..`, no shell metacharacters) and encoded before they reach a device shell
  command.
- **Least privilege.** Do not run as root; a udev rule and the `adbusers`/`adb`
  group are enough. The systemd unit runs as the user and writes only to the
  audio dir and `~/.local/share/e1ctl`.
- **Loopback first.** A non-loopback bind requires a token, and the API is
  plaintext HTTP.
- **Filesystem safety.** The audio dir is created `0755`; `.part` files are
  removed on failure or cancellation.

## 11. State

SQLite at `~/.local/share/e1ctl/e1.db` (pure-Go driver, WAL mode): known
devices, recordings with their local path and status, jobs, and the per-device
`handled` / `before` / `clock_off` sets. Re-running after a crash does not
duplicate files or re-copy.

## 12. Troubleshooting

| Symptom | Cause / fix |
|---|---|
| `adb lists no device` | adb missing; pen still MTP-only (1.3); udev rule not installed (2.2); restart the adb daemon |
| `unauthorized` | unlock the pen and accept the host key |
| `none is an RK3308 with E1-DATA.db` | the serial is not an E1, or the pen's database is missing |
| `clock: unknown` | `/userdata/e1sync` not installed — run `e1ctl programs install clock` |
| `clock: estimated` | the pen's hardware clock was reset; e1ctl sets it from this host on the next connection, or the helper corrects it once the pen joins WiFi |
| a recording is skipped | still recording (`duration 0`), too short, modified < 60 s ago, or marked `before` at first sight |
| a copy stops halfway | the `.part` file is removed; re-run `e1ctl sync` |

## 13. Build and test

The pen-side uploader source is vendored at `pen/e1wifi` (from
[yinloo](https://github.com/seabird000/yinloo), MIT; see
`THIRD_PARTY_LICENSES.md`). `./build.sh` rebuilds
`internal/assets/e1wifi-arm64` from it by default, cross-compiling with Go —
no separate toolchain is needed:

```sh
./build.sh                  # rebuild the arm64 uploader, then build e1ctl
SKIP_UPLOADER=1 ./build.sh  # keep the prebuilt internal/assets/e1wifi-arm64
PEN_DIR=/path/to/yinloo/pen ./build.sh   # build from an upstream checkout
make pen-uploader           # rebuild/embed just the uploader
make refresh-uploader       # same target under its old name
make check-uploader         # verify arch and version against pen/e1wifi
go build ./cmd/e1ctl        # host build only, uses the current asset
make install                # binary, systemd unit, udev rule, example config
```

The `e1ctl` binary is static and embeds the pen-side programs (`e1sync.sh`,
`auto_reboot.sh`, `e1wifi-arm64`), so a deployed host needs nothing else.

Go cross-compilation for other pen programs also needs nothing beyond the Go
toolchain:

```sh
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o app-arm64 .
```

For C/C++, link `-static`: the pen runs glibc 2.26, so a dynamic binary built
against a current distro sysroot will fail there (see note 05).

```sh
go test ./...           # e1ctl packages + vendored pen/e1wifi tests
make pen-discovery-test   # nested examples/e1-discovery/discover module
make pen-discovery-build  # static arm64 pen binary at examples/e1-discovery/discover-arm64
go test -race ./...
BUILD_FIXTURE=1 go test ./internal/e1 -run TestBuildFixture   # regenerate fixtures
```

The tests drive a **fake adb** shell script (`testdata/fakeadb/`) that answers
the probe and component commands from fixtures, plus a synthetic
`E1-DATA.db`; no hardware is needed.

## 14. Licence

**GPL-3.0-or-later** — see `LICENSE`. Every Go source file carries an
`SPDX-License-Identifier: GPL-3.0-or-later` line.

Some embedded assets and behaviour come from the companion
[yinloo](https://github.com/seabird000/yinloo) project, which is MIT-licensed;
those files keep their MIT terms (`internal/assets/*.sh`, the `e1wifi-arm64`
binary built from `yinloo/pen/e1wifi`). See `THIRD_PARTY_LICENSES.md` for the
full notices.

## 15. Layout
```
cmd/e1ctl/            CLI and HTTP server entry point
cmd/e1gui/            desktop GUI entry point (Linux + Windows)
internal/adb/         adb exec wrapper (timeouts, cancellation, no shell strings)
internal/config/      YAML + environment configuration, path expansion
internal/e1/          detect, status, recordings, pull, programs, clock
internal/store/       SQLite jobs/recordings/handled sets
internal/sync/        idempotent sync worker + event stream
internal/server/      HTTP API, auth, SSE
internal/mdns/        mDNS/DNS-SD advertisement and address selection
internal/cli/         cobra command tree
internal/gui/         GUI app: engine attach/start, views, tray, settings
internal/assets/      embedded e1sync.sh, auto_reboot.sh, e1wifi-arm64
testdata/             fake adb, synthetic database, golden JSON
examples/e1-hello/   native-menu demo app
examples/e1-discovery/ pen-side mDNS browser and remote-control app
omarchy/              Omarchy shell plugin (bar widget + recordings panel)
```
