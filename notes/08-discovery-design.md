# 08 — Discovery design: e1ctl advertisement and pen client

Design proposal built on [07-zeroconf-discovery.md](07-zeroconf-discovery.md).
It turns note 07's direction A into a concrete plan for `e1ctl` plus a new
`examples/e1-discovery` client, and defers direction B (the pen advertising
itself) to §5. Nothing here is implemented. The pen was associated to a LAN
during the review, so the library behaviour below was verified on this LAN
(§9), but the e1ctl discovery feature is not implemented.

## 1. Goal and non-goals

### 1.1 Problem

Pen-side software can reach the host only through USB `adb forward`
(note 05 §2). The pen has Wi-Fi and can join a LAN, but it has no way to learn
the host's IP address, and the stock firmware has no Zeroconf userspace at all
(note 07 §1).

### 1.2 Goal

- `e1ctl serve` registers `_e1ctl._tcp` over mDNS/DNS-SD whenever the API is
  genuinely exposed beyond loopback.
- A pen app browses that service, resolves `host:port`, and calls the existing
  HTTP API with the existing bearer token.
- The host can browse too, so the same code supports debugging now and
  direction B later.

The link is asymmetric: discovery solves pen→host addressing. A host-side
`POST /v1/sync` still needs e1ctl to reach the pen over adb (USB, or
`adb connect` after direction B). The first client is therefore a remote
control for e1ctl, not a standalone Wi-Fi sync path.

Discovery is an address book, not authentication. The token is provisioned out
of band and is never published in a TXT record.

### 1.3 Non-goals

- No new authentication, TLS, or HTTP endpoints.
- No automatic `adb connect` / pen discovery in the first version (§5).
- No flashing, kernel changes, or firmware changes.
- No multicast reflector or cross-subnet discovery.
- No dependency on the Debian chroot; the pen client is a static arm64 binary
  like `examples/e1-hello/entry` (note 05 §2).

## 2. Architecture

```
e1ctl serve (proposed 0.2.0)
  ├─ HTTP API   http://<lan-ip>:8787     Authorization: Bearer <token>
  └─ internal/mdns
       RegisterProxy(instance, "_e1ctl._tcp", "local.", <listener port>,
                     host, [192.0.2.10],
                     ["path=/v1", "version=0.2.0", "auth=required"],
                     ifaces)
                     │
                     ▼  mDNS 224.0.0.251:5353, same L2 (pen power save off helps)
pen wlan0
  └─ examples/e1-discovery/discover-arm64
       ├─ browse "_e1ctl._tcp" → 192.0.2.10:8787
       ├─ GET  /healthz   (Bearer token)
       └─ POST /v1/sync   (Bearer token)
```

Sequence:

1. The host runs `e1ctl serve` with a non-loopback `server.addr`, a
   `server.auth_token`, and `mdns.enabled: true`.
2. After the TCP listener is up, `e1ctl` registers the service and keeps it
   alive until shutdown.
3. The pen associates with the same LAN; the client browses `_e1ctl._tcp`.
4. The client resolves the host's IPv4 address and port, then calls the API
   with the token read from `/userdata/e1discovery/token`.
5. e1ctl's own adb transport (USB, or `adb connect` after direction B) is
   still required for `/v1/sync`; discovery does not replace it.

## 3. The e1ctl update

### 3.1 Dependency

| Library | Version | Licence | Why |
|---|---|---|---|
| `github.com/grandcat/zeroconf` | v1.0.0 | MIT | pure Go, maintained fork of `hashicorp/mdns` (which is unmaintained); supports `RegisterProxy`, `NewResolver`, `SelectIfaces`, `SelectIPTraffic` |

Add it to `go.mod` / `go.sum` and to `THIRD_PARTY_LICENSES.md`. The relevant
API, confirmed from the v1.0.0 sources:

