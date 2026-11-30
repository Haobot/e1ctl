// Unit tests for Api.js — run with `node --test omarchy/taweili.e1ctl/tests/`.
const test = require("node:test")
const assert = require("node:assert/strict")
const Api = require("../Api.js")

const SETTINGS = { server: "http://127.0.0.1:8787", device: "" }

test("validateSerial gates the only value that reaches a URL", () => {
  assert.equal(Api.validateSerial("1-8"), true)
  assert.equal(Api.validateSerial("192.168.1.10:5555"), true)
  assert.equal(Api.validateSerial(""), false)
  assert.equal(Api.validateSerial("a b"), false)
  assert.equal(Api.validateSerial("a&b"), false)
  assert.equal(Api.validateSerial("x".repeat(65)), false)
})

test("curlBase is loopback-safe and always bounded", () => {
  assert.deepEqual(Api.curlBase(SETTINGS, 6), [
    "curl", "-sS", "--noproxy", "*", "--max-time", "6", "-w", "\n%{http_code}",
  ])
  assert.deepEqual(Api.curlBase(SETTINGS, 0).slice(4, 6), ["--max-time", "6"])
})

test("get/post/del build argv arrays with the full URL", () => {
  assert.deepEqual(Api.get(SETTINGS, "/v1/status", 6), [
    "curl", "-sS", "--noproxy", "*", "--max-time", "6", "-w", "\n%{http_code}",
    "http://127.0.0.1:8787/v1/status",
  ])
  const posted = Api.post(SETTINGS, "/v1/sync", { min_duration_sec: 10 }, 10)
  assert.equal(posted[8], "-X")
  assert.equal(posted[9], "POST")
  assert.equal(posted[10], "-H")
  assert.equal(posted[11], "Content-Type: application/json")
  assert.equal(posted[12], "-d")
  assert.equal(posted[13], '{"min_duration_sec":10}')
  assert.equal(posted[14], "http://127.0.0.1:8787/v1/sync")
  const deleted = Api.del(SETTINGS, "/v1/programs/hook", 30)
  assert.equal(deleted[8], "-X")
  assert.equal(deleted[9], "DELETE")
})

test("paths carry a validated device serial", () => {
  assert.equal(Api.statusPath(SETTINGS), "/v1/status")
  assert.equal(Api.statusPath({ server: "http://x", device: "1-8" }), "/v1/status?device=1-8")
  assert.equal(Api.statusPath({ server: "http://x", device: "a b" }), "/v1/status")
  assert.equal(Api.recordingsPath({ server: "http://x", device: "1-8" }, { since: "2026-11-01T00:00:00Z", limit: 50 }),
    "/v1/recordings?device=1-8&since=2026-11-01T00%3A00%3A00Z&limit=50")
  assert.equal(Api.programsPath(SETTINGS), "/v1/programs")
  assert.equal(Api.jobPath(SETTINGS, "sync-1"), "/v1/jobs/sync-1")
  assert.equal(Api.pensPath(SETTINGS), "/v1/pens")
  assert.equal(Api.penPath(SETTINGS, "192.0.2.10:5555"), "/v1/pens/192.0.2.10%3A5555")
  assert.equal(Api.penConnectPath(SETTINGS, "SN1"), "/v1/pens/SN1/connect")
})

test("splitResponse separates the body from the trailing status code", () => {
  assert.deepEqual(Api.splitResponse('{"a":1}\n200'), { code: 200, body: '{"a":1}' })
  assert.deepEqual(Api.splitResponse('{"error":"x"}\n502'), { code: 502, body: '{"error":"x"}' })
  assert.deepEqual(Api.splitResponse('{"a":1}'), { code: 0, body: '{"a":1}' })
  assert.deepEqual(Api.splitResponse(""), { code: 0, body: "" })
  assert.deepEqual(Api.splitResponse("not json\n99"), { code: 0, body: "not json\n99" })
})

test("parseJson never throws", () => {
  assert.deepEqual(Api.parseJson('{"a":1}'), { a: 1 })
  assert.equal(Api.parseJson("not json"), null)
  assert.equal(Api.parseJson(""), null)
  assert.equal(Api.parseJson("null"), null)
  assert.equal(Api.parseJson(undefined), null)
})

test("parseError reads e1ctl's error envelope", () => {
  assert.equal(Api.parseError('{"error":"no pen"}'), "no pen")
  assert.equal(Api.parseError("{}"), "")
  assert.equal(Api.parseError("garbage"), "")
})

test("parsePens tolerates malformed bodies and coerces fields", () => {
  const body = JSON.stringify([
    { serial: "192.0.2.10:5555", sn: "SN1", name: "pen-1", model: "E1",
      transport: "network", addr: "192.0.2.10:5555", reachable: true, lastSeen: "2026-11-30T10:00:00Z" },
    { serial: "usb-1", reachable: "yes" },
    null,
    "junk",
  ])
  const pens = Api.parsePens(body)
  assert.equal(pens.length, 2)
  assert.equal(pens[0].sn, "SN1")
  assert.equal(pens[0].transport, "network")
  assert.equal(pens[0].reachable, true)
  assert.equal(pens[1].name, "usb-1")
  assert.equal(pens[1].reachable, true)
  assert.deepEqual(Api.parsePens("not json"), [])
  assert.deepEqual(Api.parsePens("{}"), [])
  assert.deepEqual(Api.parsePens(undefined), [])
})

test("parseEventLine accepts data lines and ignores keepalives", () => {
  assert.deepEqual(Api.parseEventLine('data: {"kind":"copying"}'), { kind: "copying" })
  assert.equal(Api.parseEventLine(": keepalive"), null)
  assert.equal(Api.parseEventLine("data:"), null)
  assert.equal(Api.parseEventLine(""), null)
})
