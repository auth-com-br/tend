// F2's box: a request to another agent of the session (core/relay.go).
// @ lists the agents of every space; Enter sends the request and leaves
// the agent one is in alone; Ctrl+Enter sends it and has the server bring
// the answer back to the agent one is in. Shift+Enter is a new line.
//
// The box is open while the core says so (st.sendBox), so the window's
// state is the one place that knows: F2, the palette and an agent's menu
// all open it there.
import QtQuick
import Tend 1.0

Rectangle {
    id: box
    color: Qt.rgba(0, 0, 0, 0.45)
    property var sb: st.sendBox || ({ targets: [] })
    // picked is the agent the request is for, by pane; an agent's menu
    // opens the box with it picked.
    property real picked: sb.to || 0
    // The @ being typed: where it starts in the text, and what follows it.
    property int atStart: -1
    property string atQuery: ""
    property int selected: 0
    property string localError: ""

    function close() { Bridge.call("sendbox.close", {}) }
    function target(pane) {
        var ts = sb.targets || []
        for (var i = 0; i < ts.length; i++) if (ts[i].pane === pane) return ts[i]
        return null
    }
    function nameOf(t) { return t.name || t.agent }
    property var matches: {
        if (atStart < 0) return []
        var q = atQuery.toLowerCase()
        var found = (sb.targets || []).filter(function (t) {
            return q === "" || (nameOf(t) + " " + t.agent + " " + t.space).toLowerCase().indexOf(q) >= 0
        })
        // The agent one is in last, where the keys do not reach it: it is
        // listed so as not to be looked for, not to be picked.
        return found.filter(function (t) { return !t.self }).concat(found.filter(function (t) { return t.self }))
    }
    property int pickable: matches.filter(function (t) { return !t.self }).length
    // The @ under the cursor: at the start or after a space, with no space
    // between it and the cursor.
    function findAt() {
        var upto = input.text.slice(0, input.cursorPosition)
        var at = upto.lastIndexOf("@")
        if (at < 0 || (at > 0 && !/\s/.test(upto[at - 1])) || /\s/.test(upto.slice(at + 1))) {
            atStart = -1
            return
        }
        atStart = at
        atQuery = upto.slice(at + 1)
        selected = 0
    }
    function pick(t) {
        if (!t || t.self) return
        picked = t.pane
        // The @name typed is the choice, not part of the request.
        var end = atStart + 1 + atQuery.length
        input.remove(atStart, end)
        atStart = -1
        localError = ""
    }
    function send(reply) {
        var text = input.text.trim()
        if (!picked) { localError = "pick an agent with @ first"; return }
        if (text === "") { localError = "write what to ask"; return }
        localError = ""
        Bridge.call("relay.send", { to: picked, text: text, reply: reply })
    }

    MouseArea { anchors.fill: parent; onPressed: box.close() }

    Rectangle {
        id: card
        anchors.horizontalCenter: parent.horizontalCenter
        y: 80
        width: Math.min(parent.width - 80, 640)
        height: body.height + 28
        radius: 10
        color: theme.mantle
        border.color: theme.surface1
        MouseArea { anchors.fill: parent }

        Column {
            id: body
            x: 16
            y: 14
            width: parent.width - 32
            spacing: 10

            Text {
                text: "Send to an agent"
                color: theme.overlay1
                font.pixelSize: 12
                font.bold: true
            }

            // The agent picked: who, where, what it is doing.
            Rectangle {
                visible: !!box.target(box.picked)
                width: chip.implicitWidth + 36
                height: 26
                radius: 13
                color: theme.surface0
                Text {
                    id: chip
                    x: 10
                    anchors.verticalCenter: parent.verticalCenter
                    property var t: box.target(box.picked)
                    text: t ? "@" + box.nameOf(t) + "  ▸  " + t.space + " · " + (t.stateText || t.state) : ""
                    color: theme.text
                    font.pixelSize: 13
                }
                Text {
                    anchors.right: parent.right
                    anchors.rightMargin: 10
                    anchors.verticalCenter: parent.verticalCenter
                    text: "×"
                    color: theme.overlay1
                    font.pixelSize: 14
                    MouseArea { anchors.fill: parent; anchors.margins: -4; onClicked: box.picked = 0 }
                }
            }

            TextEdit {
                id: input
                width: parent.width
                height: Math.max(48, Math.min(contentHeight, 220))
                wrapMode: TextEdit.Wrap
                color: theme.text
                selectionColor: theme.surface2
                font.pixelSize: 15
                focus: true
                Component.onCompleted: forceActiveFocus()
                onTextChanged: box.findAt()
                onCursorPositionChanged: box.findAt()
                Keys.onPressed: function (e) {
                    var listing = box.atStart >= 0 && box.pickable > 0
                    if (e.key === Qt.Key_Escape) {
                        if (box.atStart >= 0) box.atStart = -1
                        else box.close()
                        e.accepted = true
                    } else if (listing && e.key === Qt.Key_Down) {
                        box.selected = Math.min(box.pickable - 1, box.selected + 1)
                        e.accepted = true
                    } else if (listing && e.key === Qt.Key_Up) {
                        box.selected = Math.max(0, box.selected - 1)
                        e.accepted = true
                    } else if (listing && (e.key === Qt.Key_Tab || ((e.key === Qt.Key_Return || e.key === Qt.Key_Enter) && !(e.modifiers & Qt.ShiftModifier)))) {
                        box.pick(box.matches[box.selected])
                        e.accepted = true
                    } else if (e.key === Qt.Key_Return || e.key === Qt.Key_Enter) {
                        if (e.modifiers & Qt.ShiftModifier) return // a new line
                        box.send(!!(e.modifiers & Qt.ControlModifier))
                        e.accepted = true
                    }
                }
                Text {
                    visible: input.text === ""
                    text: box.picked ? "what to ask" : "@ an agent, then what to ask"
                    color: theme.overlay0
                    font.pixelSize: 15
                }
            }

            // The agents under @.
            ListView {
                id: list
                visible: box.atStart >= 0
                width: parent.width
                height: visible ? Math.max(30, Math.min(contentHeight, 260)) : 0
                clip: true
                model: box.matches
                currentIndex: box.selected
                delegate: Rectangle {
                    required property var modelData
                    required property int index
                    width: list.width
                    height: 32
                    radius: 6
                    color: index === box.selected && !modelData.self ? theme.surface0 : "transparent"
                    opacity: modelData.self ? 0.5 : 1
                    Text {
                        x: 10
                        anchors.verticalCenter: parent.verticalCenter
                        width: parent.width * 0.45
                        text: "@" + box.nameOf(modelData) + (modelData.self ? "  (you)" : "")
                        color: theme.text
                        font.pixelSize: 14
                        elide: Text.ElideRight
                    }
                    Text {
                        x: parent.width * 0.45 + 16
                        anchors.verticalCenter: parent.verticalCenter
                        width: parent.width * 0.55 - 26
                        text: modelData.space + " · " + (modelData.stateText || modelData.state)
                        color: theme.overlay1
                        font.pixelSize: 12
                        elide: Text.ElideRight
                    }
                    MouseArea {
                        anchors.fill: parent
                        hoverEnabled: true
                        onEntered: box.selected = index
                        onClicked: box.pick(modelData)
                    }
                }
                Text {
                    visible: box.matches.length === 0
                    x: 10
                    y: 6
                    text: "no agent by that name"
                    color: theme.overlay0
                    font.pixelSize: 13
                }
            }

            Text {
                visible: text !== ""
                width: parent.width
                wrapMode: Text.Wrap
                text: box.localError || box.sb.error || ""
                color: theme.red
                font.pixelSize: 13
            }

            Rectangle { width: parent.width; height: 1; color: theme.surface1 }

            Text {
                width: parent.width
                wrapMode: Text.Wrap
                text: "Type @ to pick an agent. Enter sends it and you carry on here; Ctrl+Enter sends it and brings the answer back to the agent you are in. Esc closes."
                color: theme.overlay1
                font.pixelSize: 12
                lineHeight: 1.2
            }
        }
    }
}
