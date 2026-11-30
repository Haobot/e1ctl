# 08 — Discovery design: e1ctl advertisement and pen client

Design proposal built on [07-zeroconf-discovery.md](07-zeroconf-discovery.md).
It turns note 07's direction A into a concrete plan for `e1ctl` plus a new
`examples/e1-discovery` client, and defers direction B (the pen advertising
itself) to §5. Nothing here is implemented. The pen still has no Wi-Fi
association, so the network behaviour below is design plus library analysis,
not an end-to-end measurement (note 07 §1, §5).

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
       RegisterProxy(instance, "_e1ctl._tcp", "local.", 8787,
                     host, [192.0.2.10],
                     ["path=/v1", "version=0.2.0", "auth=required"],
                     ifaces)
                     │
                     ▼  mDNS 224.0.0.251:5353, same L2, pen power save off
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

### 3.2 Configuration

New `mdns` section (`internal/config/config.go:42-65`):

```yaml
mdns:
  enabled: false          # opt-in; discovery never turns on by itself
  service: _e1ctl._tcp
  instance: ""            # empty = sanitized hostname
  domain: local.
  interface: ""           # empty = all multicast interfaces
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
`local.`, and an instance longer than 63 bytes.

### 3.3 Advertiser

New package `internal/mdns`:

```go
type Advertiser struct {
    cfg   config.MDNS
    ver   string
    log   *log.Logger
    svc   *zeroconf.Server
}

func NewAdvertiser(cfg config.Config, version string, log *log.Logger) *Advertiser
func (a *Advertiser) Start(ctx context.Context, addr net.Addr) error
func (a *Advertiser) Shutdown()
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
2. **Choose addresses.** If the bind IP is unspecified, enumerate
   `net.Interfaces()`, skip interfaces that are down or loopback, and collect
   global unicast IPv4 addresses (plus IPv6 when `mdns.ipv6` is true). If
   `mdns.interface` is set, restrict to that interface. If the bind IP is
   specific, advertise exactly that address.
3. **Choose instance.** `mdns.instance`, else `os.Hostname()` with spaces and
   `/` replaced by `-`. The instance is the DNS-SD label, not a hostname.
4. **Build TXT.** Built-ins, in this order:
   `path=/v1`, `version=<e1ctl version>`, `auth=required`. `auth=required` is
   computed, not configurable, because the gate requires a token. Extra pairs
   from `mdns.txt` are appended; a user-supplied `auth`, `version`, or `path`
   is ignored. Keep the whole TXT block under the 255-byte DNS-SD limit.
5. **Register.** `RegisterProxy(instance, service, domain, port, host, ips,
   text, ifaces)`, where `host` is the sanitized hostname and `ifaces` is nil
   (all multicast interfaces) or the one named interface.
6. **Fail soft.** A registration error is logged as `[warn] not advertising:
   …`; the HTTP API still runs. Discovery is auxiliary, and a missing
   multicast route should not take the recorder offline.

### 3.4 `serve` lifecycle

`Server.Run` (`internal/server/server.go:168-209`) currently calls
`ListenAndServe`, which hides the listener. Refactor it to:

```go
ln, err := net.Listen("tcp", addr)
if err != nil { return err }
if s.adv != nil {
    if err := s.adv.Start(ctx, ln.Addr()); err != nil {
        s.log.Printf("[warn] not advertising: %v", err)
    }
}
// then s.srv.Serve(ln) in the existing goroutine
```

On `ctx.Done`, shut the advertiser down before `s.srv.Shutdown`. `serve.go`
(`internal/cli/serve.go:13-40`) builds the advertiser with `Version`
(`internal/cli/version.go:10-11`) and attaches it. The `--addr` flag continues
to override `server.addr`; advertisement uses the effective address, so
`e1ctl serve --addr 0.0.0.0:8787` advertises all LAN addresses.

### 3.5 `e1ctl discover`

New command (`internal/cli/root.go:37-45`):

```
e1ctl discover [--service _e1ctl._tcp] [--domain local.]
               [--interface IF] [--timeout 5s] [--json]
```

- Loads config only; it must not open the store or require adb.
- Creates a resolver (`SelectIfaces` when `--interface` is given), browses for
  `--timeout`, dedupes entries by instance + address, and prints a table or
  JSON array.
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

This is the host-side test tool for the pen client and the foundation for
direction B.

### 3.6 HTTP API

No route changes. `/healthz` already returns `ok`, `version`, and `time`, which
is enough for a pen client to identify a live e1ctl. Note that `/healthz` is
**not** anonymous for a non-loopback client when a token is set: the auth
middleware wraps every route (`internal/server/server.go:94-116`). The pen
client must send `Authorization: Bearer <token>` even for `/healthz`.

### 3.7 Security and exposure

- `mdns.enabled` defaults to **false**. A user who binds non-loopback and sets
  a token still has to opt in to being discoverable.
- Advertisement happens only when the API is already reachable and token
  protected; discovery does not widen the exposure rule in `README.md` §2.5.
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
| `config` defaults/env/validation | `mdns` section parsing, `E1CTL_MDNS_*`, bad service/instance |
| `mdns.ShouldAdvertise` truth table | disabled, loopback, missing token, LAN + token, `0.0.0.0` |
| TXT builder | built-ins, version, extra pairs, override rejection, 255-byte limit |
| address selection | specific bind IP, unspecified bind, interface filter, no routable address |
| `mdns.Browse` dedupe/parse | fake entries, IPv4 preference, timeout |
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
the identical DNS-SD dialect. Two modes:

