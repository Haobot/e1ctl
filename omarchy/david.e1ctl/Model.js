// SPDX-License-Identifier: GPL-3.0-or-later
// e1ctl Omarchy plugin — pure helpers: state mapping, formatting, filters.
//
// No QML imports, so `node --test` can exercise every function. The QML side
// imports this file as a script (`import "Model.js" as Model`).
//
// Functions that produce user-visible words return i18n keys (for example
// `programLabel("outdated")` → "program.outdated") so the QML layer can run
// them through Commons.Translations; the tests assert the keys.

var STATE_STARTING = "starting"
var STATE_OFFLINE = "offline"
var STATE_NO_DEVICE = "no-device"
var STATE_READY = "ready"
var STATE_SYNCING = "syncing"
var STATE_ATTENTION = "attention"

var LOW_FREE_BYTES = 1000 * 1000 * 1000 // 1 GB, the design's attention threshold

function isObject(value) {
  return !!value && typeof value === "object"
}

function jobState(job) {
  return String((job && (job.State || job.state)) || "")
}

function isRunningJob(job) {
  return jobState(job) === "running"
}

// Newest first, defensively: the server already orders by created DESC.
function lastJobOf(jobs) {
  if (!Array.isArray(jobs) || jobs.length === 0) return null
  var best = null
  var bestTime = -Infinity
  for (var i = 0; i < jobs.length; i++) {
    var job = jobs[i]
    if (!isObject(job)) continue
    var t = Date.parse(String(job.Created || job.created || ""))
    if (!isFinite(t)) t = 0
    if (best === null || t >= bestTime) {
      best = job
      bestTime = t
    }
  }
  return best
}

function runningJob(jobs) {
  if (!Array.isArray(jobs)) return null
  for (var i = 0; i < jobs.length; i++) {
    if (isRunningJob(jobs[i])) return jobs[i]
  }
  return null
}

function deviceOf(status) {
  return isObject(status) && isObject(status.device) ? status.device : null
}

function programsOf(status) {
  return isObject(status) && isObject(status.programs) ? status.programs : null
}

// Why the bar should look worried: an estimated/unknown clock, an outdated
// pen-side program, under 1 GB free, or the most recent job having failed.
function attentionReasons(status, lastJob) {
  var reasons = []
  var dev = deviceOf(status)
  if (dev && (dev.clock === "estimated" || dev.clock === "unknown")) reasons.push("clock")
  var programs = programsOf(status)
  if (programs) {
    if (programs.clock === "outdated" || programs.uploader === "outdated" || programs.hook === "outdated")
      reasons.push("programs")
  }
  if (dev && typeof dev.freeBytes === "number" && dev.freeBytes < LOW_FREE_BYTES)
    reasons.push("freeSpace")
  if (lastJob && jobState(lastJob) === "failed") reasons.push("lastJobFailed")
  return reasons
}

// transport is the result of the status fetch: "starting", "offline"
// (connection refused/timeout), "no-device" (HTTP 502) or "ok".
function stateOf(status, jobs, transport) {
  var t = String(transport || "starting")
  if (t === "starting") return STATE_STARTING
  if (t === "offline") return STATE_OFFLINE
  if (t === "no-device" || !isObject(status)) return STATE_NO_DEVICE
  if (runningJob(jobs)) return STATE_SYNCING
  if (attentionReasons(status, lastJobOf(jobs)).length > 0) return STATE_ATTENTION
  return STATE_READY
}

function formatDuration(sec) {
  var n = Math.floor(Number(sec))
  if (!isFinite(n) || n < 0) n = 0
  var h = Math.floor(n / 3600)
  var m = Math.floor((n % 3600) / 60)
  var s = n % 60
  var ss = (s < 10 ? "0" : "") + s
  if (h > 0) return h + ":" + (m < 10 ? "0" : "") + m + ":" + ss
  return m + ":" + ss
}

function formatBytes(value) {
  if (value === null || value === undefined || value === "") return "--"
  var n = Number(value)
  if (!isFinite(n) || n < 0) return "--"
  if (n < 1024) return String(Math.round(n)) + " B"
  var units = ["KB", "MB", "GB", "TB", "PB"]
  var v = n
  var u = -1
  while (v >= 1024 && u < units.length - 1) {
    v /= 1024
    u += 1
  }
  var text = v >= 100 ? String(Math.round(v)) : v.toFixed(1)
  return text + " " + units[u]
}

function parseDate(value) {
  if (value instanceof Date) return isNaN(value.getTime()) ? null : value
  var s = String(value === undefined || value === null ? "" : value).trim()
  if (s === "") return null
  var t = Date.parse(s)
  if (!isFinite(t)) return null
  return new Date(t)
}

// `locale` is Commons.I18n.formatLocale in QML (for example "zh-CN"); the
// tests pass nothing and get the host locale.
function formatClock(value, locale) {
  var d = parseDate(value)
  if (!d) return "--"
  try {
    return d.toLocaleString(locale || undefined,
      { year: "numeric", month: "short", day: "2-digit", hour: "2-digit", minute: "2-digit" })
  } catch (error) {
    return d.toLocaleString()
  }
}

function relativeTime(value) {
  var d = parseDate(value)
  if (!d) return "--"
  var diff = Math.max(0, Math.round((Date.now() - d.getTime()) / 1000))
  if (diff < 60) return "just now"
  if (diff < 3600) return Math.floor(diff / 60) + " min ago"
  if (diff < 86400) return Math.floor(diff / 3600) + " h ago"
  return Math.floor(diff / 86400) + " d ago"
}

function programLabel(state) {
  var s = String(state || "")
  if (s === "current") return "program.current"
  if (s === "outdated") return "program.outdated"
  if (s === "missing") return "program.missing"
  return "program.unknown"
}

