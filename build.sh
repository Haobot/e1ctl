#!/bin/sh
# Build e1ctl.
#
# The pen-side uploader is rebuilt from the vendored source in pen/e1wifi and
# embedded, so a plain ./build.sh produces an up-to-date binary. To build from
# another yinloo checkout instead:
#
#   git clone https://github.com/seabird000/yinloo
#   PEN_DIR=/path/to/yinloo/pen ./build.sh
#
# Set SKIP_UPLOADER=1 to keep the prebuilt copy in internal/assets unchanged.
set -eu
cd "$(dirname "$0")"

PEN_SRC=${PEN_SRC:-}
if [ -n "${PEN_DIR:-}" ]; then
  PEN_SRC="$PEN_DIR/e1wifi"
fi
if [ -z "$PEN_SRC" ] && [ -f "$PWD/pen/e1wifi/main.go" ]; then
  PEN_SRC="$PWD/pen/e1wifi"
fi

if [ "${SKIP_UPLOADER:-}" = "1" ]; then
  echo "keeping the prebuilt uploader in internal/assets"
elif [ -n "$PEN_SRC" ]; then
  echo "rebuilding the pen uploader from $PEN_SRC"
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  (cd "$PEN_SRC" && \
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
    go build -trimpath -buildvcs=false -ldflags "-s -w" -o "$tmp/e1wifi-arm64" .)
  cp "$tmp/e1wifi-arm64" internal/assets/e1wifi-arm64
fi

go build -trimpath -ldflags "-s -w" -o e1ctl ./cmd/e1ctl
echo "built ./e1ctl"
