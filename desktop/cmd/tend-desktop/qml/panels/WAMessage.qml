// A WhatsApp message, laid out as a messenger's (core.waLayout): the day
// once, above the first message of each day; one person's run of messages
// together, their name once in a group; the time in the bubble's corner;
// media as a card that opens it; "+ task" beside it on hover. The dock's
// tab and the WhatsApp screen draw the same one.
import QtQuick
import Tend 1.0

Item {
    id: msgItem
    property var m: ({})
    // s is the WhatsApp state (core.WhatsAppState); found, that the message
    // is a search's result, which opens its chat when clicked.
    property var s: null
    property bool found: false
    // needSetup asks for the transcription's setup, which is not here.
    signal needSetup()
    readonly property bool group: !!(msgItem.s && msgItem.s.open && msgItem.s.open.jid.indexOf("@g.us") > 0)
    readonly property bool media: ["image", "video", "document", "sticker", "audio"].indexOf(m.kind) >= 0
    property real widthRatio: 0.82
    readonly property real maxW: width * widthRatio
    height: (dayChip.visible ? dayChip.height + 12 : 0) + (m.first ? 8 : 2) + bubble.height
    readonly property bool focused: !!(msgItem.s && msgItem.s.focus) && msgItem.s.focus === m.id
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
            onClicked: Bridge.call("agenda", { do: "from-whatsapp", chat: m.chat || (msgItem.s.open && msgItem.s.open.jid) || "", message: m.id,
                                               text: m.transcript || m.text || m.caption || "", label: (msgItem.s.open && msgItem.s.open.name) || m.from || "" })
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
                                if (msgItem.s && msgItem.s.transcribe && msgItem.s.transcribe.ready) Bridge.call("whatsapp", { do: "transcribe", chat: m.chat, message: m.id })
                                else msgItem.needSetup()
                            } else Bridge.call("whatsapp", { do: "open-media", chat: m.chat, message: m.id })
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
            enabled: msgItem.found
            cursorShape: enabled ? Qt.PointingHandCursor : Qt.ArrowCursor
            onClicked: Bridge.call("whatsapp", { do: "chat", chat: m.chat })
        }
    }
}