```go
func RegisterProxy(instance, service, domain string, port int,
    host string, ips []string, text []string,
    ifaces []net.Interface) (*Server, error)

func NewResolver(options ...ClientOption) (*Resolver, error)
func SelectIfaces(ifaces []net.Interface) ClientOption
func SelectIPTraffic(t IPType) ClientOption
func (r *Resolver) Browse(ctx context.Context, service, domain string,
    entries chan<- *ServiceEntry) error

type ServiceEntry struct {
    ServiceRecord              // Instance, Service, Domain
    HostName string
    Port     int
    Text     []string
    AddrIPv4 []net.IP
    AddrIPv6 []net.IP
}
```

`RegisterProxy` is preferred over `Register`: it takes explicit IP strings
instead of looking up the system hostname, so advertisement follows the actual
bind address and does not depend on `/etc/hosts`.

The library is not dependency-free. Its v1.0.0 `go.mod` requires
`github.com/miekg/dns v1.1.27`, `github.com/cenkalti/backoff v2.2.1`,
`github.com/pkg/errors v0.9.1`, and a 2020 `golang.org/x/net`. e1ctl should
require newer transitive versions (`miekg/dns` v1.1.41 or later, current
`x/net`/`x/sys`) and run `go mod tidy`; record the result in
`THIRD_PARTY_LICENSES.md`. Licences: `miekg/dns` BSD-3-Clause,
`cenkalti/backoff` MIT, `pkg/errors` BSD-2-Clause, `golang.org/x/net` and
`x/sys` BSD-3-Clause.

Verified on this host (2026-11-30) with a throwaway program: `RegisterProxy`
plus `NewResolver(SelectIPTraffic(IPv4))` registers `_e1ctl._tcp` and
re-discovers it on this LAN; a minimal static arm64 binary using the library is
about 3.4 MB. The pen client is feasible on the pen's storage, but e1ctl's
binary grows by a similar amount.

### 3.2 Configuration

New `mdns` section (`internal/config/config.go:42-65`):

```yaml
mdns:
  enabled: false          # opt-in; discovery never turns on by itself
  service: _e1ctl._tcp
  instance: ""            # empty = sanitized hostname
  domain: local.
  interface: ""           # empty = default-route interface
  ipv6: false             # advertise/resolve IPv4 only by default
  txt: {}                 # extra TXT pairs; built-ins win
```

Environment overrides, following the existing pattern
(`internal/config/config.go:142-183`):

| Variable | Overrides |
|---|---|
| `E1CTL_MDNS_ENABLED` | `mdns.enabled` (`true`/`false`) |
| `E1CTL_MDNS_SERVICE` | `mdns.service` |
| `E1CTL_MDNS_INSTANCE` | `mdns.instance` |
| `E1CTL_MDNS_DOMAIN` | `mdns.domain` |
| `E1CTL_MDNS_INTERFACE` | `mdns.interface` |
| `E1CTL_MDNS_IPV6` | `mdns.ipv6` (`true`/`false`) |

Defaults (`internal/config/config.go:185-235`): `enabled: false`,
`service: _e1ctl._tcp`, `domain: local.`, `instance: ""`, `interface: ""`,
`ipv6: false`, `txt: {}`. `Validate` (`config.go:257-267`) rejects a service
that does not look like `_name._tcp` / `_name._udp`, a domain that is not
`local.`, and an empty instance after defaulting; a defaulted instance longer
than 63 bytes is truncated. Extra `mdns.txt` keys are sorted so the TXT record
is deterministic.

Document the section in `config.example.yaml`, `README.md` §2.5 (exposure),
§3.2 (config and environment tables), and §6 (the `discover` command).

### 3.3 Advertiser

New package `internal/mdns`:

```go
type Advertiser struct {
    cfg config.MDNS
    ver string
    log *log.Logger
    svc *zeroconf.Server
}

func NewAdvertiser(cfg config.Config, version string, log *log.Logger) *Advertiser
func (a *Advertiser) Start(addr net.Addr) error
func (a *Advertiser) Shutdown() // idempotent
```

`Start` algorithm:

1. **Gate.** Advertise only when all hold:
   - `mdns.enabled` is true;
   - the effective bind address is non-loopback (a specific LAN IP, or
     `0.0.0.0` / `:port`);
   - `server.auth_token` is non-empty.
   This mirrors the exposure rule in `README.md` §2.5 and
   `internal/server/server.go:175-183`. If the gate fails, log the reason and
   return without registering.
