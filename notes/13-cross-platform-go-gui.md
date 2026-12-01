# 13 — Cross-platform Go GUI: frameworks and Linux/Windows builds

How to write a desktop GUI client for `e1ctl` in Go and build it for Linux and
Windows **on this machine**. It covers the framework choice, the build and
packaging mechanics, and a concrete setup for the host. It is research, not a
design; the interface facts it builds on are in
[01-e1ctl-surface.md](01-e1ctl-surface.md).

**Host** (verified 2026-12-01): Arch/Omarchy, kernel `7.2.15-4-omarchy`,
Wayland session (Hyprland) with XWayland, Go `1.27.4` linux/amd64, gcc
`16.2.1`. Targets: `linux/amd64` and `windows/amd64`.

**Verification levels**

- **Verified (this host)** — a command was run on this machine on 2026-12-01;
  the output is quoted.
- **Verified (docs)** — read in the quoted primary documentation on
  **2026-12-01**.
- **External** — community post or blog; not reproduced here.
- **Unverified** — a claim that could not be corroborated; flagged inline.

Nothing here was run against a real GUI session. Builds were verified; window
rendering, tray behaviour and installer behaviour were not.

## 1. Why a GUI, and what it talks to

`e1ctl` is a single pure-Go program (SQLite via `modernc.org/sqlite`, no CGO)
that already serves an HTTP API on `127.0.0.1:8787` (`internal/server`,
`internal/config`). A GUI is a **client** of `e1ctl serve`; it should not
become a second sync owner (note 01 §10.6). The API gaps a client hits are in
note 01 §10: no per-recording copy route, no cancel, no job progress except the
`/v1/events` SSE stream, inconsistent JSON key case, and the need to
distinguish “service down” from “pen not connected”.

Three UI families are available:

| Family | Example | Where the UI runs | Native runtime deps |
|---|---|---|---|
| Native toolkit | Fyne, Gio, go-gui, unison, walk | Go process | GUI libs on the target |
| Webview | Wails, webview | Go backend + OS webview | webview/WebKitGTK on the target |
| Browser UI | `e1ctl serve` + HTML/JS | Browser, Go serves | none beyond a browser |

The browser option is the only one that adds **no** GUI runtime dependency and
keeps the build fully pure Go; it is also the least new code, because the
server already exists. A native app is better for tray integration,
notifications and “it feels like a desktop app”.

## 2. This machine (verified)

| Item | Value |
|---|---|
| OS / session | Arch/Omarchy, kernel `7.2.15-4-omarchy`; `XDG_SESSION_TYPE=wayland`, `WAYLAND_DISPLAY=wayland-1`, `DISPLAY=:0`; XWayland at `/usr/bin/Xwayland` |
| Go | `go1.27.4 linux/amd64`; `CGO_ENABLED=1`, `CC=gcc` |
| C compiler | `gcc` 16.2.1 |
| MinGW | **not installed** (`x86_64-w64-mingw32-gcc` absent) |
| Docker | installed, but the daemon socket is not reachable by `david` (groups: `david uucp wheel`) |
| GUI dev libraries | installed: `libx11`, `libxcursor`, `libxrandr`, `libxinerama`, `libxi`, `libxkbcommon`, `wayland`, `mesa`, `vulkan-icd-loader`, `libdecor`, `glfw` |
| pkg-config | resolves `x11`, `xcursor`, `xrandr`, `xinerama`, `xi`, `xkbcommon`, `wayland-client`, `wayland-cursor`, `egl`, `glesv2` |
| GUI build tools | `fyne-cross`, `gogio`, `wails` not installed |

Consequences:

- **Linux GUI builds work out of the box.** The X11/Wayland headers and gcc are
  already present; Fyne builds with no extra packages, and Gio builds with
  `-tags novulkan` (its default also wants `vulkan-headers`, which is not
  installed).
- **Pure-Go Windows builds work out of the box.** `CGO_ENABLED=0 GOOS=windows`
  needs no cross compiler.
- **Fyne Windows needs a cross C compiler**: `sudo pacman -S mingw-w64-gcc`
  (`extra/mingw-w64-gcc 16.2.0-2`), or a Docker-based tool.
