// SPDX-License-Identifier: GPL-3.0-or-later
// e1ctl Omarchy plugin — panel: hero, sync, recordings, programs, service.
//
// Thin view over Api.js / Model.js. The bar widget owns the state machine and
// the single sync owner; the panel fetches the heavier lists when it opens.

import QtQuick
import QtQuick.Layouts
import Quickshell
import Quickshell.Io
import qs.Commons
import qs.Commons as Commons
import qs.Ui
import "Api.js" as Api
import "Model.js" as Model

Panel {
  id: panel
  moduleName: "david.e1ctl"
  ipcTarget: "david.e1ctl"
  // The bar widget owns the single IpcHandler for this target.
  manageIpc: false

  Commons.Translations { id: strings; directory: Qt.resolvedUrl("i18n") }

  property var anchorItem: null
  property var hostWidget: null

  // Mirrored from the bar widget.
  property var status: null
  property var jobs: []
  property string transport: "starting"
  property string errorMessage: ""

  // Panel-owned data.
  property var recordings: []
  property var programs: null
  property string recordingsError: ""
  property string programsError: ""
  property bool recordingsLoaded: false
  property bool programsLoaded: false

  property string query: ""
  property string stateFilter: "all"
  property int visibleCount: 50
  property bool dryRun: false
  property int minDuration: Math.max(0, Math.round(Number(setting("minDurationSec", 10)) || 10))
  property var progress: null
  property string noticeText: ""
  property string errorText: ""
  property bool actionBusy: false
  property int selectedRow: -1

  readonly property string server: setting("server", "http://127.0.0.1:8787")
  readonly property string deviceSerial: setting("device", "")
  readonly property var apiSettings: ({ server: server, device: deviceSerial })
  readonly property bool notifyOnSync: setting("notifyOnSync", true)
  readonly property string iconGlyph: setting("icon", "󰍉")

  readonly property color foreground: panel.bar ? panel.bar.barForeground : Commons.Color.foreground
  readonly property color urgent: panel.bar ? panel.bar.urgent : Commons.Color.urgent
  readonly property color accent: Commons.Color.accent
  readonly property string fontFamily: panel.bar ? panel.bar.fontFamily : Style.font.family

  readonly property var filterStates: [
    { key: "all", label: "panel.recordings.all" },
    { key: "copied", label: "panel.recordings.copied" },
    { key: "on-pen", label: "panel.recordings.onPen" },
    { key: "recording", label: "panel.recordings.recording" },
    { key: "too-short", label: "panel.recordings.tooShort" },
    { key: "failed", label: "panel.recordings.failed" }
  ]

  readonly property var sortedRows: {
    var rows = Model.filterRecordings(panel.recordings, { query: panel.query, state: panel.stateFilter })
    return Model.sortRecordings(rows)
  }

  readonly property var displayRows: Model.clipRows(panel.sortedRows, panel.visibleCount)

  readonly property string deviceTitle: {
    var dev = Model.deviceOf(panel.status)
    if (dev) return Model.oneLine(dev.model || dev.sn || "E1", 120)
    if (panel.transport === "offline") return strings.t("panel.offline.title")
    if (panel.transport === "no-device") return strings.t("panel.noDevice.title")
    return strings.t("panel.title")
  }

  readonly property string deviceSN: {
    var dev = Model.deviceOf(panel.status)
    if (dev && dev.sn) return Model.oneLine(dev.sn, 120)
    if (dev && dev.serial) return Model.oneLine(dev.serial, 120)
    return ""
  }

  readonly property string batteryDetail: {
    var dev = Model.deviceOf(panel.status)
    if (!dev) return "--"
    var text = Model.batteryText(dev)
    if (dev.charging) text += " · " + strings.t("panel.hero.charging")
    return text
  }

  readonly property string lastSyncText: {
    if (panel.status && panel.status.lastSync)
      return Model.relativeTime(panel.status.lastSync)
    return strings.t("panel.sync.never")
  }

  readonly property string lastResultText: {
    var summary = panel.hostWidget ? panel.hostWidget.lastSummary : null
    if (summary) return Model.summaryText(summary)
    return strings.t("panel.sync.empty")
  }

  readonly property var heroChips: {
    var chips = []
    var dev = Model.deviceOf(panel.status)
    if (dev) {
      chips.push({ text: strings.t(Model.clockLabel(dev.clock)),
                   tone: (dev.clock === "synced" || dev.clock === "rtc_ok") ? "ok" : "warn" })
      if (typeof dev.freeBytes === "number")
        chips.push({ text: strings.t("panel.hero.free") + " " + Model.formatBytes(dev.freeBytes),
                     tone: dev.freeBytes < Model.LOW_FREE_BYTES ? "warn" : "ok" })
      if (dev.firmware) chips.push({ text: Model.oneLine(dev.firmware, 60), tone: "plain" })
      if (dev.ssid) chips.push({ text: Model.oneLine(dev.ssid, 60), tone: "plain" })
    }
    var programs = panel.programs
    if (programs) {
      chips.push({ text: strings.t("panel.programs.clock") + " · " + strings.t(Model.programLabel(programs.clock)),
                   tone: programs.clock === "current" ? "ok" : (programs.clock === "outdated" ? "warn" : "plain") })
      chips.push({ text: strings.t("panel.programs.uploader") + " · " + strings.t(Model.programLabel(programs.uploader)),
                   tone: programs.uploader === "current" ? "ok" : (programs.uploader === "outdated" ? "warn" : "plain") })
      chips.push({ text: strings.t("panel.programs.hook") + " · " + strings.t(Model.programLabel(programs.hook)),
                   tone: programs.hook === "current" ? "ok" : (programs.hook === "outdated" ? "warn" : "plain") })
    }
    return chips
  }

  readonly property var programRows: {
    var value = panel.programs
    if (!value) return []
    return [
      { kind: "clock", label: strings.t("panel.programs.clock"), state: value.clock,
        running: !!value.clockRunning, version: "", canStart: true },
      { kind: "uploader", label: strings.t("panel.programs.uploader"), state: value.uploader,
        running: !!value.uploaderRunning, version: value.uploaderVersion || "", canStart: true },
      { kind: "hook", label: strings.t("panel.programs.hook"), state: value.hook,
        running: false, version: "", canStart: false }
    ]
  }

  function chipColor(tone) {
    if (tone === "warn") return Qt.rgba(panel.urgent.r, panel.urgent.g, panel.urgent.b, 0.18)
    if (tone === "ok") return Qt.rgba(panel.accent.r, panel.accent.g, panel.accent.b, 0.15)
    return Style.normalFill
  }

  function chipForeground(tone) {
    if (tone === "warn") return panel.urgent
    if (tone === "ok") return panel.accent
    return panel.foreground
  }

  // ------------------------------------------------------------ data intake
  function applyStatus(value, jobs) {
    panel.status = value
    if (jobs) panel.jobs = jobs
    if (value && !panel.programsLoaded) panel.fetchPrograms()
  }

  function applyTransport(nextTransport, message, jobs) {
    panel.transport = nextTransport
    panel.errorMessage = message || ""
    if (jobs) panel.jobs = jobs
    if (nextTransport !== "ok") {
      panel.programs = null
      panel.recordings = []
    }
    panel.errorText = ""
  }

  function applyJobs(jobs) {
    panel.jobs = jobs
    if (panel.selectedRow >= panel.displayRows.length) panel.selectedRow = -1
  }

  function applyProgress(value) {
    panel.progress = value
  }

  function onSyncStarted(jobId) {
    panel.progress = null
    panel.noticeText = strings.t("panel.notice.started")
    panel.errorText = ""
  }

  function onJobFinished(jobState, error, jobs) {
    panel.jobs = jobs || panel.jobs
    panel.progress = null
    panel.selectedRow = -1
    if (jobState === "failed") panel.errorText = Model.oneLine(error, 300)
    panel.fetchRecordings()
  }

  function refreshAll() {
    panel.errorText = ""
    panel.noticeText = ""
    panel.fetchRecordings()
    if (!panel.programsLoaded) panel.fetchPrograms()
    if (panel.hostWidget && panel.hostWidget.refresh) panel.hostWidget.refresh()
  }

  function fetchRecordings() {
    if (recordingsProc.running) return
    recordingsProc.command = Api.get(panel.apiSettings,
      Api.recordingsPath(panel.apiSettings, { limit: 200 }), 6)
    recordingsProc.running = true
  }

  Process {
    id: recordingsProc
    stdout: StdioCollector { id: recordingsOut; waitForEnd: true }
    stderr: StdioCollector { id: recordingsErr; waitForEnd: true }

    onExited: function(code) {
      panel.recordingsLoaded = true
      if (code !== 0) {
        panel.recordings = []
        panel.recordingsError = Model.oneLine(recordingsErr.text || recordingsOut.text, 300)
        return
      }
      var resp = Api.splitResponse(recordingsOut.text)
      var value = Api.parseJson(resp.body)
      if (resp.code === 200 && Array.isArray(value)) {
        panel.recordings = Model.clipRows(value, 200)
        panel.recordingsError = ""
      } else if (resp.code === 502) {
        panel.recordings = []
        panel.recordingsError = Api.parseError(resp.body)
      } else {
        panel.recordings = []
        panel.recordingsError = Api.parseError(resp.body) || ("HTTP " + resp.code)
      }
    }
  }

  function fetchPrograms() {
    if (programsProc.running) return
    programsProc.command = Api.get(panel.apiSettings, Api.programsPath(panel.apiSettings), 6)
    programsProc.running = true
  }

  Process {
    id: programsProc
    stdout: StdioCollector { id: programsOut; waitForEnd: true }
    stderr: StdioCollector { id: programsErr; waitForEnd: true }

    onExited: function(code) {
      panel.programsLoaded = true
      if (code !== 0) {
        panel.programs = null
        panel.programsError = Model.oneLine(programsErr.text || programsOut.text, 300)
        return
      }
      var resp = Api.splitResponse(programsOut.text)
      var value = Api.parseJson(resp.body)
      if (resp.code === 200 && value) {
        panel.programs = value
        panel.programsError = ""
      } else if (resp.code === 502) {
        panel.programs = null
        panel.programsError = Api.parseError(resp.body)
      } else {
        panel.programs = null
        panel.programsError = Api.parseError(resp.body) || ("HTTP " + resp.code)
      }
    }
  }

  // ------------------------------------------------------------------ sync
  function startSync() {
    if (panel.actionBusy) return
    panel.noticeText = ""
    panel.errorText = ""
    if (panel.hostWidget && panel.hostWidget.startSync)
      panel.hostWidget.startSync(panel.minDuration, panel.dryRun)
  }

  function stepMinDuration(delta) {
    var next = panel.minDuration + delta
    panel.minDuration = Math.max(0, Math.min(3600, Math.round(next / 5) * 5))
  }

  // -------------------------------------------------------------- programs
  function programAction(kind, action) {
    if (panel.actionBusy) return
    panel.actionBusy = true
    panel.errorText = ""
    panel.noticeText = ""
    var path = "/v1/programs/" + kind + "/" + action
    programProc.command = action === "uninstall"
      ? Api.del(panel.apiSettings, path, 30)
      : Api.post(panel.apiSettings, path, {}, 30)
    programProc.running = true
  }

  Process {
    id: programProc
    stdout: StdioCollector { id: programOut; waitForEnd: true }
    stderr: StdioCollector { id: programErr; waitForEnd: true }

    onExited: function(code) {
      panel.actionBusy = false
      if (code !== 0) {
        panel.errorText = Model.oneLine(programErr.text || programOut.text, 300)
      } else {
        panel.noticeText = Model.oneLine(programOut.text, 300)
        panel.programsLoaded = false
        panel.fetchPrograms()
      }
    }
  }

  // ------------------------------------------------------------ recordings
  function expandHome(path) {
    var s = String(path || "")
    if (s.indexOf("~/") === 0) return Quickshell.env("HOME") + s.substring(1)
    return s
  }

  function playRecording(row) {
    if (!row || !row.localPath) return
    Quickshell.execDetached(["xdg-open", panel.expandHome(row.localPath)])
  }

  function revealRecording(row) {
    if (!row || !row.localPath) return
    var path = panel.expandHome(row.localPath)
    var dir = path.substring(0, path.lastIndexOf("/"))
    Quickshell.execDetached(["xdg-open", dir === "" ? "." : dir])
  }

  // Until POST /v1/recordings/{id}/pull exists, Copy shells out to e1ctl.
  // e1ctl is the single sync owner only when the HTTP route is unavailable.
  function copyRecording(row) {
    if (!row || !row.id) return
    panel.noticeText = strings.t("panel.recordings.copyHint")
    Quickshell.execDetached(["e1ctl", "pull", String(row.id)])
  }

  // -------------------------------------------------------------- keyboard
  function moveCursor(dx, dy) {
    var n = panel.displayRows.length
    if (n === 0) {
      panel.selectedRow = -1
      return
    }
    var next = panel.selectedRow + dy
    panel.selectedRow = Math.max(-1, Math.min(n - 1, next))
  }

  function activateCursor() {
    if (panel.selectedRow < 0 || panel.selectedRow >= panel.displayRows.length) return
    var row = panel.displayRows[panel.selectedRow]
    if (row.localPath) panel.playRecording(row)
    else panel.copyRecording(row)
  }

  // ------------------------------------------------------------------ view
  readonly property string syncProgressText: {
    var p = panel.progress
    if (!p) return ""
    if (p.file) return strings.t("panel.sync.copying") + " " + p.file + " (" + p.done + "/" + p.total + ")"
    return strings.t("panel.sync.now") + "…"
  }

  onOpenedChanged: {
    if (opened) panel.refreshAll()
    else if (panel.hostWidget && panel.hostWidget.refresh) panel.hostWidget.refresh()
  }

  KeyboardPanel {
    id: panelWindow
    anchorItem: panel.anchorItem
    owner: panel.bar
    bar: panel.bar
    open: panel.opened
    focusTarget: keyCatcher
    contentWidth: panelWindow.fittedContentWidth(Style.space(400))
    contentHeight: panelWindow.fittedContentHeight(content.implicitHeight)

    PanelKeyCatcher {
      id: keyCatcher
      anchors.fill: parent
      blocked: filterField.activeFocus
      onCloseRequested: panel.close()
      onTabRequested: function(direction) { panel.switchPanel(direction) }
      onMoveRequested: function(dx, dy) { panel.moveCursor(dx, dy) }
      onActivateRequested: panel.activateCursor()
      onTextKey: function(text) {
        if (text === "s" || text === "S") panel.startSync()
        else if (text === "r" || text === "R") panel.refreshAll()
        else if (text === "/") filterField.forceActiveFocus()
        else if (text === "d" || text === "D") panel.dryRun = !panel.dryRun
      }

      Flickable {
        id: panelScroll
        anchors.fill: parent
        contentWidth: content.width
        contentHeight: content.implicitHeight
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        interactive: contentHeight > height || contentWidth > width

        Column {
          id: content
          width: panelScroll.width
          spacing: Style.space(8)

          // ----------------------------------------------------------- hero
          PanelHero {
            width: parent.width
            title: panel.deviceTitle
            meta: panel.deviceSN
            detail: panel.batteryDetail
            foreground: panel.foreground
            fontFamily: panel.fontFamily
            iconComponent: Component {
              Text {
                textFormat: Text.PlainText
                text: panel.iconGlyph
                color: panel.accent
                font.family: panel.fontFamily
                font.pixelSize: Style.font.display
              }
            }
          }

          Flow {
            width: content.width
            spacing: Style.space(6)
            Repeater {
              model: panel.heroChips
              delegate: Rectangle {
                width: chipText.implicitWidth + Style.space(10)
                height: chipText.implicitHeight + Style.space(6)
                radius: Style.cornerRadius
                color: panel.chipColor(modelData.tone)
                Text {
                  id: chipText
                  anchors.centerIn: parent
                  textFormat: Text.PlainText
                  text: modelData.text
                  color: panel.chipForeground(modelData.tone)
                  font.family: panel.fontFamily
                  font.pixelSize: Style.font.caption
                }
              }
            }
          }

          // ------------------------------------------------------ last sync
          RowLayout {
            width: parent.width
            spacing: Style.space(8)
            Text {
              Layout.alignment: Qt.AlignVCenter
              textFormat: Text.PlainText
              text: strings.t("panel.hero.lastSync") + ": " + panel.lastSyncText
              color: panel.foreground
              opacity: 0.8
              font.family: panel.fontFamily
              font.pixelSize: Style.font.caption
              elide: Text.ElideRight
              Layout.fillWidth: true
            }
            Text {
              Layout.alignment: Qt.AlignVCenter
              textFormat: Text.PlainText
              text: strings.t("panel.hero.recordings") + ": "
                + (panel.status && typeof panel.status.recordingCount === "number"
                  ? Commons.I18n.formatNumber(panel.status.recordingCount) : "--")
              color: panel.foreground
              opacity: 0.8
              font.family: panel.fontFamily
              font.pixelSize: Style.font.caption
            }
          }

          PanelSeparator { width: parent.width; foreground: panel.foreground }

          // ---------------------------------------------------------- sync
          PanelSectionHeader {
            width: parent.width
            text: strings.t("panel.sync.title")
            foreground: panel.foreground
            fontFamily: panel.fontFamily
          }

          Button {
            width: parent.width
            text: strings.t("panel.sync.now")
            foreground: panel.foreground
            fontFamily: panel.fontFamily
            active: panel.progress !== null
            onClicked: panel.startSync()
          }

          Rectangle {
            width: parent.width
            height: Style.space(6)
            radius: height / 2
            color: Qt.rgba(panel.foreground.r, panel.foreground.g, panel.foreground.b, 0.15)
            visible: panel.progress !== null
            Rectangle {
              width: parent.width * (panel.progress && panel.progress.total > 0
                ? Math.min(1, panel.progress.done / panel.progress.total) : 0)
              height: parent.height
              radius: parent.radius
              color: panel.accent
            }
          }

          Text {
            width: parent.width
            visible: panel.progress !== null && panel.syncProgressText !== ""
            textFormat: Text.PlainText
            text: panel.syncProgressText
            color: panel.foreground
            font.family: panel.fontFamily
            font.pixelSize: Style.font.caption
            elide: Text.ElideRight
          }

          Toggle {
            width: parent.width
            label: strings.t("panel.sync.dryRun")
            checked: panel.dryRun
            foreground: panel.foreground
            accent: panel.accent
            fontFamily: panel.fontFamily
            onClicked: panel.dryRun = !panel.dryRun
          }

          RowLayout {
            width: parent.width
            spacing: Style.space(8)
            Text {
              Layout.fillWidth: true
              Layout.alignment: Qt.AlignVCenter
              textFormat: Text.PlainText
              text: strings.t("panel.sync.minDuration") + ": " + panel.minDuration + strings.t("panel.sync.seconds")
              color: panel.foreground
              font.family: panel.fontFamily
              font.pixelSize: Style.font.body
              elide: Text.ElideRight
            }
            PanelActionButton {
              Layout.alignment: Qt.AlignVCenter
              iconText: "−"
              tooltipText: "−"
              foreground: panel.foreground
              fontFamily: panel.fontFamily
              enabled: panel.minDuration >= 5
              onClicked: panel.stepMinDuration(-5)
            }
            PanelActionButton {
              Layout.alignment: Qt.AlignVCenter
              iconText: "+"
              tooltipText: "+"
              foreground: panel.foreground
              fontFamily: panel.fontFamily
              onClicked: panel.stepMinDuration(5)
            }
            PanelActionButton {
              Layout.alignment: Qt.AlignVCenter
              iconText: "✕"
              tooltipText: strings.t("panel.sync.cancelUnavailable")
              foreground: panel.foreground
              fontFamily: panel.fontFamily
              enabled: false
            }
          }

          Text {
            width: parent.width
            textFormat: Text.PlainText
            text: strings.t("panel.sync.lastResult") + ": " + panel.lastResultText
            color: panel.foreground
            opacity: 0.8
            font.family: panel.fontFamily
            font.pixelSize: Style.font.caption
            wrapMode: Text.WordWrap
          }

          Repeater {
            model: Model.clipRows(panel.jobs, 5)
            RowLayout {
              width: content.width
              spacing: Style.space(8)
              Text {
                Layout.alignment: Qt.AlignVCenter
                textFormat: Text.PlainText
                text: strings.t(Model.jobLabel(modelData.State || modelData.state))
                color: (modelData.State || modelData.state) === "failed" ? panel.urgent : panel.accent
                font.family: panel.fontFamily
                font.pixelSize: Style.font.caption
              }
              Text {
                Layout.fillWidth: true
                Layout.alignment: Qt.AlignVCenter
                textFormat: Text.PlainText
                text: Model.relativeTime(modelData.Created || modelData.created)
                color: panel.foreground
                opacity: 0.7
                font.family: panel.fontFamily
                font.pixelSize: Style.font.caption
                elide: Text.ElideRight
              }
            }
          }

          PanelSeparator { width: parent.width; foreground: panel.foreground }

          // ---------------------------------------------------- recordings
          PanelSectionHeader {
            width: parent.width
            text: strings.t("panel.recordings.title")
            foreground: panel.foreground
            fontFamily: panel.fontFamily
          }

          Item {
            width: parent.width
            height: Style.space(30)

            FilterInput {
              id: filterField
              anchors.fill: parent
              keyHandler: keyCatcher
              color: panel.foreground
              font.family: panel.fontFamily
              font.pixelSize: Style.font.body
              text: panel.query
              onTextChanged: panel.query = text
            }

            // QtQuick's TextInput has no placeholderText in Qt 6; draw the
            // hint ourselves and hide it once the field has text or focus.
            Text {
              anchors.left: parent.left
              anchors.leftMargin: Style.space(4)
              anchors.verticalCenter: parent.verticalCenter
              visible: panel.query === "" && !filterField.activeFocus
              textFormat: Text.PlainText
              text: strings.t("panel.recordings.filter")
              color: panel.foreground
              opacity: 0.5
              font.family: panel.fontFamily
              font.pixelSize: Style.font.body
            }
          }

          Flow {
            width: content.width
            spacing: Style.space(6)
            Repeater {
              model: panel.filterStates
              delegate: Button {
                text: strings.t(modelData.label)
                active: panel.stateFilter === modelData.key
                foreground: panel.foreground
                fontFamily: panel.fontFamily
                fontSize: Style.font.caption
                onClicked: {
                  panel.stateFilter = modelData.key
                  panel.selectedRow = -1
                }
              }
            }
          }

          Text {
            width: parent.width
            visible: panel.recordingsError !== ""
            textFormat: Text.PlainText
            text: panel.recordingsError
            color: panel.urgent
            font.family: panel.fontFamily
            font.pixelSize: Style.font.caption
            wrapMode: Text.WordWrap
          }

          Text {
            width: parent.width
            visible: panel.recordingsError === "" && panel.displayRows.length === 0
            textFormat: Text.PlainText
            text: panel.query !== "" || panel.stateFilter !== "all"
              ? strings.t("panel.recordings.emptyFiltered")
              : strings.t("panel.recordings.empty")
            color: panel.foreground
            opacity: 0.7
            font.family: panel.fontFamily
            font.pixelSize: Style.font.caption
          }

          Repeater {
            model: panel.displayRows
            delegate: Rectangle {
              width: content.width
              height: Math.max(Style.space(30), rowLayout.implicitHeight + Style.space(8))
              radius: Style.cornerRadius
              color: panel.selectedRow === index ? Style.selectedFill : "transparent"

              RowLayout {
                id: rowLayout
                anchors.fill: parent
                anchors.margins: Style.space(4)
                spacing: Style.space(8)

                Column {
                  Layout.fillWidth: true
                  Layout.alignment: Qt.AlignVCenter
                  spacing: 0
                  Text {
                    width: parent.width
                    textFormat: Text.PlainText
                    text: modelData.title || modelData.wavPath || modelData.id || ""
                    color: panel.foreground
                    font.family: panel.fontFamily
                    font.pixelSize: Style.font.body
                    elide: Text.ElideRight
                  }
                  Text {
                    width: parent.width
                    textFormat: Text.PlainText
                    text: Model.relativeTime(modelData.created) + " · "
                      + Model.formatDuration(modelData.durationSec) + " · "
                      + strings.t(Model.recordingStateKey(modelData.state))
                      + (modelData.localPath ? " · " + strings.t("panel.recordings.local") : "")
                    color: panel.foreground
                    opacity: 0.7
                    font.family: panel.fontFamily
                    font.pixelSize: Style.font.caption
                    elide: Text.ElideRight
                  }
                }

                PanelActionButton {
                  Layout.alignment: Qt.AlignVCenter
                  iconText: "▶"
                  tooltipText: strings.t("panel.recordings.play")
                  foreground: panel.foreground
                  fontFamily: panel.fontFamily
                  enabled: !!modelData.localPath
                  onClicked: panel.playRecording(modelData)
                }
                PanelActionButton {
                  Layout.alignment: Qt.AlignVCenter
                  iconText: "⬇"
                  tooltipText: strings.t("panel.recordings.copy")
                  foreground: panel.foreground
                  fontFamily: panel.fontFamily
                  onClicked: panel.copyRecording(modelData)
                }
                PanelActionButton {
                  Layout.alignment: Qt.AlignVCenter
                  iconText: "❐"
                  tooltipText: strings.t("panel.recordings.reveal")
                  foreground: panel.foreground
                  fontFamily: panel.fontFamily
                  enabled: !!modelData.localPath
                  onClicked: panel.revealRecording(modelData)
                }
              }
            }
          }

          Button {
            width: parent.width
            visible: panel.sortedRows.length > panel.visibleCount
            text: strings.t("panel.recordings.showMore")
            foreground: panel.foreground
            fontFamily: panel.fontFamily
            fontSize: Style.font.caption
            onClicked: panel.visibleCount = panel.visibleCount + 50
          }

          PanelSeparator { width: parent.width; foreground: panel.foreground }

          // ------------------------------------------------------ programs
          PanelSectionHeader {
            width: parent.width
            text: strings.t("panel.programs.title")
            foreground: panel.foreground
            fontFamily: panel.fontFamily
          }

          Text {
            width: parent.width
            visible: panel.programsError !== ""
            textFormat: Text.PlainText
            text: panel.programsError
            color: panel.urgent
            font.family: panel.fontFamily
            font.pixelSize: Style.font.caption
            wrapMode: Text.WordWrap
          }

          Text {
            width: parent.width
            visible: panel.programsError === "" && panel.programRows.length === 0
            textFormat: Text.PlainText
            text: strings.t("panel.programs.empty")
            color: panel.foreground
            opacity: 0.7
            font.family: panel.fontFamily
            font.pixelSize: Style.font.caption
          }

          Repeater {
            model: panel.programRows
            delegate: Column {
              width: content.width
              spacing: Style.space(4)

              RowLayout {
                width: parent.width
                spacing: Style.space(8)
                Text {
                  Layout.fillWidth: true
                  Layout.alignment: Qt.AlignVCenter
                  textFormat: Text.PlainText
                  text: modelData.label
                  color: panel.foreground
                  font.family: panel.fontFamily
                  font.pixelSize: Style.font.body
                  elide: Text.ElideRight
                }
                Rectangle {
                  Layout.alignment: Qt.AlignVCenter
                  width: Style.space(8)
                  height: Style.space(8)
                  radius: width / 2
                  color: modelData.running ? panel.accent : "transparent"
                  visible: modelData.running
                }
                Text {
                  Layout.alignment: Qt.AlignVCenter
                  textFormat: Text.PlainText
                  text: strings.t(Model.programLabel(modelData.state))
                  color: panel.chipForeground(modelData.state === "current" ? "ok"
                    : (modelData.state === "outdated" ? "warn" : "plain"))
                  font.family: panel.fontFamily
                  font.pixelSize: Style.font.caption
                }
                Text {
                  Layout.alignment: Qt.AlignVCenter
                  visible: modelData.version !== ""
                  textFormat: Text.PlainText
                  text: strings.t("panel.programs.version") + " " + modelData.version
                  color: panel.foreground
                  opacity: 0.7
                  font.family: panel.fontFamily
                  font.pixelSize: Style.font.caption
                }
              }

              RowLayout {
                width: parent.width
                spacing: Style.space(6)
                Button {
                  text: modelData.state === "missing" ? strings.t("panel.programs.install")
                    : strings.t("panel.programs.update")
                  foreground: panel.foreground
                  fontFamily: panel.fontFamily
                  fontSize: Style.font.caption
                  enabled: !panel.actionBusy
                  onClicked: panel.programAction(modelData.kind, "install")
                }
                Button {
                  visible: modelData.canStart
                  text: strings.t("panel.programs.start")
                  foreground: panel.foreground
                  fontFamily: panel.fontFamily
                  fontSize: Style.font.caption
                  enabled: !panel.actionBusy && !modelData.running
                  onClicked: panel.programAction(modelData.kind, "start")
                }
                Button {
                  text: strings.t("panel.programs.uninstall")
                  foreground: panel.foreground
                  fontFamily: panel.fontFamily
                  fontSize: Style.font.caption
                  enabled: !panel.actionBusy && modelData.state !== "missing"
                  onClicked: panel.programAction(modelData.kind, "uninstall")
                }
              }

              Text {
                width: parent.width
                visible: modelData.kind === "uploader"
                textFormat: Text.PlainText
                text: strings.t("panel.programs.uploaderHint")
                color: panel.foreground
                opacity: 0.6
                font.family: panel.fontFamily
                font.pixelSize: Style.font.caption
                wrapMode: Text.WordWrap
              }
            }
          }

          PanelSeparator { width: parent.width; foreground: panel.foreground }

          // ------------------------------------------------------- service
          PanelSectionHeader {
            width: parent.width
            text: strings.t("panel.service.title")
            foreground: panel.foreground
            fontFamily: panel.fontFamily
          }

          Text {
            width: parent.width
            visible: panel.transport === "offline"
            textFormat: Text.PlainText
            text: strings.t("panel.offline.body")
            color: panel.foreground
            font.family: panel.fontFamily
            font.pixelSize: Style.font.body
            wrapMode: Text.WordWrap
          }

          Text {
            width: parent.width
            visible: panel.transport === "no-device"
            textFormat: Text.PlainText
            text: panel.errorMessage !== "" ? Model.oneLine(panel.errorMessage, 500)
              : strings.t("panel.noDevice.advice")
            color: panel.foreground
            opacity: 0.8
            font.family: panel.fontFamily
            font.pixelSize: Style.font.caption
            wrapMode: Text.WordWrap
          }

          RowLayout {
            width: parent.width
            spacing: Style.space(8)
            visible: panel.transport === "offline"
            Button {
              Layout.fillWidth: true
              text: strings.t("panel.startService")
              foreground: panel.foreground
              fontFamily: panel.fontFamily
              onClicked: {
                if (panel.hostWidget && panel.hostWidget.startService) panel.hostWidget.startService()
              }
            }
            Button {
              Layout.fillWidth: true
              text: strings.t("panel.retry")
              foreground: panel.foreground
              fontFamily: panel.fontFamily
              onClicked: panel.refreshAll()
            }
          }

          // ------------------------------------------------------ feedback
          Text {
            width: parent.width
            visible: panel.noticeText !== ""
            textFormat: Text.PlainText
            text: panel.noticeText
            color: panel.accent
            font.family: panel.fontFamily
            font.pixelSize: Style.font.caption
            wrapMode: Text.WordWrap
          }

          Text {
            width: parent.width
            visible: panel.errorText !== ""
            textFormat: Text.PlainText
            text: panel.errorText
            color: panel.urgent
            font.family: panel.fontFamily
            font.pixelSize: Style.font.caption
            wrapMode: Text.WordWrap
          }

          Text {
            width: parent.width
            textFormat: Text.PlainText
            text: strings.t("panel.keyboard.hint")
            color: panel.foreground
            opacity: 0.5
            font.family: panel.fontFamily
            font.pixelSize: Style.font.caption
          }
        }
      }
    }
  }
}
