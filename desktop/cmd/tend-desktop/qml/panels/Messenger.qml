// The WhatsApp screen (core/whatsapp.go, panelWhatsApp): the dock's tab
// drawn as a messenger's window, which the owner asked for — the tab is a
// column at the window's edge, cramped to read a conversation in. The
// chats on the left, each with its avatar, its last message and when; the
// one open on the right, its messages as the tab draws them (WAMessage),
// wide, and a box to write in. A message written is sent only once
// confirmed, as everywhere in tend.
import QtQuick
import Tend 1.0

Rectangle {
    id: screen
    color: Qt.rgba(0, 0, 0, 0.5)
    readonly property var s: st.messenger || null
    readonly property bool linked: !!(s && s.running && s.linked)
    readonly property var open: s ? s.open : null

    function act(args) { Bridge.call("whatsapp", args) }
    // The list's filter: all chats, people, groups, or numbers with no name.
    property string kind: "all"
    function kept(c) {
        switch (kind) {
        case "people": return !c.group
        case "groups": return !!c.group
        case "unnamed": return !c.group && !c.named
        }
        return true
    }
    function shown(list) { return (list || []).filter(kept) }
    function close() { Bridge.call("panel", { name: "" }) }

    MouseArea { anchors.fill: parent; onPressed: screen.close() }
    Keys.onEscapePressed: {
        if (s && s.confirm) act({ do: "cancel" })
        else screen.close()
    }
    Component.onCompleted: forceActiveFocus()

    Rectangle {
        id: card
        anchors.fill: parent
        anchors.margins: 24
        radius: 10
        color: theme.mantle
        border.color: theme.surface1
        clip: true
        MouseArea { anchors.fill: parent; onPressed: screen.forceActiveFocus() }

        // ---- the chats --------------------------------------------------
        Item {
            id: side
            width: Math.min(360, parent.width * 0.38)
            height: parent.height

            Row {
                id: sideHead
                x: root.closeLeft ? 44 : 16
                y: 16
                spacing: 8
                Rectangle {
                    width: 9; height: 9; radius: 5
                    anchors.verticalCenter: parent.verticalCenter
                    color: screen.s && screen.s.connected ? theme.green : theme.overlay0
                }
                Text { text: "WhatsApp"; color: theme.text; font.pixelSize: 18; font.bold: true; anchors.verticalCenter: parent.verticalCenter }
            }
            Text {
                id: closeMark
                x: root.closeLeft ? 16 : side.width - width - 16
                visible: root.closeLeft
                y: 17
                text: "×"
                color: closeArea.containsMouse ? theme.red : theme.overlay0
                font.pixelSize: 18
                MouseArea { id: closeArea; anchors.fill: parent; anchors.margins: -6; hoverEnabled: true; onClicked: screen.close() }
            }
            // The tab at the window's edge, for a glance while working — and
            // where the number is linked or disconnected.
            Pill {
                anchors.right: parent.right
                anchors.rightMargin: root.closeLeft ? 14 : 14
                y: 14
                label: "⇥ side panel"
                onClicked: { screen.close(); Bridge.call("dock", { name: "whatsapp" }) }
            }
            PrivateText {
                id: who
                // The owner's own name and number, once linked; "not
                // running" and the like say nothing about anybody.
                hidden: st.privacy === true && !!screen.s && screen.s.linked
                x: 16
                y: sideHead.y + sideHead.height + 4
                width: side.width - 32
                text: !screen.s ? "" : !screen.s.running ? "not running" : !screen.s.linked ? "not linked"
                      : (screen.s.name || "") + (screen.s.number ? " · " + screen.s.number : "") + (screen.s.connected ? "" : " · reconnecting…")
                color: theme.subtext
                font.pixelSize: 11
                elide: Text.ElideRight
            }

            // Search: the messages kept, found by their words.
            Rectangle {
                id: search
                x: 12
                y: who.y + who.height + 12
                width: side.width - 24
                height: 34
                radius: 17
                color: theme.base
                border.color: query.activeFocus ? theme.accent : "transparent"
                Text { x: 12; anchors.verticalCenter: parent.verticalCenter; text: "⌕"; color: theme.overlay0; font.pixelSize: 15 }
                TextInput {
                    id: query
                    x: 32
                    width: parent.width - 60
                    anchors.verticalCenter: parent.verticalCenter
                    color: theme.text
                    font.pixelSize: 13
                    clip: true
                    selectByMouse: true
                    // As it is typed, contacts by name or number, among every
                    // chat kept; Enter searches the messages' words.
                    onTextEdited: findTimer.restart()
                    onAccepted: screen.act({ do: "search", query: text })
                    Timer { id: findTimer; interval: 200; onTriggered: screen.act({ do: "find", query: query.text }) }
                }
                Text {
                    visible: query.text === "" && !query.activeFocus
                    x: 32
                    anchors.verticalCenter: parent.verticalCenter
                    text: "Search a contact, or a message (Enter)"
                    color: theme.overlay0
                    font.pixelSize: 12
                }
                Text {
                    visible: query.text !== "" || !!(screen.s && screen.s.query)
                    anchors.right: parent.right
                    anchors.rightMargin: 12
                    anchors.verticalCenter: parent.verticalCenter
                    text: "×"
                    color: theme.overlay0
                    font.pixelSize: 14
                    MouseArea { anchors.fill: parent; anchors.margins: -6; cursorShape: Qt.PointingHandCursor; onClicked: { query.text = ""; screen.act({ do: "find", query: "" }); screen.act({ do: "search", query: "" }) } }
                }
            }

            // The filter.
            Row {
                id: kinds
                x: 12
                y: search.y + search.height + 8
                spacing: 6
                Repeater {
                    model: [{ id: "all", label: "All" }, { id: "people", label: "People" }, { id: "groups", label: "Groups" }, { id: "unnamed", label: "No name" }]
                    delegate: Rectangle {
                        required property var modelData
                        readonly property bool on: screen.kind === modelData.id
                        width: kindText.implicitWidth + 20
                        height: 26
                        radius: 13
                        color: on ? Qt.rgba(theme.green.r, theme.green.g, theme.green.b, 0.2) : theme.base
                        border.color: on ? Qt.rgba(theme.green.r, theme.green.g, theme.green.b, 0.5) : "transparent"
                        Text { id: kindText; anchors.centerIn: parent; text: modelData.label; color: parent.on ? theme.green : theme.subtext; font.pixelSize: 12 }
                        MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: screen.kind = modelData.id }
                    }
                }
            }

            ListView {
                id: chats
                y: kinds.y + kinds.height + 8
                width: side.width
                height: side.height - y - 8
                clip: true
                boundsBehavior: Flickable.StopAtBounds
                // A message search's results; else, while a contact is typed,
                // the chats found by name or number; else the latest chats.
                readonly property bool found: !!(screen.s && screen.s.query)
                readonly property bool finding: !found && query.text.trim() !== ""
                model: !screen.s ? [] : found ? (screen.s.results || [])
                       : finding ? screen.shown(screen.s.find === query.text.trim() ? screen.s.contacts : [])
                       : screen.shown(screen.s.chats)
                // While a contact is typed: the way to its words instead.
                header: Rectangle {
                    visible: chats.finding
                    width: chats.width
                    height: visible ? 44 : 0
                    color: searchWords.containsMouse ? Qt.rgba(1, 1, 1, 0.035) : "transparent"
                    Text {
                        x: 18
                        anchors.verticalCenter: parent.verticalCenter
                        width: parent.width - 36
                        text: "⌕  Search messages for “" + query.text.trim() + "”"
                        textFormat: Text.PlainText
                        color: theme.accent
                        font.pixelSize: 12
                        elide: Text.ElideRight
                    }
                    MouseArea { id: searchWords; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: screen.act({ do: "search", query: query.text }) }
                }
                delegate: Loader {
                    required property var modelData
                    width: ListView.view.width
                    sourceComponent: chats.found ? foundRow : chatRow
                    property var row: modelData
                }
                Text {
                    visible: chats.count === 0
                    x: 16
                    width: chats.width - 32
                    wrapMode: Text.Wrap
                    y: chats.headerItem ? chats.headerItem.height + 8 : 0
                    text: chats.found ? "No message has these words."
                          : chats.finding ? (screen.s && screen.s.find === query.text.trim() ? "No contact by this name or number." : "")
                          : screen.kind !== "all" ? "None of the latest chats."
                          : screen.linked ? "No chats kept yet: they arrive as WhatsApp sends them." : ""
                    color: theme.overlay0
                    font.pixelSize: 12
                }
            }
            Rectangle { anchors.right: parent.right; width: 1; height: parent.height; color: theme.surface0 }
        }

        // A chat in the list: its avatar, name, when, and last message.
        Component {
            id: chatRow
            Rectangle {
                readonly property var c: parent.row
                readonly property bool chosen: !!screen.open && screen.open.jid === c.jid
                height: 68
                color: chosen ? theme.surface0 : rowArea.containsMouse ? Qt.rgba(1, 1, 1, 0.035) : "transparent"
                Face {
                    id: face
                    x: 14
                    anchors.verticalCenter: parent.verticalCenter
                    chat: parent.c
                }
                Text {
                    id: when
                    anchors.right: parent.right
                    anchors.rightMargin: 14
                    y: 15
                    text: parent.c.when || ""
                    color: theme.overlay0
                    font.pixelSize: 11
                }
                PrivateText {
                    x: face.x + face.width + 12
                    y: 13
                    width: when.x - x - 8
                    text: parent.c.name
                    textFormat: Text.PlainText
                    color: theme.text
                    font.pixelSize: 14
                    font.weight: Font.DemiBold
                    font.italic: !parent.c.named && !parent.c.group
                    elide: Text.ElideRight
                }
                Text {
                    x: face.x + face.width + 12
                    y: 36
                    width: parent.width - x - 14
                    text: parent.c.preview || parent.c.lastText || ""
                    textFormat: Text.PlainText
                    color: theme.subtext
                    font.pixelSize: 12
                    elide: Text.ElideRight
                    maximumLineCount: 1
                }
                Rectangle { x: face.x + face.width + 12; anchors.bottom: parent.bottom; width: parent.width - x; height: 1; color: theme.surface0; opacity: 0.6 }
                MouseArea { id: rowArea; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: screen.act({ do: "chat", chat: parent.c.jid }) }
            }
        }
        // A message a search found: who, when, and its words.
        Component {
            id: foundRow
            Rectangle {
                readonly property var m: parent.row
                height: foundCol.height + 18
                color: foundArea.containsMouse ? Qt.rgba(1, 1, 1, 0.035) : "transparent"
                Column {
                    id: foundCol
                    x: 16
                    y: 9
                    width: parent.width - 32
                    spacing: 3
                    Text { width: parent.width; text: root.priv(parent.parent.m.from) + " · " + (parent.parent.m.at || ""); color: theme.overlay0; font.pixelSize: 11; elide: Text.ElideRight }
                    Text { width: parent.width; text: parent.parent.m.text || ""; textFormat: Text.PlainText; color: theme.text; font.pixelSize: 12; wrapMode: Text.Wrap; maximumLineCount: 3; elide: Text.ElideRight }
                }
                MouseArea { id: foundArea; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: { query.text = ""; screen.act({ do: "search", query: "" }); screen.act({ do: "chat", chat: parent.m.chat }) } }
            }
        }

        // ---- the conversation --------------------------------------------
        Rectangle {
            id: talk
            x: side.width
            width: parent.width - x
            height: parent.height
            color: theme.base
            radius: 10
            // Square on the side that meets the list.
            Rectangle { width: 12; height: parent.height; color: parent.color }

            // The chat's head: who, and what can be done with it.
            Rectangle {
                id: talkHead
                visible: !!screen.open
                width: parent.width
                height: 62
                color: theme.mantle
                Face {
                    id: openFace
                    x: 18
                    anchors.verticalCenter: parent.verticalCenter
                    chat: screen.open || ({})
                }
                Column {
                    x: openFace.x + openFace.width + 12
                    anchors.verticalCenter: parent.verticalCenter
                    width: headActions.x - x - 12
                    PrivateText { width: parent.width; text: screen.open ? screen.open.name : ""; color: theme.text; font.pixelSize: 15; font.weight: Font.DemiBold; elide: Text.ElideRight }
                    PrivateText {
                        width: parent.width
                        hidden: st.privacy === true && !!screen.open && !screen.open.group && screen.open.named
                        text: !screen.open ? "" : screen.open.reimporting ? "asking the phone for the chat again — keep it on and online…"
                              : screen.open.reimported ? screen.open.reimported
                              : screen.open.group ? "group" : screen.open.named && screen.open.number ? screen.open.number : "no name kept — rename it"
                        color: theme.overlay0
                        font.pixelSize: 11
                        elide: Text.ElideRight
                    }
                }
                Row {
                    id: headActions
                    anchors.right: parent.right
                    anchors.rightMargin: root.closeLeft ? 16 : 44
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 6
                    Pill { visible: !!screen.open && !screen.open.group; label: renaming.visible ? "cancel" : "✎ rename"; onClicked: { renaming.visible = !renaming.visible; if (renaming.visible) { renameInput.text = screen.open.named && st.privacy !== true ? screen.open.name : ""; renameInput.forceActiveFocus() } } }
                    // The chat asked of the phone again, so its old photos
                    // and documents open (core/wareimport.go).
                    Pill {
                        visible: !!screen.open
                        label: screen.open && screen.open.reimporting ? "reimporting…" : "⇣ reimport"
                        onClicked: if (!screen.open.reimporting) screen.act({ do: "reimport", chat: screen.open.jid })
                    }
                    Pill { label: "↻"; onClicked: screen.act({ do: "chat", chat: screen.open.jid }) }
                }
                Text {
                    visible: !root.closeLeft
                    anchors.right: parent.right
                    anchors.rightMargin: 16
                    anchors.verticalCenter: parent.verticalCenter
                    text: "×"
                    color: closeArea2.containsMouse ? theme.red : theme.overlay0
                    font.pixelSize: 18
                    MouseArea { id: closeArea2; anchors.fill: parent; anchors.margins: -6; hoverEnabled: true; onClicked: screen.close() }
                }
                Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: theme.surface0 }
            }
            // Naming a chat the phone has no name for.
            Rectangle {
                id: renaming
                visible: false
                anchors.top: talkHead.bottom
                width: parent.width
                height: 44
                color: theme.mantle
                Rectangle {
                    x: 18
                    anchors.verticalCenter: parent.verticalCenter
                    width: parent.width - 120
                    height: 30
                    radius: 6
                    color: theme.base
                    border.color: renameInput.activeFocus ? theme.accent : theme.surface1
                    TextInput {
                        id: renameInput
                        // A name typed on camera is still a name.
                        layer.enabled: st.privacy === true
                        layer.smooth: true
                        layer.textureSize: Qt.size(Math.max(1, Math.round(width / 7)), Math.max(1, Math.round(height / 7)))
                        anchors.fill: parent
                        anchors.leftMargin: 8
                        anchors.rightMargin: 8
                        verticalAlignment: TextInput.AlignVCenter
                        color: theme.text
                        font.pixelSize: 13
                        selectByMouse: true
                        onAccepted: { screen.act({ do: "label", chat: screen.open.jid, text: text }); renaming.visible = false }
                    }
                }
                Pill { anchors.right: parent.right; anchors.rightMargin: 18; anchors.verticalCenter: parent.verticalCenter; label: "save"; primary: true; onClicked: { screen.act({ do: "label", chat: screen.open.jid, text: renameInput.text }); renaming.visible = false } }
            }

            // Replies the agents proposed, waiting for the owner.
            Column {
                id: proposals
                anchors.top: renaming.visible ? renaming.bottom : (talkHead.visible ? talkHead.bottom : parent.top)
                width: parent.width
                Repeater {
                    model: (screen.s && screen.s.replies) || []
                    delegate: Rectangle {
                        required property var modelData
                        width: proposals.width
                        height: propCol.height + 16
                        color: Qt.rgba(theme.yellow.r, theme.yellow.g, theme.yellow.b, 0.08)
                        Column {
                            id: propCol
                            x: 18
                            y: 8
                            width: parent.width - 36 - propButtons.width
                            spacing: 2
                            Text { width: parent.width; text: (modelData.by || "an agent") + " proposes a reply to " + root.priv(modelData.chatName); color: theme.yellow; font.pixelSize: 11; font.bold: true; elide: Text.ElideRight }
                            Text { width: parent.width; text: modelData.text; textFormat: Text.PlainText; color: theme.text; font.pixelSize: 12; wrapMode: Text.Wrap; maximumLineCount: 3; elide: Text.ElideRight }
                        }
                        Row {
                            id: propButtons
                            anchors.right: parent.right
                            anchors.rightMargin: 18
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: 6
                            Pill { label: "approve…"; primary: true; onClicked: screen.act({ do: "confirm", id: modelData.id }) }
                            Pill { label: "reject"; onClicked: screen.act({ do: "reject", id: modelData.id }) }
                        }
                    }
                }
            }

            ListView {
                id: messages
                visible: !!screen.open
                anchors.top: proposals.bottom
                anchors.bottom: composer.top
                anchors.bottomMargin: 8
                x: 28
                width: parent.width - 56
                clip: true
                boundsBehavior: Flickable.StopAtBounds
                model: (screen.s && screen.open && screen.s.messages) || []
                header: Item { width: 1; height: 10 }
                delegate: WAMessage {
                    required property var modelData
                    width: ListView.view.width
                    m: modelData
                    s: screen.s
                    widthRatio: 0.66
                }
                // Scrolled once the bubbles have their heights: done at once,
                // the end was the end of rows not yet measured, and the last
                // message sat cut under the box to write in.
                onCountChanged: Qt.callLater(showFocus)
                footer: Item { width: 1; height: 6 }
                function showFocus() {
                    var f = screen.s && screen.s.focus
                    var ms = (screen.s && screen.s.messages) || []
                    for (var i = 0; f && i < ms.length; i++) {
                        if (ms[i].id === f) { positionViewAtIndex(i, ListView.Center); return }
                    }
                    positionViewAtEnd()
                }
            }

            // Writing: Enter is a new line, Ctrl+Enter asks to send; it is
            // sent only once confirmed below.
            Rectangle {
                id: composer
                visible: !!screen.open
                anchors.bottom: parent.bottom
                width: parent.width
                height: Math.min(150, Math.max(44, draft.contentHeight + 20)) + 24
                color: theme.mantle
                Rectangle { width: parent.width; height: 1; color: theme.surface0 }
                Rectangle {
                    x: 18
                    y: 12
                    width: parent.width - 36 - sendButton.width - 10
                    height: parent.height - 24
                    radius: 20
                    color: theme.base
                    border.color: draft.activeFocus ? theme.accent : theme.surface1
                    TextEdit {
                        id: draft
                        anchors.fill: parent
                        anchors.leftMargin: 16
                        anchors.rightMargin: 16
                        anchors.topMargin: 11
                        anchors.bottomMargin: 8
                        color: theme.text
                        font.pixelSize: 13
                        wrapMode: TextEdit.Wrap
                        selectByMouse: true
                        clip: true
                        Keys.onReturnPressed: (e) => {
                            if (e.modifiers & Qt.ControlModifier) { sendButton.send(); e.accepted = true }
                            else e.accepted = false
                        }
                    }
                    Text {
                        visible: draft.text === "" && !draft.activeFocus
                        x: 16
                        anchors.verticalCenter: parent.verticalCenter
                        text: "Write to " + root.priv(screen.open ? screen.open.name : "") + "  ·  Ctrl+Enter, then confirm"
                        textFormat: Text.PlainText
                        color: theme.overlay0
                        font.pixelSize: 12
                    }
                }
                Rectangle {
                    id: sendButton
                    readonly property bool ready: draft.text.trim() !== "" && !(screen.s && screen.s.confirm)
                    function send() {
                        if (!ready) return
                        screen.act({ do: "write", chat: screen.open.jid, text: draft.text })
                        draft.text = ""
                    }
                    anchors.right: parent.right
                    anchors.rightMargin: 18
                    anchors.verticalCenter: parent.verticalCenter
                    width: 40
                    height: 40
                    radius: 20
                    color: ready ? theme.green : theme.surface0
                    Text { anchors.centerIn: parent; anchors.horizontalCenterOffset: 2; text: "➤"; color: sendButton.ready ? theme.base : theme.overlay0; font.pixelSize: 16 }
                    MouseArea { anchors.fill: parent; cursorShape: sendButton.ready ? Qt.PointingHandCursor : Qt.ArrowCursor; onClicked: sendButton.send() }
                }
            }

            // Nothing open: what the screen is for, or what is missing.
            Column {
                visible: !screen.open
                anchors.centerIn: parent
                width: Math.min(parent.width - 80, 420)
                spacing: 10
                Text { anchors.horizontalCenter: parent.horizontalCenter; text: "💬"; font.pixelSize: 54; opacity: 0.8 }
                Text {
                    width: parent.width
                    horizontalAlignment: Text.AlignHCenter
                    text: !screen.s ? "Reading WhatsApp…" : !screen.s.running ? "tend-whatsapp is not running" : !screen.s.linked ? "WhatsApp is not linked" : "Choose a chat"
                    color: theme.text
                    font.pixelSize: 17
                    font.weight: Font.DemiBold
                }
                Text {
                    width: parent.width
                    horizontalAlignment: Text.AlignHCenter
                    wrapMode: Text.Wrap
                    text: screen.linked ? ((screen.s.kept || "") + ". Nothing leaves it unless you send it.")
                          : "Link your number from the WhatsApp tab of the dock, then come back here."
                    color: theme.subtext
                    font.pixelSize: 12
                }
                Pill {
                    visible: !!screen.s && !screen.linked
                    anchors.horizontalCenter: parent.horizontalCenter
                    label: "open the WhatsApp tab"
                    primary: true
                    onClicked: { screen.close(); Bridge.call("dock", { name: "whatsapp" }) }
                }
            }
            Text {
                visible: !screen.open && !root.closeLeft
                anchors.right: parent.right
                anchors.rightMargin: 16
                y: 17
                text: "×"
                color: closeArea3.containsMouse ? theme.red : theme.overlay0
                font.pixelSize: 18
                MouseArea { id: closeArea3; anchors.fill: parent; anchors.margins: -6; hoverEnabled: true; onClicked: screen.close() }
            }
        }

        // The confirmation: what will be sent, to whom, exactly.
        Rectangle {
            visible: !!(screen.s && screen.s.confirm)
            anchors.fill: parent
            radius: 10
            color: Qt.rgba(0, 0, 0, 0.55)
            MouseArea { anchors.fill: parent }
            Rectangle {
                anchors.centerIn: parent
                width: Math.min(parent.width - 80, 480)
                height: confirmCol.height + 36
                radius: 10
                color: theme.mantle
                border.color: theme.accent
                Column {
                    id: confirmCol
                    x: 18
                    y: 18
                    width: parent.width - 36
                    spacing: 10
                    Text { width: parent.width; wrapMode: Text.Wrap; text: "Send this to " + root.priv(screen.s && screen.s.confirm ? screen.s.confirm.chatName : "") + "?"; textFormat: Text.PlainText; color: theme.text; font.pixelSize: 16; font.bold: true }
                    Rectangle {
                        width: parent.width
                        height: exact.height + 20
                        radius: 8
                        color: theme.base
                        border.color: theme.surface1
                        Text { id: exact; x: 10; y: 10; width: parent.width - 20; text: screen.s && screen.s.confirm ? screen.s.confirm.text : ""; textFormat: Text.PlainText; color: theme.text; font.pixelSize: 13; wrapMode: Text.Wrap }
                    }
                    Text {
                        width: parent.width
                        wrapMode: Text.Wrap
                        text: "It goes from your number, in your name"
                              + (screen.s && screen.s.confirm && screen.s.confirm.by && screen.s.confirm.by !== "you, in tend-desktop" ? ", proposed by " + screen.s.confirm.by : "") + "."
                        color: theme.subtext
                        font.pixelSize: 11
                    }
                    Row {
                        spacing: 8
                        Pill { label: "send"; primary: true; onClicked: screen.act({ do: "approve", id: screen.s.confirm.id }) }
                        Pill { label: "cancel"; onClicked: screen.act({ do: "cancel" }) }
                    }
                }
            }
        }
    }

    // A chat's avatar: its initials on its colour, a group's outline of
    // people, or a person's for a number with no name.
    component Face: Rectangle {
        id: face
        property var chat: ({})
        readonly property color tint: root.tintOf(chat.name || chat.jid || "")
        // The chat's profile picture, kept by tend-whatsapp already cut to a
        // circle (core.WAChatRow.Avatar); the initials until it has loaded,
        // and for a chat with none. Hiding names hides the face too: a
        // blurred picture spreads past its circle into a square smudge, so
        // the blurred initials stand in for it instead.
        readonly property bool photo: !!chat.avatar && picture.status === Image.Ready && st.privacy !== true
        width: 44
        height: 44
        radius: 22
        color: photo ? "transparent" : Qt.rgba(tint.r, tint.g, tint.b, 0.22)
        border.width: photo ? 0 : 1
        border.color: Qt.rgba(tint.r, tint.g, tint.b, 0.4)
        Image {
            id: picture
            anchors.fill: parent
            source: face.chat.avatar || ""
            sourceSize: Qt.size(96, 96)
            asynchronous: true
            smooth: true
            mipmap: true
            visible: face.photo
        }
        PrivateText {
            visible: !face.photo
            anchors.centerIn: parent
            hidden: st.privacy === true && !!face.chat.initials && !face.chat.group
            text: face.chat.group ? "👥" : (face.chat.initials || "👤")
            color: face.tint
            font.pixelSize: face.chat.initials && !face.chat.group ? 15 : 18
            font.bold: true
        }
    }

    component Pill: Rectangle {
        id: pill
        property string label: ""
        property bool primary: false
        signal clicked()
        width: pillText.implicitWidth + 22
        height: 28
        radius: 14
        color: primary ? theme.accent : (pillArea.containsMouse ? theme.surface1 : theme.surface0)
        Text { id: pillText; anchors.centerIn: parent; text: pill.label; color: pill.primary ? theme.base : theme.text; font.pixelSize: 12; font.bold: pill.primary }
        MouseArea { id: pillArea; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: pill.clicked() }
    }
}
