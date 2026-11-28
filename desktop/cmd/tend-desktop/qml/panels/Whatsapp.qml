// The dock's WhatsApp (issue #73): tend-whatsapp's daemon, read over its
// socket — whether the number is linked, the chats, a chat's messages, a
// search, and the replies the agents proposed. A reply is sent only from
// the confirmation, which shows its exact text and chat: the agents
// propose, the owner sends. Everything a customer wrote is shown as plain
// text, never as markup.
import QtQuick
import Tend 1.0

Item {
    id: wa
    readonly property var s: (st.dock && st.dock.whatsapp) || null
    readonly property bool linked: !!(s && s.running && s.linked)

    function act(args) { Bridge.call("whatsapp", args) }

    Column {
        id: head
        width: parent.width
        spacing: 8
        Row {
            width: parent.width
            spacing: 8
            Rectangle {
                width: 9
                height: 9
                radius: 5
                anchors.verticalCenter: parent.verticalCenter
                color: !wa.s || !wa.s.running ? theme.overlay0
                     : !wa.s.linked ? theme.overlay0
                     : wa.s.connected ? theme.green : theme.yellow
            }
            Text {
                width: parent.width - 33 - refresh.width - (disconnect.visible ? disconnect.width : 0)
                text: "WhatsApp"
                color: theme.text
                font.pixelSize: 16
                font.bold: true
            }
            Text {
                id: disconnect
                visible: wa.linked
                text: "disconnect"
                color: disconnectArea.containsMouse ? theme.red : theme.overlay0
                font.pixelSize: 11
                anchors.verticalCenter: parent.verticalCenter
                MouseArea { id: disconnectArea; anchors.fill: parent; anchors.margins: -4; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: unlinkBox.visible = true }
            }
            Text {
                id: refresh
                text: "↻"
                color: refreshArea.containsMouse ? theme.accent : theme.overlay0
                font.pixelSize: 15
                MouseArea { id: refreshArea; anchors.fill: parent; anchors.margins: -4; hoverEnabled: true; onClicked: wa.act({ do: "refresh" }) }
            }
        }
        Text {
            width: parent.width
            wrapMode: Text.Wrap
            font.pixelSize: 12
            color: theme.subtext
            textFormat: Text.PlainText
            text: !wa.s ? "" :
                  !wa.s.running ? "tend-whatsapp's daemon is not running." :
                  !wa.s.linked ? "No number is linked yet." :
                  (wa.s.name ? wa.s.name + " · " : "") + (wa.s.number || "") +
                  (wa.s.connected ? " · connected" : " · not connected now") +
                  (wa.s.kept ? "\n" + wa.s.kept : "")
        }

        // Disconnecting: this machine taken off the number, said plainly,
        // and asked once more; erasing what is kept is a choice of its own.
        Rectangle {
            id: unlinkBox
            visible: false
            width: parent.width
            height: unlinkCol.height + 20
            radius: 7
            color: Qt.rgba(theme.red.r, theme.red.g, theme.red.b, 0.08)
            border.width: 1
            border.color: Qt.rgba(theme.red.r, theme.red.g, theme.red.b, 0.4)
            Column {
                id: unlinkCol
                x: 10
                y: 10
                width: parent.width - 20
                spacing: 8
                Text {
                    width: parent.width
                    text: "Disconnect " + (wa.s && wa.s.number ? wa.s.number : "the number") + " from this machine?"
                    color: theme.text
                    font.pixelSize: 13
                    font.bold: true
                    wrapMode: Text.Wrap
                }
                Text {
                    width: parent.width
                    text: "This machine leaves the number's linked devices: the agents stop reading new messages, and nothing more is sent from here. Every conversation kept here is erased with it"
                          + (wa.s && wa.s.kept ? " (" + wa.s.kept + ")" : "") + ", and the names you gave chats. Linking again needs the phone, and brings back only the recent history the phone sends."
                    color: theme.subtext
                    font.pixelSize: 11
                    wrapMode: Text.Wrap
                }
                Row {
                    spacing: 8
                    Rectangle {
                        width: unlinkText.implicitWidth + 20
                        height: 26
                        radius: 6
                        color: unlinkArea.containsMouse ? Qt.lighter(theme.red, 1.1) : theme.red
                        Text { id: unlinkText; anchors.centerIn: parent; text: "disconnect and erase"; color: theme.base; font.pixelSize: 12; font.bold: true }
                        MouseArea {
                            id: unlinkArea
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: { wa.act({ do: "unlink" }); unlinkBox.visible = false }
                        }
                    }
                    Button { label: "cancel"; onClicked: unlinkBox.visible = false }
                }
            }
        }

        // Transcribing voice messages, not set up yet: what is missing, and
        // the model downloaded with a click; the apt packages are said,
        // since installing them needs the owner's password.
        Rectangle {
            id: setupBox
            visible: false
            width: parent.width
            height: setupCol.height + 20
            radius: 7
            color: theme.surface0
            Column {
                id: setupCol
                x: 10
                y: 10
                width: parent.width - 20
                spacing: 6
                Text { text: "Transcribing voice messages"; color: theme.text; font.pixelSize: 13; font.bold: true }
                Text {
                    width: parent.width
                    wrapMode: Text.Wrap
                    font.pixelSize: 11
                    color: theme.subtext
                    text: "On this machine, with whisper's small model (about 60 MB), at the lowest priority and one at a time — only when you, or an agent reading a chat, ask. Only voice messages that arrive from now on can be."
                }
                Repeater {
                    model: (wa.s && wa.s.transcribe && wa.s.transcribe.missing) || []
                    delegate: Text {
                        required property var modelData
                        width: setupCol.width
                        text: "• " + modelData
                        textFormat: Text.PlainText
                        color: theme.text
                        font.pixelSize: 11
                        wrapMode: Text.WrapAnywhere
                    }
                }
                Text {
                    visible: !!(wa.s && wa.s.transcribe && wa.s.transcribe.ready)
                    text: "Ready."
                    color: theme.green
                    font.pixelSize: 11
                }
                Row {
                    spacing: 8
                    Button {
                        label: wa.s && wa.s.transcribe && wa.s.transcribe.settingUp ? "downloading the model…" : "download the model"
                        primary: true
                        visible: !(wa.s && wa.s.transcribe && wa.s.transcribe.ready)
                        enabled: !(wa.s && wa.s.transcribe && wa.s.transcribe.settingUp)
                        onClicked: wa.act({ do: "transcribe-setup" })
                    }
                    Button { label: "close"; onClicked: setupBox.visible = false }
                }
            }
        }

        // Not running, or not linked: linking, in the tab itself
        // (core/walink.go). The warning is `tend whatsapp link`'s, and
        // nothing is linked until the owner accepts it here.
        Column {
            id: linking
            visible: !!wa.s && !wa.linked
            width: parent.width
            spacing: 8
            readonly property var l: (wa.s && wa.s.link) || null
            property bool accepted: false
            property bool byPhone: false

            Button {
                visible: !!wa.s && !wa.s.running
                label: wa.s && wa.s.busy ? "starting…" : "start tend-whatsapp"
                onClicked: wa.act({ do: "start" })
            }

            // The warning, before anything is asked of WhatsApp.
            Rectangle {
                visible: !!wa.s && wa.s.running && !linking.l
                width: parent.width
                height: warn.implicitHeight + 20
                radius: 7
                color: Qt.rgba(theme.red.r, theme.red.g, theme.red.b, 0.08)
                border.width: 1
                border.color: Qt.rgba(theme.red.r, theme.red.g, theme.red.b, 0.4)
                Column {
                    id: warn
                    x: 10
                    y: 10
                    width: parent.width - 20
                    spacing: 6
                    Text { text: "Before linking"; color: theme.red; font.pixelSize: 13; font.bold: true }
                    Repeater {
                        model: [
                            "tend links as a companion device, as WhatsApp Web does, through whatsmeow — a program WhatsApp did not write and does not allow. This is against WhatsApp's terms of service. WhatsApp can BAN THE NUMBER for it, without warning, and a banned number may not come back. Do not link a number you cannot afford to lose.",
                            "The conversations are kept on this machine only, and are read by the AI agents you give the tools to. The agents send what they read to their providers (Anthropic, OpenAI, …) as part of their work.",
                            "LGPD: these are conversations with your customers — personal data of theirs. Handing them to AI agents is processing that data; you are the controller, and are answerable for having a basis for it, telling your customers, and erasing it when asked (disconnecting erases everything kept here, as removing the device from the phone does).",
                            "No reply is sent without your approval: the agents only propose."
                        ]
                        delegate: Text {
                            required property var modelData
                            width: warn.width
                            text: "• " + modelData
                            color: theme.text
                            font.pixelSize: 11
                            wrapMode: Text.Wrap
                        }
                    }
                    // Said by the owner, not assumed: the box starts empty.
                    Row {
                        spacing: 8
                        Rectangle {
                            width: 16
                            height: 16
                            radius: 4
                            anchors.verticalCenter: parent.verticalCenter
                            color: linking.accepted ? theme.red : "transparent"
                            border.width: 1
                            border.color: linking.accepted ? theme.red : theme.overlay0
                            Text { anchors.centerIn: parent; visible: linking.accepted; text: "✓"; color: theme.base; font.pixelSize: 11; font.bold: true }
                            MouseArea { anchors.fill: parent; anchors.margins: -4; cursorShape: Qt.PointingHandCursor; onClicked: linking.accepted = !linking.accepted }
                        }
                        Text {
                            width: warn.width - 24
                            text: "I understand the number can be banned, and I answer for my customers' data"
                            color: theme.text
                            font.pixelSize: 11
                            font.bold: true
                            wrapMode: Text.Wrap
                            MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: linking.accepted = !linking.accepted }
                        }
                    }
                }
            }
            // How: a QR code, or a code typed on the phone.
            Column {
                visible: !!wa.s && wa.s.running && !linking.l
                width: parent.width
                spacing: 6
                Row {
                    spacing: 4
                    Button { label: "QR code"; primary: !linking.byPhone; onClicked: linking.byPhone = false }
                    Button { label: "code on the phone"; primary: linking.byPhone; onClicked: linking.byPhone = true }
                }
                Rectangle {
                    visible: linking.byPhone
                    width: parent.width
                    height: 30
                    radius: 6
                    color: theme.base
                    border.color: phoneInput.activeFocus ? theme.accent : theme.surface1
                    TextInput {
                        id: phoneInput
                        anchors.fill: parent
                        anchors.margins: 7
                        color: theme.text
                        font.pixelSize: 13
                        inputMethodHints: Qt.ImhDialableCharactersOnly
                        selectByMouse: true
                    }
                    Text {
                        visible: phoneInput.text === "" && !phoneInput.activeFocus
                        x: 8; y: 7
                        text: "your number, with country code: 5511987654321"
                        color: theme.overlay0
                        font.pixelSize: 12
                    }
                }
                Button {
                    label: "link"
                    primary: true
                    enabled: linking.accepted && (!linking.byPhone || phoneInput.text.trim() !== "")
                    onClicked: wa.act({ do: "link", accept: linking.accepted, phone: linking.byPhone ? phoneInput.text : "" })
                }
            }

            // The link under way: the code to scan, drawn here as an image.
            Column {
                visible: !!linking.l
                width: parent.width
                spacing: 8
                Text {
                    width: parent.width
                    wrapMode: Text.Wrap
                    font.pixelSize: 12
                    color: theme.text
                    text: !linking.l ? ""
                        : linking.l.error ? ""
                        : linking.l.pairCode ? "On the phone: WhatsApp → Linked devices → Link a device → Link with phone number instead, and type:"
                        : linking.l.waiting ? "Asking WhatsApp for a code…"
                        : "On the phone: WhatsApp → Linked devices → Link a device, and scan this. A new code comes every " + (linking.l.timeout || 60) + " seconds."
                }
                Text {
                    visible: !!(linking.l && linking.l.pairCode)
                    text: linking.l ? linking.l.pairCode || "" : ""
                    color: theme.accent
                    font.pixelSize: 26
                    font.bold: true
                    font.letterSpacing: 3
                }
                // Dark on white whatever the theme, with the quiet zone a
                // reader needs around it.
                Rectangle {
                    visible: !!(linking.l && linking.l.qr && linking.l.size)
                    width: Math.min(parent.width, 300)
                    height: width
                    color: "white"
                    radius: 4
                    Canvas {
                        id: qr
                        anchors.fill: parent
                        readonly property var rows: (linking.l && linking.l.qr) || []
                        onRowsChanged: requestPaint()
                        onWidthChanged: requestPaint()
                        onPaint: {
                            var g = getContext("2d")
                            g.reset()
                            var n = rows.length
                            if (!n) return
                            var quiet = 4
                            var cell = Math.floor(width / (n + 2 * quiet))
                            var off = Math.floor((width - cell * n) / 2)
                            g.fillStyle = "black"
                            for (var y = 0; y < n; y++)
                                for (var x = 0; x < n; x++)
                                    if (rows[y].charAt(x) === "1") g.fillRect(off + x * cell, off + y * cell, cell, cell)
                        }
                    }
                }
                Text {
                    visible: !!(linking.l && linking.l.error)
                    width: parent.width
                    text: linking.l ? linking.l.error || "" : ""
                    color: theme.red
                    font.pixelSize: 12
                    wrapMode: Text.Wrap
                }
                Button { label: "give up"; onClicked: wa.act({ do: "link-cancel" }) }
            }
        }

        // The replies waiting for the owner, first: an agent is waiting on
        // each one.
        Text {
            visible: wa.linked && wa.s.replies.length > 0
            topPadding: 4
            text: "WAITING FOR YOU · " + (wa.s ? wa.s.replies.length : 0)
            color: theme.yellow
            font.pixelSize: 11
            font.bold: true
            font.letterSpacing: 1
        }
        Repeater {
            model: wa.linked ? wa.s.replies : []
            delegate: Rectangle {
                id: reply
                required property var modelData
                width: head.width
                height: replyCol.height + 16
                radius: 7
                color: theme.surface0
                border.color: modelData.state === "failed" ? theme.red : theme.surface1
                Column {
                    id: replyCol
                    x: 10
                    y: 8
                    width: parent.width - 20
                    spacing: 4
                    Text {
                        width: parent.width
                        text: "to " + reply.modelData.chatName + (reply.modelData.by ? "  ·  from " + reply.modelData.by : "") + "  ·  " + reply.modelData.at
                        textFormat: Text.PlainText
                        color: theme.subtext
                        font.pixelSize: 11
                        elide: Text.ElideRight
                    }
                    Text {
                        width: parent.width
                        text: reply.modelData.text
                        textFormat: Text.PlainText
                        color: theme.text
                        font.pixelSize: 13
                        wrapMode: Text.Wrap
                        maximumLineCount: 4
                        elide: Text.ElideRight
                    }
                    Text {
                        visible: !!reply.modelData.error
                        width: parent.width
                        text: "the send failed: " + (reply.modelData.error || "")
                        textFormat: Text.PlainText
                        color: theme.red
                        font.pixelSize: 11
                        wrapMode: Text.Wrap
                    }
                    Row {
                        spacing: 6
                        Button { label: "approve…"; primary: true; onClicked: wa.act({ do: "confirm", id: reply.modelData.id }) }
                        Button { label: "reject"; onClicked: wa.act({ do: "reject", id: reply.modelData.id }) }
                    }
                }
            }
        }

        // Search, over every chat kept.
        Rectangle {
            visible: wa.linked
            width: parent.width
            height: 30
            radius: 6
            color: theme.base
            border.color: query.activeFocus ? theme.accent : theme.surface1
            TextInput {
                id: query
                anchors.fill: parent
                anchors.leftMargin: 8
                anchors.rightMargin: 8
                verticalAlignment: TextInput.AlignVCenter
                color: theme.text
                font.pixelSize: 13
                clip: true
                selectByMouse: true
                onAccepted: wa.act({ do: "search", query: text })
            }
            Text {
                visible: query.text === "" && !query.activeFocus
                anchors.left: parent.left
                anchors.leftMargin: 8
                anchors.verticalCenter: parent.verticalCenter
                text: "search the messages (enter)"
                color: theme.overlay0
                font.pixelSize: 12
            }
        }
        Row {
            visible: wa.linked && (!!wa.s.open || !!wa.s.query)
            spacing: 8
            Text {
                text: "← " + (wa.s && wa.s.open ? wa.s.open.name : "")
                visible: !!(wa.s && wa.s.open) && !naming.visible
                textFormat: Text.PlainText
                color: theme.accent
                font.pixelSize: 13
                font.bold: true
                MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: wa.act({ do: "back" }) }
            }
            // The owner's name for the chat: a customer the phone has no
            // contact for is a bare number otherwise. Kept by the daemon
            // over WhatsApp's names, and the agents find the chat by it.
            Text {
                visible: !!(wa.s && wa.s.open) && !naming.visible
                anchors.verticalCenter: parent.verticalCenter
                text: wa.s && wa.s.open && !wa.s.open.named ? "✎ give a name" : "✎ rename"
                color: nameArea.containsMouse ? theme.text : theme.overlay0
                font.pixelSize: 11
                MouseArea {
                    id: nameArea
                    anchors.fill: parent
                    anchors.margins: -4
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: {
                        nameInput.text = wa.s.open.named ? wa.s.open.name : ""
                        naming.visible = true
                        nameInput.forceActiveFocus()
                    }
                }
            }
            Rectangle {
                id: naming
                visible: false
                width: head.width - 90
                height: 28
                radius: 6
                color: theme.base
                border.color: nameInput.activeFocus ? theme.accent : theme.surface1
                TextInput {
                    id: nameInput
                    anchors.fill: parent
                    anchors.margins: 6
                    color: theme.text
                    font.pixelSize: 13
                    selectByMouse: true
                    clip: true
                    onAccepted: { wa.act({ do: "label", chat: wa.s.open.jid, text: text }); naming.visible = false }
                    Keys.onEscapePressed: naming.visible = false
                }
                Text {
                    visible: nameInput.text === ""
                    x: 7
                    y: 6
                    text: "a name for " + (wa.s && wa.s.open ? wa.s.open.number : "") + " — empty: WhatsApp's"
                    color: theme.overlay0
                    font.pixelSize: 12
                }
            }
            Text {
                visible: naming.visible
                anchors.verticalCenter: parent.verticalCenter
                text: "save"
                color: theme.accent
                font.pixelSize: 12
                font.bold: true
                MouseArea {
                    anchors.fill: parent
                    anchors.margins: -4
                    cursorShape: Qt.PointingHandCursor
                    onClicked: { wa.act({ do: "label", chat: wa.s.open.jid, text: nameInput.text }); naming.visible = false }
                }
            }
            Text {
                visible: !!(wa.s && !!wa.s.query && !wa.s.open)
                text: "found for “" + (wa.s ? wa.s.query : "") + "” · clear"
                textFormat: Text.PlainText
                color: theme.accent
                font.pixelSize: 12
                MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: { query.text = ""; wa.act({ do: "search", query: "" }) } }
            }
        }
    }

    // A chat's messages, the results of a search, or the chats.
    ListView {
        id: list
        visible: wa.linked
        anchors.top: head.bottom
        anchors.topMargin: 8
        anchors.bottom: composer.visible ? composer.top : parent.bottom
        anchors.bottomMargin: composer.visible ? 8 : 24
        width: parent.width
        clip: true
        // A chat's messages space themselves (a run close, a new one apart).
        spacing: mode === "chat" ? 0 : 4
        readonly property string mode: !wa.s ? "" : wa.s.open ? "chat" : !!wa.s.query ? "found" : "chats"
        model: !wa.s ? [] : mode === "chat" ? (wa.s.messages || []) : mode === "found" ? (wa.s.results || []) : wa.s.chats
        onCountChanged: if (mode === "chat") showFocus()
        // The chat opens at its end, or, opened from a task, at the
        // message the task came from.
        function showFocus() {
            var f = wa.s && wa.s.focus
            var ms = (wa.s && wa.s.messages) || []
            for (var i = 0; f && i < ms.length; i++) {
                if (ms[i].id === f) { positionViewAtIndex(i, ListView.Center); return }
            }
            positionViewAtEnd()
        }
        delegate: Loader {
            required property var modelData
            width: ListView.view.width
            sourceComponent: list.mode === "chats" ? chatRow : message
            property var row: modelData
        }
        Text {
            visible: list.count === 0
            width: parent.width
            wrapMode: Text.Wrap
            text: list.mode === "found" ? "Nothing found." : "No chats kept yet: they arrive as WhatsApp sends them."
            color: theme.overlay0
            font.pixelSize: 12
        }
    }

    Component {
        id: chatRow
        Rectangle {
            readonly property var c: parent.row
            height: 46
            radius: 6
            color: chatArea.containsMouse ? theme.surface0 : "transparent"
            Text {
                x: 8
                y: 6
                width: parent.width - 70
                // A chat with no name kept is its number, in italics: one
                // to name, from the chat's header.
                text: c.name
                maximumLineCount: 1
                textFormat: Text.PlainText
                color: c.named ? theme.text : theme.subtext
                font.italic: !c.named
                font.pixelSize: 13
                elide: Text.ElideRight
            }
            Text {
                anchors.right: parent.right
                anchors.rightMargin: 8
                y: 7
                text: c.last || ""
                color: theme.overlay0
                font.pixelSize: 11
            }
            Text {
                x: 8
                y: 25
                width: parent.width - 16
                text: c.lastText || ""
                textFormat: Text.PlainText
                color: theme.subtext
                font.pixelSize: 11
                elide: Text.ElideRight
                // One line, whatever the message: it is a preview, and the
                // row is a line tall (core.oneLine makes it one already).
                maximumLineCount: 1
                wrapMode: Text.NoWrap
            }
            MouseArea { id: chatArea; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: wa.act({ do: "chat", chat: c.jid }) }
        }
    }

    // A message, laid out as a messenger's (core.waLayout): the day once,
    // above the first message of each day; one person's run of messages
    // together, their name once in a group; the time in the bubble's
    // corner; media as a card that opens it. Every bubble had its sender
    // and full date over it, and the owner found the chat hard to read.
    Component {
        id: message
        Item {
            id: msgItem
            readonly property var m: parent.row
            readonly property bool group: !!(wa.s && wa.s.open && wa.s.open.jid.indexOf("@g.us") > 0)
            readonly property bool media: ["image", "video", "document", "sticker", "audio"].indexOf(m.kind) >= 0
            readonly property real maxW: width * 0.82
            height: (dayChip.visible ? dayChip.height + 12 : 0) + (m.first ? 8 : 2) + bubble.height
            readonly property bool focused: !!(wa.s && wa.s.focus) && wa.s.focus === m.id
            // Hovering a message offers to make it a task, beside it.
            HoverHandler { id: msgHover }
            Rectangle {
                id: toTask
                visible: msgHover.hovered && !!m.id
                z: 2
                anchors.verticalCenter: bubble.verticalCenter
                x: m.fromMe ? bubble.x - width - 6 : bubble.x + bubble.width + 6
                width: toTaskText.implicitWidth + 14
                height: 22
                radius: 11
                color: toTaskArea.containsMouse ? theme.accent : theme.surface1
                Text { id: toTaskText; anchors.centerIn: parent; text: "+ task"; color: toTaskArea.containsMouse ? theme.base : theme.text; font.pixelSize: 11 }
                MouseArea {
                    id: toTaskArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: Bridge.call("agenda", { do: "from-whatsapp", chat: m.chat || (wa.s.open && wa.s.open.jid) || "", message: m.id,
                                                       text: m.transcript || m.text || m.caption || "", label: (wa.s.open && wa.s.open.name) || m.from || "" })
                }
            }

            // The day, once.
            Rectangle {
                id: dayChip
                visible: !!m.dayBreak
                anchors.horizontalCenter: parent.horizontalCenter
                y: 4
                width: dayText.implicitWidth + 20
                height: 20
                radius: 10
                color: theme.surface0
                Text { id: dayText; anchors.centerIn: parent; text: m.day || ""; color: theme.subtext; font.pixelSize: 10; font.bold: true }
            }

            Rectangle {
                id: bubble
                y: (dayChip.visible ? dayChip.height + 12 : 0) + (m.first ? 8 : 2)
                x: m.fromMe ? parent.width - width : 0
                // As wide as its widest line, within the chat's width;
                // measured apart from the text, which wraps at the width.
                TextMetrics { id: bodyM; font.pixelSize: 13; text: msgItem.media && !m.transcript ? "" : (m.text || "") }
                width: Math.min(msgItem.maxW, Math.max(msgItem.media ? 220 : 0, bodyM.advanceWidth + 2, nameRow.visible ? nameText.implicitWidth : 0) + 58)
                height: content.height + 12
                radius: 10
                color: m.fromMe ? Qt.rgba(theme.accent.r, theme.accent.g, theme.accent.b, 0.22) : theme.surface0
                // The message a task came from, when the chat was opened
                // from the task.
                border.color: msgItem.focused ? theme.yellow : "transparent"
                border.width: msgItem.focused ? 2 : 0
                Column {
                    id: content
                    x: 10
                    y: 6
                    width: bubble.width - 20
                    spacing: 3
                    // A group's sender, once per run.
                    Row {
                        id: nameRow
                        visible: msgItem.group && !m.fromMe && !!m.first
                        Text { id: nameText; text: m.from || ""; textFormat: Text.PlainText; color: root.tintOf(m.from || ""); font.pixelSize: 11; font.bold: true }
                    }
                    // Media: a card with what it is, and what can be done.
                    Rectangle {
                        visible: msgItem.media
                        width: content.width
                        height: 40
                        radius: 7
                        color: Qt.rgba(0, 0, 0, 0.18)
                        Text {
                            id: mediaGlyph
                            x: 10
                            anchors.verticalCenter: parent.verticalCenter
                            text: m.kind === "image" ? "🖼" : m.kind === "video" ? "🎬" : m.kind === "audio" ? "🎤" : m.kind === "sticker" ? "🙂" : "📄"
                            font.pixelSize: 18
                        }
                        Column {
                            anchors.left: mediaGlyph.right
                            anchors.leftMargin: 8
                            anchors.right: mediaAction.left
                            anchors.rightMargin: 6
                            anchors.verticalCenter: parent.verticalCenter
                            Text {
                                width: parent.width
                                text: m.kind === "image" ? "Photo" : m.kind === "video" ? "Video" : m.kind === "audio" ? "Voice message" : m.kind === "sticker" ? "Sticker" : "Document"
                                color: theme.text
                                font.pixelSize: 12
                                font.bold: true
                                elide: Text.ElideRight
                            }
                            Text {
                                width: parent.width
                                // The caption, the file's name, the length
                                // (core.waCaption).
                                text: m.caption || ""
                                visible: text !== ""
                                textFormat: Text.PlainText
                                color: theme.subtext
                                font.pixelSize: 11
                                elide: Text.ElideRight
                            }
                        }
                        Text {
                            id: mediaAction
                            anchors.right: parent.right
                            anchors.rightMargin: 10
                            anchors.verticalCenter: parent.verticalCenter
                            visible: text !== ""
                            text: m.kind === "audio"
                                  ? (m.transcribing ? "transcribing…" : m.canTranscribe ? "transcribe" : "")
                                  : (m.opening ? "opening…" : m.canOpen ? "open" : "")
                            color: actArea.containsMouse ? theme.text : theme.accent
                            font.pixelSize: 11
                            font.bold: true
                            MouseArea {
                                id: actArea
                                anchors.fill: parent
                                anchors.margins: -6
                                hoverEnabled: true
                                cursorShape: Qt.PointingHandCursor
                                enabled: !m.transcribing && !m.opening
                                onClicked: {
                                    if (m.kind === "audio") {
                                        if (wa.s && wa.s.transcribe && wa.s.transcribe.ready) wa.act({ do: "transcribe", chat: m.chat, message: m.id })
                                        else setupBox.visible = true
                                    } else wa.act({ do: "open-media", chat: m.chat, message: m.id })
                                }
                            }
                        }
                    }
                    // A voice message's words, once transcribed.
                    Text {
                        visible: !!m.transcript
                        width: content.width
                        text: "“" + (m.transcript || "") + "”"
                        textFormat: Text.PlainText
                        color: theme.text
                        font.pixelSize: 13
                        font.italic: true
                        wrapMode: Text.WrapAtWordBoundaryOrAnywhere
                    }
                    // The text: links and long words break inside the
                    // bubble rather than run out of it.
                    Text {
                        id: body
                        visible: !msgItem.media && (m.text || "") !== ""
                        width: content.width
                        text: m.text || ""
                        textFormat: Text.PlainText
                        color: theme.text
                        font.pixelSize: 13
                        font.italic: m.kind === "deleted"
                        wrapMode: Text.WrapAtWordBoundaryOrAnywhere
                        lineHeight: 1.1
                    }
                    // The time, in the corner.
                    Text {
                        width: content.width
                        horizontalAlignment: Text.AlignRight
                        text: m.time || m.at || ""
                        color: theme.overlay0
                        font.pixelSize: 9
                    }
                }
                MouseArea {
                    anchors.fill: parent
                    z: -1
                    enabled: list.mode === "found"
                    cursorShape: enabled ? Qt.PointingHandCursor : Qt.ArrowCursor
                    onClicked: wa.act({ do: "chat", chat: m.chat })
                }
            }
        }
    }

    // Writing to the chat open. "send" proposes it and shows it in the
    // confirmation below, with the chat and the exact text: it is sent
    // only from there, as an agent's reply is (core/wasend.go).
    Column {
        id: composer
        visible: wa.linked && !!(wa.s && wa.s.open)
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        anchors.bottomMargin: 4
        spacing: 6
        Rectangle {
            width: parent.width
            height: Math.min(120, Math.max(36, draft.contentHeight + 16))
            radius: 8
            color: theme.base
            border.color: draft.activeFocus ? theme.accent : theme.surface1
            TextEdit {
                id: draft
                anchors.fill: parent
                anchors.margins: 8
                color: theme.text
                font.pixelSize: 13
                wrapMode: TextEdit.Wrap
                selectByMouse: true
                clip: true
                // Enter is a new line; Ctrl+Enter asks to send.
                Keys.onReturnPressed: (e) => {
                    if (e.modifiers & Qt.ControlModifier) { sendDraft.clicked(); e.accepted = true }
                    else e.accepted = false
                }
            }
            Text {
                visible: draft.text === "" && !draft.activeFocus
                x: 9
                y: 9
                text: "Write to " + (wa.s && wa.s.open ? wa.s.open.name : "") + "…"
                textFormat: Text.PlainText
                color: theme.overlay0
                font.pixelSize: 12
            }
        }
        Row {
            spacing: 8
            Button {
                id: sendDraft
                label: "send…"
                primary: true
                enabled: draft.text.trim() !== "" && !(wa.s && wa.s.confirm)
                onClicked: {
                    wa.act({ do: "write", chat: wa.s.open.jid, text: draft.text })
                    draft.text = ""
                }
            }
            Text {
                anchors.verticalCenter: parent.verticalCenter
                text: "Ctrl+Enter · you confirm before it goes"
                color: theme.overlay0
                font.pixelSize: 10
            }
        }
    }

    // The confirmation: what will be sent, to whom, exactly. "send" is the
    // only thing in the window that calls the daemon's approve.
    Rectangle {
        visible: !!(wa.s && wa.s.confirm)
        anchors.fill: parent
        anchors.margins: -14
        color: Qt.rgba(0, 0, 0, 0.55)
        MouseArea { anchors.fill: parent }
        Rectangle {
            anchors.centerIn: parent
            width: parent.width - 28
            height: confirmCol.height + 28
            radius: 10
            color: theme.mantle
            border.color: theme.accent
            Column {
                id: confirmCol
                x: 14
                y: 14
                width: parent.width - 28
                spacing: 10
                Text {
                    width: parent.width
                    wrapMode: Text.Wrap
                    text: "Send this to " + (wa.s && wa.s.confirm ? wa.s.confirm.chatName : "") + "?"
                    textFormat: Text.PlainText
                    color: theme.text
                    font.pixelSize: 15
                    font.bold: true
                }
                Text {
                    width: parent.width
                    text: wa.s && wa.s.confirm ? wa.s.confirm.chat : ""
                    textFormat: Text.PlainText
                    color: theme.overlay0
                    font.pixelSize: 11
                }
                Rectangle {
                    width: parent.width
                    height: exact.height + 16
                    radius: 6
                    color: theme.base
                    border.color: theme.surface1
                    Text {
                        id: exact
                        x: 8
                        y: 8
                        width: parent.width - 16
                        text: wa.s && wa.s.confirm ? wa.s.confirm.text : ""
                        textFormat: Text.PlainText
                        color: theme.text
                        font.pixelSize: 13
                        wrapMode: Text.Wrap
                    }
                }
                Text {
                    width: parent.width
                    wrapMode: Text.Wrap
                    text: "It goes from your number, in your name"
                          + (wa.s && wa.s.confirm && wa.s.confirm.by && wa.s.confirm.by !== "you, in tend-desktop" ? ", proposed by " + wa.s.confirm.by : "") + "."
                    textFormat: Text.PlainText
                    color: theme.subtext
                    font.pixelSize: 11
                }
                Row {
                    spacing: 8
                    Button {
                        label: "send"
                        primary: true
                        onClicked: wa.act({ do: "approve", id: wa.s.confirm.id })
                    }
                    Button { label: "cancel"; onClicked: wa.act({ do: "cancel" }) }
                }
            }
        }
    }

    component Button: Rectangle {
        id: button
        property string label: ""
        property bool primary: false
        signal clicked()
        width: buttonText.implicitWidth + 20
        height: 26
        radius: 6
        // Item's own enabled: a button not enabled takes no click, and
        // says so by fading — the link button until the risk is accepted.
        opacity: enabled ? 1 : 0.4
        color: primary ? (buttonArea.containsMouse ? Qt.lighter(theme.accent, 1.1) : theme.accent)
                       : (buttonArea.containsMouse ? theme.overlay0 : theme.surface1)
        Text {
            id: buttonText
            anchors.centerIn: parent
            text: button.label
            color: button.primary ? theme.base : theme.text
            font.pixelSize: 12
            font.bold: button.primary
        }
        MouseArea { id: buttonArea; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: button.clicked() }
    }
}
