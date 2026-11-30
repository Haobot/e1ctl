#!/bin/sh
# Remove the e1-hello overrides and return to the untouched stock UI.
#
#   PURGE=1 ./uninstall.sh    # also delete /mnt/sdcard/e1-linux/hello
set -eu
ROOT=$(cd "$(dirname "$0")" && pwd)
SERIAL="${E1_SERIAL:-}"
ADB="adb"
if [ -n "$SERIAL" ]; then
    ADB="adb -s $SERIAL"
fi

echo "== removing overrides and helpers"
$ADB shell 'if [ -f /tmp/hello-entry.pid ]; then kill $(cat /tmp/hello-entry.pid) 2>/dev/null || true; fi;
           killall entry-arm64 2>/dev/null || true;
           killall qmlscene 2>/dev/null || true;
           rm -f /userdata/system/SogouE1 /oem/SogouLunch.sh /tmp/e1-hello.enabled /tmp/hello-entry.pid;
           sync'

if [ "${PURGE:-0}" = "1" ]; then
    echo "== deleting app files"
    $ADB shell 'rm -rf /mnt/sdcard/e1-linux/hello'
else
    echo "== keeping app files under /mnt/sdcard/e1-linux/hello (PURGE=1 removes them)"
fi

echo "== restarting the stock UI"
$ADB shell 'killall SogouE1 2>/dev/null || true'
echo "done"
