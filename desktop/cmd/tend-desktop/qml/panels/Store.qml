// The Plugins screen: the plugin store's cards (core/store.go), the window's
// face of `tend plugin store`. Each card says what the plugin is and, when
// it has a cost, the warning, which is shown before the install button and
// asked to be accepted by the button's second press.
import QtQuick
import Tend 1.0

ToolFrame {
    id: screen
    readonly property var s: Object.assign({}, st.store || {}, { plugins: (st.store && st.store.plugins) || [] })
    // The plugin whose warning was shown and now waits for a second press.
    property string asked: ""
    // One plugin at a time: the store refuses a second, so no button offers it.
    readonly property bool anyBusy: s.plugins.some(function (p) { return !!p.busy })
    // A failed install starts over from the first press.
    onMessageChanged: if (alert) asked = ""
    boxHeight: 480
    title: "Plugins"
    subtitle: "tend's plugins, installed here and registered with your agents"
    message: s.message || ""
    alert: !!s.alert
    loading: !!s.loading
    onClosed: Bridge.call("panel", { name: "" })

    function act(what, id, accept) {
        Bridge.call("store", { do: what, id: id, accept: !!accept })
    }

    ListView {
        id: list
        anchors.fill: parent
        clip: true
        spacing: 8
        model: screen.s.plugins
        boundsBehavior: Flickable.StopAtBounds
        delegate: Rectangle {
            id: card
            required property var modelData
            width: list.width
            height: cardBody.height + 24
            radius: 8
            color: theme.base
            border.color: theme.surface1
            objectName: "storeCard-" + modelData.id
            Column {
                id: cardBody
                x: 14
                y: 12
                width: parent.width - 28 - buttons.width
                spacing: 4
                Text {
                    text: card.modelData.name + (card.modelData.installed ? "  ·  installed" : "")
                    color: theme.text
                    font.pixelSize: 15
                    font.bold: true
                }
                Text {
                    width: parent.width
                    text: card.modelData.description
                    color: theme.subtext
                    font.pixelSize: 12
                    wrapMode: Text.Wrap
                }
                Text {
                    width: parent.width
                    visible: !!card.modelData.warning
                    text: card.modelData.warning || ""
                    color: theme.peach
                    font.pixelSize: 12
                    wrapMode: Text.Wrap
                }
            }
            Row {
                id: buttons
                anchors.right: parent.right
                anchors.rightMargin: 14
                anchors.verticalCenter: parent.verticalCenter
                spacing: 6
                ToolButton {
                    visible: !card.modelData.installed
                    primary: true
                    active: !screen.anyBusy
                    label: card.modelData.busy ? "Installing…" : (screen.asked === card.modelData.id ? "Accept and install" : "Install")
                    onClicked: {
                        if (card.modelData.warning && screen.asked !== card.modelData.id) {
                            screen.asked = card.modelData.id
                            screen.act("install", card.modelData.id, false)
                        } else {
                            screen.asked = ""
                            screen.act("install", card.modelData.id, true)
                        }
                    }
                }
                ToolButton {
                    visible: card.modelData.installed && !!card.modelData.updatable
                    primary: true
                    active: !screen.anyBusy
                    label: card.modelData.busy ? "Working…" : "Update"
                    onClicked: screen.act("update", card.modelData.id, true)
                }
                ToolButton {
                    visible: card.modelData.installed
                    danger: true
                    active: !screen.anyBusy
                    label: "Remove"
                    onClicked: screen.act("remove", card.modelData.id)
                }
            }
        }
    }
}
