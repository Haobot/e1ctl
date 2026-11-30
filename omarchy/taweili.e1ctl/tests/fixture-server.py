#!/usr/bin/env python3
# Canned e1ctl HTTP API for exercising the plugin without a pen.
#
#   python3 tests/fixture-server.py --port 8788 --scenario ok
#   python3 tests/fixture-server.py --port 8788 --scenario no-device
#
# `no-device` answers /v1/status and /v1/recordings with 502, exactly like
# e1ctl when the service is up but no pen is attached. Not starting the server
# at all is the `offline` scenario (connection refused).

import argparse
import json
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

DEVICE = {
    "serial": "1-8",
    "sn": "E1SN0001",
    "model": "RK3308 E1",
    "clock": "synced",
    "battery": 87,
    "charging": True,
    "freeBytes": 1234567890,
    "firmware": "1.0.0",
    "ssid": "Home",
    "bssid": "aa:bb:cc:dd:ee:ff",
    "uploaderInstalled": True,
    "uploaderRunning": False,
    "lastSeen": "2026-11-29T10:00:00Z",
}

PROGRAMS = {
    "clock": "current",
    "clockRunning": True,
    "uploader": "missing",
    "uploaderRunning": False,
    "uploaderVersion": "",
    "hook": "current",
}

STATUS = {
    "device": DEVICE,
    "programs": PROGRAMS,
    "recordingCount": 2,
    "lastSync": "2026-11-29T09:00:00Z",
}

PENS = [
    {"serial": "1-8", "sn": "E1SN0001", "name": "desk", "model": "RK3308 E1",
     "transport": "usb", "addr": "1-8", "reachable": True,
     "lastSeen": "2026-11-29T10:00:00Z"},
    {"serial": "192.0.2.10:5555", "sn": "E1SN0002", "name": "couch", "model": "RK3308 E1",
     "transport": "network", "addr": "192.0.2.10:5555", "reachable": False,
     "lastSeen": "2026-11-29T09:50:00Z"},
]

RECORDINGS = [
    {
        "recordId": 12,
        "id": "e1:E1SN0001:/mnt/sdcard/a.wav",
        "type": "会议",
        "title": "周会",
        "created": "2026-11-29T10:00:00+08:00",
        "durationSec": 123,
        "marks": [10, 20],
        "wavPath": "/mnt/sdcard/a.wav",
        "mp3Path": "/mnt/sdcard/a_denoise.mp3",
        "bssids": [],
        "timeUncertain": False,
        "state": "copied",
        "localPath": "/home/david/Music/E1录音/搜狗E1/2026-11/a.wav",
    },
    {
        "recordId": 13,
        "id": "e1:E1SN0001:/mnt/sdcard/b.wav",
        "type": "备忘",
        # Markup-shaped title: the plugin must pass it through for the QML
        # layer to render as plain text, never as rich text.
        "title": '<img src="https://example.invalid/tracker">',
        "created": "2026-11-29T11:00:00+08:00",
        "durationSec": 0,
        "marks": [],
        "wavPath": "/mnt/sdcard/b.wav",
        "mp3Path": "",
        "bssids": [],
        "timeUncertain": False,
        "state": "recording",
        "localPath": "",
    },
]

JOBS = [
    {
        "ID": "sync-1",
        "State": "done",
        "Error": "",
        "Created": "2026-11-29T09:00:00Z",
        "Updated": "2026-11-29T09:00:05Z",
        "Finished": "2026-11-29T09:00:05Z",
    }
]

SUMMARY = {
    "added": 0,
    "copied": 2,
    "skipped": ["/mnt/sdcard/old.wav"],
    "failed": [],
    "before": 1,
    "stillRecording": 1,
    "tooShort": 0,
    "plan": [],
}


def make_handler(scenario):
    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def _send(self, code, payload):
            body = json.dumps(payload).encode()
            self.send_response(code)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def _no_device(self):
            self._send(502, {"error": "no E1 recorder found over adb: adb lists no device"})

        def do_GET(self):
            path = self.path.split("?", 1)[0]
            if path == "/healthz":
                self._send(200, {"ok": True, "version": "0.1.0", "time": "2026-11-29T10:00:00Z"})
                return
            if scenario == "no-device" and path in ("/v1/status", "/v1/recordings", "/v1/programs"):
                self._no_device()
                return
            if path == "/v1/devices":
                self._send(200, [DEVICE])
            elif path == "/v1/status":
                self._send(200, STATUS)
            elif path == "/v1/recordings":
                self._send(200, RECORDINGS)
            elif path == "/v1/programs":
                self._send(200, PROGRAMS)
            elif path == "/v1/jobs":
                self._send(200, JOBS)
            elif path == "/v1/pens":
                self._send(200, PENS)
            elif path.startswith("/v1/pens/"):
                self._send(200, PENS[0])
            elif path.startswith("/v1/jobs/"):
                self._send(200, JOBS[0])
            elif path == "/v1/events":
                self._events()
            else:
                self._send(404, {"error": "not found"})

        def do_POST(self):
            path = self.path.split("?", 1)[0]
            length = int(self.headers.get("Content-Length") or 0)
            if length:
                self.rfile.read(length)
            if path == "/v1/sync":
                self._send(202, {"job": "sync-1", "state": "running"})
            elif path.startswith("/v1/pens/") and path.endswith("/connect"):
                self._send(200, {"result": "connected"})
            elif path.startswith("/v1/programs/"):
                self._send(200, {"result": "ok"})
            else:
                self._send(404, {"error": "not found"})

        def do_DELETE(self):
            self._send(200, {"result": "ok"})

        def _events(self):
            self.send_response(200)
            self.send_header("Content-Type", "text/event-stream")
            self.send_header("Cache-Control", "no-cache")
            self.end_headers()
            events = [
                {"time": "2026-11-29T10:00:01Z", "kind": "copying", "device": "1-8",
                 "fields": {"file": "a.wav", "done": 1, "total": 2}},
                {"time": "2026-11-29T10:00:02Z", "kind": "done", "device": "1-8",
                 "fields": {"summary": SUMMARY}},
            ]
            try:
                for event in events:
                    self.wfile.write(("data: " + json.dumps(event) + "\n\n").encode())
                    self.wfile.flush()
                    time.sleep(0.05)
                for _ in range(10):
                    self.wfile.write(b": keepalive\n\n")
                    self.wfile.flush()
                    time.sleep(0.1)
            except (BrokenPipeError, ConnectionResetError):
                pass

    return Handler


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--port", type=int, default=8788)
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--scenario", choices=["ok", "no-device"], default="ok")
    args = parser.parse_args()
    server = ThreadingHTTPServer((args.host, args.port), make_handler(args.scenario))
    print(f"fixture e1ctl API on http://{args.host}:{args.port} (scenario={args.scenario})", flush=True)
    server.serve_forever()


if __name__ == "__main__":
    main()
