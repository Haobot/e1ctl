// Unit tests for Model.js — run with `node --test omarchy/taweili.e1ctl/tests/`.
const test = require("node:test")
const assert = require("node:assert/strict")
const Model = require("../Model.js")

const STATUS_OK = {
  device: {
    serial: "1-8", sn: "E1SN0001", model: "RK3308 E1", clock: "synced",
    battery: 87, charging: true, freeBytes: 1234567890, firmware: "1.0.0",
    ssid: "Home", bssid: "aa:bb:cc:dd:ee:ff", lastSeen: "2026-11-29T10:00:00Z",
  },
  programs: { clock: "current", clockRunning: true, uploader: "missing",
              uploaderRunning: false, uploaderVersion: "", hook: "current" },
  recordingCount: 2,
  lastSync: "2026-11-29T09:00:00Z",
}

test("stateOf maps the transport and the pen state", () => {
  assert.equal(Model.stateOf(STATUS_OK, [], "starting"), "starting")
  assert.equal(Model.stateOf(null, [], "offline"), "offline")
  assert.equal(Model.stateOf(null, [], "no-device"), "no-device")
  assert.equal(Model.stateOf(null, [], "ok"), "no-device")
  assert.equal(Model.stateOf(STATUS_OK, [], "ok"), "ready")
  assert.equal(Model.stateOf(STATUS_OK, [{ State: "running" }], "ok"), "syncing")
  assert.equal(Model.stateOf(STATUS_OK, [{ State: "done" }], "ok"), "ready")
})

test("attentionReasons flags clock, programs, free space and a failed job", () => {
  assert.deepEqual(Model.attentionReasons(STATUS_OK, null), [])

  const clock = JSON.parse(JSON.stringify(STATUS_OK))
  clock.device.clock = "estimated"
  assert.deepEqual(Model.attentionReasons(clock, null), ["clock"])

  const programs = JSON.parse(JSON.stringify(STATUS_OK))
  programs.programs.clock = "outdated"
  assert.deepEqual(Model.attentionReasons(programs, null), ["programs"])

  const free = JSON.parse(JSON.stringify(STATUS_OK))
  free.device.freeBytes = 500 * 1000 * 1000
  assert.deepEqual(Model.attentionReasons(free, null), ["freeSpace"])

  assert.deepEqual(Model.attentionReasons(STATUS_OK, { State: "failed" }), ["lastJobFailed"])
  assert.deepEqual(Model.attentionReasons(STATUS_OK, { State: "done" }), [])

  const all = JSON.parse(JSON.stringify(STATUS_OK))
  all.device.clock = "unknown"
  all.device.freeBytes = 1
  all.programs.hook = "outdated"
  assert.deepEqual(Model.attentionReasons(all, { State: "failed" }),
    ["clock", "programs", "freeSpace", "lastJobFailed"])
})

test("lastJobOf picks the most recent job regardless of order", () => {
  const older = { ID: "a", State: "done", Created: "2026-11-29T08:00:00Z" }
  const newer = { ID: "b", State: "failed", Created: "2026-11-29T09:00:00Z" }
  assert.equal(Model.lastJobOf([older, newer]).ID, "b")
  assert.equal(Model.lastJobOf([newer, older]).ID, "b")
  assert.equal(Model.lastJobOf([]), null)
})

test("formatDuration renders m:ss and h:mm:ss", () => {
  assert.equal(Model.formatDuration(0), "0:00")
  assert.equal(Model.formatDuration(5), "0:05")
  assert.equal(Model.formatDuration(65), "1:05")
  assert.equal(Model.formatDuration(3723), "1:02:03")
  assert.equal(Model.formatDuration(-4), "0:00")
  assert.equal(Model.formatDuration(NaN), "0:00")
})

test("formatBytes uses binary units", () => {
  assert.equal(Model.formatBytes(0), "0 B")
  assert.equal(Model.formatBytes(512), "512 B")
  assert.equal(Model.formatBytes(2048), "2.0 KB")
  assert.equal(Model.formatBytes(5 * 1024 * 1024), "5.0 MB")
  assert.equal(Model.formatBytes(1234567890), "1.1 GB")
  assert.equal(Model.formatBytes(null), "--")
})

