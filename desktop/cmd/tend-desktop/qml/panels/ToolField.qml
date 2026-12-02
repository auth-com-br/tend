// A line of text typed on a tools' screen: a server to add, a rule, a
// search. Enter says it is done.
import QtQuick

Rectangle {
    id: field
    property alias text: input.text
    property string hint: ""
    // hintFocused keeps the hint while the field is empty and has the focus:
    // a search that has the focus as its screen opens says what it searches.
    property bool hintFocused: false
    // takesArrows hands ↑ ↓ (and Tab, Shift+Tab) to the screen as arrow(by),
    // for a search whose results are chosen from the keyboard. Taken before
    // the TextInput sees them: it uses ↑ and ↓ to move its own cursor to the
    // start and end, and only lets them through once there, so a handler on
    // the field itself missed the first ↑ of every search.
    property bool takesArrows: false
    signal accepted()
    signal edited()
    signal arrow(int by)
    height: 30
    radius: 6
    color: theme.base
    border.color: input.activeFocus ? theme.accent : theme.surface1
    function focusIt() { input.forceActiveFocus() }
    TextInput {
        id: input
        anchors.fill: parent
        anchors.leftMargin: 8
        anchors.rightMargin: 8
        verticalAlignment: TextInput.AlignVCenter
        color: theme.text
        font.pixelSize: 13
        clip: true
        selectByMouse: true
        onAccepted: field.accepted()
        onTextEdited: field.edited()
        Keys.priority: Keys.BeforeItem
        Keys.onPressed: (event) => {
            if (!field.takesArrows) return
            var by = 0
            if (event.key === Qt.Key_Down || event.key === Qt.Key_Tab) by = 1
            else if (event.key === Qt.Key_Up || event.key === Qt.Key_Backtab) by = -1
            if (by === 0) return
            field.arrow(by)
            event.accepted = true
        }
    }
    Text {
        visible: input.text === "" && (field.hintFocused || !input.activeFocus)
        anchors.left: parent.left
        anchors.leftMargin: 8
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        text: field.hint
        color: theme.overlay0
        font.pixelSize: 12
        elide: Text.ElideRight
    }
}
