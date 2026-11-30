// SPDX-License-Identifier: GPL-3.0-or-later
// e1ctl Omarchy plugin — curl command builders and tolerant HTTP/JSON parsing.
//
// Pure functions with no QML imports, so `node --test` can exercise them
// directly. The QML side imports this file as a script (`import "Api.js" as
// Api`) and calls the same functions.

var SERIAL_RE = /^[A-Za-z0-9._:-]+$/
var MAX_SERIAL = 64
var DEFAULT_TIMEOUT = 6

// A device serial is the only caller-supplied value that reaches a URL or a
// command. Accept the characters adb serials actually use and nothing else;
// an empty string means "the first E1 e1ctl finds".
function validateSerial(value) {
  var s = String(value === undefined || value === null ? "" : value).trim()
  return s !== "" && s.length <= MAX_SERIAL && SERIAL_RE.test(s)
}

function serverOf(settings) {
  var s = settings && typeof settings === "object" ? String(settings.server || "") : ""
  return s.replace(/\/+$/, "")
}

function timeoutOf(settings, fallback) {
  var n = Number(fallback)
  if (!isFinite(n) || n <= 0) n = DEFAULT_TIMEOUT
  var override = Number(settings ? settings.timeoutSec : NaN)
  if (isFinite(override) && override > 0) n = override
  return Math.round(n)
}

// curl writes the status code after a newline (-w '\n%{http_code}') so the
// body and the code can travel together over one stdout stream.
function curlBase(settings, timeoutSec) {
  return ["curl", "-sS", "--noproxy", "*", "--max-time", String(timeoutOf(settings, timeoutSec)),
          "-w", "\n%{http_code}"]
}

function urlFor(settings, path) {
  return serverOf(settings) + path
}

function deviceParam(settings) {
  var d = String(settings && typeof settings === "object" ? settings.device || "" : "").trim()
  return validateSerial(d) ? "device=" + encodeURIComponent(d) : ""
}

function withQuery(path, params) {
  var parts = []
  if (params) {
    for (var key in params) {
      var value = params[key]
      if (value === undefined || value === null || value === "") continue
      parts.push(encodeURIComponent(key) + "=" + encodeURIComponent(String(value)))
    }
  }
  return parts.length ? path + "?" + parts.join("&") : path
}

function queryFor(settings, extra) {
  var params = {}
  var d = String(settings && typeof settings === "object" ? settings.device || "" : "").trim()
  if (validateSerial(d)) params.device = d
  if (extra) {
    for (var key in extra) {
      var value = extra[key]
      if (value === undefined || value === null || value === "") continue
      params[key] = value
    }
  }
  return params
}

function statusPath(settings) { return withQuery("/v1/status", queryFor(settings)) }
function devicesPath(settings) { return "/v1/devices" }
function recordingsPath(settings, extra) { return withQuery("/v1/recordings", queryFor(settings, extra)) }
function programsPath(settings) { return withQuery("/v1/programs", queryFor(settings)) }
function jobsPath(settings) { return "/v1/jobs" }
function jobPath(settings, id) { return "/v1/jobs/" + encodeURIComponent(String(id || "")) }
function pensPath(settings) { return "/v1/pens" }
function penPath(settings, key) { return "/v1/pens/" + encodeURIComponent(String(key || "")) }
function penConnectPath(settings, key) { return penPath(settings, key) + "/connect" }
function syncPath(settings) { return "/v1/sync" }
function eventsPath(settings) { return "/v1/events" }
function healthPath(settings) { return "/healthz" }

function get(settings, path, timeoutSec) {
  return curlBase(settings, timeoutSec).concat([urlFor(settings, path)])
}

function post(settings, path, body, timeoutSec) {
  var payload = body === undefined || body === null ? "{}" : JSON.stringify(body)
  return curlBase(settings, timeoutSec).concat(
    ["-X", "POST", "-H", "Content-Type: application/json", "-d", payload, urlFor(settings, path)])
}

function del(settings, path, timeoutSec) {
  return curlBase(settings, timeoutSec).concat(["-X", "DELETE", urlFor(settings, path)])
}

// Split the trailing %{http_code} line from the body. A missing or malformed
// trailer (curl killed before it wrote one) is code 0, never a throw.
function splitResponse(text) {
  var s = String(text === undefined || text === null ? "" : text)
  var idx = s.lastIndexOf("\n")
  if (idx < 0) return { code: 0, body: s }
  var tail = s.substring(idx + 1).trim()
  if (!/^\d{3}$/.test(tail)) return { code: 0, body: s }
  return { code: parseInt(tail, 10), body: s.substring(0, idx) }
}

// Parse JSON or return null. Never throws: a malformed body is a stale-data
// notice in the UI, not a crash.
function parseJson(body) {
  try {
    var value = JSON.parse(String(body === undefined || body === null ? "" : body))
    return value === null || value === undefined ? null : value
  } catch (error) {
    return null
  }
}

// Pull the {"error":"…"} string e1ctl writes on a non-2xx response.
function parseError(body) {
  var value = parseJson(body)
  if (value && typeof value === "object" && typeof value.error === "string" && value.error !== "")
    return value.error
  return ""
}

// Parse /v1/pens into a defensive list. Never throws: a malformed body is an
// empty list, not a crash.
function parsePens(body) {
  var value = parseJson(body)
  if (!Array.isArray(value)) return []
  var out = []
  for (var i = 0; i < value.length; i++) {
    var pen = value[i]
    if (!pen || typeof pen !== "object") continue
    out.push({
      serial: String(pen.serial || ""),
      sn: String(pen.sn || ""),
      name: String(pen.name || pen.serial || ""),
      model: String(pen.model || ""),
      transport: String(pen.transport || ""),
      addr: String(pen.addr || ""),
      reachable: !!pen.reachable,
      lastSeen: String(pen.lastSeen || "")
    })
  }
  return out
}

// SSE lines look like `data: {…}`; `: keepalive` is a comment. Returns null
// for anything that is not a data line.
function parseEventLine(line) {
  var s = String(line === undefined || line === null ? "" : line)
  if (s.indexOf("data:") !== 0) return null
  var payload = s.substring(5).replace(/^\s+/, "")
  if (payload === "") return null
  return parseJson(payload)
}

if (typeof module !== "undefined") {
  module.exports = {
    SERIAL_RE: SERIAL_RE,
    MAX_SERIAL: MAX_SERIAL,
    DEFAULT_TIMEOUT: DEFAULT_TIMEOUT,
    validateSerial: validateSerial,
    serverOf: serverOf,
    timeoutOf: timeoutOf,
    curlBase: curlBase,
    urlFor: urlFor,
    deviceParam: deviceParam,
    withQuery: withQuery,
    queryFor: queryFor,
    statusPath: statusPath,
    devicesPath: devicesPath,
    recordingsPath: recordingsPath,
    programsPath: programsPath,
    jobsPath: jobsPath,
    jobPath: jobPath,
    pensPath: pensPath,
    penPath: penPath,
    penConnectPath: penConnectPath,
    syncPath: syncPath,
    eventsPath: eventsPath,
    healthPath: healthPath,
    get: get,
    post: post,
    del: del,
    splitResponse: splitResponse,
    parseJson: parseJson,
    parseError: parseError,
    parsePens: parsePens,
    parseEventLine: parseEventLine
  }
}
