# AGENTS.md

Guidance for AI agents working in this repository.

## What this is

`e1ctl` is a single static Go program that controls a **Sogou E1** recorder over
**USB (adb)**. It ships as:

- **`e1ctl`** — a CLI and a loopback HTTP server, so Home Assistant, a sync
  daemon or a web UI can drive the same operations;
- **`e1gui`** — a cross-platform desktop GUI (Linux + Windows) built with
  [go-gui](https://github.com/go-gui-org/go-gui), linking the engine in-process
  and attaching to a running `e1ctl serve` when there is one;
- **`omarchy/taweili.e1ctl`** — an Omarchy shell plugin (bar widget + panel).

Scope is USB/adb only; the WiFi mailbox is deliberately out of scope. Linux is
the primary host, Windows is supported for `e1gui`.

## Toolchain and commands

- Go **1.26+**; everything builds `CGO_ENABLED=0`.
- `go build ./...` · `go test ./...` · `go vet ./...`
- `gofmt -l .` must print nothing.
- `make` (host `e1ctl`) · `make gui` · `make gui-windows` · `make gui-package`
- `make dist VERSION=x.y.z` — build the release artifacts into `dist/`.
- `make release VERSION=x.y.z` — bump the version, stamp `CHANGELOG.md`, commit,
  tag `vX.Y.Z` and push; CI then publishes the GitHub release.
- Tests drive a **fake adb** (`testdata/fakeadb/`) and a synthetic
  `E1-DATA.db`; no hardware is needed.

## Conventions

- Every Go file starts with the two header lines:
  `// SPDX-License-Identifier: GPL-3.0-or-later` and
  `// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.`
- Commits use conventional prefixes (`feat:`, `fix:`, `polish:`, `docs:`,
  `chore:`, `refactor:`) with a short subject and a body when the "why" is not
  obvious.
- Docs are bilingual: `README.md` / `README.zh-CN.md` and
  `QUICKSTART.md` / `QUICKSTART.zh-CN.md`. Keep the pair in step.
- The READMEs are reference documents; step-by-step usage lives in the
  quickstarts.

## Version and releases

- The version is declared once, in `internal/version/version.go`
  (`const Version`); `cmd/e1gui/appinfo.toml` must match. `make release` bumps
  both.
- `CHANGELOG.md` (Keep a Changelog) is the release-notes source; the release
  workflow extracts the tag's section as the GitHub release body.
- One combined package per platform — `e1ctl-<ver>-linux-amd64.tar.gz` and
  `e1ctl-<ver>-windows-amd64.zip`, plus `SHA256SUMS`. Both `e1ctl` and `e1gui`
  are inside each.
- `.github/workflows/ci.yml` runs fmt/vet/test and a Windows cross-compile on
  every push and PR; `release.yml` runs on `v*` tags.

## Where to look

| Path | What it holds |
|---|---|
| `README.md` | device reference, configuration, CLI, HTTP API, GUI |
| `QUICKSTART.md` | the get-it-working path |
| `CHANGELOG.md` | what changed, and the release process |
| `notes/README.md` | index of the research/design notes (start with note 01) |
| `docs/e1gui.md` | the GUI's build, run and packaging notes |
| `internal/cli` | the cobra command tree |
| `internal/server` | the HTTP API, auth and SSE |
| `internal/gui` | the GUI app, views, tray and settings |
| `pen/e1wifi` | vendored pen-side uploader source (MIT) |

## Before you claim something works

Run `gofmt -l .` and `go test ./...`, and say what you actually ran. If the
change touches behaviour or the UI, update the README/quickstart pair and the
changelog. Do not commit or push unless asked.
