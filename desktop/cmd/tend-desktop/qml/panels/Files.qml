// The dock's files: the TUI's files panel (explorer.Panel) natively — the
// tree with git's letters, search, and the changes with stage, discard and
// commit. A file opens in a document tab; a change opens its diff, side by
// side, where a line's comment goes to the tab's agent.
import QtQuick
import Tend 1.0
import ".."

Item {
    id: files
    readonly property var f: (st.dock && st.dock.files) || ({ view: "tree", repos: [] })
    function call(args) { Bridge.call("files", args) }
    function letterColor(l) {
        switch (l) {
        case "M": return theme.yellow
        case "A": return theme.green
        case "D": return theme.red
        case "?": case "U": return theme.teal
        case "!": return theme.red
        }
        return theme.subtext
    }

    // Header: the folder shown, its repository — or how many, folded, when
    // the folder holds several — and the views. A folder of many
    // repositories listed them all here, a line each, and pushed the tree
    // down: they are one line now, opened when wanted, and each one's
    // branch is on its folder in the tree.
    property bool reposOpen: false
    readonly property var repos: files.f.repos || []
    readonly property var repoByName: {
        var m = {}
        for (var i = 0; i < repos.length; i++) m[repos[i].name || ""] = repos[i]
        return m
    }
    function syncText(r) {
        return (r.ahead ? "↑" + r.ahead : "") + (r.ahead && r.behind ? " " : "") + (r.behind ? "↓" + r.behind : "")
    }

    Column {
        id: head
        width: parent.width
        spacing: 8

        // The folder, and the busy word while git works.
        Item {
            width: parent.width
            height: 22
            Text {
                id: folderName
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - busy.width - 8
                text: {
                    var r = files.f.root || ""
                    var i = r.lastIndexOf("/")
                    return i >= 0 ? r.slice(i + 1) : r
                }
                color: theme.text
                font.pixelSize: 14
                font.weight: Font.DemiBold
                elide: Text.ElideRight
            }
            Text {
                id: busy
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                text: files.f.busy ? "working…" : ""
                color: theme.overlay0
                font.pixelSize: 11
            }
        }

        // One repository: its branch, how far from upstream, sync.
        Loader {
            width: parent.width
            active: files.repos.length === 1
            visible: active
            sourceComponent: RepoLine { repo: files.repos[0] }
        }

        // Several: one line saying how many, which opens their list.
        Rectangle {
            visible: files.repos.length > 1
            width: parent.width
            height: 26
            radius: 6
            color: reposArea.containsMouse ? theme.surface0 : "transparent"
            Text {
                id: reposChevron
                x: 6
                anchors.verticalCenter: parent.verticalCenter
                text: "›"
                rotation: files.reposOpen ? 90 : 0
                color: theme.overlay0
                font.pixelSize: 15
                Behavior on rotation { NumberAnimation { duration: 110 } }
            }
            Text {
                anchors.left: reposChevron.right
                anchors.leftMargin: 8
                anchors.verticalCenter: parent.verticalCenter
                text: files.repos.length + " repositories"
                color: theme.subtext
                font.pixelSize: 12
            }
            MouseArea {
                id: reposArea
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: files.reposOpen = !files.reposOpen
            }
        }
        Column {
            visible: files.repos.length > 1 && files.reposOpen
            width: parent.width
            spacing: 2
            Repeater {
                model: files.repos.length > 1 && files.reposOpen ? files.repos : []
                delegate: RepoLine {
                    required property var modelData
                    width: head.width
                    repo: modelData
                    named: true
                }
            }
        }

        // The views, as a segmented control.
        Rectangle {
            width: parent.width
            height: 28
            radius: 7
            color: theme.crust
            Row {
                x: 2
                y: 2
                Repeater {
                    model: [{ v: "tree", l: "Files" }, { v: "search", l: "Search" }, { v: "changes", l: "Changes" }, { v: "history", l: "History" }]
                    delegate: Rectangle {
                        required property var modelData
                        readonly property bool chosen: files.f.view === modelData.v
                        height: 24
                        width: (head.width - 4) / 4
                        radius: 5
                        color: chosen ? theme.surface0 : (viewArea.containsMouse ? Qt.rgba(1, 1, 1, 0.04) : "transparent")
                        Text {
                            anchors.centerIn: parent
                            text: modelData.l
                            color: chosen ? theme.text : theme.subtext
                            font.pixelSize: 12
                            font.weight: chosen ? Font.DemiBold : Font.Normal
                        }
                        MouseArea {
                            id: viewArea
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: modelData.v === "history" ? files.call({ do: "history", kind: "commits" })
                                                                : files.call({ do: "view", view: modelData.v })
                        }
                    }
                }
            }
        }
    }

    // A repository on a line: (its name,) its branch as a chip — a click
    // opens the branches — how far from upstream, and sync.
    component RepoLine: Item {
        id: rl
        property var repo: ({})
        property bool named: false
        height: 26
        Text {
            id: rlName
            visible: rl.named
            x: 22
            // Measured apart: a Text's own implicitWidth moves with its
            // width when it elides — the loop Qt reported on every start.
            TextMetrics { id: rlNameM; font: rlName.font; text: rlName.text }
            width: visible ? Math.min(rlNameM.advanceWidth + 2, rl.width * 0.5) : 0
            anchors.verticalCenter: parent.verticalCenter
            text: rl.repo.name || "."
            color: theme.text
            font.pixelSize: 12
            elide: Text.ElideMiddle
        }
        BranchChip {
            id: rlChip
            anchors.left: rl.named ? rlName.right : parent.left
            anchors.leftMargin: rl.named ? 8 : 0
            anchors.verticalCenter: parent.verticalCenter
            repo: rl.repo
        }
        Text {
            anchors.left: rlChip.right
            anchors.leftMargin: 6
            anchors.verticalCenter: parent.verticalCenter
            text: files.syncText(rl.repo)
            color: theme.peach
            font.pixelSize: 11
        }
        Rectangle {
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            width: 24
            height: 24
            radius: 6
            color: syncArea.containsMouse ? theme.surface0 : "transparent"
            Text {
                anchors.centerIn: parent
                text: "⟳"
                color: syncArea.containsMouse ? theme.accent : theme.overlay0
                font.pixelSize: 13
            }
            MouseArea {
                id: syncArea
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: files.call({ do: "sync", repo: rl.repo.top })
            }
        }
    }

    // A branch as a chip: a click opens the branch picker.
    component BranchChip: Rectangle {
        id: bc
        property var repo: ({})
        property bool small: false
        width: bcText.implicitWidth + (small ? 10 : 14)
        height: small ? 16 : 20
        radius: height / 2
        color: bcArea.containsMouse ? Qt.rgba(theme.peach.r, theme.peach.g, theme.peach.b, 0.28)
                                    : Qt.rgba(theme.peach.r, theme.peach.g, theme.peach.b, small ? 0.12 : 0.16)
        Text {
            id: bcText
            anchors.centerIn: parent
            text: (bc.repo.jj ? "◇ " : "⎇ ") + (bc.repo.branch || "detached")
            color: theme.peach
            font.pixelSize: bc.small ? 10 : 11
        }
        MouseArea {
            id: bcArea
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            onClicked: files.call({ do: "branches", repo: bc.repo.top })
        }
    }

    // The tree, as a file manager's: a folder or a file icon by its kind,
    // guides down each level, a chevron that turns, git's state as the
    // name's colour and a letter, the file open in a document tab marked.
    // A right click is the TUI's tree menu (core/filemenu.go), on an entry
    // or, below them, on the folder shown.
    ListView {
        id: tree
        visible: files.f.view === "tree"
        anchors.top: head.bottom
        anchors.topMargin: 8
        anchors.bottom: parent.bottom
        width: parent.width
        clip: true
        model: files.f.entries || []
        boundsBehavior: Flickable.StopAtBounds
        readonly property string openPath: (st.doc && st.doc.kind === "file" && st.doc.path) || ""
        // A tooltip does not stay on a row that scrolled away under it.
        onMovementStarted: { tipTimer.stop(); files.tipPending = null; files.tipEntry = null }

        // Below the entries: the folder shown's own menu.
        MouseArea {
            parent: tree
            anchors.fill: parent
            z: -1
            acceptedButtons: Qt.RightButton
            onClicked: (m) => {
                var p = mapToItem(root.contentItem, m.x, m.y)
                Bridge.call("files.menu", { path: "", rel: "", dir: true, x: Math.round(p.x), y: Math.round(p.y) })
            }
        }

        delegate: Item {
            id: entry
            required property var modelData
            readonly property bool open: !modelData.dir && modelData.path === tree.openPath
            width: tree.width
            height: 26

            Rectangle {
                anchors.fill: parent
                radius: 5
                color: entry.open ? Qt.rgba(theme.accent.r, theme.accent.g, theme.accent.b, 0.16)
                     : rowArea.containsMouse ? theme.surface0 : "transparent"
            }
            // A guide down each level the entry is under.
            Repeater {
                model: entry.modelData.depth
                delegate: Rectangle {
                    required property int index
                    x: 11 + index * 16
                    width: 1
                    height: entry.height
                    color: theme.surface0
                }
            }
            Text {
                id: chevron
                x: 4 + entry.modelData.depth * 16
                width: 14
                anchors.verticalCenter: parent.verticalCenter
                horizontalAlignment: Text.AlignHCenter
                visible: entry.modelData.dir === true
                text: "›"
                rotation: entry.modelData.expanded === true ? 90 : 0
                color: theme.overlay0
                font.pixelSize: 15
                Behavior on rotation { NumberAnimation { duration: 110 } }
            }
            FileIcon {
                id: icon
                x: 20 + entry.modelData.depth * 16
                anchors.verticalCenter: parent.verticalCenter
                name: entry.modelData.name
                dir: entry.modelData.dir === true
                expanded: entry.modelData.expanded === true
                faded: entry.modelData.ignored === true
            }
            Text {
                anchors.left: icon.right
                anchors.leftMargin: 7
                anchors.right: treeChip.visible ? treeChip.left : statusLetter.left
                anchors.rightMargin: 6
                anchors.verticalCenter: parent.verticalCenter
                text: entry.modelData.name
                elide: Text.ElideMiddle
                font.pixelSize: 13
                font.italic: entry.modelData.ignored === true
                font.weight: entry.open ? Font.DemiBold : Font.Normal
                color: entry.modelData.ignored ? theme.overlay0
                     : entry.modelData.status ? files.letterColor(entry.modelData.status) : theme.text
            }
            // A folder that is a repository of its own carries its branch,
            // when the folder shown holds several.
            BranchChip {
                id: treeChip
                readonly property var r: files.repos.length > 1 && entry.modelData.dir === true ? files.repoByName[entry.modelData.rel] : undefined
                visible: !!r
                repo: r || ({})
                small: true
                z: 2 // over the row's click, which would fold the folder
                anchors.right: statusLetter.left
                anchors.rightMargin: 6
                anchors.verticalCenter: parent.verticalCenter
            }
            Text {
                id: statusLetter
                anchors.right: parent.right
                anchors.rightMargin: 10
                anchors.verticalCenter: parent.verticalCenter
                // One letter (or a dot): a fixed width, not the text's own, which
                // a Text measures from its width — a binding loop.
                width: visible ? 14 : 0
                horizontalAlignment: Text.AlignRight
                visible: !!entry.modelData.status
                text: entry.modelData.status === "!" ? "●" : (entry.modelData.status === "?" ? "U" : (entry.modelData.status || ""))
                color: files.letterColor(entry.modelData.status)
                font.pixelSize: 11
                font.weight: Font.DemiBold
            }
            MouseArea {
                id: rowArea
                anchors.fill: parent
                hoverEnabled: true
                acceptedButtons: Qt.LeftButton | Qt.RightButton
                onContainsMouseChanged: {
                    if (containsMouse) files.hover(entry.modelData, entry)
                    else files.unhover(entry.modelData)
                }
                onPositionChanged: (m) => files.moved(entry.modelData, mapToItem(files, m.x, m.y))
                onPressed: files.unhover(entry.modelData)
                onClicked: (m) => {
                    var d = entry.modelData
                    if (m.button === Qt.RightButton) {
                        var p = mapToItem(root.contentItem, m.x, m.y)
                        Bridge.call("files.menu", { path: d.path, rel: d.rel, dir: d.dir === true, x: Math.round(p.x), y: Math.round(p.y) })
                    } else if (d.dir) files.call({ do: "toggle", rel: d.rel, open: !d.expanded })
                    else files.call({ do: "open", path: d.path })
                }
            }
        }
    }

    // Search: text in the project's files (git grep), a click opening the
    // file at the line.
    Item {
        visible: files.f.view === "search"
        anchors.top: head.bottom
        anchors.topMargin: 8
        anchors.bottom: parent.bottom
        width: parent.width
        Rectangle {
            id: searchBox
            width: parent.width
            height: 30
            radius: 6
            color: theme.base
            border.color: searchInput.activeFocus ? theme.accent : theme.surface1
            TextInput {
                id: searchInput
                anchors.fill: parent
                anchors.leftMargin: 8
                anchors.rightMargin: 8
                verticalAlignment: TextInput.AlignVCenter
                color: theme.text
                font.pixelSize: 13
                text: files.f.query || ""
                selectByMouse: true
                onAccepted: files.call({ do: "search", query: text })
            }
        }
        ListView {
            id: hits
            anchors.top: searchBox.bottom
            anchors.topMargin: 6
            anchors.bottom: parent.bottom
            width: parent.width
            clip: true
            model: files.f.hits || []
            delegate: Rectangle {
                required property var modelData
                width: hits.width
                height: hitCol.height + 8
                color: hitArea.containsMouse ? theme.surface0 : "transparent"
                radius: 4
                Column {
                    id: hitCol
                    x: 4
                    y: 4
                    width: parent.width - 8
                    Text { text: modelData.path + ":" + modelData.line; color: theme.accent; font.pixelSize: 11 }
                    Text { width: parent.width; text: modelData.text.trim(); color: theme.text; font.pixelSize: 12; font.family: "monospace"; elide: Text.ElideRight }
                }
                MouseArea {
                    id: hitArea
                    anchors.fill: parent
                    hoverEnabled: true
                    onClicked: files.call({ do: "open", path: files.f.root + "/" + modelData.path, line: modelData.line })
                }
            }
        }
    }

    // Changes: per repository, staged and the rest, with the commit.
    Flickable {
        visible: files.f.view === "changes"
        anchors.top: head.bottom
        anchors.topMargin: 8
        anchors.bottom: parent.bottom
        width: parent.width
        clip: true
        contentHeight: changesCol.height
        Column {
            id: changesCol
            width: parent.width
            spacing: 6
            Repeater {
                model: files.f.changes || []
                delegate: Column {
                    id: repoChanges
                    required property var modelData
                    width: changesCol.width
                    spacing: 4
                    Group { title: "STAGED"; staged: true; repo: repoChanges.modelData.repo; items: repoChanges.modelData.staged }
                    Group { title: "CHANGES"; staged: false; repo: repoChanges.modelData.repo; items: repoChanges.modelData.unstaged.concat(repoChanges.modelData.untracked) }
                    Group { title: "CONFLICTS"; staged: false; repo: repoChanges.modelData.repo; items: repoChanges.modelData.conflicted }
                    // The commit: a message, drafted by an agent if asked.
                    Rectangle {
                        width: parent.width
                        height: 60
                        radius: 6
                        color: theme.base
                        border.color: commitInput.activeFocus ? theme.accent : theme.surface1
                        TextEdit {
                            id: commitInput
                            anchors.fill: parent
                            anchors.margins: 8
                            color: theme.text
                            font.pixelSize: 12
                            wrapMode: TextEdit.Wrap
                            text: files.f.message || ""
                        }
                    }
                    Row {
                        spacing: 6
                        Button { label: "commit"; onClicked: files.call({ do: "commit", repo: repoChanges.modelData.repo, message: commitInput.text }) }
                        Button { label: "✧ draft"; onClicked: files.call({ do: "draft", repo: repoChanges.modelData.repo }) }
                        Button { label: "stage all"; onClicked: files.call({ do: "stage-all", repo: repoChanges.modelData.repo }) }
                        Button { label: "merge"; onClicked: files.call({ do: "plan-finish", repo: repoChanges.modelData.repo, action: "merge" }) }
                        Button { label: "PR"; onClicked: files.call({ do: "plan-finish", repo: repoChanges.modelData.repo, action: "pr" }) }
                    }
                }
            }
        }
    }


    // History: commits, stashes or tags; a click shows one as a diff, and a
    // stash can be applied or popped.
    Item {
        visible: files.f.view === "history"
        anchors.top: head.bottom
        anchors.topMargin: 8
        anchors.bottom: parent.bottom
        width: parent.width
        Row {
            id: kinds
            spacing: 4
            Repeater {
                model: ["commits", "stashes", "tags"]
                delegate: Rectangle {
                    required property string modelData
                    readonly property bool chosen: files.f.historyKind === modelData
                    height: 22
                    width: kindText.width + 14
                    radius: 5
                    color: chosen ? theme.surface1 : theme.surface0
                    Text { id: kindText; anchors.centerIn: parent; text: modelData; color: theme.text; font.pixelSize: 11 }
                    MouseArea { anchors.fill: parent; onClicked: files.call({ do: "history", kind: modelData }) }
                }
            }
        }
        ListView {
            id: histList
            anchors.top: kinds.bottom
            anchors.topMargin: 6
            anchors.bottom: parent.bottom
            width: parent.width
            clip: true
            model: files.f.history || []
            delegate: Rectangle {
                required property var modelData
                width: histList.width
                height: histCol.height + 8
                radius: 4
                color: histArea.containsMouse ? theme.surface0 : "transparent"
                Column {
                    id: histCol
                    x: 4
                    y: 4
                    width: parent.width - 8
                    Text { width: parent.width; text: modelData.subject; color: theme.text; font.pixelSize: 12; elide: Text.ElideRight }
                    Text { text: modelData.ref.slice(0, 12) + (modelData.meta ? " · " + modelData.meta : ""); color: theme.overlay0; font.pixelSize: 11 }
                }
                MouseArea { id: histArea; anchors.fill: parent; hoverEnabled: true; onClicked: files.call({ do: "show", ref: modelData.ref }) }
                Row {
                    anchors.right: parent.right
                    anchors.rightMargin: 6
                    anchors.verticalCenter: parent.verticalCenter
                    visible: histArea.containsMouse && files.f.historyKind === "stashes"
                    spacing: 6
                    Button { label: "apply"; onClicked: files.call({ do: "stash-apply", ref: modelData.ref }) }
                    Button { label: "pop"; onClicked: files.call({ do: "stash-pop", ref: modelData.ref }) }
                }
            }
        }
    }

    // The branch picker: a remote branch becomes a local one tracking it, as
    // the panel's does.
    Rectangle {
        visible: !!files.f.branchRepo
        anchors.top: head.bottom
        anchors.bottom: parent.bottom
        width: parent.width
        z: 5
        color: theme.mantle
        Text { id: brTitle; text: "switch to"; color: theme.overlay0; font.pixelSize: 11; font.bold: true }
        Text {
            anchors.right: parent.right
            text: "×"
            color: theme.overlay0
            font.pixelSize: 14
            MouseArea { anchors.fill: parent; anchors.margins: -4; onClicked: files.call({ do: "branches-close" }) }
        }
        ListView {
            id: brList
            anchors.top: brTitle.bottom
            anchors.topMargin: 6
            anchors.bottom: parent.bottom
            width: parent.width
            clip: true
            model: files.f.branches || []
            delegate: Rectangle {
                required property var modelData
                width: brList.width
                height: 26
                radius: 4
                color: bArea.containsMouse ? theme.surface0 : "transparent"
                Text {
                    x: 6
                    anchors.verticalCenter: parent.verticalCenter
                    text: (modelData.current ? "● " : "  ") + modelData.name
                    color: modelData.remote ? theme.subtext : theme.text
                    font.pixelSize: 12
                }
                MouseArea {
                    id: bArea
                    anchors.fill: parent
                    hoverEnabled: true
                    onClicked: if (!modelData.current) files.call({ do: "switch", repo: files.f.branchRepo, name: modelData.name, remote: modelData.remote })
                }
            }
        }
    }

    component Group: Column {
        id: group
        property string title
        property bool staged
        property string repo
        property var items: []
        visible: items.length > 0
        width: parent ? parent.width : 0
        Text { text: group.title + " · " + group.items.length; color: theme.overlay0; font.pixelSize: 11; font.bold: true; bottomPadding: 2 }
        Repeater {
            model: group.items
            delegate: Rectangle {
                required property var modelData
                width: group.width
                height: 24
                radius: 4
                color: changeArea.containsMouse ? theme.surface0 : "transparent"
                Text { x: 4; width: 14; anchors.verticalCenter: parent.verticalCenter; text: modelData.status; color: files.letterColor(modelData.status); font.pixelSize: 12; font.bold: true }
                Text {
                    x: 22
                    width: parent.width - 80
                    anchors.verticalCenter: parent.verticalCenter
                    text: modelData.path
                    color: theme.text
                    font.pixelSize: 12
                    elide: Text.ElideLeft
                }
                MouseArea {
                    id: changeArea
                    anchors.fill: parent
                    hoverEnabled: true
                    onClicked: files.call({ do: "diff", repo: group.repo, path: modelData.path, staged: group.staged })
                }
                Row {
                    anchors.right: parent.right
                    anchors.rightMargin: 4
                    anchors.verticalCenter: parent.verticalCenter
                    visible: changeArea.containsMouse
                    spacing: 8
                    Text {
                        text: group.staged ? "−" : "+"
                        color: theme.green
                        font.pixelSize: 14
                        MouseArea { anchors.fill: parent; anchors.margins: -4; onClicked: files.call({ do: group.staged ? "unstage" : "stage", repo: group.repo, path: modelData.path }) }
                    }
                    Text {
                        text: "↺"
                        color: theme.red
                        font.pixelSize: 13
                        MouseArea { anchors.fill: parent; anchors.margins: -4; onClicked: files.call({ do: "discard", repo: group.repo, path: modelData.path, staged: group.staged }) }
                    }
                }
            }
        }
    }

    component Button: Rectangle {
        id: btn
        property string label
        signal clicked()
        height: 26
        width: btnText.width + 16
        radius: 6
        color: btnArea.containsMouse ? theme.surface1 : theme.surface0
        Text { id: btnText; anchors.centerIn: parent; text: btn.label; color: theme.text; font.pixelSize: 12 }
        MouseArea { id: btnArea; anchors.fill: parent; hoverEnabled: true; onClicked: btn.clicked() }
    }

    // What an entry is, said when the pointer rests on it, as a desktop's
    // own tooltips say it: a small box just below and right of the pointer,
    // its path in full and what git says of it, put up after a moment's
    // rest and left where it was put while the pointer stays on the row.
    // The owner chose this over a box beside the panel, which pointed at
    // the row from over the panes and did not read as a tooltip. Drawn
    // here rather than with QtQuick.Controls' ToolTip, which the package
    // does not depend on.
    property var tipEntry: null
    property var tipPending: null
    property point tipAt: Qt.point(0, 0)
    // The pointer coming onto a row: the box waits for it to rest there
    // (moved), so it is put up where the pointer is, not where it was.
    function hover(d, item) {
        tipEntry = null
        tipPending = d
    }
    // The pointer moving on the row: the box comes once it rests.
    function moved(d, at) {
        if (tipEntry === d) return
        tipAt = at
        tipPending = d
        tipTimer.restart()
    }
    function unhover(d) {
        if (tipPending === d || tipEntry === d) { tipTimer.stop(); tipPending = null; tipEntry = null }
    }
    Timer {
        id: tipTimer
        interval: 550
        onTriggered: files.tipEntry = files.tipPending
    }
    function statusWord(l) {
        switch (l) {
        case "M": return "modified"
        case "A": return "added"
        case "D": return "deleted"
        case "R": return "renamed"
        case "?": return "untracked"
        case "U": case "!": return "conflict"
        }
        return ""
    }
    Rectangle {
        id: tipBox
        visible: !!files.tipEntry
        z: 100
        readonly property var e: files.tipEntry || ({})
        readonly property var repo: e.dir === true ? files.repoByName[e.rel] : undefined
        readonly property string path: e.rel || e.name || ""
        readonly property string said: {
            var parts = []
            var w = files.statusWord(e.status)
            if (w) parts.push(w)
            if (e.ignored === true) parts.push("ignored by git")
            if (repo) parts.push("⎇ " + (repo.branch || "detached") + (files.syncText(repo) ? " " + files.syncText(repo) : ""))
            return parts.join(" · ")
        }
        // Measured apart from the text, which elides at the box's width.
        TextMetrics { id: tipPathM; font.pixelSize: 11; text: tipBox.path }
        TextMetrics { id: tipSaidM; font.pixelSize: 11; text: tipBox.said }
        width: Math.min(files.width - 8, Math.max(tipPathM.advanceWidth, tipSaidM.advanceWidth) + 16)
        height: tipSaid.visible ? 40 : 24
        // Below and right of the pointer; above it, or to its left, where
        // there is no room.
        x: files.tipAt.x + 12 + width <= files.width - 4 ? files.tipAt.x + 12 : Math.max(4, files.width - width - 4)
        y: files.tipAt.y + 18 + height <= files.height - 4 ? files.tipAt.y + 18 : files.tipAt.y - height - 6
        radius: 5
        color: theme.crust
        border.width: 1
        border.color: theme.surface1
        Text {
            x: 8
            y: 5
            width: parent.width - 16
            text: tipBox.path
            color: theme.text
            font.pixelSize: 11
            elide: Text.ElideMiddle
        }
        Text {
            id: tipSaid
            visible: tipBox.said !== ""
            x: 8
            y: 21
            width: parent.width - 16
            text: tipBox.said
            color: tipBox.e.status ? files.letterColor(tipBox.e.status) : tipBox.repo ? theme.peach : theme.overlay0
            font.pixelSize: 11
            elide: Text.ElideRight
        }
    }
}
