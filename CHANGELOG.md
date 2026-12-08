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

- `app/`, a macOS desktop front end (`e1app`): a native `.app` with a Wails v2
  WebView UI that embeds the engine in-process and talks to it through Go
  bindings — device status, pen recording list, one-click and dry-run sync,
  single-recording download, playback and reveal-in-Finder. It is a separate
  Go module (`e1ctl/app`) so the main repo keeps building `CGO_ENABLED=0`.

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