// Theme colour tokens the QML layer maps onto Commons.Color.
function stateColor(state) {
  var s = String(state || "")
  if (s === "current") return "accent"
  if (s === "outdated") return "urgent"
  if (s === "missing") return "muted"
  return "muted"
}

function clockLabel(clock) {
  var s = String(clock || "")
  if (s === "synced") return "clock.synced"
  if (s === "rtc_ok") return "clock.rtc_ok"
  if (s === "estimated") return "clock.estimated"
  return "clock.unknown"
}

function jobLabel(state) {
  var s = String(state || "")
  if (s === "running") return "job.running"
  if (s === "done") return "job.done"
  if (s === "failed") return "job.failed"
  if (s === "canceled") return "job.canceled"
  return "job.unknown"
}

function batteryText(device) {
  if (!isObject(device) || typeof device.battery !== "number") return "--"
  return String(device.battery) + "%"
}

function recordingStateKey(state) {
  var s = String(state || "")
  if (s === "copied" || s === "failed" || s === "recording" || s === "too-short" || s === "on-pen")
    return "recording.state." + s
  return "recording.state.on-pen"
}

function filterRecordings(rows, opts) {
  var list = Array.isArray(rows) ? rows.slice() : []
  var query = String(opts && opts.query ? opts.query : "").trim().toLowerCase()
  var state = String(opts && opts.state ? opts.state : "all")
  var out = []
  for (var i = 0; i < list.length; i++) {
    var row = list[i]
    if (!isObject(row)) continue
    if (state !== "all" && String(row.state || "") !== state) continue
    if (query !== "") {
      var haystack = [row.title, row.wavPath, row.localPath].join(" ").toLowerCase()
      if (haystack.indexOf(query) < 0) continue
    }
    out.push(row)
  }
  return out
}

function sortRecordings(rows) {
  var list = Array.isArray(rows) ? rows.slice() : []
  list.sort(function (a, b) {
    var ta = Date.parse(String(a && a.created || ""))
    var tb = Date.parse(String(b && b.created || ""))
    if (!isFinite(ta)) ta = 0
    if (!isFinite(tb)) tb = 0
    if (ta !== tb) return tb - ta
    return String(a && a.title || "").localeCompare(String(b && b.title || ""))
  })
  return list
}

var SERIAL_RE = /^[A-Za-z0-9._:-]+$/

function validateSerial(value) {
  var s = String(value === undefined || value === null ? "" : value).trim()
  return s !== "" && s.length <= 64 && SERIAL_RE.test(s)
}

function truncate(value, max) {
  var s = String(value === undefined || value === null ? "" : value)
  var n = Math.max(0, Number(max) || 0)
  if (n > 0 && s.length > n) return s.substring(0, Math.max(0, n - 1)) + "…"
  return s
}

// Collapse any whitespace (including newlines) so a device-supplied string
// cannot inject extra tooltip or notification lines, then cap its length.
function oneLine(value, max) {
  var s = String(value === undefined || value === null ? "" : value)
    .replace(/\s+/g, " ").trim()
  return truncate(s, max === undefined ? 500 : max)
}

function clipString(value, max) {
  return truncate(value, max)
}

function clipRows(rows, max) {
  var list = Array.isArray(rows) ? rows : []
  var n = Math.max(0, Number(max) || 0)
  return n > 0 ? list.slice(0, n) : list
}

function summaryParts(summary) {
  var s = isObject(summary) ? summary : {}
  return {
    copied: Number(s.copied) || 0,
    added: Number(s.added) || 0,
    skipped: Array.isArray(s.skipped) ? s.skipped.length : 0,
    failed: Array.isArray(s.failed) ? s.failed.length : 0,
    tooShort: Number(s.tooShort) || 0,
    stillRecording: Number(s.stillRecording) || 0
  }
}

function summaryText(summary) {
  var p = summaryParts(summary)
  var parts = []
  if (p.copied > 0) parts.push("copied " + p.copied)
  if (p.added > 0) parts.push("added " + p.added)
  if (p.skipped > 0) parts.push("skipped " + p.skipped)
  if (p.failed > 0) parts.push("failed " + p.failed)
  if (p.tooShort > 0) parts.push("too short " + p.tooShort)
  if (p.stillRecording > 0) parts.push("recording " + p.stillRecording)
  return parts.length ? parts.join(", ") : "nothing to do"
}

if (typeof module !== "undefined") {
  module.exports = {
    STATE_STARTING: STATE_STARTING,
    STATE_OFFLINE: STATE_OFFLINE,
    STATE_NO_DEVICE: STATE_NO_DEVICE,
    STATE_READY: STATE_READY,
    STATE_SYNCING: STATE_SYNCING,
    STATE_ATTENTION: STATE_ATTENTION,
    LOW_FREE_BYTES: LOW_FREE_BYTES,
    isObject: isObject,
    jobState: jobState,
    isRunningJob: isRunningJob,
    lastJobOf: lastJobOf,
    runningJob: runningJob,
    deviceOf: deviceOf,
    programsOf: programsOf,
    attentionReasons: attentionReasons,
    stateOf: stateOf,
    formatDuration: formatDuration,
    formatBytes: formatBytes,
    parseDate: parseDate,
    formatClock: formatClock,
    relativeTime: relativeTime,
    programLabel: programLabel,
    stateColor: stateColor,
    clockLabel: clockLabel,
    jobLabel: jobLabel,
    batteryText: batteryText,
    recordingStateKey: recordingStateKey,
    filterRecordings: filterRecordings,
    sortRecordings: sortRecordings,
    validateSerial: validateSerial,
    truncate: truncate,
    oneLine: oneLine,
    clipString: clipString,
    clipRows: clipRows,
    summaryParts: summaryParts,
    summaryText: summaryText
  }
}
