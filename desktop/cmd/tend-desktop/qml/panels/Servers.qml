// The servers: the machines tend works on, this computer first, each
// checked as the screen opens (core/servers.go). One is chosen to open a
// window on it; at start, to choose where to work. The list is `tend
// machine`'s: a machine added here is one the terminal shows, and the
// other way round.
import QtQuick
import Tend 1.0

ToolFrame {
    id: screen
    readonly property var s: Object.assign({ start: false, busy: false, remote: false }, st.servers || {}, { rows: (st.servers && st.servers.rows) || [] })
    // The row whose label is being changed.
    property string renaming: ""
    property bool remember: false
    title: s.start ? "Where to work?" : "Servers"
    subtitle: s.rows.length === 1 ? "only this computer so far" : s.rows.length + " machines · saved in " + (s.path || "")
    message: s.message || ""
    loading: !!s.busy
    confirm: s.confirm || ""
    boxWidth: 860
    boxHeight: 620
    onAnswered: (yes) => Bridge.call("servers", { do: "answer", yes: yes })
    onClosed: s.start ? Bridge.call("servers", { do: "stay", remember: screen.remember }) : Bridge.call("panel", { name: "" })

    function statusColor(r) {
        switch (r.status) {
        case "ready": return theme.green
        case "checking": return theme.yellow
        case "unreachable": return theme.red
        }
        return theme.overlay0
    }

    // At start: to stay on this computer, and not to be asked again.
    Row {
        id: startBar
        visible: screen.s.start
        width: parent.width
        height: visible ? 30 : 0
        spacing: 10
        Text {
            anchors.verticalCenter: parent.verticalCenter
            text: "Choose the machine to open; it opens in a window of its own."
            color: theme.subtext
            font.pixelSize: 13
        }
        Item { width: 1; height: 1 }
        Rectangle {
            anchors.verticalCenter: parent.verticalCenter
            width: 16
            height: 16
            radius: 3
            color: screen.remember ? theme.accent : "transparent"
            border.color: theme.overlay0
            Text { anchors.centerIn: parent; text: "✓"; visible: screen.remember; color: theme.base; font.pixelSize: 11; font.bold: true }
            MouseArea { anchors.fill: parent; anchors.margins: -4; cursorShape: Qt.PointingHandCursor; onClicked: screen.remember = !screen.remember }
        }
        Text {
            anchors.verticalCenter: parent.verticalCenter
            text: "open this computer next time without asking"
            color: theme.text
            font.pixelSize: 12
            MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: screen.remember = !screen.remember }
        }
    }

    ListView {
        id: list
        y: startBar.height + (startBar.visible ? 8 : 0)
        width: parent.width
        height: parent.height - y - addBox.height - 12
        clip: true
        spacing: 6
        model: screen.s.rows
        boundsBehavior: Flickable.StopAtBounds
        delegate: Rectangle {
            id: card
            required property var modelData
            readonly property var r: modelData
            readonly property bool canOpen: !!r.enabled && r.status === "ready"
            readonly property bool here: !!r.here
            width: list.width
            height: 64
            radius: 8
            color: cardArea.containsMouse ? theme.surface0 : theme.mantle
            border.color: r.here ? theme.accent : "transparent"
            MouseArea {
                id: cardArea
                anchors.fill: parent
                hoverEnabled: true
                onDoubleClicked: if (card.canOpen || card.here) Bridge.call("servers", { do: "connect", machine: card.r.id })
            }
            // Its state: reachable, being checked, not, or turned off.
            Rectangle {
                x: 14
                anchors.verticalCenter: parent.verticalCenter
                width: 10
                height: 10
                radius: 5
                color: screen.statusColor(card.r)
                SequentialAnimation on opacity {
                    running: card.r.status === "checking"
                    loops: Animation.Infinite
                    NumberAnimation { to: 0.3; duration: 500 }
                    NumberAnimation { to: 1; duration: 500 }
                }
            }
            Column {
                x: 36
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - x - actions.width - 20
                spacing: 3
                Row {
                    spacing: 8
                    visible: screen.renaming !== card.r.id
                    Text {
                        text: card.r.label
                        color: theme.text
                        font.pixelSize: 14
                        font.weight: Font.DemiBold
                    }
                    Text {
                        visible: !!card.here
                        anchors.verticalCenter: parent.verticalCenter
                        text: "this window"
                        color: theme.accent
                        font.pixelSize: 11
                    }
                }
                ToolField {
                    id: renameField
                    visible: screen.renaming === card.r.id
                    width: 260
                    height: 24
                    hint: "a name for it"
                    onVisibleChanged: if (visible) { text = card.r.label; focusIt() }
                    onAccepted: { Bridge.call("servers", { do: "rename", machine: card.r.id, label: text }); screen.renaming = "" }
                }
                Text {
                    width: parent.width
                    text: (card.r.local ? "this machine" : card.r.target) + " · session " + card.r.session
                    color: theme.subtext
                    font.pixelSize: 12
                    elide: Text.ElideRight
                }
                Text {
                    width: parent.width
                    text: card.r.status === "off" ? "turned off: not checked, not offered at start"
                        : card.r.status === "checking" ? "checking…" : (card.r.detail || "")
                    color: card.r.status === "unreachable" ? theme.red : theme.overlay0
                    font.pixelSize: 11
                    elide: Text.ElideRight
                }
            }
            Row {
                id: actions
                anchors.right: parent.right
                anchors.rightMargin: 12
                anchors.verticalCenter: parent.verticalCenter
                spacing: 6
                ToolButton {
                    visible: !card.r.local
                    label: screen.renaming === card.r.id ? "cancel" : "rename"
                    onClicked: screen.renaming = screen.renaming === card.r.id ? "" : card.r.id
                }
                ToolButton {
                    visible: !card.r.local
                    label: card.r.enabled ? "turn off" : "turn on"
                    onClicked: Bridge.call("servers", { do: "toggle", machine: card.r.id })
                }
                ToolButton {
                    visible: !card.r.local
                    label: "forget"
                    danger: true
                    onClicked: Bridge.call("servers", { do: "remove", machine: card.r.id })
                }
                ToolButton {
                    label: card.here ? (screen.s.start ? "work here" : "here") : "open"
                    primary: card.canOpen || card.here
                    active: (card.canOpen || card.here) && !screen.s.busy
                    onClicked: card.here && screen.s.start
                        ? Bridge.call("servers", { do: "stay", remember: screen.remember })
                        : Bridge.call("servers", { do: "connect", machine: card.r.id })
                }
            }
        }
    }

    // A machine to add: what ssh reaches it as, a name, its session.
    Rectangle {
        id: addBox
        anchors.bottom: parent.bottom
        width: parent.width
        height: addColumn.height + 20
        radius: 8
        color: theme.mantle
        Column {
            id: addColumn
            x: 10
            y: 10
            width: parent.width - 20
            spacing: 8
            Text {
                text: "Add a server — reached with ssh and a key, as `ssh` reaches it from a terminal"
                color: theme.subtext
                font.pixelSize: 12
            }
            Row {
                spacing: 6
                width: parent.width
                ToolField { id: target; width: 240; hint: "user@host, or a Host of ~/.ssh/config"; onAccepted: addButton.clicked() }
                ToolField { id: label; width: 170; hint: "name (optional)"; onAccepted: addButton.clicked() }
                ToolField { id: session; width: 130; hint: "session: default"; onAccepted: addButton.clicked() }
                ToolButton {
                    id: addButton
                    anchors.verticalCenter: parent.verticalCenter
                    label: "add"
                    primary: target.text !== ""
                    active: target.text !== "" && !screen.s.busy
                    onClicked: {
                        Bridge.call("servers", { do: "add", target: target.text, label: label.text, session: session.text })
                    }
                }
                ToolButton { anchors.verticalCenter: parent.verticalCenter; label: "check again"; onClicked: Bridge.call("servers", { do: "reload" }) }
            }
            // An add that needs somebody to answer ssh or the installer.
            Row {
                visible: !!screen.s.terminal
                spacing: 8
                ToolButton {
                    label: "finish in a terminal tab"
                    primary: true
                    active: !screen.s.remote
                    onClicked: Bridge.call("servers", { do: "terminal" })
                }
                Text {
                    anchors.verticalCenter: parent.verticalCenter
                    text: screen.s.remote ? "from a window on this computer: a tab here runs on the other machine"
                                          : "it asks there what only you can answer: the machine's key, installing tend"
                    color: theme.subtext
                    font.pixelSize: 12
                }
            }
        }
    }
}
