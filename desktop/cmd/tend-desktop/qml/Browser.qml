// A web page in a tab of the window, as Orca has one beside its terminals.
//
// This file is the only one that imports QtWebEngine, and it is not loaded
// with the window: main.qml makes one with Qt.createQmlObject when a browser
// tab is opened (docs/DESKTOP.md, rule 1). Until then the window has no
// Chromium in it, and it costs what a terminal costs.
//
// Two things reach into the page:
//  - element picking, which is the extension's own (content.js, with notes,
//    numbers, the panel and "send all"), behind a stand-in for the
//    chrome.runtime calls it makes (core/browserpick.js);
//  - agents, through browser.do (core/browseragent.js): main.qml hands a
//    request to the tab it is for, which runs it and answers.
import QtQuick
import QtWebEngine
import Tend 1.0

Rectangle {
    id: browser
    color: "#1e1e2e"

    // What the tab says, and the address shown; main.qml reads them.
    property string url: view.url.toString()
    property var sharedProfile: null
    readonly property string pageTitle: view.title
    // The site's icon, its favicon, as WebEngine serves it; "" until it
    // has loaded, or for a page with none.
    readonly property string pageIcon: view.icon.toString()
    readonly property bool loading: view.loading

    // The window's theme (main.qml's theme object), which this page, made
    // in main.qml's context, sees as its own.

    // The scripts the page is given, asked of Go once per tab.
    readonly property var scripts: {
        var s = JSON.parse(Bridge.ask("browser.scripts", {}) || "{}")
        return { agent: s.agent || "", pick: s.pick || "" }
    }

    // --- element picking (the extension's) ---------------------------------

    property bool picking: false
    // What was picked, by page, kept while the tab is open: a reload finds
    // it again, as the extension keeps it per tab and page.
    property var savedPicks: ({})

    function injectPicking() {
        if (browser.scripts.pick) view.runJavaScript(browser.scripts.pick)
    }
    function deliver(msg) {
        view.runJavaScript("window.__tendDeliver && window.__tendDeliver(" + JSON.stringify(msg) + ")")
    }
    function setPicking(on) {
        picking = on
        injectPicking()
        deliver({ type: "tend-select", on: on })
    }
    // A message from the picking script, as the extension's background page
    // would take it. It is what the page says: only picked elements come out
    // of it, into the context buffer the user then looks over.
    function fromPicker(body) {
        var msg = body.msg || {}
        if (msg.type === "tend-save") {
            savedPicks[String(msg.url)] = { items: msg.items || [], message: msg.message || "" }
        } else if (msg.type === "tend-load") {
            deliver({ reply: body.id, data: savedPicks[String(msg.url)] || null })
        } else if (msg.type === "tend-send") {
            var items = msg.items || []
            Bridge.call("browser.context", { items: items, message: msg.message || "" })
            deliver({ type: "tend-result", ok: true, ids: items.map(function (it) { return it.id }) })
        }
    }

    // --- agents (browser.do) -----------------------------------------------

    // agentAt is when an agent last acted here: the tab says so while it is
    // recent, so nobody mistakes an agent's typing for a ghost.
    property double agentAt: 0
    readonly property bool agentActive: agentAt > 0 && agentClock.now - agentAt < 5000
    Timer {
        id: agentClock
        property double now: Date.now()
        interval: 500
        running: browser.agentAt > 0
        repeat: true
        onTriggered: now = Date.now()
    }

    // run sends one op to the page's agent script and calls done(answer):
    // {result} or {error}.
    function agentRun(op, params, done) {
        agentAt = Date.now()
        agentClock.now = agentAt
        view.runJavaScript(browser.scripts.agent + "\n;window.__tendAgent.run(" + JSON.stringify(op) + "," + JSON.stringify(params || {}) + ")",
                           function (r) { done(r || { error: "the page did not answer (it may be loading)" }) })
    }

    // evalScript runs an agent's own script and answers with its value.
    function evalScript(script, done) {
        agentAt = Date.now()
        var wrapped = "(function(){try{var v=(0,eval)(" + JSON.stringify(String(script)) + ");" +
            "try{return {result:JSON.parse(JSON.stringify(v===undefined?null:v))}}catch(e){return {result:String(v)}}}" +
            "catch(e){return {error:String(e&&e.message?e.message:e)}}})()"
        view.runJavaScript(wrapped, function (r) { done(r || { error: "the script returned nothing the page could send" }) })
    }

    // whenLoaded calls done once the page has loaded, or after timeoutMs.
    // It looks first after 300 ms: a click that navigates starts loading a
    // moment after it, and a look at once would find the old page loaded.
    function whenLoaded(timeoutMs, done) {
        var waited = 0
        var t = Qt.createQmlObject('import QtQuick; Timer { interval: 150; repeat: true }', browser)
        t.triggered.connect(function () {
            waited += 150
            if ((!view.loading && waited >= 300) || waited >= timeoutMs) {
                t.stop(); t.destroy()
                done(!view.loading)
            }
        })
        t.start()
    }

    // waitFor asks the page every 300 ms whether what is waited for is
    // there: runJavaScript does not wait on a promise.
    function waitFor(params, timeoutMs, done) {
        var began = Date.now()
        var t = Qt.createQmlObject('import QtQuick; Timer { interval: 300; repeat: true }', browser)
        var look = function () {
            agentRun("check", params, function (r) {
                var found = r && r.result && r.result.found
                if (found || Date.now() - began >= timeoutMs) {
                    t.stop(); t.destroy()
                    done(found ? { result: { found: true, waited_ms: Date.now() - began, url: browser.url } }
                               : { error: "not there after " + Math.round(timeoutMs / 1000) + " s" })
                }
            })
        }
        t.triggered.connect(look)
        t.start()
        look()
    }

    // screenshot saves the page as Go asked (core.ShotPath) and hands back
    // the file; Go sends it as base64 and removes it.
    function screenshot(done) {
        var at = JSON.parse(Bridge.ask("browser.shot", {}) || "{}")
        if (!at.path) { done({ error: at.error || "no place to save the screenshot" }); return }
        agentAt = Date.now()
        view.grabToImage(function (r) {
            if (!r.saveToFile(at.path)) { done({ error: "the screenshot could not be saved" }); return }
            done({ file: at.path, url: browser.url, width: Math.round(view.width), height: Math.round(view.height) })
        })
    }

    function go(text) {
        var t = text.trim()
        if (t === "") return
        // An address as people type one: a scheme is added, and words
        // that are not an address are searched for.
        if (!/^[a-z][a-z0-9+.-]*:/i.test(t)) {
            if (/^[^\s]+\.[^\s]+$/.test(t) || /^localhost(:\d+)?(\/.*)?$/.test(t))
                t = (/^localhost/.test(t) ? "http://" : "https://") + t
            else
                t = "https://duckduckgo.com/?q=" + encodeURIComponent(t)
        }
        view.url = t
    }

    function goBack() { view.goBack() }
    function goForward() { view.goForward() }
    function reload() { view.reload() }

    Rectangle {
        id: toolbar
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        height: 40
        color: theme.mantle

        Row {
            id: nav
            anchors.left: parent.left
            anchors.leftMargin: 6
            anchors.verticalCenter: parent.verticalCenter
            spacing: 2
            NavButton { glyph: "←"; tip: "Back"; enabled: view.canGoBack; onClicked: view.goBack() }
            NavButton { glyph: "→"; tip: "Forward"; enabled: view.canGoForward; onClicked: view.goForward() }
            NavButton { glyph: view.loading ? "✕" : "↻"; tip: view.loading ? "Stop" : "Reload"; onClicked: view.loading ? view.stop() : view.reload() }
        }

        Rectangle {
            anchors.left: nav.right
            anchors.leftMargin: 8
            anchors.right: tools.left
            anchors.rightMargin: 8
            anchors.verticalCenter: parent.verticalCenter
            height: 28
            radius: 6
            color: theme.base
            border.width: address.activeFocus ? 1 : 0
            border.color: theme.accent

            TextInput {
                id: address
                anchors.fill: parent
                anchors.leftMargin: 10
                anchors.rightMargin: 10
                verticalAlignment: TextInput.AlignVCenter
                color: theme.text
                selectionColor: theme.surface1
                selectByMouse: true
                clip: true
                font.pixelSize: 14
                text: view.url.toString()
                onAccepted: { browser.go(text); view.forceActiveFocus() }
                onActiveFocusChanged: if (activeFocus) selectAll()
            }
            Text {
                visible: address.text === "" && !address.activeFocus
                anchors.left: parent.left
                anchors.leftMargin: 10
                anchors.verticalCenter: parent.verticalCenter
                text: "address or search"
                color: theme.overlay0
                font.pixelSize: 14
            }
        }

        Row {
            id: tools
            anchors.right: parent.right
            anchors.rightMargin: 6
            anchors.verticalCenter: parent.verticalCenter
            spacing: 2
            // Picking elements, as the extension's toolbar icon does
            // (Alt+Shift+T there): Esc on the page stops it and opens the
            // panel of what was picked.
            NavButton {
                glyph: "◎"
                tip: browser.picking ? "Stop picking (Esc)" : "Pick elements for an agent"
                lit: browser.picking
                onClicked: browser.setPicking(!browser.picking)
            }
            // Whether agents may drive the window's browser (browser.do):
            // on by default, the owner's choice; off, their requests are
            // refused with a reason.
            NavButton {
                glyph: "🤖"
                tip: root.agentControl ? "Agents may drive this browser — click to stop them" : "Agents are stopped — click to let them drive the browser"
                lit: root.agentControl
                dim: !root.agentControl
                onClicked: root.agentControl = !root.agentControl
            }
            NavButton {
                glyph: "↗"
                tip: "Open in your browser"
                onClicked: Qt.openUrlExternally(view.url)
            }
        }

        // How far the page has loaded, along the toolbar's foot.
        Rectangle {
            visible: view.loading
            anchors.left: parent.left
            anchors.bottom: parent.bottom
            height: 2
            width: parent.width * view.loadProgress / 100
            color: theme.accent
        }
    }

    WebEngineView {
        id: view
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: toolbar.bottom
        anchors.bottom: parent.bottom
        // A page may write to the clipboard, as it may in a browser when
        // clicked: QtWebEngine's default refuses it, and the picker's "Copy
        // all" did nothing (the owner's, 2026-12-03) — execCommand("copy")
        // answered false, and navigator.clipboard.writeText waited forever
        // on a permission nothing asked about. Reading the clipboard
        // (javascriptCanPaste) stays off: a page has no business with it.
        settings.javascriptCanAccessClipboard: true
        // One profile for the window, kept between runs, so a sign-in
        // survives closing the tab: an agent's dashboard stays signed in.
        // main.qml makes it the way the Qt it runs on can, and hands it in
        // when it makes the tab: bound to root.sharedBrowserProfile(), which
        // sets the property it reads, it was a binding loop.
        profile: browser.sharedProfile
        onNewWindowRequested: (request) => { view.url = request.requestedUrl }
        onJavaScriptConsoleMessage: (level, message, line, source) => {
            if (message.indexOf("tend-msg:") !== 0)
                return
            var body
            try { body = JSON.parse(message.slice(9)) } catch (e) { return }
            browser.fromPicker(body)
        }
        // The picking script on every page, as the extension's content
        // script is, so what was picked before a reload comes back; picking
        // itself stays on across pages, as the extension's does.
        onLoadingChanged: (info) => {
            if (view.loading)
                return
            browser.injectPicking()
            if (browser.picking)
                browser.deliver({ type: "tend-select", on: true })
        }
    }

    // While an agent is acting here: a strip over the page that says so,
    // with the way to stop it.
    Rectangle {
        visible: browser.agentActive
        anchors.left: view.left
        anchors.right: view.right
        anchors.top: view.top
        height: 26
        color: theme.accent
        opacity: 0.94
        Text {
            anchors.left: parent.left
            anchors.leftMargin: 10
            anchors.verticalCenter: parent.verticalCenter
            text: "🤖  An agent is driving this tab"
            color: theme.base
            font.pixelSize: 12
            font.bold: true
        }
        Text {
            anchors.right: parent.right
            anchors.rightMargin: 10
            anchors.verticalCenter: parent.verticalCenter
            text: "Stop agents"
            color: theme.base
            font.pixelSize: 12
            font.underline: stopArea.containsMouse
            MouseArea {
                id: stopArea
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: root.agentControl = false
            }
        }
    }

    component NavButton: Rectangle {
        id: nb
        property string glyph: ""
        property string tip: ""
        property bool enabled: true
        // lit: a switch that is on; dim: one that is off.
        property bool lit: false
        property bool dim: false
        signal clicked()
        width: 30
        height: 28
        radius: 5
        color: nb.lit ? theme.surface1 : (nbArea.containsMouse && nb.enabled ? theme.surface0 : "transparent")
        Text {
            anchors.centerIn: parent
            text: nb.glyph
            color: nb.enabled ? (nb.lit ? theme.accent : theme.text) : theme.surface1
            opacity: nb.dim ? 0.4 : 1
            font.pixelSize: 15
        }
        MouseArea {
            id: nbArea
            anchors.fill: parent
            hoverEnabled: true
            enabled: nb.enabled
            cursorShape: Qt.PointingHandCursor
            onClicked: nb.clicked()
            onContainsMouseChanged: if (containsMouse && nb.tip) Bridge.call("status", { text: nb.tip })
        }
    }

    Component.onCompleted: address.forceActiveFocus()
}
