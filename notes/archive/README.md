# Archived notes

Notes in this directory recorded plans or designs that have since been
implemented. They are kept for provenance and are no longer maintained; where
they disagree with the code, the code wins.

| Note | Implemented as | Archived |
|---|---|---|
| [02-omarchy-plugin-design.md](02-omarchy-plugin-design.md) — design for an Omarchy shell plugin | [`omarchy/taweili.e1ctl`](../../omarchy/taweili.e1ctl) (shipped through commit `66bb317`) | 2026-11-30 |
| [08-discovery-design.md](08-discovery-design.md) — design and plan for e1ctl mDNS advertisement, `e1ctl discover`, and the `examples/e1-discovery` pen app | `internal/mdns`, `internal/cli/discover.go`, the `serve` hook, and [`examples/e1-discovery`](../../examples/e1-discovery/README.md) (0.2.0) | 2026-11-30 |

Active research and reference notes live in the parent directory; see
[`../README.md`](../README.md).
