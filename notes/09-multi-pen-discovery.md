# 09 — Multi-pen discovery and the Omarchy plugin

Design and plan for discovering **new pens over the network** as well as
**USB-connected pens**, and for letting the Omarchy plugin work with **several
pens at once**. It builds on [07-zeroconf-discovery.md](07-zeroconf-discovery.md)
and the now-implemented direction A in
[archive/08-discovery-design.md](archive/08-discovery-design.md): `e1ctl serve`
advertises `_e1ctl._tcp` so a pen can find the host. This note adds direction B
(the pen advertises itself so the host can `adb connect` it) and the multi-pen
model around it.

Nothing here is implemented. The plugin today is single-pen; the e1ctl API
already carries a `device` parameter on most routes but the server, the store
and the plugin all behave as if one pen exists at a time.

## 1. Goal and non-goals

### 1.1 Goal

- e1ctl discovers every pen that is reachable: USB pens from `adb`, network
  pens from mDNS `_e1pen._tcp`.
- A network pen appears automatically (opt-in) and is connected with
  `adb connect <ip>:5555`, after which it is just another adb device.
- One `e1ctl serve` manages all pens; every device route takes `?device=`.
- The Omarchy plugin lists the pens, lets the user pick one, and shows
  per-pen state, sync and recordings.
- A pen can be added or removed at any time (USB hotplug, Wi-Fi join/leave,
  reboot) without restarting e1ctl or the plugin.

### 1.2 Non-goals

- No cloud or account features; no pen-side login.
- No automatic multi-pen sync queue in the first version (one sync at a time,
  selected device).
- No mDNS reflector / cross-subnet discovery (note 07 §5).
- No change to the USB sync path or the recording database format.

## 2. Current state

### 2.1 e1ctl

- `internal/e1/detect.go` — `List` runs `adb devices` and probes every serial
  (`RK3308` + `E1-DATA.db`); `Pick` selects the configured serial or the first
  device. `Device` (`internal/e1/types.go:24-38`) is the adb-centric view:
  `serial`, `sn`, `model`, `battery`, `freeBytes`, `ssid`, `lastSeen`.
- `internal/server/server.go` — `/v1/devices` lists devices; `/v1/status`,
  `/v1/recordings` and `/v1/programs` take `?device=SERIAL`, and
  `POST /v1/sync` takes `device` in the JSON body. `handleSync`
  (`server.go:356-396`) reads `body.Device` and passes it to the worker.
- `internal/sync/sync.go` — `Event` already carries `Device` (the adb serial),
  so progress can be routed per pen; `Options.Serial` selects the pen.
- `internal/store/store.go` — a `Device` table exists (`store.go:69-76`:
  `serial`, `sn`, `name`, `firstSeen`, `lastSeen`), but `Job`
  (`store.go:60-67`) has **no device field**, so `/v1/jobs` cannot be filtered
  by pen yet.
- `internal/mdns` — the host advertiser from note 08. `e1ctl discover
  --service _e1pen._tcp` already browses an arbitrary service.
- `internal/adb/adb.go` — `Devices` shells out to `adb devices`; there is no
  `track-devices` stream and no `adb connect` helper yet.

### 2.2 The pen app

`examples/e1-discovery/discover` has `browse` (find the host) and `serve`
(loopback backend). Note 08 §5 deferred `advertise`; this note implements it.

### 2.3 The Omarchy plugin

`omarchy/taweili.e1ctl` is a single-device panel:

- `manifest.json` — settings `server`, `device` (adb serial, empty = first E1),
  `refreshIntervalSec`, `minDurationSec`, `notifyOnSync`, `icon`, `audioDir`.
- `Api.js` — curl builders; `devicesPath` exists (`/v1/devices`) but is unused;
  every path takes `?device=` via `queryFor(settings)`.
- `BarWidget.qml` — one `status`, one `jobs` list, one `deviceSerial`; refresh
  fetches `/v1/status` and `/v1/jobs`; sync posts `{device: deviceSerial}`;
  `/v1/events` progress is applied globally.
