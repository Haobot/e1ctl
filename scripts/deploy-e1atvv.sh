#!/bin/sh
# Deploy the pen-side e1atvv BLE daemon to the attached pen and restart it.
#
# This is the real-device loop for the daemon in pen/e1atvv: cross-compile it for
# linux/arm64, embed it in internal/assets, rebuild the host e1ctl, then install
# and restart the daemon on the pen over USB. The daemon is what streams the
# pen's microphone to a host (e.g. VoiceStickPlus) as an ATVV voice remote, so
# this is how audio or key changes are heard on hardware.
#
# Usage:
#   scripts/deploy-e1atvv.sh [GIT-REF]
#
#   (no ref)   build from the current working tree
#   GIT-REF    build from a clean export of that commit/tag instead, so a test
#              deploy is not polluted by other uncommitted work in the tree
#
# Afterwards hold the record key for >=300 ms to start a stream; on the host the
# clip lands in VoiceStickPlus's debug audio directory
# (~/Library/Application Support/VoiceStick/DebugAudio).
set -eu

ROOT=$(cd "$(dirname "$0")/.." && pwd)
REF=${1:-}

if ! command -v adb >/dev/null 2>&1; then
  echo "adb not found in PATH" >&2
  exit 1
fi

if [ -n "$REF" ]; then
  SRC=$(mktemp -d)
  trap 'rm -rf "$SRC"' EXIT
  echo "exporting $REF to a scratch tree"
  git -C "$ROOT" archive "$REF" | tar -x -C "$SRC"
else
  SRC=$ROOT
fi

echo "building the atvv daemon (linux/arm64) and e1ctl"
(cd "$SRC" && make pen-e1atvv && make check-e1atvv && make)

BIN=$SRC/e1ctl
echo "--- programs before ---"
"$BIN" programs list

echo "--- installing atvv ---"
"$BIN" programs install atvv

echo "--- programs after ---"
"$BIN" programs list

echo "--- pen daemon log (tail) ---"
adb shell 'tail -n 20 /userdata/e1atvv/e1atvv.log' 2>/dev/null || true
