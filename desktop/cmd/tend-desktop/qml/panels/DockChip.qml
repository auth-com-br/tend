// A chip of the issues, errors and tickets tabs: a preset, a scope, a
// mode, or a button — chosen or not, plain, primary or a warning. One file
// so the three tabs look and answer alike.
//
// icon draws what it does beside its label (DockIcon), or alone when it
// has none; tip says it in words when the pointer rests on it, at the
// pointer, as a desktop's tooltips do — the owner asked for both, the
// chips' words alone not saying what "⟳" or "closed" would do.
import QtQuick

Rectangle {
    id: chip
    property string label: ""
    property string icon: ""
    property string tip: ""
    property bool chosen: false
    property bool primary: false
    property bool danger: false
    property bool enabled: true
    // named keeps the label beside the icon: for what an icon cannot say
    // (a repository's, a remote's or an account's name) and for the main
    // action, which says what it will do. Otherwise a chip with an icon is
    // the icon alone, and its tip says what it does — the owner's choice.
    property bool named: primary
    readonly property bool showLabel: label !== "" && (icon === "" || named)
    signal clicked()
    height: 24
    width: content.width + (chip.showLabel ? 16 : 12)
    radius: 5
    opacity: enabled ? 1 : 0.45
    readonly property color ink: chip.chosen || chip.primary ? theme.base : (chip.danger ? theme.red : theme.text)
    color: chosen || primary ? (danger ? theme.red : theme.accent)
                             : (area.containsMouse && enabled ? theme.surface1 : theme.surface0)
    Row {
        id: content
        anchors.centerIn: parent
        spacing: 5
        DockIcon {
            visible: chip.icon !== ""
            anchors.verticalCenter: parent.verticalCenter
            name: chip.icon
            color: chip.ink
        }
        Text {
            id: label_
            visible: chip.showLabel
            anchors.verticalCenter: parent.verticalCenter
            text: chip.label
            font.pixelSize: 11
            font.bold: chip.primary
            color: chip.ink
        }
    }
    MouseArea {
        id: area
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: chip.enabled ? Qt.PointingHandCursor : Qt.ArrowCursor
        onClicked: { tipTimer.stop(); tipBox.shown = false; if (chip.enabled) chip.clicked() }
        onContainsMouseChanged: {
            if (containsMouse && (chip.tip !== "" || !chip.showLabel)) tipTimer.restart()
            else { tipTimer.stop(); tipBox.shown = false }
        }
        onPositionChanged: (m) => { if (!tipBox.shown) { tipBox.at = mapToItem(root.contentItem, m.x, m.y); tipTimer.restart() } }
    }
    Timer {
        id: tipTimer
        interval: 550
        onTriggered: tipBox.shown = area.containsMouse
    }

    // The tip, put on the window itself so no panel's edge cuts it:
    // below and right of the pointer, or above it and to its left where
    // there is no room.
    Rectangle {
        id: tipBox
        property bool shown: false
        property point at: Qt.point(0, 0)
        parent: root.contentItem
        visible: shown && tipTextFull !== "" && chip.visible
        // With the label hidden, the tip leads with it.
        readonly property string tipTextFull: !chip.showLabel && chip.label !== "" && chip.tip !== "" ? chip.label + " — " + chip.tip : chip.tip
        z: 1000
        TextMetrics { id: tipM; font.pixelSize: 11; text: tipBox.tipTextFull }
        width: Math.min(320, tipM.advanceWidth + 16)
        height: tipText.implicitHeight + 10
        x: at.x + 12 + width <= root.width - 4 ? at.x + 12 : Math.max(4, at.x - width - 6)
        y: at.y + 18 + height <= root.height - 4 ? at.y + 18 : at.y - height - 6
        radius: 5
        color: theme.crust
        border.width: 1
        border.color: theme.surface1
        Text {
            id: tipText
            x: 8
            y: 5
            width: parent.width - 16
            text: tipBox.tipTextFull
            color: theme.text
            font.pixelSize: 11
            wrapMode: Text.Wrap
        }
    }
}
