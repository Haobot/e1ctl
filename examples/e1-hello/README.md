# e1-hello — a minimal native-menu app for the pen

A smallest-possible **Option B** demo: one extra entry in the stock Sogou E1
grid that launches a QML page, without touching the vendor firmware partitions.
It exercises the same mechanisms as `AutoAction/sougou_e1` (patched menu
resource, launcher router, loopback trigger) in a few small files.

## Design

```
 stock grid (patched SogouE1)
        │ tap entry “Hello e1ctl” (funcId 8)
        ▼
 POST http://127.0.0.1:8767/8
        │
 ┌──────┴───────────────────────────────┐
 │ hello-entry (static Go, loopback)    │
 │  · writes /tmp/e1-hello.enabled      │
 │  · killall SogouE1 (frees fb0)       │
 └──────┬───────────────────────────────┘
        │ init respawns SogouLunchProbe.sh
        ▼
 /oem/SogouLunch.sh (router)
   marker present → exec launch.sh
   marker absent  → start hello-entry once, exec stock launcher
        │
        ▼
 qmlscene Hello.qml  (linuxfb, 320×320, software rendering)
   tap anywhere → Qt.quit()
        │ launch.sh exits, clears marker
        ▼
 exec /usr/bin/SogouLunch.sh  → stock recorder UI returns
```

Why each piece exists:

- **Menu patch** — the vendor UI has no plugin API; adding a grid row plus a
  `case` that POSTs to loopback is the only way to hand control to user code
  while keeping the recorder’s own pages.
- **Router** — `/etc/inittab` respawns `/usr/bin/SogouLunchProbe.sh`, which
  prefers `/oem/SogouLunch.sh`. That gives a writable hook at every UI start.
- **Trigger daemon** — QML can send HTTP but cannot execute programs, so a tiny
  loopback listener bridges the menu to `launch.sh`.
- **Marker file** — lets the next launcher respawn pick the app even though the
  previous UI was killed; tmpfs makes it disappear on reboot.
- **Fallback** — if the patched binary or launch fails, deleting
  `/userdata/system/SogouE1` and `/oem/SogouLunch.sh` restores the untouched
  stock UI.

## Files

| File | Role |
|---|---|
| `Hello.qml` | 320×320 QML page: greeting, clock, tap-to-close |
| `entry/main.go` | static arm64 HTTP trigger (`127.0.0.1:8767`) |
| `tools/patch_menu.py` | inserts the menu entry + POST case into a pulled `SogouE1` |
| `tools/make_icon.py` | generates `icon.png` (no image dependencies) |
| `router.sh` | installed as `/oem/SogouLunch.sh` |
| `launch.sh` | owns the framebuffer, runs `qmlscene`, hands back to stock |
| `install.sh` / `uninstall.sh` | build/patch/deploy and rollback |

## Patch mechanics

- Slot: file offset `4912517`; `data[p-8:p-4]` = compressed size (2103),
  `data[p-4:p]` = uncompressed size (8468).
- The patcher asserts the stock SHA-256
  (`d21daad748…ce332800`), strips comment-only lines, removes leading
  whitespace, inserts the `ListElement`/`case`, recompresses with zlib level 9
  and refuses to write unless it still fits the fixed slot.
- Current result: 1975 / 2099 compressed bytes, ~124 bytes of headroom.
- Offsets are version-pinned; a different `SogouE1` build must not be patched.

## Use

```sh
# build + patch + deploy (RESTART=1 reloads the UI)
RESTART=1 ./install.sh

# trigger from the host without tapping
adb forward tcp:8767 tcp:8767
curl -X POST http://127.0.0.1:8767/8
adb shell 'pidof qmlscene entry-arm64 SogouE1; tail -5 /mnt/sdcard/e1-linux/hello/hello.log'

# restore the stock UI
./uninstall.sh
PURGE=1 ./uninstall.sh   # also delete /mnt/sdcard/e1-linux/hello
```

Environment overrides for `install.sh`: `TITLE`, `FUNC_ID` (default 8), `PORT`
(default 8767), `E1_SERIAL`.

## Extending

- Change the visible name/icon/funcId/port through `patch_menu.py`/installer
  flags; keep funcIds unique and ≥ 8.
- Replace `Hello.qml` with real QML; the page can talk to a backend over HTTP.
- Add a backend next to `entry/main.go` (Python via a Debian rootfs loader, or
  another static binary) and have the entry service start it before
  `qmlscene`.
- Keep `hello-entry` bound to `127.0.0.1`; it has no authentication and exists
  only to bridge the menu.

## Verified on hardware (2026-11-30)

On the unit whose `/usr/bin/SogouE1` hashes to `d21daad748…ce332800`:

- the patched binary boots from `/userdata/system/SogouE1` and the stock menu
  loads with the extra entry;
- `POST /8` makes the trigger daemon write the marker and stop `SogouE1`; the
  respawned router launches `qmlscene Hello.qml`, which initializes linuxfb/DRM
  successfully;
- killing `qmlscene` runs the launcher’s fallback and the recorder UI returns
  within seconds;
- the trigger daemon survives UI restarts because the router restarts it when
  missing.
- installed and triggered over adb TCP (`192.168.3.228:5555`) on 2026-11-30:
  `E1_SERIAL=192.168.3.228:5555 RESTART=1 ./install.sh`, then
  `adb forward tcp:8767 tcp:8767` and `curl -X POST http://127.0.0.1:8767/8`;
  the patched menu and trigger path work unchanged over the network link.

Not physically exercised: tapping the new grid row (its QML `case` is present
and syntactically valid, but no touch was injected) and a visual screenshot
(`/dev/fb0` reads black because Qt renders through DRM). Both are covered by
process/log checks instead.

## Caveats

- Works only on the pinned stock build; the patcher aborts otherwise.
- Suspend freezes `qmlscene`; close the app before expecting long-running work,
  or run services under the boot hook instead.
- `/dev/fb0` reads black on this unit because the Qt UI renders through DRM;
  verify visually on the device or through the Qt VNC platform plugin.
- The UI is software-rendered and the pen has no GPU; keep QML simple.
