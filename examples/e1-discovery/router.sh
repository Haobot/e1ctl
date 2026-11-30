#!/bin/sh
# Installed as /oem/SogouLunch.sh. SogouLunchProbe.sh executes this instead of
# the stock launcher on every respawn.
BASE=/mnt/sdcard/e1-linux/discovery

if [ -f /tmp/e1-discovery.enabled ] && [ -f "$BASE/launch.sh" ]; then
    exec /bin/sh "$BASE/launch.sh"
fi

# Keep the loopback discovery backend alive across launcher respawns.
if ! pidof discover-arm64 >/dev/null 2>&1; then
    start-stop-daemon --start --quiet --background --make-pidfile \
        --pidfile /tmp/e1discovery.pid --exec "$BASE/discover-arm64" -- serve \
        >/dev/null 2>&1 || true
fi

exec /usr/bin/SogouLunch.sh
