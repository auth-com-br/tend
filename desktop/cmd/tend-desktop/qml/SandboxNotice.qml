// What a browser tab shows, instead of a page, while Ubuntu blocks the
// browser's sandbox (core/sandbox.go, design §1b).
//
// It is not Browser.qml with the page hidden: on such a system Chromium
// crashes when it starts, and it starts with the first WebEngineView or
// profile made. So this file imports no QtWebEngine, and main.qml makes it
// in place of Browser.qml, keeping the address the tab was opened at; once
// the sandbox is allowed, main.qml makes the real page there.
import QtQuick
import Tend 1.0

Rectangle {
    id: notice
    color: theme.base

    // What main.qml reads of a tab, the same names as Browser.qml's.
    readonly property bool isNotice: true
    property string url: ""
    property var sharedProfile: null
    readonly property string pageTitle: "Browser blocked"
    readonly property string pageIcon: ""
    readonly property bool loading: false

    // What main.qml calls on the tab in front: an address is kept for the
    // page this tab becomes, picking waits for that page.
    function go(text) { notice.url = text }
    function setPicking(on) {}
    function goBack() {}
    function goForward() {}
    function reload() {}

    // Closes the tab; main.qml sets it when it makes the notice.
    signal cancelled()

    readonly property var sandbox: root.st.sandbox || ({})

    Column {
        anchors.centerIn: parent
        width: Math.min(parent.width - 80, 520)
        spacing: 16

        Text {
            width: parent.width
            text: "The browser needs your permission"
            color: theme.text
            font.pixelSize: 18
            font.bold: true
            wrapMode: Text.WordWrap
        }
        Text {
            width: parent.width
            text: "Ubuntu blocks the browser's protection for programs it does not know. Allow it once — your password is asked — and the browser keeps it."
            color: theme.subtext
            font.pixelSize: 14
            wrapMode: Text.WordWrap
        }
        Text {
            width: parent.width
            visible: !!notice.sandbox.update
            text: "The AppImage was updated since: the browser's copy is updated the same way."
            color: theme.subtext
            font.pixelSize: 14
            wrapMode: Text.WordWrap
        }
        Text {
            width: parent.width
            visible: notice.sandbox.error !== undefined && notice.sandbox.error !== ""
            text: notice.sandbox.error || ""
            color: theme.red
            font.pixelSize: 13
            wrapMode: Text.WordWrap
        }
        Row {
            spacing: 10
            NoticeButton {
                objectName: "sandboxAllow"
                label: notice.sandbox.busy ? "Waiting for the password…" : (notice.sandbox.update ? "Update the browser's copy" : "Allow the browser")
                primary: true
                enabled: !notice.sandbox.busy
                // The address goes along: the AppImage's window becomes
                // its copy in /opt once allowed, and the copy opens it.
                onClicked: Bridge.call("sandbox.allow", { text: notice.url })
            }
            NoticeButton {
                label: "Cancel"
                enabled: !notice.sandbox.busy
                onClicked: notice.cancelled()
            }
        }
    }

    component NoticeButton: Rectangle {
        id: nb
        property string label: ""
        property bool primary: false
        property bool enabled: true
        signal clicked()
        width: nbText.implicitWidth + 28
        height: 32
        radius: 6
        color: nb.primary ? (nbArea.containsMouse && nb.enabled ? Qt.lighter(theme.accent, 1.1) : theme.accent)
                          : (nbArea.containsMouse && nb.enabled ? theme.surface1 : theme.surface0)
        opacity: nb.enabled ? 1 : 0.6
        Text {
            id: nbText
            anchors.centerIn: parent
            text: nb.label
            color: nb.primary ? theme.base : theme.text
            font.pixelSize: 14
        }
        MouseArea {
            id: nbArea
            anchors.fill: parent
            hoverEnabled: true
            enabled: nb.enabled
            cursorShape: Qt.PointingHandCursor
            onClicked: nb.clicked()
        }
    }
}
