// The window's own buttons — close, minimize, maximize — those of one side
// of its title bar, in the order the desktop lays them out
// (core/buttons.go): a Mac's left side, or the usual right.
import QtQuick

Row {
    id: bar
    // The buttons of this side, by name, in order.
    property var buttons: []
    property int buttonWidth: 42
    height: 38
    Repeater {
        model: bar.buttons
        delegate: Rectangle {
            id: wb
            required property string modelData
            readonly property bool danger: modelData === "close"
            readonly property color ink: area.containsMouse && danger ? "white" : theme.subtext
            width: bar.buttonWidth
            height: bar.height
            color: area.containsMouse ? (danger ? "#e81123" : theme.surface0) : "transparent"
            // minimize: a line.
            Rectangle {
                visible: wb.modelData === "minimize"
                anchors.centerIn: parent
                width: 10; height: 1.5
                color: wb.ink
            }
            // maximize: a square; restore: a second one behind it.
            Rectangle {
                visible: wb.modelData === "maximize"
                anchors.centerIn: parent
                width: 10; height: 10
                color: "transparent"
                border.color: wb.ink
                border.width: 1.5
                radius: 1
            }
            Rectangle {
                visible: wb.modelData === "maximize" && root.maximized
                x: parent.width / 2 - 3; y: parent.height / 2 - 7
                width: 10; height: 10
                z: -1
                color: "transparent"
                border.color: wb.ink
                border.width: 1
                radius: 1
            }
            Text {
                visible: wb.danger
                anchors.centerIn: parent
                text: "✕"
                color: wb.ink
                font.pixelSize: 13
            }
            MouseArea {
                id: area
                anchors.fill: parent
                hoverEnabled: true
                onClicked: {
                    if (wb.modelData === "close") root.close()
                    else if (wb.modelData === "minimize") root.showMinimized()
                    else root.toggleMaximized()
                }
            }
        }
    }
}
