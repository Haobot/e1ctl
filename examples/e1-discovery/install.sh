#!/bin/sh
# Build, patch and install the e1-discovery menu app.
#
#   E1_SERIAL=<adb serial> RESTART=1 ./install.sh
#   E1CTL_DISCOVERY_TOKEN='…' ./install.sh
#   ./install.sh --token-file ~/.config/e1ctl/token
#
# Environment: E1_SERIAL, FORCE (default 0), RESTART (default 0),
# MDNS_POWER_SAVE_OFF (default 0), ADVERTISE (default 0),
# E1CTL_DISCOVERY_TOKEN.
set -eu
ROOT=$(cd "$(dirname "$0")" && pwd)
BASE=/mnt/sdcard/e1-linux/discovery
SERIAL="${E1_SERIAL:-}"
ADB="adb"
if [ -n "$SERIAL" ]; then
    ADB="adb -s $SERIAL"
fi
FORCE="${FORCE:-0}"
RESTART="${RESTART:-0}"
MDNS_POWER_SAVE_OFF="${MDNS_POWER_SAVE_OFF:-0}"
ADVERTISE="${ADVERTISE:-0}"

TOKEN_FILE=""
while [ $# -gt 0 ]; do
    case "$1" in
        --token-file)
            if [ $# -lt 2 ]; then
                echo "install.sh: --token-file needs a path" >&2
                exit 1
            fi
            TOKEN_FILE="$2"
            shift 2
            ;;
        --token-file=*)
            TOKEN_FILE="${1#--token-file=}"
            shift
            ;;
        *)
            echo "install.sh: unknown argument: $1" >&2
            exit 1
            ;;
    esac
done

BUILD=$(mktemp -d)
trap 'rm -rf "$BUILD"' EXIT

echo "== checking for an existing native-menu override"
EXISTING=$($ADB shell 'ls /userdata/system/SogouE1 /oem/SogouLunch.sh 2>/dev/null' | tr -d '\r')
if [ -n "$EXISTING" ] && [ "$FORCE" != "1" ]; then
    cat >&2 <<EOF
install.sh: refusing to overwrite an existing override:
$EXISTING
This example owns the one writable menu slot/router, so installing it would
clobber another app (e.g. e1-hello). Re-run with FORCE=1 (existing files are
backed up first), or remove the other app first:

  $ROOT/uninstall.sh
EOF
    exit 1
fi

echo "== build discovery backend"
(cd "$ROOT/discover" && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
    go build -trimpath -ldflags "-s -w" -o "$BUILD/discover-arm64" .)

echo "== generate icon"
python3 "$ROOT/tools/make_icon.py" "$BUILD/icon.png"

BACKUP="$ROOT/backup-$(date +%Y%m%d-%H%M%S)"
mkdir -p "$BACKUP"
echo "== backing up existing overrides to $BACKUP"
for f in /userdata/system/SogouE1 /oem/SogouLunch.sh; do
    if [ -n "$($ADB shell "ls $f 2>/dev/null" | tr -d '\r')" ]; then
        $ADB pull "$f" "$BACKUP/$(basename "$f")" >/dev/null
        echo "   $f"
    fi
done

echo "== pull stock UI and patch its menu"
$ADB pull /usr/bin/SogouE1 "$BUILD/SogouE1.orig" >/dev/null
python3 "$ROOT/tools/patch_menu.py" "$BUILD/SogouE1.orig" "$BUILD/SogouE1.discovery" \
    --title "e1ctl" --icon "file:///mnt/sdcard/e1-linux/discovery/icon.png" \
    --func-id 9 --port 8768

echo "== push app files to $BASE"
$ADB shell "mkdir -p $BASE"
$ADB push "$ROOT/Hosts.qml" "$BASE/Hosts.qml" >/dev/null
$ADB push "$BUILD/discover-arm64" "$BASE/discover-arm64" >/dev/null
$ADB push "$BUILD/icon.png" "$BASE/icon.png" >/dev/null
$ADB push "$ROOT/launch.sh" "$BASE/launch.sh" >/dev/null
$ADB push "$ROOT/router.sh" "$BASE/router.sh" >/dev/null
$ADB shell "chmod 755 $BASE/discover-arm64 $BASE/launch.sh $BASE/router.sh"

echo "== install boot advertiser hook"
$ADB shell 'mkdir -p /userdata/e1discovery'
$ADB push "$ROOT/advertise-boot.sh" /userdata/e1discovery/advertise-boot.sh >/dev/null
$ADB shell 'chmod 755 /userdata/e1discovery/advertise-boot.sh'
if [ "$ADVERTISE" = "1" ]; then
    # Kept in its own file so e1ctl's auto_reboot.sh overwrite does not lose it.
    $ADB shell 'mkdir -p /userdata/cfg/rockchip_test;
                grep -q "e1discovery/advertise-boot.sh" /userdata/cfg/rockchip_test/auto_reboot.sh 2>/dev/null ||
                  echo "[ -r /userdata/e1discovery/advertise-boot.sh ] && . /userdata/e1discovery/advertise-boot.sh" >> /userdata/cfg/rockchip_test/auto_reboot.sh'
    echo "   advertise at boot: on"
