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

    // ---- search ----------------------------------------------------------
    // What this window is looking for, among the companies or, while one's
    // spaces are being ticked, among the spaces. It is this person's view,
    // not a fact of the session, so it stays here and is never sent. Blind
    // to case and accents: "sao" finds "São Paulo".
    property string query: ""
    onTickingChanged: { query = ""; search.text = "" }
    function fold(t) {
        var s = String(t || "").toLowerCase()
        try { s = s.normalize("NFD").replace(/[\u0300-\u036f]/g, "") } catch (e) {}
        return s
    }
    // matches: every word of the query is somewhere in the texts.
    function matches(texts) {
        var words = fold(query).split(/\s+/).filter(function (w) { return w !== "" })
        if (!words.length) return true
        var hay = fold(texts.join(" "))
        return words.every(function (w) { return hay.indexOf(w) >= 0 })
    }
    // "All spaces" is not a company: it goes while a search is typed.
    readonly property var shownEntries: s.entries.filter(function (e) {
        return query.trim() === "" || (e.id !== 0 && matches([e.name]))
    })
    readonly property var shownSpaces: s.spaces.filter(function (sp) { return matches([sp.name, sp.detail]) })

    // ---- the keyboard ----------------------------------------------------
    // The row Enter takes, moved with the arrows while typing in the search
    // (the owner's ask: type part of a name, ↓ to the one meant, Enter, and
    // the sidebar shows that company's agents). A search puts it on the
    // first match; with nothing typed it is on no row until an arrow is
    // pressed, so Enter on an empty box does nothing by surprise. Like the
    // search, it is this window's view and never sent.
    property int cursor: -1
    readonly property int shownCount: ticking ? shownSpaces.length : shownEntries.length
    onQueryChanged: cursor = query.trim() !== "" && shownCount > 0 ? 0 : -1
    // The list behind it changes as the server answers (a tick, a rename):
    // the cursor stays on a row that exists.
    onShownCountChanged: if (cursor >= shownCount) cursor = shownCount - 1
    onCursorChanged: if (cursor >= 0) (ticking ? spaceList : list).positionViewAtIndex(cursor, ListView.Contain)
    function move(by) {
        if (shownCount === 0) return
        cursor = cursor < 0 ? (by > 0 ? 0 : shownCount - 1)
                            : Math.max(0, Math.min(shownCount - 1, cursor + by))
    }

    ToolField {
        id: search
        width: parent.width
        hintFocused: true
        hint: screen.ticking ? "search the spaces: a name, a folder · ↓↑ choose, Enter ticks"
                             : "search the companies · ↓↑ choose, Enter shows it"
        onEdited: screen.query = text
        onAccepted: {
            // Enter takes the row the cursor is on — or the only match —
            // and shows that company, or ticks that space.
            var i = screen.cursor >= 0 ? screen.cursor : (screen.shownCount === 1 ? 0 : -1)
            if (i < 0 || i >= screen.shownCount) return
            if (!screen.ticking)
                Bridge.call("companies", { do: "choose", id: screen.shownEntries[i].id })
            else
                Bridge.call("companies", { do: "tick", id: screen.s.choosing, space: screen.shownSpaces[i].id })
        }
        takesArrows: true
        onArrow: (by) => screen.move(by)
        Keys.onEscapePressed: (event) => {
            if (text !== "") { text = ""; screen.query = ""; event.accepted = true }
            else event.accepted = false
        }
        Text {
            visible: screen.query.trim() !== ""
            anchors.right: parent.right
            anchors.rightMargin: 10
            anchors.verticalCenter: parent.verticalCenter
            text: screen.ticking ? screen.plural(screen.shownSpaces.length, "space", "spaces")
                                 : screen.plural(screen.shownEntries.length, "company", "companies")
            color: theme.overlay0
            font.pixelSize: 11
        }
    }
    Component.onCompleted: search.focusIt()

    // ---- the companies --------------------------------------------------
    ListView {
        id: list
        visible: !screen.ticking
        y: search.height + 10
        width: parent.width
        height: parent.height - y - addBox.height - 12
        clip: true
        spacing: 6
        model: screen.shownEntries
        boundsBehavior: Flickable.StopAtBounds
        delegate: Rectangle {
            id: card
            required property var modelData
            readonly property var e: modelData
            readonly property bool all: e.id === 0
            readonly property bool chosen: e.id === screen.s.active
            required property int index
            readonly property bool atCursor: index === screen.cursor
            width: list.width
            height: 56
            radius: 8
            color: atCursor || cardArea.containsMouse ? theme.surface0 : theme.mantle
            // The cursor's row is outlined in full, the one shown faintly,
            // so the two read apart when they are different rows.
            border.width: atCursor ? 2 : 1
            border.color: atCursor ? theme.accent : chosen ? Qt.rgba(theme.accent.r, theme.accent.g, theme.accent.b, 0.45) : "transparent"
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

    Text {
        visible: screen.query.trim() !== "" && (screen.ticking ? screen.shownSpaces.length === 0 : screen.shownEntries.length === 0)
        y: search.height + 30
        width: parent.width
        horizontalAlignment: Text.AlignHCenter
        text: screen.ticking ? "No space matches the search." : "No company matches the search."
        color: theme.subtext
        font.pixelSize: 13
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
        y: search.height + 10
        width: parent.width
        height: parent.height - y - doneBar.height - 12
        clip: true
        spacing: 4
        model: screen.shownSpaces
        boundsBehavior: Flickable.StopAtBounds
        delegate: Rectangle {
            id: row
            required property var modelData
            readonly property var sp: modelData
            required property int index
            readonly property bool atCursor: index === screen.cursor
            width: spaceList.width
            height: 44
            radius: 6
            color: atCursor || rowArea.containsMouse ? theme.surface0 : theme.mantle
            border.width: atCursor ? 2 : 0
            border.color: theme.accent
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