test("programLabel, stateColor and clockLabel return i18n keys and tones", () => {
  assert.equal(Model.programLabel("current"), "program.current")
  assert.equal(Model.programLabel("outdated"), "program.outdated")
  assert.equal(Model.programLabel("missing"), "program.missing")
  assert.equal(Model.programLabel("weird"), "program.unknown")
  assert.equal(Model.stateColor("current"), "accent")
  assert.equal(Model.stateColor("outdated"), "urgent")
  assert.equal(Model.stateColor("missing"), "muted")
  assert.equal(Model.clockLabel("rtc_ok"), "clock.rtc_ok")
  assert.equal(Model.clockLabel("nope"), "clock.unknown")
})

test("filterRecordings matches title/path and filters by state", () => {
  const rows = [
    { title: "周会", wavPath: "/a.wav", localPath: "", state: "copied" },
    { title: "Buy milk", wavPath: "/b.wav", localPath: "/home/x/b.wav", state: "on-pen" },
    { title: "<img src=x>", wavPath: "/c.wav", localPath: "", state: "recording" },
  ]
  assert.equal(Model.filterRecordings(rows, { query: "", state: "all" }).length, 3)
  assert.equal(Model.filterRecordings(rows, { query: "milk", state: "all" }).length, 1)
  assert.equal(Model.filterRecordings(rows, { query: "/a.wav", state: "all" }).length, 1)
  assert.equal(Model.filterRecordings(rows, { query: "", state: "copied" }).length, 1)
  assert.equal(Model.filterRecordings(rows, { query: "", state: "failed" }).length, 0)
  assert.equal(Model.filterRecordings(rows, { query: "<img", state: "all" }).length, 1)
})

test("sortRecordings orders newest first and tolerates bad dates", () => {
  const rows = [
    { title: "old", created: "2026-11-01T10:00:00Z" },
    { title: "new", created: "2026-11-29T10:00:00Z" },
    { title: "bad", created: "not a date" },
  ]
  const sorted = Model.sortRecordings(rows)
  assert.deepEqual(sorted.map((r) => r.title), ["new", "old", "bad"])
})

test("oneLine and truncate neutralise markup-shaped input and cap length", () => {
  const markup = '<img src="https://example.invalid/tracker">'
  // Passed through unchanged: the QML layer renders it as Text.PlainText.
  assert.equal(Model.oneLine(markup), markup)
  assert.equal(Model.oneLine("a\nb\t c"), "a b c")
  assert.equal(Model.oneLine("abcdef", 4), "abc…")
  assert.equal(Model.clipString("abcdef", 3), "ab…")
})

test("summaryParts and summaryText describe a sync", () => {
  const parts = Model.summaryParts({ copied: 2, skipped: ["a", "b"], failed: [], tooShort: 1 })
  assert.equal(parts.copied, 2)
  assert.equal(parts.skipped, 2)
  assert.equal(parts.failed, 0)
  assert.equal(parts.tooShort, 1)
  assert.equal(Model.summaryText({ copied: 3, skipped: ["x"] }), "copied 3, skipped 1")
  assert.equal(Model.summaryText({}), "nothing to do")
})

test("validateSerial accepts adb serials and rejects everything else", () => {
  assert.equal(Model.validateSerial("1-8"), true)
  assert.equal(Model.validateSerial("E1SN0001"), true)
  assert.equal(Model.validateSerial("192.168.1.10:5555"), true)
  assert.equal(Model.validateSerial(""), false)
  assert.equal(Model.validateSerial("a b"), false)
  assert.equal(Model.validateSerial("a;b"), false)
  assert.equal(Model.validateSerial("../../etc"), false)
})

test("penTransportKey, reachablePens and selectPen", () => {
  const pens = [
    { serial: "a", sn: "SN1", name: "pen-a", transport: "network", reachable: true },
    { serial: "b", sn: "SN2", name: "pen-b", transport: "usb", reachable: false },
    { serial: "c", sn: "SN3", name: "pen-c", transport: "network", reachable: true },
  ]
  assert.equal(Model.penTransportKey(pens[0]), "pen.transport.network")
  assert.equal(Model.penTransportKey(pens[1]), "pen.transport.usb")
  assert.equal(Model.penTransportKey({}), "pen.transport.unknown")
  assert.deepEqual(Model.reachablePens(pens).map((p) => p.serial), ["a", "c"])
  assert.equal(Model.selectPen(pens, "SN3").serial, "c")
  assert.equal(Model.selectPen(pens, "SN2").serial, "a") // preferred unreachable
  assert.equal(Model.selectPen(pens, "").serial, "a")
  assert.equal(Model.selectPen(pens, "nope").serial, "a")
  assert.equal(Model.selectPen([{ serial: "x", reachable: false }], ""), null)
})

