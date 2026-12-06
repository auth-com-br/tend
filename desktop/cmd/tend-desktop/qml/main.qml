// The desktop window: the sidebar (spaces and agents), the tabs of the space
// shown, its panes laid out as the server lays them out, and a status line.
//
// Everything shown comes from Go as one state (Bridge.state, JSON), and
// every action goes back through Bridge.call: QML decides how things look,
// never what they are (docs/DESKTOP.md, "Go and QML").
import QtQuick
import QtQuick.Window
import Tend 1.0

Window {
    id: root
    visible: true
    width: 1280
    height: 800
    color: theme.base
    title: "tend — " + (st.machine ? st.machine + " · " : "") + (st.session || "")
    // The title bar is the window's own ([desktop] title_bar, decided in Go
    // before the window shows): its tabs sit on it, as a browser's do, and
    // it is moved, maximized and resized through the system
    // (startSystemMove, startSystemResize), so the desktop's snapping and
    // its rules for windows hold.
    readonly property bool ownBar: typeof ownTitleBar !== "undefined" && ownTitleBar
    readonly property bool maximized: visibility === Window.Maximized || visibility === Window.FullScreen
    flags: ownBar ? (Qt.Window | Qt.FramelessWindowHint) : Qt.Window
    function toggleMaximized() { if (maximized) showNormal(); else showMaximized() }
    // A screen's × goes on the side the desktop puts a window's close
    // button (core/buttons.go), as the window's own does.
    readonly property bool closeLeft: !!st.buttons && st.buttons.left.indexOf("close") >= 0

    // catppuccin mocha, tend's default theme's family, until the desktop
    // reads the theme from the settings (phase 2).
    // The theme the settings name, resolved in Go as the TUI resolves it
    // (ui.PaletteFor); catppuccin mocha's values until the first state.
    QtObject {
        id: theme
        readonly property var t: st.theme || ({})
        readonly property color base: t.base || "#1e1e2e"
        readonly property color mantle: t.mantle || "#181825"
        readonly property color crust: t.crust || "#11111b"
        readonly property color surface0: t.surface0 || "#313244"
        readonly property color surface1: t.surface1 || "#45475a"
        readonly property color overlay0: t.overlay0 || "#6c7086"
        readonly property color subtext: t.subtext || "#a6adc8"
        readonly property color text: t.text || "#cdd6f4"
        readonly property color accent: t.accent || "#89b4fa"
        readonly property color green: t.green || "#a6e3a1"
        readonly property color yellow: t.yellow || "#f9e2af"
        readonly property color red: t.red || "#f38ba8"
        readonly property color teal: t.teal || "#94e2d5"
        readonly property color peach: t.peach || "#fab387"

        // The TUI's state colours (internal/ui Theme.StateStyle): working
        // yellow, blocked red, idle green, done cyan, the rest faint.
        function stateColor(state, running) {
            if (running === false) return overlay0
            switch (state) {
            case "working": return yellow
            case "blocked": return red
            case "idle": return green
            case "done": return teal
            }
            return overlay0
        }
        function stateMark(state) {
            switch (state) {
            case "working": return "●"
            case "blocked": return "▲"
            case "idle": return "○"
            case "done": return "✓"
            case "asleep": return "◌"
            }
            return "·"
        }
    }

    property var st: ({})

    // Whether the window is the one in front: the pane in view is not
    // announced while it is, and the server learns from it when an agent
    // finished unseen.
    onActiveChanged: Bridge.call("window.focus", { focused: active })

    // Whether the desktop is light or dark, which a theme with auto_switch
    // follows: Qt knows, and tells as it changes.
    function reportAppearance() { Bridge.call("appearance", { light: Qt.styleHints.colorScheme === Qt.ColorScheme.Light }) }
    Connections {
        target: Qt.styleHints
        function onColorSchemeChanged() { root.reportAppearance() }
    }

    // ---- browser tabs ------------------------------------------------------
    //
    // A browser tab is this window's, not the session's — like a folded
    // group, it is what one person is looking at — and belongs to the space
    // it was opened in. Its page is Browser.qml, the only file importing
    // QtWebEngine, made when the first one opens, so the window has no
    // Chromium in it until then.

    property int activeBrowser: 0
    property int nextBrowser: 1
    property var browsers: ({})

    // The one browser profile every tab shares, made the first time a tab
    // asks: from a prototype where Qt has it (6.9+), else a plain profile
    // with the same storage name (6.8 has no prototype, and a Browser.qml
    // that named one failed to load whole there).
    property var browserProfile: null
    function sharedBrowserProfile() {
        if (browserProfile)
            return browserProfile
        var proto = Qt.createComponent("BrowserProfileNew.qml")
        if (proto.status === Component.Ready) {
            browserProfile = proto.createObject(root).instance()
        } else {
            var plain = Qt.createComponent("BrowserProfileOld.qml")
            if (plain.status === Component.Ready)
                browserProfile = plain.createObject(root)
        }
        return browserProfile
    }

    // sandboxBlocked is whether Ubuntu blocks the browser's sandbox and
    // it has not been allowed yet (core/sandbox.go): a tab opened then is
    // SandboxNotice.qml, which says why and offers to allow it, and no
    // QtWebEngine object is made at all — the profile neither, for
    // Chromium starts with the first one and crashes on such a system.
    function sandboxBlocked() { return !!(st.sandbox && st.sandbox.blocked) }

    function openBrowser(url) {
        var id = nextBrowser
        var page = sandboxBlocked() ? makeSandboxNotice(id, url) : makeBrowserPage(id, url)
        if (!page) return 0
        nextBrowser++
        browserModel.append({ key: "b" + id, bid: id, workspace: st.workspace, title: page.pageTitle || "New tab", icon: "" })
        showBrowser(id)
        return id
    }
    // makeBrowserPage makes tab id's page, at url, and keeps the tab's
    // title and icon with the page's.
    function makeBrowserPage(id, url) {
        var component = Qt.createComponent("Browser.qml")
        if (component.status !== Component.Ready) {
            // Say why: "install QtWebEngine" was all this said, and the
            // module was installed — Browser.qml used a type of a newer Qt.
            console.warn("Browser.qml: " + component.errorString())
            var why = component.errorString().indexOf("QtWebEngine") >= 0 && component.errorString().indexOf("not installed") >= 0
                ? "the browser needs Qt WebEngine for the Qt this window runs on (docs/DESKTOP.md)"
                : "the browser did not load: " + component.errorString().trim().split("\n")[0]
            Bridge.call("status", { text: why })
            return null
        }
        var page = component.createObject(browserLayer, { sharedProfile: sharedBrowserProfile() })
        page.anchors.fill = browserLayer
        if (url) page.go(url)
        browsers[id] = page
        page.pageTitleChanged.connect(function () { root.setBrowserTitle(id, page.pageTitle) })
        page.pageIconChanged.connect(function () {
            for (var i = 0; i < browserModel.count; i++)
                if (browserModel.get(i).bid === id) browserModel.setProperty(i, "icon", page.pageIcon)
        })
        return page
    }
    // makeSandboxNotice makes tab id's notice, keeping url for the page the
    // tab becomes once the sandbox is allowed; Cancel closes the tab, and
    // the palette keeps offering "Allow the browser".
    function makeSandboxNotice(id, url) {
        var component = Qt.createComponent("SandboxNotice.qml")
        if (component.status !== Component.Ready) {
            console.warn("SandboxNotice.qml: " + component.errorString())
            return null
        }
        var page = component.createObject(browserLayer, { url: url || "" })
        page.anchors.fill = browserLayer
        page.cancelled.connect(function () { root.closeBrowser(id) })
        browsers[id] = page
        return page
    }
    // sandboxSettled turns the notices into pages once the sandbox is
    // allowed: the tab the person was opening opens.
    function sandboxSettled() {
        if (sandboxBlocked()) return
        for (var k in browsers) {
            var old = browsers[k]
            if (!old.isNotice) continue
            var id = Number(k)
            var page = makeBrowserPage(id, old.url)
            if (!page) continue
            old.destroy()
            setBrowserTitle(id, page.pageTitle)
            page.visible = (id === activeBrowser)
        }
    }
    function showBrowser(id) {
        // The docked tab is shown beside, never in the main area as well.
        if (id !== 0 && id === dockedBrowser()) { focusSide(); return }
        activeBrowser = id
        for (var k in browsers) browsers[k].visible = (Number(k) === id) || Number(k) === dockedBrowser()
    }
    function closeBrowser(id) {
        if (id === dockedBrowser()) Bridge.call("split.undock", {})
        for (var i = 0; i < browserModel.count; i++)
            if (browserModel.get(i).bid === id) { browserModel.remove(i); break }
        if (browsers[id]) { browsers[id].destroy(); delete browsers[id] }
        if (activeBrowser === id) showBrowser(0)
    }
    function setBrowserTitle(id, title) {
        for (var i = 0; i < browserModel.count; i++)
            if (browserModel.get(i).bid === id) browserModel.setProperty(i, "title", title || "New tab")
    }
    ListModel { id: browserModel }

    // --- a tab docked beside the main area (core/split.go) -----------------
    //
    // A browser or file tab dragged onto an edge of the content is shown
    // there, the main area (terminals, or another tab) in the space left.
    // Which tab is docked where is the core's, per space; this moves the
    // docked tab's page or editor into the side and back.

    readonly property var split: st.split || null
    // ratio while the divider is dragged, sent when it is let go: a state
    // for every pixel would remake the window's state as often.
    property real dragRatio: -1
    readonly property real splitRatio: dragRatio >= 0 ? dragRatio : (split ? split.ratio : 0)
    readonly property bool splitAcross: !!split && (split.edge === "left" || split.edge === "right")
    readonly property int splitGap: 6
    readonly property real sideSpan: !split ? 0 : Math.round((splitAcross ? contentArea.width : contentArea.height) * splitRatio)
    // Where a docked terminal tab's panes go, from paneArea's corner.
    readonly property real sideOffX: sideBody.x + sideArea.x - paneArea.x
    readonly property real sideOffY: sideBody.y + sideArea.y - paneArea.y

    function dockedBrowser() { return split && split.kind === "browser" ? split.id : 0 }
    function dockedTab() { return split && split.kind === "tab" ? split.id : 0 }
    function dockedDoc() { return split && split.kind === "doc" ? split.id : 0 }

    // applySplit puts each browser page and editor where the split says.
    function applySplit() {
        var b = dockedBrowser()
        if (b !== 0 && !browsers[b]) {
            // Closed by an agent, or from another space's tab bar.
            Bridge.call("split.undock", {})
            return
        }
        if (b !== 0 && activeBrowser === b) activeBrowser = 0
        for (var k in browsers) {
            var page = browsers[k], docked = Number(k) === b
            var into = docked ? sideBody : browserLayer
            if (page.parent !== into) { page.parent = into; page.anchors.fill = into }
            page.visible = docked || Number(k) === activeBrowser
        }
        for (var i = 0; i < editorRepeater.count; i++) {
            var ed = editorRepeater.itemAt(i)
            if (!ed) continue
            var there = ed.eid === dockedDoc() ? sideBody : editorLayer
            if (ed.parent !== there) ed.parent = there
        }
    }
    function focusSide() {
        if (dockedTab() !== 0) {
            for (var i = 0; i < paneModel.count; i++)
                if (paneModel.get(i).side) { Bridge.call("focus", { pane: paneModel.get(i).pane }); return }
            return
        }
        var b = dockedBrowser()
        if (b !== 0 && browsers[b]) { browsers[b].forceActiveFocus(); return }
        var e = editorFor(dockedDoc())
        if (e) e.forceActiveFocus()
    }
    function sideTitle() {
        for (var t = 0; dockedTab() !== 0 && t < tabModel.count; t++)
            if (tabModel.get(t).tabId === dockedTab()) return tabModel.get(t).name
        var b = dockedBrowser()
        for (var i = 0; b !== 0 && i < browserModel.count; i++)
            if (browserModel.get(i).bid === b) return browserModel.get(i).title
        return st.sideDoc ? st.sideDoc.title : ""
    }

    // A tab being dragged from the tab bar ({kind, id}), and the edge of the
    // content it would be docked on if let go now ("" for none).
    property var dragTab: null
    property string dropEdge: ""
    // edgeAt is the edge nearest a point of the content, if it is within
    // 35% of the content's size from it: the middle docks nothing.
    function edgeAt(p) {
        var w = contentArea.width, h = contentArea.height
        if (p.x < 0 || p.y < 0 || p.x > w || p.y > h || w <= 0 || h <= 0) return ""
        var d = { left: p.x / w, right: 1 - p.x / w, top: p.y / h, bottom: 1 - p.y / h }
        var best = "", near = 0.35
        for (var e in d) if (d[e] <= near) { near = d[e]; best = e }
        return best
    }
    // tabDragMoved and tabDragEnded are what a browser or file tab's mouse
    // area calls while it is dragged: src is that area, x and y in it.
    function tabDragMoved(src, x, y) {
        dropEdge = edgeAt(src.mapToItem(contentArea, x, y))
    }
    function tabDragEnded(src, x, y) {
        var t = dragTab, edge = edgeAt(src.mapToItem(contentArea, x, y))
        dragTab = null
        dropEdge = ""
        if (!t) return
        if (edge !== "") {
            if (t.kind === "browser" && activeBrowser === t.id) showBrowser(0)
            Bridge.call("split.dock", { kind: t.kind, id: t.id, edge: edge })
            return
        }
        // Back onto the tab bar: the docked tab goes back to being a tab.
        var bar = src.mapToItem(tabBar, x, y)
        var docked = (t.kind === "browser" && t.id === dockedBrowser()) || (t.kind === "doc" && t.id === dockedDoc())
            || (t.kind === "tab" && t.id === dockedTab())
        if (docked && bar.x >= 0 && bar.y >= 0 && bar.x <= tabBar.width && bar.y <= tabBar.height)
            Bridge.call("split.undock", {})
    }

    // --- agents driving the browser tabs (browser.do) ---------------------
    //
    // A request comes from the server through core/browser.go as JSON
    // {id, op, params}; it is answered with Bridge.call("browser.reply").
    // Tab ops are done here; page ops go to the tab's Browser.qml, which
    // runs core/browseragent.js in the page.
    //
    // agentControl: whether agents may drive these tabs. On, the owner's
    // choice; the toolbar's 🤖 and the strip over a driven page turn it off
    // for as long as the window is open.
    property bool agentControl: true

    function agentReply(id, answer) {
        var out = { id: id }
        for (var k in answer) out[k] = answer[k]
        Bridge.call("browser.reply", out)
    }
    // agentTab is the tab a request is for: the one it names, else the one
    // in front, else the newest.
    function agentTab(params) {
        if (params && params.tab_id !== undefined && params.tab_id !== null)
            return Number(params.tab_id)
        if (activeBrowser !== 0) return activeBrowser
        var newest = 0
        for (var k in browsers) if (Number(k) > newest) newest = Number(k)
        return newest
    }
    function tabInfo(id) {
        var page = browsers[id]
        return { tab_id: id, title: page.pageTitle, url: page.url, active: id === activeBrowser, loading: page.loading }
    }
    function agentRequest(json) {
        var req
        try { req = JSON.parse(json) } catch (e) { return }
        var id = req.id, op = req.op, p = req.params || {}
        var done = function (answer) { root.agentReply(id, answer) }
        if (!agentControl) {
            done({ error: "the owner stopped agents from driving tend-desktop's browser (the 🤖 on its toolbar turns it back on)" })
            return
        }
        if (sandboxBlocked()) {
            // Every tab is a notice until it is allowed; one opened for the
            // agent shows the person what is in the way.
            if ((op === "open" || op === "navigate") && p.url) openBrowser(p.url)
            done({ error: "Ubuntu blocks tend-desktop's browser until the person allows it in the window (its tab, or the palette's \"Allow the browser\")" })
            return
        }
        if (op === "tabs") {
            var list = []
            for (var i = 0; i < browserModel.count; i++) list.push(tabInfo(browserModel.get(i).bid))
            done({ result: { tabs: list, note: list.length ? "" : "no browser tab is open: browser_open opens one" } })
            return
        }
        if (op === "open" || (op === "navigate" && !browsers[agentTab(p)])) {
            if (!p.url) { done({ error: "open needs a url" }); return }
            var nid = openBrowser(p.url)
            if (!nid) { done({ error: "the browser did not open (see the window's status line)" }); return }
            browsers[nid].whenLoaded(30000, function (ok) {
                var info = tabInfo(nid)
                if (!ok) info.note = "still loading after 30 s"
                done({ result: info })
            })
            return
        }
        var tid = agentTab(p)
        var page = browsers[tid]
        if (!page) { done({ error: p.tab_id !== undefined ? "no browser tab " + p.tab_id + " (browser_tabs lists them)" : "no browser tab is open: browser_open opens one" }); return }
        var afterLoad = function () {
            page.whenLoaded(30000, function (ok) {
                var info = tabInfo(tid)
                if (!ok) info.note = "still loading after 30 s"
                done({ result: info })
            })
        }
        switch (op) {
        case "navigate": page.go(p.url || ""); afterLoad(); return
        case "back": page.goBack(); afterLoad(); return
        case "forward": page.goForward(); afterLoad(); return
        case "reload": page.reload(); afterLoad(); return
        case "tab":
            if (p.action === "close") { closeBrowser(tid); done({ result: { closed: tid } }) }
            else { showBrowser(tid); done({ result: tabInfo(tid) }) }
            return
        case "eval": page.evalScript(p.script || "", done); return
        case "screenshot":
            // Only a tab on screen can be pictured: it is brought to the
            // front, and the picture taken once it has been drawn.
            showBrowser(tid)
            Qt.callLater(function () { page.screenshot(done) })
            return
        case "wait":
            var ms = Number(p.timeout_ms) > 0 ? Number(p.timeout_ms) : 15000
            if (!p.text && !p.selector) {
                page.whenLoaded(ms, function (ok) { done(ok ? { result: tabInfo(tid) } : { error: "still loading after " + Math.round(ms / 1000) + " s" }) })
            } else {
                page.waitFor({ text: p.text, selector: p.selector }, ms, done)
            }
            return
        default:
            // A click can start a page load: the answer waits for it, so the
            // agent's next snapshot is of the new page.
            page.agentRun(op, p, function (r) {
                if (r.error || (op !== "click" && op !== "type" && op !== "press")) { done(r); return }
                page.whenLoaded(15000, function () {
                    if (r.result && typeof r.result === "object") r.result.url = page.url
                    done(r)
                })
            })
        }
    }

    // What the session asks of its browsers (#74): open a page in a new
    // browser tab, send the one in front somewhere, pick elements on it.
    Connections {
        target: Bridge
        function onBrowserCommand(action, url, on) {
            if (action === "do") { root.agentRequest(url); return }
            var page = root.browsers[root.activeBrowser]
            if (action === "open" || (action === "navigate" && !page)) root.openBrowser(url)
            else if (action === "navigate") page.go(url)
            else if (action === "select") {
                if (!page && on) { root.openBrowser("about:blank"); page = root.browsers[root.activeBrowser] }
                if (page) page.setPicking(on)
            }
        }
    }
    readonly property real cw: Bridge.cellWidth
    readonly property real ch: Bridge.cellHeight

    // syncModel brings a ListModel to an array's order and contents,
    // keeping the rows that stay — so a list does not jump back to its top,
    // and a pane's terminal is not made again, each time the state changes.
    function syncModel(model, arr, keyOf, toRow) {
        var want = {}
        for (var i = 0; i < arr.length; i++) want[keyOf(arr[i])] = true
        for (var r = model.count - 1; r >= 0; r--)
            if (!want[model.get(r).key]) model.remove(r)
        for (var n = 0; n < arr.length; n++) {
            var row = toRow(arr[n])
            row.key = keyOf(arr[n])
            var at = -1
            for (var k = n; k < model.count; k++)
                if (model.get(k).key === row.key) { at = k; break }
            if (at < 0) model.insert(n, row)
            else {
                if (at !== n) model.move(at, n, 1)
                model.set(n, row)
            }
        }
    }

    function sidebarRow(r) {
        return {
            kind: r.kind || "", label: r.label || "", trailing: r.trailing || "",
            rstate: r.state || "", running: r.running === true, active: r.active === true,
            folded: r.folded === true, depth: r.depth || 0, group: r.group || "",
            pane: r.pane || 0, tab: r.tab || 0, workspace: r.workspace || 0,
            lines: JSON.stringify(r.lines || []),
            space: JSON.stringify(r.space || null), agentCard: JSON.stringify(r.agent || null)
        }
    }

    function applyState() {
        var s = JSON.parse(Bridge.state)
        st = s
        syncModel(spaceModel, s.spaces || [], function (r) { return r.kind + ":" + (r.workspace || 0) + ":" + (r.group || "") }, sidebarRow)
        syncModel(agentModel, s.agents || [], function (r) { return r.kind + ":" + (r.pane || 0) + ":" + (r.tab || 0) }, sidebarRow)
        syncModel(tabModel, s.tabs || [], function (t) { return "t" + t.id }, function (t) {
            return { tabId: t.id, name: t.name || "", active: t.active === true, tstate: t.state || "", tagent: t.agent || "" }
        })
        syncModel(paneModel, s.panes || [], function (p) { return "p" + p.pane }, function (p) {
            return { pane: p.pane, cx: p.x, cy: p.y, cols: p.cols, rows: p.rows, side: p.side === true,
                          title: p.title || "", agent: p.agent || "", pstate: p.state || "", focused: p.focused === true,
                     scroll: p.scroll || 0, history: p.history || 0,
                     chat: p.chat === true, chatAble: p.chatAble === true, acp: p.acp === true,
                     // A list in a ListModel's role becomes a model of its
                     // own; the images go as text, read by the delegate.
                     images: JSON.stringify(p.images || []) }
        })
    }

    Connections {
        target: Bridge
        function onStateChanged() { root.applyState() }
    }
    Component.onCompleted: {
        reportAppearance()
        applyState()
        if (Bridge.startUrl !== "") openBrowser(Bridge.startUrl)
    }

    ListModel { id: spaceModel }
    ListModel { id: agentModel }
    ListModel { id: tabModel }
    ListModel { id: paneModel }

    // ---- sidebar ---------------------------------------------------------

    Sidebar {
        id: sidebar
        visible: !st.pinned
        width: st.pinned ? 0 : Math.max(wanted, minWidth)
        anchors.top: parent.top
        anchors.bottom: statusBar.top
        // [ui] sidebar_side = "right", as the TUI puts it: the sidebar at
        // the window's right edge, the dock inside it.
        anchors.left: st.sidebarRight ? undefined : parent.left
        anchors.right: st.sidebarRight ? parent.right : undefined
    }

    // A space's colour, from its name: the same space is the same colour
    // on every start.
    readonly property var tints: [theme.accent, theme.green, theme.peach, theme.teal, theme.yellow, theme.red]
    function tintOf(name) {
        var h = 0
        for (var i = 0; i < name.length; i++) h = (h * 31 + name.charCodeAt(i)) >>> 0
        return tints[h % tints.length]
    }
    // A person's name or number inside a sentence, while names are hidden
    // for a recording: dots, since a sentence cannot be blurred in part
    // (panels/PrivateText.qml blurs the ones drawn on their own).
    function priv(s) { return st.privacy === true && s ? "•••••" : (s || "") }
    // An agent's colour, by which agent it is.
    function agentTint(kind) {
        switch (kind) {
        case "claude": return theme.peach
        case "codex": return theme.green
        case "gemini": return theme.accent
        case "agy": return theme.teal
        case "cursor": return theme.text
        case "copilot": return theme.text
        }
        return tintOf(kind || "")
    }

    // ---- tabs ------------------------------------------------------------

    Rectangle {
        id: tabBar
        anchors.left: st.sidebarRight ? parent.left : sidebar.right
        // Its own title bar spans to the window's corner, where its buttons
        // are; the dock starts under it. With the sidebar on the right it
        // ends at the sidebar.
        anchors.right: st.sidebarRight ? sidebar.left : (root.ownBar ? parent.right : dockSide.left)
        anchors.top: parent.top
        height: 38
        color: theme.mantle

        // Behind the tabs: what is left of the bar moves the window, and a
        // double click maximizes it. Behind, so a tab's own press — to
        // show it, or drag it out into a window — is the tab's.
        MoveArea { anchors.fill: parent; z: -1; enabled: root.ownBar }

        Row {
            anchors.left: parent.left
            anchors.leftMargin: 6
            anchors.verticalCenter: parent.verticalCenter
            spacing: 4
            Repeater {
                model: tabModel
                delegate: Rectangle {
                    id: tabEntry
                    required property int tabId
                    required property string name
                    required property bool active
                    required property string tstate
                    required property string tagent
                    height: 30
                    width: tabRow.width + 24
                    radius: 5
                    readonly property bool docked: root.dockedTab() === tabId
                    color: active && root.activeBrowser === 0 && !st.doc ? theme.surface0 : (tabHover.containsMouse ? Qt.rgba(1, 1, 1, 0.05) : "transparent")
                    border.color: theme.accent
                    border.width: docked ? 1 : 0
                    Row {
                        id: tabRow
                        anchors.centerIn: parent
                        spacing: 6
                        // The agent the tab runs, by its mark, as the
                        // agents list draws it.
                        Item {
                            width: 14
                            height: 14
                            anchors.verticalCenter: parent.verticalCenter
                            AgentIcon {
                                id: tabMark
                                anchors.fill: parent
                                kind: tabEntry.tagent
                                colour: root.agentTint(tabEntry.tagent)
                            }
                            // A shell, or an agent with no mark of its own.
                            TermIcon {
                                anchors.fill: parent
                                visible: !tabMark.has
                                letter: tabEntry.tagent
                                tint: tabEntry.tagent !== "" ? root.agentTint(tabEntry.tagent) : (tabEntry.active ? theme.text : theme.subtext)
                            }
                        }
                        Text {
                            text: tabEntry.name
                            color: tabEntry.active ? theme.text : theme.subtext
                            font.pixelSize: 14
                            anchors.verticalCenter: parent.verticalCenter
                        }
                        // How its agent is, after the name: the icon before
                        // it says which agent, this says how it is doing.
                        Text {
                            visible: tabEntry.tstate !== ""
                            text: theme.stateMark(tabEntry.tstate)
                            color: theme.stateColor(tabEntry.tstate, true)
                            font.pixelSize: 11
                            anchors.verticalCenter: parent.verticalCenter
                        }
                        Text {
                            text: "×"
                            visible: tabHover.containsMouse || tabEntry.active
                            color: closeArea.containsMouse ? theme.red : theme.overlay0
                            font.pixelSize: 13
                            anchors.verticalCenter: parent.verticalCenter
                            MouseArea {
                                id: closeArea
                                anchors.fill: parent
                                anchors.margins: -4
                                hoverEnabled: true
                                z: 1
                                onClicked: Bridge.call("tab.close", { tab: tabEntry.tabId })
                            }
                        }
                    }
                    // Under the row, not over it: on top it took the click
                    // meant for the x, and the tab was shown, never closed.
                    MouseArea {
                        id: tabHover
                        z: -1
                        anchors.fill: parent
                        hoverEnabled: true
                        // A tab dragged out of the window opens in a window
                        // of its own, as a browser's tab does.
                        // Kept through the drag: the window-moving drag
                        // handler behind the tab bar took it over, and the
                        // whole window moved instead of the tab.
                        preventStealing: true
                        // Out of the window: a window of its own. Within it,
                        // onto an edge of the content: docked there, beside
                        // the tab shown (core/split.go).
                        property bool dragged: false
                        property bool moved: false
                        property point from
                        onPressed: (mouse) => { dragged = false; moved = false; from = Qt.point(mouse.x, mouse.y) }
                        onPositionChanged: (mouse) => {
                            if (!pressed || mouse.buttons !== Qt.LeftButton) return
                            var p = mapToItem(root.contentItem, mouse.x, mouse.y)
                            dragged = p.x < 0 || p.y < 0 || p.x > root.width || p.y > root.height
                            if (!moved && !st.pinned && Math.abs(mouse.x - from.x) + Math.abs(mouse.y - from.y) > 8) {
                                moved = true
                                root.dragTab = { kind: "tab", id: tabEntry.tabId }
                            }
                            if (moved) root.tabDragMoved(tabHover, mouse.x, mouse.y)
                        }
                        onReleased: (mouse) => {
                            if (dragged && !st.pinned) {
                                root.dragTab = null
                                root.dropEdge = ""
                                Bridge.call("tab.window", { tab: tabEntry.tabId })
                            } else if (moved) root.tabDragEnded(tabHover, mouse.x, mouse.y)
                            dragged = false
                        }
                        acceptedButtons: Qt.LeftButton | Qt.MiddleButton | Qt.RightButton
                        onClicked: (mouse) => {
                            if (mouse.button === Qt.RightButton) {
                                var p = mapToItem(root.contentItem, mouse.x, mouse.y)
                                Bridge.call("menu.open", { kind: "tab", tab: tabEntry.tabId, x: Math.round(p.x), y: Math.round(p.y) })
                            } else if (mouse.button === Qt.MiddleButton) Bridge.call("tab.close", { tab: tabEntry.tabId })
                            else if (tabHover.moved) return
                            else if (tabEntry.docked) root.focusSide()
                            else { root.showBrowser(0); Bridge.call("doc.show", { index: 0 }); Bridge.call("tab", { tab: tabEntry.tabId }) }
                        }
                    }
                }
            }
            // Document tabs: a file or a diff opened from the files tab.
            Repeater {
                model: st.docs || []
                delegate: Rectangle {
                    id: dtab
                    required property var modelData
                    readonly property bool shown: !!st.doc && st.doc.id === modelData.id
                    height: 30
                    width: Math.min(220, dtRow.width + 24)
                    radius: 5
                    readonly property bool docked: root.dockedDoc() === modelData.id
                    color: shown ? theme.surface0 : (dtHover.containsMouse ? Qt.rgba(1, 1, 1, 0.05) : "transparent")
                    border.color: theme.accent
                    border.width: docked ? 1 : 0
                    MouseArea {
                        id: dtHover
                        z: -1
                        anchors.fill: parent
                        hoverEnabled: true
                        acceptedButtons: Qt.LeftButton | Qt.MiddleButton
                        // Dragged onto an edge of the content, the tab is
                        // docked there (core/split.go).
                        // Kept through the drag: the window-moving drag
                        // handler behind the tab bar took it over, and the
                        // tab was never let go over the content.
                        preventStealing: true
                        property point from
                        property bool dragged: false
                        onPressed: (mouse) => { from = Qt.point(mouse.x, mouse.y); dragged = false }
                        onPositionChanged: (mouse) => {
                            if (!pressed || mouse.buttons !== Qt.LeftButton) return
                            if (!dragged && Math.abs(mouse.x - from.x) + Math.abs(mouse.y - from.y) > 8) {
                                dragged = true
                                root.dragTab = { kind: "doc", id: dtab.modelData.id }
                            }
                            if (dragged) root.tabDragMoved(dtHover, mouse.x, mouse.y)
                        }
                        onReleased: (mouse) => { if (dragged) root.tabDragEnded(dtHover, mouse.x, mouse.y) }
                        onClicked: (mouse) => {
                            if (dragged) return
                            if (mouse.button === Qt.MiddleButton) root.closeDoc(dtab.modelData.id)
                            else if (dtab.docked) root.focusSide()
                            else { root.showBrowser(0); Bridge.call("doc.show", { index: dtab.modelData.id }) }
                        }
                    }
                    Row {
                        id: dtRow
                        anchors.centerIn: parent
                        spacing: 6
                        // The file's kind, the icon the files tab draws;
                        // a diff is the file it changes.
                        FileIcon {
                            name: dtab.modelData.title.replace(/ \(staged\)$/, "")
                            width: 18
                            height: 18
                            anchors.verticalCenter: parent.verticalCenter
                        }
                        Text {
                            id: dtTitle
                            text: dtab.modelData.title
                            // Measured apart: a Text's own implicitWidth
                            // moves with its width when it elides — a loop.
                            TextMetrics { id: dtTitleM; font: dtTitle.font; text: dtTitle.text }
                            width: Math.min(dtTitleM.advanceWidth + 2, 170)
                            elide: Text.ElideMiddle
                            color: dtab.shown ? theme.text : theme.subtext
                            font.pixelSize: 14
                            anchors.verticalCenter: parent.verticalCenter
                        }
                        // A dot while an editor's changes are not saved,
                        // the × over it on hover, as editors show it.
                        Text {
                            text: dtab.modelData.dirty && !dtClose.containsMouse ? "●" : "×"
                            color: dtClose.containsMouse ? theme.red : (dtab.modelData.dirty ? theme.yellow : theme.overlay0)
                            font.pixelSize: dtab.modelData.dirty && !dtClose.containsMouse ? 10 : 13
                            anchors.verticalCenter: parent.verticalCenter
                            MouseArea { id: dtClose; anchors.fill: parent; anchors.margins: -4; hoverEnabled: true; onClicked: root.closeDoc(dtab.modelData.id) }
                        }
                    }
                }
            }
            Repeater {
                model: browserModel
                delegate: Rectangle {
                    id: btab
                    required property int bid
                    required property int workspace
                    required property string title
                    required property string icon
                    visible: workspace === st.workspace
                    height: 30
                    width: visible ? Math.min(220, btRow.width + 24) : 0
                    radius: 5
                    readonly property bool docked: root.dockedBrowser() === bid
                    color: root.activeBrowser === bid ? theme.surface0 : (btHover.containsMouse ? Qt.rgba(1, 1, 1, 0.05) : "transparent")
                    border.color: theme.accent
                    border.width: docked ? 1 : 0
                    MouseArea {
                        id: btHover
                        z: -1
                        anchors.fill: parent
                        hoverEnabled: true
                        acceptedButtons: Qt.LeftButton | Qt.MiddleButton
                        // Dragged onto an edge of the content, the tab is
                        // docked there: the browser beside the terminals.
                        // Kept through the drag: the window-moving drag
                        // handler behind the tab bar took it over, and the
                        // tab was never let go over the content.
                        preventStealing: true
                        property point from
                        property bool dragged: false
                        onPressed: (mouse) => { from = Qt.point(mouse.x, mouse.y); dragged = false }
                        onPositionChanged: (mouse) => {
                            if (!pressed || mouse.buttons !== Qt.LeftButton) return
                            if (!dragged && Math.abs(mouse.x - from.x) + Math.abs(mouse.y - from.y) > 8) {
                                dragged = true
                                root.dragTab = { kind: "browser", id: btab.bid }
                            }
                            if (dragged) root.tabDragMoved(btHover, mouse.x, mouse.y)
                        }
                        onReleased: (mouse) => { if (dragged) root.tabDragEnded(btHover, mouse.x, mouse.y) }
                        onClicked: (mouse) => {
                            if (dragged) return
                            if (mouse.button === Qt.MiddleButton) root.closeBrowser(btab.bid)
                            else if (btab.docked) root.focusSide()
                            else { Bridge.call("doc.show", { index: 0 }); root.showBrowser(btab.bid) }
                        }
                    }
                    Row {
                        id: btRow
                        anchors.centerIn: parent
                        spacing: 6
                        // The site's icon, or a globe until it has one.
                        Item {
                            width: 14
                            height: 14
                            anchors.verticalCenter: parent.verticalCenter
                            Image {
                                id: favicon
                                anchors.fill: parent
                                source: btab.icon
                                sourceSize.width: 28
                                sourceSize.height: 28
                                smooth: true
                                visible: status === Image.Ready
                            }
                            GlobeIcon { anchors.fill: parent; visible: favicon.status !== Image.Ready }
                        }
                        Text {
                            id: btTitle
                            text: btab.title
                            TextMetrics { id: btTitleM; font: btTitle.font; text: btTitle.text }
                            width: Math.min(btTitleM.advanceWidth + 2, 160)
                            elide: Text.ElideRight
                            color: root.activeBrowser === btab.bid ? theme.text : theme.subtext
                            font.pixelSize: 14
                            anchors.verticalCenter: parent.verticalCenter
                        }
                        Text {
                            text: "×"
                            color: btClose.containsMouse ? theme.red : theme.overlay0
                            font.pixelSize: 13
                            anchors.verticalCenter: parent.verticalCenter
                            MouseArea {
                                id: btClose
                                anchors.fill: parent
                                anchors.margins: -4
                                hoverEnabled: true
                                onClicked: root.closeBrowser(btab.bid)
                            }
                        }
                    }
                }
            }
            ToolButton {
                id: newTabButton
                visible: !st.pinned
                text: "+"
                tip: "new tab"
                onClicked: newMenu.open = !newMenu.open
            }
        }

        Row {
            anchors.right: windowButtons.visible ? windowButtons.left : parent.right
            anchors.rightMargin: 8
            anchors.verticalCenter: parent.verticalCenter
            spacing: 2
            ToolButton { text: "◫"; tip: "split side by side"; onClicked: Bridge.call("pane.split", { direction: "columns" }) }
            ToolButton { text: "⊟"; tip: "split one over the other"; onClicked: Bridge.call("pane.split", { direction: "rows" }) }
            // No "close pane" here: next to the window's own buttons it read
            // as closing the window, and a tab has its own ×; a pane closes
            // from its menu or with Ctrl+Shift+W.
        }

        // The window's own buttons on the right, when the desktop puts
        // them there; on the left they are the sidebar's (Sidebar.qml).
        Row {
            id: windowButtons
            visible: root.ownBar && (st.buttons ? st.buttons.right.length > 0 : true)
            anchors.right: parent.right
            anchors.top: parent.top
            height: parent.height
            Rectangle { width: 1; height: 18; anchors.verticalCenter: parent.verticalCenter; color: theme.surface1 }
            Item { width: 6; height: 1 }
            WindowButtons { buttons: st.buttons ? st.buttons.right : ["minimize", "maximize", "close"] }
        }
    }

    // What moves the window: dragged, the system moves it; double-clicked,
    // it is maximized or restored. A drag handler, not a press: the system
    // takes the pointer once a move starts, and a double click would never
    // arrive.
    component MoveArea: Item {
        DragHandler {
            target: null
            enabled: parent.enabled
            onActiveChanged: if (active) root.startSystemMove()
        }
        TapHandler {
            enabled: parent.enabled
            onDoubleTapped: root.toggleMaximized()
        }
    }


    component Divider: MouseArea {
        id: div
        property string side: "right"
        property int pane: 0
        property real start: 0
        property int applied: 0
        z: 5
        hoverEnabled: true
        cursorShape: side === "right" ? Qt.SplitHCursor : Qt.SplitVCursor
        preventStealing: true
        onPressed: (mouse) => {
            var p = mapToItem(root.contentItem, mouse.x, mouse.y)
            start = side === "right" ? p.x : p.y
            applied = 0
        }
        onPositionChanged: (mouse) => {
            if (!pressed) return
            var p = mapToItem(root.contentItem, mouse.x, mouse.y)
            var moved = (side === "right" ? p.x : p.y) - start
            var cells = Math.round(moved / (side === "right" ? root.cw : root.ch))
            if (cells !== applied) {
                Bridge.call("pane.adjust", { pane: pane, side: side, cells: cells - applied })
                applied = cells
            }
        }
        Rectangle {
            anchors.centerIn: parent
            width: div.side === "right" ? 2 : parent.width
            height: div.side === "right" ? parent.height : 2
            color: theme.accent
            opacity: div.containsMouse || div.pressed ? 0.8 : 0
        }
    }

    component ToolButton: Rectangle {
        id: tb
        property alias text: tbLabel.text
        property string tip: ""
        signal clicked()
        width: 28
        height: 26
        radius: 5
        color: tbArea.containsMouse ? theme.surface0 : "transparent"
        Text {
            id: tbLabel
            anchors.centerIn: parent
            color: tbArea.containsMouse ? theme.text : theme.subtext
            font.pixelSize: 14
        }
        MouseArea {
            id: tbArea
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            onClicked: tb.clicked()
        }
    }

    // ---- panes -----------------------------------------------------------

    // The content: the main area, and the docked tab's side when there is
    // one (root.split).
    Item {
        id: contentArea
        anchors.left: st.sidebarRight ? parent.left : sidebar.right
        anchors.right: dockSide.left
        anchors.top: tabBar.bottom
        anchors.bottom: statusBar.top
        anchors.margins: 4
    }

    // Always shown: a docked terminal tab's panes are drawn from here too,
    // in the side (root.sideOffX/Y), whatever the main area shows; the main
    // area's own panes hide behind a browser tab.
    Item {
        id: paneArea
        // The content less the side: the terminals are laid out in what is
        // left, as when the window is made smaller.
        anchors.fill: contentArea
        anchors.leftMargin: root.split && root.split.edge === "left" ? root.sideSpan + root.splitGap : 0
        anchors.rightMargin: root.split && root.split.edge === "right" ? root.sideSpan + root.splitGap : 0
        anchors.topMargin: root.split && root.split.edge === "top" ? root.sideSpan + root.splitGap : 0
        anchors.bottomMargin: root.split && root.split.edge === "bottom" ? root.sideSpan + root.splitGap : 0

        // The area in cells, which the server lays the tab out in. Sent
        // once the size settles, not for every pixel of a drag.
        function reportArea() { areaTimer.restart() }
        onWidthChanged: reportArea()
        onHeightChanged: reportArea()
        Timer {
            id: areaTimer
            interval: 30
            onTriggered: Bridge.call("area", {
                cols: Math.max(1, Math.floor(paneArea.width / root.cw)),
                rows: Math.max(1, Math.floor(paneArea.height / root.ch))
            })
        }

        // The welcome screen, as Orca's: what to start with when nothing is
        // open — no space, or a space with no tab — and the keys for it.
        // The project buttons are the sidebar's "add project" menu's
        // (core/addproject.go), not offered on a window on another machine.
        Column {
            id: welcome
            visible: paneModel.count === 0 && root.activeBrowser === 0 && !st.doc && !st.panel
            anchors.centerIn: parent
            spacing: 14
            Rectangle {
                anchors.horizontalCenter: parent.horizontalCenter
                width: 72
                height: 72
                radius: 18
                color: theme.accent
                Text {
                    anchors.centerIn: parent
                    text: "t"
                    color: theme.base
                    font.pixelSize: 40
                    font.bold: true
                }
            }
            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                text: "tend"
                color: theme.text
                font.pixelSize: 32
                font.bold: true
            }
            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                text: st.workspace ? "This space has no tabs yet." : "Open a project or start a space to begin."
                color: theme.subtext
                font.pixelSize: 14
            }
            Item { width: 1; height: 4 }
            Row {
                anchors.horizontalCenter: parent.horizontalCenter
                spacing: 10
                DialogButton {
                    visible: !!st.workspace
                    primary: true
                    label: "New tab"
                    onClicked: Bridge.call("tab.new", {})
                }
                DialogButton {
                    visible: !st.workspace
                    primary: !!st.machine
                    label: "New space"
                    onClicked: Bridge.call("workspace.new", {})
                }
                DialogButton {
                    visible: !st.machine
                    primary: !st.workspace
                    label: "Open folder…"
                    onClicked: Bridge.call("project", { do: "open" })
                }
                DialogButton {
                    visible: !st.machine
                    label: "Clone from URL…"
                    onClicked: Bridge.call("project", { do: "clone" })
                }
                DialogButton {
                    visible: !st.machine
                    label: "New project…"
                    onClicked: Bridge.call("project", { do: "new" })
                }
            }
            Item { width: 1; height: 10 }
            Column {
                anchors.horizontalCenter: parent.horizontalCenter
                spacing: 10
                Repeater {
                    model: [
                        { what: "New space", keys: ["Ctrl", "Shift", "N"] },
                        { what: "New tab", keys: ["Ctrl", "Shift", "T"] },
                        { what: "Command palette", keys: ["Ctrl", "Shift", "P"] },
                        { what: "Files", keys: ["Ctrl", "Shift", "B"] }
                    ]
                    delegate: Item {
                        required property var modelData
                        width: 340
                        height: 24
                        Text {
                            anchors.left: parent.left
                            anchors.verticalCenter: parent.verticalCenter
                            text: modelData.what
                            color: theme.subtext
                            font.pixelSize: 13
                        }
                        Row {
                            anchors.right: parent.right
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: 4
                            Repeater {
                                model: modelData.keys
                                delegate: Row {
                                    required property string modelData
                                    required property int index
                                    spacing: 4
                                    Text {
                                        visible: index > 0
                                        text: "+"
                                        color: theme.overlay0
                                        font.pixelSize: 11
                                        anchors.verticalCenter: parent.verticalCenter
                                    }
                                    Rectangle {
                                        width: Math.max(24, keyText.implicitWidth + 12)
                                        height: 22
                                        radius: 4
                                        color: theme.surface0
                                        border.color: theme.surface1
                                        Text {
                                            id: keyText
                                            anchors.centerIn: parent
                                            text: modelData
                                            color: theme.text
                                            font.pixelSize: 11
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }

        Repeater {
            model: paneModel
            delegate: Rectangle {
                id: box
                required property int pane
                required property bool side
                required property int cx
                required property int cy
                required property int cols
                required property int rows
                required property bool focused
                required property int scroll
                required property int history
                required property string images
                required property bool chat
                required property bool chatAble
                // A chat pane (`tend acp`): its terminal is only the
                // helper's log.
                required property bool acp
                required property string pstate
                // The server's rectangles tile the area exactly; each pane
                // keeps a pixel of it as its edge, which shows the focus.
                // A docked tab's pane is laid out in the side's area.
                x: (box.side ? root.sideOffX : 0) + box.cx * root.cw
                y: (box.side ? root.sideOffY : 0) + box.cy * root.ch
                visible: box.side || root.activeBrowser === 0
                width: box.cols * root.cw
                height: box.rows * root.ch
                color: theme.base
                border.width: 1
                border.color: box.focused && paneModel.count > 1 ? theme.accent : theme.surface0
                radius: 3

                Terminal {
                    id: term
                    anchors.fill: parent
                    anchors.margins: 3
                    pane: box.pane
                    onActivated: Bridge.call("focus", { pane: box.pane })
                }
                // The images the pane's program drew (core/graphics.go), over
                // its cells: placed by cell, sized by the cells asked for or
                // by the image's own pixels.
                Item {
                    anchors.fill: term
                    clip: true
                    Repeater {
                        model: JSON.parse(box.images || "[]")
                        delegate: Image {
                            required property var modelData
                            x: modelData.col * root.cw
                            y: modelData.row * root.ch
                            width: modelData.cols > 0 ? modelData.cols * root.cw
                                 : (modelData.rows > 0 && modelData.h > 0 ? modelData.rows * root.ch * modelData.w / modelData.h : modelData.w)
                            height: modelData.rows > 0 ? modelData.rows * root.ch
                                  : (modelData.cols > 0 && modelData.w > 0 ? modelData.cols * root.cw * modelData.h / modelData.w : modelData.h)
                            z: modelData.z || 0
                            source: modelData.src
                            asynchronous: true
                            cache: false
                            smooth: true
                        }
                    }
                }
                // [ui] dim_unfocused: the panes not in focus faint, as the
                // TUI draws them, so the one typed into stands out. A veil
                // of the background over the pane, which lets the mouse
                // through.
                Rectangle {
                    anchors.fill: term
                    visible: !!st.dimUnfocused && !box.focused && paneModel.count > 1
                    color: theme.base
                    opacity: 0.45
                }
                // The borders shared with a neighbour are dividers: dragged,
                // they move by whole cells through pane.adjust, as in the TUI.
                // An outside border has nothing beyond it to take space from.
                Divider {
                    visible: box.cx + box.cols < (box.side ? st.sideCols : st.areaCols)
                    side: "right"
                    pane: box.pane
                    anchors.right: parent.right
                    anchors.rightMargin: -4
                    anchors.top: parent.top
                    anchors.bottom: parent.bottom
                    width: 8
                }
                Divider {
                    visible: box.cy + box.rows < (box.side ? st.sideRows : st.areaRows)
                    side: "down"
                    pane: box.pane
                    anchors.bottom: parent.bottom
                    anchors.bottomMargin: -4
                    anchors.left: parent.left
                    anchors.right: parent.right
                    height: 8
                }
                // Files dropped on a pane are typed into it as their paths,
                // quoted where they need it, as a terminal does: an agent
                // takes a file by its path, Claude Code an image too. Text
                // dropped is pasted.
                DropArea {
                    anchors.fill: parent
                    onEntered: (drag) => drag.accept(Qt.CopyAction)
                    onDropped: (drop) => {
                        var text = ""
                        if (drop.hasUrls) {
                            text = drop.urls.map(function (u) {
                                var p = decodeURIComponent(String(u).replace(/^file:\/\//, ""))
                                return /[^A-Za-z0-9_\/.,:@%+=-]/.test(p) ? "'" + p.replace(/'/g, "'\\''") + "'" : p
                            }).join(" ") + " "
                        } else if (drop.hasText) {
                            text = drop.text
                        }
                        if (text !== "") Bridge.call("pane.paste", { pane: box.pane, text: text })
                        Bridge.call("focus", { pane: box.pane })
                        drop.accept(Qt.CopyAction)
                    }
                    Rectangle {
                        anchors.fill: parent
                        visible: parent.containsDrag
                        color: Qt.rgba(0.5, 0.7, 1, 0.12)
                        border.color: theme.accent
                        border.width: 2
                        radius: 3
                    }
                }
                // The pane as its agent's chat (ChatView.qml, core/chat.go),
                // over its terminal, which stays where the agent runs.
                ChatView {
                    id: chatView
                    anchors.fill: term
                    visible: box.chat
                    pane: box.pane
                    pstate: box.pstate
                    conv: st.chats ? st.chats[String(box.pane)] || null : null
                    onShowTerminal: {
                        Bridge.call("chat.toggle", { pane: box.pane, on: false })
                        Bridge.call("focus", { pane: box.pane })
                    }
                    onVisibleChanged: if (visible) focusInput()
                }
                // Chat or terminal, for a pane whose agent's conversation
                // can be read.
                Row {
                    visible: box.chatAble || box.chat
                    anchors.top: parent.top
                    anchors.right: parent.right
                    anchors.topMargin: 6
                    anchors.rightMargin: 14
                    z: 5
                    Repeater {
                        model: [{ label: "Chat", on: true }, { label: box.acp ? "Log" : "Terminal", on: false }]
                        delegate: Rectangle {
                            required property var modelData
                            readonly property bool chosen: box.chat === modelData.on
                            width: segLabel.implicitWidth + 16
                            height: 20
                            radius: 4
                            color: chosen ? theme.surface1 : (segMouse.containsMouse ? theme.surface0 : theme.mantle)
                            border.color: theme.surface1
                            Text {
                                id: segLabel
                                anchors.centerIn: parent
                                text: modelData.label
                                color: chosen ? theme.text : theme.subtext
                                font.pixelSize: 11
                            }
                            MouseArea {
                                id: segMouse
                                anchors.fill: parent
                                hoverEnabled: true
                                cursorShape: Qt.PointingHandCursor
                                onClicked: {
                                    Bridge.call("chat.toggle", { pane: box.pane, on: modelData.on })
                                    if (!modelData.on) Bridge.call("focus", { pane: box.pane })
                                }
                            }
                        }
                    }
                }
                // Looking back through the history: how far, of how much. Typing
                // returns to the present.
                Rectangle {
                    visible: box.scroll > 0
                    anchors.top: parent.top
                    anchors.right: parent.right
                    anchors.margins: 6
                    width: scrollLabel.width + 16
                    height: 20
                    radius: 4
                    color: theme.surface1
                    Text {
                        id: scrollLabel
                        anchors.centerIn: parent
                        text: "↑ " + box.scroll + " / " + box.history
                        color: theme.text
                        font.pixelSize: 11
                    }
                }
                // The find bar (Ctrl+Shift+F, core/find.go): Enter looks
                // further up, toward older text, Shift+Enter back down, Esc
                // closes it and gives the pane the keyboard again.
                Rectangle {
                    id: findBar
                    readonly property var f: st.find && st.find.pane === box.pane ? st.find : null
                    visible: f !== null
                    anchors.top: parent.top
                    anchors.right: parent.right
                    anchors.margins: 6
                    width: Math.min(parent.width - 12, 380)
                    height: 30
                    radius: 6
                    color: theme.surface0
                    border.color: findBar.f && findBar.f.message === "not found" ? theme.red : theme.surface1
                    z: 5
                    onVisibleChanged: if (visible) { findInput.text = (f && f.query) || ""; findInput.forceActiveFocus(); findInput.selectAll() }
                    function close() { Bridge.call("find.close", {}); term.forceActiveFocus() }
                    function go(newer) { if (findInput.text !== "") Bridge.call("find", { text: findInput.text, kind: newer ? "newer" : "older" }) }
                    Text {
                        id: findGlyph
                        x: 9
                        anchors.verticalCenter: parent.verticalCenter
                        text: "⌕"
                        color: theme.subtext
                        font.pixelSize: 14
                    }
                    TextInput {
                        id: findInput
                        anchors.left: findGlyph.right
                        anchors.leftMargin: 6
                        anchors.right: findCount.left
                        anchors.rightMargin: 6
                        anchors.verticalCenter: parent.verticalCenter
                        color: theme.text
                        selectionColor: theme.accent
                        selectedTextColor: theme.base
                        font.pixelSize: 13
                        clip: true
                        Text {
                            visible: findInput.text === ""
                            text: "find in this pane"
                            color: theme.overlay0
                            font.pixelSize: 13
                        }
                        Keys.onPressed: (ev) => {
                            if (ev.key === Qt.Key_Escape) { findBar.close(); ev.accepted = true }
                            else if (ev.key === Qt.Key_Return || ev.key === Qt.Key_Enter) {
                                findBar.go((ev.modifiers & Qt.ShiftModifier) !== 0); ev.accepted = true
                            }
                        }
                    }
                    Text {
                        id: findCount
                        anchors.right: findButtons.left
                        anchors.rightMargin: 6
                        anchors.verticalCenter: parent.verticalCenter
                        text: findBar.f ? (findBar.f.message || "") : ""
                        color: findBar.f && findBar.f.message === "not found" ? theme.red : theme.subtext
                        font.pixelSize: 11
                    }
                    Row {
                        id: findButtons
                        anchors.right: parent.right
                        anchors.rightMargin: 4
                        anchors.verticalCenter: parent.verticalCenter
                        Repeater {
                            model: [{ g: "↑", newer: false }, { g: "↓", newer: true }, { g: "×", close: true }]
                            delegate: Rectangle {
                                required property var modelData
                                width: 22
                                height: 22
                                radius: 4
                                color: fbArea.containsMouse ? theme.surface1 : "transparent"
                                Text { anchors.centerIn: parent; text: modelData.g; color: theme.text; font.pixelSize: 13 }
                                MouseArea {
                                    id: fbArea
                                    anchors.fill: parent
                                    hoverEnabled: true
                                    cursorShape: Qt.PointingHandCursor
                                    onClicked: modelData.close ? findBar.close() : findBar.go(modelData.newer)
                                }
                            }
                        }
                    }
                }
                onFocusedChanged: if (focused && !findBar.visible) term.forceActiveFocus()
                Component.onCompleted: if (focused) term.forceActiveFocus()
            }
        }
    }


    // ---- the new-tab menu -------------------------------------------------
    //
    // What a new tab runs: a terminal, an agent installed on the server's
    // machine (the agent manager's catalog), or a web page.

    MouseArea {
        // A press anywhere else puts the menu away.
        anchors.fill: parent
        visible: newMenu.open
        z: 90
        onPressed: newMenu.open = false
    }

    Rectangle {
        id: newMenu
        objectName: "newMenu"
        property bool open: false
        visible: open
        z: 100
        x: tabBar.x + newTabButton.mapToItem(tabBar, 0, 0).x
        y: tabBar.y + tabBar.height - 2
        width: 230
        height: menuColumn.height + 12
        radius: 8
        color: theme.mantle
        border.color: theme.surface1
        border.width: 1

        Column {
            id: menuColumn
            x: 6
            y: 6
            width: parent.width - 12

            MenuItem {
                icon: "❯_"
                text: "Terminal"
                onActivated: { newMenu.open = false; Bridge.call("tab.new", {}) }
            }
            MenuSeparator { visible: (st.newAgents || []).length > 0 }
            MenuLabel { visible: (st.newAgents || []).length > 0; text: "AGENT" }
            Repeater {
                model: st.newAgents || []
                delegate: MenuItem {
                    required property var modelData
                    icon: "✦"
                    agent: modelData.id
                    text: modelData.name
                    onActivated: { newMenu.open = false; Bridge.call("tab.agent", { agent: modelData.id }) }
                }
            }
            // A chat with an agent, over ACP (`tend acp`): the agent's own
            // chat, streamed, rather than its terminal read as one.
            MenuSeparator {}
            MenuLabel { text: "CHAT" }
            Repeater {
                model: [{ id: "claude", name: "Claude" }, { id: "codex", name: "Codex" }]
                delegate: MenuItem {
                    required property var modelData
                    icon: "✦"
                    agent: modelData.id
                    text: modelData.name
                    onActivated: { newMenu.open = false; Bridge.call("tab.chat", { agent: modelData.id }) }
                }
            }
            MenuSeparator {}
            MenuItem {
                icon: "◎"
                text: "Browser"
                onActivated: { newMenu.open = false; root.openBrowser("") }
            }
        }
    }

    component MenuItem: Rectangle {
        id: mi
        property string icon: ""
        // agent is an agent's id, whose mark stands for the icon when it
        // has one (AgentIcon.qml).
        property string agent: ""
        property alias text: miLabel.text
        signal activated()
        width: parent ? parent.width : 0
        height: 32
        radius: 5
        color: miArea.containsMouse ? theme.surface0 : "transparent"
        AgentIcon {
            id: miMark
            x: 10
            anchors.verticalCenter: parent.verticalCenter
            kind: mi.agent
            colour: root.agentTint(mi.agent)
        }
        // An agent with no mark of its own (Antigravity, Grok, Aider…) by
        // its initial in a box, as its tab draws it: one ✦ for all of them
        // said nothing of which was which.
        TermIcon {
            visible: mi.agent !== "" && !miMark.has
            x: 11
            anchors.verticalCenter: parent.verticalCenter
            letter: mi.text.replace(/^[^A-Za-z0-9]+/, "")
            tint: root.agentTint(mi.agent)
        }
        Text {
            visible: !miMark.has && mi.agent === ""
            x: 10
            anchors.verticalCenter: parent.verticalCenter
            width: 22
            text: mi.icon
            color: mi.agent ? root.agentTint(mi.agent) : theme.accent
            font.pixelSize: 13
        }
        Text {
            id: miLabel
            x: mi.icon === "" ? 12 : 38
            anchors.verticalCenter: parent.verticalCenter
            color: theme.text
            font.pixelSize: 14
        }
        MouseArea {
            id: miArea
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            onClicked: mi.activated()
        }
    }
    component MenuSeparator: Rectangle {
        width: parent ? parent.width : 0
        height: 9
        color: "transparent"
        Rectangle { anchors.centerIn: parent; width: parent.width - 8; height: 1; color: theme.surface0 }
    }
    component MenuLabel: Text {
        leftPadding: 10
        topPadding: 2
        bottomPadding: 4
        color: theme.overlay0
        font.pixelSize: 11
        font.bold: true
        font.letterSpacing: 1
    }

    Loader {
        anchors.fill: paneArea
        active: !!st.doc && !st.doc.editable && root.activeBrowser === 0
        source: "DocView.qml"
        z: 2
    }

    // ---- file editors -------------------------------------------------------
    //
    // One Editor for each file open to edit, in every space, kept while its
    // tab is open and shown when it is chosen: its text, undo and place in
    // the file are the window's own (core/editor.go). Kept in a ListModel
    // updated in place, as the browser tabs are: a model remade from each
    // state would remake every editor, and what was typed in it with it.
    ListModel { id: editorModel }
    function syncEditors() {
        var want = st.editors || [], ids = {}
        for (var i = 0; i < want.length; i++) ids[want[i].id] = want[i]
        for (var j = editorModel.count - 1; j >= 0; j--)
            if (!ids[editorModel.get(j).eid]) editorModel.remove(j)
        for (var k = 0; k < want.length; k++) {
            var e = want[k], at = -1
            for (var m = 0; m < editorModel.count; m++) if (editorModel.get(m).eid === e.id) at = m
            var row = { eid: e.id, path: e.path, diskRev: e.diskRev || 0, disk: e.disk || "", line: e.line || 0, lineRev: e.lineRev || 0 }
            if (at < 0) editorModel.append(row)
            else for (var key in row) if (editorModel.get(at)[key] !== row[key]) editorModel.setProperty(at, key, row[key])
        }
    }
    onStChanged: syncEditors()
    function editorFor(id) {
        for (var i = 0; i < editorRepeater.count; i++) {
            var it = editorRepeater.itemAt(i)
            if (it && it.eid === id) return it
        }
        return null
    }
    Item {
        id: editorLayer
        anchors.fill: paneArea
        z: 2
        visible: !!st.doc && !!st.doc.editable && root.activeBrowser === 0
        Repeater {
            id: editorRepeater
            model: editorModel
            // The docked one is moved into the side (applySplit), and shown
            // there whatever the main area shows.
            delegate: Editor {
                anchors.fill: parent
                visible: eid === root.dockedDoc() || (editorLayer.visible && !!st.doc && st.doc.id === eid)
            }
        }
    }

    // Closing what has unsaved changes asks first: a tab (closeDoc), or the
    // window with any editor unsaved.
    property int closingDoc: 0
    property bool closingWindow: false
    property bool closeAnyway: false
    function closeDoc(id) {
        var ed = editorFor(id)
        if (ed && ed.modified) { closingDoc = id; return }
        Bridge.call("doc.close", { index: id })
    }
    function unsavedEditors() {
        var out = []
        for (var i = 0; i < editorRepeater.count; i++) {
            var it = editorRepeater.itemAt(i)
            if (it && it.modified) out.push(it)
        }
        return out
    }
    onClosing: (close) => {
        if (closeAnyway || unsavedEditors().length === 0) return
        close.accepted = false
        closingWindow = true
    }
    Rectangle {
        anchors.fill: parent
        visible: root.closingDoc !== 0 || root.closingWindow
        z: 220
        color: Qt.rgba(0, 0, 0, 0.45)
        MouseArea { anchors.fill: parent; onPressed: { root.closingDoc = 0; root.closingWindow = false } }
        Rectangle {
            anchors.centerIn: parent
            width: 460
            height: 132
            radius: 10
            color: theme.mantle
            border.color: theme.surface1
            MouseArea { anchors.fill: parent }
            readonly property var ed: root.closingDoc !== 0 ? root.editorFor(root.closingDoc) : null
            readonly property int count: root.closingWindow ? root.unsavedEditors().length : 1
            Text {
                x: 18
                y: 16
                width: parent.width - 36
                text: root.closingWindow
                    ? (parent.count === 1 ? "A file has changes not saved." : parent.count + " files have changes not saved.")
                    : "Save the changes to " + (parent.ed ? parent.ed.path.split("/").pop() : "") + "?"
                color: theme.text
                font.pixelSize: 15
                font.bold: true
                elide: Text.ElideMiddle
            }
            Text {
                x: 18
                y: 44
                text: "Closing without saving loses them."
                color: theme.subtext
                font.pixelSize: 12
            }
            Row {
                anchors.right: parent.right
                anchors.rightMargin: 16
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 16
                spacing: 8
                DialogButton { label: "Cancel"; onClicked: { root.closingDoc = 0; root.closingWindow = false } }
                DialogButton {
                    label: "Don't save"
                    onClicked: {
                        if (root.closingWindow) { root.closeAnyway = true; root.closingWindow = false; root.close() }
                        else { Bridge.call("doc.close", { index: root.closingDoc }); root.closingDoc = 0 }
                    }
                }
                DialogButton {
                    label: root.closingWindow ? "Save all" : "Save"
                    primary: true
                    onClicked: {
                        if (root.closingWindow) {
                            var all = root.unsavedEditors(), ok = true
                            for (var i = 0; i < all.length; i++) ok = all[i].save(false) && ok
                            root.closingWindow = false
                            if (ok) { root.closeAnyway = true; root.close() }
                        } else {
                            var id = root.closingDoc
                            root.closingDoc = 0
                            var ed = root.editorFor(id)
                            if (ed && ed.save(false)) Bridge.call("doc.close", { index: id })
                        }
                    }
                }
            }
        }
    }
    component DialogButton: Rectangle {
        property string label
        property bool primary: false
        signal clicked
        width: dbl.implicitWidth + 24
        height: 30
        radius: 6
        color: primary ? (dba.containsMouse ? Qt.lighter(theme.accent, 1.1) : theme.accent) : (dba.containsMouse ? theme.surface1 : theme.surface0)
        Text { id: dbl; anchors.centerIn: parent; text: parent.label; color: parent.primary ? theme.base : theme.text; font.pixelSize: 13 }
        MouseArea { id: dba; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: parent.clicked() }
    }

    Item {
        id: browserLayer
        anchors.fill: paneArea
        visible: root.activeBrowser !== 0
    }

    // The docked tab's side, on root.split's edge of the content.
    Rectangle {
        id: sideArea
        visible: !!root.split
        // A terminal tab's panes are drawn from paneArea, under this.
        color: root.dockedTab() !== 0 ? "transparent" : theme.base
        x: contentArea.x + (root.split && root.split.edge === "right" ? contentArea.width - root.sideSpan : 0)
        y: contentArea.y + (root.split && root.split.edge === "bottom" ? contentArea.height - root.sideSpan : 0)
        width: root.splitAcross ? root.sideSpan : contentArea.width
        height: root.splitAcross ? contentArea.height : root.sideSpan
        Rectangle {
            id: sideHeader
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            height: 24
            color: theme.mantle
            Text {
                anchors.left: parent.left
                anchors.leftMargin: 8
                anchors.right: undockButton.left
                anchors.verticalCenter: parent.verticalCenter
                text: root.sideTitle()
                elide: Text.ElideRight
                color: theme.subtext
                font.pixelSize: 12
            }
            Text {
                id: undockButton
                anchors.right: parent.right
                anchors.rightMargin: 8
                anchors.verticalCenter: parent.verticalCenter
                text: "×"
                color: undockArea.containsMouse ? theme.red : theme.overlay0
                font.pixelSize: 14
                MouseArea {
                    id: undockArea
                    anchors.fill: parent
                    anchors.margins: -4
                    hoverEnabled: true
                    onClicked: Bridge.call("split.undock", {})
                }
            }
        }
        Item {
            id: sideBody
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: sideHeader.bottom
            anchors.bottom: parent.bottom
            clip: true
            // The side's area in cells, which a docked terminal tab is laid
            // out in, as paneArea's is for the tab shown.
            function reportArea() { if (root.dockedTab() !== 0) sideAreaTimer.restart() }
            onWidthChanged: reportArea()
            onHeightChanged: reportArea()
            Connections {
                target: root
                function onSplitChanged() { sideBody.reportArea() }
            }
            Timer {
                id: sideAreaTimer
                interval: 30
                onTriggered: Bridge.call("split.area", {
                    cols: Math.max(1, Math.floor(sideBody.width / root.cw)),
                    rows: Math.max(1, Math.floor(sideBody.height / root.ch))
                })
            }
            Loader {
                anchors.fill: parent
                active: !!st.sideDoc && !st.sideDoc.editable
                sourceComponent: Component { DocView { doc: root.st.sideDoc } }
            }
        }
    }
    // The divider between the main area and the side, dragged to resize.
    Rectangle {
        visible: !!root.split
        color: splitDrag.containsMouse || splitDrag.pressed ? theme.surface1 : "transparent"
        x: !root.split ? 0 : root.split.edge === "left" ? sideArea.x + sideArea.width
            : root.split.edge === "right" ? sideArea.x - root.splitGap : contentArea.x
        y: !root.split ? 0 : root.split.edge === "top" ? sideArea.y + sideArea.height
            : root.split.edge === "bottom" ? sideArea.y - root.splitGap : contentArea.y
        width: root.splitAcross ? root.splitGap : contentArea.width
        height: root.splitAcross ? contentArea.height : root.splitGap
        MouseArea {
            id: splitDrag
            anchors.fill: parent
            hoverEnabled: true
            preventStealing: true
            cursorShape: root.splitAcross ? Qt.SplitHCursor : Qt.SplitVCursor
            onPositionChanged: (mouse) => {
                if (!pressed || !root.split) return
                var p = mapToItem(contentArea, mouse.x, mouse.y), r
                switch (root.split.edge) {
                case "left": r = p.x / contentArea.width; break
                case "right": r = 1 - p.x / contentArea.width; break
                case "top": r = p.y / contentArea.height; break
                default: r = 1 - p.y / contentArea.height
                }
                root.dragRatio = Math.min(0.8, Math.max(0.2, r))
            }
            onReleased: {
                if (root.dragRatio >= 0) Bridge.call("split.ratio", { ratio: root.dragRatio })
                root.dragRatio = -1
            }
        }
    }
    // Where a dragged tab would be docked if let go now.
    Rectangle {
        visible: root.dropEdge !== ""
        z: 50
        color: Qt.rgba(theme.accent.r, theme.accent.g, theme.accent.b, 0.18)
        border.color: theme.accent
        border.width: 2
        radius: 4
        x: contentArea.x + (root.dropEdge === "right" ? contentArea.width / 2 : 0)
        y: contentArea.y + (root.dropEdge === "bottom" ? contentArea.height / 2 : 0)
        width: root.dropEdge === "left" || root.dropEdge === "right" ? contentArea.width / 2 : contentArea.width
        height: root.dropEdge === "top" || root.dropEdge === "bottom" ? contentArea.height / 2 : contentArea.height
    }

    // A browser tab belongs to its space: going to another space shows
    // that space's terminals.
    Connections {
        target: root
        function onStChanged() {
            root.sandboxSettled()
            // After the editors are synced with this state.
            Qt.callLater(root.applySplit)
            var b = root.activeBrowser
            if (b === 0) return
            for (var i = 0; i < browserModel.count; i++)
                if (browserModel.get(i).bid === b && browserModel.get(i).workspace !== root.st.workspace)
                    root.showBrowser(0)
        }
    }


    // ---- menus and prompts --------------------------------------------------
    //
    // The TUI's menus (internal/ui), drawn here: Go builds them and runs the
    // item picked; QML only places them. A menu opened by a pane's right
    // click comes at the pointer.

    HoverHandler { id: pointer }

    MouseArea {
        anchors.fill: parent
        visible: !!st.menu
        z: 190
        acceptedButtons: Qt.AllButtons
        onPressed: Bridge.call("menu.close", {})
    }

    Rectangle {
        id: contextMenu
        objectName: "contextMenu"
        visible: !!st.menu
        z: 200
        readonly property var m: st.menu || ({ items: [], x: 0, y: 0, title: "" })
        // As wide as its longest item: the tools menu's say what each
        // tool is for, and were cut off at a fixed width.
        TextMetrics {
            id: widestItem
            font.pixelSize: 13
            text: (contextMenu.m.items || []).reduce((a, b) => b.length > a.length ? b : a, "")
        }
        width: Math.min(root.width - 8, Math.max(240, widestItem.advanceWidth + 64))
        height: menuItems.height + 34
        // Where the pointer was when the menu opened, kept: bound to the
        // pointer itself, a pane's menu followed the mouse and its items
        // could not be reached. A different menu opened over it (another
        // right click) takes the pointer again.
        property real atX: 0
        property real atY: 0
        property string opened: ""
        function place() {
            var key = visible ? (m.title || "") + "\u0001" + (m.items || []).join("\u0001") : ""
            if (key !== "" && key !== opened) {
                atX = pointer.point.position.x
                atY = pointer.point.position.y
            }
            opened = key
        }
        onVisibleChanged: place()
        onMChanged: place()
        x: Math.min(root.width - width - 4, Math.max(4, m.x >= 0 ? m.x : atX))
        y: m.y >= 0 ? Math.min(root.height - height - 4, m.y)
                    : (m.x >= 0 ? root.height - height - 30 : Math.min(root.height - height - 4, atY))
        radius: 8
        color: theme.mantle
        border.color: theme.surface1
        border.width: 1
        Text {
            x: 12
            y: 8
            text: contextMenu.m.title
            color: theme.overlay0
            font.pixelSize: 11
            font.bold: true
            font.letterSpacing: 1
            font.capitalization: Font.AllUppercase
        }
        Column {
            id: menuItems
            x: 6
            y: 28
            width: parent.width - 12
            Repeater {
                model: contextMenu.m.items
                delegate: MenuItem {
                    required property string modelData
                    required property int index
                    text: modelData
                    onActivated: Bridge.call("menu.pick", { index: index })
                }
            }
        }
    }

    // A line of text an item asked for: a new name, a group, a branch.
    Rectangle {
        anchors.fill: parent
        visible: !!st.prompt
        z: 210
        color: Qt.rgba(0, 0, 0, 0.45)
        MouseArea { anchors.fill: parent; onPressed: Bridge.call("prompt.cancel", {}) }
        Rectangle {
            id: promptBox
            anchors.centerIn: parent
            width: browseButton.visible ? 540 : 420
            height: 120
            radius: 10
            color: theme.mantle
            border.color: theme.surface1
            MouseArea { anchors.fill: parent }
            Text {
                x: 18
                y: 16
                text: st.prompt ? st.prompt.title : ""
                color: theme.text
                font.pixelSize: 15
                font.bold: true
            }
            Rectangle {
                x: 16
                y: 50
                width: parent.width - 32 - (browseButton.visible ? browseButton.width + 8 : 0)
                height: 34
                radius: 6
                color: theme.base
                border.color: theme.accent
                TextInput {
                    id: promptInput
                    anchors.fill: parent
                    anchors.leftMargin: 10
                    anchors.rightMargin: 10
                    verticalAlignment: TextInput.AlignVCenter
                    color: theme.text
                    selectionColor: theme.surface1
                    selectByMouse: true
                    font.pixelSize: 14
                    onAccepted: Bridge.call("prompt.submit", { text: text })
                    Keys.onEscapePressed: Bridge.call("prompt.cancel", {})
                }
            }
            // A prompt for a folder: the desktop's chooser, to pick it
            // instead of typing the whole path.
            Rectangle {
                id: browseButton
                visible: !!(st.prompt && st.prompt.browse) && folderPick.status === Loader.Ready
                anchors.right: parent.right
                anchors.rightMargin: 16
                y: 50
                width: browseLabel.implicitWidth + 24
                height: 34
                radius: 6
                color: browseArea.containsMouse ? theme.surface1 : theme.surface0
                Text {
                    id: browseLabel
                    anchors.centerIn: parent
                    text: "Choose…"
                    color: theme.text
                    font.pixelSize: 13
                }
                MouseArea {
                    id: browseArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: {
                        folderPick.item.from = st.prompt.browse
                        folderPick.item.open()
                    }
                }
            }
            Loader {
                id: folderPick
                active: !!(st.prompt && st.prompt.browse)
                source: "FolderPick.qml"
                Connections {
                    target: folderPick.item
                    function onPicked(path) {
                        promptInput.text = path
                        promptInput.forceActiveFocus()
                    }
                }
            }
            Text {
                x: 18
                y: 92
                text: browseButton.visible ? "enter to confirm · esc to cancel · or choose the folder" : "enter to confirm · esc to cancel"
                color: theme.overlay0
                font.pixelSize: 11
            }
        }
        onVisibleChanged: {
            if (visible) {
                promptInput.text = st.prompt ? st.prompt.text : ""
                promptInput.selectAll()
                promptInput.forceActiveFocus()
            }
        }
    }


    // ---- notices ------------------------------------------------------------
    //
    // An agent that needs you, or finished, as a card at the window's foot:
    // internal/announce decided it was worth saying, as it does for the TUI.
    // A click goes to the agent.

    Column {
        anchors.right: parent.right
        anchors.bottom: statusBar.top
        anchors.margins: 12
        spacing: 8
        z: 150
        Repeater {
            model: st.toasts || []
            delegate: Rectangle {
                required property var modelData
                width: 340
                height: toastText.height + 22
                radius: 8
                color: theme.mantle
                border.width: 1
                border.color: modelData.kind === "attention" ? theme.red : theme.teal
                Rectangle {
                    x: 10
                    y: 14
                    width: 8
                    height: 8
                    radius: 4
                    color: modelData.kind === "attention" ? theme.red : theme.teal
                }
                Column {
                    id: toastText
                    x: 26
                    y: 10
                    width: parent.width - 52
                    spacing: 3
                    Text {
                        width: parent.width
                        text: modelData.title
                        color: theme.text
                        font.pixelSize: 13
                        font.bold: true
                        elide: Text.ElideRight
                    }
                    Text {
                        visible: !!modelData.body
                        width: parent.width
                        text: modelData.body || ""
                        color: theme.subtext
                        font.pixelSize: 12
                        wrapMode: Text.Wrap
                        maximumLineCount: 3
                        elide: Text.ElideRight
                    }
                }
                MouseArea {
                    anchors.fill: parent
                    cursorShape: Qt.PointingHandCursor
                    onClicked: Bridge.call("toast.open", { index: modelData.id, pane: modelData.pane || 0 })
                }
                Text {
                    anchors.right: parent.right
                    anchors.top: parent.top
                    anchors.margins: 8
                    text: "×"
                    color: theme.overlay0
                    font.pixelSize: 14
                    MouseArea {
                        anchors.fill: parent
                        anchors.margins: -4
                        onClicked: Bridge.call("toast.dismiss", { index: modelData.id })
                    }
                }
            }
        }
    }

    Dock {
        id: dockSide
        visible: !st.pinned
        anchors.right: st.sidebarRight ? sidebar.left : parent.right
        anchors.top: root.ownBar ? tabBar.bottom : parent.top
        anchors.bottom: statusBar.top
    }

    // ---- screens ----------------------------------------------------------
    //
    // A screen the global menu opens, made only while it is open.

    Loader {
        anchors.fill: parent
        z: 180
        active: st.panel === "settings"
        source: "panels/Settings.qml"
    }
    Loader {
        anchors.fill: parent
        z: 180
        active: st.panel === "spending"
        source: "panels/Spending.qml"
    }
    Loader {
        anchors.fill: parent
        z: 180
        active: st.panel === "agenda"
        source: "panels/Agenda.qml"
    }
    Loader {
        anchors.fill: parent
        z: 180
        active: st.panel === "whatsapp"
        source: "panels/Messenger.qml"
    }
    Loader {
        anchors.fill: parent
        z: 185
        active: st.panel === "welcome"
        source: "panels/Welcome.qml"
    }
    // The global menu's tools (core/tools.go), each its own file.
    Loader {
        anchors.fill: parent
        z: 180
        readonly property var screens: ({
            mcp: "panels/MCP.qml", permissions: "panels/Permissions.qml", agents: "panels/Agents.qml",
            sessions: "panels/Sessions.qml", context: "panels/Context.qml", about: "panels/About.qml",
            notes: "panels/Notes.qml", phone: "panels/Phone.qml", keys: "panels/Keys.qml",
            servers: "panels/Servers.qml", companies: "panels/Companies.qml", store: "panels/Store.qml"
        })
        active: screens[st.panel] !== undefined
        source: screens[st.panel] || ""
    }

    // ---- command palette ----------------------------------------------------

    property bool paletteOpen: false
    Shortcut {
        sequences: ["Ctrl+Shift+P", "Ctrl+Shift+K"]
        context: Qt.ApplicationShortcut
        onActivated: root.paletteOpen = !root.paletteOpen
    }

    // The window's own keys, as a desktop terminal's: Ctrl+Shift and
    // Ctrl+PgUp/PgDn, which programs in a terminal do not read, so none is
    // taken from the pane in focus. Every other key goes to it. The keys
    // screen (panels/Keys.qml) lists them.
    function tabStep(step) {
        if (tabModel.count < 2) return
        var at = 0
        for (var i = 0; i < tabModel.count; i++) if (tabModel.get(i).active) at = i
        Bridge.call("tab", { tab: tabModel.get((at + step + tabModel.count) % tabModel.count).tabId })
    }
    Shortcut { sequence: "Ctrl+Shift+T"; context: Qt.ApplicationShortcut; onActivated: Bridge.call("tab.new", {}) }
    Shortcut { sequence: "Ctrl+Shift+N"; context: Qt.ApplicationShortcut; onActivated: Bridge.call("workspace.new", {}) }
    Shortcut { sequence: "Ctrl+Shift+W"; context: Qt.ApplicationShortcut; onActivated: Bridge.call("pane.close", {}) }
    Shortcut { sequence: "Ctrl+PgDown"; context: Qt.ApplicationShortcut; onActivated: root.tabStep(1) }
    Shortcut { sequence: "Ctrl+PgUp"; context: Qt.ApplicationShortcut; onActivated: root.tabStep(-1) }
    Shortcut { sequence: "Ctrl+Shift+E"; context: Qt.ApplicationShortcut; onActivated: Bridge.call("pane.split", { direction: "columns" }) }
    Shortcut { sequence: "Ctrl+Shift+O"; context: Qt.ApplicationShortcut; onActivated: Bridge.call("pane.split", { direction: "rows" }) }
    Shortcut { sequence: "Ctrl+Shift+B"; context: Qt.ApplicationShortcut; onActivated: Bridge.call("dock", { name: "files" }) }
    // The TUI's prefix keys for panes and agents (core/panekeys.go), on
    // keys a program in a terminal does not read: Ctrl+Shift+arrows move the
    // focus and Ctrl+Shift+Alt+arrows grow the pane, as in WezTerm. Not
    // Ctrl+Shift+U for the next agent waiting: it is the desktop's own
    // typing of a character by its code (IBus), so J, for jump. The arrows
    // and Page keys only while a terminal has the keyboard: in the file
    // editor and the fields they select by word and by page, and a
    // shortcut of the application's would take them away.
    readonly property bool termKeys: !!root.activeFocusItem && root.activeFocusItem.pane !== undefined
    Shortcut { sequence: "Ctrl+Shift+Left"; context: Qt.ApplicationShortcut; enabled: root.termKeys; onActivated: Bridge.call("pane.toward", { side: "left" }) }
    Shortcut { sequence: "Ctrl+Shift+Right"; context: Qt.ApplicationShortcut; enabled: root.termKeys; onActivated: Bridge.call("pane.toward", { side: "right" }) }
    Shortcut { sequence: "Ctrl+Shift+Up"; context: Qt.ApplicationShortcut; enabled: root.termKeys; onActivated: Bridge.call("pane.toward", { side: "up" }) }
    Shortcut { sequence: "Ctrl+Shift+Down"; context: Qt.ApplicationShortcut; enabled: root.termKeys; onActivated: Bridge.call("pane.toward", { side: "down" }) }
    Shortcut { sequence: "Ctrl+Shift+Alt+Left"; context: Qt.ApplicationShortcut; enabled: root.termKeys; onActivated: Bridge.call("pane.grow", { side: "left" }) }
    Shortcut { sequence: "Ctrl+Shift+Alt+Right"; context: Qt.ApplicationShortcut; enabled: root.termKeys; onActivated: Bridge.call("pane.grow", { side: "right" }) }
    Shortcut { sequence: "Ctrl+Shift+Alt+Up"; context: Qt.ApplicationShortcut; enabled: root.termKeys; onActivated: Bridge.call("pane.grow", { side: "up" }) }
    Shortcut { sequence: "Ctrl+Shift+Alt+Down"; context: Qt.ApplicationShortcut; enabled: root.termKeys; onActivated: Bridge.call("pane.grow", { side: "down" }) }
    Shortcut { sequence: "Ctrl+Shift+L"; context: Qt.ApplicationShortcut; onActivated: Bridge.call("pane.last", {}) }
    Shortcut { sequence: "Ctrl+Shift+J"; context: Qt.ApplicationShortcut; onActivated: Bridge.call("agent.waiting", {}) }
    Shortcut { sequence: "Ctrl+Shift+PgDown"; context: Qt.ApplicationShortcut; enabled: root.termKeys; onActivated: Bridge.call("agent.step", { delta: 1 }) }
    Shortcut { sequence: "Ctrl+Shift+PgUp"; context: Qt.ApplicationShortcut; enabled: root.termKeys; onActivated: Bridge.call("agent.step", { delta: -1 }) }
    Shortcut { sequence: "Ctrl+Shift+Y"; context: Qt.ApplicationShortcut; onActivated: Bridge.call("tab.sync", {}) }
    Shortcut { sequence: "Ctrl+Shift+H"; context: Qt.ApplicationShortcut; onActivated: Bridge.call("pane.history", {}) }
    Shortcut { sequence: "Ctrl+Shift+F"; context: Qt.ApplicationShortcut; onActivated: Bridge.call("find.open", {}) }
    // The agenda, again to close it.
    Shortcut { sequence: "Ctrl+Shift+M"; context: Qt.ApplicationShortcut; onActivated: st.panel === "servers" ? Bridge.call("panel", { name: "" }) : Bridge.call("servers.open", {}) }
    Shortcut { sequence: "Ctrl+Shift+A"; context: Qt.ApplicationShortcut; onActivated: st.panel === "agenda" ? Bridge.call("panel", { name: "" }) : Bridge.call("agenda.open", {}) }
    // Names hidden for a recording, and shown again (privacy.go).
    Shortcut { sequence: "Ctrl+Shift+X"; context: Qt.ApplicationShortcut; onActivated: Bridge.call("privacy", {}) }
    Loader {
        id: paletteLoader
        objectName: "palette"
        property alias open: root.paletteOpen
        anchors.fill: parent
        z: 220
        active: root.paletteOpen
        source: "panels/Palette.qml"
        Connections {
            target: paletteLoader.item
            function onDone() { root.paletteOpen = false }
        }
    }

    // ---- send to an agent (F2) ----------------------------------------------

    // One key that neither an agent, a shell nor the window uses: the owner
    // found Ctrl+Shift+S too long for something done all day.
    Shortcut {
        sequence: "F2"
        context: Qt.ApplicationShortcut
        onActivated: st.sendBox ? Bridge.call("sendbox.close", {}) : Bridge.call("sendbox.open", { to: 0 })
    }
    Loader {
        id: sendBoxLoader
        objectName: "sendBox"
        anchors.fill: parent
        z: 225
        active: !!st.sendBox
        source: "panels/SendBox.qml"
    }

    // ---- status line -----------------------------------------------------

    Rectangle {
        id: statusBar
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        height: 24
        color: theme.crust
        Text {
            id: statusLeft
            anchors.left: parent.left
            anchors.leftMargin: 10
            anchors.verticalCenter: parent.verticalCenter
            text: (st.machine ? st.machine + " · " : "") + (st.session || "") + "  ·  " + agentModel.count + " agents"
                  + (st.waiting > 0 ? "  ·  " + st.waiting + " waiting" : "")
            color: st.waiting > 0 ? theme.red : theme.overlay0
            font.pixelSize: 12
        }
        // What the agents open now have cost; a click opens the spending
        // screen.
        Text {
            id: spentText
            anchors.left: statusLeft.right
            anchors.leftMargin: 14
            anchors.verticalCenter: parent.verticalCenter
            text: "$" + (st.spent || 0).toFixed(2) + " in agents"
            color: spentArea.containsMouse ? theme.accent : theme.overlay0
            font.pixelSize: 12
            MouseArea {
                id: spentArea
                anchors.fill: parent
                anchors.margins: -4
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: Bridge.call("spending", { name: "today" })
            }
        }
        // Typing into every pane of the tab (Ctrl+Shift+Y), said while it
        // lasts, as the TUI marks it: a key going to four shells is not
        // something to find out afterwards. A click stops it.
        Rectangle {
            id: syncChip
            visible: !!st.synced
            anchors.left: spentText.right
            anchors.leftMargin: 14
            anchors.verticalCenter: parent.verticalCenter
            width: syncText.implicitWidth + 16
            height: 18
            radius: 9
            color: theme.yellow
            Text {
                id: syncText
                anchors.centerIn: parent
                text: "typing into every pane · Ctrl+Shift+Y"
                color: theme.base
                font.pixelSize: 11
                font.weight: Font.DemiBold
            }
            MouseArea {
                anchors.fill: parent
                cursorShape: Qt.PointingHandCursor
                onClicked: Bridge.call("tab.sync", {})
            }
        }
        // A newer release of the window (core/updater.go): "tend 0.23.0 is
        // out — Update", a click installing it and restarting the window,
        // the panes' programs kept. While it runs, the step; when it
        // failed, which step and why. A build from a checkout is told how
        // to update itself, with nothing to click.
        Text {
            id: updateLine
            readonly property var u: st.selfUpdate || null
            readonly property bool can: !!u && u.kind !== "none" && !u.busy
            objectName: "updateLine"
            visible: !!u
            anchors.left: syncChip.visible ? syncChip.right : spentText.right
            anchors.leftMargin: 14
            anchors.verticalCenter: parent.verticalCenter
            text: !u ? "" : u.busy ? "updating tend to " + u.version + ": " + u.step + "…"
                : u.error ? "tend " + u.version + ": " + u.step + " failed (" + u.error + ") — Update"
                : u.kind === "none" ? "tend " + u.version + " is out — built from source: git pull and make"
                : "tend " + u.version + " is out — Update"
            color: u && u.error ? theme.red : (updateArea.containsMouse && can ? theme.accent : theme.green)
            font.pixelSize: 12
            elide: Text.ElideRight
            width: Math.min(implicitWidth, statusBar.width / 2)
            MouseArea {
                id: updateArea
                anchors.fill: parent
                anchors.margins: -4
                enabled: updateLine.can
                hoverEnabled: true
                cursorShape: updateLine.can ? Qt.PointingHandCursor : Qt.ArrowCursor
                onClicked: Bridge.call("update.run", {})
            }
        }
        Text {
            anchors.right: parent.right
            anchors.rightMargin: 10
            anchors.verticalCenter: parent.verticalCenter
            text: Bridge.status
            color: theme.red
            font.pixelSize: 12
        }
    }

    // ---- the frame, when the window draws its own -----------------------
    //
    // A hairline round the window, which has no shadow of the system's to
    // stand apart by, and the edges and corners that resize it.
    Rectangle {
        anchors.fill: parent
        z: 1000
        visible: root.ownBar && !root.maximized
        color: "transparent"
        border.color: theme.surface1
        border.width: 1
    }
    Item {
        anchors.fill: parent
        z: 1001
        visible: root.ownBar && !root.maximized
        Edge { edges: Qt.LeftEdge; x: 0; y: 8; width: 5; height: parent.height - 16; cursorShape: Qt.SizeHorCursor }
        Edge { edges: Qt.RightEdge; x: parent.width - 5; y: 8; width: 5; height: parent.height - 16; cursorShape: Qt.SizeHorCursor }
        Edge { edges: Qt.TopEdge; x: 8; y: 0; width: parent.width - 16; height: 4; cursorShape: Qt.SizeVerCursor }
        Edge { edges: Qt.BottomEdge; x: 8; y: parent.height - 5; width: parent.width - 16; height: 5; cursorShape: Qt.SizeVerCursor }
        Edge { edges: Qt.TopEdge | Qt.LeftEdge; x: 0; y: 0; width: 8; height: 8; cursorShape: Qt.SizeFDiagCursor }
        Edge { edges: Qt.TopEdge | Qt.RightEdge; x: parent.width - 8; y: 0; width: 8; height: 8; cursorShape: Qt.SizeBDiagCursor }
        Edge { edges: Qt.BottomEdge | Qt.LeftEdge; x: 0; y: parent.height - 8; width: 8; height: 8; cursorShape: Qt.SizeBDiagCursor }
        Edge { edges: Qt.BottomEdge | Qt.RightEdge; x: parent.width - 8; y: parent.height - 8; width: 8; height: 8; cursorShape: Qt.SizeFDiagCursor }
    }
    component Edge: MouseArea {
        property int edges: 0
        hoverEnabled: true
        onPressed: root.startSystemResize(edges)
    }
}