- `Panel.qml` — one context strip (pen, battery ring, sync) and one library.
- `Model.js` — pure helpers for state, jobs, recordings; no multi-pen concept.

## 3. Discovery model

### 3.1 Direction A — host advertises (done)

`e1ctl serve` registers `_e1ctl._tcp` with `path`, `version`, `auth=required`
when `mdns.enabled`, a token and a non-loopback bind are present
(`internal/mdns`, note 08 §3). The pen app browses it to reach the host. This
direction is unchanged.

### 3.2 Direction B — pen advertises (new)

`discover-arm64 advertise` publishes `_e1pen._tcp` on the pen's `wlan0`:

| TXT key | Value | Why |
|---|---|---|
| `serial` | product serial (`androidboot.serialno`) | stable identity across DHCP |
| `model` | `E1` | display / filter |
| `adb` | `5555` | the port the host should `adb connect` |
| `name` | pen hostname | display |
| `version` | `0.2.0` | future compatibility |

The advertiser runs from the boot hook (`/userdata/cfg/rockchip_test/auto_reboot.sh`,
note 05 §3) or while the discovery app is open. It needs adbd listening on TCP
5555; the stock `tcpip:` service is a stub, so use the functionfs workaround
(note 03 §5) and re-assert it on boot. mDNS is multicast on the LAN, so the
pen and host must share an L2 segment (note 07 §5).

### 3.3 USB pens

USB pens need no new discovery: `adb devices` already lists them and `e1.List`
probes them. The registry treats `transport=usb` pens as always present while
adb reports them; the plugin should refresh on a timer and on demand.

### 3.4 Unified pen registry

The host keeps a registry that merges both sources:

```go
type Pen struct {
    Serial    string    `json:"serial"`    // adb serial; for network pens, the last ip:port
    SN        string    `json:"sn"`        // stable product serial
    Name      string    `json:"name"`
    Model     string    `json:"model"`
    Transport string    `json:"transport"` // usb | network
    Addr      string    `json:"addr"`      // ip:port for network pens
    Reachable bool      `json:"reachable"`
    LastSeen  time.Time `json:"lastSeen"`
}
```

- **Identity**: the product `SN` is the stable key; the adb serial is the
  transport address. A network pen's adb serial (`ip:5555`) changes on DHCP, so
  the registry maps `SN -> last addr` and reconnects.
- **Sources**: `e1.List` (adb/USB) and the `_e1pen._tcp` browser (network).
- **Liveness**: a pen is `reachable` when `adb` reports it and the probe
  succeeds; a network pen with no mDNS announcement and no adb device is
  `reachable=false` but kept for `ttl` so a transient Wi-Fi drop does not forget
  it.
- **Events**: the registry emits `pen-added`, `pen-removed`, `pen-reachable` and
  `pen-unreachable` so the plugin can react without polling everything.

## 4. e1ctl update

### 4.1 Configuration

New `pen` section (`internal/config/config.go`), alongside `mdns`:

```yaml
pen:
  enabled: false          # browse _e1pen._tcp; opt-in like mdns
  service: _e1pen._tcp
  domain: local.
  interface: ""           # empty = default-route interface
  auto_connect: false     # run `adb connect` for newly seen network pens
  connect_timeout: 5s
  allow: []               # optional SN allowlist; empty = every advertiser
  ttl: 1h                 # forget a network pen after this silence
```

Environment overrides: `E1CTL_PEN_ENABLED`, `E1CTL_PEN_SERVICE`,
`E1CTL_PEN_DOMAIN`, `E1CTL_PEN_INTERFACE`, `E1CTL_PEN_AUTO_CONNECT`,
`E1CTL_PEN_TTL`. `Validate` checks the service shape, the domain and the TTL.

### 4.2 `internal/pendisco`

New package, mirroring `internal/mdns`:

```go
type Discoverer struct { … }
func NewDiscoverer(cfg config.Config, adb *adb.Client, log *log.Logger) *Discoverer
func (d *Discoverer) Start(ctx context.Context) error
func (d *Discoverer) Stop()
func (d *Discoverer) Pens(ctx context.Context) []Pen
func (d *Discoverer) Events() <-chan Event   // pen-added / pen-removed / …
```

