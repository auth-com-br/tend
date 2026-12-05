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
        var at = {}
        for (var i = 0; i < msgs.length; i++) at[msgs[i].id] = i
        // Rows no longer in the conversation go: the oldest, past the
        // core's newest 150, or all of them when it is another one.
        for (var r = msgModel.count - 1; r >= 0; r--)
            if (!(msgModel.get(r).mid in at)) msgModel.remove(r)
        // What is left must be the conversation's first messages, in order;
        // anything else is built again.
        for (r = 0; r < msgModel.count; r++)
            if (at[msgModel.get(r).mid] !== r) { msgModel.clear(); break }
        // A message told again — a chat pane's streamed answer, grown — is
        // replaced where it is, only when it changed, so the rows before it
        // keep their place and what is opened in them.
        for (r = 0; r < msgModel.count; r++) {
            var s = JSON.stringify(msgs[r])
            if (msgModel.get(r).m !== s) msgModel.setProperty(r, "m", s)
        }
        for (var j = msgModel.count; j < msgs.length; j++)
            msgModel.append({ mid: msgs[j].id, m: JSON.stringify(msgs[j]) })
        // What the agent is in the middle of, as far as the conversation
        // says: Claude writes each block as it is done, so a tool call last
        // with no result after it is a tool running; anything else while it
        // works is it thinking.
        var last = msgs.length ? msgs[msgs.length - 1] : null
        var b = last && last.blocks && last.blocks.length ? last.blocks[last.blocks.length - 1] : null
        var running = b && b.type === "tool-use" && b.status !== "completed" && b.status !== "failed"
        pendingCall = running ? (b.callId || "") : ""
        pendingTool = running ? b.tool + (b.input ? " · " + b.input : "") : ""
    }

    // A chat pane (`tend acp`): its turn, plan and question are its
    // helper's, told with the chat; what is sent goes to its agent.
    readonly property bool acp: !!(conv && conv.acp)
    readonly property var plan: conv && conv.plan ? conv.plan : []
    readonly property var question: conv && conv.question ? conv.question : null
    // The chat pane's agent is gone: its chat stays to be read, the box
    // takes nothing more.
    readonly property bool ended: !!(conv && conv.ended)

    // The tool call running now (its callId) and how to name it; empty when
    // none. Shown only while the agent works.
    property string pendingCall: ""
    property string pendingTool: ""
    readonly property bool working: acp ? !!(conv && conv.working) : pstate === "working"
    // When this turn began, for the time shown beside what it is doing.
    property double workingSince: 0
    property int elapsed: 0
    onWorkingChanged: {
        workingSince = working ? Date.now() : 0
        elapsed = 0
        if (list.following) Qt.callLater(list.positionViewAtEnd)
    }
    Timer {
        interval: 1000
        repeat: true
        running: chat.working && chat.visible
        onTriggered: chat.elapsed = Math.round((Date.now() - chat.workingSince) / 1000)
    }
    function since(s) {
        return s < 60 ? s + "s" : Math.floor(s / 60) + "m " + (s % 60) + "s"
    }

    ListView {
        id: list
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.bottom: planBox.top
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
        // A chat pane's answer grows in place, which adds no row: the list
        // follows its height too, or a streamed answer runs out of sight.
        onContentHeightChanged: if (following && !glide.running) Qt.callLater(positionViewAtEnd)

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
        // A message arriving fades in rather than appearing at once.
        add: Transition {
            NumberAnimation { property: "opacity"; from: 0; to: 1; duration: 200; easing.type: Easing.OutQuad }
        }
        footer: Item {
            width: list.width
            height: waiting.visible ? waiting.height + 10 : (busy.visible ? busy.height + 10 : 4)
            // While the agent works: three dots in turn, what it is doing,
            // and for how long.
            Row {
                id: busy
                visible: chat.working
                y: 10
                height: 22
                spacing: 8
                Row {
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 4
                    Repeater {
                        model: 3
                        Rectangle {
                            required property int index
                            width: 6; height: 6; radius: 3
                            color: theme.yellow
                            opacity: 0.25
                            SequentialAnimation on opacity {
                                running: busy.visible
                                loops: Animation.Infinite
                                PauseAnimation { duration: index * 160 }
                                NumberAnimation { to: 1; duration: 320; easing.type: Easing.InOutQuad }
                                NumberAnimation { to: 0.25; duration: 320; easing.type: Easing.InOutQuad }
                                PauseAnimation { duration: (2 - index) * 160 }
                            }
                        }
                    }
                }
                Text {
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.min(implicitWidth, list.width - 120)
                    text: chat.pendingTool !== "" ? "Running " + chat.pendingTool : "Thinking…"
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    color: theme.subtext
                    font.family: chat.sans
                    font.pixelSize: 12
                }
                Text {
                    anchors.verticalCenter: parent.verticalCenter
                    visible: chat.elapsed > 0
                    text: chat.since(chat.elapsed)
                    color: theme.overlay0
                    font.family: chat.sans
                    font.pixelSize: 12
                }
            }
            Rectangle {
                id: waiting
                // A chat pane's question is its own card, over the box.
                visible: chat.pstate === "blocked" && !chat.acp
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
            status: block.status || ""
            running: chat.working && block.callId !== "" && block.callId === chat.pendingCall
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
        // A tool call still running: a dot pulses before its name.
        property bool running: false
        // A chat pane's call says where it is: pending grey, in progress
        // pulsing yellow, completed green, failed red.
        property string status: ""
        readonly property bool dot: running || status !== ""
        // Only while a turn is under way: a call the agent left in progress
        // when it was stopped is not running any more.
        readonly property bool pulsing: running || (status === "in_progress" && chat.working)
        // A pulse stopped halfway would leave the finished dot faded.
        onPulsingChanged: if (!pulsing) statusDot.opacity = 1
        width: parent ? parent.width : 0
        height: head.height + (open ? det.height + 8 : 0) + 8
        radius: 6
        color: theme.mantle
        border.color: error ? theme.red : theme.surface0
        Text {
            id: head
            x: fold.dot ? 24 : 10; y: 4
            width: parent.width - x - 10
            text: (fold.open ? "▾ " : "▸ ") + fold.title
            elide: Text.ElideRight
            maximumLineCount: 1
            textFormat: Text.PlainText
            color: fold.dim ? theme.overlay0 : (fold.error ? theme.red : theme.subtext)
            font.family: fold.mono ? "monospace" : chat.sans
            font.pixelSize: 12
        }
        Rectangle {
            id: statusDot
            visible: fold.dot
            x: 10
            y: 4 + (head.height - height) / 2
            width: 7; height: 7; radius: 4
            color: fold.status === "completed" ? theme.green : fold.status === "failed" ? theme.red
                 : fold.pulsing ? theme.yellow : theme.overlay0
            SequentialAnimation on opacity {
                running: fold.pulsing
                loops: Animation.Infinite
                NumberAnimation { to: 0.3; duration: 600; easing.type: Easing.InOutQuad }
                NumberAnimation { to: 1; duration: 600; easing.type: Easing.InOutQuad }
            }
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

    // Above the box: a chat pane's question, one button per option, and its
    // agent's plan, a line per step.
    Column {
        id: planBox
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: composer.top
        anchors.leftMargin: 10
        anchors.rightMargin: 10
        anchors.bottomMargin: askCard.visible || chat.plan.length > 0 ? 6 : 0
        spacing: 6
        Rectangle {
            id: askCard
            visible: chat.question !== null
            width: parent.width
            height: visible ? askCol.height + 20 : 0
            radius: 6
            color: Qt.rgba(theme.yellow.r, theme.yellow.g, theme.yellow.b, 0.12)
            border.color: theme.yellow
            Column {
                id: askCol
                x: 12; y: 10
                width: parent.width - 24
                spacing: 8
                Text {
                    width: parent.width
                    text: chat.question ? "Allow " + (chat.question.title || chat.question.tool || "this") + "?" : ""
                    wrapMode: Text.Wrap
                    textFormat: Text.PlainText
                    color: theme.text
                    font.family: chat.sans
                    font.pixelSize: 13
                }
                Flow {
                    width: parent.width
                    spacing: 6
                    Repeater {
                        model: chat.question ? chat.question.options || [] : []
                        delegate: ChatButton {
                            required property var modelData
                            label: modelData.name || modelData.id
                            primary: (modelData.kind || "").indexOf("allow") === 0
                            onClicked: Bridge.call("chat.answer", { pane: chat.pane, question: chat.question.id, option: modelData.id })
                        }
                    }
                }
            }
        }
        Rectangle {
            visible: chat.plan.length > 0
            width: parent.width
            height: visible ? planCol.height + 12 : 0
            radius: 6
            color: theme.mantle
            border.color: theme.surface0
            Column {
                id: planCol
                x: 10; y: 6
                width: parent.width - 20
                spacing: 2
                Repeater {
                    model: chat.plan
                    delegate: Text {
                        required property var modelData
                        width: planCol.width
                        text: (modelData.status === "completed" ? "☑ " : modelData.status === "in_progress" ? "◐ " : "☐ ") + modelData.content
                        elide: Text.ElideRight
                        textFormat: Text.PlainText
                        color: modelData.status === "completed" ? theme.overlay0 : modelData.status === "in_progress" ? theme.text : theme.subtext
                        font.strikeout: modelData.status === "completed"
                        font.family: chat.sans
                        font.pixelSize: 12
                    }
                }
            }
        }
    }

    // What is written here is typed into the pane: Enter sends, Shift+Enter
    // is a new line. In a chat pane, it is a prompt to its agent.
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
                readOnly: chat.ended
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
                    visible: input.text === "" && (!input.activeFocus || chat.ended)
                    text: chat.ended ? "The agent has ended. A new chat is in + › Chat." : "Message the agent…"
                    color: theme.overlay0
                    font.pixelSize: 13
                }
            }
        }
        ChatButton {
            id: send
            visible: !chat.ended
            anchors.right: parent.right
            anchors.rightMargin: 6
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 6
            label: chat.working && input.text === "" ? "Stop" : "Send"
            primary: label === "Send"
            onClicked: label === "Stop" ? Bridge.call("chat.stop", { pane: chat.pane }) : chat.send()
        }
    }

    function send() {
        var text = input.text.replace(/\s+$/, "")
        if (text === "" || chat.ended) return
        Bridge.call("chat.send", { pane: chat.pane, text: text })
        input.text = ""
        list.following = true
        Qt.callLater(list.positionViewAtEnd)
    }

    function focusInput() { input.forceActiveFocus() }
}
