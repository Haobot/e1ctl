# e1wifi (vendored)

A verbatim copy of the pen-side Wi-Fi uploader from the
[yinloo](https://github.com/seabird000/yinloo) project, licensed **MIT**
(see `LICENSE`; copyright 2026 seabird000). It is kept here so the uploader can
be rebuilt without cloning another repository.

- Upstream path: `pen/e1wifi/`
- Vendored version: `const version = "1.2.2"` in `main.go`
- Retrieved: 2026-11-30 from the upstream `main` branch

This directory is a **separate Go module** (`module e1wifi`), matching
upstream, so the code stays diff-able against the source project. The root
`e1ctl` module embeds the built binary at `internal/assets/e1wifi-arm64`;
`internal/assets.UploaderVersion` must stay equal to the `const version` here
(a unit test enforces that).

## Build for the pen

Go needs no cross toolchain. From the repository root:

```sh
make pen-uploader          # writes internal/assets/e1wifi-arm64
make refresh-uploader      # same result
```

Equivalent direct command:

```sh
cd pen/e1wifi
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
  go build -trimpath -buildvcs=false -ldflags "-s -w" -o build/e1wifi-arm64 .
```

The result is a static `linux/arm64` executable for the E1's RK3308
(Cortex-A35, ARMv8.0). To use an upstream checkout instead of this copy, set
`PEN_DIR=/path/to/a/yinloo/checkout/pen`.

## Test

```sh
cd pen/e1wifi && go test ./...
```

The tests cover full-body PUT, clock-skew learning, no-retry on 403, stalled
upload abort and recording-busy detection; they do not need the device.

## Syncing upstream

Copy `main.go`, `main_test.go` and `go.mod` from a fresh yinloo checkout, keep
the version constants in sync, and rebuild `internal/assets/e1wifi-arm64`.
