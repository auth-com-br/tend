// The companies: named sets of spaces, kept by the server so the terminal
// and every window see the same ones (core/companies.go, the TUI's
// companies panel). Choosing one makes the sidebar list its spaces and
// their agents only; "all spaces" lists every one. A company is made,
// renamed, given its spaces by ticking them, and deleted — its spaces stay.
import QtQuick
import Tend 1.0

ToolFrame {
    id: screen
    readonly property var s: Object.assign({ active: 0, choosing: 0 }, st.companiesScreen || {},
        { entries: (st.companiesScreen && st.companiesScreen.entries) || [],
          spaces: (st.companiesScreen && st.companiesScreen.spaces) || [] })
    readonly property bool ticking: s.choosing !== 0
    // The company whose name is being changed.
    property int renaming: 0
    title: ticking ? "Spaces of " + s.choosingName : "Companies"
    subtitle: ticking ? "tick the spaces this company holds; a space can be in several"
                      : (s.entries.length - 1) + (s.entries.length === 2 ? " company" : " companies") + " · the sidebar shows the one chosen"
    message: s.message || ""
    alert: !!s.old
    confirm: s.confirm || ""
    boxWidth: 720
    boxHeight: 560
    onAnswered: (yes) => Bridge.call("companies", { do: "answer", yes: yes })
    onClosed: ticking ? Bridge.call("companies", { do: "back" }) : Bridge.call("panel", { name: "" })

    function plural(n, one, many) { return n + " " + (n === 1 ? one : many) }

    // ---- the companies --------------------------------------------------
    ListView {
        id: list
        visible: !screen.ticking
        width: parent.width
        height: parent.height - addBox.height - 12
        clip: true
        spacing: 6
        model: screen.s.entries
        boundsBehavior: Flickable.StopAtBounds
        delegate: Rectangle {
            id: card
            required property var modelData
            readonly property var e: modelData
            readonly property bool all: e.id === 0
            readonly property bool chosen: e.id === screen.s.active
            width: list.width
            height: 56
            radius: 8
            color: cardArea.containsMouse ? theme.surface0 : theme.mantle
            border.color: chosen ? theme.accent : "transparent"
            MouseArea {
                id: cardArea
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onDoubleClicked: Bridge.call("companies", { do: "choose", id: card.e.id })
            }
            // ◆ a company, ◇ every space — the TUI's marks.
            Text {
                x: 14
                anchors.verticalCenter: parent.verticalCenter
                text: card.all ? "◇" : "◆"
                color: card.chosen ? theme.accent : theme.overlay0
                font.pixelSize: 14
            }
            Column {
                x: 38
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - x - actions.width - 20
                spacing: 3
                Row {
                    spacing: 8
                    visible: screen.renaming !== card.e.id || card.all
                    Text {
                        text: card.all ? "All spaces" : card.e.name
                        color: theme.text
                        font.pixelSize: 14
                        font.weight: Font.DemiBold
                    }
                    Text {
                        visible: card.chosen
                        anchors.verticalCenter: parent.verticalCenter
                        text: "shown"
                        color: theme.accent
                        font.pixelSize: 11
                    }
                }
                ToolField {
                    visible: screen.renaming === card.e.id && !card.all
                    width: 260
                    height: 24
                    hint: "a name for it"
                    onVisibleChanged: if (visible) { text = card.e.name; focusIt() }
                    onAccepted: { Bridge.call("companies", { do: "rename", id: card.e.id, name: text }); screen.renaming = 0 }
                }
                Text {
                    text: screen.plural(card.e.spaces, "space", "spaces")
                          + (card.e.waiting > 0 ? " · " + screen.plural(card.e.waiting, "agent waits", "agents wait") + " for you" : "")
                    color: card.e.waiting > 0 ? theme.yellow : theme.subtext
                    font.pixelSize: 12
                }
            }
            Row {
                id: actions
                anchors.right: parent.right
                anchors.rightMargin: 12
                anchors.verticalCenter: parent.verticalCenter
                spacing: 6
                ToolButton {
                    visible: !card.all
                    label: screen.renaming === card.e.id ? "cancel" : "rename"
                    onClicked: screen.renaming = screen.renaming === card.e.id ? 0 : card.e.id
                }
                ToolButton {
                    visible: !card.all
                    label: "spaces"
                    onClicked: Bridge.call("companies", { do: "spaces", id: card.e.id })
                }
                ToolButton {
                    visible: !card.all
                    label: "delete"
                    danger: true
                    onClicked: Bridge.call("companies", { do: "delete", id: card.e.id })
                }
                ToolButton {
                    label: card.chosen ? "shown" : "show"
                    primary: !card.chosen
                    active: !card.chosen
                    onClicked: Bridge.call("companies", { do: "choose", id: card.e.id })
                }
            }
        }
    }

    // A company to make: its name; its spaces are offered to tick next.
    Rectangle {
        id: addBox
        visible: !screen.ticking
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
                text: "New company — a client, a job, a side project: the spaces you work on for it"
                color: theme.subtext
                font.pixelSize: 12
            }
            Row {
                spacing: 6
                ToolField {
                    id: newName
                    width: 300
                    hint: "its name"
                    onAccepted: addButton.clicked()
                }
                ToolButton {
                    id: addButton
                    anchors.verticalCenter: parent.verticalCenter
                    label: "create"
                    primary: newName.text.trim() !== ""
                    active: newName.text.trim() !== "" && !screen.s.old
                    onClicked: {
                        Bridge.call("companies", { do: "new", name: newName.text })
                        newName.text = ""
                    }
                }
            }
        }
    }

    // ---- a company's spaces, ticked --------------------------------------
    ListView {
        id: spaceList
        visible: screen.ticking
        width: parent.width
        height: parent.height - doneBar.height - 12
        clip: true
        spacing: 4
        model: screen.s.spaces
        boundsBehavior: Flickable.StopAtBounds
        delegate: Rectangle {
            id: row
            required property var modelData
            readonly property var sp: modelData
            width: spaceList.width
            height: 44
            radius: 6
            color: rowArea.containsMouse ? theme.surface0 : theme.mantle
            MouseArea {
                id: rowArea
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: Bridge.call("companies", { do: "tick", id: screen.s.choosing, space: row.sp.id })
            }
            Rectangle {
                x: 14
                anchors.verticalCenter: parent.verticalCenter
                width: 16
                height: 16
                radius: 3
                color: row.sp.in ? theme.accent : "transparent"
                border.color: row.sp.in ? theme.accent : theme.overlay0
                Text { anchors.centerIn: parent; text: "✓"; visible: row.sp.in; color: theme.base; font.pixelSize: 11; font.bold: true }
            }
            Column {
                x: 42
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - x - 14
                spacing: 2
                Text { text: row.sp.name; color: theme.text; font.pixelSize: 13; elide: Text.ElideRight; width: parent.width }
                Text {
                    visible: !!row.sp.detail
                    text: row.sp.detail || ""
                    color: theme.subtext
                    font.pixelSize: 11
                    elide: Text.ElideRight
                    width: parent.width
                }
            }
        }
    }
    Row {
        id: doneBar
        visible: screen.ticking
        anchors.bottom: parent.bottom
        spacing: 8
        ToolButton {
            label: "done"
            primary: true
            onClicked: Bridge.call("companies", { do: "back" })
        }
        ToolButton {
            label: "show this company"
            onClicked: Bridge.call("companies", { do: "choose", id: screen.s.choosing })
        }
    }
}
