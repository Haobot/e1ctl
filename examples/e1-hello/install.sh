#!/bin/sh
# Build, patch and install the e1-hello native-menu demo.
#
#   E1_SERIAL=<adb serial> RESTART=1 ./install.sh
#
# Environment: TITLE, FUNC_ID, PORT override the defaults.
set -eu
ROOT=$(cd "$(dirname "$0")" && pwd)
SERIAL="${E1_SERIAL:-}"
ADB="adb"
if [ -n "$SERIAL" ]; then
    ADB="adb -s $SERIAL"
fi

TITLE="${TITLE:-Hello e1ctl}"
FUNC_ID="${FUNC_ID:-8}"
PORT="${PORT:-8767}"

BUILD=$(mktemp -d)
trap 'rm -rf "$BUILD"' EXIT

echo "== build entry daemon"
(cd "$ROOT/entry" && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
    go build -trimpath -ldflags "-s -w" -o "$BUILD/entry-arm64" .)

echo "== generate icon"
python3 "$ROOT/tools/make_icon.py" "$BUILD/icon.png"

echo "== pull stock UI and patch its menu"
$ADB pull /usr/bin/SogouE1 "$BUILD/SogouE1.orig" >/dev/null
python3 "$ROOT/tools/patch_menu.py" "$BUILD/SogouE1.orig" "$BUILD/SogouE1.hello" \
    --title "$TITLE" --icon "file:///mnt/sdcard/e1-linux/hello/icon.png" \
    --func-id "$FUNC_ID" --port "$PORT"

echo "== push app files"
$ADB shell 'mkdir -p /mnt/sdcard/e1-linux/hello'
$ADB push "$ROOT/Hello.qml" /mnt/sdcard/e1-linux/hello/Hello.qml >/dev/null
$ADB push "$BUILD/icon.png" /mnt/sdcard/e1-linux/hello/icon.png >/dev/null
$ADB push "$BUILD/entry-arm64" /mnt/sdcard/e1-linux/hello/entry-arm64 >/dev/null
$ADB push "$ROOT/launch.sh" /mnt/sdcard/e1-linux/hello/launch.sh >/dev/null
$ADB shell 'chmod 755 /mnt/sdcard/e1-linux/hello/entry-arm64 /mnt/sdcard/e1-linux/hello/launch.sh'

echo "== install overrides (saving any existing ones)"
if [ -n "$($ADB shell 'ls /userdata/system/SogouE1 2>/dev/null' | tr -d '\r')" ]; then
    $ADB pull /userdata/system/SogouE1 "$BUILD/SogouE1.previous" >/dev/null
    echo "   previous UI copy: $BUILD/SogouE1.previous"
fi
if [ -n "$($ADB shell 'ls /oem/SogouLunch.sh 2>/dev/null' | tr -d '\r')" ]; then
    $ADB pull /oem/SogouLunch.sh "$BUILD/SogouLunch.sh.previous" >/dev/null
    echo "   previous router:   $BUILD/SogouLunch.sh.previous"
fi
$ADB push "$BUILD/SogouE1.hello" /userdata/system/SogouE1 >/dev/null
$ADB push "$ROOT/router.sh" /oem/SogouLunch.sh >/dev/null
$ADB shell 'chmod 755 /userdata/system/SogouE1 /oem/SogouLunch.sh; sync'

echo "== verify"
$ADB shell "sha256sum /userdata/system/SogouE1 /usr/bin/SogouE1; pidof hello-entry || true"

if [ "${RESTART:-0}" = "1" ]; then
    echo "== restarting the stock UI so the patched menu loads"
    $ADB shell 'killall SogouE1 2>/dev/null || true'
fi

cat <<EOF

Installed “$TITLE” (funcId $FUNC_ID) into the stock menu.
Trigger it without tapping the screen:

  adb forward tcp:$PORT tcp:$PORT
  curl -X POST http://127.0.0.1:$PORT/$FUNC_ID

Then check:  adb shell 'pidof qmlscene entry-arm64 SogouE1'
Rollback:    $ROOT/uninstall.sh
EOF
