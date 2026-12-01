// The agenda (core/agenda.go): the session's tasks in a calendar of the
// window's own. Day and week are an hour grid, a task as tall as its
// duration, beside the ones it overlaps; month is a page of days. Overdue
// and undated tasks wait on the left; the task picked is edited on the
// right. A task is dragged to another time or day — from the grid, the
// month or the lists on the left alike — and its bottom edge dragged makes
// it longer. Every change is the server's: the TUI, the agents and the
// phone see it at once.
import QtQuick
import Tend 1.0

Rectangle {
    id: screen
    color: Qt.rgba(0, 0, 0, 0.5)
    readonly property var a: st.agenda || ({ view: "week", days: [], noDate: [], overdue: [], projects: [], tags: [], priority: -1, now: 0 })
    readonly property int hourH: 44
    readonly property int gutter: 46
    readonly property var prioNames: ["none", "low", "medium", "high"]

    function call(args) { Bridge.call("agenda", args) }
    function prioColor(p) { return p === 3 ? theme.red : p === 2 ? theme.peach : p === 1 ? theme.yellow : theme.accent }
    function hhmm(m) { return ("0" + Math.floor(m / 60)).slice(-2) + ":" + ("0" + (m % 60)).slice(-2) }

    // The drag of a task, from wherever it is shown: a ghost follows the
    // pointer over the whole screen, and the drop is read off where it
    // lands — the hour grid, the all-day row, or a day of the month.
    property var dragging: null
    function dragMove(item, mx, my) {
        var p = item.mapToItem(screen, mx, my)
        ghost.x = p.x - 10
        ghost.y = p.y - 10
        ghost.visible = true
    }
    function dragEnd(item, mx, my) {
        ghost.visible = false
        var task = screen.dragging
        screen.dragging = null
        if (!task) return
        var drop = whereIs(item.mapToItem(screen, mx, my))
        if (drop) call({ do: "move", id: task.id, date: drop.date, minute: drop.minute })
    }
    function whereIs(p) {
        var days = a.days || []
        if (a.view === "month") {
            if (!month.visible) return null
            var q = month.mapFromItem(screen, p.x, p.y)
            if (q.x < 0 || q.y < 0 || q.x >= month.width || q.y >= month.height) return null
            var i = Math.floor(q.y / month.cellH) * 7 + Math.floor(q.x / month.cellW)
            return i < days.length ? { date: days[i].date, minute: -1 } : null
        }
        var g = grid.mapFromItem(screen, p.x, p.y)
        var col = Math.floor((g.x - gutter) / grid.colW)
        if (col < 0 || col >= days.length) return null
        var top = allDay.mapFromItem(screen, p.x, p.y)
        if (top.y >= 0 && top.y < allDay.height) return { date: days[col].date, minute: -1 }
        if (g.y < 0 || g.y >= grid.height) return null
        var minute = Math.round(g.y / hourH * 60 / 15) * 15
        return { date: days[col].date, minute: Math.max(0, Math.min(23 * 60 + 45, minute)) }
    }

    MouseArea { anchors.fill: parent; onPressed: Bridge.call("panel", { name: "" }) }
    Keys.onEscapePressed: {
        if (a.edit) call({ do: "close-edit" })
        else Bridge.call("panel", { name: "" })
    }
    Component.onCompleted: forceActiveFocus()

    Rectangle {
        id: card
        anchors.fill: parent
        anchors.margins: 24
        radius: 10
        color: theme.mantle
        border.color: theme.surface1
        MouseArea { anchors.fill: parent; onPressed: screen.forceActiveFocus() }

        // The head: the range, its arrows, the view.
        Row {
            id: head
            x: root.closeLeft ? 42 : 18
            y: 14
            spacing: 8
            Text { text: "Agenda"; color: theme.text; font.pixelSize: 18; font.bold: true; anchors.verticalCenter: parent.verticalCenter }
            Item { width: 8; height: 1 }
            ToolButton { label: "‹"; onClicked: screen.call({ do: "prev" }); anchors.verticalCenter: parent.verticalCenter }
            ToolButton { label: "today"; onClicked: screen.call({ do: "today" }); anchors.verticalCenter: parent.verticalCenter }
            ToolButton { label: "›"; onClicked: screen.call({ do: "next" }); anchors.verticalCenter: parent.verticalCenter }
            Text { text: a.title || ""; color: theme.text; font.pixelSize: 15; anchors.verticalCenter: parent.verticalCenter }
        }
        Row {
            anchors.right: parent.right
            anchors.rightMargin: root.closeLeft ? 16 : closeText.width + 32
            y: 15
            spacing: 4
            ToolButton { label: "+ task"; primary: true; onClicked: screen.call({ do: "new", minute: -1 }) }
            Item { width: 10; height: 1 }
            Repeater {
                model: [{ id: "day", label: "day" }, { id: "week", label: "week" }, { id: "month", label: "month" }]
                delegate: Rectangle {
                    required property var modelData
                    readonly property bool chosen: a.view === modelData.id
                    width: viewText.implicitWidth + 18
                    height: 26
                    radius: 6
                    color: chosen ? theme.accent : theme.surface0
                    Text { id: viewText; anchors.centerIn: parent; text: modelData.label; color: chosen ? theme.base : theme.text; font.pixelSize: 12 }
                    MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: screen.call({ do: "view", view: modelData.id }) }
                }
            }
        }
        Text {
            id: closeText
            x: root.closeLeft ? 16 : parent.width - width - 16
            y: 16
            text: "×"
            color: closeArea.containsMouse ? theme.red : theme.overlay0
            font.pixelSize: 18
            MouseArea { id: closeArea; anchors.fill: parent; anchors.margins: -6; hoverEnabled: true; onClicked: Bridge.call("panel", { name: "" }) }
        }

        // The filter: a project, a label, a priority. Each chip again
        // takes it away.
        Flow {
            id: filters
            x: 18
            y: 50
            width: parent.width - 36
            spacing: 4
            Text { text: "project"; color: theme.overlay0; font.pixelSize: 11; height: 22; verticalAlignment: Text.AlignVCenter }
            Repeater {
                model: a.projects || []
                delegate: Chip {
                    required property var modelData
                    label: modelData
                    chosen: a.project === modelData
                    onClicked: screen.call({ do: "filter", project: chosen ? "" : modelData })
                }
            }
            Item { width: 10; height: 1 }
            Text { text: "label"; color: theme.overlay0; font.pixelSize: 11; height: 22; verticalAlignment: Text.AlignVCenter }
            Repeater {
                model: a.tags || []
                delegate: Chip {
                    required property var modelData
                    label: "#" + modelData
                    chosen: a.tag === modelData
                    onClicked: screen.call({ do: "filter", tag: chosen ? "" : modelData })
                }
            }
            Item { width: 10; height: 1 }
            Text { text: "priority"; color: theme.overlay0; font.pixelSize: 11; height: 22; verticalAlignment: Text.AlignVCenter }
            Repeater {
                model: [3, 2, 1]
                delegate: Chip {
                    required property var modelData
                    label: screen.prioNames[modelData]
                    dot: screen.prioColor(modelData)
                    chosen: a.priority === modelData
                    onClicked: screen.call({ do: "filter", priority: chosen ? -1 : modelData })
                }
            }
        }

        Text {
            id: notice
            x: 18
            y: filters.y + filters.height + 6
            width: parent.width - 36
            visible: !a.supported || !!a.error
            height: visible ? implicitHeight : 0
            wrapMode: Text.Wrap
            text: a.error ? a.error
                          : "This session's server is older than the agenda: a task's duration, priority, project, labels and repeat are not kept until it is replaced (tend handoff)."
            color: a.error ? theme.red : theme.yellow
            font.pixelSize: 12
        }

        // The body: the waiting lists, the calendar, the editor.
        Item {
            id: body
            x: 18
            y: notice.y + notice.height + 8
            width: parent.width - 36
            height: parent.height - y - 14

            Column {
                id: waiting
                width: 220
                height: parent.height
                spacing: 6
                clip: true
                Heading { text: "OVERDUE · " + (a.overdue || []).length; color: (a.overdue || []).length ? theme.red : theme.overlay0 }
                Repeater {
                    model: a.overdue || []
                    delegate: ListTask { required property var modelData; task: modelData; width: waiting.width }
                }
                Item { width: 1; height: 8 }
                Heading { text: "NO DATE · " + (a.noDate || []).length }
                Repeater {
                    model: a.noDate || []
                    delegate: ListTask { required property var modelData; task: modelData; width: waiting.width }
                }
                Text {
                    visible: !(a.noDate || []).length && !(a.overdue || []).length
                    width: waiting.width
                    wrapMode: Text.Wrap
                    text: "Nothing overdue, nothing without a date. A task with no time waits here; drag it onto the calendar to give it one."
                    color: theme.overlay0
                    font.pixelSize: 11
                }
            }

            Item {
                id: calendar
                x: waiting.width + 14
                width: parent.width - x - (editor.visible ? editor.width + 14 : 0)
                height: parent.height

                // Day and week: the days' names, the all-day row, the hours.
                Item {
                    anchors.fill: parent
                    visible: a.view !== "month"
                    Row {
                        id: dayNames
                        x: gutter
                        Repeater {
                            model: a.days || []
                            delegate: Text {
                                required property var modelData
                                width: grid.colW
                                height: 24
                                horizontalAlignment: Text.AlignHCenter
                                text: modelData.label
                                color: modelData.today ? theme.accent : theme.subtext
                                font.pixelSize: 12
                                font.bold: modelData.today
                                MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: screen.call({ do: "go", date: modelData.date }) }
                            }
                        }
                    }
                    Rectangle {
                        id: allDay
                        y: dayNames.height
                        x: gutter
                        width: grid.colW * (a.days || []).length
                        height: Math.max(26, allDayRow.height + 6)
                        color: theme.base
                        radius: 4
                        Text { x: -gutter; width: gutter - 6; y: 6; text: "all day"; horizontalAlignment: Text.AlignRight; color: theme.overlay0; font.pixelSize: 10 }
                        Row {
                            id: allDayRow
                            y: 3
                            Repeater {
                                model: a.days || []
                                delegate: Column {
                                    required property var modelData
                                    width: grid.colW
                                    spacing: 2
                                    Repeater {
                                        model: modelData.allDay
                                        delegate: ListTask { required property var modelData; task: modelData; width: grid.colW - 4; compact: true }
                                    }
                                }
                            }
                        }
                    }
                    Flickable {
                        id: hours
                        y: allDay.y + allDay.height + 4
                        width: parent.width
                        height: parent.height - y
                        contentHeight: grid.height
                        clip: true
                        boundsBehavior: Flickable.StopAtBounds
                        // The morning first, or the hours before now.
                        Component.onCompleted: contentY = Math.max(0, Math.min(7 * hourH, (a.now / 60 - 2) * hourH))

                        Item {
                            id: grid
                            width: hours.width
                            height: 24 * hourH
                            readonly property real colW: Math.max(40, (width - gutter) / Math.max(1, (a.days || []).length))

                            Repeater {
                                model: 24
                                delegate: Item {
                                    required property int index
                                    y: index * hourH
                                    width: grid.width
                                    height: hourH
                                    Text { width: gutter - 8; horizontalAlignment: Text.AlignRight; y: -6; text: index ? screen.hhmm(index * 60) : ""; color: theme.overlay0; font.pixelSize: 10 }
                                    Rectangle { x: gutter; width: parent.width - gutter; height: 1; color: theme.surface0 }
                                }
                            }
                            // A click on an empty hour makes a task there.
                            Repeater {
                                model: a.days || []
                                delegate: Rectangle {
                                    required property var modelData
                                    required property int index
                                    x: gutter + index * grid.colW
                                    width: grid.colW
                                    height: grid.height
                                    color: modelData.today ? Qt.rgba(theme.accent.r, theme.accent.g, theme.accent.b, 0.05) : "transparent"
                                    Rectangle { width: 1; height: parent.height; color: theme.surface0 }
                                    MouseArea {
                                        anchors.fill: parent
                                        onDoubleClicked: (m) => screen.call({ do: "new", date: modelData.date, minute: Math.floor(m.y / hourH * 2) * 30 })
                                    }
                                    // Now, across today.
                                    Rectangle {
                                        visible: modelData.today
                                        y: a.now / 60 * hourH
                                        width: parent.width
                                        height: 2
                                        color: theme.red
                                    }
                                }
                            }
                            // The tasks.
                            Repeater {
                                model: a.days || []
                                delegate: Item {
                                    id: dayCol
                                    required property var modelData
                                    required property int index
                                    x: gutter + index * grid.colW
                                    width: grid.colW
                                    height: grid.height
                                    Repeater {
                                        model: dayCol.modelData.timed
                                        delegate: TimedTask {
                                            required property var modelData
                                            task: modelData
                                            x: 2 + modelData.column * (dayCol.width - 4) / modelData.columns
                                            width: (dayCol.width - 4) / modelData.columns - 2
                                            y: modelData.start / 60 * hourH
                                        }
                                    }
                                }
                            }
                        }
                    }
                }

                // Month: whole weeks, a cell a day.
                Item {
                    anchors.fill: parent
                    visible: a.view === "month"
                    Row {
                        id: weekNames
                        Repeater {
                            model: ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"]
                            delegate: Text { required property var modelData; width: month.cellW; height: 22; horizontalAlignment: Text.AlignHCenter; text: modelData; color: theme.subtext; font.pixelSize: 12 }
                        }
                    }
                    Grid {
                        id: month
                        y: weekNames.height
                        columns: 7
                        width: parent.width
                        height: parent.height - y
                        readonly property real cellW: width / 7
                        readonly property real cellH: height / Math.max(1, Math.ceil((a.days || []).length / 7))
                        Repeater {
                            model: a.view === "month" ? (a.days || []) : []
                            delegate: Rectangle {
                                id: cell
                                required property var modelData
                                width: month.cellW
                                height: month.cellH
                                color: modelData.today ? Qt.rgba(theme.accent.r, theme.accent.g, theme.accent.b, 0.08) : theme.base
                                border.color: theme.surface0
                                opacity: modelData.inMonth ? 1 : 0.5
                                MouseArea {
                                    anchors.fill: parent
                                    onDoubleClicked: screen.call({ do: "new", date: cell.modelData.date, minute: -1 })
                                }
                                Text {
                                    x: 6; y: 4
                                    text: cell.modelData.label.split(" ")[1]
                                    color: cell.modelData.today ? theme.accent : theme.subtext
                                    font.pixelSize: 11
                                    font.bold: cell.modelData.today
                                    MouseArea { anchors.fill: parent; anchors.margins: -3; cursorShape: Qt.PointingHandCursor; onClicked: screen.call({ do: "go", date: cell.modelData.date }) }
                                }
                                Column {
                                    x: 3; y: 20
                                    width: parent.width - 6
                                    height: parent.height - 22
                                    spacing: 2
                                    clip: true
                                    Repeater {
                                        model: cell.modelData.allDay.concat(cell.modelData.timed)
                                        delegate: ListTask { required property var modelData; task: modelData; width: cell.width - 6; compact: true }
                                    }
                                }
                            }
                        }
                    }
                }
            }

            // The task picked, or the one being made.
            Rectangle {
                id: editor
                visible: !!a.edit
                anchors.right: parent.right
                width: 300
                height: parent.height
                radius: 8
                color: theme.base
                border.color: theme.surface1
                property string loaded: ""
                property int prio: 0
                property string status: "todo"
                // Filled again only when the server's edit changes — a
                // task opened, saved, refused — not on every state, which
                // would undo what is being typed.
                readonly property string key: a.edit ? JSON.stringify(a.edit) : ""
                onKeyChanged: {
                    if (!a.edit || key === loaded) return
                    loaded = key
                    var e = a.edit
                    eTitle.text = e.title || ""; eWhen.text = e.when || ""; eDur.text = e.duration ? "" + e.duration : ""
                    eProject.text = e.project || ""; eTags.text = e.tags || ""; eRepeat.text = e.repeat || ""
                    eAgent.text = e.agent || ""; ePrompt.text = e.prompt || ""; eNotes.text = e.notes || ""
                    prio = e.priority || 0; status = e.status || "todo"
                    if (!e.id) eTitle.focusIt()
                }
                function save() {
                    screen.call({ do: "save", edit: {
                        id: a.edit.id, title: eTitle.text, when: eWhen.text, duration: parseInt(eDur.text) || 0,
                        priority: prio, status: status, project: eProject.text, tags: eTags.text, repeat: eRepeat.text,
                        agent: eAgent.text, prompt: ePrompt.text, notes: eNotes.text, link: a.edit.link || null } })
                }
                MouseArea { anchors.fill: parent }
                Flickable {
                    anchors.fill: parent
                    anchors.margins: 12
                    contentHeight: form.height
                    clip: true
                    boundsBehavior: Flickable.StopAtBounds
                    Column {
                        id: form
                        width: parent.width
                        spacing: 6
                        Row {
                            width: parent.width
                            Text { width: parent.width - 16; text: a.edit && a.edit.id ? "Task " + a.edit.id : "New task"; color: theme.text; font.pixelSize: 15; font.bold: true }
                            Text { text: "×"; color: theme.overlay0; font.pixelSize: 16; MouseArea { anchors.fill: parent; anchors.margins: -6; onClicked: screen.call({ do: "close-edit" }) } }
                        }
                        ToolField { id: eTitle; width: parent.width; hint: "what is to be done"; onAccepted: editor.save() }
                        Label { text: "when" }
                        ToolField { id: eWhen; width: parent.width; hint: "2026-12-05 09:00, a date, 09:00, +1h"; onAccepted: editor.save() }
                        Label { text: "minutes" }
                        Row {
                            spacing: 4
                            ToolField { id: eDur; width: 60; hint: "30"; onAccepted: editor.save() }
                            Repeater {
                                model: [15, 30, 60, 120]
                                delegate: Chip { required property var modelData; label: modelData < 60 ? modelData + "m" : (modelData / 60) + "h"; chosen: eDur.text === "" + modelData; onClicked: eDur.text = "" + modelData }
                            }
                        }
                        Label { text: "priority" }
                        Row {
                            spacing: 4
                            Repeater {
                                model: [0, 1, 2, 3]
                                delegate: Chip { required property var modelData; label: screen.prioNames[modelData]; dot: modelData ? screen.prioColor(modelData) : "transparent"; chosen: editor.prio === modelData; onClicked: editor.prio = modelData }
                            }
                        }
                        Label { text: "status" }
                        Row {
                            spacing: 4
                            Repeater {
                                model: ["todo", "doing", "done"]
                                delegate: Chip { required property var modelData; label: modelData; chosen: editor.status === modelData; onClicked: editor.status = modelData }
                            }
                        }
                        Label { text: "project" }
                        ToolField { id: eProject; width: parent.width; hint: "the project or customer"; onAccepted: editor.save() }
                        Label { text: "labels" }
                        ToolField { id: eTags; width: parent.width; hint: "infra, cobrança"; onAccepted: editor.save() }
                        Label { text: "repeat" }
                        ToolField { id: eRepeat; width: parent.width; hint: "weekly:mon,thu  monthly:5  every:3d"; onAccepted: editor.save() }
                        Flow {
                            width: parent.width
                            spacing: 4
                            Repeater {
                                model: ["", "daily", "weekdays", "weekly:mon", "monthly:1"]
                                delegate: Chip { required property var modelData; label: modelData || "never"; chosen: eRepeat.text === modelData; onClicked: eRepeat.text = modelData }
                            }
                        }
                        Label { text: "agent to start at its time" }
                        ToolField { id: eAgent; width: parent.width; hint: "none, or claude, codex…"; onAccepted: editor.save() }
                        ToolField { id: ePrompt; width: parent.width; visible: eAgent.text !== ""; hint: "its first message" }
                        Label { text: "notes" }
                        DockField { id: eNotes; width: parent.width; multiline: true; hint: "more about it" }
                        // What it came from: a WhatsApp message, opened in
                        // its chat once the task is saved.
                        Row {
                            visible: !!(a.edit && a.edit.link)
                            width: parent.width
                            spacing: 6
                            Text {
                                width: parent.width - (openChat.visible ? openChat.width + 6 : 0)
                                anchors.verticalCenter: parent.verticalCenter
                                wrapMode: Text.Wrap
                                text: a.edit && a.edit.link ? "💬 from " + root.priv(a.edit.link.label || a.edit.link.chat) + " on WhatsApp" : ""
                                color: theme.teal
                                font.pixelSize: 12
                            }
                            ToolButton {
                                id: openChat
                                visible: !!(a.edit && a.edit.id && a.edit.link && a.edit.link.kind === "whatsapp")
                                label: "open chat"
                                onClicked: screen.call({ do: "open-link", id: a.edit.id })
                            }
                        }
                        Text {
                            visible: !!(a.edit && a.edit.error)
                            width: parent.width
                            wrapMode: Text.Wrap
                            text: (a.edit && a.edit.error) || ""
                            color: theme.red
                            font.pixelSize: 12
                        }
                        Row {
                            spacing: 6
                            ToolButton { label: "save"; primary: true; onClicked: editor.save() }
                            ToolButton { visible: !!(a.edit && a.edit.id); label: "delete"; danger: true; onClicked: screen.call({ do: "delete", id: a.edit.id }) }
                        }
                    }
                }
            }
        }
    }

    Rectangle {
        id: ghost
        visible: false
        z: 50
        width: 160
        height: 24
        radius: 5
        color: theme.accent
        opacity: 0.85
        Text { anchors.fill: parent; anchors.margins: 5; text: screen.dragging ? screen.dragging.title : ""; color: theme.base; font.pixelSize: 11; elide: Text.ElideRight }
    }

    component Heading: Text { color: theme.overlay0; font.pixelSize: 11; font.bold: true }
    component Label: Text { color: theme.subtext; font.pixelSize: 11; topPadding: 4 }

    component Chip: Rectangle {
        id: chip
        property string label: ""
        property bool chosen: false
        property color dot: "transparent"
        signal clicked()
        width: chipRow.width + 14
        height: 22
        radius: 11
        color: chosen ? theme.accent : (chipArea.containsMouse ? theme.surface1 : theme.surface0)
        Row {
            id: chipRow
            anchors.centerIn: parent
            spacing: 4
            Rectangle { visible: chip.dot !== Qt.color("transparent"); width: 7; height: 7; radius: 4; color: chip.dot; anchors.verticalCenter: parent.verticalCenter }
            Text { text: chip.label; color: chip.chosen ? theme.base : theme.text; font.pixelSize: 11 }
        }
        MouseArea { id: chipArea; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: chip.clicked() }
    }

    // What a task says about itself, after its title.
    function meta(t) {
        var parts = []
        if (t.time) parts.push(t.time)
        if (t.project) parts.push(t.project)
        ;(t.tags || []).forEach(function (g) { parts.push("#" + g) })
        if (t.repeat) parts.push("↻ " + t.repeat)
        if (t.steps) parts.push(t.steps + (t.steps === 1 ? " step" : " steps"))
        if (t.agent) parts.push("▶ " + t.agent)
        if (t.link) parts.push("💬 " + root.priv(t.link))
        return parts.join("  ·  ")
    }

    // A task in a list, the all-day row or a month's day: a line, its
    // priority's colour on the left. A click opens it; a drag moves it.
    component ListTask: Rectangle {
        id: lt
        property var task: ({})
        property bool compact: false
        height: compact ? 20 : ltCol.height + 10
        radius: 4
        color: ltArea.containsMouse ? theme.surface1 : theme.surface0
        opacity: task.status === "done" ? 0.5 : 1
        Rectangle { width: 3; height: parent.height; radius: 2; color: screen.prioColor(lt.task.priority) }
        Column {
            id: ltCol
            x: 8
            y: lt.compact ? 3 : 5
            width: parent.width - 12
            Text {
                width: parent.width
                text: (lt.task.step ? "↳ " : "") + lt.task.title
                color: theme.text
                font.pixelSize: lt.compact ? 11 : 12
                font.strikeout: lt.task.status === "done"
                elide: Text.ElideRight
            }
            Text {
                visible: !lt.compact && text !== ""
                width: parent.width
                text: screen.meta(lt.task)
                color: theme.overlay0
                font.pixelSize: 10
                elide: Text.ElideRight
            }
        }
        MouseArea {
            id: ltArea
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            property point from
            property bool moved: false
            onPressed: (m) => { from = Qt.point(m.x, m.y); moved = false }
            onPositionChanged: (m) => {
                if (!pressed) return
                if (!moved && Math.abs(m.x - from.x) + Math.abs(m.y - from.y) < 6) return
                moved = true
                screen.dragging = lt.task
                screen.dragMove(lt, m.x, m.y)
            }
            onReleased: (m) => { if (moved) screen.dragEnd(lt, m.x, m.y) }
            onClicked: if (!moved) screen.call({ do: "open", id: lt.task.id })
        }
        ToolTip_ { shown: ltArea.containsMouse && !ltArea.pressed && lt.compact; text: lt.task.title + (screen.meta(lt.task) ? "\n" + screen.meta(lt.task) : "") }
    }

    // A task in the hour grid: as tall as its duration, its bottom edge a
    // handle that makes it longer or shorter, in quarters of an hour.
    component TimedTask: Rectangle {
        id: tt
        property var task: ({})
        property real grow: 0
        height: Math.max(18, tt.task.minutes / 60 * hourH + grow) - 1
        radius: 4
        color: Qt.rgba(pc.r, pc.g, pc.b, ttArea.containsMouse ? 0.35 : 0.22)
        border.color: pc
        readonly property color pc: screen.prioColor(tt.task.priority)
        opacity: task.status === "done" ? 0.5 : 1
        clip: true
        Column {
            x: 5
            y: 2
            width: parent.width - 8
            Text { width: parent.width; text: tt.task.title; color: theme.text; font.pixelSize: 11; font.bold: true; font.strikeout: tt.task.status === "done"; elide: Text.ElideRight }
            Text { width: parent.width; visible: tt.height > 30; text: screen.meta(tt.task); color: theme.subtext; font.pixelSize: 10; wrapMode: Text.Wrap; maximumLineCount: Math.max(1, Math.floor((tt.height - 18) / 13)); elide: Text.ElideRight }
        }
        MouseArea {
            id: ttArea
            anchors.fill: parent
            anchors.bottomMargin: 6
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            property point from
            property bool moved: false
            onPressed: (m) => { from = Qt.point(m.x, m.y); moved = false }
            onPositionChanged: (m) => {
                if (!pressed) return
                if (!moved && Math.abs(m.x - from.x) + Math.abs(m.y - from.y) < 6) return
                moved = true
                screen.dragging = tt.task
                screen.dragMove(tt, m.x, m.y)
            }
            onReleased: (m) => { if (moved) screen.dragEnd(tt, m.x, m.y) }
            onClicked: if (!moved) screen.call({ do: "open", id: tt.task.id })
        }
        MouseArea {
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            height: 6
            cursorShape: Qt.SizeVerCursor
            property real startY: 0
            onPressed: (m) => startY = mapToItem(screen, m.x, m.y).y
            onPositionChanged: (m) => { if (pressed) tt.grow = mapToItem(screen, m.x, m.y).y - startY }
            onReleased: {
                var minutes = Math.max(15, Math.round((tt.task.minutes + tt.grow / hourH * 60) / 15) * 15)
                tt.grow = 0
                if (minutes !== tt.task.minutes) screen.call({ do: "resize", id: tt.task.id, minutes: minutes })
            }
        }
    }

    // A tooltip at the pointer, for a task too narrow to say itself.
    component ToolTip_: Rectangle {
        property bool shown: false
        property string text: ""
        visible: shown
        z: 60
        x: 10
        y: parent.height + 2
        width: tipText.implicitWidth + 12
        height: tipText.implicitHeight + 8
        radius: 4
        color: theme.crust
        border.color: theme.surface1
        Text { id: tipText; x: 6; y: 4; text: parent.text; color: theme.text; font.pixelSize: 11 }
    }
}
