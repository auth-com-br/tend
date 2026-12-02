// The browser's profile on Qt 6.8 and earlier, which have no
// WebEngineProfilePrototype (main.qml, sharedBrowserProfile): the same storage
// name, so sign-ins are kept between runs as with the prototype. Before this,
// Browser.qml used the prototype directly, and on the owner's Qt 6.8.3 the
// whole browser failed to load (2026-12-01).
import QtWebEngine

WebEngineProfile {
    storageName: "tend-desktop"
    offTheRecord: false
}
