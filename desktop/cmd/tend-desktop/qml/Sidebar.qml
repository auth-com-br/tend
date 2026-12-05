// The window's sidebar: the session's spaces and its agents, drawn as a
// window draws them — cards with a name, where it is and what it is doing —
// not as the TUI's sidebar of tokens laid in a terminal's columns. The rows
// and their order are still internal/sidebar's, the TUI's own (spaceModel,
// agentModel); what each says comes from its card (core.SpaceCard,
// core.AgentCard). Its width is the person's, kept in the window only.
import QtQuick
import Tend 1.0

Rectangle {
    id: bar
    color: theme.mantle
    property real wanted: 280
    // The narrowest the sidebar is drawn: what its header needs to lay its
    // pieces side by side — the window's buttons when the desktop puts them
    // on the left, the mark, the header's buttons beside it.
    // Under it they were drawn over one another (the owner's report: the
    // window's buttons on the "t" and the agenda's, at 220 pixels).
    readonly property real minWidth: Math.max(220, leftButtons.width + mark.anchors.leftMargin + mark.width + 12 + headerButtons.width + 10)

    // ---- header: the session, a new space, the menu --------------------
    Item {
        id: header
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        height: 48
        // On a window that draws its own title bar, the header is part of
        // it: dragged, it moves the window; double-clicked, maximizes it.
        Item {
            anchors.fill: parent
            z: -1
            DragHandler {
                target: null
                enabled: root.ownBar
                onActiveChanged: if (active) root.startSystemMove()
            }
            TapHandler {
                enabled: root.ownBar
                onDoubleTapped: root.toggleMaximized()
            }
        }
        // The window's own buttons, when the desktop puts them on the
        // left, as a Mac's: before everything else in the header.
        WindowButtons {
            id: leftButtons
            visible: root.ownBar && !!st.buttons && st.buttons.left.length > 0
            anchors.left: parent.left
            anchors.leftMargin: visible ? 4 : 0
            anchors.verticalCenter: parent.verticalCenter
            buttonWidth: 34
            height: 34
            width: visible ? implicitWidth : 0
            buttons: st.buttons ? st.buttons.left : []
        }
        Rectangle {
            id: mark
            anchors.left: leftButtons.right
            anchors.leftMargin: leftButtons.visible ? 8 : 14
            anchors.verticalCenter: parent.verticalCenter
            width: 22
            height: 22
            radius: 6
            color: theme.accent
            Text {
                anchors.centerIn: parent
                text: "t"
                color: theme.base
                font.pixelSize: 14
                font.bold: true
            }
            // The session's name is not written beside the mark (the
            // owner's: the header is icons only); it is in the window's
            // title and the status line, and said here on hover.
            MouseArea {
                anchors.fill: parent
                hoverEnabled: true
                acceptedButtons: Qt.NoButton
                onContainsMouseChanged: if (containsMouse) Bridge.call("status", { text: "session " + (st.machine ? st.machine + " · " : "") + (st.session || "tend") })
            }
        }
        // Beside the mark, not at the header's far end: with the name gone
        // from between them, a wide sidebar left a gap there (the owner's).
        Row {
            id: headerButtons
            anchors.left: mark.right
            anchors.leftMargin: 12
            anchors.verticalCenter: parent.verticalCenter
            spacing: 2
            // The agenda, a click away (Ctrl+Shift+A); again, it closes.
            IconButton {
                tip: "Agenda (Ctrl+Shift+A)"
                on: st.panel === "agenda"
                onClicked: st.panel === "agenda" ? Bridge.call("panel", { name: "" }) : Bridge.call("agenda.open", {})
                // A calendar, drawn: a page, its top bar, two rings.
                Item {
                    anchors.centerIn: parent
                    width: 14
                    height: 14
                    readonly property color ink: parent.ink
                    Rectangle { y: 2; width: 14; height: 12; radius: 2; color: "transparent"; border.color: parent.ink; border.width: 1.5 }
                    Rectangle { y: 2; width: 14; height: 4; radius: 2; color: parent.ink }
                    Rectangle { x: 3; width: 1.5; height: 4; color: parent.ink }
                    Rectangle { x: 9.5; width: 1.5; height: 4; color: parent.ink }
                    Rectangle { x: 3; y: 8; width: 2; height: 2; color: parent.ink }
                    Rectangle { x: 6; y: 8; width: 2; height: 2; color: parent.ink }
                    Rectangle { x: 9; y: 8; width: 2; height: 2; color: parent.ink }
                    Rectangle { x: 3; y: 11; width: 2; height: 1.5; color: parent.ink }
                    Rectangle { x: 6; y: 11; width: 2; height: 1.5; color: parent.ink }
                }
            }
            // Names hidden for a recording (Ctrl+Shift+X); lit while they are.
            IconButton {
                tip: st.privacy ? "Show names (Ctrl+Shift+X)" : "Hide names for a recording (Ctrl+Shift+X)"
                on: st.privacy === true
                onClicked: Bridge.call("privacy", {})
                // An eye, drawn, struck through while names are hidden.
                Item {
                    anchors.centerIn: parent
                    width: 14
                    height: 14
                    readonly property color ink: parent.ink
                    Rectangle { y: 3; width: 14; height: 8; radius: 4; color: "transparent"; border.color: parent.ink; border.width: 1.5 }
                    Rectangle { x: 5; y: 5; width: 4; height: 4; radius: 2; color: parent.ink }
                    Rectangle {
                        visible: st.privacy === true
                        x: 6.25; y: -1; width: 1.5; height: 16
                        rotation: -45
                        color: parent.ink
                    }
                }
            }
            // The servers (Ctrl+Shift+M): another machine, in a window.
            IconButton {
                tip: "Servers (Ctrl+Shift+M)"
                on: st.panel === "servers"
                onClicked: st.panel === "servers" ? Bridge.call("panel", { name: "" }) : Bridge.call("servers.open", {})
                // A server, drawn: two racks, a light on each.
                Item {
                    anchors.centerIn: parent
                    width: 14
                    height: 14
                    readonly property color ink: parent.ink
                    Rectangle { y: 1; width: 14; height: 5.5; radius: 1.5; color: "transparent"; border.color: parent.ink; border.width: 1.5 }
                    Rectangle { y: 7.5; width: 14; height: 5.5; radius: 1.5; color: "transparent"; border.color: parent.ink; border.width: 1.5 }
                    Rectangle { x: 3; y: 3; width: 2; height: 1.5; color: parent.ink }
                    Rectangle { x: 3; y: 9.5; width: 2; height: 1.5; color: parent.ink }
                }
            }
            IconButton {
                glyph: "+"
                tip: "New space"
                onClicked: Bridge.call("workspace.new", {})
            }
            IconButton {
                id: menuButton
                glyph: "⋯"
                tip: "Menu"
                dot: st.update === true
                onClicked: {
                    var p = mapToItem(root.contentItem, 0, height + 4)
                    Bridge.call("menu.open", { kind: "global", x: Math.round(p.x), y: Math.round(p.y) })
                }
            }
        }
    }

    // Two lists, each in a region of its own that scrolls on its own, with
    // a divider between them that is dragged — the TUI's sidebar
    // (internal/ui, SidebarSplitAt). One scroll for both let the spaces push
    // the agents off the bottom. Each heading stays while its list scrolls.
    //
    // By default the agents get a strip at the bottom: what they need, but
    // no less than a third of the height and no more than half, so the
    // first agent has somewhere to appear and a long list of spaces is not
    // read through a keyhole. Dragged, the divider is the person's (split,
    // the window's own, never sent).
    property real split: -1
    readonly property real lists: bar.height - header.height
    readonly property real agentsWant: 30 + agentList.contentHeight + 8
    readonly property real agentsHeight: {
        var minSection = 90
        if (lists < 2 * minSection + 8) return Math.max(0, lists / 2)
        var h = split >= 0 ? split : Math.min(Math.max(agentsWant, lists / 3), lists / 2)
        return Math.max(minSection, Math.min(lists - minSection, h))
    }

    Item {
        id: spacesSection
        anchors.top: header.bottom
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: divider.top
        SectionTitle {
            id: spacesTitle
            text: "Spaces"
            count: spaceCount()
            // The company shown, the TUI's mark beside its "spaces" heading:
            // ◆ and its name, ◇ all when there are companies and none is
            // chosen, ◇ alone when there are none yet; a ! when an agent
            // waits in a space the company hides. A click opens the
            // companies (core/companies.go).
            trailing: !st.companiesOffered ? ""
                : (st.waitingElsewhere > 0 ? "! " : "") + (st.company ? "◆ " + st.company : (st.companies > 0 ? "◇ all" : "◇ companies"))
            trailingOn: !!st.company
            trailingAlert: st.waitingElsewhere > 0
            onTrailingClicked: st.panel === "companies" ? Bridge.call("panel", { name: "" }) : Bridge.call("companies.open", {})
            // "+": add a project — a folder, a clone, a new one — into a
            // group chosen in the menu (core/addproject.go). Not on a window
            // on another machine, whose folders are not this one's.
            adds: !st.machine
            onAddClicked: (x, y) => Bridge.call("menu.open", { kind: "add-project", x: Math.round(x), y: Math.round(y) })
        }
        ListView {
            id: spaceList
            anchors.top: spacesTitle.bottom
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            model: spaceModel
            delegate: Loader {
                required property var model
                width: spaceList.width
                sourceComponent: model.kind === "group" ? groupRow : spaceCard
                property var row: model
            }
            footer: Item { width: 1; height: 8 }
        }
        ScrollMark { list: spaceList }
        // The space shown is scrolled to when it is out of sight, as the
        // TUI's sidebar reveals it (revealSidebarLocked): a space made or
        // gone to from elsewhere is not left below the fold.
        Connections {
            target: spaceModel
            function onDataChanged() { revealActive.restart() }
            function onCountChanged() { revealActive.restart() }
        }
        Timer {
            id: revealActive
            interval: 0
            onTriggered: {
                for (var i = 0; i < spaceModel.count; i++)
                    if (spaceModel.get(i).active) { spaceList.positionViewAtIndex(i, ListView.Contain); return }
            }
        }
    }

    // The divider: a line, dragged to give one list room from the other.
    Item {
        id: divider
        anchors.left: parent.left
        anchors.right: parent.right
        y: bar.height - bar.agentsHeight - height
        height: 9
        Rectangle {
            anchors.verticalCenter: parent.verticalCenter
            x: 12
            width: parent.width - 24
            height: 1
            color: dividerArea.containsMouse || dividerArea.pressed ? theme.surface1 : theme.surface0
        }
        MouseArea {
            id: dividerArea
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: Qt.SplitVCursor
            property real startY: 0
            property real startHeight: 0
            onPressed: (m) => { startY = mapToItem(bar, 0, m.y).y; startHeight = bar.agentsHeight }
            onPositionChanged: (m) => {
                if (!pressed) return
                bar.split = startHeight - (mapToItem(bar, 0, m.y).y - startY)
            }
            // A double click gives the room back to the default.
            onDoubleClicked: bar.split = -1
        }
    }

    Item {
        id: agentsSection
        anchors.top: divider.bottom
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        SectionTitle {
            id: agentsTitle
            text: "Agents"
            count: agentCount()
            // Active puts what needs you and what works first (herdr's
            // priority order); All is the session's order; By tab, under
            // their tabs.
            Choices {
                anchors.right: parent.right
                anchors.rightMargin: 12
                anchors.verticalCenter: parent.verticalCenter
                options: [{ id: "active", label: "Active" }, { id: "all", label: "All" }, { id: "tab", label: "By tab" }]
                current: st.agentOrder || "all"
                onPicked: (id) => Bridge.call("agents.order", { name: id })
            }
        }
        ListView {
            id: agentList
            anchors.top: agentsTitle.bottom
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            model: agentModel
            delegate: Loader {
                required property var model
                width: agentList.width
                sourceComponent: model.kind === "tab" ? tabHeading : agentCard
                property var row: model
            }
            footer: Item { width: 1; height: 8 }
            Text {
                visible: agentModel.count === 0
                x: 16
                y: 4
                width: agentList.width - 32
                text: "No agents running. Start one from + on the tab bar."
                color: theme.overlay0
                font.pixelSize: 12
                wrapMode: Text.Wrap
            }
        }
        ScrollMark { list: agentList }
    }

    function spaceCount() {
        var n = 0
        for (var i = 0; i < spaceModel.count; i++) if (spaceModel.get(i).kind === "space") n++
        return n
    }
    function agentCount() {
        var n = 0
        for (var i = 0; i < agentModel.count; i++) if (agentModel.get(i).kind === "agent") n++
        return n
    }

    // The edge, dragged to make the sidebar wider or narrower: the inner
    // one, which is the left with the sidebar on the right.
    Rectangle {
        anchors.left: st.sidebarRight ? parent.left : undefined
        anchors.right: st.sidebarRight ? undefined : parent.right
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        width: 1
        color: theme.crust
    }
    MouseArea {
        anchors.left: st.sidebarRight ? parent.left : undefined
        anchors.leftMargin: -3
        anchors.right: st.sidebarRight ? undefined : parent.right
        anchors.rightMargin: -3
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        width: 6
        z: 10
        cursorShape: Qt.SplitHCursor
        property real startX: 0
        property real startWidth: 0
        onPressed: (m) => { startX = mapToItem(root.contentItem, m.x, 0).x; startWidth = bar.wanted }
        onPositionChanged: (m) => {
            if (!pressed) return
            var x = mapToItem(root.contentItem, m.x, 0).x
            var moved = st.sidebarRight ? startX - x : x - startX
            bar.wanted = Math.max(bar.minWidth, Math.min(Math.max(460, bar.minWidth), startWidth + moved))
        }
    }

    // ---- the rows ---------------------------------------------------------

    Component {
        id: spaceCard
        Rectangle {
            id: card
            width: parent ? parent.width : 0
            readonly property var r: parent ? parent.row : null
            readonly property var c: r ? JSON.parse(r.space || "null") : null
            readonly property bool active: r ? r.active : false
            height: 54
            color: "transparent"

            Rectangle {
                anchors.fill: parent
                anchors.leftMargin: 8 + (card.r ? card.r.depth : 0) * 12
                anchors.rightMargin: 8
                anchors.topMargin: 2
                anchors.bottomMargin: 2
                radius: 8
                color: card.active ? Qt.rgba(theme.accent.r, theme.accent.g, theme.accent.b, 0.14)
                     : spaceArea.containsMouse ? theme.surface0 : "transparent"
                border.width: card.active ? 1 : 0
                border.color: Qt.rgba(theme.accent.r, theme.accent.g, theme.accent.b, 0.35)

                Avatar {
                    id: spaceAvatar
                    x: 10
                    anchors.verticalCenter: parent.verticalCenter
                    letter: card.c ? card.c.name : "?"
                    tint: root.tintOf(card.c ? card.c.name : "")
                }
                Column {
                    anchors.left: spaceAvatar.right
                    anchors.leftMargin: 10
                    anchors.right: pips.left
                    anchors.rightMargin: 6
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 3
                    Text {
                        width: parent.width
                        text: card.c ? card.c.name : (card.r ? card.r.label : "")
                        color: theme.text
                        font.pixelSize: 13
                        font.weight: card.active ? Font.DemiBold : Font.Medium
                        elide: Text.ElideRight
                    }
                    Row {
                        spacing: 6
                        width: parent.width
                        Text {
                            id: branchText
                            visible: !!(card.c && card.c.branch)
                            text: card.c ? "⎇ " + card.c.branch : ""
                            color: theme.subtext
                            font.pixelSize: 11
                            elide: Text.ElideRight
                            // Measured apart: a Text's own implicitWidth moves
                            // with its width when it elides — a loop.
                            TextMetrics { id: branchM; font: branchText.font; text: branchText.text }
                            width: Math.min(branchM.advanceWidth + 2, parent.width - (sync.visible ? sync.width + 6 : 0))
                        }
                        Chip {
                            id: sync
                            visible: !!(card.c && (card.c.ahead || card.c.behind))
                            text: card.c ? ((card.c.ahead ? "↑" + card.c.ahead : "") + (card.c.ahead && card.c.behind ? " " : "") + (card.c.behind ? "↓" + card.c.behind : "")) : ""
                            tint: theme.peach
                        }
                        Text {
                            visible: !branchText.visible && !!(card.c && card.c.folder)
                            width: parent.width
                            text: card.c ? card.c.folder || "" : ""
                            color: theme.overlay0
                            font.pixelSize: 11
                            elide: Text.ElideMiddle
                        }
                    }
                }
                // How its agents are: one dot per state that has any, with
                // how many.
                Row {
                    id: pips
                    anchors.right: parent.right
                    anchors.rightMargin: 10
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 6
                    // Its terminals, one icon each — the agent's mark, or
                    // a prompt for a shell — up to three, and how many more
                    // after them.
                    Row {
                        id: terms
                        readonly property var all: card.c && card.c.terminals ? card.c.terminals : []
                        spacing: 3
                        anchors.verticalCenter: parent.verticalCenter
                        Repeater {
                            model: terms.all.slice(0, 3)
                            delegate: Item {
                                required property string modelData
                                width: 14
                                height: 14
                                AgentIcon {
                                    id: termMark
                                    anchors.fill: parent
                                    kind: parent.modelData
                                    colour: root.agentTint(parent.modelData)
                                }
                                // A shell, or an agent with no mark of its
                                // own: a prompt, or its letter.
                                TermIcon {
                                    visible: !termMark.has
                                    anchors.fill: parent
                                    letter: parent.modelData
                                }
                            }
                        }
                        Text {
                            visible: terms.all.length > 3
                            anchors.verticalCenter: parent.verticalCenter
                            text: "+" + (terms.all.length - 3)
                            color: theme.subtext
                            font.pixelSize: 11
                            font.weight: Font.DemiBold
                        }
                    }
                    Pip { n: card.c ? card.c.waiting || 0 : 0; tint: theme.red; tip: "need you" }
                    Pip { n: card.c ? card.c.working || 0 : 0; tint: theme.yellow; tip: "working" }
                    Pip { n: card.c ? card.c.done || 0 : 0; tint: theme.teal; tip: "done" }
                }
                MouseArea {
                    id: spaceArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    acceptedButtons: Qt.LeftButton | Qt.RightButton
                    onClicked: (m) => {
                        if (!card.r) return
                        if (m.button === Qt.RightButton) {
                            var p = mapToItem(root.contentItem, m.x, m.y)
                            Bridge.call("menu.open", { kind: "space", workspace: card.r.workspace, group: card.r.group,
                                                       x: Math.round(p.x), y: Math.round(p.y) })
                        } else if (card.r.workspace) Bridge.call("workspace", { workspace: card.r.workspace })
                    }
                }
            }
        }
    }

    Component {
        id: groupRow
        Item {
            id: g
            width: parent ? parent.width : 0
            readonly property var r: parent ? parent.row : null
            height: 30
            Rectangle {
                anchors.fill: parent
                anchors.leftMargin: 8
                anchors.rightMargin: 8
                radius: 6
                color: groupArea.containsMouse ? theme.surface0 : "transparent"
                Text {
                    id: chevron
                    x: 10
                    anchors.verticalCenter: parent.verticalCenter
                    text: "›"
                    rotation: g.r && g.r.folded ? 0 : 90
                    color: theme.overlay0
                    font.pixelSize: 15
                    Behavior on rotation { NumberAnimation { duration: 120 } }
                }
                Text {
                    anchors.left: chevron.right
                    anchors.leftMargin: 10
                    anchors.right: parent.right
                    anchors.rightMargin: 10
                    anchors.verticalCenter: parent.verticalCenter
                    text: g.r ? g.r.label : ""
                    color: theme.subtext
                    font.pixelSize: 12
                    font.weight: Font.DemiBold
                    elide: Text.ElideRight
                }
                MouseArea {
                    id: groupArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    acceptedButtons: Qt.LeftButton | Qt.RightButton
                    onClicked: (m) => {
                        if (!g.r) return
                        if (m.button === Qt.RightButton) {
                            var p = mapToItem(root.contentItem, m.x, m.y)
                            Bridge.call("menu.open", { kind: "group", group: g.r.group, x: Math.round(p.x), y: Math.round(p.y) })
                        } else Bridge.call("group.toggle", { group: g.r.group })
                    }
                }
            }
        }
    }

    Component {
        id: tabHeading
        Item {
            readonly property var r: parent ? parent.row : null
            height: 26
            width: parent ? parent.width : 0
            Text {
                x: 18
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 4
                width: parent.width - 36
                text: r ? r.label : ""
                color: theme.overlay0
                font.pixelSize: 11
                font.weight: Font.DemiBold
                elide: Text.ElideRight
            }
        }
    }

    Component {
        id: agentCard
        Rectangle {
            id: ac
            width: parent ? parent.width : 0
            readonly property var r: parent ? parent.row : null
            readonly property var c: r ? JSON.parse(r.agentCard || "null") : null
            readonly property string state: r ? r.rstate : ""
            readonly property bool active: r ? r.active : false
            height: (c && c.doing) ? 62 : 46
            color: "transparent"

            Rectangle {
                anchors.fill: parent
                anchors.leftMargin: 8 + (ac.r ? ac.r.depth : 0) * 8
                anchors.rightMargin: 8
                anchors.topMargin: 2
                anchors.bottomMargin: 2
                radius: 8
                color: ac.active ? theme.surface0 : agentArea.containsMouse ? Qt.rgba(1, 1, 1, 0.04) : "transparent"
                // Waiting for the person: the card says so before its words do.
                border.width: ac.state === "blocked" ? 1 : 0
                border.color: Qt.rgba(theme.red.r, theme.red.g, theme.red.b, 0.5)

                Avatar {
                    id: agentAvatar
                    x: 10
                    y: 9
                    round: true
                    letter: ac.c ? ac.c.name : "?"
                    kind: ac.c ? ac.c.kind : ""
                    tint: root.agentTint(ac.c ? ac.c.kind : "")
                    // Its state, as a dot on the avatar's corner.
                    Rectangle {
                        anchors.right: parent.right
                        anchors.bottom: parent.bottom
                        anchors.rightMargin: -2
                        anchors.bottomMargin: -2
                        width: 11
                        height: 11
                        radius: 6
                        color: theme.stateColor(ac.state, ac.r ? ac.r.running : false)
                        border.width: 2
                        border.color: theme.mantle
                        SequentialAnimation on opacity {
                            running: ac.state === "working"
                            loops: Animation.Infinite
                            NumberAnimation { to: 0.35; duration: 700; easing.type: Easing.InOutQuad }
                            NumberAnimation { to: 1; duration: 700; easing.type: Easing.InOutQuad }
                            onRunningChanged: if (!running) parent.opacity = 1
                        }
                    }
                }
                Column {
                    anchors.left: agentAvatar.right
                    anchors.leftMargin: 10
                    anchors.right: parent.right
                    anchors.rightMargin: 10
                    y: 7
                    spacing: 2
                    Item {
                        width: parent.width
                        height: nameText.height
                        Text {
                            id: nameText
                            anchors.left: parent.left
                            anchors.right: stateText.left
                            anchors.rightMargin: 6
                            text: ac.c ? ac.c.name : (ac.r ? ac.r.label : "")
                            color: theme.text
                            font.pixelSize: 13
                            font.weight: Font.Medium
                            elide: Text.ElideRight
                        }
                        Text {
                            id: stateText
                            anchors.right: parent.right
                            anchors.verticalCenter: nameText.verticalCenter
                            text: ac.c ? ac.c.stateText || "" : ""
                            color: theme.stateColor(ac.state, ac.r ? ac.r.running : false)
                            font.pixelSize: 11
                            font.weight: ac.state === "blocked" ? Font.DemiBold : Font.Normal
                        }
                    }
                    Text {
                        visible: !!(ac.c && ac.c.doing)
                        width: parent.width
                        text: ac.c ? ac.c.doing || "" : ""
                        color: theme.subtext
                        font.pixelSize: 12
                        elide: Text.ElideRight
                    }
                    Item {
                        width: parent.width
                        height: whereText.height
                        Text {
                            id: whereText
                            anchors.left: parent.left
                            anchors.right: usage.left
                            anchors.rightMargin: 6
                            text: ac.c ? ac.c.where || "" : ""
                            color: theme.overlay0
                            font.pixelSize: 11
                            elide: Text.ElideRight
                        }
                        Row {
                            id: usage
                            anchors.right: parent.right
                            anchors.verticalCenter: whereText.verticalCenter
                            spacing: 6
                            // How full its context is, as a small bar.
                            Rectangle {
                                visible: !!(ac.c && ac.c.context >= 0)
                                anchors.verticalCenter: parent.verticalCenter
                                width: 28
                                height: 4
                                radius: 2
                                color: theme.surface1
                                Rectangle {
                                    width: parent.width * Math.min(1, (ac.c ? ac.c.context : 0) / 100)
                                    height: parent.height
                                    radius: 2
                                    color: ac.c && ac.c.contextLevel === 2 ? theme.red : ac.c && ac.c.contextLevel === 1 ? theme.yellow : theme.accent
                                }
                            }
                            Text {
                                visible: !!(ac.c && ac.c.cost)
                                text: ac.c ? ac.c.cost || "" : ""
                                color: theme.overlay0
                                font.pixelSize: 11
                            }
                        }
                    }
                }
                MouseArea {
                    id: agentArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    acceptedButtons: Qt.LeftButton | Qt.RightButton
                    onClicked: (m) => {
                        if (!ac.r) return
                        if (m.button === Qt.RightButton) {
                            var p = mapToItem(root.contentItem, m.x, m.y)
                            Bridge.call("menu.open", { kind: "agent", workspace: ac.r.workspace, pane: ac.r.pane, tab: ac.r.tab,
                                                       x: Math.round(p.x), y: Math.round(p.y) })
                        } else if (ac.r.pane) Bridge.call("jump", { pane: ac.r.pane })
                    }
                }
            }
        }
    }

    // ---- small parts ------------------------------------------------------

    // Where a list is scrolled to: a thin mark on its right edge, there only
    // while the list is longer than its room, and faint until the pointer
    // is over the list or it moves.
    component ScrollMark: Rectangle {
        property Flickable list
        visible: !!list && list.contentHeight > list.height + 1
        x: list ? list.x + list.width - width - 2 : 0
        y: list ? list.y + list.visibleArea.yPosition * list.height : 0
        width: 4
        radius: 2
        height: list ? Math.max(24, list.visibleArea.heightRatio * list.height) : 0
        color: theme.overlay0
        opacity: list && list.moving ? 0.7 : 0.25
        Behavior on opacity { NumberAnimation { duration: 150 } }
    }

    component SectionTitle: Item {
        id: section
        property alias text: label.text
        property int count: 0
        // trailing is a button at the right of the heading, when it says
        // anything: the companies' on the spaces' heading.
        property string trailing: ""
        property bool trailingOn: false
        property bool trailingAlert: false
        signal trailingClicked()
        // adds is a "+" at the heading's end, said with where it was clicked
        // in the window, for the menu it opens.
        property bool adds: false
        signal addClicked(real x, real y)
        width: parent ? parent.width : 0
        height: 30
        Rectangle {
            id: addButton
            visible: section.adds
            anchors.right: parent.right
            anchors.rightMargin: 10
            anchors.verticalCenter: parent.verticalCenter
            width: visible ? 22 : 0
            height: 22
            radius: 6
            color: addArea.containsMouse ? theme.surface1 : "transparent"
            Text {
                anchors.centerIn: parent
                text: "+"
                color: addArea.containsMouse ? theme.text : theme.subtext
                font.pixelSize: 16
            }
            MouseArea {
                id: addArea
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: {
                    var p = addButton.mapToItem(null, 0, addButton.height + 4)
                    section.addClicked(p.x, p.y)
                }
            }
        }
        Rectangle {
            id: trailingChip
            visible: section.trailing !== ""
            anchors.right: addButton.left
            anchors.rightMargin: section.adds ? 6 : 2
            anchors.verticalCenter: parent.verticalCenter
            width: Math.min(trailingText.implicitWidth + 16, section.width - label.implicitWidth - (section.adds ? 98 : 70))
            height: 22
            radius: 11
            color: trailingArea.containsMouse ? theme.surface1 : (section.trailingOn ? theme.surface0 : "transparent")
            border.color: section.trailingAlert ? theme.yellow : (section.trailingOn ? theme.accent : theme.surface1)
            Text {
                id: trailingText
                anchors.centerIn: parent
                width: parent.width - 16
                horizontalAlignment: Text.AlignHCenter
                text: section.trailing
                elide: Text.ElideRight
                color: section.trailingAlert ? theme.yellow : (section.trailingOn ? theme.accent : theme.subtext)
                font.pixelSize: 11
            }
            MouseArea {
                id: trailingArea
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: section.trailingClicked()
            }
        }
        Text {
            id: label
            x: 16
            anchors.verticalCenter: parent.verticalCenter
            color: theme.subtext
            font.pixelSize: 12
            font.weight: Font.DemiBold
        }
        Text {
            anchors.left: label.right
            anchors.leftMargin: 6
            anchors.verticalCenter: parent.verticalCenter
            visible: parent.count > 0
            text: parent.count
            color: theme.overlay0
            font.pixelSize: 11
        }
    }

    component Avatar: Rectangle {
        id: av
        property string letter: ""
        // kind is the agent's, whose mark is drawn in place of the letter
        // when there is one (AgentIcon.qml).
        property string kind: ""
        property color tint: theme.accent
        property bool round: false
        width: 30
        height: 30
        radius: round ? 15 : 8
        color: Qt.rgba(tint.r, tint.g, tint.b, 0.2)
        border.width: 1
        border.color: Qt.rgba(tint.r, tint.g, tint.b, 0.45)
        AgentIcon {
            id: avMark
            anchors.centerIn: parent
            kind: av.kind
            colour: av.tint
        }
        Text {
            visible: !avMark.has
            anchors.centerIn: parent
            text: (parent.letter.replace(/^[^A-Za-z0-9]+/, "").charAt(0) || "?").toUpperCase()
            color: parent.tint
            font.pixelSize: 13
            font.bold: true
        }
    }

    component Chip: Rectangle {
        property alias text: chipText.text
        property color tint: theme.accent
        width: chipText.implicitWidth + 10
        height: 16
        radius: 8
        color: Qt.rgba(tint.r, tint.g, tint.b, 0.16)
        Text {
            id: chipText
            anchors.centerIn: parent
            color: parent.tint
            font.pixelSize: 10
            font.weight: Font.DemiBold
        }
    }

    component Pip: Row {
        property int n: 0
        property color tint: theme.text
        property string tip: ""
        visible: n > 0
        spacing: 3
        Rectangle {
            anchors.verticalCenter: parent.verticalCenter
            width: 7
            height: 7
            radius: 4
            color: parent.tint
        }
        Text {
            anchors.verticalCenter: parent.verticalCenter
            text: parent.n
            color: theme.subtext
            font.pixelSize: 11
        }
    }

    component IconButton: Rectangle {
        id: ib
        property string glyph: ""
        property string tip: ""
        property bool dot: false
        // on: what it opens is open.
        property bool on: false
        readonly property color ink: on ? theme.accent : (ibArea.containsMouse ? theme.text : theme.subtext)
        signal clicked()
        width: 28
        height: 28
        radius: 7
        color: ibArea.containsMouse || on ? theme.surface0 : "transparent"
        Text {
            anchors.centerIn: parent
            text: ib.glyph
            color: ib.ink
            font.pixelSize: 16
        }
        Rectangle {
            visible: ib.dot
            anchors.right: parent.right
            anchors.top: parent.top
            anchors.margins: 5
            width: 7
            height: 7
            radius: 4
            color: theme.accent
        }
        MouseArea {
            id: ibArea
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            onClicked: ib.clicked()
        }
    }

    // A switch of several options, one on.
    component Choices: Rectangle {
        id: ch
        property var options: []
        property string current: ""
        signal picked(string id)
        width: choiceRow.width + 4
        height: 22
        radius: 6
        color: theme.crust
        Row {
            id: choiceRow
            x: 2
            y: 2
            Repeater {
                model: ch.options
                delegate: Rectangle {
                    required property var modelData
                    readonly property bool on: ch.current === modelData.id
                    width: choiceText.implicitWidth + 14
                    height: 18
                    radius: 5
                    color: on ? theme.surface0 : "transparent"
                    Text { id: choiceText; anchors.centerIn: parent; text: modelData.label; font.pixelSize: 11; color: parent.on ? theme.text : theme.overlay0 }
                    MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: ch.picked(modelData.id) }
                }
            }
        }
    }
}
