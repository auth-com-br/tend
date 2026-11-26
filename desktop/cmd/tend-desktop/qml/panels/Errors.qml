// The dock's errors: the TUI's errors panel natively (core/errors.go) — the
// errors a GlitchTip (or Sentry) server collected, by status and project,
// one opened with its stack, resolved or ignored, and handed to an agent:
// typed into the pane the tab was opened from, put in the context, or
// started in a worktree of the space's project. A server is added in the
// TUI's panel; ⟳ reads the settings again.
import QtQuick
import Tend 1.0

Item {
    id: errs
    readonly property var v: (st.dock && st.dock.errors) || ({ sources: [], scopes: [], statuses: [], errors: [] })
    function call(args) { Bridge.call("errors", args) }
    function levelColor(l) {
        switch (l) {
        case "fatal": case "error": return theme.red
        case "warning": return theme.yellow
        }
        return theme.subtext
    }

    Timer {
        id: searchLater
        interval: 400
        onTriggered: errs.call({ do: "search", query: search.text })
    }

    Column {
        id: head
        width: parent.width
        spacing: 8
        Row {
            width: parent.width
            spacing: 6
            Text { text: "Errors"; color: theme.text; font.pixelSize: 16; font.bold: true }
            Text {
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - 120
                text: [errs.v.server, errs.v.folder ? "for " + errs.v.folder : "", errs.v.busy || errs.v.reading ? "asking…" : ""].filter(Boolean).join(" · ")
                color: theme.subtext
                font.pixelSize: 12
                elide: Text.ElideRight
            }
        }
        // Connecting a server, as the TUI's connect box does
        // (internal/accounts): with none kept, or another asked for.
        Column {
            id: connectForm
            visible: !errs.v.connected || !!errs.v.adding
            width: parent.width
            spacing: 6
            readonly property var c: errs.v.connect || ({})
            Text {
                width: parent.width
                text: errs.v.connected ? "Another server" : "No GlitchTip or Sentry server is connected."
                color: theme.text
                font.pixelSize: 13
                font.bold: true
                wrapMode: Text.Wrap
            }
            Text {
                width: parent.width
                text: "Connect a server and an API token — in GlitchTip, Profile → Auth Tokens; in Sentry (https://sentry.io), User Settings → Personal Tokens — to see the errors your systems report and hand them to an agent to fix."
                color: theme.subtext
                font.pixelSize: 11
                wrapMode: Text.Wrap
            }
            DockField { id: serverURL; width: parent.width; hint: "server: https://glitchtip.example.com"; text: "https://"; onAccepted: serverToken.forceActiveFocus() }
            DockSecret { id: serverToken; width: parent.width; hint: "API token"; onAccepted: connectButton.clicked() }
            Row {
                spacing: 6
                DockChip {
                    id: connectButton
                    label: connectForm.c.testing ? "trying the token…" : "connect"
                    primary: true
                    enabled: !connectForm.c.testing && serverToken.text.trim() !== ""
                    onClicked: errs.call({ do: "connect", url: serverURL.text, token: serverToken.text })
                }
                DockChip {
                    visible: !!errs.v.adding
                    label: "cancel"
                    onClicked: errs.call({ do: "add" })
                }
            }
            Text {
                visible: !!connectForm.c.error
                width: parent.width
                text: connectForm.c.error || ""
                color: theme.red
                font.pixelSize: 11
                wrapMode: Text.Wrap
            }
            Text {
                width: parent.width
                text: "The token is tried first and kept only if the server takes it: in the system keyring when there is one, else in tend's settings file, readable by you alone."
                color: theme.overlay0
                font.pixelSize: 10
                wrapMode: Text.Wrap
            }
        }
        Flow {
            width: parent.width
            spacing: 4
            visible: !errs.v.open
            DockChip { icon: "refresh"; tip: "Read the errors again"; onClicked: errs.call({ do: "refresh" }) }
            DockChip {
                visible: !!errs.v.connected
                icon: errs.v.adding ? "cancel" : "plus"
                tip: errs.v.adding ? "Put the form away" : "Connect another GlitchTip or Sentry server"
                onClicked: errs.call({ do: "add" })
            }
            Repeater {
                model: (errs.v.sources || []).length > 1 ? errs.v.sources : []
                delegate: DockChip {
                    required property var modelData
                    required property int index
                    label: modelData
                    icon: "remote"
                    named: true
                    tip: "The errors of " + modelData
                    chosen: errs.v.source === index
                    onClicked: errs.call({ do: "source", index: index })
                }
            }
        }
        Flow {
            visible: errs.v.connected && !errs.v.open
            width: parent.width
            spacing: 4
            Repeater {
                model: errs.v.statuses || []
                delegate: DockChip {
                    required property var modelData
                    required property int index
                    label: modelData
                    icon: modelData === "resolved" ? "closed" : modelData === "ignored" ? "ignore" : "issue"
                    tip: "The " + modelData + " errors"
                    chosen: errs.v.status === index
                    onClicked: errs.call({ do: "status", index: index })
                }
            }
        }
        Flow {
            visible: errs.v.connected && !errs.v.open && (errs.v.scopes || []).length > 0
            width: parent.width
            spacing: 4
            Repeater {
                model: errs.v.scopes || []
                delegate: DockChip {
                    required property var modelData
                    required property int index
                    label: modelData
                    icon: index === 0 ? "list" : "repo"
                    named: true
                    tip: index === 0 ? "Every project" : "Only " + modelData
                    chosen: errs.v.scope === index
                    onClicked: errs.call({ do: "scope", index: index })
                }
            }
        }
        DockField {
            id: search
            visible: errs.v.connected && !errs.v.open
            width: parent.width
            hint: "search: timeout level:error"
            onTextChanged: searchLater.restart()
            onAccepted: { searchLater.stop(); errs.call({ do: "search", query: search.text }) }
        }
    }

    ListView {
        visible: errs.v.connected && !errs.v.open
        anchors.top: head.bottom
        anchors.topMargin: 8
        anchors.bottom: message.top
        width: parent.width
        clip: true
        spacing: 2
        model: errs.v.errors || []
        delegate: Rectangle {
            id: row
            required property var modelData
            width: ListView.view.width
            height: rowCol.height + 10
            radius: 6
            color: rowArea.containsMouse ? theme.surface0 : "transparent"
            Rectangle { x: 6; y: 10; width: 7; height: 7; radius: 4; color: errs.levelColor(row.modelData.level) }
            Column {
                id: rowCol
                x: 20
                y: 5
                width: parent.width - 26
                spacing: 2
                Text {
                    width: parent.width
                    text: "<font color='" + theme.subtext + "'>" + row.modelData.shortId + "</font> " + row.modelData.title
                    textFormat: Text.StyledText
                    color: theme.text
                    font.pixelSize: 13
                    wrapMode: Text.Wrap
                }
                Text {
                    width: parent.width
                    text: [row.modelData.culprit, row.modelData.count + "×", row.modelData.users ? row.modelData.users + " users" : "",
                           row.modelData.last, row.modelData.project].filter(Boolean).join(" · ")
                    color: theme.subtext
                    font.pixelSize: 11
                    wrapMode: Text.Wrap
                }
            }
            MouseArea {
                id: rowArea
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: errs.call({ do: "open", error: row.modelData.id })
            }
        }
        Text {
            visible: parent.count === 0 && !errs.v.busy
            text: "Nothing here."
            color: theme.overlay0
            font.pixelSize: 12
        }
    }

    // One error, open, with its latest event's stack.
    Flickable {
        visible: !!errs.v.open
        anchors.top: head.bottom
        anchors.topMargin: 4
        anchors.bottom: message.top
        width: parent.width
        clip: true
        contentHeight: col.height
        Column {
            id: col
            width: parent.width
            spacing: 8
            readonly property var e: errs.v.open || ({ exceptions: [], tags: [], crumbs: [] })
            DockChip { label: "back"; icon: "back"; tip: "Back to the list"; onClicked: errs.call({ do: "back" }) }
            Text {
                width: parent.width
                text: col.e.shortId + " " + (col.e.title || "")
                color: theme.text
                font.pixelSize: 15
                font.bold: true
                wrapMode: Text.Wrap
            }
            Text {
                width: parent.width
                text: [col.e.level, col.e.status, col.e.count + " events", col.e.users ? col.e.users + " users" : "",
                       "last " + col.e.last, "first " + col.e.first, col.e.release ? "release " + col.e.release : ""].filter(Boolean).join(" · ")
                color: theme.subtext
                font.pixelSize: 11
                wrapMode: Text.Wrap
            }
            Flow {
                width: parent.width
                spacing: 4
                DockChip {
                    label: "fix in a worktree (" + (errs.v.agent || "claude") + ")"; icon: "agent"; primary: true
                    tip: "Make a worktree on a branch for this error and start " + (errs.v.agent || "claude") + " there with it"
                    onClicked: errs.call({ do: "worktree" })
                }
                DockChip { label: "type into the pane"; icon: "type"; tip: "Type the error into the pane in focus, for you to send"; onClicked: errs.call({ do: "fix" }) }
                DockChip { label: "to the context"; icon: "context"; tip: "Keep it in the context buffer, to hand an agent later"; onClicked: errs.call({ do: "context" }) }
                DockChip { visible: col.e.status !== "resolved"; label: "resolve"; icon: "closed"; tip: "Mark it resolved"; onClicked: errs.call({ do: "set", status: "resolved" }) }
                DockChip { visible: col.e.status !== "ignored"; label: "ignore"; icon: "ignore"; tip: "Ignore it: it is no longer listed as unresolved"; onClicked: errs.call({ do: "set", status: "ignored" }) }
                DockChip { visible: col.e.status !== "unresolved"; label: "unresolve"; icon: "issue"; tip: "Mark it unresolved again"; onClicked: errs.call({ do: "set", status: "unresolved" }) }
                DockChip { label: "in browser"; icon: "external"; tip: "Open it in your browser"; onClicked: Qt.openUrlExternally(col.e.url) }
            }
            Text {
                visible: !!col.e.request
                width: parent.width
                text: col.e.request || ""
                color: theme.peach
                font.pixelSize: 12
                font.family: "monospace"
                wrapMode: Text.WrapAnywhere
            }
            Repeater {
                model: col.e.exceptions || []
                delegate: Column {
                    required property var modelData
                    width: col.width
                    spacing: 3
                    Text {
                        width: parent.width
                        text: modelData.type + ": " + modelData.value
                        color: theme.red
                        font.pixelSize: 13
                        font.bold: true
                        wrapMode: Text.Wrap
                    }
                    // The frames, innermost last as GlitchTip gives them;
                    // the project's own bright, the libraries' dim.
                    Repeater {
                        model: modelData.frames || []
                        delegate: Column {
                            required property var modelData
                            width: col.width
                            Text {
                                width: parent.width
                                text: modelData.file + ":" + modelData.line + "  " + modelData.function
                                color: modelData.inApp ? theme.text : theme.overlay0
                                font.pixelSize: 11
                                font.family: "monospace"
                                wrapMode: Text.WrapAnywhere
                            }
                            Text {
                                visible: !!modelData.code
                                width: parent.width
                                leftPadding: 16
                                text: modelData.code || ""
                                color: theme.yellow
                                font.pixelSize: 11
                                font.family: "monospace"
                                wrapMode: Text.WrapAnywhere
                            }
                        }
                    }
                }
            }
            Text {
                visible: (col.e.tags || []).length > 0
                width: parent.width
                text: (col.e.tags || []).join("  ")
                color: theme.subtext
                font.pixelSize: 11
                wrapMode: Text.Wrap
            }
            Text { visible: (col.e.crumbs || []).length > 0; text: "BREADCRUMBS"; color: theme.overlay0; font.pixelSize: 11; font.bold: true; font.letterSpacing: 1 }
            Repeater {
                model: col.e.crumbs || []
                delegate: Text {
                    required property var modelData
                    width: col.width
                    text: modelData
                    color: theme.subtext
                    font.pixelSize: 11
                    font.family: "monospace"
                    wrapMode: Text.WrapAnywhere
                }
            }
        }
    }

    Text {
        id: message
        anchors.bottom: parent.bottom
        anchors.bottomMargin: (st.dock && st.dock.error) ? 30 : 0
        width: parent.width
        height: text === "" ? 0 : implicitHeight + 6
        text: errs.v.message || ""
        color: theme.subtext
        font.pixelSize: 11
        wrapMode: Text.Wrap
    }
}