2. **Choose addresses and interfaces.** If the bind IP is specific, advertise
   that IP on the interface that owns it. If it is unspecified, enumerate
   interfaces, skip down/loopback/non-multicast ones, and collect global
   unicast IPv4 addresses (plus IPv6 when `mdns.ipv6` is true), explicitly
   excluding link-local (`169.254/16`) and other non-routable ranges. Prefer
   the interface that owns the default route; `mdns.interface` overrides the
   choice. Derive the multicast interface set from the chosen addresses rather
   than passing `nil` and publishing a VPN/TUN address on the LAN. The pen
   client still prefers the advertised address on its own subnet (§4.3). If no
   address remains, return an error and let the caller fail soft.
3. **Choose instance.** `mdns.instance`, else `os.Hostname()` with spaces and
   `/` replaced by `-`. The instance is the DNS-SD label, not a hostname.
4. **Build TXT.** Built-ins, in this order:
   `path=/v1`, `version=<e1ctl version>`, `auth=required`. `auth=required` is
   computed, not configurable, because the gate requires a token. Extra pairs
   from `mdns.txt` are appended in sorted order; a user-supplied `auth`,
   `version`, or `path` is ignored. Keep each TXT string, and the total TXT
   block, small (RFC 6763 recommends at most 255 bytes).
5. **Register.** `RegisterProxy(instance, service, domain, port, host, ips,
   text, ifaces)`, where `port` is the **actual listener port** from
   `ln.Addr()` (the configured string may be `:0`), `host` is the sanitized
   hostname, and `ifaces` is derived in step 2.
6. **Fail soft.** A registration error is logged as `[warn] not advertising:
   …`; the HTTP API still runs. Discovery is auxiliary, and a missing
   multicast route should not take the recorder offline. `Shutdown` sends the
   mDNS goodbye and is safe to call more than once.

### 3.4 `serve` lifecycle

`Server.Run` (`internal/server/server.go:168-209`) currently calls
`ListenAndServe`, which hides the listener. Refactor it to:

```go
ln, err := net.Listen("tcp", addr)
if err != nil { return err }
if s.adv != nil {
    if err := s.adv.Start(ln.Addr()); err != nil {
        s.log.Printf("[warn] not advertising: %v", err)
    }
}
// then s.srv.Serve(ln) in the existing goroutine
```

On `ctx.Done`, shut the HTTP server down and then the advertiser (so the
goodbye packet leaves after the API stops). `serve.go`
(`internal/cli/serve.go:13-40`) builds the advertiser with `Version`
(`internal/cli/version.go:10-11`) and attaches it. The `--addr` flag continues
to override `server.addr`; advertisement uses the effective address and the
actual listener port, so `e1ctl serve --addr 0.0.0.0:8787` advertises all LAN
addresses and `--addr :0` still advertises the chosen port.

No existing server test calls `Run` (`internal/server/server_test.go`); add one
that binds `:0`, asserts the advertiser hook receives the chosen port, and
checks that a loopback bind does not advertise.

### 3.5 `e1ctl discover`

New command (`internal/cli/root.go:37-45`):

```
e1ctl discover [--service _e1ctl._tcp] [--domain local.]
               [--interface IF] [--timeout 5s]
```

- Loads config only; it must not open the store or require adb.
- Creates a resolver with `SelectIPTraffic(IPv4)` by default (IPv6 only when
  `mdns.ipv6` is true) and `SelectIfaces` when `--interface` is given. The
  library default joins IPv6 multicast too and can fail on an IPv4-only host.
- **Resolver lifecycle:** `Resolver` has no exported `Close`; `Browse(ctx,
  …)` closes the underlying client when `ctx` is cancelled. A long-running
  process must therefore create a new resolver for each browse and cancel the
  context, or keep one `Browse` open for its lifetime. Reusing one resolver
  across sequential `Browse` calls silently stops working after the first
  cancel (verified 2026-11-30; §9).
