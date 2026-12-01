// A name or a number of a person, blurred while names are hidden for a
// recording (st.privacy, core/privacy.go). The text is drawn into a texture a
// seventh of its size and stretched back, smoothed: at that size a name is a
// smudge of its colour, which no one reads back (checked rendered, Qt 6.8.3).
// No MultiEffect (6.5+) nor Qt5Compat: this works on any Qt 6 the window builds
// against, and the machine's own Qt is 6.2.
import QtQuick

Text {
    property bool hidden: st.privacy === true
    textFormat: Text.PlainText
    layer.enabled: hidden
    layer.smooth: true
    layer.textureSize: Qt.size(Math.max(1, Math.round(width / 7)), Math.max(1, Math.round(height / 7)))
}
