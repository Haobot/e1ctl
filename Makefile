# e1ctl — control a Sogou E1 recorder over USB (adb) on Linux.
#
# The binary embeds the pen-side programs (e1sync.sh, auto_reboot.sh, the
# e1wifi uploader and the e1atvv BLE daemon), so a normal `make` only needs the
# Go toolchain.

BIN      := e1ctl
SRC      := ./cmd/e1ctl
LDFLAGS  := -s -w
# The release version, declared once in internal/version/version.go. Override on
# the command line (make dist VERSION=0.3.0) or by editing that file.
VERSION  ?= $(shell sed -n 's/.*Version = "\(.*\)".*/\1/p' internal/version/version.go)
DIST     := dist
ASSETS   := internal/assets
# Pen-side source for the uploader. The vendored copy is used by default;
# set PEN_DIR to a yinloo checkout (https://github.com/seabird000/yinloo)
# to build from there instead.
PEN_DIR        ?=
PEN_SRC        ?= $(if $(PEN_DIR),$(PEN_DIR)/e1wifi,./pen/e1wifi)
ASSET_UPLOADER := $(ASSETS)/e1wifi-arm64
# Pen-side ATVV daemon (BLE peripheral that speaks the Xiaomi remote protocol).
ATVV_SRC       ?= ./pen/e1atvv
ASSET_ATVV     := $(ASSETS)/e1atvv-arm64

.PHONY: all build test race fmt vet clean install install-plugin pen-uploader refresh-uploader check-uploader pen-e1atvv check-e1atvv pen-discovery-test pen-discovery-build gui gui-windows gui-package dist dist-clean release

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

# pen-e1atvv rebuilds the arm64 ATVV daemon from Go source and embeds it in
# internal/assets. The daemon makes the pen a BLE peripheral speaking the
# Xiaomi remote (ATVV) protocol, so VoiceStickPlus recognises it as a remote.
pen-e1atvv:
	@test -f "$(ATVV_SRC)/main.go" || { echo "e1atvv source not found: $(ATVV_SRC)" >&2; exit 1; }
	@tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; \
	  (cd "$(ATVV_SRC)" && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
	    go build -trimpath -buildvcs=false -ldflags "-s -w" -o "$$tmp/e1atvv-arm64" .); \
	  install -m755 "$$tmp/e1atvv-arm64" "$(ASSET_ATVV).new"; \
	  mv -f "$(ASSET_ATVV).new" "$(ASSET_ATVV)"; \
	  echo "built $(ASSET_ATVV):"; md5sum "$(ASSET_ATVV)"

# check-e1atvv verifies the embedded daemon is a linux/arm64 binary.
check-e1atvv:
	@if ! go version -m "$(ASSET_ATVV)" | grep -q 'GOARCH=arm64'; then \
	  echo "$(ASSET_ATVV) is not a linux/arm64 binary" >&2; exit 1; \
	fi
	@md5sum "$(ASSET_ATVV)"

test:
	go test ./...
	@if [ -d ./pen/e1wifi ]; then (cd ./pen/e1wifi && go test ./...); fi
	@if [ -d ./pen/e1atvv ]; then (cd ./pen/e1atvv && go test ./...); fi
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
GUI_LDFLAGS := -s -w -X main.version=$(VERSION)

gui:
	CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "$(GUI_LDFLAGS)" -o e1gui ./cmd/e1gui

gui-windows:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$(GUI_LDFLAGS) -H=windowsgui" -o e1gui.exe ./cmd/e1gui

gui-package: gui gui-windows

