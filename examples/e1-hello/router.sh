#!/bin/sh
# Installed as /oem/SogouLunch.sh. SogouLunchProbe.sh executes this instead of
# the stock launcher on every respawn.
BASE=/mnt/sdcard/e1-linux/hello

if [ -f /tmp/e1-hello.enabled ] && [ -f "$BASE/launch.sh" ]; then
    exec /bin/sh "$BASE/launch.sh"
fi

# Keep the trigger daemon alive across launcher respawns.
if ! pidof entry-arm64 >/dev/null 2>&1; then
    start-stop-daemon --start --quiet --background --make-pidfile \
        --pidfile /tmp/hello-entry.pid --exec "$BASE/entry-arm64" >/dev/null 2>&1 || true
fi

exec /usr/bin/SogouLunch.sh
