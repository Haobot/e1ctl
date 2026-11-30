// Smoke test: run Api.js's real curl commands against the fixture server.
// Run with `node --test omarchy/taweili.e1ctl/tests/`.
const test = require("node:test")
const assert = require("node:assert/strict")
const { spawn } = require("node:child_process")
const path = require("node:path")
const Api = require("../Api.js")
const Model = require("../Model.js")

const SERVER = path.join(__dirname, "fixture-server.py")

function runCurl(args) {
  return new Promise((resolve, reject) => {
    const cp = spawn(args[0], args.slice(1), { stdio: ["ignore", "pipe", "pipe"] })
    let out = ""
    let err = ""
    cp.stdout.on("data", (d) => { out += d })
    cp.stderr.on("data", (d) => { err += d })
    cp.on("error", reject)
    cp.on("close", (code) => resolve({ code, out, err }))
  })
}

async function startServer(port, scenario) {
  const cp = spawn("python3", [SERVER, "--port", String(port), "--scenario", scenario],
    { stdio: ["ignore", "pipe", "pipe"] })
  cp.stderr.on("data", (d) => process.stderr.write(d))
  const settings = { server: `http://127.0.0.1:${port}`, device: "" }
  const deadline = Date.now() + 5000
  while (Date.now() < deadline) {
    const res = await runCurl(Api.get(settings, "/healthz", 2))
    if (res.code === 0) {
      const resp = Api.splitResponse(res.out)
      if (resp.code === 200) return { cp, settings }
    }
    await new Promise((r) => setTimeout(r, 100))
  }
  cp.kill()
  throw new Error("fixture server did not start")
}

async function stopServer(cp) {
  cp.kill()
  await new Promise((resolve) => cp.on("close", resolve))
}

test("fixture server: status, recordings, programs and jobs", async (t) => {
  const port = 18787
  const { cp, settings } = await startServer(port, "ok")
  t.after(() => stopServer(cp))

  const status = await runCurl(Api.get(settings, Api.statusPath(settings), 6))
  const statusResp = Api.splitResponse(status.out)
  assert.equal(statusResp.code, 200)
  const statusValue = Api.parseJson(statusResp.body)
  assert.equal(statusValue.device.battery, 87)
  assert.equal(statusValue.device.sn, "E1SN0001")

  const recs = await runCurl(Api.get(settings, Api.recordingsPath(settings, { limit: 200 }), 6))
  const recsResp = Api.splitResponse(recs.out)
  assert.equal(recsResp.code, 200)
  const recsValue = Api.parseJson(recsResp.body)
  assert.equal(recsValue.length, 2)
  // Markup-shaped title must survive parsing untouched.
  assert.match(recsValue[1].title, /^<img src=/)

  const programs = await runCurl(Api.get(settings, Api.programsPath(settings), 6))
  const programsResp = Api.splitResponse(programs.out)
  assert.equal(programsResp.code, 200)
  assert.equal(Api.parseJson(programsResp.body).clock, "current")

  const jobs = await runCurl(Api.get(settings, Api.jobsPath(settings), 6))
  assert.equal(Api.splitResponse(jobs.out).code, 200)

  const pens = await runCurl(Api.get(settings, Api.pensPath(settings), 6))
  const pensResp = Api.splitResponse(pens.out)
  assert.equal(pensResp.code, 200)
  const pensValue = Api.parsePens(pensResp.body)
  assert.equal(pensValue.length, 2)
  assert.equal(pensValue[1].transport, "network")
  assert.equal(pensValue[1].reachable, false)
  // The unreachable network pen is skipped; the USB pen is selected.
  assert.equal(Model.selectPen(pensValue, "").serial, "1-8")

  const sync = await runCurl(Api.post(settings, Api.syncPath(settings), { min_duration_sec: 10 }, 10))
  const syncResp = Api.splitResponse(sync.out)
  assert.equal(syncResp.code, 202)
  assert.equal(Api.parseJson(syncResp.body).job, "sync-1")
})

test("fixture server: 502 maps to no-device, refusal maps to offline", async (t) => {
  const port = 18788
  const { cp, settings } = await startServer(port, "no-device")
  t.after(() => stopServer(cp))

  const res = await runCurl(Api.get(settings, Api.statusPath(settings), 6))
  assert.equal(res.code, 0)
  const resp = Api.splitResponse(res.out)
  assert.equal(resp.code, 502)
  assert.equal(Api.parseError(resp.body), "no E1 recorder found over adb: adb lists no device")

  const dead = { server: "http://127.0.0.1:1", device: "" }
  const refused = await runCurl(Api.get(dead, "/v1/status", 2))
  assert.notEqual(refused.code, 0)
})

test("fixture server: SSE emits copying and done events", async (t) => {
  const port = 18789
  const { cp, settings } = await startServer(port, "ok")
  t.after(() => stopServer(cp))

  const events = await new Promise((resolve, reject) => {
    const args = ["curl", "-sSN", "--noproxy", "*", "--max-time", "5",
                  Api.urlFor(settings, Api.eventsPath(settings))]
    const child = spawn(args[0], args.slice(1), { stdio: ["ignore", "pipe", "ignore"] })
    let buffer = ""
    const seen = []
    const timer = setTimeout(() => { child.kill(); resolve(seen) }, 1200)
    child.stdout.on("data", (d) => {
      buffer += d.toString()
      const lines = buffer.split("\n")
      buffer = lines.pop()
      for (const line of lines) {
        const value = Api.parseEventLine(line)
        if (value) seen.push(value)
      }
    })
    child.on("error", reject)
    child.on("close", () => { clearTimeout(timer); resolve(seen) })
  })

  assert.ok(events.some((e) => e.kind === "copying"))
  const done = events.find((e) => e.kind === "done")
  assert.ok(done)
  assert.equal(done.fields.summary.copied, 2)
})