# dist builds one combined package per platform into dist/ — e1ctl and e1gui
# together — and writes dist/SHA256SUMS. This is what
# .github/workflows/release.yml runs after a tag push.
dist: dist-clean
	mkdir -p $(DIST)/stage/e1ctl-$(VERSION)-linux-amd64/bin
	mkdir -p $(DIST)/stage/e1ctl-$(VERSION)-linux-amd64/share/applications
	mkdir -p $(DIST)/stage/e1ctl-$(VERSION)-linux-amd64/lib/systemd/user
	mkdir -p $(DIST)/stage/e1ctl-$(VERSION)-linux-amd64/udev/rules.d
	CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/stage/e1ctl-$(VERSION)-linux-amd64/bin/e1ctl ./cmd/e1ctl
	CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "$(GUI_LDFLAGS)" -o $(DIST)/stage/e1ctl-$(VERSION)-linux-amd64/bin/e1gui ./cmd/e1gui
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/stage/e1ctl.exe ./cmd/e1ctl
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$(GUI_LDFLAGS) -H=windowsgui" -o $(DIST)/stage/e1gui.exe ./cmd/e1gui
	cp packaging/e1gui.desktop $(DIST)/stage/e1ctl-$(VERSION)-linux-amd64/share/applications/e1gui.desktop
	cp systemd/e1ctl.service $(DIST)/stage/e1ctl-$(VERSION)-linux-amd64/lib/systemd/user/e1ctl.service
	cp systemd/99-e1-adb.rules $(DIST)/stage/e1ctl-$(VERSION)-linux-amd64/udev/rules.d/99-e1-adb.rules
	cp LICENSE README.md README.zh-CN.md QUICKSTART.md QUICKSTART.zh-CN.md CHANGELOG.md config.example.yaml $(DIST)/stage/e1ctl-$(VERSION)-linux-amd64/
	cp packaging/install.sh $(DIST)/stage/e1ctl-$(VERSION)-linux-amd64/install.sh
	chmod 755 $(DIST)/stage/e1ctl-$(VERSION)-linux-amd64/install.sh
	tar -C $(DIST)/stage -czf $(DIST)/e1ctl-$(VERSION)-linux-amd64.tar.gz e1ctl-$(VERSION)-linux-amd64
	cp LICENSE README.md README.zh-CN.md QUICKSTART.md QUICKSTART.zh-CN.md CHANGELOG.md config.example.yaml $(DIST)/stage/
	(cd $(DIST)/stage && zip -q -r ../e1ctl-$(VERSION)-windows-amd64.zip e1ctl.exe e1gui.exe LICENSE README.md README.zh-CN.md QUICKSTART.md QUICKSTART.zh-CN.md CHANGELOG.md config.example.yaml)
	cd $(DIST) && sha256sum ./*.tar.gz ./*.zip > SHA256SUMS
	rm -rf $(DIST)/stage
	@ls -l $(DIST)

dist-clean:
	rm -rf $(DIST)

# release cuts a version: bump the declared version, stamp the changelog,
# commit, tag and push. The tag push runs the release workflow, which builds the
# artifacts and publishes the GitHub release.
release:
	@test -n "$(VERSION)" || { echo "usage: make release VERSION=x.y.z" >&2; exit 2; }
	@git rev-parse -q --verify "refs/tags/v$(VERSION)" >/dev/null && { echo "tag v$(VERSION) already exists" >&2; exit 1; } || true
	@test -z "$$(git status --porcelain)" || { echo "working tree is not clean; commit or stash first" >&2; exit 1; }
	sed -i 's/Version = "[^"]*"/Version = "$(VERSION)"/' internal/version/version.go
	sed -i 's/^version = "[^"]*"/version = "$(VERSION)"/' cmd/e1gui/appinfo.toml
	awk -v ver="$(VERSION)" -v date="$(shell date +%Y-%m-%d)" '!done && /^## \[Unreleased\]/ { print "## [Unreleased]"; print ""; print "## [" ver "] - " date; done = 1; next } { print }' CHANGELOG.md > CHANGELOG.md.tmp
	mv CHANGELOG.md.tmp CHANGELOG.md
	git add internal/version/version.go cmd/e1gui/appinfo.toml CHANGELOG.md
	git commit -m "release: $(VERSION)"
	git tag -a "v$(VERSION)" -m "e1ctl $(VERSION)"
	git push
	git push --tags
	@echo "released v$(VERSION); the tag push runs the release workflow"
