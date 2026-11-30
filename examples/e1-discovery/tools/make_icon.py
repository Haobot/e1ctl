#!/usr/bin/env python3
"""Generate the e1-discovery menu icon without any image dependencies.

Writes a 96x96 RGB PNG: dark-blue background, white disc, blue glyph.
"""
import struct
import sys
import zlib

W = H = 96
BG = (0x1D, 0x2B, 0x53)
FG = (0xFF, 0xFF, 0xFF)


def main() -> None:
    out = sys.argv[1] if len(sys.argv) > 1 else "icon.png"
    px = bytearray()
    for y in range(H):
        for x in range(W):
            dx, dy = x - 47.5, y - 47.5
            r, g, b = BG
            if dx * dx + dy * dy <= 34 * 34:
                r, g, b = FG
                # Blue glyph inside the disc.
                in_left = 38 <= x <= 44 and 30 <= y <= 66
                in_right = 52 <= x <= 58 and 30 <= y <= 66
                in_bar = 38 <= x <= 58 and 44 <= y <= 52
                if in_left or in_right or in_bar:
                    r, g, b = BG
            px += bytes((r, g, b))

    raw = bytearray()
    for y in range(H):
        raw.append(0)
        raw += px[y * W * 3:(y + 1) * W * 3]

    def chunk(tag: bytes, data: bytes) -> bytes:
        body = tag + data
        return struct.pack(">I", len(data)) + body + struct.pack(">I", zlib.crc32(body) & 0xFFFFFFFF)

    png = b"\x89PNG\r\n\x1a\n"
    png += chunk(b"IHDR", struct.pack(">IIBBBBB", W, H, 8, 2, 0, 0, 0))
    png += chunk(b"IDAT", zlib.compress(bytes(raw), 9))
    png += chunk(b"IEND", b"")
    with open(out, "wb") as fh:
        fh.write(png)
    print(out, len(png), "bytes")


if __name__ == "__main__":
    main()
