// A web page's icon until the site's own (its favicon) has loaded, or for
// one that has none: a globe, drawn, in the theme's colour.
import QtQuick

Canvas {
    id: globe
    property color tint: theme.accent
    width: 14
    height: 14
    onTintChanged: requestPaint()
    onPaint: {
        var g = getContext("2d")
        g.reset()
        var w = width, h = height, r = Math.min(w, h) / 2 - 0.8
        g.strokeStyle = tint
        g.lineWidth = 1.1
        g.beginPath(); g.ellipse(w / 2 - r, h / 2 - r, 2 * r, 2 * r); g.stroke()
        g.beginPath(); g.ellipse(w / 2 - r * 0.45, h / 2 - r, r * 0.9, 2 * r); g.stroke()
        g.beginPath(); g.moveTo(w / 2 - r, h / 2); g.lineTo(w / 2 + r, h / 2); g.stroke()
    }
}
