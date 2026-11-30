# e1-discovery — see e1ctl hosts from the pen

Adds one **e1ctl** entry to the stock Sogou E1 grid. Tapping it stops the
recorder UI, runs `Hosts.qml` under the pen's own `qmlscene`, and hands the
framebuffer back when the page closes. The page talks HTTP to a small arm64 Go
backend (`discover/`) on `127.0.0.1:8768`, which browses `_e1ctl._tcp` over
mDNS and can proxy a sync job to the selected host. Design:
`notes/archive/08-discovery-design.md` §4.

## Files

| File | Role |
|---|---|
| `Hosts.qml` | 320×320 software-rendered page: Wi-Fi banner, host list, per-host **Sync**, job state |
| `router.sh` | installed as `/oem/SogouLunch.sh`; routes the trigger and keeps the backend alive |
| `launch.sh` | removes the marker, owns the framebuffer, runs `qmlscene`, restarts stock |
| `tools/patch_menu.py` | inserts the funcId 9 menu entry + POST case into a pulled `SogouE1` |
| `tools/make_icon.py` | generates `icon.png` (no image dependencies) |
| `install.sh` / `uninstall.sh` | build/patch/deploy and rollback |
| `advertise-boot.sh` | sourced from `auto_reboot.sh`; starts `discover-arm64 advertise` at boot (opt-in) |
| `discover/` | nested Go module; `serve` provides the loopback backend, `advertise` publishes this pen |

```
stock grid (patched SogouE1, funcId 9)
        │ POST http://127.0.0.1:8768/9
        ▼
discover-arm64 serve ── writes /tmp/e1-discovery.enabled, killall SogouE1
        │ init respawns SogouLunchProbe.sh
        ▼
/oem/SogouLunch.sh (router)
   marker present → exec launch.sh
   marker absent  → start discover-arm64 serve if needed, exec stock launcher
        ▼
qmlscene Hosts.qml (linuxfb, 320×320, softwarecontext)
   X / tap empty area → Qt.quit() → marker cleared → stock recorder UI
```

## Backend endpoints

All served by `discover-arm64 serve` on `127.0.0.1:8768`.

| Endpoint | Purpose |
|---|---|
| `POST /9` | menu trigger: write the marker and stop `SogouE1` |
| `GET /health` | liveness for the router/install checks |
| `GET /hosts` | fresh browse of `_e1ctl._tcp`, then parallel health probes |
| `POST /sync` | proxy `POST /v1/sync` to the selected host, Bearer token |
| `GET /jobs/<id>` | proxy `GET /v1/jobs/<id>` so the page can show progress |

`GET /hosts` returns:

```json
{"wifi":{"up":true,"addrs":["192.0.2.20"]},
 "service":"_e1ctl._tcp",
 "hosts":[{"instance":"living-room","host":"myhost.local.",
           "addr":"192.0.2.10","addrs":["192.0.2.10"],"port":8787,
           "txt":{"version":"0.2.0"},
           "health":{"ok":true,"version":"0.2.0"}}]}
```

When `wifi.up` is false the page says so and lists nothing. With no hosts it
says `no e1ctl hosts found`.

`POST /sync` takes `{"index":<index into the last /hosts result>}` (or
`{"addr":"ip:port"}`) plus the optional e1ctl fields `min_duration_sec` and
`dry_run`. It replies with the host's JSON, e.g.
`{"job":"sync-123","state":"running"}`, or `{"error":"…"}` on failure. The page
then polls `GET /jobs/<id>` every 2 s and shows the state verbatim, stopping once
it is no longer `running`. Transport and backend errors are displayed exactly as
returned; nothing is treated as success implicitly.

The backend reads the token from `/userdata/e1discovery/token` on every request
and never logs or returns it. Runtime overrides: `E1DISCOVERY_ADDR`
(default `127.0.0.1:8768`), `E1DISCOVERY_TOKEN_FILE`,
`E1DISCOVERY_SERVICE` (`_e1ctl._tcp`), `E1DISCOVERY_DOMAIN` (`local.`),
`E1DISCOVERY_IFACE` (`wlan0`), `E1DISCOVERY_BROWSE_TIMEOUT` (`1500ms`).

## Advertising this pen (`_e1pen._tcp`)

`discover-arm64 advertise` is the reverse direction: the pen publishes itself
so a host running `e1ctl serve` with `pen.enabled: true` can find it and
`adb connect` to it (note 09 §3.2).

```sh
discover-arm64 advertise                # publish until interrupted
discover-arm64 advertise -probe-only    # just switch adbd to TCP and report
discover-arm64 advertise -timeout 30s   # publish for a bounded time
```

