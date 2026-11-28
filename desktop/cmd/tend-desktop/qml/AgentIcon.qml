// An agent's mark (agentmarks.js), drawn in a colour: an SVG made here, so
// the theme's colour is the mark's. has is false for an agent with none,
// for whoever shows it to fall back on a letter.
import QtQuick
import "agentmarks.js" as Marks

Image {
    id: icon
    property string kind: ""
    property color colour: theme.text
    readonly property string mark: Marks.svg(kind, "" + colour)
    readonly property bool has: mark !== ""
    width: 16
    height: 16
    sourceSize.width: width * 2
    sourceSize.height: height * 2
    smooth: true
    visible: has
    source: has ? "data:image/svg+xml;utf8," + encodeURIComponent(mark) : ""
}
