// A choice of one among a few, in words, across the dock's width: the
// sidebar's Active / All / By tab switch (Sidebar.qml, Choices), sized for
// the dock. For what a row of icon chips said badly — the owner, of the
// issues tab: two rows of look-alike icons, the first filter the same mark
// as the mode beside it, and nothing said what each did until the pointer
// rested on it.
import QtQuick

Rectangle {
    id: seg
    // options are { id, label, icon }; current is the id chosen. The icon
    // (DockIcon's) goes before the word: the owner asked for both, the
    // words to say it and the marks to find it at a glance.
    property var options: []
    property var current
    signal picked(var id)
    width: parent ? parent.width : 200
    height: 28
    radius: 7
    color: theme.crust
    Row {
        x: 2
        y: 2
        Repeater {
            model: seg.options
            delegate: Rectangle {
                required property var modelData
                readonly property bool on: seg.current === modelData.id
                width: (seg.width - 4) / Math.max(1, seg.options.length)
                height: seg.height - 4
                radius: 5
                color: on ? theme.surface1 : (segArea.containsMouse ? theme.surface0 : "transparent")
                Row {
                    id: segContent
                    readonly property color ink: parent.on ? theme.text : theme.subtext
                    anchors.centerIn: parent
                    width: Math.min(implicitWidth, parent.width - 8)
                    spacing: 5
                    DockIcon {
                        visible: !!modelData.icon
                        anchors.verticalCenter: parent.verticalCenter
                        name: modelData.icon || ""
                        color: segContent.ink
                    }
                    Text {
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.min(implicitWidth, segContent.parent.width - 8 - (modelData.icon ? 19 : 0))
                        elide: Text.ElideRight
                        text: modelData.label
                        font.pixelSize: 12
                        font.weight: segContent.parent.on ? Font.DemiBold : Font.Normal
                        color: segContent.ink
                    }
                }
                MouseArea {
                    id: segArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: seg.picked(modelData.id)
                }
            }
        }
    }
}
