#!/bin/sh
# Remove the e1-discovery overrides and return to the untouched stock UI.
#
#   PURGE=1 ./uninstall.sh    # also delete the app files and token
set -eu
ROOT=$(cd "$(dirname "$0")" && pwd)
SERIAL="${E1_SERIAL:-}"
ADB="adb"
if [ -n "$SERIAL" ]; then
    ADB="adb -s $SERIAL"
fi
PURGE="${PURGE:-0}"

echo "== stopping the discovery page and backend"
# qmlscene can ignore SIGTERM while it holds /dev/fb0; force it and wait so the
# stock UI can take the framebuffer back.
$ADB shell 'if [ -f /tmp/e1discovery.pid ]; then kill $(cat /tmp/e1discovery.pid) 2>/dev/null || true; fi;
           killall -9 discover-arm64 2>/dev/null || true;
           killall -9 qmlscene 2>/dev/null || true;
           n=0; while pidof qmlscene >/dev/null 2>&1 && [ "$n" -lt 10 ]; do sleep 1; n=$((n + 1)); done;
           rm -f /userdata/system/SogouE1 /oem/SogouLunch.sh /tmp/e1-discovery.enabled /tmp/e1discovery.pid;
           sync'

if [ "$PURGE" = "1" ]; then
    echo "== deleting app files and token"
    $ADB shell 'rm -rf /mnt/sdcard/e1-linux/discovery /userdata/e1discovery/token'
else
    echo "== keeping app files under /mnt/sdcard/e1-linux/discovery and the token"
fi

echo "== removing the boot advertiser hook"
# killall above already stopped the advertiser; drop its auto_reboot.sh line
# (kept in its own file) and the script.
$ADB shell 'grep -v "advertise-boot.sh" /userdata/cfg/rockchip_test/auto_reboot.sh > /tmp/auto_reboot.new 2>/dev/null &&
            mv /tmp/auto_reboot.new /userdata/cfg/rockchip_test/auto_reboot.sh;
            rm -f /userdata/e1discovery/advertise-boot.sh /tmp/e1discovery-advertise.pid'

echo "== restarting the stock UI"
$ADB shell 'killall SogouE1 2>/dev/null || true'

cat <<EOF

Removed the e1ctl discovery overrides. The stock recorder UI is restarting.
No previous e1-hello override is restored automatically. If install.sh backed
one up, it is still available under:

  $ROOT/backup-*/

Restore one manually if needed:
  adb push $ROOT/backup-<timestamp>/SogouE1 /userdata/system/SogouE1
  adb push $ROOT/backup-<timestamp>/SogouLunch.sh /oem/SogouLunch.sh
  adb shell 'chmod 755 /userdata/system/SogouE1 /oem/SogouLunch.sh; killall SogouE1'
EOF
