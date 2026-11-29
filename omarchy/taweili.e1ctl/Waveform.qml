// SPDX-License-Identifier: GPL-3.0-or-later
// A small bar waveform. `bars` are 0..1 heights; `spikes` are bar indices
// drawn in the accent colour (the recording's real marks).

import QtQuick
import qs.Commons
import qs.Commons as Commons

Canvas {
  id: root

  property var bars: []
  property var spikes: []
  property color barColor: Commons.Color.foreground
  property color spikeColor: Commons.Color.accent

  width: 140
  height: 22

  onPaint: {
    var ctx = getContext("2d")
    ctx.clearRect(0, 0, width, height)
    var n = bars ? bars.length : 0
    if (n === 0) return
    var bw = width / n
    for (var i = 0; i < n; i++) {
      var v = Number(bars[i])
      if (!isFinite(v)) v = 0.2
      v = Math.max(0.06, Math.min(1, v))
      var h = Math.max(1.5, (height - 2) * v)
      var w = Math.max(1, bw * 0.6)
      var x = i * bw + (bw - w) / 2
      var spike = spikes && spikes.indexOf(i) >= 0
      ctx.globalAlpha = spike ? 1 : 0.72
      ctx.fillStyle = spike ? spikeColor : barColor
      ctx.fillRect(x, (height - h) / 2, w, h)
    }
    ctx.globalAlpha = 1
  }

  onBarsChanged: requestPaint()
  onSpikesChanged: requestPaint()
  onBarColorChanged: requestPaint()
  onSpikeColorChanged: requestPaint()
}
