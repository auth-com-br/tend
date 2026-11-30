// A terminal's icon, for one with no agent in it — a shell: a prompt in a
// box, drawn here, so it is the theme's on a light and a dark window. With
// letter set, an agent with no mark of its own (Aider, Amp…) by its
// initial, in the same box.
import QtQuick

Rectangle {
    property string letter: ""
    property color tint: theme.subtext
    width: 14
    height: 14
    radius: 3
    color: "transparent"
    border.width: 1
    border.color: Qt.rgba(tint.r, tint.g, tint.b, 0.7)
    Text {
        anchors.centerIn: parent
        text: parent.letter !== "" ? parent.letter.charAt(0).toUpperCase() : ">_"
        color: parent.tint
        font.pixelSize: parent.letter !== "" ? Math.round(parent.height * 0.62) : Math.round(parent.height * 0.5)
        font.bold: true
    }
}
