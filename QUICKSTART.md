# e1ctl quick start

> Other languages: [中文](QUICKSTART.zh-CN.md)

Get a recording off your **Sogou E1** and onto your computer. This is the
shortest path; the full reference is [README.md](README.md).

## 1. What you need

- A **Sogou E1 AI Recorder** (Rockchip RK3308, linked over adb) — see
  [README §1](README.md#1-devices).
- A Linux or Windows computer.
- `adb` (Android platform-tools) on `PATH`.
- USB access to the pen — a udev rule, **not root** (step 4).
- Optional: a graphical session for the desktop GUI (`e1gui`, step 8).

## 2. Prepare the pen

1. Enable adb on the device:
   **通用设置 → 关于本机 → 连续点「MAC 地址」→ 开发者模式 → 基本设置 → adb**.
2. Keep the pen charged. `e1ctl` does not interrupt a recording at low battery,
   but the pen's own WiFi uploader skips uploads below 15 %.
3. The pen suspends to RAM a few minutes after the screen goes dark. Wake it
   with the power button before a sync, or the sync may read stale data.

## 3. Install adb

| Distro | Command |
|---|---|
| Debian / Ubuntu | `sudo apt install android-tools-adb` |
| Fedora | `sudo dnf install android-tools` |
| Arch / Omarchy | `sudo pacman -S android-tools` |

On Windows, install Google's **platform-tools** and put `adb.exe` on `PATH`, or
point `E1CTL_ADB_PATH` at it (for example
`E1CTL_ADB_PATH=C:\platform-tools\adb.exe`).

## 4. Grant USB access (Linux)

Without a rule, only root can open the pen. Install the rule from this repo:

```sh
sudo install -Dm644 systemd/99-e1-adb.rules /etc/udev/rules.d/99-e1-adb.rules
sudo udevadm control --reload
sudo udevadm trigger --subsystem-match=usb --attr-match=idVendor=2207
```

Then unplug and replug the pen. The rule grants group `adbusers` (Arch/Omarchy);
on Debian/Ubuntu, change `GROUP="adbusers"` to `GROUP="adb"` and add your user
to that group (`usermod -aG adb $USER`, then re-login).

Verify:

```sh
adb devices -l                                                  # should list the pen
groups | tr ' ' '\n' | grep -E 'adbusers|^adb$'
```

If `e1ctl` reports *"adb lists no device"*, see
[README §11](README.md#11-troubleshooting).

## 5. Build e1ctl

```sh
go build ./cmd/e1ctl        # host binary in the current directory
sudo make install           # /usr/bin/e1ctl + udev rule + user unit + example config
```

`sudo make install` also drops the udev rule and the systemd user unit in place,
so steps 4 and 9 are done for you. See [README §12](README.md#12-build-and-test)
for cross-compilation and packaging.

## 6. Check the connection

```sh
e1ctl detect        # lists E1 devices found over adb
e1ctl status        # battery, clock, WiFi, uploader, free space
e1ctl list          # recordings on the pen, with sync state
```

## 7. Your first sync

```sh
e1ctl sync --dry-run    # the plan, without copying
e1ctl sync              # copy new recordings
```

Recordings already on the pen at its **first connection** are marked `before`
and are not auto-copied, so a newly adopted pen does not produce a surprise
backlog. Take one deliberately with `e1ctl pull <id>`; from then on every
`e1ctl sync` copies only what is new.

Files land in `<audio_dir>/<device_name>/yyyy-MM/<basename>.wav` — by default
`~/Music/E1录音/搜狗E1/yyyy-MM/` — with the denoised copy beside it as
`<stem>.mp3` when the pen made one. Copies are written to `.part` and renamed
only when complete, and a file already present with the same size is skipped, so
re-runs are idempotent. Configuration keys are in
[README §3](README.md#3-e1ctl-configuration).

## 8. Run the desktop GUI (optional)

`e1gui` is the same engine in a window. It attaches to a running `e1ctl serve`
when there is one, otherwise it starts the engine in-process.

Build from the repo:

```sh
make gui            # ./e1gui      (linux/amd64)
make gui-windows    # ./e1gui.exe  (windows/amd64, GUI subsystem)
make gui-package    # both
./e1gui --version
```

Run on Linux:

```sh
./e1gui                                 # attach to e1ctl serve, else start embedded
./e1gui --connect http://host:8787      # attach to a specific server
./e1gui --config ~/.config/e1ctl/config.yaml
```

`e1gui` checks the prerequisites at startup and shows a setup state for anything
missing (adb, USB access, a graphical session). If `server.addr` is busy, the
embedded engine picks another loopback port and shows the actual URL in
**Advanced**. A second launch prints `e1gui is already running` and exits; the
first instance owns the engine and the store. Quit from the tray menu. Paths,
configuration and troubleshooting are in [README §7](README.md#7-desktop-guie1gui).

Run on Windows: copy `e1gui.exe` to the PC, install platform-tools, enable adb
on the pen, then give the recorder's **ADB Interface** (USB `VID_2207&PID_0011`)
a WinUSB driver with [zadig](https://zadig.akeo.ie/) — *Options → List All
Devices*, select the E1's ADB Interface, replace the driver with **WinUSB**. This
one-time step needs administrator rights. Then start `e1gui.exe`. See
[README §7](README.md#7-desktop-guie1gui) for the details.

**macOS:** `app/` is a Wails `.app` for the same engine, built from source on the
Mac that will run it (CGO; Apple silicon or Intel) — it is **not** in the release
archives:

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@latest   # once
cd app && wails build -platform darwin
open build/bin/e1app.app
```

Besides sync, its rows preview a recording in the app, rename it, and open an
**AI** dialog that transcribes offline (SenseVoiceSmall, downloaded on first use)
and summarises with a local Ollama or the DeepSeek API. Set
`E1CTL_DEEPSEEK_API_KEY` before launching if you want the API backend. See
[README §7.3](README.md#73-macos-desktop-app-e1app).

## 9. Keep it running (optional)

**As a service.** Install the user unit and enable it:

```sh
mkdir -p ~/.config/systemd/user
install -m644 systemd/e1ctl.service ~/.config/systemd/user/e1ctl.service
systemctl --user daemon-reload
systemctl --user enable --now e1ctl
curl -s http://127.0.0.1:8787/healthz
```

The unit serves the HTTP API on `127.0.0.1:8787`, runs as your user, and writes
only to the audio dir and the state dir. For a **system** unit on a headless box
with no logged-in user, install to `/etc/systemd/system/`, set `User=` to the
account that owns the USB device, and add
`Environment=E1CTL_AUDIO_DIR=/var/lib/e1ctl/audio` for a shared folder. To sync
once at boot instead of serving, replace `ExecStart` with `/usr/bin/e1ctl sync`
and use a timer or `Type=oneshot`.

**Omarchy shell plugin.** On Omarchy:

```sh
omarchy/install-plugin.sh              # copy to ~/.config/omarchy/plugins + add to the bar section
omarchy/install-plugin.sh --no-layout  # install only
make install-plugin                    # same as the first form
omarchy restart shell                  # Quickshell caches QML; reload to compile the new code
omarchy plugin validate ~/.config/omarchy/plugins/taweili.e1ctl
```

Its settings are listed in [README §2.5](README.md#25-omarchy-shell-plugin).

## 10. Next steps

- Configuration keys and `E1CTL_*` overrides: [README §3](README.md#3-e1ctl-configuration)
- Every CLI command: [README §5](README.md#5-cli)
- HTTP API: [README §6](README.md#6-http-api)
- Pen-side programs (clock, hook, uploader): [README §4](README.md#4-pen-side-programs)
- Troubleshooting: [README §11](README.md#11-troubleshooting)
