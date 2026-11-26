// A box a token is typed into: what is typed is masked, as the TUI's
// connect boxes mask it, and never shown back. Enter is accepted().
import QtQuick

Rectangle {
    id: field
    property alias text: input.text
    property string hint: ""
    signal accepted()
    height: 30
    radius: 6
    color: theme.base
    border.color: input.activeFocus ? theme.accent : theme.surface1
    TextInput {
        id: input
        anchors.fill: parent
        anchors.margins: 7
        color: theme.text
        font.pixelSize: 13
        echoMode: TextInput.Password
        passwordCharacter: "•"
        selectByMouse: true
        clip: true
        onAccepted: field.accepted()
    }
    Text {
        visible: input.text === "" && !input.activeFocus
        x: 8
        y: 7
        text: field.hint
        color: theme.overlay0
        font.pixelSize: 12
    }
}