test("jobsForDevice keeps only the selected pen's jobs", () => {
  const jobs = [
    { ID: "1", device: "a", State: "done" },
    { ID: "2", device: "b", State: "running" },
    { ID: "3", device: "a", State: "done" },
    { ID: "4", State: "done" },
  ]
  assert.deepEqual(Model.jobsForDevice(jobs, "a").map((j) => j.ID), ["1", "3"])
  assert.equal(Model.jobsForDevice(jobs, "").length, 4)
  assert.deepEqual(Model.jobsForDevice(null, "a"), [])
})

test("aggregateState returns the worst state", () => {
  assert.equal(Model.aggregateState(["ready", "syncing"]), "syncing")
  assert.equal(Model.aggregateState(["offline", "ready"]), "ready")
  assert.equal(Model.aggregateState(["attention", "syncing"]), "attention")
  assert.equal(Model.aggregateState([]), "")
})

test("an unreachable selected pen is an attention reason", () => {
  assert.deepEqual(Model.attentionReasons(STATUS_OK, null, { reachable: true }), [])
  assert.deepEqual(Model.attentionReasons(STATUS_OK, null, { reachable: false }), ["unreachable"])
  assert.equal(Model.stateOf(STATUS_OK, [], "ok", { reachable: true }), "ready")
  assert.equal(Model.stateOf(STATUS_OK, [], "ok", { reachable: false }), "attention")
})

test("batteryText and relativeTime", () => {
  assert.equal(Model.batteryText({ battery: 87 }), "87%")
  assert.equal(Model.batteryText({ battery: null }), "--")
  assert.equal(Model.relativeTime("not a date"), "--")
  assert.equal(Model.relativeTime(new Date().toISOString()), "just now")
})

test("coverHue is deterministic and in range", () => {
  var a = Model.coverHue("周会")
  var b = Model.coverHue("周会")
  assert.equal(a, b)
  assert.ok(a >= 0 && a < 360)
  assert.notEqual(Model.coverHue("周会"), Model.coverHue("备忘"))
})

test("waveform returns bars and maps marks to spikes", () => {
  var w = Model.waveform("周会", [10, 50], 100, 20)
  assert.equal(w.bars.length, 20)
  for (const v of w.bars) assert.ok(v >= 0 && v <= 1)
  // 10 s and 50 s into a 100 s recording land on bars 2 and 10.
  assert.ok(w.spikes.indexOf(2) >= 0)
  assert.ok(w.spikes.indexOf(10) >= 0)
  assert.equal(Model.waveform("x", [], 0, 20).spikes.length, 0)
})

test("groupByDay sorts newest first and flags today/yesterday", () => {
  const now = new Date()
  const today = new Date(now.getTime() - 3600 * 1000).toISOString()
  const yesterday = new Date(now.getTime() - 90000 * 1000).toISOString()
  const rows = [
    { title: "old", created: "2026-11-01T10:00:00Z", durationSec: 1 },
    { title: "y", created: yesterday, durationSec: 2 },
    { title: "t", created: today, durationSec: 3 },
  ]
  const groups = Model.groupByDay(rows)
  assert.equal(groups[0].isToday, true)
  assert.equal(groups[0].rows[0].title, "t")
  assert.equal(groups[1].isYesterday, true)
  assert.equal(groups[2].rows[0].title, "old")
})

test("countByState, totalDuration, durationParts and stateDot", () => {
  const rows = [
    { state: "copied", durationSec: 60 },
    { state: "copied", durationSec: 30 },
    { state: "recording", durationSec: 0 },
    { state: "failed", durationSec: 5 },
  ]
  assert.deepEqual(Model.countByState(rows), {
    all: 4, copied: 2, "on-pen": 0, recording: 1, "too-short": 0, failed: 1,
  })
  assert.equal(Model.totalDuration(rows), 95)
  assert.deepEqual(Model.durationParts(3723), { hours: 1, minutes: 2, seconds: 3, total: 3723 })
  assert.equal(Model.stateDot("copied"), "ok")
  assert.equal(Model.stateDot("recording"), "live")
  assert.equal(Model.stateDot("failed"), "bad")
  assert.equal(Model.stateDot("too-short"), "warn")
  assert.equal(Model.stateDot("on-pen"), "muted")
})