else
    echo "   advertise at boot: off (set ADVERTISE=1 to enable)"
fi

echo "== install overrides"
$ADB push "$BUILD/SogouE1.discovery" /userdata/system/SogouE1 >/dev/null
$ADB push "$ROOT/router.sh" /oem/SogouLunch.sh >/dev/null
$ADB shell 'chmod 755 /userdata/system/SogouE1 /oem/SogouLunch.sh; sync'

if [ -n "${E1CTL_DISCOVERY_TOKEN:-}" ]; then
    echo "== writing token from E1CTL_DISCOVERY_TOKEN"
    # Write through a temp file: `adb shell 'cat > file'` with a pipe can hang
    # on a network adb transport because stdin EOF is not always forwarded.
    umask 077
    printf '%s' "$E1CTL_DISCOVERY_TOKEN" > "$BUILD/token"
    chmod 600 "$BUILD/token"
    $ADB shell 'mkdir -p /userdata/e1discovery'
    $ADB push "$BUILD/token" /userdata/e1discovery/token >/dev/null
    $ADB shell 'chmod 600 /userdata/e1discovery/token'
    rm -f "$BUILD/token"
elif [ -n "$TOKEN_FILE" ]; then
    echo "== pushing token from $TOKEN_FILE"
    if [ ! -f "$TOKEN_FILE" ]; then
        echo "install.sh: token file not found: $TOKEN_FILE" >&2
        exit 1
    fi
    $ADB shell 'mkdir -p /userdata/e1discovery'
    $ADB push "$TOKEN_FILE" /userdata/e1discovery/token >/dev/null
    $ADB shell 'chmod 600 /userdata/e1discovery/token'
else
    echo "== no token supplied; /hosts lists hosts but health/sync report that it is missing"
fi

echo "== verify"
LOCAL_UI_HASH=$(sha256sum "$BUILD/SogouE1.discovery" | awk '{print $1}')
REMOTE_UI_HASH=$($ADB shell 'sha256sum /userdata/system/SogouE1' | awk '{print $1}' | tr -d '\r')
if [ "$LOCAL_UI_HASH" != "$REMOTE_UI_HASH" ]; then
    echo "install.sh: /userdata/system/SogouE1 hash mismatch ($LOCAL_UI_HASH != $REMOTE_UI_HASH)" >&2
    exit 1
fi
LOCAL_BIN_HASH=$(sha256sum "$BUILD/discover-arm64" | awk '{print $1}')
REMOTE_BIN_HASH=$($ADB shell "sha256sum $BASE/discover-arm64" | awk '{print $1}' | tr -d '\r')
if [ "$LOCAL_BIN_HASH" != "$REMOTE_BIN_HASH" ]; then
    echo "install.sh: $BASE/discover-arm64 hash mismatch ($LOCAL_BIN_HASH != $REMOTE_BIN_HASH)" >&2
    exit 1
fi
echo "   patched UI and backend match their local builds"
$ADB shell 'pidof discover-arm64 || true'

if [ "$RESTART" = "1" ]; then
    echo "== restarting the stock UI so the patched menu loads"
    $ADB shell 'killall SogouE1 2>/dev/null || true'
fi

if [ "$MDNS_POWER_SAVE_OFF" = "1" ]; then
    echo "== disabling wlan0 power save (best effort)"
    $ADB shell 'iw dev wlan0 set power_save off 2>/dev/null || true'
fi

cat <<EOF

Installed the e1ctl discovery page into the stock menu (funcId 9, port 8768).
Files live under $BASE; the router keeps the backend alive across UI respawns.

Network-pen discovery: the advertise subcommand publishes _e1pen._tcp and
switches adbd to TCP 5555. It is not started at boot unless ADVERTISE=1.
Note that adbd-on-TCP unmounts the USB adb function, so a pen advertising at
boot is reachable over Wi-Fi but not over USB until the next reboot.

Check from the host:
  adb forward tcp:8768 tcp:8768
  curl http://127.0.0.1:8768/health
  curl -X POST http://127.0.0.1:8768/9     # trigger without tapping
  $BASE/discover-arm64 advertise -probe-only   # check adbd TCP from the pen

Rollback:
  $ROOT/uninstall.sh
Manual restore of a previous override (if any):
  $BACKUP
EOF
