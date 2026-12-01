// SPDX-License-Identifier: GPL-3.0-or-later
// e1ctl Omarchy plugin — bar widget: state machine, refresh timer, IPC.
//
// Talks to `e1ctl serve` on loopback with curl. All parsing and formatting
// lives in Api.js / Model.js so it can be unit-tested under Node.

import QtQuick
import Quickshell
import Quickshell.Io
import qs.Commons
import qs.Commons as Commons
import qs.Ui
import "Api.js" as Api
import "Model.js" as Model

BarWidget {
  id: root
  moduleName: "taweili.e1ctl"

  Commons.Translations { id: strings; directory: Qt.resolvedUrl("i18n") }

  // ------------------------------------------------------------- settings
  readonly property string server: setting("server", "http://127.0.0.1:8787")
  readonly property string deviceSerial: setting("device", "")
  readonly property int refreshIntervalSec: Math.max(15, Math.round(Number(setting("refreshIntervalSec", 60)) || 60))
  readonly property int minDurationSec: Math.max(0, Math.round(Number(setting("minDurationSec", 10)) || 10))
  readonly property bool notifyOnSync: setting("notifyOnSync", true)
  readonly property string iconGlyph: setting("icon", "󰧔")
  readonly property string audioDir: setting("audioDir", "~/Music/E1录音")

  // Multi-pen registry. `selectedSerial` is the pen every fetch and sync uses;
  // it defaults to the configured `device` when that pen is reachable.
  property var pens: []
  property string selectedSerial: ""
  property var statusBySerial: ({})
  readonly property string activeSerial: root.selectedSerial || root.deviceSerial
  readonly property var selectedPen: Model.selectPen(root.pens, root.selectedSerial)

  // What Api.js needs. `device` is validated there before it reaches a URL.
  readonly property var apiSettings: ({ server: server, device: activeSerial })

  // ---------------------------------------------------------------- state
  property string state: Model.STATE_STARTING
  // "starting" | "offline" (connection failed) | "no-device" (HTTP 502) | "ok"
  property string transport: "starting"
  property var status: null
  property var jobs: []
  property var progress: null
  property var lastSummary: null
  property string errorMessage: ""
  property string activeJobId: ""
  property bool refreshPending: false
  property bool startingService: false
  // Right-click context menu (restart the plugin / take it off the bar).
  property bool menuOpen: false

  readonly property bool panelOpen: panelLoader.item ? panelLoader.item.opened === true : false

  function recomputeState() {
    root.state = Model.stateOf(root.status, root.jobs, root.transport, root.selectedPen)
  }

  function applyTransport(nextTransport, message) {
    root.transport = nextTransport
    if (nextTransport !== "ok") root.status = null
    root.errorMessage = message || ""
    root.recomputeState()
    if (panelLoader.item && panelLoader.item.applyTransport)
      panelLoader.item.applyTransport(nextTransport, root.errorMessage, root.jobs)
  }

  function applyStatus(value) {
    root.transport = "ok"
    root.status = value
    if (root.selectedSerial !== "") {
      var cache = {}
      for (var key in root.statusBySerial) cache[key] = root.statusBySerial[key]
      cache[root.selectedSerial] = value
      root.statusBySerial = cache
    }
    root.recomputeState()
    if (panelLoader.item && panelLoader.item.applyStatus)
      panelLoader.item.applyStatus(value, root.jobs)
  }

  // Keep the selected pen pointing at a reachable pen: the configured serial
  // when it is reachable, an explicit selection when that is, else the first
  // reachable pen.
  function resolveSelection() {
    var preferred = root.selectedSerial !== "" ? root.selectedSerial : root.deviceSerial
    var sel = Model.selectPen(root.pens, preferred)
    var next = sel ? sel.serial : ""
    if (next === root.selectedSerial) return
    root.selectedSerial = next
    root.status = null
    root.jobs = []
    root.transport = "starting"
    root.recomputeState()
    if (panelLoader.item && panelLoader.item.applyPens)
      panelLoader.item.applyPens(root.pens, root.selectedSerial)
    root.refresh()
  }

  // -------------------------------------------------------------- fetching
  function refresh() {
    if (statusProc.running || jobsProc.running || pensProc.running) {
      root.refreshPending = true
      return
    }
    root.refreshPending = false
    statusProc.running = true
    jobsProc.running = true
    pensProc.running = true
  }

  function maybeRefreshPending() {
    if (root.refreshPending && !statusProc.running && !jobsProc.running && !pensProc.running)
      Qt.callLater(root.refresh)
  }

  Process {
    id: statusProc
    command: Api.get(root.apiSettings, Api.statusPath(root.apiSettings), 6)

    stdout: StdioCollector { id: statusOut; waitForEnd: true }
    stderr: StdioCollector { id: statusErr; waitForEnd: true }

    onExited: function(code) {
      var transport = "offline"
      var message = ""
      if (code !== 0) {
        message = Model.oneLine(statusErr.text || statusOut.text, 300)
      } else {
        var resp = Api.splitResponse(statusOut.text)
        if (resp.code === 200) {
          var value = Api.parseJson(resp.body)
          if (value) {
            transport = "ok"
            root.applyStatus(value)
          } else {
            transport = "no-device"
            message = "invalid status response"
          }
        } else if (resp.code === 502) {
          transport = "no-device"
          message = Api.parseError(resp.body)
        } else if (resp.code === 0) {
          transport = "offline"
          message = Model.oneLine(statusErr.text, 300)
        } else {
          transport = "offline"
          message = Api.parseError(resp.body) || ("HTTP " + resp.code)
        }
      }
      if (transport !== "ok") root.applyTransport(transport, message)
      root.maybeRefreshPending()
    }
  }

  Process {
    id: jobsProc
    command: Api.get(root.apiSettings, Api.jobsPath(root.apiSettings), 6)

    stdout: StdioCollector { id: jobsOut; waitForEnd: true }

    onExited: function(code) {
      if (code === 0) {
        var resp = Api.splitResponse(jobsOut.text)
        var value = Api.parseJson(resp.body)
        if (resp.code === 200 && Array.isArray(value))
          root.jobs = Model.clipRows(Model.jobsForDevice(value, root.activeSerial), 20)
      }
      root.recomputeState()
      root.maybeRefreshPending()
    }
  }

  Process {
    id: pensProc
    command: Api.get(root.apiSettings, Api.pensPath(root.apiSettings), 6)

    stdout: StdioCollector { id: pensOut; waitForEnd: true }

    onExited: function(code) {
      if (code === 0) {
        var resp = Api.splitResponse(pensOut.text)
        if (resp.code === 200) {
          root.pens = Api.parsePens(resp.body)
          root.resolveSelection()
        }
      }
      root.maybeRefreshPending()
    }
  }

  // ------------------------------------------------------------------ sync
  function startSync(minDuration, dryRun) {
    if (syncProc.running) return
    root.errorMessage = ""
    root.lastSummary = null
    syncProc.command = Api.post(root.apiSettings, Api.syncPath(root.apiSettings), {
      min_duration_sec: Math.round(Number(minDuration) || 0),
      dry_run: !!dryRun,
      device: root.activeSerial
    }, 10)
    syncProc.running = true
  }

  Process {
    id: syncProc
    stdout: StdioCollector { id: syncOut; waitForEnd: true }
    stderr: StdioCollector { id: syncErr; waitForEnd: true }

    onExited: function(code) {
      if (code !== 0) {
        root.errorMessage = Model.oneLine(syncErr.text || syncOut.text, 300)
        root.recomputeState()
        return
      }
      var resp = Api.splitResponse(syncOut.text)
      var value = Api.parseJson(resp.body)
      if (resp.code === 202 && value && value.job) {
        root.activeJobId = String(value.job)
        root.progress = null
        root.errorMessage = ""
        root.state = Model.STATE_SYNCING
        jobPollTimer.running = true
        root.startEvents()
        if (panelLoader.item && panelLoader.item.onSyncStarted)
          panelLoader.item.onSyncStarted(root.activeJobId)
      } else {
        root.errorMessage = Api.parseError(resp.body) || ("HTTP " + resp.code)
        root.recomputeState()
      }
    }
  }

  Timer {
    id: jobPollTimer
    interval: 1000
    repeat: true
    running: false
    onTriggered: {
      if (root.activeJobId === "" || jobProc.running) return
      jobProc.command = Api.get(root.apiSettings, Api.jobPath(root.apiSettings, root.activeJobId), 6)
      jobProc.running = true
    }
  }

  Process {
    id: jobProc
    stdout: StdioCollector { id: jobOut; waitForEnd: true }

    onExited: function(code) {
      if (code !== 0) return
      var resp = Api.splitResponse(jobOut.text)
      var value = Api.parseJson(resp.body)
      if (resp.code === 200 && value) root.updateJob(value)
    }
  }

  function updateJob(job) {
    var incomingId = String(job.ID || job.id || "")
    var list = []
    var found = false
    for (var i = 0; i < root.jobs.length; i++) {
      var existing = root.jobs[i]
      var existingId = String(existing && (existing.ID || existing.id) || "")
      if (incomingId !== "" && existingId === incomingId) {
        list.push(job)
        found = true
      } else {
        list.push(existing)
      }
    }
    if (!found) list.unshift(job)
    root.jobs = Model.clipRows(list, 20)
    root.recomputeState()
    if (panelLoader.item && panelLoader.item.applyJobs) panelLoader.item.applyJobs(root.jobs)
    var jobState = Model.jobState(job)
    if (jobState === "done" || jobState === "failed" || jobState === "canceled")
      root.finishJob(jobState, String(job.Error || job.error || ""))
  }

  function finishJob(jobState, error) {
    jobPollTimer.running = false
    root.stopEvents()
    root.activeJobId = ""
    root.progress = null
    root.recomputeState()
    if (panelLoader.item && panelLoader.item.onJobFinished)
      panelLoader.item.onJobFinished(jobState, error, root.jobs)
    if (root.notifyOnSync) {
      if (jobState === "failed") {
        root.notify(strings.t("panel.notice.failed"), Model.oneLine(error, 300))
      } else {
        root.notify(strings.t("panel.notice.done"),
          root.lastSummary ? Model.summaryText(root.lastSummary) : strings.t("panel.sync.empty"))
      }
    }
    root.refresh()
  }

  function startEvents() {
    if (eventsProc.running) return
    eventsProc.command = ["curl", "-sSN", "--noproxy", "*", "--max-time", "3600",
                          Api.urlFor(root.apiSettings, Api.eventsPath(root.apiSettings))]
    eventsProc.running = true
  }

  function stopEvents() {
    eventsProc.running = false
  }

  Process {
    id: eventsProc
    stdout: SplitParser {
      onRead: function(line) {
        var value = Api.parseEventLine(line)
        if (!value) return
        var kind = String(value.kind || "")
        var fields = value.fields || {}
        if (kind === "copying") {
          root.progress = {
            file: Model.clipString(String(fields.file || ""), 120),
            done: Number(fields.done) || 0,
            total: Number(fields.total) || 0
          }
          if (panelLoader.item && panelLoader.item.applyProgress)
            panelLoader.item.applyProgress(root.progress)
        } else if (kind === "done") {
          root.lastSummary = fields.summary || null
          root.finishJob("done", "")
        } else if (kind === "failed") {
          root.finishJob("failed", Model.oneLine(String(fields.error || ""), 300))
        }
      }
    }
  }

  // --------------------------------------------------------------- service
  function startService() {
    if (root.startingService) return
    root.startingService = true
    serviceProc.running = true
  }

  Process {
    id: serviceProc
    command: ["systemctl", "--user", "start", "e1ctl"]
    stdout: StdioCollector { id: serviceOut; waitForEnd: true }
    stderr: StdioCollector { id: serviceErr; waitForEnd: true }

    onExited: function(code) {
      root.startingService = false
      if (code !== 0)
        root.errorMessage = Model.oneLine(serviceErr.text || serviceOut.text, 300)
      serviceDelay.restart()
    }
  }

  Timer {
    id: serviceDelay
    interval: 1200
    repeat: false
    onTriggered: root.refresh()
  }

  // ---------------------------------------------------------------- panel
  function injectPanel() {
    var target = panelLoader.item
    if (!target) return
    if ("bar" in target) target.bar = root.bar
    if ("settings" in target) target.settings = root.settings
    if ("anchorItem" in target) target.anchorItem = button
    if ("hostWidget" in target) target.hostWidget = root
    if (target.applyTransport) target.applyTransport(root.transport, root.errorMessage, root.jobs)
    if (target.applyPens) target.applyPens(root.pens, root.selectedSerial)
  }

  function open() {
    root.menuOpen = false
    if (panelLoader.item) panelLoader.item.open()
  }

  function close() {
    if (panelLoader.item) panelLoader.item.close()
  }

  function togglePanel() {
    root.menuOpen = false
    if (panelLoader.item) panelLoader.item.toggle()
  }

  // --------------------------------------------------------------- menu
  // Right-click menu. Restart reloads the plugin's QML; exit removes the
  // widget from the bar (re-enable it with `omarchy plugin enable`).
  function toggleMenu() {
    root.menuOpen = !root.menuOpen
    if (root.menuOpen) root.close()
  }

  function restartPlugin() {
    root.menuOpen = false
    Quickshell.execDetached(["omarchy-shell", "-q", "shell", "rescanPlugins"])
  }

  function exitPlugin() {
    root.menuOpen = false
    Quickshell.execDetached(["omarchy-shell", "-q", "shell", "setPluginEnabled", root.moduleName, "false"])
  }

  // ----------------------------------------------------------------- misc
  function notify(title, body) {
    Quickshell.execDetached(["omarchy-notification-send",
                             Model.oneLine(title, 120), Model.oneLine(body, 300)])
  }

  function notifySummary() {
    root.notify(strings.t("panel.title"), root.tooltip)
  }

  readonly property string barText: {
    if (root.state === Model.STATE_SYNCING) return ""
    // Just the recorder glyph; the battery and everything else live in the
    // tooltip and the panel.
    return root.iconGlyph
  }

  readonly property string syncLabel: {
    var p = root.progress
    if (p && p.total > 0) return p.done + "/" + p.total
    return "…"
  }

  readonly property bool barDimmed: root.state === Model.STATE_STARTING
    || root.state === Model.STATE_OFFLINE || root.state === Model.STATE_NO_DEVICE

  readonly property string tooltip: {
    if (root.state === Model.STATE_STARTING) return strings.t("tooltip.starting")
    if (root.state === Model.STATE_OFFLINE) return strings.t("tooltip.offline")
    if (root.state === Model.STATE_NO_DEVICE)
      return root.errorMessage !== "" ? Model.oneLine(root.errorMessage, 500) : strings.t("tooltip.noDevice")

    var lines = []
    if (root.pens.length > 1) {
      for (var i = 0; i < root.pens.length; i++) {
        var pen = root.pens[i]
        var line = Model.oneLine(pen.name || pen.serial, 80)
          + " · " + strings.t(Model.penTransportKey(pen))
        var cached = root.statusBySerial[pen.serial]
        var cachedDevice = cached ? Model.deviceOf(cached) : null
        if (cachedDevice)
          line += " · " + Model.batteryText(cachedDevice)
            + " · " + strings.t(Model.clockLabel(cachedDevice.clock))
        line += pen.reachable ? " · " + strings.t("pen.reachable") : " · " + strings.t("pen.unreachable")
        lines.push(line)
      }
      lines.push("—")
    }
    var dev = Model.deviceOf(root.status)
    if (dev) {
      lines.push(strings.t("panel.deviceName"))
      if (dev.sn) lines.push(strings.t("tooltip.sn") + ": " + Model.oneLine(dev.sn, 120))
      lines.push(strings.t("tooltip.battery") + ": " + Model.batteryText(dev)
        + (dev.charging ? " (" + strings.t("panel.hero.charging") + ")" : ""))
      lines.push(strings.t("tooltip.clock") + ": " + strings.t(Model.clockLabel(dev.clock)))
      if (typeof dev.freeBytes === "number")
        lines.push(strings.t("tooltip.free") + ": " + Model.formatBytes(dev.freeBytes))
      if (dev.firmware) lines.push(strings.t("tooltip.firmware") + ": " + Model.oneLine(dev.firmware, 120))
      if (dev.ssid) lines.push(strings.t("tooltip.ssid") + ": " + Model.oneLine(dev.ssid, 120))
    }
    if (root.status && typeof root.status.recordingCount === "number")
      lines.push(strings.t("tooltip.recordings") + ": " + Commons.I18n.formatNumber(root.status.recordingCount))
    if (root.status && root.status.lastSync)
      lines.push(strings.t("tooltip.lastSync") + ": " + Model.relativeTime(root.status.lastSync))

    var reasons = Model.attentionReasons(root.status, Model.lastJobOf(root.jobs), root.selectedPen)
    if (reasons.length > 0) {
      lines.push(strings.t("tooltip.reasons") + ":")
      for (var i = 0; i < reasons.length; i++)
        lines.push("• " + strings.t("reason." + reasons[i]))
    }
    if (root.state === Model.STATE_SYNCING && root.progress && root.progress.file)
      lines.push(strings.t("panel.sync.copying") + ": " + root.progress.file
        + " (" + root.progress.done + "/" + root.progress.total + ")")
    return lines.join("\n")
  }

  implicitWidth: button.implicitWidth
  implicitHeight: button.implicitHeight

  onBarChanged: injectPanel()
  onSettingsChanged: injectPanel()
  Component.onCompleted: refresh()

  Loader {
    id: panelLoader
    active: true
    source: Qt.resolvedUrl("Panel.qml")
    visible: false
    onLoaded: {
      root.injectPanel()
      Qt.callLater(root.injectPanel)
    }
  }

  Timer {
    id: refreshTimer
    interval: Math.max(15, root.refreshIntervalSec) * 1000
    repeat: true
    running: true
    onTriggered: if (!root.panelOpen) root.refresh()
  }

  IpcHandler {
    target: "taweili.e1ctl"

    function refresh(): void { root.refresh() }
    function open(): void { root.open() }
    function close(): void { root.close() }
    function toggle(): void { root.togglePanel() }
    function sync(): void { root.startSync(root.minDurationSec, false) }
    function select(serial: string): void {
      var s = String(serial === undefined || serial === null ? "" : serial)
      if (!Model.validateSerial(s)) return
      if (s === root.selectedSerial) return
      root.selectedSerial = s
      root.status = null
      root.jobs = []
      root.transport = "starting"
      root.recomputeState()
      if (panelLoader.item && panelLoader.item.applyPens)
        panelLoader.item.applyPens(root.pens, root.selectedSerial)
      root.refresh()
    }
    function status(): string {
      return JSON.stringify({
        state: root.state,
        barText: root.barText,
        iconGlyph: root.iconGlyph,
        status: root.status,
        jobs: root.jobs,
        progress: root.progress,
        pens: root.pens,
        selectedSerial: root.selectedSerial
      })
    }
  }

  WidgetButton {
    id: button
    anchors.fill: parent
    bar: root.bar
    text: root.barText
    fontSize: Style.font.caption
    horizontalMargin: 6
    dimmed: root.barDimmed
    keepSpace: true
    tooltipText: root.tooltip

    onPressed: function(buttonCode) {
      if (buttonCode === Qt.MiddleButton) root.refresh()
      else if (buttonCode === Qt.RightButton) root.toggleMenu()
      else root.togglePanel()
    }
  }

  Row {
    id: syncOverlay
    anchors.centerIn: button
    spacing: Style.space(4)
    visible: root.state === Model.STATE_SYNCING

    Text {
      id: spinnerGlyph
      textFormat: Text.PlainText
      text: "⟳"
      color: root.bar ? root.bar.barForeground : Commons.Color.foreground
      font.family: root.bar ? root.bar.fontFamily : Style.font.family
      font.pixelSize: Style.font.caption

      RotationAnimator {
        target: spinnerGlyph
        from: 0
        to: 360
        duration: 1000
        loops: Animation.Infinite
        running: root.state === Model.STATE_SYNCING && !Style.reduceMotion
        easing.type: Easing.Linear
      }
    }

    Text {
      textFormat: Text.PlainText
      text: root.syncLabel
      color: root.bar ? root.bar.barForeground : Commons.Color.foreground
      font.family: root.bar ? root.bar.fontFamily : Style.font.family
      font.pixelSize: Style.font.caption
    }
  }

  // Right-click menu. Its owner is a dedicated object so PopupCard's own
  // close() (outside click / Esc) closes the menu, not the panel.
  QtObject {
    id: menuOwner
    function close() { root.menuOpen = false }
  }

  PopupCard {
    id: contextMenu
    anchorItem: button
    bar: root.bar
    owner: menuOwner
    open: root.menuOpen
    contentWidth: contextMenu.fittedContentWidth(Style.space(180))
    contentHeight: contextMenu.fittedContentHeight(menuColumn.implicitHeight)

    Column {
      id: menuColumn
      anchors.fill: parent
      spacing: Style.space(2)

      Button {
        width: menuColumn.width
        leftAlign: true
        text: strings.t("menu.restart")
        foreground: root.bar ? root.bar.barForeground : Commons.Color.foreground
        onClicked: root.restartPlugin()
      }

      Button {
        width: menuColumn.width
        leftAlign: true
        text: strings.t("menu.exit")
        foreground: root.bar ? root.bar.barForeground : Commons.Color.foreground
        onClicked: root.exitPlugin()
      }
    }
  }
}
