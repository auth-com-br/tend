// The browser's profile on Qt 6.9 and later (main.qml, sharedBrowserProfile):
// made from a prototype, so it is on disk from the start. A WebEngineProfile
// given its storage name as a property was made off the record first and moved
// to disk after, with a warning for each tab.
import QtWebEngine

WebEngineProfilePrototype {
    storageName: "tend-desktop"
}
