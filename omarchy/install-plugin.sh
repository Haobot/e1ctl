#!/bin/bash
# Install the taweili.e1ctl Omarchy plugin from this checkout.
#
#   omarchy/install-plugin.sh              # install and add to the bar
#   omarchy/install-plugin.sh --no-layout  # install only
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SRC="$SCRIPT_DIR/taweili.e1ctl"
CONFIG_HOME="${XDG_CONFIG_HOME:-$HOME/.config}"
DEST="$CONFIG_HOME/omarchy/plugins/taweili.e1ctl"
SHELL_JSON="$CONFIG_HOME/omarchy/shell.json"
WITH_LAYOUT=1
if [ "${1:-}" = "--no-layout" ]; then
  WITH_LAYOUT=0
fi

[ -d "$SRC" ] || { echo "plugin source not found: $SRC" >&2; exit 1; }

rm -rf "$DEST"
mkdir -p "$(dirname "$DEST")"
cp -a "$SRC" "$DEST"
echo "installed $DEST"

if [ "$WITH_LAYOUT" = 1 ]; then
  if command -v jq >/dev/null 2>&1 && [ -f "$SHELL_JSON" ]; then
    cp "$SHELL_JSON" "$SHELL_JSON.bak.$(date +%s)"
    TMP="$(mktemp)"
    jq --arg id "taweili.e1ctl" '
      .bar.layout.right = ((.bar.layout.right // []) |
        if any(.[]; .id == $id) then . else . + [{id: $id}] end)
    ' "$SHELL_JSON" > "$TMP"
    mv "$TMP" "$SHELL_JSON"
    echo "added taweili.e1ctl to bar.layout.right in $SHELL_JSON"
  else
    echo "add {\"id\": \"taweili.e1ctl\"} to bar.layout.right in $SHELL_JSON" >&2
  fi
fi

echo "validate: omarchy plugin validate $DEST"
