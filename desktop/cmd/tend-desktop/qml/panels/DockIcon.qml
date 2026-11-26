// A small icon of the dock's chips, drawn: what each button does, at a
// glance, in the chip's own colour. Drawn with Canvas, QtQuick's own, as
// the files tab's icons are — no icon theme to load, and no module added
// to what the package depends on. name picks the drawing; one not known
// draws nothing.
import QtQuick

Canvas {
    id: icon
    property string name: ""
    property color color: theme.text
    width: 14
    height: 14
    renderStrategy: Canvas.Cooperative
    onNameChanged: requestPaint()
    onColorChanged: requestPaint()

    onPaint: {
        var g = getContext("2d")
        g.reset()
        g.strokeStyle = color
        g.fillStyle = color
        g.lineWidth = 1.4
        g.lineCap = "round"
        g.lineJoin = "round"
        var circle = function (x, y, r, fill) {
            g.beginPath(); g.arc(x, y, r, 0, Math.PI * 2)
            if (fill) g.fill(); else g.stroke()
        }
        var line = function (pts) {
            g.beginPath(); g.moveTo(pts[0], pts[1])
            for (var i = 2; i < pts.length; i += 2) g.lineTo(pts[i], pts[i + 1])
            g.stroke()
        }
        switch (name) {
        case "issue": // an open issue: a ring, a dot inside
            circle(7, 7, 5.3); circle(7, 7, 1.6, true); break
        case "closed": // done: a ring with a tick
            circle(7, 7, 5.3); line([4.6, 7.2, 6.4, 9, 9.6, 5.4]); break
        case "pr": // a pull request: two ends, a line, and the arrow over
            circle(3.5, 3, 1.6); circle(3.5, 11, 1.6); circle(10.5, 11, 1.6)
            line([3.5, 4.6, 3.5, 9.4]); line([10.5, 9.4, 10.5, 5, 8.5, 3]); line([7.6, 3, 9.2, 3]); break
        case "refresh": // read again: an arc with its head
            g.beginPath(); g.arc(7, 7, 5, -Math.PI * 0.35, Math.PI * 1.45); g.stroke()
            line([9.2, 1.4, 10.6, 3.2, 8.6, 4.4]); break
        case "plus":
            line([7, 2.5, 7, 11.5]); line([2.5, 7, 11.5, 7]); break
        case "cancel":
            line([3.5, 3.5, 10.5, 10.5]); line([10.5, 3.5, 3.5, 10.5]); break
        case "person": // assigned to me
            circle(7, 4.6, 2.4); g.beginPath(); g.arc(7, 13.5, 5, Math.PI * 1.12, Math.PI * 1.88); g.stroke(); break
        case "pencil": // created by me
            line([2.5, 11.5, 3, 9, 9.5, 2.5, 11.5, 4.5, 5, 11, 2.5, 11.5]); line([8.2, 3.8, 10.2, 5.8]); break
        case "eye": // review requested
            g.beginPath(); g.moveTo(1.5, 7); g.quadraticCurveTo(7, 1, 12.5, 7); g.quadraticCurveTo(7, 13, 1.5, 7); g.stroke()
            circle(7, 7, 1.8, true); break
        case "merge":
            circle(3.5, 3, 1.6); circle(3.5, 11, 1.6); circle(10.5, 7, 1.6)
            line([3.5, 4.6, 3.5, 9.4]); g.beginPath(); g.moveTo(3.5, 4.6); g.quadraticCurveTo(3.5, 7, 8.9, 7); g.stroke(); break
        case "back":
            line([11.5, 7, 2.8, 7]); line([6.2, 3.4, 2.6, 7, 6.2, 10.6]); break
        case "comment": // a speech bubble
            line([2, 3, 12, 3, 12, 9.5, 6.5, 9.5, 3.5, 12, 3.8, 9.5, 2, 9.5, 2, 3]); break
        case "external": // to the browser
            line([8, 2, 12, 2, 12, 6]); line([12, 2, 6.5, 7.5]); line([10, 8.5, 10, 12, 2, 12, 2, 4, 5.5, 4]); break
        case "branch": // a worktree, a branch
            circle(3.5, 3, 1.6); circle(3.5, 11, 1.6); circle(10.5, 4.5, 1.6)
            line([3.5, 4.6, 3.5, 9.4]); g.beginPath(); g.moveTo(10.5, 6.1); g.quadraticCurveTo(10.5, 9, 3.5, 9.4); g.stroke(); break
        case "agent": // an agent: a four-pointed spark
            g.beginPath(); g.moveTo(7, 1); g.quadraticCurveTo(7.6, 6.4, 13, 7); g.quadraticCurveTo(7.6, 7.6, 7, 13)
            g.quadraticCurveTo(6.4, 7.6, 1, 7); g.quadraticCurveTo(6.4, 6.4, 7, 1); g.fill(); break
        case "context": // to the context buffer: a stack
            line([7, 1.8, 12.5, 4.6, 7, 7.4, 1.5, 4.6, 7, 1.8]); line([1.5, 7.4, 7, 10.2, 12.5, 7.4]); line([1.5, 10, 7, 12.8, 12.5, 10]); break
        case "type": // typed into the pane: a prompt
            line([2, 4, 5.5, 7, 2, 10]); line([7, 11, 12, 11]); break
        case "repo": // a repository: a book
            line([3, 2, 11, 2, 11, 12, 4.5, 12]); g.beginPath(); g.moveTo(3, 2); g.lineTo(3, 11); g.quadraticCurveTo(3, 12, 4.5, 12); g.stroke()
            line([3, 9.5, 11, 9.5]); break
        case "remote": // a remote: a cloud
            g.beginPath(); g.moveTo(3.5, 11); g.quadraticCurveTo(0.8, 11, 1.2, 8.2); g.quadraticCurveTo(1.8, 5.8, 4.3, 6.4)
            g.quadraticCurveTo(5.4, 2.6, 8.8, 3.6); g.quadraticCurveTo(11, 4.6, 10.8, 6.8); g.quadraticCurveTo(13.4, 7.4, 12.6, 9.8)
            g.quadraticCurveTo(12, 11, 10.6, 11); g.closePath(); g.stroke(); break
        case "ignore": // ignored: a circle struck through
            circle(7, 7, 5.3); line([3.3, 10.7, 10.7, 3.3]); break
        case "list": // all of them
            line([4.5, 3.5, 12, 3.5]); line([4.5, 7, 12, 7]); line([4.5, 10.5, 12, 10.5])
            circle(2, 3.5, 0.9, true); circle(2, 7, 0.9, true); circle(2, 10.5, 0.9, true); break
        }
    }
}
