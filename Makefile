# e1ctl — control a Sogou E1 recorder over USB (adb) on Linux.
#
# The binary embeds the pen-side programs (e1sync.sh, auto_reboot.sh and the
# e1wifi uploader), so a normal `make` only needs the Go toolchain.

BIN      := e1ctl
SRC      := ./cmd/e1ctl
LDFLAGS  := -s -w
ASSETS   := internal/assets
# Pen-side source for the uploader. The vendored copy is used by default;
# set PEN_DIR to a yinloo checkout (https://github.com/seabird000/yinloo)
# to build from there instead.
PEN_DIR        ?=
PEN_SRC        ?= $(if $(PEN_DIR),$(PEN_DIR)/e1wifi,./pen/e1wifi)
ASSET_UPLOADER := $(ASSETS)/e1wifi-arm64

.PHONY: all build test race fmt vet clean install install-plugin pen-uploader refresh-uploader check-uploader pen-discovery-test pen-discovery-build gui gui-windows gui-package

all: build

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) $(SRC)

# pen-uploader rebuilds the arm64 uploader from Go source and embeds it in
# internal/assets. The vendored copy at pen/e1wifi is used unless PEN_DIR is
# set. Requires only a Go toolchain; Go cross-compiles with GOOS/GOARCH.
pen-uploader refresh-uploader:
	@test -f "$(PEN_SRC)/main.go" || { echo "uploader source not found: $(PEN_SRC) (set PEN_DIR=/path/to/yinloo/pen)" >&2; exit 1; }
	@tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; \
	  (cd "$(PEN_SRC)" && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
	    go build -trimpath -buildvcs=false -ldflags "-s -w" -o "$$tmp/e1wifi-arm64" .); \
	  install -m755 "$$tmp/e1wifi-arm64" "$(ASSET_UPLOADER).new"; \
	  mv -f "$(ASSET_UPLOADER).new" "$(ASSET_UPLOADER)"; \
	  echo "built $(ASSET_UPLOADER):"; md5sum "$(ASSET_UPLOADER)"

# check-uploader verifies the embedded binary and that its version still
# matches the vendored source constant.
check-uploader:
	go test ./internal/assets -run TestUploaderVersionMatchesVendoredSource
	@if ! go version -m "$(ASSET_UPLOADER)" | grep -q 'GOARCH=arm64'; then \
	  echo "$(ASSET_UPLOADER) is not a linux/arm64 binary" >&2; exit 1; \
	fi
	@md5sum "$(ASSET_UPLOADER)"

test:
	go test ./...
	@if [ -d ./pen/e1wifi ]; then (cd ./pen/e1wifi && go test ./...); fi
	@if [ -d ./examples/e1-discovery/discover ]; then (cd ./examples/e1-discovery/discover && go test ./...); fi

# pen-discovery builds/tests the nested Go module under examples/e1-discovery.
pen-discovery-test:
	(cd ./examples/e1-discovery/discover && go test ./...)

pen-discovery-build:
	(cd ./examples/e1-discovery/discover && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
	  go build -trimpath -ldflags "-s -w" -o ../discover-arm64 .)

race:
	go test -race ./...

fmt:
	gofmt -w .

vet:
	go vet ./...

clean:
	rm -f $(BIN)
	rm -rf pen/e1wifi/build
	go clean -testcache

install: build
	install -Dm755 $(BIN) $(DESTDIR)/usr/bin/$(BIN)
	install -Dm644 systemd/e1ctl.service $(DESTDIR)/usr/lib/systemd/user/e1ctl.service
	install -Dm644 systemd/99-e1-adb.rules $(DESTDIR)/usr/lib/udev/rules.d/99-e1-adb.rules
	install -Dm644 config.example.yaml $(DESTDIR)/usr/share/e1ctl/config.example.yaml

# Copy the Omarchy shell plugin into ~/.config/omarchy/plugins and add it to
# the bar layout. Run omarchy/install-plugin.sh --no-layout to skip the
# shell.json edit.
install-plugin:
	./omarchy/install-plugin.sh

# e1gui — the desktop front end. Both targets are CGO-free.
GUI_LDFLAGS := -s -w -X main.version=$(shell git describe --tags --always 2>/dev/null || echo dev)

gui:
	CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "$(GUI_LDFLAGS)" -o e1gui ./cmd/e1gui

gui-windows:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$(GUI_LDFLAGS) -H=windowsgui" -o e1gui.exe ./cmd/e1gui

gui-package: gui gui-windows
