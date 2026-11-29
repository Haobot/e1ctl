#!/bin/sh
# Build e1ctl and, when the app repository is present, refresh the embedded
# pen uploader first.
set -eu
cd "$(dirname "$0")"

PEN_DIR="${PEN_DIR:-../yinloo/pen}"
if [ -d "$PEN_DIR/e1wifi" ]; then
  echo "rebuilding the pen uploader from $PEN_DIR/e1wifi"
  (cd "$PEN_DIR/e1wifi" && \
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
    go build -trimpath -buildvcs=false -ldflags "-s -w" -o build/e1wifi-arm64 .)
  cp "$PEN_DIR/e1wifi/build/e1wifi-arm64" internal/assets/e1wifi-arm64
fi

go build -trimpath -ldflags "-s -w" -o e1ctl ./cmd/e1ctl
echo "built ./e1ctl"
