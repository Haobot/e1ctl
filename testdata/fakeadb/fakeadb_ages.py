#!/usr/bin/env python3
"""Answer e1ctl's batched file-age probe from the fake device tree.

e1ctl emits: now=$(date +%s); m=$(date -r "<path>" +%s ...) && printf ...
so we parse the quoted, hex-escaped paths and print one line per readable
file: "<age>|<index>|<len(m)>". A missing file prints "0|i|0".
"""
import os
import re
import sys
import time

root = sys.argv[1]
cmd = sys.stdin.read()

paths = []
for raw in re.findall(r'date -r "((?:[^"\\]|\\.)*)"', cmd):
    # Decode the \xNN escapes e1ctl uses for non-safe bytes.
    paths.append(re.sub(r'\\x([0-9a-fA-F]{2})', lambda m: chr(int(m.group(1), 16)), raw))

now = int(time.time())
out = []
for i, p in enumerate(paths):
    full = os.path.join(root, p.lstrip("/"))
    try:
        m = int(os.stat(full).st_mtime)
    except OSError:
        out.append(f"0|{i}|0")
        continue
    age = max(0, now - m)
    out.append(f"{age}|{i}|1")
print("\n".join(out))
