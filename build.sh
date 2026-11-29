#!/bin/sh
# Build e1ctl. When PEN_DIR points at a checkout of the upstream yinloo
# repository, the embedded pen uploader is refreshed from it first:
#
#   git clone https://github.com/seabird000/yinloo
#   PEN_DIR=/path/to/yinloo/pen ./build.sh
#
# Without PEN_DIR the prebuilt uploader in internal/assets is used as-is.
set -eu
cd "$(dirname "$0")"

if [ -n "${PEN_DIR:-}" ] && [ -d "$PEN_DIR/e1wifi" ]; then
  echo "rebuilding the pen uploader from $PEN_DIR/e1wifi"
  (cd "$PEN_DIR/e1wifi" && \
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
    go build -trimpath -buildvcs=false -ldflags "-s -w" -o build/e1wifi-arm64 .)
  cp "$PEN_DIR/e1wifi/build/e1wifi-arm64" internal/assets/e1wifi-arm64
fi

go build -trimpath -ldflags "-s -w" -o e1ctl ./cmd/e1ctl
echo "built ./e1ctl"