- **`fyne-cross` needs Docker access first**: `sudo usermod -aG docker david`
  and a re-login (or a rootless daemon). Not done on this host.

## 3. Framework options

Versions and requirements below were read on 2026-12-01.

| Toolkit | UI model | Linux build | Windows build | Widgets / packaging | Go |
|---|---|---|---|---|---|
| [Fyne](https://fyne.io) `fyne.io/fyne/v2` **v2.8.3** | retained, custom-drawn (Material) | **CGO** (X11/Wayland + GL) | **CGO** (MinGW or Zig) | rich (Table, Tree, dialogs, binding, systray); `fyne` CLI | 1.22+ |
| [Gio](https://gioui.org) `gioui.org` **v0.10.3** | immediate mode | **CGO** (EGL/Wayland/X11, Vulkan optional) | **pure Go** (Win32 + D3D11) | core + `gioui.org/x`; `gogio` for Windows/mobile | 1.24+ |
| [go-gui](https://github.com/go-gui-org/go-gui) **v0.101.0** | hybrid immediate | **CGO-free** (X11 + EGL, native Wayland, CPU fallback) | **CGO-free** (Win32 + WGL) | 50+ widgets, tables/trees/dialogs/tray; `cmd/buildapp` | 1.26+ |
| [unison](https://github.com/richardwilkes/unison) **v0.126.0** | retained, custom-drawn | **CGO-free** (dlopen `libX11.so.6`/`libGL.so.1`) | **CGO-free** | rich; no packager | **1.27+** |
| [Wails](https://wails.io) **v3.1.0** | web frontend + Go backend | **CGO** (GTK4 + WebKitGTK 6.0; experimental `-tags purego`) | **pure Go by default** (WebView2) | web stack; NSIS/MSIX/AppImage/deb/rpm | 1.26+ |
| [webview](https://github.com/webview/webview) **v2** | web frontend | **CGO** (GTK3 + WebKit2GTK) | **CGO** (WebView2) | minimal | — |
| [walk](https://github.com/lxn/walk) | native Win32 | — (Windows only) | pure Go | native Windows controls | — |
| browser UI | HTML/JS | **pure Go** | **pure Go** | any web stack; no packager | — |

Maturity matters: Fyne and Wails are the battle-tested choices; Gio is active
but pre-1.0; **go-gui and unison are `v0.x` and moved fast**. For a small
internal tool the new ones are attractive; for wide distribution, check release
cadence and upgrade cost first.

### 3.1 Can it be pure Go? (verified)

“Pure Go” means **no C toolchain at build time** (`CGO_ENABLED=0`). The OS GUI
libraries are still loaded at runtime — `dlopen` on Linux, `LoadLibrary` on
Windows — so the *target* still needs `libX11`/`libGL` (Linux) or the normal
system DLLs (Windows). That is a build-time property, not a runtime one.

Verified on this host with **go-gui v0.101.0**:

```sh
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o app-linux .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H=windowsgui" -o app.exe .
```

Result: `app-linux` is a 25 MB stripped ELF, `app.exe` is a 19 MB
`PE32+ executable for MS Windows 10.00 (GUI), x86-64`. `objdump -p` on the ELF
shows only `libdl.so.2`, `libpthread.so.0`, `libc.so.6` — X11 and GL are not
linked, they are resolved at runtime. No gcc, no MinGW, no Docker.

- **go-gui** and **unison** are the CGO-free choices. go-gui fits `e1ctl`'s
  `go 1.26.0` module directive; unison requires Go 1.27+, so importing it
  would force a `go.mod` bump (the host toolchain is 1.27.4, so that is
  possible).
- **Gio** is CGO-free on Windows but **requires CGO on Linux** (verified:
  `CGO_ENABLED=0 GOOS=linux go build` fails with `build constraints exclude all
  Go files in .../gioui.org/internal/vk`; `CGO_ENABLED=1 -tags novulkan`
  succeeds on this host).
- **Fyne** requires CGO on Linux. **Wails** requires CGO on Linux by default
  (v3.1.0 has an experimental `-tags purego`/`WAILS_PUREGO=1` backend).

### 3.2 Fyne

Verified (docs): v2.8.3, Go 1.22+, CGO on desktop. Linux needs X11/Wayland and
GL headers; the Wayland driver is picked automatically at runtime, and
`FYNE_PLATFORM=x11|wayland` overrides it. On a Wayland compositor without
`xdg-decoration`, Fyne forces X11 when XWayland is available. The
`FYNE_X11`/`FYNE_WAYLAND` variables seen in older posts **do not exist** in
v2.8.3.

Verified (this host): a hello-world Fyne app builds for Linux with
`CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build` (24 MB ELF, no extra packages
installed). The same app cross-built for Windows **fails** with the host gcc:

```
# runtime/cgo
gcc_libinit_windows.c:10:10: fatal error: windows.h: No such file or directory
```

That is the expected “no MinGW” failure, and it is the first thing to fix.

Packaging: `fyne package -os linux` → `.tar.xz` (a `usr/local` tree with a
`.desktop` file and icon); `-os windows` → `.exe` with icon, manifest and
version info; `-os darwin` → `.app`. `fyne release -os windows` builds an
`.appx` with `makeappx.exe`/`signtool.exe`, so it must run on Windows.
`fyne-cross` is the Docker wrapper (see §4.2).

### 3.3 Gio

Verified (docs): v0.10.3, Go 1.24+, immediate mode, EGL/GLES on Linux (Wayland
first, then X11; Vulkan optional), Direct3D 11 on Windows, no CGO for Windows.
Build tags: `nox11`, `nowayland`, `novulkan`, `noopengl`.

Verified (this host): `CGO_ENABLED=0` Linux fails; `CGO_ENABLED=1 -tags
novulkan` builds. The default build wants `vulkan/vulkan.h`, so install
`vulkan-headers` or pass `-tags novulkan`. On Arch the equivalent of the
official Debian/Fedora package lists is:

```sh
sudo pacman -S gcc pkgconf wayland libx11 libxcb libxkbcommon libxkbcommon-x11 \
  libxcursor libxfixes libglvnd mesa vulkan-headers
```

(Not run here; the needed packages are already installed except
`vulkan-headers`.)

Windows: `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build
-ldflags="-H windowsgui" -o app.exe .` produces a GUI PE. `gogio -target
windows` adds an icon, a DPI-aware manifest and version info; it does not
package Linux.

Gaps vs Fyne: no core systray, native menu bar, native dialogs or window-icon
API; tooltips/menus/modals/tables live in the unstable `gioui.org/x/component`
module, and there is no tree widget.

### 3.4 go-gui

Verified (docs and this host): v0.101.0, MIT, Go 1.26+, “CGO-free GUI
framework”. Desktop backends are native (X11 + EGL on Linux, Win32 + WGL on
Windows), text shaping is pure Go, and a CPU renderer is available
(`GOGUI_RENDERER=soft`) for targets with no GL. On Wayland it uses a native
Wayland backend; `GOGUI_WAYLAND=0` forces X11. 50+ widgets including tables,
trees, dialogs, tray, notifications and printing. `cmd/buildapp` produces a
Linux `.tar.gz` with binary, `.desktop` entry, icon and install script; Windows
packaging is documented separately.

This is the only toolkit here that is both CGO-free **and** fits the current
`go 1.26.0` module directive, and it was the one verified end to end on this
host.

### 3.5 unison

Verified (docs): v0.126.0, MPL-2.0, Go 1.27+, “pure Go from the window system
up: no C toolchain and no bundled native libraries”. It builds with
`CGO_ENABLED=0` on every platform and loads `libX11.so.6`/`libGL.so.1` at
runtime on Linux. Rich widget set, accessibility, theming. No packager.
Because it requires Go 1.27+, it would force `e1ctl`'s `go.mod` to bump from
`go 1.26.0` (go.mod:3).

### 3.6 Wails

Verified (docs): Wails **v3.1.0** (2026-11-01), Go **1.26+**. Go backend + web
frontend (any HTML/CSS/JS framework) rendered in the OS webview: WebView2 on
Windows, WKWebView on macOS, **GTK4 + WebKitGTK 6.0** on Linux. Front-end
assets are embedded with `go:embed` and served from memory; the bridge is
in-process JSON calls plus events.

- **Linux build**: default backend needs **CGO** and `gtk4` + `webkitgtk-6.0`
  (Arch: `sudo pacman -S base-devel gtk4 webkitgtk-6.0`). v3.1.0 added an
  experimental CGO-free backend: `-tags purego` / `WAILS_PUREGO=1`, which
  `dlopen`s GTK4/WebKitGTK at runtime. `CGO_ENABLED=0` without the tag fails.
  GTK/WebKitGTK handle X11 and Wayland; there is no Wails flag to choose, and
  X11-only helpers (window positioning, always-on-top) are no-ops on Wayland.
- **Windows build**: **CGO-free by default** (`CGO_ENABLED=0`); no MSVC needed.
  Requires the **WebView2 Runtime** on the target (preinstalled on Windows 11,
  usually on Windows 10). `wails3 package GOOS=windows` generates the
  Evergreen bootstrapper automatically.
- **Cross-compiling from Linux**: Windows is trivial (`wails3 build
  GOOS=windows`); Linux/macOS use Docker automatically (`wails3 task
  setup:docker`, ~800 MB, `wails-cross` with Zig). There is no single command
  that emits all platforms; run one per target or use a CI matrix.
- **v2 note**: v2.10.2 fixed a real cross-compile bug (“Fixed build fails when
  cross compiling on Linux for Windows”, issue #4262) where the bindings
  helper was built for Windows and then executed on Linux. Use v2.10.2+ or v3.

External: a 2025-12 community test cross-compiled the official Svelte template
of Wails v2.11.0 from Ubuntu 24 with `wails build -clean -nsis -platform
'linux/amd64,windows/amd64,windows/arm64,windows/386'`, producing `.exe`,
`-installer.exe` (NSIS) and Linux binaries. Treat the exact v3 flag names as
**unverified** here; re-read the v3 docs before use.

Wails is the natural choice if the UI is already a web app or if the team
prefers HTML/CSS over Go widget code. It inherits the Linux webview runtime
dependency (WebKitGTK) and its packaging/installer behaviour.

### 3.7 Other options

- **webview v2**: CGO on both platforms (GTK3 + WebKit2GTK on Linux, WebView2
  on Windows). Minimal, and the module has been stale on pkg.go.dev.
- **walk**: Windows-only native widgets, pure Go Win32. Not cross-platform.
- **browser UI**: `e1ctl serve` already serves the API; a static HTML/JS client
  (embedded with `go:embed`) plus a `--open` flag gives a cross-platform UI
  with zero GUI dependencies and zero new build tooling.

## 4. Building both binaries on this host

### 4.1 Pure-Go targets (go-gui, unison, Gio/Windows, Wails/Windows)

```sh
# Linux (native)
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o app-linux .
# Windows (cross, no toolchain)
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H=windowsgui" -o app.exe .
```

`-H=windowsgui` (also written `-H windowsgui`) selects the GUI subsystem so no
console window appears. Verified: the go-gui probe produced a `(GUI)` PE.

### 4.2 Fyne

Install MinGW once:

```sh
sudo pacman -S mingw-w64-gcc
```

Then:

```sh
# Linux (native, CGO)
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 \
  go build -trimpath -ldflags "-s -w" -o app-linux .

# Windows (cross, CGO + MinGW)
GOOS=windows GOARCH=amd64 CGO_ENABLED=1 CC=x86_64-w64-mingw32-gcc \
  go build -trimpath -ldflags "-s -w -H=windowsgui -extldflags '-static-libgcc -static-libstdc++'" -o app.exe .
```

The `-extldflags` static flags avoid depending on `libgcc_s_seh-1.dll` and
`libwinpthread-1.dll`. The Fyne docs' compiler table says
`x86_64-w64-mingw64-gcc`; the actual Arch binary is
**`x86_64-w64-mingw32-gcc`** (verified with `command -v`). Without `CC`,
Go uses the host gcc and fails with `-mthreads` or `windows.h` errors
(verified above).

Docker alternative (no MinGW on the host):

```sh
sudo usermod -aG docker david   # then re-login
go install github.com/fyne-io/fyne-cross@latest   # v1.6.3
fyne-cross linux   -arch=amd64
fyne-cross windows -arch=amd64
```

`fyne-cross` v1.6.3 uses **Zig**, not MinGW, inside `fyneio/fyne-cross-images`
(Go 1.26.10, Zig 0.16.0). It produces `fyne-cross/bin/<os>-<arch>/<app>` and a
package under `fyne-cross/dist/`. Windows release packaging (`.appx`) is
Windows-host-only; Linux `-release` is a stripped `.tar.xz`.

### 4.3 Gio

```sh
# Linux (CGO; -tags novulkan if vulkan-headers is absent)
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o app-linux .
# Windows (pure Go)
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -trimpath -ldflags "-s -w -H=windowsgui" -o app.exe .
# Windows with icon + manifest + version info
go install gioui.org/cmd/gogio@latest
gogio -target windows -o app.exe .
```

There is no official Linux packager; assemble a `.desktop` file + icon and use
AppImage/Flatpak/`dpkg-deb` yourself. The binary links the X11/Wayland/GL
libraries listed in §3.3, so an AppImage/Flatpak must bundle or declare them.

### 4.4 go-gui (verified)

```sh
go get github.com/go-gui-org/go-gui
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o app-linux .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H=windowsgui" -o app.exe .
```

On this host: 25 MB Linux ELF, 19 MB Windows GUI PE, no extra packages. For a
Linux tarball, `go run github.com/go-gui-org/go-gui/cmd/buildapp` (or
`go install` it) packages the binary, `.desktop` entry, icon and install
script.

### 4.5 Wails

```sh
# one-time, only for macOS/Linux cross builds (~800 MB)
wails3 task setup:docker

wails3 build GOOS=windows              # no CGO by default; needs no cross toolchain
wails3 build GOOS=windows GOARCH=arm64
wails3 build GOOS=linux                # CGO; needs gcc + gtk4/webkitgtk-6.0, or Docker
GOOS=windows GOARCH=amd64 wails3 build # env style also works
```

Artifacts (v3): `bin/<AppName>.exe` (Windows), `bin/<AppName>` (Linux/macOS);
`wails3 package GOOS=windows` adds an NSIS `bin/<AppName>-<arch>-installer.exe`
and can emit an `.msix`; `wails3 package GOOS=linux` can emit AppImage, deb,
rpm and an Arch package. NSIS runs on Linux (`nsis` package; `makensis`), so a
Windows installer is practical from this host. MSIX via Wails is Windows-only
(`makeappx.exe`), and macOS DMG/signing need a Mac.

The v2-era flags `-platform 'linux/amd64,windows/amd64'` and `-nsis` differ in
v3; re-read the v3 docs before scripting.

### 4.6 Icons, manifests and version info

- **Fyne**: `fyne package -os windows -icon Icon.png` converts the icon to
  `.ico`, writes a manifest and version info, and links a generated `.syso`.
  Default icon path is `Icon.png`.
- **Gio**: `gogio -target windows` reads `appicon.png` (or `-icon`) and embeds
  icon + DPI manifest + version info.
- **go-gui**: `cmd/buildapp` / its Windows packaging path embeds an
  icon-bearing `.exe` (see its deployment doc).
- **Wails**: `wails3 generate syso -arch amd64 -icon windows/icon.ico
  -manifest windows/wails.exe.manifest -info windows/info.json -out
  ../wails_windows_amd64.syso` (uses `tc-hib/winres`; the CLI deletes it after
  the build). The Wails manifest sets `dpiAware`/`dpiAwareness` and a
  Common-Controls 6.0 dependency.
- **Generic**: `github.com/tc-hib/go-winres` (`go-winres make`) or
  `github.com/akavel/rsrc` (`rsrc -manifest … -ico … -arch amd64 -o
  rsrc_windows_amd64.syso`) generate a `.syso` on Linux for a hand-written
  manifest and `.ico`. A `.syso` named `*_windows_amd64.syso` is picked up
  automatically by `go build`. `windres`/`llvm-rc` also run on Linux.
- **Version stamping** works everywhere: `-X main.version=…` (uninitialised
  string var), e.g. `-X main.version=$(git describe --tags)`.

## 5. Packaging and distribution

### 5.1 Linux

| Toolkit | Artifact | Notes |
|---|---|---|
| Fyne | `.tar.xz` (`fyne package -os linux`) | `usr/local` tree with `.desktop` + icon; `fyne install` installs it |
| go-gui | `.tar.gz` (`cmd/buildapp`) | binary + `.desktop` + icon + install script |
| Wails | AppImage / `.deb` / `.rpm` / Arch (`wails3 package GOOS=linux`) | also `wails3 task linux:create:appimage` |
| Gio | none | assemble `.desktop` + icon; AppImage/Flatpak/deb by hand |
| any | AppImage / Flatpak / `.deb` / `.rpm` | `nfpm` or `goreleaser` can emit `.deb`/`.rpm`; AppImage needs the GUI libs bundled |

A `.desktop` entry and an icon under `share/icons/hicolor/...` are what make the
app appear in the Omarchy/Hyprland launcher:

```ini
[Desktop Entry]
Type=Application
Name=E1 Recorder
Exec=/usr/bin/e1gui %U
Icon=e1gui
Categories=Utility;
Terminal=false
StartupWMClass=e1gui
```

`Icon=` names the icon without extension; install PNG/SVG under
`/usr/share/icons/hicolor/<size>/apps/`. `nfpm` packages the binary, `.desktop`
and icon with a `depends:` list (e.g. `libgtk-4-1`, `libwebkitgtk-6.0-4` for a
Wails app). For autostart, drop the same file in `~/.config/autostart/`. For an
Arch package, the existing `Makefile` install target (`Makefile:72-76`) is the
model to copy.

### 5.2 Windows

- **Portable `.exe`**: all toolkits can produce one. Add `-H=windowsgui`.

| Installer | From Linux? | Notes |
|---|---|---|
| NSIS via Wails | **yes** | `wails3 package GOOS=windows`; needs the `nsis` package (`makensis`). Practical in CI. |
| MSI via nfpm | **yes** | `formats: [msi]`; pure Go, no Windows SDK. |
| MSI via WiX 5 in Docker | **yes** | e.g. `jkroepke/wixtoolset` (WiX 5 + Wine). |
| MSI via `go-msi`/WiX 3 | no | `go-msi` expects a Windows machine and WiX 3. |
| MSI via `msitools` (`wixl`) | possible | version-sensitive; `wixl -a X64 -o app.msi app.wxs`. |
| MSIX via Wails | no | `makeappx.exe` is Windows-only; nfpm `formats: [msix]` is pure Go but **unverified**. |
| `.appx` via Fyne | no | `fyne release -os windows` uses `makeappx.exe`/`signtool.exe`. |

- **Code signing**: `osslsigncode` signs a PE from Linux with a `.pfx` and a
  timestamp server:

  ```sh
  osslsigncode sign -pkcs12 cert.pfx -pass "$PFX_PASS" -n "E1 Recorder" \
    -i https://example.com -t http://timestamp.digicert.com \
    -in e1gui.exe -out e1gui-signed.exe
  ```

  Windows-native: `signtool sign /f cert.pfx /fd SHA256 /tr
  http://timestamp.digicert.com /td SHA256 /a e1gui.exe`. Wails v3 has a
  built-in portable signer (`wails3 sign GOOS=windows`), and nfpm can sign
  MSI/MSIX. Azure Sign Tool's released binaries are Windows-only; `jsign` is a
  platform-independent alternative. The certificate needs the **Code Signing
  EKU**, and you should always timestamp (RFC 3161, SHA-256) or the signature
  dies with the certificate. Without a trusted certificate, SmartScreen still
  warns.

### 5.3 CI

A GitHub Actions matrix can build both targets from one workflow:

- pure-Go toolkits: one `ubuntu-latest` runner, two `go build` steps;
- Fyne: install `mingw-w64-gcc` (or use `fyne-cross` with Docker);
- Wails: `wails3 task setup:docker` for Linux/macOS, native Go for Windows.

```yaml
strategy:
  matrix:
    include:
      - { os: ubuntu-latest,  goos: linux }
      - { os: windows-latest, goos: windows }
runs-on: ${{ matrix.os }}
steps:
  - uses: actions/checkout@v4
  - uses: actions/setup-go@v5
    with: { go-version: '1.26' }
  - run: go build -trimpath -ldflags "-s -w" -o app ./cmd/e1gui
    env: { GOOS: '${{ matrix.goos }}' }
  - uses: actions/upload-artifact@v4
    with: { name: app-${{ matrix.goos }}, path: app* }
```

`goreleaser` is convenient for pure-Go builds but defaults to
`CGO_ENABLED=0`; CGO toolkits need per-target `overrides` (e.g. `CC=
x86_64-w64-mingw32-gcc` for `windows/amd64`) or Docker. nfpm can then package
the results as `.deb`/`.rpm`/`.msi`/`.msix`. **Unverified** here.

## 6. Applying it to `e1ctl`

### 6.1 Layout

Keep the GUI a separate command in the same module so it can reuse
`internal/config` and any future client code:

```
cmd/e1gui/main.go        # window setup, talks to e1ctl serve
internal/gui/           # view code, HTTP client, state
```

The module directive is `go 1.26.0` (go.mod:3). go-gui (1.26+) fits without a
bump; unison (1.27+) and any newer dependency may force one.

### 6.2 Build targets

Add Makefile targets alongside `build` (`Makefile:21-22`):

```make
gui:
	CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o e1gui ./cmd/e1gui
gui-windows:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H=windowsgui" -o e1gui.exe ./cmd/e1gui
```

(For Fyne, replace `CGO_ENABLED=0` with the MinGW commands in §4.2.)

### 6.3 API notes for the UI

From note 01 §4–§6 and §10:

- Base URL `127.0.0.1:8787` (`server.addr`); a token is required only for a
  non-loopback bind, sent as `Authorization: Bearer`.
- `POST /v1/sync` is asynchronous; progress comes from `/v1/events` (SSE), not
  from `/v1/jobs`. A UI should read `/v1/jobs` before starting another sync
  (`sync_on_start` may already be running one).
- There is no per-recording copy or cancel route yet; a UI that needs them
  needs `POST /v1/recordings/{id}/pull` and `POST /v1/jobs/<id>/cancel` (or
  the CLI `e1ctl pull`).
- `/v1/jobs` and store-backed `/v1/recordings/{id}` use capitalised JSON keys;
  prefer `/v1/recordings` and tolerate both.
- Distinguish “service down” (connection refused) from “pen not connected”
  (`502`).
- All sync should go through the HTTP server so only one sync runs.

## 7. Gotchas

- **CGO is the fork in the road.** Fyne and Gio, and Wails by default, make the
  Linux build a CGO build; go-gui/unison keep `CGO_ENABLED=0`. `e1ctl` today is
  pure Go (`modernc.org/sqlite`), so a CGO toolkit is a new build constraint for
  the whole module.
- **Windows GUI subsystem**: forget `-H=windowsgui` and the app opens a console
  window.
- **Fyne without MinGW**: the build fails with `windows.h: No such file or
  directory` (verified) or `-mthreads` if the host gcc is used.
- **Docker socket**: `fyne-cross` is unusable until `david` is in the `docker`
  group.
- **Wayland**: Fyne auto-detects Wayland and falls back to X11 when the
  compositor lacks `xdg-decoration`; go-gui has a native Wayland backend and
  `GOGUI_WAYLAND=0` to force X11. Both are fine on Hyprland.
- **New toolkits**: go-gui and unison are `v0.x`; pin a version and read the
  upgrade notes.
- **Pre-1.0 Gio**: do not `go get -u`; use `go get gioui.org@latest`.
- **Runtime libs**: a CGO-free Linux GUI still needs `libX11`/`libGL` (or
  go-gui's `GOGUI_RENDERER=soft`) on the target; a Fyne/Gio binary links the
  X11/Wayland/GL libraries listed in §3.3.
- **Wails runtime**: a Wails Linux app needs GTK4 + WebKitGTK 6.0 on the target
  (or the experimental `-tags purego`), and a Windows app needs the WebView2
  Runtime. The v2 cross-compile bug (#4262) is fixed in v2.10.2+/v3.
- **Installers/signing are not cross-platform**: `.appx`/MSIX via Wails and
  `.pkg` need Windows/macOS; NSIS (Wails), nfpm MSI and `osslsigncode` do run
  on Linux. Linux `.tar.xz`/`.tar.gz` and a portable `.exe` are the realistic
  cross-built artifacts.

## 8. Sources (read 2026-12-01)

**This host** — commands run 2026-12-01: `go version`, `go env`, `pacman -Q`/`-Ss`,
`pkg-config`, `file`, `objdump -p`, and the go-gui, Fyne and Gio probes quoted
above.

- [Fyne](https://fyne.io/) —
  [install](https://docs.fyne.io/started/quick/),
  [packaging](https://docs.fyne.io/started/packaging/),
  [cross-compiling](https://docs.fyne.io/started/cross-compiling/),
  [compile options](https://docs.fyne.io/explore/compiling/),
  [troubleshooting](https://docs.fyne.io/faq/troubleshoot/)
- [fyne-cross](https://github.com/fyne-io/fyne-cross) and
  [fyne-cross-images](https://github.com/fyne-io/fyne-cross-images)
- [pkg.go.dev — fyne.io/fyne/v2 v2.8.3](https://pkg.go.dev/fyne.io/fyne/v2)
- [Gio](https://gioui.org/) —
  [install](https://gioui.org/doc/install),
  [Linux](https://gioui.org/doc/install/linux),
  [Windows](https://gioui.org/doc/install/windows),
  [architecture](https://gioui.org/doc/architecture),
  [common errors](https://gioui.org/doc/learn/common-errors)
- [pkg.go.dev — gioui.org v0.10.3](https://pkg.go.dev/gioui.org@v0.10.3),
  [gioui.org/x](https://pkg.go.dev/gioui.org/x),
  [gogio](https://pkg.go.dev/gioui.org/cmd/gogio)
- [go-gui](https://github.com/go-gui-org/go-gui) —
  [pkg.go.dev](https://pkg.go.dev/github.com/go-gui-org/go-gui),
  [docs wiki](https://github.com/go-gui-org/go-gui/wiki)
- [unison](https://github.com/richardwilkes/unison) —
  [pkg.go.dev](https://pkg.go.dev/github.com/richardwilkes/unison)
- [Wails v3](https://v3.wails.io/) —
  [cross-platform building](https://v3.wails.io/guides/build/cross-platform/),
  [building](https://v3.wails.io/guides/build/building/),
  [Windows packaging](https://v3.wails.io/guides/build/windows/),
  [Linux packaging](https://v3.wails.io/guides/build/linux/),
  [signing](https://v3.wails.io/guides/build/signing/),
  [MSIX](https://v3.wails.io/guides/build/msix/),
  [installers](https://v3.wails.io/guides/installers/);
  [v2.10.2 release](https://github.com/wailsapp/wails/releases/tag/v2.10.2)
- [webview](https://github.com/webview/webview),
  [walk](https://github.com/lxn/walk)
- Packaging/signing: [nfpm](https://nfpm.goreleaser.com/docs/configuration/),
  [GoReleaser Go builds](https://goreleaser.com/customization/builds/go/),
  [osslsigncode](https://github.com/mtrojnar/osslsigncode),
  [go-winres](https://github.com/tc-hib/go-winres),
  [rsrc](https://github.com/akavel/rsrc),
  [Desktop Entry spec](https://specifications.freedesktop.org/desktop-entry-spec/1.5/recognized-keys.html)
- External (not authoritative): “Cross-compilation with Wails” (Wayback copy of
  chriswheeler.dev, 2025-12-09)
