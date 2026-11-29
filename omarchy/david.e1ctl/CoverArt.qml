// SPDX-License-Identifier: GPL-3.0-or-later
// Generated cover tile: a deterministic gradient hashed from the recording
// title, with a glyph on top. No audio is decoded.

import QtQuick
import qs.Commons
import qs.Commons as Commons
import "Model.js" as Model

Rectangle {
  id: root

  property string seed: ""
  property string glyph: "▶"
  property real tileSize: Style.space(46)
  property color foreground: "white"
  property real hue: Model.coverHue(seed)

  width: tileSize
  height: tileSize
  radius: Style.cornerRadius
  gradient: Gradient {
    GradientStop { position: 0.0; color: Qt.hsva(((root.hue + 24) % 360) / 360, 0.48, 0.92, 1) }
    GradientStop { position: 1.0; color: Qt.hsva(root.hue / 360, 0.62, 0.7, 1) }
  }

  Text {
    anchors.centerIn: parent
    textFormat: Text.PlainText
    text: root.glyph
    color: root.foreground
    font.family: Style.font.family
    font.pixelSize: Math.max(10, root.tileSize * 0.42)
    horizontalAlignment: Text.AlignHCenter
    verticalAlignment: Text.AlignVCenter
  }
}
