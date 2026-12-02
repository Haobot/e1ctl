#!/bin/sh
# Install e1ctl and e1gui.  Usage: ./install.sh [prefix]   (default ~/.local)
#
# Installs both programs and the e1gui desktop entry under $prefix. The systemd
# user unit and the udev rule are left in place with instructions; the rule
# needs root.
set -eu
prefix="${1:-$HOME/.local}"
here="$(cd "$(dirname "$0")" && pwd)"

install -Dm755 "$here/bin/e1ctl" "$prefix/bin/e1ctl"
install -Dm755 "$here/bin/e1gui" "$prefix/bin/e1gui"
install -Dm644 "$here/share/applications/e1gui.desktop" \
  "$prefix/share/applications/e1gui.desktop"

command -v update-desktop-database >/dev/null 2>&1 &&
  update-desktop-database "$prefix/share/applications" || true

echo "installed e1ctl and e1gui to $prefix"
echo "if they are not found, add $prefix/bin to PATH"
echo
echo "optional: the systemd user unit is at $here/lib/systemd/user/e1ctl.service"
echo "optional: the udev rule is at $here/udev/rules.d/99-e1-adb.rules (needs root)"
