#!/bin/sh
# Sourced from /userdata/cfg/rockchip_test/auto_reboot.sh at boot (note 05 §3).
# Kept in its own file so e1ctl's program install, which overwrites
# auto_reboot.sh, does not lose it.
#
# The advertiser publishes _e1pen._tcp and switches adbd to TCP 5555. That
# unmounts the USB adb function, so a pen that advertises at boot is reachable
# over the network but not over USB until the next reboot. Install this only on
# a pen you want discovered over Wi-Fi.
BASE=/mnt/sdcard/e1-linux/discovery
if [ -x "$BASE/discover-arm64" ]; then
    start-stop-daemon --start --quiet --background --make-pidfile \
        --pidfile /tmp/e1discovery-advertise.pid \
        --exec "$BASE/discover-arm64" -- advertise >/dev/null 2>&1 || true
fi