- Browses for `--timeout`, dedupes entries by instance + address, and prints a
  table or honors the global `--json` flag.
- Exit 0 even when nothing is found; exit 1 only when the resolver cannot
  start (for example no multicast interface).

JSON shape:

```json
[
  {
    "instance": "living-room",
    "service": "_e1ctl._tcp",
    "host": "myhost.local.",
    "addrs": ["192.0.2.10"],
    "port": 8787,
    "txt": {"path": "/v1", "version": "0.2.0", "auth": "required"}
  }
]
```

`txt` is rendered as a JSON object for readability; DNS-SD TXT is a list of
`key=value` strings, so duplicate keys would collapse. Keep the raw `text`
array if that matters.

This is the host-side test tool for the pen client and the foundation for
direction B.

### 3.6 HTTP API

No route changes. `/healthz` already returns `ok`, `version`, and `time`, which
is enough for a pen client to identify a live e1ctl. Note that `/healthz` is
**not** anonymous for a non-loopback client when a token is set: the auth
middleware wraps every route (`internal/server/server.go:94-116`). The pen
client must send `Authorization: Bearer <token>` even for `/healthz`.

### 3.7 Security and exposure

- Only `e1ctl serve` advertises; one-shot commands (`sync`, `pull`, …) never
  register a service.
- `mdns.enabled` defaults to **false**. A user who binds non-loopback and sets
  a token still has to opt in to being discoverable.
- Advertisement happens only when the API is already reachable and token
  protected; discovery does not widen the exposure rule in `README.md` §2.5.
- The pen client's loopback backend is unauthenticated by design (note 05 §2);
  it never returns the token, but any local process can trigger `/sync`.
- The token is never placed in TXT, logs, or the command line.
- mDNS reveals the instance name, host name, IP addresses, port, and TXT
  metadata to anyone on the L2 segment. That is acceptable on a trusted LAN
  and is documented as such; it is not a secret.
- The API remains plaintext HTTP. The existing warning to use a TLS reverse
  proxy applies unchanged (`README.md:154-162`).
- mDNS does not cross subnets/VLANs without a reflector (note 07 §5).

### 3.8 Tests

| Test | Covers |
|---|---|
| `config` defaults/env/validation | `mdns` section parsing, `E1CTL_MDNS_*`, bad service/instance, `txt` sorting |
| `mdns.ShouldAdvertise` truth table | disabled, loopback, missing token, LAN + token, `0.0.0.0` |
| TXT builder | built-ins, version, extra pairs, override rejection, 255-byte limit |
| address/interface selection | specific bind IP, unspecified bind, default-route preference, link-local exclusion, no routable address |
| `Server.Run` hook | binds `:0`, advertiser receives the actual port, loopback does not advertise |
| `mdns.Browse` dedupe/parse | fake entries, IPv4 preference, timeout, fresh resolver per browse |
| manual | `e1ctl discover` sees its own advertisement on a LAN |

Loopback-only unit tests cannot prove multicast; the manual check is the
integration test until the pen has a live association.

## 4. The pen client: `examples/e1-discovery`

### 4.1 Shape

A static arm64 Go program, built like `examples/e1-hello/entry`
(note 05 §2):

```sh
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w" -o discover-arm64 .
```

It uses the same `grandcat/zeroconf` v1.0.0 dependency, so host and pen speak
the identical DNS-SD dialect. A minimal static arm64 binary with the library is
about 3.4 MB (verified 2026-11-30), which fits the pen's storage. Two modes:

- `browse` — headless discovery, for `adb shell` debugging and boot-hook use.
- `serve` — loopback HTTP backend for the QML page and the menu trigger.

### 4.2 Files

