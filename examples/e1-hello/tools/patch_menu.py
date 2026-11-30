#!/usr/bin/env python3
"""Add one entry to the stock SogouE1 home grid and a POST handler for it.

The vendor UI stores its menu QML as one zlib-compressed resource inside
/usr/bin/SogouE1. This script inserts a ListElement (with a fresh funcId) and a
switch case that POSTs http://127.0.0.1:<port>/<funcId>, then writes a patched
binary suitable for /userdata/system/SogouE1.

Only this firmware build is supported; the stock SHA-256 is checked first.
Comment-only lines are dropped to make room in the fixed-size slot, matching
the technique used by the AutoAction/sougou_e1 project.
"""
import argparse
import hashlib
import re
import sys
import zlib

SLOT_OFFSET = 4912517
STOCK_SHA256 = "d21daad748015a655560fa13779e8d70442ba80c0b5b37f8c0d6b824ce332800"


def fail(message: str) -> None:
    print(f"patch_menu: {message}", file=sys.stderr)
    sys.exit(1)


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("original", help="pulled copy of /usr/bin/SogouE1")
    ap.add_argument("output", help="patched binary to write")
    ap.add_argument("--title", default="Hello e1ctl")
    ap.add_argument("--icon", default="file:///mnt/sdcard/e1-linux/hello/icon.png")
    ap.add_argument("--func-id", type=int, default=8)
    ap.add_argument("--port", type=int, default=8767)
    args = ap.parse_args()

    data = bytearray(open(args.original, "rb").read())
    digest = hashlib.sha256(data).hexdigest()
    if digest != STOCK_SHA256:
        fail(f"unexpected stock hash {digest}; this patcher is version-pinned")

    p = SLOT_OFFSET
    size = int.from_bytes(data[p - 8:p - 4], "big")
    try:
        source = zlib.decompress(bytes(data[p:p + size - 4])).decode("utf-8")
    except zlib.error as exc:
        fail(f"cannot decompress menu resource: {exc}")

    stripped = re.sub(r"(?m)^[ \t]*//[^\n]*", "", source)
    # Leading whitespace is insignificant in QML and costs real bytes in the
    # fixed-size compressed slot; the upstream mod does the same.
    stripped = re.sub(r"(?m)^[ \t]+", "", stripped)

    entry = (
        "ListElement {\n"
        f'icon: "{args.icon}"\n'
        f'title: qsTr("{args.title}")\n'
        f"funcId: {args.func_id}\n"
        "}\n\n"
    )
    before, marker, after = stripped.partition("AppConfirmPopup {")
    if not marker:
        fail("menu list terminator not found; layout changed?")
    end = before.rfind("}")
    if end < 0:
        fail("menu list closing brace not found")
    qml = before[:end] + entry + before[end:] + marker + after

    handler = (
        f"case {args.func_id}:\n"
        "var request = new XMLHttpRequest();\n"
        f'request.open("POST", "http://127.0.0.1:{args.port}/" + funcId);\n'
        'request.setRequestHeader("X-E1-App", "1");\n'
        "request.send();\n"
        "break;\n"
    )
    idx = qml.find("case 1:")
    if idx < 0:
        fail("pushPage switch not found; layout changed?")
    qml = qml[:idx] + handler + qml[idx:]

    raw = qml.encode("utf-8")
    compressed = zlib.compress(raw, 9)
    if len(compressed) > size - 4:
        fail(f"patched menu does not fit the slot: {len(compressed)} > {size - 4} bytes")

    out = bytearray(data)
    out[p - 4:p] = len(raw).to_bytes(4, "big")
    out[p:p + size - 4] = compressed.ljust(size - 4, b"\0")
    with open(args.output, "wb") as fh:
        fh.write(out)

    check = zlib.decompress(bytes(out[p:p + size - 4])).decode("utf-8")
    if args.title not in check or f"case {args.func_id}:" not in check:
        fail("self-check failed on the written file")

    print(f"stock   {digest}")
    print(f"patched {hashlib.sha256(out).hexdigest()}")
    print(f"source  {len(source)} -> {len(raw)} bytes; compressed {len(compressed)}/{size - 4}")


if __name__ == "__main__":
    main()
