// SPDX-License-Identifier: GPL-3.0-or-later
// One recording in the library: generated cover, title, meta, a mini
// waveform whose spikes follow the real marks, a state dot and row actions.

import QtQuick
import QtQuick.Layouts
import qs.Commons
import qs.Commons as Commons
import qs.Ui
import "Model.js" as Model

Item {
  id: card

  property var host: null
  property var row: null
  property bool selected: false
  property var tr: null
  property string fontFamily: Style.font.family
  property color foreground: Commons.Color.foreground
  property color accent: Commons.Color.accent
  property color urgent: Commons.Color.urgent
  property color muted: Commons.Color.muted
  property real cardWidth: 380

  width: cardWidth
  implicitHeight: Math.max(Style.space(64), layout.implicitHeight)
  height: implicitHeight

  readonly property string titleText: Model.oneLine(card.row && (card.row.title || card.row.wavPath) || "", 120)
  readonly property bool isRecording: card.row ? Number(card.row.durationSec) <= 0 : false
  readonly property var wave: Model.waveform(card.row && (card.row.title || card.row.id),
    card.row && card.row.marks, card.row && card.row.durationSec, 28)
  readonly property string dotTone: Model.stateDot(card.row && card.row.state)
  readonly property color dotColor: {
    if (card.dotTone === "ok") return card.accent
    if (card.dotTone === "live") return card.urgent
    if (card.dotTone === "bad") return card.urgent
    if (card.dotTone === "warn") return Qt.lighter(card.urgent, 1.7)
    return card.muted
  }
  readonly property string metaText: {
    var parts = []
    if (card.row && card.row.created) parts.push(Model.relativeTime(card.row.created))
    parts.push(Model.formatDuration(card.row && card.row.durationSec))
    if (card.row && card.row.type) parts.push(Model.oneLine(card.row.type, 40))
    if (card.row && card.row.timeUncertain) parts.push(card.tr ? card.tr.t("panel.recordings.timeUncertain") : "")
    return parts.filter(function (p) { return p !== "" }).join(" · ")
  }

  MouseArea {
    anchors.fill: parent
    onClicked: {
      if (!card.host || !card.row) return
      if (card.row.localPath) card.host.playRecording(card.row)
      else card.host.copyRecording(card.row)
    }
  }

  Rectangle {
    id: background
    anchors.fill: parent
    radius: Style.cornerRadius
    color: card.selected ? Style.selectedFill : "transparent"
  }

  RowLayout {
    id: layout
    anchors.fill: parent
    anchors.margins: Style.space(8)
    spacing: Style.space(8)

    CoverArt {
      Layout.alignment: Qt.AlignVCenter
      tileSize: Style.space(46)
      seed: card.row ? (card.row.title || card.row.id) : ""
      glyph: "▶"
    }

    Column {
      Layout.fillWidth: true
      Layout.alignment: Qt.AlignVCenter
      spacing: Style.space(1)

      Text {
        width: parent.width
        textFormat: Text.PlainText
        text: card.titleText
        color: card.foreground
        font.family: card.fontFamily
        font.pixelSize: Style.font.body
        font.bold: true
        elide: Text.ElideRight
      }

      Text {
        width: parent.width
        textFormat: Text.PlainText
        text: card.metaText
        color: card.foreground
        opacity: 0.7
        font.family: card.fontFamily
        font.pixelSize: Style.font.caption
        elide: Text.ElideRight
      }

      Waveform {
        width: Math.min(parent.width, Style.space(140))
        height: Style.space(18)
        bars: card.wave.bars
        spikes: card.wave.spikes
        barColor: card.foreground
        spikeColor: card.accent
      }
    }

    Rectangle {
      Layout.alignment: Qt.AlignVCenter
      width: Style.space(8)
      height: Style.space(8)
      radius: width / 2
      color: card.dotColor
      NumberAnimation on opacity {
        from: 0.3
        to: 1
        duration: 900
        loops: Animation.Infinite
        running: card.isRecording
        easing.type: Easing.InOutSine
      }
    }

    Text {
      Layout.alignment: Qt.AlignVCenter
      textFormat: Text.PlainText
      text: card.tr ? card.tr.t(Model.recordingStateKey(card.row && card.row.state)) : ""
      color: card.foreground
      opacity: 0.7
      font.family: card.fontFamily
      font.pixelSize: Style.font.caption
    }

    PanelActionButton {
      Layout.alignment: Qt.AlignVCenter
      iconText: "⬇"
      tooltipText: card.tr ? card.tr.t("panel.recordings.copy") : ""
      foreground: card.foreground
      fontFamily: card.fontFamily
      onClicked: if (card.host) card.host.copyRecording(card.row)
    }

    PanelActionButton {
      Layout.alignment: Qt.AlignVCenter
      iconText: "❐"
      tooltipText: card.tr ? card.tr.t("panel.recordings.reveal") : ""
      foreground: card.foreground
      fontFamily: card.fontFamily
      enabled: !!(card.row && card.row.localPath)
      onClicked: if (card.host) card.host.revealRecording(card.row)
    }
  }
}