| File | Role |
|---|---|
| `discover/go.mod` | module `e1discovery`; `grandcat/zeroconf v1.0.0` |
| `discover/main.go` | subcommands `browse`, `serve` |
| `discover/browser.go` | resolver wrapper; default interface `wlan0`; IPv4 |
| `discover/client.go` | HTTP calls to e1ctl with the token |
| `Hosts.qml` | 320×320 list: host, address, version, health, **Sync** |
| `router.sh` | installed as `/oem/SogouLunch.sh`; keeps the backend alive |
| `launch.sh` | stock Qt/linuxfb environment, runs `qmlscene`, hands back |
| `install.sh` / `uninstall.sh` | build, patch, deploy, roll back |
| `tools/patch_menu.py` | copy of e1-hello's patcher, funcId 9 / port 8768 |
| `tools/make_icon.py` | icon generator |

### 4.3 Backend API

The persistent backend listens on `127.0.0.1:8768` and is started by
`router.sh`, exactly as e1-hello keeps `entry-arm64` alive
(`examples/e1-hello/router.sh:4-16`).

| Endpoint | Purpose |
|---|---|
| `POST /9` | menu trigger: write `/tmp/e1-discovery.enabled`, `killall SogouE1` |
| `GET /health` | liveness for the router/install script |
| `GET /hosts` | browse `_e1ctl._tcp`, then probe each host's `/healthz` |
| `POST /sync` | proxy `POST /v1/sync` to the selected host with the token |
| `GET /jobs/<id>` | proxy `GET /v1/jobs/<id>` so the page can show sync progress |

`GET /hosts` creates a **fresh resolver per call**, browses for about 1.5 s,
then cancels the context; cancelling is what closes the resolver's sockets
(§3.5). It must not reuse one resolver across polls. It prefers the advertised
address on the same subnet as `wlan0`; if none matches, `addr` is the first
advertised address. `addrs` lists everything the host advertised. Health probes
run in parallel with a 2 s timeout.

`GET /hosts` response:

```json
{
  "wifi": {"up": true, "addrs": ["192.0.2.20"]},
  "service": "_e1ctl._tcp",
  "hosts": [
    {
      "instance": "living-room",
      "host": "myhost.local.",
      "addr": "192.0.2.10",
      "addrs": ["192.0.2.10"],
      "port": 8787,
      "txt": {"path": "/v1", "version": "0.2.0", "auth": "required"},
      "health": {"ok": true, "version": "0.2.0"}
    }
  ]
}
```

`POST /sync` body is `{"index": 0}` (index into the last `/hosts` result) or
`{"addr": "192.0.2.10:8787"}`; it may also carry an optional JSON body for
e1ctl (`{"min_duration_sec": 10}`, `{"dry_run": true}`). It reads the token
from `/userdata/e1discovery/token` on every request, sends
`Authorization: Bearer <token>`, and returns the host's JSON (`{"job": …}`)
or an error object. The QML page then polls `GET /jobs/<id>` through the same
backend to show progress. The token is never logged or returned.

Sync is a host-side action: it only works when e1ctl itself can reach the pen
over adb (USB, or `adb connect` after direction B). The UI must surface the
host's error rather than assuming the job succeeded.

The browse timeout is short (about 1.5 s) so `/hosts` stays responsive; QML
polls every 3 s. If `wlan0` is down, `/hosts` still returns `wifi.up=false` and
an empty list so the page can say why. Each host row has its own **Sync**
button; the page shows the selected host's health and the last job state.

### 4.4 Menu integration

Reuse the verified Option B mechanics from `examples/e1-hello/`:

- Patched stock menu entry, `funcId 9`, title `e1ctl`, icon under
  `/mnt/sdcard/e1-linux/discovery/icon.png`.
- The patched `case 9:` POSTs `http://127.0.0.1:8768/9`.
- `router.sh` is installed as `/oem/SogouLunch.sh`; when the marker exists it
  execs `launch.sh`, otherwise it starts `discover-arm64 serve` if needed and
  execs the stock launcher.
- `launch.sh` removes the marker, waits for `SogouE1` to exit, exports the
  stock linuxfb/DRM environment (the same variables as
  `examples/e1-hello/launch.sh:8-17`), runs `qmlscene Hosts.qml`, then clears
  the marker and execs `/usr/bin/SogouLunch.sh`.
