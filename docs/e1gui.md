# e1gui

A desktop front end for `e1ctl`, built with [go-gui](https://github.com/go-gui-org/go-gui).
One binary, Linux and Windows, CGO-free. It attaches to a running `e1ctl serve`
when there is one, otherwise it starts the engine in the same process.

## Build

```sh
make gui            # ./e1gui      (linux/amd64)
make gui-windows    # ./e1gui.exe  (windows/amd64, GUI subsystem)
make gui-package    # both
./e1gui --version
```

Both targets are `CGO_ENABLED=0`. The version comes from
`-X main.version=$(git describe --tags --always)`.

## Run

```sh
./e1gui                       # start the embedded engine on 127.0.0.1:8787
./e1gui --connect http://host:8787   # attach to an existing server
./e1gui --config /path/config.yaml
```

The first launch checks the prerequisites and shows the setup state if
something is missing:

1. **adb** — install Android platform-tools and put `adb` on `PATH`.
2. **USB access** — Linux: install the udev rule and add yourself to
   `adbusers`; Windows: install the recorder's WinUSB driver (for example with
   `zadig`).
3. **Connect the recorder** — plug it in over USB.

`检测并继续` is enabled once adb and USB are working, so the local library is
usable before a pen is attached.

## What it does

- Sync-first hero: pen status (battery, clock, free storage), last sync, a big
  **同步** button with a progress bar, and notifications on completion.
- Local-first recordings library: lists the store's recordings even with no pen
  attached, with filter pills, search, day grouping and per-row actions.
- Advanced panel: device details, pen programs, engine mode, the API URL/token
  and a log tail.
- Preferences: language (中文 / English), theme, minimize-to-tray.
- System tray: show/hide, sync now, open the audio folder, quit.

## Fonts

The UI reads one family per platform, chosen for a Chinese-first interface:
**Noto Sans CJK SC** on Linux, **Microsoft YaHei** on Windows, **PingFang SC**
on macOS. Naming the Simplified Chinese face keeps Han ideographs in Chinese
shapes. Without it the CJK fallback leads with the first regional face the
text stack discovers — here the calligraphic AR PL KaitiM/SungtiL fonts — which
is neither modern nor the right regional variant. A system without the named
face falls back to its default sans-serif, so an unusual install degrades
rather than rendering tofu.

## Configuration and paths

`e1gui` uses the same configuration as `e1ctl`:

- config: `$E1CTL_CONFIG`, else `os.UserConfigDir()/e1ctl/config.yaml`
  (`~/.config/e1ctl/config.yaml` on Linux, `%AppData%\e1ctl` on Windows);
- store: `%LocalAppData%\e1ctl\e1.db` on Windows, else
  `$XDG_DATA_HOME/e1ctl/e1.db` or `~/.local/share/e1ctl/e1.db`;
- audio: `~/Music/E1录音`.

UI preferences are stored separately by go-gui under the app id `e1gui`.

## Single instance

A second launch prints `e1gui is already running` and exits; the first instance
owns the engine and the store.

## Requirements

- Linux: `adb` (`pacman -S android-tools`), the udev rule and `adbusers`.
- Windows: `adb` (platform-tools) and the recorder's USB driver.
- No root and no systemd unit are required for the GUI; the `e1ctl` user unit
  remains the headless path.

## Source

- Design: `notes/14-e1gui-design.md`
- Implementation plans: `docs/superpowers/plans/2026-12-02-e1gui-engine.md`,
  `docs/superpowers/plans/2026-12-02-e1gui-gui.md`
