# SPDX-License-Identifier: MIT
# Copyright (C) 2026 seabird000 — from github.com/seabird000/yinloo (MIT).
# e1ctl as a whole is GPL-3.0-or-later; this file keeps its MIT terms.

# Boot hook, sourced in background by /etc/init.d/S98_lunch_init on every boot.
# The file name is fixed by the vendor script. It only starts our helpers and never reboots.
if [ -f /userdata/e1sync/e1sync.sh ]; then
  /bin/sh /userdata/e1sync/e1sync.sh </dev/null >/dev/null 2>&1 &
fi
# WiFi uploader (installed from the Mac app; delete /userdata/e1wifi to remove)
if [ -x /userdata/e1wifi/e1wifi ]; then
  /userdata/e1wifi/e1wifi </dev/null >/dev/null 2>&1 &
fi
# BLE ATVV daemon: the pen advertises as a voice remote so VoiceStickPlus pairs
# it (delete /userdata/e1atvv to remove)
if [ -x /userdata/e1atvv/e1atvv ]; then
  /userdata/e1atvv/e1atvv </dev/null >>/userdata/e1atvv/e1atvv.log 2>&1 &
fi