- The patcher is the e1-hello script with `FUNC_ID=9`, `PORT=8768`, and the
  discovery icon path; it still asserts the pinned stock SHA-256
  (`examples/e1-hello/tools/patch_menu.py:19-20`).

**Coexistence with e1-hello.** Both examples install `/oem/SogouLunch.sh` and
a patched `/userdata/system/SogouE1`; they share the one writable menu slot
and the one router. Installing one clobbers the other, and the slot has only
about 124 bytes of headroom on this firmware
(`examples/e1-hello/README.md`), so a second `ListElement` will not fit. The
first version therefore treats the native-menu slot as one app at a time:
`install.sh` refuses when an override is already present unless `FORCE=1`, and
it backs the previous override up next to the example on the host rather than
into a temp directory. A later combined launcher (one funcId whose QML page
offers both apps) is the long-term answer; it is not required for M3.

### 4.5 Token provisioning

The token is host-specific and must be supplied at install time:

```sh
E1CTL_DISCOVERY_TOKEN='…' ./install.sh          # or
./install.sh --token-file ~/.config/e1ctl/token
```

`E1CTL_DISCOVERY_TOKEN` is deliberately distinct from e1ctl's
`E1CTL_AUTH_TOKEN` so the two are not confused in a shell.

The installer writes it to `/userdata/e1discovery/token`, mode `0600`, and never
echoes it. This follows the existing secrets rule: secrets come from the
environment or a `0600` file, never from logs or command lines
(`README.md:269-270`). If no token is supplied, the app still installs; `/hosts`
lists discovered hosts but health and sync report that the token is missing.
Rotation is a reinstall or an `adb shell` write.

### 4.6 Install and uninstall

`install.sh`:

1. Build `discover-arm64` for arm64.
2. Refuse if `/userdata/system/SogouE1` or `/oem/SogouLunch.sh` already exists,
   unless `FORCE=1`; this is the e1-hello coexistence guard (§4.4).
3. Pull `/usr/bin/SogouE1`, patch the menu, and back up any existing overrides
   to `examples/e1-discovery/backup-<timestamp>/` on the host.
4. Push `Hosts.qml`, `discover-arm64`, `launch.sh`, `router.sh`, icon.
5. Install the overrides with `chmod 755`; `RESTART=1` reloads the UI.
6. Verify hashes and processes.

`uninstall.sh` kills `qmlscene`/`discover-arm64`, removes the overrides and
marker, and optionally (`PURGE=1`) deletes
`/mnt/sdcard/e1-linux/discovery` and the token. Without `PURGE=1` the app
files and token remain, so a reinstall is cheap. This is the same rollback
contract as e1-hello (`examples/e1-hello/uninstall.sh`).

### 4.7 Failure modes

| Symptom | Cause | Behaviour |
|---|---|---|
| `wifi.up=false` | pen not associated | page says Wi-Fi is not associated; no browse |
| no hosts | host not advertising, AP isolation, power save | page says no e1ctl found; retry every 3 s |
| health fails | token missing or wrong | page shows the error; sync disabled |
| host unreachable | IP changed / host down | entry stays listed, health shows failure |
| sync fails / no job | e1ctl has no adb link to the pen | UI shows the host error; connect USB or adb-over-Wi-Fi |
| app frozen | pen suspended | expected; close the app before background work (note 05 §1.4) |
| no multicast route | hostile network | `browse` reports the resolver error |

Power save is the subtle one: `iw dev wlan0 get power_save` is **on** on this
unit (note 07 §1), so multicast can be buffered until DTIM. The installer can
optionally run `iw dev wlan0 set power_save off` when `MDNS_POWER_SAVE_OFF=1`
is set; it costs battery and is off by default.

### 4.8 Verification plan

1. **Host:** set `mdns.enabled: true`, non-loopback `server.addr`, and a token;
   run `e1ctl discover --timeout 5s` and confirm the instance appears with the
   expected TXT.
2. **Pen, headless:** associate the pen with the same LAN, push
   `discover-arm64`, run `discover-arm64 browse --timeout 5s`, and confirm the
   host is listed.
