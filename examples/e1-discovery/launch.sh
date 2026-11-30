#!/bin/sh
# Started by the router when the menu entry is tapped. Consumes the trigger
# marker, owns the framebuffer, runs the discovery page, then hands control
# back to the recorder UI.
BASE=/mnt/sdcard/e1-linux/discovery

rm -f /tmp/e1-discovery.enabled

# Mirror the stock Qt environment; without QT_QPA_FB_DRM the linuxfb plugin
# fails to mmap /dev/fb0 on this board.
export QT_QPA_FB_DRM=1
export QT_QPA_PLATFORM=linuxfb:fb=/dev/fb0:size=320x320:mmSize=320x320:offset=0x0:tty=/dev/ttyS4
export QT_LINUXFB_DRM_LOGO=/etc/sogou/boot.bmp
export QT_QPA_EVDEV_TOUCHSCREEN_PARAMETERS=/dev/input/event0:rotate=0
export QT_QPA_EVDEV_KEYBOARD_PARAMETERS=/dev/input/event3:/dev/input/event1
export QT_QPA_FONTDIR=/usr/share/fonts
export QT_QPA_PLATFORM_PLUGIN_PATH=/usr/lib/qt/plugins
export QMLSCENE_DEVICE=softwarecontext

# The killed UI must really be gone before we take the framebuffer.
n=0
while pidof SogouE1 >/dev/null 2>&1 && [ "$n" -lt 20 ]; do
    sleep 1
    n=$((n + 1))
done
sleep 1

/usr/bin/qmlscene "$BASE/Hosts.qml" >>"$BASE/discovery.log" 2>&1
rm -f /tmp/e1-discovery.enabled

exec /usr/bin/SogouLunch.sh