The advertisement is `_e1pen._tcp` with TXT `serial` (the product serial from
`/proc/cmdline`), `model`, `adb=5555`, `name` (the pen hostname) and `version`.
The SRV port is the adb port, so the host knows where to connect.

For the host to connect, adbd must listen on TCP. The stock adbd has no
`service.adb.tcp.port` code, so `adb tcpip 5555` does nothing; the advertiser
applies the functionfs workaround instead (note 03 §5): stop adbd, unmount
`/dev/usb-ffs/adb`, start adbd again. That unmounts the USB adb function, so:

- a pen advertising at boot is reachable over Wi-Fi but **not over USB** until
  the next reboot;
- the advertiser refuses while a USB host is attached (the UDC is not
  `not attached`), so it never drops a cable that is in use.

Runtime overrides: `E1DISCOVERY_ADVERTISE_IFACE` (`wlan0`),
`E1DISCOVERY_ADVERTISE_ADB_PORT` (`5555`), `E1DISCOVERY_ADVERTISE_SERVICE`
(`_e1pen._tcp`), `E1DISCOVERY_ADVERTISE_DOMAIN` (`local.`),
`E1DISCOVERY_ADVERTISE_INSTANCE` (default: sanitized hostname). The loop
re-resolves the address and retries, so it can start before Wi-Fi is associated
and picks up a DHCP change.

`install.sh` pushes `advertise-boot.sh` and, with `ADVERTISE=1`, appends one
`source` line to `/userdata/cfg/rockchip_test/auto_reboot.sh`. The hook lives in
its own file because e1ctl's program install overwrites `auto_reboot.sh`
(note 05 §3). `uninstall.sh` removes the line and the script.

The advertiser is battery-aware: at 10% or less while discharging it logs and
stops advertising, and resumes on the next loop once the battery recovers.

## Install

Requirements: the nested `discover/` module, `go`, `python3`, `adb`, and a
pulled `/usr/bin/SogouE1` matching the pinned stock SHA-256
(`d21daad748…ce332800`).

```sh
RESTART=1 ./install.sh
# or with a token:
E1CTL_DISCOVERY_TOKEN='…' ./install.sh
./install.sh --token-file ~/.config/e1ctl/token
```

`install.sh`:

1. builds `discover/discover-arm64` for linux/arm64;
2. generates `icon.png`;
3. refuses to continue if `/userdata/system/SogouE1` or `/oem/SogouLunch.sh`
   already exists, unless `FORCE=1`;
4. pulls `/usr/bin/SogouE1`, patches it (`funcId 9`, port 8768, title `e1ctl`),
   backing any existing override up to `examples/e1-discovery/backup-<timestamp>/`
   on the host;
5. pushes `Hosts.qml`, `discover-arm64`, `launch.sh`, `router.sh`, `icon.png`
   to `/mnt/sdcard/e1-linux/discovery` and installs the two overrides
   (`chmod 755`);
6. verifies remote hashes against the local builds, optionally restarts the UI
   and disables Wi-Fi power save.

Environment variables:

| Variable | Default | Meaning |
|---|---|---|
| `E1_SERIAL` | – | `adb -s` serial for a network/USB device |
| `FORCE` | `0` | allow overwriting an existing override (after backup) |
| `RESTART` | `0` | `killall SogouE1` after install so the patched menu loads |
| `MDNS_POWER_SAVE_OFF` | `0` | run `iw dev wlan0 set power_save off` (best effort) |
| `ADVERTISE` | `0` | append the boot advertiser hook to `auto_reboot.sh` |
| `E1CTL_DISCOVERY_TOKEN` | – | token written to the pen without echoing it |
| `--token-file PATH` | – | push this host file as the token instead |

### Token provisioning

`E1CTL_DISCOVERY_TOKEN` wins over `--token-file`. Either way the value goes to
`/userdata/e1discovery/token` mode `0600`; it is never printed by the scripts.
With no token the app still installs: `/hosts` lists discovered hosts, while
health probes and sync report that the token is missing. Rotate by reinstalling
or writing the file over `adb shell` with `umask 077`.

### Coexistence with e1-hello

Both examples need `/userdata/system/SogouE1` and `/oem/SogouLunch.sh`; there is
only one writable menu slot and about 124 bytes of compressed headroom in this
firmware, so only one can be installed at a time. `install.sh` therefore guards
on existing overrides and backs them up before `FORCE=1` overwrites. To switch
apps, uninstall the current one, then install the other; restore a previous
override manually from `examples/e1-discovery/backup-*/`.

