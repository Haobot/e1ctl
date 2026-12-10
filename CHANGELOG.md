# Changelog

All notable changes to e1ctl are documented here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project
adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

The release process is `make release VERSION=x.y.z`: it bumps
`internal/version/version.go` and `cmd/e1gui/appinfo.toml`, moves this file's
Unreleased section to the new version, commits, tags `vX.Y.Z` and pushes. The
tag push runs `.github/workflows/release.yml`, which builds the artifacts and
publishes the GitHub release.

## [Unreleased]

### Added

- The `atvv` pen program: `e1ctl programs install|start|uninstall atvv` deploys
  a small daemon (`pen/e1atvv`, embedded as `e1atvv-arm64`) that turns the pen
  into a BLE peripheral advertising the Xiaomi remote (ATVV) profile under the
  name `RC-XXXX`. Its record key is relayed as the ATVV voice button (debounced
  on the pen), so a host that speaks the profile — VoiceStickPlus on macOS —
  sees the pen as a Bluetooth voice remote: a long press starts voice input and
  the audio is recognised and typed on the host. The daemon re-registers its
  advert after BlueZ releases it, so the host can reconnect. Installing it also
  installs the boot hook, so the daemon starts on every boot. `programs list`
  reports it by MD5 like the other scripts, and the HTTP API accepts `atvv` on
  install/start/uninstall.
- Mark/Stop keys on the `atvv` daemon. While the pen is not recording, the Mark
  key is relayed as the host's OK button (Enter) and Stop as its Back button
  (Backspace); holding Stop repeats the deletion at the host's configurable
  key-mapping cadence. They travel as a new ATVV control frame (`0E <key>
  <pressed>`), and the daemon reads the pen's recording state so those two keys
  keep their stock meaning while it records. The evdev key codes are
  configurable with `-mark-key` (default 2) and `-stop-key` (default 3).
- Pairing feedback for the pen's own UI. The `atvv` daemon writes
  `/userdata/e1sync/state/pairing` (single-line JSON `{"hostConnected":…,
  "since":…}`, sibling of the recorder hook's `state/recording`) whenever a host
  subscribes to or unsubscribes from its notify characteristics, and clears it
  to `false` at startup. A pen-side UI reads that file to turn "waiting for
  pairing" into "paired".
- Live recording state in the HTTP API. When the optional pen-side recorder
  hook (see the `e1-re` repository) is installed, `GET /v1/status` carries a
  `recorder` object (`recording`, `path`, `since`) and `GET /v1/events` streams
  a `recording` event each time recording starts or stops. A pen without the
  hook omits both, so nothing changes for it.
- `e1gui` shows that live recording state: it keeps a long-lived subscription
  to `/v1/events`, seeds from `/v1/status`, and displays a **Recording** badge
  with the current file name on the status card, mirrored in the tray tooltip.

## [0.3.0] - 2026-12-08

### Added

- The `app/` desktop front end plays recordings in the app: a player bar with
  play/pause, seeking, elapsed time and speed, served from the recording itself
  through the Wails asset server, replacing "hand the file to the system
  player".
- Rename a recording from the app; the new title is stored in the library and
  is what the list shows afterwards.
- Offline speech-to-text with **SenseVoiceSmall** through `sherpa-onnx`
  (CGO, macOS): models are downloaded on demand into the user's data directory,
  long recordings are segmented with Silero VAD, and the result is stored per
  recording (`transcript`).
- Recording summaries from an LLM: **local Ollama** or the **DeepSeek API**,
  chosen in `ai.summary_backend`, with the transcript as the prompt and the
  result stored per recording (`summary`).
- `ai:` configuration section (`language`, `model_dir`, `model_mirror`,
  `summary_backend`, `ollama_url`, `ollama_model`, `deepseek_url`,
  `deepseek_model`, `deepseek_api_key`) and `E1CTL_AI_*` environment overrides;
  the DeepSeek key is never written to the store, and `E1CTL_DEEPSEEK_API_KEY`
  keeps it out of the config file entirely.
- Model downloads work from a mainland-China network: the built-in source order
  is a GitHub release proxy (`gh-proxy.com`, then `ghproxy.net`) with
  github.com as the last resort, `ai.model_mirror` picks a proxy or `direct`,
  an attempt that stalls for a minute is dropped, a retry resumes the `.part`
  file instead of downloading hundreds of megabytes again, and a source that
  answers with a web page instead of the asset is rejected rather than saved.
- Store schema v4: an `ai_notes` table holding the transcript, its language,
  the summary and the model that produced it.
- `app/`, a macOS desktop front end (`e1app`): a native `.app` with a Wails v2
  WebView UI that embeds the engine in-process and talks to it through Go
  bindings — device status, pen recording list, one-click and dry-run sync,
  single-recording download and reveal-in-Finder. It is a separate Go module
  (`e1ctl/app`) so the main repo keeps building `CGO_ENABLED=0`.

## [0.2.0] - 2026-12-02

### Added

- `e1gui`, a cross-platform desktop front end for Linux and Windows: a
  sync-first hero, a local-first recordings library, a first-run setup state,
  preferences (中文 / English, light / dark / system, tray), keyboard shortcuts,
  notifications and a system tray. One CGO-free binary that attaches to a
  running `e1ctl serve` or starts the engine in-process.
- A modern Simplified Chinese UI font per platform: Noto Sans CJK SC on Linux,
  Microsoft YaHei on Windows, PingFang SC on macOS.
- `GET /v1/library`, so the GUI can list the store's recordings with their local
  paths even when no pen is attached.
- Multi-pen discovery: `_e1pen._tcp` browsing, `/v1/pens`, `e1ctl pens` and
  `e1ctl connect`, with an optional serial allowlist and store-backed reconnect.
- mDNS advertisement of `_e1ctl._tcp` from `e1ctl serve`, plus `e1ctl discover`.
- A bilingual quick start (`QUICKSTART.md`, `QUICKSTART.zh-CN.md`) and a Chinese
  README (`README.zh-CN.md`).
- Release tooling: `make dist` builds one combined `e1ctl` + `e1gui` package per
  platform, `make release` cuts a version, and GitHub Actions runs CI on every
  push and publishes a release on every `v*` tag.

### Fixed

- The theme preference is applied to the window, not only stored.
- The library search input is bound to the query, and a no-match state is shown
  instead of the no-recordings state.
- The Windows build: the adb process helpers are split by GOOS, so
  `GOOS=windows go build ./...` succeeds.
- Sync events are forwarded and the sync loop finishes on a terminal event.

### Changed

- The READMEs are now reference documents; the usage instructions live in the
  quick start.