- `browse` — headless discovery, for `adb shell` debugging and boot-hook use.
- `serve` — loopback HTTP backend for the QML page and the menu trigger.

### 4.2 Files

| File | Role |
|---|---|
| `discover/go.mod` | module `e1discovery`; `grandcat/zeroconf v1.0.0` |
| `discover/main.go` | subcommands `browse`, `serve`, `trigger` |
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
      "port": 8787,
      "txt": {"path": "/v1", "version": "0.2.0", "auth": "required"},
      "health": {"ok": true, "version": "0.2.0"}
    }
  ]
}
```

`POST /sync` body is `{"index": 0}` (index into the last `/hosts` result) or
`{"addr": "192.0.2.10:8787"}`. It reads the token from
`/userdata/e1discovery/token` on every request, sends
`Authorization: Bearer <token>`, and returns the host's JSON (`{"job": …}`)
or an error object. The token is never logged or returned.

The browse timeout is short (about 1.5 s) so `/hosts` stays responsive; QML
polls every 3 s. If `wlan0` is down, `/hosts` still returns `wifi.up=false` and
an empty list so the page can say why.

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

### 4.5 Token provisioning

The token is host-specific and must be supplied at install time:

```sh
E1CTL_TOKEN='…' ./install.sh          # or
./install.sh --token-file ~/.config/e1ctl/token
```

The installer writes it to `/userdata/e1discovery/token`, mode `0600`, and never
echoes it. This follows the existing secrets rule: secrets come from the
environment or a `0600` file, never from logs or command lines
(`README.md:269-270`). If no token is supplied, the app still installs; `/hosts`
lists discovered hosts but health and sync report that the token is missing.
Rotation is a reinstall or an `adb shell` write.

### 4.6 Install and uninstall

`install.sh`:

1. Build `discover-arm64` for arm64.
2. Pull `/usr/bin/SogouE1`, patch the menu, back up any existing
   `/userdata/system/SogouE1` and `/oem/SogouLunch.sh`.
3. Push `Hosts.qml`, `discover-arm64`, `launch.sh`, `router.sh`, icon.
4. Install the overrides with `chmod 755`; `RESTART=1` reloads the UI.
5. Verify hashes and processes.

`uninstall.sh` kills `qmlscene`/`discover-arm64`, removes the overrides and
marker, and optionally (`PURGE=1`) deletes
`/mnt/sdcard/e1-linux/discovery` and the token. This is the same rollback
contract as e1-hello (`examples/e1-hello/uninstall.sh`).

### 4.7 Failure modes

| Symptom | Cause | Behaviour |
|---|---|---|
| `wifi.up=false` | pen not associated | page says Wi-Fi is not associated; no browse |
| no hosts | host not advertising, AP isolation, power save | page says no e1ctl found; retry every 3 s |
| health fails | token missing or wrong | page shows the error; sync disabled |
| host unreachable | IP changed / host down | entry stays listed, health shows failure |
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
   from `POST /v1/sync`.
4. **Rollback:** run `uninstall.sh` and confirm the stock UI and hash return.

None of this is verified yet; step 2 needs a Wi-Fi association.

## 5. Direction B (deferred)

The symmetric feature is the pen advertising `_e1pen._tcp` so `e1ctl` can find
the pen's IP for `adb connect <ip>:5555` (note 03 §5). It needs:

- `discover-arm64 advertise` running from the boot hook
  (`/userdata/cfg/rockchip_test/auto_reboot.sh`, note 05 §3), publishing
  `serial=<device serial>`, `model=E1`, `adb=5555`;
- `adb tcpip 5555` enabled on the pen (verified supported, note 05 §3);
- `e1ctl discover --service _e1pen._tcp` to print candidate addresses.

This is more device work for less benefit while USB remains the default, so it
is not part of the first implementation. The `e1ctl discover` command in §3.5
already accepts `--service`, so direction B needs no further host-side design.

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
| M1 | `internal/mdns`, config, `serve` advertisement, `e1ctl discover`, tests, docs | `e1ctl discover` sees its own service on a LAN; no TXT token; loopback config stays silent |
| M2 | `examples/e1-discovery` `browse` mode, static arm64 | `adb shell discover-arm64 browse` lists the host |
| M3 | `serve` mode, `Hosts.qml`, menu patch, install/uninstall | funcId 9 opens the page; **Sync** returns a job id; rollback restores stock |
| M4 (optional) | direction B advertiser + `e1ctl discover --service _e1pen._tcp` | host discovers the pen IP and suggests `adb connect` |

## 8. Open questions

- Instance naming: hostname collisions on a LAN; should the default append a
  short suffix or use `mdns.instance`?
- Multiple LAN interfaces: advertise all global addresses, or require
  `mdns.interface`?
- IPv6: default off for predictability; enable later if a dual-stack LAN needs
  it.
- Interaction with an existing mDNS responder (Avahi, systemd-resolved): the
  library should coexist, but duplicate answers need a live test.
- Should `mdns.enabled` default to true once `server.addr` is non-loopback and a
  token is set? The proposal keeps it opt-in.
- Token UX: installer env/file is fine for a demo; a pairing flow is out of
  scope.
- AP isolation and reflectors: unsolved without network control; documented as
  caveats, not designed around.
- Should e1ctl eventually install the pen client as `e1ctl programs install
  discovery`? The example scripts are enough for now; the programs mechanism is
  for system helpers under `/userdata` (`internal/e1/programs.go:20-36`).

## 9. Sources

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