- One long-lived `zeroconf.Resolver` with a single `Browse` is fine here (note
  08 §3.5: do not reuse a resolver across cancelled `Browse` calls; a single
  browse for the process lifetime avoids that).
- `SelectIPTraffic(IPv4)` by default; `SelectIfaces` when `pen.interface` is set.
- On a new entry: parse TXT, dedupe by `serial`/SN, and if `auto_connect` and
  the SN is allowed, run `adb connect <addr>:<adb>`; confirm with `adb devices`
  and a probe. On success, upsert the registry.
- Periodically re-browse / re-probe; expire entries older than `ttl`.
- `registerProxy`-style stubbable hooks (`browseFn`, `connectFn`) for tests.

### 4.3 `serve` lifecycle

`Server.Run` already starts the host advertiser (`internal/server/server.go`,
note 08 §3.4). Add a second hook, `PenDiscoverer` (`Start(ctx) error; Stop()`),
started after the listener is up and stopped on every exit path. `serve.go`
builds it with `pendisco.NewDiscoverer(...)`. The registry is in-memory with a
store-backed `pens` table for last-known addresses.

### 4.4 HTTP API

Keep `/v1/devices` unchanged for compatibility. Add:

| Route | Purpose |
|---|---|
| `GET /v1/pens` | the registry: every known pen with `transport`, `addr`, `reachable`, `lastSeen` |
| `GET /v1/pens/{serial}` | one pen |
| `POST /v1/pens/{serial}/connect` | manual `adb connect` for a network pen |
| `DELETE /v1/pens/{serial}` | forget a pen (and `adb disconnect` if network) |
| `GET /v1/pens/events` | SSE for `pen-added` / `pen-removed` / reachability |

Existing device routes already take `?device=`. Add `device` to `POST /v1/sync`'s
response? No — the job needs it (see §4.6).

### 4.5 CLI

