// A name or a number of a person, blurred while names are hidden for a
// recording (st.privacy, core/privacy.go). Qt 6.2 has no blur effect of its
// own (MultiEffect is 6.5) and Qt5Compat is not a dependency, so the text is
// drawn into a texture a seventh of its size and stretched back, smoothed:
// at that size a name is a smudge of its colour, which no one reads back.
import QtQuick

Text {
    property bool hidden: st.privacy === true
    textFormat: Text.PlainText
    layer.enabled: hidden
    layer.smooth: true
    layer.textureSize: Qt.size(Math.max(1, Math.round(width / 7)), Math.max(1, Math.round(height / 7)))
}
