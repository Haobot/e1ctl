# e1ctl — Research & Design Notes

Notes from reading this repository (branch `main`, version `0.1.0`). The working
tree is dirty: `README.md` and five test files under `internal/` are modified but
uncommitted.

`e1ctl` is a single static Go program that controls a **Sogou E1** recorder over
**USB (adb)** on Linux. It runs as a CLI and as a loopback HTTP server, and it
embeds the pen-side helper programs. Scope is USB/adb only; the WiFi mailbox is
deliberately out of scope.

| Note | What it covers |
|---|---|
| [01-e1ctl-surface.md](01-e1ctl-surface.md) | The program's surface: device model, CLI, HTTP API, JSON shapes, sync semantics, state, config, packaging, and the gaps a UI client hits |
| [02-omarchy-plugin-design.md](02-omarchy-plugin-design.md) | Design for an Omarchy shell plugin (bar widget + panel) that drives `e1ctl` |
| [03-wifi-capabilities.md](03-wifi-capabilities.md) | What the pen can do over Wi-Fi: stock cloud status, the bundled OSS uploader and mailbox protocol, adb-over-Wi-Fi, and options for a Linux client |
| [04-qianwen-speech-long-audio.md](04-qianwen-speech-long-audio.md) | 千问AI平台 TTS/STT APIs and a brainstorm for transcribing/synthesising hour-long E1 recordings |
| [05-run-own-apps-on-the-pen.md](05-run-own-apps-on-the-pen.md) | Running user-built scripts/binaries on the pen: Buildroot/glibc facts from a live probe, static-binary and boot-hook recipes, Debian chroot and native-menu integration from external projects |
| [06-e1wifi-uploader.md](06-e1wifi-uploader.md) | The bundled pen-side WiFi uploader: high-level local-vs-remote overview, then config, main loop, recording selection, mailbox objects, OSS signing, heartbeat, and how e1ctl manages it |

Reading order: 01, then 02. Note 02 depends on the API facts in 01. Note 03
is standalone research toward a possible Wi-Fi path; it uses external upstream
and news sources, not just this repository. Note 04 is standalone research
toward possible cloud speech features; it uses the platform’s documentation,
not live API calls. Note 05 is standalone research toward running our own
software on the pen; it mixes a live probe of this unit with external project
documentation. Note 06 is the function-level companion to note 03 §3: it stays
with the pen-side uploader itself.

## Conventions

- Paths are relative to the repository root unless absolute.
- `file:line` references are to the current working tree.
- “Pen” means the Sogou E1 recorder.
- “API” means `e1ctl serve`’s HTTP interface on `127.0.0.1:8787`.
- Chinese UI strings are quoted as they appear, because they are user-visible.

## Repository note

`.gitignore` ignores `/e1ctl`, `/build/`, `*.db`, `*.db-wal`, `*.db-shm`. It does
**not** ignore `notes/`, so these files are untracked-but-visible rather than
ignored. Add `!/notes/` or commit them explicitly if they should be versioned.