- `e1ctl pens` — table/`--json` list of the registry (like `e1ctl discover`, but
  from the server's registry; or a direct browse when the server is down).
- `e1ctl connect <ip:port>` — manual `adb connect` + probe, for a pen that is
  advertising but not auto-connected.
- `e1ctl discover --service _e1pen._tcp` already works for debugging.
- `e1ctl sync --device S` already exists.

### 4.6 Store

- Add `device` (serial) to `Job` and to `/v1/jobs` responses; migrate the table.
  This is required so the plugin can show per-pen job state and so a job from
  pen A is not shown as pen B's.
- Extend the `Device` table (or add `pens`) with `transport`, `addr`,
  `lastSeen`, and a `connected` flag. `e1sync` already calls `UpsertDevice`
  (`internal/sync/sync.go:175-179`), so USB pens are recorded automatically.

## 5. Pen-side changes

- `examples/e1-discovery/discover/advertise.go` — `_e1pen._tcp` advertiser:
  - reads the product serial once (`/proc/cmdline`),
  - ensures adbd is listening on TCP 5555 (functionfs workaround, note 03 §5),
  - registers with `RegisterProxy` (explicit IP strings, the note 08 §3
    `bareHost` rule applies to the host name, not the IPs),
  - re-announces on Wi-Fi changes (poll `wpa_cli status` or re-register on a
    timer).
- `router.sh` / the boot hook starts `advertise` alongside `serve`; the
  discovery app's `serve` mode can also advertise while the UI is open.
- Battery: advertising is cheap, but adbd-on-TCP and multicast receive cost
  power; document `MDNS_POWER_SAVE_OFF` (note 08 §4.7) and keep power save in
  mind.

## 6. Multiple pens in the plugin

### 6.1 API assumptions

- The plugin reads `/v1/pens` each refresh and keeps a local list.
- The preferred pen is `settings.device` if it is present and reachable, else
  the first reachable pen. A transient disappearance keeps the selection but
  shows `unreachable`.
- All status/recordings/programs/sync calls carry `?device=<selected>`.
- `/v1/events` already carries `Device`; the plugin filters progress by the
  selected pen (and shows a compact indicator if another pen is syncing).

### 6.2 `Api.js`

- Add `pensPath(settings)` → `/v1/pens`, `penPath(settings, serial)`,
  `penConnectPath`.
- Keep `validateSerial`; network adb serials are `ip:port`, which already match
  `SERIAL_RE`.
- Add `parsePens(body)` (tolerant, like the other parsers).

### 6.3 `Model.js`

- `penTransportKey(pen)` → `pen.transport.usb` | `pen.transport.network`.
- `reachablePens(pens)`, `selectPen(pens, preferred)` (preferred if reachable,
  else first reachable, else null).
- `jobsForDevice(jobs, serial)` — filter `/v1/jobs` by the new `device` field.
- `aggregateState(pens, statuses)` — worst state across pens for the bar.
- Extend `attentionReasons` to include `unreachable` when a selected pen drops.

### 6.4 `BarWidget.qml`

- Add a `pensProc` fetch of `/v1/pens` in `refresh()`, plus optional
  `/v1/pens/events` SSE for add/remove.
- State: `pens`, `selectedSerial`, `statusBySerial` (cache), `jobsBySerial`.
- `selected` resolved via `Model.selectPen`; `applyStatus` writes to
  `statusBySerial[selectedSerial]` and the visible `status`.
- Tooltip: one block per reachable pen (`name · transport · battery · clock`),
  plus a count when more than one; keep the existing single-pen layout when
  there is exactly one.
- Bar glyph: unchanged; optionally a small count badge when `pens.length > 1`.
- `startSync` posts `{device: selectedSerial, ...}`.
- IPC: add `select(serial)` and expose `pens`/`selectedSerial` in `status()`.

### 6.5 `Panel.qml`

- Add a **device selector** row (Repeater of pill buttons: name + transport
  badge + battery) visible when `pens.length > 1`; clicking sets
  `selectedSerial` and refreshes.
- The context strip, summary, filters and library follow the selection; the
  header shows the selected pen's name and transport.
- If a pen is unreachable, show it disabled with an "unreachable" hint; **Sync**
  is disabled until it returns.
- Advanced → service controls stay global; **Sync** and **Copy** are per pen.

### 6.6 Manifest and i18n

- `manifest.json`: update `device` description ("preferred pen; empty = the
  first reachable"), add `showDeviceSelector` (default `true`) and
  `deviceRefreshSec` (default 30) if a separate pens poll is desired.
- `i18n/en.json` / `zh-CN.json`: `pen.selector`, `pen.transport.usb`,
  `pen.transport.network`, `pen.unreachable`, `pen.count`, `pen.connect`.

### 6.7 Jobs and events per device

- With `Job.device` in the store, `/v1/jobs` returns it and the plugin filters.
- The server should reject a sync whose `device` is unknown (404) instead of
  silently falling back to the first pen.
- One sync at a time globally is acceptable for M3; a per-device queue is a
  later milestone.

## 7. Security and exposure

- `adb connect` is unencrypted root on the LAN (note 03 §5). Auto-connect must
  be opt-in (`pen.auto_connect: false` by default) and ideally restricted by
  `pen.allow` (SN allowlist). A manual `e1ctl connect` is always available.
- `_e1pen._tcp` reveals the pen's serial, model and IP to anyone on the L2
  segment. That is acceptable on a trusted LAN, like `_e1ctl._tcp`; it is not a
  secret. The API token is never published in TXT.
- The host still refuses a non-loopback bind without a token (README §2.4), and
  the pen client still sends the bearer token.
- The pen must reach the host's API port; the host firewall must allow it
  (live finding from note 08 §12: `ufw` blocked 8787).

## 8. Migration and compatibility

- Single-pen users see no change: `device` empty selects the first reachable
  pen; `/v1/devices` and all existing routes keep their shapes.
- `/v1/devices` gains optional fields (`transport`, `addr`, `reachable`,
  `lastSeen`); old clients ignore them.
- `/v1/jobs` gains `device`; the plugin's existing tolerant parsing ignores
  unknown keys, but older plugins would show another pen's job — the store
  migration and the plugin ship together.
- The store migration is additive (new columns / a new table); no data is
  rewritten.

## 9. Risks and open questions

- **DHCP churn**: a network pen's adb serial changes. The registry must key on
  SN and reconnect; otherwise the plugin sees a "new" pen every lease change.
- **adbd on TCP 5555** is not persistent across reboots and needs the functionfs
  workaround; `advertise` must assert it and the boot hook must re-run it.
- **Power save** buffers multicast until DTIM (note 07 §1); discovery of a new
  pen can take seconds. The plugin should poll `/v1/pens` as well as listen to
  SSE.
- **AP isolation** blocks both mDNS and `adb connect`; document, do not design
  around it.
- **Multiple pens with the same name/model**: display SN (or the last address
  octet) as a disambiguator.
- **Job/device association** is a store schema change; decide whether
  `Job.device` is the adb serial or the SN (serial is what the routes take).
- **Should the plugin show one bar widget per pen?** `allowMultiple` is
  currently false. A single panel with a selector is the lower-risk first
  version; per-pen widgets can come later.
- **Auto-connect policy**: allowlist vs. connect-all vs. manual only. The
  proposal is manual by default, auto-connect opt-in.

## 10. Milestones

| Milestone | Deliverable | Acceptance |
|---|---|---|
| M1 | `discover-arm64 advertise` + adbd TCP 5555 + boot hook | the pen appears in `e1ctl discover --service _e1pen._tcp` on the LAN |
| M2 | `internal/pendisco`, `pen` config, `/v1/pens`, `e1ctl pens`, `e1ctl connect` | a network pen is discovered, `adb connect`ed and listed alongside USB pens; add/remove events |
| M3 | `Job.device` + plugin multi-pen selector, per-pen status/sync/jobs | two pens (one USB, one network) are listed; selecting each shows its own state and syncs only that pen |
| M4 | SN-keyed reconnect, allowlist, persistence after reboot | a network pen that changes IP is reconnected by SN; unknown advertisers are ignored |

## 11. Deep review (2026-11-30)

A first pass read the design against the current tree (store schema, server,
plugin) and the note 08 archive. Findings, with the disposition now reflected
in §12:

| Finding | Disposition |
|---|---|
| `internal/store` has **no migration framework**: `Open` only runs `CREATE TABLE IF NOT EXISTS` (`store.go:83-149`). Editing the schema string does not add `jobs.device` or registry columns to an existing database | add a schema version + idempotent `ALTER TABLE` migration (§12 P0) |
| `handleSync` creates the job **before** the worker resolves the pen, so `Job.device` would be empty when `body.Device` is empty | resolve the pen first, then create the job with the resolved serial (§12 P0) |
| `e1.List` probes every adb serial with a 20 s shell timeout; polling it for the registry is too slow for a 15 s UI refresh | poll `adb devices` cheaply, probe only new/changed serials, cache results (§12 P2) |
| `adb connect` is not synchronous: the device can appear `offline` before `device` | connect → wait → probe with a timeout; handle `already connected` (§12 P0/P2) |
| A network pen's adb serial (`ip:5555`) changes on DHCP; keying the registry on it would look like a new pen every lease change | key the registry on the product SN, map SN → last addr, reconnect (§12 P2/P4) |
| The functionfs workaround that enables adbd TCP 5555 unmounts the USB adb function, so a pen cannot be USB-adb and TCP-adb at once | `advertise` detects the USB state and skips or warns; a USB pen and a network pen are different devices (§12 P1) |
| mDNS TXT is unauthenticated, so `pen.allow` by SN can be spoofed, and `adb connect` is root over plaintext | keep auto-connect opt-in; treat the first connection as an approval and notify (§12 P4) |
| `/v1/pens/events` adds a second SSE connection next to `/v1/events` | fold pen events into `/v1/events` with `kind: pen-*` instead (§12 P2) |
| The plugin mirrors one `status`/`jobs` into `Panel.qml`, and many derived properties read `panel.status` | the selector swaps `panel.status`; audit `deviceTitle`, `deviceSubtitle`, `deviceChips`, `summaryStats` (§12 P3) |
| `BarWidget.refresh()` only guards `statusProc`/`jobsProc`; a new `pensProc` must join the guard and `refreshPending` | update the guard set (§12 P3) |
| `/v1/devices` (live adb probe) and `/v1/pens` (registry with unreachable entries) overlap | keep `/v1/devices` unchanged for compatibility; `/v1/pens` is the registry (§12 P2) |
| The store's `devices.name` is the audio-folder name (`搜狗E1`), not a display name | the registry's `name` is the mDNS hostname; do not reuse `devices.name` for display (§12 P2) |
| The server does not enforce a single sync; two `POST /v1/sync` calls run concurrently | the plugin serialises per device; a server-side lock is later hardening (§12 P4) |
| `e1ctl pens` "direct browse when the server is down" needs config + resolver plumbing | `e1ctl pens` reads the server; a direct browse stays a debug command (§12 P2) |
| The note had no test plan | add tests for migration, registry identity, `pendisco` (stubbed) and plugin `Model.js` (§12 P0–P3) |

Top risks, in order:

1. **Store migration is the hidden prerequisite** for per-pen jobs; without a
   framework, `Job.device` cannot ship safely.
2. **Identity across DHCP** is the difference between "multiple pens" and a
   pen that flickers in and out.
3. **USB-vs-TCP adbd** on the same pen limits which pens can be
   network-discovered while also plugged in.
4. **The 1161-line panel mirrors one status**; the selector must be introduced
   without regressing the single-pen path.

## 12. Implementation plan

### 12.1 Sequencing

| Phase | Goal | Depends on |
|---|---|---|
| P0 | store migration + `Job.device` + adb connect helper + `pen` config | — |
| P1 | pen advertiser (`advertise`) + adbd TCP 5555 | P0 |
| P2 | host `pendisco` + registry + `/v1/pens` + CLI | P0 |
| P3 | plugin multi-pen selector and per-pen sync | P2 |
| P4 | SN-keyed reconnect, allowlist/approval, per-device queue | P2, P3 |

### 12.2 P0 — foundations

1. `internal/store`: add a schema version in `meta` and an idempotent
   migration; add `jobs.device`, and `devices.transport`, `devices.addr`,
   `devices.connected` (or a separate `pens` table). `CreateJob` takes the
   serial; `ListJobs`/`Job` return it.
2. `internal/server`: `handleSync` resolves the pen (`e1.PickWith`) before
   `CreateJob`, stores the resolved serial, and `/v1/jobs` includes `device`.
   Reject a sync whose `device` is unknown (404) instead of silently falling
   back to the first pen.
3. `internal/adb`: `Connect(ctx, addr)`, `Disconnect(ctx, addr)` and
   `WaitDevice(ctx, serial, timeout)` (poll `Devices` for state `device`).
4. `internal/config`: `Pen` struct, `pen` section, defaults, `E1CTL_PEN_*`,
   `Validate`.
5. Tests: migrate an old-schema fixture; job-device round-trip; the adb helpers
   against `testdata/fakeadb`.

### 12.3 P1 — pen advertiser

1. `examples/e1-discovery/discover/advertise.go`: read the SN from
   `/proc/cmdline`; ensure adbd TCP 5555 (functionfs workaround) unless USB adb
   is active; `RegisterProxy` with `serial`, `model=E1`, `adb=5555`, `name`,
   `version`.
2. `main.go`: an `advertise` subcommand with `E1DISCOVERY_ADVERTISE_IFACE` and
   `E1DISCOVERY_ADVERTISE_ADB_PORT`.
3. Boot hook: append a start line to `auto_reboot.sh` (note 05 §3), keeping it
   in its own file so e1ctl's hook overwrite does not lose it.
4. Tests: TXT builder and the USB/TCP guard as pure functions.

### 12.4 P2 — host discovery

1. `internal/pendisco/pendisco.go`: one long-lived resolver with a single
   `Browse`, TXT parsing, an SN-keyed registry, stubbable `browseFn`/`connectFn`,
   and TTL expiry.
2. `internal/server`: a `PenDiscoverer` interface (`Start(ctx) error; Stop()`)
   and `SetPenDiscoverer`; start/stop in `Run`; `/v1/pens`, connect/forget, and
   pen events folded into `/v1/events` (`kind: pen-added`, `pen-removed`,
   `pen-reachable`).
3. `internal/cli`: `e1ctl pens` (`--json`) and `e1ctl connect <addr>`;
   `discover --service _e1pen._tcp` already works for debugging.
4. `internal/cli/serve.go`: build and attach the discoverer.
5. Tests: registry identity/reconnect, dedupe, expiry, connect flow with stubs;
   server route tests.

### 12.5 P3 — plugin

1. `Api.js`: `pensPath`, `penConnectPath`, `parsePens`.
2. `Model.js`: `penTransportKey`, `reachablePens`, `selectPen`,
   `jobsForDevice`, `aggregateState`, and an `unreachable` reason.
3. `BarWidget.qml`: add `pensProc` to the refresh guard; `pens`,
   `selectedSerial`, `statusBySerial`; selection IPC; aggregate tooltip; sync
   posts the selection.
4. `Panel.qml`: a selector row when `pens.length > 1`; derived properties keep
   reading `panel.status`; unreachable pens disable **Sync**.
5. `manifest.json` + `i18n/{en,zh-CN}.json`; `node --test` for `Model.js`/`Api.js`
   and `omarchy plugin validate` for the QML.

### 12.6 P4 — hardening

- SN-keyed reconnect from the store; `pen.allow` + a first-connect approval
  notification; a per-device sync lock; battery-aware advertising; fold pen
  events into `/v1/events`.

### 12.7 Test plan

| Test | Covers |
|---|---|
| store migration | old schema gains `jobs.device` and registry columns; idempotent |
| job device | `POST /v1/sync` stores the resolved serial; `/v1/jobs` filters |
| adb helpers | connect/disconnect/wait against the fake adb |
| `pendisco` registry | SN identity, dedupe, reconnect after addr change, expiry |
| `pendisco` connect | stubbed `adb connect` success/`already connected`/timeout |
| `/v1/pens` routes | list/get/connect/forget, unknown serial, auth |
| pen `advertise` | TXT builder, USB/TCP guard, static arm64 build |
| plugin `Model.js` | selection fallback, per-device jobs, aggregate state |
| plugin QML | selector appears only for >1 pen; single-pen layout unchanged |
| manual | one USB pen + one network pen listed; selecting each syncs only that pen |

### 12.8 Status

- **P0 — implemented** (`8ef3422`): schema v2 with a versioned, idempotent
  migration (`internal/store/migrate.go`) adding `jobs.device` and the
  `devices` registry columns; `handleSync` resolves the pen before creating the
  job and returns 404 for an unknown `device`; `adb.Connect`, `adb.Disconnect`
  and `adb.WaitDevice`; the `pen` config section with `E1CTL_PEN_*` overrides.
  Tests cover the migration (old-schema fixture, reopen), job-device round-trip,
  the adb helpers against a fake adb, and the config defaults/env/YAML/validate.
- **P1 — implemented** (`3dd9233`): `discover-arm64 advertise` publishes
  `_e1pen._tcp` with `serial`/`model`/`adb`/`name`/`version`, applies the
  functionfs workaround to put adbd on TCP 5555, and refuses while a USB host is
  attached. Verified on the pen: the advertiser published `rockchip` on
  `192.168.3.228:5555` and `browse -service _e1pen._tcp` listed it. The boot
  hook is `advertise-boot.sh`, opt-in via `ADVERTISE=1` in `install.sh`.
- **P2 — implemented** (`15f8977`): `internal/pendisco` keeps an SN-keyed registry
  fed by one long-lived `_e1pen._tcp` browse plus the pens adb reports over USB,
  with TTL expiry and pen events; `serve` starts it and folds `pen-*` events into
  `/v1/events`; `/v1/pens`, `/v1/pens/{key}`, `/connect` and `DELETE` are routed;
  `e1ctl pens` and `e1ctl connect` are added. Tests cover identity across an
  address change, dedupe, expiry, allowlist, USB merge, reachability, connect and
  forget, the HTTP routes and the event folding. Verified live: with
  `pen.enabled: true`, `e1ctl discover --service _e1pen._tcp` found the pen's
  advertisement, `/v1/pens` listed it from the mDNS browse and then `reachable:
  true` after the adb refresh, and `e1ctl connect`/`e1ctl pens` worked. Two
  bugs found and fixed during that run: `browse` closed the zeroconf entry
  channel while its mainloop was still sending (panic), and an mDNS
  advertisement cleared a connected pen's reachability.
- **P3 — implemented** (`f090e58`): `Api.js` gains `pensPath`/`penPath`/
  `penConnectPath`/`parsePens`; `Model.js` gains `penTransportKey`,
  `reachablePens`, `selectPen`, `jobsForDevice`, `aggregateState`, an
  `unreachable` attention reason, and `stateOf` accepts the selected pen. The
  bar fetches `/v1/pens` in the same refresh, keeps a per-pen status cache,
  filters jobs by the selected pen, posts the selection on sync, exposes
  `pens`/`selectedSerial` over IPC and accepts `select(serial)`. The panel shows
  a pill selector when more than one pen is known, prefixes the header with the
  pen name, disables **Sync** for an unreachable selection, and keeps the old
  behaviour when the registry is empty. `manifest.json` adds
  `showDeviceSelector`; i18n and the fixture server/tests cover the new paths.
  `node --test` (32 tests), `qmlformat`/`qmllint` on `Panel.qml` and
  `omarchy plugin validate` pass; `BarWidget.qml` keeps its documented
  `qmllint` false positive on the `BarWidget` root type.
- **P4 — implemented** (`06c4d49`): schema v3 adds a `pens` table for last-known
  network addresses keyed by SN; `pendisco` seeds the registry from it at start
  and reconnects when `pen.auto_connect` is set, so a pen is found even before
  its next mDNS announcement. A first-connect notifier logs and best-effort
  `notify-send`s (auto-connect stays opt-in, which is the approval). The server
  rejects a second `POST /v1/sync` for the same pen with 409. On the pen,
  `advertise` stops advertising at 10% battery or less while discharging.

## 13. Sources

This repository: `internal/e1/detect.go:28-115` (list/probe/pick),
`internal/e1/types.go:24-38` (Device), `internal/server/server.go:53-70`
(routes), `internal/server/server.go:356-396` (sync device selection),
`internal/sync/sync.go:33-38` (Event.Device), `internal/store/store.go:60-76`
(Job/Device), `internal/mdns/` (host advertiser), `internal/cli/discover.go`,
`examples/e1-discovery/discover/` (browse/serve),
`omarchy/taweili.e1ctl/{manifest.json,Api.js,Model.js,BarWidget.qml,Panel.qml}`,
`README.md` §2.5.

Notes: [07-zeroconf-discovery.md](07-zeroconf-discovery.md) (research, §1, §3,
§5),
[archive/08-discovery-design.md](archive/08-discovery-design.md) (direction A,
implemented; §5 direction B),
[05-run-own-apps-on-the-pen.md](05-run-own-apps-on-the-pen.md) §3 (boot hook),
[03-wifi-capabilities.md](03-wifi-capabilities.md) §5 (adb over Wi-Fi).

External: [grandcat/zeroconf](https://github.com/grandcat/zeroconf),
[DNS-SD](https://dns-sd.org/), [RFC 6762](https://www.rfc-editor.org/rfc/rfc6762),
[RFC 6763](https://www.rfc-editor.org/rfc/rfc6763),
[adb over network](https://developer.android.com/tools/adb).
