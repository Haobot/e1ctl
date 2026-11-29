# e1ctl — control a Sogou E1 recorder over USB (adb) on Linux.
#
# The binary embeds the pen-side programs (e1sync.sh, auto_reboot.sh and the
# e1wifi uploader), so a normal `make` only needs the Go toolchain.

BIN      := e1ctl
SRC      := ./cmd/e1ctl
LDFLAGS  := -s -w
ASSETS   := internal/assets
# Optional checkout of the upstream yinloo repository, used only by the
# pen-uploader targets: https://github.com/seabird000/yinloo
PEN_DIR  ?=
UPLOADER := $(PEN_DIR)/e1wifi

.PHONY: all build test race fmt vet clean install install-plugin pen-uploader

all: build

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) $(SRC)

# pen-uploader rebuilds the arm64 uploader from a yinloo checkout and embeds it.
# Requires a Go toolchain; the prebuilt copy in internal/assets is used when
# this target is not run. Set PEN_DIR to a checkout of
# https://github.com/seabird000/yinloo.
pen-uploader:
	@test -n "$(PEN_DIR)" || { echo "set PEN_DIR to a yinloo checkout (https://github.com/seabird000/yinloo)" >&2; exit 1; }
	$(MAKE) -C $(UPLOADER) arm64
	cp $(UPLOADER)/build/e1wifi-arm64 $(ASSETS)/e1wifi-arm64

# refresh-uploader does the same with a plain go build, for checkouts where
# the pen module has no Makefile.
refresh-uploader:
	@test -n "$(PEN_DIR)" || { echo "set PEN_DIR to a yinloo checkout (https://github.com/seabird000/yinloo)" >&2; exit 1; }
	(cd $(UPLOADER) && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
	  go build -trimpath -buildvcs=false -ldflags "-s -w" -o build/e1wifi-arm64 .)
	cp $(UPLOADER)/build/e1wifi-arm64 $(ASSETS)/e1wifi-arm64

test:
	go test ./...

race:
	go test -race ./...

fmt:
	gofmt -w .

vet:
	go vet ./...

clean:
	rm -f $(BIN)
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
