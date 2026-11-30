// A file's or a folder's icon, drawn: a folder with its tab (open, its
// front leans forward), or a page with its corner folded and its kind
// across it in its kind's colour — no icon theme to load, the same on
// every desktop, and Canvas is QtQuick's own, so no module is added to
// what the package depends on.
// Its own file: the files tab's tree and the window's tabs of files open
// draw the same icon.
import QtQuick

Item {
    id: fi
    // A file's kind: the colour and the short tag its icon carries.
    function kindOf(ext) {
        switch (ext) {
        case "go": case "mod": case "sum": case "go.mod": case "go.sum": return { color: theme.teal, label: "GO" }
        case "rs": return { color: theme.peach, label: "RS" }
        case "js": case "mjs": case "cjs": return { color: theme.yellow, label: "JS" }
        case "jsx": return { color: theme.yellow, label: "JSX" }
        case "ts": return { color: theme.accent, label: "TS" }
        case "tsx": return { color: theme.accent, label: "TSX" }
        case "py": return { color: theme.accent, label: "PY" }
        case "rb": return { color: theme.red, label: "RB" }
        case "java": case "kt": return { color: theme.peach, label: ext.toUpperCase() }
        case "c": case "h": return { color: theme.accent, label: "C" }
        case "cpp": case "cc": case "hpp": return { color: theme.accent, label: "C++" }
        case "php": return { color: theme.accent, label: "PHP" }
        case "html": case "htm": return { color: theme.peach, label: "HTM" }
        case "css": case "scss": return { color: theme.accent, label: "CSS" }
        case "qml": return { color: theme.green, label: "QML" }
        case "json": return { color: theme.yellow, label: "{ }" }
        case "yaml": case "yml": case "toml": return { color: theme.red, label: ext === "toml" ? "TML" : "YML" }
        case "md": case "markdown": return { color: theme.subtext, label: "MD" }
        case "sh": case "bash": case "zsh": return { color: theme.green, label: "SH" }
        case "sql": return { color: theme.yellow, label: "SQL" }
        case "png": case "jpg": case "jpeg": case "gif": case "svg": case "webp": case "ico": return { color: theme.teal, label: "IMG" }
        case "makefile": return { color: theme.peach, label: "MK" }
        case "dockerfile": return { color: theme.accent, label: "DKR" }
        case "lock": return { color: theme.overlay0, label: "LCK" }
        }
        return { color: theme.subtext, label: "" }
    }
    property string name: ""
    property bool dir: false
    property bool expanded: false
    property bool faded: false
    readonly property string ext: {
        var n = name.toLowerCase()
        var i = n.lastIndexOf(".")
        if (n === "makefile" || n === "dockerfile" || n === "license" || n === "go.mod" || n === "go.sum") return n
        return i > 0 ? n.slice(i + 1) : ""
    }
    readonly property var kind: kindOf(ext)
    width: 18
    height: 18
    opacity: faded ? 0.45 : 1

    Canvas {
        id: shape
        anchors.fill: parent
        renderStrategy: Canvas.Cooperative
        readonly property color tint: fi.dir ? theme.yellow : fi.kind.color
        onTintChanged: requestPaint()
        Connections { target: fi; function onExpandedChanged() { shape.requestPaint() } function onDirChanged() { shape.requestPaint() } }
        onPaint: {
            var g = getContext("2d")
            g.reset()
            var c = tint
            var fill = Qt.rgba(c.r, c.g, c.b, 0.22)
            var solid = Qt.rgba(c.r, c.g, c.b, 0.9)
            g.lineJoin = "round"
            g.lineWidth = 1.2
            if (fi.dir) {
                // The back, with its tab.
                g.beginPath()
                g.moveTo(1.5, 4.5)
                g.lineTo(6.5, 4.5)
                g.lineTo(8, 6)
                g.lineTo(16, 6)
                g.quadraticCurveTo(16.5, 6, 16.5, 6.5)
                g.lineTo(16.5, 14.5)
                g.quadraticCurveTo(16.5, 15, 16, 15)
                g.lineTo(2, 15)
                g.quadraticCurveTo(1.5, 15, 1.5, 14.5)
                g.closePath()
                g.fillStyle = fi.expanded ? fill : Qt.rgba(c.r, c.g, c.b, 0.55)
                g.strokeStyle = solid
                g.fill()
                g.stroke()
                if (fi.expanded) {
                    // The front, leaning forward: the folder is open.
                    g.beginPath()
                    g.moveTo(3.5, 8.5)
                    g.lineTo(17.5, 8.5)
                    g.lineTo(15.8, 15)
                    g.lineTo(1.6, 15)
                    g.closePath()
                    g.fillStyle = Qt.rgba(c.r, c.g, c.b, 0.75)
                    g.fill()
                    g.stroke()
                }
            } else {
                // A page, its top right corner folded.
                g.beginPath()
                g.moveTo(3.5, 1.5)
                g.lineTo(10.5, 1.5)
                g.lineTo(14.5, 5.5)
                g.lineTo(14.5, 16.5)
                g.lineTo(3.5, 16.5)
                g.closePath()
                g.fillStyle = fill
                g.strokeStyle = solid
                g.fill()
                g.stroke()
                g.beginPath()
                g.moveTo(10.5, 1.5)
                g.lineTo(10.5, 5.5)
                g.lineTo(14.5, 5.5)
                g.stroke()
            }
        }
    }
    // The kind, as a tag across the page.
    Rectangle {
        visible: !fi.dir && fi.kind.label !== ""
        x: Math.round(9 - width / 2)
        y: 9
        width: Math.max(12, tag.implicitWidth + 4)
        height: 7
        radius: 2
        color: fi.kind.color
        Text {
            id: tag
            anchors.centerIn: parent
            text: fi.kind.label
            color: theme.base
            font.pixelSize: 6
            font.bold: true
        }
    }
}