3. **Pen, UI:** install the menu app, trigger funcId 9 (or tap it), confirm
   `Hosts.qml` lists the host, and press **Sync**; confirm a job id comes back
   from `POST /v1/sync`. The pen must be reachable by e1ctl over adb for the
   job to do anything (USB is fine for this test).
4. **Rollback:** run `uninstall.sh` and confirm the stock UI and hash return.
5. **Coexistence:** with e1-hello installed, `install.sh` must refuse; after
   `uninstall.sh` of e1-hello, discovery installs cleanly.

None of this is verified yet; step 2 needs a Wi-Fi association.

## 5. Direction B (deferred)

The symmetric feature is the pen advertising `_e1pen._tcp` so `e1ctl` can find
the pen's IP for `adb connect <ip>:5555` (note 03 §5). It needs:

- `discover-arm64 advertise` running from the boot hook
  (`/userdata/cfg/rockchip_test/auto_reboot.sh`, note 05 §3), publishing
  `serial=<device serial>`, `model=E1`, `adb=5555`;
- adbd listening on TCP 5555 (the stock `tcpip:` service is a stub; use the
  functionfs workaround in note 03 §5);
- `e1ctl discover --service _e1pen._tcp` to print candidate addresses.

This is more device work for less benefit while USB remains the default, so it
is not part of the first implementation. It is also what makes a *pure* Wi-Fi
sync possible: direction A gives the pen the host's address, direction B gives
the host the pen's address. The `e1ctl discover` command in §3.5 already
accepts `--service`, so direction B needs no further host-side design.

## 6. Alternatives considered

| Approach | Verdict |
|---|---|
| Static Avahi service file on the host | zero code, but drifts from runtime bind/token and is per-distro; rejected for e1ctl itself |
| UDP broadcast / SSDP beacon | simpler, but custom and untyped; DNS-SD already covers it |
| Hardcoded host IP in the pen app | trivial, but rots on DHCP; only a fallback |
| `adb tcpip 5555` + known pen IP | works today (note 03 §5); needs the IP once, which discovery would provide |
| Python `zeroconf` in the Debian chroot | viable, but adds a chroot dependency to a small app; static Go is simpler |
| Advertise always, even loopback | rejected: loopback-only users must not emit multicast |

## 7. Milestones

| Milestone | Deliverable | Acceptance |
|---|---|---|
| M1a | `internal/mdns` advertise, `mdns` config, `serve` hook, unit tests | advertisement registers on a LAN; no TXT token; loopback stays silent; actual listener port advertised |
| M1b | `e1ctl discover`, `config.example.yaml`, README §2.5/§3.2/§6, `THIRD_PARTY_LICENSES.md`, version bump to 0.2.0 | `e1ctl discover` sees its own service; command documented; dependency licences recorded |
| M2 | `examples/e1-discovery` `browse` mode, static arm64 | `adb shell discover-arm64 browse` lists the host on an associated LAN |
| M3 | `serve` mode, `Hosts.qml`, menu patch, install/uninstall, coexistence guard | funcId 9 opens the page; **Sync** returns a job id; rollback restores stock |
| M4 (optional) | direction B advertiser + `e1ctl discover --service _e1pen._tcp` | host discovers the pen IP and suggests `adb connect` |

## 8. Open questions

- Instance naming: hostname collisions on a LAN; should the default append a
  short suffix or use `mdns.instance`?
- Multiple LAN interfaces: default-route preference is the proposal; confirm on
  a multi-homed host. The review spike advertised a TUN address (`198.18.0.1`)
  along with the LAN addresses, so this is a real hazard.
- IPv6: default off for predictability; enable later if a dual-stack LAN needs
  it.
- Interaction with an existing mDNS responder (Avahi, systemd-resolved): the
  review host had systemd-resolved mDNS disabled, so coexistence is still
  untested.
- Should `mdns.enabled` default to true once `server.addr` is non-loopback and a
  token is set? The proposal keeps it opt-in.
- Token UX: installer env/file is fine for a demo; a pairing flow is out of
  scope.
