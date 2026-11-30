// The desktop's folder chooser, for a prompt that asks for a folder (a
// group's, the files tab's): picked rather than typed out whole. Its own
// file, loaded only when such a prompt opens, so that a system without
// QtQuick.Dialogs loses the button and not the window — main.qml's other
// imports are what every window needs; this one is not.
import QtQuick
import QtQuick.Dialogs

FolderDialog {
    // from is the folder it opens in, a path; picked is said with the
    // path chosen.
    property string from: ""
    signal picked(string path)
    title: "Choose a folder"
    currentFolder: from ? "file://" + from : ""
    onAccepted: {
        // A file:// URL, its path percent-encoded: "my project" is
        // my%20project in it.
        const url = selectedFolder.toString()
        picked(decodeURIComponent(url.replace(/^file:\/\//, "")))
    }
}
