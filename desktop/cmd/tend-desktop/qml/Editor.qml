// The file editor: a document tab that edits its file, with Qt's own text
// editing — TextEdit's cursor, selection, undo and input methods — coloured
// as it is typed by Tend.CodeHighlighter (Go's highlighter, line by line).
//
// The window keeps one of these for each file open, in every space, and
// shows the one whose tab is chosen (main.qml's editor layer): what is
// typed, the undo and the place in the file are there when its tab is
// chosen again. The text is the editor's alone; Go reads and writes the
// file when asked (Bridge.ask "doc.text", "doc.save", core/editor.go) and
// says when the file changed on disk meanwhile.
import QtQuick
import Tend 1.0

Rectangle {
    id: editor
    color: theme.base

    // The editor's tab, as main.qml's editor model has it.
    required property int eid
    required property string path
    required property int diskRev
    required property string disk
    required property int line
    required property int lineRev

    // modified is the text not what was last read or saved; loading keeps
    // a text being put in from counting as typed.
    property bool modified: false
    property bool loading: false
    property string loadError: ""
    // conflict is a save refused because the file changed on disk.
    property bool conflict: false
    readonly property bool markdown: /\.(md|markdown)$/i.test(path)
    property bool preview: false
    readonly property real mono: 13

    function load() {
        var r = JSON.parse(Bridge.ask("doc.text", { id: eid }))
        if (r.error) { loadError = r.error; return }
        loadError = ""
        var at = edit.cursorPosition, y = flick.contentY
        loading = true
        edit.text = r.text
        loading = false
        setModified(false)
        conflict = false
        edit.cursorPosition = Math.min(at, edit.length)
        flick.contentY = Math.min(y, Math.max(0, flick.contentHeight - flick.height))
    }
    function save(force) {
        var r = JSON.parse(Bridge.ask("doc.save", { id: eid, text: syntax.rawText(), force: !!force }))
        if (r.conflict) { conflict = true; return false }
        if (r.error) { Bridge.call("status", { text: r.error }); return false }
        conflict = false
        setModified(false)
        return true
    }
    function setModified(m) {
        if (modified === m) return
        modified = m
        Bridge.call("doc.dirty", { id: eid, dirty: m })
    }
    function focusText() { if (visible && !preview) edit.forceActiveFocus() }

    Component.onCompleted: { load(); goToLine(line) }
    onLineRevChanged: goToLine(line)
    onVisibleChanged: focusText()
    // A change on disk: taken at once when nothing here is unsaved, as an
    // editor does; asked about when something is. On either property: the
    // model sets them one at a time, and the count moved before the word
    // did, so a reload on the count alone never saw "changed".
    function diskMoved() { if (disk === "changed" && !modified) load() }
    onDiskRevChanged: diskMoved()
    onDiskChanged: diskMoved()

    // ---- moving about -------------------------------------------------------

    readonly property real lineHeight: edit.lineCount > 0 ? edit.contentHeight / edit.lineCount : mono * 1.4
    function goToLine(n) {
        if (n <= 0) return
        var t = edit.text, pos = 0
        for (var i = 1; i < n; i++) {
            var nl = t.indexOf("\n", pos)
            if (nl < 0) break
            pos = nl + 1
        }
        edit.cursorPosition = pos
        var y = edit.positionToRectangle(pos).y
        flick.contentY = Math.max(0, Math.min(y - flick.height / 3, flick.contentHeight - flick.height))
        focusText()
    }
    function ensureVisible(r) {
        if (flick.contentX >= r.x) flick.contentX = r.x
        else if (flick.contentX + flick.width <= r.x + r.width + 20) flick.contentX = r.x + r.width + 20 - flick.width
        if (flick.contentY >= r.y) flick.contentY = r.y
        else if (flick.contentY + flick.height <= r.y + r.height) flick.contentY = r.y + r.height - flick.height
    }
    // Where the cursor is, as line and column, for the status line.
    function where() {
        var t = edit.text, p = edit.cursorPosition
        var before = t.lastIndexOf("\n", p - 1)
        var ln = 1
        for (var i = t.indexOf("\n"); i >= 0 && i < p; i = t.indexOf("\n", i + 1)) ln++
        return "Ln " + ln + ", Col " + (p - before)
    }

    // ---- find and replace ---------------------------------------------------

    property bool finding: false
    property bool replacing: false
    property bool matchCase: false
    property int matches: 0
    function openFind(withReplace) {
        finding = true
        replacing = withReplace
        if (edit.selectedText && edit.selectedText.indexOf("\n") < 0) findField.text = edit.selectedText
        findField.focusIt()
        findField.selectAll()
        countMatches()
    }
    function closeFind() { finding = false; replacing = false; focusText() }
    function hay(s) { return matchCase ? s : s.toLowerCase() }
    function countMatches() {
        var q = findField.text
        if (!finding || !q) { matches = 0; return }
        var t = hay(edit.text), n = hay(q), c = 0
        for (var i = t.indexOf(n); i >= 0; i = t.indexOf(n, i + n.length)) c++
        matches = c
    }
    function find(back) {
        var q = findField.text
        if (!q) return false
        var t = hay(edit.text), n = hay(q), i
        if (back) {
            i = t.lastIndexOf(n, edit.selectionStart - 1)
            if (i < 0) i = t.lastIndexOf(n)
        } else {
            i = t.indexOf(n, edit.selectionEnd)
            if (i < 0) i = t.indexOf(n)
        }
        if (i < 0) return false
        edit.select(i, i + q.length)
        ensureVisible(edit.positionToRectangle(i))
        return true
    }
    function selectionIsMatch() {
        return findField.text !== "" && hay(edit.selectedText) === hay(findField.text)
    }
    function replaceOne() {
        if (!selectionIsMatch() && !find(false)) return
        var at = edit.selectionStart
        edit.remove(at, edit.selectionEnd)
        edit.insert(at, replaceField.text)
        edit.select(at + replaceField.text.length, at + replaceField.text.length)
        find(false)
    }
    function replaceAll() {
        var q = findField.text
        if (!q) return
        var t = hay(edit.text), n = hay(q), at = []
        for (var i = t.indexOf(n); i >= 0; i = t.indexOf(n, i + n.length)) at.push(i)
        // From the end, so the places found before stay where they were.
        for (var k = at.length - 1; k >= 0; k--) {
            edit.remove(at[k], at[k] + q.length)
            edit.insert(at[k], replaceField.text)
        }
        Bridge.call("status", { text: at.length + " replaced" })
    }

    // ---- what changed on disk -----------------------------------------------

    Rectangle {
        id: diskBar
        visible: editor.conflict || editor.disk === "deleted" || (editor.disk === "changed" && editor.modified)
        width: parent.width
        height: visible ? 34 : 0
        color: Qt.rgba(theme.yellow.r, theme.yellow.g, theme.yellow.b, 0.16)
        z: 3
        Row {
            x: 12
            anchors.verticalCenter: parent.verticalCenter
            spacing: 10
            Text {
                anchors.verticalCenter: parent.verticalCenter
                text: editor.disk === "deleted" ? "This file was deleted on disk."
                    : "This file changed on disk while you were editing it" + (editor.conflict ? ": saving would overwrite that change." : ".")
                color: theme.text
                font.pixelSize: 13
            }
            BarButton {
                visible: editor.disk !== "deleted"
                label: "Reload (lose my changes)"
                onClicked: editor.load()
            }
            BarButton {
                label: editor.disk === "deleted" ? "Save it again" : "Keep mine"
                onClicked: {
                    if (editor.disk === "deleted") editor.save(true)
                    else { Bridge.call("doc.keep", { id: editor.eid }); editor.conflict = false }
                }
            }
            BarButton {
                visible: editor.conflict
                label: "Overwrite"
                onClicked: editor.save(true)
            }
        }
    }
    component BarButton: Rectangle {
        property string label
        signal clicked
        anchors.verticalCenter: parent.verticalCenter
        width: bl.implicitWidth + 18
        height: 24
        radius: 5
        color: ba.containsMouse ? theme.surface1 : theme.surface0
        Text { id: bl; anchors.centerIn: parent; text: parent.label; color: theme.text; font.pixelSize: 12 }
        MouseArea { id: ba; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: parent.clicked() }
    }

    // ---- find bar -----------------------------------------------------------

    Rectangle {
        id: findBar
        visible: editor.finding
        anchors.top: diskBar.bottom
        anchors.right: parent.right
        anchors.rightMargin: 18
        anchors.topMargin: 6
        z: 4
        width: 430
        height: editor.replacing ? 72 : 40
        radius: 7
        color: theme.mantle
        border.color: theme.surface1
        Column {
            x: 8
            y: 7
            spacing: 6
            Row {
                spacing: 6
                FindField {
                    id: findField
                    hint: "find"
                    onTextChanged: { editor.countMatches(); if (text) editor.find(false) }
                    onAccepted: (back) => editor.find(back)
                    onTabbed: if (editor.replacing) replaceField.focusIt()
                }
                Text {
                    width: 62
                    anchors.verticalCenter: parent.verticalCenter
                    text: findField.text === "" ? "" : editor.matches === 0 ? "no match" : editor.matches + (editor.matches === 1 ? " match" : " matches")
                    color: editor.matches === 0 && findField.text !== "" ? theme.red : theme.subtext
                    font.pixelSize: 11
                }
                SmallButton { label: "Aa"; on: editor.matchCase; tip: "match case"; onClicked: { editor.matchCase = !editor.matchCase; editor.countMatches() } }
                SmallButton { label: "↑"; tip: "previous (Shift+Enter)"; onClicked: editor.find(true) }
                SmallButton { label: "↓"; tip: "next (Enter)"; onClicked: editor.find(false) }
                SmallButton { label: "×"; tip: "close (Esc)"; onClicked: editor.closeFind() }
            }
            Row {
                visible: editor.replacing
                spacing: 6
                FindField {
                    id: replaceField
                    hint: "replace with"
                    onAccepted: editor.replaceOne()
                    onTabbed: findField.focusIt()
                }
                SmallButton { label: "replace"; onClicked: editor.replaceOne() }
                SmallButton { label: "all"; tip: "replace every match"; onClicked: editor.replaceAll() }
            }
        }
    }
    component FindField: Rectangle {
        property alias text: input.text
        property string hint
        // accepted is Enter, back with Shift; tabbed is Tab, to the other
        // field.
        signal accepted(bool back)
        signal tabbed
        function selectAll() { input.selectAll() }
        function focusIt() { input.forceActiveFocus() }
        width: 200
        height: 26
        radius: 5
        color: theme.base
        border.color: input.activeFocus ? theme.accent : theme.surface1
        TextInput {
            id: input
            anchors.fill: parent
            anchors.leftMargin: 8
            anchors.rightMargin: 8
            verticalAlignment: TextInput.AlignVCenter
            color: theme.text
            selectionColor: theme.surface1
            selectByMouse: true
            clip: true
            font.pixelSize: 13
            Keys.onEscapePressed: editor.closeFind()
            Keys.onTabPressed: parent.tabbed()
            Keys.onReturnPressed: (e) => parent.accepted(!!(e.modifiers & Qt.ShiftModifier))
            Keys.onEnterPressed: (e) => parent.accepted(!!(e.modifiers & Qt.ShiftModifier))
            Text { visible: !input.text; anchors.verticalCenter: parent.verticalCenter; text: hint; color: theme.overlay0; font.pixelSize: 13 }
        }
    }
    component SmallButton: Rectangle {
        property string label
        property string tip
        property bool on: false
        signal clicked
        width: Math.max(26, sl.implicitWidth + 12)
        height: 26
        radius: 5
        color: on ? Qt.rgba(theme.accent.r, theme.accent.g, theme.accent.b, 0.3) : (sa.containsMouse ? theme.surface1 : theme.surface0)
        Text { id: sl; anchors.centerIn: parent; text: parent.label; color: theme.text; font.pixelSize: 12 }
        MouseArea { id: sa; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: parent.clicked() }
    }

    // ---- the text -----------------------------------------------------------

    Text {
        visible: editor.loadError !== ""
        anchors.centerIn: parent
        text: editor.loadError
        color: theme.red
        font.pixelSize: 14
    }

    // Line numbers, one row a line, moved with the text.
    Rectangle {
        id: gutter
        visible: !editor.preview && editor.loadError === ""
        anchors.top: diskBar.bottom
        anchors.bottom: statusBar.top
        width: numbersWidth.advanceWidth + 24
        color: theme.mantle
        TextMetrics { id: numbersWidth; font.family: "monospace"; font.pixelSize: editor.mono; text: String(Math.max(99, edit.lineCount)) }
        ListView {
            id: numbers
            anchors.fill: parent
            anchors.topMargin: 8
            interactive: false
            clip: true
            model: edit.lineCount
            contentY: flick.contentY
            delegate: Text {
                required property int index
                width: numbers.width - 10
                height: editor.lineHeight
                horizontalAlignment: Text.AlignRight
                text: index + 1
                color: theme.overlay0
                font.family: "monospace"
                font.pixelSize: editor.mono
            }
        }
    }

    Flickable {
        id: flick
        visible: !editor.preview && editor.loadError === ""
        anchors.top: diskBar.bottom
        anchors.bottom: statusBar.top
        anchors.left: gutter.right
        anchors.right: parent.right
        clip: true
        contentWidth: Math.max(width, edit.contentWidth + 40)
        contentHeight: Math.max(height, edit.contentHeight + 16 + height / 2)
        boundsBehavior: Flickable.StopAtBounds
        // A wheel step of three lines, as an editor scrolls.
        flickDeceleration: 4000

        TextEdit {
            id: edit
            x: 10
            y: 8
            width: Math.max(flick.width - 20, contentWidth)
            textFormat: TextEdit.PlainText
            wrapMode: TextEdit.NoWrap
            selectByMouse: true
            persistentSelection: true
            font.family: "monospace"
            font.pixelSize: editor.mono
            color: theme.text
            selectionColor: Qt.rgba(theme.accent.r, theme.accent.g, theme.accent.b, 0.35)
            selectedTextColor: theme.text
            tabStopDistance: tabWidth.advanceWidth
            TextMetrics { id: tabWidth; font: edit.font; text: "    " }
            onCursorRectangleChanged: editor.ensureVisible(cursorRectangle)
            onTextChanged: if (!editor.loading) { editor.setModified(true); if (editor.finding) editor.countMatches() }

            Keys.onPressed: (e) => {
                var ctrl = e.modifiers & Qt.ControlModifier
                if (ctrl && e.key === Qt.Key_S) { editor.save(false); e.accepted = true }
                else if (ctrl && e.key === Qt.Key_F) { editor.openFind(false); e.accepted = true }
                else if (ctrl && e.key === Qt.Key_H) { editor.openFind(true); e.accepted = true }
                else if (e.key === Qt.Key_Escape && editor.finding) { editor.closeFind(); e.accepted = true }
                else if ((e.key === Qt.Key_Return || e.key === Qt.Key_Enter) && !(e.modifiers & Qt.ShiftModifier)) {
                    // A new line keeps the indentation of the one it was
                    // started from, as every code editor does.
                    var t = text, p = cursorPosition
                    var start = t.lastIndexOf("\n", p - 1) + 1
                    var indent = t.substring(start, p).match(/^[ \t]*/)[0]
                    if (selectedText) remove(selectionStart, selectionEnd)
                    insert(cursorPosition, "\n" + indent)
                    e.accepted = true
                }
            }
        }

        // The current line, faintly, under the text.
        Rectangle {
            z: -1
            visible: edit.activeFocus && edit.selectedText === ""
            x: 0
            y: edit.y + edit.cursorRectangle.y
            width: flick.contentWidth
            height: edit.cursorRectangle.height
            color: Qt.rgba(theme.text.r, theme.text.g, theme.text.b, 0.05)
        }
        MouseArea {
            // Clicking below the last line puts the cursor at the end.
            z: -2
            anchors.fill: parent
            onPressed: { edit.cursorPosition = edit.length; edit.forceActiveFocus() }
        }
    }

    CodeHighlighter {
        id: syntax
        document: edit.textDocument
        path: editor.path
        keyword: theme.peach
        string: theme.green
        comment: theme.overlay0
        number: theme.yellow
        heading: theme.accent
    }

    // A markdown file, rendered from what is typed, instead of its source.
    Flickable {
        visible: editor.preview
        anchors.top: diskBar.bottom
        anchors.bottom: statusBar.top
        width: parent.width
        clip: true
        contentHeight: rendered.height + 40
        boundsBehavior: Flickable.StopAtBounds
        Text {
            id: rendered
            x: 24
            y: 20
            width: parent.width - 48
            text: editor.preview ? edit.text : ""
            textFormat: Text.MarkdownText
            wrapMode: Text.Wrap
            color: theme.text
            linkColor: theme.accent
            font.pixelSize: 14
            onLinkActivated: (url) => Qt.openUrlExternally(url)
        }
    }

    // ---- status line --------------------------------------------------------

    Rectangle {
        id: statusBar
        anchors.bottom: parent.bottom
        width: parent.width
        height: 26
        color: theme.mantle
        Row {
            x: 12
            anchors.verticalCenter: parent.verticalCenter
            spacing: 14
            Text {
                text: editor.modified ? "● modified" : "saved"
                color: editor.modified ? theme.yellow : theme.overlay0
                font.pixelSize: 12
            }
            Text { text: edit.activeFocus || edit.cursorPosition > 0 ? editor.where() : ""; color: theme.subtext; font.pixelSize: 12 }
            Text { text: edit.lineCount + " lines"; color: theme.overlay0; font.pixelSize: 12 }
        }
        Row {
            anchors.right: parent.right
            anchors.rightMargin: 10
            anchors.verticalCenter: parent.verticalCenter
            spacing: 6
            SmallButton {
                visible: editor.markdown
                height: 20
                label: editor.preview ? "edit" : "preview"
                on: editor.preview
                onClicked: { editor.preview = !editor.preview; editor.focusText() }
            }
            SmallButton { height: 20; label: "find"; tip: "Ctrl+F, replace Ctrl+H"; onClicked: editor.openFind(false) }
            SmallButton { height: 20; label: "save"; tip: "Ctrl+S"; on: editor.modified; onClicked: editor.save(false) }
        }
    }
}
