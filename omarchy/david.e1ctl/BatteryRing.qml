// SPDX-License-Identifier: GPL-3.0-or-later
// A small battery ring: track plus an accent arc for the charge level.

import QtQuick
import qs.Commons
import qs.Commons as Commons

Canvas {
  id: root

  property real percent: 0
  property bool charging: false
  property color ringColor: Commons.Color.accent
  property int thickness: 2

  width: 26
  height: 26

  onPaint: {
    var ctx = getContext("2d")
    ctx.clearRect(0, 0, width, height)
    var r = width / 2 - thickness
    var cx = width / 2
    var cy = height / 2
    ctx.lineWidth = thickness
    ctx.lineCap = "round"
    ctx.strokeStyle = Qt.rgba(ringColor.r, ringColor.g, ringColor.b, 0.22)
    ctx.beginPath()
    ctx.arc(cx, cy, r, 0, Math.PI * 2)
    ctx.stroke()

    var p = Math.max(0, Math.min(1, (Number(percent) || 0) / 100))
    if (p > 0) {
      var start = -Math.PI / 2
      ctx.strokeStyle = ringColor
      ctx.beginPath()
      ctx.arc(cx, cy, r, start, start + Math.PI * 2 * p)
      ctx.stroke()
    }
    if (charging) {
      ctx.fillStyle = ringColor
      ctx.beginPath()
      ctx.moveTo(cx + 1.5, cy - 5)
      ctx.lineTo(cx - 2.5, cy + 0.5)
      ctx.lineTo(cx + 0.5, cy + 0.5)
      ctx.lineTo(cx - 1.5, cy + 5)
      ctx.lineTo(cx + 2.5, cy - 0.5)
      ctx.lineTo(cx - 0.5, cy - 0.5)
      ctx.closePath()
      ctx.fill()
    }
  }

  onPercentChanged: requestPaint()
  onRingColorChanged: requestPaint()
  onChargingChanged: requestPaint()
}
