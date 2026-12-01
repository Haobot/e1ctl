# e1ctl — Research & Design Notes

Notes kept alongside the code (branch `main`, version `0.2.0`). They record
what the program and the pen do, what was tried, and where open ideas remain;
`file:line` references track the current working tree.

`e1ctl` is a single static Go program that controls a **Sogou E1** recorder over
**USB (adb)** on Linux. It runs as a CLI and as a loopback HTTP server, and it
embeds the pen-side helper programs. USB/adb is the sync path; the WiFi mailbox
is deliberately out of scope. Since 0.2.0 it can also advertise itself over
mDNS/DNS-SD so the pen's `examples/e1-discovery` app can find it on a LAN.

| Note | What it covers |
|---|---|
| [01-e1ctl-surface.md](01-e1ctl-surface.md) | The program's surface: device model, CLI, HTTP API, JSON shapes, sync semantics, state, config, packaging, and the gaps a UI client hits |
| [03-wifi-capabilities.md](03-wifi-capabilities.md) | What the pen can do over Wi-Fi: stock cloud status, the bundled OSS uploader and mailbox protocol, adb-over-Wi-Fi, and options for a Linux client |
| [04-qianwen-speech-long-audio.md](04-qianwen-speech-long-audio.md) | 千问AI平台 TTS/STT APIs and a brainstorm for transcribing/synthesising hour-long E1 recordings |
| [05-run-own-apps-on-the-pen.md](05-run-own-apps-on-the-pen.md) | Running user-built programs on the pen: expanded hardware/runtime inventory from a live probe, verified stock UI app inventory, feasibility map, development/debug loop, community firmware survey, and recipes for static binaries, boot hooks, Debian chroot and native-menu integration |
| [06-e1wifi-uploader.md](06-e1wifi-uploader.md) | The bundled pen-side WiFi uploader: high-level local-vs-remote overview, then config, main loop, recording selection, mailbox objects, OSS signing, heartbeat, and how e1ctl manages it |
| [07-zeroconf-discovery.md](07-zeroconf-discovery.md) | Zeroconf/mDNS discovery between host and pen: what the stock firmware lacks, host- and pen-side implementation options, a token-safe advertising design, network caveats, and alternatives |
| [09-multi-pen-discovery.md](09-multi-pen-discovery.md) | Multi-pen design: network pens advertising `_e1pen._tcp`, USB pens, a unified registry, and the Omarchy plugin's per-pen selector/sync |
| [10-pen-side-app-apis.md](10-pen-side-app-apis.md) | Reference for apps running on the pen: stock-binary analysis, ALSA mic capture and routing, the full recording schema and enums, the verified evdev key map, the version-pinned stock-menu patch, and community loopback HTTP APIs |
| [11-qianwen-platform-apis-models.md](11-qianwen-platform-apis-models.md) | 千问AI平台 developer platform: access and key types, OpenAI/Anthropic/DashScope protocols, the API surface, the model catalog and specs, pricing, and integration gotchas |
| [12-pen-ptt-chat-design.md](12-pen-ptt-chat-design.md) | Brainstorm for a push-to-talk voice-chat app on the pen using Qianwen realtime APIs: architecture options, model choice, pen audio pipeline, PTT state machine, security, cost, deep-review notes, improvement brainstorm and an MVP sketch |
| [13-cross-platform-go-gui.md](13-cross-platform-go-gui.md) | Cross-platform Go GUI research: Fyne, Gio, go-gui, unison and Wails compared, what “pure Go” means at build time, verified Linux/Windows build commands on this host, CGO/MinGW/Docker trade-offs, icons/manifests, packaging, code signing, CI, and how it applies to an `e1ctl` GUI client |
| [14-e1gui-design.md](14-e1gui-design.md) | Design for `e1gui`: a go-gui front end linked into the same binary as the `e1ctl` engine, with a sync-first hero, a full-window first-run setup state, a compact recordings library, an HTTP in-process boundary, threading model, Linux/Windows behaviour, settings and single-instance, build/packaging, milestones and open questions |

Reading order: start with 01 (interface reference), then 03–06, which are
standalone — 03 toward a possible Wi-Fi path, 04 toward cloud speech features,
05 toward running our own software on the pen, and 06 the function-level
companion to 03 §3. Note 07 is standalone research toward LAN discovery of
`e1ctl` or the pen; the design that followed from it is archived (see below),
and note 09 is the multi-pen extension of that design. Note 10 is a condensed
reference for the pen-side mic/recording/button interfaces, drawing on 05 and 06,
a stock-binary analysis, and community projects. Note 11 is a platform-wide
reference for the 千问AI平台 APIs and model catalog, complementing note 04’s
speech focus. Note 12 is a design brainstorm for a pen-side push-to-talk chat
app using those realtime APIs, drawing on notes 05, 10 and 11. Note 13 is
standalone research on writing a cross-platform Go GUI app and building it for
Linux and Windows on this machine, toward a possible `e1ctl` GUI client. Note
14 is the design that follows from it: a go-gui front end linked into one
binary with the engine. The implementation plans live in
`docs/superpowers/plans/`.

## Archived

Plans and designs that have since been implemented are moved to
[archive/](archive/) and are no longer updated. See
[archive/README.md](archive/README.md).

## Conventions

- Paths are relative to the repository root unless absolute.
- `file:line` references are to the current working tree.
- “Pen” means the Sogou E1 recorder.
- “API” means `e1ctl serve`’s HTTP interface on `127.0.0.1:8787`. Note 10 also
  uses the word for the interfaces an app running **on the pen** can call
  (ALSA, evdev, SQLite, loopback HTTP); the context makes the meaning clear.
- Chinese UI strings are quoted as they appear, because they are user-visible.

## Repository note

`.gitignore` ignores `/e1ctl`, `/build/`, `/pen/e1wifi/build/`, the discovery
build artifacts and host-side backups under `examples/e1-discovery/`,
`__pycache__/`, `*.pyc`, `*.db`, `*.db-wal`, `*.db-shm`. It does not ignore
`notes/`, so the notes are versioned with the code.
