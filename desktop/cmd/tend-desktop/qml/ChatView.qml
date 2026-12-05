// A pane shown as its agent's chat (core/chat.go): the conversation the
// agent writes, read by the server (pane.transcript), drawn as messages,
// and a box whose text is typed into the pane. It is laid over the pane's
// terminal, which stays where the agent runs and stays subscribed under it:
// Orca's "Chat UI and terminal, switch any time". Plain QtQuick, as the
// rest of the window (docs/DESKTOP.md): no Controls module.
import QtQuick
import Tend 1.0
// Qualified: panels/Keys.qml would hide the Keys attached object.
import "panels" as Panels

Rectangle {
    id: chat
    property int pane: 0
    // {messages, more, available}, from st.chats.
    property var conv: null
    // The pane's agent state: working, blocked, idle, done.
    property string pstate: ""
    signal showTerminal
    color: theme.base
    // Prose in the system's sans-serif: the pane's own font is the
    // terminal's monospace, and a conversation read in it reads as code.
    readonly property string sans: "sans-serif"

    // The terminal under the chat takes no mouse through it.
    MouseArea { anchors.fill: parent; acceptedButtons: Qt.AllButtons; onWheel: (w) => w.accepted = false }

    readonly property var messages: conv && conv.messages ? conv.messages : []

    // The list's own model, added to rather than replaced. The window is sent
    // its whole state on every change of anything, so conv is a new object
    // each time; a new array as the model would rebuild the list, put it back
    // at the top and close every line opened in it. The core's revision
    // (core/chat.go) says when the messages changed; then the new ones are
    // appended, or, when the conversation is not the one shown (a reset), the
    // list is built again.
    property int shownRev: -1
    ListModel { id: msgModel }
    onConvChanged: syncMessages()
    function syncMessages() {
        if (!conv) { msgModel.clear(); shownRev = -1; return }
        if (conv.rev === shownRev) return
        shownRev = conv.rev
        // conv itself, not messages: in onConvChanged the bindings on conv
        // have not been evaluated again yet, and messages is still the last
        // state's — every change then showed the one before it.
        var msgs = conv.messages || []
        var from = -1
        if (msgModel.count > 0) {
            var last = msgModel.get(msgModel.count - 1).mid
            for (var i = msgs.length - 1; i >= 0; i--)
                if (msgs[i].id === last) { from = i; break }
        }
        if (from < 0) msgModel.clear()
        for (var j = from + 1; j < msgs.length; j++)
            msgModel.append({ mid: msgs[j].id, m: JSON.stringify(msgs[j]) })
        // Kept to the core's newest 150: the oldest go from the top.
        while (msgModel.count > msgs.length) msgModel.remove(0)
    }

    ListView {
        id: list
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.bottom: composer.top
        anchors.margins: 10
        // Clear of the Chat | Terminal switch over the pane's corner.
        anchors.topMargin: 32
        clip: true
        spacing: 10
        model: msgModel
        // Follows the conversation while it is read at its end; scrolled up,
        // it stays where it was.
        property bool following: true
        onMovementEnded: following = atYEnd
        onCountChanged: if (following) Qt.callLater(positionViewAtEnd)

        // A wheel's notch glides rather than jumps: Qt moves a list by the
        // whole step at once, which on a mouse wheel reads as the view
        // jerking a third of a screen at a time. Notches that come while it
        // glides add to where it is going, not to where it is. A touchpad
        // already sends pixels as the fingers move, and is followed as is.
        function wheelBounds() {
            var top = originY
            return [top, Math.max(top, originY + contentHeight - height)]
        }
        NumberAnimation {
            id: glide
            target: list
            property: "contentY"
            duration: 220
            easing.type: Easing.OutCubic
            onFinished: list.following = list.atYEnd
        }
        WheelHandler {
            target: null
            onWheel: (e) => {
                var b = list.wheelBounds()
                if (e.pixelDelta.y !== 0) {
                    glide.stop()
                    list.contentY = Math.max(b[0], Math.min(b[1], list.contentY - e.pixelDelta.y))
                    list.following = list.atYEnd
                    return
                }
                var from = glide.running ? glide.to : list.contentY
                var to = Math.max(b[0], Math.min(b[1], from - e.angleDelta.y / 120 * 120))
                glide.stop()
                glide.from = list.contentY
                glide.to = to
                list.following = false
                glide.start()
            }
        }
        Component.onCompleted: positionViewAtEnd()
        header: Item {
            width: list.width
            height: chat.conv && chat.conv.more ? 26 : (chat.messages.length === 0 ? 60 : 0)
            Text {
                anchors.centerIn: parent
                color: theme.overlay0
                font.pixelSize: 11
                text: chat.conv && chat.conv.more ? "older messages are in the terminal's history"
                    : chat.messages.length === 0 ? (chat.conv && chat.conv.available === false
                        ? "No conversation to show yet: the agent has not said which one it is in."
                        : "Nothing said yet.") : ""
            }
        }
        footer: Item {
            width: list.width
            height: waiting.visible ? waiting.height + 10 : 4
            Rectangle {
                id: waiting
                visible: chat.pstate === "blocked"
                y: 10
                width: list.width
                height: 44
                radius: 6
                color: Qt.rgba(theme.yellow.r, theme.yellow.g, theme.yellow.b, 0.12)
                border.color: theme.yellow
                Text {
                    anchors.left: parent.left
                    anchors.leftMargin: 12
                    anchors.verticalCenter: parent.verticalCenter
                    text: "The agent is waiting for you."
                    color: theme.text
                    font.pixelSize: 13
                }
                ChatButton {
                    anchors.right: parent.right
                    anchors.rightMargin: 8
                    anchors.verticalCenter: parent.verticalCenter
                    label: "Open in terminal"
                    primary: true
                    onClicked: chat.showTerminal()
                }
            }
        }
        delegate: Item {
            id: msg
            required property string m
            readonly property var modelData: JSON.parse(m)
            readonly property string role: modelData.role
            width: list.width
            height: body.height
            Column {
                id: body
                width: parent.width
                spacing: 4
                Repeater {
                    model: msg.modelData.blocks
                    delegate: Loader {
                        required property var modelData
                        width: body.width
                        sourceComponent: modelData.type === "thinking" ? reasoningText
                                       : modelData.type === "tool-use" ? toolUse
                                       : modelData.type === "tool-result" ? toolResult
                                       : msg.role === "user" ? userText
                                       : msg.role === "system" ? systemText
                                       : msg.role === "reasoning" ? reasoningText : assistantText
                        property var block: modelData
                    }
                }
            }
        }
    }

    Component {
        id: userText
        Item {
            property var block: parent ? parent.block : null
            width: parent ? parent.width : 0
            height: bubble.height
            Rectangle {
                id: bubble
                anchors.right: parent.right
                width: Math.min(parent.width * 0.8, ut.implicitWidth + 24)
                height: ut.height + 16
                radius: 8
                color: theme.surface0
                Text {
                    id: ut
                    x: 12; y: 8
                    width: Math.min(chat.width * 0.8 - 44, implicitWidth)
                    text: block.text
                    wrapMode: Text.Wrap
                    color: theme.text
                    font.pixelSize: 13
                    font.family: chat.sans
                    textFormat: Text.PlainText
                }
            }
        }
    }
    Component {
        id: assistantText
        Panels.DockMarkdown {
            property var block: parent ? parent.block : null
            source: block ? block.text : ""
            font.family: chat.sans
        }
    }
    Component {
        id: systemText
        Text {
            property var block: parent ? parent.block : null
            width: parent ? parent.width : 0
            horizontalAlignment: Text.AlignHCenter
            text: block.text
            color: theme.overlay0
            font.pixelSize: 11
        }
    }
    Component {
        id: reasoningText
        Fold {
            property var block: parent ? parent.block : null
            title: "Thinking"
            detail: block.text
            dim: true
        }
    }
    Component {
        id: toolUse
        Fold {
            property var block: parent ? parent.block : null
            title: block.tool + (block.input ? "  " + block.input : "")
            detail: block.input || ""
            mono: true
        }
    }
    Component {
        id: toolResult
        Column {
            property var block: parent ? parent.block : null
            width: parent ? parent.width : 0
            spacing: 4
            Fold {
                width: parent.width
                visible: !block.patch
                title: (block.isError ? "✗ " : "↳ ") + firstLine(block.text)
                detail: block.text
                mono: true
                error: !!block.isError
            }
            Rectangle {
                visible: !!block.patch
                width: parent.width
                height: visible ? diff.height + 12 : 0
                radius: 6
                color: theme.mantle
                border.color: theme.surface0
                Column {
                    id: diff
                    x: 8; y: 6
                    width: parent.width - 16
                    Text {
                        text: block.patch && block.patch.file ? block.patch.file : "edit"
                        color: theme.subtext
                        font.pixelSize: 11
                        elide: Text.ElideMiddle
                        width: parent.width
                    }
                    Repeater {
                        model: block.patch ? block.patch.hunks : []
                        delegate: Column {
                            required property var modelData
                            width: diff.width
                            Text {
                                text: "@@ -" + modelData.oldStart + " +" + modelData.newStart + " @@"
                                color: theme.overlay0
                                font.family: "monospace"
                                font.pixelSize: 11
                            }
                            Repeater {
                                model: modelData.lines
                                delegate: Rectangle {
                                    required property string modelData
                                    width: diff.width
                                    height: dl.height
                                    color: modelData[0] === "+" ? Qt.rgba(theme.green.r, theme.green.g, theme.green.b, 0.12)
                                         : modelData[0] === "-" ? Qt.rgba(theme.red.r, theme.red.g, theme.red.b, 0.12) : "transparent"
                                    Text {
                                        id: dl
                                        width: parent.width
                                        text: modelData
                                        textFormat: Text.PlainText
                                        wrapMode: Text.WrapAnywhere
                                        color: modelData[0] === "+" ? theme.green : modelData[0] === "-" ? theme.red : theme.text
                                        font.family: "monospace"
                                        font.pixelSize: 12
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    function firstLine(s) {
        s = (s || "").trim()
        var i = s.indexOf("\n")
        var line = i < 0 ? s : s.slice(0, i) + "  …"
        return line === "" ? "(no output)" : line
    }

    // A line that opens to what it stands for: a tool's call or result, the
    // agent's thinking.
    component Fold: Rectangle {
        id: fold
        property string title
        property string detail
        property bool mono: false
        property bool dim: false
        property bool error: false
        property bool open: false
        width: parent ? parent.width : 0
        height: head.height + (open ? det.height + 8 : 0) + 8
        radius: 6
        color: theme.mantle
        border.color: error ? theme.red : theme.surface0
        Text {
            id: head
            x: 10; y: 4
            width: parent.width - 20
            text: (fold.open ? "▾ " : "▸ ") + fold.title
            elide: Text.ElideRight
            maximumLineCount: 1
            textFormat: Text.PlainText
            color: fold.dim ? theme.overlay0 : (fold.error ? theme.red : theme.subtext)
            font.family: fold.mono ? "monospace" : chat.sans
            font.pixelSize: 12
        }
        Text {
            id: det
            visible: fold.open
            x: 10; y: head.height + 8
            width: parent.width - 20
            text: fold.detail
            textFormat: Text.PlainText
            wrapMode: Text.WrapAnywhere
            color: fold.dim ? theme.subtext : theme.text
            font.family: fold.mono ? "monospace" : chat.sans
            font.pixelSize: 12
        }
        MouseArea {
            anchors.left: parent.left
            anchors.right: parent.right
            height: head.height + 8
            cursorShape: Qt.PointingHandCursor
            enabled: fold.detail !== ""
            onClicked: fold.open = !fold.open
        }
    }

    component ChatButton: Rectangle {
        property string label
        property bool primary: false
        signal clicked
        width: cbl.implicitWidth + 20
        height: 28
        radius: 6
        color: primary ? (cba.containsMouse ? Qt.lighter(theme.accent, 1.1) : theme.accent) : (cba.containsMouse ? theme.surface1 : theme.surface0)
        Text { id: cbl; anchors.centerIn: parent; text: parent.label; color: parent.primary ? theme.base : theme.text; font.pixelSize: 12 }
        MouseArea { id: cba; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: parent.clicked() }
    }

    // What is written here is typed into the pane: Enter sends, Shift+Enter
    // is a new line.
    Rectangle {
        id: composer
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        anchors.margins: 10
        height: Math.min(160, Math.max(40, input.contentHeight + 18))
        radius: 8
        color: theme.mantle
        border.color: input.activeFocus ? theme.accent : theme.surface1
        Flickable {
            id: flick
            anchors.left: parent.left
            anchors.right: send.left
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            anchors.margins: 9
            contentHeight: input.contentHeight
            clip: true
            TextEdit {
                id: input
                width: flick.width
                wrapMode: TextEdit.Wrap
                color: theme.text
                selectionColor: theme.surface1
                font.pixelSize: 13
                Keys.onPressed: (e) => {
                    if ((e.key === Qt.Key_Return || e.key === Qt.Key_Enter) && !(e.modifiers & Qt.ShiftModifier)) {
                        chat.send()
                        e.accepted = true
                    }
                }
                Text {
                    visible: input.text === "" && !input.activeFocus
                    text: "Message the agent…"
                    color: theme.overlay0
                    font.pixelSize: 13
                }
            }
        }
        ChatButton {
            id: send
            anchors.right: parent.right
            anchors.rightMargin: 6
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 6
            label: chat.pstate === "working" && input.text === "" ? "Stop" : "Send"
            primary: label === "Send"
            onClicked: label === "Stop" ? Bridge.call("chat.stop", { pane: chat.pane }) : chat.send()
        }
    }

    function send() {
        var text = input.text.replace(/\s+$/, "")
        if (text === "") return
        Bridge.call("chat.send", { pane: chat.pane, text: text })
        input.text = ""
        list.following = true
        Qt.callLater(list.positionViewAtEnd)
    }

    function focusInput() { input.forceActiveFocus() }
}
