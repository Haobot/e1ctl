# E1 Recorder — Omarchy shell plugin

A bar widget and panel for the Sogou E1 recorder, driven by `e1ctl` (USB/adb)
and its loopback HTTP API. The original design is archived in
`notes/archive/02-omarchy-plugin-design.md`.

The bar answers “is the pen connected, charged and healthy?” with a single
recorder glyph. The panel is a **recordings-first library**: a context strip
(pen, battery ring, one-tap sync, Advanced), a summary, filter pills, and
day-grouped cards with a generated cover, a mini waveform and a state dot.
Sync, programs, device details and the service controls are folded into an
**Advanced** section. The plugin never blocks the shell, never runs as root and
never corrupts a copy.

## Requirements

- `e1ctl` 0.2.0 or newer, installed at `/usr/bin/e1ctl` (`make install`).
- `e1ctl serve` running as a user service (`systemctl --user enable --now e1ctl`).
  Fix the unit’s store path first — see the e1ctl README, the shipped unit’s
  sandbox does not cover `~/.local/share/e1ctl`.
- `curl` (on Omarchy it is `/usr/bin/curl`).
- A Nerd Font with the cassette glyph `󰧔` for the bar icon (optional; the
  battery still shows in the tooltip and the panel).

## Install

```bash
# from the e1ctl repository
omarchy/install-plugin.sh
# or
make install-plugin

# or by hand
mkdir -p ~/.config/omarchy/plugins
cp -a omarchy/taweili.e1ctl ~/.config/omarchy/plugins/
omarchy bar put taweili.e1ctl --section right   # or add {"id": "taweili.e1ctl"} to bar.layout.right
omarchy plugin validate ~/.config/omarchy/plugins/taweili.e1ctl
```

Saving a file under `~/.config/omarchy/plugins/` asks the shell to reload the
plugin, but Quickshell's in-memory QML cache does not always recompile a
changed component. After installing or changing this plugin, run
`omarchy restart shell` to be sure the new code is loaded. To apply a change
made in this repository, re-copy the folder (or re-run `install-plugin.sh`)
and restart the shell.

## Usage

- **Left click** the bar icon — open/close the panel.
- **Right click** — context menu: **Restart** reloads the plugin, **Exit** removes it from the bar (re-enable with `omarchy plugin enable taweili.e1ctl`).
- **Middle click** — refresh now.
- **Keyboard** (when the panel is open): `j`/`k` or arrows move the recording
  cursor, `Enter` plays (or copies when it is not local yet), `/` or `f` focuses
  the filter, `s` syncs, `r` refreshes, `d` toggles dry run, `a` toggles
  **Advanced**, `Esc` closes.
- **Recording cards**: click to play (or copy when it is not local yet); the
  trailing buttons copy and reveal the file. The cover gradient is hashed from
  the title and the mini waveform's bright spikes follow the recording's real
  marks.

Suggested keybind (install it yourself; the plugin does not write Hyprland
config):

```lua
-- ~/.config/hypr/bindings.lua
{ "SUPER CTRL", "E", function() omarchy_shell_summon("taweili.e1ctl") end }
```

## Settings

Read from the widget’s `shell.json` entry, or `omarchy bar set taweili.e1ctl <key>
<value>`:

| Key | Default | Meaning |
|---|---|---|
| `server` | `http://127.0.0.1:8787` | e1ctl API base URL (loopback only in practice) |
| `device` | `""` | preferred pen (adb serial or SN); empty = the first reachable pen |
| `showDeviceSelector` | `true` | show the pen selector row when more than one pen is known |
| `refreshIntervalSec` | `60` | bar refresh (minimum 15) |
| `minDurationSec` | `10` | sync minimum recording length |
| `notifyOnSync` | `true` | notification when a sync finishes |
| `icon` | `󰧔` | bar glyph |
| `audioDir` | `~/Music/E1录音` | shown for **Reveal**; never written to |

## Behaviour and limits

- The bar shows just the cassette glyph; the battery, clock and everything
  else live in the tooltip and the panel. While a sync runs the bar shows a
  spinner and `i/N`.
- The service is a prerequisite. When `/healthz` cannot be reached the bar is
  dim and the panel offers **Start service** and **Retry**.
- A `502` from `/v1/status` or `/v1/recordings` means “no pen attached”; a
  connection error means “service down”.
- Every request is loopback, fixed-URL, `--noproxy '*'`, with `--max-time`.
- **Copy** shells out to `e1ctl pull` because e1ctl has no per-recording HTTP
  route yet. That briefly makes the CLI a second sync owner; the HTTP route
  `POST /v1/recordings/{id}/pull` is the proper fix.
- **Cancel** is disabled: e1ctl has no `POST /v1/jobs/<id>/cancel` yet. Live
  progress uses the `/v1/events` SSE stream.
- `/v1/jobs` and a store-backed `/v1/recordings/{id}` use capitalised keys
  (`ID`, `State`, …); the panel uses `/v1/recordings` and tolerates both.

## Multiple pens

With `pen.enabled: true` on the host, `e1ctl serve` merges the `_e1pen._tcp`
advertisements and the pens adb reports over USB into `/v1/pens`. The widget
fetches that registry on every refresh and:

- selects `device` when it is reachable, else the first reachable pen;
- prefixes the header with the selected pen's name when more than one is known;
- shows a pill selector (name · transport) when `showDeviceSelector` is true and
  more than one pen is known; an unreachable pen is disabled and its **Sync**
  button is disabled;
- filters `/v1/jobs` by the selected pen, so another pen's sync does not spin
  this pen's bar;
- includes `pens`/`selectedSerial` in the IPC `status()` payload and accepts
  `select(serial)`.

The registry is host-side; the plugin only reads it. A network pen must be
reachable over adb (USB or `adb connect`) for its recordings and sync to work.

## Tests

```bash
node --test omarchy/taweili.e1ctl/tests/
```

`tests/fixture-server.py` serves canned `/healthz`, `/v1/status`,
`/v1/recordings`, `/v1/programs`, `/v1/jobs`, `/v1/sync` and `/v1/events`
responses so the parsing and state mapping can be exercised without a pen.

`qmllint` reports `Failed to import qs.Commons` / `qs.Ui` for these files. That
is a tooling false positive: the Omarchy shell registers its `qs.*` modules from
`/usr/share/omarchy/shell/<Name>/qmldir`, which is not the `<module path>` layout
plain Qt expects, and first-party panels trip the same warning. The shell loads
the plugin fine; `omarchy plugin validate` is the authoritative check.

## Layout

| File | Role |
|---|---|
| `manifest.json` | plugin identity, settings schema |
| `BarWidget.qml` | bar icon, state machine, refresh timer, IPC |
| `Panel.qml` | popup: context strip, summary, filters, library, folded Advanced |
| `RecordingCard.qml` | one recording: cover, title, meta, waveform, state, actions |
| `CoverArt.qml` | deterministic gradient cover tile |
| `Waveform.qml` | mini bar waveform with mark spikes |
| `BatteryRing.qml` | small battery ring |
| `Api.js` | curl argv builders and tolerant HTTP/JSON parsing |
| `Model.js` | state→colour/label, formatting, filters, day grouping, waveforms (pure, unit-tested) |
| `i18n/en.json`, `i18n/zh-CN.json` | translations |
