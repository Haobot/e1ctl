# 07 — Zeroconf/mDNS discovery between host and pen

Research toward letting the pen and `e1ctl` find each other on a LAN instead of
relying on USB/adb. It separates what the stock firmware actually offers
(verified on this unit) from what must be added, and sketches the smallest
useful design. It is research, not a committed feature. The concrete design that
followed from it is archived as
[08-discovery-design.md](archive/08-discovery-design.md).

## 1. What the pen has (verified 2026-11-30)

| Capability | Status |
|---|---|
| Wi-Fi | mac80211 station (`wlan0`, plus `p2p0`), `wpa_supplicant`/`dhcpcd`; associated 2026-11-30 to `HUAWEI-10P8UN` at `192.168.3.228` |
| Zeroconf userspace | **none**: no `avahi-daemon`, `mdnsd`, `nsd`; BusyBox only ships plain `nslookup` |
| `dnsmasq` | version 2.78 installed, compile-time options contain **no mDNS** (`dnsmasq --help` has no `--mdns`) |
| Toolchain/interpreter | no compiler or Python in the stock rootfs; cross-compile or use the Debian chroot (note 05 §4) |
| Power save | `iw dev wlan0 get power_save` = **on**, which buffers multicast until DTIM |

So an app that wants Zeroconf must embed its own mDNS/DNS-SD implementation
(static Go library, or Python `zeroconf` inside the Debian rootfs). The kernel
side is fine: it is ordinary IPv4/IPv6 multicast on an associated interface.

## 2. Two useful directions

**A. `e1ctl` advertises itself → the pen discovers the host.** Registers
`_e1ctl._tcp` with the API port; a pen app browses it and calls
`http://<host>:8787/v1/...`. This replaces `adb forward`/USB for Wi-Fi use and
is cheap on the host side.

**B. The pen advertises itself → `e1ctl` discovers the pen.** Requires running
a small DNS-SD responder on the device (the stock UI does not). `e1ctl` could
browse `_e1pen._tcp` to learn the pen’s IP for `adb connect <ip>:5555`
(note 03 §3 covers adb-over-Wi-Fi). More work on the device, less benefit
unless USB is never used.

## 3. Host-side options

| Option | Pros | Cons |
|---|---|---|
| Embed a Go library (`hashicorp/mdns`, `grandcat/zeroconf`) | self-contained; aware of runtime bind/token; pure Go static build | new dependency in e1ctl |
| Static Avahi service file (`/etc/avahi/services/e1ctl.service`) | zero code on hosts that run Avahi | drifts from runtime state; not token-aware; packaging per distro |

Registering with `grandcat/zeroconf`:

```go
svc, err := zeroconf.Register(
    "living-room-host", "_e1ctl._tcp", "local.",
    8787,
    []string{"path=/v1", "auth=required", "version=0.1.0"},
    nil,
)
defer svc.Shutdown()
```

Browsing is symmetric: `zeroconf.Browse(ctx, "_e1ctl._tcp", "local.", entries)`.

Suggested e1ctl policy:

- advertise only when `server.addr` is **non-loopback** and `server.auth_token`
  is set (mirrors the existing exposure rule in `README.md` §2.5);
- config shape:
  ```yaml
  mdns:
    enabled: true
    service: _e1ctl._tcp
    instance: living-room-host
    txt: { version: "0.1.0", auth: required }
  ```
- **never put the token in TXT records.** Discovery is convenience, not
  authentication; clients still send `Authorization: Bearer …` obtained out of
  band. The API stays plaintext HTTP unless fronted by a TLS proxy.

## 4. Pen-side client

Because stock userspace has no Zeroconf tools, the resolver must be embedded in
the pen app as well — the same Go libraries compiled static arm64 (note 05 §2),
or Python `zeroconf` inside the Debian chroot (note 05 §4). The client browses
`_e1ctl._tcp`, waits for an entry, then speaks HTTP to `AddrV4`/`Port`.

## 5. Network caveats

- Both ends must be on the same L2 segment/AP; some access points isolate
  wireless clients and drop multicast.
- Disable pen power save for reliable discovery:
  `iw dev wlan0 set power_save off` (root; costs battery).
- mDNS addresses: IPv4 `224.0.0.251:5353`, IPv6 `ff02::fb:5353`; bind to the
  WLAN interface, use `SO_REUSEADDR`, handle both address families if needed.
- mDNS does not cross subnets/VLANs without a reflector (Avahi can reflect).
- The pen was associated to a LAN on 2026-11-30, and a throwaway program
  verified `RegisterProxy` + `Browse` on that LAN (08 §9). The feature was
  implemented in 0.2.0 and verified on this LAN; see the archived
  [08-discovery-design.md](archive/08-discovery-design.md) §12 and
  [`examples/e1-discovery`](../../examples/e1-discovery/README.md).

## 6. Alternatives

| Approach | When it makes sense |
|---|---|
| `adb forward tcp:8787 tcp:8787` over USB | default; no Wi-Fi or discovery needed |
| `adb tcpip 5555` + known pen IP | works today (note 03 §3); needs the IP once |
| Hardcoded host IP / config file | trivial, no multicast |
| UDP broadcast/SSDP-style beacon | simpler than DNS-SD, but custom and no service typing |
| DNS registration / TLS reverse proxy | better for multi-subnet or untrusted networks |

## 7. Sources

Live probe of this unit, 2026-11-30: `command -v avahi-daemon avahi-browse
mdnsd nsd dnsmasq`, `dnsmasq --version`, `dnsmasq --help`, `busybox --list`,
`ps w`, `/userdata/bin/dnsmasq.conf`, `/userdata/cfg/wpa_supplicant.conf`,
`wpa_cli status`, `iw dev wlan0 get power_save`, `/proc/net/igmp`, `ip maddr`.

This repository: `README.md` §2.5 (loopback/token policy), §3.2 (config keys),
`internal/config`, `internal/server`; notes
[03-wifi-capabilities.md](03-wifi-capabilities.md) §3 (adb-over-Wi-Fi) and
[05-run-own-apps-on-the-pen.md](05-run-own-apps-on-the-pen.md) §1.3/§2 (pen
network and execution routes).

External references: [hashicorp/mdns](https://github.com/hashicorp/mdns),
[grandcat/zeroconf](https://github.com/grandcat/zeroconf),
[Avahi](https://www.avahi.org/),
[DNS-SD](https://dns-sd.org/).