## Uninstall

```sh
./uninstall.sh            # remove overrides, keep app files and token
PURGE=1 ./uninstall.sh    # also delete /mnt/sdcard/e1-linux/discovery and the token
```

This kills `qmlscene` and `discover-arm64` (using `/tmp/e1discovery.pid` when
present), deletes the overrides and the `/tmp/e1-discovery.enabled` marker, and
restarts the stock UI. It does **not** restore a previous e1-hello override
automatically; backups remain under `examples/e1-discovery/backup-*/` for manual
restoration.

## Verification

On the host (with the device reachable):

```sh
adb forward tcp:8768 tcp:8768
curl http://127.0.0.1:8768/health
curl http://127.0.0.1:8768/hosts          # wifi.up, hosts[], health
curl -X POST http://127.0.0.1:8768/9      # menu trigger without tapping
```

On the pen:

```sh
pidof qmlscene discover-arm64 SogouE1
tail /mnt/sdcard/e1-linux/discovery/discovery.log
```

Expected: `/health` answers; `/hosts` lists the advertising host with its TXT
version and health; `POST /9` makes the marker appear and `SogouE1` exit; the
respawned router starts `qmlscene Hosts.qml`; the page lists the host and its
**Sync** button returns a job id whose state changes from `running`; closing the
page restores the recorder UI. Rollback leaves `/userdata/system/SogouE1` and
`/oem/SogouLunch.sh` deleted and the stock binary untouched.

Headless alternative while debugging discovery: push `discover-arm64` and run
`discover-arm64 browse --timeout 5s` in an `adb shell`.

## Verified on hardware (2026-11-30)

- Host: `e1ctl serve` with `mdns.enabled: true`, a token and
  `--addr 0.0.0.0:53317` advertised `test-host` on `192.168.3.189` and
  `192.168.3.94`; `e1ctl discover --json` re-discovered it with the actual port
  and the TXT `{path:/v1, version:0.2.0, auth:required}`.
- Pen browse: the associated pen (`192.168.3.228`, `wlan0`, SSID
  `HUAWEI-10P8UN`) ran `discover-arm64 browse --json` and listed the same host,
  addresses, port and TXT.
- Backend round trip: `discover-arm64 serve` on the pen returned `GET /hosts`
  with the host and `health.ok=true`, then `POST /sync` (`dry_run`) returned a
  job id and `GET /jobs/<id>` followed it to `done`. The host log showed the
  pen's IP making the requests.
- Menu/UI: with the app installed, `killall SogouE1` loaded the patched menu and
  the router started the backend; `POST /9` started `qmlscene Hosts.qml`, and
  the page polled `/hosts` every 3 s (visible as `/healthz` requests from the
  pen).
- Coexistence: with e1-hello installed, `install.sh` refused (exit 1); after
  `FORCE=1` it backed e1-hello up to `backup-<timestamp>/`. `uninstall.sh`
  restored the stock UI; the e1-hello overrides were then restored from the
  backup and verified by SHA-256.
- The host's Mihomo TUN address (`198.18.0.1`) was not advertised, confirming
  the address denylist against a real VPN interface.
- Pen advertise: `discover-arm64 advertise` published `_e1pen._tcp` as
  `rockchip` on `192.168.3.228:5555` with TXT `serial=5304061010010361`,
  `model=Rockchip RK3308 evb digital-pdm mic v13 board`, `adb=5555`,
  `name=rockchip`, `version=0.2.0`; `discover-arm64 browse -service _e1pen._tcp`
  on the pen listed the same instance, address and TXT.

Deployment notes found while testing:

- The pen must be able to reach the host's API port. On this host `ufw` is
  active and the default `8787` is blocked; the test used an allowed port
  (`53317`). Run `sudo ufw allow 8787/tcp` (or your port) for a real install.
- `install.sh` writes the token through a temp file + `adb push`; piping it
  into `adb shell 'cat > file'` hangs on a network adb transport.
- `uninstall.sh` force-kills `qmlscene`; a plain `killall` left it holding
  `/dev/fb0` and the stock UI could not restart.

## Caveats

- Works only on the pinned stock build; the patcher aborts on another SHA-256.
- `Sync` needs the discovered host to reach the pen over adb (USB or
  `adb connect`); the page shows the host's error otherwise.
- The UI is software-rendered; `Hosts.qml` deliberately has no animations or
  shader effects. Suspend freezes `qmlscene`, so close the page before expecting
  background work.
- `/dev/fb0` screenshots read black because Qt renders through DRM; verify
  visually or via process/log checks.