- AP isolation and reflectors: unsolved without network control; documented as
  caveats, not designed around.
- Coexistence: the combined-launcher design (one funcId, a page offering both
  apps) is unscoped.
- Dependency hygiene: keep `miekg/dns` and `x/net` current; re-run the licence
  list after upgrades.
- Should e1ctl eventually install the pen client as `e1ctl programs install
  discovery`? The example scripts are enough for now; the programs mechanism is
  for system helpers under `/userdata` (`internal/e1/programs.go:20-36`).

## 9. Deep review (2026-11-30)

A review of the first draft found the following, now reflected above.

| Finding | Disposition |
|---|---|
| Advertised port came from config, not the listener | use `ln.Addr()`; cover `--addr :0` |
| `Resolver` has no `Close`; reusing it across `Browse` calls stops after the first cancel | fresh resolver per browse; verified with a throwaway program |
| `NewResolver()` default joins IPv6 and can fail on IPv4-only hosts | pass `SelectIPTraffic(IPv4)` unless `mdns.ipv6` |
| Address selection advertised every global IPv4, including a TUN (verified: `198.18.0.1` appeared) | prefer default-route interface; derive ifaces; pen picks same-subnet address |
| Link-local IPv4 could be advertised | exclude `169.254/16` |
| Dependency tree omitted (`miekg/dns`, `backoff`, `pkg/errors`, `x/net`) | document versions/licences; upgrade transitive deps |
| e1-hello and e1-discovery share one menu slot/router | coexistence guard + host-side backups; combined launcher later |
| `/v1/sync` needs host→pen adb; discovery only solves pen→host | stated as a scope boundary; direction B completes the loop |
| Installer backups went to a temp dir | back up under the example |
| `E1CTL_TOKEN` ambiguous | `E1CTL_DISCOVERY_TOKEN` |
| `Server.Run` refactor test impact | no test calls Run; add one |
| Docs/config example not listed | added to M1b |

Verified while reviewing (throwaway program, 2026-11-30): `RegisterProxy` +
`Browse` works on this LAN; a minimal arm64 binary is about 3.4 MB; resolver
reuse fails as described. The pen was associated to `HUAWEI-10P8UN` and
adb-over-TCP 5555 was made to work with the functionfs workaround (note 03 §5).
systemd-resolved mDNS is disabled on the review host, so responder
coexistence remains untested.

## 10. Sources

This repository: `internal/config/config.go:42-65,142-183,185-235,257-267`
(config), `internal/server/server.go:94-116,168-209` (auth and run),
`internal/cli/serve.go:13-40`, `internal/cli/root.go:37-45`,
`internal/cli/version.go:10-11`, `internal/e1/programs.go:20-36`,
`README.md:154-162,244-270,347-374`, `examples/e1-hello/` (router, launch,
install, patcher), `THIRD_PARTY_LICENSES.md`.

Notes: [07-zeroconf-discovery.md](07-zeroconf-discovery.md) (research, §1, §3,
§5),
[05-run-own-apps-on-the-pen.md](05-run-own-apps-on-the-pen.md) §2 (static
binaries), §3 (install/boot hook), §5 (menu patch), §10 (options),
[03-wifi-capabilities.md](03-wifi-capabilities.md) §5 (adb over Wi-Fi).

External: [grandcat/zeroconf](https://github.com/grandcat/zeroconf) (v1.0.0,
MIT; `RegisterProxy`, `NewResolver`, `SelectIfaces`, `SelectIPTraffic`),
[hashicorp/mdns](https://github.com/hashicorp/mdns) (upstream, unmaintained),
[DNS-SD](https://dns-sd.org/), [RFC 6762](https://www.rfc-editor.org/rfc/rfc6762),
[RFC 6763](https://www.rfc-editor.org/rfc/rfc6763).

The review spike is not part of the repository; it used
`go get github.com/grandcat/zeroconf@v1.0.0` and the APIs above. Transitive
dependencies: `miekg/dns`, `cenkalti/backoff`, `pkg/errors`, `golang.org/x/net`,
`golang.org/x/sys`.
